package rogue

import (
	"maps"
	"math/rand/v2"
	"slices"
)

// Pillars (柱) and sparkling walls (キラキラ壁), as Shiren 6's (Shougo
// 2026-12-01): rock that hides an item, a trap or a monster. A blow
// breaks one (or the staff of トンネル, a weapon of 掘る): the rock turns
// to floor, and what it hid comes out. A pillar stands in a room, a
// sparkling wall is the wall of one. What senses items or monsters shows
// what they hide (千里眼, the bracelets).

// HiddenKind is what a pillar or a sparkling wall is.
type HiddenKind string

const (
	HiddenPillar  HiddenKind = "柱"
	HiddenSparkle HiddenKind = "キラキラ壁"
)

// Hidden is a pillar or a sparkling wall, and what it hides: an item, a
// trap or a monster (one of them, nil before the floor is filled).
type Hidden struct {
	Kind    HiddenKind
	Item    *Item
	Trap    *TrapDef
	Monster *MonsterDef
}

// The shares (%) of what a pillar or a sparkling wall hides, unless
// rules.txt says (隠れた道具, 隠れた罠): an item, a trap, else a monster.
const (
	defaultHiddenItems = 50
	defaultHiddenTraps = 20
)

// raisePillars puts pillars in the rooms of 7x5 or more, by the chance
// pillars (%): on tiles of odd offsets inside the room, its edge left
// clear, so that its floor stays joined.
func (l *Level) raisePillars(rng *rand.Rand, pillars int) {
	for _, r := range l.Rooms {
		if r.Dummy || r.W < 7 || r.H < 5 || rng.IntN(100) >= pillars || l.wet(r) {
			continue
		}
		var spots []Point
		for y := r.Y + 1; y < r.Y+r.H-1; y += 2 {
			for x := r.X + 1; x < r.X+r.W-1; x += 2 {
				spots = append(spots, Point{x, y})
			}
		}
		rng.Shuffle(len(spots), func(i, j int) { spots[i], spots[j] = spots[j], spots[i] })
		for _, p := range spots[:min(len(spots), 1+rng.IntN(4))] {
			l.set(p, TileRock)
			l.hide(p, HiddenPillar)
		}
	}
}

// sparkle makes n walls of rooms sparkle: rock next to a floor of a room
// on one side (not a corner), away from the corridors and the edge of the
// floor.
func (l *Level) sparkle(rng *rand.Rand, n int) {
	var spots []Point
	for i, t := range l.Tiles {
		p := Point{i % l.W, i / l.W}
		if t != TileRock || p.X <= 1 || p.Y <= 1 || p.X >= l.W-2 || p.Y >= l.H-2 || l.Hidden[p] != nil {
			continue
		}
		rooms, corridors := 0, 0
		for _, d := range Directions {
			switch l.At(p.Add(d)) {
			case TileRoom:
				if d.X == 0 || d.Y == 0 {
					rooms++
				}
			case TileCorridor:
				corridors++
			}
		}
		if rooms == 1 && corridors == 0 {
			spots = append(spots, p)
		}
	}
	rng.Shuffle(len(spots), func(i, j int) { spots[i], spots[j] = spots[j], spots[i] })
	for _, p := range spots[:min(len(spots), n)] {
		l.hide(p, HiddenSparkle)
	}
}

// dull makes the sparkling walls of the room r plain rock: a shop has none
// (Shougo 2026-12-24: one broken opened the shop, and the player walked out
// a thief with no word of it).
func (l *Level) dull(r Room) {
	maps.DeleteFunc(l.Hidden, func(p Point, h *Hidden) bool {
		return h.Kind == HiddenSparkle && slices.ContainsFunc(around, func(d Point) bool { return r.Contains(p.Add(d)) })
	})
}

// pillared says whether the room r has pillars: no shop opens there.
func (l *Level) pillared(r Room) bool {
	for p, h := range l.Hidden {
		if h.Kind == HiddenPillar && r.Contains(p) {
			return true
		}
	}
	return false
}

// hide marks p, rock, as a pillar or a sparkling wall.
func (l *Level) hide(p Point, k HiddenKind) {
	if l.Hidden == nil {
		l.Hidden = map[Point]*Hidden{}
	}
	l.Hidden[p] = &Hidden{Kind: k}
}

// fillHidden chooses what each pillar and sparkling wall hides, of the
// floor's tables.
func (g *Game) fillHidden(rng *rand.Rand) {
	d := g.Dungeon
	ps := make([]Point, 0, len(g.Level.Hidden))
	for p := range g.Level.Hidden {
		ps = append(ps, p)
	}
	// (In a fixed order: the floors of a seed stay the same.)
	slices.SortFunc(ps, func(a, b Point) int { return (a.Y-b.Y)*g.Level.W + a.X - b.X })
	for _, p := range ps {
		h := g.Level.Hidden[p]
		switch n := rng.IntN(100); {
		case n < d.Rules.HiddenItems:
			h.Item = g.newTreasure(rng, p)
		case n < d.Rules.HiddenItems+d.Rules.HiddenTraps && anyOn(d.TrapRows, g.Depth):
			h.Trap = d.Trap(pick(rng, d.TrapRows, g.Depth))
		default:
			h.Monster = d.Monster(pick(rng, d.MonsterRows, g.monsterFloor()))
		}
	}
}

// breakHidden breaks the pillar or the sparkling wall at p, if there is
// one: it turns to the floor of its room (a pillar) or a corridor (a
// wall), and what it hid comes out. It says whether there was one.
func (g *Game) breakHidden(p Point) bool {
	h := g.Level.Hidden[p]
	if h == nil || g.Level.At(p) != TileRock {
		return false
	}
	delete(g.Level.Hidden, p)
	if h.Kind == HiddenPillar {
		g.Level.set(p, TileRoom)
	} else {
		g.Level.set(p, TileCorridor)
	}
	if h.Kind == HiddenPillar {
		g.say("柱が崩れた。")
	} else {
		g.say("キラキラ壁が崩れた。")
	}
	g.event("hidden %s", h.Kind)
	switch {
	case h.Item != nil:
		h.Item.Pos = p
		g.Items = append(g.Items, h.Item)
		g.sayf("%sが出てきた。", g.Name(h.Item))
	case h.Trap != nil:
		g.layTrap(&Trap{Def: h.Trap, Pos: p, Found: true})
		g.sayf("%sが出てきた。", h.Trap.Name)
	case h.Monster != nil:
		m := g.deepen(newMonster(h.Monster))
		m.Pos = p
		g.Monsters = append(g.Monsters, m)
		g.sayf("%sが出てきた！", m.Name)
	}
	return true
}

// hiddenGlyph returns what the map shows of the pillar or sparkling wall
// at p, seen: what it hides when the player senses it, else itself.
func (g *Game) hiddenGlyph(p Point) (string, string, bool) {
	h := g.Level.Hidden[p]
	if h == nil || g.Level.At(p) != TileRock {
		return "", "", false
	}
	switch {
	case h.Item != nil && g.Blind == 0 && (g.Seer || g.wears(EffectSenseItem)):
		return h.Item.Glyph, "", true
	case h.Monster != nil && g.sensesMonster(p):
		if !g.Seer {
			// Sensed: where, not what (onlySensed).
			return glyphSensed, "", true
		}
		return h.Monster.Glyph, hlRank + string(rune('0'+h.Monster.Rank)), true
	case h.Kind == HiddenPillar:
		return glyphPillar, hlPillar, true
	}
	return glyphSparkle, hlSparkle, true
}
