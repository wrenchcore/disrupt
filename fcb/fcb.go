// Package fcb reads and writes FCB, the engine's binary object trees: the game's databases
// (generated\databases\generic\*.lib, *.obj), its world layers (.wlu), the entity library
// (worlds\san_francisco\generated\entitylibrary.fcb) and the move files (move\decisiontrees\*.move.bin) of Watch
// Dogs 2. A tree is nodes with a name hash, attributes and children; an attribute is a name hash and raw bytes, whose
// type only the field knows. Names are hashed with CRC32 (Hash), so a tool shows a name only from a list of known ones.
//
// Every file starts with a 16-byte header, in some files after a prefix of their own (V5Start):
//
//	u32 magic "nbCF", u16 version (3 or 5), u16 flags, u32 node count, u32 attribute count
//
// Version 5 (ReadV5, AppendV5), as WLUManager's WluParser_WD2 reads a world layer:
//
//	node   count children, u32 name hash, u16 byte size of what follows up to the children (0 when it is
//	       64 KiB or more), count attributes, u32 name hash per attribute, then per attribute count size and
//	       the bytes
//	count  one byte below 0xFE; else a u32 whose low byte is the marker and whose upper 24 bits are the value:
//	       0xFF a plain value, 0xFE a back reference, the value being the distance back to where it was written
//
// A back reference in place of a node's child count is a whole node written earlier; in place of the attribute count
// it is the list of attribute hashes written earlier; in place of a size it is a size and its bytes written earlier.
// The next attribute follows the reference's 4 bytes.
//
// Version 3 (ReadV3, WriteV3), the databases' format, as Gibbed.Disrupt's BinaryObject reads it:
//
//	node   count children, u32 name hash, count attributes, then per attribute u32 name hash, count size and
//	       the bytes
//	count  one byte below 0xFE; else that marker byte and a u32 value: 0xFF a plain value, 0xFE a reference, to the
//	       node of that index in reading order for a child count, to the size that many bytes back for a size
//
// Both writers write every node and value in place, without references: the game reads what Gibbed.Disrupt writes,
// which shares them, and the format allows both.
package fcb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
)

// Magic is "nbCF", the first field of the header.
const Magic = 0x4643626e

// HeaderSize is the size of the header, after which a file's root node starts.
const HeaderSize = 16

// Fields the game's objects share, by name hash: in databases, world layers and the entity library alike.
const (
	// FieldID is an object's 64-bit id, as "<Database>.<id>" and SpawnEntityFromArchetype name it.
	FieldID uint32 = 0x1fe8d41c
	// FieldName is an entity's name as zero-terminated text; a database object holds the CRC32 of its name in it
	// (seen in vehiclebhvsetup.lib).
	FieldName uint32 = 0xb9295cc7
)

// Node is one node of a tree. At is the offset of its first byte in the file read.
type Node struct {
	At       int
	Hash     uint32
	Attrs    []Attr
	Children []*Node
}

// Attr is one attribute: its name hash and its bytes.
type Attr struct {
	Hash uint32
	Data []byte
}

var errTruncated = errors.New("fcb: truncated")

// Hash is the name hash of a node or a field name.
func Hash(name string) uint32 { return crc32.ChecksumIEEE([]byte(name)) }

// IsV3 reports a file in version 3.
func IsV3(data []byte) bool {
	return len(data) >= HeaderSize && binary.LittleEndian.Uint32(data) == Magic && binary.LittleEndian.Uint16(data[4:]) == 3
}

// V5Start is where the root node of a version 5 file starts: after its header, which opens the file, or which 8 bytes
// stand before, as in the entity library (u32 size, u32 count, seen there), or 16, as in a world layer (its own header
// first).
func V5Start(data []byte) int {
	for _, before := range []int{8, 16} {
		if len(data) >= before+4 && binary.LittleEndian.Uint32(data[before:]) == Magic {
			return before + HeaderSize
		}
	}
	return HeaderSize
}

type reader struct{ d []byte }

func (r reader) u32(p int) (uint32, error) {
	if p < 0 || p+4 > len(r.d) {
		return 0, errTruncated
	}
	return binary.LittleEndian.Uint32(r.d[p:]), nil
}

// countV5 reads a version 5 count at p; a reference comes back as the offset it points to.
func (r reader) countV5(p int) (value, next int, ref bool, err error) {
	if p >= len(r.d) {
		return 0, 0, false, errTruncated
	}
	if b := r.d[p]; b < 0xfe {
		return int(b), p + 1, false, nil
	}
	v, err := r.u32(p)
	if err != nil {
		return 0, 0, false, err
	}
	value = int(v >> 8)
	if r.d[p] == 0xfe {
		if value > p {
			return 0, 0, false, errTruncated
		}
		return p - value, p + 4, true, nil
	}
	return value, p + 4, false, nil
}

// ReadV5 reads the version 5 node at offset at and its subtree, and returns the offset after it. A node referring
// back is read again from where it was written, so it shows up once more with the same At.
func ReadV5(data []byte, at int) (*Node, int, error) { return reader{data}.nodeV5(at) }

func (r reader) nodeV5(p int) (*Node, int, error) {
	n := &Node{At: p}
	children, p, ref, err := r.countV5(p)
	if err != nil {
		return nil, p, err
	}
	if ref {
		if children >= n.At {
			return nil, p, errTruncated
		}
		shared, _, err := r.nodeV5(children)
		return shared, p, err
	}
	if n.Hash, err = r.u32(p); err != nil {
		return nil, p, err
	}
	p += 4
	if p+2 > len(r.d) {
		return nil, p, errTruncated
	}
	attrEnd := p + 2 + int(binary.LittleEndian.Uint16(r.d[p:]))
	p += 2
	count, p, ref, err := r.countV5(p)
	if err != nil {
		return nil, p, err
	}
	hashes := p
	if ref {
		if count, hashes, _, err = r.countV5(count); err != nil {
			return nil, p, err
		}
	} else {
		p = hashes + count*4
	}
	for i := range count {
		h, err := r.u32(hashes + i*4)
		if err != nil {
			return nil, p, err
		}
		size, next, ref, err := r.countV5(p)
		if err != nil {
			return nil, p, err
		}
		at := next
		p = next
		if ref {
			if size, at, _, err = r.countV5(size); err != nil {
				return nil, p, err
			}
		} else {
			p = next + size
		}
		if at+size > len(r.d) {
			return nil, p, errTruncated
		}
		n.Attrs = append(n.Attrs, Attr{h, r.d[at : at+size]})
	}
	// The 16-bit size reads 0 past 64 KiB of attributes; the end parsed is exact then.
	p = max(p, attrEnd)
	for range children {
		if p >= len(r.d) {
			break
		}
		child, next, err := r.nodeV5(p)
		if err != nil {
			return nil, p, err
		}
		p = next
		if child != nil {
			n.Children = append(n.Children, child)
		}
	}
	return n, p, nil
}

// ReadV3 reads the tree of a version 3 file and returns the offset after it.
func ReadV3(data []byte) (*Node, int, error) {
	if !IsV3(data) {
		return nil, 0, errors.New("fcb: not version 3")
	}
	return reader{data}.nodeV3(HeaderSize, &[]*Node{})
}

func (r reader) countV3(p int) (value, next int, ref bool, err error) {
	if p >= len(r.d) {
		return 0, 0, false, errTruncated
	}
	if b := r.d[p]; b < 0xfe {
		return int(b), p + 1, false, nil
	}
	v, err := r.u32(p + 1)
	return int(v), p + 5, r.d[p] == 0xfe, err
}

// nodeV3 reads the node at p; nodes lists the nodes read so far, which references point into.
func (r reader) nodeV3(p int, nodes *[]*Node) (*Node, int, error) {
	children, p, ref, err := r.countV3(p)
	if err != nil {
		return nil, p, err
	}
	if ref {
		if children >= len(*nodes) {
			return nil, p, fmt.Errorf("fcb: reference to node %d of %d", children, len(*nodes))
		}
		return (*nodes)[children], p, nil
	}
	n := &Node{At: p - 1}
	*nodes = append(*nodes, n)
	if n.Hash, err = r.u32(p); err != nil {
		return nil, p, err
	}
	count, p, _, err := r.countV3(p + 4)
	if err != nil {
		return nil, p, err
	}
	for range count {
		h, err := r.u32(p)
		if err != nil {
			return nil, p, err
		}
		sizeAt := p + 4
		size, next, ref, err := r.countV3(sizeAt)
		if err != nil {
			return nil, p, err
		}
		at := next
		if ref {
			if size, at, _, err = r.countV3(sizeAt - size); err != nil {
				return nil, p, err
			}
		} else {
			next += size
		}
		if at+size > len(r.d) {
			return nil, p, errTruncated
		}
		n.Attrs = append(n.Attrs, Attr{h, r.d[at : at+size]})
		p = next
	}
	for range children {
		child, next, err := r.nodeV3(p, nodes)
		if err != nil {
			return nil, p, err
		}
		p = next
		n.Children = append(n.Children, child)
	}
	return n, p, nil
}

// WriteV3 writes a tree as a version 3 file, header included.
func WriteV3(root *Node) []byte {
	var body []byte
	count := func(n int) {
		if n < 0xfe {
			body = append(body, byte(n))
			return
		}
		body = append(body, 0xff)
		body = binary.LittleEndian.AppendUint32(body, uint32(n))
	}
	nodes, values := 0, 0
	var write func(n *Node)
	write = func(n *Node) {
		nodes++
		count(len(n.Children))
		body = binary.LittleEndian.AppendUint32(body, n.Hash)
		count(len(n.Attrs))
		for _, a := range n.Attrs {
			values++
			body = binary.LittleEndian.AppendUint32(body, a.Hash)
			count(len(a.Data))
			body = append(body, a.Data...)
		}
		for _, c := range n.Children {
			write(c)
		}
	}
	write(root)
	out := binary.LittleEndian.AppendUint32(nil, Magic)
	out = binary.LittleEndian.AppendUint16(out, 3)
	out = binary.LittleEndian.AppendUint16(out, 0)
	out = binary.LittleEndian.AppendUint32(out, uint32(nodes))
	out = binary.LittleEndian.AppendUint32(out, uint32(values))
	return append(out, body...)
}

// AppendV5Count appends a version 5 count: one byte below 0xFE, else the four-byte form.
func AppendV5Count(out []byte, n int) []byte {
	if n < 0xfe {
		return append(out, byte(n))
	}
	return binary.LittleEndian.AppendUint32(out, uint32(n)<<8|0xff)
}

// AppendV5 appends a node and its subtree as version 5, without a header.
func AppendV5(out []byte, n *Node) []byte {
	out = AppendV5Count(out, len(n.Children))
	out = binary.LittleEndian.AppendUint32(out, n.Hash)
	attrs := AppendV5Count(nil, len(n.Attrs))
	for _, a := range n.Attrs {
		attrs = binary.LittleEndian.AppendUint32(attrs, a.Hash)
	}
	for _, a := range n.Attrs {
		attrs = AppendV5Count(attrs, len(a.Data))
		attrs = append(attrs, a.Data...)
	}
	out = binary.LittleEndian.AppendUint16(out, uint16(len(attrs)))
	out = append(out, attrs...)
	for _, c := range n.Children {
		out = AppendV5(out, c)
	}
	return out
}

// Clone copies a node and its subtree.
func (n *Node) Clone() *Node {
	c := &Node{At: n.At, Hash: n.Hash}
	for _, a := range n.Attrs {
		c.Attrs = append(c.Attrs, Attr{a.Hash, bytes.Clone(a.Data)})
	}
	for _, child := range n.Children {
		c.Children = append(c.Children, child.Clone())
	}
	return c
}

// Count is the number of nodes in n's subtree, n included.
func (n *Node) Count() int {
	total := 1
	for _, c := range n.Children {
		total += c.Count()
	}
	return total
}

// Named is the first node of n's subtree, n included, whose FieldName is name; nil when none is.
func (n *Node) Named(name string) *Node {
	want := append([]byte(name), 0)
	for _, a := range n.Attrs {
		if a.Hash == FieldName && bytes.Equal(a.Data, want) {
			return n
		}
	}
	for _, c := range n.Children {
		if found := c.Named(name); found != nil {
			return found
		}
	}
	return nil
}

// SetAll gives every attribute hash of n's subtree the bytes data and returns how many it set.
func (n *Node) SetAll(hash uint32, data []byte) int {
	set := 0
	for i := range n.Attrs {
		if n.Attrs[i].Hash == hash {
			n.Attrs[i].Data = bytes.Clone(data)
			set++
		}
	}
	for _, c := range n.Children {
		set += c.SetAll(hash, data)
	}
	return set
}
