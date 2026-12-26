package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// share is how often a thing (a monster, a set of enemies, an item) is the
// one that comes.
type share struct {
	id, name string
	// weight is what the tables say of it, part its share of all, of 1.
	weight int
	part   float64
	// note tells what else of it changed ("" for nothing).
	note string
}

// percent is the share p of 1 to print.
func percent(p float64) string {
	if p == 0 {
		return "0%"
	}
	return fmt.Sprintf("%.1f%%", p*100)
}

// list is the shares in one cell, the most frequent first, those alike
// together: "33.3%: a b, 16.7%: c".
func list(shares []share) string {
	shares = slices.Clone(shares)
	slices.SortStableFunc(shares, func(a, b share) int { return cmp.Compare(b.weight, a.weight) })
	var b strings.Builder
	for i, s := range shares {
		switch {
		case i > 0 && shares[i-1].weight == s.weight:
		case i > 0:
			b.WriteString(", ")
			fallthrough
		default:
			b.WriteString(percent(s.part) + ":")
		}
		b.WriteString(" " + s.name)
	}
	return cmp.Or(b.String(), "-")
}

// diff is the shares that an edit changed, in one cell, the most changed
// first: those of another weight in the tables, or with a note. The others
// come more or less often only because of these: one factor tells it for
// all. "" says that no share changed.
func diff(old, now []share) string {
	type pair struct {
		was, is share
	}
	var edited []pair
	// Before and after, the share of those not edited.
	var was, is float64
	add := func(o, n share) {
		if o.weight == n.weight && n.note == "" {
			was += o.part
			is += n.part
			return
		}
		if n.note == "" && math.Abs(o.part-n.part) < 1e-9 {
			return
		}
		edited = append(edited, pair{o, n})
	}
	for _, n := range now {
		o := share{}
		if i := slices.IndexFunc(old, func(s share) bool { return s.id == n.id }); i >= 0 {
			o = old[i]
		}
		add(o, n)
	}
	for _, o := range old {
		if !slices.ContainsFunc(now, func(s share) bool { return s.id == o.id }) {
			add(o, share{id: o.id, name: o.name})
		}
	}
	slices.SortStableFunc(edited, func(a, b pair) int {
		return cmp.Compare(math.Abs(b.is.part-b.was.part), math.Abs(a.is.part-a.was.part))
	})
	var s []string
	for _, p := range edited {
		s = append(s, p.is.name+" "+change(percent(p.was.part), percent(p.is.part))+p.is.note)
	}
	if was > 0 && math.Abs(is/was-1) >= 0.0005 {
		who := "others"
		if len(edited) == 0 {
			who = "all"
		}
		s = append(s, fmt.Sprintf("(%s x%.3f)", who, is/was))
	}
	return strings.Join(s, ", ")
}

// monsterShares are the monsters of the floor f of d.
func monsterShares(d *rogue.Dungeon, f int) []share {
	defs, weights := d.FloorMonsters(f)
	total := 0
	for _, w := range weights {
		total += w
	}
	var shares []share
	for i, m := range defs {
		shares = append(shares, share{id: m.ID, name: m.Name, weight: weights[i], part: float64(weights[i]) / float64(total)})
	}
	return shares
}

// setShares are the sets of enemies of the floor f of d, and how many come.
func setShares(d *rogue.Dungeon, f int) ([]share, string) {
	sets, least, most := d.FloorSets(f)
	total := 0
	for _, s := range sets {
		total += s.Weight
	}
	var shares []share
	for _, s := range sets {
		var names []string
		for _, id := range s.IDs {
			names = append(names, d.Monster(id).Name)
		}
		shares = append(shares, share{id: strings.Join(s.IDs, " "), name: strings.Join(names, "+"),
			weight: s.Weight, part: float64(s.Weight) / float64(total)})
	}
	if least == most {
		return shares, fmt.Sprint(most)
	}
	return shares, fmt.Sprintf("%d-%d", least, most)
}

// monsterLine is the line of the floor f of d for -monsters: only what
// differs from old, if not nil, and none if nothing does.
func monsterLine(d, old *rogue.Dungeon, f int) []string {
	defs, weights := d.FloorMonsters(f)
	kinds := fmt.Sprint(len(defs))
	hp, atk := means(defs, weights)
	shares := monsterShares(d, f)
	sets, count := setShares(d, f)
	if old == nil {
		cell := "-"
		if len(sets) > 0 {
			cell = count + " of " + list(sets)
		}
		return []string{kinds, hp, atk, list(shares), cell}
	}
	oldDefs, oldWeights := old.FloorMonsters(f)
	for i, m := range defs {
		if j := slices.IndexFunc(oldDefs, func(o *rogue.MonsterDef) bool { return o.ID == m.ID }); j >= 0 {
			shares[i].note = numbers(oldDefs[j], m)
		}
	}
	oldHP, oldAtk := means(oldDefs, oldWeights)
	oldSets, oldCount := setShares(old, f)
	monsters, setCell := diff(monsterShares(old, f), shares), diff(oldSets, sets)
	if oldCount != count {
		setCell = strings.TrimSuffix(change(oldCount, count)+" of "+setCell, " of ")
	}
	if monsters == "" && setCell == "" {
		return nil
	}
	return []string{change(fmt.Sprint(len(oldDefs)), kinds), change(oldHP, hp), change(oldAtk, atk),
		cmp.Or(monsters, "-"), cmp.Or(setCell, "-")}
}

// numbers tells the numbers of m that are not those of old.
func numbers(old, m *rogue.MonsterDef) string {
	var s []string
	for _, n := range []struct {
		name     string
		was, now int
	}{
		{"HP", old.HP, m.HP}, {"atk", old.Attack, m.Attack}, {"def", old.Defense, m.Defense}, {"exp", old.EXP, m.EXP},
	} {
		if n.was != n.now {
			s = append(s, fmt.Sprintf("%s %d→%d", n.name, n.was, n.now))
		}
	}
	if len(s) == 0 {
		return ""
	}
	return " [" + strings.Join(s, " ") + "]"
}

// itemShares are the items of the kind c on the floor f of d, and how often
// one of them comes, of 1.
func itemShares(d *rogue.Dungeon, f int, c rogue.Category) (items []share, part float64) {
	for _, s := range d.FloorItems(f) {
		if s.Def.Category == c {
			items = append(items, share{id: s.Def.ID, name: s.Def.Name, weight: s.Weight, part: s.Share})
			part += s.Share
		}
	}
	return items, part
}

// itemLine is the line of the floor f of d for -items and the kind c: only
// what differs from old, if not nil, and nil if nothing does.
func itemLine(d, old *rogue.Dungeon, f int, c rogue.Category) []string {
	items, part := itemShares(d, f, c)
	if old == nil {
		if len(items) == 0 {
			return nil
		}
		return []string{string(c), percent(part), list(items)}
	}
	was, oldPart := itemShares(old, f, c)
	cell := diff(was, items)
	if cell == "" {
		return nil
	}
	return []string{string(c), change(percent(oldPart), percent(part)), cell}
}
