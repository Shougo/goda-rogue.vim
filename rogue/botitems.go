package rogue

import "slices"

// What an item does to a fight, as the bots reckon: the chance that the
// player dies fighting the enemies ms after a turn spent on the item.

// meanOf returns the mean of f over the kinds an item may be, each by how
// often it comes on the floor (floorWeight; Shougo 2026-12-07: not all
// alike, a scroll of 全滅 as likely as one of あかり).
func meanOf(g *Game, kinds []*ItemDef, f func(*ItemDef) float64) float64 {
	t, all := 0.0, 0.0
	for _, def := range kinds {
		w := float64(floorWeight(g, def))
		t += w * f(def)
		all += w
	}
	if all == 0 {
		return 0
	}
	return t / all
}

// best returns the monster of ms with the least chance, and the chance
// (nil with none).
func (b *Bot) best(ms []*Monster, chance func(*Monster) float64) (*Monster, float64) {
	var pick *Monster
	least := 0.0
	for _, m := range ms {
		if c := chance(m); pick == nil || c < least {
			pick, least = m, c
		}
	}
	return pick, least
}

// affected returns the enemies ms with m as a bolt of e leaves it: out of
// the fight (warped, or drained to death), changed for the better
// (asleep, confused, slowed, sealed, a rank down, its HP cut), or for the
// worse (faster, enraged, a rank up: the bots waved unknown staffs as if
// such a staff did nothing). Another effect leaves them as they are.
func affected(g *Game, ms []*Monster, m *Monster, e MagicEffect) []*Monster {
	c := *m
	switch e {
	case MagicWarp:
		if g.scented(EffectIncenseGravity) {
			// (重力: no one warps.)
			return ms
		}
		return slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m })
	case MagicConfuse, MagicSleep, MagicSeal:
		c.States.take(e, false)
	case MagicSlow:
		if m.Slowed > 0 {
			// Slowed already: another wave does nothing more (the bots
			// waved at a slowed tree turn after turn).
			return ms
		}
		// Every other turn at most, while it lasts (foeAttacks).
		c.Slowed = slowTurns
	case MagicLevel1, MagicLevel3:
		for range levels(e) {
			if prev := g.Dungeon.prevRank(c.Def); prev != nil {
				// (Its HP in the same share of the max: Game.rankDown.)
				c.HP = max(c.HP*prev.HP/max(c.MaxHP, 1), 1)
				c.Def, c.MaxHP, c.Attack, c.Defense, c.Speed = prev, prev.HP, prev.Attack, prev.Defense, prev.Speed
				c.Over = 0
			}
		}
	case MagicHalf, MagicQuarter:
		c.HP = max(c.HP/fraction(e), 1)
	case MagicDrain:
		if c.HP <= drainHP {
			return slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m })
		}
		c.HP -= drainHP
	case MagicHaste:
		switch c.Speed {
		case SpeedSlow:
			c.Speed = SpeedNormal
		case SpeedNormal:
			c.Speed = SpeedDouble
		}
	case MagicRage:
		c.Attack = c.Attack * 3 / 2
	case MagicWhiff, MagicBind:
		// (Bound: until the player hits it, its turn to be killed:
		// fightDeath. Shougo 2026-12-07: the bots did not count the
		// staff of かなしばり.)
		c.States.take(e, false)
	case MagicBlind:
		// Blind, it wanders as one confused does, hitting what it meets.
		c.Confused = max(c.Confused, blindTurns)
	case MagicPoison:
		// Its attack halved, slowed (Game.magicAt).
		c.Attack = max(c.Attack/2, 1)
		if c.Speed == SpeedNormal {
			c.Speed = SpeedSlow
		}
	case MagicLevelUp:
		if next := g.Dungeon.nextRank(c.Def); next != nil {
			c.HP = max(c.HP*next.HP/max(c.MaxHP, 1), 1)
			c.Def, c.MaxHP, c.Attack, c.Defense, c.Speed = next, next.HP, next.Attack, next.Defense, next.Speed
		} else if c.Rank >= maxRank && !c.copies() {
			// Beyond its rank (Game.overRank).
			c.Over++
			c.Attack, c.Defense = g.overStats(&c)
		}
	default:
		return ms
	}
	if m.copies() && (c.Sealed || c.Def != m.Def) {
		// A double: weak when sealed, and as strong at every rank.
		c.Attack, c.Defense = m.Attack, m.Defense
		if c.Sealed {
			c.Attack, c.Defense = c.Def.Attack, c.Def.Defense
		}
	}
	out := slices.Clone(ms)
	out[slices.Index(out, m)] = &c
	return out
}

// drinkDeath is the chance after drinking a grass of the kind def:
// healed, the max HP raised, a level up (its HP), unhurt for a while,
// warped away (the enemies next to it attack once more), asleep (they
// attack all the while); another does nothing for the fight.
func drinkDeath(g *Game, ms []*Monster, def *ItemDef) float64 {
	switch def.Effect {
	case EffectHeal:
		return fightDeath(g, ms, min(g.HP+def.Strength, g.MaxHP), 1)
	case EffectMaxHP:
		return fightDeath(g, ms, g.HP+def.Strength, 1)
	}
	switch MagicEffect(def.Effect) {
	case MagicUnhurt:
		return asIf(&g.Unhurt, max(g.Unhurt, unhurtTurns), func() float64 { return fightDeath(g, ms, g.HP, 1) })
	case MagicLevelUp:
		if growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]; g.PlayerLevel-1 < len(growth) {
			return fightDeath(g, ms, g.HP+growth[g.PlayerLevel-1].HP, 1)
		}
	case MagicWarp:
		return warpDeath(g, ms)
	case MagicSleep:
		return fightDeath(g, ms, g.HP, 1+sleepTurns)
	case MagicHaste:
		// (Shougo 2026-12-07: the bots did not count 韋駄天草.)
		return asIf(&g.Hasted, max(g.Hasted, hasteTurns), func() float64 { return fightDeath(g, ms, g.HP, 1) })
	}
	return fightDeath(g, ms, g.HP, 1)
}

// warpDeath is the chance of dying of a warp away from ms: the turn of
// it, the hits of those next to the player only.
func warpDeath(g *Game, ms []*Monster) float64 {
	if g.scented(EffectIncenseGravity) {
		// (重力: no one warps.)
		return fightDeath(g, ms, g.HP, 1)
	}
	var foes []foe
	for _, m := range ms {
		if arrival(g, m) == 0 {
			foes = append(foes, foe{hitDamages(g, m), 1, 1, m, 0})
		}
	}
	return deathDP(g, g.HP, foes)
}

// throwDeath is the chance after throwing a grass of the kind def at m,
// next to the player: its effect on m if it hits (and it helps), else
// nothing.
func throwDeath(g *Game, ms []*Monster, m *Monster, def *ItemDef) float64 {
	miss := fightDeath(g, ms, g.HP, 1)
	if def.Effect == EffectFire && m.room() == 0 {
		// Burnt (fireDamage thrown: about half), whatever its defense.
		hit := throwHit(g)
		return hit*fightDeath(g, hurt(ms, m, (def.Strength+fireAround)/2), g.HP, 1) + (1-hit)*miss
	}
	if def.Effect == EffectAntidote && lowersMax(m) && m.room() == 0 {
		// It kills one of poison; the bots throw it at those that lower
		// the max strength only (lowersMax).
		hit := throwHit(g)
		without := fightDeath(g, slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m }), g.HP, 1)
		return hit*without + (1-hit)*miss
	}
	e := MagicEffect(def.Effect)
	if !castable(CategoryGrass, e) || m.room() > 0 {
		// (One of synthesis swallows it.)
		return miss
	}
	hit := throwHit(g)
	return hit*fightDeath(g, affected(g, ms, m, e), g.HP, 1) + (1-hit)*miss
}

// staffThrowDeath is the chance after throwing a staff of the kind def at
// m next to the player: if it hits, what its bolt does (waveDeath); a
// staff whose bolt does nothing to a monster only hurts it a little.
func staffThrowDeath(g *Game, ms []*Monster, m *Monster, def *ItemDef) float64 {
	miss := fightDeath(g, ms, g.HP, 1)
	e := def.Effect
	if magicProof(m) || m.room() > 0 || e != EffectSwap && e != EffectLeapTo && e != EffectRecruit && !castable(CategoryStaff, MagicEffect(e)) {
		return miss
	}
	hit := throwHit(g)
	return hit*waveDeath(g, ms, m, def) + (1-hit)*miss
}

// feedDeath is the chance after throwing food at m next to the player:
// a hungry ghost hit is gone (feed); another takes a blow of 1 or 2.
func feedDeath(g *Game, ms []*Monster, m *Monster) float64 {
	miss := fightDeath(g, ms, g.HP, 1)
	if _, ok := m.ability(AbilityHunger); !ok || m.room() > 0 {
		return miss
	}
	hit := throwHit(g)
	without := fightDeath(g, slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m }), g.HP, 1)
	return hit*without + (1-hit)*miss
}

// readDeath is the chance after reading a scroll of the kind def: its
// effect on the enemies of the room, if it has one of a bolt.
func readDeath(g *Game, ms []*Monster, def *ItemDef) float64 {
	if def.Effect == EffectUncurse {
		// The monsters that curse around are gone (exorcise).
		around := g.enemiesAround()
		return fightDeath(g, slices.DeleteFunc(slices.Clone(ms), func(m *Monster) bool {
			_, ok := m.ability(AbilityCurse)
			return ok && slices.Contains(around, m)
		}), g.HP, 1)
	}
	switch def.Effect {
	case EffectLost:
		// A warp anywhere on the floor (Shougo 2026-12-07: the bot,
		// sure to die, did not read it among the monsters of a
		// monster house).
		return warpDeath(g, ms)
	case EffectPowerUp:
		return asIf(&g.PowerUp, max(g.PowerUp, def.Strength), func() float64 { return fightDeath(g, ms, g.HP, 1) })
	case EffectBind:
		return fightDeath(g, held(ms, g.adjacentEnemies(), func(c *Monster) { c.Bound = boundTurns }), g.HP, 1)
	case EffectZowa:
		return fightDeath(g, held(ms, g.adjacentEnemies(), func(c *Monster) { c.Zowa = def.Strength }), g.HP, 1)
	case EffectTrouble:
		// Healed, and two or more next to it bound (trouble).
		if adjacent := g.adjacentEnemies(); len(adjacent) >= 2 {
			ms = held(ms, adjacent, func(c *Monster) { c.Bound = boundTurns })
		}
		return fightDeath(g, ms, g.MaxHP, 1)
	case EffectWipe, EffectSlash:
		// Those around die (not a shopkeeper), or lose its strength
		// in HP.
		around := g.enemiesAround()
		var out []*Monster
		for _, m := range ms {
			switch {
			case !slices.Contains(around, m):
				out = append(out, m)
			case def.Effect == EffectWipe && m.Keeper:
				out = append(out, m)
			case def.Effect == EffectSlash && m.HP > def.Strength:
				c := *m
				c.HP = m.HP - def.Strength
				out = append(out, &c)
			}
		}
		return fightDeath(g, out, g.HP, 1)
	}
	e := MagicEffect(def.Effect)
	if !castable(CategoryScroll, e) || e == MagicHaste {
		return fightDeath(g, ms, g.HP, 1)
	}
	around := g.enemiesAround()
	for _, m := range ms {
		if slices.Contains(around, m) {
			ms = affected(g, ms, m, e)
		}
	}
	return fightDeath(g, ms, g.HP, 1)
}

// waveDeath is the chance after waving a staff of the kind def at m,
// next to the player: blown away (if it flies far enough), an ally (if
// it can be one), or the effect of a bolt on it.
func waveDeath(g *Game, ms []*Monster, m *Monster, def *ItemDef) float64 {
	without := func() float64 {
		return fightDeath(g, slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m }), g.HP, 1)
	}
	switch def.Effect {
	case EffectBlowAway:
		// One that hits a wall or a monster at once stays next to
		// the player, or comes back at once: it only takes the bump.
		if blowAwayFlight(g, m) >= minFlight {
			return without()
		}
	case EffectRecruit:
		if !m.Keeper && m.Def.Kind == "" && len(g.allies()) < g.Dungeon.Rules.MaxAllies {
			return without()
		}
	default:
		if e := MagicEffect(def.Effect); castable(CategoryStaff, e) && e != MagicBlow {
			hp := g.HP
			if e == MagicDrain {
				// The player takes what it drains (Game.magicAt; Shougo
				// 2026-12-07: the bots died with the staff, the one most
				// held, as if it only hurt).
				hp = min(g.HP+min(drainHP, m.HP), g.MaxHP)
			}
			return fightDeath(g, affected(g, ms, m, e), hp, 1)
		}
	}
	return fightDeath(g, ms, g.HP, 1)
}

// asIf returns f with *v at n, as it was after.
func asIf(v *int, n int, f func() float64) float64 {
	was := *v
	*v = n
	defer func() { *v = was }()
	return f()
}

// held returns the enemies ms with copies of those of these changed by
// set (bound, fighting the others).
func held(ms, these []*Monster, set func(*Monster)) []*Monster {
	out := slices.Clone(ms)
	for i, m := range out {
		if slices.Contains(these, m) {
			c := *m
			set(&c)
			out[i] = &c
		}
	}
	return out
}

// hurt returns the enemies ms with m down by n HP (out of the fight at 0).
func hurt(ms []*Monster, m *Monster, n int) []*Monster {
	if m.HP <= n {
		return slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m })
	}
	c := *m
	c.HP = m.HP - n
	out := slices.Clone(ms)
	out[slices.Index(out, m)] = &c
	return out
}

// throwHit is the chance that what the player throws hits (a bracelet of
// 百発百中: always).
func throwHit(g *Game) float64 {
	if g.wears(EffectSureThrow) {
		return 1
	}
	return float64(g.Dungeon.Rules.PlayerThrowRate) / 100
}
