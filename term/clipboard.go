package term

import (
	"encoding/base64"
	"errors"
	"io"
)

const (
	osc52Prefix = "\x1b]52;c;"
	osc52Suffix = "\x07"
)

// ClipboardWriteSeq encodes text as an OSC 52 clipboard write escape sequence
// targeting the system clipboard ("c"), terminated by BEL (\x07).
func ClipboardWriteSeq(text string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	return osc52Prefix + encoded + osc52Suffix
}

// ClipboardClearSeq returns the OSC 52 escape sequence that clears the system
// clipboard ("c").
func ClipboardClearSeq() string {
	return osc52Prefix + osc52Suffix
}

// WriteClipboard writes text to the terminal clipboard via OSC 52.
// It is a no-op when caps.Dumb is true.
func WriteClipboard(w io.Writer, caps Caps, text string) error {
	if caps.Dumb {
		return nil
	}
	if w == nil {
		return errors.New("term: nil writer")
	}
	_, err := io.WriteString(w, ClipboardWriteSeq(text))
	return err
}
