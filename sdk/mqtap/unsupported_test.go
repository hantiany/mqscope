//go:build !darwin && !linux

package mqtap

import (
	"errors"
	"testing"
)

func TestUnsupported(t *testing.T) {
	t.Setenv(envKey, "unused")
	Observe("jobs", "", "", "", nil)
	if err := Listen(t.Context(), nil, nil); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Listen error = %v, want unsupported", err)
	}
}
