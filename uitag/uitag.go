// Package uitag reads the icons Watch Dogs 2 draws inside its texts from its UI tag database,
// generated\databases\generic\uitagdb.lib: a tag such as [CONTRACTICON] at the start of a text, such as a HUD notice's,
// is drawn as that icon.
//
// The database is an FCB version 3 tree (package fcb). Each tag is a node holding, among other fields (WD2 1.17's
// database, read on 2026-12-01):
//
//	text_hidName   zero-terminated text, the tag's name by kind: "Icons.Contract", "Actions.RC Lower" (a control
//	               button), "Colors.Blue"
//	0xa788fd38     zero-terminated text, the tag as a text holds it, such as "[CONTRACTICON]"; the field's name is not
//	               known
//
// An icon's node has a child describing its image (CUITagImageDescriptor). ParseIcons takes every node whose name is
// under "Icons." and whose tag is in square brackets; a name already taken keeps its first tag.
package uitag

import (
	"bytes"
	"errors"
	"sort"
	"strings"

	"github.com/wrenchcore/disrupt/archive"
	"github.com/wrenchcore/disrupt/fcb"
)

// DatabasePath is the UI tag database's path in the game's archives.
const DatabasePath = `generated\databases\generic\uitagdb.lib`

const iconPrefix = "Icons."

var (
	fieldName = fcb.Hash("text_hidName")
	fieldTag  = uint32(0xa788fd38)
)

// Icon is one icon the game draws where its tag stands in a text.
type Icon struct {
	// Name as the game calls it, such as "Contract" or "Faction Corrupt Cops".
	Name string
	// Tag stands for the icon in a text, such as "[CONTRACTICON]".
	Tag string
}

// ReadIcons lists the icons in the game's archives, mods included, sorted by name.
func ReadIcons(s archive.Stack) ([]Icon, error) {
	data, ok, err := s.Read(DatabasePath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("uitag: the game has no UI tag database")
	}
	list, err := ParseIcons(data)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("uitag: the UI tag database lists no icons")
	}
	return list, nil
}

// ParseIcons reads the database's icons, sorted by name.
func ParseIcons(data []byte) ([]Icon, error) {
	root, _, err := fcb.ReadV3(data)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Icon
	var walk func(n *fcb.Node)
	walk = func(n *fcb.Node) {
		name, tag := text(n, fieldName), text(n, fieldTag)
		if strings.HasPrefix(name, iconPrefix) && strings.HasPrefix(tag, "[") && strings.HasSuffix(tag, "]") {
			name = strings.TrimPrefix(name, iconPrefix)
			if !seen[name] {
				seen[name] = true
				out = append(out, Icon{Name: name, Tag: tag})
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// FindIcon returns the icon of the given name, such as "Contract".
func FindIcon(list []Icon, name string) (Icon, bool) {
	for _, i := range list {
		if i.Name == name {
			return i, true
		}
	}
	return Icon{}, false
}

// text is the zero-terminated text of n's attribute hash, "" when n has none.
func text(n *fcb.Node, hash uint32) string {
	for _, a := range n.Attrs {
		if a.Hash == hash {
			if end := bytes.IndexByte(a.Data, 0); end >= 0 {
				return string(a.Data[:end])
			}
			return string(a.Data)
		}
	}
	return ""
}
