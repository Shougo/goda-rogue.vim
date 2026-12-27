package rogue

// The bot and its items: shooting, boosting, lighting, what it keeps,
// trades and throws away.

import (
	"math"
	"slices"
)

// shoot shoots arrows at an enemy in a line from the player, not next to
// it, within an arrow's range, nothing in between; a pile of money
// carried it throws first, instead of an arrow (Shougo 2026-12-16), and
// at an enemy next to it too when a hit kills it and a miss is no
// danger (moneyAtNext). A monster of synthesis
// that sucks the gear in (sucker), with room left, it fills first with
// arrows, or with an item of no use without them (FillSuckers): full, it
// takes nothing (the bots lost the weapon worn to a 混ぜ主 143 times in
// 400 runs of far 50F, and died bare-handed 5 times).
//
// With an awake enemy next to the player, it shoots none farther off
// (pressed): a bot on far 24F shot at a 砲台 with a 大猪 and a 鬼 beating
// it to death (51 of 493 deaths shot so in their last 15 actions).
func (b *Bot) shoot(g *Game) (string, []string) {
	arrows := g.equipped(CategoryArrow)
	if arrows != nil && arrows.ForSale {
		// (Not paid for: they cannot be shot.)
		arrows = nil
	}
	pile := carried(g, func(it *Item) bool { return it.Def.Category == CategoryMoney })
	var junk *Item
	if arrows == nil && b.FillSuckers {
		junk = junkToThrow(g)
	}
	antidote := carried(g, func(it *Item) bool { return b.known(g, it, EffectAntidote) })
	if arrows == nil && junk == nil && pile == nil && antidote == nil {
		return "", nil
	}
	count := 0
	if arrows != nil {
		count = arrows.Count
	}
	ms := g.visibleEnemies()
	pressed := slices.ContainsFunc(ms, func(m *Monster) bool {
		d := m.Pos.Sub(g.Player)
		return max(abs(d.X), abs(d.Y)) == 1 && !m.asleep()
	})
	for _, m := range ms {
		d := m.Pos.Sub(g.Player)
		n := max(abs(d.X), abs(d.Y))
		if pressed && n >= 2 {
			continue
		}
		// (With no arrows, the item of no use: none, a pile of money
		// carried, it fills nothing.)
		fill := b.FillSuckers && sucker(m) && !m.Dozing && (arrows != nil || junk != nil)
		money := pile != nil && !fill && !sendsBack(g, m, reflectAll) && m.room() == 0 &&
			(n >= 2 && b.wantsToShoot(g, m, count) || n == 1 && b.moneyAtNext(g, m, pile))
		// A grass of 解毒 kills one whose poison lowers the max strength
		// (lowersMax), next to the player too.
		cure := antidote != nil && lowersMax(m) && !m.asleep() && m.room() == 0 && !sendsBack(g, m, reflectAll)
		if !cure && !money && (!fill && (arrows == nil || !b.wantsToShoot(g, m, count) || m.room() > 0) || sendsBack(g, m, reflectArrows)) {
			// (One of synthesis swallows the arrow; a mirror sends it
			// back.)
			continue
		}
		if n < 2 && !fill && !money && !cure || n > throwRange || (d.X != 0 && d.Y != 0 && abs(d.X) != abs(d.Y)) {
			continue
		}
		step := Point{sign(d.X), sign(d.Y)}
		clear := true
		for p := g.Player; p.Add(step) != m.Pos; p = p.Add(step) {
			q := p.Add(step)
			if !g.clearFrom(p, step) || !g.Level.At(q).Walkable() || g.MonsterAt(q) != nil {
				clear = false
				break
			}
		}
		if !clear || !g.clearFrom(m.Pos.Sub(step), step) {
			continue
		}
		// An arrow that misses flies on: not with a shopkeeper or an
		// ally behind the enemy (a shopkeeper hit calls it a thief).
		behind := false
		for p, i := m.Pos, n; i < throwRange && g.clearFrom(p, step) && g.Level.At(p.Add(step)).Walkable(); i++ {
			p = p.Add(step)
			if o := g.MonsterAt(p); o != nil && !o.hostile() {
				behind = true
				break
			}
		}
		if behind {
			continue
		}
		if name := directionName(step); g.Facing != name {
			return "turn", []string{name}
		}
		if b.shotsOn != g.Level || b.shots == nil {
			b.shots, b.shotsOn = map[*Monster]int{}, g.Level
		}
		b.shots[m]++
		switch {
		case cure:
			return b.use(antidote, commandThrow)
		case money:
			return b.use(pile, commandThrow)
		case arrows == nil:
			return b.use(junk, commandThrow)
		}
		return "shoot", nil
	}
	return "", nil
}

// sucker says whether m, a monster of synthesis, would suck a weapon or
// a shield of the player in: it can, and has room left.
func sucker(m *Monster) bool {
	a, ok := m.ability(AbilitySynthesis)
	return ok && a.Values[1] > 0 && m.room() > 0
}

// boost drinks the known grasses that only do good (strength, max HP),
// and reads the known scrolls that make the equipped weapon or shield
// stronger, or that take a curse it knows of away; and before them the
// other known items that help with no enemy at hand (useKnown).
//
// Not blessed, in the first half of the dungeon (growthFirst), they wait
// while it carries a pot of 祝福 known with room: they go in first
// (toBless), and come out blessed, to be used twice (Shougo 2026-12-18).
//
// With the strength lowered, it drinks a grass of 解毒 known at once,
// and a grass of strength waits till the strength is back to its max:
// drunk under it, it only gives a point back, not one more of the max
// (Shougo 2026-12-21: the bots drank 58% of them so, and never drank a
// 解毒 known). Careful far 99F, 400 runs (rl..rl4): cleared 29 -> 38
// (on 26f3c72: 22 -> 33, the strength on 99F 5.4/10.8 -> 6.3/11.2,
// now/max; drinking 解毒 at 2, 3 or 4 points lowered cleared 31, 29,
// 27); cave 347 -> 345, far 50F 136 -> 129 (noise).
func (b *Bot) boost(g *Game) (string, []string) {
	if action, args := b.useKnown(g); action != "" {
		return action, args
	}
	weak := g.Strength < g.MaxStrength
	if weak {
		if it := carried(g, func(it *Item) bool { return !it.ForSale && b.known(g, it, EffectAntidote) }); it != nil {
			return b.use(it, commandDrink)
		}
	}
	wait := func(it *Item) bool {
		return !it.Blessed && growthFirst(g) && blessPot(g) != nil || weak && b.known(g, it, EffectStrength)
	}
	if it := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryGrass && !it.ForSale && (b.known(g, it, EffectStrength) || b.known(g, it, EffectMaxHP)) && !wait(it)
	}); it != nil {
		return b.use(it, commandDrink)
	}
	if it := carried(g, func(it *Item) bool {
		return !it.ForSale && b.known(g, it, EffectUncurse) &&
			slices.ContainsFunc(g.Inventory, func(x *Item) bool { return x.curseKnown() })
	}); it != nil {
		return b.use(it, commandRead)
	}
	if it := carried(g, func(it *Item) bool {
		return !it.ForSale && (b.known(g, it, EffectUpWeapon) && g.equipped(CategoryWeapon) != nil ||
			b.known(g, it, EffectUpShield) && g.equipped(CategoryShield) != nil) && !wait(it)
	}); it != nil {
		return b.use(it, commandRead)
	}
	return "", nil
}

// growth says whether it is a grass or a scroll known to make the player
// stronger for good (boost; しあわせ草 too), the best to bless (toBless).
func (b *Bot) growth(g *Game, it *Item) bool {
	for _, e := range []Effect{EffectStrength, EffectMaxHP, EffectUpWeapon, EffectUpShield} {
		if b.known(g, it, e) {
			return true
		}
	}
	return it.Def.Category == CategoryGrass && b.known(g, it, Effect(MagicLevelUp))
}

// light reads a known scroll of light when the stairs are not found and
// the floor is explored as far as it can.
func (b *Bot) light(g *Game) (string, []string) {
	if b.seesStairs(g) || g.Lit {
		return "", nil
	}
	if action, _ := b.explore(g); action != "" {
		return "", nil
	}
	if it := carried(g, func(it *Item) bool { return b.known(g, it, EffectLight) }); it != nil {
		return b.use(it, commandRead)
	}
	// A staff of 導き shows the stairs.
	if it := carried(g, func(it *Item) bool { return b.known(g, it, EffectGuide) && !(it.Known && it.Charges == 0) }); it != nil {
		return b.use(it, commandWave)
	}
	return "", nil
}

// tidy drops an item it has no use for, when the inventory is full and
// something to pick up is in sight: a weapon or a shield not stronger
// than the one equipped, a bracelet not worn, an empty pot of no use. Not in a shop (putting down is selling), nor on an item or the
// stairs.
func (b *Bot) tidy(g *Game) (string, []string) {
	if len(g.Inventory) < g.Dungeon.Rules.Capacity || g.inShop(g.Player) || g.stairsAt(g.Player) {
		return "", nil
	}
	if _, ok := g.ItemAt(g.Player); ok {
		return "", nil
	}
	wanted := false
	for _, it := range g.Items {
		if g.IsSeen(it.Pos) && !it.ForSale && it.Def.Category != CategoryMoney && !useless(g, it) {
			wanted = true
			break
		}
	}
	if !wanted {
		return "", nil
	}
	junk := carried(g, func(it *Item) bool { return !it.Equipped && useless(g, it) })
	if junk == nil {
		return "", nil
	}
	return b.use(junk, commandDrop)
}

// The trades of a full inventory. A player with no room does not walk
// past an onigiri with four grasses of confusion in its bag: it eats or
// drinks on the spot what can be used at once, or swaps what it values
// least for what lies there.

// tradeMargin is how much more than the least it carries an item on the
// floor must be worth to the bot to be swapped for it.
const tradeMargin = 1.25

// worth returns what it is worth to the bot: what giving it up costs.
// Food is worth several times its price while the bot holds little of it
// (foodWorth: hunger ends runs), a rotten onigiri little; equipment in use, or better than that in use, is never
// given up; what it has no use for is worth nothing; the rest, what using
// it costs (itemCost: the less the more of the kind it carries), and a card
// for many enemies more than all of these (manyWorth). extra
// counts it as one more of its kind (an item on the floor).
func (b *Bot) worth(g *Game, it *Item, extra bool) float64 {
	if it.Equipped {
		return math.Inf(1)
	}
	if useless(g, it) || it.Def.Category == CategoryScroll && slices.ContainsFunc(noUse, func(e Effect) bool { return b.known(g, it, e) && !(e == EffectTraps && g.trapsShared()) }) {
		return 0
	}
	switch it.Def.Category {
	case CategoryWeapon, CategoryShield:
		if worn := g.equipped(it.Def.Category); worn != nil && gearWorth(g, it) <= gearWorth(g, worn) {
			if !isMaterial(it) && keptBase(g, it) {
				// (A base of +0: as a material of +0, and its slots more.)
				return materialWorth(it) + 50*float64(it.slots()-worn.slots())
			}
			return materialWorth(it)
		}
		return math.Inf(1)
	case CategoryBracelet:
		return math.Inf(1)
	case CategoryFood:
		if it.Def.Effect == EffectRotten {
			return float64(it.Def.Price) / 2
		}
		return float64(it.Def.Price) * foodWorth(g, it, b.foodNeed(g))
	case CategoryArrow:
		return float64(it.Def.Price * it.Count)
	case CategoryPot:
		if b.known(g, it, EffectHealPot) {
			charges := unknownCharges
			if it.Known {
				charges = it.Charges
			}
			return b.healPrice(g) * float64(charges)
		}
		if b.known(g, it, EffectKeep) {
			return b.keepWorth(g, it)
		}
	}
	kinds := b.mayBe(g, it)
	w := b.itemCost(g, it, kinds)
	if it.Def.Category == CategoryStaff {
		// (itemCost is of one wave: the staff given up, all of them. The
		// price is of a staff of about fullStaff charges.)
		charges := unknownCharges
		if it.Known {
			charges = it.Charges
		}
		n := float64(max(charges, 1))
		w *= n * min(1, n/fullStaff)
	}
	if extra && it.Def.Category != CategoryStaff {
		// itemCost counted those carried only.
		n := 0
		for _, o := range g.Inventory {
			if !o.ForSale && o.Def == it.Def {
				n++
			}
		}
		w *= float64(n+1) / float64(n+2)
	}
	if b.manyCard(g, it) {
		return manyWorth + w
	}
	return w
}

// fullStaff is the charges of a staff worth its whole price (worth): the
// mean of a new one.
const fullStaff = 5

// The fullness the bots want to hold, in the belly and in the bag: below
// foodLow, food is worth a lot; above foodHigh, little.
const (
	foodLow   = 200
	foodHigh  = 300
	foodSpare = 0.02
)

// foodWorth returns how many times its price the food it is worth to the
// bot, by the fullness it holds without it: its own, and that of the
// food it carries, in pots too. Below foodLow it takes food along,
// whatever it gives up for it (8 times the price with none, 5 at
// foodLow); from there to foodHigh food is worth less and less (half its
// price at foodHigh); beyond, next to nothing (foodSpare): only what it
// has no use for goes for it. So too with need or more: what it eats to the
// end of the dungeon (foodNeed).
func foodWorth(g *Game, it *Item, need float64) float64 {
	switch t := float64(foodWithout(g, it)); {
	case t >= need:
		return foodSpare
	case t < foodLow:
		return 8 - 3*t/foodLow
	case t < foodHigh:
		return 5 - 4.5*(t-foodLow)/(foodHigh-foodLow)
	default:
		return foodSpare
	}
}

// foodNeed is about how much fullness the bot needs to the end of the
// dungeon, with foodSlack to be safe: by the turns it spends on a floor,
// fewer on those it goes down at once (QuickDown; Shougo 2026-12-22: late,
// it leaves the floors sooner, and food runs short less).
func (b *Bot) foodNeed(g *Game) float64 {
	turns := 0.0
	for d := g.Depth; d <= g.Dungeon.Floors; d++ {
		t := float64(max(b.floorTurns(), leastTurns))
		if b.QuickDown > 0 && d*100 >= g.Dungeon.Floors*b.QuickDown {
			t *= quickShare
		}
		turns += t
	}
	rate := float64(hungerRate(g)) * max(g.sealHunger(), 1)
	return foodSlack * turns * rate / float64(max(g.Dungeon.Rules.HungerTurns, 1))
}

const (
	// quickShare is the share of the turns of a floor that the bot spends
	// on one it goes down at once (165 of 270: quickDown), and leastTurns
	// the fewest a floor is reckoned to take.
	quickShare = 0.6
	leastTurns = 100
	foodSlack  = 1.3
)

// least returns the item carried that the bot values least, to give up
// for the item foot on the floor, if foot is worth more by tradeMargin;
// nil if none.
func (b *Bot) least(g *Game, foot *Item) *Item {
	if !b.deciding {
		return b.workOutLeast(g, foot)
	}
	if low, ok := b.leasts[foot]; ok {
		return low
	}
	low := b.workOutLeast(g, foot)
	b.leasts[foot] = low
	return low
}

// workOutLeast is least, worked out.
func (b *Bot) workOutLeast(g *Game, foot *Item) *Item {
	if foot.ForSale || foot.Def.Category == CategoryMoney || useless(g, foot) {
		return nil
	}
	low, lw := b.cheapest(g, func(*Item) bool { return true })
	if low == nil || lw*tradeMargin >= b.worth(g, foot, true) {
		return nil
	}
	// Cards for cards, by the deck, not by the price (Shougo 2026-12-07:
	// the cards for one enemy and for many, a deck needs both; one more
	// of a kind it has plenty of adds little).
	if r := g.Dungeon.DeckRates(); b.DeckTrade && r != nil && slices.Contains(deckCategories, foot.Def.Category) {
		return b.leastCard(g, r, foot, low)
	}
	return low
}

// deckCategories are the categories of the cards traded by the deck
// (leastCard): not food, worth its fullness first.
var deckCategories = []Category{CategoryGrass, CategoryScroll, CategoryStaff}

// deckGain is how much less than the value of the deck (DeckRates) the
// hand gains by trading the card out for in, the rest carried: the
// value with in less that with out.
const deckGain = 0.005

// leastCard is the item to trade for the card foot on the floor, by the
// rates r of the deck: low (the least worth) if it is no card, or if
// foot answers no fight (worth its price); else the card whose place foot
// takes for the best hand, if it adds more than deckGain; nil for none.
func (b *Bot) leastCard(g *Game, r *DeckRates, foot, low *Item) *Item {
	footCard := b.cardOf(g, foot)
	if !slices.Contains(deckCategories, low.Def.Category) || r.deckValue([]DeckCard{footCard}) == 0 {
		// (deckValue: of the rates, 0 for a card that answers none.)
		// (A card that answers no fight is worth its price.)
		return low
	}
	cards := b.handCards(g)
	var items []*Item
	for _, it := range g.Inventory {
		if !it.ForSale && slices.Contains(handCategories, it.Def.Category) {
			items = append(items, it)
		}
	}
	keep := func(it *Item) bool { return it.Equipped || !slices.Contains(deckCategories, it.Def.Category) }
	// (handCards keeps the order of the inventory, of the same items.)
	if len(items) != len(cards) {
		return low
	}
	value, gain := r.deckValue, deckGain
	if r.Pool != nil {
		// The fights in a row the hand answers (Shougo 2026-12-07: a card
		// used is gone; the HP counts).
		value = func(cards []DeckCard) float64 { return r.handScore(g, cards) }
		gain = deckScoreGain
	}
	var out *Item
	best := value(cards)
	for i, it := range items {
		if keep(it) {
			continue
		}
		with := append(slices.Clone(cards[:i]), cards[i+1:]...)
		if v := value(append(with, footCard)); v > best+gain {
			out, best = it, v
		}
	}
	return out
}

// deckScoreGain is how much more of the score of the deck (fights in a
// row) a card on the floor must add, in the place of one carried, to be
// traded for it.
const deckScoreGain = 0.05

// cardOf is the card of the item it (handCards).
func (b *Bot) cardOf(g *Game, it *Item) DeckCard {
	var ids []string
	var weights, heals []int
	for _, def := range b.mayBe(g, it) {
		ids = append(ids, def.ID)
		weights = append(weights, floorWeight(g, def))
		heal := 0
		if def.Effect == EffectHeal {
			heal = def.Strength
		}
		heals = append(heals, heal)
	}
	uses := 1
	if it.Def.Category == CategoryStaff {
		switch {
		case it.Known:
			uses = max(it.Charges, 1)
		default:
			uses = unknownCharges
		}
	}
	return DeckCard{ids, uses, weights, heals}
}

// leaks notes the items the bot let fall since its last decision,
// wearing a bracelet of drops (垂れ流し): carried then, on the floor at its
// feet now.
func (b *Bot) leaks(g *Game) {
	if b.leakedOn != g.Level {
		b.leaked, b.leakedOn = map[*Item]bool{}, g.Level
	}
	if g.wears(EffectDrops) {
		for _, it := range b.carried {
			if !slices.Contains(g.Inventory, it) && slices.Contains(g.Items, it) && chebyshev(it.Pos, b.carriedAt) <= 1 {
				b.leaked[it] = true
			}
		}
	}
	b.carried, b.carriedAt = append(b.carried[:0], g.Inventory...), g.Player
}

// wants says whether the bot walks to the item on p: one it would pick
// up (wanted), or, with a full inventory, one worth a trade. Not to one
// it let fall wearing a bracelet of drops (leaks), but food: it would let
// it fall again, and the bots walked back for them all over the floor,
// 500 turns, till the wind (on one, it picks it up).
func (b *Bot) wants(g *Game, p Point) bool {
	// (Both ways below need an item on p.)
	if !b.mayHaveItem(g, p) {
		return false
	}
	if it, ok := g.ItemAt(p); ok && b.leakedOn == g.Level && b.leaked[it] && it.Def.Category != CategoryFood {
		return false
	}
	if wanted(g, p) {
		return true
	}
	// With a full inventory, it goes for an item to trade for (trade);
	// not with its mouth sealed: trading often eats or drinks, and the
	// bots walked to the item and away again for the floor.
	// Nor for one it gave up here (trade), but food: what it is worth
	// changes with what the bot carries, and it walked back and forth
	// across a maze for the same few (far s2 careful 76: 300 turns on
	// 42F, till the wind). On one, it may still trade.
	it, ok := g.ItemAt(p)
	if ok && b.gaveUpOn == g.Level && b.gaveUp[it] && it.Def.Category != CategoryFood {
		return false
	}
	return ok && g.IsSeen(p) && p != g.Player && len(g.Inventory) >= g.Dungeon.Rules.Capacity &&
		!g.inShop(p) && !it.Stuck && !g.NoPickup && !g.Sealed && b.least(g, it) != nil
}

// mayHaveItem says whether an item may lie on p: false when the bot,
// deciding on an action, knows there is none.
func (b *Bot) mayHaveItem(g *Game, p Point) bool {
	if !b.deciding {
		return true
	}
	i, ok := g.index(p)
	if !ok {
		return false
	}
	if !b.hasItemTiles {
		n := len(g.Level.Tiles)
		if cap(b.itemTiles) < n {
			b.itemTiles = make([]bool, n)
		}
		b.itemTiles = b.itemTiles[:n]
		clear(b.itemTiles)
		for _, it := range g.Items {
			if j, ok := g.index(it.Pos); ok {
				b.itemTiles[j] = true
			}
		}
		b.hasItemTiles = true
	}
	return b.itemTiles[i]
}

// fits says whether eating the food it now wastes none of it.
func fits(g *Game, it *Item) bool {
	return it.Def.Effect != EffectRotten && !spoiled(it) && g.Fullness+it.Def.Strength <= g.fullnessCap()
}

// trade is the bot standing on an item with a full inventory: it eats
// the food there if none of it is wasted, drinks an unknown grass there
// at full HP (as it does one it carries), eats the food it would give up,
// or swaps what it values least for the item. Not in a shop. (An enemy
// next to it is fought first, by the rules before this one; one farther
// does not keep it from a swap: walking off and back would cost more.)
func (b *Bot) trade(g *Game) (string, []string) {
	foot := g.foot()
	if foot == nil || foot.ForSale || len(g.Inventory) < g.Dungeon.Rules.Capacity || !g.canSwap() {
		return "", nil
	}
	atFoot := func(command string) (string, []string) {
		b.plan = []botStep{{label: command}}
		return "foot", nil
	}
	switch {
	case foot.Def.Category == CategoryFood && fits(g, foot):
		return atFoot(commandEat)
	case foot.Def.Category == CategoryGrass && !g.identified[foot.Def.ID] && !spoiled(foot) && g.HP == g.MaxHP &&
		len(g.visibleEnemies()) == 0:
		return atFoot(commandDrink)
	}
	// With DeckTrade, not one it gave up here (but food: its worth
	// changes with what is carried): it took it back the turn after,
	// back and forth, the scores of the two hands a hair apart either
	// way (Shougo 2026-12-08, b: s3 of the far, 79 trades taken back in
	// 100 runs; by the price, the margin keeps it from that).
	if b.DeckTrade && b.gaveUpOn == g.Level && b.gaveUp[foot] && foot.Def.Category != CategoryFood {
		return "", nil
	}
	if command := b.useAtFoot(g, foot); command != "" {
		return atFoot(command)
	}
	low := b.least(g, foot)
	switch {
	case low == nil:
		return "", nil
	case low.Def.Category == CategoryFood && fits(g, low):
		return b.use(low, commandEat)
	case b.known(g, low, EffectHeal):
		// Drunk rather than left: it heals, or raises the max HP.
		return b.use(low, commandDrink)
	}
	// (Not use: nothing is used up.)
	if b.gaveUpOn != g.Level {
		b.gaveUp, b.gaveUpOn = map[*Item]bool{}, g.Level
	}
	b.gaveUp[low] = true
	b.traded = &Trade{Gave: tradeName(g, low), Took: tradeName(g, foot), GaveCat: low.Def.Category, TookCat: foot.Def.Category,
		Food: len(slices.DeleteFunc(slices.Clone(g.Inventory), func(it *Item) bool { return it.Def.Category != CategoryFood })), Fullness: g.Fullness}
	b.plan = []botStep{{item: low}, {label: commandSwap}}
	return "inventory", nil
}

// useless says whether the bots have no use for it (not equipped): a
// weapon or a shield not stronger than the one equipped, a bracelet when
// one is worn, an empty pot of no use, a staff with no
// charge left.
func useless(g *Game, it *Item) bool {
	if spoiled(it) {
		return true
	}
	switch c := it.Def.Category; c {
	case CategoryWeapon, CategoryShield:
		worn := g.equipped(c)
		if worn == nil || worn == it || gearWorth(g, it) > gearWorth(g, worn) {
			return false
		}
		// Weaker than the one worn: kept as a material to merge, a few,
		// or as a base to merge into, one (botsynth.go), as a player
		// does.
		return !keptMaterial(g, it) && !keptBase(g, it)
	case CategoryBracelet:
		return uselessBracelet(g, it)
	case CategoryPot:
		if it.Def.Effect == EffectHealPot && g.identified[it.Def.ID] {
			// Nothing stays in it: it is used up when it holds no more.
			// (Not known, it is as any other: the bots kept the pots of
			// healing they did not know, of all, and tried them,
			// Shougo 2026-12-07: 41 of 100 runs of the cave tried
			// one, as many as those of 保存, three times as common.)
			return it.Known && it.Charges <= 0
		}
		if g.identified[it.Def.ID] {
			if keep, ok := keptPotKnown(g, it); ok {
				return !keep
			}
		}
		// The pots of synthesis, of incense, and those not known yet
		// (botsynth.go) are kept; the others when they hold something.
		if g.dropTried && g.identified[it.Def.ID] && !keptPot(g, it) {
			return true
		}
		if g.probePots {
			// Those not known, to try; those known, to use (botpots.go):
			// the others, even holding something (what was put in to try
			// them), are of no use.
			if !g.identified[it.Def.ID] {
				return !potToProbe(g, it)
			}
			return !keptPot(g, it) && !keptTried(g, it)
		}
		return len(it.Contents) == 0 && !keptPot(g, it)
	case CategoryStaff:
		// Waved empty: kept to throw (game: staffHits), but a kind
		// known to do nothing thrown.
		return it.Known && it.Charges <= 0 && g.identified[it.Def.ID] && !throwable(it.Def)
	}
	return false
}

// throwable says whether a staff of def does something thrown at a
// monster (game: staffHits).
func throwable(def *ItemDef) bool {
	e := def.Effect
	return e == EffectSwap || e == EffectLeapTo || e == EffectRecruit || castable(CategoryStaff, MagicEffect(e))
}

// tradeName is the name of the kind of it, for Trade: marked "?" when
// the player does not know it.
func tradeName(g *Game, it *Item) string {
	if it.Def.Category != CategoryMoney && !g.identified[it.Def.ID] {
		return it.Def.Name + "?"
	}
	return it.Def.Name
}

// spareBracelets is how many bracelets not worn the bots keep, of kinds
// apart, besides one of regeneration, to choose from as the floors change
// what each is worth (braceletWorth). Three cost the careful bot 26 of
// 315 clears of the cave and 9 of 48 of 果て 50F in 400 runs (2026-12-13,
// why not known yet): one.
const spareBracelets = 1

// lesserBracelet is uselessBracelet where the bracelets are known from the
// start (Rules.BraceletsKnown): the best spareBracelets not worn are kept
// by their worth, not the first carried, of kinds apart, and none of
// little worth nor known cursed.
func lesserBracelet(g *Game, it *Item) bool {
	worth := func(o *Item) int {
		if o.curseKnown() {
			return worthNone
		}
		w, _ := measuredWorth(g, o.Def)
		return w
	}
	w := worth(it)
	if w < worthMid {
		return true
	}
	at, better := slices.Index(g.Inventory, it), 0
	for i, o := range g.Inventory {
		if o == it || o.ForSale || o.Def.Category != CategoryBracelet {
			continue
		}
		before := worth(o) > w || worth(o) == w && (at < 0 || i < at)
		if o.Def == it.Def && (o.Equipped || before) {
			return true
		}
		if !o.Equipped && before {
			better++
		}
	}
	return better >= spareBracelets
}

// uselessBracelet is useless for a bracelet: one of regeneration (known)
// is kept, to heal, and one of 未知力 known, its worth changing with what
// is forgotten; a known one that calls monsters is not; one that is
// used only now and then (situational: 転移 and 爆発 to get away from a
// danger past the first floors, 投げ下手 at a lure trap) is kept only
// while no other bracelet is carried spare; of the others, one of a
// kind, spareBracelets not worn at most, the first carried kept.
func uselessBracelet(g *Game, it *Item) bool {
	if it.Equipped {
		return false
	}
	if g.Dungeon.Rules.BraceletsKnown {
		return lesserBracelet(g, it)
	}
	known := func(o *Item) bool { return o.Known || g.identified[o.Def.ID] }
	regen := func(o *Item) bool { return known(o) && o.Def.Effect == EffectRegen }
	situational := func(o *Item) bool {
		return known(o) && slices.Contains([]Effect{EffectLeap, EffectBlast, EffectClumsy}, o.Def.Effect)
	}
	if known(it) && it.Def.Effect == EffectUnknownPower {
		pos := slices.Index(g.Inventory, it)
		return slices.ContainsFunc(g.Inventory, func(o *Item) bool {
			return o != it && !o.ForSale && !o.Equipped && o.Def == it.Def && (pos < 0 || slices.Index(g.Inventory, o) < pos)
		})
	}
	if known(it) && it.Def.Effect == EffectCall || situational(it) && it.Def.Effect != EffectClumsy && early(g) {
		return true
	}
	if situational(it) {
		// Kept by no other spare (one of these only before it; on the
		// floor, it comes after them all).
		pos := slices.Index(g.Inventory, it)
		if pos < 0 {
			pos = len(g.Inventory)
		}
		return slices.ContainsFunc(g.Inventory, func(o *Item) bool {
			return o != it && !o.ForSale && !o.Equipped && o.Def.Category == CategoryBracelet && !regen(o) &&
				(!situational(o) || slices.Index(g.Inventory, o) < pos)
		})
	}
	spares := 0
	for _, o := range g.Inventory {
		if o == it {
			// Nothing of its kind before it.
			return spares >= spareBracelets && !regen(it)
		}
		if o.ForSale || o.Def.Category != CategoryBracelet {
			continue
		}
		if o.Def == it.Def && (known(it) || o.Equipped) || regen(o) && regen(it) {
			return true
		}
		if !o.Equipped && !regen(o) && !situational(o) {
			spares++
		}
	}
	// On the floor.
	return spares >= spareBracelets && !regen(it)
}
