// Tests of ParseModels, Models.Of and Model.Class. No game file is checked in, so the profiler table is built as a tree
// of rml nodes with the sections of four models from WD2 1.17's table and a parent section without a model:
//
//   - a model is found from its entity name, from a variant's name by its parent, across the table's and the entity's
//     different spelling ("Crossover", "CrossOver"), and by a suffix ("FishingBoat_01" in "Sea_FishingBoat_01");
//   - a vehicle the table does not name, and an entity name of one part, find nothing;
//   - a kind maps to its class, and a kind not in the table, or none, is a car.

package vehicle

import (
	"testing"

	"github.com/wrenchcore/disrupt/rml"
)

func attr(name, value string) rml.Attr { return rml.Attr{Name: name, Value: value} }

func section(key, kind, make, name string) *rml.Node {
	str := func(enum, value string) *rml.Node {
		return &rml.Node{Name: "string", Attrs: []rml.Attr{attr("enum", enum), attr("value", value)}}
	}
	return &rml.Node{Name: "section", Attrs: []rml.Attr{attr("name", modelSection+key)},
		Children: []*rml.Node{str("Description", kind), str("Status", make), str("Name", name)}}
}

func TestModelsMatchEntityNames(t *testing.T) {
	root := &rml.Node{Name: "root", Children: []*rml.Node{
		{Name: "section", Attrs: []rml.Attr{attr("name", "PROFILER_SPECIFIC.OBJECTS.VEHICLES")}},
		section("Agile_02", "Sports Car", "Targ Motors", "Kirsher"),
		section("Muscle_04", "Muscle Car", "Mercury", "Stinger"),
		section("Traffic_Crossover_01", "Crossover", "Ingersoll", "Nomad"),
		section("Sea_FishingBoat_01", "Boat", "", "Fishing Boat"),
	}}
	models := ParseModels(root)
	for entity, want := range map[string]string{
		"Vehicle_Agile.Agile.Agile_02":                    "Kirsher",
		"Vehicle_Muscle.Muscle.Muscle_04.Muscle_04_Umeni": "Stinger",
		"Vehicle_Traffic.Traffic.Traffic_CrossOver_01":    "Nomad",
		"Vehicle_Boat.Vehicle_Boat.FishingBoat_01":        "Fishing Boat",
		"Vehicle_Special.Vehicle_Special.ScissorLift_01":  "",
		"Vehicle_Agile": "",
	} {
		got, ok := models.Of(entity)
		if got.Name != want || ok != (want != "") {
			t.Errorf("%s: got %+v, %v", entity, got, ok)
		}
	}
}

func TestClassComesFromTheKind(t *testing.T) {
	for kind, want := range map[string]Class{
		"Muscle Car": ClassSports, "Motorcycle": ClassMotorcycle, "Sailboat": ClassBoat, "Standard Vehicle": ClassCar,
		"": ClassCar,
	} {
		if got := (Model{Kind: kind}).Class(); got != want {
			t.Errorf("%q: %s, want %s", kind, got, want)
		}
	}
}
