// Tests of the LZX decoder and of XMemCompress around it. No WD1 archive is checked in, so the LZX chunks are the
// test vectors of the lzxd crate 0.2.7 this decoder is ported from: an uncompressed block, and a verbatim block with
// E8 translation. Each must decode twice in a row with a reset between, as partitions are decoded. Chunks that end
// before their output is complete must fail.
//
// xmem frames chunks as an XMemCompress stream, so the tests can check a full 32 KiB partition followed by a short
// one, each decoded as a stream of its own, and that a bad magic, version, window size, partition size or a
// truncated partition is refused.

package compress

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

var (
	lzxUncompressedABC = []byte{0x00, 0x30, 0x30, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00,
		0x00, 0x00, 'a', 'b', 'c', 0x00}
	lzxE8 = append([]byte{0x5B, 0x80, 0x80, 0x8D, 0x00, 0x30, 0x80, 0x0A, 0x18, 0x00, 0x00, 0x00, 0x01, 0x00,
		0x00, 0x00, 0x05, 0x00, 0x00, 0x00}, "This file has an E8 byte to test E8 translation, X"+
		strings.Repeat("d", 96)+"\xE8\x7B\x00\x00\x00\xE8\x7B\x00\x00\x00"+strings.Repeat("d", 12)...)
	lzxE8Want = "This file has an E8 byte to test E8 translation, X" + strings.Repeat("d", 96) +
		"\xE8\xE9\xFF\xFF\xFF\xE8\xE4\xFF\xFF\xFF" + strings.Repeat("d", 12)
)

func TestLZXDecodesTheLzxdVectors(t *testing.T) {
	for _, c := range []struct {
		name  string
		chunk []byte
		want  string
	}{
		{"uncompressed block", lzxUncompressedABC, "abc"},
		{"verbatim block with E8 translation", lzxE8, lzxE8Want},
	} {
		d, err := newLZXDecoder(1 << 15)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			got, err := d.decompress(c.chunk, len(c.want))
			if err != nil || string(got) != c.want {
				t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
			}
			d.reset()
		}
	}
}

func TestLZXRejectsChunksThatEndEarly(t *testing.T) {
	for _, chunk := range [][]byte{
		{0x00},
		bytes.Repeat([]byte{0x32}, 16),
		{0x12, 0x12, 0x12, 0x12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x12, 0x12, 0x12, 0x12, 0x12, 0x12, 0x12, 0x12, 0x12, 0, 0,
			0, 0x12, 0x8a},
	} {
		d, err := newLZXDecoder(1 << 15)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := d.decompress(chunk, 32); err == nil {
			t.Errorf("% x decoded to %q", chunk, got)
		}
	}
}

// xmem frames LZX chunks as XMemCompress: the 48-byte header, then per chunk its size and internal header, the
// short one for a full 32 KiB partition.
func xmem(window uint32, chunks [][]byte, sizes []int) []byte {
	be := binary.BigEndian
	total := 0
	for _, s := range sizes {
		total += s
	}
	out := be.AppendUint32(nil, xmemMagic)
	out = be.AppendUint16(out, xmemVersion)
	out = append(out, make([]byte, 10)...)
	out = be.AppendUint32(out, window)
	out = be.AppendUint32(out, xmemPartitionSize)
	out = be.AppendUint64(out, uint64(total))
	out = append(out, make([]byte, 16)...)
	for i, chunk := range chunks {
		if sizes[i] == xmemPartitionSize {
			out = be.AppendUint32(out, uint32(len(chunk)+2))
			out = be.AppendUint16(out, uint16(len(chunk)))
		} else {
			out = be.AppendUint32(out, uint32(len(chunk)+5))
			out = append(out, 0xFF)
			out = be.AppendUint16(out, uint16(sizes[i]))
			out = be.AppendUint16(out, uint16(len(chunk)))
		}
		out = append(out, chunk...)
	}
	return out
}

func TestXMemCompressDecodesEachPartitionAsAStream(t *testing.T) {
	// A full partition: no E8 translation, then an uncompressed block (type 3) of 0x008000 bytes.
	full := []byte{0x08, 0x30, 0x00, 0x00}
	full = append(full, lzxUncompressedABC[4:16]...)
	payload := bytes.Repeat([]byte("0123456789abcdef"), xmemPartitionSize/16)
	full = append(full, payload...)
	in := xmem(1<<17, [][]byte{full, lzxE8}, []int{xmemPartitionSize, len(lzxE8Want)})
	got, err := DecodeXMem(in)
	if err != nil {
		t.Fatal(err)
	}
	want := string(payload) + lzxE8Want
	if string(got) != want {
		t.Fatalf("decoded %d bytes, want %d: %q...", len(got), len(want), got[:min(len(got), 64)])
	}
}

func TestXMemCompressRejectsABadHeader(t *testing.T) {
	good := xmem(1<<15, [][]byte{lzxUncompressedABC}, []int{3})
	for name, corrupt := range map[string]func([]byte){
		"magic":     func(b []byte) { b[0] = 0 },
		"version":   func(b []byte) { b[5] = 4 },
		"window":    func(b []byte) { binary.BigEndian.PutUint32(b[16:], 137072) },
		"partition": func(b []byte) { binary.BigEndian.PutUint32(b[20:], 65536) },
		"truncated": func(b []byte) { binary.BigEndian.PutUint32(b[48:], 1<<20) },
	} {
		in := bytes.Clone(good)
		corrupt(in)
		if _, err := DecodeXMem(in); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
	if _, err := DecodeXMem(good); err != nil {
		t.Fatal(err)
	}
}
