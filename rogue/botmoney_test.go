package rogue

import "testing"

// TestBotThrowsMoney: in a danger, the bot throws the pile of money it
// carries at the enemy next to it, its damage enough to kill it.
func TestBotThrowsMoney(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("kuma1"), Point{r.X + 2, r.Y + 1})
	g.MaxHP, g.HP = 60, 8
	money := &Item{Def: g.Dungeon.moneyDef(), Amount: 10 * g.Dungeon.Rules.GoldThrow * m.HP}
	money.Glyph = money.Def.Glyph
	g.Inventory = append(g.Inventory, money)
	g.Facing = "right"
	b := NewBot(BotCareful, 1)
	b.LookAhead = false
	a, _ := b.Next(g)
	if b.rule != "危険に答える" || a != "inventory" || len(b.plan) != 2 || b.plan[0].item != money || b.plan[1].label != commandThrow {
		t.Fatalf("%s [%s] %+v", a, b.rule, b.plan)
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
