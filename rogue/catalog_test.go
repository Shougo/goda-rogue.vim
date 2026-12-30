package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestCatalog: the catalog shows the kinds identified with the fake name
// carried, a fake name carried with its price once seen in a shop, and
// the kinds not identified; it costs no turn and is not recorded.
func TestCatalog(t *testing.T) {
	g := shopGame(t, "yorozu")
	forget(g, CategoryGrass)
	herb := carry(g, "yakusou", 0)
	carry(g, "otogiri", 0)
	g.learn(herb)
	turn := g.Turn
	if err := g.Do("catalog", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt == nil || g.Prompt.Title != "識別帳" || g.Turn != turn || recorded("catalog") {
		t.Fatalf("prompt %+v, turn %d to %d", g.Prompt, turn, g.Turn)
	}
	lines := g.Prompt.Choices
	if !slices.Contains(lines, "  薬草 ← "+g.fakeNames["yakusou"]) || !slices.Contains(lines, "  "+g.fakeNames["otogiri"]+"?") {
		t.Errorf("lines %q", lines)
	}
	if !slices.ContainsFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, "  未識別: ") && strings.Contains(l, "上薬草 200G")
	}) {
		t.Errorf("no kinds not identified: %q", lines)
	}
	// In the shop: its price, and the kinds of that price.
	r := g.shopRoom()
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	if err := g.Do("catalog", nil); err != nil {
		t.Fatal(err)
	}
	want := "  " + g.fakeNames["otogiri"] + "? 200G: 上薬草"
	if !slices.Contains(g.Prompt.Choices, want) {
		t.Errorf("want %q in %q", want, g.Prompt.Choices)
	}
}

// TestShopTellsCurse: in a shop that buys, the price of an item carried
// tells whether it is cursed or blessed (87%, twice).
func TestShopTellsCurse(t *testing.T) {
	g := shopGame(t, "yorozu")
	cursed := carry(g, "chikara", 0)
	cursed.Known, cursed.Cursed, cursed.CurseTold = false, true, false
	blessed := carry(g, "yakusou", 0)
	blessed.Known, blessed.Blessed, blessed.CurseTold = false, true, false
	g.meet()
	if cursed.curseKnown() || blessed.blessKnown() {
		t.Fatal("told out of the shop")
	}
	r := g.shopRoom()
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	g.meet()
	if !cursed.curseKnown() || !blessed.blessKnown() {
		t.Errorf("in the shop: cursed %v, blessed %v", cursed.curseKnown(), blessed.blessKnown())
	}
}

// TestShopTellsUpgrade: in a shop that buys, the price tells the upgrade
// value of a weapon or a shield, carried or for sale, and the charges of
// a staff of a kind identified; not of a staff of a kind not.
func TestShopTellsUpgrade(t *testing.T) {
	g := shopGame(t, "yorozu")
	sword := carry(g, "katana", 2)
	staff := carry(g, "bashogae", 0)
	odd := carry(g, "nakama", 0)
	g.identified["bashogae"], g.identified["nakama"] = true, false
	for _, it := range []*Item{sword, staff, odd} {
		it.Known = false
	}
	var goods *Item
	for _, it := range g.Items {
		if it.ForSale {
			// (The shop of this seed may have no weapon nor shield.)
			goods = it
			it.Def, it.Known = g.Dungeon.Item("katana"), false
			break
		}
	}
	g.meet()
	if sword.Known || staff.Known {
		t.Fatal("told out of the shop")
	}
	r := g.shopRoom()
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	g.meet()
	if !sword.Known || !staff.Known || odd.Known {
		t.Errorf("in the shop: sword %v, staff %v, staff of a kind not known %v", sword.Known, staff.Known, odd.Known)
	}
	if goods == nil {
		t.Fatal("nothing for sale")
	}
	if !goods.Known {
		t.Errorf("%s for sale not known", goods.Def.ID)
	}
}
