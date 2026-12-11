package rogue

import (
	"slices"
	"testing"
)

// TestBotSynthesis: a bot with a pot of synthesis it knows puts the
// weapon it has equipped in, then another worth merging, breaks the pot
// on a wall, and equips the weapon merged.
func TestBotSynthesis(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	b := NewBot(BotCareful, 1)
	g.HP, g.MaxHP = 50, 50
	katana := carry(g, "katana", 0)
	katana.Equipped, katana.Known = true, true
	carry(g, "kaishin", 0)
	p := pot(g, "gousei", 3)
	g.identified[p.Def.ID] = true
	var rules []string
	for range 40 {
		action, args := b.Next(g)
		if g.Prompt == nil {
			rules = append(rules, b.rule)
		}
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		if katana.Equipped && slices.Contains(katana.Seals, "会") && slices.Contains(g.Inventory, katana) {
			return
		}
	}
	t.Errorf("katana %+v, seals %v, carried %v; rules %q", katana.Equipped, katana.Seals, slices.Contains(g.Inventory, katana), rules)
}

// TestBotFeedsSynth: a bot that sees a monster of synthesis on its line,
// with materials of a category (two at least), throws the best of them
// first (the base), then the other, and reckons what it brought to the
// base (guess); not the weapon it wears.
func TestBotFeedsSynth(t *testing.T) {
	g, m := synthGame(t, "gou2")
	m.Asleep = 0
	g.HP, g.MaxHP = 100, 100
	worn := carry(g, "katana", 0)
	worn.Equipped, worn.Known = true, true
	weak := carry(g, "bokutou", 0)
	strong := carry(g, "tetsuken", 0)
	// (Picked up: their upgrade values not known.)
	weak.Known, strong.Known = false, false
	b := NewBot(BotCareful, 1)
	for range 20 {
		if len(m.belly) > 0 && m.swallowed >= 2 {
			break
		}
		action, args := b.Next(g)
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.belly) == 0 || m.belly[0] != strong {
		t.Fatalf("belly %v", m.belly)
	}
	if slices.Contains(g.Inventory, weak) || !worn.Equipped || !slices.Contains(g.Inventory, worn) {
		t.Errorf("weak carried %v, worn %v", slices.Contains(g.Inventory, weak), worn.Equipped)
	}
	if strong.guess < meanUpgrade {
		t.Errorf("guess %v", strong.guess)
	}
}

// TestKeptMaterials: weaker weapons are kept as materials, the
// materialsKept best; one known +0 with no seals is not.
func TestKeptMaterials(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	worn := carry(g, "katana", 3)
	worn.Equipped, worn.Known = true, true
	a := carry(g, "bokutou", 0)
	a.Known = false
	plain := carry(g, "bokutou", 0)
	if useless(g, a) || !useless(g, plain) {
		t.Errorf("unknown kept %v, +0 known kept %v", !useless(g, a), !useless(g, plain))
	}
	b2 := carry(g, "bokutou", 2)
	b2.Known = true
	b3 := carry(g, "bokutou", 1)
	b3.Known = true
	if !useless(g, a) || useless(g, b2) || useless(g, b3) {
		t.Errorf("the two best: a %v, +2 %v, +1 %v", !useless(g, a), !useless(g, b2), !useless(g, b3))
	}
}

// TestUpgradeGear: with GearAt, the weapon and the shield worn get the
// upgrade of the floor if theirs is lower (and are known then); one
// higher is left, as is the gear carried.
func TestUpgradeGear(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	b := NewBot(BotCareful, 1)
	b.GearAt = func(depth int) int { return 3 }
	katana := carry(g, "katana", 0)
	katana.Equipped, katana.Upgrade, katana.Known = true, -1, false
	spare := carry(g, "kaishin", 0)
	b.upgradeGear(g)
	if katana.Upgrade != 3 || !katana.Known || spare.Upgrade != 0 {
		t.Errorf("worn %+d (known %v), carried %+d", katana.Upgrade, katana.Known, spare.Upgrade)
	}
	katana.Upgrade = 5
	b.upgradeGear(g)
	if katana.Upgrade != 5 {
		t.Errorf("worn %+d, want +5", katana.Upgrade)
	}
}

// TestSynthWorn: the bots feed a monster of synthesis the weapon they
// wear too, as the player of issue #6 did: the strongest first (the base,
// worn here), then another; a sword known to be cursed is no material.
func TestSynthWorn(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	g.Inventory = nil
	worn := carry(g, "katana", 1)
	g.equip(worn)
	other := carry(g, "kaishin", 0)
	cursed := carry(g, "tetsuken", 2)
	cursed.Cursed, cursed.Known = true, true
	if !worn.Equipped {
		t.Fatal("not worn")
	}
	base := synthBase(g, true)
	if base != worn {
		t.Fatalf("base %v, want the sword worn", base)
	}
	if feed := synthFeed(g, base, true); feed != other {
		t.Errorf("fed %v, want %s", feed, g.Name(other))
	}
	// The monster not held: not the gear worn (a sword alone is no
	// merge).
	if base := synthBase(g, false); base != nil {
		t.Errorf("base %s, the monster not held", g.Name(base))
	}
}
