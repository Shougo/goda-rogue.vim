package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// TestFloorsReplay: -floors prints a row a floor of the run of a replay,
// its measures ranked among the bots', and the median ranks.
func TestFloorsReplay(t *testing.T) {
	d, err := rogue.LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	b := rogue.NewBot(rogue.BotCareful, 1)
	var sb strings.Builder
	b.Replay = &sb
	r, err := rogue.PlayBot(d, "floors0", b, 3000)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "run.replay")
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := floorsReplay(&out, path, "floorsbots", 2, 2); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	head := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "floor\tturn\tbots\tturns\tturns_rank\ttaken") {
			head = i
		}
	}
	if head < 0 || head+len(r.Floors) >= len(lines) {
		t.Fatalf("no table:\n%s", out.String())
	}
	cols := len(strings.Split(lines[head], "\t"))
	for _, l := range lines[head+1 : head+1+len(r.Floors)] {
		if n := len(strings.Split(l, "\t")); n != cols {
			t.Errorf("%d columns, the head %d: %q", n, cols, l)
		}
	}
	if !strings.Contains(out.String(), "# median rank by measure") || !strings.Contains(out.String(), "\ndeck1\t") {
		t.Errorf("no summary:\n%s", out.String())
	}
}
