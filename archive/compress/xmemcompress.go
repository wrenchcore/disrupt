// XMemCompress (LZX native), the scheme of WD1's PC archives, as disrupt-bigfile reads it. Everything is big-endian:
//
//	header     48 bytes: u32 magic 0x0FF512EE, u16 version 0x0103, u16 reserved, u32 context flags, u32 flags (all
//	           three 0), u32 LZX window size, u32 partition size 32768, u64 uncompressed size, then the compressed
//	           size and the largest chunk sizes, which decoding does not need
//	partition  per 32 KiB of output: a u32 size that counts the partition's own header, which is 0xFF, the
//	           partition's u16 uncompressed size and 2 more bytes, or 2 bytes alone for a full 32 KiB; then an LZX
//	           stream (lzx.go)
//
// Each partition is an LZX stream of its own: the decoder starts afresh for every one, and decoding them as one
// stream fails on the second.

package compress

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	xmemMagic         = 0x0FF512EE
	xmemVersion       = 0x0103
	xmemPartitionSize = 32768
	xmemHeaderSize    = 48
)

var errXMemTruncated = errors.New("xmemcompress: data is truncated")

// DecodeXMem decodes an XMemCompress stream.
func DecodeXMem(in []byte) ([]byte, error) {
	be := binary.BigEndian
	if len(in) < xmemHeaderSize {
		return nil, errXMemTruncated
	}
	if magic := be.Uint32(in); magic != xmemMagic {
		return nil, fmt.Errorf("xmemcompress: bad magic 0x%X in header, expected 0x%X", magic, xmemMagic)
	}
	if version := be.Uint16(in[4:]); version != xmemVersion {
		return nil, fmt.Errorf("xmemcompress: unknown version 0x%X in header, expected 0x%X", version, xmemVersion)
	}
	if reserved, contextFlags, flags := be.Uint16(in[6:]), be.Uint32(in[8:]), be.Uint32(in[12:]); reserved != 0 ||
		contextFlags != 0 || flags != 0 {
		return nil, fmt.Errorf("xmemcompress: unexpected reserved 0x%X, context flags 0x%X or flags 0x%X", reserved,
			contextFlags, flags)
	}
	if partition := be.Uint32(in[20:]); partition != xmemPartitionSize {
		return nil, fmt.Errorf("xmemcompress: unexpected partition size %d, expected %d", partition,
			xmemPartitionSize)
	}
	decoder, err := newLZXDecoder(be.Uint32(in[16:]))
	if err != nil {
		return nil, fmt.Errorf("xmemcompress: %w", err)
	}
	size := be.Uint64(in[24:])
	if size > uint64(len(in))*lzxMaxChunk {
		return nil, fmt.Errorf("xmemcompress: uncompressed size %d is impossible for %d bytes", size, len(in))
	}
	out := make([]byte, 0, size)
	at := xmemHeaderSize
	for range (size + xmemPartitionSize - 1) / xmemPartitionSize {
		if len(in) < at+5 {
			return nil, errXMemTruncated
		}
		chunkSize := int(be.Uint32(in[at:]))
		partition, header := xmemPartitionSize, 2
		if in[at+4] == 0xFF {
			if len(in) < at+7 {
				return nil, errXMemTruncated
			}
			partition, header = int(be.Uint16(in[at+5:])), 5
		}
		if chunkSize < header {
			return nil, fmt.Errorf("xmemcompress: chunk has an invalid size of %d", chunkSize)
		}
		at += 4 + header
		end := at + chunkSize - header
		if end > len(in) {
			return nil, errXMemTruncated
		}
		decoder.reset()
		chunk, err := decoder.decompress(in[at:end], partition)
		if err != nil {
			return nil, fmt.Errorf("xmemcompress: %w", err)
		}
		out = append(out, chunk...)
		at = end
	}
	return out, nil
}
