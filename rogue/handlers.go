package rogue

// The requests of the plugin, a method each (Handlers lists them).

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Shougo/goda.vim/sdk"
)

// startChallenge is the challenge of the options of a start, in the
// dungeon d, with its number (nil without one).
func startChallenge(d *Dungeon, opts StartOptions) (*Challenge, error) {
	if opts.Challenge == "" {
		return nil, nil
	}
	challenge := d.Challenge(opts.Challenge)
	if challenge == nil {
		return nil, errors.Join(append([]error{fmt.Errorf("dungeon %q: no challenge %q", d.ID, opts.Challenge)}, d.brokenChallenges...)...)
	}
	challenge, err := challenge.WithNumber(opts.ChallengeNumber)
	if err != nil {
		return nil, err
	}
	if err := challenge.checkFor(d); err != nil {
		return nil, err
	}
	return challenge, nil
}

// courseOf is d as its course id plays it (WithCourse), d itself for "".
func courseOf(d *Dungeon, id string) (*Dungeon, error) {
	if id == "" {
		return d, nil
	}
	c := d.Course(id)
	if c == nil {
		return nil, fmt.Errorf("dungeon %q: no course %q", d.ID, id)
	}
	return d.WithCourse(c), nil
}

// handleStart serves the request start (Handlers).
func (p *Plugin) handleStart(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var opts StartOptions
	var size Size
	if err := sdk.DecodeArgs(params, &opts, &size); err != nil {
		return nil, err
	}
	opts.Replay = orPath(opts.Replay, lastReplayPath())
	// (A line of the header of its replay.)
	if opts.Seed = cell(opts.Seed); opts.Seed == "" {
		opts.Seed = fmt.Sprint(rand.N(100000000))
	}
	version := ""
	if opts.State == "" && opts.Problem == "" {
		var err error
		if version, err = takeSharedSeed(&opts.Dungeon, &opts.Course, &opts.Seed); err != nil {
			return nil, err
		}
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
	if problem == nil {
		if d, err = courseOf(d, opts.Course); err != nil {
			return nil, err
		}
	}
	challenge, err := startChallenge(d, opts)
	if err != nil {
		return nil, err
	}
	var g *Game
	if problem != nil {
		if g, err = NewProblemGame(d, problem); err != nil {
			return nil, err
		}
	}
	if g == nil {
		g = NewGame(d, opts.Seed)
	}
	g.tellVersion(version)
	g.DebugMode = opts.Debug
	if opts.State != "" {
		// (Tried first: a state that cannot be read leaves the run there
		// was.)
		if err := g.Clone().Do("debug", []string{debugState, opts.State}); err != nil {
			return nil, err
		}
	}
	if challenge != nil {
		g.sayf("縛り：%s。", challenge.Name)
		if err := g.takeChallenge(challenge); err != nil {
			return nil, err
		}
	}
	// (Here on, the run there was is over.)
	p.stop()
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
}

// handleProblems serves the request problems (Handlers).
func (p *Plugin) handleProblems(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
		broken := []string{}
		for _, err := range s.Broken {
			broken = append(broken, err.Error())
		}
		list = append(list, map[string]any{"id": s.ID, "name": s.Name, "problems": ps, "broken": broken})
	}
	return list, nil
}

// handleProblem serves the request problem (Handlers).
func (p *Plugin) handleProblem(ctx context.Context, h sdk.Host, params []any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.game == nil || p.game.Problem == nil {
		return "", nil
	}
	return p.game.Problem.ID(), nil
}

// handleSaveReplay serves the request save_replay (Handlers).
func (p *Plugin) handleSaveReplay(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var src, name string
	if err := sdk.DecodeArgs(params, &src, sdk.Optional(&name)); err != nil {
		return nil, err
	}
	return saveReplay(orPath(src, lastReplayPath()), replayDir(), name, time.Now())
}

// handleStates serves the request states (Handlers).
func (p *Plugin) handleStates(ctx context.Context, h sdk.Host, params []any) (any, error) {
	return sdk.Generic(stateNames(stateDir()))
}

// handleReadState serves the request read_state (Handlers).
func (p *Plugin) handleReadState(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var name string
	if err := sdk.DecodeArgs(params, &name); err != nil {
		return nil, err
	}
	return readState(stateDir(), name)
}

// handleDumpState serves the request dump_state (Handlers).
func (p *Plugin) handleDumpState(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleShareSeed serves the request share_seed (Handlers).
func (p *Plugin) handleShareSeed(ctx context.Context, h sdk.Host, params []any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.game == nil {
		return "", nil
	}
	return p.game.SharedSeed(), nil
}

// handleVersion serves the request version (Handlers).
func (p *Plugin) handleVersion(ctx context.Context, h sdk.Host, params []any) (any, error) {
	return Version(), nil
}

// handleTitle serves the request title (Handlers).
func (p *Plugin) handleTitle(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var size Size
	var step int
	if err := sdk.DecodeArgs(params, &size, &step); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return sdk.Generic(titleScreen(size, max(step, titleStill)))
}

// handleTitleStep serves the request title_step (Handlers).
func (p *Plugin) handleTitleStep(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var size Size
	var from, to int
	if err := sdk.DecodeArgs(params, &size, &from, &to); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return sdk.Generic(titleChanges(size, max(from, titleStill), max(to, titleStill)))
}

// handleTitleHighlights serves the request title_highlights (Handlers).
func (p *Plugin) handleTitleHighlights(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var groups []string
	if err := sdk.DecodeArgs(params, &groups); err != nil {
		return nil, err
	}
	cmds := []string{}
	for _, group := range groups {
		if titleGroup.MatchString(group) {
			cmds = append(cmds, blockCommand(group))
		}
	}
	return cmds, nil
}

// handleDungeons serves the request dungeons (Handlers).
func (p *Plugin) handleDungeons(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var list []map[string]any
	for _, id := range allDungeons() {
		d, err := loadDungeon(id)
		if err != nil {
			if strings.HasPrefix(id, UserPrefix) {
				// (Listed, to tell what is wrong with it.)
				list = append(list, map[string]any{
					"id": id, "name": id, "description": err.Error(), "floors": 0,
					"tuning": "", "difficulty": 0, "error": err.Error(),
				})
				continue
			}
			return nil, fmt.Errorf("dungeon %q: %w", id, err)
		}
		_, stars := d.difficulties()
		list = append(list, map[string]any{
			"id": d.ID, "name": d.Name, "description": tr(d.Description), "floors": d.Floors,
			"tuning": d.Tuning, "difficulty": float64(stars) / 2, "challenges": challengeList(d), "courses": courseList(d),
		})
	}
	return sdk.Generic(list)
}

// courseList is the courses of d, as goda_rogue#dungeons() gives them.
func courseList(d *Dungeon) []map[string]any {
	list := []map[string]any{}
	for _, c := range d.Courses {
		list = append(list, map[string]any{
			"id": c.ID, "name": c.Name, "description": c.Description, "start": c.Start, "end": c.End,
			"difficulty": float64(d.courseStars(c)) / 2,
		})
	}
	return list
}

// handleDo serves the request do (Handlers).
func (p *Plugin) handleDo(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
		case "redraw", "map", "items", "inventory", "messages", "sights", "log":
		default:
			return nil, fmt.Errorf("a replay or a bot is being watched: start a game with goda_rogue#start()")
		}
		switch action {
		case "map":
			if err := p.game.toggleMap(args); err != nil {
				return nil, err
			}
		case "items", "inventory":
			// (Nothing to choose from the inventory of another: its list,
			// Shougo 2026-12-31.)
			p.game.ShowItems = !p.game.ShowItems
		case "messages":
			p.game.ShowMessages = !p.game.ShowMessages
		case "sights":
			p.game.ShowSights = !p.game.ShowSights
		}
		screen := p.watchScreen(size)
		if action == "log" {
			screen.Log = slices.Clone(p.game.Log)
		}
		return sdk.Generic(screen)
	}
	if p.driver != nil && p.game.Records(action) && p.game.Retry > 0 {
		// A floor played again by a bot is its own: no handing over.
		return sdk.Generic(p.driveScreen(size))
	}
	if p.driver != nil && p.game.Records(action) {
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
	st := &stage{size: size}
	acting := p.game
	if !noBraille && !noEffects {
		acting.stage = st
	}
	shiny, level := acting.shiny(), acting.Level
	err := p.do(action, atKeys(action, args))
	if acting.Level != level {
		shiny = nil
	}
	acting.finish(shiny)
	acting.stage = nil
	if err != nil {
		return nil, err
	}
	if p.game == nil {
		return nil, fmt.Errorf("no game")
	}
	screen := p.game.Render(size)
	screen.Frames = st.frames
	screen.Alert = p.game.Turn != turn && p.game.Over == "" && newEnemy(p.game, seen)
	if action == "log" {
		// The whole log, for the Vim script to show in a buffer.
		screen.Log = slices.Clone(p.game.Log)
	}
	return sdk.Generic(screen)
}

// handleLast serves the request last (Handlers).
func (p *Plugin) handleLast(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var path string
	if err := sdk.DecodeArgs(params, sdk.Optional(&path)); err != nil {
		return nil, err
	}
	path = orPath(path, lastReplayPath())
	p.mu.Lock()
	defer p.mu.Unlock()
	return sdk.Generic(p.lastRun(path))
}

// handleSetup serves the request setup (Handlers).
func (p *Plugin) handleSetup(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var s Setup
	if err := sdk.DecodeArgs(params, &s); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s.apply()
	return nil, nil
}

// handlePaths serves the request paths (Handlers).
func (p *Plugin) handlePaths(ctx context.Context, h sdk.Host, params []any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return sdk.Generic(dataPaths())
}

// handleHighlights serves the request highlights (Handlers).
func (p *Plugin) handleHighlights(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var background string
	if err := sdk.DecodeArgs(params, &background); err != nil {
		return nil, err
	}
	return sdk.Generic(highlightCommands(background))
}

// handleTr serves the request tr (Handlers).
func (p *Plugin) handleTr(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var text string
	if err := sdk.DecodeArgs(params, &text); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return tr(text), nil
}

// handleMenu serves the request menu (Handlers).
func (p *Plugin) handleMenu(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleMenuAnswer serves the request menu_answer (Handlers).
func (p *Plugin) handleMenuAnswer(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleResume serves the request resume (Handlers).
func (p *Plugin) handleResume(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleContinue serves the request continue (Handlers).
func (p *Plugin) handleContinue(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handlePlay serves the request play (Handlers).
func (p *Plugin) handlePlay(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handlePause serves the request pause (Handlers).
func (p *Plugin) handlePause(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleInterval serves the request interval (Handlers): the clock goes on
// at another interval; paused, it stays so, and plays again at that one.
func (p *Plugin) handleInterval(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var ms int
	if err := sdk.DecodeArgs(params, &ms); err != nil {
		return nil, err
	}
	if ms <= 0 {
		return nil, fmt.Errorf("interval: %d ms", ms)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	interval := time.Duration(ms) * time.Millisecond
	if p.ticking {
		p.startClock(h, interval)
	} else {
		p.interval = interval
	}
	return nil, nil
}

// handleHalt serves the request halt (Handlers).
func (p *Plugin) handleHalt(ctx context.Context, h sdk.Host, params []any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopClock()
	// (The game window gone: the player has the run back.)
	if p.driver != nil {
		return nil, p.drive("")
	}
	return nil, nil
}

// handleBotPlay serves the request bot_play (Handlers).
func (p *Plugin) handleBotPlay(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var style string
	var ms int
	var size Size
	if err := sdk.DecodeArgs(params, &style, &ms, &size); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.retryLocked && p.game != nil {
		// A note, not an error: an error waited for Enter, the bot
		// playing on behind it (Muse's play, 2026-12-07).
		s := p.driveScreen(size)
		s.Notice = tr("やりなおしの階では交代できない。")
		return sdk.Generic(s)
	}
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
}

// handleDrive serves the request drive (Handlers).
func (p *Plugin) handleDrive(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleDriveStep serves the request drive_step (Handlers).
func (p *Plugin) handleDriveStep(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleWatch serves the request watch (Handlers).
func (p *Plugin) handleWatch(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleBot serves the request bot (Handlers).
func (p *Plugin) handleBot(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var opts BotOptions
	var size Size
	if err := sdk.DecodeArgs(params, &opts, &size); err != nil {
		return nil, err
	}
	opts.Replay = orPath(opts.Replay, botReplayPath())
	// (A line of the header of its replay.)
	if opts.Seed = cell(opts.Seed); opts.Seed == "" {
		opts.Seed = fmt.Sprint(rand.N(100000000))
	}
	version, err := takeSharedSeed(&opts.Dungeon, &opts.Course, &opts.Seed)
	if err != nil {
		return nil, err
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
	if d, err = courseOf(d, opts.Course); err != nil {
		return nil, err
	}
	// No record, and a replay file of its own: the run is the
	// bot's, not the player's.
	p.stop()
	g := NewGame(d, opts.Seed)
	g.tellVersion(version)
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
}

// handleCompare serves the request compare (Handlers).
func (p *Plugin) handleCompare(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleBots serves the request bots (Handlers).
func (p *Plugin) handleBots(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var list []map[string]any
	for _, s := range botStyles {
		list = append(list, map[string]any{"style": s.String(), "name": botNames[s]})
	}
	return sdk.Generic(list)
}

// handleRecords serves the request records (Handlers).
func (p *Plugin) handleRecords(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}

// handleZukan serves the request zukan (Handlers).
func (p *Plugin) handleZukan(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var width int
	var bare bool
	if err := sdk.DecodeArgs(params, &width, sdk.Optional(&bare)); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	g := p.game
	if bare {
		g = nil
	}
	s, err := zukanPage(g, width)
	if err != nil {
		return nil, err
	}
	p.zukan = s
	return sdk.Generic(map[string]any{"lines": s.Lines, "highlights": s.Highlights})
}

// handleZukanStep serves the request zukan_step (Handlers).
func (p *Plugin) handleZukanStep(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var first, last, from, to int
	if err := sdk.DecodeArgs(params, &first, &last, &from, &to); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.zukan == nil {
		return nil, errors.New("no book of the monsters is shown")
	}
	return sdk.Generic(p.zukan.changes(first, last, from, to))
}

// handlePictureStep serves the request picture_step (Handlers).
func (p *Plugin) handlePictureStep(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var k pictureKey
	var from, to int
	if err := sdk.DecodeArgs(params, &k.name, &k.element, &k.group, &from, &to); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return sdk.Generic(pictureChanges(k, from, to))
}

// handleResultStep serves the request result_step (Handlers).
func (p *Plugin) handleResultStep(ctx context.Context, h sdk.Host, params []any) (any, error) {
	var size Size
	var from, to int
	if err := sdk.DecodeArgs(params, &size, &from, &to); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.game == nil {
		return sdk.Generic(newScreenChange())
	}
	return sdk.Generic(p.game.resultChanges(size, max(from, resultStill), max(to, resultStill)))
}

// handleStep serves the request step (Handlers).
func (p *Plugin) handleStep(ctx context.Context, h sdk.Host, params []any) (any, error) {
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
}
