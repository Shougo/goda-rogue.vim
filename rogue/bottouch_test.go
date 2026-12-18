package rogue

import "testing"

// TestBotGuardsTouch: a monster that harms by touch, two blows not
// enough, is shot afar; alone without arrows, let come; with another
// enemy near, stopped by an item 2 tiles off; two blows enough, fought.
func TestBotGuardsTouch(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 50, 50
	g.Player, g.Facing = Point{r.X, r.Y}, "right"
	arrows := carry(g, "tetsuya", 0)
	arrows.Count = 20
	g.equip(arrows)
	m := place(g, kind("sabimushi1"), Point{r.X + 4, r.Y})
	m.HP, m.MaxHP = 500, 500
	b := NewBot(BotCareful, 1)
	if a, _ := b.guardTouch(g); a != "shoot" {
		t.Errorf("afar: %q", a)
	}
	g.unequip(arrows)
	g.discard(arrows)
	if a, _ := b.guardTouch(g); a != "" {
		t.Errorf("alone, no arrows: %q", a)
	}
	staff := carry(g, "suimin", 0)
	staff.Charges = 3
	g.identified[staff.Def.ID] = true
	place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	m.Pos = Point{r.X + 2, r.Y}
	if a, _ := b.guardTouch(g); a != "inventory" || b.plan[0].item != staff {
		t.Errorf("another near: %q %+v", a, b.plan)
	}
	b = NewBot(BotCareful, 1)
	m.HP = 1
	if a, _ := b.guardTouch(g); a != "" {
		t.Errorf("weak: %q", a)
	}
}
