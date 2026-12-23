package rogue

import (
	"slices"
	"testing"
)

// fullInShop is a game with the bot in a shop where only good (an ID) is for
// sale, its bag full of grasses it has little use for.
func fullInShop(t *testing.T, good string) (*Game, *Item) {
	t.Helper()
	g := shopGame(t, "yorozu")
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.HP, g.MaxHP, g.Gold, g.Fullness = 999, 999, 100000, 1000
	var free []Point
	for y := range g.Level.H {
		for x := range g.Level.W {
			p := Point{x, y}
			if g.inShop(p) && g.Level.At(p).Walkable() && g.MonsterAt(p) == nil && !keepersSpot(g, p) {
				free = append(free, p)
			}
		}
	}
	if len(free) < 2 {
		t.Fatal("no room in the shop")
	}
	it := carry(g, good, 0)
	g.Inventory = slices.DeleteFunc(g.Inventory, func(o *Item) bool { return o == it })
	it.ForSale, it.Pos = true, free[len(free)-1]
	g.Items, g.Player = []*Item{it}, free[0]
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "gedoku", 0)
	}
	return g, it
}

// TestBotSellsToBuy: with a full bag, the bot sells in the shop what it
// values least, and buys a card worth more; it left 復活の草 there with the
// gold to pay (2026-12-23). For one worth no more, it sells nothing.
func TestBotSellsToBuy(t *testing.T) {
	g, good := fullInShop(t, "fukkatsu")
	b := NewBot(BotCareful, 1)
	for range 60 {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		if g.Prompt == nil && slices.Contains(g.Inventory, good) && g.debt() == 0 {
			break
		}
	}
	if !slices.Contains(g.Inventory, good) || good.ForSale {
		t.Errorf("not bought: gold %d, rule %s", g.Gold, b.rule)
	}
	if len(b.sold) != 1 || !b.soldHere(g, b.sold[0]) || !b.sold[0].ForSale {
		t.Errorf("sold %v, want one", b.sold)
	}

	g, _ = fullInShop(t, "gedoku")
	b = NewBot(BotCareful, 1)
	if a, args := b.buy(g); a != "" {
		t.Errorf("one more of what it has plenty of: %s %v", a, args)
	}
}

// TestBotKeepsManyCards: a card known to answer many enemies is worth more
// than any other, however cheap: 転移草 was given up for dearer cards that
// answer one enemy (2026-12-23). Not one unknown, nor an empty staff.
func TestBotKeepsManyCards(t *testing.T) {
	g := shopGame(t, "yorozu")
	b := NewBot(BotCareful, 1)
	warp, fire := carry(g, "takatobi", 0), carry(g, "kaensou", 0)
	if w, o := b.worth(g, warp, false), b.worth(g, fire, false); w <= o {
		t.Errorf("転移草 worth %.0f, 火炎草 %.0f", w, o)
	}
	staff := carry(g, "kyuushuuzue", 0)
	staff.Known, staff.Charges = true, 3
	if !b.manyCard(g, staff) {
		t.Error("a staff of 吸収 is no card for many")
	}
	if staff.Charges = 0; b.manyCard(g, staff) {
		t.Error("an empty staff is a card for many")
	}
	forget(g, CategoryGrass)
	if b.manyCard(g, warp) {
		t.Error("an unknown grass is a card for many")
	}
}
