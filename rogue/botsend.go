package rogue

import "slices"

// deadlyTraps are the traps that rid the player of an enemy, where they
// are shared (trapsShared).
var deadlyTraps = map[TrapEffect]bool{TrapPit: true, TrapMine: true, TrapBigMine: true, TrapOnigiri: true}

// sendTurns is how many turns an enemy takes to kill, at least, for the
// bot to spend a charge on it (sendToTrap).
const sendTurns = 3

// sendToTrap sends an enemy onto a trap that kills it or takes it away
// (deadlyTraps), where the traps are shared, by a staff known: blown away
// or pulled so that it lands on one, or swapped with the player standing
// on one. The first creature on a line from the player, dangerous or long
// to kill, awake. And with two or more coming, none next to the player,
// that would likely kill it, it reads a scroll of 罠 known: they step onto
// the traps around it.
func (b *Bot) sendToTrap(g *Game) (string, []string) {
	if !b.Lure || !g.trapsShared() {
		return "", nil
	}
	if action, args := b.trapsBetween(g); action != "" {
		return action, args
	}
	for _, s := range []struct {
		effect Effect
		lands  func(*Game, *Monster, Point) Point
	}{
		{EffectBlowAway, blownTo},
		{Effect(MagicPull), pulledTo},
		{EffectSwap, func(g *Game, _ *Monster, _ Point) Point { return g.Player }},
	} {
		staff := knownStaff(g, func(e Effect) bool { return e == s.effect })
		if staff == nil {
			continue
		}
		for _, m := range g.visibleEnemies() {
			if m.Keeper || m.asleep() || !g.trapsCatch(m) || magicProof(m) || sendsBack(g, m, reflectStaffs) ||
				killTurns(g, m) < sendTurns && !b.dangerous(g, []*Monster{m}) {
				continue
			}
			d, ok := boltLine(g, m)
			if !ok {
				continue
			}
			if t := g.foundTrapAt(s.lands(g, m, d)); t == nil || !deadlyTraps[t.Def.Effect] {
				continue
			}
			if name := directionName(d); g.Facing != name {
				return "turn", []string{name}
			}
			return b.use(staff, commandWave)
		}
	}
	return b.leadOver(g)
}

// leadReach is how many steps the bot walks with an enemy behind it for
// the enemy to step onto a trap (leadOver), and leadHits how often the enemy
// may strike it on the way.
const (
	leadReach = 8
	leadHits  = 1
)

// leadOver walks over a trap of deadlyTraps with an enemy next to the player
// behind it (Claude's playtest, 2026-12-28: one that follows on a line
// steps where the player stood). For one alone in reach, no faster than
// the player, long to kill or dangerous; the walk is played ahead by its
// steps (leadTo). Once a stretch of leadReach steps for each enemy.
func (b *Bot) leadOver(g *Game) (string, []string) {
	near := b.adjacent(g)
	if len(near) != 1 || g.Stuck > 0 || g.Webbed > 0 || len(b.threats(g)) > 2 {
		return "", nil
	}
	m := near[0]
	if m.Keeper || m.asleep() || m.still() || strikesFromAfar(m) || m.Speed != SpeedNormal || !g.trapsCatch(m) ||
		killTurns(g, m) < sendTurns && !b.dangerous(g, near) {
		return "", nil
	}
	b.awaitOn(g)
	if b.led == nil {
		b.led = map[*Monster]int{}
	}
	if b.led[m] >= leadReach {
		return "", nil
	}
	best, bestCost := Point{}, -1
	for _, t := range g.Traps {
		if !t.Found || !deadlyTraps[t.Def.Effect] || chebyshev(t.Pos, g.Player) >= leadReach {
			continue
		}
		if step, cost, ok := b.leadTo(g, m, t.Pos); ok && (bestCost < 0 || cost < bestCost) {
			best, bestCost = step, cost
		}
	}
	if bestCost < 0 {
		return "", nil
	}
	b.led[m]++
	return "move", []string{directionName(best.Sub(g.Player))}
}

// leadTo plays ahead the player walking to the trap at to, and on from it
// a step or two, m behind it: the first step, and the steps taken with a
// blow of m counted as many, if m steps onto the trap in time.
func (b *Bot) leadTo(g *Game, m *Monster, to Point) (Point, int, bool) {
	player, pos := g.Player, m.Pos
	defer func() { g.Player, m.Pos = player, pos }()
	first, passed := Point{}, player == to
	hits := 0
	for n := 1; n <= leadReach; n++ {
		p, ok := b.leadStep(g, m, to, passed)
		if !ok {
			return Point{}, 0, false
		}
		if n == 1 {
			first = p
		}
		g.Player = p
		passed = passed || p == to
		if chebyshev(m.Pos, p) == 1 && g.clearFrom(m.Pos, p.Sub(m.Pos)) {
			if hits++; hits > leadHits {
				return Point{}, 0, false
			}
			continue
		}
		q, ok := g.stepFor(m, p)
		if !ok {
			return Point{}, 0, false
		}
		m.Pos = q
		if t := g.foundTrapAt(q); t != nil {
			return first, n + hits*leadReach, deadlyTraps[t.Def.Effect]
		}
	}
	return Point{}, 0, false
}

// leadStep is the next step of the player on the walk of leadTo: nearer
// to the trap at to, or, past it, away from it; of those, out of the reach
// of m, else the farthest from it.
func (b *Bot) leadStep(g *Game, m *Monster, to Point, passed bool) (Point, bool) {
	dist := g.distances(to, false)
	here, ok := g.index(g.Player)
	if !ok || dist[here] < 0 {
		return Point{}, false
	}
	best, bestCrow := Point{}, -1
	for _, d := range around {
		p := g.Player.Add(d)
		i, ok := g.index(p)
		if !ok || dist[i] < 0 || !passed && dist[i] >= dist[here] || passed && dist[i] <= dist[here] ||
			!g.IsSeen(p) || !g.Level.At(p).Walkable() || g.occupied(p) || !g.clearFrom(g.Player, d) || g.inShop(p) {
			continue
		}
		if passed && d == g.Player.Sub(m.Pos) {
			// (Straight on: m steps where the player stood.)
			return p, true
		}
		if c := crow(m.Pos, p); c > bestCrow {
			best, bestCrow = p, c
		}
	}
	return best, bestCrow >= 0
}

// trapsBetween reads a scroll of 罠 before a crowd reaches the player.
func (b *Bot) trapsBetween(g *Game) (string, []string) {
	if g.Sealed || g.Blind > 0 || len(b.adjacent(g)) > 0 {
		return "", nil
	}
	coming := slices.DeleteFunc(b.threats(g), func(m *Monster) bool {
		return m.asleep() || m.still() || strikesFromAfar(m) || !g.trapsCatch(m)
	})
	if len(coming) < 2 || !b.dangerous(g, coming) {
		return "", nil
	}
	scroll := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryScroll && b.known(g, it, EffectTraps) && !(it.Cursed && it.curseKnown())
	})
	if scroll == nil {
		return "", nil
	}
	return b.use(scroll, commandRead)
}

// boltLine is the way of a bolt from the player that hits m first.
func boltLine(g *Game, m *Monster) (Point, bool) {
	v := m.Pos.Sub(g.Player)
	if v.X != 0 && v.Y != 0 && abs(v.X) != abs(v.Y) {
		return Point{}, false
	}
	d := Point{sign(v.X), sign(v.Y)}
	for p := g.Player; g.clearFrom(p, d); {
		p = p.Add(d)
		if !g.Level.At(p).Open() {
			break
		}
		if o := g.MonsterAt(p); o != nil {
			return d, o == m
		}
	}
	return Point{}, false
}

// blownTo is where m lands, blown away by d (Game.fling).
func blownTo(g *Game, m *Monster, d Point) Point {
	p := m.Pos
	for range blowAwayTiles {
		next := p.Add(d)
		if !g.clearFrom(p, d) || !g.Level.At(next).Open() || g.occupied(next) {
			break
		}
		p = next
		if g.caughtAt(m, p) {
			break
		}
	}
	return p
}

// pulledTo is where m lands, pulled to the player, on the way d from it,
// by a line free of others (boltLine).
func pulledTo(g *Game, m *Monster, d Point) Point {
	p := m.Pos
	for next := p.Sub(d); next != g.Player; next = p.Sub(d) {
		p = next
		if g.caughtAt(m, p) {
			break
		}
	}
	return p
}
