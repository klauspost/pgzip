package pgzip

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type shortCallWriter struct {
	buf   bytes.Buffer
	calls int
	short int
}

func (w *shortCallWriter) Write(p []byte) (int, error) {
	call := w.calls
	w.calls++
	if call == w.short && len(p) > 0 {
		n := len(p) - 1
		w.buf.Write(p[:n])
		return n, nil
	}
	return w.buf.Write(p)
}

func TestWriterHeaderShortWrite(t *testing.T) {
	// Every header field is written by the first Write: the 10-byte header,
	// then the Extra length and data, the Name and the Comment. Short-write
	// each of those calls in turn and require both io.ErrShortWrite and a
	// zero count, since no payload byte was consumed.
	for short := 0; short <= 3; short++ {
		w := NewWriter(&shortCallWriter{short: short})
		w.Extra = []byte("extra")
		w.Name = "name"
		w.Comment = "comment"
		n, err := w.Write([]byte("payload"))
		if !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short call %d: Write: got %v, want io.ErrShortWrite", short, err)
		}
		if n != 0 {
			t.Fatalf("short call %d: Write returned n=%d, want 0", short, n)
		}
		if _, err := w.Write([]byte("more")); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short call %d: second Write: got %v, want the sticky io.ErrShortWrite", short, err)
		}
	}
}
