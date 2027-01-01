package rogue

import "math/rand/v2"

// newItem makes an item of the floor on p, from its item table.
func (g *Game) newItem(rng *rand.Rand, pos Point) *Item {
	d := g.Dungeon
	return g.newItemOf(rng, d.ItemTable(d.counts(g.Depth).ItemTable).pick(rng, d, g.Depth), pos)
}

// goldPiles are the least and the most gold of a pile on the floor, on
// some floors (Shougo, 2026-11-24): a pile is worth some of the goods of a
// shop, as in Shiren. Between them, they go in a straight line.
var goldPiles = []struct{ depth, lo, hi int }{
	{1, 100, 400},
	{30, 300, 1000},
	{50, 400, 1200},
	{99, 500, 1500},
}

// goldPile returns the least and the most gold of a pile on the floor
// depth.
func goldPile(depth int) (int, int) {
	first, last := goldPiles[0], goldPiles[len(goldPiles)-1]
	if depth <= first.depth {
		return first.lo, first.hi
	}
	for i := 1; i < len(goldPiles); i++ {
		a, b := goldPiles[i-1], goldPiles[i]
		if depth <= b.depth {
			f := func(x, y int) int { return x + (y-x)*(depth-a.depth)/(b.depth-a.depth) }
			return f(a.lo, b.lo), f(a.hi, b.hi)
		}
	}
	return last.lo, last.hi
}

// newTreasure makes an item of the floor on p, a place worth exploring
// (an island, a pillar, a sparkling wall): rare ones more often
// (ItemTable.pickTreasure, Rules.TreasureRelic).
func (g *Game) newTreasure(rng *rand.Rand, pos Point) *Item {
	d := g.Dungeon
	return g.newItemAt(rng, d.ItemTable(d.counts(g.Depth).ItemTable).pickTreasure(rng, d, g.Depth), pos, d.Rules.TreasureRelic)
}

// newItemOf makes an item of the kind def on p.
func (g *Game) newItemOf(rng *rand.Rand, def *ItemDef, pos Point) *Item {
	return g.newItemAt(rng, def, pos, 1)
}

// newItemAt makes an item of the kind def on p, a relic relic times as
// likely.
func (g *Game) newItemAt(rng *rand.Rand, def *ItemDef, pos Point, relic int) *Item {
	it := &Item{Def: def, Pos: pos, Glyph: def.Glyph}
	switch {
	case def.Category == CategoryMoney:
		lo, hi := goldPile(g.Depth)
		it.Amount = between(rng, lo, hi)
	case it.upgradable():
		it.Upgrade = rollUpgrade(rng, g.Dungeon.Rules.Upgrades)
		g.rollRelic(rng, it, relic)
	case def.Category == CategoryPot:
		it.Charges = between(rng, def.Charges[0], def.Charges[1])
	case def.Category == CategoryStaff:
		it.Charges = between(rng, def.Charges[0], def.Charges[1])
	case def.Category == CategoryArrow:
		it.Count = between(rng, def.Charges[0], def.Charges[1])
	}
	g.rollCurse(rng, it)
	g.rollBless(rng, it)
	it.Known = g.bornKnown(def)
	return it
}

// bornKnown says whether an item of the kind def is known from the first.
func (g *Game) bornKnown(def *ItemDef) bool { return g.Dungeon.Rules.AllKnown || def.Known }

// plainItem makes an item of the kind def with nothing rolled: what
// something turned into, or what an enemy shot.
func (g *Game) plainItem(def *ItemDef) *Item {
	return &Item{Def: def, Glyph: def.Glyph, Known: g.bornKnown(def)}
}

// arrowOf makes one arrow of the kind def.
func (g *Game) arrowOf(def *ItemDef) *Item {
	it := g.plainItem(def)
	it.Count = 1
	return it
}

// fillHouse makes a room of the floor a monster house: many monsters,
// asleep, items, and more traps (as in Shiren: a danger, and a help to a
// player who knows it). It is not the room where the player starts,
// unless it is the only one (a big room). The bigger the room, the more
// of each, up to a most: a big room holds some 30 monsters, 35 items and
// 20 traps with those of the floor.
func (g *Game) fillHouse(rng *rand.Rand, rooms []int, start int) {
	var candidates []int
	for _, i := range rooms {
		if i != start {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		candidates = rooms
	}
	g.House = candidates[rng.IntN(len(candidates))]
	g.houseKind = g.specialHouse(rng, g.Dungeon.Rules.SpecialHouse)
	g.stockHouse(rng, g.House, true)
}

// stockHouse puts the monsters (asleep) and items of a monster house in
// the room i, and its traps with traps.
func (g *Game) stockHouse(rng *rand.Rand, i int, traps bool) {
	r := g.Level.Rooms[i]
	area := r.W * r.H
	d := g.Dungeon
	most := houseMonsters
	if g.Level.big() {
		most = bigHouseMonsters
	}
	for range min(max(area/5, 5), most) {
		p := g.randomTile(rng, i)
		if !g.free(p) || chebyshev(p, g.Player) <= 2 {
			continue
		}
		m := g.deepen(newMonster(d.Monster(pick(rng, g.houseRows(), g.monsterFloor()))))
		m.Pos, m.Dozing, m.House = p, true, true
		g.Monsters = append(g.Monsters, m)
	}
	for range min(max(area/8, 4), houseItems) {
		p := g.randomTile(rng, i)
		if g.free(p) {
			g.Items = append(g.Items, g.newItem(rng, p))
		}
	}
	if !traps || !anyOn(d.TrapRows, g.Depth) {
		return
	}
	c := d.counts(g.Depth)
	// (The traps of floors.txt are those of a room; a big room has
	// several times as many.)
	n := between(rng, c.MinHouseTrap, c.MaxHouseTrap) * min(max(area/houseTrapArea, 1), houseTrapTimes)
	// A few tries a trap: its traps are the point of a monster house.
	for tries := 4 * n; n > 0 && tries > 0; tries-- {
		p := g.randomTile(rng, i)
		def := d.Trap(pick(rng, d.TrapRows, g.Depth))
		if !g.trapSpot(p, def) {
			continue
		}
		g.layTrap(&Trap{Def: def, Pos: p})
		n--
	}
}

// The most a monster house adds to its room: monsters (in a big room
// more: 14 over its 1800 tiles were too few to look a monster house,
// Shougo 2026-12-07) and items; and its traps, those of a room for every
// houseTrapArea tiles, houseTrapTimes times at most.
const (
	houseMonsters    = 14
	bigHouseMonsters = 24
	houseItems       = 30
	houseTrapArea    = 100
	houseTrapTimes   = 3
)

// enterHouse tells the player it is in the monster house, the first time.
func (g *Game) enterHouse() {
	if g.House >= 0 && !g.houseFound && g.Level.EnteredRoom(g.Player) == g.House {
		g.houseFound = true
		g.say(g.houseName())
	}
}

// houseWakes is the chance (1 in) that a monster asleep in a monster house
// wakes up on its turn, with the player in the house; one next to the
// player (2 tiles) always does.
const houseWakes = 16

// stir wakes, perhaps, a monster asleep on its turn: next to the player
// (wakeShare), or in a monster house where the player is (a big room,
// where entering it does not wake them all).
func (g *Game) stir(m *Monster) {
	if !m.House {
		// Out of a house: next to the player, by its WakeNear.
		if chebyshev(m.Pos, g.Player) <= 1 && g.rng.IntN(100) < m.Def.WakeNear {
			m.Dozing = false
			g.sayWoken(m)
		}
		return
	}
	if g.Level.EnteredRoom(g.Player) != g.House {
		return
	}
	if chebyshev(m.Pos, g.Player) <= 2 || g.rng.IntN(houseWakes) == 0 {
		m.Dozing = false
		g.sayWoken(m)
	}
}

// spot returns a free tile for a monster, an item or a trap of a new
// floor: in one of the rooms, or anywhere in a maze.
func (g *Game) spot(rng *rand.Rand, rooms []int) Point {
	if g.Level.Maze {
		if p, ok := g.find(func() Point { return Point{rng.IntN(g.Level.W), rng.IntN(g.Level.H)} }, needFree); ok {
			return p
		}
	}
	return g.randomTile(rng, rooms[rng.IntN(len(rooms))])
}
