package rogue

import (
	"slices"
	"strings"
	"testing"
)

// incensePot gives the player the pot of incense id of 奈落 (the cave has
// none), holding two.
func incensePot(t *testing.T, g *Game, id string) *Item {
	t.Helper()
	d, err := LoadBuiltin("deep")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Item(id)
	if def == nil {
		t.Fatalf("no %s", id)
	}
	it := &Item{Def: def, Glyph: def.Glyph, Charges: 2, Known: true}
	g.Inventory = append(g.Inventory, it)
	return it
}

// TestIncenseGuard: what is put in burns, gone with its room; the
// incense halves the damage anyone takes, for incenseTurns turns; burnt
// again, it lasts no longer; it passes with the floor.
func TestIncenseGuard(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	pot := incensePot(t, g, "mamorikou")
	grass := carry(g, "yakusou", 0)
	g.putIn(pot, grass)
	if slices.Contains(g.Inventory, grass) || len(pot.Contents) != 0 || pot.Charges != 1 {
		t.Fatalf("inventory %d, contents %d, room %d", len(g.Inventory), len(pot.Contents), pot.Charges)
	}
	if !g.scented(EffectIncenseGuard) || g.IncenseTurns != incenseTurns {
		t.Fatalf("incense %q %d", g.Incense, g.IncenseTurns)
	}
	if !strings.Contains(g.Status(), "守りの香") {
		t.Errorf("status %q", g.Status())
	}
	if n := g.weakened(9); n != 5 {
		t.Errorf("player takes %d of 9", n)
	}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	if n := g.harm(m, 9); n != 5 {
		t.Errorf("monster takes %d of 9", n)
	}
	g.IncenseTurns = 10
	g.putIn(pot, carry(g, "yakusou", 0))
	if g.IncenseTurns != 10 {
		t.Errorf("burnt again: %d turns", g.IncenseTurns)
	}
	for range 10 {
		g.incensePasses()
	}
	if g.scented(EffectIncenseGuard) || g.weakened(9) != 9 {
		t.Error("not passed")
	}
	g.Incense, g.IncenseTurns = EffectIncenseAttack, 5
	if n := g.weakened(9); n != 18 {
		t.Errorf("攻め: %d of 9", n)
	}
	g.descend()
	if g.IncenseTurns != 0 {
		t.Error("kept on the next floor")
	}
}

// TestIncenseWards: 耐炎耐爆 keeps fire and blasts off, 身かわし what is
// thrown, 目配り thieves and the monsters of synthesis.
func TestIncenseWards(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 50, 50
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	g.Incense, g.IncenseTurns = EffectIncenseFire, 10
	g.burnPlayer(20, m)
	if g.HP != 50 || g.blastDamage(20) != 0 || g.fireHarm(m, 20) != 0 {
		t.Errorf("fire: HP %d", g.HP)
	}
	g.Incense = EffectIncenseDodge
	arrow := &Item{Def: g.Dungeon.Items[0], Count: 1}
	if !g.dodgeThrown(arrow) {
		t.Error("thrown hit")
	}
	g.Incense = EffectIncenseWatch
	if !g.unstealable() {
		t.Error("watch: stolen")
	}
	// Nor sucked in by a monster of synthesis.
	g2, s := synthGame(t, "gou4")
	s.Asleep = 0
	s.Pos = g2.Player.Add(Point{1, 0})
	for i := range s.Def.Abilities {
		if s.Def.Abilities[i].Name == AbilitySynthesis {
			def := *s.Def
			def.Abilities = slices.Clone(def.Abilities)
			def.Abilities[i].Values = []int{2, 100}
			s.Def = &def
		}
	}
	sword := carry(g2, "katana", 0)
	g2.Incense, g2.IncenseTurns = EffectIncenseWatch, 10
	if g2.suck(s) || !slices.Contains(g2.Inventory, sword) {
		t.Error("watch: sucked in")
	}
	g2.IncenseTurns = 0
	if !g2.suck(s) {
		t.Error("no incense: not sucked in")
	}
}
