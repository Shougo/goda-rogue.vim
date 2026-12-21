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

// TestBotNoKnownCursedBracelet: a bracelet known cursed, taken off by a
// trap of 装備外し, is not put on again (2026-12-21: one of 呪い力 went on
// and to the trap again, 100 times a run of 果て 50F).
func TestBotNoKnownCursedBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Depth = g.Dungeon.Floors / 2
	b := NewBot(BotCareful, 1)
	carry(g, "oharai", 0)
	it := carry(g, "noroiryoku", 0)
	it.Cursed, it.CurseTold = true, true
	if a, _ := b.equip(g); a != "" && b.plan[0].item == it {
		t.Errorf("a cursed bracelet known put on: %s %+v", a, b.plan)
	}
}
