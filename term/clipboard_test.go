package term

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestClipboardSequences(t *testing.T) {
	t.Parallel()

	text := "hello, Pulse 🚀\nline 2"
	got := ClipboardWriteSeq(text)
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
	if got != want {
		t.Fatalf("ClipboardWriteSeq() = %q, want %q", got, want)
	}

	if got := ClipboardWriteSeq(""); got != "\x1b]52;c;\x07" {
		t.Fatalf("ClipboardWriteSeq(\"\") = %q, want %q", got, "\x1b]52;c;\x07")
	}

	if got := ClipboardClearSeq(); got != "\x1b]52;c;\x07" {
		t.Fatalf("ClipboardClearSeq() = %q, want %q", got, "\x1b]52;c;\x07")
	}
}

func TestWriteClipboard(t *testing.T) {
	t.Parallel()

	t.Run("writes OSC 52 when not dumb", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		err := WriteClipboard(&buf, Caps{IsTTY: true}, "copied text")
		if err != nil {
			t.Fatalf("WriteClipboard error: %v", err)
		}
		if got, want := buf.String(), ClipboardWriteSeq("copied text"); got != want {
			t.Fatalf("wrote %q, want %q", got, want)
		}
	})

	t.Run("no-op when Caps.Dumb is true", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		err := WriteClipboard(&buf, Caps{Dumb: true}, "copied text")
		if err != nil {
			t.Fatalf("WriteClipboard on dumb terminal error: %v", err)
		}
		if buf.Len() != 0 {
			t.Fatalf("expected no bytes written on dumb terminal, got %q", buf.String())
		}
	})

	t.Run("nil writer errors when not dumb", func(t *testing.T) {
		t.Parallel()
		if err := WriteClipboard(nil, Caps{IsTTY: true}, "x"); err == nil {
			t.Fatal("expected error for nil writer")
		}
		if err := WriteClipboard(nil, Caps{Dumb: true}, "x"); err != nil {
			t.Fatalf("expected nil on dumb terminal even with nil writer, got %v", err)
		}
	})
}
