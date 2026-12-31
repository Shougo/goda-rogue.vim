package rogue

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The marks of a state file (debugstate.go; Shougo 2026-12-24): what has
// happened to a monster, an item or the player, which must not happen
// again (got up once, made to drop its item once), what it is about to do,
// and the counts of the floor. Without them, a scene read back went on
// another way than the one written. The tables are read both ways:
// writing the attributes, and reading them.

// markFlag is a mark that is there or not, markCount one of a number.
type (
	markFlag struct {
		attr string
		on   *bool
	}
	markCount struct {
		attr string
		n    *int
	}
)

// marksText are the attributes of the marks flags and counts that are set.
func marksText(flags []markFlag, counts []markCount) []string {
	var a []string
	for _, f := range flags {
		if *f.on {
			a = append(a, f.attr)
		}
	}
	for _, c := range counts {
		if *c.n > 0 {
			a = append(a, fmt.Sprintf("%s=%d", c.attr, *c.n))
		}
	}
	return a
}

// readMark sets the mark of the attribute a among flags and counts; it
// says whether a is one.
func readMark(flags []markFlag, counts []markCount, a string) (bool, error) {
	k, v, valued := strings.Cut(a, "=")
	for _, f := range flags {
		if f.attr == k && !valued {
			*f.on = true
			return true, nil
		}
	}
	for _, c := range counts {
		if c.attr == k {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return true, fmt.Errorf("%s=%q: 0 or more expected", k, v)
			}
			*c.n = n
			return true, nil
		}
	}
	return false, nil
}

// marks are the marks of a monster.
func (m *Monster) marks() ([]markFlag, []markCount) {
	flags := []markFlag{
		{"後から", &m.Spawned}, {"一巡中", &m.Early}, {"呼ばれた", &m.Called}, {"追手", &m.Hunter}, {"追跡", &m.tracking},
		{"復活済み", &m.Revived}, {"祈られた", &m.Prayed}, {"落とし済み", &m.robbed}, {"剥がれた", &m.stripped},
		{"呪われた", &m.hexed}, {"さび", &m.rusted}, {"転倒", &m.tripped}, {"待ち", &m.waits},
		{"化け姿", &m.posing}, {"分身", &m.splitOff}, {"トラばさみ", &m.snared},
	}
	counts := []markCount{
		{"召喚", &m.summons}, {"物忘れ", &m.lost}, {"荒らし", &m.muted}, {"息待ち", &m.breathWait},
		{"回復の端数", &m.regen}, {"組", &m.Set},
	}
	return flags, counts
}

// floorMarks are the counts of what m did on the floor.
func (m *Monster) floorMarks() map[string]*floorCount {
	return map[string]*floorCount{"振った無敵": &m.unhurts, "振ったレベル": &m.levelUps, "振った透明": &m.unseens,
		"仕掛けた罠": &m.trapsSet, "盗ませた": &m.steals}
}

// floorMarkNames are the keys of floorMarks, in the order written.
var floorMarkNames = []string{"振った無敵", "振ったレベル", "振った透明", "仕掛けた罠", "盗ませた"}

// monsterMarks are the attributes of the marks of m.
func (g *Game) monsterMarks(m *Monster) []string {
	a := marksText(m.marks())
	counts := m.floorMarks()
	for _, k := range floorMarkNames {
		if n := counts[k].on(g.Depth); n > 0 {
			a = append(a, fmt.Sprintf("%s=%d", k, n))
		}
	}
	if m.prayers > 0 && m.prayedOn == g.Depth {
		a = append(a, fmt.Sprintf("祈り=%d", m.prayers))
	}
	if m.Order != "" {
		a = append(a, "命令="+string(m.Order))
	}
	if m.copied != (stats{}) {
		a = append(a, fmt.Sprintf("写し=%d,%d", m.copied.attack, m.copied.defense))
	}
	if m.hasTarget {
		a = append(a, "目的="+pointText(m.target))
	}
	return append(a, g.heldMarks(m.heldFor, m.holder)...)
}

// heldMarks are the attributes of what is held for n turns more by the
// monster holder (none, if it is gone: it lets go).
func (g *Game) heldMarks(n int, holder *Monster) []string {
	if n <= 0 || !slices.Contains(g.Monsters, holder) {
		return nil
	}
	return []string{fmt.Sprintf("捕まり=%d", n), "捕まえ手=" + pointText(holder.Pos)}
}

// monsterMark sets the mark of the attribute a on m; it says whether a is
// one.
func (g *Game) monsterMark(m *Monster, a string) (bool, error) {
	flags, counts := m.marks()
	if ok, err := readMark(flags, counts, a); ok {
		return true, err
	}
	k, v, _ := strings.Cut(a, "=")
	if c := m.floorMarks()[k]; c != nil {
		c.floor = g.Depth
		return readMark(nil, []markCount{{k, &c.n}}, a)
	}
	var err error
	switch k {
	case "祈り":
		m.prayedOn = g.Depth
		return readMark(nil, []markCount{{k, &m.prayers}}, a)
	case "命令":
		for _, o := range orders {
			if string(o) == v {
				m.Order = o
				return true, nil
			}
		}
		err = fmt.Errorf("命令=%q", v)
	case "写し":
		var p Point
		if p, err = textPoint(v); err == nil {
			m.copied = stats{p.X, p.Y}
		}
	case "目的":
		m.target, err = textPoint(v)
		m.hasTarget = err == nil
	case "捕まり":
		return readMark(nil, []markCount{{k, &m.heldFor}}, a)
	case "捕まえ手":
		m.holder, err = holderAt(v)
	default:
		return false, nil
	}
	return true, err
}

// pointText is p as the attributes write it, and textPoint reads it.
func pointText(p Point) string { return fmt.Sprintf("%d,%d", p.X, p.Y) }

func textPoint(s string) (Point, error) {
	xs, ys, _ := strings.Cut(s, ",")
	x, err1 := strconv.Atoi(xs)
	y, err2 := strconv.Atoi(ys)
	if err1 != nil || err2 != nil {
		return Point{}, fmt.Errorf("x,y expected: %q", s)
	}
	return Point{x, y}, nil
}

// holderAt stands for the monster at the place s, until all of them are
// read (findHolders).
func holderAt(s string) (*Monster, error) {
	p, err := textPoint(s)
	if err != nil {
		return nil, err
	}
	return &Monster{Pos: p}, nil
}

// findHolders puts the monsters of the floor in the place of those of
// holderAt: what holds the player, and the monsters.
func (g *Game) findHolders() error {
	find := func(h **Monster) error {
		if *h == nil {
			return nil
		}
		m := g.MonsterAt((*h).Pos)
		if m == nil {
			return fmt.Errorf("state: 捕まえ手=%s: no monster there", pointText((*h).Pos))
		}
		*h = m
		return nil
	}
	if err := find(&g.heldBy); err != nil {
		return err
	}
	for _, m := range g.Monsters {
		if err := find(&m.holder); err != nil {
			return err
		}
	}
	return nil
}

// marks are the marks of an item.
func (it *Item) marks() ([]markFlag, []markCount) {
	return []markFlag{{"見破り", &it.Unmasked}, {"後から", &it.spawned}, {"一巡中", &it.early}, {"効いた", &it.used}, {"二つで効いた", &it.paired}},
		[]markCount{{"振った数", &it.Waved}}
}

// playerMarks are the marks of the player (the line 状態).
func (g *Game) playerMarks() ([]markFlag, []markCount) {
	return []markFlag{{"目薬", &g.Clear}, {"寝起き", &g.slept}, {"二歩目", &g.hasteSkip}},
		[]markCount{{"腹の端数", &g.hunger}, {"回復の端数", &g.regen}}
}
