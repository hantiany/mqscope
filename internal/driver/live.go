package driver

import (
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"time"

	mq "github.com/apache/rocketmq-clients/golang/v5/metadata"
	pb "github.com/apache/rocketmq-clients/golang/v5/protocol/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	longPoll  = 2 * time.Second
	batchSize = 4
)

type subscription struct {
	entry   *pb.SubscriptionEntry
	queues  []*pb.MessageQueue
	next    int
	refresh time.Time
}

func (p *proxy) settings() *pb.TelemetryCommand {
	var entries []*pb.SubscriptionEntry
	for _, sub := range p.cfg.Subscriptions {
		tag := sub.Tag
		if tag == "" {
			tag = "*"
		}
		entries = append(entries, &pb.SubscriptionEntry{
			Topic: p.resource(sub.Topic), Expression: &pb.FilterExpression{Type: pb.FilterType_TAG, Expression: tag},
		})
	}
	clientType := pb.ClientType_SIMPLE_CONSUMER
	settings := &pb.Settings{
		ClientType: &clientType, AccessPoint: p.endpoint, RequestTimeout: durationpb.New(requestTimeout),
		UserAgent: &pb.UA{Language: pb.Language_GOLANG, Version: mq.VersionValue, Platform: runtime.GOOS, Hostname: "mqscope"},
		PubSub: &pb.Settings_Subscription{Subscription: &pb.Subscription{
			Group: p.resource(p.cfg.Group), Subscriptions: entries, LongPollingTimeout: durationpb.New(longPoll),
		}},
	}
	return &pb.TelemetryCommand{Command: &pb.TelemetryCommand_Settings{Settings: settings}}
}

func (s *subscription) update(ctx context.Context, p *proxy, api routeReader) error {
	if time.Now().Before(s.refresh) {
		return nil
	}
	r, err := p.lookup(ctx, api, s.entry.Topic.Name)
	if err != nil {
		return err
	}
	if len(r.queues) == 0 {
		return errors.New("no readable queues")
	}
	s.queues = r.queues
	s.refresh = time.Now().Add(30 * time.Second)
	return nil
}

func live(parent context.Context, p *proxy, api pb.MessagingServiceClient, emit func(Event)) error {
	settings := p.settings()
	var subs []*subscription
	for _, entry := range settings.GetSettings().GetSubscription().GetSubscriptions() {
		s := &subscription{entry: entry}
		if err := s.update(parent, p, api); err != nil {
			return err
		}
		subs = append(subs, s)
	}
	ctx, stop := context.WithCancelCause(parent)
	var workers sync.WaitGroup
	defer func() {
		stop(nil)
		workers.Wait()
	}()
	// Bound the initial handshake without imposing a lifetime on the stream.
	timer := time.AfterFunc(requestTimeout, func() { stop(context.DeadlineExceeded) })
	defer timer.Stop()
	stream, err := api.Telemetry(p.sign(ctx))
	if err != nil {
		return err
	}
	if err := stream.Send(settings); err != nil {
		return err
	}
	ready := make(chan struct{})
	workers.Go(func() { stop(readSettings(stream, ready)) })
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-ready:
		timer.Stop()
	}
	workers.Go(func() { stop(p.maintain(ctx, api, stream, settings)) })
	err = p.consume(ctx, api, subs, emit)
	stop(err)
	workers.Wait()
	// Allow a short final notification even after user cancellation.
	call, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	_, _ = api.NotifyClientTermination(p.sign(call), &pb.NotifyClientTerminationRequest{Group: p.resource(p.cfg.Group)})
	return context.Cause(ctx)
}

// Acknowledge the settings handshake locally. Ignore instructions to export
// metrics, send diagnostics, verify messages or contact other endpoints.
func readSettings(stream pb.MessagingService_TelemetryClient, ready chan struct{}) error {
	for {
		cmd, err := stream.Recv()
		if err != nil {
			return err
		}
		if st := cmd.GetStatus(); st != nil && st.GetCode() != pb.Code_CODE_UNSPECIFIED {
			if err := check(st, nil); err != nil {
				return err
			}
		}
		if cmd.GetReconnectEndpointsCommand() != nil {
			return io.EOF
		}
		if ready != nil && cmd.GetSettings() != nil {
			close(ready)
			ready = nil
		}
	}
}

func (p *proxy) maintain(ctx context.Context, api pb.MessagingServiceClient, stream pb.MessagingService_TelemetryClient, settings *pb.TelemetryCommand) error {
	heartbeat := time.NewTicker(10 * time.Second)
	syncSettings := time.NewTicker(5 * time.Minute)
	defer heartbeat.Stop()
	defer syncSettings.Stop()
	for {
		call, cancel := context.WithTimeout(ctx, requestTimeout)
		response, err := api.Heartbeat(p.sign(call), &pb.HeartbeatRequest{Group: p.resource(p.cfg.Group), ClientType: pb.ClientType_SIMPLE_CONSUMER})
		cancel()
		if err := check(response.GetStatus(), err); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-heartbeat.C:
		case <-syncSettings.C:
			if err := stream.Send(settings); err != nil {
				return err
			}
		}
	}
}

func (p *proxy) consume(ctx context.Context, api pb.MessagingServiceClient, subs []*subscription, emit func(Event)) error {
	connected := Event{Kind: "status", State: "live", Detail: "Listening with the dedicated consumer group."}
	emit(connected)
	retrying := false
	for i := 0; ctx.Err() == nil; i = (i + 1) % len(subs) {
		sub := subs[i]
		if err := sub.update(ctx, p, api); err != nil {
			return err
		}
		queue := sub.queues[sub.next%len(sub.queues)]
		sub.next = (sub.next + 1) % len(sub.queues)
		messages, err := p.receive(ctx, api, sub.entry, queue)
		if err != nil {
			return err
		}
		if retrying {
			emit(connected)
			retrying = false
		}
		if len(messages) == 0 {
			wait(ctx, 100*time.Millisecond)
		}
		for _, msg := range messages {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			emit(messageEvent(msg))
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			if err := p.ack(ctx, api, msg); err != nil {
				if _, permanent := failure(err); permanent {
					return err
				}
				emit(Event{Kind: "status", State: "retrying", Detail: "Acknowledgment failed. This message may be delivered again."})
				retrying = true
			}
		}
	}
	return context.Cause(ctx)
}

func (p *proxy) receive(ctx context.Context, api pb.MessagingServiceClient, entry *pb.SubscriptionEntry, q *pb.MessageQueue) ([]*pb.Message, error) {
	call, cancel := context.WithTimeout(ctx, requestTimeout+longPoll)
	defer cancel()
	stream, err := api.ReceiveMessage(p.sign(call), &pb.ReceiveMessageRequest{
		Group: p.resource(p.cfg.Group), MessageQueue: q, FilterExpression: entry.Expression,
		BatchSize: batchSize, InvisibleDuration: durationpb.New(time.Minute), LongPollingTimeout: durationpb.New(longPoll),
	})
	if err != nil {
		return nil, err
	}
	var messages []*pb.Message
	var st *pb.Status
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if resp.GetStatus() != nil {
			st = resp.GetStatus()
			if st.GetCode() != pb.Code_OK && st.GetCode() != pb.Code_MESSAGE_NOT_FOUND {
				return nil, check(st, nil)
			}
		}
		if msg := resp.GetMessage(); msg != nil {
			props := msg.GetSystemProperties()
			tag := entry.Expression.Expression
			if !sameTopic(msg.GetTopic(), entry.Topic) || (tag != "*" && tag != props.GetTag()) ||
				props.GetMessageId() == "" || props.GetReceiptHandle() == "" || len(messages) >= batchSize {
				return nil, status.Error(codes.FailedPrecondition, "unexpected delivery")
			}
			messages = append(messages, msg)
		}
	}
	if st.GetCode() == pb.Code_MESSAGE_NOT_FOUND && len(messages) == 0 {
		return nil, nil
	}
	return messages, check(st, nil)
}

func (p *proxy) ack(ctx context.Context, api pb.MessagingServiceClient, msg *pb.Message) error {
	props := msg.GetSystemProperties()
	req := &pb.AckMessageRequest{Group: p.resource(p.cfg.Group), Topic: p.resource(msg.Topic.Name),
		Entries: []*pb.AckMessageEntry{{MessageId: props.GetMessageId(), ReceiptHandle: props.GetReceiptHandle()}},
	}
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			wait(ctx, 250*time.Millisecond<<(attempt-1))
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		call, cancel := context.WithTimeout(ctx, 3*time.Second)
		resp, rpcErr := api.AckMessage(p.sign(call), req)
		cancel()
		err = check(resp.GetStatus(), rpcErr)
		for _, entry := range resp.GetEntries() {
			if cause := check(entry.GetStatus(), nil); cause != nil {
				err = cause
				break
			}
		}
		if err == nil {
			return nil
		}
		if _, permanent := failure(err); permanent {
			break
		}
	}
	return err
}
