package rogue

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// errContinueOver says that the run to go on from is over by then.
var errContinueOver = errors.New("the run is over by then")

// Continue starts a run that goes on from another one, of the replay rp
// (Shougo 2026-11-30: playing on from where another player was): the
// game after its actions up to the turn turn (all of them for 0 or
// less), replayed in d, and the replay of those actions alone (no
// suspend), which the new replay file starts with. The run is marked
// as such (Game.Continued).
func Continue(rp *Replay, d *Dungeon, turn int) (*Game, *Replay, error) {
	var actions []ReplayAction
	for _, a := range rp.Actions {
		if a.Action != replaySuspend {
			actions = append(actions, a)
		}
	}
	from := *rp
	from.Actions = actions
	if turn > 0 {
		// The actions done by the turn: those after which it is no
		// later.
		g, err := from.NewReplayGame(d)
		if err != nil {
			return nil, nil, err
		}
		n := 0
		for _, a := range actions {
			if err := g.replayAction(a); err != nil {
				return nil, nil, err
			}
			if g.Turn > turn {
				break
			}
			n++
		}
		from.Actions = actions[:n]
	}
	g, err := from.Play(d, len(from.Actions))
	if err != nil {
		return nil, nil, err
	}
	if g.Over != "" {
		return nil, nil, fmt.Errorf("%w (%dF, turn %d)", errContinueOver, g.Depth, g.Turn)
	}
	from.Actions = slices.Clone(from.Actions)
	g.Continued = true
	g.Started = time.Now()
	g.beginAction()
	g.say(fmt.Sprintf("冒険の続きを始めた（%dF、%dターン）。", g.Depth, g.Turn))
	return g, &from, nil
}
