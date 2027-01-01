package rogue

import "slices"

// The abilities of the monsters that did nothing on an ally, given a use
// as one (Shougo 2026-12-21: allies of 盗み, ふらふら, 擬態, 分裂, 腐らせる,
// 飢え, 装備外し and 呪い were half of the time with an ally in 仲間の洞窟,
// and did nothing for the player). The chances are those of the
// abilities on the player (the first number of monsters.txt 能力).

// forgetTurns and ruinTurns are how long an enemy struck by an ally of
// 物忘れ loses the player (wandering, fighting the allies it sees: the
// player unseen to it, unseenBy) and one struck by an ally of 荒らし has
// its abilities off (Shougo 2026-12-21: a while).
const (
	forgetTurns = 10
	ruinTurns   = 10
)

// rustShare is how much (%) of its defense an enemy rusted by an ally of
// サビ loses, once; twice as much a metal one (金属).
const rustShare = 20

// packShare is how much (%) more an ally of 群れ hits for each other ally
// next to the enemy it strikes.
const packShare = 25

// burnShare is the share (%) of the damage of a blow an ally of 燃える
// takes that burns the enemy that dealt it (1 at least).
const burnShare = 50

// stealsPerFloor is how many times a floor an ally of 盗み makes an enemy
// drop what it has (Shougo 2026-12-21: limited a floor).
const stealsPerFloor = 1

// stripShare is how much (%) of its attack or defense, for each rank of
// the ally, an enemy stripped by an ally of 装備外し loses (Shougo
// 2026-12-21: more at a higher rank).
const stripShare = 15

// splitShare is the share (%) of the chance of 分裂 that an ally of it
// splits at under a blow of an enemy (Shougo 2026-12-21: a low chance).
const splitShare = 40

// rotSealRank is the lowest rank of an ally of 腐らせる that seals the
// enemy it strikes (Shougo 2026-12-21: ranks 3 and 4 only).
const rotSealRank = 3

// allyBlowTraits is what a blow of the ally m that hits the enemy f, which
// still stands, brings by the abilities above: f drops what it has (盗み),
// its attack or defense falls or it is sealed (腐らせる), it is slowed
// (飢え), stripped (装備外し) or cursed to half its HP (呪い).
func (g *Game) allyBlowTraits(m, f *Monster) {
	if a, ok := m.ability(AbilitySteal); ok {
		g.allySteal(m, f, a)
	}
	if a, ok := m.ability(AbilityRot); ok && g.rng.IntN(100) < a.Values[0] {
		g.allyRot(m, f)
	}
	if a, ok := m.ability(AbilityHunger); ok && !g.inState(f, MagicSlow) && g.rng.IntN(100) < a.Values[0] {
		g.allySay(m, f, "%sは%sの腹を空かせた！", m.called(), f.called())
		g.allyState(f, MagicSlow, 0)
	}
	if a, ok := m.ability(AbilityStrip); ok && !f.stripped && g.rng.IntN(100) < a.Values[0] {
		g.allyStrip(m, f)
	}
	if a, ok := m.ability(AbilityForget); ok && f.lost == 0 && g.rng.IntN(100) < a.Values[0] {
		f.lost = forgetTurns
		g.allySay(m, f, "%sは%sに主を忘れさせた！", m.called(), f.called())
	}
	if a, ok := m.ability(AbilityRuin); ok && f.muted == 0 && g.rng.IntN(100) < a.Values[0] {
		f.muted = ruinTurns
		g.allySay(m, f, "%sは%sの特技を荒らした！", m.called(), f.called())
	}
	if a, ok := m.ability(AbilityRust); ok && !f.rusted && g.rng.IntN(100) < a.Values[0] {
		f.rusted = true
		share := rustShare
		if slices.Contains(f.Def.Attrs, AttrMetal) {
			share *= 2
		}
		f.Defense = f.Defense * (100 - share) / 100
		g.allySay(m, f, "%sは%sを錆びさせた！", m.called(), f.called())
	}
	if a, ok := m.ability(AbilityCurse); ok && !f.hexed && f.HP >= 2 && g.rng.IntN(100) < a.Values[0] {
		f.hexed = true
		f.HP /= 2
		g.allySay(m, f, "%sは%sを呪った！%sのHPが半分になった。", m.called(), f.called(), f.called())
	}
}

// allySteal is the ally m of 盗み (a) making the enemy f it struck drop
// something now: money for a thief of money, else an item of the floor
// (not money); stealsPerFloor times a floor, once an enemy (it drops
// nothing more when defeated).
func (g *Game) allySteal(m, f *Monster, a Ability) {
	if f.robbed || m.steals.on(g.Depth) >= stealsPerFloor || g.rng.IntN(100) >= a.Values[0] {
		return
	}
	m.steals.add(g.Depth)
	g.allySay(m, f, "%sは%sの持ち物を落とさせた！", m.called(), f.called())
	g.robDrop(f, a.Values[1] == stealGold)
}

// robDrop makes the enemy f drop what it carries, once (robbed: it drops
// nothing more when it is defeated): money, or an item of the floor's
// table, not money.
func (g *Game) robDrop(f *Monster, gold bool) {
	f.robbed = true
	if gold {
		g.dropAt(DropMoney, f.Pos)
		return
	}
	d := g.Dungeon
	for range 20 {
		def := d.ItemTable(d.counts(g.Depth).ItemTable).pick(g.rng, d, g.Depth)
		if def != nil && def.Category != CategoryMoney {
			g.land(g.newItemOf(g.rng, def, f.Pos), f.Pos)
			return
		}
	}
}

// allyRot is the ally m of 腐らせる rotting the enemy f: its attack or its
// defense falls (weakenFoe), or, from an ally of rotSealRank or above, it
// may be sealed.
func (g *Game) allyRot(m, f *Monster) {
	if m.Rank >= rotSealRank && !f.Sealed && g.rng.IntN(3) == 0 {
		g.allySay(m, f, "%sは%sを腐らせた！", m.called(), f.called())
		g.allyState(f, MagicSeal, 0)
		return
	}
	g.allySay(m, f, "%sは%sを腐らせた！", m.called(), f.called())
	g.weakenFoe(f)
}

// allyStrip is the ally m of 装備外し stripping the enemy f, once: its
// attack or its defense falls by stripShare % a rank of m.
func (g *Game) allyStrip(m, f *Monster) {
	f.stripped = true
	share := min(stripShare*max(m.Rank, 1), 90)
	g.allySay(m, f, "%sは%sの装備を剥ぎ取った！", m.called(), f.called())
	if g.rng.IntN(2) == 0 {
		f.scaleAttack(100-share, 100)
		g.allySay(m, f, "%sの攻撃力が下がった！", f.called())
		return
	}
	f.Defense = f.Defense * (100 - share) / 100
	g.allySay(m, f, "%sの防御力が下がった！", f.called())
}

// allySplit is the ally m of 分裂, struck by an enemy and still standing
// with 2 HP or more, splitting at a low chance (splitShare of its own),
// with room for one more ally: its HP halves, and another ally with that
// HP appears next to it, which splits no more, takes no orders, goes where
// it likes and ranks up no enemy that defeats it (splitOff).
func (g *Game) allySplit(m *Monster) {
	a, ok := m.ability(AbilitySplit)
	if !ok || m.splitOff || m.HP < 2 || len(g.allies()) >= g.Dungeon.Rules.MaxAllies ||
		g.rng.IntN(100) >= a.Values[0]*splitShare/100 {
		return
	}
	p, ok := g.freeNeighbor(m.Pos)
	if !ok {
		return
	}
	m.HP /= 2
	c := newMonster(m.Def)
	c.Pos, c.HP, c.Spawned, c.Rank, c.Name = p, m.HP, true, m.Rank, m.Name
	c.MaxHP, c.Attack, c.Defense, c.Deep, c.Level, c.poisoned = m.MaxHP, m.Attack, m.Defense, m.Deep, m.Level, m.poisoned
	c.Ally, c.Order, c.splitOff = true, OrderFree, true
	g.Monsters = append(g.Monsters, c)
	if g.sees(g.Player, m.Pos) {
		g.sayf("%sが分裂した！", m.called())
	}
}

// wallAlly says whether m is an ally of ふらふら: an enemy of it wanders,
// an ally goes through rock instead, into it next to an enemy to strike
// from there.
func (m *Monster) wallAlly() bool {
	_, ok := m.ability(AbilityErratic)
	return ok && m.Ally
}

// allyIntoWall is the ally m of ふらふら, out of rock next to an enemy,
// stepping into the rock next to it and to the enemy, straight across
// (Shougo 2026-12-21: it strikes from inside the walls, where the enemies
// that do not go through rock cannot strike it). It says whether it
// stepped.
func (g *Game) allyIntoWall(m *Monster) bool {
	if !m.wallAlly() || !g.Level.At(m.Pos).Walkable() {
		return false
	}
	for _, d := range around {
		f := g.MonsterAt(m.Pos.Add(d))
		if f == nil || !f.hostile() {
			continue
		}
		for _, e := range around {
			p := m.Pos.Add(e)
			if _, ok := g.index(p); !ok || g.Level.At(p).Walkable() || g.Level.At(p) == TileWater || g.occupied(p) || p == g.Player {
				continue
			}
			if s := p.Sub(f.Pos); abs(s.X)+abs(s.Y) == 1 {
				m.Pos = p
				return true
			}
		}
	}
	return false
}

// poses makes the ally m of 擬態 or 透明 one the enemies do not find out,
// as it comes along to a floor or becomes an ally, until it attacks
// (actAlly; Shougo 2026-12-21).
func (m *Monster) poses() {
	_, mimic := m.ability(AbilityMimic)
	_, unseen := m.ability(AbilityInvisible)
	m.posing = mimic || unseen
}

// allyStep is the ally m stepping toward to: through rock for one of ふらふら
// or one in rock (out of it when it may), else as any monster. It says
// whether it moved.
func (g *Game) allyStep(m *Monster, to Point) bool {
	if m.wallAlly() || g.inRock(m) {
		return g.wallStep(m, to)
	}
	return g.stepToward(m, to)
}

// inRock says whether m is inside rock, where only the monsters that go
// through rock strike it.
func (g *Game) inRock(m *Monster) bool {
	return !g.Level.At(m.Pos).Walkable() && g.Level.At(m.Pos) != TileWater
}

// goesThroughRock says whether m strikes into rock: one that goes through
// it (壁抜け), or an ally of ふらふら.
func (m *Monster) goesThroughRock() bool {
	_, ok := m.ability(AbilityWalls)
	return ok || m.wallAlly()
}

// strikesAt says whether the blows of m reach the monster f where it is:
// one in rock only if m goes through rock itself, whoever strikes whom
// (an ally in rock Shougo 2026-12-21, an enemy there 2026-12-25; for the
// player, reachesRock).
func (g *Game) strikesAt(m, f *Monster) bool {
	return !g.inRock(f) || m.goesThroughRock()
}

// enemySetsOff says whether an enemy walking onto the trap t sets it off:
// where the traps are shared, any, coming for the player (sharedSetsOff);
// one an ally of 罠 set, or one found with an ally of 罠 along (Shougo
// 2026-12-21).
func (g *Game) enemySetsOff(m *Monster, t *Trap) bool {
	return g.sharedSetsOff(m) || t.ForEnemies || t.Found && slices.ContainsFunc(g.allies(), func(a *Monster) bool {
		_, ok := a.ability(AbilityTrap)
		return ok
	})
}

// allySetTrap is the ally m of 罠 setting a trap of the floor, seen, that
// only the enemies set off (ForEnemies), once a floor (trapsPerFloor), on
// a tile next to it toward the nearest awake enemy it sees. It says
// whether it did.
func (g *Game) allySetTrap(m *Monster) bool {
	if _, ok := m.ability(AbilityTrap); !ok || m.trapsSet.on(g.Depth) >= trapsPerFloor {
		return false
	}
	var foes []*Monster
	for _, f := range g.allyFoes(m) {
		if g.sees(m.Pos, f.Pos) {
			foes = append(foes, f)
		}
	}
	if len(foes) == 0 {
		return false
	}
	d := g.Dungeon
	if !anyOn(d.TrapRows, g.Depth) {
		return false
	}
	def := d.Trap(pick(g.rng, d.TrapRows, g.Depth))
	if def == nil {
		return false
	}
	near := foes[0]
	best, found := Point{}, false
	for _, dir := range around {
		p := m.Pos.Add(dir)
		if !g.Level.At(p).Walkable() || g.occupied(p) || p == g.Player || g.TrapAt(p) != nil ||
			!g.trapSpot(p, def) || g.inShop(p) || g.stairsAt(p) {
			continue
		}
		if !found || chebyshev(p, near.Pos) < chebyshev(best, near.Pos) {
			best, found = p, true
		}
	}
	if !found {
		return false
	}
	m.trapsSet.add(g.Depth)
	g.layTrap(&Trap{Def: def, Pos: best, Found: true, ForEnemies: true})
	g.allySay(m, m, "%sは%sを仕掛けた。", m.called(), def.Name)
	return true
}

// trapsPerFloor is how many traps a floor an ally of 罠 sets (Shougo
// 2026-12-21: once).
const trapsPerFloor = 1

// packRate is the rate (%) of the blow of a at f: for an ally of 群れ,
// packShare more for each other ally next to f (Shougo 2026-12-21).
func (g *Game) packRate(a, f *Monster) int {
	if _, ok := a.ability(AbilityPack); !ok || !a.Ally {
		return 100
	}
	rate := 100
	for _, d := range around {
		if o := g.MonsterAt(f.Pos.Add(d)); o != nil && o != a && o.Ally {
			rate += packShare
		}
	}
	return rate
}

// allyBurn is the ally m of 燃える, struck by the enemy f for n, burning
// it back for burnShare of n (Shougo 2026-12-21).
func (g *Game) allyBurn(m, f *Monster, n int) {
	if _, ok := m.ability(AbilityBurn); !ok || !slices.Contains(g.Monsters, f) {
		return
	}
	back := max(n*burnShare/100, 1)
	g.allySay(m, f, "%sの炎が%sを焼いた！", m.called(), f.called())
	g.allyHurt(m, f, back)
}

// makeWay steps the ally m that follows out of the way of another that
// follows it and has no step nearer the player (the one behind in a
// corridor, m at its mouth), to a tile in the player's room or next to
// the player: both then come along down the stairs. The one held up may
// be farther back in the queue (Claude's playtest, 2026-12-24: of three
// in a row the last never came, 80 turns long). It says whether it
// stepped.
func (g *Game) makeWay(m *Monster) bool {
	if !g.holdsUp(m) {
		return false
	}
	room := g.Level.RoomAt(g.Player)
	for _, d := range around {
		p := m.Pos.Add(d)
		if p == g.Player || g.occupied(p) || !g.clearFrom(m.Pos, d) || !g.passable(m, p) {
			continue
		}
		if chebyshev(p, g.Player) <= 1 || room >= 0 && g.Level.RoomAt(p) == room {
			m.Pos = p
			return true
		}
	}
	return false
}

// overtake is the ally m that follows, with no free step nearer the
// player, changing places with a slower one that follows, in its way (a
// corridor; Claude's playtest, 2026-12-24: behind a slow turtle the others
// came 10 tiles late, 14 to 60 turns a floor at the stairs). Not with an
// enemy awake in sight of one of them or of the player: the order of a
// fight stays as it is (Shougo). It says whether they did.
func (g *Game) overtake(m *Monster) bool {
	dist := g.distances(g.Player, m.swims())
	here, ok := g.index(m.Pos)
	if !ok || dist[here] < 0 || m.still() {
		return false
	}
	for _, d := range around {
		p := m.Pos.Add(d)
		i, ok := g.index(p)
		o := g.MonsterAt(p)
		if !ok || o == nil || !o.Ally || o.order() != OrderFollow || o.pace() >= m.pace() ||
			dist[i] < 0 || dist[i] >= dist[here] || !g.clearFrom(m.Pos, d) || !g.passable(m, p) || !g.passable(o, m.Pos) ||
			g.fightNear(m.Pos, p, g.Player) {
			continue
		}
		o.Pos, m.Pos = m.Pos, p
		return true
	}
	return false
}

// pace is how many actions m has in two turns, as it is now.
func (m *Monster) pace() int {
	switch {
	case m.asleep() || m.Bound > 0:
		return 0
	case m.Slowed > 0:
		return 1
	}
	return m.Speed.actions(0) + m.Speed.actions(1)
}

// fightNear says whether an enemy awake is in sight of one of ps.
func (g *Game) fightNear(ps ...Point) bool {
	return slices.ContainsFunc(g.Monsters, func(f *Monster) bool {
		return f.hostile() && !f.asleep() && !g.hidden(f) && slices.ContainsFunc(ps, func(p Point) bool { return g.sees(p, f.Pos) })
	})
}

// holdsUp says whether an ally that follows is held up behind the ally m,
// next to it or behind others in a queue: one that would not come along,
// with no step nearer the player.
func (g *Game) holdsUp(m *Monster) bool {
	allies := g.allies()
	seen := map[*Monster]bool{m: true}
	for queue := []*Monster{m}; len(queue) > 0; {
		a := queue[0]
		queue = queue[1:]
		for _, o := range allies {
			if seen[o] || o.order() != OrderFollow || chebyshev(o.Pos, a.Pos) != 1 || chebyshev(o.Pos, g.Player) <= chebyshev(a.Pos, g.Player) {
				continue
			}
			if _, ok := g.stepFor(o, g.Player); ok {
				continue
			}
			if !g.withPlayer(o) {
				return true
			}
			seen[o] = true
			queue = append(queue, o)
		}
	}
	return false
}

// allyText tells what the ability a does for the ally m that has it, where
// it is not what it does as an enemy (the traits above; Claude's playtest,
// 2026-12-24: a thief looked at still told that it steals and flees); ""
// for the others.
func allyText(a Ability, m *Monster) string {
	v := a.Values
	switch a.Name {
	case AbilitySteal:
		what := tr("道具")
		if v[1] == stealGold {
			what = tr("お金")
		}
		return trf("殴りが当たると%d%%で、敵に%sを落とさせる（1フロアに%d回まで）", v[0], what, stealsPerFloor)
	case AbilityErratic:
		return tr("壁の中に入って、そこから敵を殴る")
	case AbilityMimic, AbilityInvisible:
		return tr("攻撃するまで、敵に気づかれない")
	case AbilitySplit:
		return trf("敵に殴られると%d%%で分裂する（分かれたほうは、自由に動く）", v[0]*splitShare/100)
	case AbilityRot:
		if m.Rank >= rotSealRank {
			return trf("殴りが当たると%d%%で、敵の攻撃か防御を下げるか、能力を封じる", v[0])
		}
		return trf("殴りが当たると%d%%で、敵の攻撃か防御を下げる", v[0])
	case AbilityHunger:
		return trf("殴りが当たると%d%%で、敵を鈍足にする", v[0])
	case AbilityStrip:
		return trf("殴りが当たると%d%%で、敵の攻撃か防御を%d%%下げる（同じ敵には一度だけ）", v[0], min(stripShare*max(m.Rank, 1), 90))
	case AbilityForget:
		return trf("殴りが当たると%d%%で、敵が%dターン主人公を見失う", v[0], forgetTurns)
	case AbilityRuin:
		return trf("殴りが当たると%d%%で、敵の能力を%dターン止める", v[0], ruinTurns)
	case AbilityRust:
		return trf("殴りが当たると%d%%で、敵の防御を%d%%（金属なら%d%%）下げる（同じ敵には一度だけ）", v[0], rustShare, 2*rustShare)
	case AbilityCurse:
		return trf("殴りが当たると%d%%で、敵のHPを半分にする（同じ敵には一度だけ）", v[0])
	case AbilityPack:
		return trf("同じ敵の隣にいるほかの仲間1匹につき、ダメージが%d%%増える", packShare)
	case AbilityBurn:
		return trf("殴られると、受けたダメージの%d%%で相手を焼き返す", burnShare)
	case AbilityTrap:
		return trf("敵だけが踏む罠を、1フロアに%dつ仕掛ける。見つけた罠を敵が踏むようになる", trapsPerFloor)
	}
	return ""
}
