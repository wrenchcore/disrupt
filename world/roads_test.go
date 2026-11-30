// Tests of ParseRoads, Route and Behind. No game file is checked in, so each network is built by fakeRoads from the
// lane layout in roads.go, with a record of another kind before the lanes:
//
//   - a way follows the lanes in their driving direction, round a one-way loop rather than against it;
//   - Behind walks back along the lanes leading to a point, and past a lane that ends where it starts;
//   - a way starts on the road beside the start, on the road at the player's height rather than on a bridge above,
//     never in a dead end, and on the lane the car faces;
//   - a way ends on the far lane of the road beside the end, not on the street round the corner, and keeps out of a
//     U-turn through a median;
//   - a file without lanes is an error.
//
// The cases come from what drivers did in the game, as the comments in roads.go tell.

package world

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// fakeRoads builds a road network file of lanes, each from its first point to its last, between records of another
// kind.
func fakeRoads(lanes ...[][3]float64) []byte {
	var b bytes.Buffer
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	le([]uint32{0xdeadbeef, 7, 7})
	for _, points := range lanes {
		le(uint32(len(points)))
		le([]uint32{laneTag, laneKind, uint32(len(points))})
		driven := 0.0
		for i, p := range points {
			if i > 0 {
				driven += flat(points[i-1], p)
			}
			le([]float32{float32(p[0]), float32(p[1]), float32(p[2]), float32(driven)})
		}
	}
	le(uint32(0))
	return b.Bytes()
}

// A one-way loop A → B → C → A of 100 m sides, and a dead end from B that leads nowhere back.
var (
	a, b, c, deadEnd = [3]float64{0, 0, 0}, [3]float64{100, 0, 0}, [3]float64{100, 100, 0}, [3]float64{100, -60, 0}
	loop             = fakeRoads(
		[][3]float64{a, {50, 0, 0}, b},
		[][3]float64{b, c},
		[][3]float64{c, a},
		[][3]float64{b, deadEnd},
	)
)

func TestRouteFollowsTheLanesTheirWay(t *testing.T) {
	r, err := ParseRoads(loop)
	if err != nil {
		t.Fatal(err)
	}
	// From A to C the lanes lead through B; the lane from C to A runs the other way.
	way, length, ok := r.Route(a, c, [2]float64{})
	if !ok {
		t.Fatal("no way from A to C")
	}
	if math.Abs(length-200) > 0.01 {
		t.Fatalf("length %g, want 200", length)
	}
	if flat(way[0], a) > 0.01 || flat(way[len(way)-1], c) > 0.01 || !passes(way, b) {
		t.Fatalf("way %v, want A through B to C", way)
	}
}

func TestBehindIsBackAlongTheLanesLeadingThere(t *testing.T) {
	r, err := ParseRoads(loop)
	if err != nil {
		t.Fatal(err)
	}
	// 3 m beside the lane from B to C, 40 m along it; 60 m back lies 20 m before B on the lane from A, running +X.
	at, runs, ok := r.Behind([3]float64{103, 40, 0}, 60)
	if !ok || flat(at, [3]float64{80, 0, 0}) > 0.01 || math.Abs(runs[0]-1) > 1e-9 || math.Abs(runs[1]) > 1e-9 {
		t.Fatalf("behind at %v running %v (ok %v), want (80, 0) running +X", at, runs, ok)
	}
}

func TestBehindPassesALaneEndingWhereItStarts(t *testing.T) {
	// The loop with a 0.2 m lane at B, both its ends at B's node, running nearer the way of the lane from B on than
	// the lane into B does, so going back from that lane would take it first.
	r, err := ParseRoads(fakeRoads(
		[][3]float64{b, {100.1, 0.15, 0}},
		[][3]float64{a, {50, 0, 0}, b},
		[][3]float64{b, c},
		[][3]float64{c, a},
	))
	if err != nil {
		t.Fatal(err)
	}
	at, _, ok := r.Behind([3]float64{103, 40, 0}, 60)
	if !ok || flat(at, [3]float64{80, 0, 0}) > 0.01 {
		t.Fatalf("behind at %v (ok %v), want (80, 0)", at, ok)
	}
}

func passes(way [][3]float64, p [3]float64) bool {
	for _, q := range way {
		if flat(q, p) < 0.01 {
			return true
		}
	}
	return false
}

func TestRouteStartsOnTheRoadBeside(t *testing.T) {
	r, err := ParseRoads(loop)
	if err != nil {
		t.Fatal(err)
	}
	// A car beside the middle of the lane from A to B starts there, not at a lane end across the block.
	way, length, ok := r.Route([3]float64{50, 3, 0}, c, [2]float64{})
	if !ok {
		t.Fatal("no way")
	}
	if flat(way[0], [3]float64{50, 0, 0}) > 0.01 || math.Abs(length-150) > 0.01 {
		t.Fatalf("way %v of %g m, want from (50, 0) and 150 m", way, length)
	}
}

func TestRouteStartsOnTheRoadAtThePlayersHeight(t *testing.T) {
	// A terrace 10 m above the ground loop, 4 m aside of the player, nearer than the ground's lane, joined to the
	// ground both ways so both are one network.
	ground := [][][3]float64{{{0, 0, 0}, {100, 0, 0}}, {{100, 0, 0}, {100, 100, 0}}, {{100, 100, 0}, {0, 0, 0}}}
	terrace := [][][3]float64{{{0, 0, 0}, {0, 10, 10}}, {{0, 10, 10}, {100, 10, 10}}, {{100, 10, 10}, {100, 0, 0}}}
	r, err := ParseRoads(fakeRoads(append(ground, terrace...)...))
	if err != nil {
		t.Fatal(err)
	}
	way, _, ok := r.Route([3]float64{50, 6, 0}, [3]float64{100, 50, 0}, [2]float64{})
	if !ok || way[0][2] != 0 {
		t.Fatalf("the way starts at %v, not on the ground", way[0])
	}
}

func TestRouteNeverStartsInADeadEnd(t *testing.T) {
	r, err := ParseRoads(loop)
	if err != nil {
		t.Fatal(err)
	}
	// The dead end's lane is the closest to the start, but leads nowhere back; the way starts at B.
	way, _, ok := r.Route([3]float64{100, -55, 0}, a, [2]float64{})
	if !ok {
		t.Fatal("no way out of the dead end's neighbourhood")
	}
	if flat(way[0], b) > 0.01 {
		t.Fatalf("the way starts at %v, not at B", way[0])
	}
}

func TestRouteStartsOnTheLaneTheCarFaces(t *testing.T) {
	// A two-way street: east along y = 0, west along y = 4, joined at both ends.
	r, err := ParseRoads(fakeRoads(
		[][3]float64{{0, 0, 0}, {100, 0, 0}},
		[][3]float64{{100, 0, 0}, {100, 4, 0}},
		[][3]float64{{100, 4, 0}, {0, 4, 0}},
		[][3]float64{{0, 4, 0}, {0, 0, 0}},
	))
	if err != nil {
		t.Fatal(err)
	}
	// The car stands nearer the westward lane but faces east.
	way, _, ok := r.Route([3]float64{50, 3, 0}, [3]float64{100, 0, 0}, [2]float64{1, 0})
	if !ok || flat(way[0], [3]float64{50, 0, 0}) > 0.01 {
		t.Fatalf("the way starts at %v, want (50, 0) on the eastward lane", way)
	}
}

func TestRouteEndsOnTheFarLaneOfTheRoadBeside(t *testing.T) {
	// A two-way street: east along y = 0, west along y = 4, joined at both ends.
	r, err := ParseRoads(fakeRoads(
		[][3]float64{{0, 0, 0}, {100, 0, 0}},
		[][3]float64{{100, 0, 0}, {100, 4, 0}},
		[][3]float64{{100, 4, 0}, {0, 4, 0}},
		[][3]float64{{0, 4, 0}, {0, 0, 0}},
	))
	if err != nil {
		t.Fatal(err)
	}
	// The player stands by the eastward lane; a car comes along the westward one.
	_, length, ok := r.Route([3]float64{80, 4, 0}, [3]float64{50, -2, 0}, [2]float64{-1, 0})
	if !ok || length > 31 {
		t.Fatalf("the way is %.0f m long, want 30 m along the westward lane", length)
	}
}

func TestRouteEndsOnTheRoadBesideNotRoundTheCorner(t *testing.T) {
	// A block: east along y = 0, north at x = 100, west along y = 20, south at x = 0, and a street south at x = 50
	// from the west lane to the east one.
	r, err := ParseRoads(fakeRoads(
		[][3]float64{{0, 0, 0}, {50, 0, 0}},
		[][3]float64{{50, 0, 0}, {100, 0, 0}},
		[][3]float64{{100, 0, 0}, {100, 20, 0}},
		[][3]float64{{100, 20, 0}, {50, 20, 0}},
		[][3]float64{{50, 20, 0}, {0, 20, 0}},
		[][3]float64{{0, 20, 0}, {0, 0, 0}},
		[][3]float64{{50, 20, 0}, {50, 0, 0}},
	))
	if err != nil {
		t.Fatal(err)
	}
	// The player stands by the east lane, 12 m from the corner; a car comes west along y = 20 and reaches the street
	// at x = 50 soonest.
	way, _, ok := r.Route([3]float64{80, 20, 0}, [3]float64{62, -4, 0}, [2]float64{-1, 0})
	if !ok {
		t.Fatal("no way")
	}
	if end := way[len(way)-1]; flat(end, [3]float64{62, 0, 0}) > 1 {
		t.Fatalf("the way ends at %v, want beside the player at (62, 0)", end)
	}
}

func TestRouteKeepsOutOfAUTurn(t *testing.T) {
	// A divided street: east along y = 0, west along y = 10, joined at both ends, and a U-turn through the median at
	// x = 50 from the west lane to the east one.
	r, err := ParseRoads(fakeRoads(
		[][3]float64{{0, 0, 0}, {50, 0, 0}},
		[][3]float64{{50, 0, 0}, {100, 0, 0}},
		[][3]float64{{100, 0, 0}, {100, 10, 0}},
		[][3]float64{{100, 10, 0}, {50, 10, 0}},
		[][3]float64{{50, 10, 0}, {0, 10, 0}},
		[][3]float64{{0, 10, 0}, {0, 0, 0}},
		[][3]float64{{50, 10, 0}, {46, 9, 0}, {45, 5, 0}, {46, 1, 0}, {50, 0, 0}},
	))
	if err != nil {
		t.Fatal(err)
	}
	// The player stands by the east lane; a car comes west along y = 10.
	way, _, ok := r.Route([3]float64{80, 10, 0}, [3]float64{70, -3, 0}, [2]float64{-1, 0})
	if !ok {
		t.Fatal("no way")
	}
	for _, p := range way {
		if p == [3]float64{45, 5, 0} {
			t.Fatalf("the way %v takes the U-turn", way)
		}
	}
}

func TestParseRoadsRefusesAFileWithoutLanes(t *testing.T) {
	if _, err := ParseRoads(make([]byte, 64)); err == nil {
		t.Fatal("read lanes from zeros")
	}
}
