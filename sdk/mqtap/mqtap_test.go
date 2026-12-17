package mqtap

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSnapshotBounds(t *testing.T) {
	large := strings.Repeat("文", maxField)
	body := []byte(strings.Repeat("文", maxBody))
	m := snapshot(large, large, large, large, body)
	if !m.Valid() || !m.Truncated {
		t.Fatal("expected a valid, truncated preview")
	}
	for _, field := range []string{m.Topic, m.ID, m.Tag, m.Keys} {
		if field != large[:maxField-1] {
			t.Fatal("field split a UTF-8 rune or lost extra bytes")
		}
	}
	if len(m.Body) != maxBody-1 || !utf8.Valid(m.Body) || !bytes.Equal(m.Body, body[:maxBody-1]) {
		t.Fatal("unexpected text truncation")
	}

	binary := bytes.Repeat([]byte{0x80}, maxBody+1)
	m = snapshot("jobs", "", "", "", binary)
	if !m.Valid() || !m.Truncated || !bytes.Equal(m.Body, binary[:maxBody]) {
		t.Fatal("lost bytes from a binary prefix")
	}
	m = snapshot(strings.Repeat("a", maxField), "", "", "", binary[:maxBody])
	clear(binary)
	if m.Truncated || !m.Valid() || m.Body[0] != 0x80 {
		t.Fatal("exactly fitting preview should be copied intact")
	}
}

func TestMessageValid(t *testing.T) {
	large := strings.Repeat("x", maxField+1)
	invalid := []Message{
		{},
		{Topic: large},
		{Topic: "t", ID: large},
		{Topic: "t", Tag: large},
		{Topic: "t", Keys: large},
		{Topic: "t", ID: "\xff"},
		{Topic: "t", Body: make([]byte, maxBody+1)},
	}
	for i, m := range invalid {
		if m.Valid() {
			t.Errorf("invalid message %d was accepted", i)
		}
	}
}
