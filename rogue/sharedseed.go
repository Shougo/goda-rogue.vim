package rogue

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// A seed to share (Shougo 2026-12-31: another version must not make other
// floors without a word): the seed, the dungeon (and its course), the
// version of the game and a check of the floors, as
// "12345#far:99f#0.5.0#3f9a2c1b". Given to another game, the floors it makes
// of the seed are checked against the check.

// sharedSeed is a seed shared, read.
type sharedSeed struct {
	seed, dungeon, course, version, check string
}

var sharedSeedForm = regexp.MustCompile(`^(.+)#([^#:]+)(?::([^#]+))?#([^#]+)#([0-9a-f]{8})$`)

// The errors of a seed shared.
var (
	// errSeedForm: "#" in it, but not a seed to share: cut, say.
	errSeedForm = errors.New("not a whole shared seed")
	// errSeedFloors: this game makes other floors of it.
	errSeedFloors = errors.New("this game makes other floors of the seed")
)

// isShared says whether the text s is meant as a seed to share: one with a
// "#", also one broken (never taken as a seed of its own: it would make
// other floors).
func isShared(s string) bool { return strings.Contains(s, "#") }

// parseSharedSeed reads the seed to share s.
func parseSharedSeed(s string) (sharedSeed, error) {
	m := sharedSeedForm.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return sharedSeed{}, fmt.Errorf("%w: %q", errSeedForm, s)
	}
	return sharedSeed{seed: m[1], dungeon: m[2], course: m[3], version: m[4], check: m[5]}, nil
}

// String is s as it is shared.
func (s sharedSeed) String() string {
	place := s.dungeon
	if s.course != "" {
		place += ":" + s.course
	}
	return strings.Join([]string{s.seed, place, s.version, s.check}, "#")
}

// find loads the dungeon of s, on its course, and checks that its floors
// are those of the game that shared it.
func (s sharedSeed) find() (*Dungeon, *Course, error) {
	base, err := loadDungeon(s.dungeon)
	if err != nil {
		return nil, nil, fmt.Errorf("dungeon %q: %w", s.dungeon, err)
	}
	d, err := courseOf(base, s.course)
	if err != nil {
		return nil, nil, err
	}
	if floorsCheck(d, s.seed) != s.check {
		return nil, nil, fmt.Errorf("%w: it is of the version %s, this is %s", errSeedFloors, s.version, Version())
	}
	return base, d.course, nil
}

// shareSeed is the seed of a run of d, to share.
func shareSeed(d *Dungeon, seed string) sharedSeed {
	s := sharedSeed{seed: seed, dungeon: d.ID, version: Version(), check: floorsCheck(d, seed)}
	if d.course != nil {
		s.course = d.course.ID
	}
	return s
}

// SharedSeed is the seed of the run g to share; "" for a problem, which has
// none.
func (g *Game) SharedSeed() string {
	if g.Problem != nil {
		return ""
	}
	if g.sharedSeed == "" {
		g.sharedSeed = shareSeed(g.Dungeon, g.Seed).String()
	}
	return g.sharedSeed
}

// floorsCheck is a check of all the floors of d with the seed, made one
// after the other: their tiles, items, traps and monsters. The hash of the
// files would not tell a change of the code that makes them. (Some 50 ms for
// 99 floors.)
func floorsCheck(d *Dungeon, seed string) string {
	h := sha256.New()
	for g := NewGame(d, seed); ; g.descend() {
		fmt.Fprintln(h, g.Depth, g.Player, g.Stairs, g.Level.Tiles)
		for _, it := range g.Items {
			fmt.Fprintln(h, it.Def.ID, it.Pos, it.Upgrade, it.Seals, it.Cursed)
		}
		for _, t := range g.Traps {
			fmt.Fprintln(h, t.Def.ID, t.Pos)
		}
		for _, m := range g.Monsters {
			fmt.Fprintln(h, m.Def.ID, m.Pos)
		}
		if g.Depth >= d.Floors || g.Over != "" {
			return fmt.Sprintf("%x", h.Sum(nil)[:4])
		}
	}
}

// takeSharedSeed puts a seed shared in the options of a run (dungeon, course
// and seed), and returns the version it is of; one of another dungeon or
// course than those given, or whose floors are others here, is an error. A
// seed that is not shared stays as it is.
func takeSharedSeed(dungeon, course, seed *string) (string, error) {
	if !isShared(*seed) {
		return "", nil
	}
	s, err := parseSharedSeed(*seed)
	if err != nil {
		return "", err
	}
	if *dungeon != "" && *dungeon != s.dungeon || *course != "" && *course != s.course {
		return "", fmt.Errorf("the seed is of the dungeon %q, course %q", s.dungeon, s.course)
	}
	if _, _, err := s.find(); err != nil {
		return "", err
	}
	*dungeon, *course, *seed = s.dungeon, s.course, s.seed
	return s.version, nil
}

// tellVersion says that the seed of the run is of another version, whose
// floors are the same.
func (g *Game) tellVersion(version string) {
	if version != "" && version != Version() {
		g.sayf("シードは別の版のもの（%s、こちらは %s）。階は同じだが、ほかは違うかもしれない。", version, Version())
	}
}
