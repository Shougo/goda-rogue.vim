package rogue

import (
	"slices"
	"strconv"
)

// The known items that help with no enemy at hand (Shougo 2026-12-22:
// can the bot's use of its items be made better?). No rule used them: the
// bots carried a scroll of メッキ, 祝福, 印増大 or 白紙, or a 胃拡張の種,
// till they died, or gave it up for the next find. Careful 400 runs
// (rl..rl4), with useAtFoot and the staffs worth all their charges
// (worth): gogofar cleared 156 -> 202, far 50F 176 -> 199, forget 200 ->
// 219, cave 345 -> 357, gogo 286 -> 291; far 50F, the weapon reached 50F
// at +2.9 for +1.9, the shield at +2.6 for +2.1.

// useKnown uses one of them, none awake in sight and the head clear: what
// makes the player or its gear better for good first (betterNow), then a
// larger pot, a blessing (toBless), an onigiri when food runs short, and
// a scroll of 白紙 written as one of upgrade; and early on a floor
// (floorUse) the scrolls that work on the floor.
func (b *Bot) useKnown(g *Game) (string, []string) {
	if foesAwake(g) || g.Confused > 0 || g.Blind > 0 {
		return "", nil
	}
	full := len(g.Inventory) >= g.Dungeon.Rules.Capacity
	has := func(e Effect) *Item { return carried(g, func(it *Item) bool { return b.known(g, it, e) }) }
	if it := carried(g, func(it *Item) bool { return b.betterNow(g, it) != "" }); it != nil {
		return b.use(it, b.betterNow(g, it))
	}
	if it := has(EffectPotUp); it != nil && b.potToGrow(g) != nil {
		return b.use(it, commandRead)
	}
	if it := has(EffectBless); it != nil {
		// (Kept for a growth or a 復活の草 while there is room.)
		if to := b.toBless(g); to != nil && (full || b.growth(g, to) || to.Def.Category == CategoryGrass && b.known(g, to, EffectRevive)) {
			return b.use(it, commandRead)
		}
	}
	if it := has(EffectOnigiri); it != nil && foodTotal(g) < foodLow && b.toOnigiri(g, it) != nil {
		return b.use(it, commandRead)
	}
	if it := has(EffectBlank); it != nil && b.toWrite(g) != "" {
		return b.use(it, commandRead)
	}
	if g.FloorTurns >= floorUse || g.inShop(g.Player) {
		return "", nil
	}
	if it := has(EffectGather); it != nil {
		return b.use(it, commandRead)
	}
	if it := has(EffectTraps); it != nil && b.Lure && g.trapsShared() {
		return b.use(it, commandRead)
	}
	if len(g.Inventory) >= g.Dungeon.Rules.Capacity-1 {
		// (They help little: read to make room.)
		for _, e := range []Effect{EffectPrevent, EffectNoTraps, EffectSeer} {
			if it := has(e); it != nil {
				return b.use(it, commandRead)
			}
		}
	}
	return "", nil
}

// floorUse is the turns on a floor within which the bots read the scrolls
// that work on the whole of it.
const floorUse = 100

// betterNow is the command to use it with if it is one known to make the
// gear worn or the player better for good at once, other than those of
// boost: a seed of 胃拡張, a scroll of メッキ or 印増大 with gear worn to
// take it; "" if not.
func (b *Bot) betterNow(g *Game, it *Item) string {
	worn := func(kind string) bool {
		return slices.ContainsFunc(g.Inventory, func(o *Item) bool {
			return o.Equipped && !o.ForSale && choosers[kind].valid(g, o)
		})
	}
	switch {
	case b.known(g, it, EffectMaxFull):
		return commandDrink
	case b.known(g, it, EffectPlate) && worn(promptPlate), b.known(g, it, EffectMoreSlots) && worn(promptSlot):
		return commandRead
	}
	return ""
}

// useAtFoot is the command to use it, on the floor, where it lies, with a
// full inventory: what boost or useKnown would use at once, so that
// nothing carried is left for it; "" to swap for it or walk on. What
// waits in boost (for a pot of 祝福, or for the strength to come back)
// is not used up here.
func (b *Bot) useAtFoot(g *Game, it *Item) string {
	if spoiled(it) {
		return ""
	}
	if cmd := b.betterNow(g, it); cmd != "" {
		return cmd
	}
	if b.known(g, it, EffectGather) && !foesAwake(g) {
		return commandRead
	}
	if !it.Blessed && growthFirst(g) && blessPot(g) != nil {
		return ""
	}
	switch {
	case b.known(g, it, EffectStrength) && g.Strength >= g.MaxStrength,
		b.known(g, it, EffectMaxHP),
		it.Def.Category == CategoryGrass && b.known(g, it, Effect(MagicLevelUp)):
		return commandDrink
	case b.known(g, it, EffectUpWeapon) && g.equipped(CategoryWeapon) != nil,
		b.known(g, it, EffectUpShield) && g.equipped(CategoryShield) != nil:
		return commandRead
	}
	return ""
}

// potToGrow is the pot carried that a scroll of 壺増大 helps most, known:
// of synthesis, then of 強化, 祝福 and healing; nil if none.
func (b *Bot) potToGrow(g *Game) *Item {
	for _, e := range []Effect{EffectSynthesis, EffectStronger, EffectBlessPot, EffectHealPot} {
		if it := carried(g, func(it *Item) bool { return it.Def.Category == CategoryPot && b.known(g, it, e) }); it != nil {
			return it
		}
	}
	return nil
}

// toWrite is the name to write on a scroll of 白紙 with no enemy at hand:
// a scroll of upgrade whose kind is known, the shield's first; "" if
// none.
func (b *Bot) toWrite(g *Game) string {
	for _, e := range []Effect{EffectUpShield, EffectUpWeapon} {
		for _, def := range g.Dungeon.Items {
			if def.Category == CategoryScroll && def.Effect == e && g.identified[def.ID] && !g.pointless(nil, def) {
				return def.Name
			}
		}
	}
	return ""
}

// toOnigiri is the item carried, not scroll (the one read), the bot
// would turn into an onigiri: the one worth least; nil if none.
func (b *Bot) toOnigiri(g *Game, scroll *Item) *Item {
	low, _ := b.cheapest(g, func(it *Item) bool {
		return it != scroll && (it.Def.Category != CategoryFood || it.Def.Effect == EffectRotten)
	})
	return low
}

// answerKnown answers the prompt p of a scroll useKnown reads: the item,
// or the name of the scroll of 白紙; "" for the answers of answer.
func (b *Bot) answerKnown(g *Game, p *Prompt) (string, []string) {
	var it *Item
	switch p.kind {
	case promptBlank:
		if name := b.toWrite(g); name != "" && !foesAwake(g) {
			return "name", []string{name}
		}
	case promptBless:
		if !slices.ContainsFunc(p.targets, (*Item).curseKnown) {
			it = b.toBless(g)
		}
	case promptPotUp:
		it = b.potToGrow(g)
	case promptOnigiri:
		it = b.toOnigiri(g, p.scroll)
	}
	return chooseItem(p, it)
}

// chooseItem chooses it among the targets of p; "" if it is not there.
func chooseItem(p *Prompt, it *Item) (string, []string) {
	if i := slices.Index(p.targets, it); it != nil && i >= 0 {
		return "choose", []string{strconv.Itoa(i)}
	}
	return "", nil
}

// noUse are the effects of the scrolls the bots have no use for once
// known: worth nothing to them (worth); that of 罠 has one where the traps
// are shared (useKnown).
var noUse = []Effect{EffectEraseSeal, EffectDrain, EffectCurse, EffectTraps, EffectNoPickup, EffectMute}
