package rogue

import (
	"cmp"
	"slices"
)

// The abilities of an ally (Shougo 2026-12-21: an ally uses its special
// actions too, unless they do nothing to an enemy). It turns them on the
// enemies, as an enemy turns them on the player: from afar along a line
// with nothing in between (no friend hit on the way), next to one instead
// of a blow, or on its blows. What only takes from the player (steals,
// curses, rusts, makes it hungry or forget, ...) does nothing to an
// enemy, and an ally does not do it; nor does it hide traps, which the
// player would walk on.

// allyFoes returns the enemies the ally m may turn an ability on from
// afar: hostile, awake (it lets the sleeping ones sleep, as allyTarget),
// not next to it; the nearest first.
func (g *Game) allyFoes(m *Monster) []*Monster {
	var fs []*Monster
	for _, f := range g.Monsters {
		if f.hostile() && !f.Dozing && chebyshev(f.Pos, m.Pos) > 1 {
			fs = append(fs, f)
		}
	}
	slices.SortStableFunc(fs, func(a, b *Monster) int {
		return cmp.Compare(chebyshev(a.Pos, m.Pos), chebyshev(b.Pos, m.Pos))
	})
	return fs
}

// allyLine returns the direction from the ally m to the enemy f, if f is
// on one of its lines within reach with no creature in between: what it
// sends that way hits no friend first.
func (g *Game) allyLine(m, f *Monster, reach int) (Point, bool) {
	return g.clearLine(m.Pos, f.Pos, reach)
}

// clearLine returns the direction from a to b, if b is on one of the lines
// of a within reach with no creature in between.
func (g *Game) clearLine(a, b Point, reach int) (Point, bool) {
	d, n, ok := g.lineTo(a, b, reach)
	if !ok {
		return Point{}, false
	}
	p := a
	for range n - 1 {
		if p = p.Add(d); g.occupied(p) {
			return Point{}, false
		}
	}
	return d, true
}

// allyReach is the ally m using an ability that reaches an enemy from
// afar, in the order an enemy tries them (reachAbility). It says whether
// it did.
func (g *Game) allyReach(m *Monster) bool {
	foes := g.allyFoes(m)
	if len(foes) == 0 {
		return false
	}
	for _, f := range foes {
		if g.allyLongHit(m, f) || g.allySwoop(m, f) {
			return true
		}
	}
	if g.allyBlink(m, foes) {
		return true
	}
	if a, ok := m.ability(AbilityCharge); ok && g.allyCharge(m, a, foes) {
		return true
	}
	if a, ok := m.ability(AbilityPull); ok && g.allyPull(m, a, foes) {
		return true
	}
	for _, kind := range []AbilityName{AbilityFrost, AbilityVenom, AbilityBreath} {
		if a, ok := m.ability(kind); ok && g.allyBreathe(m, a, kind, foes) {
			return true
		}
	}
	if a, ok := m.ability(AbilityShoot); ok && g.allyShoot(m, a, foes) {
		return true
	}
	if a, ok := m.ability(AbilityThrow); ok && g.allyThrow(m, a, foes) {
		return true
	}
	if a, ok := m.ability(AbilityAfflict); ok && a.Values[1] >= 1 {
		for _, f := range foes {
			if g.allyAfflictReaches(m, f, a) && g.allyAfflict(m, f, a) {
				return true
			}
		}
	}
	if a, ok := m.ability(AbilityWeb); ok && g.allyWeb(m, a, foes) {
		return true
	}
	if a, ok := m.ability(AbilityMagic); ok && g.allyCast(m, a, foes) {
		return true
	}
	return false
}

// helpBolts are the bolts that help the one they take: an ally waves
// them now and then at a friend instead of an enemy (Shougo 2026-12-21).
// レベル+1 gives a friend EXP (levelUpShare), not a rank. 透明 is never
// waved in a shop (an unseen player could not talk with the shopkeeper).
var helpBolts = []MagicEffect{MagicHaste, MagicHeal, MagicUnhurt, MagicRage, MagicLevelUp, MagicInvisible}

// unhurtsPerFloor and levelUpsPerFloor are how many times a floor an ally
// waves 無敵 and レベル+1 at a friend (Shougo 2026-12-21: limited a
// floor).
const (
	unhurtsPerFloor  = 1
	levelUpsPerFloor = 1
	// unseensPerFloor is how many times a floor an ally waves 透明.
	unseensPerFloor = 1
)

// levelUpShare is the share (%) of the EXP from its level to the next a
// friend gains from a bolt of レベル+1 of an ally (Shougo 2026-12-21: a
// third).
const levelUpShare = 33

// floorCount counts something done on a floor.
type floorCount struct{ floor, n int }

// on returns the count on the floor depth (0 on another).
func (c floorCount) on(depth int) int {
	if c.floor != depth {
		return 0
	}
	return c.n
}

// add counts one more on the floor depth.
func (c *floorCount) add(depth int) {
	if c.floor != depth {
		c.floor, c.n = depth, 0
	}
	c.n++
}

// helpShare is how rarely, of the chance of its staff, an ally waves a bolt
// that helps at a friend: one in so many (now and then).
const helpShare = 5

// allyHelp is the ally m waving a bolt of its staff (AbilityMagic) that
// helps (helpBolts) at the player or another ally in its room, on its
// line with no one in between, now and then (helpShare): healing one
// hurt, giving one EXP (levelUpShare, levelUpsPerFloor), or making one
// faster, unhurt (unhurtsPerFloor), enraged or unseen (unseensPerFloor,
// not in a shop) while an awake enemy is in the room. It says whether it did.
func (g *Game) allyHelp(m *Monster) bool {
	a, ok := m.ability(AbilityMagic)
	if !ok {
		return false
	}
	room := g.Level.RoomAt(m.Pos)
	if room < 0 {
		return false
	}
	fight := slices.ContainsFunc(g.Monsters, func(f *Monster) bool {
		return f.hostile() && !f.Dozing && g.Level.RoomAt(f.Pos) == room
	})
	type friend struct {
		pos Point
		f   *Monster // nil: the player
	}
	friends := []friend{{pos: g.Player}}
	for _, f := range g.Monsters {
		if f != m && f.Ally {
			friends = append(friends, friend{f.Pos, f})
		}
	}
	for _, fr := range friends {
		if g.Level.RoomAt(fr.pos) != room {
			continue
		}
		d, ok := g.clearLine(m.Pos, fr.pos, a.Values[0])
		if !ok {
			continue
		}
		var es []MagicEffect
		for _, e := range a.Effects {
			if e == MagicUnhurt && m.unhurts.on(g.Depth) >= unhurtsPerFloor ||
				e == MagicLevelUp && m.levelUps.on(g.Depth) >= levelUpsPerFloor ||
				e == MagicInvisible && (g.inShop(m.Pos) || m.unseens.on(g.Depth) >= unseensPerFloor) {
				continue
			}
			if slices.Contains(helpBolts, e) && g.helps(fr.f, e, fight) {
				es = append(es, e)
			}
		}
		if len(es) == 0 {
			continue
		}
		if g.rng.IntN(100*helpShare) >= a.Values[1] {
			return false
		}
		e := es[g.rng.IntN(len(es))]
		g.sayf("%sは杖を振った！", m.called())
		switch {
		case e == MagicUnhurt:
			m.unhurts.add(g.Depth)
		case e == MagicInvisible:
			m.unseens.add(g.Depth)
		case e == MagicLevelUp:
			m.levelUps.add(g.Depth)
			g.levelUpBolt(fr.f)
			return true
		}
		if fr.f == nil {
			g.magicOnPlayer(e, d, m)
		} else {
			g.magicOn(fr.f, e, d, m)
		}
		return true
	}
	return false
}

// helps says whether the bolt e (of helpBolts) helps f (nil: the player)
// now: healing one hurt; the others in a fight (an awake enemy in the
// room), on one not so already.
func (g *Game) helps(f *Monster, e MagicEffect, fight bool) bool {
	switch e {
	case MagicHeal:
		if f == nil {
			return g.HP < g.MaxHP
		}
		return f.HP < f.MaxHP
	case MagicLevelUp:
		if f == nil {
			return g.prayerEXP(levelUpShare) > 0
		}
		return f.Level-1 < len(g.Dungeon.Growth[f.Def.Growth])
	}
	if !fight {
		return false
	}
	s := &g.States
	if f != nil {
		s = &f.States
	}
	switch e {
	case MagicHaste:
		if f != nil {
			return f.Speed.faster() != f.Speed
		}
		return s.Hasted == 0
	case MagicUnhurt:
		return s.Unhurt == 0
	case MagicRage:
		return s.Rage == 0
	case MagicInvisible:
		if f == nil {
			return s.Unseen == 0 && !g.inShop(g.Player)
		}
		return !s.Invisible && !g.inShop(f.Pos)
	}
	return false
}

// allyLongHit is the ally m that hits from two tiles away (AbilityLong)
// hitting the enemy f there.
func (g *Game) allyLongHit(m, f *Monster) bool {
	if _, ok := m.ability(AbilityLong); !ok {
		return false
	}
	if _, ok := g.allyLine(m, f, 2); !ok || chebyshev(m.Pos, f.Pos) != 2 {
		return false
	}
	g.hitMonster(m, f)
	return true
}

// allySwoop is the ally m that moves as a knight (AbilityKnight) swooping
// on the enemy f a knight's move away, defense aside.
func (g *Game) allySwoop(m, f *Monster) bool {
	a, ok := m.ability(AbilityKnight)
	if !ok || !slices.Contains(knightMoves, f.Pos.Sub(m.Pos)) {
		return false
	}
	g.allySay(m, f, "%sが%sに舞い降りた！", m.called(), f.called())
	g.allyHurt(m, f, a.Values[0])
	return true
}

// allyBlink is the ally m that blinks (AbilityBlink) appearing next to the
// nearest enemy it sees, by its chance; not one told to wait.
func (g *Game) allyBlink(m *Monster, foes []*Monster) bool {
	a, ok := m.ability(AbilityBlink)
	if !ok || g.scented(EffectIncenseGravity) || m.order() == OrderWait {
		return false
	}
	for _, f := range foes {
		if !g.sees(m.Pos, f.Pos) {
			continue
		}
		var free []Point
		for _, d := range around {
			p := f.Pos.Add(d)
			if g.Level.At(p).Walkable() && !g.occupied(p) && g.clearFrom(f.Pos, d) {
				free = append(free, p)
			}
		}
		if len(free) == 0 || g.rng.IntN(100) >= a.Values[0] {
			return false
		}
		m.Pos = free[g.rng.IntN(len(free))]
		g.allySay(m, f, "%sが%sの目の前に現れた！", m.called(), f.called())
		return true
	}
	return false
}

// allyCharge is the ally m rushing along its line to an enemy (AbilityCharge),
// hurting it and blowing it away, as charge.
func (g *Game) allyCharge(m *Monster, a Ability, foes []*Monster) bool {
	if g.fogged() {
		return false
	}
	for _, f := range foes {
		d, ok := g.allyLine(m, f, a.Values[0])
		if !ok {
			continue
		}
		clear := true
		for p := m.Pos.Add(d); p != f.Pos; p = p.Add(d) {
			if !g.passable(m, p) {
				clear = false
				break
			}
		}
		if !clear {
			continue
		}
		from := m.Pos
		for next := m.Pos.Add(d); next != f.Pos; next = m.Pos.Add(d) {
			m.Pos = next
		}
		g.allySay(m, f, "%sが%sに突進した！", m.called(), f.called())
		g.showMove(m, from, m.Pos)
		if g.allyHurt(m, f, a.Values[1]) {
			g.allySay(m, f, "%sは吹き飛ばされた。", f.called())
			g.fling(f, d, false)
		}
		return true
	}
	return false
}

// allyPull is the ally m pulling an enemy next to it (AbilityPull), as
// pull: along its line, or from anywhere in its room; then it hits it,
// if its ability says so.
func (g *Game) allyPull(m *Monster, a Ability, foes []*Monster) bool {
	if g.fogged() {
		return false
	}
	reach, chance, hit := a.Values[0], a.Values[1], a.Values[2] == 1
	for _, f := range foes {
		if f.still() || f.Keeper {
			continue
		}
		to, ok := Point{}, false
		if reach == 0 {
			i := g.Level.RoomAt(m.Pos)
			if i < 0 || i != g.Level.RoomAt(f.Pos) {
				continue
			}
			best := -1
			for _, d := range around {
				p := m.Pos.Add(d)
				if !g.Level.At(p).Walkable() || g.occupied(p) || !g.clearFrom(m.Pos, d) {
					continue
				}
				if n := chebyshev(p, f.Pos); best < 0 || n < best {
					to, best, ok = p, n, true
				}
			}
		} else if d, line := g.allyLine(m, f, reach); line {
			to, ok = m.Pos.Add(d), true
		}
		if !ok {
			continue
		}
		if g.rng.IntN(100) >= chance {
			return false
		}
		g.allySay(m, f, "%sは%sを引き寄せた！", m.called(), f.called())
		g.showMove(f, f.Pos, to)
		f.Pos = to
		g.washedAway(f)
		if hit && chebyshev(m.Pos, f.Pos) == 1 {
			g.hitMonster(m, f)
		}
		return true
	}
	return false
}

// allyBreathe is the ally m breathing the breath kind (AbilityBreath,
// AbilityFrost or AbilityVenom) on an enemy, by the reach of its ability
// as breatheAt; it waits as long after.
func (g *Game) allyBreathe(m *Monster, a Ability, kind AbilityName, foes []*Monster) bool {
	if m.breathWait > 0 {
		m.breathWait--
		return false
	}
	for _, f := range foes {
		dist := chebyshev(m.Pos, f.Pos)
		room := g.Level.RoomAt(m.Pos)
		sameRoom := room >= 0 && room == g.Level.RoomAt(f.Pos)
		_, onLine := g.allyLine(m, f, maxReach)
		switch reach := a.Values[0]; {
		case reach == 0:
			if !onLine || !g.sees(m.Pos, f.Pos) {
				continue
			}
		case reach == 1:
			if !sameRoom {
				continue
			}
		case reach < breathFloor:
			if dist > reach {
				continue
			}
		}
		if kind != AbilityBreath && g.harm(f, a.Values[2]) == 0 {
			continue
		}
		if g.rng.IntN(100) >= a.Values[1] {
			return false
		}
		m.breathWait = dist / 2
		if sameRoom && onLine {
			m.breathWait = 0
		}
		g.showTrace(breathFx[kind], m, m.Pos, f.Pos)
		switch kind {
		case AbilityFrost:
			g.allySay(m, f, "%sは%sに冷気を吐いた！", m.called(), f.called())
			if g.allyHurt(m, f, a.Values[2]) {
				g.allyState(f, MagicSlow, 0)
			}
		case AbilityVenom:
			g.allySay(m, f, "%sは%sに毒の息を吐いた！", m.called(), f.called())
			if g.allyHurt(m, f, a.Values[2]) {
				g.weakenAttack(f, a.Values[3])
			}
		default:
			g.allySay(m, f, "%sは%sに炎を吐いた！", m.called(), f.called())
			g.burnMonster(f, a.Values[2])
		}
		return true
	}
	return false
}

// allyShoot is the ally m shooting its arrow (AbilityShoot) at an enemy
// on its line that it sees, as shootAt; not when a friend stands where a
// piercing arrow, or one that misses, would fly on to.
func (g *Game) allyShoot(m *Monster, a Ability, foes []*Monster) bool {
	for _, f := range foes {
		if _, burns := f.ability(AbilityBurn); burns || !g.sees(m.Pos, f.Pos) {
			continue
		}
		d, ok := g.allyLine(m, f, a.Values[0])
		if !ok || g.friendBeyond(m.Pos, d) {
			continue
		}
		if g.rng.IntN(100) >= a.Values[1] {
			return false
		}
		def := g.Dungeon.Item(a.Item)
		ar := arrow{from: m, def: def, attack: m.Attack/2 + def.Strength, pierce: a.Values[3] == 1}
		if g.sees(g.Player, m.Pos) && !g.sees(g.Player, f.Pos) {
			// (No word of how it went: the player does not see.)
			g.sayf("%sは見えない所の敵へ%sを撃った！", m.called(), def.Name)
		} else {
			g.allySay(m, f, "%sは%sを撃った！", m.called(), def.Name)
		}
		p, last := m.Pos, m.Pos
		for range throwRange {
			if !g.clearFrom(p, d) || !g.Level.At(p.Add(d)).Open() {
				break
			}
			p = p.Add(d)
			o := g.MonsterAt(p)
			if o == nil || !o.hostile() {
				continue
			}
			g.showTrace(fxArrow, m, last, p)
			last = p
			if g.arrowAt(ar, o) {
				return true
			}
		}
		g.showTrace(fxArrow, m, last, p)
		if !ar.pierce {
			g.land(&Item{Def: def, Glyph: def.Glyph, Count: 1}, p)
		}
		return true
	}
	return false
}

// friendBeyond says whether the player or an ally stands on the line from
// p by d, within throwRange.
func (g *Game) friendBeyond(p, d Point) bool {
	for range throwRange {
		if !g.clearFrom(p, d) || !g.Level.At(p.Add(d)).Open() {
			return false
		}
		p = p.Add(d)
		if p == g.Player {
			return true
		}
		if o := g.MonsterAt(p); o != nil && o.Ally {
			return true
		}
	}
	return false
}

// allyThrow is the ally m throwing the item it stands on (AbilityThrow) at
// an enemy on its line, by its chance, as throwAt: only what hurts it (an
// arrow, a grass of fire, money, any other thing but a grass or a pot,
// which would help it or break). It does not go for the items it sees
// (the player's to pick up).
func (g *Game) allyThrow(m *Monster, a Ability, foes []*Monster) bool {
	it, ok := g.ItemAt(m.Pos)
	if !ok || it.ForSale || it.Mimic != nil || it.Def.Category == CategoryPot ||
		it.Def.Category == CategoryGrass && (it.Def.Effect != EffectFire || it.Cursed) {
		return false
	}
	for _, f := range foes {
		if _, burns := f.ability(AbilityBurn); burns || !g.sees(m.Pos, f.Pos) {
			continue
		}
		d, ok := g.allyLine(m, f, a.Values[0])
		if !ok {
			continue
		}
		if g.rng.IntN(100) >= a.Values[1] {
			return false
		}
		g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == it })
		g.allySay(m, f, "%sは%sを%sに投げつけた！", m.called(), g.Name(it), f.called())
		g.showTrace(fxArrow, m, m.Pos, f.Pos)
		if !hits(g.rng, g.Dungeon.Rules.MonsterThrowRate) {
			g.sayf("%sは当たらなかった。", g.Name(it))
			p := f.Pos
			if next := p.Add(d); g.Level.At(next).Open() && g.clearFrom(p, d) {
				p = next
			}
			g.landThrown(it, p)
			return true
		}
		r := g.Dungeon.Rules
		switch it.Def.Category {
		case CategoryArrow:
			g.allyHurt(m, f, damage(g.rng, m.Attack/2+it.Def.Strength, f.Defense, r))
		case CategoryGrass:
			g.identify(it)
			g.burnMonster(f, g.fireDamage(it.Def.Strength, false))
		case CategoryMoney:
			g.allyHurt(m, f, max(it.Amount/r.GoldThrow, 1))
			g.landThrown(it, f.Pos)
		default:
			g.allyHurt(m, f, between(g.rng, 1, 2))
			g.landThrown(it, f.Pos)
		}
		return true
	}
	return false
}

// allyCast is the ally m waving its staff (AbilityMagic) at an enemy on its
// line that it sees, by its chance: a bolt of one of its effects that
// harms the enemy (allyBolts), at random.
func (g *Game) allyCast(m *Monster, a Ability, foes []*Monster) bool {
	for _, f := range foes {
		if magicProof(f) || !g.sees(m.Pos, f.Pos) {
			continue
		}
		d, ok := g.allyLine(m, f, a.Values[0])
		if !ok {
			continue
		}
		es := g.allyBolts(a.Effects, f)
		if len(es) == 0 {
			continue
		}
		if g.rng.IntN(100) >= a.Values[1] {
			return false
		}
		g.allySay(m, f, "%sは杖を振った！", m.called())
		g.showTrace(fxMagic, m, m.Pos, f.Pos)
		g.magicOn(f, es[g.rng.IntN(len(es))], d, m)
		return true
	}
	return false
}

// allyBolts returns the effects of es that harm the enemy f: not those
// that help it (faster, healed, ranked up, unhurt, enraged, unseen), nor
// those that would do nothing to it now.
func (g *Game) allyBolts(es []MagicEffect, f *Monster) []MagicEffect {
	var out []MagicEffect
	for _, e := range es {
		switch e {
		case MagicHaste, MagicHeal, MagicLevelUp, MagicUnhurt, MagicRage, MagicInvisible, MagicRevive:
			continue
		case MagicWarp, MagicBlow, MagicPull:
			if f.Keeper || f.still() || e == MagicWarp && g.scented(EffectIncenseGravity) {
				continue
			}
		case MagicLevel1, MagicLevel3:
			if g.Dungeon.prevRank(f.Def) == nil {
				continue
			}
		case MagicSeal:
			if f.Sealed {
				continue
			}
		case MagicConfuse, MagicSlow, MagicSleep, MagicBlind:
			if g.inState(f, e) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// inState says whether the monster f is in the state of e already (a bolt
// of it would do nothing).
func (g *Game) inState(f *Monster, e MagicEffect) bool {
	switch e {
	case MagicConfuse:
		return f.Confused > 0
	case MagicSlow:
		return f.Slowed > 0
	case MagicSleep:
		return f.Asleep > 0
	case MagicBlind:
		return f.Blind > 0
	case MagicSeal:
		return f.Sealed
	}
	return false
}

// allyAfflictReaches says whether the ally m reaches the enemy f with its
// state (AbilityAfflict), as afflictReaches.
func (g *Game) allyAfflictReaches(m, f *Monster, a Ability) bool {
	d := chebyshev(m.Pos, f.Pos)
	if d == 1 {
		return true
	}
	s := a.Values[1]
	if s == 0 || s >= 2 && d > s {
		return false
	}
	return g.sees(m.Pos, f.Pos)
}

// afflictEffects are the states of AbilityAfflict as bolts, on a monster:
// blind, asleep, confused, (weakened: weakenFoe), a sealed mouth (its
// abilities sealed); a cracked bracelet does nothing to it.
var afflictEffects = map[int]MagicEffect{afflictBlind: MagicBlind, afflictSleep: MagicSleep, afflictConfuse: MagicConfuse, afflictMute: MagicSeal}

// allyAfflict is the ally m bringing its state (AbilityAfflict) to the
// enemy f, by its chance, unless it would do nothing to it. It says
// whether it did.
func (g *Game) allyAfflict(m, f *Monster, a Ability) bool {
	kind := a.Values[2]
	e, isState := afflictEffects[kind]
	if kind != afflictWeaken && (!isState || g.inState(f, e)) {
		return false
	}
	if g.rng.IntN(100) >= a.Values[0] {
		return false
	}
	f.Dozing = false
	g.allySay(m, f, "%sは%sに力を向けた！", m.called(), f.called())
	if kind == afflictWeaken {
		g.weakenFoe(f)
		return true
	}
	g.allyState(f, e, a.Values[3])
	return true
}

// allyState brings the state e on the enemy f, for turns (0: the turns of
// the state), and says so.
func (g *Game) allyState(f *Monster, e MagicEffect, turns int) {
	if g.inState(f, e) {
		return
	}
	f.States.take(e, false)
	if turns > 0 {
		switch e {
		case MagicBlind:
			f.Blind = turns
		case MagicSleep:
			f.Asleep = turns
		case MagicConfuse:
			f.Confused = turns
		}
	}
	if g.sees(g.Player, f.Pos) {
		g.sayf(stateTexts[e].monster, f.called())
	}
}

// weakenFoe lowers the attack or the defense of the enemy f by weakShare,
// at random, for good (a monster has no turns of weakness).
func (g *Game) weakenFoe(f *Monster) {
	if g.rng.IntN(2) == 0 {
		f.scaleAttack(100-int(100*weakShare), 100)
		if g.sees(g.Player, f.Pos) {
			g.sayf("%sの攻撃力が下がった！", f.called())
		}
		return
	}
	f.Defense = int(float64(f.Defense) * (1 - weakShare))
	if g.sees(g.Player, f.Pos) {
		g.sayf("%sの防御力が下がった！", f.called())
	}
}

// weakenAttack lowers the attack of the enemy f by n (not under 1): the
// poison of an ally (a blow or a breath; on the player it takes its
// strength).
func (g *Game) weakenAttack(f *Monster, n int) {
	if n <= 0 || f.Attack <= 1 {
		return
	}
	was := f.Attack
	f.Attack = max(f.Attack-n, 1)
	f.poisoned += was - f.Attack
	if g.sees(g.Player, f.Pos) {
		g.sayf("%sは毒で攻撃力が下がった。", f.called())
	}
}

// allyInstead is what the ally m next to the enemy f does instead of a
// blow, by its abilities, as insteadOfBlow: warp it away, bring it its
// state. It says whether it did one.
func (g *Game) allyInstead(m, f *Monster) bool {
	if a, ok := m.ability(AbilityWarp); ok && !f.Keeper && !f.still() && !g.scented(EffectIncenseGravity) &&
		g.rng.IntN(100) < a.Values[0] {
		if p, ok := g.freeTile(); ok {
			g.allySay(m, f, "%sは%sをワープさせた！", m.called(), f.called())
			f.Pos, f.Dozing = p, false
			return true
		}
	}
	if a, ok := m.ability(AbilityAfflict); ok && g.allyAfflict(m, f, a) {
		return true
	}
	return false
}

// allyBlow is what a blow of the ally m that hits the enemy f brings by its
// abilities: its poison lowers f's attack.
func (g *Game) allyBlow(m, f *Monster) {
	if a, ok := m.ability(AbilityPoison); ok && g.rng.IntN(100) < a.Values[0] {
		g.weakenAttack(f, a.Values[1])
	}
}

// allyDrainLevel is the ally m taking ranks from the enemy f instead of a
// blow (AbilityLevelDrain, as levels from the player), by its chance; not
// from one of the lowest rank. It says whether it did.
func (g *Game) allyDrainLevel(m, f *Monster) bool {
	a, ok := m.ability(AbilityLevelDrain)
	if !ok || g.Dungeon.prevRank(f.Def) == nil || g.rng.IntN(100) >= a.Values[0] {
		return false
	}
	name := f.called()
	f.Dozing = false
	for range a.Values[1] {
		g.rankDown(f)
	}
	g.allySay(m, f, "%sは%sの経験を吸い取った！%sは%sになった。", m.called(), name, name, f.called())
	return true
}

// allyHeal is the ally m that heals (AbilityHeal) healing the player or
// another ally that it sees and that is hurt, by its chance, as support:
// the player first. It says whether it did.
func (g *Game) allyHeal(m *Monster) bool {
	a, ok := m.ability(AbilityHeal)
	if !ok {
		return false
	}
	if g.HP < g.MaxHP && g.sees(m.Pos, g.Player) {
		if g.rng.IntN(100) >= a.Values[0] {
			return false
		}
		n := min(a.Values[1], g.MaxHP-g.HP)
		g.HP += n
		g.sayf("%sは主のHPを%d回復した。", m.called(), n)
		return true
	}
	for _, f := range g.Monsters {
		if f == m || !f.Ally || f.HP >= f.MaxHP || !g.sees(m.Pos, f.Pos) {
			continue
		}
		if g.rng.IntN(100) >= a.Values[0] {
			return false
		}
		n := min(a.Values[1], f.MaxHP-f.HP)
		f.HP += n
		g.allySay(m, f, "%sは%sのHPを%d回復した。", m.called(), f.called(), n)
		return true
	}
	return false
}

// allyHurt hurts the enemy f by n, done by the ally m (who defeats it); it
// says whether f still stands.
func (g *Game) allyHurt(m, f *Monster, n int) bool {
	shown := g.sees(g.Player, m.Pos) || g.sees(g.Player, f.Pos)
	f.Dozing = false
	n = g.harm(f, n)
	f.HP -= n
	// (A blow frees it of かなしばり.)
	f.Bound = 0
	if shown {
		g.sayf("%sに%dのダメージ。", f.called(), n)
	}
	if f.HP > 0 {
		g.wounded(f)
		return true
	}
	g.kill(f, m, false, shown)
	return false
}

// allySay says what the ally m does to f, if the player sees either.
func (g *Game) allySay(m, f *Monster, format string, args ...any) {
	if g.sees(g.Player, m.Pos) || g.sees(g.Player, f.Pos) {
		g.sayf(format, args...)
	}
}

// levelUpBolt is a bolt of レベル+1 of an ally taking f (nil: the player):
// it gains levelUpShare % of the EXP from its level to the next.
func (g *Game) levelUpBolt(f *Monster) {
	if f == nil {
		exp := g.prayerEXP(levelUpShare)
		g.EXP += exp
		g.sayf("主は経験値を%d得た。", exp)
		g.levelUps()
		return
	}
	growth := g.Dungeon.Growth[f.Def.Growth]
	from := 0
	if f.Level >= 2 {
		from = growth[f.Level-2].EXP
	}
	exp := max((growth[f.Level-1].EXP-from)*levelUpShare/100, 1)
	if g.sees(g.Player, f.Pos) {
		g.sayf("%sは経験値を%d得た。", f.called(), exp)
	}
	g.allyGains(f, exp)
}

// allyLevelUp is the ally f going up a level (a bolt or a grass of
// レベル+1: しあわせ草 thrown at it): it gains the EXP to its next level,
// not a rank. At the top level nothing happens.
func (g *Game) allyLevelUp(f *Monster) {
	growth := g.Dungeon.Growth[f.Def.Growth]
	if f.Level-1 >= len(growth) {
		if g.sees(g.Player, f.Pos) {
			g.say("しかし何も起こらなかった。")
		}
		return
	}
	g.allyGains(f, growth[f.Level-1].EXP-f.Gained)
}
