package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestStill: a still monster never steps, but hits the player next to
// it, and shoots.
func TestStill(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("ki1"), Point{r.X + 5, r.Y})
	m.Dozing = false
	for range 5 {
		g.act(m)
	}
	if m.Pos != (Point{r.X + 5, r.Y}) {
		t.Errorf("moved to %v", m.Pos)
	}
}

// TestHold: a blow of a monster that holds keeps the player from
// stepping away until the turns pass or the monster is gone.
func TestHold(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 999, 999
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	g.holdBy(m)
	if g.Stuck != 0 {
		t.Fatal("held by a monster without the ability")
	}
	g.Monsters = nil
	m = place(g, kind("ki1"), Point{r.X + 1, r.Y})
	for range 100 {
		if g.holdBy(m); g.Stuck > 0 {
			break
		}
	}
	if g.Stuck != 3 || g.heldBy != m || !strings.Contains(g.Message, "若木に捕まった！") {
		t.Fatalf("stuck %d, %q", g.Stuck, g.Message)
	}
	from := g.Player
	if err := g.Do("move", []string{"down"}); err != nil {
		t.Fatal(err)
	}
	if g.Player != from || g.Stuck == 0 || !strings.Contains(g.Message, "若木に捕まっていて動けない。") {
		t.Errorf("moved to %v, stuck %d, %q", g.Player, g.Stuck, g.Message)
	}
	// Gone: free.
	g.remove(m)
	if err := g.Do("move", []string{"down"}); err != nil {
		t.Fatal(err)
	}
	if g.Player == from || g.Stuck != 0 {
		t.Errorf("not free: %v, stuck %d", g.Player, g.Stuck)
	}
}

// TestHoldDrain: each of its actions, a monster drains the player it
// holds, defense aside, and gains as much; let go, no more.
func TestHoldDrain(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 999, 999
	m := place(g, kind("ki1"), Point{r.X + 1, r.Y})
	m.Dozing, m.HP, m.MaxHP = false, 1, 99
	g.holdDrain(m)
	if g.HP != 999 {
		t.Fatalf("drained, not held: HP %d", g.HP)
	}
	g.Stuck, g.heldBy = 3, m
	g.holdDrain(m)
	if g.HP != 995 || m.HP != 5 || !strings.Contains(g.Message, "若木にHPを4吸い取られた。") {
		t.Errorf("HP %d, of the tree %d, %q", g.HP, m.HP, g.Message)
	}
	m.Pos = Point{r.X + 4, r.Y}
	if g.holdDrain(m); g.HP != 995 || g.Stuck != 0 {
		t.Errorf("drained from afar: HP %d, stuck %d", g.HP, g.Stuck)
	}
	// Made an ally, it lets go.
	m.Pos = Point{r.X + 1, r.Y}
	g.Stuck, g.heldBy, m.Ally = 3, m, true
	if g.holdDrain(m); g.HP != 995 || g.Stuck != 0 {
		t.Errorf("held by an ally: HP %d, stuck %d", g.HP, g.Stuck)
	}
}

// TestHoldMonster: a tree holds a monster of the other side too, an ally
// as an enemy: it drains it, and the one held strikes but does not step,
// until its turns pass or the tree is gone.
func TestHoldMonster(t *testing.T) {
	for _, ally := range []bool{true, false} {
		g, r := roomGame(t, 9, 3)
		m := place(g, kind("ki1"), Point{r.X + 5, r.Y})
		f := place(g, kind("nezumi1"), Point{r.X + 6, r.Y})
		m.Ally, f.Ally = ally, !ally
		m.Dozing, f.Dozing = false, false
		m.HP, m.MaxHP, f.HP, f.MaxHP = 100, 999, 999, 999
		for range 100 {
			if g.holdMonster(m, f); f.holder != nil {
				break
			}
		}
		if f.holder != m || f.heldFor != 3 {
			t.Fatalf("ally %v: not held (%d)", ally, f.heldFor)
		}
		if g.holdDrain(m); f.HP != 995 || m.HP != 104 {
			t.Errorf("ally %v: HP %d, of the tree %d", ally, f.HP, m.HP)
		}
		c := g.Clone()
		if h := c.Monsters[1].holder; h != c.Monsters[0] {
			t.Errorf("ally %v: the copy is held by %p", ally, h)
		}
		from := f.Pos
		for range 3 {
			if !g.held(f) {
				t.Errorf("ally %v: let go early", ally)
			}
			if !g.act(f) || f.Pos != from {
				t.Errorf("ally %v: held, no blow, or at %v", ally, f.Pos)
			}
		}
		if g.held(f) {
			t.Errorf("ally %v: still held", ally)
		}
		f.holder, f.heldFor = m, 3
		g.remove(m)
		if g.held(f) {
			t.Errorf("ally %v: held by one gone", ally)
		}
		// Drained to its end, it is defeated.
		g.Monsters = append(g.Monsters, m)
		f.holder, f.heldFor, f.HP = m, 3, 2
		if g.holdDrain(m); g.MonsterAt(from) != nil {
			t.Errorf("ally %v: still there with HP %d", ally, f.HP)
		}
	}
}

// TestBurn: what the player throws at a monster that burns things is
// gone, with no effect; a monster's arrow too.
func TestBurn(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate, r.MonsterThrowRate = 100, 100 })
	m := place(g, kind("honoo1"), Point{r.X + 2, r.Y})
	g.Facing = "right"
	hp := m.HP
	it := carry(g, "kiya", 0)
	it.Count = 1
	command(t, g, it, commandThrow)
	if m.HP != hp || slices.Contains(g.Items, it) || !strings.Contains(g.Message, "鬼火に燃やされた！") {
		t.Errorf("HP %d of %d, items %v, %q", m.HP, hp, g.Items, g.Message)
	}
	// A monkey's stone at it, the player behind.
	g.Player = Point{r.X + 4, r.Y}
	s := place(g, kind("saru1"), Point{r.X, r.Y})
	a, _ := s.ability(AbilityShoot)
	a.Values[1] = 100
	g.shootAt(s, a)
	if m.HP != hp || len(g.Items) != 0 {
		t.Errorf("stone: HP %d, items %v", m.HP, g.Items)
	}
}
