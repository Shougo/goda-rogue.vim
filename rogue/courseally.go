package rogue

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// A course may start the run with companions (仲間, Shougo 2026-12-24, as
// the parallel plays of Shiren 6 made by its makers): a line each, the
// monster and how far it has grown (Shougo 2026-12-24):
//
//	仲間	oni1 レベル=5
//	仲間	nezumi2 HP=60 攻撃=20 防御=10
//
// レベル: as if it had come to that level from its first, by the growth
// table of its kind, with the EXP of it. HP (the max too), 攻撃 and 防御:
// that number, whatever the level gives. They come by the player on
// the first floor of the course, in place of the 最初の仲間 of rules.txt.

// CourseAlly is a line 仲間 of a course.
type CourseAlly struct {
	// Monster is the ID of its kind.
	Monster string
	// Level is its level (1 without it).
	Level int
	// HP, Attack and Defense are its own, nil for those of its level.
	HP, Attack, Defense *int
}

// parseCourseAlly reads a line 仲間 of a course of d.
func parseCourseAlly(d *Dungeon, l stateLine) (CourseAlly, error) {
	a := CourseAlly{Level: 1}
	if len(l.fields) == 0 {
		return a, errors.New("a monster expected")
	}
	a.Monster = l.fields[0]
	def := d.Monster(a.Monster)
	if def == nil {
		return a, fmt.Errorf("no monster %q", a.Monster)
	}
	if def.Kind != "" {
		// (As the staff of 仲間: not a shopkeeper nor a guard.)
		return a, fmt.Errorf("%q cannot be an ally", a.Monster)
	}
	for _, f := range l.fields[1:] {
		k, v, _ := strings.Cut(f, "=")
		n, err := strconv.Atoi(v)
		least := 1
		switch k {
		case "レベル":
			a.Level = n
			if top := len(d.Growth[def.Growth]) + 1; n > top {
				return a, fmt.Errorf("%s: level %d at most", f, top)
			}
		case "HP":
			a.HP = &n
		case "攻撃":
			a.Attack, least = &n, 0
		case "防御":
			a.Defense, least = &n, 0
		default:
			return a, fmt.Errorf("レベル=, HP=, 攻撃= or 防御=, not %q", f)
		}
		if err != nil || n < least {
			return a, fmt.Errorf("a number of %d or more expected: %q", least, f)
		}
	}
	return a, nil
}

// courseAlly makes the ally a of g's course, as the run starts.
func (g *Game) courseAlly(a CourseAlly) *Monster {
	m := newMonster(g.Dungeon.Monster(a.Monster))
	m.Ally, m.Order = true, OrderFollow
	// (A double has the player's attack and defense; no correction by
	// depth, an ally.)
	g.deepen(m)
	for _, gr := range g.Dungeon.Growth[m.Def.Growth][:a.Level-1] {
		m.grow(gr)
		m.Gained = gr.EXP
	}
	if a.HP != nil {
		m.HP, m.MaxHP = *a.HP, *a.HP
	}
	if a.Attack != nil {
		m.Attack = *a.Attack
	}
	if a.Defense != nil {
		m.Defense = *a.Defense
	}
	return m
}

// freeNear returns a free walkable tile next to the player, or where all
// are taken (a start by a wall, among monsters), the nearest in its room.
func (g *Game) freeNear() (Point, bool) {
	if p, ok := g.freeNeighbor(g.Player); ok {
		return p, true
	}
	i := g.Level.RoomAt(g.Player)
	if i < 0 {
		return Point{}, false
	}
	r := g.Level.Rooms[i]
	var at Point
	best := -1
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			p := Point{x, y}
			if d := chebyshev(p, g.Player); (best < 0 || d < best) && g.Level.At(p).Walkable() && g.free(p) {
				at, best = p, d
			}
		}
	}
	return at, best >= 0
}
