package rogue

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// TestClone: a clone goes on as the game would, with the same actions,
// and what is done to it does not show in the game.
func TestClone(t *testing.T) {
	for i := range 6 {
		g := NewGame(cave(), "clone"+string(rune('a'+i)))
		b := NewBot(BotCareful, uint64(i))
		for n := 0; n < 300*(i+1) && g.Over == ""; n++ {
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
		}
		if g.Over != "" {
			continue
		}
		c := g.Clone()
		before := state(g)
		if state(c) != before {
			t.Fatalf("run %d: the clone differs at once", i)
		}
		// The clone plays on: the game does not change.
		rc := rand.New(rand.NewPCG(uint64(i), 9))
		var actions [][]string
		for n := 0; n < 400 && c.Over == ""; n++ {
			a, args := randomAction(c, rc)
			if err := c.Do(a, args); err != nil {
				t.Fatal(err)
			}
			actions = append(actions, append([]string{a}, args...))
		}
		if state(g) != before {
			t.Fatalf("run %d: playing the clone changed the game", i)
		}
		// The game, given the same actions, ends as the clone did.
		for _, a := range actions {
			if err := g.Do(a[0], a[1:]); err != nil {
				t.Fatal(err)
			}
		}
		if got, want := state(g), state(c); got != want {
			t.Errorf("run %d: the game and its clone part:\n%s\n---\n%s", i, got, want)
		}
	}
}

// TestCloneHidden: a clone that breaks a pillar leaves the game's pillar
// standing, with what it hides (a far 50F run's replay broke a pillar the
// bot had broken in a look-ahead only: 2026-12-21).
func TestCloneHidden(t *testing.T) {
	g := NewGame(cave(), "hidden")
	r := g.Level.Rooms[0]
	p := Point{r.X + 1, r.Y + 1}
	if p == g.Player {
		p.X++
	}
	h := &Hidden{Kind: HiddenPillar, Item: g.newTreasure(rand.New(rand.NewPCG(1, 2)), p)}
	g.Level.set(p, TileRock)
	g.Level.Hidden = map[Point]*Hidden{p: h}
	pos := h.Item.Pos
	c := g.Clone()
	if !c.breakHidden(p) {
		t.Fatalf("the clone has no pillar at %v", p)
	}
	if g.Level.Hidden[p] != h || g.Level.At(p) != TileRock || h.Item.Pos != pos || slices.Contains(g.Items, h.Item) {
		t.Fatalf("breaking the clone's pillar at %v broke the game's", p)
	}
	if !g.breakHidden(p) {
		t.Fatalf("the game's pillar at %v is gone", p)
	}
}
