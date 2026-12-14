// Command llmenv serves a run of goda-rogue played from its screen as text
// (rogue.TextEnv), over its standard input and output, a JSON object a line
// each way: the runner rl/llmplay.py has a Claude model play it through the
// API (Shougo 2026-12-14).
//
// A request is one of:
//
//	{"cmd":"reset","dungeon":"cave","course":"","seed":"llm","index":0}
//	{"cmd":"act","actions":[{"action":"move","args":["left"]},
//	 {"action":"travel","args":["stairs"]}]}
//	{"cmd":"replay","path":"runs/llm-0.replay"}
//	{"cmd":"resume","path":"runs/llm-0.replay"}
//	{"cmd":"resume","path":"positions/rl-1.replay","reseed":"2"}
//
// reset starts the run index of the seed prefix: the run index of the
// analyze command with -seed prefix plays the same floors (to compare
// with the bots). act does the actions in turn (rogue.TextEnv.Act), and
// stops early when something happens the player should see. Both answer
// the observation (obs, the text the model reads) and the state of the
// run (the dungeon's name and floors, depth, deepest, HP, turn, over,
// cleared). replay writes the
// replay of the run so far: goda_rogue#replay() plays it in Vim. resume
// goes on with the run of a replay that llmenv wrote (one not over), as
// reset starts one; replay then writes both parts. With reseed, the
// randomness from there on is drawn anew from it (a position of analyze
// -positions played over other dice).
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

func main() {
	if err := serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "llmenv:", err)
		os.Exit(1)
	}
}

// request is a request of the protocol.
type request struct {
	Cmd     string             `json:"cmd"`
	Dungeon string             `json:"dungeon"`
	Course  string             `json:"course"`
	Seed    string             `json:"seed"`
	Index   int                `json:"index"`
	Actions []rogue.TextAction `json:"actions"`
	Path    string             `json:"path"`
	// Reseed, with resume, draws the randomness of the run anew from it
	// (rogue.Game.Reseed; written in the replay).
	Reseed string `json:"reseed"`
}

// state is the state of the run, as an answer gives it.
type state struct {
	Seed    string `json:"seed"`
	Dungeon string `json:"dungeon"`
	Floors  int    `json:"floors"`
	Depth   int    `json:"depth"`
	Deepest int    `json:"deepest"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	Level   int    `json:"level"`
	Turn    int    `json:"turn"`
	Steps   int    `json:"steps"`
	Over    string `json:"over,omitempty"`
	Cleared bool   `json:"cleared,omitempty"`
	// Next are the enemies next to the player, FallIn the turns their
	// blows at their most take to bring the HP to 0 (TextEnv.Danger).
	Next   int `json:"next,omitempty"`
	FallIn int `json:"fall_in,omitempty"`
}

// answer is the answer to a request.
type answer struct {
	Error string `json:"error,omitempty"`
	Obs   string `json:"obs,omitempty"`
	State *state `json:"state,omitempty"`
	rogue.TextResult
}

// runSeed returns the seed of the run i of the runs of the prefix seed,
// as the analyze command does.
func runSeed(seed string, i int) string {
	sum := sha256.Sum256(fmt.Append(nil, seed, "\x00", i))
	return fmt.Sprintf("%s-%x", seed, sum[:8])
}

// load returns the dungeon id as its course plays it.
func load(id, course string) (*rogue.Dungeon, error) {
	d, err := rogue.LoadBuiltin(id)
	if err != nil {
		return nil, err
	}
	if course == "" {
		return d, nil
	}
	c := d.Course(course)
	if c == nil {
		return nil, fmt.Errorf("the dungeon %s has no course %q", d.ID, course)
	}
	return d.WithCourse(c), nil
}

func stateOf(e *rogue.TextEnv, seed string) *state {
	g := e.Game
	next, fall := e.Danger()
	return &state{
		Next: next, FallIn: fall,
		Seed: seed, Dungeon: e.Dungeon.Name, Floors: e.Dungeon.Floors, Depth: g.Depth, Deepest: e.Deepest(), HP: g.HP, MaxHP: g.MaxHP,
		Level: g.PlayerLevel, Turn: g.Turn, Steps: e.Steps, Over: g.Over, Cleared: g.Cleared,
	}
}

// serve answers the requests of in on out until in ends.
func serve(in io.Reader, out io.Writer) error {
	var e *rogue.TextEnv
	var seed string
	r := bufio.NewReader(in)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) == 0 && errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		var req request
		var a answer
		if err := json.Unmarshal(line, &req); err != nil {
			a.Error = err.Error()
		} else {
			a = handle(&e, &seed, req)
		}
		if err := enc.Encode(a); err != nil {
			return err
		}
	}
}

// handle answers the request req on the run *e of *seed.
func handle(e **rogue.TextEnv, seed *string, req request) answer {
	var a answer
	switch req.Cmd {
	case "reset":
		d, err := load(req.Dungeon, req.Course)
		if err != nil {
			a.Error = err.Error()
			return a
		}
		*seed = runSeed(req.Seed, req.Index)
		*e = rogue.NewTextEnv(d, *seed)
	case "resume":
		text, err := os.ReadFile(req.Path)
		if err != nil {
			a.Error = err.Error()
			return a
		}
		r, err := rogue.ResumeTextEnv(string(text))
		if err != nil {
			a.Error = err.Error()
			return a
		}
		if req.Reseed != "" {
			r.Reseed(req.Reseed)
		}
		*e, *seed = r, r.Game.Seed
	case "act":
		if *e == nil {
			a.Error = "no run: reset first"
			return a
		}
		a.TextResult = (*e).Act(req.Actions)
	case "replay":
		if *e == nil {
			a.Error = "no run: reset first"
			return a
		}
		if err := writeReplay(*e, req.Path); err != nil {
			a.Error = err.Error()
		}
		return a
	default:
		a.Error = fmt.Sprintf("unknown cmd %q", req.Cmd)
		return a
	}
	a.Obs = (*e).Observe()
	a.State = stateOf(*e, *seed)
	return a
}

func writeReplay(e *rogue.TextEnv, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := e.WriteReplay(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
