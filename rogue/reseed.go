package rogue

import (
	"math"
	"math/rand/v2"
)

// Reseeding: the randomness of a run drawn anew from here on, from a
// seed (the floors to come are made as before: by the seed of the run and
// their depth). To play a moment of a run again with other dice: the
// moments the careful bot died at, played on by the bot and by Claude
// over a few seeds each (Shougo 2026-12-14, 案5: one die of the bot's own
// death would favor any other player).

// replayReseed is the line of the action that reseeds the run: its
// argument the seed.
const replayReseed = "reseed"

// Reseed draws the randomness of g from here on from seed.
func (g *Game) Reseed(seed string) {
	g.pcg = rand.NewPCG(seedHash(g.Dungeon, g.Seed+"\x00reseed\x00"+seed), math.MaxUint64)
	g.rng = rand.New(g.pcg)
}
