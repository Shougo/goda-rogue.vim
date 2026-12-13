package rogue

import "testing"

// TestEscapeDeath: a bracelet of 転移 put on is the fight with a way out
// each turn: no way out, the fight after a turn (fightDeath); the more
// often it leaps, the less deadly.
func TestEscapeDeath(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	ms := []*Monster{
		place(g, kind("kuma1"), Point{r.X + 2, r.Y + 1}),
		place(g, kind("kuma1"), Point{r.X + 2, r.Y + 2}),
		place(g, kind("kuma1"), Point{r.X, r.Y + 1}),
	}
	g.HP = 20
	fight := fightDeath(g, ms, g.HP, 1)
	if d := escapeDeath(g, ms, g.HP, 0); d < fight-0.01 || d > fight+0.01 {
		t.Errorf("no leap %.3f, the fight %.3f", d, fight)
	}
	low, high := escapeDeath(g, ms, g.HP, 0.1), escapeDeath(g, ms, g.HP, 0.5)
	if !(high < low && low < fight) {
		t.Errorf("fight %.3f, 10%% %.3f, 50%% %.3f", fight, low, high)
	}
	b := NewBot(BotCareful, 1)
	leap := carry(g, "takatobiu", 0)
	if as := b.itemAnswers(g, ms, ms, leap, []*ItemDef{leap.Def}); len(as) != 1 || as[0].command != commandEquip {
		t.Errorf("answers %+v", as)
	}
	g.equip(carry(g, "chikara", 0))
	g.equip(carry(g, "kehai", 0))
	if as := b.itemAnswers(g, ms, ms, leap, []*ItemDef{leap.Def}); len(as) != 0 {
		t.Errorf("no slot: %+v", as)
	}
}

// TestRefugeAnswer: on the water, the bot walks to a tile with no floor
// next to it, away from an enemy that does not swim, and waits there
// while hurt.
func TestRefugeAnswer(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for x := r.X + 3; x <= r.X+5; x++ {
		for y := r.Y + 1; y <= r.Y+3; y++ {
			g.Level.set(Point{x, y}, TileWater)
		}
	}
	g.Player = Point{r.X + 2, r.Y + 2}
	m := place(g, kind("kuma1"), Point{r.X, r.Y + 2})
	b := NewBot(BotCareful, 1)
	if _, ok := b.refugeAnswer(g, []*Monster{m}); ok {
		t.Error("no bracelet")
	}
	wear(g, "mizugumo")
	a, ok := b.refugeAnswer(g, []*Monster{m})
	if !ok || a.command != "move right" {
		t.Fatalf("to the water: %v %+v", ok, a)
	}
	g.Player = Point{r.X + 4, r.Y + 2}
	g.HP = g.MaxHP / 2
	if a, ok := b.refugeAnswer(g, []*Monster{m}); !ok || a.command != "wait" || a.chance != 0 {
		t.Errorf("hurt there: %v %+v", ok, a)
	}
	g.HP = g.MaxHP
	if _, ok := b.refugeAnswer(g, []*Monster{m}); ok {
		t.Error("at full HP there")
	}
}

// TestUselessSituational: a known bracelet of 転移 is kept past the first
// floors while no other is carried spare, and gives way to one.
func TestUselessSituational(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	leap := carry(g, "takatobiu", 0)
	if !uselessBracelet(g, leap) {
		t.Error("on the first floor")
	}
	g.Depth = g.Dungeon.Floors / 2
	if uselessBracelet(g, leap) {
		t.Error("deeper, alone")
	}
	other := carry(g, "sabiyoke", 0)
	if !uselessBracelet(g, leap) || uselessBracelet(g, other) {
		t.Errorf("with a spare: leap %v, other %v", uselessBracelet(g, leap), uselessBracelet(g, other))
	}
}
