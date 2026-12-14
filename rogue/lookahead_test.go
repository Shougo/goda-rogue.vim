package rogue

import (
	"slices"
	"testing"
)

// TestHideUnseen: the copies of the look-ahead hold the enemies in sight
// and those that struck the player, not the others.
func TestHideUnseen(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	seen := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	hit := place(g, kind("nezumi1"), Point{r.X - 1, r.Y})
	g.Level.set(hit.Pos, TileRock)
	// (Out of the room, four tiles off, on whichever side the map has
	// room for: the room lies where the floor's seed puts it.)
	at := Point{r.X - 4, r.Y - 4}
	if at.X < 1 || at.Y < 1 {
		at = Point{r.X + r.W + 3, r.Y + r.H + 3}
	}
	far := place(g, kind("nezumi1"), at)
	g.Level.set(far.Pos, TileRock)
	g.hitPlayer(hit)
	g.look()
	if !slices.Contains(g.visibleEnemies(), seen) || slices.Contains(g.visibleEnemies(), far) {
		t.Fatalf("in sight: seen %v, far %v", slices.Contains(g.visibleEnemies(), seen), slices.Contains(g.visibleEnemies(), far))
	}
	c := g.Clone()
	hideUnseen(g, c)
	var in []Point
	for _, m := range c.Monsters {
		in = append(in, m.Pos)
	}
	if !slices.Equal(in, []Point{seen.Pos, hit.Pos}) {
		t.Errorf("in the copy: %v; seen %v, hit %v", in, seen.Pos, hit.Pos)
	}
}
