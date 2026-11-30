// Package compress decodes the compression schemes of the Disrupt engine's archive entries, which package archive
// needs to read a compressed file.
//
//	lz4lw.go         LZ4LW, the scheme of WD2's and Legion's archives
//	xmemcompress.go  XMemCompress, the scheme of WD1's PC archives, built on the LZX decoder in lzx.go
//
// The other schemes the indexes name (LZO1x, Zlib, LZMA, Oodle) are not decoded. Both decoders are ports, not
// wrappers: LZ4LW differs from LZ4 enough that no LZ4 package reads it, and no maintained Go package decodes LZX with
// the window sizes XMemCompress allows.
package compress
