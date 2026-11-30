// Package rml reads the game's binary XML files (.rml), such as profiler\profilertable.rml, into a tree of nodes,
// and writes a tree back out as indented text XML for reading.
//
// The layout, as Gibbed.Disrupt's XmlResourceFile reads it:
//
//	header  a zero byte, an unknown byte, then packed counts of the string table's bytes, of the nodes and of the
//	        attributes; Parse checks the two counts against what it read
//	root    the root node: packed name and value offsets, attribute and child counts, its attributes (a zero, then
//	        name and value offsets), then its children laid out the same way
//	strings the string table, zero-terminated UTF-8 strings that names and values point into by byte offset
//
// A packed number is one byte below 0xFE, or 0xFF and a little-endian u32. A first byte of 0xFE is refused: what it
// stands for is not known.
package rml

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
)

// Node is an element: its name, its text and its attributes in file order.
type Node struct {
	Name     string
	Value    string
	Attrs    []Attr
	Children []*Node
}

// Attr is an attribute of a Node.
type Attr struct{ Name, Value string }

// Attr returns the value of the attribute name, "" when the node has none.
func (n *Node) Attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

// rawNode is a node as stored: offsets into the string table.
type rawNode struct {
	name, value uint32
	attrs       [][2]uint32
	children    []*rawNode
}

type reader struct {
	d   []byte
	p   int
	err error
}

func (r *reader) packed() uint32 {
	if r.err != nil {
		return 0
	}
	if r.p >= len(r.d) {
		r.err = errors.New("rml: truncated")
		return 0
	}
	b := r.d[r.p]
	r.p++
	if b < 0xfe {
		return uint32(b)
	}
	if b == 0xfe || r.p+4 > len(r.d) {
		r.err = errors.New("rml: an offset or a truncated number")
		return 0
	}
	v := binary.LittleEndian.Uint32(r.d[r.p:])
	r.p += 4
	return v
}

func (r *reader) node(nodes, attrs *uint32) *rawNode {
	n := &rawNode{name: r.packed(), value: r.packed()}
	attrCount, childCount := r.packed(), r.packed()
	*nodes += childCount
	*attrs += attrCount
	for range attrCount {
		if r.err != nil {
			return n
		}
		if r.packed() != 0 {
			r.err = errors.New("rml: an attribute with a non-zero first number")
			return n
		}
		n.attrs = append(n.attrs, [2]uint32{r.packed(), r.packed()})
	}
	for range childCount {
		if r.err != nil {
			return n
		}
		n.children = append(n.children, r.node(nodes, attrs))
	}
	return n
}

// Parse reads an RML file into its root node.
func Parse(d []byte) (*Node, error) {
	if len(d) < 2 || d[0] != 0 {
		return nil, fmt.Errorf("rml: not a binary XML file, it starts % x", d[:min(len(d), 16)])
	}
	r := &reader{d: d, p: 2}
	tableSize, wantNodes, wantAttrs := r.packed(), r.packed(), r.packed()
	nodes, attrs := uint32(1), uint32(0)
	root := r.node(&nodes, &attrs)
	if r.err != nil {
		return nil, r.err
	}
	if nodes != wantNodes || attrs != wantAttrs {
		return nil, fmt.Errorf("rml: %d nodes and %d attributes, the header says %d and %d", nodes, attrs,
			wantNodes, wantAttrs)
	}
	if r.p+int(tableSize) > len(d) {
		return nil, errors.New("rml: the string table is truncated")
	}
	table := d[r.p : r.p+int(tableSize)]
	text := func(at uint32) string {
		if int(at) >= len(table) {
			return ""
		}
		s := table[at:]
		if i := bytes.IndexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return string(s)
	}
	return resolve(root, text), nil
}

func resolve(n *rawNode, text func(uint32) string) *Node {
	out := &Node{Name: text(n.name), Value: text(n.value)}
	for _, a := range n.attrs {
		out.Attrs = append(out.Attrs, Attr{text(a[0]), text(a[1])})
	}
	for _, c := range n.children {
		out.Children = append(out.Children, resolve(c, text))
	}
	return out
}

// XML writes the node and its children as indented XML.
func (n *Node) XML() string {
	var b strings.Builder
	n.write(&b, "")
	return b.String()
}

func (n *Node) write(b *strings.Builder, indent string) {
	fmt.Fprintf(b, "%s<%s", indent, n.Name)
	for _, a := range n.Attrs {
		var v bytes.Buffer
		_ = xml.EscapeText(&v, []byte(a.Value))
		fmt.Fprintf(b, " %s=\"%s\"", a.Name, v.String())
	}
	if len(n.Children) == 0 && n.Value == "" {
		b.WriteString("/>\n")
		return
	}
	b.WriteString(">")
	if n.Value != "" {
		_ = xml.EscapeText(b, []byte(n.Value))
	}
	if len(n.Children) > 0 {
		b.WriteString("\n")
		for _, c := range n.Children {
			c.write(b, indent+"  ")
		}
		b.WriteString(indent)
	}
	fmt.Fprintf(b, "</%s>\n", n.Name)
}
