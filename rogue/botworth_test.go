package rogue

import "testing"

// TestTraitWorth: what a seal is worth goes by the monsters of the floors
// near: a ward by those it wards off, a seal of slaying by its targets, a
// counter by how hard they hit.
func TestTraitWorth(t *testing.T) {
	far, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	worth := func(depth int, glyph string, c Category) float64 {
		g, _ := roomGame(t, 4, 3)
		g.Dungeon, g.Depth, g.tables = far, depth, nil
		g.PlayerLevel, g.Strength, g.MaxHP = 20, 10, 130
		g.Inventory = nil
		carry(g, "doutanuki", 5).Equipped = true
		carry(g, "ootate", 2).Equipped = true
		s := far.SealOn(glyph, c)
		return traitWorth(g, s, s.Strength, c)
	}
	if w := worth(2, "眠", CategoryShield); w != 0 {
		t.Errorf("a ward of sleep on 2F: %.1f", w)
	}
	if early, deep := worth(10, "反", CategoryShield), worth(48, "反", CategoryShield); deep <= early {
		t.Errorf("a counter: %.1f on 10F, %.1f on 48F", early, deep)
	}
	if w := worth(30, "攻", CategoryWeapon); w != 4 {
		t.Errorf("4 more attack: %.1f", w)
	}
	for _, s := range far.Seals {
		c := s.For
		if c == "" {
			c = CategoryWeapon
		}
		if w := worth(30, s.Glyph, c); w < 0 || w > traitTop {
			t.Errorf("%s: %.1f", s.Glyph, w)
		}
	}
}

// TestTraitWorthSteady: putting on another weapon carried does not change
// what a seal is worth, so that the bot does not change back and forth.
func TestTraitWorthSteady(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	a, b := carry(g, "kaishin", 0), carry(g, "katana", 0)
	a.Equipped = true
	before := gearWorth(g, a)
	a.Equipped, b.Equipped = false, true
	if after := gearWorth(g, a); after != before {
		t.Errorf("worth %.2f worn, %.2f not", before, after)
	}
}

// TestFoodNeed: food past what the bot eats to the end of the dungeon is
// worth next to nothing, however little it holds.
func TestFoodNeed(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	b := NewBot(BotCareful, 1)
	big := &Item{Def: g.Dungeon.Item("ookiionigiri")}
	g.Inventory, g.Fullness = nil, 100
	g.Depth = 1
	if w := foodWorth(g, big, b.foodNeed(g)); w <= 5 {
		t.Errorf("on 1F: %.2f", w)
	}
	g.Depth = g.Dungeon.Floors
	if w := foodWorth(g, big, b.foodNeed(g)); w != foodSpare {
		t.Errorf("on the last floor: %.2f", w)
	}
}
