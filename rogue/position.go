package rogue

import (
	"fmt"
	"strings"
)

// Positions: a moment a run was lost (analyze -positions), played on
// from there, the randomness drawn anew (Reseed), till the floor is left
// (Shougo 2026-12-14, 案5: whether Claude saves the moments the careful
// bot lost, against the bot itself on the same dice).

// positionPlayTurns is how many turns a position is played on at most.
const positionPlayTurns = 300

// LoadPosition returns the game of the replay text at its end, reseeded
// by seed ("" keeps the dice of the run).
func LoadPosition(text, seed string) (*Game, error) {
	rp, err := ParseReplay(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		return nil, fmt.Errorf("dungeon %q: %w", rp.Dungeon, err)
	}
	g, err := rp.Play(d, len(rp.Actions))
	if err != nil {
		return nil, err
	}
	if g.Over != "" {
		return nil, fmt.Errorf("the run is over: %s", g.Over)
	}
	g.takeEvents()
	if seed != "" {
		g.Reseed(seed)
	}
	return g, nil
}

// PositionResult is how a position played on ended: Left says the
// player left the floor alive (down, or the dungeon cleared); Over how
// the run ended, if it did; Turns the turns played.
type PositionResult struct {
	Left  bool
	Over  string
	Turns int
}

// PositionEnd says whether a position started on the floor depth on the
// turn from is over in g, and how.
func PositionEnd(g *Game, depth, from int) (PositionResult, bool) {
	r := PositionResult{Turns: g.Turn - from}
	switch {
	case g.Cleared || g.Depth != depth && g.Over == "":
		r.Left = true
		return r, true
	case g.Over != "":
		r.Over = g.Over
		return r, true
	case r.Turns >= positionPlayTurns:
		return r, true
	}
	return r, false
}

// PlayPosition plays the position of the replay text on by the bot b,
// reseeded by seed.
func PlayPosition(text, seed string, b *Bot) (PositionResult, error) {
	g, err := LoadPosition(text, seed)
	if err != nil {
		return PositionResult{}, err
	}
	depth, from := g.Depth, g.Turn
	for n := 0; n < 20*positionPlayTurns; n++ {
		if r, over := PositionEnd(g, depth, from); over {
			return r, nil
		}
		action, args := b.Next(g)
		if err := g.Do(action, args); err != nil {
			return PositionResult{}, fmt.Errorf("action %s %v: %w", action, args, err)
		}
	}
	r, _ := PositionEnd(g, depth, from)
	return r, nil
}
