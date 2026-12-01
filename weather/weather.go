// Package weather reads the weather presets Watch Dogs 2 can switch to from its weather preset database,
// generated\databases\generic\weatherpreset.lib, so a mod can offer them by name.
//
// The database is an FCB version 3 tree (package fcb) whose root holds a node per preset with, among its fields and
// its curves (WD2 1.17's database, read on 2026-12-01):
//
//	fcb.FieldID    u64, the preset's object id; the engine takes it as "WeatherPreset.<id>"
//	text_hidName   zero-terminated text, its name, such as "SanFran.Clear.Rain_Medium"
//
// A name already taken keeps its first preset.
package weather

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sort"
	"strconv"

	"github.com/wrenchcore/disrupt/archive"
	"github.com/wrenchcore/disrupt/fcb"
)

// DatabasePath is the weather preset database's path in the game's archives.
const DatabasePath = `generated\databases\generic\weatherpreset.lib`

var fieldName = fcb.Hash("text_hidName")

// Preset is one weather the game can switch to.
type Preset struct {
	// Name as the game calls it, such as "SanFran.Clear.Rain_Medium".
	Name string
	// ID is the preset as the engine takes it, such as "WeatherPreset.9223372049129746049".
	ID string
}

// ReadPresets lists the weather presets in the game's archives, mods included, sorted by name.
func ReadPresets(s archive.Stack) ([]Preset, error) {
	data, ok, err := s.Read(DatabasePath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("weather: the game has no weather preset database")
	}
	list, err := ParsePresets(data)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("weather: the weather preset database lists no presets")
	}
	return list, nil
}

// ParsePresets reads the database's presets, sorted by name.
func ParsePresets(data []byte) ([]Preset, error) {
	root, _, err := fcb.ReadV3(data)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Preset
	for _, n := range root.Children {
		name, id, ok := preset(n)
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Preset{Name: name, ID: "WeatherPreset." + strconv.FormatUint(id, 10)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func preset(n *fcb.Node) (name string, id uint64, ok bool) {
	var hasName, hasID bool
	for _, a := range n.Attrs {
		switch {
		case a.Hash == fieldName:
			end := bytes.IndexByte(a.Data, 0)
			if end < 0 {
				end = len(a.Data)
			}
			name, hasName = string(a.Data[:end]), end > 0
		case a.Hash == fcb.FieldID && len(a.Data) == 8:
			id, hasID = binary.LittleEndian.Uint64(a.Data), true
		}
	}
	return name, id, hasName && hasID
}
