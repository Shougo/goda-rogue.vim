// Package rogue is goda-rogue.vim: a roguelike in Vim and
// Neovim, whose map is drawn with full-width characters (enemies are
// kanji, their rank is their color).
//
// The Go side owns the whole game; the Vim script sends the actions and
// shows the screens Render returns.
package rogue

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Shougo/goda.vim/sdk"
)

// PluginName is the name of the plugin: goda#request('rogue', ...).
const PluginName = "rogue"

// ScriptVersion is the version of the Vim script (autoload/goda_rogue.vim)
// this binary goes with (sdk.ScriptVersioner): goda.vim refuses a binary of
// another one and builds it again. An update builds the binary again anyway
// (goda#outdated() of goda.vim), so bump it with s:version there only when
// an older binary would go wrong without saying so: a request or a function
// of the Vim script whose arguments or results changed, or a function
// removed. A new method needs no bump: an older binary says "unknown
// method".
const ScriptVersion = 8

// Plugin serves the game.
type Plugin struct {
	mu   sync.Mutex
	game *Game
	// rec writes the replay file of the game, if it has one.
	rec *Recorder
	// watching is the replay or the bot being watched, if any (then game
	// is its run).
	watching *watch
	// asking says whether the game, over, is asking what to do next
	// (overPrompt).
	asking bool
	// driver is the bot playing the player's run, if one does (drive).
	driver *Bot
	// menu is the menus before a run being shown, if any (menu.go).
	menu *menu

	// The clock (clock.go): its generation (a stop makes it old), whether
	// it goes, its Vim and interval (to go again after a pause), and the
	// size of the window its screens are for.
	clockGen int
	ticking  bool
	host     sdk.Host
	interval time.Duration
	size     Size
	// serial numbers the screens of what is watched or driven.
	serial int
}

// The choices at the end of a run (overPrompt), and what the Vim script
// does for them (Screen.Next).
var overChoices = []string{phrase("同じダンジョンに再挑戦する"), phrase("同じシードでもう一度"), phrase("ダンジョンを選ぶ"), phrase("結果を見る")}

const (
	nextRetry    = "retry"
	nextDungeons = "dungeons"
)

// overAction is an action on a run that is over: the keys that would act
// in the dungeon ask what to do next, and the answer goes to the Vim
// script, which starts the next run. It says whether it took the action.
func (p *Plugin) overAction(action string, args []string, s *Screen) bool {
	switch action {
	case "redraw", "log", "map", "items":
		// Keep asking over a redraw.
		if !p.asking || action != "redraw" {
			p.asking = false
			return false
		}
	case "cancel":
		p.asking = false
	case "choose":
		if !p.asking || len(args) != 1 {
			p.asking = false
			break
		}
		p.asking = false
		switch args[0] {
		case "0":
			s.Next, s.Dungeon = nextRetry, p.game.Dungeon.ID
		case "1":
			// The same floors again, to play them another way.
			s.Next, s.Dungeon, s.Seed = nextRetry, p.game.Dungeon.ID, p.game.Seed
		case "2":
			s.Next = nextDungeons
		}
	default:
		p.asking = true
	}
	if p.asking {
		s.Prompt = &Prompt{Title: trf("冒険は終わった（%s）", p.game.OverText()), Choices: overChoices}
	}
	return true
}

// watch is a replay being watched: its run is after next actions. Or it
// is a bot playing, to be watched (replay is nil): next is how many
// actions it made.
type watch struct {
	replay *Replay
	next   int
	bot    *Bot
}

// ContinueOptions are the options of a run that goes on from another
// (Continue).
type ContinueOptions struct {
	// From is the path of the replay file of the run to go on from.
	From string `json:"from"`
	// Turn is the turn to go on from (the last action done by then); 0
	// for its end.
	Turn int `json:"turn"`
	// Replay and Keep are as in StartOptions.
	Replay string `json:"replay"`
	Keep   int    `json:"keep"`
}

// BotOptions are the options of a run a bot plays, to be watched.
type BotOptions struct {
	// Dungeon and Seed are as in StartOptions.
	Dungeon string `json:"dungeon"`
	Seed    string `json:"seed"`
	// Style is how the bot plays (BotStyles); empty for careful.
	Style string `json:"style"`
	// Replay is the path of the replay file to write the run to (made
	// anew); empty for none.
	Replay string `json:"replay"`
	// Keep is how many replays of the runs of bots before are kept, in
	// the directory keptBots beside the file; 0 for none.
	Keep int `json:"keep"`
}

// botShortNames are the styles of the bots in a word.
var botShortNames = map[BotStyle]string{BotCareful: phrase("慎重"), BotReckless: phrase("速攻")}

// botNames are the styles of the bots, as the menu shows them.
var botNames = map[BotStyle]string{
	BotCareful:  "慎重な Bot（探索し、休み、危ないときは降りる）",
	BotReckless: "速攻の Bot（階段を見つけたらすぐ降りる）",
}

// New returns the plugin, with no game yet.
func New() *Plugin { return &Plugin{} }

// Name implements sdk.Plugin.
func (*Plugin) Name() string { return PluginName }

// ScriptVersion implements sdk.ScriptVersioner.
func (*Plugin) ScriptVersion() int { return ScriptVersion }

// DefaultDungeon is the dungeon of goda_rogue#start() without one.
const DefaultDungeon = "cave"

// StartOptions are the options of a new game.
type StartOptions struct {
	// Dungeon is the ID of the dungeon. Empty for the built-in one
	// (DefaultDungeon).
	Dungeon string `json:"dungeon"`
	// Seed makes the floors: the same seed, the same floors. Empty for a
	// random one.
	Seed string `json:"seed"`
	// Replay is the path of the replay file to write the run to (made
	// anew); empty for none.
	Replay string `json:"replay"`
	// Debug enables the debug mode (debug.go).
	Debug bool `json:"debug"`
	// State is the text of a state file (debugstate.go) to start from:
	// the run is in the debug mode, in the dungeon the file names (but
	// for Dungeon).
	State string `json:"state"`
	// Challenge is the ID of the challenge of the run (縛り), of the
	// dungeon's (goda_rogue#dungeons() "challenges"); empty for none.
	Challenge string `json:"challenge"`
	// ChallengeNumber is the number the challenge asks (? in its
	// rules), if it does.
	ChallengeNumber int `json:"challenge_number"`
	// Problem is the ID of a problem to solve (goda_rogue#problems()),
	// set/name; its dungeon is the problem's.
	Problem string `json:"problem"`
	// Keep is how many replays of the runs before are kept, when the
	// replay file is made anew (keepReplay); 0 for none.
	Keep int `json:"keep"`
}

// LastRun says what the replay file of the last run holds.
type LastRun struct {
	// State is "none" (no file), "playing" (the run being played),
	// "suspended" (it can be resumed: suspended, or left without
	// suspending), "over" or "broken" (it cannot be resumed: Error says
	// why).
	State string `json:"state"`
	Error string `json:"error,omitempty"`
	// Reason is why it cannot be resumed, short, for the player (Error
	// is for a bug report: the player saw it cut off in the prompt).
	Reason string `json:"reason,omitempty"`
	// (Not omitted when zero: a run left at turn 0 has turn 0, which
	// the Vim script shows.)
	Dungeon string `json:"dungeon"`
	Name    string `json:"name"`
	Depth   int    `json:"depth"`
	Turn    int    `json:"turn"`
	Time    string `json:"time"`
}

// The reasons a run cannot be resumed (LastRun.Reason).
const (
	reasonUpdated   = "ゲームが更新された"
	reasonNoDungeon = "ダンジョンがない"
	// (A user's dungeon: one that its maker broke, or changed.)
	reasonBadDungeon     = "ダンジョンが読み込めない"
	reasonChangedDungeon = "ダンジョンが変わった"
	reasonUnreadable     = "リプレイが読めない"
)

// userDungeonDir is the directory of the user's dungeons (dungeons in the
// data directory: Setup).
var userDungeonDir string

// loadDungeon loads the dungeon id, of the binary or of the user, with
// the user's challenges (challenges.txt by the directory of the user's
// dungeons) after its own.
func loadDungeon(id string) (*Dungeon, error) {
	d, err := Load(id, userDungeonDir)
	if err != nil || userDungeonDir == "" {
		return d, err
	}
	cs, err := UserChallenges(filepath.Join(filepath.Dir(userDungeonDir), "challenges.txt"))
	if err != nil {
		return nil, err
	}
	d.Challenges = append(slices.Clone(d.Challenges), cs...)
	return d, nil
}

// allDungeons returns the IDs of the dungeons of the binary, then those
// of the user.
func allDungeons() []string {
	return append(BuiltinDungeons(), UserDungeons(userDungeonDir)...)
}

// challengeList is the challenges of d, for goda_rogue#dungeons().
func challengeList(d *Dungeon) []map[string]any {
	list := []map[string]any{}
	for _, c := range d.Challenges {
		list = append(list, map[string]any{"id": c.ID, "name": c.Name, "description": tr(c.Description), "ask": string(c.Ask)})
	}
	return list
}

// lastRun reads the replay file path.
// lastRun is what the replay file path of the last run holds; the run
// being played says so (starting another is asked for, not resuming it).
func (p *Plugin) lastRun(path string) LastRun {
	if p.rec != nil && samePath(p.rec.Path, path) && p.game.Over == "" {
		return LastRun{State: "playing"}
	}
	return lastRun(path)
}

// menuReply is r, the menus left once there is nothing more to ask.
func (p *Plugin) menuReply(r MenuReply) MenuReply {
	if r.Prompt == nil && r.Call != menuSaveReplay {
		p.menu = nil
	}
	return r
}

func lastRun(path string) LastRun {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return LastRun{State: "none"}
	}
	rp, err := ReadReplay(path)
	if err != nil {
		return LastRun{State: "broken", Error: err.Error(), Reason: reasonUnreadable}
	}
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		// (Named by its ID: a user's dungeon removed has no name now.)
		reason := reasonBadDungeon
		if errors.Is(err, ErrNoDungeon) {
			reason = reasonNoDungeon
		}
		return LastRun{State: "broken", Error: fmt.Sprintf("dungeon %q: %v", rp.Dungeon, err),
			Reason: reason, Dungeon: rp.Dungeon, Name: rp.Dungeon}
	}
	suspended, g, err := rp.Suspended(d)
	if err != nil {
		reason := reasonUnreadable
		if errors.Is(err, ErrReplayMismatch) {
			reason = reasonUpdated
			if strings.HasPrefix(d.ID, UserPrefix) {
				reason = reasonChangedDungeon
			}
		}
		return LastRun{State: "broken", Error: err.Error(), Reason: reason, Dungeon: d.ID, Name: d.Name}
	}
	r := LastRun{State: "over", Dungeon: d.ID, Name: d.Name, Depth: g.Depth, Turn: g.Turn, Time: playTime(g.PlayTime())}
	if suspended {
		r.State = "suspended"
	}
	return r
}

// replayGame replays the replay file path to its end, and returns it and
// its game.
func replayGame(path string) (*Replay, *Game, error) {
	rp, err := ReadReplay(path)
	if err != nil {
		return nil, nil, err
	}
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		return nil, nil, fmt.Errorf("dungeon %q: %w", rp.Dungeon, err)
	}
	g, err := rp.Play(d, len(rp.Actions))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	return rp, g, nil
}

// samePath says whether the paths a and b name the same file: the same
// string, or two names of one file. On Windows the same path may come
// in a short (8.3) and a long form (expand() in Vim gives the long one
// once the directory exists), or with other slashes.
func samePath(a, b string) bool {
	if a == b {
		return true
	}
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && os.SameFile(fa, fb)
}

// stop ends the game being played or watched.
func (p *Plugin) stop() {
	if p.rec != nil {
		p.rec.Close()
		p.rec = nil
	}
	p.game, p.watching, p.asking, p.driver = nil, nil, false, nil
	p.stopClock()
}

// drive lets a bot of the style play the run on (Shougo 2026-11-30: a
// player may hand the run over and take it back at any time), or the
// player take it back (style ""). The replay marks where (actionBot,
// actionHuman).
func (p *Plugin) drive(style string) error {
	if p.game == nil || p.watching != nil {
		return fmt.Errorf("drive: no run being played")
	}
	if style == "" {
		if p.driver == nil {
			return nil
		}
		p.driver = nil
		p.stopClock()
		return p.do(actionHuman, nil)
	}
	s, ok := BotStyles[style]
	if !ok {
		return fmt.Errorf("drive: unknown style %q", style)
	}
	if p.game.Over != "" {
		return fmt.Errorf("drive: the run is over")
	}
	if err := p.do(actionBot, []string{style}); err != nil {
		return err
	}
	p.driver = NewBot(s, rand.Uint64())
	return nil
}

// driveScreen is the screen of the run, and under it, while a bot plays
// it, which.
func (p *Plugin) driveScreen(size Size) Screen {
	p.size = size
	p.serial++
	if p.driver == nil {
		s := p.game.Render(size)
		s.Serial = p.serial
		return s
	}
	s := p.game.Render(Size{size.Width, size.Height - 1})
	s.Serial = p.serial
	s.Prompt = nil
	s.Lines = append(s.Lines, fmt.Sprintf("Bot（%s）が遊んでいる  %d 手", botShortNames[p.driver.Style], p.driver.steps))
	return s
}

// driveStep lets the bot that plays the run make n more actions (to the
// end of the run for n < 0), as botStep; it says whether the bot is done
// (the run over: the player has it back).
func (p *Plugin) driveStep(n int) (bool, error) {
	for ; n != 0 && p.driver != nil; n-- {
		for {
			action, args := p.driver.Next(p.game)
			if err := p.do(action, args); err != nil {
				p.driver = nil
				return true, err
			}
			if p.game == nil {
				// A bug stopped it (do).
				return true, fmt.Errorf("drive: the run stopped")
			}
			if p.game.Prompt == nil || p.game.Over != "" {
				break
			}
		}
		if p.game.Over != "" {
			p.driver = nil
			break
		}
		p.driver.steps++
	}
	return p.driver == nil, nil
}

// do runs an action of the game, and writes it to the replay file.
func (p *Plugin) do(action string, args []string) (err error) {
	g := p.game
	defer func() {
		// A bug: keep the replay, which reproduces it.
		if r := recover(); r != nil {
			err = fmt.Errorf("a bug of goda-rogue: %v", r)
			if p.rec != nil {
				err = fmt.Errorf("%w (its replay: %s)", err, p.rec.Path)
			}
			p.stop()
		}
	}()
	over := g.Over != ""
	if err := g.Do(action, args); err != nil {
		return err
	}
	events := g.takeEvents()
	if p.rec == nil || over || !recorded(action) {
		return nil
	}
	if err := p.rec.Action(g.PlayTime(), action, args, events); err != nil {
		return fmt.Errorf("replay %s: %w", p.rec.Path, err)
	}
	if g.Over != "" && g.Problem != nil {
		// A problem: problems.tsv, not the records.
		path := filepath.Join(filepath.Dir(p.rec.Path), problemsFile)
		if err := appendProblemRecord(path, g); err != nil {
			return fmt.Errorf("problems %s: %w", path, err)
		}
	} else if g.Over != "" {
		// The run has just ended: its record.
		path := filepath.Join(filepath.Dir(p.rec.Path), recordsFile)
		if err := appendRecord(path, recordOf(g)); err != nil {
			return fmt.Errorf("records %s: %w", path, err)
		}
	}
	return nil
}

// newEnemy says whether the player sees an enemy now that it did not
// see among seen.
func newEnemy(g *Game, seen []*Monster) bool {
	for _, m := range g.visibleEnemies() {
		if !slices.Contains(seen, m) {
			return true
		}
	}
	return false
}

// suspend writes that the run is suspended, and ends it.
func (p *Plugin) suspend() error {
	if p.rec == nil {
		return fmt.Errorf("suspend: the run has no replay file")
	}
	if p.game.Over != "" {
		return fmt.Errorf("suspend: the run is over")
	}
	err := p.rec.Action(p.game.PlayTime(), replaySuspend, nil, nil)
	p.stop()
	return err
}

// step watches n more actions of the replay (all of them for n < 0); it
// says whether the replay is over.
func (p *Plugin) step(n int) (bool, error) {
	w := p.watching
	if w.bot != nil {
		return p.botStep(n)
	}
	for ; n != 0 && w.next < len(w.replay.Actions); n-- {
		a := w.replay.Actions[w.next]
		w.next++
		if a.Action == replaySuspend {
			continue
		}
		if err := p.game.replayAction(a); err != nil {
			return true, err
		}
	}
	return w.next >= len(w.replay.Actions), nil
}

// botStep lets the bot watched make n more actions (to the end of its run
// for n < 0); it says whether the run is over. The answers to the prompts
// the bot opens go with the action that opened them: one step is one
// thing done.
func (p *Plugin) botStep(n int) (over bool, err error) {
	w, g := p.watching, p.game
	defer func() {
		if r := recover(); r != nil {
			over, err = true, fmt.Errorf("a bug of goda-rogue: %v (%s, seed %s, after %d actions of the %s bot)",
				r, g.Dungeon.ID, g.Seed, w.next, w.bot.Style)
			if p.rec != nil {
				err = fmt.Errorf("%w (its replay: %s)", err, p.rec.Path)
			}
			p.stop()
		}
	}()
	for ; n != 0 && g.Over == ""; n-- {
		for {
			action, args := w.bot.Next(g)
			if err := g.Do(action, args); err != nil {
				return true, err
			}
			events := g.takeEvents()
			if p.rec != nil && recorded(action) {
				if err := p.rec.Action(g.PlayTime(), action, args, events); err != nil {
					return true, fmt.Errorf("replay %s: %w", p.rec.Path, err)
				}
			}
			if g.Prompt == nil || g.Over != "" {
				break
			}
		}
		w.next++
	}
	return g.Over != "", nil
}

// watchScreen is the screen of the replay or of the bot watched: no
// prompt to answer, and how far it is under it.
func (p *Plugin) watchScreen(size Size) Screen {
	p.size = size
	p.serial++
	s := p.game.Render(Size{size.Width, size.Height - 1})
	s.Serial = p.serial
	s.Prompt = nil
	w := p.watching
	if w.bot != nil {
		s.Lines = append(s.Lines, fmt.Sprintf("Bot（%s）  %d 手", w.bot.Style, w.next))
		return s
	}
	s.Lines = append(s.Lines, fmt.Sprintf("リプレイ  %d/%d", w.next, len(w.replay.Actions)))
	return s
}

// Handlers implements sdk.Plugin. A path left empty is that of the data
// directory (paths.go): the replay of the last run, say.
//
//	setup(setup): what the Vim script tells before each request (Setup).
//	paths(): the paths of the data directory the Vim script shows.
//	start(options, size): start a new game, and return its Screen.
//	dungeons(): the dungeons there are: id, name, description, floors.
//	do(action, args, size): run an action of the game, and return the
//	Screen after it. "suspend" suspends the run, and returns nothing.
//	last([path]): what the replay file path of the last run holds
//	(LastRun).
//	save_replay(src, [name]): copy the replay file src into the replays
//	as name (files.go), and return its path.
//	states(), read_state(name), dump_state([name]): the names of the
//	state files, the text of one, and the scene of the run written as
//	one (its path).
//	highlights(background): the Ex commands that define the highlight
//	groups for the 'background' (highlight.go).
//	play(ms): play what is watched, or the bot playing the run, by
//	itself, an action every ms milliseconds (clock.go): the screens go
//	to goda_rogue#_draw().
//	pause(): pause the clock, or play again; returns whether it plays.
//	halt(): stop the clock (the player takes a run driven back).
//	bot_play(style, ms, size): hand the run to a bot of the style, which
//	plays on by itself, or take it back from it; returns the Screen.
//	tr(text): text (Japanese) in the language of the messages.
//	menu(options): start the menus before a run (MenuOptions), and
//	return what to do (MenuReply).
//	menu_answer(answer): answer the prompt of the menus (a choice from 1,
//	a text, v:null, or true after save_replay), and return what to do
//	next.
//	resume(path, size): resume the suspended run of the replay file
//	path, and return its Screen.
//	watch(path, size): watch the replay file path from its start, and
//	return the Screen.
//	bot(options, size): start a run a bot plays, to be watched, and
//	return its Screen.
//	bots(): the bots there are: style, name.
//	compare(path, style): the lines of the comparison of the replay
//	file with a bot (compare.go).
//	step(n, size): watch n more actions of the replay or of the bot (-1:
//	to the end), and return {screen, done}.
//	records([path]): the lines that show the records of the file path.
//	problems([dir]): the sets of problems, and those solved (of the data
//	directory dir).
func (p *Plugin) Handlers() map[string]sdk.Handler {
	return map[string]sdk.Handler{
		"start": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var opts StartOptions
			var size Size
			if err := sdk.DecodeArgs(params, &opts, &size); err != nil {
				return nil, err
			}
			opts.Replay = orPath(opts.Replay, lastReplayPath())
			if opts.Seed == "" {
				opts.Seed = fmt.Sprint(rand.N(100000000))
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if opts.State != "" {
				opts.Debug = true
				if opts.Dungeon == "" {
					opts.Dungeon = StateDungeon(opts.State)
				}
			}
			var problem *Problem
			if opts.Problem != "" {
				var err error
				if problem, err = FindProblem(opts.Problem, userProblemDir(userDungeonDir)); err != nil {
					return nil, err
				}
				opts.Dungeon, opts.Debug, opts.Challenge = StateDungeon(problem.Text), false, ""
			}
			if opts.Dungeon == "" {
				opts.Dungeon = DefaultDungeon
			}
			d, err := loadDungeon(opts.Dungeon)
			if err != nil {
				return nil, fmt.Errorf("dungeon %q: %w", opts.Dungeon, err)
			}
			var challenge *Challenge
			if opts.Challenge != "" {
				if challenge = d.Challenge(opts.Challenge); challenge == nil {
					return nil, fmt.Errorf("dungeon %q: no challenge %q", d.ID, opts.Challenge)
				}
				if challenge, err = challenge.WithNumber(opts.ChallengeNumber); err != nil {
					return nil, err
				}
				if err := challenge.checkFor(d); err != nil {
					return nil, err
				}
			}
			var g *Game
			if problem != nil {
				if g, err = NewProblemGame(d, problem); err != nil {
					return nil, err
				}
			}
			p.stop()
			if g == nil {
				g = NewGame(d, opts.Seed)
			}
			g.DebugMode = opts.Debug
			if challenge != nil {
				g.sayf("縛り：%s。", challenge.Name)
				if err := g.takeChallenge(challenge); err != nil {
					return nil, err
				}
			}
			if opts.Replay != "" {
				if err := keepReplay(opts.Replay, opts.Keep); err != nil {
					return nil, fmt.Errorf("keep the last replay: %w", err)
				}
				rec, err := NewRecorder(opts.Replay, g)
				if err != nil {
					return nil, fmt.Errorf("replay: %w", err)
				}
				p.rec = rec
			}
			p.game = g
			if opts.State != "" {
				if err := p.do("debug", []string{debugState, opts.State}); err != nil {
					return nil, err
				}
			}
			return sdk.Generic(g.Render(size))
		},
		"problems": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var dir string
			if err := sdk.DecodeArgs(params, sdk.Optional(&dir)); err != nil {
				return nil, err
			}
			dir = orPath(dir, dataDir)
			p.mu.Lock()
			defer p.mu.Unlock()
			sets, err := ProblemSets(userProblemDir(userDungeonDir))
			if err != nil {
				return nil, err
			}
			solved := solvedProblems(filepath.Join(dir, problemsFile))
			list := []map[string]any{}
			for _, s := range sets {
				ps := []map[string]any{}
				for _, pr := range s.Problems {
					ps = append(ps, map[string]any{
						"id": pr.ID(), "title": pr.Title, "description": tr(pr.Description),
						"goal": string(pr.Goal), "limit": pr.Limit, "solved": solved[pr.ID()],
					})
				}
				list = append(list, map[string]any{"id": s.ID, "name": s.Name, "problems": ps})
			}
			return list, nil
		},
		"problem": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.game == nil || p.game.Problem == nil {
				return "", nil
			}
			return p.game.Problem.ID(), nil
		},
		"save_replay": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var src, name string
			if err := sdk.DecodeArgs(params, &src, sdk.Optional(&name)); err != nil {
				return nil, err
			}
			return saveReplay(orPath(src, lastReplayPath()), replayDir(), name, time.Now())
		},
		"states": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			return sdk.Generic(stateNames(stateDir()))
		},
		"read_state": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var name string
			if err := sdk.DecodeArgs(params, &name); err != nil {
				return nil, err
			}
			return readState(stateDir(), name)
		},
		"dump_state": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var name string
			if err := sdk.DecodeArgs(params, sdk.Optional(&name)); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.game == nil {
				return nil, fmt.Errorf("no game: start one with goda_rogue#start()")
			}
			return writeState(stateDir(), name, p.game.DumpState(), time.Now())
		},
		"version": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			return Version, nil
		},
		"dungeons": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var list []map[string]any
			for _, id := range allDungeons() {
				d, err := loadDungeon(id)
				if err != nil {
					if strings.HasPrefix(id, UserPrefix) {
						// (Listed, to tell what is wrong with it.)
						list = append(list, map[string]any{
							"id": id, "name": id, "description": err.Error(), "floors": 0,
							"tuning": "", "error": err.Error(),
						})
						continue
					}
					return nil, fmt.Errorf("dungeon %q: %w", id, err)
				}
				list = append(list, map[string]any{
					"id": d.ID, "name": d.Name, "description": tr(d.Description), "floors": d.Floors,
					"tuning": d.Tuning, "challenges": challengeList(d),
				})
			}
			return sdk.Generic(list)
		},
		"do": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var action string
			var args []string
			var size Size
			if err := sdk.DecodeArgs(params, &action, &args, &size); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.game == nil {
				return nil, fmt.Errorf("no game: start one with goda_rogue#start()")
			}
			if p.watching != nil {
				switch action {
				case "redraw", "map", "items", "log":
				default:
					return nil, fmt.Errorf("a replay or a bot is being watched: start a game with goda_rogue#start()")
				}
				switch action {
				case "map":
					p.game.ShowMap = !p.game.ShowMap
				case "items":
					p.game.ShowItems = !p.game.ShowItems
				}
				screen := p.watchScreen(size)
				if action == "log" {
					screen.Log = slices.Clone(p.game.Log)
				}
				return sdk.Generic(screen)
			}
			if p.driver != nil && recorded(action) {
				// Any key of the player takes the run back.
				if err := p.drive(""); err != nil {
					return nil, err
				}
			}
			if action == replaySuspend {
				return nil, p.suspend()
			}
			if p.game.Over != "" {
				screen := p.game.Render(size)
				if p.overAction(action, args, &screen) {
					return sdk.Generic(screen)
				}
			}
			seen, turn := p.game.visibleEnemies(), p.game.Turn
			if err := p.do(action, args); err != nil {
				return nil, err
			}
			if p.game == nil {
				return nil, fmt.Errorf("no game")
			}
			screen := p.game.Render(size)
			screen.Alert = p.game.Turn != turn && p.game.Over == "" && newEnemy(p.game, seen)
			if action == "log" {
				// The whole log, for the Vim script to show in a buffer.
				screen.Log = slices.Clone(p.game.Log)
			}
			return sdk.Generic(screen)
		},
		"last": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var path string
			if err := sdk.DecodeArgs(params, sdk.Optional(&path)); err != nil {
				return nil, err
			}
			path = orPath(path, lastReplayPath())
			p.mu.Lock()
			defer p.mu.Unlock()
			return sdk.Generic(p.lastRun(path))
		},
		"setup": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var s Setup
			if err := sdk.DecodeArgs(params, &s); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			s.apply()
			return nil, nil
		},
		"paths": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			return sdk.Generic(dataPaths())
		},
		"highlights": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var background string
			if err := sdk.DecodeArgs(params, &background); err != nil {
				return nil, err
			}
			return sdk.Generic(highlightCommands(background))
		},
		"tr": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var text string
			if err := sdk.DecodeArgs(params, &text); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			return tr(text), nil
		},
		"menu": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var o MenuOptions
			if err := sdk.DecodeArgs(params, &o); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			o.Replay = orPath(o.Replay, lastReplayPath())
			o.DataDir = orPath(o.DataDir, dataDir)
			m, r, err := newMenu(o, p.lastRun(o.Replay))
			p.menu = m
			if err != nil {
				p.menu = nil
				return nil, err
			}
			return sdk.Generic(p.menuReply(r))
		},
		"menu_answer": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var answer any
			if len(params) > 0 {
				answer = params[0]
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.menu == nil || p.menu.answer == nil {
				return nil, errors.New("no menu")
			}
			r, err := p.menu.answer(menuAnswer(answer))
			if err != nil {
				p.menu = nil
				return nil, err
			}
			return sdk.Generic(p.menuReply(r))
		},
		"resume": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var path string
			var size Size
			if err := sdk.DecodeArgs(params, &path, &size); err != nil {
				return nil, err
			}
			path = orPath(path, lastReplayPath())
			p.mu.Lock()
			defer p.mu.Unlock()
			p.stop()
			_, g, err := replayGame(path)
			if err != nil {
				return nil, err
			}
			if g.Over != "" {
				return nil, fmt.Errorf("resume: the run of %s is over", path)
			}
			rec, err := AppendRecorder(path)
			if err != nil {
				return nil, fmt.Errorf("replay: %w", err)
			}
			// The play time goes on from where it was suspended.
			g.Started = time.Now()
			g.beginAction()
			g.say("冒険を再開した。")
			p.game, p.rec = g, rec
			return sdk.Generic(g.Render(size))
		},
		"continue": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var opts ContinueOptions
			var size Size
			if err := sdk.DecodeArgs(params, &opts, &size); err != nil {
				return nil, err
			}
			opts.Replay = orPath(opts.Replay, lastReplayPath())
			p.mu.Lock()
			defer p.mu.Unlock()
			if opts.Replay != "" && samePath(opts.From, opts.Replay) {
				return nil, fmt.Errorf("continue: %s is the replay of the last run: resume it, or save it first", opts.From)
			}
			rp, err := ReadReplay(opts.From)
			if err != nil {
				return nil, err
			}
			d, err := loadDungeon(rp.Dungeon)
			if err != nil {
				return nil, fmt.Errorf("dungeon %q: %w", rp.Dungeon, err)
			}
			g, from, err := Continue(rp, d, opts.Turn)
			if err != nil {
				return nil, fmt.Errorf("continue %s: %w", opts.From, err)
			}
			p.stop()
			if opts.Replay != "" {
				if err := keepReplay(opts.Replay, opts.Keep); err != nil {
					return nil, fmt.Errorf("keep the last replay: %w", err)
				}
				rec, err := newRecorder(opts.Replay, g, from)
				if err != nil {
					return nil, fmt.Errorf("replay: %w", err)
				}
				p.rec = rec
			}
			p.game = g
			return sdk.Generic(g.Render(size))
		},
		"play": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var ms int
			if err := sdk.DecodeArgs(params, &ms); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.watching == nil && p.driver == nil {
				return nil, fmt.Errorf("play: nothing to play")
			}
			p.startClock(h, time.Duration(ms)*time.Millisecond)
			return nil, nil
		},
		"pause": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.ticking {
				p.stopClock()
				return false, nil
			}
			if p.watching != nil || p.driver != nil {
				p.startClock(h, p.interval)
			}
			return p.ticking, nil
		},
		"halt": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.stopClock()
			// (The game window gone: the player has the run back.)
			if p.driver != nil {
				return nil, p.drive("")
			}
			return nil, nil
		},
		"bot_play": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var style string
			var ms int
			var size Size
			if err := sdk.DecodeArgs(params, &style, &ms, &size); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.driver != nil {
				style = ""
			}
			if err := p.drive(style); err != nil {
				return nil, err
			}
			if p.game == nil {
				return nil, fmt.Errorf("no game")
			}
			if p.driver != nil {
				p.startClock(h, time.Duration(ms)*time.Millisecond)
			}
			return sdk.Generic(p.driveScreen(size))
		},
		"drive": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var style string
			var size Size
			if err := sdk.DecodeArgs(params, &style, &size); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if err := p.drive(style); err != nil {
				return nil, err
			}
			if p.game == nil {
				return nil, fmt.Errorf("no game")
			}
			return sdk.Generic(p.driveScreen(size))
		},
		"drive_step": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var n int
			var size Size
			if err := sdk.DecodeArgs(params, &n, &size); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.driver == nil {
				return nil, fmt.Errorf("drive_step: no bot plays the run")
			}
			done, err := p.driveStep(n)
			if err != nil {
				return nil, err
			}
			return sdk.Generic(map[string]any{"screen": p.driveScreen(size), "done": done})
		},
		"watch": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var path string
			var size Size
			if err := sdk.DecodeArgs(params, &path, &size); err != nil {
				return nil, err
			}
			path = orPath(path, lastReplayPath())
			p.mu.Lock()
			defer p.mu.Unlock()
			// Replayed whole first: it tells whether this version replays
			// it the same, before watching it.
			rp, _, err := replayGame(path)
			if err != nil {
				return nil, err
			}
			d, err := loadDungeon(rp.Dungeon)
			if err != nil {
				return nil, err
			}
			g, err := rp.NewReplayGame(d)
			if err != nil {
				return nil, err
			}
			p.stop()
			p.game, p.watching = g, &watch{replay: rp}
			return sdk.Generic(p.watchScreen(size))
		},
		"bot": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var opts BotOptions
			var size Size
			if err := sdk.DecodeArgs(params, &opts, &size); err != nil {
				return nil, err
			}
			opts.Replay = orPath(opts.Replay, botReplayPath())
			if opts.Seed == "" {
				opts.Seed = fmt.Sprint(rand.N(100000000))
			}
			if opts.Dungeon == "" {
				opts.Dungeon = DefaultDungeon
			}
			if opts.Style == "" {
				opts.Style = BotCareful.String()
			}
			style, ok := BotStyles[opts.Style]
			if !ok {
				return nil, fmt.Errorf("bot: unknown style %q", opts.Style)
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			d, err := loadDungeon(opts.Dungeon)
			if err != nil {
				return nil, fmt.Errorf("dungeon %q: %w", opts.Dungeon, err)
			}
			// No record, and a replay file of its own: the run is the
			// bot's, not the player's.
			p.stop()
			g := NewGame(d, opts.Seed)
			if opts.Replay != "" {
				dir := filepath.Join(filepath.Dir(opts.Replay), keptBots)
				if err := keepReplayIn(opts.Replay, dir, opts.Keep); err != nil {
					return nil, fmt.Errorf("keep the last replay of a bot: %w", err)
				}
				rec, err := NewRecorder(opts.Replay, g)
				if err != nil {
					return nil, fmt.Errorf("replay: %w", err)
				}
				p.rec = rec
			}
			p.game = g
			p.watching = &watch{bot: NewBot(style, rand.Uint64())}
			return sdk.Generic(p.watchScreen(size))
		},
		"compare": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var path, name string
			if err := sdk.DecodeArgs(params, &path, &name); err != nil {
				return nil, err
			}
			path = orPath(path, lastReplayPath())
			if name == "" {
				name = BotCareful.String()
			}
			style, ok := BotStyles[name]
			if !ok {
				return nil, fmt.Errorf("compare: unknown style %q", name)
			}
			lines, err := CompareReport(path, style)
			if err != nil {
				return nil, fmt.Errorf("compare %s: %w", path, err)
			}
			return sdk.Generic(lines)
		},
		"bots": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var list []map[string]any
			for _, s := range []BotStyle{BotCareful, BotReckless} {
				list = append(list, map[string]any{"style": s.String(), "name": botNames[s]})
			}
			return sdk.Generic(list)
		},
		"records": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var path string
			if err := sdk.DecodeArgs(params, sdk.Optional(&path)); err != nil {
				return nil, err
			}
			path = orPath(path, dataPath(recordsFile))
			rs, err := readRecords(path)
			if err != nil {
				return nil, err
			}
			names := map[string]string{}
			for _, id := range allDungeons() {
				if d, err := loadDungeon(id); err == nil {
					names[id] = d.Name
				}
			}
			return sdk.Generic(recordLines(rs, names))
		},
		"step": func(ctx context.Context, h sdk.Host, params []any) (any, error) {
			var n int
			var size Size
			if err := sdk.DecodeArgs(params, &n, &size); err != nil {
				return nil, err
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.watching == nil {
				return nil, fmt.Errorf("step: no replay nor bot is being watched")
			}
			done, err := p.step(n)
			if err != nil {
				return nil, err
			}
			return sdk.Generic(map[string]any{"screen": p.watchScreen(size), "done": done})
		},
	}
}
