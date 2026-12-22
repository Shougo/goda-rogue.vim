package rogue

import (
	"slices"
	"testing"
)

// keepGame is a game with a pot of keeping of 3 carried, and the bot.
func keepGame(t *testing.T) (*Game, *Bot, *Item) {
	t.Helper()
	g, _ := roomGame(t, 8, 5)
	g.probePots = true
	g.Inventory = nil
	pot := carry(g, "hozon", 0)
	pot.Charges = 3
	g.identified["hozon"] = true
	return g, NewBot(BotCareful, 0), pot
}

// inPot puts a known item of id in pot.
func inPot(g *Game, pot *Item, id string) *Item {
	it := carry(g, id, 0)
	g.identified[id] = true
	g.Inventory = slices.DeleteFunc(g.Inventory, func(o *Item) bool { return o == it })
	pot.Contents = append(pot.Contents, it)
	return it
}

// TestStoreCards: with the inventory full and an item wanted in sight,
// the bot puts a card in its pot of keeping, and leaves it there; a grass
// of 復活 stays out.
func TestStoreCards(t *testing.T) {
	g, b, pot := keepGame(t)
	g.identified["fukkatsu"], g.identified["yakusou"] = true, true
	revive := carry(g, "fukkatsu", 0)
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "yakusou", 0)
	}
	def := g.Dungeon.Item("otogiri")
	at := g.Player.Add(Point{3, 0})
	g.Items = append(g.Items, &Item{Def: def, Glyph: def.Glyph, Pos: at})
	if i, ok := g.index(at); ok {
		g.Seen[i] = true
	}
	if a, _ := b.store(g); a != "inventory" || len(b.plan) != 3 || b.plan[0].item != pot || b.plan[2].item.Def.ID != "yakusou" {
		t.Fatalf("store: %s %+v", a, b.plan)
	}
	if b.keptCard(g, revive) {
		t.Error("復活の草 kept in a pot")
	}
	g.Inventory = g.Inventory[:3]
	inPot(g, pot, "yakusou")
	b.plan = nil
	if a, _ := b.unkeep(g); a != "" {
		t.Errorf("a card taken out of the pot: %+v", b.plan)
	}
}

// TestUseKept: the bot uses a card in its pot of keeping there, in one
// turn, the pot kept; the look-ahead finds it in its copies.
func TestUseKept(t *testing.T) {
	g, b, pot := keepGame(t)
	grass := inPot(g, pot, "yakusou")
	inPot(g, pot, "konranmaki")
	g.MaxHP, g.HP = 60, 10
	h, ok := b.bestHeal(g)
	if !ok || h.item != grass {
		t.Fatalf("bestHeal: %v %+v", ok, h)
	}
	c := g.Clone()
	if a := translateAnswer(g, c, &botAnswer{item: grass}); a.item == nil || a.item == grass || a.item.Def != grass.Def {
		t.Errorf("in the copy: %+v", a.item)
	}
	turn := g.Turn
	a, args := b.useHeal(h)
	for range 6 {
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		if g.Prompt == nil {
			break
		}
		a, args = b.answer(g)
	}
	if g.HP <= 10 || g.Turn != turn+1 || len(pot.Contents) != 1 || !slices.Contains(g.Inventory, pot) {
		t.Errorf("HP %d, %d turns, %d left in the pot: %q", g.HP, g.Turn-turn, len(pot.Contents), g.Message)
	}
	g.Monsters = nil
	enemy := place(g, g.Dungeon.Monsters[0], g.Player.Add(Point{1, 0}))
	if !slices.ContainsFunc(b.answers(g, []*Monster{enemy}, []*Monster{enemy}), func(a botAnswer) bool { return a.item == pot.Contents[0] }) {
		t.Error("the scroll in the pot is no answer")
	}
}

// TestKeepWorth: the pot of keeping is worth its slots and what is in it.
func TestKeepWorth(t *testing.T) {
	g, b, pot := keepGame(t)
	empty := b.worth(g, pot, false)
	if empty != 3*keptSlot {
		t.Errorf("empty: %.0f", empty)
	}
	inPot(g, pot, "zenmetsu")
	if w := b.worth(g, pot, false); w <= empty {
		t.Errorf("with 全滅 in it: %.0f, empty %.0f", w, empty)
	}
}
