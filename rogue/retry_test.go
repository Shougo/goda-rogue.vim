package rogue

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestRetryFloor: the run over, the floor it was lost on is played again
// from the arrival there, by a bot where the player played it (Shougo
// 2026-12-07); through it, the run is over. No handing over.
func TestRetryFloor(t *testing.T) {
	p := New()
	dir := t.TempDir()
	t.Cleanup(p.stop)
	path := filepath.Join(dir, "last.replay")
	size := map[string]any{"width": 80, "height": 24}
	request(t, p, "start", map[string]any{"dungeon": "cave", "seed": "retry", "replay": path, "debug": true}, size)
	request(t, p, "do", "debug", []any{"invincible"}, size)
	request(t, p, "do", "debug", []any{"floor", "3"}, size)
	request(t, p, "do", "wait", []any{}, size)
	p.game.Invincible = false
	p.game.end(false, "テストで倒れた")
	if p.game.Over == "" {
		t.Fatal("not over")
	}
	s := request(t, p, "do", "wait", []any{}, size)
	prompt, _ := s["prompt"].(map[string]any)
	choices, _ := prompt["choices"].([]any)
	i := slices.Index(choices, any("この階を Bot でやりなおす"))
	if i != 1 {
		t.Fatalf("choices %q", choices)
	}
	s = request(t, p, "do", "choose", []any{"1"}, size)
	if s["next"] != "floor" || s["bot"] != "careful" {
		t.Fatalf("next %v, bot %v", s["next"], s["bot"])
	}
	// (The player, to step through the floor here.)
	request(t, p, "retry_floor", map[string]any{"bot": "human", "replay": path, "keep": 5}, size)
	g := p.game
	if g.Depth != 3 || g.Retry != 3 || !g.Continued || g.Over != "" {
		t.Fatalf("depth %d, retry %d, continued %v, over %q", g.Depth, g.Retry, g.Continued, g.Over)
	}
	if err := p.drive("careful"); err == nil {
		t.Error("handed over")
	}
	// The key of handing over: a note, not an error (it waited for
	// Enter, the bot playing on behind it).
	if s := request(t, p, "bot_play", "careful", 300, size); s["notice"] != "やりなおしの階では交代できない。" || p.driver != nil {
		t.Errorf("notice %v, driver %v", s["notice"], p.driver != nil)
	}
	if g.Botted {
		t.Error("botted")
	}
	// (Down by the debug floor: through the floor as the stairs.)
	request(t, p, "do", "debug", []any{"floor", "4"}, size)
	if !g.Cleared || g.Over != "3F をやりなおして突破した" {
		t.Errorf("cleared %v, over %q", g.Cleared, g.Over)
	}
	// Its replay: the run's to the arrival, then the floor's, replayed.
	rp, err := ReadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Retry != 3 {
		t.Errorf("retry %d", rp.Retry)
	}
	h, err := rp.Play(cave(), len(rp.Actions))
	if err != nil {
		t.Fatal(err)
	}
	if h.Over != g.Over {
		t.Errorf("replayed: %q", h.Over)
	}
}

// TestRetryWatched: a floor of a replay watched is played again, as far
// as it is watched.
func TestRetryWatched(t *testing.T) {
	p := New()
	dir := t.TempDir()
	t.Cleanup(p.stop)
	src := filepath.Join(dir, "src.replay")
	size := map[string]any{"width": 80, "height": 24}
	request(t, p, "start", map[string]any{"dungeon": "cave", "seed": "retry", "replay": src, "debug": true}, size)
	request(t, p, "do", "debug", []any{"floor", "2"}, size)
	for range 3 {
		request(t, p, "do", "wait", []any{}, size)
	}
	p.stop()
	request(t, p, "watch", src, size)
	request(t, p, "step", -1, size)
	path := filepath.Join(dir, "last.replay")
	request(t, p, "retry_floor", map[string]any{"bot": "human", "replay": path}, size)
	if g := p.game; g.Depth != 2 || g.Retry != 2 || p.watching != nil || g.Turn != 0 {
		t.Errorf("depth %d, retry %d, watching %v, turn %d", g.Depth, g.Retry, p.watching != nil, g.Turn)
	}
}

// TestRetryBefore: a floor played again a few turns before the end of the
// run, not before the arrival there (Shougo 2026-12-07).
func TestRetryBefore(t *testing.T) {
	p := New()
	dir := t.TempDir()
	t.Cleanup(p.stop)
	path := filepath.Join(dir, "last.replay")
	size := map[string]any{"width": 80, "height": 24}
	start := func() {
		request(t, p, "start", map[string]any{"dungeon": "cave", "seed": "retry", "replay": path, "debug": true}, size)
		request(t, p, "do", "debug", []any{"invincible"}, size)
		request(t, p, "do", "debug", []any{"floor", "2"}, size)
		for range 8 {
			request(t, p, "do", "wait", []any{}, size)
		}
		p.game.Invincible = false
		p.game.end(false, "テストで倒れた")
	}
	start()
	end := p.game.Turn
	request(t, p, "retry_floor", map[string]any{"bot": "human", "before": 3, "replay": path}, size)
	if g := p.game; g.Turn != end-3 || g.Depth != 2 || g.Over != "" {
		t.Errorf("turn %d (end %d), depth %d, over %q", g.Turn, end, g.Depth, g.Over)
	}
	// Before the arrival: at the arrival.
	start()
	request(t, p, "retry_floor", map[string]any{"bot": "human", "before": 100, "replay": path}, size)
	if g := p.game; g.Turn != 0 || g.Depth != 2 {
		t.Errorf("turn %d, depth %d", g.Turn, g.Depth)
	}
}
