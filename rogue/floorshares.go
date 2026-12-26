package rogue

import (
	"cmp"
	"slices"
)

// What the tables of a dungeon, or of the course it plays, give on each of
// its floors: for cmd/floors, to see an edit of the tables before any bot
// measures it (Shougo 2026-12-26).

// FirstFloor is the first floor of d: its course's (階), or 1.
func (d *Dungeon) FirstFloor() int {
	if d.course != nil {
		return d.course.Start
	}
	return 1
}

// hasFloor says whether f is a floor of d, or of its course.
func (d *Dungeon) hasFloor(f int) bool { return on(f, d.FirstFloor(), d.Floors) }

// FloorMonsters are the kinds of monsters of the floor f of d, with the
// weight of each, as FloorKinds, but for a course of 敵の階 those of the
// floor of the dungeon it has; none where d has no floor f.
func (d *Dungeon) FloorMonsters(f int) ([]*MonsterDef, []int) {
	if !d.hasFloor(f) {
		return nil, nil
	}
	return d.FloorKinds(d.monsterFloor(f))
}

// FloorSets are the sets of enemies of the floor f (組: those named twice
// with their weights added up), and the least and the most of them there.
func (d *Dungeon) FloorSets(f int) (sets []EnemySet, least, most int) {
	c, floor := d.enemySets()
	if c == nil || !d.hasFloor(f) {
		return nil, 0, 0
	}
	if least, most = c.setCountOn(floor(f)); most == 0 {
		return nil, 0, 0
	}
	for _, s := range c.setsOn(floor(f)) {
		if i := slices.IndexFunc(sets, func(o EnemySet) bool { return slices.Equal(o.IDs, s.IDs) }); i >= 0 {
			sets[i].Weight += s.Weight
			continue
		}
		sets = append(sets, s)
	}
	return sets, least, most
}

// ItemShare is how often an item is the one lying on a floor.
type ItemShare struct {
	Def *ItemDef
	// KindWeight is the weight of its kind (category_tables.txt), Weight
	// its own among the items of its kind (item_tables.txt).
	KindWeight, Weight int
	// Share is the chance that an item of the floor is one, of 1.
	Share float64
}

// FloorItems are the items that lie on the floor f, by the item table of
// the floor (ItemTable.pick), by kind and the most frequent first; none
// where the course leaves none there (床の道具 0). Those of a shop, the
// rarer ones of an island (宝) and the guaranteed ones are not in it.
func (d *Dungeon) FloorItems(f int) []ItemShare {
	if c := d.course; !d.hasFloor(f) || c != nil && c.FloorItems && c.MaxFloorItem == 0 {
		return nil
	}
	t := d.ItemTable(d.counts(f).ItemTable)
	if t == nil {
		return nil
	}
	kinds, total := map[Category]int{}, 0
	for _, r := range t.Categories {
		if on(f, r.First, r.Last) {
			kinds[r.Category] += r.Weight
			total += r.Weight
		}
	}
	var items []ItemShare
	of := map[Category]int{}
	for _, r := range t.Items {
		if !on(f, r.First, r.Last) || r.Weight <= 0 {
			continue
		}
		def := d.Item(r.ID)
		if kinds[def.Category] == 0 {
			continue
		}
		of[def.Category] += r.Weight
		if i := slices.IndexFunc(items, func(s ItemShare) bool { return s.Def == def }); i >= 0 {
			items[i].Weight += r.Weight
			continue
		}
		items = append(items, ItemShare{Def: def, KindWeight: kinds[def.Category], Weight: r.Weight})
	}
	for i, s := range items {
		c := s.Def.Category
		items[i].Share = float64(s.KindWeight) / float64(total) * float64(s.Weight) / float64(of[c])
	}
	slices.SortStableFunc(items, func(a, b ItemShare) int {
		return cmp.Or(
			slices.Index(categories, a.Def.Category)-slices.Index(categories, b.Def.Category),
			b.Weight-a.Weight)
	})
	return items
}
