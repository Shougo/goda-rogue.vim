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
	// Monster is the kind of the ally 仲間を失わない starts with.
	Monster string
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
	// ChallengeKeepAllies: the run starts with an ally (a 鼠, or the
	// kind of its argument), and fails as one is lost: defeated, or left
	// on a floor; parting is refused with one ally (Shougo 2026-12-01).
	ChallengeKeepAllies ChallengeKind = "仲間を失わない"
)

// firstAlly is the kind of the ally 仲間を失わない starts with, unless it
// says.
const firstAlly = "nezumi1"

// parseChallenge parses the rules of a challenge: kinds or kind:argument,
// separated by spaces.
func parseChallenge(spec string) ([]ChallengeRule, error) {
	var rules []ChallengeRule
	for w := range strings.FieldsSeq(spec) {
		kind, arg, hasArg := strings.Cut(w, ":")
		r := ChallengeRule{Kind: ChallengeKind(kind)}
		switch r.Kind {
		case ChallengeNoSynthesis, ChallengeNoRevival:
			if hasArg {
				return nil, fmt.Errorf("%s: no argument", kind)
			}
		case ChallengeKeepAllies:
			r.Monster = firstAlly
			if hasArg {
				if arg == "" {
					return nil, fmt.Errorf("%s: no monster", kind)
				}
				r.Monster = arg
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
			for c := range strings.SplitSeq(arg, ",") {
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
// dungeon: their IDs are user/ and theirs. No file, none. With an error,
// those that could be read come too.
func UserChallenges(path string) ([]*Challenge, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, nil
	}
	l := &loader{fsys: os.DirFS(filepath.Dir(path)), d: &Dungeon{}}
	cs := l.challenges(filepath.Base(path), UserPrefix)
	return cs, errors.Join(l.errs...)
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
	forbidden := g.challengeForbids(it, c)
	if forbidden {
		g.sayf("縛り（%s）で、それはできない。", g.Challenge.Name)
	}
	return forbidden
}

// challengeForbids says whether the challenge refuses the command c on
// the item it (使用禁止), saying nothing: the bots ask it.
func (g *Game) challengeForbids(it *Item, c string) bool {
	r, ok := g.rule(ChallengeForbid)
	if !ok {
		return false
	}
	return slices.Contains(r.Categories, it.Def.Category) && slices.Contains(forbiddenCommands, c) ||
		c == commandPutIn && slices.Contains(r.Categories, CategoryPot)
}

// failChallenge ends the run: the player broke the challenge (the format
// why with args). No revival saves it.
func (g *Game) failChallenge(why string, args ...any) {
	if g.Over != "" {
		return
	}
	g.Cleared, g.Ended = false, time.Now()
	g.setOver(why, args...)
}

// askedChallenge is the challenge of the run as a new one takes it: its ID
// ("" for none), and the number the player gave it (0 for one that asks
// none).
func (g *Game) askedChallenge() (string, int) {
	if g.Challenge == nil {
		return "", 0
	}
	def := g.Dungeon.Challenge(g.Challenge.ID)
	if def == nil {
		// (Of a replay: not one of the dungeon now.)
		return "", 0
	}
	if def.Ask == "" {
		return def.ID, 0
	}
	r, _ := g.rule(def.Ask)
	return def.ID, r.N
}

// synthesized is the player synthesizing: 合成なし fails.
func (g *Game) synthesized() {
	if _, ok := g.rule(ChallengeNoSynthesis); ok {
		g.failChallenge("縛りを破った（合成した）")
	}
}

// checkMaxHP fails 最大HP以下 as the max HP goes over it.
func (g *Game) checkMaxHP() {
	if r, ok := g.rule(ChallengeMaxHPAtMost); ok && g.MaxHP > r.N {
		g.failChallenge("縛りを破った（最大HPが%dを超えた）", r.N)
	}
}

// clearsChallenge says whether clearing keeps the challenge (最大HP以上);
// if not, the run is over so.
func (g *Game) clearsChallenge() bool {
	if r, ok := g.rule(ChallengeMaxHPAtLeast); ok && g.MaxHP < r.N {
		g.failChallenge("縛りを破った（最大HPが%dに届かなかった）", r.N)
		return false
	}
	return true
}

// takeChallenge makes c the challenge of the run, as it starts (a run or
// its replay): 仲間を失わない brings its ally next to the player,
// but on a course that starts with allies.
func (g *Game) takeChallenge(c *Challenge) error {
	g.Challenge = c
	for _, it := range g.Inventory {
		// (使用禁止: the gear of 最初の装備 it forbids comes off.)
		if slices.Contains(g.Dungeon.Rules.FirstGear, it.Def.ID) && g.challengeForbids(it, commandEquip) {
			it.Equipped = false
		}
	}
	r, ok := g.rule(ChallengeKeepAllies)
	if !ok {
		return nil
	}
	if err := c.checkFor(g.Dungeon); err != nil {
		return err
	}
	if co := g.Dungeon.course; co != nil && len(co.Allies) > 0 {
		// (A course of companions: those are not to be lost.)
		return nil
	}
	m := newMonster(g.Dungeon.Monster(r.Monster))
	m.Ally, m.Order = true, OrderFollow
	if p, ok := g.freeNear(); ok {
		m.Pos = p
		g.Monsters = append(g.Monsters, m)
		g.sayf("%sが仲間になった。", m.Name)
	}
	return nil
}

// lostAlly is the ally m lost (the format why, of its name): 仲間を失わない
// fails.
func (g *Game) lostAlly(m *Monster, why string) {
	if _, ok := g.rule(ChallengeKeepAllies); ok {
		g.failChallenge(why, m.Name)
	}
}

// checkFor says whether c can be the challenge of a run of d: the ally
// of 仲間を失わない is a monster of d.
func (c *Challenge) checkFor(d *Dungeon) error {
	for _, r := range c.Rules {
		if r.Kind != ChallengeKeepAllies {
			continue
		}
		if def := d.Monster(r.Monster); def == nil || def.Kind != "" {
			return fmt.Errorf("challenge %q: %s: no monster %q", c.ID, r.Kind, r.Monster)
		}
	}
	return nil
}
