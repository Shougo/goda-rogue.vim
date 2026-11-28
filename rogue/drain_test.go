package rogue

import (
	"slices"
	"testing"
)

// TestDrainBlow: a blow of 蛭 that drains takes so much HP, defense
// aside, and heals it as much; on another monster too.
func TestDrainBlow(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MonsterHitRate = 100 })
	g.HP, g.MaxHP = 50, 50
	m := place(g, kind("hiru1"), g.Player.Add(Point{1, 0}))
	m.Def = withDrain(m.Def, 100)
	m.HP = 4
	g.hitPlayer(m)
	if g.HP != 30 || m.HP != m.MaxHP {
		t.Errorf("HP %d, its HP %d/%d", g.HP, m.HP, m.MaxHP)
	}
	// The player with 10 HP left: drained to death, no more taken.
	g.HP = 10
	m.HP = 1
	g.hitPlayer(m)
	if g.Over == "" || m.HP != 11 {
		t.Errorf("over %q, its HP %d", g.Over, m.HP)
	}
	// On another monster.
	o := place(g, kind("nezumi4"), g.Player.Add(Point{0, 1}))
	o.HP, o.MaxHP = 100, 100
	m.HP = 1
	g.hitMonster(m, o)
	if o.HP != 80 || m.HP != 14 {
		t.Errorf("its HP %d, the other's %d", m.HP, o.HP)
	}
}

// withDrain returns def with the chance of its drain set to c.
func withDrain(def *MonsterDef, c int) *MonsterDef {
	d := *def
	d.Abilities = nil
	for _, a := range def.Abilities {
		if a.Name == AbilityDrain {
			a.Values = []int{c, a.Values[1]}
		}
		d.Abilities = append(d.Abilities, a)
	}
	return &d
}

// TestBotDrain: the bots reckon the drain in the damage of a blow.
func TestBotDrain(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	m := place(g, kind("hiru1"), g.Player.Add(Point{1, 0}))
	p := hitDamages(g, m)
	if len(p) != 21 || p[20] <= 0.2 || p[20] >= 0.25 {
		t.Errorf("damages %v", p)
	}
}

// TestLevelDrain: a blow of 貘 that drains takes a level (two at the
// higher ranks), not under 1.
func TestLevelDrain(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MonsterHitRate = 100 })
	g.HP, g.MaxHP = 500, 500
	g.levelUps()
	for range 3 {
		g.levelUp()
	}
	level := g.PlayerLevel
	m := place(g, kind("baku3"), g.Player.Add(Point{1, 0}))
	d := *m.Def
	d.Abilities = []Ability{{Name: AbilityLevelDrain, Values: []int{100, 2}}}
	m.Def = &d
	g.hitPlayer(m)
	if g.PlayerLevel != level-2 {
		t.Errorf("level %d, was %d", g.PlayerLevel, level)
	}
	g.PlayerLevel = 1
	g.hitPlayer(m)
	if g.PlayerLevel != 1 {
		t.Errorf("level %d from 1", g.PlayerLevel)
	}
}

// TestColdAndVenom: a breath of cold makes the player slow; one of
// venom takes its strength.
func TestColdAndVenom(t *testing.T) {
	for _, c := range []struct {
		id   string
		kind AbilityName
	}{{"hyouryu1", AbilityFrost}, {"dokuryu1", AbilityVenom}} {
		g, r := roomGame(t, 8, 3)
		g.Player = Point{r.X, r.Y}
		g.HP, g.MaxHP = 100, 100
		str := g.CurrentStrength()
		m := place(g, kind(c.id), Point{r.X + 4, r.Y})
		a, _ := m.ability(c.kind)
		// (A copy: the kind's values stay as they are.)
		a.Values = slices.Clone(a.Values)
		a.Values[1] = 100
		if !g.breatheAt(m, a, c.kind) {
			t.Fatalf("%s: no breath", c.id)
		}
		if g.HP != 100-a.Values[2] {
			t.Errorf("%s: HP %d", c.id, g.HP)
		}
		switch c.kind {
		case AbilityFrost:
			if g.Slowed == 0 {
				t.Error("cold: not slow")
			}
		case AbilityVenom:
			if g.CurrentStrength() != str-a.Values[3] {
				t.Errorf("venom: strength %d, was %d", g.CurrentStrength(), str)
			}
		}
	}
}
