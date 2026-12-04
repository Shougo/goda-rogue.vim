package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestBotSteals: a bot with the scroll of 大部屋 and the staff of 入れ替え
// known, in a shop of shopkeepers of low rank, its HP enough, picks up
// goods, reads the scroll, swaps places with the shopkeeper on the stairs
// and goes down with the goods; with too little HP, it does not steal.
func TestBotSteals(t *testing.T) {
	for _, hp := range []int{9999, 1} {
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
		case hp > 1 && (g.Depth != depth+1 || len(stolen) == 0):
			t.Errorf("HP %d: depth %d of %d, %d stolen, over %q [%s]", hp, g.Depth, depth, len(stolen), g.Over, b.rule)
		case hp > 1 && !slices.ContainsFunc(stolen, func(it *Item) bool { return slices.Contains(g.Inventory, it) }):
			// (Some may be used down there: a grass drunk.)
			t.Errorf("none of the %d stolen carried", len(stolen))
		case hp == 1 && (g.Over != "" || slices.ContainsFunc(g.Log, func(s string) bool { return strings.Contains(s, sayThief) })):
			t.Errorf("HP 1: stole, over %q", g.Over)
		}
	}
}
