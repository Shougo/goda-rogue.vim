package rogue

import "slices"

// Away from the enemies that strike the player where it cannot strike
// back (Shougo 2026-12-07, the deaths of the deep cave the bots did not
// reckon): a ghost of 冥 in the wall next to it, an eagle swooping from a
// knight's move off in the dark, a giant reaching over a tile. A player
// steps away to where they must come out to strike: off the rock for one
// that goes through walls, where no free tile is a knight's move off for
// one that swoops, out of the straight lines two tiles long for one with
// a long reach.

// awayFar is how far the bots walk away at most.
const awayFar = 8

// unanswered are the enemies that attacked the player lately (struck)
// that it cannot strike back where they are: in the rock, not seen, or
// not next to it.
func unanswered(g *Game) []*Monster {
	var ms []*Monster
	for _, m := range struck(g) {
		if !g.Visible(m.Pos) || !g.reachesRock(m.Pos) || chebyshev(m.Pos, g.Player) > 1 {
			ms = append(ms, m)
		}
	}
	return ms
}

// exposed says whether one of ms could strike the player on p from where
// it may stand, the player unable to strike back: from the rock next to
// it (through walls), from a knight's move off (swooping), from two tiles
// off in a line (a long reach).
func exposed(g *Game, ms []*Monster, p Point) bool {
	for _, m := range ms {
		if _, ok := m.ability(AbilityWalls); ok {
			for _, d := range around {
				if q := p.Add(d); g.Level.At(q) == TileRock && q.X > 0 && q.Y > 0 && q.X < g.Level.W-1 && q.Y < g.Level.H-1 {
					return true
				}
			}
		}
		if _, ok := m.ability(AbilityKnight); ok {
			for _, k := range knightMoves {
				if q := p.Add(k); g.passable(m, q) && (q == m.Pos || g.MonsterAt(q) == nil) {
					return true
				}
			}
		}
		if _, ok := m.ability(AbilityLong); ok {
			for _, d := range around {
				mid, q := p.Add(d), p.Add(d).Add(d)
				if g.passable(m, q) && g.passable(m, mid) && g.clearFrom(p, d) && g.clearFrom(mid, d) {
					return true
				}
			}
		}
	}
	return false
}

// awayAnswer is the answer of walking away from the enemies that strike
// the player where it cannot strike back (unanswered), to the nearest
// tile where none of them can (exposed): the chance of the fight there,
// they come out to it, after the walk under their blows. False if there
// are none, the player is not exposed, or no such tile is near.
func (b *Bot) awayAnswer(g *Game, ms []*Monster) (botAnswer, bool) {
	far := unanswered(g)
	if len(far) == 0 || !exposed(g, far, g.Player) {
		return botAnswer{}, false
	}
	step, dist, ok := b.route(g, func(p Point) bool {
		return !exposed(g, far, p) && g.MonsterAt(p) == nil && g.Level.At(p).Walkable()
	})
	if !ok || dist > awayFar || g.MonsterAt(step) != nil {
		return botAnswer{}, false
	}
	name := directionName(step.Sub(g.Player))
	if name == "" {
		return botAnswer{}, false
	}
	// There, they are next to the player where it strikes back: as if
	// next to it now, attacking while it walks.
	var foes []*Monster
	for _, m := range ms {
		if !slices.Contains(far, m) {
			foes = append(foes, m)
		}
	}
	for _, m := range far {
		c := *m
		c.Pos = nearFree(g, g.Player, m.Pos)
		foes = append(foes, &c)
	}
	return botAnswer{0, fightDeath(g, foes, g.HP, dist), nil, "move " + name, nil, nil, false, ""}, true
}

// nearFree is a tile next to p (p if none) where a copy of a monster may
// stand to be reckoned next to the player: free, open; the one nearest
// to from.
func nearFree(g *Game, p, from Point) Point {
	best, bestD := p, -1
	for _, d := range around {
		q := p.Add(d)
		if !g.Level.At(q).Open() || g.MonsterAt(q) != nil {
			continue
		}
		if dd := chebyshev(q, from); bestD < 0 || dd < bestD {
			best, bestD = q, dd
		}
	}
	return best
}
