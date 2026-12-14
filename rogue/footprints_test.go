package rogue

import (
	"slices"
	"testing"
)

// corridorGame is a floor of a straight corridor (row 10, from x 1 to 60)
// and a room apart, no way to it, the player at the corridor's start
// with a slow monster behind, and footprints n long (rules.txt 足跡).
func corridorGame(t *testing.T, n int) (*Game, *Monster) {
	t.Helper()
	g, _ := roomGame(t, 3, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) {
		r.Footprints = n
		r.SpawnTurns = 1 << 20
	})
	l := g.Level
	for i := range l.Tiles {
		l.Tiles[i] = TileRock
	}
	l.Hidden = nil
	l.Rooms = []Room{{X: 2, Y: 2, W: 3, H: 3}}
	for y := 2; y < 5; y++ {
		for x := 2; x < 5; x++ {
			l.set(Point{x, y}, TileRoom)
		}
	}
	for x := 1; x <= 60; x++ {
		l.set(Point{x, 10}, TileCorridor)
	}
	g.Player = Point{3, 10}
	g.footprints = []Point{g.Player}
	m := place(g, kind("kame1"), Point{2, 10})
	m.Dozing, m.Asleep = false, 0
	// It sees the player, next to it (and strikes: no matter).
	g.HP, g.MaxHP = 9999, 9999
	wait(t, g, 2)
	if !m.tracking {
		t.Fatal("not after the player")
	}
	return g, m
}

func walk(t *testing.T, g *Game, dir string, n int) {
	t.Helper()
	for range n {
		if err := g.Do("move", []string{dir}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestFootprintsFollowed: a monster that lost sight of the player follows
// its footprints along the corridor, and catches up while it waits.
func TestFootprintsFollowed(t *testing.T) {
	g, m := corridorGame(t, 14)
	walk(t, g, "right", 8)
	if g.sees(m.Pos, g.Player) {
		t.Fatalf("the monster at %v sees the player at %v", m.Pos, g.Player)
	}
	wait(t, g, 20)
	if chebyshev(m.Pos, g.Player) != 1 {
		t.Errorf("the monster at %v, the player at %v", m.Pos, g.Player)
	}
}

// TestFootprintsNone: without footprints (足跡 0), it stops where it
// last saw the player, as before.
func TestFootprintsNone(t *testing.T) {
	g, m := corridorGame(t, 0)
	walk(t, g, "right", 8)
	wait(t, g, 20)
	if chebyshev(m.Pos, g.Player) <= 1 {
		t.Errorf("the monster at %v followed the player to %v", m.Pos, g.Player)
	}
	if len(g.footprints) != 0 {
		t.Errorf("footprints %v", g.footprints)
	}
}

// TestFootprintsLost: 15 tiles away from where it last saw the player
// (its footprints 14 long), the monster has lost the player.
func TestFootprintsLost(t *testing.T) {
	g, m := corridorGame(t, 14)
	// It moves every other turn: it falls behind by more than 14.
	walk(t, g, "right", 40)
	if m.tracking || chebyshev(m.Pos, g.Player) <= 14 {
		t.Errorf("tracking %v at %v, the player at %v", m.tracking, m.Pos, g.Player)
	}
}

// TestLeaveFootprint: the last n tiles, each once, the oldest first; a
// warp starts them over, a straight move leaves them along its way.
func TestLeaveFootprint(t *testing.T) {
	g, _ := corridorGame(t, 4)
	for x := 4; x <= 7; x++ {
		g.leaveFootprint(Point{x, 10})
	}
	want := []Point{{4, 10}, {5, 10}, {6, 10}, {7, 10}}
	if !slices.Equal(g.footprints, want) {
		t.Errorf("walked: %v", g.footprints)
	}
	g.leaveFootprint(Point{6, 10})
	want = []Point{{4, 10}, {5, 10}, {7, 10}, {6, 10}}
	if !slices.Equal(g.footprints, want) {
		t.Errorf("back a step: %v", g.footprints)
	}
	g.Player = Point{6, 10}
	g.footprintsTo(Point{9, 10})
	want = []Point{{6, 10}, {7, 10}, {8, 10}, {9, 10}}
	if !slices.Equal(g.footprints, want) {
		t.Errorf("leapt: %v", g.footprints)
	}
	g.Player = Point{9, 10}
	g.footprintsTo(Point{3, 3})
	if want := []Point{{3, 3}}; !slices.Equal(g.footprints, want) {
		t.Errorf("warped: %v", g.footprints)
	}
}
