package rogue

// 復活の草 (Shougo, 2026-11-27, as in Shiren): carried (not in a pot), it
// brings the player back with full HP once, when it falls; unknown too,
// with a sealed mouth too. Drunk, it does nothing. It does not take the
// fullness or the states back, nor help against the wind.

// revived is the player falling, brought back by a grass of 復活 it
// carries (not cursed, not for sale), which is used up, unless a
// blessing keeps it. It says whether it
// was.
func (g *Game) revived() bool {
	if _, ok := g.rule(ChallengeNoRevival); ok {
		return false
	}
	if g.Revival {
		g.Revival, g.HP = false, g.MaxHP
		g.event("revive 復活")
		g.say("復活の力で起き上がった！")
		return true
	}
	grass := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryGrass && it.Def.Effect == EffectRevive && !it.Cursed && !it.ForSale
	})
	if grass == nil {
		return false
	}
	// (A blessing keeps it, as any grass used: Claude's playtest,
	// 2026-12-24, lost it, as its description and the help do not say.)
	spared := g.kept(grass)
	if !spared {
		g.discard(grass)
	}
	g.identify(grass)
	g.HP = g.MaxHP
	g.event("revive %s", grass.Def.ID)
	g.sayf("%sの力で生き返った！", g.Name(grass))
	if spared {
		g.sayf("祝福の力で%sはなくならなかった。", g.Name(grass))
	}
	return true
}

// revival is the monster m falling under the bolt of 復活 (Revival): it
// gets up where it is with full HP, once, and one of synthesis drops what
// it merged (Shougo 2026-12-21). It says whether it did.
func (g *Game) revival(m *Monster) bool {
	if !m.Revival {
		return false
	}
	m.Revival, m.HP = false, m.MaxHP
	if g.sees(g.Player, m.Pos) {
		g.sayf("%sは倒れたが、復活の力で起き上がった！", m.called())
	}
	g.dropBelly(m)
	return true
}
