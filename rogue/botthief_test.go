package rogue

import "testing"

// TestBotGuardsThief: a thief of items seen afar is shot when the arrows
// kill it before it comes; stopped by an item it carries else; struck
// next to the player when a blow kills it; let be with 目配り on.
func TestBotGuardsThief(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 50, 50
	arrows := carry(g, "tetsuya", 0)
	arrows.Count = 20
	g.equip(arrows)
	thief := place(g, kind("touzoku2"), Point{r.X + 6, r.Y})
	thief.HP = 1
	b := NewBot(BotCareful, 1)
	g.Facing = "right"
	if a, _ := b.guardThief(g); a != "shoot" {
		t.Errorf("afar, weak: %q", a)
	}
	thief.HP = thief.MaxHP * 50
	thief.MaxHP = thief.HP
	staff := carry(g, "suimin", 0)
	staff.Charges = 3
	g.identified[staff.Def.ID] = true
	if a, _ := b.guardThief(g); a != "inventory" || b.plan == nil || b.plan[0].item != staff {
		t.Errorf("afar, strong: %q, not the staff", a)
	}
	b = NewBot(BotCareful, 1)
	thief.Pos, thief.HP = Point{r.X + 1, r.Y}, 1
	if a, _ := b.guardThief(g); a != "attack" {
		t.Errorf("next, weak: %q", a)
	}
	g.Incense, g.IncenseTurns = EffectIncenseWatch, 10
	if a, _ := b.guardThief(g); a != "" {
		t.Errorf("with 目配り: %q", a)
	}
}

// TestBotChasesDearLoot: the bot goes after a thief that fled with an
// item worth the top quarter of its inventory, not with a cheap one.
func TestBotChasesDearLoot(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	for range 4 {
		carry(g, "yakusou", 0)
	}
	thief := place(g, kind("touzoku2"), Point{r.X + 6, r.Y})
	thief.Fled = true
	b := NewBot(BotCareful, 1)
	cheap := &Item{Def: g.Dungeon.Item("yakusou"), Glyph: "草"}
	thief.stolen = []*Item{cheap}
	if b.dearLoot(g, thief) != (b.worth(g, cheap, false) >= b.worth(g, g.Inventory[0], false)) {
		t.Error("dear by the quarter")
	}
	dear := &Item{Def: g.Dungeon.Item("fukkatsu"), Glyph: "草", Known: true}
	g.identified[dear.Def.ID] = true
	thief.stolen = []*Item{dear}
	if !b.dearLoot(g, thief) {
		t.Error("復活の草: not dear")
	}
	if a, _ := b.chaseThief(g); a == "" {
		t.Error("not chased")
	}
}
