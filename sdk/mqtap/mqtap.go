// Package mqtap copies messages from a Go application to a local MQScope
// viewer. It does not subscribe to topics, acknowledge messages, or connect
// to a broker. The application decides which calls to [Observe] to make.
//
// To opt in, start a viewer with [Listen] and set MQSCOPE_TAP in the sending
// process to the exact path reported by the viewer. Both processes must run
// under the same user account on macOS or Linux.
package mqtap

import (
	"bytes"
	"context"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	envKey   = "MQSCOPE_TAP"
	maxBody  = 64 << 10
	maxField = 1024
)

// Message is one preview. Body holds the original bytes, including binary
// data. Truncated reports that at least one field was shortened. There is no
// sequence number or delivery guarantee.
type Message struct {
	Topic     string
	ID        string
	Tag       string
	Keys      string
	Body      []byte
	Truncated bool
}

// Valid reports whether m fits the preview format. The topic is required.
// Each metadata field must contain at most 1,024 bytes of UTF-8 text, and
// the body is limited to 64 KiB.
func (m Message) Valid() bool {
	if m.Topic == "" || len(m.Body) > maxBody {
		return false
	}
	for _, s := range []string{m.Topic, m.ID, m.Tag, m.Keys} {
		if len(s) > maxField || !utf8.ValidString(s) {
			return false
		}
	}
	return true
}

// Limit the number of message copies and goroutines held by a busy producer.
var pending = make(chan struct{}, 8)

// Observe makes a best-effort asynchronous copy for the current MQSCOPE_TAP
// socket. It is safe to call concurrently and the caller may reuse body as
// soon as Observe returns. Unset MQSCOPE_TAP to disable copying.
//
// Observe drops samples if the viewer is unavailable, the sender is busy,
// the topic is empty or metadata contains invalid UTF-8. Long fields are
// shortened to fit [Message.Valid]. Redact sensitive data before calling.
func Observe(topic, id, tag, keys string, body []byte) {
	path := os.Getenv(envKey)
	if !supported || path == "" || topic == "" {
		return
	}
	select {
	case pending <- struct{}{}:
	default:
		return
	}
	m := snapshot(topic, id, tag, keys, body)
	go func() {
		defer func() { <-pending }()
		if m.Valid() {
			send(path, m)
		}
	}()
}

func snapshot(topic, id, tag, keys string, body []byte) Message {
	var m Message
	clip := func(s string) string {
		if len(s) > maxField {
			m.Truncated = true
			n := maxField
			for n > 0 && !utf8.RuneStart(s[n]) {
				n--
			}
			s = s[:n]
		}
		return strings.Clone(s)
	}
	m.Topic, m.ID, m.Tag, m.Keys = clip(topic), clip(id), clip(tag), clip(keys)
	if len(body) > maxBody {
		m.Truncated = true
		n := maxBody
		// Back up only if a complete UTF-8 rune crosses the boundary.
		// An arbitrary binary suffix may contain continuation bytes.
		for i := n - 1; i > n-utf8.UTFMax; i-- {
			if utf8.RuneStart(body[i]) {
				if _, size := utf8.DecodeRune(body[i:]); i+size > n {
					n = i
				}
				break
			}
		}
		body = body[:n]
	}
	m.Body = bytes.Clone(body)
	return m
}

// Listen creates a private local socket, calls ready once with its absolute
// path and calls emit for each accepted sample. Both callbacks are required.
// They run serially on the calling goroutine and should return promptly.
// The receiver owns the messages and may retain their bodies.
//
// Listen blocks until ctx is canceled or the listener fails. Cancellation
// returns nil. On unsupported platforms the error wraps [errors.ErrUnsupported].
// Malformed or incomplete messages are ignored.
func Listen(ctx context.Context, ready func(path string), emit func(Message)) error {
	return listen(ctx, ready, emit)
}
