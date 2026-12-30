// Package rogue is goda-rogue.vim: a roguelike in Vim and
// Neovim, whose map is drawn with full-width characters (enemies are
// kanji, their rank is their color).
//
// The Go side owns the whole game; the Vim script sends the actions and
// shows the screens Render returns.
package rogue

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
const ScriptVersion = 9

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
	// driver is the bot playing the player's run, if one does (drive);
	// botOver says that one played it to its end (the floor is the
	// player's to play again: retry.go).
	driver  *Bot
	botOver bool
	// retryLocked says that the run is a floor played again (retry.go),
	// by whom it was given to: no handing over.
	retryLocked bool
	// menu is the menus before a run being shown, if any (menu.go).
	menu *menu
	// zukan is the page of the book of the monsters last shown, if any.
	zukan *zukanBook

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

// What the Vim script does next, the run over (Screen.Next).
const (
	nextRetry    = "retry"
	nextDungeons = "dungeons"
	nextFloor    = "floor"
)

// overChoice is a choice at the end of a run: what it says, and what it
// sets of the screen for the Vim script (none: the result is seen).
type overChoice struct {
	label string
	set   func(s *Screen)
}

// overChoices are the choices at the end of the run: a new run of the
// same dungeon (its course and its challenge too), or the problem again,
// the floor lost played again by the other
// (a bot where the player played it, Shougo 2026-12-07), the same floors
// again, another dungeon, the result.
func (p *Plugin) overChoices() []overChoice {
	g := p.game
	retry := func(s *Screen) {
		s.Next, s.Dungeon = nextRetry, g.Dungeon.ID
		if c := g.Dungeon.course; c != nil {
			s.Course = c.ID
		}
		s.Challenge, s.ChallengeNumber = g.askedChallenge()
	}
	if g.Problem != nil {
		return []overChoice{
			{phrase("もう一度解く"), func(s *Screen) { s.Next, s.Problem = nextRetry, g.Problem.ID() }},
			{phrase("ダンジョンを選ぶ"), func(s *Screen) { s.Next = nextDungeons }},
			{phrase("結果を見る"), nil},
		}
	}
	choices := []overChoice{{phrase("同じダンジョンに再挑戦する"), retry}}
	if !g.Cleared && p.rec != nil {
		label, style := phrase("この階を Bot でやりなおす"), "careful"
		if p.botOver {
			label, style = phrase("この階を自分でやりなおす"), ""
		}
		choices = append(choices, overChoice{label, func(s *Screen) {
			s.Next, s.Bot = nextFloor, style
			if style == "" {
				s.Bot = "human"
			}
		}})
	}
	return append(choices,
		overChoice{phrase("同じシードでもう一度"), func(s *Screen) {
			// The same floors again, to play them another way.
			retry(s)
			s.Seed = g.Seed
		}},
		overChoice{phrase("ダンジョンを選ぶ"), func(s *Screen) { s.Next = nextDungeons }},
		overChoice{phrase("結果を見る"), nil})
}

// overAction is an action on a run that is over: the keys that would act
// in the dungeon ask what to do next, and the answer goes to the Vim
// script, which starts the next run. It says whether it took the action.
func (p *Plugin) overAction(action string, args []string, s *Screen) bool {
	switch action {
	case "redraw", "log", "map", "items", "messages", "sights":
		// Keep asking over a redraw.
		if !p.asking || action != "redraw" {
			p.asking = false
			return false
		}
	case "cancel", "back":
		p.asking = false
	case "choose":
		if !p.asking || len(args) != 1 {
			p.asking = false
			break
		}
		p.asking = false
		choices := p.overChoices()
		if i, err := strconv.Atoi(args[0]); err == nil && i >= 0 && i < len(choices) && choices[i].set != nil {
			choices[i].set(s)
		}
	default:
		p.asking = true
	}
	if p.asking {
		var labels []string
		for _, c := range p.overChoices() {
			labels = append(labels, tr(c.label))
		}
		s.Prompt = &Prompt{Title: trf("冒険は終わった（%s）", p.game.OverText()), Choices: labels}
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
	// Dungeon, Course and Seed are as in StartOptions.
	Dungeon string `json:"dungeon"`
	Course  string `json:"course"`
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
var botShortNames = map[BotStyle]string{BotCareful: phrase("慎重"), BotReckless: phrase("速攻"), BotFarming: phrase("稼ぎ")}

// botNames are the styles of the bots, as the menu shows them.
var botNames = map[BotStyle]string{
	BotCareful:  phrase("慎重な Bot（探索し、休み、危ないときは降りる）"),
	BotReckless: phrase("速攻の Bot（階段を見つけたらすぐ降りる）"),
	BotFarming:  phrase("稼ぎの Bot（踏破より、武器と盾を合成で育てることを優先する）"),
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
	// for Dungeon), on Course if given.
	State string `json:"state"`
	// Challenge is the ID of the challenge of the run (縛り), of the
	// dungeon's (goda_rogue#dungeons() "challenges"); empty for none.
	Challenge string `json:"challenge"`
	// ChallengeNumber is the number the challenge asks (? in its
	// rules), if it does.
	ChallengeNumber int `json:"challenge_number"`
	// Course is the ID of the course of the dungeon to play
	// (goda_rogue#dungeons() "courses"); empty for the dungeon itself.
	Course string `json:"course"`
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
var (
	reasonUpdated = phrase("ゲームが更新された")
	// (The same version and revision: a bug of the game, not an update;
	// Muse's report, 2026-12-05.)
	reasonMismatch  = phrase("再生が記録と食い違った")
	reasonNoDungeon = phrase("ダンジョンがない")
	// (A user's dungeon: one that its maker broke, or changed.)
	reasonBadDungeon     = phrase("ダンジョンが読み込めない")
	reasonChangedDungeon = phrase("ダンジョンが変わった")
	reasonUnreadable     = phrase("リプレイが読めない")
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
		// (Told where a challenge is chosen: the dungeons stay.)
		d.brokenChallenges = []error{err}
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
	if r.Prompt == nil && r.Call != menuSaveReplay && r.Call != menuZukan {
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
			switch {
			case strings.HasPrefix(d.ID, UserPrefix):
				reason = reasonChangedDungeon
			case rp.Version == Version() && rp.Revision != "" && rp.Revision == revision():
				reason = reasonMismatch
			}
		}
		return LastRun{State: "broken", Error: err.Error(), Reason: reason, Dungeon: d.ID, Name: d.Name}
	}
	r := LastRun{State: "over", Dungeon: d.ID, Name: g.Dungeon.Name, Depth: g.Depth, Turn: g.Turn, Time: playTime(g.PlayTime())}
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
	p.game, p.watching, p.asking, p.driver, p.botOver, p.retryLocked = nil, nil, false, nil, false, false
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
	if p.retryLocked {
		// (Shougo 2026-12-07: the floor is the one's who plays it again.)
		return fmt.Errorf("drive: %s", tr("やりなおしの階では交代できない。"))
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
	if p.game.ShowSights {
		s.Sights = p.game.sightList(p.driver)
	}
	s.Lines = append(s.Lines, trf("Bot（%s）が遊んでいる  %d 手", botShortNames[p.driver.Style], p.driver.steps))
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
			p.driver, p.botOver = nil, true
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
	records := g.Records(action)
	if err := g.Do(action, args); err != nil {
		return err
	}
	events := g.takeEvents()
	if p.rec == nil || over || !records {
		return nil
	}
	if err := p.rec.Action(g.PlayTime(), action, args, g.publicEvents(events)); err != nil {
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
				if err := p.rec.Action(g.PlayTime(), action, args, g.publicEvents(events)); err != nil {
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
		if p.game.ShowSights {
			s.Sights = p.game.sightList(w.bot)
		}
		s.Lines = append(s.Lines, trf("Bot（%s）  %d 手", w.bot.Style.String(), w.next))
		return s
	}
	s.Lines = append(s.Lines, trf("リプレイ  %d/%d", w.next, len(w.replay.Actions)))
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
//	retry_floor(options, size): play again the floor of the run over, or
//	of the replay watched, from the arrival there (RetryOptions); return
//	the Screen.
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
//	title(size, step): the title screen for a window of size, as it is at
//	  the step (from 0; -1 the one that does not move) (title.go).
//	title_step(size, from, to): what changes on it from a step to another:
//	  {lines: [{line, text}], highlights} (titleanim.go).
//	title_highlights(groups): the commands that define groups of its colors.
//	step(n, size): watch n more actions of the replay or of the bot (-1:
//	to the end), and return {screen, done}.
//	records([path]): the lines that show the records of the file path.
//	share_seed(): the seed of the run to share (Game.SharedSeed), "" with
//	none.
//	zukan(width, [bare]): the book of the monsters for a window width
//	cells wide, {lines, highlights}: of the dungeon of the run, if there
//	is one and not bare.
//	zukan_step(first, last, from, to): what changes in the lines first to
//	last of that book as its pictures move from a step to another (from -1:
//	all their lines), as title_step (pictureanim.go).
//	result_step(size, from, to): the same of the picture beside the result
//	  of the run (resultanim.go).
//	picture_step(name, element, group, from, to): the same of a picture of
//	a prompt.
//	problems([dir]): the sets of problems, and those solved (of the data
//	directory dir).
func (p *Plugin) Handlers() map[string]sdk.Handler {
	return map[string]sdk.Handler{
		"start":            p.handleStart,
		"retry_floor":      p.handleRetryFloor,
		"problems":         p.handleProblems,
		"problem":          p.handleProblem,
		"save_replay":      p.handleSaveReplay,
		"states":           p.handleStates,
		"read_state":       p.handleReadState,
		"dump_state":       p.handleDumpState,
		"version":          p.handleVersion,
		"share_seed":       p.handleShareSeed,
		"title":            p.handleTitle,
		"title_step":       p.handleTitleStep,
		"title_highlights": p.handleTitleHighlights,
		"dungeons":         p.handleDungeons,
		"do":               p.handleDo,
		"last":             p.handleLast,
		"setup":            p.handleSetup,
		"paths":            p.handlePaths,
		"highlights":       p.handleHighlights,
		"tr":               p.handleTr,
		"menu":             p.handleMenu,
		"menu_answer":      p.handleMenuAnswer,
		"resume":           p.handleResume,
		"continue":         p.handleContinue,
		"play":             p.handlePlay,
		"pause":            p.handlePause,
		"interval":         p.handleInterval,
		"halt":             p.handleHalt,
		"bot_play":         p.handleBotPlay,
		"drive":            p.handleDrive,
		"drive_step":       p.handleDriveStep,
		"watch":            p.handleWatch,
		"bot":              p.handleBot,
		"compare":          p.handleCompare,
		"bots":             p.handleBots,
		"records":          p.handleRecords,
		"step":             p.handleStep,
		"zukan":            p.handleZukan,
		"zukan_step":       p.handleZukanStep,
		"picture_step":     p.handlePictureStep,
		"result_step":      p.handleResultStep,
	}
}
