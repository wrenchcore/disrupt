// Tests of Parse and XML. No game file is checked in, so the sample is built by hand from the layout in rml.go: a
// root with one attribute and one child with text, its string table size written in the long form of a packed
// number, which covers both forms.
//
// The broken cases cut the file inside the nodes and inside the string table, make the node count disagree with the
// header, put a non-zero first number on an attribute, and hand Parse text XML; each must fail rather than return a
// partial tree.

package rml

import (
	"bytes"
	"testing"
)

// table is the string table of sample: offsets 0 "", 1 "root", 6 "a", 8 "b", 10 "child", 16 "text".
var table = []byte("\x00root\x00a\x00b\x00child\x00text\x00")

// sample is <root a="b"><child>text</child></root>, its table size written as a long number.
func sample() []byte {
	d := []byte{0, 0, 0xFF, byte(len(table)), 0, 0, 0, 2, 1}
	d = append(d, 1, 0, 1, 1, 0, 6, 8) // root: name, value, 1 attribute, 1 child; the attribute
	d = append(d, 10, 16, 0, 0)        // child: name, value, no attributes, no children
	return append(d, table...)
}

func TestParseReadsNodesAttributesAndText(t *testing.T) {
	root, err := Parse(sample())
	if err != nil {
		t.Fatal(err)
	}
	if root.Name != "root" || root.Attr("a") != "b" || root.Attr("missing") != "" || len(root.Children) != 1 {
		t.Fatalf("root %+v", root)
	}
	if c := root.Children[0]; c.Name != "child" || c.Value != "text" || len(c.Attrs) != 0 {
		t.Fatalf("child %+v", c)
	}
	want := "<root a=\"b\">\n  <child>text</child>\n</root>\n"
	if got := root.XML(); got != want {
		t.Fatalf("XML %q, want %q", got, want)
	}
}

func TestParseRefusesBrokenFiles(t *testing.T) {
	good := sample()
	for name, d := range map[string][]byte{
		"text XML":        []byte("<root/>"),
		"wrong counts":    append(append([]byte{}, good[:7]...), append([]byte{3}, good[8:]...)...),
		"truncated nodes": good[:12],
		"truncated table": good[:len(good)-3],
		"attribute flag":  bytes.Replace(bytes.Clone(good), []byte{1, 1, 0, 6, 8}, []byte{1, 1, 5, 6, 8}, 1),
	} {
		if _, err := Parse(d); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}
