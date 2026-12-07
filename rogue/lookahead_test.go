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
	far := place(g, kind("nezumi1"), Point{r.X - 4, r.Y - 4})
	g.Level.set(far.Pos, TileRock)
	g.hitPlayer(hit)
	g.look()
	if !slices.Contains(g.visibleEnemies(), seen) || slices.Contains(g.visibleEnemies(), far) {
		t.Fatalf("in sight: seen %v, far %v", slices.Contains(g.visibleEnemies(), seen), slices.Contains(g.visibleEnemies(), far))
	}
	c := g.Clone()
	hideUnseen(g, c)
	var at []Point
	for _, m := range c.Monsters {
		at = append(at, m.Pos)
	}
	if !slices.Equal(at, []Point{seen.Pos, hit.Pos}) {
		t.Errorf("in the copy: %v; seen %v, hit %v", at, seen.Pos, hit.Pos)
	}
}
