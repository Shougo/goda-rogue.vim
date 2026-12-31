package rogue

// throwRange is how far a thrown item flies.
const throwRange = 10

// shoot shoots an arrow of those equipped to the front; it says whether
// it did (and the turn passes).
func (g *Game) shoot() bool {
	a := g.equipped(CategoryArrow)
	if a == nil {
		g.say("矢を装備していない。")
		return false
	}
	if a.ForSale {
		// As throwing them (allowed): shot, the arrows for sale were the
		// player's for nothing in the shop, and one out of it stayed for
		// sale.
		g.say("店主「お代を払ってからにしてください。」")
		return false
	}
	g.throwItem(a)
	return true
}

// throwItem throws it (one arrow of arrows) to the front of the player.
// It flies up to throwRange tiles, until it hits a monster or a wall; it
// lands where it stops, unless it was used up on the monster it hit.
func (g *Game) throwItem(it *Item) {
	thrown := it
	if it.Def.Category == CategoryArrow && it.Count > 1 {
		it.Count--
		thrown = &Item{Def: it.Def, Glyph: it.Glyph, Count: 1}
		g.sayf("%sを撃った。", g.Name(it))
	} else {
		g.discard(it)
		it.Equipped, it.used = false, false
		if it.Def.Category == CategoryArrow {
			g.sayf("%sを撃った。", g.Name(it))
		} else {
			g.sayf("%sを投げた。", g.Name(it))
		}
	}

	d := Directions[g.Facing]
	r := g.Dungeon.Rules
	p := g.Player
	kind := fxArrow
	if thrown.Def.Effect == Effect(MagicPoison) && (thrown.Known || g.identified[thrown.Def.ID]) {
		// (Not one unknown: its color would tell what it is.)
		kind = fxDart
	}
	// With a bracelet of 遠投 it flies through the monsters it hits, on to
	// the next (what it does, it does to each); used up, it is gone at
	// the end.
	last := p
	pierce, usedUp := g.wears(EffectPierce) && thrown.Def.Category != CategoryPot, false
	for range throwRange {
		// Into the rock, at a monster there, with a bracelet of 壁抜け.
		into := g.MonsterAt(p.Add(d)) != nil && g.Level.At(p.Add(d)) == TileRock && g.wears(EffectWalls)
		if !into && (!g.clearFrom(p, d) || !g.Level.At(p.Add(d)).Open()) {
			break
		}
		p = p.Add(d)
		m := g.MonsterAt(p)
		if m == nil {
			continue
		}
		g.showTrace(kind, nil, last, p)
		last = p
		m.Dozing = false
		if g.wears(EffectClumsy) {
			g.clumsy(thrown, m)
			return
		}
		// What the player throws at an ally never misses (Shougo
		// 2026-11-29: a grass to heal it, say), nor at a monster of
		// synthesis with room to swallow it (Shougo 2026-12-06: a miss
		// left the item at the feet of a dangerous one), but under
		// 身かわし; with a bracelet of 百発百中, nothing misses, nor is
		// dodged.
		sure := g.wears(EffectSureThrow)
		if !sure && (g.scented(EffectIncenseDodge) || !m.Ally && m.room() == 0 && !hits(g.rng, r.PlayerThrowRate)) {
			// Missed, it falls at m's feet, and a trap there takes m
			// (Shougo 2026-12-01), as with 投げ下手.
			if usedUp {
				g.sayf("%sに当たらなかった。", m.called())
			} else {
				g.missed(thrown, m)
			}
			return
		}
		if sure {
			g.use(EffectSureThrow)
		} else if g.dodges(m) {
			g.sayf("%sは身をかわした！", m.called())
			continue
		}
		if g.reflectThrown(m, thrown) || g.burn(m, thrown) || g.swallow(m, thrown) || g.feed(m, thrown) {
			return
		}
		used := g.hitBy(thrown, m)
		if pierce {
			g.use(EffectPierce)
			usedUp = usedUp || used
			continue
		}
		if used {
			return
		}
		break
	}
	g.showTrace(kind, nil, last, p)
	if usedUp {
		return
	}
	if thrown.Def.Category == CategoryPot {
		g.smash(thrown, p)
		return
	}
	g.land(thrown, p)
}

// hitBy is the thrown item it hitting m; it says whether it was used up.
func (g *Game) hitBy(it *Item, m *Monster) bool {
	r := g.Dungeon.Rules
	switch it.Def.Category {
	case CategoryArrow:
		attack := playerAttack(g.PlayerLevel, g.CurrentStrength())/2 + it.Def.Strength
		n := damage(g.rng, attack, m.Defense, r)
		if g.PowerUp > 0 {
			// (Arrows too, not other things thrown: Shougo, 2026-11-27.)
			n = n * powerUpRate / 100
		}
		if b := g.bracelet(EffectShooter); b != nil {
			// (Two of them do as much as one.)
			n = n * (100 + b.Def.Strength) / 100
			g.use(EffectShooter)
		}
		g.hurt(m, n)
		return true
	case CategoryWeapon, CategoryShield:
		// As an arrow, its attack or defense the arrow's attack, and used
		// up as an arrow (Shougo 2026-12-01).
		attack := playerAttack(g.PlayerLevel, g.CurrentStrength())/2 + it.Strength()
		g.hurt(m, damage(g.rng, attack, m.Defense, r))
		return true
	case CategoryStaff:
		if g.staffHits(it, m) {
			return true
		}
	case CategoryGrass:
		if it.Cursed {
			// No effect: it hurts a little, as any other item. (Told,
			// as drunk: Claude's playtest, 2026-12-24.)
			it.CurseTold = true
			g.sayf("%sは呪われていて、効果がなかった。", g.Name(it))
			break
		}
		g.sayf("%sが%sに当たった。", g.Name(it), m.called())
		switch it.Def.Effect {
		case EffectHeal:
			healed := min(it.Def.Strength, m.MaxHP-m.HP)
			m.HP += healed
			if healed > 0 {
				g.sayf("%sのHPが%d回復した。", m.called(), healed)
			} else {
				g.sayf("%sのHPは減っていない。", m.called())
			}
			g.identify(it)
		case EffectMaxHP:
			m.MaxHP += it.Def.Strength
			m.HP += it.Def.Strength
			g.sayf("%sの最大HPが上がった。", m.called())
			g.identify(it)
		case EffectFire:
			g.identify(it)
			g.burnMonster(m, g.fireDamage(it.Def.Strength, false))
		case EffectRefresh:
			g.identify(it)
			m.Confused, m.Slowed, m.Blind, m.Bound, m.Webbed = 0, 0, 0, 0, 0
			g.sayf("%sの調子が元に戻った。", m.called())
		case EffectForget:
			g.identify(it)
			g.provoke(m)
			g.magicOn(m, MagicSeal, Directions[g.Facing], nil)
		case EffectAntidote:
			g.identify(it)
			g.provoke(m)
			if _, ok := m.ability(AbilityPoison); ok {
				g.sayf("%sの毒が消え、%sは倒れた。", m.called(), m.called())
				m.HP = 0
				g.kill(m, nil, true, true)
				break
			}
			if m.cure() {
				g.sayf("%sの毒が消えた。", m.called())
			} else {
				g.say("何も起こらなかった。")
			}
		default:
			e := MagicEffect(it.Def.Effect)
			if !castable(CategoryGrass, e) {
				g.say("何も起こらなかった。")
				break
			}
			g.provoke(m)
			g.magicOn(m, e, Directions[g.Facing], nil)
			g.identify(it)
		}
		// A blessed grass is not used up: it falls by the monster.
		if g.kept(it) {
			g.sayf("祝福の力で%sはなくならなかった。", g.Name(it))
			return false
		}
		return true
	}
	if it.Def.Category == CategoryMoney {
		// Its amount makes the damage; defense does not lower it.
		g.hurt(m, max(it.Amount/r.GoldThrow, 1))
		return true
	}
	g.hurt(m, between(g.rng, 1, 2))
	if it.Def.Category == CategoryPot {
		g.smash(it, m.Pos)
		return true
	}
	return false
}

// hurt gives m n damage from the player.
func (g *Game) hurt(m *Monster, n int) {
	n = g.harm(m, g.weakening(n))
	g.provoke(m)
	m.lose(n)
	g.sayf("%sに%dのダメージ。", m.called(), n)
	g.stands(m, nil, true, true)
}

// landReach is how many tiles off an item that falls finds its place.
const landReach = 2

// land puts it on p, or the nearest free tile around (no item, no
// stairs); with none, it is lost; in water, it sinks.
func (g *Game) land(it *Item, p Point) {
	if g.Level.At(p) == TileWater {
		g.sayf("%sは水に沈んでしまった。", g.Name(it))
		return
	}
	for r := 0; r <= landReach; r++ {
		for y := -r; y <= r; y++ {
			for x := -r; x <= r; x++ {
				q := p.Add(Point{x, y})
				if chebyshev(p, q) != r || !g.Level.At(q).Walkable() || g.stairsAt(q) {
					continue
				}
				if _, ok := g.ItemAt(q); ok {
					continue
				}
				it.Pos = q
				// (Out of the shop, or with its keepers angry, it is
				// anyone's: what a thief stole, say.)
				it.ForSale = it.ForSale && g.inShop(q) && !g.Shop.Robbed
				g.Items = append(g.Items, it)
				g.sayf("%sが落ちた。", g.Name(it))
				return
			}
		}
	}
	g.sayf("%sは消えてしまった。", g.Name(it))
}

// dodges says whether m dodges what the player throws or shoots at it
// (AbilityDodge).
func (g *Game) dodges(m *Monster) bool {
	a, ok := m.ability(AbilityDodge)
	return ok && g.rng.IntN(100) < a.Values[0]
}

// staffHits is the staff it thrown hitting m: it does to m what its bolt
// does, with charges or none, and is used up (as in Shiren: Shougo
// 2026-12-07). A staff whose bolt does nothing to a monster (トンネル,
// 壁作り, 導き) does not: false, and it hurts m a little, as any other
// item; nor a cursed one. A monster that magic does not touch takes nothing, the staff used
// up still.
func (g *Game) staffHits(it *Item, m *Monster) bool {
	e := it.Def.Effect
	if it.Cursed {
		// (A cursed item thrown does not have its effect.)
		return false
	}
	if e != EffectSwap && e != EffectLeapTo && e != EffectRecruit && !castable(CategoryStaff, MagicEffect(e)) {
		return false
	}
	g.sayf("%sが%sに当たった。", g.Name(it), m.called())
	g.identify(it)
	if magicProof(m) {
		g.sayf("%sには魔法が効かない！", m.called())
		return true
	}
	switch e {
	case EffectSwap:
		g.swapWith(m)
	case EffectLeapTo:
		// To the tile before m, the way it flew.
		g.leapTo()
	case EffectRecruit:
		g.recruitMonster(m)
	default:
		g.provoke(m)
		g.magicOn(m, MagicEffect(e), Directions[g.Facing], nil)
	}
	return true
}
