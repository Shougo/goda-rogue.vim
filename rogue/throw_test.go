package rogue

import (
	"slices"
	"strings"
	"testing"
)

// arrows gives the player n arrows of id.
func arrows(g *Game, id string, n int) *Item {
	a := carry(g, id, 0)
	a.Count = n
	return a
}

func TestShoot(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 9999, 9999
	g.Facing = "right"
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 100 })
	// A row with rock on the right of the room (not a doorway), for the
	// arrows to fall in the room. (The room comes from the data.)
	y := r.Y
	for g.Level.At(Point{r.X + r.W, y}).Walkable() {
		y++
	}
	g.Player = Point{r.X, y}
	if err := g.Do("shoot", nil); err != nil {
		t.Fatal(err)
	}
	if g.Message != "矢を装備していない。" || g.Turn != 0 {
		t.Errorf("message %q, turn %d", g.Message, g.Turn)
	}

	a := arrows(g, "kiya", 3)
	if g.Label(a) != "矢 木の矢[3]" {
		t.Errorf("label %q", g.Label(a))
	}
	// Equipping arrows takes no turn.
	command(t, g, a, commandEquip)
	if !a.Equipped || g.Turn != 0 {
		t.Fatalf("equipped %v, turn %d", a.Equipped, g.Turn)
	}
	m := place(g, kind("nezumi4"), Point{r.X + 3, y})
	m.HP = 999
	if err := g.Do("shoot", nil); err != nil {
		t.Fatal(err)
	}
	if a.Count != 2 || m.HP == 999 || g.Turn != 1 {
		t.Errorf("count %d, HP %d, turn %d", a.Count, m.HP, g.Turn)
	}
	if !strings.HasPrefix(g.Message, "木の矢を撃った。鉄鼠に") {
		t.Errorf("message %q", g.Message)
	}
	// An arrow that hits is used up.
	if len(g.Items) != 0 {
		t.Errorf("items %v", g.Items)
	}

	// Nothing to hit: it falls at the end of its flight.
	g.Monsters = nil
	for range 2 {
		if err := g.Do("shoot", nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.Inventory) != 0 || len(g.Items) != 2 || g.equipped(CategoryArrow) != nil {
		t.Errorf("inventory %v, items %v", g.Inventory, g.Items)
	}
	for _, it := range g.Items {
		// (The second falls next to the first: on its row or one
		// next to it.)
		if it.Count != 1 || abs(it.Pos.Y-y) > 1 || it.Pos.X <= r.X {
			t.Errorf("arrow at %v, count %d", it.Pos, it.Count)
		}
	}
	// Picking them up gathers them.
	arrows(g, "kiya", 5)
	g.Player = g.Items[0].Pos
	g.pickUp(true)
	g.Player = g.Items[0].Pos
	g.pickUp(true)
	if len(g.Inventory) != 1 || g.Inventory[0].Count != 7 || !strings.Contains(g.Message, "木の矢を1本拾った。") {
		t.Errorf("inventory %v, message %q", g.Inventory, g.Message)
	}
}

func TestThrow(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 9999, 9999
	g.Facing = "right"
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 100 })
	m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y})
	m.HP = m.MaxHP - 10

	// A grass has its effect on the monster.
	command(t, g, carry(g, "yakusou", 0), commandThrow)
	if m.HP != m.MaxHP || !strings.Contains(g.Message, "鉄鼠のHPが") || len(g.Items) != 0 {
		t.Errorf("HP %d/%d, message %q", m.HP, m.MaxHP, g.Message)
	}

	// A weapon hurts it as an arrow of its attack, and is used up.
	m.HP = 999
	sword := carry(g, "tetsuken", 0)
	sword.Upgrade = 3
	m.Pos, m.Dozing = Point{r.X + 2, r.Y}, true
	command(t, g, sword, commandEquip)
	attack := playerAttack(g.PlayerLevel, g.CurrentStrength())/2 + sword.Strength()
	mean := MeanDamage(attack, m.Defense, g.Dungeon.Rules.DefenseK)
	hp := m.HP
	command(t, g, sword, commandThrow)
	if n := float64(hp - m.HP); n < mean*0.875-1 || n > mean*1.125+1 || sword.Equipped || len(g.Inventory) != 0 {
		t.Errorf("damage %v (mean %.1f), equipped %v", n, mean, sword.Equipped)
	}
	if len(g.Items) != 0 {
		t.Errorf("items %v", g.Items)
	}

	// A shield as an arrow of its defense.
	shield := carry(g, "tetsutate", 0)
	attack = playerAttack(g.PlayerLevel, g.CurrentStrength())/2 + shield.Strength()
	mean = MeanDamage(attack, m.Defense, g.Dungeon.Rules.DefenseK)
	m.Pos, m.Dozing = Point{r.X + 2, r.Y}, true
	hp = m.HP
	command(t, g, shield, commandThrow)
	if n := float64(hp - m.HP); n < mean*0.875-1 || n > mean*1.125+1 {
		t.Errorf("shield damage %v (mean %.1f)", n, mean)
	}
	if len(g.Items) != 0 {
		t.Errorf("items %v", g.Items)
	}

	// Missing, it falls at its feet (as anything thrown that misses).
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 0 })
	m.Pos, m.Dozing = Point{r.X + 2, r.Y}, true
	hp = m.HP
	command(t, g, carry(g, "tetsuken", 0), commandThrow)
	if m.HP != hp || len(g.Items) != 1 || chebyshev(g.Items[0].Pos, m.Pos) > 1 {
		t.Errorf("HP %d/%d, items %v", m.HP, hp, g.Items)
	}
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 100 })
	g.Items = nil

	// Another item hurts it a little, and falls by it.
	g.Items = nil
	m.Pos, m.Dozing = Point{r.X + 2, r.Y}, true
	hp = m.HP
	command(t, g, carry(g, "onigiri", 0), commandThrow)
	if n := hp - m.HP; n < 1 || n > 2 || len(g.Items) != 1 {
		t.Errorf("damage %d, items %v", n, g.Items)
	}
}

func TestLand(t *testing.T) {
	g, r := roomGame(t, 4, 3)
	p := Point{r.X + 1, r.Y + 1}
	for range 2 {
		g.land(&Item{Def: g.Dungeon.Item("yakusou")}, p)
	}
	if len(g.Items) != 2 || g.Items[0].Pos != p || chebyshev(g.Items[1].Pos, p) != 1 {
		t.Errorf("items at %v, %v", g.Items[0].Pos, g.Items[1].Pos)
	}
}

// withRules returns a copy of d with its rules changed by f.
func withRules(d *Dungeon, f func(*Rules)) *Dungeon {
	c := *d
	f(&c.Rules)
	return &c
}

// TestThrowHitRate: what the player throws hits at 主の投擲命中, not at
// 主の命中; a dungeon without it throws at 主の命中.
func TestThrowHitRate(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Facing = "right"
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerHitRate, r.PlayerThrowRate = 100, 0 })
	m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y})
	m.HP, m.MaxHP = 9999, 9999
	for range 10 {
		g.throwItem(g.newItemOf(g.rng, g.Dungeon.Item("kiya"), Point{}))
	}
	if m.HP != 9999 {
		t.Errorf("an arrow hit at 主の投擲命中 0: HP %d", m.HP)
	}
	f := frozen(t).Rules
	if f.PlayerThrowRate != f.PlayerHitRate || f.MonsterThrowRate != f.MonsterHitRate {
		t.Errorf("throw rates %d/%d, want the hit rates %d/%d", f.PlayerThrowRate, f.MonsterThrowRate, f.PlayerHitRate, f.MonsterHitRate)
	}
	if c := cave().Rules; c.PlayerThrowRate != 84 || c.MonsterThrowRate != 84 {
		t.Errorf("the cave throws at %d/%d, want 84/84", c.PlayerThrowRate, c.MonsterThrowRate)
	}
}

// TestThrowAtAllyHits: what the player throws at an ally never misses,
// even at a throwing hit rate of 0.
func TestThrowAtAllyHits(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 0 })
	a := place(g, kind("nezumi1"), Point{r.X + 2, r.Y})
	a.Ally = true
	a.HP = 1
	g.Facing = "right"
	g.throwItem(carry(g, "yakusou", 0))
	if a.HP == 1 {
		t.Fatalf("missed the ally: %q", g.Message)
	}
}

// TestShopkeeperDodgesAndNoMagic: the shopkeepers of rank 2 and up dodge
// what is thrown at them (投げ避け:100); that of rank 4 takes nothing of
// staffs and scrolls (魔法無効) (Shougo 2026-11-30).
func TestShopkeeperDodgesAndNoMagic(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 9999, 9999
	g.Facing = "right"
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 100 })
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("shoten4"), Point{r.X + 2, r.Y + 1})
	m.Angry = true
	hp := m.HP
	at := func(p Point) {
		g.Player, m.Pos = Point{r.X, r.Y + 1}, p
		g.HP = 9999
	}
	for range 5 {
		at(Point{r.X + 2, r.Y + 1})
		command(t, g, carry(g, "kiya", 0), commandThrow)
		if !strings.Contains(g.Message, "身をかわした") {
			t.Errorf("thrown at: message %q", g.Message)
		}
	}
	if m.HP != hp {
		t.Errorf("thrown at: HP %d of %d", m.HP, hp)
	}

	at(Point{r.X + 2, r.Y + 1})
	staff := carry(g, "konranzue", 0)
	staff.Charges = 3
	command(t, g, staff, commandWave)
	if m.Confused > 0 || !strings.Contains(g.Message, "魔法が効かない") {
		t.Errorf("staff: confused %d, message %q", m.Confused, g.Message)
	}
	at(Point{r.X + 1, r.Y + 1})
	command(t, g, carry(g, "konranmaki", 0), commandRead)
	if m.Confused > 0 {
		t.Errorf("scroll: confused %d, message %q", m.Confused, g.Message)
	}

	// One of rank 1 dodges nothing.
	n := place(g, kind("shoten1"), Point{r.X + 5, r.Y + 2})
	if _, ok := n.ability(AbilityDodge); ok {
		t.Error("店主 dodges")
	}
}

// TestShooterBracelet: the bracelet of 射撃 makes the arrows shot do 30%
// more (Shougo 2026-11-30), and it is identified then.
func TestShooterBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	m := place(g, kind("nezumi1"), Point{0, 0})
	g.PlayerLevel = 30
	arrow := &Item{Def: g.Dungeon.Item("kiya"), Count: 1}
	shots := func() (lo, hi int) {
		lo = 1 << 30
		for range 40 {
			m.HP = 9999
			g.hitBy(arrow, m)
			n := 9999 - m.HP
			lo, hi = min(lo, n), max(hi, n)
		}
		return lo, hi
	}
	_, plainHi := shots()
	b := carry(g, "shageki", 0)
	b.Equipped, b.Known = true, false
	delete(g.identified, "shageki")
	lo, _ := shots()
	if lo <= plainHi {
		t.Errorf("with the bracelet at least %d, without at most %d", lo, plainHi)
	}
	if !g.identified["shageki"] || !b.used {
		t.Errorf("identified %v, used %v", g.identified["shageki"], b.used)
	}
}

// TestThrowStaff: a staff thrown at a monster does to it what its bolt
// does, with no charges left, and is gone; one whose bolt does nothing
// to a monster (トンネル) hurts it a little and falls; so does a cursed
// one.
func TestThrowStaff(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 9999, 9999
	g.Facing = "right"
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 100 })
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	m.HP, m.MaxHP = 999, 999

	s := carry(g, "suiminzue", 0)
	s.Charges, s.Known = 0, true
	command(t, g, s, commandThrow)
	if m.Asleep == 0 || slices.Contains(g.Inventory, s) || slices.Contains(g.Items, s) {
		t.Errorf("asleep %d, the staff carried %v, lying %v: %q", m.Asleep, slices.Contains(g.Inventory, s), slices.Contains(g.Items, s), g.Message)
	}
	if !g.identified["suiminzue"] {
		t.Error("the staff thrown is not known")
	}

	m.Asleep, m.Dozing = 0, false
	tu := carry(g, "tonneru", 0)
	command(t, g, tu, commandThrow)
	if m.HP == 999 || !slices.Contains(g.Items, tu) {
		t.Errorf("トンネル: HP %d, lying %v: %q", m.HP, slices.Contains(g.Items, tu), g.Message)
	}

	cursed := carry(g, "suiminzue", 0)
	cursed.Cursed = true
	command(t, g, cursed, commandThrow)
	if m.Asleep != 0 || !slices.Contains(g.Items, cursed) {
		t.Errorf("cursed: asleep %d, lying %v", m.Asleep, slices.Contains(g.Items, cursed))
	}

	// 入れ替え: the player and the monster change places.
	from, at := g.Player, m.Pos
	sw := carry(g, "bashogae", 0)
	command(t, g, sw, commandThrow)
	if g.Player != at || m.Pos != from {
		t.Errorf("入れ替え: player %v, monster %v (want %v, %v): %q", g.Player, m.Pos, at, from, g.Message)
	}
}

// TestStaffThrowDeath: the bots reckon an empty staff of sleep thrown at
// the enemy next to the player as a help by the chance it hits; a staff
// of トンネル as nothing.
func TestStaffThrowDeath(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.HP, g.MaxHP = 20, 20
	m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y + 1})
	g.Player = Point{r.X + 1, r.Y + 1}
	ms := []*Monster{m}
	miss := fightDeath(g, ms, g.HP, 1)
	sleep := staffThrowDeath(g, ms, m, g.Dungeon.Item("suiminzue"))
	if sleep >= miss {
		t.Errorf("sleep thrown %v, fighting %v", sleep, miss)
	}
	if got := staffThrowDeath(g, ms, m, g.Dungeon.Item("tonneru")); got != miss {
		t.Errorf("トンネル thrown %v, want %v", got, miss)
	}
}
