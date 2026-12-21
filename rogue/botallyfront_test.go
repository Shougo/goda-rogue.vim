package rogue

import "testing"

// TestAllyFront: pressed with a strong ally next to it, the bot steps into
// the ally (they change places) and then waits behind it while it fights;
// not for an ally under half its HP, nor onto a tile next to an enemy.
func TestAllyFront(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 2, r.Y + 1}
	e := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	a := place(g, kind("oni1"), Point{r.X + 1, r.Y + 1})
	a.Ally, a.Order = true, OrderFollow
	if act, args := b.allyFront(g); act != "move" || args[0] != directionName(Point{-1, 0}) {
		t.Fatalf("allyFront: %s %v, want a step into the ally", act, args)
	}
	g.Player, a.Pos = a.Pos, g.Player
	if act, _ := b.allyFront(g); act != "wait" {
		t.Errorf("behind the ally fighting: %s, want wait", act)
	}

	g.Player, a.Pos = a.Pos, g.Player
	a.HP = a.MaxHP/2 - 1
	if act, _ := b.allyFront(g); act != "" {
		t.Errorf("with an ally under half its HP: %s", act)
	}
	a.HP = a.MaxHP
	place(g, kind("nezumi1"), Point{r.X, r.Y + 1})
	if act, _ := b.allyFront(g); act != "" {
		t.Errorf("onto a tile next to an enemy: %s", act)
	}
	_ = e
}
