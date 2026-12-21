package rogue

// webbed is what the bot does in a web, where it can only walk: with no
// enemy awake near, it waits for the web to pass; on the stairs, it goes
// down; else it steps to where the enemies are the least likely to kill
// it while the web lasts (toward the stairs in sight as to any tile), or
// stays if no step is better.
func (b *Bot) webbed(g *Game) (string, []string) {
	b.rule = "糸に絡まって逃げる"
	ms := b.threats(g)
	awake := false
	for _, m := range ms {
		awake = awake || !m.Dozing
	}
	if !awake {
		return "wait", nil
	}
	if g.Player == g.Stairs {
		return "stairs", nil
	}
	turns := g.Webbed
	best, bestDeath, bestNear := "", fightDeathWebbed(g, ms, turns), nearAfter(g, ms, g.Player)
	try := func(name string, p Point, turns int) {
		death, near := fleeDeath(g, ms, g.HP, turns, p), nearAfter(g, ms, p)
		if death < bestDeath || death == bestDeath && near < bestNear {
			best, bestDeath, bestNear = name, death, near
		}
	}
	if b.seesStairs(g) {
		if p, dist, ok := b.route(g, func(p Point) bool { return b.stairs(g, p) }); ok && g.MonsterAt(p) == nil {
			try(directionName(p.Sub(g.Player)), p, dist)
		}
	}
	for _, name := range clockwise {
		d := Directions[name]
		p := g.Player.Add(d)
		if !g.canStep(d) || !g.Level.At(p).Walkable() || g.MonsterAt(p) != nil || g.foundTrapAt(p) != nil {
			continue
		}
		if g.deadEnd(p) {
			// (Walked into, the enemies behind strike it at its end.)
			continue
		}
		try(name, p, turns)
	}
	if best == "" {
		return "wait", nil
	}
	return "move", []string{best}
}

// fightDeathWebbed is the chance that the player dies standing under the
// blows of ms for turns, striking none back.
func fightDeathWebbed(g *Game, ms []*Monster, turns int) float64 {
	var foes []foe
	for _, m := range ms {
		if first := arrival(g, m) + 1; !m.Dozing && first <= turns {
			foes = append(foes, foe{hitDamages(g, m), first, turns, m, 0})
		}
	}
	return deathDP(g, g.HP, foes)
}

// nearAfter is how many of ms, awake, would stand next to p.
func nearAfter(g *Game, ms []*Monster, p Point) int {
	n := 0
	for _, m := range ms {
		if !m.Dozing && chebyshev(m.Pos, p) <= 1 && g.clearFrom(m.Pos, p.Sub(m.Pos)) {
			n++
		}
	}
	return n
}

// deadEnd says whether p has no way on but back to the player.
func (g *Game) deadEnd(p Point) bool {
	for _, d := range around {
		q := p.Add(d)
		if q != g.Player && g.Level.At(q).Walkable() && g.clearFrom(p, d) && chebyshev(q, g.Player) > 1 && g.MonsterAt(q) == nil {
			return false
		}
	}
	return true
}
