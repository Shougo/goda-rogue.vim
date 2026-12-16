package rogue

import (
	"slices"
	"testing"
)

// TestBotThrowsMoney: the bot throws the pile of money it carries where
// it would shoot an arrow, before the arrows; at an enemy next to it only
// when a hit kills it and a miss is no danger.
func TestBotThrowsMoney(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	m := place(g, kind("kuma1"), Point{r.X + 4, r.Y + 1})
	m.Dozing = false
	arrows := carry(g, "kiya", 0)
	arrows.Count = 20
	arrows.Equipped = true
	g.Facing = "right"
	b := NewBot(BotCareful, 1)
	b.LookAhead = false
	if a, _ := b.shoot(g); a != "shoot" {
		t.Fatalf("no arrow shot: %s", a)
	}
	def := g.Dungeon.moneyDef()
	pile := &Item{Def: def, Glyph: def.Glyph, Amount: 30}
	g.Inventory = append(g.Inventory, pile)
	if a, _ := b.shoot(g); a != "inventory" || b.plan[0].item != pile || b.plan[1].label != commandThrow {
		t.Fatalf("money not thrown before the arrows: %s %+v", a, b.plan)
	}
	// Next to it, strong enough to stand a miss: a pile that does not
	// kill it is not thrown.
	b.plan = nil
	g.MaxHP, g.HP = 200, 200
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == arrows })
	m.Pos = Point{r.X + 1, r.Y + 1}
	pile.Amount = g.Dungeon.Rules.GoldThrow * (m.HP - 1)
	if a, _ := b.shoot(g); a != "" {
		t.Fatalf("thrown, not killing it: %s %+v", a, b.plan)
	}
	pile.Amount = g.Dungeon.Rules.GoldThrow * m.HP
	if a, _ := b.shoot(g); a != "inventory" || b.plan[0].item != pile {
		t.Fatalf("not thrown, killing it: %s %+v (HP %d, death %v, risk %v)", a, b.plan, g.HP, fightDeath(g, b.threats(g), g.HP, 1), b.risk())
	}
	// A blow of the player kills it as well: not thrown.
	b.plan = nil
	hp := m.HP
	m.HP = int(meanBlow(g, m))
	if a, _ := b.shoot(g); a != "" {
		t.Fatalf("thrown, a blow killing it: %s %+v", a, b.plan)
	}
	// But one that harms next to the player: thrown.
	thief := place(g, kind("touzoku2"), Point{r.X, r.Y})
	thief.HP = int(meanBlow(g, thief))
	m.Pos = Point{r.X + 3, r.Y + 2}
	g.Facing = "up"
	if a, _ := b.shoot(g); a != "inventory" || b.plan[0].item != pile {
		t.Fatalf("not thrown at a thief: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.Monsters = slices.DeleteFunc(g.Monsters, func(o *Monster) bool { return o == thief })
	// Not at a thief of money only.
	thief = place(g, kind("touzoku1"), Point{r.X, r.Y})
	thief.HP = int(meanBlow(g, thief))
	if a, _ := b.shoot(g); a != "" {
		t.Fatalf("thrown at a thief of money: %s %+v", a, b.plan)
	}
	g.Monsters = slices.DeleteFunc(g.Monsters, func(o *Monster) bool { return o == thief })
	m.Pos = Point{r.X + 1, r.Y + 1}
	m.HP = hp
	g.Facing = "right"
	// A miss would be a danger: not thrown.
	g.HP = 4
	if a, _ := b.shoot(g); a != "" {
		t.Fatalf("thrown with a miss a danger: %s %+v", a, b.plan)
	}
}

// TestBotMoneyNoJunk: a pile of money carried, no arrows nor an item of
// no use, at a monster of synthesis that sucks the gear in: nothing to
// fill it with (it threw nil: a panic in far 50F, 2026-12-16).
func TestBotMoneyNoJunk(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	def := g.Dungeon.moneyDef()
	g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Amount: 10})
	m := place(g, kind("gou3"), Point{r.X + 3, r.Y + 3})
	m.Dozing = false
	g.Facing = "downright"
	if a, _ := b.shoot(g); a != "" {
		t.Fatalf("%s %+v", a, b.plan)
	}
}

// TestBotPicksPile: the bot carries one pile of money to throw, picked
// up; another goes in the purse.
func TestBotPicksPile(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	def := g.Dungeon.moneyDef()
	pile := &Item{Def: def, Glyph: def.Glyph, Pos: Point{r.X + 2, r.Y + 1}, Amount: 200}
	g.Items = append(g.Items, pile)
	b := NewBot(BotCareful, 1)
	if a, args := b.walk(g, func(p Point) bool { return p == pile.Pos }); a != "dash" {
		t.Fatalf("not dashed onto the pile: %s %v", a, args)
	}
	if err := g.Do("dash", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if a, _ := b.pickPile(g); a != "pickup" {
		t.Fatalf("not picked up: %s", a)
	}
	if err := g.Do("pickup", nil); err != nil {
		t.Fatal(err)
	}
	if g.Gold != 0 || len(g.Inventory) != 1 || g.Inventory[0] != pile {
		t.Fatalf("%dG, carried %v", g.Gold, g.Inventory)
	}
	other := &Item{Def: def, Glyph: def.Glyph, Pos: Point{r.X + 3, r.Y + 1}, Amount: 100}
	g.Items = append(g.Items, other)
	if a, _ := b.walk(g, func(p Point) bool { return p == other.Pos }); a != "move" {
		t.Fatalf("dashed onto a second pile: %s", a)
	}
}
