package rogue

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Problems (問題, Shougo 2026-11-30, as Fei's problems): a scene to
// solve, a state file (debugstate.go) with a title and a goal. Without
// luck: every attack and every throw hits, the damage has no randomness,
// no monster lingers and no wind blows; what is random else, the seed of
// the problem fixes. A problem is one file of a set of problems, a
// directory: the built-in sets in problems/, the user's in "problems" of
// g:goda_rogue#data_dir (user/{name}). The problems of a set are in any
// order, the player chooses (Shougo 2026-12-01).
//
// The lines of a problem, over those of a state file:
//
//	問題	its title
//	説明	what to do, a hint (optional)
//	目標	階段 (go down the stairs), 全滅 (defeat every enemy) or 泥棒 (go
//		down the stairs having stolen from the shop)
//	制限	N (optional: solve it in N turns at most)
//
// A problem has a terrain (地形) and the player (主人公) on it.

//go:embed problems
var builtinProblems embed.FS

// Goal is what solves a problem.
type Goal string

const (
	// GoalStairs: the player goes down the stairs.
	GoalStairs Goal = "階段"
	// GoalDefeat: no enemy is left on the floor (a shopkeeper at peace
	// is none).
	GoalDefeat Goal = "全滅"
	// GoalThief: the player goes down the stairs, having stolen from the
	// shop of the floor (Fei's problem 「泥棒を成功させよ」, Shougo
	// 2026-12-05).
	GoalThief Goal = "泥棒"
)

// goals are the goals a problem may have.
var goals = []Goal{GoalStairs, GoalDefeat, GoalThief}

// Problem is a problem of a set.
type Problem struct {
	// Set is the ID of its set (user/ and its name for the user's), Name
	// that of its file (without .txt).
	Set, Name string
	Title     string
	// Description is what to do, a hint.
	Description string
	Goal        Goal
	// Limit is the turns it is to be solved in (制限), 0 for no limit.
	Limit int
	// Text is the state file it is.
	Text string
}

// ID returns the ID of the problem: its set and its name.
func (p *Problem) ID() string { return p.Set + "/" + p.Name }

// ProblemSet is a set of problems.
type ProblemSet struct {
	ID, Name string
	Problems []*Problem
	// Broken is why the files of the set left out could not be read (of
	// the user's sets).
	Broken []error
}

// parseProblem reads the problem text, of the set and the name.
func parseProblem(set, name, text string) (*Problem, error) {
	p := &Problem{Set: set, Name: name, Text: text}
	lines, terrain := parseState(text)
	player := false
	for _, l := range lines {
		value := strings.Join(l.fields, " ")
		switch l.key {
		case "問題":
			p.Title = value
		case "説明":
			p.Description = value
		case "目標":
			if !slices.Contains(goals, Goal(value)) {
				return nil, fmt.Errorf("%d: 目標: unknown goal %q", l.n, value)
			}
			p.Goal = Goal(value)
		case "制限":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%d: 制限: want a number of turns, not %q", l.n, value)
			}
			p.Limit = n
		case "主人公":
			player = true
		}
	}
	switch {
	case p.Title == "":
		return nil, fmt.Errorf("no 問題 (its title)")
	case p.Goal == "":
		return nil, fmt.Errorf("no 目標")
	case len(terrain) == 0:
		return nil, fmt.Errorf("no 地形")
	case !player:
		return nil, fmt.Errorf("no 主人公")
	}
	return p, nil
}

// readProblemSet reads the set id of the directory root of fsys: its
// problems (*.txt but header.txt, by name), and its name (header.txt 名前,
// optional: its directory's).
func readProblemSet(fsys fs.FS, root, id string) (*ProblemSet, error) {
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return nil, err
	}
	set := &ProblemSet{ID: id, Name: path.Base(root)}
	for _, e := range entries {
		file := path.Join(root, e.Name())
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		b, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, err
		}
		if e.Name() == "header.txt" {
			lines, _ := parseState(string(b))
			for _, l := range lines {
				if l.key == "名前" && len(l.fields) > 0 {
					set.Name = strings.Join(l.fields, " ")
				}
			}
			continue
		}
		p, err := parseProblem(id, strings.TrimSuffix(e.Name(), ".txt"), string(b))
		if err != nil {
			set.Broken = append(set.Broken, fmt.Errorf("%s: %w", file, err))
			continue
		}
		set.Problems = append(set.Problems, p)
	}
	return set, nil
}

// ProblemSets returns the sets of problems: the built-in ones, then those
// of userDir (the directory of the user's sets, "" for none). A file of
// the user's that cannot be read is left out, and told (Broken): the
// other problems stay.
func ProblemSets(userDir string) ([]*ProblemSet, error) {
	var sets []*ProblemSet
	entries, err := fs.ReadDir(builtinProblems, "problems")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			s, err := readProblemSet(builtinProblems, path.Join("problems", e.Name()), e.Name())
			if err == nil {
				err = errors.Join(s.Broken...)
			}
			if err != nil {
				return nil, err
			}
			sets = append(sets, s)
		}
	}
	if userDir == "" {
		return sets, nil
	}
	entries, _ = os.ReadDir(userDir)
	for _, e := range entries {
		if e.IsDir() {
			s, err := readProblemSet(os.DirFS(userDir), e.Name(), UserPrefix+e.Name())
			if err != nil {
				s = &ProblemSet{ID: UserPrefix + e.Name(), Name: e.Name(), Broken: []error{err}}
			}
			sets = append(sets, s)
		}
	}
	return sets, nil
}

// FindProblem returns the problem id (set/name) of the sets of userDir.
func FindProblem(id, userDir string) (*Problem, error) {
	sets, err := ProblemSets(userDir)
	if err != nil {
		return nil, err
	}
	var broken []error
	for _, s := range sets {
		for _, p := range s.Problems {
			if p.ID() == id {
				return p, nil
			}
		}
		if strings.HasPrefix(id, s.ID+"/") {
			broken = s.Broken
		}
	}
	return nil, errors.Join(append([]error{fmt.Errorf("no problem %q", id)}, broken...)...)
}

// problemSeed is the seed of a problem: the same, every time.
func problemSeed(p *Problem) string { return "problem:" + p.ID() }

// problemDungeon is d with the rules of a problem: every attack and every
// throw hits, the damage has no randomness, no monster lingers, no wind
// blows, no debug.
func problemDungeon(d *Dungeon) *Dungeon {
	c := *d
	r := &c.Rules
	r.PlayerHitRate, r.MonsterHitRate, r.AllyHitRate = 100, 100, 100
	r.PlayerThrowRate, r.MonsterThrowRate = 100, 100
	r.Fixed, r.Debug = true, false
	return &c
}

// NewProblemGame starts the problem p, of the dungeon d (its ダンジョン):
// the scene of its state file, with the rules of a problem.
func NewProblemGame(d *Dungeon, p *Problem) (*Game, error) {
	g := NewGame(problemDungeon(d), problemSeed(p))
	g.Problem = p
	g.Log = nil
	if err := g.loadState(p.Text); err != nil {
		return nil, fmt.Errorf("problem %s: %w", p.ID(), err)
	}
	g.Log = nil
	g.beginAction()
	g.sayf("問題「%s」。", p.Title)
	if p.Description != "" {
		g.say(p.Description)
	}
	return g, nil
}

// checkProblem is a problem after the player's action, before its turn
// passes: solved when its goal is 全滅 and no enemy is left; failed when
// the action is past its limit of turns (the turn of the action is the
// one after g.Turn).
func (g *Game) checkProblem() {
	p := g.Problem
	if p == nil || g.Over != "" {
		return
	}
	if p.Goal == GoalDefeat && !slices.ContainsFunc(g.Monsters, func(m *Monster) bool {
		return !m.Ally && !(m.Keeper && !m.Angry)
	}) {
		g.end(true, "問題を解いた")
		return
	}
	if p.Limit > 0 && g.Turn+1 > p.Limit {
		g.overLimit()
	}
}

// overLimit fails the problem: past its limit of turns.
func (g *Game) overLimit() {
	g.Cleared = false
	g.setOver("%dターンで解けなかった", g.Problem.Limit)
}

// problemDescends is the player going down the stairs in a problem: it
// is solved, if its goal is the stairs; anything else going down (a pit)
// fails it.
func (g *Game) problemDescends(stairs bool) {
	robbed := g.Shop != nil && g.Shop.Robbed
	if stairs && g.Problem.Goal == GoalThief && !robbed && g.debt() > 0 {
		// Going down with what it owes: a thief (as descend).
		g.steal()
		robbed = true
	}
	if stairs && (g.Problem.Goal == GoalStairs || g.Problem.Goal == GoalThief && robbed) {
		if g.Problem.Limit > 0 && g.Turn > g.Problem.Limit {
			g.overLimit()
			return
		}
		g.end(true, "問題を解いた")
		return
	}
	if stairs && g.Problem.Goal == GoalThief {
		g.say("まだ何も盗んでいない。")
		g.Turn--
		return
	}
	if stairs {
		g.say("この問題の目標は階段ではない。")
		g.Turn--
		return
	}
	g.Over, g.Cleared = "問題の階から落ちた", false
	g.sayf("%s。", g.Over)
	g.event("end false %s", g.Over)
}

// ProblemRecord is a line of problems.tsv: a problem tried, and how it
// ended.
type ProblemRecord struct {
	ID     string
	Solved bool
	Turns  int
}

// problemsFile is the file of the problems tried, by the replays.
const problemsFile = "problems.tsv"

// appendProblemRecord appends the end of the problem of g to the file
// path.
func appendProblemRecord(path string, g *Game) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	solved := "0"
	if g.Cleared {
		solved = "1"
	}
	_, err = fmt.Fprintf(f, "%s\t%s\t%s\t%d\n", g.Ended.Format("2006-01-02 15:04:05"), cell(g.Problem.ID()), solved, g.Turn)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// solvedProblems returns the IDs of the problems solved, of the file path.
func solvedProblems(path string) map[string]bool {
	solved := map[string]bool{}
	b, err := os.ReadFile(path)
	if err != nil {
		return solved
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if c := strings.Split(line, "\t"); len(c) == 4 && c[2] == "1" {
			solved[c[1]] = true
		}
	}
	return solved
}

// userProblemDir is the directory of the user's sets of problems, by the
// directory of the user's dungeons.
func userProblemDir(userDungeons string) string {
	if userDungeons == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(userDungeons), "problems")
}
