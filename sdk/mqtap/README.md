# Local message previews for Go

`mqtap` lets an application show a copy of a message in MQScope at a point you choose, such as a consumer callback. The application keeps control of delivery, retries and acknowledgments. The package opens no broker connections and requires no broker credentials.

The SDK uses Go 1.26 or later and works with `CGO_ENABLED=0`. Local previews run on macOS and Linux. On Windows and other unsupported platforms, `Observe` does nothing and `Listen` returns an error matching `errors.ErrUnsupported`.

## Try it locally

From the repository root, run the [sample](../../examples/tap/main.go) with no viewer open.

```sh
MQSCOPE_TAP='' go run ./examples/tap
```

The example creates a private listener, prints two synthetic events and exits.

```text
orders.created evt-1 {"orderId":"order-1000","items":2}
orders.notifications evt-2 {"orderId":"order-1000","channel":"email"}
```

To see the same events in MQScope, start a local tap in the viewer. Copy the absolute socket path it displays and substitute it in this command.

```sh
MQSCOPE_TAP='/path/from/the/viewer' go run ./examples/tap
```

This sends one sample per second until you press Ctrl+C. Each listener gets a new path, so update the command when you restart the viewer. Setting the variable on a single command keeps it out of other applications.

## Instrument your application

In an application that depends on the `github.com/hantiany/mqscope` module, import the SDK and call `Observe` with the fields you want to preview.

```go
import "github.com/hantiany/mqscope/sdk/mqtap"

func previewOrder(id, orderKey string, redactedBody []byte) {
    mqtap.Observe("orders.created", id, "web", orderKey, redactedBody)
}
```

Call this helper from your existing handler, then launch the application with `MQSCOPE_TAP` set to the viewer’s path. No other variables are required. Leave it unset or empty to disable previews. Any nonempty topic is accepted, so apply any topic filters and remove secrets or personal data **before** calling `Observe`.

- The sender copies a bounded snapshot before returning. You can reuse the body buffer immediately.
- The topic, ID, tag and keys each fit in 1,024 bytes of UTF-8 text. The body can contain up to 64 KiB of arbitrary bytes. A shortened field sets `Message.Truncated`. Clipping preserves UTF-8 character boundaries for text, but a clipped JSON document can be incomplete.
- At most eight sends are in flight per process. Busy, disconnected or exiting senders can lose samples, and concurrent sends can arrive out of order. Keep normal processing independent of the preview.

## Receive samples in another Go program

```go
import (
    "context"
    "fmt"

    "github.com/hantiany/mqscope/sdk/mqtap"
)

func listen(ctx context.Context) error {
    return mqtap.Listen(ctx, func(path string) {
        fmt.Println("Socket path", path)
    }, func(m mqtap.Message) {
        fmt.Printf("topic=%q id=%q bytes=%d truncated=%t\n",
            m.Topic, m.ID, len(m.Body), m.Truncated)
    })
}
```

`Listen` invokes both callbacks serially. Keep them short so the next sample can be read promptly. Each received body belongs to the receiver. Cancel the context to close the listener and clean up its socket. Normal cancellation returns `nil`.

## Local access and troubleshooting

The sender and viewer must share the same machine, user account, socket path and view of the listener’s process ID. The listener creates a Unix socket with mode `0600` inside a private `0700` directory. Both endpoints check the peer’s user ID. The sender also checks the listener’s process ID against the socket filename. Other processes running under your account can submit messages, so treat preview content as untrusted input.

If no samples arrive, check that you passed the current absolute path exactly, without a symlink or a relative path. If the operating system rejects a long socket name, start the viewer with a shorter absolute `TMPDIR`. An unavailable viewer never interrupts the application’s normal message handling.
