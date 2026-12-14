package rogue

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// TestReseedReplays: a run reseeded halfway plays other dice than the
// run as it was, the same dice for the same seed, and its replay (the
// reseed line in it) plays it again.
func TestReseedReplays(t *testing.T) {
	d := rlCourse(t)
	play := func(seed string) *TextEnv {
		e := NewTextEnv(d, "reseed")
		textPlay(t, e, rand.New(rand.NewPCG(5, 5)), 15)
		if e.Game.Over != "" {
			t.Skip("the run ended early")
		}
		if seed != "" {
			e.Reseed(seed)
		}
		return e
	}
	a, b, c, n := play("1"), play("1"), play("2"), play("")
	x, y, z, w := a.Game.rng.Uint64(), b.Game.rng.Uint64(), c.Game.rng.Uint64(), n.Game.rng.Uint64()
	if x != y || y == z || y == w {
		t.Errorf("draws: seed 1 %d and %d, seed 2 %d, none %d", x, y, z, w)
	}
	e := play("1")
	e.Act([]TextAction{{Action: "wait"}, {Action: "wait"}, {Action: "travel", Args: []string{"stairs"}}})
	var sb strings.Builder
	if err := e.WriteReplay(&sb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "\t"+replayReseed+"\t1\n") {
		t.Fatal("no reseed line in the replay")
	}
	rp, err := ParseReplay(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := LoadBuiltin("gogo")
	g, err := rp.Play(base, len(rp.Actions))
	if err != nil {
		t.Fatal(err)
	}
	if g.Turn != e.Game.Turn || g.Player != e.Game.Player || g.HP != e.Game.HP {
		t.Errorf("replayed turn %d %v HP %d, played turn %d %v HP %d", g.Turn, g.Player, g.HP, e.Game.Turn, e.Game.Player, e.Game.HP)
	}
}

// TestDeathPosition: the moment a run was lost is the first danger
// answered on the floor when near enough the end, else a while before
// the end.
func TestDeathPosition(t *testing.T) {
	marks := []positionMark{{100, 10}, {150, 20}, {250, 30}, {290, 40}, {300, 50}}
	for _, c := range []struct{ danger, end, want int }{
		{3, 310, 40},  // a danger 20 turns before the end
		{1, 310, 40},  // one 160 turns before: 20 before the end
		{-1, 310, 40}, // none
		{-1, 105, 10}, // the end soon after arriving
	} {
		if got := deathPosition(marks, c.danger, c.end); got != c.want {
			t.Errorf("danger %d, end %d: %d, want %d", c.danger, c.end, got, c.want)
		}
	}
	if deathPosition(nil, -1, 10) != 0 {
		t.Error("no marks: a position")
	}
}

// TestPlayPosition: the positions of runs lost (BotRun.Position) load,
// and a bot plays them on till the floor is left, the run ends or the
// turns run out.
func TestPlayPosition(t *testing.T) {
	d := rlCourse(t)
	for i := range 20 {
		b := NewBot(BotCareful, uint64(i))
		b.Replay = &strings.Builder{}
		r, err := PlayBot(d, "pos"+string(rune('a'+i)), b, 20000)
		if err != nil {
			t.Fatal(err)
		}
		if r.Position == 0 {
			continue
		}
		text := b.Replay.String()[:r.Position]
		g, err := LoadPosition(text, "")
		if err != nil {
			t.Fatal(err)
		}
		if g.Depth != r.Depth || g.Turn > r.Turns {
			t.Fatalf("position on %dF turn %d, the run died on %dF turn %d", g.Depth, g.Turn, r.Depth, r.Turns)
		}
		res, err := PlayPosition(text, "1", NewBot(BotCareful, 1))
		if err != nil {
			t.Fatal(err)
		}
		if !res.Left && res.Over == "" && res.Turns < positionPlayTurns {
			t.Errorf("stopped with nothing over: %+v", res)
		}
		return
	}
	t.Skip("no run lost")
}
