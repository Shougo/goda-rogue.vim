package rogue

import (
	"math"
	"slices"
)

// The answers to a danger of the staffs that send no bolt at a monster
// (staff2.go): a wall in a corridor between the player and one coming,
// a leap away, closer to the stairs, a tunnel to fight in one at a time;
// and a swap away, with one far from the crowd.

// staffAnswers returns the answers of the staff it, known to be of the
// kind def, to the enemies ms.
func (b *Bot) staffAnswers(g *Game, ms []*Monster, it *Item, def *ItemDef, cost float64) []botAnswer {
	switch def.Effect {
	case EffectWall:
		if m, ok := b.wallOff(g, ms); ok {
			rest := slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m })
			return []botAnswer{{cost, fightDeath(g, rest, g.HP, 1), it, commandWave, m, nil, false, ""}}
		}
	case EffectLeapTo:
		if dir, chance, ok := b.leapAway(g); ok {
			return []botAnswer{{cost, chance, it, commandWave, nil, nil, false, dir}}
		}
	case EffectSwap:
		if dir, chance, ok := b.swapAway(g); ok {
			return []botAnswer{{cost, chance, it, commandWave, nil, nil, false, dir}}
		}
	case EffectTunnel:
		if dir, chance, ok := b.tunnelAway(g, ms, def.Strength); ok {
			return []botAnswer{{cost, chance, it, commandWave, nil, nil, false, dir}}
		}
	}
	return nil
}

// tunnelAway returns the way to wave a staff of トンネル (n tiles) that
// leaves the player the least chance of dying, with that chance: into the
// wall next to it, a tunnel to step into, where the enemies ms come at it
// one at a time (Shougo 2026-12-07: the bots did not use the staff; a
// player of Shiren digs into the wall for that). The enemies next to it
// hit it while it digs and steps in; then it fights them one by one
// (oneByOneDeath). Up, down, left or right only (the bolt does not go
// aslant).
func (b *Bot) tunnelAway(g *Game, ms []*Monster, n int) (string, float64, bool) {
	if g.Stuck > 0 || len(ms) < 2 || n <= 0 {
		return "", 0, false
	}
	best, least := "", 0.0
	for _, name := range []string{"up", "down", "left", "right"} {
		d := Directions[name]
		p := g.Player.Add(d)
		if g.Level.At(p) != TileRock || g.MonsterAt(p) != nil || p.X <= 0 || p.Y <= 0 || p.X >= g.Level.W-1 || p.Y >= g.Level.H-1 ||
			g.Shop != nil && g.Shop.Area.Around(p) || g.Level.Hidden[p] != nil {
			continue
		}
		h := g.Clone()
		h.Facing = name
		h.tunnel(n)
		if h.Level.At(p) != TileCorridor {
			continue
		}
		h.Player = p
		// One at a time there: next to it, at most one of them.
		near := 0
		for _, m := range b.threats(h) {
			if chebyshev(m.Pos, p) == 1 && m.strikes(h, p.Sub(m.Pos)) {
				near++
			}
		}
		if near > 1 {
			continue
		}
		// The turn of digging, and that of stepping in: those next to it
		// hit it; then one by one, from the third turn.
		var foes []foe
		for _, m := range ms {
			if arrival(g, m) == 0 {
				foes = append(foes, foe{hitDamages(g, m), 1, 2, m, 0})
			}
		}
		// (Reckoned where the player stands: in the tunnel, they come to
		// its mouth, in reach, one after another.)
		held := heldShare(g, ms)
		sum := 2.0
		order := slices.Clone(ms)
		slices.SortStableFunc(order, func(a, c *Monster) int { return cmpFloat(killTurns(g, a), killTurns(g, c)) })
		for _, m := range order {
			first := int(math.Ceil(sum)) + 1
			sum += killTurns(g, m) * held
			foes = append(foes, killedFoe(g, m, first, sum))
		}
		chance := deathDP(g, g.HP, foes)
		if best == "" || chance < least {
			best, least = name, chance
		}
	}
	return best, least, best != ""
}

// swapAway returns the way to wave a staff of 入れ替え that leaves the
// player the least chance of dying, with that chance: out of a crowd, in
// the place of an enemy away from it (Shougo 2026-12-07: the bots did not
// use the staff), or past one in the way to the stairs. From there, to
// the stairs in sight as fleeDeath reckons, else fighting those that come
// (not after one next to the player: it is still next to it). Not at one
// the bolt does not swap (a mirror, one magic does not touch), nor from
// rock.
func (b *Bot) swapAway(g *Game) (string, float64, bool) {
	if g.Stuck > 0 || !g.Level.At(g.Player).Walkable() {
		return "", 0, false
	}
	deciding := b.deciding
	b.deciding = false
	defer func() { b.deciding = deciding }()
	best, least := "", 0.0
	for _, name := range clockwise {
		d := Directions[name]
		var hit *Monster
		for p := g.Player; g.clearFrom(p, d); {
			p = p.Add(d)
			if !g.Level.At(p).Open() {
				break
			}
			if m := g.MonsterAt(p); m != nil {
				hit = m
				break
			}
		}
		if hit == nil || hit.Ally || magicProof(hit) || sendsBack(g, hit, reflectStaffs) {
			continue
		}
		// One next to the player: only past it, to the stairs in sight
		// on its other side (Shougo 2026-12-07: one in the way in a
		// corridor); it follows.
		next := chebyshev(hit.Pos, g.Player) < 2
		if next && !b.seesStairs(g) {
			continue
		}
		h := g.Clone()
		hm := h.MonsterAt(hit.Pos)
		h.Player, hm.Pos = hit.Pos, g.Player
		ms := b.threats(h)
		chance := fightDeath(h, ms, h.HP, 1)
		if next {
			chance = 1
		}
		if b.seesStairs(h) {
			if h.Player == h.Stairs {
				chance = 0
			} else if step, dist, ok := b.route(h, func(p Point) bool { return b.stairs(h, p) }); ok {
				chance = min(chance, fleeDeath(h, ms, h.HP, dist, step))
			}
		}
		if best == "" || chance < least {
			best, least = name, chance
		}
	}
	return best, least, best != ""
}

// wallOff returns an enemy of ms coming two tiles away along a corridor,
// on a line, that a wall on the corridor tile between would keep out: the
// tile empty (no one, no item, no stairs, no trap the player knows of),
// the enemy not one that walks through walls nor strikes from afar.
func (b *Bot) wallOff(g *Game, ms []*Monster) (*Monster, bool) {
	for _, m := range ms {
		if m.still() || strikesFromAfar(m) || chebyshev(m.Pos, g.Player) != 2 {
			continue
		}
		if _, ok := m.ability(AbilityWalls); ok {
			continue
		}
		v := m.Pos.Sub(g.Player)
		if v.X != 0 && v.Y != 0 && abs(v.X) != abs(v.Y) {
			continue
		}
		d := Point{sign(v.X), sign(v.Y)}
		p := g.Player.Add(d)
		if g.Level.At(p) != TileCorridor || !g.clearFrom(g.Player, d) || g.occupied(p) ||
			g.stairsAt(p) || g.foundTrapAt(p) != nil || g.inShop(p) {
			continue
		}
		if _, ok := g.ItemAt(p); ok {
			continue
		}
		if !wayOn(g, p) {
			// Not the only way on (a bot walled the only corridor to
			// the stairs between it and an enemy, till the wind).
			continue
		}
		return m, true
	}
	return nil, false
}

// wayOn says whether, with a wall on p, the player can still walk on
// through the tiles seen: to the stairs, seen, or else to a tile next to
// one not seen yet.
func wayOn(g *Game, p Point) bool {
	stairs := g.IsSeen(g.Stairs)
	seen := map[Point]bool{g.Player: true}
	queue := []Point{g.Player}
	for len(queue) > 0 {
		q := queue[0]
		queue = queue[1:]
		if stairs && q == g.Stairs || !stairs && frontier(g, q) {
			return true
		}
		for _, d := range around {
			r := q.Add(d)
			if seen[r] || r == p || !g.IsSeen(r) || !g.Level.At(r).Walkable() || !g.clearFrom(q, d) {
				continue
			}
			seen[r] = true
			queue = append(queue, r)
		}
	}
	return false
}

// leapAway returns the way to leap (飛びつき) that leaves the player the
// least chance of dying walking on to the stairs, with that chance: the
// enemies left behind follow as fleeDeath reckons. Not without the
// stairs in sight, nor a way that lands next to the player.
func (b *Bot) leapAway(g *Game) (string, float64, bool) {
	if !b.seesStairs(g) || g.Stuck > 0 {
		return "", 0, false
	}
	// The ways worked out for this action are from where the player
	// stands: not to be kept for the tiles it would land on (the bots
	// then walked a step of nowhere).
	deciding := b.deciding
	b.deciding = false
	defer func() { b.deciding = deciding }()
	best, least := "", 0.0
	for _, name := range clockwise {
		d := Directions[name]
		to := g.Player
		for p := g.Player; g.clearFrom(p, d); {
			next := p.Add(d)
			if !g.Level.At(next).Walkable() || g.MonsterAt(next) != nil {
				break
			}
			p = next
			to = p
		}
		if chebyshev(to, g.Player) < 2 {
			continue
		}
		h := g.Clone()
		h.Player = to
		chance := 0.0
		if to != h.Stairs {
			step, dist, ok := b.route(h, func(p Point) bool { return b.stairs(h, p) })
			if !ok {
				continue
			}
			chance = fleeDeath(h, b.threats(h), h.HP, dist, step)
		}
		if best == "" || chance < least {
			best, least = name, chance
		}
	}
	return best, least, best != ""
}
