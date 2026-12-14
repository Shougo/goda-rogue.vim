package rogue

import (
	"math/rand/v2"
	"slices"
)

// The size of a floor in tiles, and its 3x3 sections, each holding a room
// or a dummy (a corridor junction), as in rogue and Shiren.
const (
	MapWidth  = 66
	MapHeight = 36
	gridCols  = 3
	gridRows  = 3
	secWidth  = MapWidth / gridCols
	secHeight = MapHeight / gridRows
)

// Tile is what a tile of a floor is made of.
type Tile uint8

const (
	// TileRock is the solid rock between the rooms; shown as a wall next
	// to a room or a corridor.
	TileRock Tile = iota
	// TileRoom is the floor of a room.
	TileRoom
	// TileCorridor is the floor of a corridor (doorways included).
	TileCorridor
	// TileWater is a waterway: no one walks there but swimmers and
	// fliers (monsters.txt 属性) and the player with a bracelet of 水渡り;
	// what flies passes over it, what falls in sinks.
	TileWater
)

// Walkable says whether a creature can stand on t (on foot: not water).
func (t Tile) Walkable() bool { return t == TileRoom || t == TileCorridor }

// Open says whether t lets what flies (and the sight) through: a floor,
// or water.
func (t Tile) Open() bool { return t.Walkable() || t == TileWater }

// Point is a tile position.
type Point struct{ X, Y int }

// Add returns p moved by d.
func (p Point) Add(d Point) Point { return Point{p.X + d.X, p.Y + d.Y} }

// Sub returns the step from q to p: p - q.
func (p Point) Sub(q Point) Point { return Point{p.X - q.X, p.Y - q.Y} }

// Room is the interior of a room. A dummy is a single corridor tile where
// corridors meet.
type Room struct {
	X, Y, W, H int
	Dummy      bool
}

// Contains says whether p is in the interior of r.
func (r Room) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H
}

// Around says whether p is in r or in the wall ring around it.
func (r Room) Around(p Point) bool {
	return p.X >= r.X-1 && p.X <= r.X+r.W && p.Y >= r.Y-1 && p.Y <= r.Y+r.H
}

// Faces says whether p is in the room or on its wall ring but a corner: a
// doorway, from where the room is seen. A corridor passing a corner of
// the ring has no step into the room (it would cut the corners of the
// walls), and the room is not seen from there.
func (r Room) Faces(p Point) bool {
	corner := (p.X == r.X-1 || p.X == r.X+r.W) && (p.Y == r.Y-1 || p.Y == r.Y+r.H)
	return r.Around(p) && !corner
}

// EnteredRoom returns the room p is in, or whose doorway it is (a floor
// tile of the wall ring around it), or -1: standing in the doorway, the
// player sees the whole room, and so it is in it, for waking the room
// (Shougo 2026-12-04: a monster house seen before it wakes is no
// danger).
func (l *Level) EnteredRoom(p Point) int {
	if i := l.RoomAt(p); i >= 0 || !l.At(p).Walkable() {
		return i
	}
	for i, r := range l.Rooms {
		if r.Faces(p) {
			return i
		}
	}
	return -1
}

// Level is the layout of one floor.
type Level struct {
	W, H  int
	Tiles []Tile
	Rooms []Room
	// Maze says whether it is a maze: things lie anywhere in it, not only
	// in its rooms.
	Maze bool
	// Island marks the tiles of islands, the floor in a ring of water
	// (flood): nothing is put there but their own items (Isles).
	Island map[Point]bool
	// Isles are the tiles of the islands where their items go.
	Isles []Point
	// Made are the walls a staff of 壁作り made, with the tiles they leave
	// broken (the floor they took the place of, a floor for water): a
	// blow breaks one (staff2.go).
	Made map[Point]Tile
	// Bridged are the tiles of water a wall of 壁作り took: a floor once
	// it is broken (the bots bridge to an island so: botbridge.go).
	Bridged map[Point]bool
	// Hidden are the pillars and the sparkling walls (rock) that hide
	// something (hidden.go).
	Hidden map[Point]*Hidden
	// version counts the changes of its tiles (set), for what is worked
	// out from them (Game.distances).
	version int
	// stepMasks are steps, for the version stepsVersion-1 (0: none yet).
	stepMasks    []uint8
	stepsVersion int
	// roomOf is the room of each tile, for RoomAt (+1: 0 for none), made
	// for the rooms at roomsAt (their first and how many): it is made
	// anew, never changed, when Rooms is another (a big room, a clone).
	roomOf  []int8
	roomsAt struct {
		first *Room
		n     int
	}
}

// At returns the tile at p; outside the floor, rock.
func (l *Level) At(p Point) Tile {
	if p.X < 0 || p.Y < 0 || p.X >= l.W || p.Y >= l.H {
		return TileRock
	}
	return l.Tiles[p.Y*l.W+p.X]
}

func (l *Level) set(p Point, t Tile) {
	l.Tiles[p.Y*l.W+p.X] = t
	l.version++
}

// steps returns, by index, the directions a step from each tile may take
// by the tiles (bits in the order of around): onto a tile of the floor,
// not around a corner of rock (Game.clearFrom), whatever is on it; kept
// while the tiles stay the same (the searches of the ways, at each turn).
func (l *Level) steps() []uint8 {
	if l.stepsVersion == l.version+1 {
		return l.stepMasks
	}
	// (A new slice: a clone of the level may share the old one.)
	masks := make([]uint8, len(l.Tiles))
	for i := range masks {
		p := Point{i % l.W, i / l.W}
		for k, d := range around {
			q := p.Add(d)
			if q.X < 0 || q.Y < 0 || q.X >= l.W || q.Y >= l.H {
				continue
			}
			if d.X != 0 && d.Y != 0 && !(l.At(p.Add(Point{d.X, 0})).Open() && l.At(p.Add(Point{0, d.Y})).Open()) {
				continue
			}
			masks[i] |= 1 << k
		}
	}
	l.stepMasks, l.stepsVersion = masks, l.version+1
	return masks
}

// RoomAt returns the index of the room (not a dummy) whose interior holds
// p, or -1.
func (l *Level) RoomAt(p Point) int {
	if p.X < 0 || p.Y < 0 || p.X >= l.W || p.Y >= l.H || len(l.Rooms) == 0 || len(l.Rooms) > 127 {
		return l.roomAt(p)
	}
	if l.roomsAt.n != len(l.Rooms) || l.roomsAt.first != &l.Rooms[0] || len(l.roomOf) != l.W*l.H {
		of := make([]int8, l.W*l.H)
		for y := range l.H {
			for x := range l.W {
				of[y*l.W+x] = int8(l.roomAt(Point{x, y}) + 1)
			}
		}
		l.roomOf = of
		l.roomsAt.first, l.roomsAt.n = &l.Rooms[0], len(l.Rooms)
	}
	return int(l.roomOf[p.Y*l.W+p.X]) - 1
}

// roomAt is RoomAt, by looking through the rooms (the first that has p).
func (l *Level) roomAt(p Point) int {
	for i, r := range l.Rooms {
		if !r.Dummy && r.Contains(p) {
			return i
		}
	}
	return -1
}

// Generate makes the layout of a floor from rng: a room or a dummy in each
// of the 3x3 sections, connected by corridors along a random spanning tree
// of the sections plus a few loops.
func Generate(rng *rand.Rand) *Level { return generateGrid(rng, Layouts[LayoutNormal]) }

// Layout is a kind of floor of rooms (floor_types.txt, Shougo
// 2026-12-01: more kinds of floors): its sections, a room or a dummy
// each, and up to how many dummies.
type Layout struct {
	Cols, Rows, Dummies int
}

// The kinds of floors of rooms.
const (
	LayoutNormal = "通常"
	LayoutTwo    = "2部屋"
	LayoutFour   = "4部屋"
	LayoutSix    = "6部屋"
	LayoutTwelve = "12部屋"
)

// Layouts are the kinds of floors of rooms, by name.
var Layouts = map[string]Layout{
	LayoutNormal: {3, 3, 2},
	LayoutTwo:    {2, 1, 0},
	LayoutFour:   {2, 2, 0},
	LayoutSix:    {3, 2, 1},
	LayoutTwelve: {4, 3, 3},
}

// generateGrid makes a floor of the layout k: a room or a dummy in each of
// its sections, connected by corridors along a random spanning tree of the
// sections plus a few loops.
func generateGrid(rng *rand.Rand, k Layout) *Level {
	l := &Level{W: MapWidth, H: MapHeight, Tiles: make([]Tile, MapWidth*MapHeight)}
	secWidth, secHeight := MapWidth/k.Cols, MapHeight/k.Rows

	// Up to k.Dummies, never more: a floor needs rooms.
	dummies := map[int]bool{}
	for range rng.IntN(k.Dummies + 1) {
		dummies[rng.IntN(k.Cols*k.Rows)] = true
	}

	for i := range k.Cols * k.Rows {
		ox, oy := i%k.Cols*secWidth, i/k.Cols*secHeight
		// The interior keeps three tiles from the edges of its section:
		// its wall, and room for a corridor that turns one tile away from
		// the walls (see connect).
		minX, maxX := ox+3, ox+secWidth-4
		minY, maxY := oy+3, oy+secHeight-4
		if dummies[i] {
			p := Point{between(rng, minX, maxX), between(rng, minY, maxY)}
			l.Rooms = append(l.Rooms, Room{X: p.X, Y: p.Y, W: 1, H: 1, Dummy: true})
			l.set(p, TileCorridor)
			continue
		}
		w := between(rng, 4, maxX-minX+1)
		h := between(rng, 3, maxY-minY+1)
		r := Room{X: between(rng, minX, maxX-w+1), Y: between(rng, minY, maxY-h+1), W: w, H: h}
		l.Rooms = append(l.Rooms, r)
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				l.set(Point{x, y}, TileRoom)
			}
		}
	}

	for _, e := range connections(rng, k) {
		l.connect(rng, e[0], e[1])
	}
	return l
}

// between returns a random integer in [lo, hi].
func between(rng *rand.Rand, lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + rng.IntN(hi-lo+1)
}

// connections returns the pairs of sections to connect, the first of each
// left of or above the second: a random spanning tree of the grid, and
// each other neighboring pair with a chance of one in four.
func connections(rng *rand.Rand, k Layout) [][2]int {
	var all [][2]int
	for i := range k.Cols * k.Rows {
		if i%k.Cols < k.Cols-1 {
			all = append(all, [2]int{i, i + 1})
		}
		if i/k.Cols < k.Rows-1 {
			all = append(all, [2]int{i, i + k.Cols})
		}
	}
	in := make([]bool, k.Cols*k.Rows)
	in[rng.IntN(len(in))] = true
	used := make([]bool, len(all))
	var out [][2]int
	for n := 1; n < len(in); n++ {
		// The edges from the tree to a section not in it yet.
		var frontier []int
		for j, e := range all {
			if in[e[0]] != in[e[1]] {
				frontier = append(frontier, j)
			}
		}
		j := frontier[rng.IntN(len(frontier))]
		used[j] = true
		in[all[j][0]], in[all[j][1]] = true, true
		out = append(out, all[j])
	}
	for j, e := range all {
		if !used[j] && rng.IntN(4) == 0 {
			out = append(out, e)
		}
	}
	return out
}

// connect digs a corridor from the section a to b (right of or below it).
// It leaves a door straight, and turns at least two tiles away from it, so
// that it never runs along a wall: rooms do not look merged.
func (l *Level) connect(rng *rand.Rand, a, b int) {
	ra, rb := l.Rooms[a], l.Rooms[b]
	if b == a+1 {
		p, q := door(rng, ra, Point{1, 0}), door(rng, rb, Point{-1, 0})
		mid := between(rng, p.X+2, q.X-2)
		l.dig(p, Point{mid, p.Y})
		l.dig(Point{mid, p.Y}, Point{mid, q.Y})
		l.dig(Point{mid, q.Y}, q)
		return
	}
	p, q := door(rng, ra, Point{0, 1}), door(rng, rb, Point{0, -1})
	mid := between(rng, p.Y+2, q.Y-2)
	l.dig(p, Point{p.X, mid})
	l.dig(Point{p.X, mid}, Point{q.X, mid})
	l.dig(Point{q.X, mid}, q)
}

// door returns where a corridor leaves r on its side d: a tile of its wall,
// or the dummy itself.
func door(rng *rand.Rand, r Room, d Point) Point {
	switch {
	case r.Dummy:
		return Point{r.X, r.Y}
	case d.X > 0:
		return Point{r.X + r.W, between(rng, r.Y, r.Y+r.H-1)}
	case d.X < 0:
		return Point{r.X - 1, between(rng, r.Y, r.Y+r.H-1)}
	case d.Y > 0:
		return Point{between(rng, r.X, r.X+r.W-1), r.Y + r.H}
	default:
		return Point{between(rng, r.X, r.X+r.W-1), r.Y - 1}
	}
}

// dig makes the rock on the straight line from p to q a corridor.
func (l *Level) dig(p, q Point) {
	d := Point{sign(q.X - p.X), sign(q.Y - p.Y)}
	for {
		if l.At(p) == TileRock {
			l.set(p, TileCorridor)
		}
		if p == q {
			return
		}
		p = p.Add(d)
	}
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

// GenerateBigRoom makes a floor of one big room.
func GenerateBigRoom() *Level {
	l := &Level{W: MapWidth, H: MapHeight, Tiles: make([]Tile, MapWidth*MapHeight)}
	r := Room{X: 3, Y: 3, W: MapWidth - 6, H: MapHeight - 6}
	l.Rooms = append(l.Rooms, r)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			l.set(Point{x, y}, TileRoom)
		}
	}
	return l
}

// big says whether the floor is one big room (GenerateBigRoom).
func (l *Level) big() bool {
	return len(l.Rooms) == 1 && !l.Maze && l.Rooms[0].W == MapWidth-6 && l.Rooms[0].H == MapHeight-6
}

// mazeRooms is how many small rooms a maze has, where things are put.
const mazeRooms = 4

// mazeCols and mazeRows are the size of a maze, in cells (a cell and the
// wall after it are 2 tiles): a part of the floor, not all of it, so that
// even with bad luck the stairs are found before the wind.
const mazeCols, mazeRows = 20, 10

// GenerateMaze makes a floor of a maze of corridors, with a few loops, and
// mazeRooms small rooms (3x3) in it, somewhere on the floor; the rest is
// rock.
func GenerateMaze(rng *rand.Rand) *Level {
	l := &Level{W: MapWidth, H: MapHeight, Tiles: make([]Tile, MapWidth*MapHeight), Maze: true}
	// The cells of the maze are on odd tiles from an odd corner, leaving
	// rock at the edges of the floor.
	cols, rows := min(mazeCols, (MapWidth-2)/2), min(mazeRows, (MapHeight-2)/2)
	ox := 2 * rng.IntN((MapWidth-2)/2-cols+1)
	oy := 2 * rng.IntN((MapHeight-2)/2-rows+1)
	cell := func(cx, cy int) Point { return Point{ox + 1 + 2*cx, oy + 1 + 2*cy} }
	visited := make([]bool, cols*rows)
	var stack [][2]int
	start := [2]int{rng.IntN(cols), rng.IntN(rows)}
	visited[start[1]*cols+start[0]] = true
	l.set(cell(start[0], start[1]), TileCorridor)
	stack = append(stack, start)
	steps := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		var next [][2]int
		for _, s := range steps {
			n := [2]int{c[0] + s[0], c[1] + s[1]}
			if n[0] >= 0 && n[0] < cols && n[1] >= 0 && n[1] < rows && !visited[n[1]*cols+n[0]] {
				next = append(next, n)
			}
		}
		if len(next) == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		n := next[rng.IntN(len(next))]
		visited[n[1]*cols+n[0]] = true
		a, b := cell(c[0], c[1]), cell(n[0], n[1])
		l.set(Point{(a.X + b.X) / 2, (a.Y + b.Y) / 2}, TileCorridor)
		l.set(b, TileCorridor)
		stack = append(stack, n)
	}
	// A few loops: walls between two cells broken.
	for range cols * rows / 10 {
		c := cell(rng.IntN(cols-1), rng.IntN(rows-1))
		if rng.IntN(2) == 0 {
			l.set(c.Add(Point{1, 0}), TileCorridor)
		} else {
			l.set(c.Add(Point{0, 1}), TileCorridor)
		}
	}
	// Small rooms, around cells apart from each other.
	for range 1000 {
		if len(l.Rooms) == mazeRooms {
			break
		}
		c := cell(1+rng.IntN(cols-2), 1+rng.IntN(rows-2))
		r := Room{X: c.X - 1, Y: c.Y - 1, W: 3, H: 3}
		if slices.ContainsFunc(l.Rooms, func(o Room) bool {
			return abs(o.X-r.X) < 6 && abs(o.Y-r.Y) < 6
		}) {
			continue
		}
		l.Rooms = append(l.Rooms, r)
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				l.set(Point{x, y}, TileRoom)
			}
		}
	}
	return l
}

// floodRooms is how many rooms of a floor with water get some: 1 to it.
const floodRooms = 2

// islandItems is how many items an island holds at most, as many as its
// tiles allow beside the trap of warp (3 in Shiren 5; 5 here, Shougo
// 2026-12-15: exploring pays).
const islandItems = 5

// islandTiles is how many tiles an island has at least: some items, and
// a trap of warp to get off it (islandWarp). It is made islandItems+1
// tiles big where the room allows.
const islandTiles = 4

// flood puts water in a room or two of the floor: a pond in the room, or
// an island (a floor of at least islandTiles tiles in a ring of water,
// once a floor). The water keeps off the edge of the room, so its doors
// stay joined by the floor around it.
func (l *Level) flood(rng *rand.Rand) {
	rooms := l.floodable()
	rng.Shuffle(len(rooms), func(i, j int) { rooms[i], rooms[j] = rooms[j], rooms[i] })
	island := false
	for _, i := range rooms[:min(len(rooms), 1+rng.IntN(floodRooms))] {
		r := l.Rooms[i]
		// The inside of the room, its edge left out.
		in := Room{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
		if !island && in.W >= 5 && in.H >= 3 && rng.IntN(2) == 0 {
			island = true
			l.raiseIsland(rng, in)
			continue
		}
		l.pond(rng, in)
	}
}

// floodable are the rooms a pond or an island fits in.
func (l *Level) floodable() []int {
	var rooms []int
	for i, r := range l.Rooms {
		if !r.Dummy && r.W >= 5 && r.H >= 5 {
			rooms = append(rooms, i)
		}
	}
	return rooms
}

// raiseIsland puts an island in the inside in of a room: a floor of at
// least islandTiles tiles in a ring of water (none if it does not fit).
func (l *Level) raiseIsland(rng *rand.Rand, in Room) {
	cw := between(rng, 1, min(in.W-2, 4))
	ch := between(rng, 1, min(in.H-2, 3))
	if want := islandItems + 1; cw*ch < want {
		cw = min(in.W-2, (want+ch-1)/ch)
		if cw*ch < want {
			ch = min(in.H-2, (want+cw-1)/cw)
		}
	}
	if cw*ch < islandTiles {
		return
	}
	x, y := in.X+rng.IntN(in.W-cw-1), in.Y+rng.IntN(in.H-ch-1)
	if l.Island == nil {
		l.Island = map[Point]bool{}
	}
	for dy := range ch + 2 {
		for dx := range cw + 2 {
			p := Point{x + dx, y + dy}
			if dx == 0 || dy == 0 || dx == cw+1 || dy == ch+1 {
				l.set(p, TileWater)
			} else {
				l.Island[p] = true
				l.Isles = append(l.Isles, p)
			}
		}
	}
}

// pond puts a pond in the inside in of a room: a rectangle, its corners
// cut now and then.
func (l *Level) pond(rng *rand.Rand, in Room) {
	pw, ph := between(rng, 1, in.W), between(rng, 1, in.H)
	x, y := in.X+rng.IntN(in.W-pw+1), in.Y+rng.IntN(in.H-ph+1)
	for dy := range ph {
		for dx := range pw {
			corner := (dx == 0 || dx == pw-1) && (dy == 0 || dy == ph-1)
			if corner && pw > 2 && ph > 2 && rng.IntN(2) == 0 {
				continue
			}
			l.set(Point{x + dx, y + dy}, TileWater)
		}
	}
}

// floodAll spreads the waterways over the floor (水路全体): the rock that
// no floor touches turns to water, so the rooms and the corridors keep
// their walls, in a sea that those that swim or float go over.
func (l *Level) floodAll() {
	var water []Point
	for y := 1; y < l.H-1; y++ {
		for x := 1; x < l.W-1; x++ {
			p := Point{x, y}
			if l.At(p) != TileRock {
				continue
			}
			touched := false
			for _, d := range Directions {
				if l.At(p.Add(d)).Walkable() {
					touched = true
					break
				}
			}
			if !touched {
				water = append(water, p)
			}
		}
	}
	for _, p := range water {
		l.set(p, TileWater)
	}
}

// wet says whether the room r has water (flood): no shop opens there.
func (l *Level) wet(r Room) bool {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if l.At(Point{x, y}) == TileWater {
				return true
			}
		}
	}
	return false
}
