package rogue

import "testing"

// TestBotSupports: a bot not pressed waves a helping staff it knows at an
// ally fighting on its line: 回復 when it is under half its HP, else 倍速;
// none when the bot fights itself.
func TestBotSupports(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 1, r.Y + 1}
	a := place(g, kind("oni1"), Point{r.X + 4, r.Y + 1})
	a.Ally = true
	e := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1})
	haste := carry(g, "kasokuzue", 0)
	heal := carry(g, "kaifukuzue", 0)
	haste.Known, heal.Known = true, true
	haste.Charges, heal.Charges = 3, 3
	if act, args := b.support(g); act != "turn" || args[0] != directionName(Point{1, 0}) {
		t.Fatalf("support: %s %v, want a turn to the ally", act, args)
	}
	g.Facing = directionName(Point{1, 0})
	if act, _ := b.support(g); act != "inventory" || b.plan[0].item != haste {
		t.Fatalf("support: %s %+v, want 倍速 waved", act, b.plan)
	}
	b.plan = nil
	a.HP = a.MaxHP / 3
	if act, _ := b.support(g); act != "inventory" || b.plan[0].item != heal {
		t.Fatalf("support of one hurt: %s %+v, want 回復 waved", act, b.plan)
	}
	b.plan = nil

	// レベル+1 before 倍速, while the ally has a level to go.
	happy := carry(g, "shiawasezue", 0)
	happy.Known, happy.Charges, a.HP = true, 1, a.MaxHP
	if act, _ := b.support(g); act != "inventory" || b.plan[0].item != happy {
		t.Fatalf("support: %s %+v, want レベル+1 waved", act, b.plan)
	}
	b.plan = nil

	// Pressed itself: no staff for the ally.
	e.Pos = Point{r.X + 1, r.Y + 2}
	place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1})
	if act, _ := b.support(g); act != "" {
		t.Errorf("support while pressed: %s", act)
	}
}
