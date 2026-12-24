package rogue

import (
	"math"
	"math/rand/v2"
	"slices"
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
	for _, id := range []string{"suimin", "konran", "metsubushi", "kuchinashisou", "ishukushoutane", "monowasure"} {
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
	if thrown != 6 {
		t.Errorf("thrown %d, want 6", thrown)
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
// damage by damage, gives the chances of the plain way, HP by HP, but
// for the negligible ones it drops at the ends (off by 1e-10 at most).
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
		// (Chances, summing to 1, as a blow's.)
		sum := 0.0
		for _, q := range hits {
			sum += q
		}
		for d := range hits {
			if sum > 0 {
				hits[d] /= sum
			}
		}
		_, bs := blowChances(nil, hits)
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
			if math.Abs(da-db) > 1e-10 {
				t.Fatalf("dead %v, plainly %v", db, da)
			}
			for h := range a {
				if h >= lo && h <= hi && math.Abs(a[h]-b[h]) > 1e-10 || (h < lo || h > hi) && a[h] > 1e-10 {
					t.Fatalf("HP %d: %v, plainly %v (lo %d, hi %d)", h, b[h], a[h], lo, hi)
				}
			}
		}
	}
}

// TestReviveReckoned: a grass of 復活 carried, known, lowers the chance
// of dying fighting (the player gets up once with its max HP), and the
// bot still takes a cheap answer enough before it risks the grass.
func TestReviveReckoned(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	b := NewBot(BotCareful, 1)
	b.LookAhead = false
	g.Player = Point{r.X + 1, r.Y + 1}
	g.Facing = "right"
	g.HP, g.MaxHP = 30, 80
	m := place(g, kind("ryu2"), Point{r.X + 2, r.Y + 1})
	ms := []*Monster{m}
	fight := fightDeath(g, ms, g.HP, 0)
	if fight < b.risk() {
		t.Fatalf("fight %.3f: not a danger", fight)
	}
	if _, f := b.reviveAnswers(g, ms, nil, fight); f != fight {
		t.Errorf("no grass: fight %.3f, want %.3f", f, fight)
	}
	grass := carry(g, "fukkatsu", 0)
	g.identified[grass.Def.ID] = true
	answers, f := b.reviveAnswers(g, ms, nil, fight)
	if again := fightDeath(g, ms, g.MaxHP, 0); math.Abs(f-fight*again) > 1e-9 || f >= fight {
		t.Errorf("with the grass: fight %.3f, want %.3f (under %.3f)", f, fight*again, fight)
	}
	if len(answers) != 1 || answers[0].command != commandFight || answers[0].cost <= 0 {
		t.Errorf("answers %+v, want fighting on at a cost", answers)
	}
	// A scroll of 迷子 (cheap, enough) goes before the grass.
	scroll := carry(g, "maigo", 0)
	g.identified[scroll.Def.ID] = true
	if a, _ := b.Next(g); a != "inventory" || len(b.plan) != 2 || b.plan[0].item != scroll {
		t.Errorf("the bot does %q, plan %+v: want to read 迷子", a, b.plan)
	}
}

// TestBotDangerFoesNear: a scroll the bot knows to bring the monsters of
// the floor round it (引き寄せ, 魔物部屋) is no answer to read in danger.
func TestBotDangerFoesNear(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	m := place(g, kind("ryu4"), Point{r.X + 3, r.Y + 1})
	g.MaxHP, g.HP = 60, 30
	for _, id := range []string{"hikiyose", "mamonobeya"} {
		carry(g, id, 0)
	}
	b := NewBot(BotCareful, 1)
	for _, a := range b.answers(g, []*Monster{m}, []*Monster{m}) {
		if a.item != nil && a.command == commandRead {
			t.Errorf("reads %s", a.item.Def.Name)
		}
	}
}

// TestBotDangerIdleAndHeals: with every answer hopeless, an answer that
// does nothing to the fight (a scroll of 千里眼) is dropped, a healing
// grass kept; the grasses of healing carried lower the chance of dying
// fighting on.
func TestBotDangerIdleAndHeals(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	m := place(g, kind("ryu2"), Point{r.X + 3, r.Y + 1})
	g.MaxHP, g.HP = 60, 5
	seer := carry(g, "senrigan", 0)
	grass := carry(g, "yakusou", 0)
	b := NewBot(BotCareful, 1)
	ms := []*Monster{m}
	answers := b.answers(g, ms, ms)
	fight := fightDeath(g, ms, g.HP, 0)
	if fight < hopeless {
		t.Fatalf("fight %.2f: not hopeless", fight)
	}
	if healed := b.healFight(g, ms, answers, fight); healed >= fight {
		t.Errorf("with a healing grass %.3f, without %.3f", healed, fight)
	}
	kept := b.dropIdle(g, ms, ms, answers)
	if slices.ContainsFunc(kept, func(a botAnswer) bool { return a.item == seer }) {
		t.Error("kept reading 千里眼")
	}
	if !slices.ContainsFunc(kept, func(a botAnswer) bool { return a.item == grass && a.command == commandDrink }) {
		t.Error("dropped drinking 薬草")
	}
}

// TestBlowsToKill: the blows to kill by the spread of the damage: HP 18
// to blows of 18.75 takes one 3 times in 4 (a blow of 18 or more), HP 19
// one a bit more than half the time; HP 38, two blows half the time (the
// mean alone said 1 and 3). Fixed rules, the mean alone.
func TestBlowsToKill(t *testing.T) {
	for _, c := range []struct {
		hp   int
		want float64
	}{{17, 1.02}, {18, 1.233}, {19, 1.447}, {38, 2.5}} {
		if got := blowsToKill(18.75, c.hp, false); math.Abs(got-c.want) > 0.01 {
			t.Errorf("HP %d: %v, want %v", c.hp, got, c.want)
		}
	}
	if got := blowsToKill(18.75, 19, true); got != 2 {
		t.Errorf("fixed: %v", got)
	}
}

// TestDeathTailTwice: one that moves twice, alive on the turn after its
// last by a chance, makes both its attacks then by that chance, not each
// by it apart (C11, 2026-12-20: a 蜂 at 1F of gogo reckoned 0.6%).
func TestDeathTailTwice(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("hachi1"), Point{r.X + 1, r.Y})
	m.Speed = SpeedDouble
	hits := []float64{0.12, 0, 0, 0, 0.88}
	f := foe{hits, 1, 0, m, 0.087}
	if n := foeAttacks(g, m, 1); n != 2 {
		t.Fatalf("attacks %d", n)
	}
	want := 0.087 * 0.88 * 0.88
	if got := deathDP(g, 7, []foe{f}); math.Abs(got-want) > 1e-12 {
		t.Errorf("death %v, want %v", got, want)
	}
	// One that moves once: as before, its blow by the chance.
	m.Speed = SpeedNormal
	if got := deathDP(g, 4, []foe{f}); math.Abs(got-0.087*0.88) > 1e-12 {
		t.Errorf("once: death %v", got)
	}
}

// TestDeathAnger: a 赤鬼 that gets angry halfway through the fight is
// deadlier than one that would not (its attack doubled once at half
// HP); one angry already is reckoned at its attack as it is.
func TestDeathAnger(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 45, 45
	m := place(g, kind("oni3"), Point{r.X + 1, r.Y})
	calm := *m
	calm.Enraged = true
	angry, without := oneOnOneDeath(g, m), oneOnOneDeath(g, &calm)
	if angry <= without {
		t.Errorf("with anger %v, without %v", angry, without)
	}
	f, after := angerFoes(g, m, killedFoe(g, m, 1, 4), 0, 4)
	if len(after) != 1 || f.last >= after[0].first || after[0].m.Attack != m.Attack*2 {
		t.Errorf("split %+v %+v", f, after)
	}
}
