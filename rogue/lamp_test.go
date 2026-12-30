package rogue

import "testing"

// TestLamp: on a dark floor or in the fog, what the player sees is lit, and
// the tiles around it are dim, not those behind a wall nor unknown.
func TestLamp(t *testing.T) {
	g := mapGame(t)
	r := g.Level.Rooms[g.Level.RoomAt(g.Player)]
	g.Player = Point{r.X, r.Y + r.H/2}
	g.look()
	count := func() (lamp, dim int) {
		s := g.Render(Size{80, 24})
		return len(s.Highlights[hlLamp]), len(s.Highlights[hlLampDim])
	}
	if lamp, dim := count(); lamp+dim > 0 {
		t.Errorf("a floor not dark: %d, %d", lamp, dim)
	}
	g.Dark = true
	// Beside the left wall of the room.
	if lamp, dim := count(); lamp != 6 || dim != 5+4 && dim != 5 {
		t.Errorf("dark: %d, %d", lamp, dim)
	}
	if p := g.Player.Add(Point{-2, 0}); g.lamp(p) != "" {
		t.Error("light behind the wall")
	}
	p := g.Player.Add(Point{2, 0})
	if g.lamp(p) != hlLampDim {
		t.Error("not dim")
	}
	g.Seen[p.Y*g.Level.W+p.X] = false
	if g.lamp(p) != "" {
		t.Error("an unknown tile lit")
	}
	g.Blind = 5
	if lamp, dim := count(); lamp+dim > 0 {
		t.Errorf("blind: %d, %d", lamp, dim)
	}
}
