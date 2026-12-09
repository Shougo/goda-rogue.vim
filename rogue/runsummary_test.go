package rogue

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A summary of a replay of rlenv tells the end of the run as it was, a
// line for each floor, the looks at the last floor and its last messages.
func TestSummarizeReplay(t *testing.T) {
	d := rlCourse(t)
	c := DefaultRLConfig
	c.Record = true
	e, _ := NewRLEnv(d, c)
	e.Reset("summary")
	rng := rand.New(rand.NewPCG(7, 4))
	for range 3000 {
		if _, done, _, err := e.Step(RLRandom(rng, e.Mask())); err != nil {
			t.Fatal(err)
		} else if done {
			break
		}
	}
	path := filepath.Join(t.TempDir(), "run.replay")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.WriteReplay(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	s, err := SummarizeReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	g := e.Game
	if s.Seed != g.Seed || s.Depth != g.Depth || s.Turns != g.Turn || s.Over != g.Over || s.Over == "" {
		t.Errorf("summary %q depth %d turns %d %q, played %q depth %d turns %d %q", s.Seed, s.Depth, s.Turns, s.Over, g.Seed, g.Depth, g.Turn, g.Over)
	}
	for depth := 1; depth <= g.Depth; depth++ {
		if !strings.Contains(s.Text, fmt.Sprintf("\n  %dF: T", depth)) {
			t.Errorf("no line of %dF:\n%s", depth, s.Text)
		}
	}
	for _, want := range []string{"End: " + g.Over, "(end)", "Last messages:", "Items held at the end:"} {
		if !strings.Contains(s.Text, want) {
			t.Errorf("no %q:\n%s", want, s.Text)
		}
	}
}
