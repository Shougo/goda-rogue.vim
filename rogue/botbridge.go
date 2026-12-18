package rogue

import "slices"

// The bots bridge the water to an island with a staff of 壁作り, for an
// item they want there (Shougo 2026-12-14: a wall on water, broken,
// leaves a floor): from the shore, in a line, a wall on the water ahead,
// a blow to break it, a step onto the floor it leaves, and so on to the
// island.

// bridgeMax is the most tiles of water the bots bridge in a line.
const bridgeMax = 3

// bridgeWaves is how many times the bots wave a staff of 壁作り to bridge
// on a floor at most (a wave that makes no wall, a swimmer in the way
// say, would be waved again and again).
const bridgeWaves = 6

// bridge is the rule of the bridge: with no enemy awake in sight
// (foesAwake), a staff of 壁作り known with charges, and an item the bot
// wants on an island it cannot walk to, it walks to the nearest tile of
// the shore with water in a line to the island, as many tiles as the
// staff has charges at most (bridgeMax), and bridges it.
func (b *Bot) bridge(g *Game) (string, []string) {
	if b.bridgedOn != g.Level {
		b.bridgedOn, b.bridged = g.Level, 0
	}
	if b.bridged >= bridgeWaves || foesAwake(g) || keeperInSight(g) {
		return "", nil
	}
	staff := knownStaff(g, func(e Effect) bool { return e == EffectWall })
	if staff == nil {
		return "", nil
	}
	charges := unknownCharges
	if staff.Known {
		charges = staff.Charges
	}
	island := b.islandWanted(g)
	if len(island) == 0 {
		return "", nil
	}
	// A wall broken ahead, on the way: onto it.
	for _, name := range straightNames {
		d := Directions[name]
		if !bridgeLine(g, g.Player, d, min(charges, bridgeMax)+1, island) {
			continue
		}
		p := g.Player.Add(d)
		if g.Facing != name {
			return "turn", []string{name}
		}
		switch g.Level.At(p) {
		case TileWater:
			b.bridged++
			return b.use(staff, commandWave)
		case TileRock:
			// (The wall it made: a blow breaks it.)
			return "attack", nil
		}
		return "move", []string{name}
	}
	shore := func(p Point) bool {
		for _, name := range straightNames {
			if bridgeLine(g, p, Directions[name], min(charges, bridgeMax), island) {
				return true
			}
		}
		return false
	}
	return b.walk(g, shore)
}

// bridgeLine says whether from p, by d (up, down, left or right), the
// tiles are water, the walls a staff made, or a floor they left, n of
// them at most and some water or wall among them, and then a tile of
// island.
func bridgeLine(g *Game, p, d Point, n int, island map[Point]bool) bool {
	water := false
	for range n {
		p = p.Add(d)
		if island[p] {
			return water
		}
		_, made := g.Level.Made[p]
		switch t := g.Level.At(p); {
		case t == TileWater && g.MonsterAt(p) == nil && g.IsSeen(p):
			water = true
		case t == TileRock && made:
			water = true
		case t.Walkable() && g.wasWater(p):
		default:
			return false
		}
	}
	return water && island[p.Add(d)]
}

// straightNames are the directions a bridge goes: no diagonal (a step
// by a corner of water is no way over it).
var straightNames = []string{"up", "right", "down", "left"}

// wasWater says whether p is a floor a wall on water left
// (Level.Bridged).
func (g *Game) wasWater(p Point) bool { return g.Level.Bridged[p] }

// islandWanted returns the tiles of the islands the bot cannot walk to
// with an item on them it wants: the tiles seen, walkable, joined to that
// item's, with no way to them.
func (b *Bot) islandWanted(g *Game) map[Point]bool {
	var island map[Point]bool
	for _, it := range g.Items {
		p := it.Pos
		if !g.Level.Island[p] || island[p] || !g.IsSeen(p) || !b.wants(g, p) {
			continue
		}
		if _, _, ok := b.route(g, func(q Point) bool { return q == p }); ok {
			continue
		}
		if island == nil {
			island = map[Point]bool{}
		}
		queue := []Point{p}
		island[p] = true
		for len(queue) > 0 {
			q := queue[0]
			queue = queue[1:]
			for _, d := range around {
				o := q.Add(d)
				if !island[o] && g.Level.At(o).Walkable() && g.IsSeen(o) && !slices.Contains(queue, o) {
					island[o] = true
					queue = append(queue, o)
				}
			}
		}
	}
	return island
}
