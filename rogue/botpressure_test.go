package rogue

import "testing"

// TestPressureMeasures: the measures of the room of the inventory
// (Bot.NoMaterials, StoreMore, MoneyBack), each off in play.
func TestPressureMeasures(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	// MoneyBack: the money a pot is tried with goes to the purse.
	p := pot(g, "hozon", 2)
	m := g.money(30)
	gold := g.Gold
	g.putIn(p, m)
	if len(p.Contents) != 1 || g.Gold != gold {
		t.Fatalf("in play: contents %d, gold %d", len(p.Contents), g.Gold)
	}
	g.moneyBack = true
	g.putIn(p, g.money(40))
	if len(p.Contents) != 1 || g.Gold != gold+40 {
		t.Errorf("money back: contents %d, gold %d", len(p.Contents), g.Gold)
	}
	// NoMaterials: no material without a pot of synthesis.
	g.equip(carry(g, "katana", 0))
	mat := carry(g, "bokutou", 0)
	mat.Known, mat.Upgrade = true, 1
	if !keptMaterial(g, mat) {
		t.Fatal("a material in play")
	}
	g.noMaterials = true
	if keptMaterial(g, mat) {
		t.Error("a material without a pot of synthesis")
	}
	g.noMaterials = false
	// StoreMore: materials and wards in pots, never answers.
	b := NewBot(BotCareful, 1)
	heal := carry(g, "yakusou", 0)
	if b.storable(g, mat) || b.storable(g, heal) {
		t.Fatal("stored in play")
	}
	b.StoreMore = true
	if !b.storable(g, mat) || b.storable(g, heal) {
		t.Errorf("store more: material %v, healing %v", b.storable(g, mat), b.storable(g, heal))
	}
}
