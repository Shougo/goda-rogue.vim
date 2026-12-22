package rogue

import (
	"slices"
	"testing"
)

// TestHideUnseen: the copies of the look-ahead hold the enemies in sight
// and those that struck the player, not the others.
func TestHideUnseen(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	seen := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	hit := place(g, kind("nezumi1"), Point{r.X - 1, r.Y})
	g.Level.set(hit.Pos, TileRock)
	// (Out of the room, four tiles off, on whichever side the map has
	// room for: the room lies where the floor's seed puts it.)
	at := Point{r.X - 4, r.Y - 4}
	if at.X < 1 || at.Y < 1 {
		at = Point{r.X + r.W + 3, r.Y + r.H + 3}
	}
	far := place(g, kind("nezumi1"), at)
	g.Level.set(far.Pos, TileRock)
	g.hitPlayer(hit)
	g.look()
	if !slices.Contains(g.visibleEnemies(), seen) || slices.Contains(g.visibleEnemies(), far) {
		t.Fatalf("in sight: seen %v, far %v", slices.Contains(g.visibleEnemies(), seen), slices.Contains(g.visibleEnemies(), far))
	}
	c := g.Clone()
	hideUnseen(g, c)
	var in []Point
	for _, m := range c.Monsters {
		in = append(in, m.Pos)
	}
	if !slices.Equal(in, []Point{seen.Pos, hit.Pos}) {
		t.Errorf("in the copy: %v; seen %v, hit %v", in, seen.Pos, hit.Pos)
	}
}

// TestHideUnknown: the copies hold no trap not found, and no item the
// player carries and is not sure of.
func TestHideUnknown(t *testing.T) {
	g, r := roomGame(t, 4, 3)
	found := &Trap{Pos: Point{r.X + 1, r.Y}, Def: g.Dungeon.Traps[0], Found: true}
	g.Traps = []*Trap{found, {Pos: Point{r.X + 2, r.Y}, Def: g.Dungeon.Traps[0]}}
	sure, unsure := carry(g, "yakusou", 0), carry(g, "genki", 0)
	g.identified[unsure.Def.ID] = false
	g.identified["mutekisou"] = false
	if _, n := workOutKinds(g, unsure); n < 2 {
		t.Fatalf("may be %d kinds, want 2", n)
	}
	c := g.Clone()
	hideUnseen(g, c)
	if len(c.Traps) != 1 || c.Traps[0].Pos != found.Pos {
		t.Errorf("traps in the copy: %v", c.Traps)
	}
	if !slices.ContainsFunc(c.Inventory, func(it *Item) bool { return it.Def == sure.Def }) ||
		slices.ContainsFunc(c.Inventory, func(it *Item) bool { return it.Def == unsure.Def }) {
		t.Errorf("carried in the copy: %v", c.Inventory)
	}
	if len(g.Traps) != 2 || len(g.Inventory) != 2 {
		t.Error("the game changed")
	}
}

// TestLookAhead: where the rules would fight on to the death, the bot
// takes what the copies live on by, turning to its target first and then
// going on with it; the game itself stays as it is while it looks.
func TestLookAhead(t *testing.T) {
	g, r := roomGame(t, 6, 5)
	g.Player = Point{r.X + 2, r.Y + 2}
	g.HP, g.MaxHP = 30, 60
	foe := place(g, kind("ryu2"), Point{r.X + 3, r.Y + 2})
	foe.HP = 25
	g.look()
	g.Facing = "left"
	b := NewBot(BotCareful, 1)
	if !b.feared(g) || b.lives(g) {
		t.Fatalf("feared %v; the rules live on", b.feared(g))
	}
	hp, foeHP, turn := g.HP, foe.HP, g.Turn
	mean := func(a *botAnswer) float64 {
		sum := 0.0
		for k := range uint64(8) {
			s, ok := b.foresee(g, a, k)
			if !ok {
				t.Fatalf("not done: %+v", a)
			}
			sum += s / 8
		}
		return sum
	}
	bare := mean(nil)
	it := carry(g, "suimin", 0)
	throw := &botAnswer{item: it, command: commandThrow, target: foe}
	if asleep := mean(throw); asleep <= bare {
		t.Errorf("thrown %.2f, the rules without %.2f", asleep, bare)
	}
	if g.HP != hp || foe.HP != foeHP || g.Turn != turn || len(g.Inventory) != 1 {
		t.Error("looking ahead changed the game")
	}
	b.ahead.pending, b.ahead.turn = throw, g.Turn
	g.Facing = "right"
	if action, _ := b.Next(g); action != "inventory" || b.rule != ruleAhead || b.ahead.pending != nil {
		t.Errorf("turned to its target: %q (%s), want the item thrown", action, b.rule)
	}
}

// TestLookRests: once it has looked ahead and does as the rules say, the
// bot does not look again for some turns, unless it is hurt or another
// enemy comes.
func TestLookRests(t *testing.T) {
	g, r := roomGame(t, 6, 5)
	g.HP, g.MaxHP = 30, 60
	place(g, kind("ryu2"), Point{r.X + 3, r.Y + 2})
	g.look()
	b := NewBot(BotCareful, 1)
	if !b.feared(g) {
		t.Fatal("not feared")
	}
	b.restLook(g)
	if b.feared(g) {
		t.Error("looks again at once")
	}
	g.HP -= g.MaxHP/8 + 1
	if !b.feared(g) {
		t.Error("hurt: does not look again")
	}
	g.HP += g.MaxHP/8 + 1
	g.Turn += lookCalm
	if !b.feared(g) {
		t.Error("after a while: does not look again")
	}
	g.Turn -= lookCalm
	place(g, kind("ryu2"), Point{r.X + 4, r.Y + 2})
	g.look()
	if !b.feared(g) {
		t.Error("another enemy: does not look again")
	}
}

// TestFloorTables: the tables are those of the floor the player is on,
// shared by the copies of the game, and the chances of the damage are
// those worked out.
func TestFloorTables(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	a := g.floorTables()
	if len(a.monsters) == 0 || g.floorTables() != a || g.Clone().floorTables() != a {
		t.Fatal("not kept")
	}
	for _, m := range a.monsters {
		first := slices.Clone(hitDamages(g, m.Monster))
		if !slices.Equal(first, hitDamages(g, m.Monster)) {
			t.Errorf("%s: the damage kept changed", m.Name)
		}
	}
	g.Depth++
	if g.floorTables() == a {
		t.Error("those of the floor before")
	}
}
