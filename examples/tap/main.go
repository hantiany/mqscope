// Command tap previews two synthetic order events locally. If MQSCOPE_TAP
// points to a running MQScope viewer, it streams samples there until Ctrl+C.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"time"

	"github.com/hantiany/mqscope/sdk/mqtap"
)

func main() {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		log.Fatal("Local previews require macOS or Linux.")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if os.Getenv("MQSCOPE_TAP") == "" {
		if err := preview(ctx); err != nil {
			log.Fatal(err)
		}
		return
	}
	fmt.Println("Sending sample events to MQSCOPE_TAP. Press Ctrl+C to stop.")
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for i := 0; ; i++ {
		sample(i)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func sample(i int) {
	key := fmt.Sprintf("order-%d", 1000+i/2)
	id := fmt.Sprintf("evt-%d", i+1)
	if i%2 == 0 {
		body := fmt.Sprintf(`{"orderId":%q,"items":2}`, key)
		mqtap.Observe("orders.created", id, "web", key, []byte(body))
		return
	}
	body := fmt.Sprintf(`{"orderId":%q,"channel":"email"}`, key)
	mqtap.Observe("orders.notifications", id, "receipt", key, []byte(body))
}

// Wait for each callback before sending the next sample. Observe is asynchronous,
// so exiting immediately after the second call could lose the final event.
func preview(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	var setupErr error
	received := 0
	err := mqtap.Listen(ctx, func(path string) {
		setupErr = os.Setenv("MQSCOPE_TAP", path)
		if setupErr != nil {
			cancel()
			return
		}
		sample(0)
	}, func(m mqtap.Message) {
		fmt.Printf("%s %s %s\n", m.Topic, m.ID, m.Body)
		received++
		if received == 2 {
			cancel()
			return
		}
		sample(1)
	})
	if err != nil {
		return err
	}
	if setupErr != nil {
		return setupErr
	}
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("timed out after receiving %d of 2 samples", received)
	}
	return nil
}
