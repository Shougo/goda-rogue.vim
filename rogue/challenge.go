package rogue

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A challenge (縛り) is chosen before a run, and cannot be broken
// (Shougo 2026-11-22): what the game can refuse it refuses (no turn
// passes), what it cannot ends the run as a failure. Only the player's
// own doings count. The challenges of a dungeon are its challenges.txt,
// or the common one (dungeons/challenges.txt); a run's is in its replay
// and its record.

// Challenge is a challenge of a dungeon: its rules, all kept.
type Challenge struct {
	ID, Name, Description string
	// Spec is its rules as written (縛り), the replay keeps it.
	Spec  string
	Rules []ChallengeRule
	// Ask is the kind of its rule whose number the player gives as it
	// chooses it (written ?, Shougo 2026-12-01): the ? of the name, the
	// description and the rules become the number (WithNumber).
	Ask ChallengeKind
}

// ChallengeRule is a rule of a challenge: its kind and its argument.
type ChallengeRule struct {
	Kind ChallengeKind
	// N is the number of the HP rules.
	N int
	// Categories are the categories of items 使用禁止 forbids.
	Categories []Category
}

// ChallengeKind is a kind of rule of a challenge.
type ChallengeKind string

const (
	// ChallengeNoSynthesis: the run fails as the player synthesizes
	// (a pot, a monster it throws at).
	ChallengeNoSynthesis ChallengeKind = "合成なし"
	// ChallengeNoRevival: nothing revives the player.
	ChallengeNoRevival ChallengeKind = "復活なし"
	// ChallengeMaxHPAtLeast: clearing with a max HP under N fails.
	ChallengeMaxHPAtLeast ChallengeKind = "最大HP以上"
	// ChallengeMaxHPAtMost: the run fails as the max HP goes over N.
	ChallengeMaxHPAtMost ChallengeKind = "最大HP以下"
	// ChallengeForbid: the items of the categories are not used:
	// equipped, eaten, drunk, read, waved nor thrown (a pot: nothing is
	// put in it either).
	ChallengeForbid ChallengeKind = "使用禁止"
)

// parseChallenge parses the rules of a challenge: kinds or kind:argument,
// separated by spaces.
func parseChallenge(spec string) ([]ChallengeRule, error) {
	var rules []ChallengeRule
	for _, w := range strings.Fields(spec) {
		kind, arg, hasArg := strings.Cut(w, ":")
		r := ChallengeRule{Kind: ChallengeKind(kind)}
		switch r.Kind {
		case ChallengeNoSynthesis, ChallengeNoRevival:
			if hasArg {
				return nil, fmt.Errorf("%s: no argument", kind)
			}
		case ChallengeMaxHPAtLeast, ChallengeMaxHPAtMost:
			if arg == askNumber {
				// (Given as the challenge is chosen: N 0.)
				break
			}
			n, err := strconv.Atoi(arg)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%s: want a number of at least 1, not %q", kind, arg)
			}
			r.N = n
		case ChallengeForbid:
			for _, c := range strings.Split(arg, ",") {
				if !slices.Contains(categories, Category(c)) {
					return nil, fmt.Errorf("%s: unknown category %q", kind, c)
				}
				r.Categories = append(r.Categories, Category(c))
			}
		default:
			return nil, fmt.Errorf("unknown rule %q", kind)
		}
		rules = append(rules, r)
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("no rule")
	}
	return rules, nil
}

// askNumber is the number of a rule the player gives as it chooses the
// challenge.
const askNumber = "?"

// newChallenge makes a challenge, and checks that one number at most is
// asked.
func newChallenge(id, name, description, spec string) (*Challenge, error) {
	rules, err := parseChallenge(spec)
	if err != nil {
		return nil, err
	}
	c := &Challenge{ID: id, Name: name, Description: description, Spec: spec, Rules: rules}
	for _, r := range rules {
		if r.N == 0 && (r.Kind == ChallengeMaxHPAtLeast || r.Kind == ChallengeMaxHPAtMost) {
			if c.Ask != "" {
				return nil, fmt.Errorf("two numbers asked")
			}
			c.Ask = r.Kind
		}
	}
	return c, nil
}

// WithNumber is the challenge c with n for the number it asks (Ask).
func (c *Challenge) WithNumber(n int) (*Challenge, error) {
	if c.Ask == "" {
		return c, nil
	}
	if n < 1 {
		return nil, fmt.Errorf("challenge %q: want a number of at least 1 for %s, not %d", c.ID, c.Ask, n)
	}
	s := strconv.Itoa(n)
	w := *c
	w.Name = strings.ReplaceAll(c.Name, askNumber, s)
	w.Description = strings.ReplaceAll(c.Description, askNumber, s)
	w.Spec = strings.ReplaceAll(c.Spec, string(c.Ask)+":"+askNumber, string(c.Ask)+":"+s)
	w.Rules = slices.Clone(c.Rules)
	for i := range w.Rules {
		if w.Rules[i].Kind == c.Ask {
			w.Rules[i].N = n
		}
	}
	w.Ask = ""
	return &w, nil
}

// commonChallenges is the file of the challenges of a dungeon without its
// own, in the dungeons of the binary.
const commonChallenges = "challenges.txt"

// loadChallenges reads the challenges of the dungeon: its challenges.txt,
// or the common one. They are not of the hash: a replay keeps the rules
// of its challenge.
func (l *loader) loadChallenges() {
	file := "challenges.txt"
	sub := *l
	if _, err := fs.Stat(l.fsys, file); err != nil {
		root, err := fs.Sub(builtinFS, "dungeons")
		if err != nil {
			l.errorf(file, 0, "%v", err)
			return
		}
		sub.fsys = root
		file = commonChallenges
	}
	l.d.Challenges = sub.challenges(file, "")
	l.errs = sub.errs
}

// challenges reads the challenges of the table file, their IDs after
// prefix.
func (l *loader) challenges(file, prefix string) []*Challenge {
	var cs []*Challenge
	for _, r := range l.table(file, "ID", "名前", "縛り", "説明") {
		id := prefix + r.cols["ID"]
		c, err := newChallenge(id, r.cols["名前"], r.cols["説明"], r.cols["縛り"])
		if err != nil {
			l.errorf(r.file, r.n, "縛り: %v", err)
			continue
		}
		if slices.ContainsFunc(cs, func(c *Challenge) bool { return c.ID == id }) {
			l.errorf(r.file, r.n, "ID %q twice", r.cols["ID"])
			continue
		}
		cs = append(cs, c)
	}
	return cs
}

// UserChallenges reads the user's challenges, the file path
// (g:goda_rogue#data_dir/challenges.txt, Shougo 2026-12-01), for every
// dungeon: their IDs are user/ and theirs. No file, none.
func UserChallenges(path string) ([]*Challenge, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, nil
	}
	l := &loader{fsys: os.DirFS(filepath.Dir(path)), d: &Dungeon{}}
	cs := l.challenges(filepath.Base(path), UserPrefix)
	if len(l.errs) > 0 {
		return nil, errors.Join(l.errs...)
	}
	return cs, nil
}

// Challenge returns the challenge id of the dungeon.
func (d *Dungeon) Challenge(id string) *Challenge {
	for _, c := range d.Challenges {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// NewChallenge makes the challenge of a replay: its ID, name and rules
// (no number asked).
func NewChallenge(id, name, spec string) (*Challenge, error) {
	c, err := newChallenge(id, name, "", spec)
	if err != nil {
		return nil, err
	}
	if c.Ask != "" {
		return nil, fmt.Errorf("%s: a number expected, not %s", c.Ask, askNumber)
	}
	return c, nil
}

// rule returns the rule of kind of the run's challenge, if it has one.
func (g *Game) rule(kind ChallengeKind) (ChallengeRule, bool) {
	if g.Challenge == nil {
		return ChallengeRule{}, false
	}
	for _, r := range g.Challenge.Rules {
		if r.Kind == kind {
			return r, true
		}
	}
	return ChallengeRule{}, false
}

// forbiddenCommands are the commands 使用禁止 refuses.
var forbiddenCommands = []string{commandEquip, commandEat, commandDrink, commandRead, commandWave, commandThrow}

// challengeBlocks says whether the challenge refuses the command c on the
// item it (in pot, if not nil), and says so.
func (g *Game) challengeBlocks(it, pot *Item, c string) bool {
	r, ok := g.rule(ChallengeForbid)
	if !ok {
		return false
	}
	forbidden := slices.Contains(r.Categories, it.Def.Category) && slices.Contains(forbiddenCommands, c) ||
		c == commandPutIn && slices.Contains(r.Categories, CategoryPot)
	if forbidden {
		g.say("縛り（" + g.Challenge.Name + "）で、それはできない。")
	}
	return forbidden
}

// failChallenge ends the run: the player broke the challenge (why). No
// revival saves it.
func (g *Game) failChallenge(why string) {
	if g.Over != "" {
		return
	}
	why = "縛りを破った（" + why + "）"
	g.Over, g.Cleared, g.Ended = why, false, time.Now()
	g.say(why + "。")
	g.event("end false %s", why)
}

// synthesized is the player synthesizing: 合成なし fails.
func (g *Game) synthesized() {
	if _, ok := g.rule(ChallengeNoSynthesis); ok {
		g.failChallenge("合成した")
	}
}

// checkMaxHP fails 最大HP以下 as the max HP goes over it.
func (g *Game) checkMaxHP() {
	if r, ok := g.rule(ChallengeMaxHPAtMost); ok && g.MaxHP > r.N {
		g.failChallenge(fmt.Sprintf("最大HPが%dを超えた", r.N))
	}
}

// clearsChallenge says whether clearing keeps the challenge (最大HP以上),
// and why not.
func (g *Game) clearsChallenge() (string, bool) {
	if r, ok := g.rule(ChallengeMaxHPAtLeast); ok && g.MaxHP < r.N {
		return fmt.Sprintf("最大HPが%dに届かなかった", r.N), false
	}
	return "", true
}
