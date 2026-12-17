package driver

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	pb "github.com/apache/rocketmq-clients/golang/v5/protocol/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func exampleConfig() Config {
	return Config{Endpoint: "proxy.example.org:8081", Namespace: "example", Username: "reader", Password: "synthetic-secret",
		TLS: true, Group: "MQSCOPE_demo", Subscriptions: []Subscription{{Topic: "colors", Tag: "blue"}, {Topic: "shapes"}}}
}

func TestValidation(t *testing.T) {
	for _, endpoint := range []string{"localhost:8081", "127.0.0.1:8081", "[::1]:8081", "proxy.example.org:443"} {
		c := Config{Endpoint: endpoint, Subscriptions: []Subscription{{Topic: "colors"}}}
		if err := Validate(c, "watch"); err != nil {
			t.Fatal(err)
		}
	}
	for _, endpoint := range []string{"", "host", ":80", "host:0", "host:65536", "x:10;y:10", "host:80/path", "user@host:80", "https://host:80", "dns:///host:80", "host\n:123", "[host]:80"} {
		c := exampleConfig()
		c.Endpoint = endpoint
		if Validate(c, "live") == nil {
			t.Errorf("unexpected endpoint %q", endpoint)
		}
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.Group = "consumer" },
		func(c *Config) { c.Group = "MQSCOPE_" },
		func(c *Config) { c.Group = "MQSCOPE_demo " },
		func(c *Config) { c.Subscriptions = nil },
		func(c *Config) { c.Subscriptions[0].Topic = c.Subscriptions[1].Topic },
		func(c *Config) { c.Subscriptions[0].Tag = "*" },
		func(c *Config) { c.Subscriptions[0].Tag = "red||blue" },
		func(c *Config) { c.TLS = false },
		func(c *Config) { c.Username = "" },
		func(c *Config) { c.Password = "" },
		func(c *Config) { c.Username = "x\ny" },
		func(c *Config) { c.Password = "x\x00y" },
		func(c *Config) { c.Namespace = "x\ny" },
	} {
		cfg := exampleConfig()
		change(&cfg)
		if err := Validate(cfg, "live"); err == nil || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatal("invalid profile accepted or private input reflected")
		}
	}
	cfg := exampleConfig()
	for i := len(cfg.Subscriptions); i < 8; i++ {
		cfg.Subscriptions = append(cfg.Subscriptions, Subscription{Topic: fmt.Sprintf("topic-%d", i)})
	}
	if Validate(cfg, "live") != nil || Validate(cfg, "watch") == nil || Validate(cfg, "other") == nil {
		t.Fatal("unexpected mode or topic validation")
	}
	cfg.Subscriptions = append(cfg.Subscriptions, Subscription{Topic: "extra"})
	if Validate(cfg, "live") == nil {
		t.Fatal("accepted too many topics")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Run(ctx, exampleConfig(), "live", func(Event) { t.Fatal("event after cancellation") }); err != nil {
		t.Fatal(err)
	}
}

type monitor struct {
	value int64
	calls int
	err   error
}

func (m *monitor) QueryRoute(_ context.Context, r *pb.QueryRouteRequest, _ ...grpc.CallOption) (*pb.QueryRouteResponse, error) {
	q := &pb.MessageQueue{Broker: &pb.Broker{Name: "leader"}, Topic: r.Topic, Permission: pb.Permission_READ}
	return &pb.QueryRouteResponse{Status: okStatus(), MessageQueues: []*pb.MessageQueue{q, q,
		{Broker: &pb.Broker{Name: "leader", Id: 1}, Topic: r.Topic, Permission: pb.Permission_READ},
		{Broker: &pb.Broker{Name: "writer"}, Topic: r.Topic, Permission: pb.Permission_WRITE},
	}}, nil
}

func (m *monitor) QueryOffset(_ context.Context, r *pb.QueryOffsetRequest, _ ...grpc.CallOption) (*pb.QueryOffsetResponse, error) {
	if r.QueryOffsetPolicy != pb.QueryOffsetPolicy_END {
		panic("unexpected policy")
	}
	m.calls++
	return &pb.QueryOffsetResponse{Status: okStatus(), Offset: m.value}, m.err
}

func TestWatchSnapshots(t *testing.T) {
	var s sampleState
	cfg := exampleConfig()
	cfg.Group = ""
	p := newProxy(cfg)
	m := &monitor{value: 8}
	read := func() Event { return s.sample(t.Context(), p, m, "colors") }
	if e := read(); e.State != "baseline" || e.Delta != nil || e.Routes != 4 || m.calls != 1 {
		t.Fatal(e)
	}
	m.value += 5
	if e := read(); e.State != "delta" || e.Delta == nil || *e.Delta != 5 {
		t.Fatal(e)
	}
	m.value = 2
	if e := read(); e.State != "baseline" || e.Delta != nil {
		t.Fatal(e)
	}
	m.err = status.Error(codes.Unavailable, "private")
	if e := read(); e.State != "route" || strings.Contains(e.Detail, "private") {
		t.Fatal(e)
	}
	m.err = nil
	if e := read(); e.Delta != nil {
		t.Fatal(e)
	}
	m.err = status.Error(codes.Unimplemented, "private")
	if e := read(); e.State != "route" || !strings.Contains(e.Detail, "QueryOffset") || strings.Contains(e.Detail, "private") {
		t.Fatal(e)
	}
	n := m.calls
	read()
	if n != m.calls {
		t.Fatal("retried unsupported QueryOffset")
	}
	if delta(map[string]int64{"a": 1}, map[string]int64{"b": 2}) != nil ||
		delta(map[string]int64{"a": 0, "b": 0}, map[string]int64{"a": math.MaxInt64, "b": 1}) != nil {
		t.Fatal("invalid delta")
	}
}

func TestBodyPreview(t *testing.T) {
	render := func(body []byte, encoding pb.Encoding) Event {
		return messageEvent(&pb.Message{Body: body, SystemProperties: &pb.SystemProperties{BodyEncoding: encoding}})
	}
	if e := render([]byte{0xff}, pb.Encoding_IDENTITY); e.Body != "base64:/w==" || e.Truncated {
		t.Fatal("binary body")
	}
	if e := render(bytes.Repeat([]byte{0xff}, maxBody+1), pb.Encoding_IDENTITY); len(e.Body) > maxBody || !e.Truncated {
		t.Fatal("binary limit")
	}
	for _, codec := range []func(io.Writer) io.WriteCloser{
		func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) },
		func(w io.Writer) io.WriteCloser { return zlib.NewWriter(w) },
	} {
		var compressed bytes.Buffer
		w := codec(&compressed)
		data := strings.Repeat("€", maxBody)
		if _, err := io.WriteString(w, data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		e := render(compressed.Bytes(), pb.Encoding_GZIP)
		if !e.Truncated || !utf8.ValidString(e.Body) || e.Body != data[:maxBody-1] {
			t.Fatal("compressed body exceeded limit or split a rune")
		}
	}
}
