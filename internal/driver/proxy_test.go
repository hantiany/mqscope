package driver

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/apache/rocketmq-clients/golang/v5/protocol/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func okStatus() *pb.Status { return &pb.Status{Code: pb.Code_OK} }

type mockProxy struct {
	pb.UnimplementedMessagingServiceServer
	t                               *testing.T
	cfg                             Config
	cancel                          context.CancelFunc
	scenario                        string
	routes, acks, offsets, receives atomic.Int32
	subscription, terminated        atomic.Bool
}

// Every dial uses an in-memory pipe. Only the test client trusts this
// ephemeral certificate. No DNS lookup or listening socket is needed.
func (m *mockProxy) transport() []grpc.DialOption {
	lis := bufconn.Listen(1 << 20)
	var serverOptions []grpc.ServerOption
	opts := []grpc.DialOption{grpc.WithContextDialer(func(ctx context.Context, target string) (net.Conn, error) {
		if target != m.cfg.Endpoint {
			m.t.Error("attempted to dial a broker address")
			return nil, errors.New("unexpected target")
		}
		return lis.DialContext(ctx)
	})}
	if m.cfg.TLS {
		clientTLS := proxyTLS(m.cfg.Endpoint)
		if clientTLS.InsecureSkipVerify || clientTLS.MinVersion < tls.VersionTLS12 || clientTLS.RootCAs != nil {
			m.t.Fatal("unexpected TLS defaults")
		}
		host := clientTLS.ServerName
		if m.scenario == "certificate" {
			host = "other.invalid"
		}
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			m.t.Fatal(err)
		}
		template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{host},
			NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
		if err != nil {
			m.t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			m.t.Fatal(err)
		}
		serverTLS := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
		serverOptions = append(serverOptions, grpc.Creds(credentials.NewTLS(serverTLS)))
		clientTLS.RootCAs = x509.NewCertPool()
		clientTLS.RootCAs.AddCert(cert)
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(clientTLS)))
	}
	server := grpc.NewServer(serverOptions...)
	pb.RegisterMessagingServiceServer(server, m)
	go server.Serve(lis)
	m.t.Cleanup(func() { server.Stop(); lis.Close() })
	return opts
}

func (m *mockProxy) group(g *pb.Resource) {
	if g.GetName() != m.cfg.Group || g.GetResourceNamespace() != m.cfg.Namespace || m.cfg.Group == "" {
		m.t.Error("unexpected consumer group")
	}
}

func (m *mockProxy) QueryRoute(ctx context.Context, r *pb.QueryRouteRequest) (*pb.QueryRouteResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	auth := md.Get("authorization")
	if m.cfg.Username != "" {
		date := md.Get("x-mq-date-time")
		if len(date) != 1 {
			return nil, status.Error(codes.Unauthenticated, "missing timestamp")
		}
		mac := hmac.New(sha1.New, []byte(m.cfg.Password))
		mac.Write([]byte(date[0]))
		want := fmt.Sprintf("MQv2-HMAC-SHA1 Credential=%s//Rocketmq, SignedHeaders=x-mq-date-time, Signature=%x", m.cfg.Username, mac.Sum(nil))
		if len(auth) != 1 || auth[0] != want {
			m.t.Error("signature mismatch")
		}
	} else if len(auth) != 0 {
		m.t.Error("anonymous request carried credentials")
	}
	if r.Topic.GetResourceNamespace() != m.cfg.Namespace {
		m.t.Error("namespace mismatch")
	}
	if m.routes.Add(1) == 1 && m.scenario == "retry" {
		return nil, status.Error(codes.Unavailable, "private")
	}
	if m.scenario == "denied" {
		return nil, status.Error(codes.PermissionDenied, m.cfg.Password)
	}
	if m.scenario == "wrong-route" {
		r.Topic.ResourceNamespace = "other"
	}
	broker := &pb.Broker{Name: "leader", Endpoints: &pb.Endpoints{Scheme: pb.AddressScheme_DOMAIN_NAME,
		Addresses: []*pb.Address{{Host: "broker.invalid", Port: 9999}}}}
	return &pb.QueryRouteResponse{Status: okStatus(), MessageQueues: []*pb.MessageQueue{
		{Topic: r.Topic, Broker: broker, Permission: pb.Permission_READ_WRITE},
	}}, nil
}

func (m *mockProxy) QueryOffset(_ context.Context, r *pb.QueryOffsetRequest) (*pb.QueryOffsetResponse, error) {
	if r.QueryOffsetPolicy != pb.QueryOffsetPolicy_END {
		m.t.Error("wrong offset policy")
	}
	m.offsets.Add(1)
	return nil, status.Error(codes.Unimplemented, "private")
}

func (m *mockProxy) Heartbeat(_ context.Context, r *pb.HeartbeatRequest) (*pb.HeartbeatResponse, error) {
	m.group(r.Group)
	if r.ClientType != pb.ClientType_SIMPLE_CONSUMER {
		m.t.Error("wrong client type")
	}
	return &pb.HeartbeatResponse{Status: okStatus()}, nil
}

func (m *mockProxy) Telemetry(s pb.MessagingService_TelemetryServer) error {
	cmd, err := s.Recv()
	if err != nil {
		return err
	}
	settings := cmd.GetSettings()
	sub := settings.GetSubscription()
	m.group(sub.GetGroup())
	if settings.GetClientType() != pb.ClientType_SIMPLE_CONSUMER || len(sub.GetSubscriptions()) != 2 {
		m.t.Error("unexpected subscriptions")
	}
	for _, entry := range sub.GetSubscriptions() {
		want := map[string]string{"colors": "blue", "shapes": "*"}[entry.Topic.Name]
		if entry.Expression.Type != pb.FilterType_TAG || entry.Expression.Expression != want {
			m.t.Error("wrong subscription filter")
		}
	}
	m.subscription.Store(true)
	if m.scenario == "cancel" {
		m.cancel()
		<-s.Context().Done()
		return nil
	}
	if err := s.Send(&pb.TelemetryCommand{Command: &pb.TelemetryCommand_PrintThreadStackTraceCommand{PrintThreadStackTraceCommand: &pb.PrintThreadStackTraceCommand{}}}); err != nil {
		return err
	}
	settings.Metric = &pb.Metric{On: true}
	if err := s.Send(cmd); err != nil {
		return err
	}
	if _, err := s.Recv(); err == nil {
		m.t.Error("unexpected diagnostic output")
	}
	return nil
}

func (m *mockProxy) ReceiveMessage(r *pb.ReceiveMessageRequest, s pb.MessagingService_ReceiveMessageServer) error {
	m.group(r.Group)
	topic := r.MessageQueue.Topic
	want := map[string]string{"colors": "blue", "shapes": "*"}[topic.Name]
	if r.FilterExpression.GetExpression() != want {
		m.t.Error("wrong receive filter")
	}
	if m.receives.Add(1) > 1 {
		if topic.Name != "shapes" {
			m.t.Error("missing topic rotation")
		}
		m.cancel()
		return nil
	}
	tag, receipt, attempt := "blue", "receipt", int32(2)
	if m.scenario == "wrong-tag" {
		tag = "red"
	}
	msg := &pb.Message{Topic: topic, Body: []byte("example"), SystemProperties: &pb.SystemProperties{
		Tag: &tag, ReceiptHandle: &receipt, MessageId: "id", Keys: []string{"a", "b"}, DeliveryAttempt: &attempt,
		BornTimestamp: timestamppb.New(time.UnixMilli(1234)), BodyEncoding: pb.Encoding_IDENTITY,
	}}
	if err := s.Send(&pb.ReceiveMessageResponse{Content: &pb.ReceiveMessageResponse_Message{Message: msg}}); err != nil {
		return err
	}
	return s.Send(&pb.ReceiveMessageResponse{Content: &pb.ReceiveMessageResponse_Status{Status: okStatus()}})
}

func (m *mockProxy) AckMessage(_ context.Context, r *pb.AckMessageRequest) (*pb.AckMessageResponse, error) {
	m.group(r.Group)
	if r.Topic.Name != "colors" || len(r.Entries) != 1 || r.Entries[0].MessageId != "id" || r.Entries[0].ReceiptHandle != "receipt" {
		m.t.Error("ACK does not match the delivered message")
	}
	resp := &pb.AckMessageResponse{Status: okStatus()}
	switch m.acks.Add(1) {
	case 1:
		resp.Status.Code = pb.Code_REQUEST_TIMEOUT
	case 2:
		resp.Entries = []*pb.AckMessageResultEntry{{Status: &pb.Status{Code: pb.Code_TOO_MANY_REQUESTS}}}
	}
	return resp, nil
}

func (m *mockProxy) NotifyClientTermination(_ context.Context, r *pb.NotifyClientTerminationRequest) (*pb.NotifyClientTerminationResponse, error) {
	m.group(r.Group)
	m.terminated.Store(true)
	return &pb.NotifyClientTerminationResponse{Status: okStatus()}, nil
}

func TestProxy(t *testing.T) {
	for _, scenario := range []string{"watch", "retry", "cancel", "cancel-before-ack", "wrong-tag", "wrong-route", "certificate", "denied"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			m := &mockProxy{t: t, cfg: exampleConfig(), scenario: scenario, cancel: cancel}
			mode := "live"
			if scenario == "watch" {
				mode = "watch"
				m.cfg = Config{Endpoint: "localhost:8081", Subscriptions: []Subscription{{Topic: "colors"}}}
			}
			if err := Validate(m.cfg, mode); err != nil {
				t.Fatal(err)
			}
			var events []Event
			err := run(ctx, m.cfg, mode, func(e Event) {
				if strings.Contains(e.Detail, "private") || strings.Contains(e.Detail, "synthetic-secret") {
					t.Error("leaked diagnostics")
				}
				events = append(events, e)
				if (scenario == "watch" && e.Kind == "status") || (scenario == "cancel-before-ack" && e.Kind == "message") {
					cancel()
				}
			}, m.transport()...)
			if ctx.Err() == context.DeadlineExceeded {
				t.Fatal("driver did not stop")
			}
			switch scenario {
			case "watch":
				if err != nil || len(events) != 2 || events[0].State != "route" || !strings.Contains(events[0].Detail, "QueryOffset") ||
					events[1].State != "watch" || m.offsets.Load() != 1 || m.subscription.Load() || m.receives.Load() != 0 || m.acks.Load() != 0 {
					t.Fatal("unexpected watch behavior")
				}
			case "certificate":
				if err == nil || !strings.Contains(err.Error(), "TLS") || m.routes.Load() != 0 {
					t.Fatal("untrusted server received a request")
				}
			case "denied", "wrong-route":
				if err == nil || strings.Contains(err.Error(), m.cfg.Password) || m.subscription.Load() {
					t.Fatal("unsafe failure")
				}
			case "cancel", "cancel-before-ack":
				if err != nil || !m.subscription.Load() || m.acks.Load() != 0 {
					t.Fatal("unexpected ACK on cancellation")
				}
			case "wrong-tag":
				if err == nil || m.acks.Load() != 0 || len(events) != 1 {
					t.Fatal("accepted an out-of-scope delivery")
				}
			case "retry":
				if err != nil || !m.terminated.Load() || m.acks.Load() != 3 || len(events) != 3 || events[0].State != "retrying" || events[1].State != "live" {
					t.Fatalf("lifecycle failed, %d events and %d ACK attempts, error %v", len(events), m.acks.Load(), err)
				}
				e := events[2]
				if e.Kind != "message" || e.Body != "example" || e.Tag != "blue" || e.ID != "id" || e.Keys != "a, b" || e.Born != 1234 || e.Attempt != 2 || e.At <= e.Born {
					t.Fatal("incorrect delivery")
				}
			}
		})
	}
}
