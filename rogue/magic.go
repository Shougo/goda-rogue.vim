package rogue

// castAt is m waving its staff along its line to the player, which it
// sees: a bolt of one of its effects, at random, to the first creature
// on the way.
func (g *Game) castAt(m *Monster, a Ability) bool {
	d, _, ok := g.lineTo(m.Pos, g.Player, a.Values[0])
	if !ok || !g.sees(m.Pos, g.Player) || g.rng.IntN(100) >= a.Values[1] {
		return false
	}
	e := a.Effects[g.rng.IntN(len(a.Effects))]
	g.sayf("%sは杖を振った！", m.called())
	for p := m.Pos.Add(d); ; p = p.Add(d) {
		if p == g.Player || g.MonsterAt(p) != nil {
			g.showTrace(fxMagic, m, m.Pos, p)
		}
		if p == g.Player {
			if g.scented(EffectIncenseEcho) {
				g.say("魔法弾がはね返った！")
				g.magicOn(m, e, Point{-d.X, -d.Y}, nil)
				return true
			}
			if g.sealChance(SealReflect) {
				g.say("盾が魔法弾をはね返した！")
				g.magicOn(m, e, Point{-d.X, -d.Y}, nil)
				return true
			}
			g.magicOnPlayer(e, d, m)
			return true
		}
		if f := g.MonsterAt(p); f != nil {
			g.magicOn(f, e, d, m)
			return true
		}
	}
}

// magicOnPlayer is the bolt e of m, flying by d, taking the player.
func (g *Game) magicOnPlayer(e MagicEffect, d Point, m *Monster) {
	switch e {
	case MagicWarp:
		if g.grounded() {
			return
		}
		if p, ok := g.freeTile(); ok {
			g.say("ワープした。")
			g.shove(p)
		}
	case MagicHaste:
		g.Hasted, g.Slowed = hasteTurns, 0
		g.say("体が速くなった！")
	case MagicPull:
		p := g.Player
		for {
			next := p.Sub(d)
			if !g.clearFrom(p, Point{-d.X, -d.Y}) || !g.Level.At(next).Walkable() || g.occupied(next) {
				break
			}
			p = next
		}
		g.say("引き寄せられた。")
		if p != g.Player {
			g.showMove(nil, g.Player, p)
			g.shove(p)
		}
	case MagicHeal:
		healed := min(healBolt, g.MaxHP-g.HP)
		if healed == 0 {
			g.say("HPは減っていない。")
			break
		}
		g.HP += healed
		g.sayf("HPが%d回復した。", healed)
	case MagicDrain:
		g.say("HPを吸い取られた。")
		if m != nil {
			if g.Unhurt == 0 {
				m.HP = min(m.HP+drainHP, m.MaxHP)
			}
			g.playerHurt(drainHP, m)
		} else {
			g.trapDamage(drainHP, "吸収")
		}
	case MagicRage:
		g.Rage = rageTurns
		g.say("怒りがわいてきた！")
	case MagicInvisible:
		g.Unseen = unseenTurns
		g.say("姿が見えなくなった！")
	case MagicRevive:
		g.Revival = true
		g.say("復活の力に包まれた！")
	case MagicTrip:
		g.say("転んだ！")
		g.tripPlayer()
	case MagicBlow:
		g.say("吹き飛ばされた。")
		g.flingPlayer(d, m)
	case MagicConfuse, MagicSlow, MagicSleep, MagicSeal, MagicBlind, MagicBind, MagicUnhurt, MagicWhiff:
		// (m nil: a grass the player drinks.)
		g.afflictAs(e, m == nil)
	case MagicLevelUp:
		g.levelUp()
	case MagicPoison:
		g.poisoned(m)
	case MagicHalf, MagicQuarter:
		if g.Unhurt == 0 {
			g.HP = max(g.HP/fraction(e), 1)
		}
		g.sayf("HPが%dになった。", g.HP)
	case MagicLevel1, MagicLevel3:
		g.levelDown(levels(e))
	}
}

// magicOn is the bolt e of by (nil: the player's), flying by d, taking the
// monster f.
func (g *Game) magicOn(f *Monster, e MagicEffect, d Point, by *Monster) {
	f.Dozing = false
	shown := g.sees(g.Player, f.Pos)
	// (format: of the name of the monster.)
	say := func(format string, args ...any) {
		if shown {
			g.sayf(format, append([]any{f.called()}, args...)...)
		}
	}
	if magicProof(f) {
		say("%sには魔法が効かない！")
		return
	}
	if f.Keeper && !f.Angry && (e == MagicWarp || e == MagicBlow) {
		// A shopkeeper keeps its shop: the bolt of a monster does not
		// take it away (the player's makes it angry first).
		say("%sには効かなかった。")
		return
	}
	switch e {
	case MagicWarp:
		if g.grounded() {
			return
		}
		if p, ok := g.freeTile(); ok {
			say("%sはワープした。")
			f.Pos = p
		}
	case MagicHaste:
		if f.Speed.faster() == f.Speed && f.Slowed == 0 {
			// (Told as faster, and the charge was gone for nothing.)
			say("%sはもうこれ以上速くならない。")
			break
		}
		f.Speed = f.Speed.faster()
		f.Slowed = 0
		say("%sは速くなった！")
	case MagicBlow:
		say("%sは吹き飛ばされた。")
		g.fling(f, d, by == nil)
	case MagicPull:
		// It flies back along the bolt, to the one who sent it.
		from := f.Pos
		for {
			next := f.Pos.Sub(d)
			if !g.clearFrom(f.Pos, Point{-d.X, -d.Y}) || !g.Level.At(next).Open() || g.occupied(next) || next == g.Player {
				break
			}
			f.Pos = next
		}
		say("%sは引き寄せられた。")
		g.showMove(f, from, f.Pos)
		g.washedAway(f)
	case MagicHeal:
		healed := min(healBolt, f.MaxHP-f.HP)
		if healed == 0 {
			say("%sのHPは減っていない。")
			break
		}
		f.HP += healed
		say("%sのHPが%d回復した。", healed)
	case MagicDrain:
		n := min(drainHP, f.HP)
		if f.Unhurt > 0 {
			n = 0
		}
		f.HP -= n
		f.Bound = 0
		if by == nil {
			g.HP += min(n, g.MaxHP-g.HP)
		} else {
			by.HP += min(n, by.MaxHP-by.HP)
		}
		say("%sからHPを%d吸い取った。", n)
		if f.HP <= 0 {
			g.kill(f, by, by == nil, shown)
		} else {
			g.wounded(f)
		}
	case MagicRage:
		f.States.take(e, false)
		say("%sは怒り出した！")
	case MagicInvisible:
		f.States.take(e, false)
		say("%sの姿が消えた！")
	case MagicRevive:
		f.States.take(e, false)
		say("%sは復活の力に包まれた！")
	case MagicTrip:
		say("%sは転んだ！")
		g.trip(f)
	case MagicConfuse, MagicSlow, MagicSleep, MagicSeal, MagicBlind, MagicBind, MagicUnhurt, MagicWhiff:
		f.States.take(e, false)
		if f.Ally && e != MagicBind {
			// (Another state frees an ally of かなしばり.)
			f.Bound = 0
		}
		say(stateTexts[e].monster)
	case MagicHalf, MagicQuarter:
		if f.Unhurt == 0 {
			f.HP = max(f.HP/fraction(e), 1)
		}
		f.Bound = 0
		say("%sのHPが%dになった。", f.HP)
		g.wounded(f)
	case MagicLevel1, MagicLevel3:
		name, called := f.Name, f.called()
		for range levels(e) {
			g.rankDown(f)
		}
		if shown && f.Name != name {
			g.sayf("%sは%sになった。", called, f.Name)
		}
	case MagicLevelUp:
		if f.Ally {
			// An ally goes up a level, not a rank (Shougo 2026-12-21:
			// it grows).
			g.allyLevelUp(f)
			break
		}
		name, called := f.Name, f.called()
		g.rankUp(f)
		if shown && f.Name != name {
			g.sayf("%sは%sになった。", called, f.Name)
		}
	case MagicPoison:
		n := g.harm(f, poisonDamage)
		f.HP -= n
		f.Bound = 0
		f.poison()
		// (Slowed too: Shougo, 2026-11-28.)
		f.Slowed, f.Hasted = slowTurns, 0
		say("%sに%dのダメージ。攻撃力が下がり、遅くなった。", n)
		if f.HP <= 0 {
			g.kill(f, by, by == nil, shown)
		} else {
			g.wounded(f)
		}
	}
}

// poisonDamage is the damage of 毒草: on the player, with a point of its
// strength; on a monster, with half its attack, and slowed.
const poisonDamage = 5

// poisoned is the poison of a bolt of m (nil: 毒草 drunk) on the player:
// poisonDamage, and a point of its strength (not under 1).
func (g *Game) poisoned(m *Monster) {
	if g.poisonWarded() {
		return
	}
	var fell bool
	if m != nil {
		fell = g.playerHurt(poisonDamage, m)
	} else {
		fell = g.trapDamage(poisonDamage, "毒")
	}
	if fell {
		return
	}
	g.loseStrength(1)
}

// poisonWarded says whether a poison on the player is kept off: by the
// ward of 予防, or by 毒よけ (and says so).
func (g *Game) poisonWarded() bool {
	if g.prevents(MagicPoison) {
		return true
	}
	if g.sealChance(SealNoPoison) {
		g.say("盾が毒を防いだ。")
		return true
	}
	return false
}

// loseStrength takes n of the strength of the player away (not under 1).
func (g *Game) loseStrength(n int) {
	if g.Strength <= 1 {
		return
	}
	n = min(n, g.Strength-1)
	g.Strength -= n
	g.sayf("ちからが%d下がった。", n)
}

// loseMaxStrength takes n of the max strength of the player away (not
// under 1), and the strength above the max left.
func (g *Game) loseMaxStrength(n int) {
	n = min(n, g.MaxStrength-1)
	if n <= 0 {
		return
	}
	g.MaxStrength -= n
	g.Strength = min(g.Strength, g.MaxStrength)
	g.sayf("ちからの最大値が%d下がった。", n)
}

// fraction is what the bolt e divides HP by.
func fraction(e MagicEffect) int {
	if e == MagicQuarter {
		return 4
	}
	return 2
}

// levels is how many levels the bolt e takes away.
func levels(e MagicEffect) int {
	if e == MagicLevel3 {
		return 3
	}
	return 1
}

// faster is the speed one step above s.
func (s Speed) faster() Speed {
	switch s {
	case SpeedSlow:
		return SpeedNormal
	case SpeedNormal, SpeedMoveDouble:
		return SpeedDouble
	}
	return s
}

// freeTile returns a walkable tile of the floor with no creature on it,
// at random.
func (g *Game) freeTile() (Point, bool) {
	return g.find(g.wanderTarget, needNoCreature)
}

// levelDown takes n levels from the player (not below 1): its EXP becomes
// the least of its new level, and its max HP loses what the levels gave.
func (g *Game) levelDown(n int) {
	growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]
	from := g.PlayerLevel
	for range n {
		if g.PlayerLevel <= 1 {
			break
		}
		g.PlayerLevel--
		g.MaxHP = max(g.MaxHP-growth[g.PlayerLevel-1].HP, 1)
	}
	if g.PlayerLevel == from {
		g.say("何も起こらなかった。")
		return
	}
	g.EXP = 0
	if g.PlayerLevel > 1 {
		g.EXP = growth[g.PlayerLevel-2].EXP
	}
	g.HP = min(g.HP, g.MaxHP)
	g.event("level %d", g.PlayerLevel)
	g.sayf("主はレベル%dに下がった。", g.PlayerLevel)
}

// rankDown makes m the kind of its family one rank below, if there is
// one, its HP in proportion.
func (g *Game) rankDown(m *Monster) {
	prev := g.Dungeon.prevRank(m.Def)
	if prev == nil {
		return
	}
	m.Def, m.Name, m.Rank, m.Speed, m.Enraged = prev, prev.Name, prev.Rank, prev.Speed, false
	m.HP = max(m.HP*prev.HP/m.MaxHP, 1)
	m.MaxHP, m.Attack, m.Defense, m.risen = prev.HP, prev.Attack, prev.Defense, 0
	m.poisoned = 0
	m.rise()
	if m.copies() {
		g.copyAnew(m)
	}
}

// mouthBlocks says whether the player's sealed mouth keeps it from the
// command c (eating, drinking, reading), and says so.
func (g *Game) mouthBlocks(c string) bool {
	if !g.Sealed {
		return false
	}
	switch c {
	case commandEat, commandDrink, commandRead:
		g.sayf("口が封じられていて%sことができない。", c)
		return true
	}
	return false
}

// confusedDirection is where a confused player goes: a direction at
// random.
func (g *Game) confusedDirection() (string, Point) {
	name := clockwise[g.rng.IntN(len(clockwise))]
	return name, Directions[name]
}

// actConfused is a confused monster's action: a step or a blow in a
// direction at random. It says whether m attacked.
func (g *Game) actConfused(m *Monster) bool {
	m.Confused--
	d := around[g.rng.IntN(len(around))]
	p := m.Pos.Add(d)
	if !g.clearFrom(m.Pos, d) {
		return false
	}
	if p == g.Player {
		g.hitPlayer(m)
		return true
	}
	if f := g.MonsterAt(p); f != nil {
		g.hitMonster(m, f)
		return true
	}
	if g.Level.At(p).Walkable() && !m.still() {
		m.Pos = p
	}
	return false
}

// magicProof says whether m takes nothing of staffs and scrolls
// (AbilityNoMagic).
func magicProof(m *Monster) bool {
	_, ok := m.ability(AbilityNoMagic)
	return ok
}
