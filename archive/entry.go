// Index entries: one per file, sorted by name hash, each saying where the file's bytes are in the .dat and how they
// are compressed. The table version decides how an entry packs its fields:
//
//	table  game    hash     entry     scheme bits  size bits
//	7      WD1     32-bit   16 bytes  2            30
//	8      WD1     32-bit   16 bytes  3            29
//	11     WD2     64-bit   20 bytes  2            30
//	13     Legion  64-bit   20 bytes  2            30
//
// The 64-bit offset word holds the offset above the compressed size, which takes the size bits. The 32-bit size word
// holds the uncompressed size above the scheme ID, which takes the scheme bits; an uncompressed entry stores 0 as its
// uncompressed size. With a 32-bit hash the entry is hash, size word, offset word; with a 64-bit hash it is hash,
// offset word, size word.
//
// A scheme ID means a different scheme in each compression version (schemeIDs): ID 2 is Zlib in WD1's archives and
// LZ4LW in WD2's.

package archive

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// Scheme is how an entry's contents are compressed.
type Scheme uint8

const (
	SchemeNone Scheme = iota
	SchemeLZO1x
	SchemeZlib
	SchemeXMemCompress
	SchemeLZMA
	SchemeLZ4LW
	SchemeOodle
)

var schemeNames = [...]string{"no compression", "LZO1x", "Zlib", "XMemCompress", "LZMA", "LZ4LW", "Oodle"}

func (s Scheme) String() string {
	if int(s) < len(schemeNames) {
		return schemeNames[s]
	}
	return fmt.Sprintf("scheme %d", uint8(s))
}

// schemeIDs lists, per compression version, the scheme each entry ID stands for.
var schemeIDs = map[CompressionVersion][]Scheme{
	0: {SchemeNone},
	4: {SchemeNone, SchemeLZO1x, SchemeZlib},
	5: {SchemeNone, SchemeLZO1x, SchemeZlib, SchemeXMemCompress},
	6: {SchemeNone, SchemeLZMA, SchemeLZ4LW},
	8: {SchemeNone, SchemeOodle, SchemeLZMA, SchemeLZ4LW},
	9: {SchemeNone, SchemeOodle, SchemeLZMA, SchemeLZ4LW},
}

// Scheme returns the scheme the entry scheme ID id stands for in compression version c.
func (c CompressionVersion) Scheme(id uint8) (Scheme, error) {
	schemes := schemeIDs[c]
	if int(id) >= len(schemes) {
		return 0, fmt.Errorf("unknown compression scheme id %d for compression version %s", id, c)
	}
	return schemes[id], nil
}

// Entry is one file in an archive. Hash holds 32 bits in table versions 7 and 8.
type Entry struct {
	Hash             uint64
	Offset           uint64
	CompressedSize   uint32
	UncompressedSize uint32
	Scheme           Scheme
}

func entrySize(t TableVersion) int {
	hashBytes, _, _, _ := t.layout()
	return hashBytes + 12
}

// parseEntry reads one entry of h's table version from e, which holds at least entrySize bytes. The 64-bit word of
// offset and compressed size sits at byte 8; the 32-bit word of uncompressed size and scheme follows a 32-bit hash
// or a 64-bit one.
func parseEntry(h Header, e []byte) (Entry, error) {
	le := binary.LittleEndian
	hashBytes, schemeBits, sizeBits, _ := h.Table.layout()
	entry := Entry{Hash: uint64(le.Uint32(e))}
	sizeWord := le.Uint32(e[4:])
	if hashBytes == 8 {
		entry.Hash = le.Uint64(e)
		sizeWord = le.Uint32(e[16:])
	}
	offsetWord := le.Uint64(e[8:])
	entry.Offset = offsetWord >> sizeBits
	entry.CompressedSize = uint32(offsetWord & (1<<sizeBits - 1))
	entry.UncompressedSize = sizeWord >> schemeBits
	scheme, err := h.Compression.Scheme(uint8(sizeWord & (1<<schemeBits - 1)))
	if err != nil {
		return Entry{}, err
	}
	entry.Scheme = scheme
	// Uncompressed entries store 0 as their uncompressed size.
	if entry.Scheme == SchemeNone {
		entry.UncompressedSize = entry.CompressedSize
	}
	return entry, nil
}

// appendEntry lays out e in h's table version, or says which field does not fit.
func appendEntry(b []byte, h Header, e Entry) ([]byte, error) {
	le := binary.LittleEndian
	hashBytes, schemeBits, sizeBits, _ := h.Table.layout()
	if hashBytes == 4 && e.Hash > 0xFFFFFFFF {
		return nil, fmt.Errorf("name hash 0x%X is too large for table version %s", e.Hash, h.Table)
	}
	if e.Offset >= 1<<(64-sizeBits) {
		return nil, fmt.Errorf("offset 0x%X is too large for table version %s", e.Offset, h.Table)
	}
	if uint64(e.CompressedSize) >= 1<<sizeBits || uint64(e.UncompressedSize) >= 1<<sizeBits {
		return nil, fmt.Errorf("size %d is too large for table version %s", max(e.CompressedSize, e.UncompressedSize),
			h.Table)
	}
	id := slices.Index(schemeIDs[h.Compression], e.Scheme)
	if id < 0 {
		return nil, fmt.Errorf("compression scheme %s is not supported by compression version %s", e.Scheme,
			h.Compression)
	}
	size := e.UncompressedSize
	if e.Scheme == SchemeNone {
		size = 0
	}
	sizeWord := size<<schemeBits | uint32(id)
	if hashBytes == 8 {
		b = le.AppendUint64(b, e.Hash)
	} else {
		b = le.AppendUint32(b, uint32(e.Hash))
		b = le.AppendUint32(b, sizeWord)
	}
	b = le.AppendUint64(b, e.Offset<<sizeBits|uint64(e.CompressedSize))
	if hashBytes == 8 {
		b = le.AppendUint32(b, sizeWord)
	}
	return b, nil
}
