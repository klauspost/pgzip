package pgzip

import (
	"bytes"
	"io"
	"testing"
	"time"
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

// WriteTo after Close must report the stored error instead of indexing the
// block buffer that Close released, and must not start a second read-ahead
// goroutine on a closed reader.
func TestReaderWriteToAfterClose(t *testing.T) {
	payload := make([]byte, 64<<10)
	for i := range payload {
		payload[i] = byte(i * 7)
	}
	var buf bytes.Buffer
	w := NewWriter(&buf)
	if _, err := w.Write(payload); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	// Small blocks, so the read-ahead goroutine is still running when Close
	// lands. A payload that fits in one block reaches EOF before Close and
	// never leaves a partially consumed block behind.
	r, err := NewReaderN(bytes.NewReader(buf.Bytes()), 1024, 4)
	if err != nil {
		t.Fatalf("NewReaderN: %v", err)
	}
	if _, err := io.ReadFull(r, make([]byte, 100)); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// The shape from the review: io.Copy must return an error, not panic on
	// the cleared block buffer and not spin.
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, r)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("WriteTo after Close = nil; want an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WriteTo after Close did not return")
	}

	// The sticky error has to win over the read-ahead start, or a closed
	// reader grows a worker nobody will ever stop.
	if r.readAheadStarted.Load() {
		t.Fatal("WriteTo after Close started a new read-ahead goroutine on a closed reader")
	}
}
