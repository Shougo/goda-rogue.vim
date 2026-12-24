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
	// (One not carried, as on the floor at the feet, comes after those
	// carried: else of two of the same room, the one carried and the one
	// on the floor were each kept by turns, and the bots swapped them
	// back and forth, up to 86 times on a floor.)
	at := func(o *Item) int {
		if i := slices.Index(g.Inventory, o); i >= 0 {
			return i
		}
		return len(g.Inventory)
	}
	if oneOfKind(it.Def.Effect) && slices.ContainsFunc(g.Inventory, func(o *Item) bool {
		return o != it && !o.ForSale && o.Def.ID == it.Def.ID && (potRoom(o) > potRoom(it) ||
			potRoom(o) == potRoom(it) && at(o) < at(it))
	}) {
		// One of a kind is enough: the one of more room is kept.
		return false, true
	}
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
		f := g.Dungeon.monsterFloor(d)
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

// (The rest of these rules, Shougo 2026-12-18: one pot of a kind that
// uses up what goes in, 山彦 burnt (burnEcho), and a pot of 眠り or 煙 or
// 視界不良 for a big monster house with no scroll (housePot). Careful 400
// runs (rl..rl4): far 99F mean floor 50.0 -> 50.3, cleared 10 -> 6; far
// 50F 145 -> 155; cave 329 -> 324: all within noise.)

// oneOfKind says whether the bots keep one pot of the kind e at most
// (Shougo 2026-12-17): those that use up what goes in (incense, 換金,
// 底抜け); of the others, more hold more.
func oneOfKind(e Effect) bool {
	return isIncense(e) || e == EffectCash || e == EffectBottomless
}

// potRoom is the room left in a pot, as far as the player knows.
func potRoom(it *Item) int { return it.Charges - len(it.Contents) }

// housePot is the bot's answer, with no scroll for it, to the monsters of
// a monster house awake about the player (Shougo 2026-12-17: 煙 and
// 視界不良 answer a monster house as the scrolls do): a pot of 眠り or 煙
// thrown at the nearest awake on a line (a cloud on the whole room),
// else 視界不良 burnt (the enemies not next to the player lose it).
func (b *Bot) housePot(g *Game) (botAnswer, bool) {
	var target *Monster
	for _, m := range g.visibleEnemies() {
		if m.Dozing || m.Asleep > 0 {
			continue
		}
		if _, ok := throwLine(g, m.Pos); ok && (target == nil || chebyshev(m.Pos, g.Player) < chebyshev(target.Pos, g.Player)) {
			target = m
		}
	}
	if target != nil && g.probePots {
		for _, e := range []Effect{EffectSleepPot, EffectSmokePot} {
			if pot := carried(g, func(it *Item) bool { return cloudPot(g, it) && it.Def.Effect == e }); pot != nil {
				return botAnswer{item: pot, command: commandThrow, target: target}, true
			}
		}
	}
	if g.IncenseTurns > 0 {
		return botAnswer{}, false
	}
	pot := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryPot && it.Def.Effect == EffectIncenseFog && g.identified[it.Def.ID] && !spoiled(it) &&
			!(it.Known && it.Charges <= len(it.Contents))
	})
	fuel, _ := b.cheapest(g, notPot)
	if pot == nil || fuel == nil {
		return botAnswer{}, false
	}
	return botAnswer{item: pot, command: commandPutIn, fuel: fuel}, true
}

// burnEcho burns 山彦 with a caster of magic awake in sight (Shougo
// 2026-12-17: the bots carried it, never burnt), the item worth least
// in it; not with another scent on.
func (b *Bot) burnEcho(g *Game) (string, []string) {
	if g.IncenseTurns > 0 || !slices.ContainsFunc(g.visibleEnemies(), func(m *Monster) bool {
		return !m.Dozing && !m.Sealed && m.Def.has(AbilityMagic)
	}) {
		return "", nil
	}
	pot := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryPot && it.Def.Effect == EffectIncenseEcho && g.identified[it.Def.ID] && !spoiled(it) &&
			!(it.Known && it.Charges <= len(it.Contents))
	})
	fuel, _ := b.cheapest(g, notPot)
	if pot == nil || fuel == nil {
		return "", nil
	}
	return b.putIn(pot, fuel)
}
