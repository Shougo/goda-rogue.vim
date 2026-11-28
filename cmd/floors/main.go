// Command floors prints, for each floor of a dungeon, the monsters that
// appear there (monster_table.txt) and the spread of their numbers: the
// least, the median and the most HP, attack, defense and EXP, and the
// mean HP and attack weighted by how often each appears. It is for
// comparing the spread on a floor with other games (Shougo 2026-11-29:
// are the ranks too narrow?).
//
//	go run ./cmd/floors -dungeon far
//
// The output is tab-separated, one line a floor.
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

func main() {
	dungeon := flag.String("dungeon", "cave", "the dungeon (a built-in one)")
	names := flag.Bool("names", false, "also print the names of the monsters")
	flag.Parse()
	d, err := rogue.LoadBuiltin(*dungeon)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	head := []string{"floor", "kinds"}
	for _, s := range []string{"hp", "atk", "def", "exp"} {
		head = append(head, s+"_min", s+"_med", s+"_max")
	}
	head = append(head, "hp_mean", "atk_mean")
	if *names {
		head = append(head, "names")
	}
	fmt.Println(strings.Join(head, "\t"))
	for f := 1; f <= d.Floors; f++ {
		fmt.Println(strings.Join(floor(d, f, *names), "\t"))
	}
}

// floor is the line of the floor f.
func floor(d *rogue.Dungeon, f int, names bool) []string {
	weights := map[string]int{}
	var ids []string
	for _, r := range d.MonsterRows {
		if f < r.First || f > r.Last || r.Weight <= 0 {
			continue
		}
		if _, ok := weights[r.ID]; !ok {
			ids = append(ids, r.ID)
		}
		weights[r.ID] += r.Weight
	}
	var defs []*rogue.MonsterDef
	for _, id := range ids {
		if m := d.Monster(id); m != nil {
			defs = append(defs, m)
		}
	}
	line := []string{fmt.Sprint(f), fmt.Sprint(len(defs))}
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
	var w, hp, atk int
	for _, m := range defs {
		w += weights[m.ID]
		hp += weights[m.ID] * m.HP
		atk += weights[m.ID] * m.Attack
	}
	if w == 0 {
		line = append(line, "-", "-")
	} else {
		line = append(line, fmt.Sprintf("%.1f", float64(hp)/float64(w)), fmt.Sprintf("%.1f", float64(atk)/float64(w)))
	}
	if names {
		var n []string
		for _, m := range defs {
			n = append(n, m.Name)
		}
		line = append(line, strings.Join(n, " "))
	}
	return line
}
