// Spawnable lists the vehicles Watch Dogs 2 can spawn, with the archetype SpawnEntityFromArchetype takes for each, from
// its vehicle spawn database generated\databases\generic\vehiclespawninfo.lib.
//
// The database is an FCB version 3 file whose field names are not known, so ParseSpawnable does not walk its tree: it
// finds every archetype by its form and takes the name written just before it. Both are strings written as
//
//	u8 length    the text's bytes and the closing zero
//	text         ASCII, then a zero
//
// an archetype being a GUID in braces, "{92526005-ce57-45d0-a5e2-615144cc3855}", and its name a printable string of
// at least 3 bytes ending within 64 bytes before it (WD2 1.17's database, a few field bytes apart). A name repeated
// keeps its first archetype; names holding DONOTUSE are left out, as the game marks entries not to use.

package vehicle

import (
	"errors"
	"sort"
	"strings"

	"github.com/wrenchcore/disrupt/archive"
)

const databasePath = `generated\databases\generic\vehiclespawninfo.lib`

// Spawnable is one kind of vehicle the game can spawn, from its vehicle spawn database.
type Spawnable struct {
	// Name as the game calls it, such as "Traffic.WorkVan_01" or "Agile.04.04_Reward.ForCarOnDemand".
	Name string
	// Archetype is what Spawn takes, such as "{92526005-ce57-45d0-a5e2-615144cc3855}".
	Archetype string
}

// ReadSpawnable lists the vehicles in the game's archives, mods included, sorted by name. Entries the game marks
// DONOTUSE are left out.
func ReadSpawnable(s archive.Stack) ([]Spawnable, error) {
	data, ok, err := s.Read(databasePath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("vehicle: the game has no vehicle spawn database")
	}
	list := ParseSpawnable(data)
	if len(list) == 0 {
		return nil, errors.New("vehicle: the vehicle spawn database lists no vehicles")
	}
	return list, nil
}

const guidLength = len("{00000000-0000-0000-0000-000000000000}")

// ParseSpawnable reads the database. Each entry stores its name and its archetype as strings, each written as a
// length byte (counting the closing zero) and the text; the archetype follows its name within a few bytes.
func ParseSpawnable(data []byte) []Spawnable {
	seen := map[string]bool{}
	var out []Spawnable
	for at := 1; at+guidLength < len(data); at++ {
		if data[at] != '{' || int(data[at-1]) != guidLength+1 || data[at+guidLength] != 0 ||
			data[at+guidLength-1] != '}' || !isGUID(data[at:at+guidLength]) {
			continue
		}
		name := nameBefore(data, at-1)
		if name == "" || strings.Contains(name, "DONOTUSE") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Spawnable{Name: name, Archetype: string(data[at : at+guidLength])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func isGUID(b []byte) bool {
	for i, c := range b[1 : len(b)-1] {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !strings.ContainsRune("0123456789abcdefABCDEF", rune(c)) {
			return false
		}
	}
	return true
}

// The name sits at most this far before the archetype's length byte.
const nameReach = 64

// nameBefore finds the nearest length-prefixed, zero-terminated printable string ending before end.
func nameBefore(data []byte, end int) string {
	for stop := end - 1; stop >= max(0, end-nameReach); stop-- {
		if data[stop] != 0 {
			continue
		}
		for start := stop - 1; start > max(0, stop-nameReach); start-- {
			c := data[start]
			if c < 0x20 || c > 0x7e {
				break
			}
			if int(data[start-1]) == stop-start+1 && stop-start >= 3 {
				return string(data[start:stop])
			}
		}
	}
	return ""
}
