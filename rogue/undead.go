package rogue

import (
	"slices"
)

// revive is m defeated: the first time, a monster that gets up
// (AbilityRevive) does, with a share of its max HP, and gives nothing
// yet. It says whether it got up.
func (g *Game) revive(m *Monster) bool {
	a, ok := m.ability(AbilityRevive)
	if !ok || m.Revived {
		return false
	}
	m.Revived, m.Fused = true, false
	m.HP = max(m.MaxHP*a.Values[0]/100, 1)
	if g.sees(g.Player, m.Pos) {
		g.sayf("%sは倒れたが、また起き上がった！", m.called())
	}
	return true
}

// fuse is m hurt: one that explodes (AbilityExplode), down to its share
// of HP, will: not at once, but at its action after the player's next one
// (Shougo 2026-12-24: it blew up right after the warning, with no turn to
// step away).
func (g *Game) fuse(m *Monster) {
	a, ok := m.ability(AbilityExplode)
	if !ok || m.Fused || m.HP*100 > m.MaxHP*a.Values[0] {
		return
	}
	m.Fused, m.waits = true, true
	if g.sees(g.Player, m.Pos) {
		g.sayf("%sは今にも爆発しそうだ！", m.called())
	}
}

// explodes says whether m, about to explode, still does: not once its
// ability is gone (sealed, muted, of another rank or kind).
func (g *Game) explodes(m *Monster) bool {
	_, ok := m.ability(AbilityExplode)
	m.Fused = ok
	return ok
}

// explode is m exploding: every creature next to it loses its share of
// HP (at least 1, and a monster may die of it), the items next to it and
// under it burn, and it is gone, giving nothing.
func (g *Game) explode(m *Monster) {
	a, _ := m.ability(AbilityExplode)
	shown := g.sees(g.Player, m.Pos)
	g.remove(m)
	g.showBlast(m.Pos)
	g.sayf("%sが爆発した！", m.called())
	share := 100
	if len(a.Values) > 1 {
		share = a.Values[1]
	}
	g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return chebyshev(it.Pos, m.Pos) <= 1 })
	for _, f := range slices.Clone(g.Monsters) {
		if chebyshev(f.Pos, m.Pos) > 1 {
			continue
		}
		n := max(f.HP*share/100, 1)
		n = g.fireHarm(f, n)
		f.lose(n)
		f.Dozing = false
		if shown {
			g.sayf("%sに%dのダメージ。", f.called(), n)
		}
		g.stands(f, nil, false, shown)
	}
	if chebyshev(g.Player, m.Pos) <= 1 {
		g.playerHurt(g.blastDamage(max(g.HP*share/100, 1)), m)
		g.grillCarried()
	}
}
