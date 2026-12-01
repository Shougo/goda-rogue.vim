package rogue

import (
	"context"
	"time"

	"github.com/Shougo/goda.vim/sdk"
)

// The clock plays by itself what goes on with no player: the replay or the
// bot watched, and the bot playing the player's run. An action every
// interval, its screen sent to the Vim script (goda_rogue#_draw), which has
// no timer of its own for it (Shougo 2026-12-01: as little Vim script as can
// be; goda.vim v0.16.0 lets a plugin keep the Host after its handler).
//
// The clock is a goroutine that takes the lock for each action. Stopping it
// (stopClock) makes its generation old, under the lock: no action comes
// after a stop, even one already waiting for the lock; a pause before a
// step, say, leaves the screen to the step. A screen carries its serial
// number, so the Vim script draws none older than the one it has (a
// notification may come after the answer of a later request: Neovim runs
// them once it is back to its loop).

// clockFunction is the function of the Vim script that draws a screen of
// the clock.
const clockFunction = "goda_rogue#_draw"

// startClock starts the clock (anew) with Vim h, an action every interval.
// The lock is held.
func (p *Plugin) startClock(h sdk.Host, interval time.Duration) {
	p.stopClock()
	if h == nil || interval <= 0 {
		return
	}
	p.host, p.interval, p.ticking = h, interval, true
	gen := p.clockGen
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for range t.C {
			screen, ok := p.tick(gen)
			if !ok {
				return
			}
			// (The editor gone: the clock stops with the plugin, Close.)
			if err := h.Notify(context.Background(), clockFunction, screen); err != nil {
				return
			}
		}
	}()
}

// tick makes an action of the clock of the generation gen, and returns the
// screen after it; false when the clock was stopped. The clock stops at the
// end (of the replay, of the run of the bot).
func (p *Plugin) tick(gen int) (Screen, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.clockGen || p.game == nil {
		return Screen{}, false
	}
	var done bool
	var err error
	var screen Screen
	switch {
	case p.watching != nil:
		done, err = p.step(1)
		screen = p.watchScreen(p.size)
	case p.driver != nil:
		done, err = p.driveStep(1)
		if p.game == nil {
			return Screen{}, false
		}
		screen = p.driveScreen(p.size)
	default:
		p.stopClock()
		return Screen{}, false
	}
	if done || err != nil {
		p.stopClock()
	}
	return screen, true
}

// stopClock stops the clock, if it goes. The lock is held.
func (p *Plugin) stopClock() {
	p.clockGen++
	p.ticking = false
}

// Close implements sdk.Closer: the clock stops.
func (p *Plugin) Close(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopClock()
	return nil
}
