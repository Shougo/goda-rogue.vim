package rogue

// lureTraps are the traps that do something to a monster stepping on one
// (monsterSprings): those the bot lures an enemy onto.
var lureTraps = map[TrapEffect]bool{
	TrapPit: true, TrapMine: true, TrapBigMine: true, TrapPoison: true, TrapSnare: true, TrapWeb: true,
	TrapSleep: true, TrapWhiff: true, TrapForget: true, TrapWarp: true, TrapOnigiri: true,
}

// lureReach is how many steps of an enemy the bot looks ahead for a trap
// on its way (lure).
const lureReach = 6

// lure stands or steps where an enemy coming has a trap on its way to
// the player, wearing a bracelet of the trapper (罠使い: monsters set
// traps off then), as the player of issue #6 did (25F: three steps aside
// from a 青餓鬼 next to it, which stepped on a trap of 空振り; Shougo
// 2026-12-12: the bots wear the bracelet, so they should use it). The
// enemy, awake, that comes (not one that strikes from afar, flees or
// never moves, nor a shopkeeper): with none next to the player, the bot
// waits where it stands if the enemy's way to it (stepFor) crosses a
// trap of lureTraps, else steps to a tile next to it where it does;
// with one next to it, only a step after which its very next step is
// onto the trap. Once for an enemy that did not come (as await).
// Careful, 400 runs of the cave: 53 enemies lured, 51 traps set off by
// them (some 900 by all, the bracelet worn); 1200 runs, cleared: cave
// 934 -> 941, far 50F 123 -> 125.
func (b *Bot) lure(g *Game) (string, []string) {
	if action, args := b.clumsyThrow(g); action != "" {
		return action, args
	}
	if !b.Lure || !g.trapsShared() || len(g.Traps) == 0 {
		return "", nil
	}
	b.awaitOn(g)
	ms := g.visibleEnemies()
	for _, m := range ms {
		_, flees := m.ability(AbilityFlee)
		if m.Dozing || m.Keeper || flees || m.Fled || m.still() || strikesFromAfar(m) || m.room() > 0 || !g.trapsCatch(m) {
			continue
		}
		near := chebyshev(m.Pos, g.Player) <= 1
		if !near {
			if at, ok := b.lured[m]; ok && at == m.Pos {
				continue
			}
			if n, ok := b.trapOnWay(g, m, g.Player); ok && n <= lureReach {
				if b.lured == nil {
					b.lured = map[*Monster]Point{}
				}
				b.lured[m] = m.Pos
				return "wait", nil
			}
		}
		best, bestN := "", lureReach+1
		for _, name := range clockwise {
			d := Directions[name]
			p := g.Player.Add(d)
			if !g.canStep(d) || !g.Level.At(p).Walkable() || g.MonsterAt(p) != nil || g.TrapAt(p) != nil || chebyshev(m.Pos, p) <= 1 {
				continue
			}
			// (Not next to another enemy.)
			if nextToOther(ms, m, p) {
				continue
			}
			n, ok := b.trapOnWay(g, m, p)
			if !ok || near && n != 1 {
				continue
			}
			if n < bestN {
				best, bestN = name, n
			}
		}
		if best != "" {
			return "move", []string{best}
		}
		if !near {
			if p, ok := b.trapPost(g, m); ok {
				return "move", []string{directionName(p.Sub(g.Player))}
			}
		}
	}
	return "", nil
}

// postReach is how far from the player a trap may be for the bot to go
// behind it (trapPost).
const postReach = 6

// trapPost is the first step to the nearest tile next to a trap that kills
// an enemy or takes it away (deadlyTraps) from where the way of m to it
// crosses one, the player there before m is next to it: behind a mine, as
// a player of カカ・ルー waits. For m dangerous or long to kill, and the
// traps shared.
func (b *Bot) trapPost(g *Game, m *Monster) (Point, bool) {
	if killTurns(g, m) < sendTurns && !b.dangerous(g, []*Monster{m}) {
		return Point{}, false
	}
	var posts map[Point]bool
	for _, t := range g.Traps {
		if !t.Found || !deadlyTraps[t.Def.Effect] || chebyshev(t.Pos, g.Player) > postReach {
			continue
		}
		for _, d := range around {
			p := t.Pos.Add(d)
			if posts[p] || !g.Level.At(p).Walkable() || g.TrapAt(p) != nil || g.occupied(p) || !b.behindTrap(g, m, p) {
				continue
			}
			if posts == nil {
				posts = map[Point]bool{}
			}
			posts[p] = true
		}
	}
	if posts == nil {
		return Point{}, false
	}
	step, n, ok := b.route(g, func(p Point) bool { return posts[p] })
	if !ok || n > postReach || chebyshev(step, g.Player) != 1 || g.MonsterAt(step) != nil || chebyshev(step, m.Pos) <= 1 {
		return Point{}, false
	}
	return step, true
}

// behindTrap says whether m, going for the player on p, crosses a trap of
// deadlyTraps before it is next to it, and is farther from p than the
// player.
func (b *Bot) behindTrap(g *Game, m *Monster, p Point) bool {
	if chebyshev(m.Pos, p) <= chebyshev(g.Player, p) {
		return false
	}
	player, pos := g.Player, m.Pos
	defer func() { g.Player, m.Pos = player, pos }()
	g.Player = p
	for n := 0; n < 2*postReach && chebyshev(m.Pos, p) > 1; n++ {
		q, ok := g.stepFor(m, p)
		if !ok {
			return false
		}
		m.Pos = q
		if t := g.foundTrapAt(q); t != nil && deadlyTraps[t.Def.Effect] {
			return true
		}
	}
	return false
}

// nextToOther says whether p is next to an enemy of ms but m.
func nextToOther(ms []*Monster, m *Monster, p Point) bool {
	for _, o := range ms {
		if o != m && chebyshev(o.Pos, p) <= 1 {
			return true
		}
	}
	return false
}

// trapOnWay says in how many steps m, going for the player standing on
// to, steps onto a trap of lureTraps (found by the player), if it does
// before it is next to the player: the steps of stepFor, the other
// creatures standing still.
func (b *Bot) trapOnWay(g *Game, m *Monster, to Point) (int, bool) {
	player, pos := g.Player, m.Pos
	defer func() { g.Player, m.Pos = player, pos }()
	g.Player = to
	for n := 1; n <= lureReach && chebyshev(m.Pos, to) > 1; n++ {
		p, ok := g.stepFor(m, to)
		if !ok {
			return 0, false
		}
		m.Pos = p
		if t := g.foundTrapAt(p); t != nil && lureTraps[t.Def.Effect] {
			return n, true
		}
	}
	return 0, false
}
