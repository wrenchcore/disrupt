// Roads reads the road network of Watch Dogs 2, worlds\san_francisco\generated\roadnetwork\roadnetwork.rnf, and finds
// ways by road over it, so a tool or a mod can send a car along the streets the engine's drivers follow.
//
// The file holds, among records of other kinds whose layout is not known, the lanes, each as
//
//	u32 points   the number of points, repeated below
//	u32 tag      0x585d78e2
//	u32 kind     2
//	u32 points
//	points       per point float32 x, y, z and float32 the length driven so far, in driving order
//
// found by scanning for the tag in WD2 1.17's file, where 94% of lane ends meet another lane's start. Boats' lanes are
// lanes too.
//
// ParseRoads joins lane ends within half a meter into nodes, drops lanes that start and end at one node, and indexes
// the streets: the largest strongly connected part of the network, found with Kosaraju's algorithm, in square cells.
// Route snaps both ends to the streets' nearest lanes, preferring one running the car's way, and searches the lanes
// with A* by length, a U-turn counting longer; the end's lane is picked among those within reach where driving and
// walking the rest cost least. Behind walks back from the nearest lane, taking at each junction the lane coming in
// straightest.

package world

import (
	"container/heap"
	"encoding/binary"
	"errors"
	"math"

	"github.com/wrenchcore/disrupt/archive"
)

const roadNetworkPath = `worlds\san_francisco\generated\roadnetwork\roadnetwork.rnf`

const (
	laneTag   = 0x585d78e2
	laneKind  = 2
	maxPoints = 10000
	// Lane ends this close join, in meters.
	joinGrid = 0.5
	// Nodes are looked up in square cells of this side, in meters.
	nodeCell = 64
)

// Roads is the network of lanes the game's drivers follow, for finding ways by road. It is safe for concurrent use.
type Roads struct {
	nodes [][3]float64
	out   [][]lane
	// in lists, by node, the lanes ending there, as segments whose k is unused.
	in [][]segment
	// cells lists, by cell, the segments of the streets' lanes: the lanes of the network's largest connected part.
	cells map[[2]int][]segment
}

// segment is the k-th straight piece of lane i leaving node from.
type segment struct {
	from    int32
	lane, k int32
}

type lane struct {
	to     int32
	length float64
	// uturn is set on a lane that turns back the way it came, such as through a gap in a median.
	uturn bool
	// points runs from the lane's start to its end.
	points [][3]float64
}

// ReadRoads reads the road network from the archives in s.
func ReadRoads(s archive.Stack) (*Roads, error) {
	data, ok, err := s.Read(roadNetworkPath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("world: the archives hold no " + roadNetworkPath)
	}
	return ParseRoads(data)
}

// ParseRoads reads the lanes of a road network file.
func ParseRoads(data []byte) (*Roads, error) {
	u32 := func(at int) int { return int(binary.LittleEndian.Uint32(data[at:])) }
	f := func(at int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(data[at:]))) }
	r := &Roads{cells: map[[2]int][]segment{}}
	ids := map[[2]int64]int32{}
	node := func(p [3]float64) int32 {
		key := [2]int64{int64(math.Round(p[0] / joinGrid)), int64(math.Round(p[1] / joinGrid))}
		if id, ok := ids[key]; ok {
			return id
		}
		id := int32(len(r.nodes))
		ids[key] = id
		r.nodes = append(r.nodes, p)
		r.out = append(r.out, nil)
		return id
	}
	for at := 4; at+12 <= len(data); at += 4 {
		if u32(at) != laneTag || u32(at+4) != laneKind {
			continue
		}
		n := u32(at + 8)
		if n < 2 || n > maxPoints || u32(at-4) != n || at+12+n*16 > len(data) {
			continue
		}
		points := make([][3]float64, n)
		for i := range n {
			b := at + 12 + i*16
			points[i] = [3]float64{f(b), f(b + 4), f(b + 8)}
		}
		from, to := node(points[0]), node(points[n-1])
		// A lane starting and ending at one node, such as one shorter than joinGrid, leads nowhere a way needs; Behind
		// went round a 0.2 m one at 732, 400 for every distance asked, so no driverless taxi found a place there
		// (game, 2026-11-29).
		if from == to {
			at += 8 + n*16
			continue
		}
		r.out[from] = append(r.out[from], lane{to: to, length: f(at + 12 + (n-1)*16 + 12), points: points,
			uturn: turnsBack(points)})
		at += 8 + n*16
	}
	if len(r.nodes) == 0 {
		return nil, errors.New("world: the road network holds no lanes")
	}
	r.in = make([][]segment, len(r.nodes))
	for from, lanes := range r.out {
		for i, l := range lanes {
			r.in[l.to] = append(r.in[l.to], segment{from: int32(from), lane: int32(i)})
		}
	}
	r.indexStreets()
	return r, nil
}

// indexStreets indexes the nodes of the largest part of the network where every node leads to every other: the
// streets, apart from boats' lanes, dead ends such as a car park's lane at Coit Tower, and stray bits. Ways start and
// end at these nodes, so one is always found.
func (r *Roads) indexStreets() {
	component := r.components()
	size := map[int32]int{}
	for _, c := range component {
		size[c]++
	}
	var largest int32
	for c, n := range size {
		if n > size[largest] {
			largest = c
		}
	}
	for from, lanes := range r.out {
		if component[from] != largest {
			continue
		}
		for i, l := range lanes {
			if component[l.to] != largest {
				continue
			}
			for k := range len(l.points) - 1 {
				a, b := cellOf(l.points[k]), cellOf(l.points[k+1])
				for x := min(a[0], b[0]); x <= max(a[0], b[0]); x++ {
					for y := min(a[1], b[1]); y <= max(a[1], b[1]); y++ {
						r.cells[[2]int{x, y}] = append(r.cells[[2]int{x, y}], segment{int32(from), int32(i), int32(k)})
					}
				}
			}
		}
	}
}

// components numbers the strongly connected components of the lanes (Kosaraju's, without recursion: the network has
// tens of thousands of nodes in a row).
func (r *Roads) components() []int32 {
	n := len(r.nodes)
	in := make([][]int32, n)
	for from, lanes := range r.out {
		for _, l := range lanes {
			in[l.to] = append(in[l.to], int32(from))
		}
	}
	visited := make([]bool, n)
	order := make([]int32, 0, n)
	type frame struct{ node, next int32 }
	for root := range n {
		if visited[root] {
			continue
		}
		visited[root] = true
		stack := []frame{{node: int32(root)}}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			lanes := r.out[top.node]
			if int(top.next) < len(lanes) {
				to := lanes[top.next].to
				top.next++
				if !visited[to] {
					visited[to] = true
					stack = append(stack, frame{node: to})
				}
				continue
			}
			order = append(order, top.node)
			stack = stack[:len(stack)-1]
		}
	}
	component := make([]int32, n)
	for i := range component {
		component[i] = -1
	}
	var next int32
	for i := len(order) - 1; i >= 0; i-- {
		if component[order[i]] >= 0 {
			continue
		}
		stack := []int32{order[i]}
		component[order[i]] = next
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, u := range in[v] {
				if component[u] < 0 {
					component[u] = next
					stack = append(stack, u)
				}
			}
		}
		next++
	}
	return component
}

func cellOf(p [3]float64) [2]int {
	return [2]int{int(math.Floor(p[0] / nodeCell)), int(math.Floor(p[1] / nodeCell))}
}

// spot is a place on a lane: the segment it lies on, the point, and how far along the lane it is, in meters.
type spot struct {
	segment
	at    [3]float64
	along float64
}

func (r *Roads) lane(s segment) lane { return r.out[s.from][s.lane] }

// againstLane is how much farther a lane running against facing counts, in meters: the oncoming lane of the road a
// car stands on lies a few meters aside, and a way starting on it turns the car around.
const againstLane = 20

// snap is the point of the streets' lanes closest to p, looking outwards ring by ring. Snapping to a lane rather than
// to the nearest lane end keeps a way on the road a car stands on: the nearest end can lie on the next street. A
// facing other than zero, a direction in the world's X and Y, prefers the lanes running its way.
func (r *Roads) snap(p [3]float64, facing [2]float64) (spot, bool) {
	c := cellOf(p)
	var best spot
	bestDist := math.Inf(1)
	for ring := 0; ring < 64; ring++ {
		for dy := -ring; dy <= ring; dy++ {
			for dx := -ring; dx <= ring; dx++ {
				if max(abs(dx), abs(dy)) != ring {
					continue
				}
				for _, s := range r.cells[[2]int{c[0] + dx, c[1] + dy}] {
					pts := r.lane(s).points
					a, b := pts[s.k], pts[s.k+1]
					at, t := project(a, b, p)
					d := near(at, p)
					if (b[0]-a[0])*facing[0]+(b[1]-a[1])*facing[1] < 0 {
						d += againstLane
					}
					if d < bestDist {
						best, bestDist = spot{segment: s, at: at}, d
						best.along = t
					}
				}
			}
		}
		// A segment in a further ring is at least ring cells away.
		if bestDist <= float64(ring)*nodeCell {
			break
		}
	}
	if math.IsInf(bestDist, 1) {
		return spot{}, false
	}
	pts := r.lane(best.segment).points
	partial := best.along * flat(pts[best.k], pts[best.k+1])
	best.along = pathLength(pts[:best.k+1]) + partial
	return best, true
}

// Behind is the point meters back by road from the lane nearest to p, against its driving direction, and the
// direction the lane runs there: a car placed there and driven on reaches p ahead of it. At each junction it takes
// the lane coming in straightest, never a U-turn when another comes in; ok is false when no lane is near or the
// lanes end sooner.
func (r *Roads) Behind(p [3]float64, meters float64) (at [3]float64, runs [2]float64, ok bool) {
	s, found := r.snap(p, [2]float64{})
	if !found {
		return at, runs, false
	}
	cur := r.lane(s.segment)
	back := meters
	along := s.along
	for along < back {
		back -= along
		best, bestCos := segment{from: -1}, math.Inf(-1)
		first := direction(cur.points[0], cur.points[1])
		for _, in := range r.in[s.from] {
			l := r.lane(in)
			if l.uturn && len(r.in[s.from]) > 1 {
				continue
			}
			n := len(l.points)
			d := direction(l.points[n-2], l.points[n-1])
			if c := d[0]*first[0] + d[1]*first[1]; c > bestCos {
				best, bestCos = in, c
			}
		}
		if best.from < 0 {
			return at, runs, false
		}
		s = spot{segment: best}
		cur = r.lane(best)
		along = pathLength(cur.points)
	}
	return pointAlong(cur.points, along-back)
}

// direction is the unit vector from a to b in the world's X and Y, zero when they meet.
func direction(a, b [3]float64) [2]float64 {
	d := flat(a, b)
	if d == 0 {
		return [2]float64{}
	}
	return [2]float64{(b[0] - a[0]) / d, (b[1] - a[1]) / d}
}

// pointAlong is the point d meters along points and the direction they run there.
func pointAlong(points [][3]float64, d float64) ([3]float64, [2]float64, bool) {
	for k := 0; k+1 < len(points); k++ {
		a, b := points[k], points[k+1]
		l := flat(a, b)
		if d <= l || k+2 == len(points) {
			t := 0.0
			if l > 0 {
				t = min(1, max(0, d/l))
			}
			return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}, direction(a, b), true
		}
		d -= l
	}
	return [3]float64{}, [2]float64{}, false
}

// curbReach is how much farther than the nearest lane another lane may lie and still end a way, in meters: the far
// side of the road the player stands by. With the nearest lane only, a car passing on the far side had to turn
// around at the next junction, a way of 1.4 km from 11 m away (game). The far side of a divided road lay 35 m from a
// player by its near side, whom a car on it could reach only by a U-turn or a 1.2 km loop (game).
const curbReach = 40

// snapAll is, for every lane of the streets within curbReach of the nearest one to p, its point closest to p.
func (r *Roads) snapAll(p [3]float64) []spot {
	nearest, ok := r.snap(p, [2]float64{})
	if !ok {
		return nil
	}
	limit := near(nearest.at, p) + curbReach
	byLane := map[[2]int32]spot{}
	dist := map[[2]int32]float64{}
	c := cellOf(p)
	rings := int(math.Ceil(limit / nodeCell))
	for dy := -rings; dy <= rings; dy++ {
		for dx := -rings; dx <= rings; dx++ {
			for _, s := range r.cells[[2]int{c[0] + dx, c[1] + dy}] {
				pts := r.lane(s).points
				at, t := project(pts[s.k], pts[s.k+1], p)
				d := near(at, p)
				key := [2]int32{s.from, s.lane}
				if old, seen := dist[key]; d > limit || (seen && old <= d) {
					continue
				}
				dist[key] = d
				byLane[key] = spot{segment: s, at: at, along: pathLength(pts[:s.k+1]) + t*flat(pts[s.k], pts[s.k+1])}
			}
		}
	}
	spots := make([]spot, 0, len(byLane))
	for _, s := range byLane {
		spots = append(spots, s)
	}
	return spots
}

// project is the point of segment a-b closest to p and its share of the way from a to b.
func project(a, b, p [3]float64) ([3]float64, float64) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	length := dx*dx + dy*dy
	t := 0.0
	if length > 0 {
		t = min(1, max(0, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/length))
	}
	return [3]float64{a[0] + dx*t, a[1] + dy*t, a[2] + (b[2]-a[2])*t}, t
}

func pathLength(points [][3]float64) float64 {
	total := 0.0
	for i := 1; i < len(points); i++ {
		total += flat(points[i-1], points[i])
	}
	return total
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func flat(a, b [3]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

// heightWeight makes a lane above or below count farther than one as far aside: a road on a bridge or a terrace
// behind the player is not the road beside them.
const heightWeight = 3

// near is how close a lane's point counts to p for snapping, never less than flat, which the ring search relies on.
func near(a, b [3]float64) float64 { return math.Hypot(flat(a, b), (a[2]-b[2])*heightWeight) }

// Route is the way by road between the points of the lanes closest to two world positions, following the lanes in
// their driving direction: the points from the start's lane, through the lanes, to the end's, and its length in
// meters. It reaches the road by to (see curbReach) where driving there and walking the rest cost least, a meter
// walked counting as walkWeight driven and a U-turn as uturnCost. It ends on the lane itself: a way ending 1.5 m off
// it, at the curb, had the car turn round on the spot before it stopped (game). facing, the direction a car at from
// points in the world's X and Y, starts the
// way on a lane running that way when one is near: a way starting against the car's heading turns it around, and an
// AI driver started that way stopped and restarted until the game crashed (seen in game). A zero facing takes the
// nearest lane. ok is false when no lane leads there.
func (r *Roads) Route(from, to [3]float64, facing [2]float64) (way [][3]float64, length float64, ok bool) {
	s, okStart := r.snap(from, facing)
	if !okStart {
		return nil, 0, false
	}
	best := 0.0
	for _, g := range r.snapAll(to) {
		w, l, weight, found := r.route(s, g)
		if !found {
			continue
		}
		if cost := weight + walkWeight*flat(g.at, to); !ok || cost < best {
			way, length, ok, best = w, l, true, cost
		}
	}
	return way, length, ok
}

// walkWeight is how many meters driven a meter walked to the way's end is worth. The soonest reached lane alone ended
// a taxi's way on the street round the corner, 22 m from a player standing by another (game).
const walkWeight = 10

// A lane whose last stretch and first meet at a cosine below uturnCos, about 135° or more, is a U-turn; a way
// through one counts uturnCost meters longer. A taxi sent through the gap of a median to the far side, 30 m, circled
// in the gap until it stood facing back (game).
const (
	uturnCos  = -0.7
	uturnCost = 500
)

// turnsBack reports whether a lane through points ends heading back against where it started.
func turnsBack(points [][3]float64) bool {
	n := len(points)
	ax, ay := points[1][0]-points[0][0], points[1][1]-points[0][1]
	bx, by := points[n-1][0]-points[n-2][0], points[n-1][1]-points[n-2][1]
	a, b := math.Hypot(ax, ay), math.Hypot(bx, by)
	return a > 0 && b > 0 && (ax*bx+ay*by)/(a*b) < uturnCos
}

// weight is what a lane counts for in the search for a way: its length, and more for a U-turn.
func (l lane) weight() float64 {
	if l.uturn {
		return l.length + uturnCost
	}
	return l.length
}

// route is the way by road from one spot to another, its length, and what it counts for in the search for a way.
func (r *Roads) route(s, g spot) (way [][3]float64, length, weight float64, ok bool) {
	sLane, gLane := r.lane(s.segment), r.lane(g.segment)
	// Both on one lane, the end ahead: the way runs along it.
	if s.from == g.from && s.lane == g.lane && g.along >= s.along {
		way = append([][3]float64{s.at}, sLane.points[s.k+1:g.k+1]...)
		return append(way, g.at), g.along - s.along, g.along - s.along, true
	}
	start, goal := sLane.to, g.from
	type step struct {
		node int32
		lane int
	}
	cost := map[int32]float64{start: 0}
	came := map[int32]step{}
	open := &queue{{node: start, rank: flat(r.nodes[start], r.nodes[goal])}}
	for open.Len() > 0 {
		current := heap.Pop(open).(item)
		if current.node == goal {
			break
		}
		if current.rank > cost[current.node]+flat(r.nodes[current.node], r.nodes[goal])+1e-6 {
			continue
		}
		for i, l := range r.out[current.node] {
			c := cost[current.node] + l.weight()
			if old, seen := cost[l.to]; seen && old <= c {
				continue
			}
			cost[l.to] = c
			came[l.to] = step{node: current.node, lane: i}
			heap.Push(open, item{node: l.to, rank: c + flat(r.nodes[l.to], r.nodes[goal])})
		}
	}
	if _, reached := cost[goal]; !reached {
		return nil, 0, 0, false
	}
	var lanes [][][3]float64
	between := 0.0
	for n := goal; n != start; n = came[n].node {
		s := came[n]
		l := r.out[s.node][s.lane]
		lanes = append(lanes, l.points)
		between += l.length
	}
	way = append([][3]float64{s.at}, sLane.points[s.k+1:]...)
	for i := len(lanes) - 1; i >= 0; i-- {
		way = append(way, lanes[i]...)
	}
	way = append(way, gLane.points[:g.k+1]...)
	way = append(way, g.at)
	length = (sLane.length - s.along) + between + g.along
	weight = length - between + cost[goal]
	// A way ending on a U-turn takes it, part way.
	if gLane.uturn {
		weight += uturnCost
	}
	return way, length, weight, true
}

type item struct {
	node int32
	rank float64
}

type queue []item

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].rank < q[j].rank }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)        { *q = append(*q, x.(item)) }
func (q *queue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}
