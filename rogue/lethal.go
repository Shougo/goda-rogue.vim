package rogue

// The warning of a blow that may kill (Shougo 2026-12-14, after the
// strategy video "20分で上級者になれる立ち回り解説", しらたきch: do not
// strike trusting the blow hits when a miss is death; Shiren 6 warns of
// it too). An enemy in sight that could kill the player in its next turn
// next to it is lethal: the top line says 危険！ by the HP bar, in the
// color of low HP, and the enemy has a background on the map. A blow
// from afar counts too (14v, 2026-12-20): an enemy that could kill the
// player from where it is in its next turn (a shot, a breath, a charge)
// is lethal as well.

// lethalBlows is the most damage m can do to the player in one of its
// turns next to it: the worst blow (a critical hit, a drain counted),
// twice for one that moves twice.
func lethalBlows(g *Game, m *Monster) int {
	n := len(hitDamages(g, m)) - 1
	if m.Speed == SpeedDouble {
		n *= 2
	}
	return n
}

// farLethalBlows is the most damage m can do to the player from where it
// is in one of its turns, not next to it (farHits: a shot, a breath, a
// thing thrown, a charge, a swoop, a long reach), twice for one that
// moves twice; 0 if it cannot from there.
func farLethalBlows(g *Game, m *Monster) int {
	hits := farHits(g, m)
	if hits == nil {
		return 0
	}
	n := len(hits) - 1
	if m.Speed == SpeedDouble {
		n *= 2
	}
	return n
}

// lethal says whether m, an enemy in sight and awake, could kill the
// player in its next turn next to it, or from where it is.
func (g *Game) lethal(m *Monster) bool {
	if !m.hostile() || m.asleep() || !g.Visible(m.Pos) || g.hidden(m) || g.HP <= 0 {
		return false
	}
	return max(lethalBlows(g, m), farLethalBlows(g, m)) >= g.HP
}

// lethalInSight says whether an enemy in sight is lethal.
func (g *Game) lethalInSight() bool {
	for _, m := range g.Monsters {
		if g.lethal(m) {
			return true
		}
	}
	return false
}
