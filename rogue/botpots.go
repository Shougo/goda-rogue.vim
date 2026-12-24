package rogue

import (
	"math"
	"slices"
)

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
//   - 底抜け: an answer to a danger, thrown at an enemy (pitDeath): it
//     falls through the pit; or broken at the player's feet (pitFall):
//     the player falls to the next floor.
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
	case EffectAppraise, EffectStronger, EffectClearPot, EffectBlessPot, EffectSlotPot, EffectMendPot, EffectChange, EffectCash:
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

// pitPot says whether it is a pot of 底抜け known to the player: thrown
// at an enemy, it breaks there into a pit, and the enemy falls (pitAt).
func pitPot(g *Game, it *Item) bool {
	return it.Def.Category == CategoryPot && it.Def.Effect == EffectBottomless && g.identified[it.Def.ID] &&
		!slices.Contains(g.skipPots, it.Def.Effect)
}

// pitDeath is the chance of dying after throwing a pot of 底抜け at m:
// hit or missed, it breaks at m's feet (Game.missed), a pit opens and m
// falls through, gone; none where no pit opens under it (pitAt: water,
// stairs, a trap, a shop, the last floor) or a monster of synthesis
// swallows the pot.
func pitDeath(g *Game, ms []*Monster, m *Monster) float64 {
	if m.room() > 0 || m.Keeper || !pitOpens(g, m.Pos) {
		return 1
	}
	return fightDeath(g, slices.DeleteFunc(slices.Clone(ms), func(o *Monster) bool { return o == m }), g.HP, 1)
}

// pitOpens says whether a pot of 底抜け broken on p opens a pit there
// (pitAt), as far as the player knows.
func pitOpens(g *Game, p Point) bool {
	return g.Level.At(p).Walkable() && !g.stairsAt(p) && g.foundTrapAt(p) == nil && !g.inShop(p) && g.Depth < g.Dungeon.Floors
}

// pitFall is the answer of falling through a pot of 底抜け broken at the
// player's feet: thrown at a wall next to it, it breaks where the player
// stands (Game.throw), and the player falls to the next floor, a stairs
// it carries (Shougo 2026-12-11: an escape, strong against many). The
// face to throw at: none where no pit opens, or no wall is next to it.
// The chance is that of the fall killing it.
func pitFall(g *Game) (dir string, chance float64, ok bool) {
	if !pitOpens(g, g.Player) || g.Confused > 0 {
		return "", 0, false
	}
	if g.HP <= g.weakened(pitHurt(g)) {
		chance = 1
	}
	for _, name := range []string{g.Facing, "up", "right", "down", "left", "upleft", "upright", "downleft", "downright"} {
		d, found := Directions[name]
		if !found {
			continue
		}
		q := g.Player.Add(d)
		if (!g.clearFrom(g.Player, d) || !g.Level.At(q).Open()) && g.MonsterAt(q) == nil {
			return name, chance, true
		}
	}
	return "", 0, false
}

// fullPot says whether it, a pot, is known to have no room left.
func fullPot(it *Item) bool {
	return it.Known && len(it.Contents) >= it.Charges
}

// keptTried says whether the bots with ProbePots keep it, a pot known
// (useless): one they use, with room left.
func keptTried(g *Game, it *Item) bool {
	return cloudPot(g, it) || pitPot(g, it) || changingPot(g, it) || len(it.Contents) > 0 || spareBag(g, it)
}

// spareBag says whether it is the one empty pot the bots keep as a bag
// (store) of those of no other use: the one that holds most. (Kept all,
// the empty pots took the room of the rest: 2.2 pots carried on
// arriving on a floor of far, 3.6 with all, 2026-12-11.)
func spareBag(g *Game, it *Item) bool {
	bag := func(p *Item) bool {
		return len(p.Contents) == 0 && storePot(g, p, nil) && !changingPot(g, p) && !cloudPot(g, p) && !pitPot(g, p)
	}
	if it.ForSale || !bag(it) || !slices.Contains(g.Inventory, it) {
		return false
	}
	for _, p := range g.Inventory {
		if p != it && bag(p) && (p.Charges > it.Charges || p.Charges == it.Charges && slices.Index(g.Inventory, p) < slices.Index(g.Inventory, it)) {
			return false
		}
	}
	return true
}

// usePot is a step of using a pot tried (ProbePots), with no enemy in
// sight and half the HP or more: it puts in the weapon, shield or
// bracelet taken off for a pot of 強化, 印 or 修理; an item it is unsure
// of (識別), a cursed one (解呪), the grass, scroll, staff or food a
// blessing is worth most on now (祝福: toBless), what it has no use for
// (変化: another item at random; 換金: money); takes off the weapon, then the shield, for a pot of 強化 or 印,
// a cracked bracelet for one of 修理; and empties a pot with something
// put in to use and nothing more to put in (emptyPot).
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
	free := func(it *Item) bool {
		return !it.Equipped && !it.ForSale && it.Def.Category != CategoryPot && it.Def.Category != CategoryMoney
	}
	up, slot, mend := pot(EffectStronger), pot(EffectSlotPot), pot(EffectMendPot)
	slotted := func(it *Item) bool { return it.upgradable() && it.slots() < maxSlots }
	if base := b.offForPot; base != nil {
		b.offForPot = nil
		if !base.Equipped && slices.Contains(g.Inventory, base) {
			switch {
			case base.Def.Category == CategoryBracelet:
				if mend != nil {
					return putIn(mend, base)
				}
			case up != nil:
				return putIn(up, base)
			case slot != nil && slotted(base):
				return putIn(slot, base)
			}
		}
	}
	if p := pot(EffectAppraise); p != nil {
		// (A bracelet first: many never tell themselves worn. Shougo
		// 2026-12-14; the inventory sorted puts them before the other
		// kinds not known already.)
		if it := carried(g, func(it *Item) bool { return free(it) && b.unsure(g, it) && it.Def.Category == CategoryBracelet }); it != nil {
			return putIn(p, it)
		}
		if it := carried(g, func(it *Item) bool { return free(it) && b.unsure(g, it) }); it != nil {
			return putIn(p, it)
		}
	}
	if p := pot(EffectClearPot); p != nil {
		// (Not a pot: no pot goes in a pot.)
		if it := carried(g, func(it *Item) bool { return free(it) && it.curseKnown() && it.Cursed }); it != nil {
			return putIn(p, it)
		}
	}
	if p := pot(EffectBlessPot); p != nil {
		if it := b.toBless(g); it != nil {
			return putIn(p, it)
		}
	}
	for _, e := range []Effect{EffectChange, EffectCash} {
		if p := pot(e); p != nil {
			if it := carried(g, func(it *Item) bool { return free(it) && useless(g, it) }); it != nil {
				return putIn(p, it)
			}
		}
	}
	if up != nil || slot != nil {
		cats := []Category{CategoryWeapon, CategoryShield}
		if up != nil {
			// Upgrades to the shield first (Shougo 2026-12-17).
			cats = []Category{CategoryShield, CategoryWeapon}
		}
		for _, c := range cats {
			if worn := g.equipped(c); worn != nil && !worn.Cursed && (up != nil || slotted(worn)) {
				b.offForPot = worn
				return b.use(worn, commandUnequip)
			}
		}
	}
	if mend != nil {
		if worn := carried(g, func(it *Item) bool {
			return it.Equipped && it.Def.Category == CategoryBracelet && it.Cracks > 0 && !it.Cursed
		}); worn != nil {
			b.offForPot = worn
			return b.use(worn, commandUnequip)
		}
	}
	// Nothing more to put in: what it put in comes out of the pot
	// broken (not a pot holding only what tried it: kept for later).
	if p := carried(g, func(it *Item) bool {
		return changingPot(g, it) && slices.ContainsFunc(it.Contents, func(x *Item) bool { return b.putForUse[x] })
	}); p != nil {
		return b.emptyPot(g, p)
	}
	return "", nil
}

// growthFirst says whether the bots put growth first in blessing: in the
// first half of the dungeon, as synthesis (growing).
func growthFirst(g *Game) bool { return g.Depth*2 < g.Dungeon.Floors }

// blessPot returns the pot of 祝福 the bot carries, known, with room and
// not known to be cursed, or nil.
func blessPot(g *Game) *Item {
	return carried(g, func(it *Item) bool {
		return changingPot(g, it) && it.Def.Effect == EffectBlessPot && !fullPot(it) && !it.curseKnown()
	})
}

// toBless is the grass, scroll, staff or food the bot carries that a
// blessing is worth most on now (usePot; Shougo 2026-12-18: not by its
// price). A blessing is one more use of it (a staff, two: blessedStaff),
// so an answer is worth what that use adds to the score of the hand
// (handScore: the fights in a row it answers, against one and against
// many, the weaker of the two: the balance of the hand now), by the
// rates of the deck of the dungeon; one that adds nothing is not
// blessed. As the growth of the gear by synthesis (an answer is used up,
// a growth stays), what makes the player stronger for good (growth) comes
// first in the first half of the dungeon (growthFirst), last in the
// second; food while it holds little (foodWorth) before the answers.
func (b *Bot) toBless(g *Game) *Item {
	first := growthFirst(g)
	r := g.Dungeon.DeckRates()
	var cards []DeckCard
	base := 0.0
	if r != nil {
		cards = b.handCards(g)
		base = r.handScore(g, cards)
	}
	var best *Item
	most, top := 0.0, -2
	for _, it := range g.Inventory {
		switch it.Def.Category {
		case CategoryGrass, CategoryScroll, CategoryStaff, CategoryFood:
		default:
			continue
		}
		if it.Def.Effect == EffectSuck {
			// (Blessed, it is used up all the same: spares.)
			continue
		}
		if it.Equipped || it.ForSale || it.Blessed || spoiled(it) || it.Def.Effect == EffectRotten || useless(g, it) {
			continue
		}
		if it.Def.Category == CategoryStaff && it.Known && it.Charges == 0 {
			continue
		}
		var rank int
		var w float64
		switch {
		case b.growth(g, it):
			rank, w = -1, 1
			if first {
				rank = 3
			}
		case it.Def.Category == CategoryFood:
			if foodWorth(g, it, b.foodNeed(g)) <= 1 {
				continue
			}
			rank, w = 2, foodWorth(g, it, b.foodNeed(g))
		case r != nil:
			// One more use of it, in the hand.
			c := b.cardOf(g, it)
			c.Uses = 1
			if it.Def.Category == CategoryStaff {
				c.Uses = 100 / blessedStaff
			}
			rank, w = 1, r.handScore(g, append(slices.Clone(cards), c))-base
			if w <= 0 {
				continue
			}
		default:
			// (No rates of the deck: by its worth.)
			rank, w = 0, b.worth(g, it, false)
			if math.IsInf(w, 1) || w <= 0 {
				continue
			}
		}
		if rank > top || rank == top && w > most {
			best, most, top = it, w, rank
		}
	}
	return best
}

// storePot says whether pot is a pot known to the bot with room, to keep
// it in (it nil: anything) as in a bag (store): one that leaves it as it
// is, or better (Shougo 2026-12-11: any pot holds what is rarely used;
// it comes out by breaking it). Not one it uses to change items, of
// those it has something to put in, nor one of synthesis, healing,
// incense, 底抜け, 変化 or 換金 (they take what is put in).
func storePot(g *Game, pot, it *Item) bool {
	if pot.Def.Category != CategoryPot || !g.identified[pot.Def.ID] || !pot.Known && pot.Charges <= len(pot.Contents) ||
		len(pot.Contents) >= pot.Charges || pot.curseKnown() || pot.ForSale {
		return false
	}
	var c Category
	if it != nil {
		c = it.Def.Category
	}
	switch pot.Def.Effect {
	case EffectKeep, EffectPlain, EffectSleepPot, EffectSmokePot, EffectAppraise, EffectClearPot, EffectMendPot,
		EffectBlessPot, EffectStronger, EffectSlotPot:
		return true
	case EffectWeaker:
		return it == nil || c != CategoryWeapon && c != CategoryShield && c != CategoryStaff
	case EffectCursePot:
		return it == nil || !it.cursable()
	}
	return false
}

// storable says whether the bot keeps it in a pot when the inventory is
// full (store): what it rarely uses. Food but the last one (it comes out
// when the bot is hungry: unstore), a bracelet not worn. (Not a weapon
// nor a shield: in a pot, they were not merged, 0.36 merges a run of
// far 50F -> 0.29, 2026-12-11.)
func (b *Bot) storable(g *Game, it *Item) bool {
	if it.Equipped || it.ForSale || useless(g, it) {
		return false
	}
	switch it.Def.Category {
	case CategoryFood:
		n := 0
		for _, o := range g.Inventory {
			if o.Def.Category == CategoryFood && !o.ForSale && !spoiled(o) {
				n++
			}
		}
		return n > 1 && !spoiled(it)
	case CategoryBracelet:
		return !math.IsInf(b.worth(g, it, false), 1)
	case CategoryWeapon, CategoryShield:
		// (StoreMore) A material, or a base, to merge later.
		return b.StoreMore && it.Known && g.equipped(it.Def.Category) != nil
	case CategoryGrass, CategoryScroll, CategoryStaff:
		// (StoreMore) A ward: a card known that answers no fight.
		return b.StoreMore && g.identified[it.Def.ID] && !answerCard(g, it)
	}
	return false
}

// answerCard says whether it, known, answers fights by the rates of the
// deck of the dungeon (1% of those against one or two, or against many,
// or more), or heals: the cards StoreMore never puts in a pot.
func answerCard(g *Game, it *Item) bool {
	if it.Def.Effect == EffectHeal {
		return true
	}
	r := g.Dungeon.DeckRates()
	return r == nil || max(r.One[it.Def.ID], r.ManyRate[it.Def.ID]) >= 0.01
}

// store puts what the bot rarely uses in a pot kept as a bag (storePot),
// when the inventory is full and something it wants is in sight, with
// no enemy in sight: a slot for it, before dropping anything (tidy). The
// pot of keeping first, then those it does not use otherwise. The cards
// it uses in a pot of keeping (keptCard) go in one of those only.
func (b *Bot) store(g *Game) (string, []string) {
	if !b.ProbePots || len(g.Inventory) < g.Dungeon.Rules.Capacity || g.inShop(g.Player) || len(g.visibleEnemies()) > 0 {
		return "", nil
	}
	if !slices.ContainsFunc(g.Items, func(it *Item) bool {
		return g.IsSeen(it.Pos) && !it.ForSale && it.Def.Category != CategoryMoney && !useless(g, it)
	}) {
		return "", nil
	}
	rank := func(p *Item) int {
		switch {
		case p.Def.Effect == EffectKeep:
			return 0
		case !changingPot(g, p) && !cloudPot(g, p):
			return 1
		case cloudPot(g, p):
			return 3
		}
		return 2
	}
	var pick, into *Item
	for _, it := range g.Inventory {
		card := b.keptCard(g, it)
		if !card && !b.storable(g, it) {
			continue
		}
		for _, p := range g.Inventory {
			if storePot(g, p, it) && (!card || p.Def.Effect == EffectKeep) && (into == nil || rank(p) < rank(into)) {
				pick, into = it, p
			}
		}
	}
	if pick == nil {
		return "", nil
	}
	return b.putIn(into, pick)
}

// unstore takes the food the bot stored in a pot (store, bank) when it
// is hungry with no food out of pots, no enemy in sight: eaten in a pot
// of keeping, the others broken, to pick it up and eat.
func (b *Bot) unstore(g *Game) (string, []string) {
	if !b.ProbePots || g.Fullness*100 > g.Dungeon.Rules.Fullness*15 || len(g.visibleEnemies()) > 0 || g.inShop(g.Player) {
		return "", nil
	}
	if slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def.Category == CategoryFood && !it.ForSale && !spoiled(it) }) {
		return "", nil
	}
	food := func(x *Item) bool { return x.Def.Category == CategoryFood && !spoiled(x) }
	// (A pot of keeping first: it stays.)
	if p := carried(g, func(p *Item) bool {
		return p.Def.Category == CategoryPot && p.Def.Effect == EffectKeep && g.identified[p.Def.ID] && slices.ContainsFunc(p.Contents, food)
	}); p != nil {
		// Eaten in the pot, as a player does (issue #6: a pot of
		// keeping of four onigiri, eaten from 16F on, none taken out).
		return b.takeOutOf(p, p.Contents[slices.IndexFunc(p.Contents, food)], commandEat)
	}
	if p := carried(g, func(p *Item) bool {
		return p.Def.Category == CategoryPot && slices.ContainsFunc(p.Contents, food)
	}); p != nil {
		return b.emptyPot(g, p)
	}
	return "", nil
}

// bank puts food in a pot of keeping, with no enemy in sight, the
// inventory full or not: all but the food that fills least, the most
// filling first (issue #6: a player kept four big onigiri in one from 3F
// to the end, and swapped an onigiri in it for a big one). The bot eats
// from it in the pot (unstore).
func (b *Bot) bank(g *Game) (string, []string) {
	if !b.ProbePots || len(g.visibleEnemies()) > 0 || g.inShop(g.Player) {
		return "", nil
	}
	pot := carried(g, func(p *Item) bool {
		return p.Def.Category == CategoryPot && p.Def.Effect == EffectKeep && storePot(g, p, nil)
	})
	if pot == nil {
		return "", nil
	}
	var foods []*Item
	for _, it := range g.Inventory {
		if it.Def.Category == CategoryFood && !it.ForSale && !spoiled(it) && it.Def.Effect != EffectRotten {
			foods = append(foods, it)
		}
	}
	if len(foods) < 2 {
		return "", nil
	}
	slices.SortStableFunc(foods, func(x, y *Item) int { return y.Def.Strength - x.Def.Strength })
	return b.putIn(pot, foods[0])
}

// unkeep takes out of a pot of keeping what the bot stored in it (store),
// with no enemy in sight: anything but food (bank) and the cards it uses
// there (keptCard), with room for it and one more (store puts in with the
// inventory full only); a bracelet with none worn, with room for it.
// (Shougo 2026-12-11.)
func (b *Bot) unkeep(g *Game) (string, []string) {
	room := g.Dungeon.Rules.Capacity - len(g.Inventory)
	if !b.ProbePots || room < 1 || len(g.visibleEnemies()) > 0 || g.inShop(g.Player) {
		return "", nil
	}
	worn := slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Equipped && it.Def.Category == CategoryBracelet })
	for _, p := range g.Inventory {
		if p.Def.Category != CategoryPot || p.Def.Effect != EffectKeep || p.ForSale || !g.identified[p.Def.ID] {
			continue
		}
		for _, x := range p.Contents {
			if x.Def.Category == CategoryFood || b.keptCard(g, x) {
				continue
			}
			if room >= 2 || !worn && x.Def.Category == CategoryBracelet {
				return b.takeOutOf(p, x, commandTakeOut)
			}
		}
	}
	return "", nil
}

// takeOutOf plans to do command (出す, or a use) with it in pot, a pot of
// keeping: the inventory, the pot, 見る, it, command.
func (b *Bot) takeOutOf(pot, it *Item, command string) (string, []string) {
	b.plan = []botStep{{item: pot}, {label: commandLook}, {item: it}, {label: command}}
	return "inventory", nil
}

// potting says whether the bot took off the weapon or the shield of the
// category c to put it in a pot of 強化 (usePot): the rule to equip
// leaves c alone then.
func (b *Bot) potting(g *Game, c Category) bool {
	it := b.offForPot
	return it != nil && it.Def.Category == c && !it.Equipped && slices.Contains(g.Inventory, it)
}

// cloudDeath is the chance of dying after throwing a pot of the cloud e
// at m: hit or missed, it breaks at m's feet (Game.missed), and the
// cloud comes on the enemies of the room (in a corridor, those next to
// m, potCloud); not on the player (Shougo 2026-12-11).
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
	return fightDeath(g, in, g.HP, 1)
}

// emptyPot gets what is in pot out: a pot of 祝福 by a scroll of 吸い出し
// known, if it carries one, to bless again (Shougo 2026-12-18: the best
// pot to read it on); else it breaks the pot.
func (b *Bot) emptyPot(g *Game, pot *Item) (string, []string) {
	if pot.Def.Effect == EffectBlessPot && changingPot(g, pot) {
		if s := carried(g, func(it *Item) bool { return b.known(g, it, EffectSuck) && !it.curseKnown() }); s != nil {
			action, args := b.use(s, commandRead)
			b.plan = append(b.plan, botStep{item: pot})
			return action, args
		}
	}
	return b.breakPot(g, pot)
}
