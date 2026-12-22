package rogue

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Shougo/goda.vim/sdk"
)

// clockHost is a Vim that keeps the screens the clock sends.
type clockHost struct {
	sdk.Host
	mu      sync.Mutex
	screens []Screen
}

func (h *clockHost) Notify(_ context.Context, fn string, args ...any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if fn == clockFunction {
		h.screens = append(h.screens, args[0].(Screen))
	}
	return nil
}

func (h *clockHost) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.screens)
}

// call calls the handler name of p with h.
func call(t *testing.T, p *Plugin, h sdk.Host, name string, params ...any) any {
	t.Helper()
	r, err := p.Handlers()[name](context.Background(), h, params)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return r
}

// TestClock: a bot watched plays by itself, its screens numbered; a pause
// stops it at once, and it plays again.
func TestClock(t *testing.T) {
	p := New()
	path := filepath.Join(t.TempDir(), "bot.replay")
	t.Cleanup(func() { p.Close(context.Background()); p.mu.Lock(); p.stop(); p.mu.Unlock() })
	h := &clockHost{}
	size := map[string]any{"width": 80, "height": 24}
	call(t, p, h, "bot", map[string]any{"dungeon": "cave", "seed": "clock", "replay": path}, size)
	call(t, p, h, "play", 5)
	deadline := time.Now().Add(5 * time.Second)
	for h.count() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if h.count() < 3 {
		t.Fatalf("%d screens", h.count())
	}
	if playing := call(t, p, h, "pause"); playing != false {
		t.Fatalf("pause: %v", playing)
	}
	p.mu.Lock()
	n, next := h.count(), p.watching.next
	p.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	p.mu.Lock()
	if p.watching.next != next {
		t.Errorf("played on after the pause: %d, %d", next, p.watching.next)
	}
	p.mu.Unlock()
	h.mu.Lock()
	for i := 1; i < len(h.screens); i++ {
		if h.screens[i].Serial <= h.screens[i-1].Serial {
			t.Errorf("serials %d, %d", h.screens[i-1].Serial, h.screens[i].Serial)
		}
	}
	h.mu.Unlock()
	if playing := call(t, p, h, "pause"); playing != true {
		t.Fatalf("play again: %v", playing)
	}
	for h.count() == n && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if h.count() == n {
		t.Error("not played again")
	}
}

// TestClockInterval: the interval changes while the clock goes; paused, it
// stays so, and goes at the new one after.
func TestClockInterval(t *testing.T) {
	p := New()
	path := filepath.Join(t.TempDir(), "bot.replay")
	t.Cleanup(func() { p.Close(context.Background()); p.mu.Lock(); p.stop(); p.mu.Unlock() })
	h := &clockHost{}
	size := map[string]any{"width": 80, "height": 24}
	call(t, p, h, "bot", map[string]any{"dungeon": "cave", "seed": "clock", "replay": path}, size)
	// plays says whether n more screens come.
	plays := func(n int) bool {
		n += h.count()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if h.count() >= n {
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}
	hour := int(time.Hour / time.Millisecond)
	call(t, p, h, "play", hour)
	call(t, p, h, "interval", 5)
	if !plays(2) {
		t.Fatal("not faster while it plays")
	}
	call(t, p, h, "pause")
	call(t, p, h, "interval", hour)
	call(t, p, h, "interval", 6)
	p.mu.Lock()
	if p.ticking {
		t.Error("the interval ended the pause")
	}
	p.mu.Unlock()
	call(t, p, h, "pause")
	if !plays(2) {
		t.Error("not at the new interval after the pause")
	}
	if _, err := p.Handlers()["interval"](context.Background(), h, []any{0}); err == nil {
		t.Error("an interval of 0 taken")
	}
}

// TestClockDrive: a bot handed the run plays it by itself; halt (the
// window gone) gives it back.
func TestClockDrive(t *testing.T) {
	p := New()
	dir := t.TempDir()
	t.Cleanup(func() { p.Close(context.Background()); p.mu.Lock(); p.stop(); p.mu.Unlock() })
	h := &clockHost{}
	size := map[string]any{"width": 80, "height": 24}
	call(t, p, h, "start", map[string]any{"dungeon": "cave", "seed": "drive", "replay": filepath.Join(dir, "last.replay")}, size)
	call(t, p, h, "bot_play", "careful", 5, size)
	deadline := time.Now().Add(5 * time.Second)
	for h.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	p.mu.Lock()
	driving := p.driver != nil
	p.mu.Unlock()
	if h.count() < 2 || !driving {
		t.Fatalf("%d screens, driving %v", h.count(), driving)
	}
	call(t, p, h, "halt")
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.driver != nil || p.ticking {
		t.Errorf("driver %v, ticking %v", p.driver, p.ticking)
	}
}
