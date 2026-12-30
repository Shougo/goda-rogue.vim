package rogue

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Shougo/goda.vim/sdk"
)

// The menus before a run: the run left behind, the dungeons, what to do
// with one, its challenges, the problems and the bots. They were the Vim
// script's; they are the plugin's now (Shougo 2026-12-01), tested here
// and translated as the messages are. The Vim script shows each Prompt,
// sends the answer back (menu_answer), and does what a MenuReply calls
// for: start a run, resume it, watch a bot...

// MenuOptions are what the Vim script starts the menus with.
type MenuOptions struct {
	// Mode is "start" (goda_rogue#start()) or "continue"
	// (goda_rogue#continue(): only the run left behind is asked about).
	Mode string `json:"mode"`
	// Options are the options of the run (goda_rogue#start()), passed
	// back with what the menus add: dungeon, challenge,
	// challenge_number, problem, style.
	Options map[string]any `json:"options"`
	// Replay is the replay file of the last run.
	Replay string `json:"replay"`
	// DataDir is the data directory (the problems solved).
	DataDir string `json:"data_dir"`
}

// MenuReply is what the Vim script does after a step of the menus: shows
// Prompt, or calls Call with Options ("start", "resume", "continue",
// "watch_bot"; "save_replay" saves the replay of the last run, "zukan" shows
// the book of the monsters until it is left, then answers true to go on), with Message in the messages first. An empty
// one: the menus are left.
type MenuReply struct {
	Prompt  *Prompt        `json:"prompt,omitempty"`
	Call    string         `json:"call,omitempty"`
	Options map[string]any `json:"options,omitempty"`
	Message string         `json:"message,omitempty"`
}

// The calls of a MenuReply.
const (
	menuStart      = "start"
	menuResume     = "resume"
	menuContinue   = "continue"
	menuWatchBot   = "watch_bot"
	menuSaveReplay = "save_replay"
	menuZukan      = "zukan"
)

// menu is the menus being shown: the options, and what the answer to the
// prompt shown does.
type menu struct {
	opts MenuOptions
	// seed is the seed of the run (askSeed, or the options'), of whatever
	// is chosen of the dungeon; empty for a random one. shared says that
	// it was one shared (sharedseed.go), its floors checked: then course is
	// the course it is of, if any, the only one played.
	seed   string
	shared bool
	course *Course
	// given says that the seed of the options was taken, if a shared one.
	given bool
	// answer takes the answer: a choice from 0 (-1: none, cancelled),
	// or the text of an Input prompt (ok false: cancelled), or true
	// after save_replay and zukan.
	answer func(choice int, text string, ok bool) (MenuReply, error)
}

// newMenu starts the menus, the last run being last.
func newMenu(o MenuOptions, last LastRun) (*menu, MenuReply, error) {
	if o.Options == nil {
		o.Options = map[string]any{}
	}
	m := &menu{opts: o}
	m.givenSeed()
	if o.Mode == menuContinue {
		if last.State != "suspended" {
			return m, m.call(menuContinue, nil), nil
		}
		return m, m.askFirst(suspendedTitle(last), []string{tr("捨てて続きを遊ぶ"), tr("やめる")},
			func(i int) (MenuReply, error) {
				if i == 0 {
					return m.call(menuContinue, nil), nil
				}
				return MenuReply{}, nil
			}), nil
	}
	switch last.State {
	case "suspended":
		return m, m.askFirst(suspendedTitle(last), []string{tr("再開する"), tr("捨てて新しく始める")},
			func(i int) (MenuReply, error) {
				switch i {
				case 0:
					return MenuReply{Call: menuResume}, nil
				case 1:
					return m.dungeons()
				}
				return MenuReply{}, nil
			}), nil
	case "broken":
		// Another version, say: it can still be saved, to watch it with
		// the version that played it. (The error is long, and for a bug
		// report: in the messages.)
		what := ""
		if last.Name != "" {
			what = last.Name + "："
		}
		r := m.askFirst(fmt.Sprintf(tr("再開できない冒険があります（%s%s）"), what, tr(last.Reason)),
			[]string{tr("リプレイを保存して新しく始める"), tr("捨てて新しく始める")},
			func(i int) (MenuReply, error) {
				switch i {
				case 0:
					m.answer = func(int, string, bool) (MenuReply, error) { return m.dungeons() }
					return MenuReply{Call: menuSaveReplay}, nil
				case 1:
					return m.dungeons()
				}
				return MenuReply{}, nil
			})
		r.Message = last.Error
		return m, r, nil
	}
	r, err := m.dungeons()
	return m, r, err
}

// suspendedTitle asks about the run left behind.
func suspendedTitle(last LastRun) string {
	return fmt.Sprintf(tr("中断した冒険があります（%s %dF  %dターン  %s）"), last.Name, last.Depth, last.Turn, last.Time)
}

// The Cancel of the prompts of the menus: no choice leaves the menus at
// the first ones (the run left behind, the dungeons), and goes back a
// menu after them (Shougo 2026-12-06).
const (
	menuQuit = "quit"
	menuBack = cancelBack
)

// ask shows a prompt of choices, whose choice (from 0; -1 for none) goes
// to pick; none goes back a menu (pick says where).
func (m *menu) ask(title string, choices []string, pick func(int) (MenuReply, error)) MenuReply {
	m.answer = func(i int, _ string, _ bool) (MenuReply, error) { return pick(i) }
	return MenuReply{Prompt: &Prompt{Title: title, Choices: choices, Cancel: menuBack}}
}

// askFirst is ask for a first menu: none leaves the menus.
func (m *menu) askFirst(title string, choices []string, pick func(int) (MenuReply, error)) MenuReply {
	r := m.ask(title, choices, pick)
	r.Prompt.Cancel = menuQuit
	return r
}

// call returns the reply calling call with the options and more.
func (m *menu) call(call string, more map[string]any) MenuReply {
	opts := maps.Clone(m.opts.Options)
	maps.Copy(opts, more)
	if m.seed != "" {
		opts["seed"] = m.seed
	} else {
		delete(opts, "seed")
	}
	return MenuReply{Call: call, Options: opts}
}

// menuDungeon is a dungeon of the menus: loaded, or why not (a user's).
type menuDungeon struct {
	id  string
	d   *Dungeon
	err error
}

// label is the name of the dungeon in the menus: its floors, 調整中 when
// it is not balanced yet, and ユーザー for one of the user's; one that
// cannot be read, as such.
func (e menuDungeon) label() string {
	if e.err != nil {
		return fmt.Sprintf(tr("%s（読み込めない）"), e.id)
	}
	more := ""
	if e.d.Tuning != "" {
		more += tr("・調整中")
	}
	if strings.HasPrefix(e.id, UserPrefix) {
		more += tr("・ユーザー")
	}
	return fmt.Sprintf("%s（%dF%s）", e.d.Name, e.d.Floors, more)
}

// givenSeed makes the seed that of the options (goda_rogue#start()); a
// shared one is taken once (dungeons).
func (m *menu) givenSeed() {
	m.plainSeed("")
	if s, _ := m.opts.Options["seed"].(string); !isShared(s) {
		m.plainSeed(s)
	}
}

// plainSeed makes the seed s, not a shared one.
func (m *menu) plainSeed(s string) { m.seed, m.shared, m.course = s, false, nil }

// coursesOf are the courses of the dungeon e to choose of: that of a seed
// shared (none for the dungeon itself), else all.
func (m *menu) coursesOf(e menuDungeon) []*Course {
	switch {
	case e.d == nil || m.shared && m.course == nil:
		return nil
	case m.shared:
		return []*Course{m.course}
	}
	return e.d.Courses
}

// title is the title of the menus of the dungeon e: its name, and the seed
// if one is given.
func (m *menu) title(e menuDungeon) string {
	if m.seed == "" {
		return e.label()
	}
	if !m.shared {
		return trf("%s  シード %s（版の照合なし）", e.label(), m.seed)
	}
	if m.course != nil {
		return trf("%s・%s  シード %s（照合済み）", e.label(), m.course.Name, m.seed)
	}
	return trf("%s  シード %s（照合済み）", e.label(), m.seed)
}

// askSeed asks for the seed of the runs of the dungeon e, to play the
// floors another player did (Shougo 2026-12-31), then shows its menu again:
// a run, one with a challenge or a bot's, all have it. An empty text makes
// it random again; cancelled, it stays. (Spaces around it, pasted with it,
// would make other floors.)
func (m *menu) askSeed(e menuDungeon) MenuReply {
	m.answer = func(_ int, text string, ok bool) (MenuReply, error) {
		text = strings.TrimSpace(cell(text))
		switch {
		case !ok:
		case isShared(text):
			return m.takeShared(text, func() (MenuReply, error) { return m.dungeonMenu(e), nil }), nil
		default:
			m.plainSeed(text)
		}
		return m.dungeonMenu(e), nil
	}
	return MenuReply{Prompt: &Prompt{Title: tr("シード（空ならランダム）"), Input: true, Default: m.seed}}
}

// takeShared takes the shared seed text, and shows the menu of its dungeon.
// One whose floors this game does not make is refused, and one of another
// version told of (Shougo 2026-12-31), before back.
func (m *menu) takeShared(text string, back func() (MenuReply, error)) MenuReply {
	refuse := func(why string, detail error) MenuReply {
		r := m.ask(trf("このシードでは遊べない（%s）", why), []string{tr("戻る")},
			func(int) (MenuReply, error) { return back() })
		r.Message = detail.Error()
		return r
	}
	s, err := parseSharedSeed(text)
	if err != nil {
		return refuse(tr("共有用のシードの一部が欠けている"), err)
	}
	d, course, err := s.find()
	switch {
	case errors.Is(err, errSeedFloors) && s.version == Version():
		return refuse(trf("階が変わる。版はどちらも %s だが、中身が違う", s.version), err)
	case errors.Is(err, errSeedFloors):
		return refuse(trf("階が変わる。シードの版は %s、こちらは %s", s.version, Version()), err)
	case errors.Is(err, ErrNoDungeon):
		return refuse(tr(reasonNoDungeon), err)
	case err != nil:
		return refuse(tr(reasonBadDungeon), err)
	}
	take := func() (MenuReply, error) {
		m.seed, m.shared, m.course = s.seed, true, course
		return m.dungeonMenu(menuDungeon{id: s.dungeon, d: d}), nil
	}
	if s.version == Version() {
		r, _ := take()
		return r
	}
	return m.ask(trf("階は同じだが、版が違う（シードは %s、こちらは %s）", s.version, Version()),
		[]string{tr("このまま続ける"), tr("戻る")}, func(i int) (MenuReply, error) {
			if i == 0 {
				return take()
			}
			return back()
		})
}

// dungeons asks which dungeon, or to solve problems, or to play on from a
// replay; with a dungeon in
// the options, it starts at once. (A seed typed is for one dungeon: it is
// forgotten here.)
func (m *menu) dungeons() (MenuReply, error) {
	if _, ok := m.opts.Options["dungeon"]; ok {
		// (Its seed as it was given: start reads a shared one.)
		return MenuReply{Call: menuStart, Options: maps.Clone(m.opts.Options)}, nil
	}
	m.givenSeed()
	if s, _ := m.opts.Options["seed"].(string); isShared(s) && !m.given {
		m.given = true
		return m.takeShared(s, m.dungeons), nil
	}
	var list []menuDungeon
	for _, id := range allDungeons() {
		d, err := loadDungeon(id)
		if err != nil && !strings.HasPrefix(id, UserPrefix) {
			return MenuReply{}, fmt.Errorf("dungeon %q: %w", id, err)
		}
		list = append(list, menuDungeon{id, d, err})
	}
	// (With the stars of the difficulty, or of the easiest and the hardest
	// of its courses.)
	var labels, stars []string
	for _, e := range list {
		span := ""
		if e.d != nil {
			span = starSpan(e.d.difficulties())
		}
		labels, stars = append(labels, e.label()), append(stars, span)
	}
	choices := append(withStars(labels, stars), tr("問題を解く"), tr("リプレイの続きを遊ぶ"), tr("モンスター図鑑を見る"))
	return m.askFirst(fmt.Sprintf(tr("ダンジョン（goda-rogue %s）"), Version()), choices,
		func(i int) (MenuReply, error) {
			switch {
			case i == len(list):
				return m.problemSets()
			case i == len(list)+1:
				return m.replays(), nil
			case i == len(list)+2:
				m.answer = func(int, string, bool) (MenuReply, error) { return m.dungeons() }
				return MenuReply{Call: menuZukan}, nil
			case i >= 0:
				return m.dungeonMenu(list[i]), nil
			}
			return MenuReply{}, nil
		}), nil
}

// dungeonMenu asks what to do with the dungeon e: play it, with a
// challenge or not, on the floors of a seed, read its description, or watch a bot play it; or go
// back to the dungeons (the menus are left from there: Shougo 2026-12-06,
// やめる here left them). A dungeon with courses is played on one of them
// (Shougo 2026-12-06: a run of ゴーゴー果て・極 begun without its course
// had none of the gear it gives): the course asked first, if it has more
// than one (courses).
func (m *menu) dungeonMenu(e menuDungeon) MenuReply {
	type entry struct {
		label string
		do    func() MenuReply
	}
	play := func() MenuReply { return m.call(menuStart, map[string]any{"dungeon": e.id}) }
	challenge := func() MenuReply { return m.challenges(e, nil) }
	watch := func() MenuReply { return m.bots(e, nil) }
	if cs := m.coursesOf(e); len(cs) > 0 {
		play = func() MenuReply {
			if len(cs) == 1 {
				return m.call(menuStart, map[string]any{"dungeon": e.id, "course": cs[0].ID})
			}
			return m.courses(e, func(c *Course) MenuReply {
				return m.call(menuStart, map[string]any{"dungeon": e.id, "course": c.ID})
			})
		}
		challenge = func() MenuReply {
			if len(cs) == 1 {
				return m.challenges(e, cs[0])
			}
			return m.courses(e, func(c *Course) MenuReply { return m.challenges(e, c) })
		}
		watch = func() MenuReply {
			if len(cs) == 1 {
				return m.bots(e, cs[0])
			}
			return m.courses(e, func(c *Course) MenuReply { return m.bots(e, c) })
		}
	}
	entries := []entry{
		{tr("冒険に出る"), play},
		{tr("縛りを選んで冒険に出る"), challenge},
		{tr("シードを指定する"), func() MenuReply { return m.askSeed(e) }},
		{tr("説明を見る"), func() MenuReply { return m.describe(e) }},
		{tr("Bot の冒険を見る"), watch},
		{tr("戻る"), nil},
	}
	var choices []string
	for _, en := range entries {
		choices = append(choices, en.label)
	}
	return m.ask(m.title(e), choices, func(i int) (MenuReply, error) {
		if i < 0 || i >= len(entries) || entries[i].do == nil {
			return m.dungeons()
		}
		return entries[i].do(), nil
	})
}

// courses asks which course of the dungeon e (course.go), and goes on with
// it by then: a run of it, its challenges, its bots.
func (m *menu) courses(e menuDungeon, then func(*Course) MenuReply) MenuReply {
	cs := e.d.Courses
	var labels, stars []string
	for _, c := range cs {
		labels = append(labels, fmt.Sprintf("%s（%s）", c.Name, c.Floors()))
		stars = append(stars, starText(e.d.courseStars(c)))
	}
	choices := withStars(labels, stars)
	for i, c := range cs {
		if c.Description != "" {
			choices[i] += trf("：%s", tr(c.Description))
		}
	}
	choices = append(choices, tr("戻る"))
	return m.ask(fmt.Sprintf(tr("%sのコース"), m.title(e)), choices, func(i int) (MenuReply, error) {
		if i < 0 || i >= len(cs) {
			return m.dungeonMenu(e), nil
		}
		return then(cs[i]), nil
	})
}

// challenges asks which challenge (縛り) of the dungeon e, then the
// number it asks for, if any, and starts a run with it. With a course
// (chosen before, courses), of the course: none first, its run as it is
// (Shougo 2026-12-06: a course and a challenge together).
func (m *menu) challenges(e menuDungeon, course *Course) MenuReply {
	var cs []*Challenge
	if e.d != nil {
		cs = e.d.Challenges
	}
	var choices []string
	title := fmt.Sprintf(tr("%sの縛り"), e.label())
	back := func() MenuReply { return m.dungeonMenu(e) }
	if course != nil {
		choices = append(choices, tr("縛りなし"))
		cs = append([]*Challenge{nil}, cs...)
		title = fmt.Sprintf(tr("%sの縛り"), e.d.Name+"・"+course.Name)
		if len(m.coursesOf(e)) > 1 {
			back = func() MenuReply { return m.courses(e, func(c *Course) MenuReply { return m.challenges(e, c) }) }
		}
	}
	for _, c := range cs {
		if c != nil {
			choices = append(choices, c.Name+"："+tr(c.Description))
		}
	}
	var broken []error
	if e.d != nil {
		broken = e.d.brokenChallenges
	}
	choices = append(choices, unreadable(broken)...)
	choices = append(choices, tr("戻る"))
	return m.ask(title, choices, func(i int) (MenuReply, error) {
		if i >= len(cs) && i < len(cs)+len(broken) {
			return m.challenges(e, course), nil
		}
		if i < 0 || i >= len(cs) {
			return back(), nil
		}
		start := map[string]any{"dungeon": e.id}
		if course != nil {
			start["course"] = course.ID
		}
		c := cs[i]
		if c == nil {
			return m.call(menuStart, start), nil
		}
		start["challenge"] = c.ID
		if c.Ask == "" {
			return m.call(menuStart, start), nil
		}
		m.answer = func(_ int, text string, ok bool) (MenuReply, error) {
			n, err := strconv.Atoi(strings.TrimSpace(text))
			if !ok || err != nil || n < 1 {
				return m.challenges(e, course), nil
			}
			start["challenge_number"] = n
			return m.call(menuStart, start), nil
		}
		return MenuReply{Prompt: &Prompt{Title: fmt.Sprintf(tr("%s（? に入れる数）"), c.Name), Input: true}}, nil
	})
}

// describe shows the description of the dungeon e and what its monsters are
// corrected by, a line each (a description in the title was cut), then its
// menu again, whatever is chosen.
func (m *menu) describe(e menuDungeon) MenuReply {
	var lines []string
	if e.err != nil {
		lines = append(lines, e.err.Error())
	} else {
		lines = append(lines, tr(e.d.Description))
		if e.d.Tuning != "" {
			lines = append(lines, fmt.Sprintf(tr("（調整中：%s）"), e.d.Tuning))
		}
		lines = append(lines, e.d.allCorrections()...)
		lines = append(lines, e.d.courseTexts()...)
	}
	return m.ask(e.label(), append(lines, tr("戻る")),
		func(int) (MenuReply, error) { return m.dungeonMenu(e), nil })
}

// courseTexts tell of the courses of d what the list of them does not:
// the only one (no list asks for it), and the companions of each, with
// their numbers.
func (d *Dungeon) courseTexts() []string {
	var lines []string
	for _, c := range d.Courses {
		if len(d.Courses) > 1 && len(c.Allies) == 0 {
			continue
		}
		s := trf("コース：%s（%s）", c.Name, c.Floors())
		if c.Description != "" {
			s += trf("：%s", tr(c.Description))
		}
		lines = append(lines, s)
		if len(c.Allies) == 0 {
			continue
		}
		g := newGame(d.WithCourse(c), "course")
		for _, a := range c.Allies {
			m := g.courseAlly(a)
			lines = append(lines, trf("　仲間 %s Lv%d  HP %d  攻撃 %d  防御 %d  %s", m.Name, m.Level, m.MaxHP, m.Attack, m.Defense, tr(speedNames[m.Speed])))
		}
	}
	return lines
}

// bots asks which bot plays the dungeon e, on the course if any, to watch
// it.
func (m *menu) bots(e menuDungeon, course *Course) MenuReply {
	var choices []string
	for _, s := range botStyles {
		choices = append(choices, tr(botNames[s]))
	}
	choices = append(choices, tr("戻る"))
	return m.ask("Bot", choices, func(i int) (MenuReply, error) {
		if i < 0 || i >= len(botStyles) {
			return m.dungeonMenu(e), nil
		}
		opts := map[string]any{"dungeon": e.id, "style": botStyles[i].String()}
		if course != nil {
			opts["course"] = course.ID
		}
		return m.call(menuWatchBot, opts), nil
	})
}

// problemSets asks which set of problems, then which problem, and starts
// it.
func (m *menu) problemSets() (MenuReply, error) {
	sets, err := ProblemSets(userProblemDir(userDungeonDir))
	if err != nil {
		return MenuReply{}, err
	}
	solved := solvedProblems(filepath.Join(m.opts.DataDir, problemsFile))
	var choices []string
	for _, s := range sets {
		n := 0
		for _, p := range s.Problems {
			if solved[p.ID()] {
				n++
			}
		}
		choices = append(choices, fmt.Sprintf("%s（%d/%d）", s.Name, n, len(s.Problems)))
	}
	choices = append(choices, tr("戻る"))
	return m.ask(tr("問題集"), choices, func(i int) (MenuReply, error) {
		if i < 0 || i >= len(sets) {
			return m.dungeons()
		}
		return m.problems(sets[i], solved), nil
	}), nil
}

// problems asks which problem of the set s.
func (m *menu) problems(s *ProblemSet, solved map[string]bool) MenuReply {
	var choices []string
	for _, p := range s.Problems {
		if solved[p.ID()] {
			choices = append(choices, trf("[解いた] %s", p.Title))
		} else {
			choices = append(choices, p.Title)
		}
	}
	choices = append(choices, unreadable(s.Broken)...)
	choices = append(choices, tr("戻る"))
	return m.ask(s.Name, choices, func(i int) (MenuReply, error) {
		if i >= len(s.Problems) && i < len(s.Problems)+len(s.Broken) {
			return m.problems(s, solved), nil
		}
		if i < 0 || i >= len(s.Problems) {
			return m.problemSets()
		}
		return m.call(menuStart, map[string]any{"problem": s.Problems[i].ID()}), nil
	})
}

// unreadable are the lines of a menu for the user's files that could not
// be read (errs), and why: a line chosen shows the menu again.
func unreadable(errs []error) []string {
	var lines []string
	for _, err := range errs {
		lines = append(lines, trf("[読めない] %s", strings.ReplaceAll(err.Error(), "\n", " ")))
	}
	return lines
}

// menuAnswer reads an answer of the Vim script: a choice from 1 (0 or
// less: none), a text (v:null: cancelled), or true.
func menuAnswer(a any) (choice int, text string, ok bool) {
	switch v := a.(type) {
	case nil:
		return -1, "", false
	case bool:
		return -1, "", v
	case string:
		return -1, v, true
	}
	if n, ok := sdk.Int(a); ok {
		return max(n-1, -1), "", true
	}
	return -1, "", false
}
