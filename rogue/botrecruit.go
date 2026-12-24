package rogue

// The bots make allies (Shougo 2026-12-21: in 仲間の洞窟 they start with a
// staff of 仲間): with room for one more, they wave a staff of 仲間 they
// know at the enemy worth most as an ally on one of their lines. Not one
// that keeps away (逃げる) or explodes (爆発); one of 不動 moves as an ally.
// They keep recruitReserve charges known for a danger (the staff answers
// one, bot_danger.go): waving all at once on the first floors, the
// careful bot cleared 仲間の洞窟 less (400 runs: 140 against 163 without
// the rule; 1200 runs: keeping 2, 437 against 436).

// recruit waves a staff of 仲間 the bot knows, not known empty, at the
// enemy it sees worth most as an ally (allyWorth), the first creature on
// one of its lines, if it has room for one more ally.
func (b *Bot) recruit(g *Game) (string, []string) {
	if len(g.allies()) >= g.Dungeon.Rules.MaxAllies {
		return "", nil
	}
	staff := carried(g, func(it *Item) bool {
		return b.known(g, it, EffectRecruit) && !(it.Known && it.Charges <= 0) && !it.Cursed
	})
	if staff == nil || staff.Known && staff.Charges <= recruitReserve {
		return "", nil
	}
	var best *Monster
	var way Point
	for _, m := range g.Monsters {
		if !recruitable(m) || g.hidden(m) || !g.Visible(m.Pos) || magicProof(m) || sendsBack(g, m, reflectStaffs) {
			continue
		}
		d, ok := Point{}, false
		if chebyshev(m.Pos, g.Player) == 1 {
			d = m.Pos.Sub(g.Player)
			ok = g.clearFrom(g.Player, d)
		} else if line, _, onLine := g.lineTo(g.Player, m.Pos, maxReach); onLine && firstOnLine(g, line, m) {
			d, ok = line, true
		}
		if ok && (best == nil || allyWorth(m) > allyWorth(best)) {
			best, way = m, d
		}
	}
	if best == nil {
		return "", nil
	}
	if name := directionName(way); g.Facing != name {
		return "turn", []string{name}
	}
	return b.use(staff, commandWave)
}

// recruitReserve is how many charges of a staff of 仲間 known the bots
// keep for a danger, not to make allies on sight.
const recruitReserve = 2

// recruitable says whether the bots make m an ally: an enemy of the
// floors that can be one and that would be of use.
func recruitable(m *Monster) bool {
	if !m.hostile() || m.Keeper || m.Def.Kind != "" {
		return false
	}
	for _, n := range []AbilityName{AbilityFlee, AbilityExplode} {
		if _, ok := m.ability(n); ok {
			return false
		}
	}
	return true
}

// allyWorth is how much the bots think m is worth as an ally: its HP
// times its attack (how long it stands, how hard it hits).
func allyWorth(m *Monster) int {
	return m.MaxHP * max(m.Attack, 1)
}
