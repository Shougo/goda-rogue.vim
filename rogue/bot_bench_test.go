package rogue

import (
	"fmt"
	"slices"
	"testing"
)

// BenchmarkPlayBot: bots playing runs of the cave to their end (the
// measures of cmd/analyze, and the tests of the bots, are made of these).
func BenchmarkPlayBot(b *testing.B) {
	d := cave()
	n := 0
	for b.Loop() {
		for _, style := range []BotStyle{BotCareful, BotReckless} {
			if _, err := PlayBot(d, fmt.Sprint("bench", n), NewBot(style, uint64(n)), 50000); err != nil {
				b.Fatal(err)
			}
		}
		n++
	}
}

// TestLevelSteps: the steps of a tile follow its neighbors (a diagonal
// not round a corner of rock), worked out again when a tile changes.
func TestLevelSteps(t *testing.T) {
	g, r := roomGame(t, 4, 3)
	l := g.Level
	p := Point{r.X + 1, r.Y + 1}
	i, _ := g.index(p)
	diag := 1 << slices.Index(around, Point{1, 1})
	if l.steps()[i]&uint8(diag) == 0 {
		t.Fatal("no step down-right in the room")
	}
	l.set(Point{p.X + 1, p.Y}, TileRock)
	if l.steps()[i]&uint8(diag) != 0 {
		t.Error("a step round a corner of rock")
	}
}
