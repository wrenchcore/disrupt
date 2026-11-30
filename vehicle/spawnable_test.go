// Tests of ParseSpawnable. No game file is checked in, so the entries are built by hand as WD2 1.17's
// vehiclespawninfo.lib writes them: a length-prefixed name, 13 field bytes taken from that file, a length-prefixed
// archetype. Four entries prove the list is sorted by name, that a DONOTUSE entry is left out and that a repeated name
// is listed once.

package vehicle

import (
	"slices"
	"testing"
)

func entry(name, archetype string, between []byte) []byte {
	out := []byte{0x48, 0x49, byte(len(name) + 1)}
	out = append(out, name...)
	out = append(out, 0)
	out = append(out, between...)
	out = append(out, byte(len(archetype)+1))
	out = append(out, archetype...)
	return append(out, 0, 0x61, 0xc4)
}

func TestParsesNamesAndArchetypes(t *testing.T) {
	gap := []byte{0xc7, 0x5c, 0x29, 0xb9, 0x04, 0x97, 0x82, 0xff, 0xd3, 0x90, 0x59, 0x65, 0xe6}
	var data []byte
	data = append(data, entry("Traffic.WorkVan_01", "{92526005-ce57-45d0-a5e2-615144cc3855}", gap)...)
	data = append(data, entry("Agile.04.04_Reward.ForCarOnDemand", "{43c7452a-84c1-474f-9b78-49ac086ae386}", gap)...)
	data = append(data, entry("Muscle.Retro_Reward_DONOTUSE", "{d69c2626-6991-4e09-b470-e9162318c368}", gap)...)
	data = append(data, entry("Traffic.WorkVan_01", "{92526005-ce57-45d0-a5e2-615144cc3855}", gap)...)
	got := ParseSpawnable(data)
	want := []Spawnable{
		{"Agile.04.04_Reward.ForCarOnDemand", "{43c7452a-84c1-474f-9b78-49ac086ae386}"},
		{"Traffic.WorkVan_01", "{92526005-ce57-45d0-a5e2-615144cc3855}"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}
