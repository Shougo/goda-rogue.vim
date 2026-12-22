package rogue

import "testing"

// TestBotLeavesCursedAlone: the bot uses no item it knows to be cursed
// that the curse stops, over and over.
func TestBotLeavesCursedAlone(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	place(g, kind("mahou1"), Point{r.X + 3, r.Y + 2})
	g.look()
	p := incensePot(t, g, "yamabikokou")
	carry(g, "yakusou", 0)
	g.identified[p.Def.ID] = true
	b := NewBot(BotCareful, 1)
	b.begin()
	if action, _ := b.burnEcho(g); action == "" {
		t.Fatal("not cursed: the pot not used")
	}
	if b.planSpoiled() {
		t.Error("not cursed: the plan refused")
	}
	p.Cursed = true
	if !spoiled(p) {
		t.Fatal("not known to be cursed")
	}
	if !b.planSpoiled() || !b.refused(g) {
		t.Error("cursed: the plan not refused")
	}
	b.begin()
	if action, _ := b.burnEcho(g); action != "" {
		t.Error("cursed: the pot used")
	}
}

// TestBotReopens: the bot whose only way on is a tile it keeps off
// (shutBehind) goes through it rather than wait there.
func TestBotReopens(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	for y := range g.Level.H {
		for x := range g.Level.W {
			p := Point{x, y}
			g.Level.set(p, TileRock)
		}
	}
	g.Level.Rooms = nil
	at := g.Player
	for n := range 6 {
		g.Level.set(Point{at.X + n, at.Y}, TileCorridor)
	}
	g.Seen = make([]bool, len(g.Seen))
	g.look()
	b := NewBot(BotCareful, 1)
	b.byRules(g) // (Arriving on the floor, it forgets what it shut.)
	b.shut = map[Point]int{{at.X + 1, at.Y}: g.Turn + shutTurns}
	action, args := b.byRules(g)
	if action != "move" || args[0] != "right" {
		t.Errorf("%q %v (%s), want a step right", action, args, b.rule)
	}
}
