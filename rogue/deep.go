package rogue

import (
	"math"
)

// The correction by depth (Shougo 2026-11-29): from the floor
// Rules.DeepFrom, a monster of the floors born there, or ranking up
// there, gets Rules.DeepRate % more max HP and attack, once more every
// Rules.DeepEvery floors. The ranks of the families stay as monsters.txt
// says; it makes the deep floors harder without the middle ones, where
// raising the stats of ranks 3 and 4 made the monsters that rank up on
// the middle floors harder too.
//
// By steps, not a floor at a time, so that the blows to kill a monster
// stay the same over a band of floors (Shougo: the numbers must not
// shift under the player unseen); the floor where it grows says so, and
// looking at a monster shows its numbers and its correction.
//
// 奈落 and 果て correct the attack only (深さ補正の対象 攻撃): over 99
// floors the upgrades the player gathers make its shield and its max HP
// outgrow the attack of the deep monsters (30 at most): about 33 of
// shield at 50F and 56 at 99F, if it merges all it finds. The blows to
// kill a monster stay as they were.

// deepShare is the correction on the floor depth, a percent (0: none).
func (d *Dungeon) deepShare(depth int) int {
	r := d.Rules
	if r.DeepRate <= 0 || depth < r.DeepFrom {
		return 0
	}
	return r.DeepRate * ((depth-r.DeepFrom)/max(r.DeepEvery, 1) + 1)
}

// deeper is n corrected by the depth of this floor.
func (g *Game) deeper(n int) int {
	return int(math.Round(float64(n) * float64(100+g.Dungeon.deepShare(g.Depth)) / 100))
}

// deepen corrects m, of its kind's numbers, by the depth: its max HP (its
// HP in proportion) and its attack. Not an ally, a shopkeeper nor a
// guard.
func (g *Game) deepen(m *Monster) *Monster {
	if m.copies() {
		g.copyAnew(m)
		return m
	}
	s := g.Dungeon.deepShare(g.Depth)
	if s == 0 || m.Ally || m.Def.Kind != "" {
		return m
	}
	if !g.Dungeon.Rules.DeepAttackOnly {
		hp := g.deeper(m.MaxHP)
		m.HP = max(int(math.Round(float64(m.HP)*float64(hp)/float64(m.MaxHP))), 1)
		m.MaxHP = hp
	}
	m.Attack = g.deeper(m.Attack)
	m.Deep = s
	return m
}

// tellDeep says, on a floor where the correction grows, that the monsters
// are stronger from there.
func (g *Game) tellDeep() {
	if s := g.Dungeon.deepShare(g.Depth); s > g.Dungeon.deepShare(g.Depth-1) {
		what := phrase("HP・攻撃")
		if g.Dungeon.Rules.DeepAttackOnly {
			what = phrase("攻撃")
		}
		g.sayf("ここから敵が強くなっている（%s +%d%%）。", what, s)
	}
}
