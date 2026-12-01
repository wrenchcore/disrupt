// Package entitylib reads Watch Dogs 2's entity library, the archetypes SpawnEntityFromArchetype spawns, and adds
// archetypes to it: worlds\san_francisco\generated\entitylibrary.fcb and its copy entitylibrary_rt.fcb (WD2 1.17,
// read and grown in the game, as of 2026-11-28).
//
// The file is an index around an FCB version 5 tree (package fcb):
//
//	u32       offset of the index from the file's start
//	u32       count of the index's entries
//	FCB v5    header, then the root, whose children are groups of archetypes
//	index     an entry per archetype, sorted by id:
//	            u64   the archetype's id, which SpawnEntityFromArchetype takes as "0x" and 16 hex digits (code,
//	                  sub_4b09c20)
//	            u32   offset of the archetype's node, counted from the FCB header
//	            u16   the nodes of its subtree
//	            u16   the same less one
//
// An archetype is an entity node whose subtree names it (fcb.FieldName, such as "AIAgentZone") and holds its
// components under a node of hash Components. Add appends a node to the last group, which its count must allow to
// grow in place, grows the FCB header's two totals by the node's counts and writes the index anew.
package entitylib

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/wrenchcore/disrupt/fcb"
)

// Paths are the library and its copy in the game's archives; the game reads both, so they change together.
var Paths = []string{
	`worlds\san_francisco\generated\entitylibrary.fcb`,
	`worlds\san_francisco\generated\entitylibrary_rt.fcb`,
}

// Components is the hash of the node an entity's components hang under.
const Components uint32 = 0xa115f62d

const (
	prefix    = 8
	entrySize = 16
)

// Archetype is one entry of the library.
type Archetype struct {
	ID uint64
	// Node is the archetype's node, its subtree included.
	Node   *fcb.Node
	at     int
	counts [2]uint16
}

// Library is an entity library read from its bytes.
type Library struct {
	data       []byte
	index      int
	Archetypes []Archetype
}

// Read reads an entity library.
func Read(data []byte) (*Library, error) {
	if len(data) < prefix+fcb.HeaderSize || binary.LittleEndian.Uint32(data[prefix:]) != fcb.Magic {
		return nil, errors.New("entitylib: not an entity library")
	}
	index := int(binary.LittleEndian.Uint32(data))
	count := int(binary.LittleEndian.Uint32(data[4:]))
	if index < prefix || index+count*entrySize != len(data) {
		return nil, fmt.Errorf("entitylib: %d entries at %#x do not end the file of %d bytes", count, index, len(data))
	}
	lib := &Library{data: data, index: index}
	for i := range count {
		e := data[index+i*entrySize:]
		a := Archetype{
			ID:     binary.LittleEndian.Uint64(e),
			at:     prefix + int(binary.LittleEndian.Uint32(e[8:])),
			counts: [2]uint16{binary.LittleEndian.Uint16(e[12:]), binary.LittleEndian.Uint16(e[14:])},
		}
		node, _, err := fcb.ReadV5(data, a.at)
		if err != nil {
			return nil, fmt.Errorf("entitylib: archetype %#016x: %w", a.ID, err)
		}
		a.Node = node
		lib.Archetypes = append(lib.Archetypes, a)
	}
	return lib, nil
}

// Find is the archetype named name, nil when none is.
func (l *Library) Find(name string) *Archetype {
	for i := range l.Archetypes {
		if l.Archetypes[i].Node.Named(name) != nil {
			return &l.Archetypes[i]
		}
	}
	return nil
}

// Add returns the library's bytes with entry added as the archetype id, refusing an id the library has.
func (l *Library) Add(id uint64, entry *fcb.Node) ([]byte, error) {
	for _, a := range l.Archetypes {
		if a.ID == id {
			return nil, fmt.Errorf("entitylib: an archetype has the id %#016x already", id)
		}
	}
	root, end, err := fcb.ReadV5(l.data, prefix+fcb.HeaderSize)
	if err != nil {
		return nil, err
	}
	if len(root.Children) == 0 {
		return nil, errors.New("entitylib: no group of archetypes")
	}
	group := root.Children[len(root.Children)-1]
	if l.data[group.At] != 0xff {
		return nil, errors.New("entitylib: the last group's count is too short to grow in place")
	}
	if end > l.index {
		return nil, errors.New("entitylib: the tree runs into the index")
	}
	nodes := entry.Count()
	out := bytes.Clone(l.data[:end])
	binary.LittleEndian.PutUint32(out[group.At:], uint32(len(group.Children)+1)<<8|0xff)
	at := len(out)
	out = fcb.AppendV5(out, entry)
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	totals := prefix + 8
	for i, grow := range []int{nodes, nodes - 1} {
		p := totals + 4*i
		binary.LittleEndian.PutUint32(out[p:], binary.LittleEndian.Uint32(out[p:])+uint32(grow))
	}
	entries := append(slices.Clone(l.Archetypes), Archetype{ID: id, at: at,
		counts: [2]uint16{uint16(nodes), uint16(nodes - 1)}})
	slices.SortFunc(entries, func(a, b Archetype) int { return cmp.Compare(a.ID, b.ID) })
	binary.LittleEndian.PutUint32(out, uint32(len(out)))
	binary.LittleEndian.PutUint32(out[4:], uint32(len(entries)))
	for _, e := range entries {
		out = binary.LittleEndian.AppendUint64(out, e.ID)
		out = binary.LittleEndian.AppendUint32(out, uint32(e.at-prefix))
		out = binary.LittleEndian.AppendUint16(out, e.counts[0])
		out = binary.LittleEndian.AppendUint16(out, e.counts[1])
	}
	return out, nil
}
