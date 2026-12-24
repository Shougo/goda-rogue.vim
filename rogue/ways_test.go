package rogue

import "testing"

// TestWaysByWhatTheyAvoid: in one decision, each way asked for keeps off
// what it is to avoid. The bot gave the ways round the first tiles avoided
// for any others: on a big monster house, those round the monsters asleep
// for those round the line of a cannon, and the other way round.
func TestWaysByWhatTheyAvoid(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	at := func(x, y int) Point { return Point{r.X + x, r.Y + y} }
	g.Player = at(0, 1)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 1)
	b.begin()
	goal := func(p Point) bool { return p == at(2, 1) }
	up := map[Point]bool{at(1, 1): true, at(1, 2): true}
	down := map[Point]bool{at(1, 0): true, at(1, 1): true}
	for _, tc := range []struct {
		name  string
		avoid map[Point]bool
		step  Point
	}{
		{"by the top", up, at(1, 0)},
		{"by the bottom", down, at(1, 2)},
		{"straight", nil, at(1, 1)},
		{"by the top again", up, at(1, 0)},
	} {
		if step, n, ok := b.routeAvoiding(g, goal, tc.avoid); !ok || n != 2 || step != tc.step {
			t.Errorf("%s: %v, %d steps (%v), want %v, 2", tc.name, step, n, ok, tc.step)
		}
	}
	if len(b.searched) != 3 {
		t.Errorf("%d searches for 3 sets of tiles avoided", len(b.searched))
	}
}
