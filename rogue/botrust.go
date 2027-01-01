package rogue

import "slices"

// The monsters of rust (AbilityRust) never attack: next to the player they
// rust the weapon or the shield it wears (an upgrade off, or a seal). A
// player takes the gear off when one comes alone, and fights it bare-handed;
// met next to it, an item stops it (Shougo 2026-12-17; taking gear off next
// to it gave it a turn to rust: more rusts). The careful bot had its gear
// rusted ~3.5 times a run on far 99F, mostly at 41-60F: the shield's upgrade
// fell from +1.5 at 40F to ~0.1 at 60F. Careful 400 runs (rl..rl4) on far
// 99F: rusts 1439 -> 1262, mean floor 50.3 -> 48.9 (cleared 6 -> 2); 1200
// runs: 49.8 -> 48.8 (cleared 16 -> 15). A first try fought on bare-handed
// when another enemy came: it lost 14 HP a run so; now the gear goes on again
// at once.

// rustReach is how near a monster of rust makes the bot take its gear
// off.
const rustReach = 5

// rustNear says whether a monster of rust, awake and not sealed, is in
// sight within rustReach, and no other enemy is in sight (Shougo
// 2026-12-17: with others about, the gear stays on).
func rustNear(g *Game) bool {
	rust := false
	for _, m := range g.visibleEnemies() {
		if _, ok := m.ability(AbilityRust); ok && !m.Sealed {
			if chebyshev(m.Pos, g.Player) <= rustReach && !m.Dozing {
				rust = true
			}
			continue
		}
		return false
	}
	return rust
}

// bareForRust: a monster of rust next to the player is stopped by an
// item, else fought with the gear on (taking a piece off there takes a
// turn next to it: of the rusts of a first try, a third came on those
// turns); with one 2 tiles off or more and no other enemy in sight
// (rustNear), the shield and the weapon come off; the rule to equip puts
// them on again once it is gone.
func (b *Bot) bareForRust(g *Game) (string, []string) {
	if g.wears(EffectNoRust) {
		return "", nil
	}
	for _, m := range g.visibleEnemies() {
		if _, ok := m.ability(AbilityRust); ok && !m.Sealed && chebyshev(m.Pos, g.Player) == 1 {
			if a, ok := b.stopper(g, m); ok {
				return b.take(g, &a)
			}
			return "", nil
		}
	}
	if !rustNear(g) {
		// Gone, or another enemy in sight: the gear taken off goes on
		// again at once (fought bare, the first try lost 14 HP a run to
		// the others that came).
		for len(b.rustOff) > 0 {
			it := b.rustOff[0]
			if !slices.Contains(g.Inventory, it) || it.Equipped || g.equipped(it.Def.Category) != nil {
				b.rustOff = b.rustOff[1:]
				continue
			}
			return b.use(it, commandEquip)
		}
		return "", nil
	}
	for _, c := range []Category{CategoryShield, CategoryWeapon} {
		if it := g.equipped(c); it != nil && !it.Cursed {
			b.rustOff = append(b.rustOff, it)
			return b.use(it, commandUnequip)
		}
	}
	return "", nil
}
