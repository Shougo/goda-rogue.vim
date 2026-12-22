package rogue

import "testing"

// useGame is a room with a bot that knows the kinds ids, carrying one of
// each, and gear worn.
func useGame(t *testing.T, ids ...string) (*Game, *Bot, []*Item) {
	t.Helper()
	g, _ := roomGame(t, 6, 4)
	g.Inventory, g.Fullness = nil, foodLow
	for _, id := range []string{"katana", "tetsutate"} {
		g.equip(carry(g, id, 0))
	}
	var its []*Item
	for _, id := range ids {
		g.identified[id] = true
		its = append(its, carry(g, id, 0))
	}
	return g, NewBot(BotCareful, 0), its
}

// TestUseKnown: the known items that help with no enemy at hand are used,
// and on what they help most.
func TestUseKnown(t *testing.T) {
	for _, id := range []string{"ikakuchoutane", "mekki", "inzoudai"} {
		g, b, its := useGame(t, id)
		if action, _ := b.useKnown(g); action != "inventory" || b.plan[0].item != its[0] {
			t.Errorf("%s: %s %+v", id, action, b.plan)
		}
	}
	// Not with an enemy awake.
	g, b, _ := useGame(t, "mekki")
	place(g, g.Dungeon.Monster("kaeru2"), Point{g.Player.X + 2, g.Player.Y})
	if action, _ := b.useKnown(g); action != "" {
		t.Errorf("an enemy awake: %s", action)
	}
	// A pot larger only with one to grow; an onigiri only with food short.
	g, b, its := useGame(t, "tsubozoudai", "onigirimaki")
	if action, _ := b.useKnown(g); action != "" {
		t.Errorf("nothing to use them on: %s %+v", action, b.plan)
	}
	g.identified["gousei"] = true
	pot := carry(g, "gousei", 0)
	if b.potToGrow(g) != pot {
		t.Errorf("pot to grow: %v", b.potToGrow(g))
	}
	if action, _ := b.useKnown(g); action != "inventory" || b.plan[0].item != its[0] {
		t.Errorf("壺増大: %s %+v", action, b.plan)
	}
}

// TestUseAtFoot: a scroll of upgrade on the floor is read there, nothing
// left for it; one of a kind not known is not.
func TestUseAtFoot(t *testing.T) {
	g, b, _ := useGame(t)
	it := &Item{Def: g.Dungeon.Item("ten"), Pos: g.Player}
	delete(g.identified, "ten")
	delete(g.identified, "chi")
	if cmd := b.useAtFoot(g, it); cmd != "" {
		t.Errorf("not known: %s", cmd)
	}
	g.identified["ten"] = true
	if cmd := b.useAtFoot(g, it); cmd != commandRead {
		t.Errorf("known: %q", cmd)
	}
}

// TestStaffWorth: a staff is worth its charges in a swap, not one wave.
func TestStaffWorth(t *testing.T) {
	g, b, its := useGame(t, "fuuin")
	st := its[0]
	st.Known = true
	st.Charges = 5
	full := b.worth(g, st, false)
	st.Charges = 1
	if one := b.worth(g, st, false); full < 3*one {
		t.Errorf("5 charges %.0f, 1 charge %.0f", full, one)
	}
}
