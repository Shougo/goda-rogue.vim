package rogue

import (
	"slices"
	"strings"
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

// TestBotStripTrap: a bot stuck with a cursed item it would take off (a
// bad bracelet; a weapon with a better one carried) steps on a trap of
// 装備外し it has found, and does not put the cursed one back on; stuck
// with a cursed item it would keep, it does not.
func TestBotStripTrap(t *testing.T) {
	setup := func() (*Game, *Trap) {
		g, r := roomGame(t, 7, 3)
		for i := range g.Seen {
			g.Seen[i] = true
		}
		g.Player = Point{r.X, r.Y + 1}
		tr := &Trap{Def: g.Dungeon.Trap("sougihazushi"), Pos: Point{r.X + 4, r.Y + 1}, Found: true}
		g.Traps = append(g.Traps, tr)
		return g, tr
	}
	run := func(g *Game) {
		b := NewBot(BotCareful, 1)
		for range 30 {
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
		}
	}

	// A bracelet of 爆発, cursed (it does not blow up in the test).
	g, _ := setup()
	br := carry(g, "bakuhatsu", 0)
	def := *br.Def
	def.Strength = 0
	br.Def = &def
	br.Equipped, br.Cursed, br.CurseTold = true, true, true
	run(g)
	if br.Equipped {
		t.Error("the bracelet of 爆発 is still on")
	}

	// A cursed wooden sword, and an iron one +3.
	g, _ = setup()
	weak := carry(g, "bokutou", 0)
	weak.Equipped, weak.Cursed, weak.CurseTold = true, true, true
	good := carry(g, "tetsuken", 3)
	run(g)
	if weak.Equipped || !good.Equipped {
		t.Errorf("wooden on %v, iron on %v", weak.Equipped, good.Equipped)
	}

	// A cursed iron sword +3, and nothing better: it keeps it.
	g, tr := setup()
	kept := carry(g, "tetsuken", 3)
	kept.Equipped, kept.Cursed, kept.CurseTold = true, true, true
	b := NewBot(BotCareful, 1)
	b.begin()
	if a, _ := b.stripTrap(g); a != "" {
		t.Errorf("to the trap at %v with nothing better: %s", tr.Pos, a)
	}
	b.deciding = false

	// The wooden sword again, a 若木 rooted afar in sight: to the trap.
	g, tr = setup()
	weak = carry(g, "bokutou", 0)
	weak.Equipped, weak.Cursed, weak.CurseTold = true, true, true
	carry(g, "tetsuken", 3)
	place(g, kind("ki1"), Point{tr.Pos.X + 2, tr.Pos.Y - 1})
	b = NewBot(BotCareful, 1)
	b.begin()
	if a, _ := b.stripTrap(g); a == "" {
		t.Error("not to the trap with a tree rooted afar")
	}
	b.deciding = false
}

// TestStripBigStomach: a bracelet of 胃拡張 stripped in the turn of the
// monsters, the fullness over the cap is gone in that turn.
func TestStripBigStomach(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	b := carry(g, "ikakuchou", 0)
	b.Equipped = true
	g.Fullness = g.fullnessCap()
	if g.Fullness <= g.MaxFullness {
		t.Fatalf("fullness %d, max %d", g.Fullness, g.MaxFullness)
	}
	m := place(g, kind("hagi2"), Point{r.X + 1, r.Y})
	a, _ := m.ability(AbilityStrip)
	a.Values[0] = 100
	for i := range 20 {
		if !b.Equipped {
			break
		}
		if i == 19 {
			t.Fatal("not stripped")
		}
		if err := g.Do("wait", nil); err != nil {
			t.Fatal(err)
		}
	}
	if g.Fullness > g.fullnessCap() {
		t.Errorf("fullness %d of %d", g.Fullness, g.fullnessCap())
	}
}

// TestTellBare: arriving on a floor says what of the weapon and the shield
// is not worn though one is carried, and nothing with none to wear.
func TestTellBare(t *testing.T) {
	for _, c := range []struct {
		name           string
		weapon, shield string // "": none carried; "bag"; "worn"; "shop"
		want           string
	}{
		{"nothing carried", "", "", ""},
		{"both worn", "worn", "worn", ""},
		{"both in the bag", "bag", "bag", "武器と盾を装備していない。"},
		{"the weapon in the bag", "bag", "worn", "武器を装備していない。"},
		{"the shield in the bag, no weapon at all", "", "bag", "盾を装備していない。"},
		{"goods of a shop", "shop", "worn", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			g, _ := roomGame(t, 5, 3)
			for id, how := range map[string]string{"bokutou": c.weapon, "kitate": c.shield} {
				if how != "" {
					it := carry(g, id, 0)
					it.Equipped, it.ForSale = how == "worn", how == "shop"
				}
			}
			g.Message = ""
			g.tellBare()
			if g.Message != c.want {
				t.Errorf("said %q, want %q", g.Message, c.want)
			}
		})
	}
	// On the way down, by the stairs or a pit.
	g, _ := roomGame(t, 5, 3)
	carry(g, "bokutou", 0)
	g.Message = ""
	g.descend()
	if !strings.Contains(g.Message, "に着いた。武器を装備していない。") {
		t.Errorf("arriving said %q", g.Message)
	}
}

// TestTellBareForbidden: what the challenge forbids to wear is not told.
func TestTellBareForbidden(t *testing.T) {
	for forbidden, want := range map[string]string{"武器": "盾を装備していない。", "盾": "武器を装備していない。", "武器,盾": "", "草": "武器と盾を装備していない。"} {
		g := challenged(t, "使用禁止:"+forbidden)
		carry(g, "bokutou", 0)
		carry(g, "kitate", 0)
		g.Message = ""
		g.tellBare()
		if g.Message != want {
			t.Errorf("使用禁止:%s: said %q, want %q", forbidden, g.Message, want)
		}
	}
}
