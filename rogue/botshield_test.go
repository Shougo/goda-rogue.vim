package rogue

import "testing"

// TestShieldByFood: the bots value a heavy shield by the food at hand:
// above a stronger one with much, under it with little.
func TestShieldByFood(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	g.Dungeon.Floors = max(g.Dungeon.Floors, 30)
	g.Depth = 5
	heavy, plain := carry(g, "juusou", 0), carry(g, "jousai", 0)
	for range 4 {
		carry(g, "ookiionigiri", 0)
	}
	g.Fullness = 100
	if h, p := gearWorth(g, heavy), gearWorth(g, plain); h <= p {
		t.Errorf("much food: %.1f, the plain one %.1f", h, p)
	}
	g.Inventory = []*Item{heavy, plain}
	g.Fullness = 10
	much := shieldHunger(g, heavy)
	if much <= shieldHunger(g, plain) {
		t.Errorf("little food: the heavy one costs %.1f", much)
	}
	// The hunger is that of the shield weighed, not of the one worn.
	light := carry(g, "juuhi", 0)
	light.Equipped = true
	if got := shieldHunger(g, heavy); got != much {
		t.Errorf("with a shield of 節食 on: %.1f, want %.1f", got, much)
	}
	g.Fullness = 0
	if w := shieldArmor(g, heavy); w != 0 {
		t.Errorf("starving: armor %.1f, want 0", w)
	}
}
