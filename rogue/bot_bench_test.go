package rogue

import (
	"fmt"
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
