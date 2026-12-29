package rogue

// support is m helping another monster it sees, by its abilities, in
// the place of its action: healing one that is hurt (AbilityHeal), or
// ranking one up (AbilityCheer), one of the last rank beyond it (over.go).
// It says whether it did.
func (g *Game) support(m *Monster) bool {
	if a, ok := m.ability(AbilityHeal); ok && g.rng.IntN(100) < a.Values[0] {
		if f := g.helped(m, func(f *Monster) bool { return f.HP < f.MaxHP }); f != nil {
			n := min(a.Values[1], f.MaxHP-f.HP)
			f.HP += n
			if g.sees(g.Player, m.Pos) {
				g.sayf("%sは%sのHPを%d回復した。", m.called(), f.called(), n)
			}
			return true
		}
	}
	if a, ok := m.ability(AbilityCheer); ok && g.rng.IntN(100) < a.Values[0] {
		if f := g.helped(m, func(f *Monster) bool {
			_, cheers := f.ability(AbilityCheer)
			return f.Def.Kind == "" && !cheers && !f.Prayed && g.canRankUp(f)
		}); f != nil {
			name := f.called()
			g.rankUp(f)
			f.Prayed = true
			if g.sees(g.Player, m.Pos) || g.sees(g.Player, f.Pos) {
				g.sayf("%sの祈りで%sは%sになった！", m.called(), name, f.Name)
			} else {
				// (Shougo 2026-12-25: a dragon far above its floor came of
				// one, and nothing told why.)
				g.say("どこかで祈りの声がした。敵が強くなったようだ。")
			}
			return true
		}
	}
	return false
}

// pray is the ally m praying for the player, by its ability (AbilityCheer),
// in the place of its action: the player, in its sight, gains a share of
// the EXP from its level to the next, so many times a floor. It says
// whether it did.
func (g *Game) pray(m *Monster) bool {
	a, ok := m.ability(AbilityCheer)
	if !ok || a.Values[1] == 0 || !g.sees(m.Pos, g.Player) {
		return false
	}
	if m.prayedOn != g.Depth {
		m.prayedOn, m.prayers = g.Depth, 0
	}
	exp := g.prayerEXP(a.Values[1])
	if m.prayers >= a.Values[2] || exp == 0 || g.rng.IntN(100) >= a.Values[0] {
		return false
	}
	m.prayers++
	g.EXP += exp
	g.sayf("%sの祈りで主は経験値を%d得た。", m.called(), exp)
	g.levelUps()
	return true
}

// prayerEXP is share percent of the EXP from the player's level to the
// next, at least 1; 0 at the top level.
func (g *Game) prayerEXP(share int) int {
	growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]
	if g.PlayerLevel-1 >= len(growth) {
		return 0
	}
	step := growth[g.PlayerLevel-1].EXP - g.levelEXP(g.PlayerLevel)
	return max(step*share/100, 1)
}

// helped returns the first other enemy that m sees and that ok accepts;
// nil if none.
func (g *Game) helped(m *Monster, ok func(*Monster) bool) *Monster {
	for _, f := range g.Monsters {
		if f != m && f.hostile() && g.sees(m.Pos, f.Pos) && ok(f) {
			return f
		}
	}
	return nil
}
