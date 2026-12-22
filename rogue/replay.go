package rogue

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A run is all in its replay file: the dungeon (and the hash of its
// data), the seed, and every action of the player, appended as the run
// goes (a crash loses nothing). Replaying the actions makes the same run:
// all the randomness comes from the seed. The same file is the suspended
// run, resumed by replaying it, and the replay to watch or to share.
//
// The file is text:
//
//	# goda-rogue replay
//	format	1
//	dungeon	cave
//	hash	1a2b3c4d
//	seed	12345
//	started	2026-11-18T08:30:00+09:00
//	version	0.3.0
//	revision	abcdef0
//	debug	1
//	challenge	nosynth	合成なし	合成なし
//	---
//	# 0 floor 1
//	# 0 gear level=1 hp=15/15 attack=9 defense=0 weapon=- shield=-
//	1520	move	right
//	3075	attack
//	# 12 hurt 3 nezumi1
//	9000	suspend
//
// debug is there when the run may use the debug mode (debug.go);
// challenge when it has one (challenge.go): its ID, name and rules.
// An action is its play time in milliseconds, its name and its arguments,
// separated by tabs. "suspend" marks where the run was suspended. The
// lines "# turn event ..." after an action are what happened in it
// (Game.event): ignored by replaying, they are checked against what
// replaying makes (but uncheckedEvents), and can be read without
// replaying (analysis).

// ReplayFormat is the version of the format of the replay files.
const ReplayFormat = 2

// replaySuspend is the line of the action that suspends a run.
const replaySuspend = "suspend"

// Replay is a replay file.
type Replay struct {
	Format  int
	Dungeon string
	Hash    string
	Seed    string
	// Started is when the run began; Version is the version of the game
	// that played it (Version), and Revision the revision of its binary,
	// if known: all only for information.
	Started  time.Time
	Version  string
	Revision string
	// Debug says whether the run could use the debug mode.
	Debug bool
	// Continued is how many of the actions are those of another run that
	// this one goes on from (Continue); 0 for none.
	Continued int
	// Challenge is the challenge of the run, if any: its ID, name and
	// rules (challenge ID<TAB>name<TAB>rules).
	Challenge *Challenge
	// Problem is the problem the run is, if any (problem set<TAB>name, and
	// problem_text, its file quoted).
	Problem *Problem
	// CourseID and CourseText are the course of the dungeon the run
	// plays, if any, as it was (course ID<TAB>its file quoted).
	CourseID, CourseText string
	// Retry is the floor the run plays again, if any (Game.Retry).
	Retry int
	// Events are those before the first action (the first floor).
	Events  []string
	Actions []ReplayAction
}

// ReplayAction is an action of a replay.
type ReplayAction struct {
	// Time is the play time when it was done.
	Time   time.Duration
	Action string
	Args   []string
	// Events are what happened in it.
	Events []string
	// Line is its line in the file.
	Line int
}

// recorded says whether the action goes in the replay: those that change
// the game (looking and choosing too), not those that only show it.
// The actions that mark where a bot plays the run and where the player
// takes it back (Game.Do).
const (
	actionBot   = "bot"
	actionHuman = "human"
)

func recorded(action string) bool {
	switch action {
	case "redraw", "log", "map", "items", "messages", "sights", "catalog", "monsters":
		return false
	}
	return true
}

// Records says whether the action, done now, goes in the replay
// (recorded): not the answer to a prompt opened by an action not in it
// (the list of the monsters or the catalog: the replay had the answer and
// not the list, could not answer, and the run could not be resumed;
// Muse's play, 2026-12-05).
func (g *Game) Records(action string) bool {
	if (action == "choose" || action == "cancel" || action == "back") && g.Prompt != nil && g.Prompt.unrecorded {
		return false
	}
	return recorded(action)
}

// revision is the VCS revision of the binary, if it was built with one.
func revision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return ""
}

// ReadReplay reads the replay file path.
func ReadReplay(path string) (*Replay, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rp, err := ParseReplay(f)
	if err != nil {
		return nil, fmt.Errorf("%s:%w", path, err)
	}
	return rp, nil
}

// ParseReplay reads a replay. Its errors begin with the line number.
func ParseReplay(r io.Reader) (*Replay, error) {
	p := &replayParser{rp: &Replay{}, header: true}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	n := 0
	for sc.Scan() {
		n++
		var err error
		if p.header {
			err = p.headerLine(sc.Text())
		} else {
			err = p.bodyLine(sc.Text(), n)
		}
		if err != nil {
			return nil, fmt.Errorf("%d: %w", n, err)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%d: %w", n, err)
	}
	rp := p.rp
	if p.header {
		return nil, fmt.Errorf("%d: no \"---\" after the header", n)
	}
	if rp.Format != ReplayFormat {
		return nil, fmt.Errorf("1: format %d, want %d", rp.Format, ReplayFormat)
	}
	if rp.Dungeon == "" || rp.Seed == "" {
		return nil, fmt.Errorf("1: no dungeon or seed in the header")
	}
	return rp, nil
}

// replayParser is ParseReplay reading: the replay so far, whether in its
// header still, and the problem of the header (made at its end, of its
// set, name and text).
type replayParser struct {
	rp                                   *Replay
	header                               bool
	problemSet, problemName, problemText string
}

// headerLine reads a line of the header: "---" ends it.
func (p *replayParser) headerLine(line string) error {
	switch {
	case line == "---":
		p.header = false
		if p.problemText != "" {
			pr, err := parseProblem(p.problemSet, p.problemName, p.problemText)
			if err != nil {
				return fmt.Errorf("problem: %w", err)
			}
			p.rp.Problem = pr
		}
	case line == "" || strings.HasPrefix(line, "#"):
	default:
		key, value, _ := strings.Cut(line, "\t")
		return p.headerField(key, value)
	}
	return nil
}

// headerField reads the field key of the header (unknown keys are left
// alone).
func (p *replayParser) headerField(key, value string) error {
	rp := p.rp
	switch key {
	case "format":
		f, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("format: %w", err)
		}
		rp.Format = f
	case "dungeon":
		rp.Dungeon = value
	case "hash":
		rp.Hash = value
	case "seed":
		rp.Seed = value
	case "started":
		// Only for information: a bad time is no error.
		rp.Started, _ = time.Parse(time.RFC3339, value)
	case "version":
		rp.Version = value
	case "revision":
		rp.Revision = value
	case "debug":
		rp.Debug = value == "1"
	case "problem":
		f := strings.Split(value, "\t")
		if len(f) != 2 {
			return fmt.Errorf("problem: want the set and the name")
		}
		p.problemSet, p.problemName = f[0], f[1]
	case "problem_text":
		text, err := strconv.Unquote(value)
		if err != nil {
			return fmt.Errorf("problem_text: %w", err)
		}
		p.problemText = text
	case "course":
		id, quoted, ok := strings.Cut(value, "\t")
		if !ok {
			return fmt.Errorf("course: want its ID and its text")
		}
		text, err := strconv.Unquote(quoted)
		if err != nil {
			return fmt.Errorf("course: %w", err)
		}
		rp.CourseID, rp.CourseText = id, text
	case "challenge":
		f := strings.Split(value, "\t")
		if len(f) != 3 {
			return fmt.Errorf("challenge: want ID, name and rules")
		}
		c, err := NewChallenge(f[0], f[1], f[2])
		if err != nil {
			return fmt.Errorf("challenge: %w", err)
		}
		rp.Challenge = c
	case "continued":
		c, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("continued: %w", err)
		}
		rp.Continued = c
	case "retry":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("retry: %w", err)
		}
		rp.Retry = n
	}
	return nil
}

// bodyLine reads the line n after the header: an event ("# "), of the
// run before any action or of the last action, or an action.
func (p *replayParser) bodyLine(line string, n int) error {
	rp := p.rp
	if e, ok := strings.CutPrefix(line, "# "); ok {
		if len(rp.Actions) == 0 {
			rp.Events = append(rp.Events, e)
		} else {
			a := &rp.Actions[len(rp.Actions)-1]
			a.Events = append(a.Events, e)
		}
		return nil
	}
	if line == "" || strings.HasPrefix(line, "#") {
		return nil
	}
	fields := strings.Split(line, "\t")
	if len(fields) < 2 {
		return fmt.Errorf("an action expected: %q", line)
	}
	ms, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return fmt.Errorf("the time of an action: %w", err)
	}
	args := fields[2:]
	for i, a := range args {
		if args[i], err = unquoteArg(a); err != nil {
			return err
		}
	}
	rp.Actions = append(rp.Actions, ReplayAction{
		Time: time.Duration(ms) * time.Millisecond, Action: fields[1], Args: args, Line: n,
	})
	return nil
}

// Suspended says whether the run of the replay was suspended (or cut
// short), not over: whether it can be resumed. Only replaying it tells
// whether it is over, so it returns the game replayed too.
func (rp *Replay) Suspended(d *Dungeon) (bool, *Game, error) {
	g, err := rp.Play(d, len(rp.Actions))
	if err != nil {
		return false, nil, err
	}
	return g.Over == "", g, nil
}

// ErrReplayMismatch says that a replay does not replay the same with this
// version of the game or of the dungeon.
var ErrReplayMismatch = errors.New("the replay does not replay the same with this version")

// NewReplayGame starts the run of the replay: the game before its first
// action.
func (rp *Replay) NewReplayGame(d *Dungeon) (*Game, error) {
	if d.ID != rp.Dungeon {
		return nil, fmt.Errorf("the replay is of the dungeon %q, not %q", rp.Dungeon, d.ID)
	}
	if rp.CourseText != "" {
		// (The course as it was: the file may change.)
		c, err := ParseCourse(d, rp.CourseID, rp.CourseText)
		if err != nil {
			return nil, fmt.Errorf("course %s: %w", rp.CourseID, err)
		}
		d = d.WithCourse(c)
	}
	if d.Hash != rp.Hash {
		return nil, fmt.Errorf("%w: the dungeon %q has changed (hash %s, the replay's %s)",
			ErrReplayMismatch, d.ID, d.Hash, rp.Hash)
	}
	var g *Game
	if rp.Problem != nil {
		var err error
		if g, err = NewProblemGame(d, rp.Problem); err != nil {
			return nil, err
		}
	} else {
		g = NewGame(d, rp.Seed)
	}
	g.DebugMode = rp.Debug
	g.Continued = rp.Continued > 0
	g.Retry = rp.Retry
	if rp.Challenge != nil {
		if err := g.takeChallenge(rp.Challenge); err != nil {
			return nil, err
		}
	}
	if err := g.checkEvents(0, rp.Events, g.takeEvents()); err != nil {
		return nil, err
	}
	return g, nil
}

// Play replays the first n actions of rp in the dungeon d, checking that
// they make the same events, and returns the game after them.
func (rp *Replay) Play(d *Dungeon, n int) (*Game, error) {
	g, err := rp.NewReplayGame(d)
	if err != nil {
		return nil, err
	}
	for _, a := range rp.Actions[:n] {
		if err := g.replayAction(a); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// replayAction does the action a of a replay, and checks its events.
func (g *Game) replayAction(a ReplayAction) error {
	_, err := g.replayEvents(a)
	return err
}

// replayEvents is replayAction, returning the events of the action
// (none for a suspend, a reseed, or an answer to a list left out).
func (g *Game) replayEvents(a ReplayAction) ([]string, error) {
	switch a.Action {
	case replaySuspend:
		return nil, nil
	case replayReseed:
		if len(a.Args) != 1 {
			return nil, fmt.Errorf("%w: line %d: reseed takes a seed", ErrReplayMismatch, a.Line)
		}
		g.Reseed(a.Args[0])
		return nil, nil
	}
	if (a.Action == "choose" || a.Action == "cancel" || a.Action == "back") && g.Prompt == nil {
		// The answer to a list not in the replay (Game.Records): the
		// replays made before it was left out have it, and nothing to
		// answer.
		return nil, nil
	}
	if err := g.Do(a.Action, a.Args); err != nil {
		return nil, fmt.Errorf("%w: line %d: %v", ErrReplayMismatch, a.Line, err)
	}
	g.Played, g.Started = a.Time, time.Now()
	if g.Over != "" {
		g.Ended = g.Started
	}
	events := g.takeEvents()
	return events, g.checkEvents(a.Line, a.Events, events)
}

// checkEvents says whether the events recorded at the line are those
// replaying made, as written (publicEvents), or as they were written
// before (the IDs of the items).
func (g *Game) checkEvents(line int, recorded, made []string) error {
	want := strings.Join(checked(recorded), "\n")
	// (The replays of 2026-12-05 named the items only, and not those of
	// revive; the ones before them, nothing: they replay still.)
	for _, events := range [][]string{g.publicEvents(made), g.publicItems(made), made} {
		if want == strings.Join(checked(events), "\n") {
			return nil
		}
	}
	// (Named as the replays write them now, not by the IDs.)
	return fmt.Errorf("%w: line %d: events %q, replaying makes %q", ErrReplayMismatch, line, recorded, g.publicEvents(made))
}

// itemEvents are the events of an item kind (its ID), written in a replay
// by the name the player knows it by (publicEvents).
var itemEvents = []string{"pickup", "use", "swallowed", "identify", "forget", "revive"}

// monsterEvents are the events of a monster kind (its ID, the last
// field), written in a replay by its name (publicEvents).
var monsterEvents = []string{"hurt", "afflicted", "starved", "webbed", "forgetting", "mimic", "kill", "strip",
	"part", "cursed", "stolen", "ruined", "rusted", "warped", "cracked"}

// publicEvents are events as a replay has them: an item by the name the
// player knows its kind by now, not its ID, which tells what an item not
// identified is (Shougo 2026-12-05, after Muse's play: the replays are
// shared), and a monster by its name, to read alike (Shougo, the same
// day). The game keeps the IDs (BotRun counts them).
func (g *Game) publicEvents(events []string) []string {
	return g.public(events, itemEvents, true)
}

// publicItems are the events as the replays of 2026-12-05 had them: the
// items by name but for revive, the monsters by ID.
func (g *Game) publicItems(events []string) []string {
	return g.public(events, slices.DeleteFunc(slices.Clone(itemEvents), func(e string) bool { return e == "revive" }), false)
}

func (g *Game) public(events, items []string, monsters bool) []string {
	out := make([]string, len(events))
	for i, e := range events {
		f := strings.Fields(e)
		switch {
		case len(f) == 3 && slices.Contains(items, f[1]):
			e = f[0] + " " + f[1] + " " + g.kindName(f[2])
		case monsters && len(f) >= 3 && slices.Contains(monsterEvents, f[1]):
			// (A trap that hurts has its name there already.)
			if def := g.Dungeon.Monster(f[len(f)-1]); def != nil {
				f[len(f)-1] = def.Name
				e = strings.Join(f, " ")
			}
		}
		out[i] = e
	}
	return out
}

// kindName is the name the player knows the item kind id by: its fake
// name until it is identified (without a name the player gave it).
func (g *Game) kindName(id string) string {
	def := g.Dungeon.Item(id)
	if def == nil {
		return id
	}
	if g.identified[id] || g.fakeNames[id] == "" {
		return def.Name
	}
	return g.fakeNames[id]
}

// uncheckedEvents are the events not checked against replaying: added
// after replays were made, which have none of them (a suspended run
// resumes still).
var uncheckedEvents = []string{"gear"}

// checked is events but the unchecked ones.
func checked(events []string) []string {
	var out []string
	for _, e := range events {
		f := strings.Fields(e)
		if len(f) < 2 || !slices.Contains(uncheckedEvents, f[1]) {
			out = append(out, e)
		}
	}
	return out
}

// gearEvent records the player on arriving on a floor: the level, HP,
// attack and defense, and the weapon and the shield worn (its name as the
// player knows it, strength, upgrade, ? until known, and seals, or "-"):
//
//	12 gear level=8 hp=40/52 attack=17 defense=6 weapon=刀,12,+3,2 shield=-
//
// So the gear along a run reads from its replay without replaying it,
// when the data of the dungeon has changed since (the strengths are
// those of the data then).
func (g *Game) gearEvent() {
	worn := func(c Category) string {
		it := g.equipped(c)
		if it == nil {
			return "-"
		}
		upgrade := "?"
		if it.Known {
			upgrade = fmt.Sprintf("%+d", it.Upgrade)
		}
		return fmt.Sprintf("%s,%d,%s,%d", g.kindName(it.Def.ID), it.Strength(), upgrade, len(it.Seals))
	}
	g.event("gear level=%d hp=%d/%d attack=%d defense=%d weapon=%s shield=%s",
		g.PlayerLevel, g.HP, g.MaxHP, g.Attack(), g.Defense(), worn(CategoryWeapon), worn(CategoryShield))
}

// Recorder writes the replay file of a run as it goes.
type Recorder struct {
	Path string
	f    *os.File
}

// NewRecorder starts the replay file path (made anew) of the game g, just
// started.
func NewRecorder(path string, g *Game) (*Recorder, error) {
	return newRecorder(path, g, nil)
}

// newRecorder is NewRecorder; with from, g goes on from the run of the
// replay from (its actions all done: Continue), which the file starts
// with.
func newRecorder(path string, g *Game, from *Replay) (*Recorder, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	r := &Recorder{Path: path, f: f}
	var b strings.Builder
	writeReplayHeader(&b, g, from)
	if from != nil {
		// The run it goes on from, to replay it whole.
		writeEvents(&b, from.Events)
		for _, a := range from.Actions {
			writeAction(&b, a.Time, a.Action, a.Args, a.Events)
		}
	} else {
		writeEvents(&b, g.publicEvents(g.takeEvents()))
	}
	if err := r.write(b.String()); err != nil {
		f.Close()
		return nil, err
	}
	return r, nil
}

// writeReplayHeader writes the header of the replay file of the game g
// (going on from the replay from, if not nil), to its "---".
func writeReplayHeader(b *strings.Builder, g *Game, from *Replay) {
	fmt.Fprintf(b, "# goda-rogue replay\n")
	fmt.Fprintf(b, "format\t%d\n", ReplayFormat)
	fmt.Fprintf(b, "dungeon\t%s\n", g.Dungeon.ID)
	fmt.Fprintf(b, "hash\t%s\n", g.Dungeon.Hash)
	fmt.Fprintf(b, "seed\t%s\n", g.Seed)
	fmt.Fprintf(b, "started\t%s\n", g.Started.Format(time.RFC3339))
	fmt.Fprintf(b, "version\t%s\n", Version())
	if rev := revision(); rev != "" {
		fmt.Fprintf(b, "revision\t%s\n", rev)
	}
	if g.DebugMode {
		b.WriteString("debug\t1\n")
	}
	if c := g.Dungeon.course; c != nil {
		fmt.Fprintf(b, "course\t%s\n", quoteCourse(c))
	}
	if c := g.Challenge; c != nil {
		fmt.Fprintf(b, "challenge\t%s\t%s\t%s\n", cell(c.ID), cell(c.Name), cell(c.Spec))
	}
	if p := g.Problem; p != nil {
		// (The problem as it was: the file may change.)
		fmt.Fprintf(b, "problem\t%s\t%s\n", cell(p.Set), cell(p.Name))
		fmt.Fprintf(b, "problem_text\t%s\n", strconv.Quote(p.Text))
	}
	if from != nil {
		fmt.Fprintf(b, "continued\t%d\n", len(from.Actions))
	}
	if g.Retry > 0 {
		fmt.Fprintf(b, "retry\t%d\n", g.Retry)
	}
	b.WriteString("---\n")
}

// AppendRecorder goes on writing the replay file path (a resumed run).
func AppendRecorder(path string) (*Recorder, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return nil, err
	}
	return &Recorder{Path: path, f: f}, nil
}

// Action writes the action done at the play time t, and its events.
func (r *Recorder) Action(t time.Duration, action string, args []string, events []string) error {
	var b strings.Builder
	writeAction(&b, t, action, args, events)
	return r.write(b.String())
}

// writeAction writes the line of an action, and its events.
func writeAction(b *strings.Builder, t time.Duration, action string, args []string, events []string) {
	b.WriteString(strconv.FormatInt(t.Milliseconds(), 10))
	for _, s := range append([]string{action}, args...) {
		b.WriteString("\t" + quoteArg(s))
	}
	b.WriteString("\n")
	writeEvents(b, events)
}

// Close closes the file.
func (r *Recorder) Close() error { return r.f.Close() }

func (r *Recorder) write(s string) error {
	_, err := r.f.WriteString(s)
	return err
}

func writeEvents(b *strings.Builder, events []string) {
	for _, e := range events {
		b.WriteString("# " + e + "\n")
	}
}

// quoteArg is an argument of an action in a replay file: as it is, but
// quoted as a Go string if it has a tab or a line break (the text of a
// state file, debug state), or begins with a quote.
func quoteArg(s string) string {
	if strings.ContainsAny(s, "\t\n\r") || strings.HasPrefix(s, `"`) {
		return strconv.Quote(s)
	}
	return s
}

// unquoteArg reads an argument quoted by quoteArg.
func unquoteArg(s string) (string, error) {
	if !strings.HasPrefix(s, `"`) {
		return s, nil
	}
	return strconv.Unquote(s)
}
