package rogue

import (
	"math"
	"testing"
)

// TestFarHits: a dragon that breathes from anywhere in its room hurts the
// player from afar, by its chance, for its damage; one asleep, or next to
// the player, does not; a fight with it is deadlier than without its
// breath, and the bot answers it with no enemy next.
func TestFarHits(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 30, 30
	m := place(g, kind("ryuu2"), Point{r.X + 5, r.Y + 2})
	a, _ := m.ability(AbilityBreath)
	hits := farHits(g, m)
	if hits == nil {
		t.Fatal("no breath from afar")
	}
	if math.Abs(hits[a.Values[2]]-float64(a.Values[1])/100) > 1e-9 {
		t.Errorf("breath %v", hits)
	}
	var sum float64
	for _, p := range hits {
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("sum %v", sum)
	}
	m.Asleep = 5
	if farHits(g, m) != nil {
		t.Error("asleep")
	}
	m.Asleep = 0
	plain := *m
	plain.Def = kind("ryu2")
	with, without := fightDeath(g, []*Monster{m}, g.HP, 0), fightDeath(g, []*Monster{&plain}, g.HP, 0)
	if with <= without {
		t.Errorf("with the breath %v, without %v", with, without)
	}
	m.Pos = Point{r.X + 1, r.Y}
	if farHits(g, m) != nil {
		t.Error("next to the player")
	}
}

// TestHeldShare: a monster that puts the player to sleep makes the fight
// longer, and deadlier; with 予防, not.
func TestHeldShare(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.HP, g.MaxHP = 40, 40
	m := place(g, kind("manako2"), Point{r.X + 2, r.Y + 1})
	if s := heldShare(g, []*Monster{m}); s <= 1 {
		t.Fatalf("share %v", s)
	}
	plain := *m
	plain.Def = kind("kuma1")
	plain.Attack, plain.MaxHP, plain.Defense = m.Attack, m.MaxHP, m.Defense
	if oneOnOneDeath(g, m) <= oneOnOneDeath(g, &plain) {
		t.Errorf("eye %v, plain %v", oneOnOneDeath(g, m), oneOnOneDeath(g, &plain))
	}
	g.Prevent = true
	if s := heldShare(g, []*Monster{m}); s != 1 {
		t.Errorf("prevented: %v", s)
	}
}

// TestDrainTurns: a drainer takes longer to kill than its HP alone says.
func TestDrainTurns(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.HP, g.MaxHP = 60, 60
	m := place(g, kind("hiru2"), Point{r.X + 2, r.Y + 1})
	plain := *m
	plain.Def = kind("kuma1")
	if killTurns(g, m) <= killTurns(g, &plain) {
		t.Errorf("drainer %v, plain %v", killTurns(g, m), killTurns(g, &plain))
	}
}

// TestChargeFlee: a boar on the player's line charges it from afar, for
// its damage, never missing, and blowAwayDamage more for the wall behind
// the player; walking away it charges again and again
// (Shougo 2026-12-13: the bot fled a boar reckoning one charge, holding
// a 無敵草), so two of its charges are deadly; with a monster in the way
// it does not charge.
func TestChargeFlee(t *testing.T) {
	g, r := roomGameWhere(t, 8, 3, walledCorner)
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("inoshishi3"), Point{r.X + 5, r.Y})
	a, _ := m.ability(AbilityCharge)
	g.HP, g.MaxHP = a.Values[1]+5, a.Values[1]+5
	hits := farHits(g, m)
	if n := a.Values[1] + blowAwayDamage; len(hits) != n+1 || hits[n] != 1 {
		t.Fatalf("charge %v", hits)
	}
	if d := fleeDeath(g, []*Monster{m}, g.HP, 4, Point{r.X, r.Y + 1}); d < 0.5 {
		t.Errorf("fleeing: %v", d)
	}
	place(g, kind("kuma1"), Point{r.X + 2, r.Y})
	if farHits(g, m) != nil {
		t.Error("charged through a monster")
	}
}

// TestFarHitsMagic: a 大魔導 on a line with the player halves its HP by
// its share of the chance, and its bolts of sleep make the fight longer;
// next to the player, neither.
func TestFarHitsMagic(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 100, 100
	m := place(g, kind("mahou3"), Point{r.X + 4, r.Y})
	m.Dozing = false
	a, _ := m.ability(AbilityMagic)
	hits := farHits(g, m)
	if hits == nil {
		t.Fatal("no bolt from afar")
	}
	per := float64(a.Values[1]) / 100 / float64(len(a.Effects))
	if len(hits) != 51 || math.Abs(hits[50]-per) > 1e-9 || math.Abs(hits[0]-(1-per)) > 1e-9 {
		t.Errorf("bolts %v", hits)
	}
	if heldShare(g, []*Monster{m}) <= 1 {
		t.Error("sleep not counted")
	}
	m.Pos = Point{r.X + 1, r.Y}
	if farHits(g, m) != nil || heldShare(g, []*Monster{m}) != 1 {
		t.Error("next to the player")
	}
}
