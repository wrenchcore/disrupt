// Tests of the LZ4LW decoder. No game data is checked in, so the streams are built by hand from the layout in
// lz4lw.go: they guard the decoder against changes, but agreement with the game rests on disrupt-bigfile's port.
//
// The cases cover a match that overlaps its own output with the in-place tail copied after it; a two-byte header,
// literal and match lengths long enough to need extra bytes, and an offset carrying the extra byte; and corrupt
// streams that must fail: longer than their output, an offset of 0 or before the start, literals past the end, and a
// header that never ends.

package compress

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// lsic writes n as LZ4's extra length: 0xFF bytes while 255 or more is left, then the rest.
func lsic(n int) []byte {
	out := bytes.Repeat([]byte{0xFF}, n/255)
	return append(out, byte(n%255))
}

func TestLZ4LWDecodesMatchesAndTheTailInPlace(t *testing.T) {
	// One header byte, then 4 literals and a 12-byte match 4 bytes back; "XY" is the tail the game leaves in place.
	in := []byte{0x00, 0x48, 'a', 'b', 'c', 'd', 0x04, 0x00, 'X', 'Y'}
	got, err := DecodeLZ4LW(in, 18)
	if err != nil || string(got) != "abcdabcdabcdabcdXY" {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestLZ4LWReadsLongLengthsAndTheExtraOffsetByte(t *testing.T) {
	literals := make([]byte, 65536)
	for i := range literals {
		literals[i] = byte(i * 7)
	}
	// A two-byte header. Literal and match lengths of 15 and more go on in extra bytes; an offset of 0xE000 or more
	// carries a byte of 8 KiB units: 0xE000 + 1*8192 reaches the first literal. The match is long enough for the
	// input to stay smaller than the output, as the game's in-place decoding needs.
	const match = 1000
	in := []byte{0x80, 0x00, 0xFF}
	in = append(in, lsic(len(literals)-15)...)
	in = append(in, literals...)
	in = binary.LittleEndian.AppendUint16(in, 0xE000)
	in = append(in, 1)
	in = append(in, lsic(match-15-4)...)
	want := append(bytes.Clone(literals), literals[:match]...)
	got, err := DecodeLZ4LW(in, len(want))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("decoded %d bytes, %v; want %d", len(got), err, len(want))
	}
}

func TestLZ4LWRejectsCorruptData(t *testing.T) {
	for name, c := range map[string]struct {
		in   []byte
		size int
	}{
		"larger than its output":  {[]byte{0x00, 0x10, 'a', 1, 0}, 2},
		"offset of 0":             {[]byte{0x00, 0x10, 'a', 0, 0}, 5},
		"offset before the start": {[]byte{0x00, 0x10, 'a', 2, 0}, 5},
		"literals past the end":   {[]byte{0x00, 0x50, 'a'}, 20},
		"no header end":           {[]byte{0x80, 0x80, 0x80, 0x80}, 20},
	} {
		if got, err := DecodeLZ4LW(c.in, c.size); err == nil {
			t.Errorf("%s: decoded %q", name, got)
		}
	}
}
