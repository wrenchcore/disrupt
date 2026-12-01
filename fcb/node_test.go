// Tests of the node helpers on trees made in the test:
//
//	TestNamedFindsTheFirstInTheSubtree   a name deep in the tree is found, the first of two wins, and a missing one
//	                                     is nil
//	TestSetAllSetsEveryAttribute         every attribute of the hash in the subtree gets the bytes, as a copy, and the
//	                                     count says how many

package fcb_test

import (
	"bytes"
	"testing"

	"github.com/wrenchcore/disrupt/fcb"
)

func node(hash uint32, name string, children ...*fcb.Node) *fcb.Node {
	n := &fcb.Node{Hash: hash, Children: children}
	if name != "" {
		n.Attrs = []fcb.Attr{{Hash: fcb.FieldName, Data: append([]byte(name), 0)}}
	}
	return n
}

func TestNamedFindsTheFirstInTheSubtree(t *testing.T) {
	first, second := node(3, "Zone"), node(4, "Zone")
	root := node(1, "", node(2, "", first), second)
	if got := root.Named("Zone"); got != first {
		t.Errorf("found %+v", got)
	}
	if root.Named("None") != nil {
		t.Error("found a missing name")
	}
}

func TestSetAllSetsEveryAttribute(t *testing.T) {
	leaf := &fcb.Node{Hash: 3, Attrs: []fcb.Attr{{Hash: 7, Data: []byte{1}}, {Hash: 8, Data: []byte{2}}}}
	root := &fcb.Node{Hash: 1, Attrs: []fcb.Attr{{Hash: 7, Data: []byte{1}}}, Children: []*fcb.Node{leaf}}
	data := []byte{9, 9}
	if n := root.SetAll(7, data); n != 2 {
		t.Fatalf("set %d", n)
	}
	data[0] = 0
	if !bytes.Equal(root.Attrs[0].Data, []byte{9, 9}) || !bytes.Equal(leaf.Attrs[0].Data, []byte{9, 9}) ||
		!bytes.Equal(leaf.Attrs[1].Data, []byte{2}) {
		t.Errorf("attributes %v %v", root.Attrs, leaf.Attrs)
	}
}
