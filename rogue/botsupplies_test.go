package rogue

import "testing"

// TestSuppliesNoBracelets: the bracelets carried are not supplies, so the
// worth of 垂れ流し does not change as another bracelet is put on or
// taken off (腕輪の迷宮 2026-12-21: the bot put on and took off a bracelet
// of 呪い力 200 times on a floor, short of supplies by that one).
func TestSuppliesNoBracelets(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Depth = g.Dungeon.Floors / 2
	b := NewBot(BotCareful, 1)
	for range fewSupplies - 2 {
		carry(g, "oharai", 0)
	}
	drops := carry(g, "taranagashi", 0)
	other := carry(g, "noroiryoku", 0)
	off := b.braceletWorth(g, drops)
	g.equip(other)
	if on := b.braceletWorth(g, drops); on != off {
		t.Errorf("垂れ流し worth %d with another bracelet off, %d with it on", off, on)
	}
	g.unequip(other)
	equips := 0
	for range 10 {
		b.plan = nil
		a, _ := b.equip(g)
		if a == "" {
			break
		}
		it, cmd := b.plan[0].item, b.plan[1].label
		if cmd == commandEquip {
			g.equip(it)
			equips++
		} else {
			g.unequip(it)
		}
	}
	if equips > 2 {
		t.Errorf("put on %d times", equips)
	}
}
