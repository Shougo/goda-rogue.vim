package rogue

import "testing"

// TestBotRecruits: a bot with a staff of 仲間 it knows waves it at the
// enemy worth most as an ally on its lines, with room for one more ally;
// not with none.
func TestBotRecruits(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 1, r.Y + 1}
	staff := carry(g, "nakama", 0)
	staff.Charges, staff.Known = recruitReserve+1, true
	weak := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 3})
	weak.Dozing = true
	strong := place(g, kind("oni1"), Point{r.X + 4, r.Y + 1})
	strong.Dozing = true
	if a, args := b.recruit(g); a != "turn" || args[0] != directionName(Point{1, 0}) {
		t.Fatalf("recruit: %s %v, want a turn to the stronger", a, args)
	}
	g.Facing = directionName(Point{1, 0})
	if a, _ := b.recruit(g); a != "inventory" || b.plan[0].item != staff || b.plan[1].label != commandWave {
		t.Fatalf("recruit: %s %+v", a, b.plan)
	}
	b.plan = nil

	// Its last charges kept for a danger.
	staff.Charges = recruitReserve
	if a, _ := b.recruit(g); a != "" {
		t.Errorf("recruited with the charges kept: %s", a)
	}
	staff.Charges = recruitReserve + 1

	// No room: nothing.
	for range g.Dungeon.Rules.MaxAllies {
		a := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 3})
		a.Ally = true
	}
	if a, _ := b.recruit(g); a != "" {
		t.Errorf("recruited past the limit: %s", a)
	}
}

// TestBotWaitsForAlly: on its way down, the bot waits allyWaitTurns at
// most for an ally near that would not come along.
func TestBotWaitsForAlly(t *testing.T) {
	g, _ := roomGame(t, 8, 4)
	b := NewBot(BotCareful, 1)
	a := place(g, kind("nezumi1"), g.Player)
	a.Ally = true
	found := false
	for y := g.Player.Y - guardReach; y <= g.Player.Y+guardReach && !found; y++ {
		for x := g.Player.X - guardReach; x <= g.Player.X+guardReach && !found; x++ {
			a.Pos = Point{x, y}
			found = a.Pos != g.Player && g.Level.At(a.Pos).Walkable() && !g.comesAlong(a)
		}
	}
	if !found {
		t.Skip("no tile near out of the room")
	}
	n := 0
	for b.allyLags(g) && n <= allyWaitTurns {
		n++
	}
	if n != allyWaitTurns {
		t.Errorf("waited %d turns, want %d", n, allyWaitTurns)
	}
	// Along: no wait (a new floor).
	g.Depth++
	a.Pos = g.Player.Add(Point{1, 0})
	if b.allyLags(g) {
		t.Error("waited for an ally next to the player")
	}
}
