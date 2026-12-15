package rogue

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDrive: a bot plays the player's run on, and any action of the
// player takes it back; the replay marks where, and replays the same; the
// record of the run shows [Bot] and is no best (Shougo 2026-11-30).
func TestDrive(t *testing.T) {
	p := New()
	// (The directory first: its cleanup runs after p.stop, which closes
	// the replay file, as Windows does not remove a file open.)
	dir := t.TempDir()
	t.Cleanup(p.stop)
	path := filepath.Join(dir, "last.replay")
	size := map[string]any{"width": 80, "height": 24}
	// (On drive2, from 2026-12-16, a rat and a thief next to the player
	// killed it in the first steps of the bot.)
	request(t, p, "start", map[string]any{"dungeon": "cave", "seed": "drive3", "replay": path}, size)
	for range 3 {
		request(t, p, "do", "wait", []any{}, size)
	}
	s := request(t, p, "drive", "careful", size)
	if last(s) != "Bot（慎重）が遊んでいる  0 手" || !p.game.Botted {
		t.Fatalf("last line %q, botted %v", last(s), p.game.Botted)
	}
	s = request(t, p, "drive_step", 20, size)
	if last(s) != "Bot（慎重）が遊んでいる  20 手" || s["done"] != false {
		t.Fatalf("last line %q, done %v", last(s), s["done"])
	}
	request(t, p, "do", "wait", []any{}, size)
	if p.driver != nil {
		t.Fatal("the player's action did not take the run back")
	}
	if _, err := p.Handlers()["drive_step"](context.Background(), nil, []any{1, size}); err == nil {
		t.Error("drive_step with no bot")
	}
	turn, depth := p.game.Turn, p.game.Depth
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "\tbot\tcareful\n") || !strings.Contains(string(b), "\thuman\n") {
		t.Fatalf("no marks in the replay:\n%s", b)
	}
	_, g, err := replayGame(path)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Botted || g.Turn != turn || g.Depth != depth {
		t.Errorf("replayed: botted %v, turn %d (%d), %dF (%dF)", g.Botted, g.Turn, turn, g.Depth, depth)
	}

	// To its end, by the bot: the record.
	request(t, p, "drive", "reckless", size)
	if s = request(t, p, "drive_step", -1, size); s["done"] != true || p.game.Over == "" || p.driver != nil {
		t.Fatalf("done %v, over %q", s["done"], p.game.Over)
	}
	rs, err := readRecords(filepath.Join(dir, recordsFile))
	if err != nil || len(rs) != 1 || !rs[0].Botted || rs[0].Continued || rs[0].own() {
		t.Fatalf("records %+v, %v", rs, err)
	}
	lines := recordLines(rs, nil)
	if lines[2] != "  （自分だけで遊んだ記録はまだない）" || !strings.Contains(lines[len(lines)-1], "[Bot] ") {
		t.Errorf("record lines %q", lines)
	}
}

// TestContinue: a run goes on from another's replay, at its end or at a
// turn; its replay starts with the other's actions and replays the same;
// it is marked [続き]; a run over by then cannot be gone on from.
func TestContinue(t *testing.T) {
	p := New()
	// (The directory first: its cleanup runs after p.stop, which closes
	// the replay file, as Windows does not remove a file open.)
	dir := t.TempDir()
	t.Cleanup(p.stop)
	other := filepath.Join(dir, "other.replay")
	size := map[string]any{"width": 80, "height": 24}
	// (Invincible, in the debug mode: 12 turns of waiting kill on some
	// floors, and the floors change with the data.)
	request(t, p, "start", map[string]any{"dungeon": "cave", "seed": "peace", "replay": other, "debug": true}, size)
	request(t, p, "do", "debug", []any{"invincible"}, size)
	for range 12 {
		request(t, p, "do", "wait", []any{}, size)
	}
	if err := p.suspend(); err != nil {
		t.Fatalf("%v (%s, turn %d, %q)", err, p.game.Over, p.game.Turn, p.game.Log)
	}

	path := filepath.Join(dir, "last.replay")
	s := request(t, p, "continue", map[string]any{"from": other, "turn": 5, "replay": path}, size)
	if p.game.Turn != 5 || !p.game.Continued || !strings.Contains(strings.Join(lines(s), "\n"), "冒険の続きを始めた（1F、5ターン）。") {
		t.Fatalf("turn %d, continued %v, lines %q", p.game.Turn, p.game.Continued, lines(s))
	}
	request(t, p, "do", "wait", []any{}, size)
	rp, err := ReadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	// (The debug action and 5 turns; and the turn after.)
	if rp.Continued != 6 || len(rp.Actions) != 7 {
		t.Errorf("continued %d, %d actions", rp.Continued, len(rp.Actions))
	}
	_, g, err := replayGame(path)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Continued || g.Turn != 6 {
		t.Errorf("replayed: continued %v, turn %d", g.Continued, g.Turn)
	}

	// From its end (the suspend left out).
	request(t, p, "continue", map[string]any{"from": other, "replay": path}, size)
	if p.game.Turn != 12 {
		t.Errorf("from the end: turn %d", p.game.Turn)
	}
	// Not from the replay it writes.
	if _, err := p.Handlers()["continue"](context.Background(), nil, []any{map[string]any{"from": path, "replay": path}, size}); err == nil {
		t.Error("went on from the replay of the last run")
	}

	// A run over (mortal again).
	request(t, p, "do", "debug", []any{"invincible"}, size)
	request(t, p, "drive", "reckless", size)
	request(t, p, "drive_step", -1, size)
	if p.game.Over == "" {
		t.Fatal("not over")
	}
	p.stop()
	over := filepath.Join(dir, "over.replay")
	b, _ := os.ReadFile(path)
	os.WriteFile(over, b, 0o644)
	_, err = p.Handlers()["continue"](context.Background(), nil, []any{map[string]any{"from": over, "replay": filepath.Join(dir, "x.replay")}, size})
	if err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("went on from a run over: %v", err)
	}
	rs, _ := readRecords(filepath.Join(dir, recordsFile))
	if len(rs) == 0 || !rs[len(rs)-1].Continued || !rs[len(rs)-1].Botted {
		t.Errorf("records %+v", rs)
	}
}

// lines are the lines of the screen s.
func lines(s map[string]any) []string {
	var out []string
	for _, l := range s["lines"].([]any) {
		out = append(out, l.(string))
	}
	return out
}
