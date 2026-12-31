package rogue

import (
	"slices"
)

// still says whether m never moves by itself (AbilityStill); a staff, a
// blow or a charge may still move it.
func (m *Monster) still() bool {
	_, ok := m.ability(AbilityStill)
	// (An ally moves: Shougo 2026-12-21.)
	return ok && !m.Ally
}

// holdBy is m, after a blow that hit the player, holding it by its
// ability (AbilityHold): the player cannot step away (Stuck) for so many
// turns.
func (g *Game) holdBy(m *Monster) {
	a, ok := m.ability(AbilityHold)
	g.stillHeld()
	if !ok || g.rng.IntN(100) >= a.Values[0] || g.Stuck >= a.Values[1] {
		return
	}
	g.Stuck, g.heldBy = a.Values[1], m
	g.suffersState(TrapSnare)
	g.sayf("%sに捕まった！", m.called())
}

// loosened is the player taken elsewhere at once (sent away, pulled, blown
// away): a snare stays where it was, and what holds the player lets go of
// it, unless it is still next to it.
func (g *Game) loosened() {
	if g.heldBy == nil {
		g.Stuck = 0
		return
	}
	g.stillHeld()
}

// stillHeld says whether the player is still held, Stuck: by a snare, or
// by a monster there and next to it. A monster gone,
// or made an ally, lets it go.
func (g *Game) stillHeld() bool {
	if g.letGo() {
		g.Stuck, g.heldBy = 0, nil
		return false
	}
	return true
}

// letGo says whether the monster that held the player does no more: gone,
// away or an ally (stillHeld frees the player then).
func (g *Game) letGo() bool {
	m := g.heldBy
	return m != nil && (!slices.Contains(g.Monsters, m) || chebyshev(m.Pos, g.Player) > 1 || m.Ally)
}

// holdDrain is m draining those it holds (AbilityHold), before what else
// it does: they lose the HP, defense aside, and m gains it (Shougo
// 2026-12-22: an ally does it to the enemies too).
func (g *Game) holdDrain(m *Monster) {
	a, ok := m.ability(AbilityHold)
	if !ok || a.Values[2] == 0 {
		return
	}
	if g.holds(m) {
		g.drainPlayer(m, m.Name, a.Values[2])
	}
	// (A copy: one may die of it.)
	for _, f := range slices.Clone(g.Monsters) {
		if g.Over == "" && f.holder == m && g.held(f) {
			g.drainMonster(m, f, a.Values[2])
		}
	}
}

// holdMonster is m, after a blow that hit f, an ally or an enemy of it,
// holding f as it holds the player (holdBy): f does not step for so many
// of its actions.
func (g *Game) holdMonster(m, f *Monster) {
	a, ok := m.ability(AbilityHold)
	if !ok || g.rng.IntN(100) >= a.Values[0] || g.held(f) && f.heldFor >= a.Values[1] {
		return
	}
	f.holder, f.heldFor = m, a.Values[1]
	g.allySay(m, f, "%sは%sを捕まえた！", m.called(), f.called())
}

// held says whether the monster f is held now: by one there, next to it
// and not on its side.
func (g *Game) held(f *Monster) bool {
	m := f.holder
	if m == nil {
		return false
	}
	if f.heldFor <= 0 || m.Ally == f.Ally || chebyshev(m.Pos, f.Pos) > 1 || !slices.Contains(g.Monsters, m) {
		f.holder, f.heldFor = nil, 0
		return false
	}
	return true
}

// actHeld is an action of the monster f held: a blow at a foe next to it,
// and no step; in a web, confused, blind or ぞわぞわ it does nothing. It
// says whether f attacked.
func (g *Game) actHeld(f *Monster) bool {
	f.heldFor--
	for _, n := range []*int{&f.Webbed, &f.Confused, &f.Blind, &f.Zowa} {
		if *n > 0 {
			*n--
			return false
		}
	}
	switch {
	case f.Ally:
		return g.allyStrike(f)
	case g.sanctuary(g.Player) || g.unseenBy(f):
		return g.attackAlly(f)
	}
	return g.attackNext(f)
}

// holds says whether m holds the player now.
func (g *Game) holds(m *Monster) bool {
	return g.heldBy == m && g.Stuck > 0 && g.stillHeld()
}

// burn is the item it, thrown or shot by the player, reaching m: a
// monster that burns things (AbilityBurn) burns it, with no effect. It
// says whether it burnt.
func (g *Game) burn(m *Monster, it *Item) bool {
	if _, ok := m.ability(AbilityBurn); !ok {
		return false
	}
	g.provoke(m)
	if grillable(it) && g.Dungeon.grilledDef() != nil {
		// (An onigiri is grilled, and falls by it.)
		g.grill(it)
		g.sayf("%sに焼かれて、焼きおにぎりになった。", m.called())
		g.land(it, m.Pos)
		return true
	}
	g.sayf("%sは%sに燃やされた！", g.Name(it), m.called())
	return true
}

// holdText describes AbilityHold.
func holdText(v []int) string {
	s := trf("攻撃が当たると%d%%で%dターン捕まえる。離れられない", v[0], v[1])
	if v[2] > 0 {
		s += trf("。捕まえている間は毎ターン、防御に関係なくHPを%d吸い取る", v[2])
	}
	return s
}
