// Tests of the FCB readers and writers. No game file is checked in, so every tree is built by hand from the layouts in
// fcb.go:
//
//   - a version 3 tree whose second child refers back to the first node and whose second value refers back to the
//     first value, as the game's databases share them, reads both, and written back without references, with a
//     cloned child changed, reads the same while the original keeps its value;
//   - a version 5 node whose second of three values refers back to the first reads the third after the reference's
//     4 bytes, not from where the reference stands (seen as every field of a world layer's CRace reading "CRace");
//   - V5Start finds the tree after a plain header, after the entity library's 8-byte prefix and after a world
//     layer's 16-byte header;
//   - a back reference pointing before the file's start is an error;
//   - a version 5 tree written by AppendV5, with a value long enough for the four-byte count, reads back the same.

package fcb

import (
	"encoding/binary"
	"testing"
)

func TestV3ReadsReferences(t *testing.T) {
	le := func(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }
	selBhv := Hash("selBhv")
	d := le(nil, Magic)
	d = binary.LittleEndian.AppendUint16(d, 3)
	d = binary.LittleEndian.AppendUint16(d, 0)
	d = le(le(d, 3), 2)
	// Root: two children, no values.
	d = append(d, 2)
	d = le(d, 0x11111111)
	d = append(d, 0)
	// First child: no children, two values, the second sharing the first's bytes.
	d = append(d, 0)
	d = le(d, 0x22222222)
	d = append(d, 2)
	d = le(d, selBhv)
	first := len(d)
	d = append(d, 1, 4)
	d = le(d, 0x33333333)
	back := len(d) - first
	d = append(d, 0xfe)
	d = le(d, uint32(back))
	// Second child: the node of index 1, the first child.
	d = append(d, 0xfe)
	d = le(d, 1)

	root, end, err := ReadV3(d)
	if err != nil {
		t.Fatal(err)
	}
	if end != len(d) {
		t.Fatalf("read to %d of %d bytes", end, len(d))
	}
	if len(root.Children) != 2 || root.Children[1] != root.Children[0] {
		t.Fatalf("children %v, want the first one twice", root.Children)
	}
	attrs := root.Children[0].Attrs
	if len(attrs) != 2 || attrs[0].Hash != selBhv || attrs[0].Data[0] != 4 || attrs[1].Data[0] != 4 {
		t.Fatalf("values %v", attrs)
	}

	copied := root.Children[0].Clone()
	copied.Attrs[0].Data[0] = 9
	root.Children = append(root.Children, copied)
	again, end, err := ReadV3(WriteV3(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Children) != 3 || again.Children[0].Attrs[0].Data[0] != 4 || again.Children[2].Attrs[0].Data[0] != 9 {
		t.Fatalf("read back %+v up to %d", again.Children, end)
	}
}

func TestV5ReadsTheValueAfterAReference(t *testing.T) {
	d := []byte{0}                                      // no children
	d = binary.LittleEndian.AppendUint32(d, 0x0984415e) // node hash
	d = append(d, 0, 0)                                 // attribute size, 0 when unknown
	d = append(d, 3)                                    // three values
	for _, h := range []uint32{1, 2, 3} {
		d = binary.LittleEndian.AppendUint32(d, h)
	}
	first := len(d)
	d = append(d, 1, 'A')
	back := len(d) - first
	d = append(d, 0xfe, byte(back), 0, 0)
	d = append(d, 1, 'B')
	n, end, err := ReadV5(d, 0)
	if err != nil {
		t.Fatal(err)
	}
	if end != len(d) || len(n.Attrs) != 3 || string(n.Attrs[1].Data) != "A" || string(n.Attrs[2].Data) != "B" {
		t.Fatalf("values %v, read to %d of %d", n.Attrs, end, len(d))
	}
}

func TestV5StartsAfterAPrefixedHeader(t *testing.T) {
	plain := append([]byte("nbCF"), make([]byte, 20)...)
	prefixed := append(make([]byte, 8), plain...)
	if got := V5Start(plain); got != 16 {
		t.Fatalf("plain file starts at %d, want 16", got)
	}
	if got := V5Start(prefixed); got != 24 {
		t.Fatalf("prefixed file starts at %d, want 24", got)
	}
	layer := append(make([]byte, 16), plain...)
	if got := V5Start(layer); got != 32 {
		t.Fatalf("world layer starts at %d, want 32", got)
	}
}

func TestRefusesABackReferenceBeforeTheFile(t *testing.T) {
	if _, _, _, err := (reader{[]byte{0, 0xfe, 0x10, 0, 0}}).countV5(1); err == nil {
		t.Fatal("a reference 16 bytes back from offset 1 read without an error")
	}
}

func TestV5WrittenReadsBack(t *testing.T) {
	long := make([]byte, 300)
	long[299] = 7
	tree := &Node{Hash: 1, Attrs: []Attr{{Hash: FieldName, Data: []byte("a\x00")}}, Children: []*Node{
		{Hash: 2, Attrs: []Attr{{Hash: FieldID, Data: long}}},
		{Hash: 3},
	}}
	data := AppendV5(nil, tree)
	got, end, err := ReadV5(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if end != len(data) || got.Count() != 3 || len(got.Children[0].Attrs[0].Data) != 300 ||
		got.Children[0].Attrs[0].Data[299] != 7 || got.Children[1].Hash != 3 {
		t.Fatalf("read back %+v up to %d of %d", got, end, len(data))
	}
}
