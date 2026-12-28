package rogue

import (
	"cmp"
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
	return b.cheapest(g, func(it *Item) bool { return sellPrice(it) != 0 })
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
	return b.growth(g, it) || b.manyCard(g, it)
}

// manyWorth is what a manyCard is worth over its price (worth): more than
// anything else the bot may give up. By the price alone the bots gave up
// the strongest cards, the cheap ones first (転移草, 100 G, that answers 95%
// of the fights against many of the far): of 100 runs of far 50F, 48 left on
// the floor with a full bag and 35 given up for something else. Kept, on
// 800 runs, they got 1.0 +- 0.3 floors deeper, 267 -> 275 cleared; on 400
// of far 99F, 2.5 +- 1.3 deeper (2026-12-23).
const manyWorth = 100000

// manyCard says whether it is a card known to answer many enemies at once
// (manyRate), or 復活の草; not an empty staff.
func (b *Bot) manyCard(g *Game, it *Item) bool {
	if b.unsure(g, it) || it.Def.Category == CategoryStaff && it.Known && it.Charges == 0 {
		return false
	}
	if it.Def.Category == CategoryGrass && it.Def.Effect == EffectRevive {
		return true
	}
	r := g.Dungeon.DeckRates()
	return r != nil && r.ManyRate[it.Def.ID] >= manyRate
}

// A weapon or a shield much stronger than the one worn, bought early, is
// worn for long; the bots bought 3% of those they could have had: most
// needed gold they had only in things to sell, and with next to no room
// left they bought cards alone (worthRoom), while Claude playing bought half.
// Selling for them, they cleared 1453 -> 1490 of 2800 runs (7 courses; won
// 121, lost 84), and on seeds not used to choose the rule 3414 -> 3492 of
// 7200 (18 courses). What is bought is 5 stronger, 2.7 ten floors on: the
// bots that do not buy find theirs on the floors (2026-12-24).
const (
	// gearGain is how much more than the one worn it must be worth
	// (gearWorth) to sell for it.
	gearGain = 4
	// spareRate is the most worth to the bot (worth) by gold a shop pays
	// of what it sells for the gold: a shop pays half the price, so what is
	// worth its price to it, not much more.
	spareRate = 3
	// baseGain puts a relic to merge into (relicBase) before all other
	// gear in a shop.
	baseGain = 1000
)

// gearToBuy is the weapon or the shield for sale in sight best over the one
// worn, by gearGain at least, that the bot can pay for with its gold and what
// it can spare (spare), on the first two thirds of the dungeon only (Shougo
// 2026-12-24: the gear counts early and midway); and what to sell first, nil
// for nothing. Not a cursed one (the price tells), nor for one worn that does
// not come off, nor where it would be gone on the floor below (losesItems).
// The bot that farms buys a relic better to merge into (relicBase) first,
// however little stronger and on any floor, if monsters of synthesis are
// ahead (Shougo 2026-12-29).
func (b *Bot) gearToBuy(g *Game) (gear, sell *Item) {
	if g.debt() > 0 || g.losesItems() {
		return nil, nil
	}
	late := g.Depth*3 > g.Dungeon.Floors*2
	best := 0.0
	for _, it := range g.Items {
		c := it.Def.Category
		if !it.ForSale || c != CategoryWeapon && c != CategoryShield || it.Cursed ||
			!g.IsSeen(it.Pos) || keepersSpot(g, it.Pos) || b.soldHere(g, it) {
			continue
		}
		gain := gearWorth(g, it)
		if worn := g.equipped(c); worn != nil {
			if worn.Cursed {
				continue
			}
			gain -= gearWorth(g, worn)
		}
		base := relicBase(g, it) && (gain >= gearGain || synthesisAhead(g))
		if base {
			// (The bot that farms: what its seals go into, before any
			// other gear.)
			gain = baseGain + baseScore(it)
		} else if late || gain < gearGain {
			continue
		}
		if gain <= best {
			continue
		}
		if low, ok := b.spare(g, g.buyPrice(it)-g.Gold); ok && (it.Pos != g.Player || base && low != nil) {
			// (A dash to where it sells may end on it: the bot forgot
			// it then, and spent the gold on something else.)
			gear, sell, best = it, low, gain
		}
	}
	if gear != nil && sell == nil && len(g.Inventory) >= g.Dungeon.Rules.Capacity {
		// For the room.
		if sell, _ = b.leastToSell(g); sell == nil {
			return nil, nil
		}
	}
	return gear, sell
}

// spare is what the bot sells first to have need more gold, nil for no need;
// false if what it can spare does not bring as much. It sells what is worth
// least to it for the gold, never a card for many (manyCard), what makes the
// player grow, what heals, a pot of synthesis, nor the food it needs to the
// end (foodNeed).
func (b *Bot) spare(g *Game, need int) (*Item, bool) {
	if need <= 0 {
		return nil, true
	}
	type offer struct {
		it   *Item
		gold int
		rate float64
	}
	var offers []offer
	for _, it := range g.Inventory {
		gold := sellPrice(it)
		if it.ForSale || it.Equipped || gold == 0 || b.manyCard(g, it) || b.growth(g, it) || b.known(g, it, EffectHeal) ||
			it.Def.Category == CategoryPot && b.known(g, it, EffectSynthesis) {
			continue
		}
		if rate := b.worth(g, it, false) / float64(gold); rate <= spareRate {
			offers = append(offers, offer{it, gold, rate})
		}
	}
	slices.SortStableFunc(offers, func(x, y offer) int {
		return cmp.Or(cmp.Compare(x.rate, y.rate), cmp.Compare(y.gold, x.gold))
	})
	var sell []offer
	sum := 0
	food, least := foodTotal(g), int(max(b.foodNeed(g), foodHigh))
	for _, o := range offers {
		if sum >= need {
			break
		}
		if d := o.it.Def; d.Category == CategoryFood && d.Effect != EffectRotten {
			if food-d.Strength < least {
				continue
			}
			food -= d.Strength
		}
		sell, sum = append(sell, o), sum+o.gold
	}
	if sum < need {
		return nil, false
	}
	// Not what the others make up for, unless worth nothing.
	for i := len(sell) - 1; i >= 0; i-- {
		if sell[i].rate > 0 && sum-sell[i].gold >= need {
			sum -= sell[i].gold
			sell = slices.Delete(sell, i, i+1)
		}
	}
	return sell[0].it, true
}
