// Tests of the entity library on one written in the test in the layout the package's header gives: a root with one
// group of 254 archetypes, enough for the group's count to take its four-byte form, as the game's last group does.
//
//	TestReadFindsArchetypes        the index's ids and nodes read back, and an archetype found by its name
//	TestAddAppendsAnArchetype      an added archetype reads back among the others, sorted by id, with its subtree, and
//	                               the FCB header's totals grow by its counts
//	TestAddRefusesATakenID         an id the library has fails
//	TestReadRefusesOtherFiles      bytes that are no entity library fail

package entitylib_test

import (
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/wrenchcore/disrupt/entitylib"
	"github.com/wrenchcore/disrupt/fcb"
)

const archetypes = 254

func named(name string) *fcb.Node {
	return &fcb.Node{Hash: 0x0984415e, Attrs: []fcb.Attr{{Hash: fcb.FieldName, Data: append([]byte(name), 0)}}}
}

// library writes a library of archetypes "A<i>", ids 10, 20, ...
func library() []byte {
	out := make([]byte, 8)
	out = binary.LittleEndian.AppendUint32(out, fcb.Magic)
	out = binary.LittleEndian.AppendUint16(out, 5)
	out = binary.LittleEndian.AppendUint16(out, 0)
	out = binary.LittleEndian.AppendUint32(out, archetypes+2)
	out = binary.LittleEndian.AppendUint32(out, archetypes)
	head := func(children int, hash uint32) {
		out = fcb.AppendV5Count(out, children)
		out = binary.LittleEndian.AppendUint32(out, hash)
		out = binary.LittleEndian.AppendUint16(out, 1)
		out = append(out, 0)
	}
	head(1, 1)
	head(archetypes, 2)
	ats := make([]int, archetypes)
	for i := range archetypes {
		ats[i] = len(out)
		out = fcb.AppendV5(out, named(fmt.Sprintf("A%d", i)))
	}
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	binary.LittleEndian.PutUint32(out, uint32(len(out)))
	binary.LittleEndian.PutUint32(out[4:], archetypes)
	for i, at := range ats {
		out = binary.LittleEndian.AppendUint64(out, uint64(10*(i+1)))
		out = binary.LittleEndian.AppendUint32(out, uint32(at-8))
		out = binary.LittleEndian.AppendUint16(out, 1)
		out = binary.LittleEndian.AppendUint16(out, 0)
	}
	return out
}

func TestReadFindsArchetypes(t *testing.T) {
	lib, err := entitylib.Read(library())
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Archetypes) != archetypes || lib.Archetypes[0].ID != 10 {
		t.Fatalf("read %d archetypes, the first %#x", len(lib.Archetypes), lib.Archetypes[0].ID)
	}
	if a := lib.Find("A3"); a == nil || a.ID != 40 {
		t.Fatalf("A3 found as %+v", a)
	}
	if lib.Find("B") != nil {
		t.Fatal("found a name the library lacks")
	}
}

func TestAddAppendsAnArchetype(t *testing.T) {
	data := library()
	lib, err := entitylib.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	entry := named("Wrenchcore.Zone")
	entry.Children = []*fcb.Node{{Hash: entitylib.Components}}
	out, err := lib.Add(15, entry)
	if err != nil {
		t.Fatal(err)
	}
	grown, err := entitylib.Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(grown.Archetypes) != archetypes+1 || grown.Archetypes[1].ID != 15 {
		t.Fatalf("read %d archetypes, the second %#x", len(grown.Archetypes), grown.Archetypes[1].ID)
	}
	added := grown.Find("Wrenchcore.Zone")
	if added == nil || added.ID != 15 || len(added.Node.Children) != 1 || added.Node.Children[0].Hash != entitylib.Components {
		t.Fatalf("added reads as %+v", added)
	}
	if nodes := binary.LittleEndian.Uint32(out[16:]); nodes != binary.LittleEndian.Uint32(data[16:])+2 {
		t.Errorf("the header's node total is %d", nodes)
	}
	if a := grown.Find("A3"); a == nil || a.ID != 40 {
		t.Errorf("A3 reads as %+v after the add", a)
	}
}

func TestAddRefusesATakenID(t *testing.T) {
	lib, err := entitylib.Read(library())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Add(20, named("Twice")); err == nil {
		t.Fatal("no error")
	}
}

func TestReadRefusesOtherFiles(t *testing.T) {
	if _, err := entitylib.Read([]byte("not a library at all, though long enough")); err == nil {
		t.Fatal("no error")
	}
}
