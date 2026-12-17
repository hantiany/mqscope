//go:build darwin || linux

package mqtap

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startListener(t *testing.T) (string, <-chan Message, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	paths := make(chan string, 1)
	messages := make(chan Message, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := Listen(ctx, func(p string) { paths <- p }, func(m Message) { messages <- m })
		if err != nil {
			t.Errorf("Listen: %v", err)
		}
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("listener did not stop")
		}
	}
	t.Cleanup(stop)
	select {
	case path := <-paths:
		t.Setenv(envKey, path)
		return path, messages, stop
	case <-done:
		t.Fatal("listener exited before becoming ready")
	case <-time.After(2 * time.Second):
		t.Fatal("listener did not become ready")
	}
	return "", nil, nil
}

func nextMessage(t *testing.T, messages <-chan Message) Message {
	t.Helper()
	select {
	case m := <-messages:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("no preview received")
	}
	return Message{}
}

func TestRoundTrip(t *testing.T) {
	path, messages, stop := startListener(t)
	if !filepath.IsAbs(path) || !owned(path, os.ModeSocket|0600) || !owned(filepath.Dir(path), os.ModeDir|0700) {
		t.Fatal("incorrect socket path or permissions")
	}
	body := []byte{0xff, 0, 0x80, 1}
	Observe("orders.created", "abc", "web", "order-42", body)
	clear(body)
	m := nextMessage(t, messages)
	if m.Topic != "orders.created" || m.ID != "abc" || m.Tag != "web" || m.Keys != "order-42" ||
		!bytes.Equal(m.Body, []byte{0xff, 0, 0x80, 1}) || m.Truncated {
		t.Fatalf("unexpected preview: %+v", m)
	}
	Observe("arbitrary.topic", "", "", "", []byte(strings.Repeat("文", 30000)))
	if m := nextMessage(t, messages); m.Topic != "arbitrary.topic" || !m.Truncated || len(m.Body) != 65535 {
		t.Fatal("wrong UTF-8 truncation")
	}
	// JSON escaping must still fit the wire size limit.
	field := strings.Repeat("&", maxField)
	Observe(field, field, field, field, make([]byte, maxBody))
	if m := nextMessage(t, messages); m.Topic != field || m.Truncated || len(m.Body) != maxBody {
		t.Fatal("largest valid message was not delivered intact")
	}
	stop()
	if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("listener directory was not cleaned up")
	}
	Observe("orders.notifications", "", "", "", []byte("offline"))
}

func TestDisabledAndMalformed(t *testing.T) {
	path, messages, _ := startListener(t)
	t.Setenv(envKey, "")
	Observe("jobs", "disabled", "", "", nil)
	t.Setenv(envKey, path)
	oversize, err := json.Marshal(Message{Topic: "jobs", Body: make([]byte, maxBody+1)})
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range [][]byte{
		[]byte("invalid JSON"),
		[]byte("{}"),
		[]byte(`{"Topic":"jobs"}{}`),
		oversize,
		append([]byte(`{"Topic":"jobs"}`), bytes.Repeat([]byte(" "), maxFrame)...),
	} {
		c, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetWriteDeadline(time.Now().Add(time.Second))
		_, _ = c.Write(frame)
		_ = c.Close()
	}
	Observe("jobs", "accepted", "", "", nil)
	if m := nextMessage(t, messages); m.ID != "accepted" {
		t.Fatalf("unexpected message %q", m.ID)
	}
}

func TestReplacedSocket(t *testing.T) {
	path, _, stop := startListener(t)
	dir := filepath.Dir(path)
	moved := filepath.Join(dir, "moved")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	defer os.Remove(moved)
	if err := os.Symlink(moved, path); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	stop()
	if target, err := os.Readlink(path); err != nil || target != moved {
		t.Fatal("cleanup removed the replacement symlink")
	}
}

func TestSenderRejectsWrongPID(t *testing.T) {
	dir, err := os.MkdirTemp(os.TempDir(), dirPrefix)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, socketName(os.Getpid()+1))
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envKey, path)
	Observe("jobs", "", "", "", []byte("private"))
	_ = ln.SetDeadline(time.Now().Add(time.Second))
	c, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	var b [1]byte
	if n, err := c.Read(b[:]); n != 0 || err != io.EOF {
		t.Fatal("sender disclosed data to an unrelated process")
	}
}

func TestCancellationAndCallbacks(t *testing.T) {
	never := func(string) { t.Error("unexpected callback") }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Listen(ctx, never, func(Message) { t.Fatal("unexpected message") }); err != nil {
		t.Fatal(err)
	}
	if err := Listen(t.Context(), never, nil); err == nil {
		t.Fatal("missing callback was accepted")
	}
}

func TestConcurrentCopies(t *testing.T) {
	_, messages, _ := startListener(t)
	const count = 4
	for i := range count {
		go func() {
			body := bytes.Repeat([]byte{byte(i)}, 64)
			Observe("orders.created", "", "", "", body)
			clear(body)
		}()
	}
	var seen [count]bool
	for range count {
		m := nextMessage(t, messages)
		if len(m.Body) != 64 || int(m.Body[0]) >= count || seen[m.Body[0]] ||
			!bytes.Equal(m.Body, bytes.Repeat(m.Body[:1], 64)) {
			t.Fatal("duplicate or corrupted message")
		}
		seen[m.Body[0]] = true
	}
}
