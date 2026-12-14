package rogue

// The warning of a blow that may kill (Shougo 2026-12-14, after the
// strategy video "20分で上級者になれる立ち回り解説", しらたきch: do not
// strike trusting the blow hits when a miss is death; Shiren 6 warns of
// it too). An enemy in sight that could kill the player in its next turn
// next to it is lethal: the top line says 危険！ by the HP bar, in the
// color of low HP, and the enemy has a background on the map.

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

// lethal says whether m, an enemy in sight and awake, could kill the
// player in its next turn next to it.
func (g *Game) lethal(m *Monster) bool {
	return m.hostile() && !m.asleep() && g.Visible(m.Pos) && !g.hidden(m) && g.HP > 0 && lethalBlows(g, m) >= g.HP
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
