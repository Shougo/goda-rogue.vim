package rogue

import "testing"

// TestBotBareForRust: a monster of rust alone 3 tiles off, the shield
// comes off first, then the weapon, and neither goes on again while it
// is near; next to the player, the gear stays on.
func TestBotBareForRust(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Inventory = nil
	sword := carry(g, "katana", 0)
	g.equip(sword)
	shield := carry(g, "kitate", 0)
	g.equip(shield)
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("sabimushi1"), Point{r.X + 3, r.Y})
	b := NewBot(BotCareful, 0)
	if action, _ := b.bareForRust(g); action != "inventory" || b.plan[0].item != shield || b.plan[1].label != commandUnequip {
		t.Fatalf("first: %s %+v", action, b.plan)
	}
	g.unequip(shield)
	b.plan = nil
	if action, _ := b.bareForRust(g); action != "inventory" || b.plan[0].item != sword {
		t.Fatalf("then: %s %+v", action, b.plan)
	}
	b.plan = nil
	if action, _ := b.equip(g); action != "" {
		t.Errorf("put on again near it: %s %+v", action, b.plan)
	}
	// Another enemy in sight: the gear taken off goes on again at once.
	place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 2})
	g.unequip(sword)
	if action, _ := b.bareForRust(g); action != "inventory" || b.plan[0].item != shield || b.plan[1].label != commandEquip {
		t.Fatalf("another enemy: %s %+v", action, b.plan)
	}
	b.plan = nil
	g.equip(shield)
	if action, _ := b.bareForRust(g); action != "inventory" || b.plan[0].item != sword {
		t.Fatalf("another enemy, then: %s %+v", action, b.plan)
	}
	b.plan = nil
	g.equip(sword)
	m.Pos = Point{r.X + 1, r.Y}
	if action, _ := b.bareForRust(g); action != "" {
		t.Errorf("next to it: %s %+v", action, b.plan)
	}
}
