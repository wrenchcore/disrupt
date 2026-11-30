// LZ4LW, the scheme of WD2's and Legion's archives: the engine's LZ4 variant, reverse engineered by ahmet-celik and
// ported from disrupt-bigfile. A stream is laid out as:
//
//	header    1 to 4 bytes; a byte with its top bit set is followed by another
//	sequence  a token: literal count in the high nibble, match length minus 4 in the low one; a nibble of 15 goes
//	          on in extra bytes, each added, while they are 0xFF
//	          the literals
//	          a u16 little-endian match offset; when its top three bits are 111 a further byte adds 8192 each
//	          the match, copied from that far back in the output, overlapping it when the offset is shorter
//
// The game decodes in place: the compressed bytes sit at the end of the output buffer, and decoding stops once the
// output reaches the next compressed byte. The bytes from there on are already final and are copied as they are, so
// a stream is never longer than what it decodes to.

package compress

import (
	"encoding/binary"
	"errors"
)

var errCorrupt = errors.New("lz4lw: corrupt data")

// readLSIC reads a length's extra bytes from at.
func readLSIC(in []byte, at *int) (int, error) {
	n := 0
	for {
		if *at >= len(in) {
			return 0, errCorrupt
		}
		b := in[*at]
		*at++
		n += int(b)
		if b != 0xFF {
			return n, nil
		}
	}
}

// DecodeLZ4LW decodes a stream into its size bytes.
func DecodeLZ4LW(in []byte, size int) ([]byte, error) {
	if len(in) > size {
		return nil, errCorrupt
	}
	out := make([]byte, 0, size)
	at := 0
	for range 4 {
		if at >= len(in) {
			return nil, errCorrupt
		}
		header := in[at]
		at++
		if header>>7 == 0 {
			break
		}
	}
	margin := size - len(in)
	for len(out) < margin+at {
		if at >= len(in) {
			return nil, errCorrupt
		}
		token := in[at]
		at++
		literals := int(token >> 4)
		if literals == 15 {
			extra, err := readLSIC(in, &at)
			if err != nil {
				return nil, err
			}
			literals += extra
		}
		if at+literals > len(in) {
			return nil, errCorrupt
		}
		out = append(out, in[at:at+literals]...)
		at += literals

		if at+2 > len(in) {
			return nil, errCorrupt
		}
		offset := int(binary.LittleEndian.Uint16(in[at:]))
		at += 2
		if offset>>13 == 0b111 {
			if at >= len(in) {
				return nil, errCorrupt
			}
			offset += int(in[at]) * 8192
			at++
		}
		if offset == 0 || offset > len(out) {
			return nil, errCorrupt
		}
		length := int(token & 0x0F)
		if length == 15 {
			extra, err := readLSIC(in, &at)
			if err != nil {
				return nil, err
			}
			length += extra
		}
		length += 4
		// Byte by byte, since a match may overlap the bytes it produces.
		for start := len(out) - offset; length > 0; length-- {
			out = append(out, out[start])
			start++
		}
	}
	overwritten := len(out) - (margin + at)
	at += overwritten
	if at < 0 || at > len(in) {
		return nil, errCorrupt
	}
	out = append(out, in[at:]...)
	if len(out) != size {
		return nil, errCorrupt
	}
	return out, nil
}
