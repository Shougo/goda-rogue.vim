package rogue

import (
	"context"
	"fmt"
	"time"

	sdk "github.com/Shougo/goda.vim/sdk"
)

// A floor played again (Shougo 2026-12-07: was it lost for sure?): the
// floor a run ended on, or the one of a replay being watched, played
// again from the arrival there by the other, a bot where the player
// played it, the player where a bot did. No handing over then; through
// the floor, the run is over (Game.Retry). Its replay goes on from the
// replay of the run, the actions to the arrival.

// retryActions returns how many of the actions of rp the run took to
// arrive on the floor depth, by playing it in d; with from > 0, those
// done by the turn from too, if it is later (Shougo 2026-12-07: a few
// turns before the run was lost).
func retryActions(rp *Replay, d *Dungeon, depth, from int) (int, error) {
	g, err := rp.NewReplayGame(d)
	if err != nil {
		return 0, err
	}
	n, arrived := 0, g.Depth == depth
	for i, a := range rp.Actions {
		if arrived && (from <= 0 || g.Turn > from) {
			break
		}
		if err := g.replayAction(a); err != nil {
			return 0, err
		}
		switch {
		case !arrived && g.Depth == depth:
			arrived, n = true, i+1
		case arrived && g.Depth == depth && g.Turn <= from && g.Over == "":
			n = i + 1
		}
	}
	if !arrived {
		return 0, fmt.Errorf("the run never arrived on %dF", depth)
	}
	return n, nil
}

// RetryFloor returns the run of rp at its arrival on the floor depth, or
// by the turn from if later (0: the arrival), replayed in d, to play the
// floor again, and the replay of its actions to there, as Continue.
func RetryFloor(rp *Replay, d *Dungeon, depth, from int) (*Game, *Replay, error) {
	n, err := retryActions(rp, d, depth, from)
	if err != nil {
		return nil, nil, err
	}
	to := *rp
	to.Actions = rp.Actions[:n]
	g, rest, err := Continue(&to, d, 0)
	if err != nil {
		return nil, nil, err
	}
	// (The run's: who plays the floor again marks it, Muse's play:
	// the player's showed [Bot], of the bot that lost it.)
	g.Retry, g.Botted = depth, false
	g.sayf("%dF をやりなおす（%dターン）。", depth, g.Turn)
	return g, rest, nil
}

// RetryOptions are the options of a floor played again.
type RetryOptions struct {
	// Bot is who plays it: "careful", "reckless" or "farming" (a bot, which plays
	// on by itself an action every Interval milliseconds) or "human".
	Bot      string `json:"bot"`
	Interval int    `json:"interval"`
	// Before is how many turns before the end of the run (or the turn of
	// the replay watched) it starts; 0, or before the arrival on the
	// floor: at the arrival.
	Before int `json:"before"`
	// Replay and Keep are as in StartOptions.
	Replay string `json:"replay"`
	Keep   int    `json:"keep"`
}

// handleRetryFloor serves the request retry_floor (Handlers).
func (p *Plugin) handleRetryFloor(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var opts RetryOptions
	var size Size
	if err := sdk.DecodeArgs(params, &opts, &size); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.game == nil {
		return nil, fmt.Errorf("retry_floor: no run")
	}
	// The run: of the replay watched, as far as it is (its floor), or
	// the run over, of its replay file.
	var rp *Replay
	depth := p.game.Depth
	switch {
	case p.watching != nil && p.watching.replay != nil:
		rp = p.watching.replay
	case p.game.Over != "" && p.rec != nil:
		p.rec.Close()
		var err error
		if rp, err = ReadReplay(p.rec.Path); err != nil {
			return nil, err
		}
		opts.Replay = orPath(opts.Replay, p.rec.Path)
	default:
		return nil, fmt.Errorf("retry_floor: no run over, nor a replay watched")
	}
	opts.Replay = orPath(opts.Replay, lastReplayPath())
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		return nil, fmt.Errorf("dungeon %q: %w", rp.Dungeon, err)
	}
	from := 0
	if opts.Before > 0 {
		from = max(p.game.Turn-opts.Before, 0)
	}
	g, fromRp, err := RetryFloor(rp, d, depth, from)
	if err != nil {
		return nil, fmt.Errorf("retry_floor: %w", err)
	}
	p.stop()
	// (The replay of the run lost is kept, as a new run's is.)
	if err := keepReplay(opts.Replay, opts.Keep); err != nil {
		return nil, fmt.Errorf("keep the last replay: %w", err)
	}
	rec, err := newRecorder(opts.Replay, g, fromRp)
	if err != nil {
		return nil, fmt.Errorf("replay: %w", err)
	}
	p.game, p.rec = g, rec
	if opts.Bot != "human" {
		if err := p.drive(opts.Bot); err != nil {
			return nil, err
		}
		p.startClock(h, time.Duration(opts.Interval)*time.Millisecond)
	}
	p.retryLocked = true
	return sdk.Generic(p.driveScreen(size))
}
