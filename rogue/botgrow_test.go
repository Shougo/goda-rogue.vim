package rogue

import (
	"slices"
	"testing"
)

// TestSynthBaseGrows: the base of a feeding is the gear worn (the
// monster held), or a stronger one to switch to (with two materials
// after it when the gear worn stays on); spare materials alone only when
// the seals of the gear worn are full.
func TestSynthBaseGrows(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.Inventory = nil
	worn := carry(g, "tetsuken", 0)
	g.equip(worn)
	katana := carry(g, "katana", 0)
	if base := synthBase(g, true); base != katana {
		t.Errorf("held: %v, want the katana to switch to", base)
	}
	if base := synthBase(g, false); base != nil {
		t.Errorf("not held, no materials: %s", g.Name(base))
	}
	// (Picked up: their upgrade values not known.)
	carry(g, "bokutou", 0).Known = false
	carry(g, "bokutou", 0).Known = false
	if base := synthBase(g, false); base != katana {
		t.Errorf("not held, two materials: %v", base)
	}

	g.Inventory = nil
	worn = carry(g, "katana", 0)
	g.equip(worn)
	weak := carry(g, "bokutou", 0)
	weak.Known = false
	if base := synthBase(g, true); base != worn {
		t.Errorf("held: %v, want the katana worn", base)
	}
	strong := carry(g, "tetsuken", 1)
	strong.Known = true
	if base := synthBase(g, false); base != nil {
		t.Errorf("a slot free: %s", g.Name(base))
	}
	worn.Seals = []string{"会", "会", "会", "会"}
	if base := synthBase(g, false); base != strong {
		t.Errorf("seals full: %v, want the best spare (not %v)", base, weak)
	}
}

// TestSynthFeedBrings: after the base, the material bringing both an
// upgrade and a seal goes first, before a higher upgrade alone.
func TestSynthFeedBrings(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.Inventory = nil
	base := carry(g, "katana", 0)
	g.equip(base)
	up := carry(g, "bokutou", 4)
	up.Known = true
	both := carry(g, "kaishin", 1)
	both.Known = true
	if it := synthFeed(g, base, false); it != both {
		t.Errorf("fed %v, want %s", it, g.Name(both))
	}
}

// TestMixedFeed: a known staff whose seal the base takes is fed after the
// gear (異種合成); not one not known, nor a seal the base has.
func TestMixedFeed(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.Inventory = nil
	base := carry(g, "katana", 0)
	g.equip(base)
	sleep := carry(g, "suiminzue", 0)
	g.identified[sleep.Def.ID] = true
	bind := carry(g, "kanashibarizue", 0)
	g.identified[bind.Def.ID] = false
	b := NewBot(BotCareful, 0)
	if it := b.mixedFeed(g, base); it != sleep {
		t.Fatalf("fed %v, want %s", it, g.Name(sleep))
	}
	base.Seals = []string{sleep.Def.Seal}
	if it := b.mixedFeed(g, base); it != nil {
		t.Errorf("the seal on already: %s", g.Name(it))
	}
}

// TestQualityKept: without a pot (Bot.NoMaterials), materials are kept
// only while growing: then one with seals and those with an upgrade
// known, not a plain one.
func TestQualityKept(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.noMaterials = true
	g.Depth = g.Dungeon.Floors
	worn := carry(g, "katana", 3)
	worn.Known = true
	g.equip(worn)
	sealed := carry(g, "kaishin", 0)
	// (+1: from +2 a spare is grown, kept by keptGrown.)
	up := carry(g, "bokutou", 1)
	up.Known = true
	plain := carry(g, "bokutou", 0)
	plain.Known = true
	if !useless(g, sealed) || !useless(g, up) {
		t.Errorf("not growing: sealed kept %v, +1 kept %v", !useless(g, sealed), !useless(g, up))
	}
	g.synthSeen = g.Level
	if useless(g, sealed) || useless(g, up) || !useless(g, plain) {
		t.Errorf("growing: sealed kept %v, +1 kept %v, plain kept %v", !useless(g, sealed), !useless(g, up), !useless(g, plain))
	}
}

// TestWearFed: a base fed on this floor, back in the inventory, is put on
// again; forgotten on another floor.
func TestWearFed(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.Inventory = nil
	old := carry(g, "bokutou", 0)
	g.equip(old)
	base := carry(g, "katana", 0)
	b := NewBot(BotCareful, 0)
	b.fed(g, base)
	if action, _ := b.wearFed(g); action != "inventory" || b.plan[0].item != base || b.plan[1].label != commandEquip {
		t.Errorf("back: %s %+v", action, b.plan)
	}
	b.plan = nil
	b.fedBases[base] = nil
	b.noteGrowth(g)
	if action, _ := b.wearFed(g); action != "" {
		t.Errorf("another floor: %s %+v", action, b.plan)
	}
}

// TestSynthOrder: the shield first, but for a weapon carried with seals.
func TestSynthOrder(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.Inventory = nil
	worn := carry(g, "tetsuken", 2)
	worn.Known = true
	g.equip(worn)
	if o := synthOrder(g); o[0] != CategoryShield {
		t.Errorf("no seals: %v", o)
	}
	worn.Seals = []string{"会"}
	if o := synthOrder(g); o[0] != CategoryWeapon {
		t.Errorf("seals: %v", o)
	}
}

// TestMergeFirst: with a known pot of synthesis with room, the bot keeps
// the grown gear worn on rather than switch to a stronger base, and keeps
// a grown spare as a material without a pot.
func TestMergeFirst(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	g.Inventory = nil
	worn := carry(g, "tetsuken", 0)
	worn.Seals = []string{"会"}
	g.equip(worn)
	katana := carry(g, "katana", 0)
	if mergeFirst(g, worn, katana) {
		t.Error("no pot: kept from switching")
	}
	pot := carry(g, "gousei", 0)
	pot.Charges = 3
	g.identified["gousei"] = true
	if !mergeFirst(g, worn, katana) {
		t.Error("a pot with room: switched")
	}
	worn.Seals = nil
	if mergeFirst(g, worn, katana) {
		t.Error("worn not grown: kept from switching")
	}

	g.noMaterials = true
	g.Depth = g.Dungeon.Floors
	g.Inventory = nil
	g.equip(carry(g, "katana", 0))
	plain := carry(g, "bokutou", 0)
	up := carry(g, "bokutou", 2)
	up2 := carry(g, "bokutou", 3)
	if !useless(g, plain) || keptGrown(g, up) || !keptGrown(g, up2) || useless(g, up2) {
		t.Errorf("plain kept %v, +2 kept %v, +3 kept %v", !useless(g, plain), keptGrown(g, up), !useless(g, up2))
	}
}

// TestWearFedPicksUp: a base fed on this floor, dropped where the
// monster fell, is picked up; not on a floor of 手ぶら.
func TestWearFedPicksUp(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Monsters = nil
	g.Inventory = nil
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 0)
	katana := &Item{Def: g.Dungeon.Item("katana"), Known: true, Pos: Point{r.X + 4, r.Y + 2}}
	b.fed(g, katana)
	g.Items = append(g.Items, katana)
	g.Player = Point{r.X + 1, r.Y + 2}
	g.NoPickup = true
	if action, _ := b.wearFed(g); action != "" {
		t.Errorf("nothing picked up on the floor: %s", action)
	}
	g.NoPickup = false
	for range 6 {
		action, args := b.wearFed(g)
		if action == "" {
			break
		}
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Contains(g.Inventory, katana) {
		t.Errorf("not picked up: at %v", g.Player)
	}
}
