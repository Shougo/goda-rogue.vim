package rogue

import "slices"

// The bots go down by a pit as a player does (Shougo 2026-12-12, after
// the replay of issue #6 compared with the careful bot: the player
// stepped on a pit it had found at 16F, and at 6F, the stairs not found,
// broke a pot of 底抜け at a wall to open a pit under it; the bots had
// no such move).

// fallDown takes the bot down by a pit when it would leave the floor
// (wantsDown) and no enemy is in sight: to a pit it has found, when the
// stairs are not found or farther; or, the careful bot with the stairs
// not found and the floor explored as far as it is worth, by a pot of
// 底抜け broken at its feet (pitFall). Not with HP too low for the fall
// (resting comes first), nor on the last floor (no pit opens there).
func (b *Bot) fallDown(g *Game) (string, []string) {
	if g.Depth >= g.Dungeon.Floors || !b.alliesAlong(g) || foesAwake(g) ||
		g.HP*10 < g.MaxHP*7 || g.HP <= 2*g.weakened(pitHurt(g)) || !b.wantsDown(g) {
		return "", nil
	}
	// The pits found with no item on them, gathered once (not looked
	// for round every tile the walk reaches: 2% of the time of the runs,
	// 2026-12-21).
	var pits []Point
	for _, t := range g.Traps {
		if _, item := g.ItemAt(t.Pos); t.Found && t.Def.Effect == TrapPit && !item {
			pits = append(pits, t.Pos)
		}
	}
	// (The way to a pit found is to a tile next to it: the walks keep off
	// the traps found, as stepOnTrap does.)
	near := func(p Point) bool {
		return slices.ContainsFunc(pits, func(q Point) bool { return chebyshev(p, q) == 1 })
	}
	if _, n, ok := b.routeIf(g, len(pits) > 0, near); ok || slices.Contains(pits, g.Player) {
		if _, m, stairs := b.route(g, func(p Point) bool { return b.stairs(g, p) }); !stairs || n+1 < m {
			if action, args := b.stepOnTrap(g, TrapPit); action != "" {
				b.goDown(g)
				return action, args
			}
		}
	}
	if b.Style != BotCareful || b.seesStairs(g) || !g.probePots || !b.exploredNear(g) {
		return "", nil
	}
	i := slices.IndexFunc(g.Inventory, func(it *Item) bool { return !it.ForSale && pitPot(g, it) })
	if i < 0 {
		return "", nil
	}
	dir, chance, ok := pitFall(g)
	if !ok || chance > 0 {
		return "", nil
	}
	if g.Facing != dir {
		return "turn", []string{dir}
	}
	return b.use(g.Inventory[i], commandThrow)
}

// pitHurt is the damage of a fall through a pit of the dungeon of g.
func pitHurt(g *Game) int {
	for _, d := range g.Dungeon.Traps {
		if d.Effect == TrapPit {
			return d.Strength
		}
	}
	return 0
}

// foesAwake says whether an enemy in sight may come at the player or
// strike it: not one asleep, nor one rooted farther than a step that
// strikes nothing from there. (Any enemy in sight kept the bot from a pit,
// a 神樹 or a sleeping 蛙, and from a bridge, a 樹 rooted in the room: it
// walked away and back till the wind, Shougo 2026-12-18.)
func foesAwake(g *Game) bool {
	return slices.ContainsFunc(g.visibleEnemies(), func(m *Monster) bool {
		return !(m.asleep() || m.still() && chebyshev(m.Pos, g.Player) > 1 && farHits(g, m) == nil)
	})
}
