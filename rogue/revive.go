package rogue

import "slices"

// 復活の草 (Shougo, 2026-11-27, as in Shiren): carried (not in a pot), it
// brings the player back with full HP once, when it falls; unknown too,
// with a sealed mouth too. Drunk, it does nothing. It does not take the
// fullness or the states back, nor help against the wind.

// revived is the player falling, brought back by a grass of 復活 it
// carries (not cursed), which is used up, unless a blessing keeps it. One
// of the shop not paid for works too, owed then (owe; Shougo 2026-12-31),
// if it has none of its own. It says whether it was.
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
	revives := func(it *Item) bool {
		return it.Def.Category == CategoryGrass && it.Def.Effect == EffectRevive && !it.Cursed
	}
	grass := carried(g, func(it *Item) bool { return revives(it) && !it.ForSale })
	if grass == nil {
		// (carried leaves the goods out.)
		i := slices.IndexFunc(g.Inventory, revives)
		if i < 0 {
			return false
		}
		grass = g.Inventory[i]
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
	g.owe(grass)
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
