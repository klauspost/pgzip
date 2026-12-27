package pgzip

import (
	"bytes"
	"io"
	"testing"
	"time"
)

// SetConcurrency replaces the results channel that the output goroutine
// started by the first Write is listening on, so calling it after writing
// has started must be rejected, as the zlib Writer already does. Before
// this was checked, the call succeeded and the next Flush or Close waited
// forever for a block nobody would ever write out.
func TestWriterSetConcurrencyAfterWrite(t *testing.T) {
	data := bytes.Repeat([]byte("hello pgzip "), 10000)

	for _, tc := range []struct {
		name  string
		start func(w *Writer) error
	}{
		{"after Write", func(w *Writer) error {
			_, err := w.Write(data)
			return err
		}},
		{"after Flush", func(w *Writer) error {
			if _, err := w.Write(data); err != nil {
				return err
			}
			return w.Flush()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := NewWriter(&buf)
			if err := w.SetConcurrency(32<<10, 2); err != nil {
				t.Fatalf("SetConcurrency before Write: %v", err)
			}
			if err := tc.start(w); err != nil {
				t.Fatalf("starting the writer: %v", err)
			}
			if err := w.SetConcurrency(64<<10, 4); err == nil {
				t.Fatal("SetConcurrency after writing started: got nil error, want an error")
			}
			// The rejected call must not disturb the stream: Close has to
			// finish and produce everything that was written.
			done := make(chan error, 1)
			go func() { done <- w.Close() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Close: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("Close did not return")
			}
			r, err := NewReader(bytes.NewReader(buf.Bytes()))
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("reading back: %v", err)
			}
			if !bytes.Equal(got, data) {
				t.Fatalf("round trip: got %d bytes, want %d", len(got), len(data))
			}
			// After Reset the writer has not started, so setting the
			// concurrency is allowed again.
			var buf2 bytes.Buffer
			w.Reset(&buf2)
			if err := w.SetConcurrency(64<<10, 4); err != nil {
				t.Fatalf("SetConcurrency after Reset: %v", err)
			}
			if _, err := w.Write(data); err != nil {
				t.Fatalf("Write after Reset: %v", err)
			}
			if err := w.Close(); err != nil {
				t.Fatalf("Close after Reset: %v", err)
			}
		})
	}
}
