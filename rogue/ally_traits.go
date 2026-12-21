package rogue

// The abilities of the monsters that did nothing on an ally, given a use
// as one (Shougo 2026-12-21: allies of 盗み, ふらふら, 擬態, 分裂, 腐らせる,
// 飢え, 装備外し and 呪い were half of the time with an ally in 仲間の洞窟,
// and did nothing for the player). The chances are those of the
// abilities on the player (the first number of monsters.txt 能力).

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
		g.allySay(m, f, "%sは%sの腹を空かせた！", m.Name, f.Name)
		g.allyState(f, MagicSlow, 0)
	}
	if a, ok := m.ability(AbilityStrip); ok && !f.stripped && g.rng.IntN(100) < a.Values[0] {
		g.allyStrip(m, f)
	}
	if a, ok := m.ability(AbilityCurse); ok && !f.hexed && f.HP >= 2 && g.rng.IntN(100) < a.Values[0] {
		f.hexed = true
		f.HP /= 2
		g.allySay(m, f, "%sは%sを呪った！%sのHPが半分になった。", m.Name, f.Name, f.Name)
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
	f.robbed = true
	m.steals.add(g.Depth)
	g.allySay(m, f, "%sは%sの持ち物を落とさせた！", m.Name, f.Name)
	if a.Values[1] == stealGold {
		g.dropAt(DropMoney, f.Pos)
		return
	}
	// An item of the floor's table, not money (a thief of items).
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
		g.allySay(m, f, "%sは%sを腐らせた！", m.Name, f.Name)
		g.allyState(f, MagicSeal, 0)
		return
	}
	g.allySay(m, f, "%sは%sを腐らせた！", m.Name, f.Name)
	g.weakenFoe(f)
}

// allyStrip is the ally m of 装備外し stripping the enemy f, once: its
// attack or its defense falls by stripShare % a rank of m.
func (g *Game) allyStrip(m, f *Monster) {
	f.stripped = true
	share := min(stripShare*max(m.Rank, 1), 90)
	g.allySay(m, f, "%sは%sの装備を剥ぎ取った！", m.Name, f.Name)
	if g.rng.IntN(2) == 0 {
		f.Attack = max(f.Attack*(100-share)/100, 1)
		g.allySay(m, f, "%sの攻撃力が下がった！", f.Name)
		return
	}
	f.Defense = f.Defense * (100 - share) / 100
	g.allySay(m, f, "%sの防御力が下がった！", f.Name)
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
	c.MaxHP, c.Attack, c.Defense, c.Deep, c.Level = m.MaxHP, m.Attack, m.Defense, m.Deep, m.Level
	c.Ally, c.Order, c.splitOff = true, OrderFree, true
	g.Monsters = append(g.Monsters, c)
	if g.sees(g.Player, m.Pos) {
		g.sayf("%sが分裂した！", m.Name)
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

// poses makes the ally m of 擬態 one the enemies do not find out, as it
// comes along to a floor or becomes an ally, until it attacks (actAlly;
// Shougo 2026-12-21).
func (m *Monster) poses() {
	_, ok := m.ability(AbilityMimic)
	m.posing = ok
}

// allyStep is the ally m stepping toward to: through rock for one of
// ふらふら or one in rock (out of it when it may), else as any monster. It says whether
// it moved.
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
