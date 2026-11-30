// Package vehicle reads Watch Dogs 2's vehicle lists from its archives: what it can spawn, with the archetype
// SpawnEntityFromArchetype takes, and the English make, name and kind of each model, so tools and mods can spawn a
// vehicle by name and show what a vehicle is.
//
// What each file does:
//
//	spawnable.go  the vehicle spawn database: name and archetype of every vehicle the game can spawn
//	models.go     the profiler table's vehicle models: make, name, kind and class, looked up by entity name
package vehicle
