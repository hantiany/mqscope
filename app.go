package main

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hantiany/mqscope/internal/driver"
	"github.com/hantiany/mqscope/sdk/mqtap"
)

// App owns one bounded session. The generation protects against results
// returned by an in-flight Poll during a switch to another connection.
type App struct {
	mu      sync.Mutex
	seq     int
	current *session
}

type session struct {
	cancel context.CancelFunc
	done   chan struct{}
	events chan driver.Event
}

func (a *App) closeLocked() {
	if old := a.current; old != nil {
		old.cancel()
		<-old.done
		a.current = nil
	}
}

func (a *App) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeLocked()
}

func (a *App) Start(mode string, cfg driver.Config, acknowledge bool) (int, error) {
	if mode == "live" && !acknowledge {
		return 0, errors.New("dedicated group acknowledgement is required")
	}
	if mode != "tap" {
		if err := driver.Validate(cfg, mode); err != nil {
			return 0, err
		}
	} else {
		cfg = driver.Config{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeLocked()
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{cancel: cancel, done: make(chan struct{}), events: make(chan driver.Event, 64)}
	a.current = s
	a.seq++
	go s.run(ctx, mode, cfg)
	return a.seq, nil
}

func (s *session) run(ctx context.Context, mode string, cfg driver.Config) {
	defer close(s.done)
	emit := func(e driver.Event) {
		if e.At == 0 {
			e.At = time.Now().UnixMilli()
		}
		select {
		case s.events <- e:
		case <-ctx.Done():
		}
	}
	var err error
	if mode == "tap" {
		err = mqtap.Listen(ctx, func(path string) { emit(driver.Event{Kind: "status", State: "tap", Detail: path}) }, func(m mqtap.Message) {
			body := string(m.Body)
			if !utf8.Valid(m.Body) {
				body = "base64:" + base64.StdEncoding.EncodeToString(m.Body)
			}
			emit(driver.Event{Kind: "message", Topic: m.Topic, ID: m.ID, Tag: m.Tag, Keys: m.Keys, Body: body, Truncated: m.Truncated})
		})
	} else {
		err = driver.Run(ctx, cfg, mode, emit)
	}
	if err != nil && ctx.Err() == nil {
		emit(driver.Event{Kind: "status", State: "error", Detail: err.Error()})
	}
}

func (a *App) Poll(id int) []driver.Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id != a.seq || a.current == nil {
		return nil
	}
	var result []driver.Event
	for size := 0; len(result) < 40 && size < 512*1024; {
		select {
		case e := <-a.current.events:
			result = append(result, e)
			size += len(e.Body)
		default:
			return result
		}
	}
	return result
}
