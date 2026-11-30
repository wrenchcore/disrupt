// Models names Watch Dogs 2's vehicle models in English, as the game's profiler table profiler\profilertable.rml
// (binary XML, package rml) holds them, so a tool can show "Targ Motors Kirsher" for "Vehicle_Agile.Agile.Agile_02".
//
// Each model is a section of the table:
//
//	<section name="PROFILER_SPECIFIC.OBJECTS.VEHICLES.<key>">
//	  <string enum="Status" value="<make>"/>
//	  <string enum="Name" value="<name>"/>
//	  <string enum="Description" value="<kind>"/>
//	</section>
//
// at any depth; a section without a name is left out. Keys and entity names spell a model apart in case and
// underscores, so both are compared without them; a vehicle entity's name is matched from its last part back
// (Models.Of). The class of a model comes from its kind by a fixed table of the kinds WD2 1.17's table uses.

package vehicle

import (
	"errors"
	"strings"

	"github.com/wrenchcore/disrupt/archive"
	"github.com/wrenchcore/disrupt/rml"
)

const profilerPath = `profiler\profilertable.rml`

// The profiler's section of a vehicle model is named this, then the model, such as "Agile_02".
const modelSection = "PROFILER_SPECIFIC.OBJECTS.VEHICLES."

// Model is a vehicle model as the game's profiler names it, in English: Make "Targ Motors", Name "Kirsher", Kind
// "Sports Car". A field the profiler leaves out is "".
type Model struct {
	Make string `json:"make"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Class is the sort of vehicle a model is, for picking an icon or a behaviour.
type Class string

const (
	ClassCar        Class = "car"
	ClassSports     Class = "sports"
	ClassOffroad    Class = "offroad"
	ClassTruck      Class = "truck"
	ClassPolice     Class = "police"
	ClassAmbulance  Class = "ambulance"
	ClassMotorcycle Class = "motorcycle"
	ClassBoat       Class = "boat"
	ClassHelicopter Class = "helicopter"
	ClassTrain      Class = "train"
	ClassDrone      Class = "drone"
)

// The profiler's kinds, such as "Muscle Car" or "Sailboat", by the class each tells; a kind not listed is a car.
var classByKind = map[string]Class{
	"Sports Car": ClassSports, "Performance Car": ClassSports, "Performance": ClassSports, "Muscle Car": ClassSports,
	"Off-road": ClassOffroad, "Heavy Vehicle": ClassTruck, "Police Vehicle": ClassPolice, "Ambulance": ClassAmbulance,
	"Motorcycle": ClassMotorcycle, "Boat": ClassBoat, "Sailboat": ClassBoat, "Helicopter": ClassHelicopter,
	"Railroad vehicle": ClassTrain, "Wheeled Drone": ClassDrone, "Security Drone": ClassDrone, "Quadcopter": ClassDrone,
}

// Class tells the model's class from its Kind.
func (m Model) Class() Class {
	if c, ok := classByKind[m.Kind]; ok {
		return c
	}
	return ClassCar
}

// Models lists the vehicle models of the game's profiler table.
type Models struct{ byKey map[string]Model }

// ReadModels reads the vehicle models from the game's archives, mods included.
func ReadModels(s archive.Stack) (Models, error) {
	data, ok, err := s.Read(profilerPath)
	if err != nil {
		return Models{}, err
	}
	if !ok {
		return Models{}, errors.New("vehicle: the game has no profiler table")
	}
	root, err := rml.Parse(data)
	if err != nil {
		return Models{}, err
	}
	return ParseModels(root), nil
}

// ParseModels reads the vehicle models of a parsed profiler table.
func ParseModels(root *rml.Node) Models {
	m := Models{byKey: map[string]Model{}}
	var walk func(n *rml.Node)
	walk = func(n *rml.Node) {
		if key, ok := strings.CutPrefix(n.Attr("name"), modelSection); ok && n.Name == "section" {
			var model Model
			for _, c := range n.Children {
				switch c.Attr("enum") {
				case "Status":
					model.Make = c.Attr("value")
				case "Name":
					model.Name = c.Attr("value")
				case "Description":
					model.Kind = c.Attr("value")
				}
			}
			if model.Name != "" {
				m.byKey[normalize(key)] = model
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return m
}

// The table's keys and the entities' names spell the same model apart: "Traffic_Crossover_01" and
// "Traffic_CrossOver_01", "Traffic_DeliveryTruck_01" and "Traffic_Delivery_Truck_01".
func normalize(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }

// Of finds the model of a vehicle by its entity name, such as State.Entity gives:
// "Vehicle_Agile.Agile.Agile_02", or a variant like "Vehicle_Muscle.Muscle.Muscle_04.Muscle_04_Umeni", whose model
// is its parent's. The last name the table knows wins; a boat's "FishingBoat_01" is the table's
// "Sea_FishingBoat_01". ok is false for a vehicle the table does not name.
func (m Models) Of(entity string) (model Model, ok bool) {
	parts := strings.Split(entity, ".")
	for i := len(parts) - 1; i >= 1; i-- {
		part := normalize(parts[i])
		if model, ok := m.byKey[part]; ok {
			return model, true
		}
		var found []Model
		for key, model := range m.byKey {
			if strings.HasSuffix(key, part) {
				found = append(found, model)
			}
		}
		if len(found) == 1 {
			return found[0], true
		}
	}
	return Model{}, false
}
