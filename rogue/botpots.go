package rogue

import "slices"

// The pots tried, used as a player uses them (Shougo 2026-12-11: rules
// nearer a human's). With Bot.ProbePots, the bots pick the pots not known
// up and try them (probePot); then, by kind:
//
//   - 識別 (鑑定): the items it is unsure of go in, known there.
//   - 強化: the weapon worn and the shield come off and go in, stronger.
//   - 解呪: the cursed items not worn go in, uncursed.
//
//     Nothing comes out of these but by breaking them (Shougo
//     2026-12-11): with nothing more to put in, or no room, the pot is
//     thrown at a wall (breakPot), and the rules to pick up and to equip
//     do the rest.
//   - 眠り and 煙: thrown at an enemy, an answer to a danger (cloudDeath),
//     as a scroll of the room: the cloud spares the player (Shougo
//     2026-12-11).
//   - 合成, お香, 回復: as before (botsynth.go, botheal.go).
//   - The others are of no use to the bots (useless): dropped when the
//     room is wanted, what is in them with them.

// defaultSkipPots are the pots tried the bots do not use (Bot.SkipPots):
// none. (When the cloud reached the player too, the pots of a cloud were
// skipped: thrown only where it did not, they cost far's careful bot 11
// of 400 clears, 2026-12-11.)
var defaultSkipPots []Effect

// changingPot says whether it is a pot known to the player of a kind the
// bots put items in to change them and take them out (usePot).
func changingPot(g *Game, it *Item) bool {
	if it.Def.Category != CategoryPot || !g.identified[it.Def.ID] || slices.Contains(g.skipPots, it.Def.Effect) {
		return false
	}
	switch it.Def.Effect {
	case EffectAppraise, EffectStronger, EffectClearPot:
		return true
	}
	return false
}

// cloudPot says whether it is a pot known to the player that brings a
// cloud on the room where it breaks (眠り, 煙).
func cloudPot(g *Game, it *Item) bool {
	if it.Def.Category != CategoryPot || !g.identified[it.Def.ID] || slices.Contains(g.skipPots, it.Def.Effect) {
		return false
	}
	return it.Def.Effect == EffectSleepPot || it.Def.Effect == EffectSmokePot
}

// fullPot says whether it, a pot, is known to have no room left.
func fullPot(it *Item) bool {
	return it.Known && len(it.Contents) >= it.Charges
}

// keptTried says whether the bots with ProbePots keep it, a pot known
// (useless): one they use, with room left.
func keptTried(g *Game, it *Item) bool {
	return cloudPot(g, it) || changingPot(g, it)
}

// usePot is a step of using a pot tried (ProbePots), with no enemy in
// sight and half the HP or more: it puts in the weapon or shield taken
// off for a pot of 強化, an item it is unsure of (識別) or a cursed one
// (解呪); takes off the weapon, then the shield, for a pot of 強化; and
// breaks a pot with something in it and nothing more to put in.
func (b *Bot) usePot(g *Game) (string, []string) {
	if !b.ProbePots || len(g.visibleEnemies()) > 0 || keeperInSight(g) || g.HP*2 < g.MaxHP {
		return "", nil
	}
	pot := func(e Effect) *Item {
		return carried(g, func(it *Item) bool {
			return changingPot(g, it) && it.Def.Effect == e && !fullPot(it) && !it.curseKnown()
		})
	}
	putIn := func(p, it *Item) (string, []string) {
		if b.putForUse == nil {
			b.putForUse = map[*Item]bool{}
		}
		b.putForUse[it] = true
		return b.putIn(p, it)
	}
	up := pot(EffectStronger)
	if base := b.offForPot; base != nil {
		b.offForPot = nil
		if up != nil && !base.Equipped && slices.Contains(g.Inventory, base) {
			return putIn(up, base)
		}
	}
	if p := pot(EffectAppraise); p != nil {
		if it := carried(g, func(it *Item) bool {
			return !it.Equipped && it.Def.Category != CategoryPot && b.unsure(g, it)
		}); it != nil {
			return putIn(p, it)
		}
	}
	if p := pot(EffectClearPot); p != nil {
		// (Not a pot: no pot goes in a pot.)
		if it := carried(g, func(it *Item) bool {
			return !it.Equipped && it.Def.Category != CategoryPot && it.curseKnown() && it.Cursed
		}); it != nil {
			return putIn(p, it)
		}
	}
	if up != nil {
		for _, c := range []Category{CategoryWeapon, CategoryShield} {
			if worn := g.equipped(c); worn != nil && !worn.Cursed {
				b.offForPot = worn
				return b.use(worn, commandUnequip)
			}
		}
	}
	// Nothing more to put in: what it put in comes out of the pot
	// broken (not a pot holding only what tried it: kept for later).
	if p := carried(g, func(it *Item) bool {
		return changingPot(g, it) && slices.ContainsFunc(it.Contents, func(x *Item) bool { return b.putForUse[x] })
	}); p != nil {
		return b.breakPot(g, p)
	}
	return "", nil
}

// potting says whether the bot took off the weapon or the shield of the
// category c to put it in a pot of 強化 (usePot): the rule to equip
// leaves c alone then.
func (b *Bot) potting(g *Game, c Category) bool {
	it := b.offForPot
	return it != nil && it.Def.Category == c && !it.Equipped && slices.Contains(g.Inventory, it)
}

// cloudDeath is the chance of dying after throwing a pot of the cloud e
// at m: it breaks on m, or past it where it falls (Game.throw), and the
// cloud comes on the enemies of the room (in a corridor, those next to
// where it breaks, potCloud); not on the player (Shougo 2026-12-11). In
// a room, the cloud comes whether the pot hits or not; in a corridor,
// only on a hit.
func cloudDeath(g *Game, ms []*Monster, m *Monster, e MagicEffect) float64 {
	if m.room() > 0 {
		// Swallowed by a monster of synthesis.
		return 1
	}
	room := g.Level.RoomAt(m.Pos)
	near := func(q Point) bool {
		if room >= 0 {
			return g.Level.RoomAt(q) == room
		}
		return chebyshev(q, m.Pos) <= 1
	}
	in := ms
	for _, o := range ms {
		if near(o.Pos) && !magicProof(o) {
			in = affected(g, in, o, e)
		}
	}
	if room >= 0 {
		return fightDeath(g, in, g.HP, 1)
	}
	hit := throwHit(g)
	return hit*fightDeath(g, in, g.HP, 1) + (1-hit)*fightDeath(g, ms, g.HP, 1)
}
