package rogue

// The poisoned arrow (Shougo 2026-12-31): an arrow of the effect 毒. It hurts
// as any arrow, and halves the attack of the monster it hits, once (解毒草
// gives it back): 毒草 thrown again halves it again and slows, one grass for
// one enemy; a pile of arrows that did would leave nothing to fear. The
// player it hits loses a point of its strength.

// poisonous says whether def is an arrow that poisons.
func poisonous(def *ItemDef) bool {
	return def.Category == CategoryArrow && def.Effect == Effect(MagicPoison)
}

// arrowPoisons is the arrow def having hurt the monster f.
func (g *Game) arrowPoisons(def *ItemDef, f *Monster) {
	if !poisonous(def) || f.HP <= 0 || f.poisoned > 0 || g.MonsterAt(f.Pos) != f {
		return
	}
	f.poison()
	g.weakenMonster(f)
	if g.sees(g.Player, f.Pos) {
		g.sayf("%sは毒で攻撃力が下がった。", f.called())
	}
}

// arrowPoisonsPlayer is the arrow def having hurt the player.
func (g *Game) arrowPoisonsPlayer(def *ItemDef) {
	if poisonous(def) && !g.poisonWarded() {
		g.say("毒が回った。")
		g.loseStrength(1)
	}
}

// flies is the kind of the trace of it thrown or shot: of venom for a
// poisoned arrow and a 毒草 known (one unknown would be told by its color).
func (g *Game) flies(it *Item) fxKind {
	if poisonous(it.Def) || it.Def.Effect == Effect(MagicPoison) && (it.Known || g.identified[it.Def.ID]) {
		return fxDart
	}
	return fxArrow
}
