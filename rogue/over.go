package rogue

import (
	"math"
	"strconv"
	"strings"
)

// Over-rank monsters (Shougo, 2026-11-19 and 2026-11-24): a monster of rank 4
// that ranks up (by the second wind, by a prayer (AbilityCheer), or by
// defeating another, a rabbit say) goes beyond its rank: each time, its
// attack and its defense grow by a share (rules.txt 超過攻撃 and 超過防御,
// 130 and 120 percent by default), its max HP stays, as in Shiren
// (レベル4超過: attack nearly doubles, HP does not change; here less, x2
// being too much). It keeps its kind, its color and its EXP; its name gets
// the level, from 2: 玉兎2, 玉兎3, ...

// The percents of the attack and the defense a level beyond rank 4, when
// rules.txt has none.
const (
	defaultOverAttack  = 130
	defaultOverDefense = 120
)

// overMark is between the ID of a monster and its levels beyond its rank
// in the monster tables: ryu4+1 is 竜王2 (Shougo 2026-12-23: 修羅の洞窟
// has them among the monsters of its last floors).
const overMark = "+"

// maxOver is the most levels beyond a table may ask for: a digit in the
// name.
const maxOver = 8

// overKind is the kind of id, a monster of the last rank with its levels
// beyond (ryu4+1), or nil: its base with the attack, the defense and the
// name it has there. It is not among Dungeon.Monsters; a monster made of
// it (newMonster) is of the base, as one that ranked up.
func (d *Dungeon) overKind(id string) *MonsterDef {
	base, levels, ok := strings.Cut(id, overMark)
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(levels)
	def := d.Monster(base)
	if err != nil || n < 1 || n > maxOver || def == nil || def.Rank < maxRank || def.Kind != "" {
		return nil
	}
	return d.beyond(def, n)
}

// beyond is the kind def, of the last rank, levels beyond it.
func (d *Dungeon) beyond(def *MonsterDef, levels int) *MonsterDef {
	over := *def
	over.ID, over.Name = def.ID+overMark+strconv.Itoa(levels), overName(def, levels)
	over.Attack = overStat(def.Attack, d.Rules.OverAttack, levels)
	over.Defense = overStat(def.Defense, d.Rules.OverDefense, levels)
	over.Over, over.base = levels, def
	return &over
}

// tableMonster is the monster id of a monster table, or nil if there is
// none or it is not one of the floors (a shopkeeper, a guard). One with
// levels beyond its rank is made the first time.
func (d *Dungeon) tableMonster(id string) *MonsterDef {
	m := d.Monster(id)
	if m == nil {
		if m = d.overKind(id); m != nil {
			d.overKinds = append(d.overKinds, m)
		}
	}
	if m == nil || m.Kind != "" {
		return nil
	}
	return m
}

// overName is the name of def, levels beyond its rank.
func overName(def *MonsterDef, levels int) string {
	return def.Name + strconv.Itoa(levels+1)
}

// overRank ranks m, of the last rank of its family, beyond it.
func (g *Game) overRank(m *Monster) {
	if m.Rank < maxRank {
		return
	}
	m.Over++
	m.Attack, m.Defense = g.overStats(m)
	m.poisoned = 0
	m.Name = overName(m.Def, m.Over)
	if m.copies() {
		g.copyAnew(m)
	}
}

// overStats is the attack and the defense of m, m.Over levels beyond its
// rank, on this floor.
func (g *Game) overStats(m *Monster) (attack, defense int) {
	r := g.Dungeon.Rules
	return g.deeper(overStat(m.Def.Attack, r.OverAttack, m.Over)), overStat(m.Def.Defense, r.OverDefense, m.Over)
}

// overStat is base grown by pct percent, levels times.
func overStat(base, pct, levels int) int {
	return int(math.Round(float64(base) * math.Pow(float64(pct)/100, float64(levels))))
}
