package main

import (
	"context"
	"github.com/hantiany/mqscope/internal/driver"
	"testing"
	"time"
)

func TestGuardAndIsolation(t *testing.T) {
	a := &App{}
	cfg := driver.Config{Group: "MQSCOPE_DEMO", Endpoint: "localhost:8081", Subscriptions: []driver.Subscription{{Topic: "orders"}}}
	if _, err := a.Start("live", cfg, false); err == nil {
		t.Fatal("missing ACK consent was accepted")
	}
	if _, err := a.Start("watch", cfg, false); err == nil {
		t.Fatal("watch must not use a group")
	}
	first, err := a.Start("tap", driver.Config{}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	second, err := a.Start("tap", driver.Config{}, false)
	if err != nil || second == first || len(a.Poll(first)) > 0 {
		t.Fatal("session isolation", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for len(a.Poll(second)) == 0 {
		if ctx.Err() != nil {
			t.Fatal("expected status")
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.Stop()
	if a.current != nil || len(a.Poll(second)) != 0 {
		t.Fatal("stopped connection retained")
	}
}
