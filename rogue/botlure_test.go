package rogue

import "testing"

// TestBotLure: wearing a bracelet of the trapper, the bot waits where an
// enemy coming has a trap found on its way, else steps where it has; not
// without the bracelet.
func TestBotLure(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X + 1, r.Y + 2}
	trap := &Trap{Def: g.Dungeon.Trap("karaburiwana"), Pos: Point{r.X + 3, r.Y + 2}, Found: true}
	g.Traps = []*Trap{trap}
	m := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 2})
	m.Dozing = false
	b := NewBot(BotCareful, 0)
	b.Lure = true
	if a, _ := b.lure(g); a != "" {
		t.Errorf("no bracelet: %s", a)
	}
	wear(g, "wanashi")
	if a, _ := b.lure(g); a != "wait" {
		t.Errorf("on its way: %s", a)
	}
	// It did not come: not again.
	if a, _ := b.lure(g); a != "" {
		t.Errorf("waited again: %s", a)
	}
	// Off its way: a step to where it is.
	b.lured = nil
	trap.Pos = Point{r.X + 3, r.Y + 1}
	if a, args := b.lure(g); a != "move" || len(args) != 1 {
		t.Errorf("off its way: %s %v", a, args)
	} else if n, ok := b.trapOnWay(g, m, g.Player.Add(Directions[args[0]])); !ok || n > lureReach {
		t.Errorf("stepped %s: no trap on the way", args[0])
	}
	if m.Pos != (Point{r.X + 6, r.Y + 2}) || g.Player != (Point{r.X + 1, r.Y + 2}) {
		t.Errorf("moved: %v %v", m.Pos, g.Player)
	}
}
