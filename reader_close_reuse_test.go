package pgzip

import (
	"bytes"
	"io"
	"testing"
)

func gzipTestData(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := NewWriter(&buf)
	if _, err := w.Write([]byte("hello, pgzip")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	return buf.Bytes()
}

// Close is documented to release the Reader's resources. Calling it a second
// time (for example from both an explicit Close and a deferred Close) must not
// panic.
func TestReaderCloseTwiceDoesNotPanic(t *testing.T) {
	r, err := NewReader(bytes.NewReader(gzipTestData(t)))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	// Start readahead so that a read-ahead goroutine and its close channel
	// exist, then close before the stream is drained.
	if _, err := io.ReadFull(r, make([]byte, 1)); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// Read after Close must report an error, not return (0, nil) forever (which
// makes io.Copy spin).
func TestReaderReadAfterClose(t *testing.T) {
	r, err := NewReader(bytes.NewReader(gzipTestData(t)))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	if _, err := io.ReadFull(r, make([]byte, 1)); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	n, err := r.Read(make([]byte, 8))
	if err == nil {
		t.Fatalf("Read after Close = %d, nil; want an error", n)
	}
}

// Reset is the documented way to reuse a Reader. Reusing it after Close is the
// natural pattern when a defer closes the current stream and the next stream
// is opened on the same Reader.
func TestReaderResetAfterClose(t *testing.T) {
	data := gzipTestData(t)
	r, err := NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	if _, err := io.ReadFull(r, make([]byte, 1)); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := r.Reset(bytes.NewReader(data)); err != nil {
		t.Fatalf("Reset after Close: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read after Reset: %v", err)
	}
	if string(got) != "hello, pgzip" {
		t.Fatalf("read after Reset = %q, want %q", got, "hello, pgzip")
	}
}
