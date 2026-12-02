package rogue

import (
	"strings"
	"testing"
)

// deepDef returns the definition of the item id of 奈落 (the cave has
// none of these).
func deepDef(t *testing.T, id string) *ItemDef {
	t.Helper()
	d, err := LoadBuiltin("deep")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Item(id)
	if def == nil {
		t.Fatalf("no %s", id)
	}
	return def
}

// knownFakes returns the kinds with a fake name the player knows.
func knownFakes(g *Game) []*ItemDef {
	var defs []*ItemDef
	for _, def := range g.Dungeon.Items {
		if g.identified[def.ID] && g.fakeNames[def.ID] != "" {
			defs = append(defs, def)
		}
	}
	return defs
}

// TestUnknownPowerBracelet: each kind not identified among the items
// carried adds to the strength (Shougo 2026-12-02), not one in a pot nor
// goods for sale, nor a kind identified; it tells what the bracelet is.
func TestUnknownPowerBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	s := g.CurrentStrength()
	def := deepDef(t, "michi")
	b := &Item{Def: def, Glyph: def.Glyph, Known: true, Equipped: true}
	g.Inventory = append(g.Inventory, b)
	if g.CurrentStrength() != s {
		t.Errorf("strength %d with nothing unknown, want %d", g.CurrentStrength(), s)
	}
	for _, id := range []string{"yakusou", "otogiri", "shikibetsu", "kaifukutsubo"} {
		g.identified[id] = false
	}
	carry(g, "yakusou", 0)
	carry(g, "yakusou", 0)    // the same kind again
	carry(g, "shikibetsu", 0) // a scroll
	carry(g, "dokusou", 0)    // identified
	pot := carry(g, "hozon", 0)
	pot.Contents = append(pot.Contents, &Item{Def: g.Dungeon.Item("otogiri")})
	carry(g, "kaifukutsubo", 0).ForSale = true
	if g.CurrentStrength() != s+2 {
		t.Errorf("strength %d, want %d", g.CurrentStrength(), s+2)
	}
	if !strings.Contains(g.Status(), "ちから") {
		t.Fatalf("status %q", g.Status())
	}
	g.tick(false)
	if !g.identified["michi"] {
		t.Error("the bracelet adding to the strength is not identified")
	}
	if g.CurrentStrength() != s+2 {
		t.Errorf("strength %d once identified, want %d", g.CurrentStrength(), s+2)
	}
}

// TestForget: n kinds are forgotten, the first any, the others of its
// category; each is told; with none known, nothing.
func TestForget(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	all := knownFakes(g)
	for range 30 {
		for _, def := range all {
			g.identified[def.ID] = true
		}
		g.Message = ""
		if !g.forget(3, nil) {
			t.Fatal("nothing forgotten")
		}
		var gone []*ItemDef
		for _, def := range all {
			if !g.identified[def.ID] {
				gone = append(gone, def)
			}
		}
		if len(gone) != 3 {
			t.Fatalf("%d forgotten, want 3", len(gone))
		}
		for _, def := range gone {
			if def.Category != gone[0].Category {
				t.Errorf("forgot %s (%s) with %s (%s)", def.Name, def.Category, gone[0].Name, gone[0].Category)
			}
			if !strings.Contains(g.Message, def.Name+"が何だったか忘れてしまった。") {
				t.Errorf("%s not told: %q", def.Name, g.Message)
			}
		}
	}
	// More than its category has: as many as it has.
	for _, def := range all {
		g.identified[def.ID] = def.Category == CategoryPot && def.ID == "kaifukutsubo"
	}
	if !g.forget(4, nil) || g.identified["kaifukutsubo"] || len(knownFakes(g)) != 0 {
		t.Errorf("left %d known", len(knownFakes(g)))
	}
	if g.forget(1, nil) {
		t.Error("forgot with nothing known")
	}
}

// TestForgetTrap: the trap of 物忘れ makes the player forget a kind; a
// monster stepping on it (with a bracelet of the trapper) has its
// abilities sealed, as by 物忘れ草 thrown.
func TestForgetTrap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Trap("wasurewana")
	if def == nil || def.Effect != TrapForget {
		t.Fatalf("trap %+v", def)
	}
	known := len(knownFakes(g))
	g.stepOn(&Trap{Def: def, Pos: g.Player})
	if len(knownFakes(g)) != known-1 {
		t.Errorf("known %d, want %d: %q", len(knownFakes(g)), known-1, g.Message)
	}

	m := place(g, kind("noroi1"), Point{r.X + 2, r.Y})
	g.monsterSprings(m, &Trap{Def: def, Pos: m.Pos})
	if !m.Sealed {
		t.Error("the monster not sealed")
	}
}

// TestForgetSpell: next to the player, instead of a blow, a monster of
// 忘 makes it forget kinds by its ability; with none known, it attacks.
func TestForgetSpell(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("wasure4"), Point{r.X + 1, r.Y})
	a, ok := m.ability(AbilityForget)
	if !ok || a.Values[1] != 4 {
		t.Fatalf("ability %+v", a)
	}
	a.Values = []int{100, 4}
	known := len(knownFakes(g))
	if !g.forgetBy(m, a) {
		t.Fatal("no spell")
	}
	if left := len(knownFakes(g)); left != known-4 {
		t.Errorf("known %d, want %d", left, known-4)
	}
	if !strings.Contains(g.Message, m.Name+"は物忘れの呪文をとなえた！") {
		t.Errorf("messages %q", g.Message)
	}
	for _, def := range knownFakes(g) {
		g.identified[def.ID] = false
	}
	if g.forgetBy(m, a) {
		t.Error("a spell with nothing to forget")
	}
}
