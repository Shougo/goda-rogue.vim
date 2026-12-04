package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestBotSteals: a bot with the scroll of 大部屋 and the staff of 入れ替え
// known, in a shop of shopkeepers of low rank, its HP enough, picks up
// goods, reads the scroll, swaps places with the shopkeeper on the stairs
// and goes down with the goods; from a shopkeeper of rank 3 (it moves
// twice), it does not steal.
func TestBotSteals(t *testing.T) {
	for _, rank := range []int{1, 3} {
		hp := 9999
		g := shopGame(t, "yorozu")
		for i := range g.Seen {
			g.Seen[i] = true
		}
		g.Gold = 0
		g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return it.Def.Category == CategoryMoney })
		g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return !m.Keeper })
		carry(g, "ooheya", 0)
		staff := carry(g, "bashogae", 0)
		staff.Charges = 5
		g.HP, g.MaxHP = hp, hp
		for _, k := range g.Shop.Keepers {
			def := *k.Def
			def.Rank = rank
			k.Def = &def
		}
		depth := g.Depth
		b := NewBot(BotCareful, 1)
		var stolen []*Item
		for range 300 {
			if g.Depth > depth || g.Over != "" {
				break
			}
			for _, it := range g.Inventory {
				if it.ForSale && !slices.Contains(stolen, it) {
					stolen = append(stolen, it)
				}
			}
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
		}
		switch {
		case rank == 1 && (g.Depth != depth+1 || len(stolen) == 0):
			t.Errorf("rank 1: depth %d of %d, %d stolen, over %q [%s]", g.Depth, depth, len(stolen), g.Over, b.rule)
		case rank == 1 && !slices.ContainsFunc(stolen, func(it *Item) bool { return slices.Contains(g.Inventory, it) }):
			// (Some may be used down there: a grass drunk.)
			t.Errorf("none of the %d stolen carried", len(stolen))
		case rank == 3 && (g.Over != "" || slices.ContainsFunc(g.Log, func(s string) bool { return strings.Contains(s, sayThief) })):
			t.Errorf("rank 3: stole, over %q", g.Over)
		}
	}
}
