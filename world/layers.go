// Layers reads the entities of Watch Dogs 2's world layers, the parts of the world the game loads and unloads as a
// whole, such as a building's interior, so a tool can list what a layer places and where.
//
// A layer is worlds\san_francisco\generated\wlu\wlu_data_<name>.wlu in the archives; the archives keep only the hash
// of that path, and the game keeps no list of layers: LoadLMALayer builds the path from the name it is given. The
// names in layers.txt are those of every such path in Gibbed's WatchDogs2-File-Lists, lowercase and sorted, one a line.
// A layer file is
//
//	u32 magic 0xF62113D5, 12 bytes not read
//	an FCB version 5 file (package fcb): header, then the tree
//
// as WLUManager's WluParser_WD2 decodes it. Every node of hash 0x0984415E in the tree is an entity; of its fields
// Entities keeps
//
//	0x1FE8D41C  u64 id (fcb.FieldID)
//	0xB9295CC7  zero-terminated name (fcb.FieldName)
//	0xD2B3429E  zero-terminated class; 0x33BFDAE7 the same where the first is missing
//	0x32D620A2  float32 x, y, z of its position
//
// A node the tree shares by a back reference is listed once, where it was written.

package world

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/wrenchcore/disrupt/archive"
	"github.com/wrenchcore/disrupt/fcb"
)

//go:embed layers.txt
var layerNames string

const layerPath = `worlds\san_francisco\generated\wlu\wlu_data_`

const (
	wluMagic       = 0xF62113D5
	wluHeader      = 16
	nodeEntity     = 0x0984415E
	fieldClass     = 0xD2B3429E
	fieldClassText = 0x33BFDAE7
	fieldPosition  = 0x32D620A2
)

// LayerNames are the world layers the game ships, by the name LoadLMALayer and the like take.
func LayerNames() []string { return strings.Fields(layerNames) }

// Entity is one object placed in a layer.
type Entity struct {
	ID       uint64
	Class    string
	Name     string
	Position [3]float64
}

// ReadLayers returns the entities of every layer keep accepts, as the archives in s hold them now.
// A layer no archive holds is left out.
func ReadLayers(s archive.Stack, keep func(layer string) bool) (map[string][]Entity, error) {
	layers := map[string][]Entity{}
	for _, name := range LayerNames() {
		if !keep(name) {
			continue
		}
		data, ok, err := s.Read(layerPath + name + ".wlu")
		if err != nil {
			return nil, errors.Join(errors.New(name), err)
		}
		if !ok {
			continue
		}
		entities, err := Entities(data)
		if err != nil {
			return nil, errors.Join(errors.New(name), err)
		}
		layers[name] = entities
	}
	return layers, nil
}

// LayerFile is a layer's file in the game's archives.
func LayerFile(layer string) string { return layerPath + layer + ".wlu" }

// EntityNode reads the node of the entity named name in a layer of the game's archives, its components and all, such
// as to copy them into an archetype.
func EntityNode(s archive.Stack, layer, name string) (*fcb.Node, error) {
	data, ok, err := s.Read(LayerFile(layer))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("world: the archives hold no layer %s", layer)
	}
	root, err := layerRoot(data)
	if err != nil {
		return nil, err
	}
	n := root.Named(name)
	if n == nil {
		return nil, fmt.Errorf("world: layer %s holds no entity named %s", layer, name)
	}
	return n, nil
}

func layerRoot(data []byte) (*fcb.Node, error) {
	if len(data) < wluHeader+fcb.HeaderSize || binary.LittleEndian.Uint32(data) != wluMagic ||
		binary.LittleEndian.Uint32(data[wluHeader:]) != fcb.Magic {
		return nil, errors.New("world: not a world layer")
	}
	root, _, err := fcb.ReadV5(data, wluHeader+fcb.HeaderSize)
	return root, err
}

// Entities lists the entities of a layer file in the order the tree holds them.
func Entities(data []byte) ([]Entity, error) {
	root, err := layerRoot(data)
	if err != nil {
		return nil, err
	}
	var out []Entity
	seen := map[int]bool{}
	var walk func(n *fcb.Node)
	walk = func(n *fcb.Node) {
		if seen[n.At] {
			return
		}
		seen[n.At] = true
		if n.Hash == nodeEntity {
			out = append(out, entity(n))
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out, nil
}

func entity(n *fcb.Node) Entity {
	var e Entity
	for _, a := range n.Attrs {
		switch {
		case a.Hash == fcb.FieldID && len(a.Data) == 8:
			e.ID = binary.LittleEndian.Uint64(a.Data)
		case a.Hash == fcb.FieldName:
			e.Name = text(a.Data)
		case (a.Hash == fieldClass || a.Hash == fieldClassText) && e.Class == "":
			e.Class = text(a.Data)
		case a.Hash == fieldPosition && len(a.Data) == 12:
			for axis := range 3 {
				e.Position[axis] = float64(math.Float32frombits(binary.LittleEndian.Uint32(a.Data[axis*4:])))
			}
		}
	}
	return e
}

func text(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return strings.ToValidUTF8(string(b), "�")
}
