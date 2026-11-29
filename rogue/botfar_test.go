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
