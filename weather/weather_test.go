// Tests of ParsePresets on a database written with fcb.WriteV3 in the shape of WD2 1.17's weatherpreset.lib: a node per
// preset under the root, with its id, its name and a curve child, as the game's file holds them.
//
//	TestParsePresetsReadsNamesAndIDs   presets come sorted by name with their ids as the engine takes them; a node
//	                                   without an id or a name is left out, and a name twice keeps its first id
//	TestParsePresetsRefusesNoFCB       bytes that are no FCB fail instead of reading as no presets

package weather_test

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/wrenchcore/disrupt/fcb"
	"github.com/wrenchcore/disrupt/weather"
)

func presetNode(name string, id uint64) *fcb.Node {
	raw := make([]byte, 8)
	binary.LittleEndian.PutUint64(raw, id)
	attrs := []fcb.Attr{{Hash: fcb.Hash("text_hidName"), Data: append([]byte(name), 0)}}
	if id != 0 {
		attrs = append(attrs, fcb.Attr{Hash: fcb.FieldID, Data: raw})
	}
	return &fcb.Node{Hash: 0x72de4948, Attrs: attrs, Children: []*fcb.Node{{Hash: 0x86c53c24}}}
}

func TestParsePresetsReadsNamesAndIDs(t *testing.T) {
	root := &fcb.Node{Hash: 0xa90f3bcc, Children: []*fcb.Node{
		presetNode("SanFran.Clear.Rain_Medium", 9223372049129746049),
		presetNode("SanFran.Clear.Sunny", 9223372049129746050),
		presetNode("NoID", 0),
		presetNode("SanFran.Clear.Sunny", 1),
	}}
	got, err := weather.ParsePresets(fcb.WriteV3(root))
	if err != nil {
		t.Fatal(err)
	}
	want := []weather.Preset{
		{Name: "SanFran.Clear.Rain_Medium", ID: "WeatherPreset.9223372049129746049"},
		{Name: "SanFran.Clear.Sunny", ID: "WeatherPreset.9223372049129746050"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParsePresetsRefusesNoFCB(t *testing.T) {
	if _, err := weather.ParsePresets([]byte("not a database")); err == nil {
		t.Fatal("no error")
	}
}
