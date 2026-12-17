// Package driver observes a RocketMQ 5.x gRPC proxy or subscribes with a
// dedicated SimpleConsumer group. Each Run owns its connection and client ID.
package driver

import (
	"context"
	"errors"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config is a single connection profile. Omit both credentials for anonymous
// access. Credentials require TLS with a certificate trusted by the system.
type Config struct {
	Endpoint      string         `json:"endpoint"`
	Namespace     string         `json:"namespace"`
	Username      string         `json:"username"`
	Password      string         `json:"password"`
	Group         string         `json:"group"`
	Subscriptions []Subscription `json:"subscriptions"`
	TLS           bool           `json:"tls"`
}

// Subscription selects one topic. Empty Tag matches all tags in live mode.
// Queue offsets in watch mode always describe the entire topic.
type Subscription struct {
	Topic string `json:"topic"`
	Tag   string `json:"tag"`
}

// Event is a status update, a queue snapshot or a delivered message.
// At and Born are Unix milliseconds. A nil Delta means no comparable sample.
type Event struct {
	Kind      string `json:"kind"`
	State     string `json:"state,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Topic     string `json:"topic,omitempty"`
	ID        string `json:"id,omitempty"`
	Tag       string `json:"tag,omitempty"`
	Keys      string `json:"keys,omitempty"`
	Body      string `json:"body,omitempty"`
	At        int64  `json:"at,omitempty"`
	Born      int64  `json:"born,omitempty"`
	Attempt   int32  `json:"attempt,omitempty"`
	Routes    int    `json:"routes,omitempty"`
	Delta     *int64 `json:"delta,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

var (
	dnsLabel       = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	resourceName   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,127}$`)
	dedicatedGroup = regexp.MustCompile(`^MQSCOPE_[A-Za-z0-9_-]{1,119}$`)
	accessKey      = regexp.MustCompile(`^[!-~]+$`)
)

func validEndpoint(endpoint string) bool {
	host, port, err := net.SplitHostPort(endpoint)
	n, parseErr := strconv.ParseUint(port, 10, 16)
	if err != nil || parseErr != nil || n == 0 || len(host) > 253 ||
		net.JoinHostPort(host, port) != endpoint {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, label := range strings.Split(host, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// Validate checks a profile without performing network requests.
func Validate(cfg Config, mode string) error {
	switch mode {
	case "live":
		if !dedicatedGroup.MatchString(cfg.Group) {
			return errors.New("use a dedicated consumer group starting with MQSCOPE_ followed by letters, digits, underscores or hyphens")
		}
	case "watch":
		if cfg.Group != "" {
			return errors.New("watch mode requires an empty consumer group")
		}
	default:
		return errors.New("choose live or watch mode")
	}
	if !validEndpoint(cfg.Endpoint) {
		return errors.New("enter a single gRPC proxy endpoint as host:port")
	}
	if cfg.Namespace != "" && !resourceName.MatchString(cfg.Namespace) {
		return errors.New("enter a valid namespace or leave it blank")
	}
	if cfg.Username != "" || cfg.Password != "" {
		if !cfg.TLS {
			return errors.New("enable TLS before using credentials")
		}
		if !accessKey.MatchString(cfg.Username) || strings.ContainsAny(cfg.Username, ",/") ||
			strings.TrimSpace(cfg.Password) == "" || strings.ContainsAny(cfg.Password, "\r\n\x00") {
			return errors.New("enter a valid username and password or leave both blank")
		}
	}
	if len(cfg.Subscriptions) < 1 || len(cfg.Subscriptions) > 8 {
		return errors.New("select one to eight topics")
	}
	seen := make(map[string]bool)
	for _, s := range cfg.Subscriptions {
		if !resourceName.MatchString(s.Topic) || seen[s.Topic] {
			return errors.New("enter unique topic names using letters, digits, periods, underscores or hyphens")
		}
		if s.Tag != "" && !resourceName.MatchString(s.Tag) {
			return errors.New("enter a single tag or leave it blank for all tags")
		}
		seen[s.Topic] = true
	}
	return nil
}

// Run blocks until canceled or a permanent error occurs. The callback runs
// serially and should return promptly. Only live mode acknowledges messages,
// after emit returns. Cancel the context inside emit to prevent that ACK.
func Run(ctx context.Context, cfg Config, mode string, emit func(Event)) error {
	if err := Validate(cfg, mode); err != nil {
		return err
	}
	if emit == nil {
		return errors.New("an event handler is required")
	}
	if ctx.Err() != nil {
		return nil
	}
	cfg.Subscriptions = slices.Clone(cfg.Subscriptions)
	return run(ctx, cfg, mode, func(e Event) {
		if e.At == 0 {
			e.At = time.Now().UnixMilli()
		}
		if ctx.Err() == nil {
			emit(e)
		}
	})
}
