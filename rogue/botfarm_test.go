package rogue

import (
	"math"
	"slices"
	"testing"
)

// farmGame is a game for the bot that farms: a room on 10F of the cave,
// where monsters of synthesis are, a katana+3 worn.
func farmGame(t *testing.T) (*Game, *Item) {
	t.Helper()
	g, _ := roomGame(t, 6, 4)
	g.noMaterials, g.farming = true, true
	g.Depth = 10
	worn := carry(g, "katana", 3)
	worn.Known = true
	g.equip(worn)
	return g, worn
}

// TestFarmedKept: the bot that farms keeps the farmedMaterials best
// weapons and shields with seals while monsters of synthesis are ahead,
// and the gear with the most seals merged first; the careful bot does not.
func TestFarmedKept(t *testing.T) {
	g, _ := farmGame(t)
	shield := carry(g, "tetsutate", 3)
	shield.Known = true
	g.equip(shield)
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return !it.Equipped })
	var its []*Item
	for i := range farmedMaterials + 1 {
		it := carry(g, []string{"kaishin", "seichoutate"}[i%2], 1)
		it.Known = true
		its = append(its, it)
	}
	if g.Depth = 1; keptMaterial(g, its[0]) {
		t.Error("kept with no monster of synthesis ahead")
	}
	g.Depth = 25
	// The gear taken off, with two seals merged.
	its[0].Seals = []string{"会", "会"}
	kept := 0
	for i, it := range its {
		it.Upgrade = i
		if keptMaterial(g, it) {
			kept++
		}
	}
	if !keptMaterial(g, its[0]) || kept < farmedMaterials {
		t.Errorf("the old gear kept %v, %d in all", keptMaterial(g, its[0]), kept)
	}
	plain := carry(g, "bokutou", 0)
	plain.Known = true
	if keptMaterial(g, plain) {
		t.Error("a plain one is kept")
	}
	g.farming = false
	if keptMaterial(g, its[1]) {
		t.Error("the careful bot keeps a sealed one too")
	}
}

// TestRelicBase: the bot that farms keeps a relic that is a better base
// than the gear worn, to merge that gear into, though its slots are short
// of all the seals; the careful bot does not for the slots alone.
func TestRelicBase(t *testing.T) {
	g, worn := farmGame(t)
	g.Inventory = []*Item{worn}
	worn.Seals = []string{"会", "必", "竜"}
	relic := carry(g, "katana", 0)
	relic.Known, relic.Relic, relic.RelicBonus, relic.MoreSlots = true, RelicBlue, 3, 1
	relic.Seals = []string{"会", "必", "竜"}
	b := NewBot(BotFarming, 1)
	if higherBase(g, worn) != relic || !farmedKept(g, relic) || !math.IsInf(b.worth(g, relic, true), 1) {
		t.Errorf("a relic of +3: base %v, kept %v, worth %v", higherBase(g, worn) == relic, farmedKept(g, relic), b.worth(g, relic, true))
	}
	better := carry(g, "katana", 0)
	better.Known, better.Relic, better.RelicBonus, better.MoreSlots = true, RelicGold, 2, 4
	if higherBase(g, worn) != better || relicBase(g, relic) {
		t.Error("the relic of more slots does not come first")
	}
	better.Cursed = true
	if higherBase(g, worn) != relic {
		t.Error("a cursed relic is the base")
	}
	g.farming = false
	if higherBase(g, worn) != nil {
		t.Error("the careful bot takes a relic short of slots")
	}
	g.farming = true
	worn.Relic, worn.RelicBonus, worn.MoreSlots = RelicBlue, 3, 1
	if relicBase(g, relic) {
		t.Error("a relic no better than the one worn is the base")
	}
}

// TestFarmedWorth: the bot that farms stays with the weapon it grew, where
// the careful bot takes the stronger.
func TestFarmedWorth(t *testing.T) {
	g, worn := farmGame(t)
	worn.Seals = []string{"会", "必"}
	strong := carry(g, "shintetsu", 2)
	strong.Known = true
	if gearWorth(g, strong) >= gearWorth(g, worn) {
		t.Errorf("farming: %v for the strong one, %v for the grown", gearWorth(g, strong), gearWorth(g, worn))
	}
	// Kept as the base to merge the grown one into.
	if useless(g, strong) {
		t.Error("the stronger base is let go")
	}
	g.farming = false
	if gearWorth(g, strong) <= gearWorth(g, worn) {
		t.Errorf("careful: %v for the strong one, %v for the grown", gearWorth(g, strong), gearWorth(g, worn))
	}
}

// TestFetchGrown: the bot that farms, its inventory full, fetches the
// weapon it grew from the floor before it goes down, for what it carries
// of the least worth.
func TestFetchGrown(t *testing.T) {
	g, r := roomGame(t, 6, 4)
	g.Inventory = nil
	g.Player, g.Stairs = Point{r.X, r.Y}, Point{r.X, r.Y + 1}
	grown := &Item{Def: g.Dungeon.Item("katana"), Glyph: "剣", Known: true, Seals: []string{"会", "必"}, Pos: Point{r.X + 4, r.Y}}
	g.Items = append(g.Items, grown)
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "bokutou", 0).Known = true
	}
	g.look()
	b := NewBot(BotFarming, 1)
	for range 30 {
		action, args := b.Next(g)
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(g.Inventory, grown) {
			return
		}
		if g.Depth > 1 {
			break
		}
	}
	t.Errorf("not fetched, on %dF", g.Depth)
}

// TestAwaitSynth: the bot that farms waits by the stairs of a floor with
// monsters of synthesis, with a sealed weapon to feed them and food; not
// without the weapon, nor late on the floor.
func TestAwaitSynth(t *testing.T) {
	g, _ := farmGame(t)
	g.Stairs = g.Player.Add(Point{1, 0})
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.look()
	g.Fullness = g.Dungeon.Rules.Fullness
	b := NewBot(BotFarming, 1)
	if action, _ := b.awaitSynth(g); action != "" {
		t.Errorf("nothing to feed: %s", action)
	}
	it := carry(g, "kaishin", 0)
	it.Known = true
	if action, _ := b.awaitSynth(g); action != "wait" {
		t.Errorf("with a material: %q, want wait", action)
	}
	g.FloorTurns = farmTurns
	if action, _ := b.awaitSynth(g); action != "" {
		t.Errorf("late: %s", action)
	}
	g.FloorTurns, g.farming = 0, false
	if action, _ := b.awaitSynth(g); action != "" {
		t.Errorf("careful: %s", action)
	}
}
