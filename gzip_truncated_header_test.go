package pgzip

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// A concatenated member whose optional header fields are cut off must not be
// mistaken for a clean end of the stream: that silently drops the truncated
// member. compress/gzip reports io.ErrUnexpectedEOF here.
func TestReaderTruncatedHeaderFieldsNotSilentlyAccepted(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	if _, err := w.Write([]byte("first member")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Second member: complete 10-byte fixed header with FNAME set, then a
	// name that ends at EOF without its NUL terminator.
	second := []byte{0x1f, 0x8b, 8, 0x08, 0, 0, 0, 0, 0, 255, 'n', 'a'}
	stream := append(append([]byte(nil), buf.Bytes()...), second...)

	r, err := NewReader(bytes.NewReader(stream))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	_, err = io.ReadAll(r)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("ReadAll of truncated second member = %v, want io.ErrUnexpectedEOF", err)
	}
}

// The same truncation in the first member's header must not be reported as a
// clean io.EOF either.
func TestReaderTruncatedFirstHeaderIsUnexpectedEOF(t *testing.T) {
	stream := []byte{0x1f, 0x8b, 8, 0x10, 0, 0, 0, 0, 0, 255, 'c', 'o'} // FCOMMENT, no NUL
	_, err := NewReader(bytes.NewReader(stream))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("NewReader of truncated header = %v, want io.ErrUnexpectedEOF", err)
	}
}
