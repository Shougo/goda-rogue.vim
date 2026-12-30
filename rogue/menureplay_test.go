package rogue

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMenuReplays: a run suspended by a player and handed to another, with
// a data directory of their own, goes on from the menu where it was, or
// from a turn typed.
func TestMenuReplays(t *testing.T) {
	size := map[string]any{"width": 80, "height": 24}
	theirs, dir := t.TempDir(), t.TempDir()
	replays := filepath.Join(dir, "replays")
	last := filepath.Join(dir, "last.replay")

	// The other player: some turns, suspended, saved.
	other := New()
	t.Cleanup(other.stop)
	src := filepath.Join(theirs, "last.replay")
	request(t, other, "start", map[string]any{"dungeon": "cave", "seed": "peace", "replay": src, "debug": true}, size)
	request(t, other, "do", "debug", []any{"invincible"}, size)
	for range 12 {
		request(t, other, "do", "wait", []any{}, size)
	}
	want := other.game.DumpState()
	if err := other.suspend(); err != nil {
		t.Fatal(err)
	}
	share, err := saveReplay(src, replays, "share", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	open := func() (*menu, MenuReply) {
		t.Helper()
		m, r, err := newMenu(MenuOptions{Mode: "start", DataDir: dir, Replay: last}, LastRun{State: "none"})
		if err != nil {
			t.Fatal(err)
		}
		return m, menuStep(t, m, len(r.Prompt.Choices)-1)
	}
	m, r := open()
	if c := r.Prompt.Choices; r.Prompt.Title != "リプレイの続きを遊ぶ" || r.Prompt.Cancel != menuBack || len(c) != 3 ||
		!strings.HasPrefix(c[0], "share（はじまりの洞窟  20") || !slices.Equal(c[1:], []string{"ファイルのパスを入力する", "戻る"}) {
		t.Fatalf("replays %+v", r.Prompt)
	}
	r = menuStep(t, m, 1)
	if !r.Prompt.Input || r.Prompt.File || r.Prompt.Title != "はじまりの洞窟 1F：続きのターン数（1〜12、空なら最後から）" {
		t.Fatalf("turn %+v", r.Prompt)
	}
	// Not a turn of it: asked again, with what was typed.
	for _, a := range []string{"0", "13", "-1", "x"} {
		if r = menuStep(t, m, a); r.Prompt == nil || !r.Prompt.Input || r.Prompt.Default != a {
			t.Fatalf("turn %q: %+v", a, r)
		}
	}
	if r = menuStep(t, m, nil); r.Prompt == nil || r.Prompt.Title != "リプレイの続きを遊ぶ" {
		t.Fatalf("cancelled %+v", r)
	}

	p := New()
	t.Cleanup(p.stop)
	play := func(r MenuReply) {
		t.Helper()
		if r.Call != menuContinue {
			t.Fatalf("not played on: %+v", r)
		}
		r.Options["replay"] = last
		request(t, p, "continue", r.Options, size)
	}
	menuStep(t, m, 1)
	play(menuStep(t, m, " 5 "))
	if p.game.Turn != 5 || !p.game.Continued {
		t.Errorf("turn %d, continued %v", p.game.Turn, p.game.Continued)
	}
	// The path typed, and from the end: the same scene.
	m, _ = open()
	if r = menuStep(t, m, 2); !r.Prompt.Input || !r.Prompt.File {
		t.Fatalf("path %+v", r.Prompt)
	}
	menuStep(t, m, share)
	play(menuStep(t, m, ""))
	if got := p.game.DumpState(); p.game.Turn != 12 || got != want {
		t.Errorf("turn %d, the scene:\n%s\nwant:\n%s", p.game.Turn, got, want)
	}

	// A run over: until the turn before its end.
	request(t, p, "do", "debug", []any{"invincible"}, size)
	request(t, p, "drive", "reckless", size)
	request(t, p, "drive_step", -1, size)
	end := p.game.Turn
	if p.game.Over == "" {
		t.Fatal("not over")
	}
	p.stop()
	over, err := saveReplay(last, replays, "over", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m, _ = open()
	menuStep(t, m, 3)
	menuStep(t, m, over)
	play(menuStep(t, m, ""))
	if p.game.Over != "" || p.game.Turn >= end || p.game.Turn < end-10 {
		t.Errorf("a run over at turn %d goes on at %d, %q", end, p.game.Turn, p.game.Over)
	}
}

// TestMenuReplaysRefused: why a replay cannot be played on from, then the
// replays again.
func TestMenuReplaysRefused(t *testing.T) {
	dir := t.TempDir()
	last := filepath.Join(dir, "last.replay")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const head = "format\t%d\ndungeon\tcave\nhash\tolder\nseed\t1\n---\n"
	old := filepath.Join(dir, "old.replay")
	write(old, fmt.Sprintf(head, ReplayFormat))
	write(last, "x")
	write(filepath.Join(dir, "replays", "torn.replay"), "x")
	write(filepath.Join(dir, "replays", "bot.replay"), "x")
	write(filepath.Join(dir, "replays", "auto", "kept.replay"), "x")

	m := &menu{opts: MenuOptions{DataDir: dir, Replay: last}}
	if r := m.replays(); !slices.Equal(r.Prompt.Choices, []string{"torn（読み込めない）", "ファイルのパスを入力する", "戻る"}) {
		t.Fatalf("replays %+v", r.Prompt)
	}
	for path, reason := range map[string]string{
		filepath.Join(dir, "none.replay"): reasonNoFile,
		last:                              reasonLastRun,
		old:                               reasonUpdated,
		filepath.Join(dir, "replays", "torn.replay"): reasonUnreadable,
	} {
		m.askReplayPath()
		r := menuStep(t, m, path)
		if r.Prompt == nil || r.Prompt.Title != "このリプレイの続きは遊べない（"+reason+"）" {
			t.Errorf("%s: %+v", path, r.Prompt)
		}
		if r = menuStep(t, m, 1); r.Prompt.Title != "リプレイの続きを遊ぶ" {
			t.Errorf("back %+v", r.Prompt)
		}
	}
	if r := menuStep(t, m, 3); r.Prompt == nil || !strings.HasPrefix(r.Prompt.Title, "ダンジョン（") {
		t.Errorf("戻る %+v", r.Prompt)
	}
}
