package rogue

// The bot and money thrown (お金投げ): it carries a pile of money, picked
// up instead of put in the purse, and throws it as an arrow it would
// shoot, before its arrows, and at an enemy next to it that a hit kills
// (shoot; Shougo 2026-12-16).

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

// moneyAtNext says whether the bot throws the money it at m next to the
// player: a hit kills it where a blow does not (its mean damage: no money
// spent on the weak, 13 throws a run of the cave without that), or m does
// harm next to the player (touchy), and a miss leaves no danger (Shougo
// 2026-12-16; a danger is answered otherwise).
func (b *Bot) moneyAtNext(g *Game, m *Monster, it *Item) bool {
	return moneyDamage(g, it) >= m.HP && (meanBlow(g, m) < float64(m.HP) || touchy(m)) && fightDeath(g, b.threats(g), g.HP, 1) < b.risk()
}

// touchAbilities are the abilities by which a monster next to the player
// does it a harm a blow does not: takes or spoils its items, curses,
// starves, sends away or holds it, puts it in a bad state, poisons it or
// drains its levels.
var touchAbilities = []AbilityName{
	AbilitySteal, AbilityRot, AbilityCurse, AbilityHunger, AbilityWarp, AbilityHold, AbilityRuin,
	AbilityRust, AbilityForget, AbilityStrip, AbilityAfflict, AbilityPoison, AbilityLevelDrain,
}

// touchy says whether m has one of touchAbilities, not sealed: the bot
// would rather not let it stand next to the player (Shougo 2026-12-16).
// Not a thief of money only: killed, it drops what it stole (the 盗人 of
// the first floors took 57% of the throws next to the bot, Shougo: no).
func touchy(m *Monster) bool {
	for _, n := range touchAbilities {
		if a, ok := m.ability(n); ok && !(n == AbilitySteal && a.Values[1] == stealGold) {
			return true
		}
	}
	return false
}
