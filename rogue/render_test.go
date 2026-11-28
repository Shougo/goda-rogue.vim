package rogue

import "testing"

// TestAxis shows the line the player faces after turning, to the wall,
// until another action.
func TestAxis(t *testing.T) {
	g, r := roomGame(t, 4, 3)
	g.look()
	if err := g.Do("turn", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	s := g.Render(Size{200, 60})
	// From the player's tile to the east wall of the room (rooms may have
	// a door or a corridor on that side: count the walkable seen tiles).
	want := 0
	for p := g.Player.Add(Directions["right"]); g.Level.At(p).Walkable() && g.IsSeen(p); p = p.Add(Directions["right"]) {
		want++
	}
	if want < r.W-1 {
		t.Fatalf("only %d tiles to the right", want)
	}
	if got := len(s.Highlights[hlFacing]) + len(s.Highlights[hlFacingFar]); got != want {
		t.Errorf("axis of %d tiles, want %d", got, want)
	}
	// Gone at the next action.
	if err := g.Do("wait", nil); err != nil {
		t.Fatal(err)
	}
	if got := len(g.Render(Size{200, 60}).Highlights[hlFacing]); got != 1 {
		t.Errorf("after waiting: %d tiles", got)
	}
}

// TestAxisReach: the axis past the tiles a throw or an arrow reaches is
// in another color.
func TestAxisReach(t *testing.T) {
	g, r := roomGame(t, 16, 3)
	g.Player = Point{r.X, r.Y + 1}
	g.look()
	if err := g.Do("turn", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	s := g.Render(Size{200, 60})
	// The facing tile and throwRange-1 more, then the rest of the room.
	if near, far := len(s.Highlights[hlFacing]), len(s.Highlights[hlFacingFar]); near != throwRange || far < r.W-1-throwRange {
		t.Errorf("%d tiles near, %d far (room %d wide)", near, far, r.W)
	}
}
