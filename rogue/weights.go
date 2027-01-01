package rogue

import (
	"io/fs"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// weights.txt (optional, Shougo 2026-12-06: no copies of the tables of
// the base to edit) changes the weights of the tables the dungeon has,
// its own or its base's, by a rate:
//
//	表	対象	倍率
//	床	巻物	2
//	床	kyouka	3/2
//	敵	ランク4	1/2
//
// 表 is an item table (category_tables.txt), 敵 (monster_table.txt), 罠
// (trap_table.txt; Shougo 2026-12-20: ひび割れの罠 in 果て only, as 砕) or
// 必ず (guaranteed_items.txt: an item left out with 0, the only rate). 対象
// is, of an item table, a kind of items (the weight of the kind) or an item
// (its weight among those of its kind); of 敵, a monster or ランク N (the
// monsters of the rank); of 罠, a trap. 倍率 is N, N/M or a decimal: the
// weights times it, rounded, 1 at least where it was more than 0 (0 to leave
// out).

// trapTable is the 表 of weights.txt for trap_table.txt.
const trapTable = "罠"

// guaranteedTable is the 表 of weights.txt for guaranteed_items.txt.
const guaranteedTable = "必ず"

// loadWeights reads weights.txt, if any, and changes the weights.
func (l *loader) loadWeights(d *Dungeon) {
	if _, err := fs.Stat(l.fsys, "weights.txt"); err != nil {
		return
	}
	for _, row := range l.table("weights.txt", "表", "対象", "倍率") {
		rate, ok := new(big.Rat).SetString(row.cols["倍率"])
		if !ok || rate.Sign() < 0 {
			l.errorf(row.file, row.n, "倍率: want N, N/M or a decimal, not %q", row.cols["倍率"])
			continue
		}
		times := func(w int) int { return rateTimes(rate, w) }
		target, found := row.cols["対象"], false
		if row.cols["表"] == guaranteedTable {
			// The guaranteed items: left out only (Shougo 2026-12-06: a
			// scroll of identifying on the first floors of ゴーゴー洞窟).
			if rate.Sign() != 0 {
				l.errorf(row.file, row.n, "倍率: %s takes 0 only (to leave an item out)", guaranteedTable)
				continue
			}
			n := len(d.Guaranteed)
			d.Guaranteed = slices.DeleteFunc(d.Guaranteed, func(r FloorRow) bool { return r.ID == target })
			if len(d.Guaranteed) == n {
				l.errorf(row.file, row.n, "対象: %q is not in %s", target, guaranteedTable)
			}
			continue
		}
		if row.cols["表"] == "敵" {
			rank, isRank := strings.CutPrefix(target, "ランク")
			n, err := strconv.Atoi(rank)
			isRank = isRank && err == nil
			for i, r := range d.MonsterRows {
				m := d.Monster(r.ID)
				if r.ID == target || isRank && m != nil && m.Rank == n {
					d.MonsterRows[i].Weight, found = times(r.Weight), true
				}
			}
		} else if row.cols["表"] == trapTable {
			// (After trap_table.txt: weighTraps.)
			l.trapWeights = append(l.trapWeights, trapWeight{row, rate})
			continue
		} else if t := d.ItemTable(row.cols["表"]); t == nil {
			l.errorf(row.file, row.n, "表: no item table %q, nor 敵 or %s", row.cols["表"], trapTable)
			continue
		} else {
			for i, r := range t.Categories {
				if string(r.Category) == target {
					t.Categories[i].Weight, found = times(r.Weight), true
				}
			}
			for i, r := range t.Items {
				if r.ID == target {
					t.Items[i].Weight, found = times(r.Weight), true
				}
			}
		}
		if !found {
			l.errorf(row.file, row.n, "対象: %q is not in %s", target, row.cols["表"])
		}
	}
	// (Kinds or monsters left out of a floor: as if not in the tables.)
	d.MonsterRows = slices.DeleteFunc(d.MonsterRows, func(r FloorRow) bool { return r.Weight <= 0 })
}

// trapWeight is a row of weights.txt for trap_table.txt, and its rate.
type trapWeight struct {
	row  row
	rate *big.Rat
}

// weighTraps changes the weights of trap_table.txt by the rows of
// weights.txt for it (表 罠), read before it.
func (l *loader) weighTraps(d *Dungeon) {
	for _, w := range l.trapWeights {
		found := false
		for i, r := range d.TrapRows {
			if r.ID == w.row.cols["対象"] {
				d.TrapRows[i].Weight, found = rateTimes(w.rate, r.Weight), true
			}
		}
		if !found {
			l.errorf(w.row.file, w.row.n, "対象: %q is not in %s", w.row.cols["対象"], trapTable)
		}
	}
	d.TrapRows = slices.DeleteFunc(d.TrapRows, func(r FloorRow) bool { return r.Weight <= 0 })
}
