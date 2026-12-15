package rogue

// The bot and money thrown (お金投げ): it carries a pile of money, picked
// up instead of put in the purse, and throws it at an enemy next to it
// in a danger (Shougo 2026-12-16).

// moneyPiles is how many piles of money the bots carry to throw: one,
// for a slot of the inventory.
const moneyPiles = 1

// wantsPile says whether the bot would carry it, money: it carries fewer
// piles than moneyPiles, and has room left.
func wantsPile(g *Game, it *Item) bool {
	if it.Def.Category != CategoryMoney || it.ForSale || it.Stuck || g.NoPickup || len(g.Inventory) >= g.Dungeon.Rules.Capacity {
		return false
	}
	n := 0
	for _, o := range g.Inventory {
		if o.Def.Category == CategoryMoney && !o.ForSale {
			n++
		}
	}
	return n < moneyPiles
}

// pickPile picks up the money under the player to throw (wantsPile),
// instead of putting it in the purse (purseFoot).
func (b *Bot) pickPile(g *Game) (string, []string) {
	if it := g.foot(); it == nil || !wantsPile(g, it) {
		return "", nil
	}
	return "pickup", nil
}

// moneyDamage is the damage of the money it thrown (game: hitWith).
func moneyDamage(g *Game, it *Item) int {
	return max(it.Amount/g.Dungeon.Rules.GoldThrow, 1)
}

// moneyThrowDeath is the chance after throwing the money it at m next to
// the player: if it hits, its damage, whatever the defense of m.
func moneyThrowDeath(g *Game, ms []*Monster, m *Monster, it *Item) float64 {
	miss := fightDeath(g, ms, g.HP, 1)
	if m.room() > 0 {
		// (One of synthesis swallows it.)
		return miss
	}
	hit := throwHit(g)
	return hit*fightDeath(g, hurt(ms, m, moneyDamage(g, it)), g.HP, 1) + (1-hit)*miss
}
