package rogue

import "slices"

// The traps shared with the enemies (rules.txt みんなの罠, Shougo
// 2026-12-28: the player sends the enemies onto the traps). Every trap is
// found from the start. An enemy that has the player in sight sets off
// the trap it walks onto, and any enemy the first one it is sent over
// (blown away or pulled) or onto (swapped with the player on it), which
// never fails; a mine kills it, and a pit takes it away, both for its EXP.
// One that floats sets off none. The same wherever the player wears a
// bracelet of the trapper (罠使い, Shougo 2026-12-28).
//
// (Out of the sight of the player they walk over the traps: with all of
// them setting traps off, three in four went off where the player was
// not, and an enemy lured there was worth no more than one left alone.
// 200 runs of the careful bot, 2026-12-27.)

// trapsShared says whether the traps are for the enemies too now.
func (g *Game) trapsShared() bool {
	return g.Dungeon.Rules.SharedTraps || g.wears(EffectTrapper)
}

// sharedSetsOff says whether the enemy m, walking, sets off the traps, as
// they are shared.
func (g *Game) sharedSetsOff(m *Monster) bool {
	return g.trapsCatch(m) && g.sees(m.Pos, g.Player)
}

// trapsCatch says whether the shared traps go off under m.
func (g *Game) trapsCatch(m *Monster) bool {
	return g.trapsShared() && !m.Ally && !slices.Contains(m.Def.Attrs, AttrFloating)
}

// caughtAt says whether m, sent over p, stops there: a shared trap catches
// it on its way. (Only where it lands, the careful bot found an enemy to
// send onto one in a run of four.)
func (g *Game) caughtAt(m *Monster, p Point) bool {
	return g.TrapAt(p) != nil && g.trapsCatch(m)
}

// landsOnTrap is m sent (blown away, pulled, swapped) to where it is: a
// shared trap there goes off.
func (g *Game) landsOnTrap(m *Monster) {
	if t := g.TrapAt(m.Pos); t != nil && g.trapsCatch(m) && slices.Contains(g.Monsters, m) {
		g.monsterSprings(m, t)
	}
}

// blownUp is m on a mine: a shared one kills it, but a shopkeeper. It says
// whether it is one that kills.
func (g *Game) blownUp(m *Monster, shown bool) bool {
	if !g.trapsCatch(m) || m.Keeper {
		return false
	}
	m.lose(g.fireHarm(m, m.HP))
	if shown {
		g.sayf("%sは爆発に巻き込まれた。", m.called())
	}
	g.stands(m, nil, true, shown)
	return true
}

// enemyTrapTexts say what each kind of shared trap does to an enemy, for
// look; the others do nothing to one.
var enemyTrapTexts = map[TrapEffect]string{
	TrapPit:     phrase("敵が踏むと、落ちていなくなる（経験値は入る）。"),
	TrapMine:    phrase("敵が踏むと、倒れる。"),
	TrapBigMine: phrase("敵が踏むと、倒れる。"),
	TrapSnare:   phrase("敵が踏むと、しばらく動けなくなる。"),
	TrapWeb:     phrase("敵が踏むと、しばらく移動しかできなくなる。"),
	TrapPoison:  phrase("敵が踏むと、毒矢でダメージを受ける。"),
	TrapSleep:   phrase("敵が踏むと、しばらく動けなくなる。"),
	TrapWarp:    phrase("敵が踏むと、フロアのどこかへ飛ばされる。"),
	TrapWhiff:   phrase("敵が踏むと、しばらく攻撃が当たらなくなる。"),
}

// sayEnemyTrap tells what the trap t does to an enemy, the traps shared
// (that of おにぎり and of 物忘れ tell it already).
func (g *Game) sayEnemyTrap(t *Trap) {
	if !g.trapsShared() || t.Def.Effect == TrapOnigiri || t.Def.Effect == TrapForget {
		return
	}
	if text := enemyTrapTexts[t.Def.Effect]; text != "" {
		g.say(text)
		return
	}
	g.say(phrase("敵が踏んでも、何も起こらない。"))
}
