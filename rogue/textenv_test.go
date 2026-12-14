package rogue

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// textPlay plays a run of TextEnv at random: travels to the edges and the
// stairs, moves, attacks, opens the inventory and chooses.
func textPlay(t *testing.T, e *TextEnv, rng *rand.Rand, n int) {
	t.Helper()
	dirs := clockwise
	for range n {
		if e.Game.Over != "" {
			return
		}
		var a []TextAction
		switch r := rng.IntN(10); {
		case e.Game.Prompt != nil && len(e.Game.Prompt.Choices) > 0:
			a = []TextAction{{Action: "choose", Args: []string{fmt.Sprint(rng.IntN(len(e.Game.Prompt.Choices)))}}}
		case r < 3:
			a = []TextAction{{Action: "travel", Args: []string{"stairs"}}, {Action: "stairs"}}
		case r < 5:
			obs := e.Observe()
			_, edge, ok := strings.Cut(obs, "unexplored edge (")
			if !ok {
				continue
			}
			xy, _, _ := strings.Cut(edge, ")")
			a = []TextAction{{Action: "travel", Args: []string{xy}}}
		case r < 7:
			a = []TextAction{{Action: "turn"}, {Action: "attack"}}
		case r < 8:
			a = []TextAction{{Action: "inventory"}}
		default:
			a = []TextAction{{Action: "move", Args: []string{dirs[rng.IntN(len(dirs))]}}}
		}
		e.Act(a)
	}
}

// A run of TextEnv replays as a replay file of the game: the same events
// (checked by Replay.Play), the same end.
func TestTextEnvReplay(t *testing.T) {
	d := rlCourse(t)
	deeper := false
	for k := range 6 {
		e := NewTextEnv(d, fmt.Sprint("text", k))
		textPlay(t, e, rand.New(rand.NewPCG(uint64(k), 7)), 400)
		deeper = deeper || e.Deepest() > 1
		var b strings.Builder
		if err := e.WriteReplay(&b); err != nil {
			t.Fatal(err)
		}
		rp, err := ParseReplay(strings.NewReader(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		base, _ := LoadBuiltin("gogo")
		g, err := rp.Play(base, len(rp.Actions))
		if err != nil {
			t.Fatalf("%s: %v", e.Game.Seed, err)
		}
		if g.Turn != e.Game.Turn || g.Depth != e.Game.Depth || g.Over != e.Game.Over || g.Player != e.Game.Player {
			t.Errorf("%s: replayed turn %d depth %d %q at %v, played turn %d depth %d %q at %v", e.Game.Seed,
				g.Turn, g.Depth, g.Over, g.Player, e.Game.Turn, e.Game.Depth, e.Game.Over, e.Game.Player)
		}
	}
	if !deeper {
		t.Error("no run went down the stairs")
	}
}

// Travel walks to a tile seen, by the tiles seen; one not seen is refused.
func TestTextEnvTravel(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "travel")
	g := e.Game
	g.Monsters = nil
	to := g.Player
	for x := g.Player.X + 1; g.Level.At(Point{x, g.Player.Y}).Walkable() && g.IsSeen(Point{x, g.Player.Y}); x++ {
		to = Point{x, g.Player.Y}
	}
	if to == g.Player {
		t.Skip("no floor to the right")
	}
	r := e.Act([]TextAction{{Action: "travel", Args: []string{fmt.Sprintf("%d,%d", to.X, to.Y)}}})
	if r.Done != 1 || g.Player != to {
		t.Errorf("travel to %v: %+v, at %v", to, r, g.Player)
	}
	r = e.Act([]TextAction{{Action: "travel", Args: []string{"0,0"}}})
	if r.Done != 0 || !strings.Contains(r.Stopped, "not a floor tile seen") {
		t.Errorf("travel to 0,0: %+v", r)
	}
}

// The observation numbers the choices of a prompt, and tells the
// messages once.
func TestTextEnvObserve(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "observe")
	obs := e.Observe()
	for _, want := range []string{"== status", "you are at (", "== mini-map", "== places to travel to"} {
		if !strings.Contains(obs, want) {
			t.Errorf("no %q in\n%s", want, obs)
		}
	}
	if strings.Contains(e.Observe(), "に着いた") {
		t.Error("a message told twice")
	}
	e.Act([]TextAction{{Action: "wait"}, {Action: "catalog"}})
	if obs := e.Observe(); e.Game.Prompt != nil && !strings.Contains(obs, "0: ") {
		t.Errorf("prompt choices not numbered:\n%s", obs)
	}
}
