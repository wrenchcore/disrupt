// Package world reads Watch Dogs 2's world from its archives: the entities of its world layers and the road network
// its drivers follow, so tools and mods can find what stands where and the way by road between two places.
//
// What each file does:
//
//	layers.go   the names of every world layer (layers.txt) and the entities a layer places
//	roads.go    the lanes of the road network, ways by road between two points and the place behind one
//
// Loading and unloading layers in the running game is not here: it needs the game.
package world
