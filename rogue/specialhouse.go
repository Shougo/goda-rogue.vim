package rogue

import (
	"io/fs"
	"math/rand/v2"
)

// Special monster houses (特殊モンスターハウス, Shougo 2026-11-29, as
// Shiren's): of the hard dungeons, a monster house of monsters of its
// kind, whatever the floor (the house's monster table, as Shiren's fixed
// kinds), with the items and traps of a monster house; the monsters of
// the floor are there too. monster_tables.txt has the monster tables, by
// name (表), any of them used by any kind of house in houses.txt; rules.txt
// 特殊モンスターハウス is the share (%) of the monster houses of the floors
// that are special, 特殊モンスターハウス（巻物） that of the scroll of 魔物部屋.

// HouseDef is a kind of special monster house (houses.txt).
type HouseDef struct {
	ID, Name    string
	First, Last int
	Weight      int
	// Table is the monster table of its monsters (monster_tables.txt).
	Table string
}

// loadHouses reads the monster tables and the special monster houses
// (both optional).
func (l *loader) loadHouses(d *Dungeon) {
	d.MonsterTables = map[string][]FloorRow{}
	if _, err := fs.Stat(l.fsys, "monster_tables.txt"); err == nil {
		for _, row := range l.table("monster_tables.txt", "表", "開始", "終了", "ID", "頻度") {
			r := FloorRow{ID: row.cols["ID"], Weight: l.int(row, "頻度", 1)}
			r.First, r.Last = l.floors(row)
			if d.tableMonster(r.ID) == nil {
				l.errorf(row.file, row.n, "ID: no monster %q", r.ID)
				continue
			}
			name := row.cols["表"]
			d.MonsterTables[name] = append(d.MonsterTables[name], r)
		}
	}
	if _, err := fs.Stat(l.fsys, "houses.txt"); err != nil {
		return
	}
	for _, row := range l.table("houses.txt", "ID", "名前", "開始", "終了", "頻度", "敵表") {
		h := HouseDef{ID: row.cols["ID"], Name: row.cols["名前"], Weight: l.int(row, "頻度", 1), Table: row.cols["敵表"]}
		h.First, h.Last = l.floors(row)
		rows, ok := d.MonsterTables[h.Table]
		if !ok {
			l.errorf(row.file, row.n, "敵表: no table %q in monster_tables.txt", h.Table)
			continue
		}
		// Each of its floors has monsters in its table.
		for f := h.First; f <= min(h.Last, d.Floors); f++ {
			if !coversFloor(rows, f) {
				l.errorf(row.file, row.n, "敵表: no monster of %q on %dF", h.Table, f)
				break
			}
		}
		d.Houses = append(d.Houses, h)
	}
}

// coversFloor says whether rows have a monster on floor.
func coversFloor(rows []FloorRow, floor int) bool {
	for _, r := range rows {
		if r.First <= floor && floor <= r.Last && r.Weight > 0 {
			return true
		}
	}
	return false
}

// specialHouse returns a kind of special monster house for the floor, by
// the share share (%) and the weights of the kinds there, or nil for a
// plain one. It draws nothing with no kind there (as the cave).
func (g *Game) specialHouse(rng *rand.Rand, share int) *HouseDef {
	var kinds []*HouseDef
	total := 0
	// (In a course of 敵の階, the kinds go with the monsters: Shougo
	// 2026-12-24.)
	floor := g.monsterFloor()
	for i := range g.Dungeon.Houses {
		h := &g.Dungeon.Houses[i]
		if on(floor, h.First, h.Last) && h.Weight > 0 &&
			anyOn(g.Dungeon.MonsterTables[h.Table], floor) {
			kinds = append(kinds, h)
			total += h.Weight
		}
	}
	if total == 0 || share <= 0 || rng.IntN(100) >= share {
		return nil
	}
	n := rng.IntN(total)
	for _, h := range kinds {
		if n < h.Weight {
			return h
		}
		n -= h.Weight
	}
	return nil
}

// houseRows returns the monster table of the monster house of the floor:
// its kind's, or the floor's.
func (g *Game) houseRows() []FloorRow {
	if g.houseKind != nil {
		return g.Dungeon.MonsterTables[g.houseKind.Table]
	}
	return g.Dungeon.MonsterRows
}

// houseName is what the player is told on entering the monster house.
func (g *Game) houseName() string {
	if g.houseKind != nil {
		return trf("%sだ！", g.houseKind.Name)
	}
	return phrase("モンスターハウスだ！")
}
