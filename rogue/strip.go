package rogue

import "slices"

// 装備外し (Shougo 2026-12-04): a monster or a trap takes the weapon, the
// shield or the bracelets off the player, cursed or not; they stay in the
// inventory (a curse stays on them too). A way to be rid of a cursed one,
// but a bad thing with monsters around.

// stripAll is the number of items of AbilityStrip for all of them.
const stripAll = 0

// strip takes n of the weapon, the shield and, with bracelets, the
// bracelets equipped off the player (all with n stripAll), chosen at
// random; it says how many.
func (g *Game) strip(n int, bracelets bool) int {
	var worn []*Item
	for _, it := range g.Inventory {
		if !it.Equipped {
			continue
		}
		switch it.Def.Category {
		case CategoryWeapon, CategoryShield:
			worn = append(worn, it)
		case CategoryBracelet:
			if bracelets {
				worn = append(worn, it)
			}
		}
	}
	if n == stripAll || n > len(worn) {
		n = len(worn)
	}
	for i := range n {
		j := i + g.rng.IntN(len(worn)-i)
		worn[i], worn[j] = worn[j], worn[i]
		g.suffers(TrapStrip, worn[i].Glyph, worn[i].Glyph)
		g.unequip(worn[i])
	}
	return n
}

// stripBy is the monster m next to the player taking its equipment off,
// by its ability a (AbilityStrip), instead of a blow. It says whether it
// did: with nothing to take off, it fails, but for the ones that take
// all (stripAll), which attack then; with 目配り on the floor, it attacks.
func (g *Game) stripBy(m *Monster, a Ability) bool {
	if g.scented(EffectIncenseWatch) || g.rng.IntN(100) >= a.Values[0] {
		// (目配り: nothing stripped; it attacks.)
		return false
	}
	n, bracelets := a.Values[1], a.Values[2] == 1
	if !g.wearsStrippable(bracelets) {
		if n == stripAll {
			return false
		}
		g.sayf("%sは装備をはぎ取ろうとした。しかし何も起こらなかった。", m.called())
		return true
	}
	g.sayf("%sは装備をはぎ取った！", m.called())
	g.event("strip %s", m.Def.ID)
	g.strip(n, bracelets)
	return true
}

// wearsStrippable says whether the player wears a weapon or a shield, or
// with bracelets a bracelet: something to take off.
func (g *Game) wearsStrippable(bracelets bool) bool {
	for _, it := range g.Inventory {
		if !it.Equipped {
			continue
		}
		switch it.Def.Category {
		case CategoryWeapon, CategoryShield:
			return true
		case CategoryBracelet:
			if bracelets {
				return true
			}
		}
	}
	return false
}

// tellBare says, on arriving on a floor, that the player wears no weapon
// or no shield while it carries one it could wear: the status line says so
// too, but goes unread there (after a trap of 装備外し, Shougo played three
// floors bare, 2026-12-06, and the player of issue 12 went down so). With
// none carried, as on the first floors, or none the challenge lets it wear
// (使用禁止), there is nothing to do about it.
func (g *Game) tellBare() {
	bare := func(c Category) bool {
		return g.equipped(c) == nil && slices.ContainsFunc(g.Inventory, func(it *Item) bool {
			return it.Def.Category == c && !it.ForSale && !g.challengeForbids(it, commandEquip)
		})
	}
	switch weapon, shield := bare(CategoryWeapon), bare(CategoryShield); {
	case weapon && shield:
		g.say("武器と盾を装備していない。")
	case weapon:
		g.say("武器を装備していない。")
	case shield:
		g.say("盾を装備していない。")
	}
}
