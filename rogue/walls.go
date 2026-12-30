package rogue

// The walls change every wallFloors floors, by their color and by what is
// drawn in their rock (Shougo 2026-12-30): the dots of braille behind the
// line toward the floor. The line itself is whole in all of them, not to
// look like a way through.

// wallFloors is how many floors have the same walls.
const wallFloors = 5

// wallKind is a kind of wall: the name of its highlight group after hlWall,
// and which dots of its rock are drawn: t dots behind the line (1 to 3), u
// dots along it, and at the dot x, y of the floor.
type wallKind struct {
	name string
	dot  func(t, u, x, y int) bool
}

// wallKinds are the walls from the first floor down; after the last, the
// first again.
var wallKinds = [...]wallKind{
	{"", func(int, int, int, int) bool { return false }}, // Stone.
	{"Moss", func(t, _, x, y int) bool {
		return dotNoise(x, y, 0) < [4]float64{0, 0.5, 0.22, 0.08}[t]
	}},
	{"Earth", func(t, _, x, y int) bool { return t == 1 && dotNoise(x, y, 1) < 0.4 }},
	{"Ice", func(t, u, _, _ int) bool { return t == 1 && u%3 == 0 || t == 2 && u%6 == 0 }},
	{"Brick", func(t, u, _, _ int) bool { return t == 3 || u%6 == 0 }},
	{"Lava", func(t, _, x, y int) bool {
		return dotNoise(x, y, 0) < [4]float64{0, 0.7, 0.35, 0.12}[t]
	}},
	{"Tomb", func(t, _, _, _ int) bool { return t == 2 }},
	{"Iron", func(t, u, _, _ int) bool { return t == 2 && u%4 < 2 }},
	{"Abyss", func(t, _, x, y int) bool {
		return dotNoise(x, y, 0) < [4]float64{0, 0.25, 0.18, 0.15}[t]
	}},
	{"Gold", func(t, u, _, _ int) bool { return t == 1 && u%2 == 1 || t > 1 && u%4 == 0 }},
}

// walls is the kind of the walls of the floor.
func (g *Game) walls() wallKind {
	return wallKinds[max(g.Depth-1, 0)/wallFloors%len(wallKinds)]
}

// wallText is the wall at p, known: a line on its sides toward the floor (or
// water) known, two braille characters of 4 x 4 dots together; so the lines
// of the walls join around the rooms and the corridors (Shougo
// 2026-12-23), with what the kind of wall has behind them. A wall with no
// floor known next to it is blank.
func (g *Game) wallText(p Point) string {
	var open []Point
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if q := p.Add(Point{dx, dy}); g.Knows(q) && g.Level.At(q).Open() {
				open = append(open, Point{dx, dy})
			}
		}
	}
	if len(open) == 0 {
		return glyphUnknown
	}
	// How far the dot i, of 0 to 3, is from the side d.
	from := func(i, d int) int {
		switch d {
		case -1:
			return i
		case 1:
			return 3 - i
		}
		return 0
	}
	kind := g.walls()
	return dotTile(func(x, y int) bool {
		// The nearest floor: how far, and along which side.
		t, side := 4, false
		for _, d := range open {
			if n := max(from(x, d.X), from(y, d.Y)); n < t {
				t, side = n, d.Y == 0
			}
		}
		fx, fy := 4*p.X+x, 4*p.Y+y
		u := fx
		if side {
			u = fy
		}
		return t == 0 || kind.dot(t, u, fx, fy)
	})
}
