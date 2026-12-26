// Command floors prints, for each floor of a dungeon, the monsters that
// appear there (monster_table.txt) and the spread of their numbers: the
// least, the median and the most HP, attack, defense and EXP, and the
// mean HP and attack weighted by how often each appears. It is for
// comparing the spread on a floor with other games (Shougo 2026-11-29:
// are the ranks too narrow?).
//
//	go run ./cmd/floors -dungeon far
//
// With -monsters, it prints how often each monster appears instead, and
// with -items how often each item lies on the floor; with -against, only
// what an edit of the data changed (Shougo 2026-12-26: to see a slip in a
// table before the bots measure it):
//
//	go run ./cmd/floors -dungeon far -course 50f -monsters -floors 31-50
//	go run ./cmd/floors -dungeon cave -monsters -items -against HEAD
//
// The output is tab-separated, one line a floor; -monsters and -items put
// floors in a row that are alike on one line, -items for each kind of items
// in turn. It tells what appears, not how hard that is: cmd/analyze does. The
// numbers of the monsters are those of monsters.txt and strengths.txt,
// without what a deep floor adds (rules.txt 深さ補正).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Shougo/goda-rogue.vim/cmd/internal/against"
	"github.com/Shougo/goda-rogue.vim/rogue"
)

// options are what to print.
type options struct {
	names, monsters, items bool
	// first and last are the floors to print (0 for all).
	first, last int
}

func main() {
	dungeon := flag.String("dungeon", "cave", "the dungeon: the ID of a built-in one, or the directory of a user's")
	course := flag.String("course", "", "a course of the dungeon, by its ID (rogue/course.go)")
	before := flag.String("against", "", "print only what differs from this: "+against.Usage)
	floors := flag.String("floors", "", "the floors to print: one, or first-last")
	var o options
	flag.BoolVar(&o.names, "names", false, "also print the names of the monsters (without -monsters and -items)")
	flag.BoolVar(&o.monsters, "monsters", false, "print how often each monster appears, of those by monster_table.txt, and the sets of enemies (組)")
	flag.BoolVar(&o.items, "items", false, "print how often each item is the one lying on the floor, by kind: not in shops, nor the guaranteed ones")
	flag.Parse()
	if err := run(os.Stdout, *dungeon, *course, *before, *floors, o); err != nil {
		fmt.Fprintln(os.Stderr, "floors:", err)
		os.Exit(1)
	}
}

// run prints what o says of the dungeon, as its course plays it if not "",
// against another if not "".
func run(w io.Writer, dungeon, course, before, floors string, o options) error {
	if floors != "" {
		a, b, isSpan := strings.Cut(floors, "-")
		if !isSpan {
			b = a
		}
		var err1, err2 error
		o.first, err1 = strconv.Atoi(a)
		o.last, err2 = strconv.Atoi(b)
		if err1 != nil || err2 != nil || o.first < 1 || o.last < o.first {
			return fmt.Errorf("-floors: a floor or first-last expected, not %q", floors)
		}
	}
	d, err := rogue.LoadNamed(dungeon)
	if err != nil {
		return err
	}
	if course != "" {
		if d, err = d.PlayCourse(course); err != nil {
			return err
		}
	}
	var old *rogue.Dungeon
	if before != "" {
		if old, err = against.Load(dungeon, course, before); err != nil {
			return err
		}
	}
	return write(w, d, old, o)
}

// write prints what o says of d, or only what differs from old if not nil.
func write(w io.Writer, d, old *rogue.Dungeon, o options) error {
	first, last := d.FirstFloor(), d.Floors
	if old != nil {
		first, last = min(first, old.FirstFloor()), max(last, old.Floors)
	}
	if o.first > 0 {
		if o.first > last || o.last < first {
			return fmt.Errorf("-floors: the dungeon has %d-%dF", first, last)
		}
		first, last = max(first, o.first), min(last, o.last)
	}
	type table struct {
		head []string
		// rows are what gives a line for the floor f, without it (nil for
		// none), one after the other over all the floors; merge says to
		// put floors in a row that are alike on one line.
		rows  []func(f int) []string
		merge bool
	}
	var tables []table
	if o.monsters {
		tables = append(tables, table{
			[]string{"floor", "kinds", "hp_mean", "atk_mean", "monsters", "sets"},
			[]func(int) []string{func(f int) []string { return monsterLine(d, old, f) }}, true})
	}
	if o.items {
		var rows []func(int) []string
		for _, c := range rogue.Categories() {
			rows = append(rows, func(f int) []string { return itemLine(d, old, f, c) })
		}
		tables = append(tables, table{[]string{"floor", "kind", "share", "items"}, rows, true})
	}
	if len(tables) == 0 {
		head := []string{"floor", "kinds"}
		for _, s := range []string{"hp", "atk", "def", "exp"} {
			head = append(head, s+"_min", s+"_med", s+"_max")
		}
		head = append(head, "hp_mean", "atk_mean")
		if o.names {
			head = append(head, "names")
		}
		tables = append(tables, table{head, []func(int) []string{func(f int) []string { return spreadLine(d, old, f, o.names) }}, false})
	}
	for i, t := range tables {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, strings.Join(t.head, "\t"))
		printed := false
		for _, row := range t.rows {
			for f := first; f <= last; {
				line, end := row(f), f
				for t.merge && end < last && slices.Equal(line, row(end+1)) {
					end++
				}
				name := strconv.Itoa(f)
				if end > f {
					name += "-" + strconv.Itoa(end)
				}
				if line != nil {
					fmt.Fprintln(w, name+"\t"+strings.Join(line, "\t"))
					printed = true
				}
				f = end + 1
			}
		}
		if printed {
			continue
		}
		if old == nil {
			fmt.Fprintln(w, "# nothing lies on these floors")
			continue
		}
		fmt.Fprint(w, "# no difference here")
		if d.Hash != old.Hash {
			fmt.Fprint(w, ", but the data files differ in something else")
		}
		fmt.Fprintln(w)
	}
	return nil
}

// change is the cell for a value that was old: both, where they differ.
func change(old, now string) string {
	if old == now {
		return now
	}
	return old + "→" + now
}

// spreadLine is the line of the floor f of d, its cells against those of
// old if not nil, and none if they are the same.
func spreadLine(d, old *rogue.Dungeon, f int, names bool) []string {
	line := spread(d, f, names)
	if old == nil {
		return line
	}
	was := spread(old, f, names)
	if slices.Equal(was, line) {
		return nil
	}
	for i := range line {
		line[i] = change(was[i], line[i])
	}
	return line
}

// spread is the line of the floor f, without it.
func spread(d *rogue.Dungeon, f int, names bool) []string {
	defs, weights := d.FloorMonsters(f)
	line := []string{fmt.Sprint(len(defs))}
	for _, get := range []func(*rogue.MonsterDef) int{
		func(m *rogue.MonsterDef) int { return m.HP },
		func(m *rogue.MonsterDef) int { return m.Attack },
		func(m *rogue.MonsterDef) int { return m.Defense },
		func(m *rogue.MonsterDef) int { return m.EXP },
	} {
		var v []int
		for _, m := range defs {
			v = append(v, get(m))
		}
		slices.Sort(v)
		if len(v) == 0 {
			line = append(line, "-", "-", "-")
			continue
		}
		line = append(line, fmt.Sprint(v[0]), fmt.Sprint(v[len(v)/2]), fmt.Sprint(v[len(v)-1]))
	}
	hp, atk := means(defs, weights)
	line = append(line, hp, atk)
	if names {
		var n []string
		for _, m := range defs {
			n = append(n, m.Name)
		}
		line = append(line, strings.Join(n, " "))
	}
	return line
}

// means are the mean HP and attack of the monsters, by their weights.
func means(defs []*rogue.MonsterDef, weights []int) (hp, atk string) {
	var w, h, a int
	for i, m := range defs {
		w += weights[i]
		h += weights[i] * m.HP
		a += weights[i] * m.Attack
	}
	if w == 0 {
		return "-", "-"
	}
	return fmt.Sprintf("%.1f", float64(h)/float64(w)), fmt.Sprintf("%.1f", float64(a)/float64(w))
}
