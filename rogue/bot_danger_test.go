package rogue

import (
	"testing"
)

// TestBotDangerSealed: its mouth sealed, the bot answers a danger with
// what it can do (a grass thrown, a staff waved), not with a grass to
// drink that it cannot (it fought on so, 2026-12-10).
func TestBotDangerSealed(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	place(g, kind("kuma1"), Point{r.X + 2, r.Y + 1})
	g.MaxHP, g.HP = 60, 8
	carry(g, "yakusou", 0)
	carry(g, "suimin", 0)
	g.Facing = "right"
	b := NewBot(BotCareful, 1)
	b.LookAhead = false
	a, _ := b.Next(g)
	if a != "inventory" || len(b.plan) != 2 || b.plan[1].label != commandDrink {
		t.Fatalf("not sealed: %s [%s] %+v", a, b.rule, b.plan)
	}
	g.Sealed = true
	b.plan = nil
	a, _ = b.Next(g)
	if b.rule != "危険に答える" || a != "inventory" || len(b.plan) != 2 || b.plan[1].label != commandThrow {
		t.Errorf("sealed: %s [%s] %+v", a, b.rule, b.plan)
	}
}
