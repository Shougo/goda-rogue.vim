package rogue

import "slices"

// The escapes of the bracelets (Shougo 2026-12-13, group E and water):
// a bracelet of 転移 or 爆発 put on in a danger, and the water walked to
// where the enemies on land cannot follow.

// leapAnswers are the answers of putting on a known bracelet of 転移 or
// 爆発 in a danger: the bot fights on while it is worn, and every turn,
// by its strength, the player is sent away or the enemies around it are
// blown off (escapeDeath). Not with a slot short (a swap costs another
// turn), nor 爆発 next to a calm shopkeeper (an attack on it).
func (b *Bot) leapAnswers(g *Game, ms []*Monster, it *Item, def *ItemDef) []botAnswer {
	if it.Equipped || it.Cursed || len(g.bracelets()) >= maxBracelets || g.scented(EffectIncenseGravity) && def.Effect == EffectLeap {
		return nil
	}
	if def.Effect == EffectBlast && len(keeperZone(g)) > 0 && keeperZone(g)[g.Player] {
		return nil
	}
	return []botAnswer{{0, escapeDeath(g, ms, g.HP, float64(def.Strength)/100), it, commandEquip, nil, nil, false, ""}}
}

// escapeDeath is the chance that the player with hp dies fighting ms
// after a turn of putting a bracelet on, got away from them at each turn
// after by the chance p: the death of the fight by each turn
// (fightFoes cut there), counted while the player is still there.
func escapeDeath(g *Game, ms []*Monster, hp int, p float64) float64 {
	foes := fightFoes(g, ms, 1)
	if foes == nil {
		return 0
	}
	end := min(fightEnd(foes), riskTurns)
	death, before, stay := 0.0, 0.0, 1.0
	cut := make([]foe, len(foes))
	for t := 1; t <= end; t++ {
		for i, f := range foes {
			cut[i] = f
			if f.last > t {
				cut[i].last, cut[i].tail = t, 0
			} else if f.last == t {
				cut[i].tail = 0
			}
		}
		by := deathDP(g, hp, cut)
		death += stay * max(by-before, 0)
		before = by
		stay *= 1 - p
		if stay < 0.01 {
			break
		}
	}
	return death
}

// refugeFar is how far the bot walks over water to a refuge
// (refugeAnswer).
const refugeFar = 8

// refugeAnswer is the answer of walking on the water, with a bracelet of
// 水渡り or 浮遊 worn, to a tile of it with no floor next to it: the
// enemies that do not swim cannot come next to the player there (Shougo:
// the water is walked to lose the enemies). The walk is reckoned as to
// the stairs (fleeDeath); there, while hurt, the bot waits and heals.
// None when an enemy swims, jumps or strikes from afar: it follows or
// keeps hitting.
func (b *Bot) refugeAnswer(g *Game, ms []*Monster) (botAnswer, bool) {
	if !g.standsOn(TileWater, g.Player) || len(ms) == 0 {
		return botAnswer{}, false
	}
	for _, m := range ms {
		if m.swims() || farHits(g, m) != nil {
			return botAnswer{}, false
		}
		for _, a := range []AbilityName{AbilityKnight, AbilityWalls, AbilityPull} {
			if _, ok := m.ability(a); ok {
				return botAnswer{}, false
			}
		}
	}
	refuge := func(p Point) bool {
		if g.Level.At(p) != TileWater || g.MonsterAt(p) != nil {
			return false
		}
		return !slices.ContainsFunc(around, func(d Point) bool { return g.Level.At(p.Add(d)).Walkable() })
	}
	if refuge(g.Player) {
		if g.HP >= g.MaxHP {
			return botAnswer{}, false
		}
		return botAnswer{0, 0, nil, "wait", nil, nil, false, ""}, true
	}
	step, dist, ok := b.route(g, refuge)
	if !ok || dist > refugeFar || g.MonsterAt(step) != nil {
		return botAnswer{}, false
	}
	name := directionName(step.Sub(g.Player))
	if name == "" {
		return botAnswer{}, false
	}
	return botAnswer{0, fleeDeath(g, ms, g.HP, dist, step), nil, "move " + name, nil, nil, false, ""}, true
}
