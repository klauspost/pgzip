package pgzip

import (
	"bytes"
	stdflate "compress/flate"
	stdgzip "compress/gzip"
	"encoding/binary"
	"hash/crc32"
	"io"
	"testing"
)

// buildFHCRCStream builds a valid RFC 1952 member whose header carries all
// optional fields (FEXTRA, FNAME, FCOMMENT) and a valid FHCRC header checksum.
func buildFHCRCStream(t *testing.T, payload []byte) []byte {
	t.Helper()
	var deflated bytes.Buffer
	fw, err := stdflate.NewWriter(&deflated, stdflate.DefaultCompression)
	if err != nil {
		t.Fatalf("flate.NewWriter: %v", err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatalf("flate write: %v", err)
	}
	if err := fw.Close(); err != nil {
		t.Fatalf("flate close: %v", err)
	}

	var hdr bytes.Buffer
	hdr.Write([]byte{0x1f, 0x8b, 8, 0x1e}) // ID1 ID2 CM FLG: FEXTRA|FNAME|FCOMMENT|FHCRC
	hdr.Write([]byte{0, 0, 0, 0})          // MTIME
	hdr.WriteByte(0)                       // XFL
	hdr.WriteByte(255)                     // OS
	// FEXTRA
	hdr.Write([]byte{3, 0})
	hdr.WriteString("abc")
	// FNAME
	hdr.WriteString("name")
	hdr.WriteByte(0)
	// FCOMMENT
	hdr.WriteString("comment")
	hdr.WriteByte(0)
	// FHCRC: CRC-32 of all header bytes so far, low 16 bits.
	if err := binary.Write(&hdr, binary.LittleEndian, uint16(crc32.ChecksumIEEE(hdr.Bytes()))); err != nil {
		t.Fatalf("write fhcrc: %v", err)
	}

	out := append(hdr.Bytes(), deflated.Bytes()...)
	var trailer [8]byte
	binary.LittleEndian.PutUint32(trailer[0:4], crc32.ChecksumIEEE(payload))
	binary.LittleEndian.PutUint32(trailer[4:8], uint32(len(payload)))
	return append(out, trailer[:]...)
}

// A member with optional header fields and a valid FHCRC must be accepted.
func TestReaderAcceptsFHCRCWithOptionalFields(t *testing.T) {
	payload := []byte("hello, fhcrc")
	stream := buildFHCRCStream(t, payload)

	// Sanity check: the stream is valid for the standard library.
	stdr, err := stdgzip.NewReader(bytes.NewReader(stream))
	if err != nil {
		t.Fatalf("stdlib rejected the test stream: %v", err)
	}
	got, err := io.ReadAll(stdr)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("stdlib read = %q, %v; want %q, nil", got, err, payload)
	}

	r, err := NewReader(bytes.NewReader(stream))
	if err != nil {
		t.Fatalf("NewReader rejected a valid FHCRC stream: %v", err)
	}
	got, err = io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("ReadAll = %q, want %q", got, payload)
	}
}
