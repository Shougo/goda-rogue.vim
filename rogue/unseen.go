package rogue

// The player unseen (透明, Shougo 2026-12-21): a bolt of 透明 an ally waves
// at it in a fight makes it unseen for unseenTurns. The enemies do not
// find it: they do not attack it, nor turn their abilities on it, nor
// follow it or its footprints; they fight the allies they see, and
// wander. One that senses the player (察知) still finds it. A shopkeeper
// does not talk with it (talkTo), so the allies never make it unseen in a
// shop.

// unseenBy says whether the player is unseen to the monster m now: unseen,
// or lost by m (an ally of 物忘れ struck it: lost).
func (g *Game) unseenBy(m *Monster) bool {
	if g.Unseen == 0 && m.lost == 0 || m.Ally {
		return false
	}
	_, sense := m.ability(AbilitySense)
	return !sense
}

// actUnseen is the action of m that does not find the player: attack an
// ally next to it that it sees, or wander to a tile of a room. It says
// whether m attacked.
func (g *Game) actUnseen(m *Monster) bool {
	if g.attackAlly(m) {
		return true
	}
	if m.tracking || !m.hasTarget || m.Pos == m.target || m.target == g.Player {
		m.target, m.hasTarget, m.tracking = g.wanderTarget(), true, false
	}
	if !g.stepToward(m, m.target) {
		m.hasTarget = false
	}
	return false
}
