package rogue

import "slices"

// Which pots known the bots keep (Shougo 2026-12-17, from the bot's far
// 99F runs, where a pot slot was half the inventory's: 7 kinds of incense
// held at 30F, ~2.6 slots a run): 保存, 回復, 印, 合成 always; 弱化, 解呪,
// 修理 too (better kept: they take what is of little use, cursed or
// cracked); 視界不良 and 煙 as the scrolls of a monster house (the bot
// burns 視界不良 in danger: incenseAnswers); 耐炎耐爆, 身かわし and 山彦
// only with a use in the monster table of this floor or the next ones
// (incenseAhead); 呪い only with a bracelet of 呪い力 known; 攻め and 守り
// (of a limited use) with room to spare; 目配り with a monster that sucks
// the gear in or a thief ahead (guardGear); 換金 never. Careful 400
// runs (rl..rl4) with 視界不良 burnt too (incenseAnswers): far 99F mean
// floor 48.5 -> 50.1 (cleared 3 -> 3), far 50F cleared 141 -> 158, cave
// 338 -> 335, ゴーゴー果て・極 75 -> 73.

// incenseAhead is how many floors, this one first, the monster table is
// looked at for a use of a pot (Shougo 2026-12-17: 5).
const incenseAhead = 5

// potSpare is how many places a pot of a limited use (攻め, 守り) wants
// left free in the inventory to be kept.
const potSpare = 2

// keptPotKnown says, for a pot known, whether the bots keep it (keep),
// when this rule decides (ok); for the other pots, other rules of useless
// do.
func keptPotKnown(g *Game, it *Item) (keep, ok bool) {
	switch it.Def.Effect {
	case EffectKeep, EffectHealPot, EffectSlotPot, EffectSynthesis, EffectWeaker, EffectClearPot, EffectMendPot,
		EffectIncenseFog, EffectSmokePot:
		return true, true
	case EffectIncenseFire:
		return monstersAhead(g, func(m *MonsterDef) bool { return m.has(AbilityBreath, AbilityExplode) }), true
	case EffectIncenseDodge:
		return monstersAhead(g, func(m *MonsterDef) bool { return m.has(AbilityShoot, AbilityThrow) }), true
	case EffectIncenseEcho:
		return monstersAhead(g, func(m *MonsterDef) bool { return m.has(AbilityMagic) }), true
	case EffectCursePot:
		return slices.ContainsFunc(g.Inventory, func(o *Item) bool {
			return o.Def.Category == CategoryBracelet && o.Def.Effect == EffectCursePower && g.identified[o.Def.ID]
		}), true
	case EffectIncenseAttack, EffectIncenseGuard:
		return g.Dungeon.Rules.Capacity-len(g.Inventory) >= potSpare, true
	case EffectIncenseWatch:
		// (Against the monsters that suck the gear in, and thieves:
		// guardGear.)
		return monstersAhead(g, watchDef), true
	case EffectCash:
		return false, true
	}
	return false, false
}

// monstersAhead says whether the monster table of this floor or of one of
// the next incenseAhead-1 has a monster ok says yes to.
func monstersAhead(g *Game, ok func(*MonsterDef) bool) bool {
	for d := g.Depth; d < g.Depth+incenseAhead && d <= g.Dungeon.Floors; d++ {
		f := monsterFloorOf(g, d)
		for _, r := range g.Dungeon.MonsterRows {
			if r.First > f || f > r.Last || r.Weight <= 0 {
				continue
			}
			if m := g.Dungeon.Monster(r.ID); m != nil && ok(m) {
				return true
			}
		}
	}
	return false
}

// has says whether m has one of the abilities names.
func (m *MonsterDef) has(names ...AbilityName) bool {
	return slices.ContainsFunc(m.Abilities, func(a Ability) bool { return slices.Contains(names, a.Name) })
}
