package rogue

import "math"

// A double (写, Shougo 2026-12-23): its attack and its defense are those
// of the player, whatever the player wears; it only strikes. Sealed, it
// has those of monsters.txt left (1 and 1). Its ranks differ by their HP
// and EXP, so neither the correction by depth nor a level beyond the last
// rank makes it hit harder.

// stats are an attack and a defense.
type stats struct{ attack, defense int }

// copies says whether the kind of m is a double, sealed or not.
func (m *Monster) copies() bool {
	return m.Def.has(AbilityCopy)
}

// copyAnew gives the double m the attack and the defense it is to have
// now, what was done to them before undone.
func (g *Game) copyAnew(m *Monster) {
	m.copied = stats{m.Def.Attack, m.Def.Defense}
	if _, ok := m.ability(AbilityCopy); ok {
		m.copied = stats{g.Attack(), g.Defense()}
	}
	m.Attack, m.Defense, m.Deep = m.copied.attack, m.copied.defense, 0
	m.poisoned = 0
}

// copyPlayer brings the doubles of the floor to the attack and the defense
// the player has now, as the player changes its gear or loses strength. One
// weakened (by a poison, say) stays so, in proportion.
func (g *Game) copyPlayer() {
	for _, m := range g.Monsters {
		if !m.copies() {
			continue
		}
		was, attack, defense, poisoned := m.copied, m.Attack, m.Defense, m.poisoned
		if g.copyAnew(m); was == (stats{}) {
			continue
		}
		m.Attack = max(inProportion(attack, was.attack, m.copied.attack), 1)
		m.Defense = inProportion(defense, was.defense, m.copied.defense)
		if poisoned > 0 {
			m.poisoned = max(m.copied.attack-m.Attack, 0)
		}
	}
}

// inProportion is n of was as a part of now.
func inProportion(n, was, now int) int {
	if was <= 0 || n == was {
		return now
	}
	return int(math.Round(float64(n) * float64(now) / float64(was)))
}
