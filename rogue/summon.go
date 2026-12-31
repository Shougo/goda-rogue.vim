package rogue

// A summoner (召, Shougo 2026-12-23): it warps the monsters of the floor
// to the player. It makes none, so there is nothing to gain by letting it
// live: the more of the floor are defeated, the fewer it has to call; and
// who runs for the stairs meets those left behind. Only those awake come,
// and a higher rank calls more times.

// summon is m that summons (AbilitySummon), seeing the player, warping
// another monster of the floor to a free tile next to the player, by its
// chance and as many times as it can; it says whether it did. The one
// that comes waits its next action out: the player acts first.
func (g *Game) summon(m *Monster) bool {
	a, ok := m.ability(AbilitySummon)
	if !ok || m.summons >= a.Values[1] || !g.sees(m.Pos, g.Player) || g.grounded() {
		return false
	}
	var fs []*Monster
	for _, f := range g.Monsters {
		if f != m && g.summonable(f) {
			fs = append(fs, f)
		}
	}
	var free []Point
	for _, d := range around {
		p := g.Player.Add(d)
		if g.Level.At(p).Walkable() && !g.occupied(p) && g.clearFrom(g.Player, d) {
			free = append(free, p)
		}
	}
	if len(fs) == 0 || len(free) == 0 || g.rng.IntN(100) >= a.Values[0] {
		return false
	}
	f := fs[g.rng.IntN(len(fs))]
	g.warpMonster(f, free[g.rng.IntN(len(free))])
	f.waits = true
	f.target, f.hasTarget = g.Player, true
	m.summons++
	g.event("summoned %s", f.Def.ID)
	g.sayf("%sは%sを呼び寄せた！", m.called(), f.called())
	return true
}

// summonable says whether f comes when called: an enemy of the floors,
// awake and free to act, that the player does not see. Not one that stays
// where it is, flees, or summons itself.
func (g *Game) summonable(f *Monster) bool {
	if !f.hostile() || f.Def.Kind != "" || f.Dozing || f.Asleep > 0 || f.Bound > 0 || f.holder != nil || f.Fled || f.still() || g.sees(g.Player, f.Pos) {
		return false
	}
	_, summons := f.ability(AbilitySummon)
	_, flees := f.ability(AbilityFlee)
	return !summons && !flees
}
