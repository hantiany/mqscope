package driver

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	pb "github.com/apache/rocketmq-clients/golang/v5/protocol/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The watch path has no access to consumer, producer or admin operations.
type metadataReader interface {
	routeReader
	QueryOffset(context.Context, *pb.QueryOffsetRequest, ...grpc.CallOption) (*pb.QueryOffsetResponse, error)
}

type sampleState struct {
	last        map[string]int64
	unsupported string
}

func watch(ctx context.Context, p *proxy, api metadataReader, emit func(Event)) error {
	states := make([]sampleState, len(p.cfg.Subscriptions))
	previous := ""
	for ctx.Err() == nil {
		available, partial := 0, false
		for i, sub := range p.cfg.Subscriptions {
			call, cancel := context.WithTimeout(ctx, 12*time.Second)
			event := states[i].sample(call, p, api, sub.Topic)
			cancel()
			if ctx.Err() != nil {
				return nil
			}
			if event.Routes > 0 {
				available++
			}
			if event.State == "route" {
				partial = true
			}
			emit(event)
		}
		state, detail := "watch", "Watching queue end offsets. No consumer group is in use."
		switch {
		case available == 0:
			state, detail = "retrying", "No routes available. Check the latest results. Retrying in 15s."
		case available != len(states):
			detail = "Some topics are unavailable. Check the latest results."
		case partial:
			detail = "QueryOffset is unavailable for some topics. Showing verified routes only for those topics."
		}
		if previous != detail && ctx.Err() == nil {
			emit(Event{Kind: "status", State: state, Detail: detail})
			previous = detail
		}
		wait(ctx, 15*time.Second)
	}
	return nil
}

func (s *sampleState) sample(ctx context.Context, p *proxy, api metadataReader, topic string) Event {
	e := Event{Kind: "route", State: "failed", Topic: topic, At: time.Now().UnixMilli()}
	previous := s.last
	s.last = nil // a failed or partial sample must break the comparison
	r, err := p.lookup(ctx, api, topic)
	if err != nil {
		detail, _ := failure(err)
		e.Detail = "Route query failed. " + detail + "."
		return e
	}
	if r.count == 0 {
		e.Detail = "The proxy returned no queue routes."
		return e
	}
	e.Routes, e.State = r.count, "route"
	switch {
	case s.unsupported != "":
		e.Detail = s.unsupported
		return e
	case len(r.queues) == 0:
		e.Detail = "No readable leader queues found."
		return e
	case len(r.queues) > 64:
		e.Detail = "Offset sampling is limited to 64 readable leader queues per topic."
		return e
	}
	latest := make(map[string]int64, len(r.queues))
	for _, q := range r.queues {
		result, err := api.QueryOffset(p.sign(ctx), &pb.QueryOffsetRequest{MessageQueue: q, QueryOffsetPolicy: pb.QueryOffsetPolicy_END})
		if err = check(result.GetStatus(), err); err != nil {
			switch {
			case status.Code(err) == codes.Unimplemented || err == mqError(pb.Code_NOT_IMPLEMENTED) ||
				err == mqError(pb.Code_UNSUPPORTED) || err == mqError(pb.Code_VERSION_UNSUPPORTED):
				s.unsupported = "This proxy does not support QueryOffset. Some managed services expose routes only."
				e.Detail = s.unsupported
			case status.Code(err) == codes.PermissionDenied || err == mqError(pb.Code_FORBIDDEN):
				s.unsupported = "QueryOffset permission denied. Only route information is available."
				e.Detail = s.unsupported
			default:
				detail, _ := failure(err)
				e.Detail = "QueryOffset unavailable. " + detail + "."
			}
			return e
		}
		if result.GetOffset() < 0 {
			e.Detail = "QueryOffset returned an invalid end offset."
			return e
		}
		latest[queueKey(q)] = result.GetOffset()
	}
	s.last = latest
	e.Delta = delta(previous, latest)
	e.State, e.Detail = "baseline", "Recorded the initial end offsets for these queues."
	if e.Delta != nil {
		e.State, e.Detail = "delta", fmt.Sprintf("Total change in queue end offsets +%d", *e.Delta)
	}
	body, _ := json.Marshal(map[string]any{"topic": topic, "route_count": e.Routes, "sampled_queues": len(latest), "end_offset_delta": e.Delta, "end_offsets": latest})
	e.Body = string(body)
	return e
}

func delta(old, latest map[string]int64) *int64 {
	if len(latest) == 0 || len(old) != len(latest) {
		return nil
	}
	var change int64
	for id, v := range latest {
		prev, ok := old[id]
		if !ok || prev < 0 || prev > v || v-prev > math.MaxInt64-change {
			return nil
		}
		change += v - prev
	}
	return &change
}
