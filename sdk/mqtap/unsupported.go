//go:build !darwin && !linux

package mqtap

import (
	"context"
	"errors"
	"fmt"
	"runtime"
)

const supported = false

func send(string, Message) {}

func listen(context.Context, func(string), func(Message)) error {
	return fmt.Errorf("mqtap: local previews require macOS or Linux (%s): %w", runtime.GOOS, errors.ErrUnsupported)
}
