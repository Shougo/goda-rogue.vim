package rogue

import (
	"math/rand/v2"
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

// TestBotDangerNoFlee: pulled back over and over, the bot does not flee
// for a while (decide); it answers the danger with an item then, not by
// fighting on (it died so, a grass of healing unused, 2026-12-10).
func TestBotDangerNoFlee(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	place(g, kind("kuma1"), Point{r.X + 3, r.Y + 1})
	g.Stairs = Point{r.X, r.Y + 1}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.MaxHP, g.HP = 60, 8
	carry(g, "yakusou", 0)
	g.Facing = "right"
	b := NewBot(BotCareful, 1)
	b.LookAhead = false
	a, args := b.Next(g)
	if a != "move" || len(args) != 1 || args[0] != "left" {
		t.Fatalf("free: %s %v [%s] %+v", a, args, b.rule, b.plan)
	}
	b.plan = nil
	b.noFleeTill = g.Turn + shutTurns
	a, args = b.Next(g)
	if b.rule != "危険に答える" || a != "inventory" || len(b.plan) != 2 || b.plan[1].label != commandDrink {
		t.Errorf("no flight: %s %v [%s] %+v", a, args, b.rule, b.plan)
	}
}

// TestFleeDeathSlowed: slowed, the player walking away is kept up with
// by an enemy of normal speed, which hits it on the way.
func TestFleeDeathSlowed(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	m := place(g, kind("kuma1"), Point{r.X + 3, r.Y + 1})
	step := Point{r.X + 1, r.Y + 1}
	g.MaxHP, g.HP = 60, 12
	ms := []*Monster{m}
	if d := fleeDeath(g, ms, g.HP, 5, step); d != 0 {
		t.Fatalf("not slowed: %v", d)
	}
	g.Slowed = 10
	if d := fleeDeath(g, ms, g.HP, 5, step); d < 0.5 {
		t.Errorf("slowed: %v", d)
	}
}

// TestBotDangerNoFleeHopeless: pulled back, with every answer reckoned
// hopeless, the bot fights on: it uses no item on the look-ahead's
// small lead.
func TestBotDangerNoFleeHopeless(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	place(g, kind("ryu4"), Point{r.X + 3, r.Y + 1})
	g.MaxHP, g.HP = 60, 30
	carry(g, "onigiri", 0)
	g.Facing = "right"
	b := NewBot(BotCareful, 1)
	b.noFleeTill = g.Turn + shutTurns
	if a, args := b.Next(g); b.rule == "危険に答える" {
		t.Errorf("used an item: %s %v %+v", a, args, b.plan)
	}
}

// TestBotDangerSelfAfflicting: a grass the bot knows to put itself to
// sleep (or confuse, blind, seal it) is no answer to drink, whatever the
// look-ahead makes of it; it is still one to throw.
func TestBotDangerSelfAfflicting(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	m := place(g, kind("ryu4"), Point{r.X + 3, r.Y + 1})
	g.MaxHP, g.HP = 60, 30
	for _, id := range []string{"suimin", "konran", "metsubushi", "kuchinashisou"} {
		carry(g, id, 0)
	}
	b := NewBot(BotCareful, 1)
	thrown := 0
	for _, a := range b.answers(g, []*Monster{m}, []*Monster{m}) {
		if a.item == nil {
			continue
		}
		switch a.command {
		case commandDrink:
			t.Errorf("drinks %s", a.item.Def.Name)
		case commandThrow:
			thrown++
		}
	}
	if thrown != 4 {
		t.Errorf("thrown %d, want 4", thrown)
	}
}

// TestBotDangerPuller: a frog next to the player would pull it back on
// its way to the stairs: striking it down first is an answer, better
// than walking on under its pulls, and the bot turns to it.
func TestBotDangerPuller(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 3, r.Y + 1}
	frog := place(g, kind("kaeru1"), Point{r.X + 4, r.Y + 1})
	frog.Dozing = false
	g.MaxHP, g.HP = 60, 40
	g.Facing = "left"
	ms := []*Monster{frog}
	// A monster house coming at it, from the right.
	for y := r.Y; y < r.Y+3; y++ {
		ms = append(ms, place(g, kind("kuma1"), Point{r.X + 6, y}))
	}
	step := Point{r.X + 2, r.Y + 1}
	if !pulledBack(g, step) {
		t.Fatal("not pulled back")
	}
	b := NewBot(BotCareful, 1)
	a, ok := b.pullerAnswer(g, ms, step, 6, leaveCost)
	if !ok || a.target != frog || a.command != commandAttack {
		t.Fatalf("no answer to strike the frog: %+v", a)
	}
	if walk := fleeDeath(g, ms, g.HP, 6, step); a.chance >= walk {
		t.Errorf("striking %.3f, walking %.3f", a.chance, walk)
	}
	if act, args := b.take(g, &a); act != "turn" || len(args) != 1 || args[0] != "right" {
		t.Errorf("%s %v", act, args)
	}
	g.Facing = "right"
	if act, _ := b.take(g, &a); act != "attack" {
		t.Errorf("facing it: %s", act)
	}
}

// TestBotDangerTrap: with nothing else to answer a danger, the bot steps
// onto a trap of warp it has found next to it, then on it on purpose, as
// the player of issue #6 used traps (TrapEscape).
func TestBotDangerTrap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	bear := place(g, kind("kuma1"), Point{r.X + 3, r.Y + 1})
	warp := &Trap{Def: g.Dungeon.Trap("warp"), Pos: Point{r.X + 1, r.Y + 1}, Found: true}
	g.Traps = []*Trap{warp}
	g.MaxHP, g.HP = 60, 8
	g.Facing = "right"
	b := NewBot(BotCareful, 1)
	b.LookAhead = false
	b.TrapEscape = true
	a, args := b.Next(g)
	if b.rule != "危険に答える" || a != "move" || len(args) != 1 || args[0] != "left" {
		t.Fatalf("next to it: %s %v [%s]", a, args, b.rule)
	}
	g.Player, bear.Pos = warp.Pos, Point{r.X + 2, r.Y + 1}
	b.plan = nil
	if a, _ = b.Next(g); b.rule != "危険に答える" || a != "foot" || len(b.plan) != 1 || b.plan[0].label != commandStep {
		t.Fatalf("on it: %s [%s] %+v", a, b.rule, b.plan)
	}
	b.TrapEscape = false
	b.plan = nil
	if a, args = b.Next(g); a == "foot" {
		t.Errorf("without TrapEscape: %s %v [%s]", a, args, b.rule)
	}
}

// TestStrikeExact: strike, going through the HP with a chance only,
// damage by damage, gives the chances of the plain way, HP by HP, to the
// bit (the bots decide alike).
func TestStrikeExact(t *testing.T) {
	plain := func(alive, next []float64, bs []blowChance, dead *float64) []float64 {
		clear(next)
		for h, p := range alive {
			if p == 0 {
				continue
			}
			for _, b := range bs {
				if h-b.d <= 0 {
					*dead += p * b.q
				} else {
					next[h-b.d] += p * b.q
				}
			}
		}
		return next
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		hp := 1 + rng.IntN(120)
		hits := make([]float64, 1+rng.IntN(40))
		for d := range hits {
			if rng.IntN(3) > 0 {
				hits[d] = rng.Float64()
			}
		}
		bs := blowChances(hits)
		a, an := make([]float64, hp+1), make([]float64, hp+1)
		b, bn := make([]float64, hp+1), make([]float64, hp+1)
		a[hp], b[hp] = 1, 1
		lo, hi := hp, hp
		da, db := 0.0, 0.0
		for range 1 + rng.IntN(30) {
			a, an = plain(a, an, bs, &da), a
			var n []float64
			n, lo, hi = strike(b, bn, bs, &db, lo, hi)
			b, bn = n, b
			if da != db {
				t.Fatalf("dead %v, plainly %v", db, da)
			}
			for h := range a {
				if h >= lo && h <= hi && a[h] != b[h] || (h < lo || h > hi) && a[h] != 0 {
					t.Fatalf("HP %d: %v, plainly %v (lo %d, hi %d)", h, b[h], a[h], lo, hi)
				}
			}
		}
	}
}
