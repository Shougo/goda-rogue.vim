package rogue

import (
	"math"
	"slices"
)

// The worth of what a weapon or a shield does (its ability born with, its
// seals) is not fixed (Shougo 2026-12-22): it is worked out for the floors
// near, from the monsters of their tables and the player: how much less of
// its HP it loses to them, counted as the points of strength of the item
// that would spare it as much. A ward is worth nothing on floors with
// nothing to ward off, a seal of slaying nothing with none of its kind.
//
// The constants fit what the seals did in the game itself, one monster of
// the tables of far 50F at a time against the player (3000 fights a seal
// and a floor, 2026-12-22), in points of strength, on 20F and 48F: 反撃
// 30% 0.6 and 8.3, 見切り 15% 4.9 and 6.3, 会心 25% 4.6 and 7.2, 必中 5.5
// and 3.1, the wards of sleep, blindness, weakness and curses 0 to 0.5.
// They were 3, 3, 3.1, 4 and 2 on every floor before.
// Careful, with foodNeed: 1734 of 2800 runs cleared, 1699 before (far 50F
// 425 and 405 of 800, gogofar 430 and 423 of 800, cave 355 and 357, gogo
// 304 and 300, forget 220 and 214 of 400): no worse, maybe a little
// better. Grasses, scrolls and staffs weighed so too (fire by the HP of
// the monsters near, 解毒 by those of poison...) did worse: far 50F 213 ->
// 200, gogofar with no gear given 197 -> 187 of 400.

// traitStep is the strength added to a weapon or a shield to see what a
// point of it is worth (traitWorth), and traitTop the most a trait is.
const (
	traitStep = 4
	traitTop  = 8.0
	// gearFloors is how many floors ahead gear is weighed for: it is kept
	// longer than a bracelet.
	gearFloors = 6
)

// What the player loses by what the monsters do besides their blows, as
// shares of its max HP, roughly: an item stolen, one ruined, its money,
// a curse, a tenth of its fullness, a point of strength.
const (
	stolenLoss   = 0.15
	ruinedLoss   = 0.1
	moneyLoss    = 0.03
	curseLoss    = 0.05
	hungerLoss   = 0.05
	strengthLoss = 0.05
)

const (
	// approachTurns is for how many turns a monster that shoots or
	// breathes from afar does so before the player is next to it.
	approachTurns = 4
	// critDone is the share of the damage of a blow added (会心, 連撃)
	// that is not over what the monster had left.
	critDone = 0.6
	// crowdShare is the share of the fights with another enemy beside.
	crowdShare = 0.15
	// floorFights are the monsters the player fights on a floor.
	floorFights = 5
	// growFloors is for how many floors ahead what grows is counted.
	growFloors = 20
	// floorTraps are the traps stepped on on a floor not found, and
	// trapLoss what one costs.
	floorTraps = 0.3
	trapLoss   = 0.15
)

// traitKey is what the worth of a trait depends on, on a floor
// (floorTables.traits).
type traitKey struct {
	effect                 SealEffect
	target                 string
	n                      int
	c                      Category
	level, strength        int
	weapon, shield, health int
}

// traitWorth is how much strength of an item of the category c the
// ability s, n strong, is worth to the player now.
func traitWorth(g *Game, s *SealDef, n int, c Category) float64 {
	switch s.Effect {
	case SealAttack, SealDefense:
		return float64(n)
	case SealNoHunger:
		// (Of a shield, shieldHunger says.)
		return float64(n) / 50
	case SealHeavy, SealArmor, SealDig:
		return 0
	}
	k := traitKey{s.Effect, s.Target, n, c, g.PlayerLevel, g.Strength,
		plainBest(g, CategoryWeapon, c), plainBest(g, CategoryShield, c), g.MaxHP}
	t := g.floorTables()
	if w, ok := t.traits[k]; ok {
		return w
	}
	w := workOutTrait(g, k)
	t.traits[k] = w
	return w
}

// plainBest is the strength, seals aside, of the item of the category c
// the player fights with: of the one weighed (of), the strongest carried,
// so that putting one on or taking it off does not change what the
// others are worth.
func plainBest(g *Game, c, of Category) int {
	best := 0
	for _, it := range g.Inventory {
		if it.Def.Category == c && !it.ForSale && (it.Equipped || c == of) {
			best = max(best, strength(it))
		}
	}
	return best
}

// workOutTrait is traitWorth, worked out.
func workOutTrait(g *Game, k traitKey) float64 {
	left := g.Dungeon.Floors - g.Depth
	share := float64(min(k.n, 100)) / 100
	switch k.effect {
	case SealGrow:
		return share * float64(min(left, growFloors)) / 2
	case SealNoRust:
		// A point lost stays lost: half of those to come, in the mean.
		return min(share*rusts(g, growFloors)/2, traitTop)
	}
	near := nearMonsters(g, gearFloors)
	base, more, with := 0.0, 0.0, 0.0
	stronger := traitKey{c: k.c, level: k.level, strength: k.strength, weapon: k.weapon, shield: k.shield, health: k.health}
	plain := stronger
	if k.c == CategoryWeapon {
		stronger.weapon += traitStep
	} else {
		stronger.shield += traitStep
	}
	for _, m := range near {
		w := float64(m.weight)
		base += w * traitLoss(g, m.Monster, plain, left)
		more += w * traitLoss(g, m.Monster, stronger, left)
		with += w * traitLoss(g, m.Monster, k, left)
	}
	if k.effect == SealNoTrap {
		total := 0
		for _, m := range near {
			total += m.weight
		}
		with -= share * floorTraps * trapLoss / floorFights * float64(total)
	}
	if base-more <= 0 {
		return 0
	}
	return min(max(traitStep*(base-with)/(base-more), 0), traitTop)
}

// nearMonsters are the monsters of the tables of this floor and of the n
// next ones, as they come there.
func nearMonsters(g *Game, n int) []tableMonster {
	t := g.floorTables()
	if ms, ok := t.near[n]; ok {
		return ms
	}
	ms := slices.Clone(t.monsters)
	for d := g.Depth + 1; d <= min(g.Depth+n, g.Dungeon.Floors); d++ {
		ms = append(ms, tableMonsters(&Game{Dungeon: g.Dungeon, Depth: d})...)
	}
	t.near[n] = slices.DeleteFunc(ms, func(m tableMonster) bool { return m.weight <= 0 })
	return t.near[n]
}

// rusts is how many points of upgrade the monsters of rust of the n next
// floors take, about.
func rusts(g *Game, n int) float64 {
	sum := 0.0
	for d := g.Depth; d <= min(g.Depth+n, g.Dungeon.Floors); d++ {
		rust, total := 0.0, 0.0
		for _, m := range tableMonsters(&Game{Dungeon: g.Dungeon, Depth: d}) {
			total += float64(m.weight)
			if a, ok := m.ability(AbilityRust); ok {
				rust += float64(m.weight) * float64(a.Values[0]*a.Values[1]) / 100
			}
		}
		if total > 0 {
			sum += floorFights * rust / total
		}
	}
	return sum
}

// traitLoss is the share of the max HP the player of k loses to m one on
// one, with the trait of k ("" for none): by the blows till it falls,
// and by what else it does.
func traitLoss(g *Game, m *Monster, k traitKey, left int) float64 {
	r := g.Dungeon.Rules
	dk := float64(r.DefenseK)
	share := float64(min(k.n, 100)) / 100
	has := func(e SealEffect) float64 {
		if k.effect == e {
			return share
		}
		return 0
	}
	health := float64(max(k.health, 1))
	level := k.level
	if s := has(SealHappy); s > 0 {
		// A quarter more EXP is about a level more by the end.
		up := 2 * s * float64(left) / float64(max(g.Dungeon.Floors, 1))
		a := float64(playerAttack(level+1, 0) - playerAttack(level, 0))
		return traitLoss(g, m, traitKey{level: level, strength: k.strength, weapon: k.weapon, shield: k.shield, health: k.health}, left) *
			(1 - up*0.04) * (1 - up*a/float64(playerAttack(level, k.strength)+k.weapon))
	}
	attack := float64(playerAttack(level, k.strength)) + float64(k.weapon)*(0.75+float64(k.strength)/32)
	hit := float64(max(evaded(r.PlayerHitRate, m, false), 1)) / 100
	hit += (1 - hit) * has(SealSure)
	blow := max(attack*dk/(dk+float64(m.Defense)), 1)
	blow *= (1 + critDone*has(SealCrit)) * (1 + critDone*has(SealDouble)) * (1 + has(SealThree)*crowdShare) * (1 + has(SealDesperate)/4)
	if k.effect == SealSlay && slices.Contains(m.Def.Attrs, k.target) {
		blow *= 1 + share
	}
	taken := 0.0
	if _, rust := m.ability(AbilityRust); !rust {
		taken = float64(m.Attack) * dk / (dk + float64(k.shield)) * float64(r.monsterHitRate(m)) / 100
		if m.Speed == SpeedDouble {
			taken *= 2
		}
	}
	blowTaken := taken
	if a, ok := m.ability(AbilityCritical); ok {
		more := float64(a.Values[0]) / 100 * (float64(a.Values[1])/100*(1-has(SealCritGuard)) - 1)
		taken *= max(1+more, 0)
	}
	taken *= 1 - has(SealDodge)
	turns := float64(m.MaxHP) / (blow + 1.5*has(SealCounter)*taken/hit) / hit
	turns = max(turns, 1/hit)
	// The turns a state on it takes from it.
	held := 0.0
	for _, s := range []struct {
		e     SealEffect
		turns float64
	}{{SealSleepBlow, sleepTurns}, {SealConfuseBlow, 0.75 * confuseTurns}, {SealSlowBlow, 0.3 * slowTurns},
		{SealBindBlow, 1.5}, {SealBlowAway, 1}, {SealPoisonBlow, 0.7 * turns}} {
		held += has(s.e) * hit * min(s.turns, max(turns-1, 0)/2)
	}
	beaten := taken * turns / (1 + held)
	// (Its HP full, the first blow of a fight, about one in four.)
	beaten -= has(SealFine) / 4 * min(taken, beaten)
	beaten -= has(SealReach) / 8 * min(taken, beaten)
	loss := beaten / health
	// (Sealed, it does no more of these.)
	loss += besides(g, m, has, turns, blowTaken/health) * (1 - min(has(SealSealBlow)*hit*turns/4, 1))
	return min(loss, 3)
}

// besides is what m does to the player besides its blows over a fight of
// turns turns, as a share of the max HP: blow is that of a turn of its
// blows. has gives the wards of the player.
func besides(g *Game, m *Monster, has func(SealEffect) float64, turns, blow float64) float64 {
	loss := 0.0
	once := func(pct int, n float64) float64 { return 1 - math.Pow(1-float64(min(pct, 100))/100, n) }
	state := func(e MagicEffect, turns float64) (float64, SealEffect) {
		switch e {
		case MagicSleep:
			return turns, SealNoSleep
		case MagicConfuse:
			return 0.75 * turns, SealNoConfuse
		case MagicBlind:
			return 0.25 * turns, SealNoBlind
		case MagicSeal:
			return 2, SealNoSealing
		}
		return 0, ""
	}
	for _, a := range m.Def.Abilities {
		switch a.Name {
		case AbilitySteal:
			what := stolenLoss
			if a.Values[1] == 0 {
				what = moneyLoss
			}
			loss += once(a.Values[0], turns) * what * (1 - has(SealNoTheft))
		case AbilityRuin:
			loss += once(a.Values[0], turns) * ruinedLoss * (1 - has(SealNoTheft))
		case AbilityCurse:
			loss += once(a.Values[0], turns) * curseLoss * (1 - has(SealNoCurse))
		case AbilityHunger:
			loss += once(a.Values[0], turns) * hungerLoss * (1 - has(SealNoStarve))
		case AbilityPoison:
			loss += min(float64(a.Values[0])/100*turns, 3) * float64(a.Values[1]) * strengthLoss * (1 - has(SealNoPoison))
		case AbilityVenom:
			loss += float64(a.Values[1]) / 100 * approachTurns * (float64(a.Values[2])/float64(max(g.MaxHP, 1)) + float64(a.Values[3])*strengthLoss*(1-has(SealNoPoison)))
		case AbilityBreath:
			loss += float64(a.Values[1]) / 100 * approachTurns * float64(a.Values[2]) / float64(max(g.MaxHP, 1)) * (1 - has(SealFireGuard)/2)
		case AbilityExplode:
			loss += float64(a.Values[1]) / 100 / 4 * (1 - has(SealBlastGuard))
		case AbilityShoot, AbilityThrow:
			loss += float64(a.Values[1]) / 100 * approachTurns * 2 * blow * (1 - has(SealDodgeThrown))
		case AbilityMagic:
			per := float64(a.Values[1]) / 100 / float64(max(len(a.Effects), 1)) * approachTurns
			// (Sent back, the bolt works on m.)
			back := 1 - 4*has(SealReflect)
			for _, e := range a.Effects {
				if n, ward := state(e, map[MagicEffect]float64{MagicSleep: sleepTurns, MagicConfuse: confuseTurns, MagicBlind: confuseTurns}[e]); ward != "" {
					loss += per * n * blow * back * (1 - has(ward))
				} else {
					loss += per * blow * back
				}
			}
		case AbilityAfflict:
			n := min(float64(a.Values[0])/100*turns, 2)
			if a.Values[2] == afflictWeaken {
				loss += n * 2 * blow * (1 - has(SealNoWeak))
			} else if t, ward := state(afflictEffects[a.Values[2]], float64(a.Values[3])); ward != "" {
				loss += n * t * blow * (1 - has(ward))
			}
		}
	}
	return loss
}
