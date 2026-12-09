// Command rlenv serves runs of goda-rogue as environments for
// reinforcement learning, over its standard input and output, a JSON
// object a line each way (Shougo 2026-12-08: a player to measure the
// dungeons with, free of the rules of the bots).
//
// A request is one of:
//
//	{"cmd":"reset","dungeon":"gogo","course":"5f","seed":"rl","n":8,
//	 "view":21,"visible":false,"max_steps":3000,
//	 "reward":{"floor":1,"clear":1,"death":-1,"stairs":0,"food":0,"scroll":0},
//	 "food_limit":3,"scroll_limit":3,"replays":""}
//	{"cmd":"step","actions":[0,8,...]}
//
// reset starts n runs side by side (all but cmd may be left out: as
// above, but n 1); its answer names the actions, the channels of the
// grid and the stats, with the first observation of each run. step plays
// an action in each run (in the order of reset) and answers with the
// reward of each, its parts, whether it is over (done) or cut at
// max_steps (truncated), and the next observation. A run over begins
// another at once (the next seed): its answer has the end of the run
// (final, with its last observation) and the first observation of the
// next. With replays, a directory, each run over is written there as a
// replay file (<seed>.replay, its path in final): goda_rogue#replay()
// plays it in Vim.
//
// An observation is the grid around the player, its channels by rows by
// columns, view by view, a byte each, in base64; the stats; the mask of
// the actions that do something, a bit each. The seeds of the runs are
// those of the analyze command for the prefix seed: run i of rlenv and
// run i of analyze play the same floors.
//
// With -baseline, rlenv plays runs itself instead and prints how deep
// they go: of the random players (all the actions, or those of the
// mask) and of a bot. With -bench, it times the steps of a random
// player in itself, without the pipe.
package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

func main() {
	baseline := flag.String("baseline", "", "play runs and print how deep they go instead of serving: players separated by commas, random (all the actions), masked (random, of the mask), or a bot (careful, ...)")
	bench := flag.Duration("bench", 0, "time the steps of a random player for so long instead of serving")
	dungeon := flag.String("dungeon", "gogo", "the dungeon, for -baseline and -bench")
	course := flag.String("course", "5f", "its course (\"\" for all of it)")
	seed := flag.String("seed", "rl", "the prefix of the seeds of the runs")
	runs := flag.Int("runs", 100, "the runs of each player")
	jobs := flag.Int("jobs", 2, "the runs played at once")
	maxSteps := flag.Int("max-steps", rogue.DefaultRLConfig.MaxSteps, "the most steps of a run of a random player")
	actions := flag.Int("actions", 50000, "the most actions of a run of a bot")
	flag.Parse()
	var err error
	switch {
	case *baseline != "":
		err = runBaseline(os.Stdout, *baseline, *dungeon, *course, *seed, *runs, *jobs, *maxSteps, *actions)
	case *bench > 0:
		err = runBench(os.Stdout, *dungeon, *course, *seed, *bench, *maxSteps)
	default:
		err = serve(os.Stdin, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "rlenv:", err)
		os.Exit(1)
	}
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

// request is a request of the protocol.
type request struct {
	Cmd         string          `json:"cmd"`
	Dungeon     string          `json:"dungeon"`
	Course      *string         `json:"course"`
	Seed        string          `json:"seed"`
	N           int             `json:"n"`
	View        int             `json:"view"`
	Visible     bool            `json:"visible"`
	MaxSteps    *int            `json:"max_steps"`
	FoodLimit   *int            `json:"food_limit"`
	ScrollLimit *int            `json:"scroll_limit"`
	Replays     string          `json:"replays"`
	Reward      *rogue.RLReward `json:"reward"`
	Actions     []int           `json:"actions"`
}

// observation is what a run shows the learner.
type observation struct {
	Seed  string    `json:"seed"`
	Grid  string    `json:"grid"`
	Stats []float64 `json:"stats"`
	Mask  uint32    `json:"mask"`
}

// final is the end of a run.
type final struct {
	Seed      string         `json:"seed"`
	Depth     int            `json:"depth"`
	Deepest   int            `json:"deepest"`
	Cleared   bool           `json:"cleared"`
	Over      string         `json:"over"`
	Steps     int            `json:"steps"`
	Turns     int            `json:"turns"`
	Total     rogue.RLReward `json:"total"`
	Truncated bool           `json:"truncated"`
	// Replay is the replay file of the run, with replays.
	Replay string `json:"replay,omitempty"`
	// Obs is the last observation of the run (a learner cut at
	// max_steps reckons from it what was still to come).
	Obs *observation `json:"obs"`
}

// result is the answer of a run to a step.
type result struct {
	Reward    float64        `json:"reward"`
	Parts     rogue.RLReward `json:"parts"`
	Done      bool           `json:"done"`
	Truncated bool           `json:"truncated"`
	Final     *final         `json:"final,omitempty"`
	Obs       observation    `json:"obs"`
}

// server is the runs served.
type server struct {
	envs []*rogue.RLEnv
	// seeds are the seeds of the runs now; next the number of the next
	// run, of the prefix seed.
	seeds []string
	seed  string
	next  int
	bufs  [][]byte
	// replays is the directory of the replays of the runs, if any.
	replays string
}

func (s *server) start(i int) {
	s.seeds[i] = runSeed(s.seed, s.next)
	s.next++
	s.envs[i].Reset(s.seeds[i])
}

func (s *server) observe(i int) observation {
	e := s.envs[i]
	s.bufs[i] = e.Observe(s.bufs[i][:0])
	return observation{Seed: s.seeds[i], Grid: base64.StdEncoding.EncodeToString(s.bufs[i]), Stats: e.Stats(nil), Mask: e.Mask()}
}

func (s *server) reset(r request) (any, error) {
	c := rogue.DefaultRLConfig
	if r.View != 0 {
		c.View = r.View
	}
	c.Visible = r.Visible
	if r.MaxSteps != nil {
		c.MaxSteps = *r.MaxSteps
	}
	if r.Reward != nil {
		c.Reward = *r.Reward
	}
	if r.FoodLimit != nil {
		c.FoodLimit = *r.FoodLimit
	}
	if r.ScrollLimit != nil {
		c.ScrollLimit = *r.ScrollLimit
	}
	if r.Replays != "" {
		if err := os.MkdirAll(r.Replays, 0o755); err != nil {
			return nil, err
		}
		c.Record = true
	}
	id, course := "gogo", "5f"
	if r.Dungeon != "" {
		id = r.Dungeon
	}
	if r.Course != nil {
		course = *r.Course
	}
	d, err := load(id, course)
	if err != nil {
		return nil, err
	}
	n := max(r.N, 1)
	*s = server{envs: make([]*rogue.RLEnv, n), seeds: make([]string, n), seed: r.Seed, bufs: make([][]byte, n), replays: r.Replays}
	if s.seed == "" {
		s.seed = "rl"
	}
	obs := make([]observation, n)
	for i := range n {
		if s.envs[i], err = rogue.NewRLEnv(d, c); err != nil {
			return nil, err
		}
		s.start(i)
		obs[i] = s.observe(i)
	}
	return map[string]any{
		"n": n, "view": c.View, "visible": c.Visible, "max_steps": c.MaxSteps, "food_limit": c.FoodLimit, "scroll_limit": c.ScrollLimit, "reward": c.Reward,
		"actions": rogue.RLActions, "channels": rogue.RLChannels, "stats": rogue.RLStats, "obs": obs,
	}, nil
}

func (s *server) step(r request) (any, error) {
	if len(s.envs) == 0 {
		return nil, errors.New("step before reset")
	}
	if len(r.Actions) != len(s.envs) {
		return nil, fmt.Errorf("%d actions for %d runs", len(r.Actions), len(s.envs))
	}
	rs := make([]result, len(s.envs))
	errs := make([]error, len(s.envs))
	var wg sync.WaitGroup
	for i, e := range s.envs {
		wg.Go(func() {
			parts, done, truncated, err := e.Step(r.Actions[i])
			if err != nil {
				errs[i] = fmt.Errorf("run %d (%s): %w", i, s.seeds[i], err)
				return
			}
			rs[i] = result{Reward: parts.Sum(), Parts: parts, Done: done, Truncated: truncated}
			if done || truncated {
				g := e.Game
				rs[i].Final = &final{Seed: s.seeds[i], Depth: g.Depth, Deepest: e.Deepest(), Cleared: g.Cleared, Over: g.Over, Steps: e.Steps, Turns: g.Turn, Total: e.Total, Truncated: truncated}
				if s.replays != "" {
					path := filepath.Join(s.replays, s.seeds[i]+".replay")
					if err := writeReplay(e, path); err != nil {
						errs[i] = err
						return
					}
					rs[i].Final.Replay = path
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	// (The next runs in order, for the same seeds each time.)
	for i := range s.envs {
		if rs[i].Final != nil {
			o := s.observe(i)
			rs[i].Final.Obs = &o
			s.start(i)
		}
		rs[i].Obs = s.observe(i)
	}
	return stepAnswer(rs), nil
}

// stepAnswer is the answer of step, written out by hand: the reflection
// of encoding/json took as long as the steps themselves.
type stepAnswer []result

func (rs stepAnswer) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, len(rs)*(len(rs[0].Obs.Grid)+256)+16)
	b = append(b, `{"results":[`...)
	for i, r := range rs {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"reward":`...)
		b = appendFloat(b, r.Reward)
		b = append(b, `,"parts":{"floor":`...)
		b = appendFloat(b, r.Parts.Floor)
		b = append(b, `,"clear":`...)
		b = appendFloat(b, r.Parts.Clear)
		b = append(b, `,"death":`...)
		b = appendFloat(b, r.Parts.Death)
		b = append(b, `,"stairs":`...)
		b = appendFloat(b, r.Parts.Stairs)
		b = append(b, `,"food":`...)
		b = appendFloat(b, r.Parts.Food)
		b = append(b, `,"scroll":`...)
		b = appendFloat(b, r.Parts.Scroll)
		b = append(b, `},"done":`...)
		b = strconv.AppendBool(b, r.Done)
		b = append(b, `,"truncated":`...)
		b = strconv.AppendBool(b, r.Truncated)
		if r.Final != nil {
			f, err := json.Marshal(r.Final)
			if err != nil {
				return nil, err
			}
			b = append(b, `,"final":`...)
			b = append(b, f...)
		}
		b = append(b, `,"obs":`...)
		b = r.Obs.append(b)
		b = append(b, '}')
	}
	return append(b, "]}"...), nil
}

func appendFloat(b []byte, f float64) []byte {
	return strconv.AppendFloat(b, f, 'g', -1, 64)
}

// append appends o in JSON to b (as MarshalJSON, without the reflection).
func (o observation) append(b []byte) []byte {
	b = append(b, `{"seed":`...)
	b = strconv.AppendQuote(b, o.Seed)
	b = append(b, `,"grid":"`...)
	b = append(b, o.Grid...)
	b = append(b, `","stats":[`...)
	for i, f := range o.Stats {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendFloat(b, f)
	}
	b = append(b, `],"mask":`...)
	b = strconv.AppendUint(b, uint64(o.Mask), 10)
	return append(b, '}')
}

// MarshalJSON is o in JSON.
func (o observation) MarshalJSON() ([]byte, error) { return o.append(nil), nil }

// writeReplay writes the replay of the run of e to path.
func writeReplay(e *rogue.RLEnv, path string) error {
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

// serve answers the requests of in on out, until in ends.
func serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<16), 1<<24)
	w := bufio.NewWriter(out)
	enc := json.NewEncoder(w)
	var s server
	for sc.Scan() {
		var r request
		var answer any
		err := json.Unmarshal(sc.Bytes(), &r)
		if err == nil {
			switch r.Cmd {
			case "reset":
				answer, err = s.reset(r)
			case "step":
				answer, err = s.step(r)
			default:
				err = fmt.Errorf("unknown cmd %q", r.Cmd)
			}
		}
		if err != nil {
			answer = map[string]string{"error": err.Error()}
		}
		if a, ok := answer.(stepAnswer); ok {
			// (Not by enc: it checks and compacts what MarshalJSON
			// returns, as long again.)
			b, _ := a.MarshalJSON()
			if _, err := w.Write(append(b, '\n')); err != nil {
				return err
			}
		} else if err := enc.Encode(answer); err != nil {
			return err
		}
		if err := w.Flush(); err != nil {
			return err
		}
	}
	return sc.Err()
}

// outcome is how deep a run went.
type outcome struct {
	depth   int
	cleared bool
	cause   string
	steps   int
}

// playRandom plays the run i of seed by a random player (of the mask if
// masked) and returns how deep it went.
func playRandom(d *rogue.Dungeon, seed string, i int, masked bool, maxSteps int) (outcome, error) {
	c := rogue.DefaultRLConfig
	c.MaxSteps = maxSteps
	e, err := rogue.NewRLEnv(d, c)
	if err != nil {
		return outcome{}, err
	}
	e.Reset(runSeed(seed, i))
	rng := rand.New(rand.NewPCG(uint64(i), 0))
	for {
		a := rng.IntN(len(rogue.RLActions))
		if masked {
			a = rogue.RLRandom(rng, e.Mask())
		}
		_, done, truncated, err := e.Step(a)
		if err != nil {
			return outcome{}, err
		}
		if done || truncated {
			o := outcome{depth: e.Deepest(), cleared: e.Game.Cleared, cause: e.Game.Over, steps: e.Steps}
			if truncated {
				o.cause = "（打ち切り）"
			}
			return o, nil
		}
	}
}

// runBaseline prints how deep the runs of each of players go.
func runBaseline(w io.Writer, players, id, course, seed string, runs, jobs, maxSteps, actions int) error {
	d, err := load(id, course)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "%s, %d runs of the seed %q each\n", d.Name, runs, seed)
	fmt.Fprintln(w, "player\tmean depth\tcleared\tdied\tcut\tmean steps\tsteps/s\tdepths")
	for _, p := range strings.Split(players, ",") {
		var play func(i int) (outcome, error)
		switch p {
		case "random", "masked":
			play = func(i int) (outcome, error) { return playRandom(d, seed, i, p == "masked", maxSteps) }
		default:
			style, ok := rogue.BotStyles[p]
			if !ok {
				return fmt.Errorf("no player %q", p)
			}
			play = func(i int) (outcome, error) {
				r, err := rogue.PlayBot(d, runSeed(seed, i), rogue.NewBot(style, uint64(i)), actions)
				return outcome{depth: r.Depth, cleared: r.Cleared, cause: r.Over, steps: r.Actions}, err
			}
		}
		start := time.Now()
		outs, err := each(runs, jobs, play)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		el := time.Since(start)
		depths := make([]int, d.Floors+1)
		var sum, steps, cleared, cut int
		for _, o := range outs {
			sum += o.depth
			steps += o.steps
			depths[min(o.depth, d.Floors)]++
			switch {
			case o.cleared:
				cleared++
			case o.cause == "（打ち切り）":
				cut++
			}
		}
		var hist []string
		for f, n := range depths[1:] {
			hist = append(hist, fmt.Sprintf("%dF:%d", f+1, n))
		}
		causes := map[string]int{}
		for _, o := range outs {
			if !o.cleared {
				causes[o.cause]++
			}
		}
		top := slices.SortedFunc(maps.Keys(causes), func(a, b string) int { return cmp.Or(causes[b]-causes[a], strings.Compare(a, b)) })
		var why []string
		for _, c := range top[:min(len(top), 4)] {
			why = append(why, fmt.Sprintf("%s:%d", c, causes[c]))
		}
		fmt.Fprintf(w, "%s\t%.2f\t%d\t%d\t%d\t%.0f\t%.0f\t%s\n", p, float64(sum)/float64(runs), cleared, runs-cleared-cut, cut,
			float64(steps)/float64(runs), float64(steps)/el.Seconds(), strings.Join(hist, " "))
		fmt.Fprintf(w, "  %s, the runs not cleared: %s\n", p, strings.Join(why, ", "))
	}
	return nil
}

// each plays the runs 0 to n-1 by play, jobs at once.
func each(n, jobs int, play func(int) (outcome, error)) ([]outcome, error) {
	outs := make([]outcome, n)
	errs := make([]error, n)
	next := make(chan int)
	var wg sync.WaitGroup
	for range max(jobs, 1) {
		wg.Go(func() {
			for i := range next {
				outs[i], errs[i] = play(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
	return outs, errors.Join(errs...)
}

// runBench times the steps of a random player (of the mask) for long:
// the steps alone, then with the observation, then with it in JSON as
// served.
func runBench(w io.Writer, id, course, seed string, long time.Duration, maxSteps int) error {
	d, err := load(id, course)
	if err != nil {
		return err
	}
	c := rogue.DefaultRLConfig
	c.MaxSteps = maxSteps
	for _, mode := range []string{"step", "step+observe", "step+observe+json"} {
		e, err := rogue.NewRLEnv(d, c)
		if err != nil {
			return err
		}
		rng := rand.New(rand.NewPCG(1, 0))
		var buf []byte
		var stats []float64
		steps, runs := 0, 0
		e.Reset(runSeed(seed, runs))
		start := time.Now()
		for time.Since(start) < long {
			_, done, truncated, err := e.Step(rogue.RLRandom(rng, e.Mask()))
			if err != nil {
				return err
			}
			steps++
			if done || truncated {
				runs++
				e.Reset(runSeed(seed, runs))
			}
			switch mode {
			case "step+observe":
				buf, stats = e.Observe(buf[:0]), e.Stats(stats[:0])
			case "step+observe+json":
				buf, stats = e.Observe(buf[:0]), e.Stats(stats[:0])
				if _, err := (stepAnswer{{Obs: observation{Grid: base64.StdEncoding.EncodeToString(buf), Stats: stats, Mask: e.Mask()}}}).MarshalJSON(); err != nil {
					return err
				}
			}
		}
		el := time.Since(start)
		fmt.Fprintf(w, "%s\t%d steps, %d runs\t%.0f steps/s\n", mode, steps, runs, float64(steps)/el.Seconds())
	}
	return nil
}
