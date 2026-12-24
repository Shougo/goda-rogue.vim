package rogue

import (
	"fmt"
	"slices"
	"testing"
)

// yarikuri is 果ての洞窟 as its course やりくり plays it.
func yarikuri(t *testing.T) *Dungeon {
	t.Helper()
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	return d.WithCourse(d.Course("yarikuri"))
}

// eachSupply calls f on the floors 1 to 30 of runs of やりくり, as the
// player arrives.
func eachSupply(t *testing.T, seeds int, f func(g *Game)) {
	t.Helper()
	d := yarikuri(t)
	for seed := range seeds {
		g := NewGame(d, fmt.Sprint("y", seed))
		for {
			f(g)
			if g.Depth >= 30 {
				break
			}
			g.descend()
		}
	}
}

// TestYarikuriTraps: no pit nor sealing trap on the floors of やりくり, in
// its houses and pillars nor among those its monsters lay (Shougo
// 2026-12-24); the course 30F まで, with the same tables, keeps them.
func TestYarikuriTraps(t *testing.T) {
	gone := []string{"otoshiana", "fuuinwana"}
	d := yarikuri(t)
	if slices.ContainsFunc(d.TrapRows, func(r FloorRow) bool { return slices.Contains(gone, r.ID) }) {
		t.Error("in the table")
	}
	traps := 0
	eachSupply(t, 5, func(g *Game) {
		for _, tr := range g.Traps {
			traps++
			if slices.Contains(gone, tr.Def.ID) {
				t.Errorf("%s on %dF", tr.Def.ID, g.Depth)
			}
		}
	})
	if traps == 0 {
		t.Error("no traps at all")
	}
	to30 := d.WithCourse(d.Course("to30"))
	for _, id := range gone {
		if !slices.ContainsFunc(to30.TrapRows, func(r FloorRow) bool { return r.ID == id }) {
			t.Errorf("30F まで: no %s", id)
		}
	}
}

// TestYarikuriSupplies: on each floor of やりくり, nothing given that is of
// no use there, and the strongest weapon and shield given are worn, known
// and not cursed (Shougo 2026-12-24).
func TestYarikuriSupplies(t *testing.T) {
	useless := []string{
		"seichouken", "seichoutate", "gousei", "hozon", "futsuu", "innotsubo", "shuuritsubo",
		"inzoudai", "inkeshi",
	}
	// (These strengthen the player on the floor itself: given still.)
	useful := map[string]bool{"shukufukutsubo": false, "tsubozoudai": false}
	eachSupply(t, 20, func(g *Game) {
		// (Nor money, straight to the purse: these runs only go down.)
		if g.Gold != 0 {
			t.Errorf("%s: %dG on arriving on %dF", g.Seed, g.Gold, g.Depth)
		}
		for _, it := range g.Inventory {
			if _, ok := useful[it.Def.ID]; ok {
				useful[it.Def.ID] = true
			}
			if slices.Contains(useless, it.Def.ID) {
				t.Errorf("%s: %s given on %dF", g.Seed, it.Def.ID, g.Depth)
			}
			if it.Cursed || g.unknown(it) {
				t.Errorf("%s: %s cursed or not known on %dF", g.Seed, it.Def.ID, g.Depth)
			}
		}
		for _, c := range []Category{CategoryWeapon, CategoryShield} {
			worn := 0
			for _, it := range g.Inventory {
				if it.Def.Category != c {
					continue
				}
				if it.Equipped {
					worn++
				}
				if w := g.equipped(c); w == nil || g.gives(it) > g.gives(w) {
					t.Errorf("%s: %s %+d in the bag on %dF, %v worn", g.Seed, it.Def.ID, it.Upgrade, g.Depth, w)
				}
			}
			if worn != 1 {
				t.Errorf("%s: %d %s worn on %dF", g.Seed, worn, c, g.Depth)
			}
		}
	})
	for id, given := range useful {
		if !given {
			t.Errorf("%s never given", id)
		}
	}
}

// TestCourseLeavesOut: 支給なし and 罠なし leave out what is there, and not
// all of it; 強ければ装備 is for items known and not cursed, and leaves
// bracelets off and a cursed weapon on.
func TestCourseLeavesOut(t *testing.T) {
	d := cave()
	for _, bad := range []string{
		"支給なし\tkatana", // no 支給
		"支給\t毎階\t床\t1\n支給なし",
		"支給\t毎階\t床\t1\n支給なし\tnone",
		"罠なし",
		"罠なし\tnone",
		"罠なし\t" + allTraps(d),
		"支給\t毎階\t床\t1\t強ければ装備",
		"支給\t毎階\t床\t1\t識別 強ければ装備",
	} {
		if _, err := ParseCourse(d, "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
	before := len(d.TrapRows)
	c, err := ParseCourse(d, "x", "コース\tx\n支給なし\tkatana\n支給\t毎階\t床\t30\t識別 呪いなし 強ければ装備\n罠なし\totoshiana\n")
	if err != nil {
		t.Fatal(err)
	}
	dc := d.WithCourse(c)
	if len(d.TrapRows) != before || len(dc.TrapRows) >= before {
		t.Errorf("%d rows of traps, %d with the course, %d before", len(d.TrapRows), len(dc.TrapRows), before)
	}
	for i := range 20 {
		g := NewGame(dc, fmt.Sprint(i))
		if len(g.bracelets()) > 0 {
			t.Error("a bracelet worn")
		}
		if slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def.ID == "katana" }) {
			t.Error("a katana given")
		}
	}
	g, _ := roomGame(t, 6, 3)
	worn, better := carry(g, "bokutou", 0), carry(g, "katana", 0)
	worn.Equipped, worn.Cursed = true, true
	if g.takeOffWeaker(better); !worn.Equipped {
		t.Error("a cursed weapon taken off")
	}
	worn.Cursed = false
	if g.takeOffWeaker(better); worn.Equipped {
		t.Error("the weaker weapon still worn")
	}
}

// TestStrongestByWhatItGives: 強ければ装備 counts what the abilities add:
// a 守りの盾+1 (5, 防 +4) takes the place of an 鉄の盾 (7), and not the
// other way round (Claude's play of 25ya, 13F); so does a 攻めの剣 (5,
// 攻 +4) that of an 鉄の剣 (7).
func TestStrongestByWhatItGives(t *testing.T) {
	for _, tt := range []struct {
		plain, able string
		upgrade     int
		total       func(g *Game) int
	}{
		{"tetsutate", "mamori", 1, (*Game).Defense},
		{"tetsuken", "seme", 0, (*Game).Attack},
	} {
		g, _ := roomGame(t, 6, 3)
		plain, able := carry(g, tt.plain, 0), carry(g, tt.able, tt.upgrade)
		plain.Upgrade = 7 - plain.Def.Strength
		wear := func(it, other *Item) int {
			it.Equipped, other.Equipped = true, false
			return tt.total(g)
		}
		if a, b := wear(able, plain), wear(plain, able); a <= b {
			t.Fatalf("%s gives %d, %s %d", tt.able, a, tt.plain, b)
		}
		if g.takeOffWeaker(able); plain.Equipped {
			t.Errorf("%s kept on over %s", tt.plain, tt.able)
		}
		wear(able, plain)
		if g.takeOffWeaker(plain); !able.Equipped {
			t.Errorf("%s taken off for %s", tt.able, tt.plain)
		}
	}
}

// TestCourseNoMonsters: 敵なし leaves enemies out of the monster table and
// of those of houses, the dungeon's own as they were; not one that is not
// there, nor all of a floor. No mimic of any rank comes in やりくり.
func TestCourseNoMonsters(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	first := ""
	for _, r := range d.MonsterRows {
		if r.First == 1 {
			first += " " + r.ID
		}
	}
	for _, bad := range []string{"敵なし", "敵なし\tnone", "敵なし\t" + first[1:]} {
		if _, err := ParseCourse(d, "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
	has := func(d *Dungeon, id string) bool {
		is := func(r FloorRow) bool { return r.ID == id }
		for _, rows := range d.MonsterTables {
			if slices.ContainsFunc(rows, is) {
				return true
			}
		}
		return slices.ContainsFunc(d.MonsterRows, is)
	}
	c, err := ParseCourse(d, "x", "コース\tx\n敵なし\tryu1\n")
	if err != nil {
		t.Fatal(err)
	}
	if has(d.WithCourse(c), "ryu1") || !has(d, "ryu1") {
		t.Error("ryu1 left in the course, or out of the dungeon")
	}
	y := yarikuri(t)
	for _, m := range y.Monsters {
		if _, ok := mimicOf(m); ok && has(y, m.ID) {
			t.Errorf("%s in やりくり", m.ID)
		}
	}
	eachSupply(t, 5, func(g *Game) {
		if len(g.Decoys) > 0 || slices.ContainsFunc(g.Items, func(it *Item) bool { return it.Mimic != nil }) {
			t.Errorf("%s: a mimic on %dF", g.Seed, g.Depth)
		}
	})
}

// allTraps are the IDs of the traps in the table of d.
func allTraps(d *Dungeon) string {
	s := ""
	for _, r := range d.TrapRows {
		s += " " + r.ID
	}
	return s[1:]
}

// TestYarikuriGoods: the shops of やりくり sell what strengthens for good
// (店の品) far more often than those of 30F まで; an item no shop sells, a
// weight of 0 and no item are refused.
func TestYarikuriGoods(t *testing.T) {
	share := func(d *Dungeon) float64 {
		grown, all := 0, 0
		for seed := range 40 {
			g := NewGame(d, fmt.Sprint("goods", seed))
			for g.Depth < 30 {
				g.descend()
				for _, it := range g.Items {
					if !it.ForSale {
						continue
					}
					all++
					if slices.Contains([]string{"chikarakusa", "inochi", "shiawasesou"}, it.Def.ID) {
						grown++
					}
				}
			}
		}
		return float64(grown) / float64(max(all, 1))
	}
	d := yarikuri(t)
	here, there := share(d), share(d.WithCourse(d.Course("to30")))
	if here < 3*there || there == 0 {
		t.Errorf("%.3f of the goods, %.3f in 30F まで", here, there)
	}
	for _, bad := range []string{"店の品\t0\tinochi", "店の品\t3", "店の品\t3\tnone", "店の品\tinochi"} {
		if _, err := ParseCourse(cave(), "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}
