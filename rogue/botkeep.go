package rogue

import "slices"

// The cards in a pot of keeping (保存). What is in one is used where it is,
// in one turn (inPotCommands), as a player does: the pot is a bag of more
// slots. The bot is short of slots, not of a better choice of what to
// carry: on far 50F, ten slots more filled with grasses, scrolls and
// staffs and gave 280 clears of 400 for 219, while other worths of them,
// by what each saves in real fights too, gave none (2026-12-22).

// keepPot says whether p is a pot of keeping the bot can use what is in.
func keepPot(g *Game, p *Item) bool {
	return p.Def.Category == CategoryPot && p.Def.Effect == EffectKeep && g.identified[p.Def.ID] && !p.ForSale && !spoiled(p)
}

// inHand returns what the player carries, and after it what is in its
// pots of keeping.
func inHand(g *Game) []*Item {
	its := g.Inventory
	for _, p := range g.Inventory {
		if len(p.Contents) > 0 && keepPot(g, p) {
			// (Never into the array of the inventory.)
			its = append(its[:len(its):len(its)], p.Contents...)
		}
	}
	return its
}

// potOf returns the pot of keeping it is in, or nil.
func potOf(g *Game, it *Item) *Item {
	for _, p := range g.Inventory {
		if keepPot(g, p) && slices.Contains(p.Contents, it) {
			return p
		}
	}
	return nil
}

// keptCard says whether the bot uses it as well in a pot of keeping as
// out of it: a card it knows that answers a danger (answerCard), where
// the deck of the dungeon has rates. Not a grass of 復活, which brings no
// one back from a pot.
func (b *Bot) keptCard(g *Game, it *Item) bool {
	return deckRatesOf(g.Dungeon.ID) != nil && slices.Contains(deckCategories, it.Def.Category) && it.Def.Effect != EffectRevive &&
		!it.ForSale && !spoiled(it) && g.identified[it.Def.ID] && answerCard(g, it)
}

// keptSlot is what a free slot of a pot of keeping is worth to the bot,
// as the price of an item: about a card it would have to give up.
const keptSlot = 60

// keepWorth is the worth of p, a pot of keeping: its free slots, and what
// is in it.
func (b *Bot) keepWorth(g *Game, p *Item) float64 {
	charges := unknownCharges
	if p.Known {
		charges = p.Charges
	}
	w := float64(keptSlot * max(charges-len(p.Contents), 0))
	for _, it := range p.Contents {
		w += b.worth(g, it, true)
	}
	return w
}
