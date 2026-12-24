package rogue

import "math"

// Guarding the gear against the monsters of synthesis that suck it in
// (混ぜ主, 混ぜ王: sucker), Shougo 2026-12-17: losing the gear ends a run,
// so the bot must not stand next to one; it stops it first. In the far
// 99F runs of the careful bot, the floor it was sucked on killed 39% of
// them. Careful 400 runs (rl..rl4): gear sucked in on far 99F 2704 ->
// ~530 times (a trial with the stoppers on thieves and strippers too);
// mean floor 50.1 -> 49.7, far 50F 158 -> 159 cleared, cave 335 -> 335.

// guardItems is how many items guardGear spends on one monster at most.
const guardItems = 2

// suckerDef says whether monsters of def suck the gear in.
func suckerDef(def *MonsterDef) bool {
	for _, a := range def.Abilities {
		if a.Name == AbilitySynthesis && len(a.Values) > 1 && a.Values[1] > 0 {
			return true
		}
	}
	return false
}

// watchDef says whether 目配り wards off monsters of def: a sucker, a
// thief of items, a stripper.
func watchDef(def *MonsterDef) bool {
	for _, a := range def.Abilities {
		if a.Name == AbilitySteal && a.Values[1] != stealGold || a.Name == AbilityStrip {
			return true
		}
	}
	return suckerDef(def)
}

// guardGear is the rule against a sucker awake and coming (within
// comeReach), not held (asleep, confused, blind, bound) and not one the
// bot feeds (feedSynth), or a thief of items or a stripper (thiefNear;
// Shougo 2026-12-17: 目配り carried is burnt against them too): 目配り
// burnt, if the bot knows a pot of it with room and no scent is on the
// floor (nothing is stolen, stripped nor sucked in then); else a
// sucker stopped by an item (stopper), at most guardItems on one: next to
// the player unless a blow kills it, or afar with other enemies near or
// no arrows to fill it with (the rule 矢を撃つ fills it otherwise).
func (b *Bot) guardGear(g *Game) (string, []string) {
	if g.scented(EffectIncenseWatch) {
		return "", nil
	}
	var m *Monster
	others := 0
	for _, e := range g.visibleEnemies() {
		d := chebyshev(e.Pos, g.Player)
		if d > comeReach || e.Dozing {
			continue
		}
		_, fed := b.feeding[e]
		if sucker(e) && !fed && !e.Sealed && max(e.Asleep, e.Confused, e.Blind, e.Bound, e.Zowa) == 0 {
			if m == nil || d < chebyshev(m.Pos, g.Player) {
				m = e
			}
		} else {
			others++
		}
	}
	if (m != nil || thiefNear(g)) && g.IncenseTurns == 0 {
		if pot := carried(g, func(it *Item) bool {
			return it.Def.Category == CategoryPot && it.Def.Effect == EffectIncenseWatch && g.identified[it.Def.ID] && !it.ForSale && !spoiled(it) &&
				!(it.Known && it.Charges <= len(it.Contents))
		}); pot != nil {
			if fuel, _ := b.cheapest(g, notPot); fuel != nil {
				return b.putIn(pot, fuel)
			}
		}
	}
	if m == nil {
		return "", nil
	}
	d := chebyshev(m.Pos, g.Player)
	arrows := g.equipped(CategoryArrow)
	switch {
	case d == 1 && oneBlow(g, m):
		return "", nil
	case d > 1 && others == 0 && arrows != nil && !arrows.ForSale:
		return "", nil
	case b.guarded[m] >= guardItems:
		return "", nil
	}
	a, ok := b.stopper(g, m)
	if !ok {
		return "", nil
	}
	if b.guarded == nil {
		b.guarded = map[*Monster]int{}
	}
	b.guarded[m]++
	return b.take(g, &a)
}

// cheapest is the item carried worth least to the bot among those ok says
// may go, and its worth; not one equipped, nor of a shop; nil for none.
func (b *Bot) cheapest(g *Game, ok func(*Item) bool) (*Item, float64) {
	var low *Item
	lw := math.Inf(1)
	for _, it := range g.Inventory {
		if it.ForSale || it.Equipped || !ok(it) {
			continue
		}
		if w := b.worth(g, it, false); w < lw {
			low, lw = it, w
		}
	}
	return low, lw
}

// notPot says whether it may go into a pot, or burn in one (cheapest).
func notPot(it *Item) bool { return it.Def.Category != CategoryPot }

// thiefNear says whether a thief of items (not of money only) awake, not
// fled with its loot, or a stripper awake with the gear on to strip, is
// in sight within comeReach.
func thiefNear(g *Game) bool {
	for _, m := range g.visibleEnemies() {
		if m.Fled || m.Dozing || m.Sealed || chebyshev(m.Pos, g.Player) > comeReach {
			continue
		}
		if a, ok := m.ability(AbilitySteal); ok && a.Values[1] != stealGold {
			return true
		}
		if _, ok := m.ability(AbilityStrip); ok && g.wearsStrippable(true) {
			return true
		}
	}
	return false
}
