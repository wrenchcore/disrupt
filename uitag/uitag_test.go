// Tests of ParseIcons on a database written with fcb.WriteV3 in the shape of WD2 1.17's uitagdb.lib: tag nodes under
// a root, each with its name, its tag and an image child, as the game's file holds them.
//
//	TestParseIconsTakesIconsOnly   icons come sorted by name without their prefix; a control button, a colour and a
//	                               tag out of brackets are left out, and a name twice keeps its first tag
//	TestParseIconsRefusesNoFCB     bytes that are no FCB fail instead of reading as no icons
//	TestFindIcon                   an icon is found by its name, and a missing one is not

package uitag_test

import (
	"reflect"
	"testing"

	"github.com/wrenchcore/disrupt/fcb"
	"github.com/wrenchcore/disrupt/uitag"
)

func tagNode(name, tag string) *fcb.Node {
	return &fcb.Node{
		Hash: 0x72de4948,
		Attrs: []fcb.Attr{
			{Hash: fcb.Hash("text_hidName"), Data: append([]byte(name), 0)},
			{Hash: 0xa788fd38, Data: append([]byte(tag), 0)},
		},
		Children: []*fcb.Node{{Hash: 0xa31aa51d, Attrs: []fcb.Attr{{Hash: 0x286439cf,
			Data: append([]byte("CUITagImageDescriptor"), 0)}}}},
	}
}

func TestParseIconsTakesIconsOnly(t *testing.T) {
	root := &fcb.Node{Hash: 0xa90f3bcc, Children: []*fcb.Node{
		tagNode("Icons.Pawnshop", "[PAWNSHOPICON]"),
		tagNode("Icons.Contract", "[CONTRACTICON]"),
		tagNode("Actions.RC Lower", "[RC_LOWER]"),
		tagNode("Colors.Blue", "[BLUE]"),
		tagNode("Icons.Plain", "PLAIN"),
		tagNode("Icons.Contract", "[OTHER]"),
	}}
	got, err := uitag.ParseIcons(fcb.WriteV3(root))
	if err != nil {
		t.Fatal(err)
	}
	want := []uitag.Icon{{Name: "Contract", Tag: "[CONTRACTICON]"}, {Name: "Pawnshop", Tag: "[PAWNSHOPICON]"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseIconsRefusesNoFCB(t *testing.T) {
	if _, err := uitag.ParseIcons([]byte("not a database")); err == nil {
		t.Fatal("no error")
	}
}

func TestFindIcon(t *testing.T) {
	list := []uitag.Icon{{Name: "Contract", Tag: "[CONTRACTICON]"}}
	if icon, ok := uitag.FindIcon(list, "Contract"); !ok || icon.Tag != "[CONTRACTICON]" {
		t.Errorf("got %+v, %v", icon, ok)
	}
	if _, ok := uitag.FindIcon(list, "Nothing"); ok {
		t.Error("found a missing icon")
	}
}
