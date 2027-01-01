package rogue

// The bot answering danger (the rule 危険に答える): how likely it is to
// fall, by fighting, fleeing or waiting, and what it uses then.

import (
	"encoding/binary"
	"iter"
	"maps"
	"math"
	"slices"
	"strings"
)

// heal heals when no enemy is next to the player (danger answers those)
// and its HP is below what the monsters of the floor could take in a few
// turns at worst (healTurns: fewer the stronger the player is on the
// floor), unless the careful bot can rest instead: with the healing that
// fits what is missing best (bestHeal). Not at full HP: the bots drank
// their healing grasses for the max HP when that was below the mark,
// hungry (no rest), 63 of 592 heals in 200 runs of gogo 10F; a player
// drinks one so only when it would leave it for want of room (trade;
// Shougo 2026-12-14).
func (b *Bot) heal(g *Game) (string, []string) {
	// (Above the most healTurns says first: healTurns takes the longest.)
	worst := float64(b.worstTurn(g))
	if g.HP >= g.MaxHP || float64(g.HP) > maxHealTurns*worst || len(b.adjacent(g)) > 0 || float64(g.HP) > b.healTurns(g)*worst {
		return "", nil
	}
	if b.Style != BotReckless && b.canRest(g) {
		return "", nil
	}
	h, ok := b.bestHeal(g)
	if !ok {
		// None known: an unknown grass may be one (healUnknown).
		if it := b.unknownHeal(g); it != nil {
			return b.use(it, commandDrink)
		}
		return "", nil
	}
	return b.useHeal(h)
}

// worstTurn returns the most damage a monster of the floor (by the table)
// can do to the player in a turn, its speed counted: what a player who
// knows the table fears.
func (b *Bot) worstTurn(g *Game) int {
	key := worstKey{g.Depth, g.Defense(), g.armored(), scentShare(g)}
	if w, ok := b.worst[key]; ok {
		return w
	}
	w := 0
	for _, m := range g.floorTables().monsters {
		n := len(hitDamages(g, m.Monster)) - 1
		if m.Speed == SpeedDouble {
			n *= 2
		}
		w = max(w, n)
	}
	b.worst[key] = w
	return w
}

// worstKey is what worstTurn depends on.
type worstKey struct {
	depth, defense int
	armored, scent float64
}

// Death chances. A bot judges a fight as the article "シレン5で上達する
// ための思考法" (platinasun) says: by the chance of dying, not by the
// expected damage. A careful bot answers a fight it would lose at
// carefulRisk or more, a reckless one at recklessRisk.
const (
	carefulRisk  = 0.05
	recklessRisk = 0.20
	// riskTurns caps the turns of a fight reckoned.
	riskTurns = 50
)

// risk returns the chance of dying the bot accepts.
func (b *Bot) risk() float64 {
	if b.Style == BotReckless {
		return recklessRisk
	}
	return carefulRisk
}

// killTurns returns the turns the player expects to take to kill m, as a
// player who knows the kinds of monsters would reckon, by the HP m has
// left: the player sees it (調べる, since 2026-12-07). By its max HP, the
// bots feared a wounded enemy as a fresh one and fled it: a 鬼 at 9 of 25
// HP reckoned a death at 44%, 9% fighting it out over 1000 tries
// (Shougo 2026-12-14, from a run of Claude; careful 400 runs: far 50F
// 86 -> 108 cleared, cave 327 -> 331).
func killTurns(g *Game, m *Monster) float64 {
	if outOfReach(g, m) {
		return riskTurns
	}
	r := g.Dungeon.Rules
	// The blows it takes, each hitting by the hit rate.
	blows := blowsToKill(meanBlow(g, m), m.HP, r.Fixed)
	// (Whiffing, the blows miss for its turns first.)
	return float64(g.Whiff) + drainTurns(g, m, blows*100/float64(max(evaded(r.PlayerHitRate, m, false), 1)))
}

// blowsToKill is the mean number of blows of the mean damage mean that
// take hp away: by the spread of the damage (damage: +-1/8, rounded), not
// the mean alone (fixed: no spread). A bot reckoned a 鉄鎧 of HP 18 dead
// at its next blow of 18.75 (1 blow, dying 8%), struck 17 and was killed
// (a blow of 18 or more is 3 in 4).
func blowsToKill(mean float64, hp int, fixed bool) float64 {
	if fixed {
		return math.Ceil(float64(hp)/mean - 1e-9)
	}
	// The sum of n blows, below hp, by n: exact for one (uniform),
	// near normal for more.
	const spread = 0.25
	h := float64(hp) - 0.5
	blows := 1.0
	for n := 1; ; n++ {
		var below float64
		if n == 1 {
			below = min(max((h/mean-(1-spread/2))/spread, 0), 1)
		} else {
			nf := float64(n)
			sd := math.Sqrt(nf * (mean*mean*spread*spread + 1) / 12)
			below = 0.5 * math.Erfc((nf*mean-h)/(sd*math.Sqrt2))
		}
		if below < 1e-4 {
			return blows
		}
		blows += below
	}
}

// meanBlow is the mean damage of a blow of the player on m (at least 1).
func meanBlow(g *Game, m *Monster) float64 {
	k := float64(g.Dungeon.Rules.DefenseK)
	return max(float64(g.Attack())*k/(k+float64(m.Defense))*scentShare(g)*boostShare(g), 1)
}

// unreached returns the enemies in sight next to the player that strike
// it from where its blows do not reach them (outOfReach): not ones to
// attack (adjacent), but in the fight.
func unreached(g *Game) []*Monster {
	var ms []*Monster
	for _, m := range g.visibleEnemies() {
		if chebyshev(m.Pos, g.Player) == 1 && outOfReach(g, m) && m.strikes(g, g.Player.Sub(m.Pos)) {
			ms = append(ms, m)
		}
	}
	return ms
}

// outOfReach says whether m, one of 壁抜け on the floor, is where the blows
// of the player do not reach it: in the rock (reachesRock), or next to it
// around a corner of rock, with no free tile of the floor next to both to
// step out to. It strikes from there, and stays there: it is not killed in
// the fight reckoned. The bots fought the others next to them in the doorway
// of a monster house, a 冥使 striking on round the corner, at a chance of
// dying reckoned 0 (158 of the 1556 deaths in deep and far, 2400 runs,
// 2026-12-05).
func outOfReach(g *Game, m *Monster) bool {
	if _, ok := m.ability(AbilityWalls); !ok || g.MonsterAt(m.Pos) != m {
		return false
	}
	if g.reachesRock(m.Pos) && (chebyshev(m.Pos, g.Player) > 1 || g.clearFrom(g.Player, m.Pos.Sub(g.Player)) || g.wears(EffectWalls)) {
		return false
	}
	// It steps out to a free tile of the floor next to both (throughWalls).
	for _, d := range around {
		p := g.Player.Add(d)
		if chebyshev(p, m.Pos) == 1 && g.Level.At(p).Walkable() && !g.occupied(p) {
			return false
		}
	}
	return true
}

// boostShare is how much more the blows of the player do, powered up
// (パワーアップ) or enraged (怒り), for the fight (about: its turns may
// run out before).
func boostShare(g *Game) float64 {
	s := 1.0
	if g.PowerUp > 0 {
		s = s * powerUpRate / 100
	}
	if g.Rage > 0 {
		s = s * rageRate / 100
	}
	return s
}

// killedFoe returns m as a foe attacking from the turn first until the
// player, acting first on each turn, kills it in t turns from the start:
// on every turn before, and on the turn t falls in by its fraction (the
// bots reckoned two rats a death at 12 HP, attacking on the turn they die
// too, and gambled on an unknown staff).
func killedFoe(g *Game, m *Monster, first int, t float64) foe {
	n := max(t-1, 0)
	last := int(math.Floor(n))
	tail := n - float64(last)
	if last >= riskTurns {
		last, tail = riskTurns, 0
	}
	return foe{hitDamages(g, m), first, last, m, tail}
}

// hitDamages returns the chances of the damage of an attack of m on the
// player, by the damage (index 0 a miss), by the combat formula: a hit
// rate, then a damage spread evenly over +-1/8, rounded, at least 1.
func hitDamages(g *Game, m *Monster) []float64 {
	if _, ok := m.ability(AbilityRust); ok || m.Whiff > 0 {
		// A rust bug never attacks; one whiffing misses (空振り; for the
		// turns of the reckoning, about as many).
		return []float64{1}
	}
	p := damageChances(g, m.Attack, float64(g.Dungeon.Rules.monsterHitRate(m))/100)
	top := len(p) - 1
	if a, ok := m.ability(AbilityCritical); ok {
		// A share of the hits do more.
		c := float64(a.Values[0]) / 100
		q := make([]float64, top*a.Values[1]/100+1)
		q[0] = p[0]
		for n := 1; n <= top; n++ {
			q[n] += p[n] * (1 - c)
			q[n*a.Values[1]/100] += p[n] * c
		}
		p = q
	}
	if a, ok := m.ability(AbilityDrain); ok {
		// A share of the hits drain so much instead.
		c, n := float64(a.Values[0])/100, a.Values[1]
		q := make([]float64, max(len(p), n+1))
		q[0] = p[0]
		for d := 1; d < len(p); d++ {
			q[d] += p[d] * (1 - c)
		}
		q[n] += (1 - p[0]) * c
		p = q
	}
	if a, ok := m.ability(AbilityHold); ok && a.Values[2] > 0 && g.holds(m) {
		// Holding the player, it drains it every turn, its blow besides.
		p = append(make([]float64, a.Values[2]), p...)
	}
	return p
}

// damageChances returns the chances of the damage of an attack of attack
// on the player, by the damage (index 0 a miss), by the combat formula: a
// hit rate hit, then a damage spread evenly over +-1/8, rounded, at least
// 1. Read only: remembered (floorTables), as the same enemies are reckoned
// for every answer to a danger.
func damageChances(g *Game, attack int, hit float64) []float64 {
	r := g.Dungeon.Rules
	c := float64(attack) * float64(r.DefenseK) / float64(r.DefenseK+g.Defense()) * scentShare(g) * (1 - g.armored())
	t := g.floorTables()
	p, ok := t.damages[damageKey{c, hit}]
	if !ok {
		p = workOutDamages(c, hit)
		t.damages[damageKey{c, hit}] = p
	}
	return p
}

// damageKey is what damageChances depends on: the mean damage of a hit,
// and the hit rate.
type damageKey struct{ mean, hit float64 }

// workOutDamages is damageChances, worked out, for hits of the mean
// damage c.
func workOutDamages(c, hit float64) []float64 {
	const lo, hi = 0.875, 1.125
	top := max(int(c*hi+0.5), 1)
	p := make([]float64, top+1)
	p[0] = 1 - hit
	for n := 0; n <= top; n++ {
		// c*f+0.5 in [n, n+1): f in [(n-0.5)/c, (n+0.5)/c).
		from, to := lo, hi
		if c > 0 {
			from, to = max((float64(n)-0.5)/c, lo), min((float64(n)+0.5)/c, hi)
		} else if n > 0 {
			continue
		}
		if to > from {
			p[max(n, 1)] += hit * (to - from) / (hi - lo)
		}
	}
	return p
}

// deathChance returns the chance that the player dies fighting the
// enemies ms (next to it), as a player who knows the kinds would reckon:
// it kills them one by one, the quickest first, in the turns it expects
// (the blows it takes over the hit rate), and each of them attacks on
// every turn it acts until it is killed (its speed counted).
func deathChance(g *Game, ms []*Monster) float64 {
	return fightDeath(g, ms, g.HP, 0)
}

// foe is an enemy in a reckoning of the chance of dying: the chances of
// the damage of its attacks, and the first and last turns it attacks (a
// first of 0 or 1: from the start).
type foe struct {
	hits        []float64
	first, last int
	m           *Monster
	// tail is the chance that it attacks on the turn after its last too.
	tail float64
}

// foeAttacks is how many times m attacks t turns from now: by its speed,
// and slowed (鈍足, the staff) every other turn at most while it lasts,
// as Monster.States.actions does. (Not counted, the bots reckoned a
// monster they slowed as fast as before: far 99F, 85F, a 竜王 slowed,
// fight 77% before and after the wave the reckoning of the wave called
// 1%, and the bot gave up on answers.)
func foeAttacks(g *Game, m *Monster, t int) int {
	n := m.Speed.attacks(g.Turn + t)
	if t <= m.Slowed {
		n = min(n, (g.Turn+t)%2)
	}
	return n
}

// fightDeath returns the chance that the player with hp dies fighting
// the enemies ms, after delay turns of doing something else (using an
// item) while they attack. An enemy not next to the player joins the
// fight when it comes (arrival); the player kills them one by one as
// they are there, the quickest first.
func fightDeath(g *Game, ms []*Monster, hp, delay int) float64 {
	foes := fightFoes(g, ms, delay)
	if foes == nil {
		return 0
	}
	return deathDP(g, hp, foes)
}

// fightLoss is the HP the player loses on the mean fighting the enemies
// ms through, as fightDeath reckons the fight (its HP aside: every blow
// counted, as if it lived through them all): for the score of a deck,
// a fight no card answers (HandFight.Through).
func fightLoss(g *Game, ms []*Monster) float64 {
	loss := 0.0
	for _, f := range fightFoes(g, ms, 0) {
		mean := meanHit(f.hits)
		for t := f.first; t <= f.last; t++ {
			loss += mean * float64(foeAttacks(g, f.m, t))
		}
		loss += f.tail * mean * float64(foeAttacks(g, f.m, f.last+1))
	}
	return loss
}

// meanHit is the mean damage of hits (the chance of each damage).
func meanHit(hits []float64) float64 {
	mean := 0.0
	for d, q := range hits {
		mean += float64(d) * q
	}
	return mean
}

// fightFoes are the foes of the fight of fightDeath: nil for none.
func fightFoes(g *Game, ms []*Monster, delay int) []foe {
	if len(ms) == 0 || g.sanctuary(g.Player) {
		// (On a scroll of 聖域, no enemy attacks the player.)
		return nil
	}
	// An enemy is there to be killed from its arrival, and attacks from
	// then, or, asleep or confused, once that is over (the player may
	// have killed it by then).
	// (Each worked out once, not at every comparison of the sort: a
	// good part of the time of a big monster house, 2026-12-14.)
	type sorted struct {
		m        *Monster
		arrival  int
		killTurn float64
	}
	byArrival := make([]sorted, len(ms))
	for i, m := range ms {
		byArrival[i] = sorted{m, arrival(g, m), killTurns(g, m)}
	}
	slices.SortStableFunc(byArrival, func(a, c sorted) int {
		if a.arrival != c.arrival {
			return a.arrival - c.arrival
		}
		return cmpFloat(a.killTurn, c.killTurn)
	})
	ms = make([]*Monster, len(byArrival))
	for i, s := range byArrival {
		ms[i] = s.m
	}
	foes := make([]foe, len(ms))
	held := heldShare(g, ms)
	// Hasted, the player acts twice a turn of the monsters' while it lasts;
	// slowed, they act twice an action of its (its actions: Game.endTurn;
	// Shougo 2026-12-07). The actions of the delay first.
	haste, slow := float64(g.Hasted), float64(g.Slowed)
	turns := func(actions float64) float64 {
		n := 0.0
		if h := min(actions, haste); h > 0 {
			haste -= h
			actions -= h
			n += h / 2
		}
		if s := min(actions, slow); s > 0 {
			slow -= s
			actions -= s
			n += 2 * s
		}
		return n + actions
	}
	t := turns(float64(delay))
	for i, m := range ms {
		a := byArrival[i].arrival
		first := a + 1
		// Asleep, confused, fighting the others (同士討ち), or harmless
		// to the player (無敵): it does not hurt it for so many turns.
		if held := max(m.Asleep, m.Confused, m.Zowa, g.Unhurt); held > 0 {
			first = max(a, delay+held) + 1
		}
		// Bound (かなしばり), until the player hits it: when its turn to
		// be killed comes.
		start := max(t, float64(a))
		if m.Bound > 0 {
			first = max(first, min(int(start), delay+m.Bound)+1)
		}
		end := start + turns(byArrival[i].killTurn*held)
		var angry []foe
		foes[i], angry = angerFoes(g, m, killedFoe(g, m, first, end), start, end)
		foes = append(foes, angry...)
		t = end
		// From afar, it attacks before it comes (botfar.go).
		if f, ok := farFoe(g, m, 0); ok {
			foes = append(foes, f)
		}
	}
	return foes
}

// arrival returns the turns m takes to come next to the player (0 next to
// it), by its distance and speed.
func arrival(g *Game, m *Monster) int {
	if reachesNow(g, m) {
		return 0
	}
	steps := chebyshev(m.Pos, g.Player) - 1
	if m.Slowed > 0 {
		// (Slowed, it acts every other turn: Monster.States.actions.)
		return 2 * steps
	}
	switch m.Speed {
	case SpeedDouble, SpeedMoveDouble:
		return (steps + 1) / 2
	case SpeedSlow:
		return 2 * steps
	}
	return steps
}

// comeReach is how far an enemy in sight may be to count in a fight: it
// comes within a few turns.
const comeReach = 5

// threats returns the enemies of a fight: those next to the player, and
// those awake in sight within comeReach, coming.
func (b *Bot) threats(g *Game) []*Monster {
	ms := b.adjacent(g)
	ms = append(ms, unreached(g)...)
	for _, m := range struck(g) {
		if !slices.Contains(ms, m) {
			ms = append(ms, m)
		}
	}
	for _, m := range g.visibleEnemies() {
		// (Not a thief that fled with its loot: it keeps away, and the
		// bots stepped to a shop and back, seeing it from one tile.)
		if d := chebyshev(m.Pos, g.Player); d > 1 && (d <= comeReach && !m.Dozing && !m.Fled || farHits(g, m) != nil) {
			ms = append(ms, m)
		}
	}
	return ms
}

// oneByOneDeath returns the chance that the player with hp dies fighting
// the enemies ms one at a time (from a corridor, where only one can stand
// next to it), after a step back while they all attack.
func oneByOneDeath(g *Game, ms []*Monster, hp int) float64 {
	ms = slices.Clone(ms)
	foes := make([]foe, 0, 2*len(ms))
	for _, m := range ms {
		if arrival(g, m) == 0 {
			foes = append(foes, foe{hitDamages(g, m), 1, 1, m, 0})
		}
	}
	slices.SortStableFunc(ms, func(a, c *Monster) int {
		return cmpFloat(killTurns(g, a), killTurns(g, c))
	})
	held := heldShare(g, ms)
	sum := 1.0
	for _, m := range ms {
		first := int(math.Ceil(sum)) + 1
		sum += killTurns(g, m) * held
		foes = append(foes, killedFoe(g, m, first, sum))
	}
	return deathDP(g, hp, foes)
}

// fleeDeath returns the chance that the player with hp dies walking
// turns steps away from the enemies ms, its first step to step: an enemy
// of normal speed behind follows without attacking, a fast one attacks
// once a turn, a slow one is left behind; one still next to the player
// after the step (alongside it, or ahead) attacks every turn too, as it
// keeps up: the bots that counted it out walked to the stairs under the
// blows of a crowd, with a scroll that would have put it to sleep.
func fleeDeath(g *Game, ms []*Monster, hp, turns int, step Point) float64 {
	var foes []foe
	if pulledBack(g, step) {
		// A puller brings the player back next to them every turn: they
		// all keep hitting (the bots walked away from a crab beside a
		// frog to their death, pulled back each step).
		for _, m := range ms {
			if !m.still() || chebyshev(m.Pos, g.Player) <= 1 {
				foes = append(foes, foe{hitDamages(g, m), 1, min(turns, riskTurns), m, 0})
			}
		}
		return deathDP(g, hp, foes)
	}
	// Slowed, the player takes a step while the monsters act twice: one
	// of normal speed keeps up, and hits once a step, from when it has
	// closed in (a tile a step), on to the end of the walk; a fast one
	// hits twice a step, at least, while it lasts (the bots walked to the
	// stairs slowed under the blows of crabs, reckoned safe: 2026-12-10).
	slowed := min(turns, g.Slowed, riskTurns)
	for _, m := range ms {
		if slowed > 0 && !m.still() {
			if m.Speed.fast() {
				foes = append(foes, foe{hitDamages(g, m), 0, slowed, m, 0})
				normal := *m
				normal.Speed = SpeedNormal
				if slowed < min(turns, riskTurns) {
					foes = append(foes, foe{hitDamages(g, m), slowed + 1, min(turns, riskTurns), &normal, 0})
				}
				continue
			}
			if first := max(chebyshev(m.Pos, step)-1, 1); m.Speed != SpeedSlow && first <= slowed {
				foes = append(foes, foe{hitDamages(g, m), first, min(turns, riskTurns), m, 0})
				continue
			}
		}
		if f, ok := farFoe(g, m, turns); ok {
			// It keeps attacking from afar while the player walks in
			// its reach (botfar.go).
			foes = append(foes, f)
		}
		if a, ok := m.ability(AbilityKnight); ok {
			// It jumps after the player and swoops on it every turn
			// (the bots walked away from an eagle under its blows,
			// back and forth).
			hits := make([]float64, a.Values[0]+1)
			hits[a.Values[0]] = 1
			foes = append(foes, foe{hits, 1, min(turns, riskTurns), m, 0})
			continue
		}
		if !m.Speed.fast() && !m.still() && chebyshev(m.Pos, step) <= 1 && m.Speed != SpeedSlow {
			foes = append(foes, foe{hitDamages(g, m), 1, min(turns, riskTurns), m, 0})
			continue
		}
		if m.Speed.fast() {
			// Its second action is the attack: as a normal one
			// standing.
			slow := *m
			slow.Speed = SpeedNormal
			foes = append(foes, foe{hitDamages(g, m), 0, min(turns, riskTurns), &slow, 0})
		}
	}
	return deathDP(g, hp, foes)
}

// pulledBack reports whether an awake enemy in sight would likely pull
// the player back after its step to step.
func pulledBack(g *Game, step Point) bool {
	if g.fogged() {
		return false
	}
	for _, m := range g.visibleEnemies() {
		a, ok := m.ability(AbilityPull)
		if !ok || m.Dozing || a.Values[1] < 50 {
			continue
		}
		if a.Values[0] == 0 {
			if i := g.Level.RoomAt(m.Pos); i >= 0 && i == g.Level.RoomAt(step) && chebyshev(m.Pos, step) > 1 {
				return true
			}
		} else if _, _, ok := g.lineTo(m.Pos, step, a.Values[0]); ok {
			return true
		}
	}
	return false
}

// deathDP returns the chance that the player with hp dies to the attacks
// of foes, each attacking on the turns it acts up to its last.
func deathDP(g *Game, hp int, foes []foe) float64 {
	if len(foes) == 0 {
		return 0
	}
	if hp <= 0 {
		return 1
	}
	key := g.deaths.key(g.Turn, hp, foes)
	// (Looked up as bytes: a string is made for a new one only.)
	if d, ok := g.deaths.chances[string(key)]; ok {
		return d
	}
	d := workOutDeath(g, hp, foes)
	g.deaths.chances[string(key)] = d
	return d
}

// deathCache keeps the chances of dying (deathDP) worked out on a turn:
// the bots ask the same again and again as they weigh their answers (two
// of three, 2026-12-07). The chance depends on the turn, the HP and the
// foes only (their blows, turns and speed), all in the key.
type deathCache struct {
	turn    int
	chances map[string]float64
	buf     []byte
	// The room workOut works in, kept from fight to fight.
	alive, next []float64
	blows       []blowChance
	body, tail  [][]blowChance
}

// room is s with n elements, all zero, in its own memory if it is enough.
func room[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	s = s[:n]
	clear(s)
	return s
}

// key is the key of the chance of dying with hp to foes on the turn,
// the chances of another turn forgotten (good until the next key).
func (c *deathCache) key(turn, hp int, foes []foe) []byte {
	if c.chances == nil || c.turn != turn {
		c.turn = turn
		c.chances = map[string]float64{}
	}
	b := binary.AppendVarint(c.buf[:0], int64(hp))
	for _, f := range foes {
		b = binary.AppendVarint(b, int64(len(f.hits)))
		for _, q := range f.hits {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(q))
		}
		b = binary.AppendVarint(b, int64(f.first))
		b = binary.AppendVarint(b, int64(f.last))
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(f.tail))
		b = binary.AppendVarint(b, int64(f.m.Speed))
		b = binary.AppendVarint(b, int64(f.m.Slowed))
	}
	c.buf = b
	return b
}

// workOutDeath is deathDP, worked out.
func workOutDeath(g *Game, hp int, foes []foe) float64 {
	dead, _ := workOut(g, hp, foes)
	return dead
}

// workOutAlive is the chances of the HP left after the fight with foes
// from hp (index 0 unused): workOutDeath, but the living.
func workOutAlive(g *Game, hp int, foes []foe) []float64 {
	_, alive := workOut(g, hp, foes)
	return slices.Clone(alive)
}

// workOut is the chance of dying of the fight with foes from hp, and the
// chances of the HP left alive (workOutDeath), good until the next call.
func workOut(g *Game, hp int, foes []foe) (float64, []float64) {
	// alive[h] is the chance of having h HP left (and being alive).
	c := &g.deaths
	c.alive, c.next = room(c.alive, hp+1), room(c.next, hp+1)
	alive, next := c.alive, c.next
	alive[hp] = 1
	dead := 0.0
	// The HP left by some chance lie in lo..hi (alive is 0 out of it):
	// the blows go through those only, the fight of a big monster house
	// going through every HP up to the full at every blow (2026-12-14).
	lo, hi := hp, hp
	// The blows of each foe, as it attacks up to its last turn and on the
	// turn after (the tail), only the damages that may be dealt.
	c.body, c.tail, c.blows = room(c.body, len(foes)), room(c.tail, len(foes)), c.blows[:0]
	body, tail := c.body, c.tail
	for i, f := range foes {
		c.blows, body[i] = blowChances(c.blows, f.hits)
		if f.tail > 0 {
			c.blows, tail[i] = blowChances(c.blows, f.tailHits(foeAttacks(g, f.m, f.last+1)))
		}
	}
	for t, end := 1, fightEnd(foes); t <= end; t++ {
		for i, f := range foes {
			if !f.attacksOn(t) {
				continue
			}
			if t == f.last+1 {
				// Its attacks of the turn after its last as one
				// blow: alive, it makes them all.
				if foeAttacks(g, f.m, t) > 0 {
					var n []float64
					n, lo, hi = strike(alive, next, tail[i], &dead, lo, hi)
					alive, next = n, alive
				}
				continue
			}
			bs := body[i]
			for range foeAttacks(g, f.m, t) {
				var n []float64
				n, lo, hi = strike(alive, next, bs, &dead, lo, hi)
				alive, next = n, alive
			}
		}
	}
	// (Out of lo..hi, alive may hold what an earlier blow left: none.)
	if hi < lo {
		clear(alive)
	} else {
		clear(alive[:lo])
		clear(alive[hi+1:])
	}
	return dead, alive
}

// blowChance is a damage a blow deals and its chance.
type blowChance struct {
	d int
	q float64
}

// blowChances is hits (the chance of each damage) without the damages
// that are never dealt, in order: after what bs holds, and bs with them.
func blowChances(bs []blowChance, hits []float64) (all, blows []blowChance) {
	n := len(bs)
	for d, q := range hits {
		if q != 0 {
			bs = append(bs, blowChance{d, q})
		}
	}
	return bs, bs[n:len(bs):len(bs)]
}

// fightEnd is the last turn any of foes may attack.
func fightEnd(foes []foe) int {
	end := 0
	for _, f := range foes {
		end = max(end, f.last)
		if f.tail > 0 {
			end = max(end, f.last+1)
		}
	}
	return end
}

// tailHits is the damage f deals on the turn after its last by its n
// attacks then, together, by its chance: all of them if it is alive
// (tail), none if not. One that moves twice, alive by a small chance,
// was reckoned to strike twice by that chance each, apart: a 蜂 next to
// the player with 7 HP, two blows of 4 its due if the blow of the player
// missed (8%), a death reckoned 0.6% (gogo 1F, it died; C11, 大蜂 at
// 18F reckoned 1% the turn before it killed, 2026-12-20).
func (f foe) tailHits(n int) []float64 {
	sum := []float64{1}
	for range n {
		c := make([]float64, len(sum)+len(f.hits)-1)
		for a, p := range sum {
			for d, q := range f.hits {
				c[a+d] += p * q
			}
		}
		sum = c
	}
	for d := range sum {
		sum[d] *= f.tail
	}
	sum[0] += 1 - f.tail
	return sum
}

// attacksOn says whether f may attack on the turn t: from its first to its
// last, and on the turn after its last alive by the chance tail (tailHits).
func (f foe) attacksOn(t int) bool {
	return t >= f.first && (t <= f.last || t == f.last+1 && f.tail != 0)
}

// strike is the chances of the HP left after a blow of the damages bs
// (by their chances, in the order of the damages), from those of alive,
// into next (cleared first up to hi); the chance of dying of it is added
// to dead. The HP of alive with a chance lie in lo..hi, and those of next
// in the lo and hi returned (hi < lo: none). Each chance of next and dead
// is the sum of the same terms in the same order as HP by HP, damage by
// damage, to the bit: a chance of next, by the damages from the least;
// dead, by the HP from the least. (The damages never dealt, and the HP
// with no chance, add nothing.) The fight of a big monster house went
// through every HP up to the full at every blow, a second a choice
// (2026-12-14).
func strike(alive, next []float64, bs []blowChance, dead *float64, lo, hi int) ([]float64, int, int) {
	// (Above hi, next holds only what the blows never reach: hi only
	// goes down.)
	clear(next[:max(hi+1, 0)])
	if len(bs) == 0 || hi < lo {
		return next, len(next), -1
	}
	// (Added to in the same order as to *dead, kept in a variable.)
	sum := *dead
	deadly := bs // The damages that kill at h: from the first of h or more.
	for h := lo; h <= min(hi, bs[len(bs)-1].d); h++ {
		for deadly[0].d < h {
			deadly = deadly[1:]
		}
		if p := alive[h]; p != 0 {
			for _, b := range deadly {
				sum += p * b.q
			}
		}
	}
	*dead = sum
	for _, b := range bs {
		from := max(lo, b.d+1)
		if from > hi {
			continue
		}
		q := b.q
		blown := alive[from : hi+1]
		to := next[from-b.d:][:len(blown)]
		for i, p := range blown {
			to[i] += p * q
		}
	}
	lo, hi = max(lo-bs[len(bs)-1].d, 1), hi-bs[0].d
	// (The HP whose chances are past telling at the ends dropped: they
	// widen the range blow by blow for nothing.)
	for lo <= hi && next[lo] < negligible {
		*dead += next[lo]
		next[lo] = 0
		lo++
	}
	for hi >= lo && next[hi] < negligible {
		next[hi] = 0
		hi--
	}
	return next, lo, hi
}

// negligible is a chance of HP left too small to count in a fight.
const negligible = 1e-15

// cmpFloat compares a and c.
func cmpFloat(a, c float64) int {
	switch {
	case a < c:
		return -1
	case a > c:
		return 1
	}
	return 0
}

// dangerous says whether fighting the enemies ms next to the player
// would kill it at the chance the bot accepts or more.
func (b *Bot) dangerous(g *Game, ms []*Monster) bool {
	if len(ms) == 1 {
		return b.dangerousOne(g, ms[0], g.Attack(), g.Defense())
	}
	return deathChance(g, ms) >= b.risk()
}

// dangerousOne is dangerous one on one with m, the attack and defense of
// the player given (floorDanger asks it of the whole monster table: they
// are worked out once). One on one is asked of every monster in sight and
// of the monster table: remembered.
func (b *Bot) dangerousOne(g *Game, m *Monster, attack, defense int) bool {
	_, able := m.ability(anyAbility(m))
	key := riskKey{m.Def, m.MaxHP, m.HP, m.Attack, m.Defense, m.Slowed, m.Speed, able, m.Enraged, m.Whiff > 0, g.holds(m),
		g.HP, attack, defense, g.Turn % 2, g.Whiff, outOfReach(g, m), g.armored(), scentShare(g), boostShare(g), heldShare(g, []*Monster{m})}
	if d, ok := b.risks[key]; ok {
		return d
	}
	if len(b.risks) > 4096 {
		clear(b.risks)
	}
	d := oneOnOneDeath(g, m) >= b.risk()
	b.risks[key] = d
	return d
}

// oneOnOneDeath returns the chance that the player dies fighting m one on
// one, m next to it wherever it is: a monster of the table (with no place)
// or one in sight. (The cache of dangerous keeps no place: a monster
// reckoned far away must not count as harmless next to the player.)
func oneOnOneDeath(g *Game, m *Monster) float64 {
	end := killTurns(g, m) * heldShare(g, []*Monster{m})
	f, angry := angerFoes(g, m, killedFoe(g, m, 1, end), 0, end)
	return deathDP(g, g.HP, append([]foe{f}, angry...))
}

// angerFoes splits f, the foe m killed from the turn start to end, at the
// turn its anger (AbilityAnger) would raise its attack, as the blows of
// the player bring it down to its share of HP: f up to then, and the
// angry one after (none if it is not angry before it dies). Reckoned at
// its attack of before, a 赤鬼 was a fight of 0% at 45 HP, and struck 26
// once angry (gogofar 6F, 2026-12-20).
func angerFoes(g *Game, m *Monster, f foe, start, end float64) (foe, []foe) {
	a, ok := m.ability(AbilityAnger)
	if !ok || m.Enraged || m.HP <= 0 {
		return f, nil
	}
	calm := max(m.HP-m.MaxHP*a.Values[0]/100, 0)
	turn := max(int(math.Ceil(start+(end-start)*float64(calm)/float64(m.HP)-1e-9)), 1)
	if turn > f.last+1 || turn == f.last+1 && f.tail == 0 {
		return f, nil
	}
	angry := *m
	angry.Attack = m.Attack * a.Values[1] / 100
	angry.Enraged = true
	after := foe{hitDamages(g, &angry), max(f.first, turn), f.last, &angry, f.tail}
	f.last, f.tail = min(f.last, turn-1), 0
	if f.last < f.first {
		return after, nil
	}
	return f, []foe{after}
}

// riskKey is what the chance of dying one on one depends on.
type riskKey struct {
	def                                 *MonsterDef
	maxHP, mhp, attack, defense, slowed int
	speed                               Speed
	// able says whether its abilities work (it is not sealed).
	able, enraged, whiffs, holds  bool
	hp, pattack, pdefense         int
	parity, whiff                 int
	outOfReach                    bool
	armored, scent, boost, states float64
}

// anyAbility is the name of an ability of the kind of m ("" for none).
func anyAbility(m *Monster) AbilityName {
	if len(m.Def.Abilities) == 0 {
		return ""
	}
	return m.Def.Abilities[0].Name
}

// danger answers enemies next to the player that would kill it at the chance
// the bot accepts or more, by the cheapest answer that is enough (the article
// "シレン5で上達するための思考法": the cheapest move that is enough, not
// always the best one): the stairs under it, a grass drunk or thrown, a
// scroll, a staff (an unknown one, for what it may be: what each does to the
// fight, botitems.go), walking away to the stairs. The cost of an item is its
// price (the mean of the kinds it may be); a wave, a quarter of a staff's
// price; leaving the floor, flatly costly for the careful bot. With no answer
// enough, the one that leaves the least chance of dying, if it beats fighting
// on.
func (b *Bot) danger(g *Game) (string, []string) {
	near := b.adjacent(g)
	ms := b.threats(g)
	if len(near) == 0 && len(unreached(g)) == 0 && len(struck(g)) == 0 && len(ms) < swarm && !slices.ContainsFunc(ms, func(m *Monster) bool { return farHits(g, m) != nil }) {
		return "", nil
	}
	if g.Turn < b.noFleeTill && b.pulledBy && puller(g) == nil {
		// The puller struck down (pullerAnswer): it may flee again.
		b.noFleeTill, b.pulledBy = 0, false
	}
	fight := fightDeath(g, ms, g.HP, 0)
	if fight < b.risk() {
		return "", nil
	}
	if g.Player == g.Stairs && g.Confused == 0 {
		return "stairs", nil
	}
	answers := b.answers(g, near, ms)
	b.weighHands(g, near, ms, fight)
	answers, fight = b.reviveAnswers(g, ms, answers, fight)
	if g.Confused > 0 || g.Blind > 0 {
		// Confused, a step goes anywhere; blind, it may meet what it
		// does not see: items only.
		answers = slices.DeleteFunc(answers, func(a botAnswer) bool { return a.item == nil })
	}
	if g.Turn < b.noFleeTill {
		// Pulled back over and over, it stays (decide): no step (the
		// step picked was dropped, and the bot fought on, the grass of
		// healing next best unused: 3 of the deaths of 400 runs,
		// 2026-12-10); a blow at the puller it may strike.
		answers = slices.DeleteFunc(answers, func(a botAnswer) bool { return a.item == nil && a.command != commandAttack })
	}
	if g.Sealed {
		// Its mouth sealed, it cannot drink nor read (refused): the
		// grass picked was dropped, and the bot fought on, a grass to
		// throw unused (2026-12-10).
		answers = slices.DeleteFunc(answers, func(a botAnswer) bool {
			return a.command == commandDrink || a.command == commandRead || a.command == commandEat
		})
	}
	// (Its healing counted once it is known what it can do: not drunk
	// sealed.)
	fight = b.healFight(g, ms, answers, fight)
	// What it knows first; an item it does not know only when nothing
	// else helps.
	b.losses = nil
	if b.DeckUse {
		b.losses = b.deckLosses(g, answers)
	}
	pick := b.pickAnswer(answers, fight, false)
	if pick == nil {
		pick = b.pickAnswer(answers, fight, true)
	}
	if h := b.hopelessHeal(g, answers, pick); h != nil {
		pick = h
	}
	if (pick == nil || pick.chance >= hopeless) && !b.rollout {
		// None good enough: not one that does nothing to the fight.
		// (Not in the copies of a look-ahead: a sixth of its time.)
		answers = b.dropIdle(g, near, ms, answers)
		pick = b.pickAnswer(answers, fight, false)
		if pick == nil {
			pick = b.pickAnswer(answers, fight, true)
		}
		if h := b.hopelessHeal(g, answers, pick); h != nil {
			pick = h
		}
	}
	if g.Turn < b.noFleeTill && (pick == nil || pick.chance >= hopeless) {
		// Pulled back, every answer reckoned hopeless: fighting on, no
		// item thrown away, the reckoning seeing no difference (a
		// tie-break: Shougo 2026-12-10; fighting on, it hits the frog
		// that pulls it).
		if b.Trace != nil {
			b.traceAnswers(g, fight, answers, nil)
		}
		return "", nil
	}
	if b.Style != BotReckless && bigHouseFloor(g) {
		// On a floor of one big room that is a monster house, on to the
		// stairs, no worse a chance than the answer picked: standing,
		// the crowd wakes and closes in (leaveBigHouse; the bot waved
		// its staffs at the first ones, the stairs in sight, and died
		// surrounded: Shougo 2026-12-14). In 1200 runs of the cave, 939
		// cleared before, 951 after.
		for i := range answers {
			if a := &answers[i]; a.item == nil && a.command == "" && (pick == nil || a.chance <= pick.chance) {
				pick = a
			}
		}
	}
	if b.Trace != nil {
		b.traceAnswers(g, fight, answers, pick)
	}
	return b.take(g, pick)
}

// answers are the answers to a danger: the enemies near next to the
// player, ms coming at it.
func (b *Bot) answers(g *Game, near, ms []*Monster) []botAnswer {
	var answers []botAnswer
	seen := map[*ItemDef]bool{}
	for _, it := range inHand(g) {
		if it.ForSale || seen[it.Def] || spoiled(it) {
			continue
		}
		seen[it.Def] = true
		kinds := b.mayBe(g, it)
		// (Playing a copy ahead, not the items it is unsure of: lookahead.go.)
		if len(kinds) == 0 || b.rollout && len(kinds) > 1 {
			continue
		}
		first := len(answers)
		answers = append(answers, b.itemAnswers(g, near, ms, it, kinds)...)
		if len(kinds) > 1 {
			for n := first; n < len(answers); n++ {
				answers[n].unsure = true
			}
		}
	}
	answers = append(answers, b.incenseAnswers(g, ms)...)
	if pot, fuel, ok := b.healingPot(g); ok {
		answers = append(answers, botAnswer{b.healPrice(g) + b.worth(g, fuel, false), fightDeath(g, ms, g.MaxHP, 1), pot, commandPutIn, nil, fuel, false, ""})
	}
	return append(answers, b.moveAnswers(g, ms)...)
}

// itemAnswers are the answers of the item it, which may be of kinds: a
// grass drunk or (known) thrown, a scroll read, a pot of a cloud thrown,
// food thrown at a hungry ghost, a staff waved.
func (b *Bot) itemAnswers(g *Game, near, ms []*Monster, it *Item, kinds []*ItemDef) []botAnswer {
	cost := b.itemCost(g, it, kinds)
	switch it.Def.Category {
	case CategoryGrass:
		var answers []botAnswer
		// Not a grass it knows to put itself to sleep, confuse, blind or
		// seal: no answer to a danger, and left in the answers, the
		// look-ahead took one on a small lead of its few tries when all
		// were hopeless (a bot drank a grass of sleep in a monster house,
		// 2026-12-10).
		if len(kinds) > 1 || !selfAfflicting(kinds[0]) {
			chance := meanOf(g, kinds, func(def *ItemDef) float64 { return drinkDeath(g, ms, def) })
			answers = append(answers, botAnswer{cost, chance, it, commandDrink, nil, nil, false, ""})
		}
		// A known grass that is better thrown.
		if g.identified[it.Def.ID] {
			if target, chance := b.best(near, func(m *Monster) float64 { return throwDeath(g, ms, m, it.Def) }); target != nil {
				answers = append(answers, botAnswer{cost, chance, it, commandThrow, target, nil, false, ""})
			}
		}
		return answers
	case CategoryScroll:
		var answers []botAnswer
		// Not a scroll it knows to bring the monsters of the floor round
		// it: the reckoning sees no harm in it (it knows the monsters in
		// sight only), and neither does the look-ahead (its copies leave
		// out the monsters not seen), which took one on a small lead of
		// its few tries: a careful bot read 引き寄せ, 38F of far 50F, a
		// big eye of 6 HP next to it and the stairs 2 steps off, and died
		// in a turn to the frogs and the dead it brought (2026-12-14;
		// Claude, on the same moment, left the floor every time).
		if len(kinds) > 1 || !foesNear(kinds[0]) {
			chance := meanOf(g, kinds, func(def *ItemDef) float64 { return readDeath(g, ms, def) })
			answers = append(answers, botAnswer{cost, chance, it, commandRead, nil, nil, false, ""})
		}
		// A scroll of 聖域 put down: no enemy attacks the player on it
		// (but one about to explode). Not one in a pot, which has to be
		// taken out first: a careful bot, its mouth sealed, went for it
		// till the actions ran out (修羅の洞窟 80F, 2026-12-24).
		if len(kinds) == 1 && kinds[0].Effect == EffectSanctuary && canSettle(g) && slices.Contains(g.Inventory, it) && !slices.ContainsFunc(ms, func(m *Monster) bool { return m.Fused }) {
			answers = append(answers, botAnswer{cost, 0, it, commandDrop, nil, nil, false, ""})
		}
		return answers
	case CategoryPot:
		// A pot of 眠り or 煙 thrown (botpots.go).
		if g.probePots && cloudPot(g, it) {
			e := MagicSleep
			if it.Def.Effect == EffectSmokePot {
				e = MagicBlind
			}
			if target, chance := b.best(throwAt(g, near), func(m *Monster) float64 { return cloudDeath(g, ms, m, e) }); target != nil && chance < 1 {
				return []botAnswer{{cost, chance, it, commandThrow, target, nil, false, ""}}
			}
		}
		// A pot of 底抜け thrown: the enemy falls through, or the player,
		// broken at its feet (botpots.go).
		if g.probePots && pitPot(g, it) {
			var answers []botAnswer
			if target, chance := b.best(throwAt(g, near), func(m *Monster) float64 { return pitDeath(g, ms, m) }); target != nil && chance < 1 {
				answers = append(answers, botAnswer{cost, chance, it, commandThrow, target, nil, false, ""})
			}
			if dir, chance, ok := pitFall(g); ok {
				leave := 0.0
				if b.Style != BotReckless {
					leave = leaveCost
				}
				answers = append(answers, botAnswer{cost + leave, chance, it, commandThrow, nil, nil, false, dir})
			}
			return answers
		}
	case CategoryFood:
		// At a hungry ghost: it eats it and is gone.
		if target, chance := b.best(near, func(m *Monster) float64 { return feedDeath(g, ms, m) }); target != nil {
			return []botAnswer{{b.worth(g, it, false), chance, it, commandThrow, target, nil, false, ""}}
		}
	case CategoryStaff:
		if it.Known && it.Charges == 0 {
			// Thrown, an empty staff does what its bolt does, if it
			// hits (game: staffHits).
			target, chance := b.best(throwAt(g, near), func(m *Monster) float64 {
				return meanOf(g, kinds, func(def *ItemDef) float64 { return staffThrowDeath(g, ms, m, def) })
			})
			if target == nil {
				return nil
			}
			return []botAnswer{{cost, chance, it, commandThrow, target, nil, false, ""}}
		}
		var answers []botAnswer
		// At the enemy next to it on which it helps most, for what the
		// staff may be.
		target, chance := b.best(staffAt(g, near), func(m *Monster) float64 {
			return meanOf(g, kinds, func(def *ItemDef) float64 { return waveDeath(g, ms, m, def) })
		})
		if target != nil {
			answers = append(answers, botAnswer{cost, chance, it, commandWave, target, nil, false, ""})
		}
		if len(kinds) == 1 {
			answers = append(answers, b.staffAnswers(g, ms, it, kinds[0], cost)...)
		}
		return answers
	case CategoryBracelet:
		if len(kinds) == 1 && (kinds[0].Effect == EffectLeap || kinds[0].Effect == EffectBlast) {
			return b.leapAnswers(g, ms, it, kinds[0])
		}
	}
	return nil
}

// selfAfflicting says whether drinking a grass of the kind def puts the
// player in a bad state that leaves it worse off in a fight, or costs it
// what stays lost (the max fullness, what it knows: harmfulGrass; Shougo
// 2026-12-14: never drink a seed of 胃縮小 oneself; the look-ahead drank
// one on a small lead).
func selfAfflicting(def *ItemDef) bool {
	if def.Effect == EffectLessFull || def.Effect == EffectForget {
		return true
	}
	switch MagicEffect(def.Effect) {
	case MagicSleep, MagicConfuse, MagicBlind, MagicSeal:
		return true
	}
	return false
}

// foesNear says whether reading a scroll of the kind def brings more
// monsters round the player.
func foesNear(def *ItemDef) bool {
	return def.Effect == EffectGatherFoes || def.Effect == EffectMonsterRoom
}

// throwAt are the monsters of near an item is thrown at: not one that
// sends it back.
func throwAt(g *Game, near []*Monster) []*Monster {
	var at []*Monster
	for _, m := range near {
		if !sendsBack(g, m, reflectAll) {
			at = append(at, m)
		}
	}
	return at
}

// staffAt are the monsters of near a staff is waved at: not a mirror (it
// sends the bolt back).
func staffAt(g *Game, near []*Monster) []*Monster {
	var at []*Monster
	for _, m := range near {
		if !sendsBack(g, m, reflectStaffs) {
			at = append(at, m)
		}
	}
	return at
}

// moveAnswers are the answers by a step: back to where ms come at it one
// at a time (stepBack), or toward the stairs in sight; none when held.
func (b *Bot) moveAnswers(g *Game, ms []*Monster) []botAnswer {
	if g.Stuck != 0 {
		return nil
	}
	var answers []botAnswer
	if len(ms) > 1 {
		if d, ok := b.stepBack(g, ms); ok {
			answers = append(answers, botAnswer{0, oneByOneDeath(g, ms, g.HP), nil, "move " + d, nil, nil, false, ""})
		}
	}
	if a, ok := b.awayAnswer(g, ms); ok {
		answers = append(answers, a)
	}
	if a, ok := b.refugeAnswer(g, ms); ok {
		answers = append(answers, a)
	}
	answers = append(answers, b.trapAnswers(g, ms)...)
	if b.seesStairs(g) {
		if step, dist, ok := b.route(g, func(p Point) bool { return b.stairs(g, p) }); ok && g.MonsterAt(step) == nil {
			cost := 0.0
			if b.Style != BotReckless && !bigHouseFloor(g) {
				// (On a big monster house, leaving is what it does
				// anyway: leaveBigHouse.)
				cost = leaveCost
			}
			answers = append(answers, botAnswer{cost, fleeDeath(g, ms, g.HP, dist, step), nil, "", nil, nil, false, ""})
			if a, ok := b.pullerAnswer(g, ms, step, dist, cost); ok {
				answers = append(answers, a)
			}
		}
	}
	return answers
}

// trapAnswers are the answers of a trap of warp or a pit the bot has
// found, with no item on it, as the player of issue #6 used them: stepped
// on on purpose (commandStep) where the player stands on one, away at
// once (a pit: down, hurt, at the cost of leaving the floor), else a
// step onto one next to it, the enemies next to the player striking once
// (warpDeath), to step on it at the next choice, or walking to one
// farther; with TrapEscape. Rare: in 400 runs of the cave, 47 dangers had
// one, 5 were answered so.
func (b *Bot) trapAnswers(g *Game, ms []*Monster) []botAnswer {
	if !b.TrapEscape {
		return nil
	}
	// The traps to escape by, looked up once: the route below asks of
	// every tile it walks, and looking through the traps and items each
	// time took a second a choice on a floor of many (2026-12-14).
	var traps map[Point]*Trap
	for _, t := range g.Traps {
		if !t.Found || t.Def.Effect != TrapWarp && (t.Def.Effect != TrapPit || g.Depth >= g.Dungeon.Floors) {
			continue
		}
		if g.TrapAt(t.Pos) != t || t.Def.Effect == TrapWarp && g.scented(EffectIncenseGravity) {
			continue
		}
		if _, item := g.ItemAt(t.Pos); item {
			continue
		}
		if traps == nil {
			traps = map[Point]*Trap{}
		}
		traps[t.Pos] = t
	}
	if traps == nil {
		return nil
	}
	escape := func(p Point) *Trap { return traps[p] }
	cost := func(t *Trap) float64 {
		if t.Def.Effect == TrapPit && b.Style != BotReckless {
			return leaveCost
		}
		return 0
	}
	if t := escape(g.Player); t != nil {
		chance := 0.0
		if t.Def.Effect == TrapPit && g.HP <= t.Def.Strength {
			chance = 1
		}
		return []botAnswer{{cost(t), chance, nil, commandStep, nil, nil, false, ""}}
	}
	var answers []botAnswer
	for _, name := range clockwise {
		d := Directions[name]
		p := g.Player.Add(d)
		if t := escape(p); t != nil && g.canStep(d) && g.MonsterAt(p) == nil {
			answers = append(answers, botAnswer{cost(t), warpDeath(g, ms), nil, "move " + name, nil, nil, false, ""})
		}
	}
	if len(answers) > 0 {
		return answers
	}
	// Farther: walked to as to the stairs (fleeDeath), to next to it, then
	// onto it.
	var to *Trap
	at := slices.Collect(maps.Keys(traps))
	step, n, ok := b.route(g, func(p Point) bool {
		if !nextToAny(p, at) {
			return false
		}
		for _, d := range around {
			if t := escape(p.Add(d)); t != nil && g.MonsterAt(p.Add(d)) == nil {
				to = t
				return true
			}
		}
		return false
	})
	if !ok || chebyshev(step, g.Player) != 1 || n > trapReach || g.MonsterAt(step) != nil {
		return nil
	}
	return []botAnswer{{cost(to), fleeDeath(g, ms, g.HP, n+1, step), nil, "move " + directionName(step.Sub(g.Player)), nil, nil, false, ""}}
}

// nextToAny says whether p is one of ps or next to one: for a few ps, told
// without a lookup for each of the eight tiles around p.
func nextToAny(p Point, ps []Point) bool {
	return slices.ContainsFunc(ps, func(q Point) bool { return chebyshev(p, q) <= 1 })
}

// trapReach is how far a trap of warp or a pit may be for the bot to walk
// there from a danger (trapAnswers).
const trapReach = 8

// commandAttack is the command of the answer that strikes an enemy next
// to the player (pullerAnswer).
const commandAttack = "attack"

// pullerAnswer is the answer of striking down the enemy next to the
// player that would pull it back on its way to the stairs (step, dist
// away), then walking there: the enemies hit it while it kills the
// puller, and the walk is reckoned from the HP they likely leave, the
// puller gone. The bots had no such answer: pulled back by a frog step
// after step, they fought on only when every step was refused (2026-12-11).
func (b *Bot) pullerAnswer(g *Game, ms []*Monster, step Point, dist int, cost float64) (botAnswer, bool) {
	if !pulledBack(g, step) {
		return botAnswer{}, false
	}
	var pick botAnswer
	found := false
	for _, m := range b.adjacent(g) {
		if _, ok := m.ability(AbilityPull); !ok || outOfReach(g, m) || !slices.Contains(ms, m) {
			continue
		}
		k := int(math.Ceil(killTurns(g, m)))
		if k >= riskTurns {
			continue
		}
		var foes []foe
		lost := 0.0
		for _, o := range ms {
			first := arrival(g, o) + 1
			if first > k {
				continue
			}
			hits := hitDamages(g, o)
			foes = append(foes, foe{hits, first, k, o, 0})
			lost += meanHit(hits) * float64(foeAttacks(g, o, 1)*(k-first+1))
		}
		kill := deathDP(g, g.HP, foes)
		flee := 1.0
		if hp := g.HP - int(math.Round(lost)); hp > 0 {
			rest := slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m })
			// (Gone, it pulls no more: as if dozing, for pulledBack.)
			was := m.Dozing
			m.Dozing = true
			flee = fleeDeath(g, rest, hp, dist, step)
			m.Dozing = was
		}
		chance := 1 - (1-kill)*(1-flee)
		if !found || chance < pick.chance {
			pick, found = botAnswer{cost, chance, nil, commandAttack, m, nil, false, ""}, true
		}
	}
	return pick, found
}

// take is the action that carries out the answer pick (nil for none: the
// rules below go on).
func (b *Bot) take(g *Game, pick *botAnswer) (string, []string) {
	switch {
	case pick == nil:
		return "", nil
	case strings.HasPrefix(pick.command, "move "):
		return "move", []string{strings.TrimPrefix(pick.command, "move ")}
	case pick.command == commandStep:
		b.plan = []botStep{{label: commandStep}}
		return "foot", nil
	case pick.command == "wait":
		return "wait", nil
	case pick.command == commandFight:
		// Fighting on (the rule 戦う), a grass of 復活 to fall back on.
		return "", nil
	case pick.command == commandAttack:
		d := pick.target.Pos.Sub(g.Player)
		if name := directionName(Point{sign(d.X), sign(d.Y)}); g.Facing != name {
			return "turn", []string{name}
		}
		return "attack", nil
	case pick.item == nil:
		return b.toStairs(g)
	case pick.target != nil:
		d := pick.target.Pos.Sub(g.Player)
		if name := directionName(Point{sign(d.X), sign(d.Y)}); g.Facing != name {
			return "turn", []string{name}
		}
	case pick.dir != "" && g.Facing != pick.dir:
		return "turn", []string{pick.dir}
	}
	b.spent++
	if pick.fuel != nil {
		return b.putIn(pick.item, pick.fuel)
	}
	return b.use(pick.item, pick.command)
}

// hopeless is the chance of dying from which the reckoning of the bots
// tells the answers no more apart: against many enemies, every answer
// looks as deadly, over the turns it counts.
const hopeless = 0.95

// hopelessHeal returns, when the answer picked (pick, nil for none)
// leaves the chance of dying hopeless and the HP is below half, the
// known healing that heals most: it buys turns, which the reckoning does
// not see (the bots that walked on under blows died with grasses of
// healing in the pack). Nil otherwise.
func (b *Bot) hopelessHeal(g *Game, answers []botAnswer, pick *botAnswer) *botAnswer {
	if pick != nil && pick.chance < hopeless || g.HP*2 >= g.MaxHP {
		return nil
	}
	var best *botAnswer
	amount := 0
	for i, a := range answers {
		n := 0
		switch {
		case a.fuel != nil && a.item.Def.Effect == EffectHealPot:
			n = g.MaxHP
		case a.command == commandDrink && a.item != nil && !a.unsure && a.item.Def.Effect == EffectHeal:
			n = a.item.Def.Strength
		}
		if n > amount {
			best, amount = &answers[i], n
		}
	}
	return best
}

// minLower is how much an answer must lower the chance of dying fighting
// on, for pickAnswer to take it when none brings it under the risk: less
// is a rounding of the sums (Shougo 2026-12-06: with death sure either
// way, the bot drank a grass of sleep, 1e-15 "better"). A gamble that
// helps a little (an unknown grass, at 2 HP) is still taken.
const minLower = 1e-9

// pickAnswer picks of answers (the unsure ones too with unsure) the
// cheapest that brings the chance of dying under the risk the bot takes,
// else the one that lowers it most under fight (by minLower at least);
// nil if none.
func (b *Bot) pickAnswer(answers []botAnswer, fight float64, unsure bool) *botAnswer {
	var pick *botAnswer
	for i, a := range answers {
		if (unsure || !a.unsure) && a.chance < b.risk() && (pick == nil || b.lessLoss(a, *pick)) {
			pick = &answers[i]
		}
	}
	if pick != nil {
		return pick
	}
	for i, a := range answers {
		if (unsure || !a.unsure) && a.chance < fight-minLower && (pick == nil || a.chance < pick.chance) {
			pick = &answers[i]
		}
	}
	return pick
}

// lessLoss says whether a is the better answer than pick by what it
// costs: the score of the deck it costs first (losses, with DeckUse),
// then its price.
func (b *Bot) lessLoss(a, pick botAnswer) bool {
	la, lp := b.losses[lossKey{a.item, a.command}], b.losses[lossKey{pick.item, pick.command}]
	if a.fuel != nil {
		la = 0
	}
	if pick.fuel != nil {
		lp = 0
	}
	if la != lp {
		return la < lp
	}
	return a.cost < pick.cost
}

// minFlight is how far a monster blown away must fly for the bot to count
// it out of the fight: nearer, it is back before the fight is over.
const minFlight = 3

// blowAwayFlight is how many tiles a staff of blowing away sends the
// monster m next to the player flying (Game.blowAway): 0 when it is
// against a wall or another monster.
func blowAwayFlight(g *Game, m *Monster) int {
	d := m.Pos.Sub(g.Player)
	p := m.Pos
	for n := range blowAwayTiles {
		next := p.Add(d)
		if !g.clearFrom(p, d) || !g.Level.At(next).Walkable() || g.occupied(next) {
			return n
		}
		p = next
	}
	return blowAwayTiles
}

// stepBack returns the direction of a step back into a corridor, where
// the enemies ms next to the player can come at it only one at a time
// (the articles on 浜辺の魔洞, shiren2424: two enemies next to you in a
// room, step back to make it one on one): a corridor tile it can step
// to, with at most two ways on, next to at most one of ms.
func (b *Bot) stepBack(g *Game, ms []*Monster) (string, bool) {
	for _, name := range clockwise {
		d := Directions[name]
		p := g.Player.Add(d)
		if !g.canStep(d) || !g.Level.At(p).Walkable() || g.MonsterAt(p) != nil || g.Level.RoomAt(p) >= 0 {
			continue
		}
		ways := 0
		for _, e := range Directions {
			if q := p.Add(e); g.Level.At(q).Walkable() && g.clearFrom(p, e) {
				ways++
			}
		}
		// (Not one aslant past a corner: it cannot strike there, the
		// mouth of a tunnel dug, Shougo 2026-12-07.)
		near := 0
		for _, m := range ms {
			if chebyshev(m.Pos, p) == 1 && g.clearFrom(m.Pos, p.Sub(m.Pos)) {
				near++
			}
		}
		if ways <= 2 && near <= 1 {
			return name, true
		}
	}
	return "", false
}

// unknownCharges are the charges the bot counts on in a staff whose
// charges it does not know.
const unknownCharges = 3

// itemCost returns what using it (one of kinds, as the player knows)
// costs the bot: the mean price of the kinds, for a staff a wave of it
// (the last one costs the whole staff), lower the more of the kind it
// carries, and lower the fewer floors are left to need it (the article
// "原始に続く穴 安定攻略への道": keep what the floors ahead need; an item
// left at the bottom is worth nothing).
func (b *Bot) itemCost(g *Game, it *Item, kinds []*ItemDef) float64 {
	cost := b.meanPrice(g, kinds)
	if it.Def.Category == CategoryStaff {
		charges := unknownCharges
		if it.Known {
			charges = it.Charges
		}
		cost /= float64(max(charges, 1))
	} else {
		n := 0
		for _, o := range g.Inventory {
			if !o.ForSale && o.Def == it.Def {
				n++
			}
		}
		cost *= 2 / float64(n+1)
	}
	if len(g.Inventory) >= g.Dungeon.Rules.Capacity {
		// With no room left, what it carries keeps the next find out:
		// using it is cheaper.
		cost /= 2
	}
	d := g.Dungeon.Floors
	return cost * (0.25 + 0.75*float64(d-g.Depth)/float64(max(d-1, 1)))
}

// swarm is how many enemies coming at the player make a fight to answer
// before they are next to it (a monster house awake).
const swarm = 3

// leaveCost is what leaving a floor at once costs the careful bot, as the
// price of an item: what it would have found there.
const leaveCost = 100

// botAnswer is an answer to a danger: its cost, the chance of dying after
// it, and how: the item and its command (none: walking to the stairs, or
// a command "move <direction>": a step), at the target.
type botAnswer struct {
	cost, chance float64
	item         *Item
	command      string
	target       *Monster
	// fuel is what goes in a pot of healing.
	fuel *Item
	// unsure says the bot does not know what the item is: such answers
	// are the last resort.
	unsure bool
	// dir is the way to face first, for a staff that sends no bolt at a
	// monster (飛びつき).
	dir string
}

// remembers says whether the bot knows the kind def: identified, or
// forgotten since (物忘れ). The message that it is forgotten tells its fake
// name, which stays the same: a player remembers it, or reads it again.
func remembers(g *Game, def *ItemDef) bool { return g.identified[def.ID] || g.forgotten[def.ID] }

// mayBe returns the kinds it may be, as the player knows: its kind when
// it remembers it, else the kinds of its category not identified yet (of its
// price, once the player saw it in a shop: the catalog, catalog.go).
func (b *Bot) mayBe(g *Game, it *Item) []*ItemDef {
	if remembers(g, it.Def) {
		return []*ItemDef{it.Def}
	}
	return slices.Collect(g.unknownLike(it))
}

// unknownLike are the kinds an item of a kind not identified may be, as far
// as the player knows: those of its category not identified, of its price
// if a shop showed it.
func (g *Game) unknownLike(it *Item) iter.Seq[*ItemDef] {
	return func(yield func(*ItemDef) bool) {
		priced := g.priced[it.Def.ID]
		for _, def := range g.Dungeon.Items {
			if def.Category == it.Def.Category && !remembers(g, def) && (!priced || def.Price == it.Def.Price) && !yield(def) {
				return
			}
		}
	}
}

// kindsOf is mayBe counted, up to 2, with the first kind: whether it is
// known, or may be several (known and unsure ask it at every choice; a
// list is not needed).
func (b *Bot) kindsOf(g *Game, it *Item) (*ItemDef, int) {
	if !b.deciding {
		return workOutKinds(g, it)
	}
	if k, ok := b.kinds[it.Def]; ok {
		return k.first, k.n
	}
	first, n := workOutKinds(g, it)
	b.kinds[it.Def] = kindCount{first, n}
	return first, n
}

// kindCount is what kindsOf returns.
type kindCount struct {
	first *ItemDef
	n     int
}

// workOutKinds is kindsOf, worked out: it depends on the kind of it only.
func workOutKinds(g *Game, it *Item) (*ItemDef, int) {
	if remembers(g, it.Def) {
		return it.Def, 1
	}
	var first *ItemDef
	n := 0
	for def := range g.unknownLike(it) {
		if n == 0 {
			first = def
		}
		if n++; n == 2 {
			break
		}
	}
	return first, n
}

// meanPrice returns the mean price of kinds (meanOf), as the bot values them: a
// healing grass by how much of the max HP it heals (kindPrice).
func (b *Bot) meanPrice(g *Game, kinds []*ItemDef) float64 {
	return meanOf(g, kinds, func(def *ItemDef) float64 { return b.kindPrice(g, def) })
}

// canSettle says whether a scroll of 聖域 put down at the feet of the
// player stays there: nothing lies there, no stairs, no water (it
// sinks), not in a shop (it is for sale there).
func canSettle(g *Game) bool {
	_, ok := g.ItemAt(g.Player)
	return !ok && !g.stairsAt(g.Player) && g.Level.At(g.Player).Walkable() && !g.inShop(g.Player)
}

// struck are the enemies that attacked the player lately, seen or
// not, in the rock too (Shougo 2026-12-07, the deaths of the deep cave
// the bots did not reckon: an eagle swooping from the dark, a ghost of
// 冥 striking from the wall, the bot resting under their blows): the
// messages tell a player so. Of the danger they make, the bots reckon
// from where they are.
func struck(g *Game) []*Monster {
	var ms []*Monster
	for _, m := range g.Monsters {
		// (Within 2 turns: a slow one attacks every other.)
		if m.hostile() && m.struckOn > 0 && g.Turn+1-m.struckOn <= 2 {
			ms = append(ms, m)
		}
	}
	return ms
}

// commandFight is the command of the answer that fights on, a grass of
// 復活 carried (reviveAnswers).
const commandFight = "fight"

// reviveAnswers counts a grass of 復活 the player carries, known, in the
// answers to a danger and in the chance of dying fighting (fight): the
// player falls, gets up with its max HP and fights on, dying again at
// the chance of that fight (Shougo 2026-12-14: the bots reckoned a fight
// with one as if they had none). Each answer, fighting on too, costs the
// grass by the chance the player falls (it is used up then): an answer
// enough is still taken before the grass. It returns the answers, with
// fighting on, and the chance of dying fighting.
func (b *Bot) reviveAnswers(g *Game, ms []*Monster, answers []botAnswer, fight float64) ([]botAnswer, float64) {
	if _, ok := g.rule(ChallengeNoRevival); ok {
		return answers, fight
	}
	grass := carried(g, func(it *Item) bool {
		return !it.ForSale && it.Def.Category == CategoryGrass && b.known(g, it, EffectRevive)
	})
	if grass == nil {
		return answers, fight
	}
	again := fightDeath(g, ms, g.MaxHP, 0)
	price := b.itemCost(g, grass, []*ItemDef{grass.Def})
	for i := range answers {
		a := &answers[i]
		if a.item == grass {
			continue
		}
		a.cost += a.chance * price
		a.chance *= again
	}
	answers = append(answers, botAnswer{cost: fight * price, chance: fight * again, command: commandFight})
	return answers, fight * again
}

// healFight returns the chance of dying fighting on, fight, lowered by
// the known healing it carries, drunk along the way: the HP they heal on
// top of its HP, a turn each (the enemies attack the while). A player
// fights on and drinks when low (hopelessHeal drinks the best below half
// HP, fighting on); the reckoning without them saw every answer as
// deadly, and the bot spent its turns on what did nothing to the fight,
// where Claude fought one enemy at a time and drank its grasses (45F of
// far 50F, 2026-12-14; Shougo: count them).
func (b *Bot) healFight(g *Game, ms []*Monster, answers []botAnswer, fight float64) float64 {
	hp, n := 0, 0
	seen := map[*Item]bool{}
	for _, a := range answers {
		if a.unsure || a.item == nil || seen[a.item] {
			continue
		}
		switch {
		case a.fuel != nil && a.item.Def.Effect == EffectHealPot:
			hp += g.MaxHP / 2
		case a.command == commandDrink && a.item.Def.Effect == EffectHeal:
			hp += a.item.Def.Strength
		default:
			continue
		}
		seen[a.item] = true
		n++
	}
	if n == 0 {
		return fight
	}
	return min(fight, fightDeath(g, ms, g.HP+hp, n))
}

// idleHP is the HP at which a turn spent doing nothing in the fight
// leaves the chance of dying about even: the answers told apart there,
// where every one of them is hopeless at the HP of the player.
// 0 when even 4 times the max HP leaves it worse (the reckoning is as
// long as the HP: a bigger one was the most of the time of the runs).
func idleHP(g *Game, ms []*Monster) int {
	foes := fightFoes(g, ms, 1)
	if foes == nil {
		return max(g.HP, 1)
	}
	// The blows do not depend on the HP: the chance of dying with h is
	// that of taking h or more in the whole fight, and one reckoning at
	// the most HP gives it for all (the HP left there, top down, is the
	// damage taken), not one at each HP tried (a fifth of the time of
	// the runs, 2026-12-21).
	// (Tried at the HP, then twice as much, up to 4 times the max HP.)
	limit := 4 * g.MaxHP
	if g.HP > limit {
		return 0
	}
	for top := max(g.HP, 1); ; top = min(top*2, limit) {
		alive := workOutAlive(g, top, foes)
		// below: the chance of taking less than h.
		below := 0.0
		for h := 1; h <= top; h++ {
			below += alive[top-h+1]
			if h >= max(g.HP, 1) && 1-below <= 0.5 {
				return h
			}
		}
		if top >= limit {
			return 0
		}
	}
}

// dropIdle takes out of answers, every one hopeless (fighting on too),
// the known ones that do nothing to the fight but cost a turn (a scroll
// of 千里眼 read with four enemies round it: the bot read it, then threw
// its food, and died, where Claude fought on and lived, 45F of far 50F,
// 2026-12-14). At the HP where such a turn leaves an even chance
// (idleHP), an answer that does no better than the turn idle does
// nothing.
func (b *Bot) dropIdle(g *Game, near, ms []*Monster, answers []botAnswer) []botAnswer {
	if !slices.ContainsFunc(answers, func(a botAnswer) bool { return a.item != nil && !a.unsure }) {
		return answers
	}
	hp := idleHP(g, ms)
	if hp == 0 {
		return answers
	}
	var idle float64
	var again []botAnswer
	asIf(&g.MaxHP, g.MaxHP+hp, func() float64 {
		return asIf(&g.HP, hp, func() float64 {
			idle = fightDeath(g, ms, g.HP, 1)
			again = b.answers(g, near, ms)
			return 0
		})
	})
	key := func(a botAnswer) [4]any { return [4]any{a.item, a.command, a.target, a.fuel} }
	chance := map[[4]any]float64{}
	for _, a := range again {
		chance[key(a)] = a.chance
	}
	return slices.DeleteFunc(answers, func(a botAnswer) bool {
		c, ok := chance[key(a)]
		return a.item != nil && !a.unsure && ok && c >= idle-minLower
	})
}
