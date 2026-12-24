package rogue

import (
	"math"
	"slices"
)

// The reckoning of the bots, for what does not come as a blow next to the
// player (Shougo 2026-11-29): the attacks from afar (a breath, a shot, an
// item thrown, a long reach), the states that keep the player from acting
// (asleep, confused, blind, slow), and the HP a drainer takes back. Half
// of the deaths of the bots on 10-30F of 奈落 and 果て were by those:
// with no enemy next (a quarter), or in a fight reckoned safe (above a
// quarter).

// farHits returns the chances of the damage one action of m does to the
// player from where m is, not next to it (a breath, a shot, an item
// thrown, a long reach, a swoop) (index 0 none: it does something
// else, or misses), or nil if it cannot hurt the player from there.
func farHits(g *Game, m *Monster) []float64 {
	dist := chebyshev(m.Pos, g.Player)
	if dist < 2 || m.Dozing || m.Asleep > 0 || m.Ally {
		return nil
	}
	for _, kind := range []AbilityName{AbilityFrost, AbilityVenom, AbilityBreath} {
		if kind == AbilityBreath && g.scented(EffectIncenseFire) {
			// (耐炎耐爆: the fire does nothing.)
			continue
		}
		if a, ok := m.ability(kind); ok && breathReaches(g, m, a) {
			hits := make([]float64, max(a.Values[2], 1)+1)
			hits[len(hits)-1] = 1
			return chanceOf(float64(a.Values[1])/100, hits)
		}
	}
	if a, ok := m.ability(AbilityMagic); ok && magicReaches(g, m, a) {
		// The bolts that take HP away (HP1/2, HP1/4), each by its
		// share of the chance; the states they bring: heldShare.
		hits := []float64{1}
		per := float64(a.Values[1]) / 100 / float64(len(a.Effects))
		for _, e := range a.Effects {
			if e != MagicHalf && e != MagicQuarter {
				continue
			}
			if lost := g.HP - max(g.HP/fraction(e), 1); lost > 0 {
				for len(hits) <= lost {
					hits = append(hits, 0)
				}
				hits[lost] += per
				hits[0] -= per
			}
		}
		if len(hits) > 1 {
			return hits
		}
	}
	r := g.Dungeon.Rules
	throwRate := float64(r.MonsterThrowRate) / 100
	if g.scented(EffectIncenseDodge) {
		// (身かわし: nothing thrown or shot hits.)
		throwRate = 0
	}
	if a, ok := m.ability(AbilityShoot); ok {
		if _, _, line := g.lineTo(m.Pos, g.Player, a.Values[0]); line && g.sees(m.Pos, g.Player) {
			if def := g.Dungeon.Item(a.Item); def != nil {
				return chanceOf(float64(a.Values[1])/100, damageChances(g, m.Attack/2+def.Strength, throwRate))
			}
		}
	}
	if a, ok := m.ability(AbilityThrow); ok && g.sees(m.Pos, g.Player) {
		if it, on := g.ItemAt(m.Pos); on && !it.ForSale {
			_, _, line := g.lineTo(m.Pos, g.Player, a.Values[0])
			if line || a.Values[2] == 1 && dist <= a.Values[0] {
				hits := []float64{1 - throwRate, 0, throwRate / 2, throwRate / 2}
				if it.Def.Category == CategoryArrow {
					hits = damageChances(g, m.Attack/2+it.Def.Strength, throwRate)
				}
				return chanceOf(float64(a.Values[1])/100, hits)
			}
		}
	}
	if a, ok := m.ability(AbilityCharge); ok && chargeReaches(g, m, a) {
		// It rushes up for so much, never missing (charge; Shougo
		// 2026-12-13: the bot fled on a boar's line, reckoned safe,
		// and was charged to death holding a 無敵草).
		// Blown away against a wall or a creature, the player takes
		// blowAwayDamage more (flingPlayer): a 大猪 does 15, not 10.
		n := g.weakened(a.Values[1])
		if d, _, _ := g.lineTo(m.Pos, g.Player, a.Values[0]); playerFlight(g, d) < blowAwayTiles {
			n += g.weakened(blowAwayDamage)
		}
		hits := make([]float64, max(n, 1)+1)
		hits[len(hits)-1] = 1
		return hits
	}
	if a, ok := m.ability(AbilityKnight); ok && slices.Contains(knightMoves, g.Player.Sub(m.Pos)) {
		// It swoops for so much, never missing (swoop).
		hits := make([]float64, max(a.Values[0], 1)+1)
		hits[len(hits)-1] = 1
		return hits
	}
	if _, ok := m.ability(AbilityLong); ok {
		if d, n, line := g.lineTo(m.Pos, g.Player, 2); line && n == 2 && g.MonsterAt(m.Pos.Add(d)) == nil {
			return hitDamages(g, m)
		}
	}
	return nil
}

// chargeReaches says whether m would charge the player with its charge a
// from where it is (charge, but the rush): on one of its lines within its
// reach, nothing in the way.
func chargeReaches(g *Game, m *Monster, a Ability) bool {
	d, _, ok := g.lineTo(m.Pos, g.Player, a.Values[0])
	if !ok || g.fogged() {
		return false
	}
	for p := m.Pos.Add(d); p != g.Player; p = p.Add(d) {
		if g.MonsterAt(p) != nil || !g.passable(m, p) {
			return false
		}
	}
	return true
}

// playerFlight is how many tiles the player blown away by d flies before
// it hits a wall or a creature (flingPlayer), blowAwayTiles at most.
func playerFlight(g *Game, d Point) int {
	p := g.Player
	for n := range blowAwayTiles {
		next := p.Add(d)
		if !g.clearFrom(p, d) || !g.Level.At(next).Open() || g.occupied(next) {
			return n
		}
		p = next
	}
	return blowAwayTiles
}

// breathReaches says whether the breath a of m reaches the player from
// where it is (breatheAt, but its wait and its chance).
func breathReaches(g *Game, m *Monster, a Ability) bool {
	room := g.Level.RoomAt(m.Pos)
	switch reach := a.Values[0]; {
	case reach == 0:
		// (One in its way takes it.)
		_, line := g.clearLine(m.Pos, g.Player, maxReach)
		return line && g.sees(m.Pos, g.Player)
	case reach == 1:
		return room >= 0 && room == g.Level.RoomAt(g.Player)
	case reach < breathFloor:
		return chebyshev(m.Pos, g.Player) <= reach
	}
	return true
}

// magicReaches says whether the bolts of m (AbilityMagic a) reach the
// player from where it is: not next to it, on one of its lines within
// its reach, in sight (castAt), and not sent back by 山彦. (The bolts
// were not reckoned: a 大魔導 halved the HP of the bot shooting arrows
// at it, put it to sleep and killed it, 195 HP to 0 in two of its
// actions; gogofar 16F, 2026-12-20.)
func magicReaches(g *Game, m *Monster, a Ability) bool {
	if chebyshev(m.Pos, g.Player) < 2 || g.scented(EffectIncenseEcho) {
		return false
	}
	_, _, line := g.lineTo(m.Pos, g.Player, a.Values[0])
	return line && g.sees(m.Pos, g.Player)
}

// farOnLine says whether what m does from afar needs the player on one of
// its lines: a step aside takes the player out of it (fleeDeath).
func farOnLine(m *Monster) bool {
	if _, ok := m.ability(AbilityCharge); ok {
		// A charger follows and gets on a line again: blown away, the
		// player is in its reach again (Shougo 2026-12-13: a bot walked
		// to the stairs reckoning one charge, and took four).
		return false
	}
	for _, kind := range []AbilityName{AbilityFrost, AbilityVenom, AbilityBreath} {
		if a, ok := m.ability(kind); ok {
			return a.Values[0] == 0
		}
	}
	return true
}

// chanceOf returns hits happening by the chance c (else nothing).
func chanceOf(c float64, hits []float64) []float64 {
	p := make([]float64, len(hits))
	for d, q := range hits {
		p[d] = c * q
	}
	p[0] += 1 - c
	return p
}

// farFoe returns m as a foe attacking from afar on the turns before it
// comes next to the player (arrival), if it can from where it is; for a
// fleeing player, for turns at most (one if a step aside takes it out of
// reach).
func farFoe(g *Game, m *Monster, turns int) (foe, bool) {
	hits := farHits(g, m)
	if hits == nil {
		return foe{}, false
	}
	last := arrival(g, m)
	if m.still() {
		// It never comes: until the player has walked to it.
		last = chebyshev(m.Pos, g.Player) - 1
	}
	if last <= 0 && turns == 0 {
		// It counts as next to the player already (reachesNow).
		return foe{}, false
	}
	if turns > 0 {
		last = turns
		if farOnLine(m) {
			last = 1
		}
	}
	return foe{hits, 1, min(max(last, 1), riskTurns), m, 0}, true
}

// heldShare returns how much longer the fight with ms takes for the turns
// the player loses (a factor of 1 or more): to the states some of them
// bring (状態: asleep, confused, blind, weak; 冷気: slow), each by its
// chance a turn, for its turns, of which a share is lost. A state of
// rate R a turn (chance x lost turns) leaves the player 1 / (1 + R) of
// its turns.
func heldShare(g *Game, ms []*Monster) float64 {
	rate := 0.0
	for _, m := range ms {
		if m.Dozing || m.Asleep > 0 || m.Ally {
			continue
		}
		near := chebyshev(m.Pos, g.Player) <= 1
		if a, ok := m.ability(AbilityAfflict); ok && g.afflictReaches(m, a) {
			lost := 0.0
			switch a.Values[2] {
			case afflictSleep:
				lost = 1
			case afflictConfuse:
				lost = 0.75
			case afflictBlind:
				lost = 0.5
			case afflictWeaken:
				lost = 0.25
			}
			if ward, ok := afflictWards[a.Values[2]]; g.Prevent || ok && g.wears(ward) {
				lost = 0
			}
			rate += float64(a.Values[0]) / 100 * float64(a.Values[3]) * lost * float64(m.Speed.attacks(g.Turn))
		}
		if a, ok := m.ability(AbilityMagic); ok && magicReaches(g, m, a) {
			// Its bolts of sleep and confusion, each by its share of
			// the chance.
			per := float64(a.Values[1]) / 100 / float64(len(a.Effects)) * float64(m.Speed.attacks(g.Turn))
			for _, e := range a.Effects {
				switch {
				case e == MagicSleep && !g.wears(EffectNoSleep):
					rate += per * sleepTurns
				case e == MagicConfuse && !g.wears(EffectNoConfuse):
					rate += per * confuseTurns * 0.75
				}
			}
		}
		if a, ok := m.ability(AbilityFrost); ok && !near && breathReaches(g, m, a) {
			// Slow, the player acts every other turn for slowTurns of
			// its actions: slowTurns turns lost.
			rate += float64(a.Values[1]) / 100 * slowTurns
		}
	}
	return 1 + rate
}

// drainTurns returns the turns to kill m, a drainer, kill turns by its HP
// alone: with what it takes back meanwhile (its chance of a hit that
// drains, as much as it drains).
func drainTurns(g *Game, m *Monster, kill float64) float64 {
	a, ok := m.ability(AbilityDrain)
	if !ok {
		return kill
	}
	r := g.Dungeon.Rules
	heal := float64(r.monsterHitRate(m)) / 100 * float64(a.Values[0]) / 100 * float64(min(a.Values[1], max(g.HP, 0)))
	heal *= float64(m.Speed.attacks(g.Turn))
	k := float64(r.DefenseK)
	blow := max(float64(g.Attack())*k/(k+float64(m.Defense)), 1)
	extra := min(heal*kill, 2*float64(m.MaxHP))
	return kill + extra/blow*100/float64(max(evaded(r.PlayerHitRate, m, false), 1))
}

// attackers are the enemies that can attack the player on their next
// actions: those next to it, and those that can from afar.
func (b *Bot) attackers(g *Game) []*Monster {
	ms := b.adjacent(g)
	for _, m := range g.visibleEnemies() {
		if chebyshev(m.Pos, g.Player) > 1 && farHits(g, m) != nil {
			ms = append(ms, m)
		}
	}
	return ms
}

// scentShare is the share of the damage the incense of the floor leaves:
// half with 守り, twice with 攻め (a reckoning: the rounding aside).
func scentShare(g *Game) float64 {
	switch {
	case g.scented(EffectIncenseGuard):
		return 0.5
	case g.scented(EffectIncenseAttack):
		return 2
	}
	return 1
}

// incenseAnswers are the answers of burning a pot of incense the bot
// knows, with the item it holds cheapest, at the enemies ms: the chance
// of dying with the incense on the floor, the turn of burning taken.
// 視界不良 too (Shougo 2026-12-17: an answer to a monster house, as a
// scroll; the bot never burnt it), reckoned with the enemies next to the
// player only: no one sees farther, so the others lose it. (Not 目配り,
// which changes nothing of a fight it reckons; a warp is no answer of
// its, so not 重力 either.)
func (b *Bot) incenseAnswers(g *Game, ms []*Monster) []botAnswer {
	var fuel *Item
	low := math.Inf(1)
	for _, it := range g.Inventory {
		if it.ForSale || it.Equipped || it.Def.Category == CategoryPot {
			continue
		}
		if w := b.worth(g, it, false); w < low {
			fuel, low = it, w
		}
	}
	if fuel == nil {
		return nil
	}
	var answers []botAnswer
	seen := map[Effect]bool{}
	for _, pot := range g.Inventory {
		e := pot.Def.Effect
		if pot.Def.Category != CategoryPot || !isIncense(e) || seen[e] || !g.identified[pot.Def.ID] || spoiled(pot) ||
			pot.Known && pot.Charges <= 0 || g.scented(e) {
			continue
		}
		switch e {
		case EffectIncenseGuard, EffectIncenseAttack, EffectIncenseFire, EffectIncenseDodge, EffectIncenseFog:
		default:
			continue
		}
		seen[e] = true
		was, turns := g.Incense, g.IncenseTurns
		g.Incense, g.IncenseTurns = e, incenseTurns
		fight := ms
		if e == EffectIncenseFog {
			fight = nil
			for _, m := range ms {
				if chebyshev(m.Pos, g.Player) <= 1 {
					fight = append(fight, m)
				}
			}
		}
		chance := fightDeath(g, fight, g.HP, 1)
		g.Incense, g.IncenseTurns = was, turns
		// (The room left as the player knows it.)
		charges := unknownCharges
		if pot.Known {
			charges = pot.Charges
		}
		cost := float64(pot.Def.Price)/float64(max(charges, 1)) + low
		answers = append(answers, botAnswer{cost, chance, pot, commandPutIn, nil, fuel, false, ""})
	}
	return answers
}
