package rogue

import "slices"

// The bots steal from a shop only where it cannot fail (Shougo 2026-12-04):
// the goods picked up, the scroll of 大部屋 read in the shop (the floor is
// the shop then, and a shopkeeper stands on the stairs while the player
// owes: keepersToStairs), the staff of 入れ替え waved at that shopkeeper
// from two tiles or more (the player on the stairs, the shopkeeper where
// it stood: too far to strike at once, but one of rank 3 or more, which
// moves twice), and down the stairs before anything else. The shopkeepers
// that come by the stairs do not act on the turn they come; the others,
// next to the stairs, and the guards may strike once: the bot steals only
// with the HP to take all of their blows (thiefSafe). A way without the
// scroll fails (the shopkeepers stand in the doors; no pit in a shop:
// pitAt), so there is none.

// stealRank is the highest rank of the shopkeepers the bots steal from:
// the higher ones move twice.
const stealRank = 2

// thiefTools returns the scroll of 大部屋 and the staff of 入れ替え the bot
// knows and carries (the staff with charges, as far as it knows): nil for
// one it lacks.
func (b *Bot) thiefTools(g *Game) (scroll, staff *Item) {
	scroll = carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryScroll && b.known(g, it, EffectBigRoom)
	})
	staff = carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryStaff && b.known(g, it, EffectSwap) && !(it.Known && it.Charges == 0)
	})
	return scroll, staff
}

// thiefSafe says whether the bot may steal from the shop: its shopkeepers
// calm and of stealRank at most, the stairs there, the player able to
// read, no enemy in sight, and its HP more than all the blows that may
// fall on it on the stairs (the shopkeepers but one, and the most guards,
// each at its hardest).
func (b *Bot) thiefSafe(g *Game) bool {
	if g.Shop == nil || !g.keepersCalm() || g.Problem != nil || g.Stairs == (Point{-1, -1}) ||
		g.Sealed || g.Blind > 0 || len(g.visibleEnemies()) > 0 {
		return false
	}
	hardest := func(def *MonsterDef) int {
		return len(damageChances(g, def.Attack, float64(g.Dungeon.Rules.MonsterHitRate)/100)) - 1
	}
	blows := 0
	for i, k := range g.Shop.Keepers {
		if k.Def.Rank > stealRank {
			return false
		}
		if i > 0 {
			blows += hardest(k.Def)
		}
	}
	if def := g.Shop.Def; def.Guard != nil {
		blows += def.Guards[1] * hardest(def.Guard)
	}
	return g.HP > blows
}

// steal is the rule of the theft: down the stairs once a thief (first of
// all, angry shopkeepers around: stealDown), else the goods, the scroll,
// the way in line with the stairs, the staff.
func (b *Bot) steal(g *Game) (string, []string) {
	scroll, staff := b.thiefTools(g)
	if staff == nil || !b.thiefSafe(g) {
		return "", nil
	}
	if g.Shop.Area != b.bigShop(g) {
		if scroll == nil {
			return "", nil
		}
		// The goods first, as many as the inventory holds (the scroll
		// leaves a place).
		if len(g.Inventory) < g.Dungeon.Rules.Capacity {
			var best *Item
			bw := 0.0
			for _, it := range g.Items {
				if !it.ForSale || !g.IsSeen(it.Pos) || it.Pos == g.Player || keepersSpot(g, it.Pos) || useless(g, it) {
					continue
				}
				if w := b.worth(g, it, true); w > bw {
					best, bw = it, w
				}
			}
			if best != nil {
				if p, _, ok := b.route(g, func(p Point) bool { return p == best.Pos }); ok {
					if p == best.Pos {
						return "move", []string{directionName(p.Sub(g.Player))}
					}
					return b.walk(g, func(p Point) bool { return p == best.Pos })
				}
			}
		}
		if g.debt() == 0 || !g.inShop(g.Player) {
			return "", nil
		}
		return b.use(scroll, commandRead)
	}
	// The floor is the shop: the shopkeeper on the stairs, from two tiles
	// or more in line, the first the bolt meets.
	k := g.MonsterAt(g.Stairs)
	if k == nil || !slices.Contains(g.Shop.Keepers, k) || g.debt() == 0 {
		return "", nil
	}
	if d, _, ok := g.lineTo(g.Player, g.Stairs, maxReach); ok && firstOnLine(g, d, k) {
		if name := directionName(d); g.Facing != name {
			return "turn", []string{name}
		}
		b.thief = g.Level
		return b.use(staff, commandWave)
	}
	return b.walk(g, func(p Point) bool {
		d, _, ok := g.lineTo(p, g.Stairs, maxReach)
		if !ok {
			return false
		}
		for q := p.Add(d); q != g.Stairs; q = q.Add(d) {
			if g.MonsterAt(q) != nil {
				return false
			}
		}
		return true
	})
}

// bigShop is the area of the shop once the scroll of 大部屋 is read: the
// whole floor (bigRoom).
func (b *Bot) bigShop(g *Game) Room {
	l := g.Level
	return Room{X: 1, Y: 1, W: l.W - 2, H: l.H - 2}
}

// stealDown takes the stairs on the floor the bot steals on (thief), the
// player on them: first of the rules, before the danger of the angry
// shopkeepers.
func (b *Bot) stealDown(g *Game) (string, []string) {
	if b.thief != g.Level || !g.stairsAt(g.Player) {
		return "", nil
	}
	return "stairs", nil
}
