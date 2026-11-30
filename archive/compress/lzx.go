// The LZX decoder XMemCompress partitions need, ported from the lzxd crate 0.2.7 (https://github.com/Lonami/lzxd, MIT
// or Apache-2.0), the decoder disrupt-bigfile uses. The format is MS-PATCH's LZXD without its extra-length field:
//
//	bitstream  16-bit little-endian words, read most significant bit first
//	start      one bit: whether E8 translation is on, then its 32-bit translation size
//	block      3-bit type, 24-bit size, then by type:
//	           verbatim      the main and length trees' path lengths, each sent as deltas from the previous block's
//	                         through a 20-symbol pretree, then literals and matches
//	           aligned       as verbatim, preceded by an 8-symbol tree for the low 3 bits of long match offsets
//	           uncompressed  aligned to 16 bits, the three repeated offsets as u32, then raw bytes, padded to an
//	                         even size
//	match      a main symbol above 255 gives the length (2 to 9, or more through the length tree) and the position
//	           slot; slots 0 to 2 reuse the three last offsets, the others carry verbatim bits
//
// The window is 32 KiB to 32 MiB, as the stream's header sets; a chunk decodes to at most 32 KiB. E8 translation
// turns the absolute call targets the encoder wrote after E8 bytes back into relative ones.

package compress

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

const lzxMaxChunk = 32 * 1024

var (
	errLZXEOF          = errors.New("lzx: reached end of chunk without fully decoding it")
	errLZXPathLengths  = errors.New("lzx: invalid path lengths")
	errLZXEmptyTree    = errors.New("lzx: empty decode tree")
	errLZXPretreeRLE   = errors.New("lzx: invalid pretree run length")
	errLZXOverread     = errors.New("lzx: read more items than the block holds")
	errLZXWindowSmall  = errors.New("lzx: decode window too small")
	errLZXChunkTooLong = errors.New("lzx: chunk longer than 32 KiB")
)

// lzxPositionSlots is the number of position slots of each window size.
var lzxPositionSlots = map[uint32]int{
	1 << 15: 30, 1 << 16: 32, 1 << 17: 34, 1 << 18: 36, 1 << 19: 38, 1 << 20: 42,
	1 << 21: 50, 1 << 22: 66, 1 << 23: 98, 1 << 24: 162, 1 << 25: 290,
}

// lzxFooterBits and lzxBasePosition give, per position slot, the verbatim bits of a match offset and its base.
var lzxFooterBits, lzxBasePosition = func() (footer [290]uint8, base [290]uint32) {
	for slot := range footer {
		switch {
		case slot < 4:
		case slot >= 36:
			footer[slot] = 17
		default:
			footer[slot] = uint8((slot - 2) / 2)
		}
		if slot > 0 {
			base[slot] = base[slot-1] + 1<<footer[slot-1]
		}
	}
	return footer, base
}()

// lzxBits reads an LZX bitstream: 16-bit little-endian words, most significant bit first.
type lzxBits struct {
	buf       []byte
	n         uint16
	remaining uint
}

func (b *lzxBits) advance() error {
	if len(b.buf) < 2 {
		return errLZXEOF
	}
	b.remaining = 16
	b.n = binary.LittleEndian.Uint16(b.buf)
	b.buf = b.buf[2:]
	return nil
}

// word reads up to 16 bits.
func (b *lzxBits) word(count uint) (uint16, error) {
	if count <= b.remaining {
		b.remaining -= count
		b.n = bits.RotateLeft16(b.n, int(count))
		return b.n & (1<<count - 1), nil
	}
	hi := bits.RotateLeft16(b.n, int(b.remaining)) & (1<<b.remaining - 1)
	count -= b.remaining
	if err := b.advance(); err != nil {
		return 0, err
	}
	b.remaining -= count
	b.n = bits.RotateLeft16(b.n, int(count))
	return uint16(uint32(hi)<<count) | b.n&(1<<count-1), nil
}

// read reads up to 32 bits.
func (b *lzxBits) read(count uint) (uint32, error) {
	if count <= 16 {
		w, err := b.word(count)
		return uint32(w), err
	}
	hi, err := b.word(16)
	if err != nil {
		return 0, err
	}
	lo, err := b.word(count - 16)
	return uint32(hi)<<(count-16) | uint32(lo), err
}

// peek returns the next count bits, up to 16, without reading them; past the end of the chunk they are zeros.
func (b *lzxBits) peek(count uint) uint16 {
	if count <= b.remaining {
		return bits.RotateLeft16(b.n, int(count)) & (1<<count - 1)
	}
	hi := bits.RotateLeft16(b.n, int(b.remaining)) & (1<<b.remaining - 1)
	count -= b.remaining
	var n uint16
	if len(b.buf) >= 2 {
		n = binary.LittleEndian.Uint16(b.buf)
	}
	return uint16(uint32(hi)<<count) | bits.RotateLeft16(n, int(count))&(1<<count-1)
}

func (b *lzxBits) u32LE() (uint32, error) {
	lo, err := b.word(16)
	if err != nil {
		return 0, err
	}
	hi, err := b.word(16)
	return uint32(lo) | uint32(hi)<<16, err
}

func (b *lzxBits) align() error {
	if b.remaining == 0 {
		_, err := b.read(16)
		return err
	}
	b.remaining = 0
	return nil
}

// lzxTree is a canonical Huffman tree as a lookup table indexed by the next largest-length bits.
type lzxTree struct {
	lengths []uint8
	largest uint
	table   []uint16
}

// newLZXTree builds the tree of lengths; nil when every length is zero.
func newLZXTree(lengths []uint8) (*lzxTree, error) {
	largest := uint(0)
	for _, l := range lengths {
		largest = max(largest, uint(l))
	}
	if largest == 0 {
		return nil, nil
	}
	t := &lzxTree{lengths: append([]uint8(nil), lengths...), largest: largest, table: make([]uint16, 1<<largest)}
	pos := 0
	for bit := uint(1); bit <= largest; bit++ {
		amount := 1 << (largest - bit)
		for code, l := range lengths {
			if uint(l) != bit {
				continue
			}
			if pos+amount > len(t.table) {
				return nil, errLZXPathLengths
			}
			for i := range amount {
				t.table[pos+i] = uint16(code)
			}
			pos += amount
		}
	}
	if pos != len(t.table) {
		return nil, errLZXPathLengths
	}
	return t, nil
}

func newNonEmptyLZXTree(lengths []uint8) (*lzxTree, error) {
	t, err := newLZXTree(lengths)
	if err == nil && t == nil {
		err = errLZXEmptyTree
	}
	return t, err
}

func (t *lzxTree) decode(b *lzxBits) (uint16, error) {
	code := t.table[b.peek(t.largest)]
	_, err := b.read(uint(t.lengths[code]))
	return code, err
}

// updateLengths reads the path lengths of lengths[start:end] as deltas from the previous tree, through a pretree.
func updateLengths(b *lzxBits, lengths []uint8, start, end int) error {
	pre := make([]uint8, 20)
	for i := range pre {
		v, err := b.read(4)
		if err != nil {
			return err
		}
		pre[i] = uint8(v)
	}
	pretree, err := newNonEmptyLZXTree(pre)
	if err != nil {
		return err
	}
	fill := func(i, n int, value uint8) error {
		if i+n > len(lengths) {
			return errLZXPretreeRLE
		}
		for j := range n {
			lengths[i+j] = value
		}
		return nil
	}
	for i := start; i < end; {
		code, err := pretree.decode(b)
		if err != nil {
			return err
		}
		switch {
		case code <= 16:
			lengths[i] = (17 + lengths[i] - uint8(code)) % 17
			i++
		case code == 17 || code == 18:
			width, base := uint(4), 4
			if code == 18 {
				width, base = 5, 20
			}
			zeros, err := b.read(width)
			if err != nil {
				return err
			}
			if err := fill(i, int(zeros)+base, 0); err != nil {
				return err
			}
			i += int(zeros) + base
		case code == 19:
			same, err := b.read(1)
			if err != nil {
				return err
			}
			code, err := pretree.decode(b)
			if err != nil {
				return err
			}
			if code > 16 {
				return fmt.Errorf("lzx: invalid pretree element %d", code)
			}
			if err := fill(i, int(same)+4, (17+lengths[i]-uint8(code))%17); err != nil {
				return err
			}
			i += int(same) + 4
		default:
			return fmt.Errorf("lzx: invalid pretree element %d", code)
		}
	}
	return nil
}

const (
	lzxVerbatim     = 1
	lzxAligned      = 2
	lzxUncompressed = 3
)

type lzxBlock struct {
	kind            uint32
	remaining, size uint32
	main, length    *lzxTree
	aligned         *lzxTree
	r               [3]uint32
}

// lzxDecoder decodes one LZX stream chunk by chunk into its window.
type lzxDecoder struct {
	window []byte
	pos    int
	// dirty is how much of the window holds output, all of it once the window wrapped; reset clears that much.
	dirty         int
	slots         int
	mainLengths   []uint8
	lengthLengths []uint8
	r             [3]uint32
	started       bool
	e8            bool
	e8Size        int32
	chunkOffset   int
	block         lzxBlock
}

func newLZXDecoder(windowSize uint32) (*lzxDecoder, error) {
	slots, ok := lzxPositionSlots[windowSize]
	if !ok {
		return nil, fmt.Errorf("window size %d is not supported", windowSize)
	}
	d := &lzxDecoder{window: make([]byte, windowSize), slots: slots, mainLengths: make([]uint8, 256+8*slots),
		lengthLengths: make([]uint8, 249)}
	d.reset()
	return d, nil
}

// reset puts the decoder back to the start of a stream.
func (d *lzxDecoder) reset() {
	clear(d.window[:d.dirty])
	clear(d.mainLengths)
	clear(d.lengthLengths)
	d.pos, d.dirty, d.chunkOffset = 0, 0, 0
	d.r = [3]uint32{1, 1, 1}
	d.started, d.e8 = false, false
	d.block = lzxBlock{kind: lzxUncompressed, r: d.r}
}

func (d *lzxDecoder) advance(n int) {
	d.pos += n
	if d.pos >= len(d.window) {
		d.pos -= len(d.window)
		d.dirty = len(d.window)
	}
	d.dirty = max(d.dirty, d.pos)
}

func (d *lzxDecoder) copyMatch(offset, length int) {
	w := d.window
	if offset <= d.pos && length <= offset && d.pos+length < len(w) {
		start := d.pos - offset
		copy(w[d.pos:], w[start:start+length])
	} else {
		mask := len(w) - 1
		for i := range length {
			w[(d.pos+i)&mask] = w[(len(w)+d.pos+i-offset)&mask]
		}
	}
	d.advance(length)
}

func (d *lzxDecoder) copyRaw(b *lzxBits, n int) error {
	if n > len(d.window) {
		return errLZXWindowSmall
	}
	if d.pos+n > len(d.window) {
		shift := d.pos + n - len(d.window)
		d.pos -= shift
		copy(d.window, d.window[shift:])
		d.dirty = len(d.window)
	}
	if len(b.buf) < n {
		return errLZXEOF
	}
	copy(d.window[d.pos:], b.buf[:n])
	b.buf = b.buf[n:]
	d.advance(n)
	return nil
}

// pastView returns the last n bytes of output.
func (d *lzxDecoder) pastView(n int) ([]byte, error) {
	if n > lzxMaxChunk {
		return nil, errLZXChunkTooLong
	}
	w := d.window
	if d.pos != 0 && n > d.pos {
		shift := n - d.pos
		d.advance(shift)
		tail := append([]byte(nil), w[len(w)-shift:]...)
		copy(w[shift:], w[:len(w)-shift])
		copy(w, tail)
		d.dirty = len(w)
	}
	pos := d.pos
	if pos == 0 {
		pos = len(w)
	}
	return w[pos-n : pos], nil
}

func (d *lzxDecoder) readBlock(b *lzxBits) error {
	kind, err := b.read(3)
	if err != nil {
		return err
	}
	hi, err := b.read(16)
	if err != nil {
		return err
	}
	lo, err := b.read(8)
	if err != nil {
		return err
	}
	size := hi<<8 | lo
	if size == 0 {
		return fmt.Errorf("lzx: block size %d is invalid", size)
	}
	block := lzxBlock{kind: kind, remaining: size, size: size}
	switch kind {
	case lzxAligned:
		lengths := make([]uint8, 8)
		for i := range lengths {
			v, err := b.read(3)
			if err != nil {
				return err
			}
			lengths[i] = uint8(v)
		}
		if block.aligned, err = newNonEmptyLZXTree(lengths); err != nil {
			return err
		}
		fallthrough
	case lzxVerbatim:
		if err := updateLengths(b, d.mainLengths, 0, 256); err != nil {
			return err
		}
		if err := updateLengths(b, d.mainLengths, 256, len(d.mainLengths)); err != nil {
			return err
		}
		if err := updateLengths(b, d.lengthLengths, 0, len(d.lengthLengths)); err != nil {
			return err
		}
		if block.main, err = newNonEmptyLZXTree(d.mainLengths); err != nil {
			return err
		}
		if block.length, err = newLZXTree(d.lengthLengths); err != nil {
			return err
		}
	case lzxUncompressed:
		if err := b.align(); err != nil {
			return err
		}
		for i := range block.r {
			if block.r[i], err = b.u32LE(); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("lzx: block type %d is invalid", kind)
	}
	d.block = block
	return nil
}

// decodeElement decodes one literal or match into the window and returns how many bytes it produced.
func (d *lzxDecoder) decodeElement(b *lzxBits) (int, error) {
	block := &d.block
	if block.kind == lzxUncompressed {
		d.r = block.r
		n := min(len(b.buf), int(block.remaining))
		return n, d.copyRaw(b, n)
	}
	main, err := block.main.decode(b)
	if err != nil {
		return 0, err
	}
	if main < 256 {
		d.window[d.pos] = byte(main)
		d.advance(1)
		return 1, nil
	}
	length := int((main-256)&7) + 2
	if length == 9 {
		if block.length == nil {
			return 0, errLZXEmptyTree
		}
		extra, err := block.length.decode(b)
		if err != nil {
			return 0, err
		}
		length += int(extra)
	}
	slot := int(main-256) >> 3
	var offset uint32
	switch slot {
	case 0:
		offset = d.r[0]
	case 1:
		offset = d.r[1]
		d.r[0], d.r[1] = d.r[1], d.r[0]
	case 2:
		offset = d.r[2]
		d.r[0], d.r[2] = d.r[2], d.r[0]
	default:
		footer := uint(lzxFooterBits[slot])
		var verbatim, aligned uint32
		if block.aligned != nil && footer >= 3 {
			if verbatim, err = b.read(footer - 3); err != nil {
				return 0, err
			}
			verbatim <<= 3
			a, err := block.aligned.decode(b)
			if err != nil {
				return 0, err
			}
			aligned = uint32(a)
		} else if verbatim, err = b.read(footer); err != nil {
			return 0, err
		}
		offset = lzxBasePosition[slot] + verbatim + aligned - 2
		d.r = [3]uint32{offset, d.r[0], d.r[1]}
	}
	d.copyMatch(int(offset), length)
	return length, nil
}

// decompress decodes the next chunk of the stream, which produces size bytes.
func (d *lzxDecoder) decompress(chunk []byte, size int) ([]byte, error) {
	b := &lzxBits{buf: chunk}
	if !d.started {
		d.started = true
		e8, err := b.read(1)
		if err != nil {
			return nil, err
		}
		if d.e8 = e8 != 0; d.e8 {
			translation, err := b.read(32)
			if err != nil {
				return nil, err
			}
			d.e8Size = int32(translation)
		}
	}
	decoded := 0
	for decoded < size {
		if d.block.remaining == 0 {
			// An uncompressed block of odd size is padded to 16 bits.
			if d.block.kind == lzxUncompressed && d.block.size%2 != 0 && len(b.buf) > 0 {
				b.buf = b.buf[1:]
			}
			if err := d.readBlock(b); err != nil {
				return nil, err
			}
		}
		n, err := d.decodeElement(b)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, errLZXEOF
		}
		if uint32(n) > d.block.remaining {
			return nil, errLZXOverread
		}
		d.block.remaining -= uint32(n)
		decoded += n
	}
	chunkOffset := d.chunkOffset
	d.chunkOffset += decoded
	view, err := d.pastView(decoded)
	if err != nil {
		return nil, err
	}
	out := append([]byte(nil), view...)
	// E8 translation stops after 1 GiB of output and skips chunks of 10 bytes or less.
	if d.e8 && chunkOffset < 0x40000000 && decoded > 10 {
		undoE8(out, chunkOffset, d.e8Size)
	}
	return out, nil
}

// undoE8 turns the absolute call targets after E8 bytes back into relative ones; the last 10 bytes are left as they
// are.
func undoE8(data []byte, chunkOffset int, translationSize int32) {
	for pos := 0; pos < len(data)-10; pos++ {
		if data[pos] != 0xE8 {
			continue
		}
		current := int32(chunkOffset + pos)
		abs := int32(binary.LittleEndian.Uint32(data[pos+1:]))
		if abs >= -current && abs < translationSize {
			rel := abs + translationSize
			if abs > 0 {
				rel = abs - current
			}
			binary.LittleEndian.PutUint32(data[pos+1:], uint32(rel))
		}
		pos += 4
	}
}
