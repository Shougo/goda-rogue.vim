package rogue

import (
	"slices"
	"testing"
)

// TestStrip: the monsters of 装備外し take off what their rank says, cursed
// or not, the items staying in the inventory; with nothing to take off
// they fail, but the last rank attacks; the trap takes all off.
func TestStrip(t *testing.T) {
	type gear struct{ weapon, shield, bracelet bool }
	for _, c := range []struct {
		id     string
		worn   gear
		off    int  // how many come off
		did    bool // stripBy took the turn
		braced bool // the bracelet may come off
	}{
		{"hagi1", gear{true, true, true}, 1, true, false},
		{"hagi1", gear{false, false, true}, 0, true, false},
		{"hagi2", gear{false, false, true}, 1, true, true},
		{"hagi3", gear{true, true, true}, 2, true, true},
		{"hagi4", gear{true, true, true}, 3, true, true},
		{"hagi4", gear{}, 0, false, true},
	} {
		g, r := roomGame(t, 5, 3)
		var worn []*Item
		for _, w := range []struct {
			on bool
			id string
		}{{c.worn.weapon, "bokutou"}, {c.worn.shield, "kitate"}, {c.worn.bracelet, "chikara"}} {
			if w.on {
				it := carry(g, w.id, 0)
				it.Equipped, it.Cursed = true, true
				worn = append(worn, it)
			}
		}
		m := place(g, kind(c.id), Point{r.X + 1, r.Y})
		a, ok := m.ability(AbilityStrip)
		if !ok {
			t.Fatalf("%s: no 装備外し", c.id)
		}
		a.Values[0] = 100
		did := g.stripBy(m, a)
		off := 0
		for _, it := range worn {
			if !it.Equipped {
				off++
				if it.Def.Category == CategoryBracelet && !c.braced {
					t.Errorf("%s: the bracelet came off", c.id)
				}
			}
			if !slices.Contains(g.Inventory, it) {
				t.Errorf("%s: %s is no longer carried", c.id, it.Def.ID)
			}
		}
		if did != c.did || off != c.off {
			t.Errorf("%s worn %+v: did %v, %d off; want %v, %d (%q)", c.id, c.worn, did, off, c.did, c.off, g.Message)
		}
	}

	// The trap: all off.
	g, _ := roomGame(t, 5, 3)
	var worn []*Item
	for _, id := range []string{"bokutou", "kitate", "chikara", "kaifuku"} {
		it := carry(g, id, 0)
		it.Equipped, it.Cursed = true, true
		worn = append(worn, it)
	}
	g.stepOn(&Trap{Def: g.Dungeon.Trap("sougihazushi"), Pos: g.Player})
	for _, it := range worn {
		if it.Equipped {
			t.Errorf("the trap left %s on", it.Def.ID)
		}
	}
}

// TestBestGear: a bot with no weapon equipped puts on the one worth most,
// not one known to be cursed, unless it is all it has.
func TestBestGear(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	cursed := carry(g, "tetsuken", 3)
	cursed.Cursed, cursed.CurseTold = true, true
	plain := carry(g, "bokutou", 0)
	if !cursed.curseKnown() {
		t.Fatal("the curse is not known")
	}
	if it := bestGear(g, CategoryWeapon); it != plain {
		t.Errorf("put on %v, not the plain one", it)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == plain })
	if it := bestGear(g, CategoryWeapon); it != cursed {
		t.Errorf("put on %v, not the cursed one, all there is", it)
	}
}
