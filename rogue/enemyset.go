package rogue

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// Sets of enemies (組, Shougo 2026-12-24: enemies whose abilities work
// together, for a harder dungeon without more HP and attack). A course
// says which come as a set, and how many sets a floor has:
//
//	組の数	16	30	1
//	組の数	31	40	1-2
//	組	16	25	1	kumo1 hachi2 hachi2
//	組	21	31	1	miko1 oni2 ryu2
//
// on its floors from the first number to the second; the third of 組 is
// its weight among those of the floor. The monsters of the sets are in
// place of as many of the floor's (敵の数 of floors.txt), which are never
// more for them. A set starts together in a room, not the player's, asleep
// or not together; it wakes together, and keeps together until it knows of
// the player. A floor of one big room or of a maze has none: there the
// player is before them as it arrives, with no order to choose.
//
// The same monsters put anywhere on the floor were no harder than those
// of its table for the careful bot (far 50F, 400 runs each: 49.5% and
// 47.5% cleared), and 37.8% together: it is the sets that count.

// EnemySet is a line 組 of a course.
type EnemySet struct {
	First, Last, Weight int
	IDs                 []string
}

// setCount is a line 組の数 of a course.
type setCount struct{ first, last, min, max int }

// maxSet is how many monsters a set has at most, and setReach how far from
// its first the others start, in tiles.
const (
	maxSet   = 5
	setReach = 6
)

// setFloors reads the floors a line 組 or 組の数 starts with.
func setFloors(d *Dungeon, l stateLine) (first, last int, err error) {
	first, err1 := stateInt(l, 0)
	last, err2 := stateInt(l, 1)
	if err1 != nil || err2 != nil || first < 1 || last < first || last > d.Floors {
		return 0, 0, fmt.Errorf("two floors of 1 to %d expected", d.Floors)
	}
	return first, last, nil
}

// parseSets reads a line 組 or 組の数 of c, a course of d.
func (c *Course) parseSets(d *Dungeon, l stateLine) error {
	first, last, err := setFloors(d, l)
	if err != nil {
		return err
	}
	rest := l.fields[2:]
	if l.key == "組の数" {
		lo, hi, err := parseSpan(stateLine{fields: rest})
		if err != nil {
			return err
		}
		c.setCounts = append(c.setCounts, setCount{first, last, lo, hi})
		return nil
	}
	w, err := stateInt(l, 2)
	if err != nil || w < 1 {
		return errors.New("a weight of 1 or more expected after the floors")
	}
	ids := rest[1:]
	if len(ids) < 2 || len(ids) > maxSet {
		return fmt.Errorf("the IDs of 2 to %d monsters expected", maxSet)
	}
	for _, id := range ids {
		if def := d.tableMonster(id); def == nil || def.Kind != "" {
			return fmt.Errorf("no monster of the floors %q", id)
		}
	}
	c.Sets = append(c.Sets, EnemySet{first, last, w, ids})
	return nil
}

// setsOn are the sets of the floor f of c.
func (c *Course) setsOn(f int) []EnemySet {
	var sets []EnemySet
	for _, s := range c.Sets {
		if on(f, s.First, s.Last) {
			sets = append(sets, s)
		}
	}
	return sets
}

// setCountOn is the least and the most sets of the floor f of c (the first
// line that has it).
func (c *Course) setCountOn(f int) (least, most int) {
	for _, n := range c.setCounts {
		if on(f, n.first, n.last) {
			return n.min, n.max
		}
	}
	return 0, 0
}

// checkSets checks the lines 組 and 組の数 of c, all read: each floor with
// a number of sets has some to choose from, and none is left unused.
func (c *Course) checkSets() error {
	if len(c.Sets) > 0 && len(c.setCounts) == 0 {
		return errors.New("組 without 組の数")
	}
	for f := c.Start; f <= c.End; f++ {
		if _, most := c.setCountOn(f); most > 0 && len(c.setsOn(f)) == 0 {
			return fmt.Errorf("組の数: no 組 on %dF", f)
		}
	}
	return nil
}

// placeSets puts the sets of enemies of the new floor (none without a
// course that has them), start the player's room, and returns how many
// monsters they are.
func (g *Game) placeSets(rng *rand.Rand, rooms []int, start int) int {
	c := g.Dungeon.course
	if c == nil || len(c.Sets) == 0 || g.Level.Maze || len(rooms) < 2 {
		return 0
	}
	least, most := c.setCountOn(g.Depth)
	sets := c.setsOn(g.Depth)
	total := 0
	for _, s := range sets {
		total += s.Weight
	}
	var away []int
	for _, i := range rooms {
		if i != start {
			away = append(away, i)
		}
	}
	placed := 0
	for n := range between(rng, least, most) {
		k, i := rng.IntN(total), 0
		for k >= sets[i].Weight {
			k -= sets[i].Weight
			i++
		}
		placed += g.placeSet(rng, sets[i], n+1, away)
	}
	return placed
}

// placeSet puts the monsters of s in one of the rooms, near each other and
// all asleep or none, as the set n of the floor; it returns how many
// there was room for.
func (g *Game) placeSet(rng *rand.Rand, s EnemySet, n int, rooms []int) int {
	g.event("set %s", strings.Join(s.IDs, " "))
	var lead *Monster
	placed := 0
	for _, id := range s.IDs {
		m := g.deepen(newMonster(g.Dungeon.Monster(id)))
		m.Set = n
		if lead == nil {
			lead = m
			m.Pos = g.spot(rng, rooms)
			m.Dozing = m.dozes(rng)
		} else {
			p, ok := g.nearInSight(rng, lead.Pos)
			if !ok {
				break
			}
			m.Pos, m.Dozing = p, lead.Dozing
		}
		g.Monsters = append(g.Monsters, m)
		placed++
	}
	return placed
}

// nearInSight returns a free tile that p sees, 2 tiles from it or, with
// none, up to setReach.
func (g *Game) nearInSight(rng *rand.Rand, p Point) (Point, bool) {
	for r := 2; r <= setReach; r++ {
		q, ok := g.find(func() Point {
			return p.Add(Point{rng.IntN(2*r+1) - r, rng.IntN(2*r+1) - r})
		}, needFree)
		if ok && g.sees(p, q) {
			return q, true
		}
	}
	return Point{}, false
}

// setLead is the one the set of m keeps to: the first of it still on the
// floor; nil for m itself, or with no set.
func (g *Game) setLead(m *Monster) *Monster {
	if m.Set == 0 {
		return nil
	}
	i := slices.IndexFunc(g.Monsters, func(f *Monster) bool { return f.Set == m.Set })
	if i < 0 || g.Monsters[i] == m {
		return nil
	}
	return g.Monsters[i]
}

// wakeSets wakes all of a set of which one is awake.
func (g *Game) wakeSets() {
	for _, m := range g.Monsters {
		if m.Set == 0 || m.Dozing {
			continue
		}
		for _, f := range g.Monsters {
			if f.Set == m.Set {
				f.Dozing = false
			}
		}
	}
}
