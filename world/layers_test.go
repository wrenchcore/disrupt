// Tests of Entities. No game file is checked in, so each layer is built by hand from the layout in layers.go and
// package fcb's version 5:
//
//   - an entity two levels down keeps its id, name, class (from the second class field) and position;
//   - a node whose attributes take more than 64 KiB, so its 16-bit size reads 0, still has its children read;
//   - a node the tree shares by a back reference is listed once;
//   - a file that is no layer is an error.

package world

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/wrenchcore/disrupt/fcb"
)

func size(n int) []byte {
	if n < 0xFE {
		return []byte{byte(n)}
	}
	return binary.LittleEndian.AppendUint32(nil, uint32(n)<<8|0xFF)
}

type attr struct {
	hash  uint32
	value []byte
}

func node(hash uint32, attrs []attr, children ...[]byte) []byte {
	body := []byte{byte(len(attrs))}
	for _, a := range attrs {
		body = binary.LittleEndian.AppendUint32(body, a.hash)
	}
	for _, a := range attrs {
		body = append(body, size(len(a.value))...)
		body = append(body, a.value...)
	}
	out := []byte{byte(len(children))}
	out = binary.LittleEndian.AppendUint32(out, hash)
	declared := len(body)
	if declared > 0xFFFF {
		declared = 0
	}
	out = binary.LittleEndian.AppendUint16(out, uint16(declared))
	out = append(out, body...)
	for _, c := range children {
		out = append(out, c...)
	}
	return out
}

func wlu(tree []byte) []byte {
	out := binary.LittleEndian.AppendUint32(nil, wluMagic)
	out = append(out, make([]byte, 12)...)
	out = append(out, "nbCF"...)
	out = append(out, make([]byte, 12)...)
	return append(out, tree...)
}

func TestReadsNestedEntities(t *testing.T) {
	var position []byte
	for _, v := range []float32{819.5, 1763.25, 23} {
		position = binary.LittleEndian.AppendUint32(position, math.Float32bits(v))
	}
	door := node(nodeEntity, []attr{
		{fcb.FieldID, binary.LittleEndian.AppendUint64(nil, 9223372056625328354)},
		{fcb.FieldName, []byte("Hackable_Door.Keypad_19\x00")},
		{fieldClassText, []byte("nophyshackableentity\x00")},
		{fieldPosition, position},
	})
	root := node(0xB9E14304, nil, node(0x12345678, nil, door))
	got, err := Entities(wlu(root))
	if err != nil {
		t.Fatal(err)
	}
	want := Entity{ID: 9223372056625328354, Class: "nophyshackableentity", Name: "Hackable_Door.Keypad_19",
		Position: [3]float64{819.5, 1763.25, 23}}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v", got)
	}
}

func TestReadsPastAttributeBlocksOver64KiB(t *testing.T) {
	door := node(nodeEntity, []attr{{fcb.FieldID, binary.LittleEndian.AppendUint64(nil, 7)}})
	big := node(0x11111111, []attr{{0x22222222, make([]byte, 70000)}}, door)
	got, err := Entities(wlu(node(0xB9E14304, nil, big)))
	if err != nil || len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestListsASharedEntityOnce(t *testing.T) {
	door := node(nodeEntity, []attr{{fcb.FieldID, binary.LittleEndian.AppendUint64(nil, 7)}})
	// The root's header is 8 bytes (count, hash, size, attribute count), so the door starts at 8 in the tree; the
	// reference stands right after it.
	tree := node(0xB9E14304, nil, door)
	tree[0] = 2
	back := len(tree) - 8
	tree = append(tree, 0xFE, byte(back), byte(back>>8), byte(back>>16))
	got, err := Entities(wlu(tree))
	if err != nil || len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestRejectsOtherFiles(t *testing.T) {
	if _, err := Entities([]byte("not a layer at all, just some bytes")); err == nil {
		t.Fatal("expected an error")
	}
}
