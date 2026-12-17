package driver

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	mq "github.com/apache/rocketmq-clients/golang/v5/metadata"
	pb "github.com/apache/rocketmq-clients/golang/v5/protocol/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const requestTimeout = 8 * time.Second

type proxy struct {
	cfg      Config
	id       string
	endpoint *pb.Endpoints
}

func newProxy(cfg Config) *proxy {
	host, port, _ := net.SplitHostPort(cfg.Endpoint)
	n, _ := strconv.Atoi(port)
	scheme := pb.AddressScheme_DOMAIN_NAME
	if ip := net.ParseIP(host); ip != nil {
		scheme = pb.AddressScheme_IPv6
		if ip.To4() != nil {
			scheme = pb.AddressScheme_IPv4
		}
	}
	return &proxy{cfg: cfg, id: "mqscope-" + randomID(), endpoint: &pb.Endpoints{
		Scheme: scheme, Addresses: []*pb.Address{{Host: host, Port: int32(n)}},
	}}
}

func randomID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (p *proxy) resource(name string) *pb.Resource {
	return &pb.Resource{Name: name, ResourceNamespace: p.cfg.Namespace}
}

func (p *proxy) sign(ctx context.Context) context.Context {
	now := time.Now().UTC().Format("20060102T150405Z")
	headers := metadata.Pairs(
		mq.LanguageKey, mq.LanguageValue, mq.ProtocolKey, mq.ProtocolValue,
		mq.RequestID, randomID(), mq.VersionKey, mq.VersionValue,
		mq.ClintID, p.id, mq.NameSpace, p.cfg.Namespace, mq.DateTime, now,
	)
	if p.cfg.Username != "" {
		// RocketMQ v2 signs the request timestamp with HMAC-SHA1.
		mac := hmac.New(sha1.New, []byte(p.cfg.Password))
		mac.Write([]byte(now))
		headers.Set(mq.Authorization, fmt.Sprintf("%s Credential=%s//%s, SignedHeaders=%s, Signature=%x",
			mq.EncryptHeader, p.cfg.Username, mq.Rocketmq, mq.DateTime, mac.Sum(nil)))
	}
	return metadata.NewOutgoingContext(ctx, headers)
}

func proxyTLS(endpoint string) *tls.Config {
	host, _, _ := net.SplitHostPort(endpoint)
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

func run(ctx context.Context, cfg Config, mode string, emit func(Event), extra ...grpc.DialOption) error {
	creds := insecure.NewCredentials()
	if cfg.TLS {
		creds = credentials.NewTLS(proxyTLS(cfg.Endpoint))
	}
	// Exactly one channel per Run. Broker addresses, service discovery
	// directives and telemetry commands never become connection targets.
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(creds), grpc.WithDisableServiceConfig(), grpc.WithNoProxy(),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(8 << 20)),
	}
	conn, err := grpc.NewClient("passthrough:///"+cfg.Endpoint, append(opts, extra...)...)
	if err != nil {
		return errors.New("could not initialize the gRPC proxy connection")
	}
	defer conn.Close()
	api := pb.NewMessagingServiceClient(conn)
	if mode == "watch" {
		return watch(ctx, newProxy(cfg), api, emit)
	}
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err = live(ctx, newProxy(cfg), api, emit)
		if ctx.Err() != nil || err == nil {
			break
		}
		detail, permanent := failure(err)
		if permanent {
			return errors.New(detail)
		}
		if time.Since(started) >= time.Minute {
			delay = time.Second
		}
		emit(Event{Kind: "status", State: "retrying", Detail: fmt.Sprintf("%s. Reconnecting in %s.", detail, delay)})
		wait(ctx, delay)
		delay = min(delay*2, 30*time.Second)
	}
	return nil
}

func wait(ctx context.Context, delay time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(delay):
	}
}

type mqError pb.Code

func (e mqError) Error() string { return pb.Code(e).String() }

func check(st *pb.Status, err error) error {
	if err != nil {
		return err
	}
	if st.GetCode() != pb.Code_OK {
		return mqError(st.GetCode())
	}
	return nil
}

// Use local descriptions exclusively. Proxy errors can contain authentication
// metadata, internal host names and other private diagnostics.
func failure(err error) (detail string, permanent bool) {
	const auth = "Authentication failed. Check your credentials and system clock"
	const denied = "Access denied. Check the permissions for this operation"
	var code mqError
	if errors.As(err, &code) {
		switch pb.Code(code) {
		case pb.Code_UNAUTHORIZED:
			return auth, true
		case pb.Code_FORBIDDEN:
			return denied, true
		case pb.Code_CONSUMER_GROUP_NOT_FOUND, pb.Code_ILLEGAL_CONSUMER_GROUP:
			return "Check that your dedicated consumer group exists and is accessible", true
		case pb.Code_TOPIC_NOT_FOUND, pb.Code_ILLEGAL_TOPIC:
			return "Check that each selected topic exists in the configured namespace", true
		case pb.Code_NOT_IMPLEMENTED, pb.Code_UNSUPPORTED, pb.Code_VERSION_UNSUPPORTED:
			return "This proxy does not support the requested RocketMQ operation", true
		}
		permanent = code >= 40000 && code < 50000 && code != mqError(pb.Code_REQUEST_TIMEOUT) &&
			code != mqError(pb.Code_TOO_MANY_REQUESTS) && code != mqError(pb.Code_INVALID_RECEIPT_HANDLE)
		return "RocketMQ returned " + code.Error(), permanent
	}
	switch status.Code(err) {
	case codes.Unauthenticated:
		return auth, true
	case codes.PermissionDenied:
		return denied, true
	case codes.InvalidArgument, codes.NotFound, codes.FailedPrecondition, codes.Unimplemented:
		return "Check the RocketMQ 5.x gRPC endpoint, namespace and subscription settings", true
	}
	if strings.Contains(err.Error(), "x509:") || strings.Contains(err.Error(), "tls: failed to verify") {
		return "TLS certificate verification failed. Check the endpoint and system trust store", true
	}
	return "Unable to reach the RocketMQ proxy. Check your connection and network access", false
}

type routeReader interface {
	QueryRoute(context.Context, *pb.QueryRouteRequest, ...grpc.CallOption) (*pb.QueryRouteResponse, error)
}

type route struct {
	count  int
	queues []*pb.MessageQueue
}

func sameTopic(got, want *pb.Resource) bool {
	ns := got.GetResourceNamespace()
	return got.GetName() == want.GetName() && (ns == "" || ns == want.GetResourceNamespace())
}

func queueKey(q *pb.MessageQueue) string {
	return fmt.Sprintf("%s/%d", q.GetBroker().GetName(), q.GetId())
}

func (p *proxy) lookup(ctx context.Context, api routeReader, topic string) (route, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resource := p.resource(topic)
	response, err := api.QueryRoute(p.sign(ctx), &pb.QueryRouteRequest{Topic: resource, Endpoints: p.endpoint})
	if err := check(response.GetStatus(), err); err != nil {
		return route{}, err
	}
	result := route{count: len(response.GetMessageQueues())}
	seen := make(map[string]bool)
	for _, q := range response.GetMessageQueues() {
		if !sameTopic(q.GetTopic(), resource) || q.GetBroker() == nil {
			return route{}, status.Error(codes.FailedPrecondition, "invalid queue")
		}
		if q.GetBroker().GetId() != 0 || (q.GetPermission() != pb.Permission_READ && q.GetPermission() != pb.Permission_READ_WRITE) {
			continue
		}
		key := queueKey(q)
		if !seen[key] {
			seen[key] = true
			// Keep the requested namespace even if the proxy omitted it.
			q.Topic = resource
			result.queues = append(result.queues, q)
		}
	}
	return result, nil
}
