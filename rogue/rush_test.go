package rogue

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// rushGame is a floor drawn by rows: # rock, . a room (all of them in the
// one of r), + a corridor, @ the player (in the corridor, or in the room
// where r holds it).
func rushGame(t *testing.T, r Room, rows ...string) *Game {
	t.Helper()
	g, _ := roomGame(t, 3, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.SpawnTurns = 1 << 30 })
	l := &Level{W: len(rows[0]), H: len(rows), Rooms: []Room{r}}
	l.Tiles = make([]Tile, l.W*l.H)
	for y, row := range rows {
		for x, c := range row {
			p := Point{x, y}
			switch {
			case c == '#':
				l.set(p, TileRock)
			case r.Contains(p):
				l.set(p, TileRoom)
			default:
				l.set(p, TileCorridor)
			}
			if c == '@' {
				g.Player = p
			}
		}
	}
	g.Level = l
	g.Seen, g.Safe = make([]bool, len(l.Tiles)), make([]bool, len(l.Tiles))
	g.HP, g.MaxHP = 100, 100
	g.look()
	return g
}

func rush(t *testing.T, g *Game, dir string, want Point) {
	t.Helper()
	from := g.Player
	if err := g.Do("rush", []string{dir}); err != nil {
		t.Fatal(err)
	}
	if g.Player != want {
		t.Errorf("rush %s from %v: at %v, not %v", dir, from, g.Player, want)
	}
}

var noRoom = Room{X: -9, Y: -9, W: 1, H: 1, Dummy: true}

func TestRushCorridor(t *testing.T) {
	rows := []string{
		"###########",
		"#@+++######",
		"####+######",
		"####+++++##",
		"######+####",
		"######+####",
		"###########",
	}
	// Around two corners to the fork, and from it to the ends.
	g := rushGame(t, noRoom, rows...)
	turn := g.Turn
	rush(t, g, "right", Point{6, 3})
	if n := g.Turn - turn; n != 7 {
		t.Errorf("%d turns for 7 steps", n)
	}
	rush(t, g, "down", Point{6, 5})
	rush(t, g, "up", Point{6, 3})
	rush(t, g, "right", Point{8, 3})
	// Into the rock: no turn.
	turn = g.Turn
	rush(t, g, "right", Point{8, 3})
	if g.Turn != turn || g.Facing != "right" {
		t.Errorf("into the rock: %d turns, facing %s", g.Turn-turn, g.Facing)
	}

	// It stops before an item; from there, it goes onto it, not picking
	// it up. And it stops before a found trap.
	g = rushGame(t, noRoom, rows...)
	g.Items = []*Item{{Def: g.Dungeon.Items[0], Pos: Point{4, 2}}}
	n := len(g.Inventory)
	rush(t, g, "right", Point{4, 1})
	rush(t, g, "down", Point{4, 2})
	if len(g.Inventory) != n {
		t.Error("picked the item up")
	}
	trap(g, "harahe", Point{5, 3}).Found = true
	rush(t, g, "down", Point{4, 3})
}

// TestDashFork: a dash along a corridor stops where another begins at its
// side, and goes on from there (a player's report, 2026-12-31).
func TestDashFork(t *testing.T) {
	g := rushGame(t, noRoom, "#####", "#@###", "#+###", "#+++#", "#+###", "#+###", "#####")
	for _, want := range []Point{{1, 3}, {1, 5}} {
		if err := g.Do("dash", []string{"down"}); err != nil {
			t.Fatal(err)
		}
		if g.Player != want {
			t.Errorf("at %v, not %v", g.Player, want)
		}
	}
}

// TestDashDoorway: a dash along a wall of a room stops beside an entrance,
// and goes on from there; one away from the wall does not stop.
func TestDashDoorway(t *testing.T) {
	g := rushGame(t, Room{X: 1, Y: 2, W: 7, H: 3},
		"####+####",
		"####+####",
		"#@......#",
		"#.......#",
		"#.......#",
		"##+######",
	)
	for _, c := range []struct {
		from, want Point
		dir        string
	}{
		{Point{1, 2}, Point{4, 2}, "right"},
		{Point{4, 2}, Point{7, 2}, "right"},
		{Point{7, 2}, Point{4, 2}, "left"},
		{Point{7, 4}, Point{2, 4}, "left"},
		{Point{1, 3}, Point{7, 3}, "right"},
		{Point{4, 4}, Point{4, 1}, "up"},
	} {
		g.Player = c.from
		if err := g.Do("dash", []string{c.dir}); err != nil {
			t.Fatal(err)
		}
		if g.Player != c.want {
			t.Errorf("%s from %v: at %v, not %v", c.dir, c.from, g.Player, c.want)
		}
	}
}

func TestRushEnemy(t *testing.T) {
	// An enemy asleep in the corridor, around the corner: seen from next
	// to it only.
	g := rushGame(t, noRoom, "#########", "#@+++++##", "######+##", "######+##", "######+##", "#########")
	m := place(g, kind("oni1"), Point{6, 4})
	m.Dozing = true
	rush(t, g, "right", Point{6, 3})
	turn := g.Turn
	rush(t, g, "down", Point{6, 3})
	if g.Turn != turn {
		t.Error("a turn, into the enemy")
	}
}

func TestRushRoom(t *testing.T) {
	room := Room{X: 2, Y: 2, W: 7, H: 5}
	rows := []string{
		"######+####",
		"######+####",
		"##.......##",
		"##.......##",
		"++@......##",
		"##.......##",
		"##.......++",
		"####+######",
		"####+######",
	}
	for dir, want := range map[string]Point{
		// The right one is nearer to the line than the upper one.
		"right": {9, 6}, "up": {6, 1}, "down": {4, 7}, "left": {1, 4},
		"upright": {6, 1}, "downright": {4, 7},
	} {
		g := rushGame(t, room, rows...)
		rush(t, g, dir, want)
	}
	// From an entrance through the room, and out of it, to the end.
	g := rushGame(t, room, rows...)
	g.Player = Point{0, 4}
	rush(t, g, "right", Point{1, 4})
	rush(t, g, "right", Point{9, 6})
	rush(t, g, "right", Point{10, 6})

	// Around an item, a found trap and a monster, in as many steps.
	g = rushGame(t, room, rows...)
	g.Items = []*Item{{Def: g.Dungeon.Items[0], Pos: Point{5, 5}}}
	trap(g, "harahe", Point{5, 4}).Found = true
	turn := g.Turn
	rush(t, g, "right", Point{9, 6})
	if n := g.Turn - turn; n != 7 {
		t.Errorf("%d turns around, not 7", n)
	}

	// No entrance that way: a dash.
	g = rushGame(t, room, rows...)
	g.Player = Point{8, 6}
	g.Level.set(Point{9, 6}, TileRock)
	rush(t, g, "right", Point{8, 6})
	rush(t, g, "downright", Point{8, 6})
	g.Player = Point{7, 3}
	rush(t, g, "right", Point{8, 3})

	// An entrance not known (a dark floor): a dash to the wall, no telling.
	g = rushGame(t, room, rows...)
	clear(g.Seen)
	g.Dark = true
	g.look()
	rush(t, g, "right", Point{8, 4})
}

// TestRushAnyFloor: on the floors of the game, a rush never ends in the
// middle of a corridor with a single way on, and it ends.
func TestRushAnyFloor(t *testing.T) {
	for _, seed := range strings.Fields("a b c d e f g h i j k l") {
		g := NewGame(cave(), "rush"+seed)
		g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.SpawnTurns = 1 << 30; r.WindTurns = [3]int{1 << 30, 1 << 30, 1 << 30} })
		g.Monsters, g.Items, g.Traps, g.Stairs = nil, nil, nil, Point{-1, -1}
		rng := rand.New(rand.NewPCG(1, 2))
		reached := map[Point]bool{}
		for range 300 {
			g.Fullness, g.HP = g.MaxFullness, g.MaxHP
			from, dir := g.Player, clockwise[rng.IntN(8)]
			if err := g.Do("rush", []string{dir}); err != nil {
				t.Fatal(err)
			}
			if g.Player == from {
				continue
			}
			reached[g.Player] = true
			d := Directions[g.Facing]
			if g.Level.RoomAt(g.Player) < 0 && !g.atDoorway() && len(g.ways(Point{-d.X, -d.Y})) == 1 {
				t.Errorf("%s: %s from %v stopped on the way at %v", seed, dir, from, g.Player)
			}
		}
		rooms := 0
		for _, r := range g.Level.Rooms {
			for p := range reached {
				if !r.Dummy && r.Faces(p) {
					rooms++
					break
				}
			}
		}
		if real := len(slices.DeleteFunc(slices.Clone(g.Level.Rooms), func(r Room) bool { return r.Dummy })); rooms < min(real, 2) {
			t.Errorf("%s: %d of %d rooms reached in 300 rushes", seed, rooms, real)
		}
	}
}
