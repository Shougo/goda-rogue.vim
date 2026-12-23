package rogue

import (
	"math"
	"slices"
)

// In a shop with a full bag: of 100 runs of far 50F, the bots left 307
// cards for many enemies in the shops (復活の草, 無敵草...), 211 of them with
// the gold to pay and something worth less in the bag, only for want of room
// (2026-12-23). A player sells what it needs least there, and buys.

// leastToSell is the item the bot values least of those it carries that a
// shop buys, and its worth; nil if none. Not a bracelet or equipment better
// than that worn (worth without end).
func (b *Bot) leastToSell(g *Game) (*Item, float64) {
	var low *Item
	lw := math.Inf(1)
	for _, it := range g.Inventory {
		if it.ForSale || it.Equipped || sellPrice(it) == 0 {
			continue
		}
		if w := b.worth(g, it, false); w < lw {
			low, lw = it, w
		}
	}
	return low, lw
}

// sellFor sells low in the shop, to make room for goods: on a tile of the
// shop with nothing on it (none can be put down on another), where it walks
// first.
func (b *Bot) sellFor(g *Game, low *Item) (string, []string) {
	free := func(p Point) bool {
		_, ok := g.ItemAt(p)
		return g.inShop(p) && g.IsSeen(p) && !ok && !g.stairsAt(p) && !keepersSpot(g, p)
	}
	if !free(g.Player) {
		return b.walk(g, free)
	}
	if b.soldOn != g.Level {
		b.sold, b.soldOn = nil, g.Level
	}
	b.sold = append(b.sold, low)
	b.plan = []botStep{{item: low}, {label: commandDrop}, {label: phrase("売る")}}
	return "inventory", nil
}

// soldHere says whether the bot sold it on this floor: not bought back.
func (b *Bot) soldHere(g *Game, it *Item) bool {
	return b.soldOn == g.Level && slices.Contains(b.sold, it)
}

// manyRate is the least rate at which a card answers the fights against
// many enemies (DeckRates.ManyRate) to be worth room in a full bag
// (worthRoom), and dearKind the least price of a kind not known.
const (
	manyRate = 0.5
	dearKind = 500
)

// worthRoom says whether the bot buys it with next to no room left: only a
// card that answers many enemies at once, or 復活の草; what makes the player
// grow; or something it does not know, dear (so none of the bad ones).
// Buying whatever was worth more than the least it carried, it bought and
// sold ten times a run, arrows first, and had no gold left for these in the
// shops below: far 50F, 400 runs, 114 cleared before, 124 so, 143 with
// these only; on seeds not used to choose the rule, 110 -> 125, and
// gogofar 150 -> 172 (2026-12-23).
func (b *Bot) worthRoom(g *Game, it *Item) bool {
	switch it.Def.Category {
	case CategoryGrass, CategoryScroll, CategoryStaff:
	default:
		return false
	}
	if b.unsure(g, it) {
		return it.Def.Price >= dearKind
	}
	if b.growth(g, it) || it.Def.Effect == EffectRevive {
		return true
	}
	r := deckRatesOf(g.Dungeon.ID)
	return r != nil && r.ManyRate[it.Def.ID] >= manyRate
}
