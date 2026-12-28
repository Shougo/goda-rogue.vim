package rogue

import "slices"

// The bot and its gear: eating, equipping, its bracelets, what gear is
// worth, the shops and identifying.

import "math"

// eat eats when hungry.
func (b *Bot) eat(g *Game) (string, []string) {
	if g.Fullness*100 > g.Dungeon.Rules.Fullness*15 {
		return "", nil
	}
	var foods []*Item
	for _, it := range g.Inventory {
		if it.Def.Category == CategoryFood && !it.ForSale && !spoiled(it) {
			foods = append(foods, it)
		}
	}
	if foods = keepOnigiri(foods); len(foods) > 0 {
		return b.use(foods[0], commandEat)
	}
	return "", nil
}

// equip equips a weapon or a shield stronger than the one equipped (by
// what is known of it), a bracelet when none is worn, arrows when none
// are equipped. Not a weapon nor a shield in the middle of a merge in a
// pot (merging).
func (b *Bot) equip(g *Game) (string, []string) {
	for _, c := range []Category{CategoryWeapon, CategoryShield, CategoryBracelet, CategoryArrow} {
		worn := g.equipped(c)
		if worn == nil && (c == CategoryWeapon || c == CategoryShield) && !g.wears(EffectNoRust) && rustNear(g) {
			// Bare against a monster of rust (bareForRust).
			continue
		}
		if worn != nil && worn.Cursed || b.merging(g, c) || b.potting(g, c) {
			// It does not come off; or the merge goes on.
			continue
		}
		if c == CategoryBracelet && b.rollout {
			// (Its bracelets left as they are in a look-ahead: a tenth
			// of the time of one.)
			continue
		}
		if c == CategoryBracelet {
			if action, args := b.bracelet(g, worn); action != "" {
				return action, args
			}
			continue
		}
		var it *Item
		if worn == nil && (c == CategoryWeapon || c == CategoryShield) {
			it = bestGear(g, c)
		} else {
			it = carried(g, func(it *Item) bool {
				if it.Def.Category != c || it.Equipped {
					return false
				}
				switch {
				case worn == nil:
					return true
				case c == CategoryWeapon || c == CategoryShield:
					return gearWorth(g, it) > gearWorth(g, worn) && !mergeFirst(g, worn, it)
				}
				return false
			})
		}
		if it != nil {
			return b.use(it, commandEquip)
		}
	}
	return "", nil
}

// regenOff and regenOn are the floors of food (foodFloors) below which
// the bot takes a bracelet of regeneration off, and from which it puts
// one on: it makes the player twice as hungry, and the bots that wore one
// all the time starved (a third of their deaths by hunger in the cave).
// The gap keeps it from taking it off and putting it on again and again.
const (
	regenOff = 2
	regenOn  = 3
)

// regenFrom is the share of the max HP (in tenths) below which the bot
// puts a bracelet of regeneration on.
const regenFrom = 9

// bracelet chooses the bracelets worn by their worth now (braceletWorth,
// Shougo 2026-12-13: worked out when the bot decides what to wear, not
// fixed): the best one carried, a second one only when both are worth
// much (two crack twice as fast), none worth nothing. A bracelet of
// regeneration also comes on to heal, as a player puts one on to rest
// (Shougo): with the HP below regenFrom tenths and food enough, and off
// at full HP. Not with an enemy awake in sight: a swap costs a turn
// (with those asleep of a monster house, the arrows' bracelets come on).
func (b *Bot) bracelet(g *Game, worn *Item) (string, []string) {
	if (worn != nil && worn.Cursed) || slices.ContainsFunc(g.visibleEnemies(), func(m *Monster) bool { return !m.asleep() }) ||
		g.Level.At(g.Player) == TileRock ||
		g.Level.At(g.Player) == TileWater {
		// (In the rock, the bracelet of 壁抜け off, there is no way out;
		// on the water, that of 水渡り off, the player falls in.)
		return "", nil
	}
	bs := g.bracelets()
	if slices.ContainsFunc(bs, func(it *Item) bool { return it.Cursed }) {
		return "", nil
	}
	if b.wallsOn == g.Level && g.wears(EffectWalls) {
		// Put on to get through the rock (throughWalls).
		return "", nil
	}
	ff := b.foodFloors(g)
	for _, it := range bs {
		if b.regenBracelet(g, it) && g.HP < g.MaxHP && ff >= regenOff {
			// Healing.
			return "", nil
		}
	}
	worth := map[*Item]int{}
	for _, it := range g.Inventory {
		if it.Def.Category == CategoryBracelet && !it.ForSale {
			worth[it] = b.braceletWorth(g, it)
		}
	}
	if action, args, ok := b.tryOn(g, bs, worth); ok {
		return action, args
	}
	lowest := func() *Item {
		var low *Item
		for _, it := range bs {
			if low == nil || worth[it] < worth[low] {
				low = it
			}
		}
		return low
	}
	if g.HP*10 < g.MaxHP*regenFrom && ff >= regenOn {
		if it := carried(g, func(it *Item) bool {
			return it.Def.Category == CategoryBracelet && b.regenBracelet(g, it) && !it.Equipped
		}); it != nil {
			if len(bs) >= maxBracelets || len(bs) > 0 && worth[lowest()] < worthHigh {
				return b.use(lowest(), commandUnequip)
			}
			return b.use(it, commandEquip)
		}
	}
	// (Known from the start, there is always another to come: two on from
	// a middling worth.)
	second := worthHigh
	if r := g.Dungeon.Rules; r.BraceletsKnown || r.AllKnown {
		second = worthMid
	}
	if low := lowest(); low != nil && (worth[low] == worthNone || len(bs) > 1 && worth[low] < second) {
		return b.use(low, commandUnequip)
	}
	// The best one carried, not of a kind worn (two add nothing).
	var best *Item
	for _, it := range g.Inventory {
		// (Not one known cursed: it would stick. One of 呪い力, cursed,
		// stripped by a trap of 装備外し, went on again and on to the trap
		// again, 100 times a run, 2026-12-21.)
		if it.Def.Category != CategoryBracelet || it.Equipped || it.ForSale || worth[it] == worthNone || it.curseKnown() ||
			slices.ContainsFunc(bs, func(o *Item) bool { return o.Def == it.Def }) {
			continue
		}
		if best == nil || worth[it] > worth[best] {
			best = it
		}
	}
	switch low := lowest(); {
	case best == nil:
	case low == nil:
		return b.use(best, commandEquip)
	case len(bs) < maxBracelets && worth[best] >= second && worth[low] >= second:
		return b.use(best, commandEquip)
	case worth[best] > worth[low]:
		// (It comes on on the next turn.)
		return b.use(low, commandUnequip)
	}
	return "", nil
}

// regenBracelet says whether it is known a bracelet of regeneration.
func (b *Bot) regenBracelet(g *Game, it *Item) bool { return b.known(g, it, EffectRegen) }

// blasting says whether the player wears a bracelet the bot knows to be
// one of 爆発: it may blow up at any turn, and a shopkeeper next to it is
// attacked then. One not cursed comes off (braceletWorth), but not with an
// enemy in sight; a cursed one stays on. The bots that wore a cursed one
// died twice so in 2400 runs (2026-12-04): the shopkeeper they passed by
// was angered.
func (b *Bot) blasting(g *Game) bool {
	return slices.ContainsFunc(g.bracelets(), func(it *Item) bool { return b.known(g, it, EffectBlast) })
}

// keeperZone is where a calm shopkeeper stands, and the tiles next to it:
// an explosion there is an attack on it.
func keeperZone(g *Game) map[Point]bool {
	if g.Shop == nil {
		return nil
	}
	var zone map[Point]bool
	for _, k := range g.Shop.Keepers {
		if k.Angry || !slices.Contains(g.Monsters, k) {
			continue
		}
		zone = addLine(zone, k.Pos)
		for _, d := range around {
			zone = addLine(zone, k.Pos.Add(d))
		}
	}
	return zone
}

// keepersNear is keeperZone when the player may blow up (blasting), and
// nil otherwise. The bot does not walk there (passable), but on a floor
// where it has nothing else to do (passBy): there, it walks round it if
// it can (lines). Nor does it stay there (keepOff). The bots that blew up
// next to a shopkeeper were resting there, or walking along a shop to
// what lay beyond.
func (b *Bot) keepersNear(g *Game) map[Point]bool {
	if b.deciding && b.hasZone {
		return b.zone
	}
	var zone map[Point]bool
	if b.blasting(g) {
		zone = keeperZone(g)
	}
	if b.deciding {
		b.zone, b.hasZone = zone, true
	}
	return zone
}

// keepOff steps out of keepersNear, for the bot to wait or rest (rest),
// or with nothing else to do.
func (b *Bot) keepOff(g *Game) (string, []string) {
	zone := b.keepersNear(g)
	if !zone[g.Player] {
		return "", nil
	}
	return b.walk(g, func(p Point) bool { return !zone[p] })
}

// foodFloors is for how many floors the food lasts, the fullness and that
// of the food carried (in pots too), at twice the hunger, as with a
// bracelet of regeneration.
func (b *Bot) foodFloors(g *Game) int {
	return foodTotal(g) * g.Dungeon.Rules.HungerTurns / 2 / max(b.floorTurns(), 1)
}

// foodTotal is the fullness and that of the food carried, in pots too (not
// rotten).
func foodTotal(g *Game) int {
	return foodWithout(g, nil)
}

// foodWithout is foodTotal less what it brings.
func foodWithout(g *Game, it *Item) int {
	total := g.Fullness
	eachItem(g.Inventory, func(o *Item) {
		if o != it && !o.ForSale && o.Def.Category == CategoryFood && o.Def.Effect != EffectRotten {
			total += o.Def.Strength
		}
	})
	return total
}

// eachItem calls do for each of the items, those in the pots too.
func eachItem(its []*Item, do func(*Item)) {
	for _, it := range its {
		do(it)
		eachItem(it.Contents, do)
	}
}

// hungerRate is how many times as fast as without a bracelet the player
// gets hungry.
func hungerRate(g *Game) int {
	if g.wears(EffectRegen) || g.wears(EffectHungry) {
		return 2
	}
	return 1
}

// gearWorth is what a weapon or a shield is worth to the bots: its
// strength as far as known, its ability born with and its seals, as so
// much strength each (traitWorth), and, with a pot of synthesis to
// merge with (canMerge), its slots for seals free, as slotWorth each
// (Shougo 2026-12-06: the bots left a weapon of many slots for one a
// little stronger; a player keeps the one to merge into. Without a pot,
// the cave's bots wore the weaker for its slots, and cleared 78% of the
// time, not 87%); of a shield, its armor and its hunger by the food at
// hand too (shieldArmor, shieldHunger).
func gearWorth(g *Game, it *Item) float64 {
	w := float64(strength(it))
	if g.farming {
		w += farmedWorth(g, it)
	} else if canMerge(g) {
		w += slotWorth * float64(max(it.slots()-len(it.Seals), 0))
	}
	if s := g.Dungeon.SealOn(it.Def.Seal, it.Def.Category); s != nil && !byHunger(s.Effect) {
		w += traitWorth(g, s, s.Strength, it.Def.Category) + g.sealWorth
	}
	for _, glyph := range it.Seals {
		if s := g.Dungeon.SealOn(glyph, it.Def.Category); s != nil && !byHunger(s.Effect) {
			w += traitWorth(g, s, s.AsSeal, it.Def.Category) + g.sealWorth
		}
	}
	if it.Def.Category == CategoryShield {
		w += shieldArmor(g, it) - shieldHunger(g, it)
	}
	return w
}

// slotWorth is how much strength a slot for seals free is worth to the
// bots: a seal to come, half that of the seal of attack of a weapon (+2,
// traitWorth), as not sure to come.
const slotWorth = 1.0

// strength is the strength of a weapon or a shield as far as known.
func strength(it *Item) int {
	if it.Known {
		return it.Strength()
	}
	// (And what the bot reckons it merged into it.)
	return it.Def.Strength + int(math.Round(it.guess))
}

// buyRoom is how many places the bots keep free in the inventory when
// they buy: for what the floors ahead have.
const buyRoom = 2

// buy walks to the goods of the shop worth most to the bot (worth: what
// it would pick up on the floor, as wanted), that it can pay for with its
// gold, the goods it carries too; onto them at the last step (not a dash:
// picked up). Not in danger (dangerous), the shopkeepers angry, a
// bracelet of 爆発 on (keepersNear), the mouth sealed (no paying), nothing
// to be picked up on the floor (手ぶら: a bot stepped on and off the
// goods 434 times, 2026-12-16). With less than buyRoom places left, only
// what is worth the room (worthRoom) and more than the least it carries by
// tradeMargin (as trade), which it sells first when the bag is full
// (sellFor). A weapon or a shield much stronger than the one worn comes
// before all, on the first floors (gearToBuy).
// The gold has no other use to the bots (but to be stolen).
func (b *Bot) buy(g *Game) (string, []string) {
	if g.Shop == nil || !g.keepersCalm() || b.dangerous(g, b.threats(g)) || b.blasting(g) || g.Sealed || g.NoPickup {
		return "", nil
	}
	if it, sell := b.gearToBuy(g); it != nil {
		if action, args := b.goBuy(g, it, sell); action != "" {
			return action, args
		}
	}
	left := g.Gold - g.debt()
	var low *Item
	least := 0.0
	full := len(g.Inventory) >= g.Dungeon.Rules.Capacity
	if len(g.Inventory) >= g.Dungeon.Rules.Capacity-buyRoom {
		if low, least = b.leastToSell(g); low == nil {
			return "", nil
		}
	}
	var best *Item
	bw := 0.0
	for _, it := range g.Items {
		if !it.ForSale || !g.IsSeen(it.Pos) || it.Pos == g.Player || keepersSpot(g, it.Pos) || price(it) > left || useless(g, it) || b.soldHere(g, it) {
			continue
		}
		if w := b.worth(g, it, true); w > bw && (low == nil || w > least*tradeMargin && b.worthRoom(g, it)) {
			best, bw = it, w
		}
	}
	if best == nil {
		return "", nil
	}
	if !full {
		low = nil
	}
	return b.goBuy(g, best, low)
}

// goBuy walks to it, for sale, and onto it, but sells sell first, if not
// nil (sellFor).
func (b *Bot) goBuy(g *Game, it, sell *Item) (string, []string) {
	to := func(p Point) bool { return p == it.Pos }
	p, n, ok := b.route(g, to)
	if !ok || b.seesStairs(g) && !g.inShop(g.Player) && n > 2*b.reach(g) {
		// Not far off with the stairs seen, as pick: the bots walked
		// to a shop across the floor and back to the stairs, till the
		// wind.
		return "", nil
	}
	if sell != nil {
		return b.sellFor(g, sell)
	}
	if p == it.Pos {
		return "move", []string{directionName(p.Sub(g.Player))}
	}
	return b.walk(g, to)
}

// pay pays for the goods the player carries, if its gold is enough: it
// walks next to a shopkeeper, and talks to it (moving at it). Not with the
// mouth sealed: it cannot talk (it tried over and over).
func (b *Bot) pay(g *Game) (string, []string) {
	debt := g.debt()
	if debt == 0 || debt > g.Gold || g.Shop == nil || !g.keepersCalm() || b.dangerous(g, b.threats(g)) || g.Sealed {
		return "", nil
	}
	keeper := func(p Point) bool {
		m := g.MonsterAt(p)
		return m != nil && slices.Contains(g.Shop.Keepers, m)
	}
	for _, name := range clockwise {
		d := Directions[name]
		if keeper(g.Player.Add(d)) && g.clearFrom(g.Player, d) {
			b.plan = []botStep{{label: phrase("払う")}}
			return "move", []string{name}
		}
	}
	return b.walk(g, func(p Point) bool {
		if p == g.Player {
			return false
		}
		for _, d := range around {
			if keeper(p.Add(d)) && g.clearFrom(p, d) {
				return true
			}
		}
		return false
	})
}

// keeperInSight says whether a calm shopkeeper is in sight: the bots do
// not try what they do not know then (identify, probeStaff). They bought
// a grass in a shop, drank it next to the shopkeeper, and a grass of fire
// angered it (2026-12-04).
func keeperInSight(g *Game) bool {
	return g.Shop != nil && slices.ContainsFunc(g.Shop.Keepers, func(k *Monster) bool {
		return !k.Angry && slices.Contains(g.Monsters, k) && g.Visible(k.Pos)
	})
}

// makeWay steps away from a calm shopkeeper next to the player, not at
// its place, the player owing nothing: going back there, it may have to
// pass where the player stands. A bot that had paid waited there for the
// shopkeeper in the door to move, and it for the bot (till the wind).
func (b *Bot) makeWay(g *Game) (string, []string) {
	if g.Shop == nil || g.debt() > 0 {
		return "", nil
	}
	var near []*Monster
	for _, k := range g.Shop.Keepers {
		if !k.Angry && k.Pos != k.home && slices.Contains(g.Monsters, k) && chebyshev(k.Pos, g.Player) == 1 {
			near = append(near, k)
		}
	}
	if len(near) == 0 {
		return "", nil
	}
	return b.walk(g, func(p Point) bool {
		return !slices.ContainsFunc(near, func(k *Monster) bool { return p == k.home || chebyshev(k.Pos, p) < 2 })
	})
}

// cursedOn is an item equipped that the bot would take off but for its
// curse: a bracelet worth nothing (braceletWorth), a weapon or a shield with
// a better one carried not known to be cursed (bestGear). Nil if none.
func (b *Bot) cursedOn(g *Game) *Item {
	for _, it := range g.Inventory {
		if !it.Equipped || !it.Cursed {
			continue
		}
		switch c := it.Def.Category; c {
		case CategoryBracelet:
			// (Little worth too: one tried on, not known, holds the
			// slot.)
			if b.braceletWorth(g, it) <= worthLow {
				return it
			}
		case CategoryWeapon, CategoryShield:
			it.Equipped = false
			alt := bestGear(g, c)
			it.Equipped = true
			if alt != nil && !alt.curseKnown() && gearWorth(g, alt) > gearWorth(g, it) {
				return it
			}
		}
	}
	return nil
}

// stripTrap steps on a trap of 装備外し the bot has found, to be rid of an
// item it is stuck with (cursedOn): all the equipment comes off, and
// the rule to equip puts the rest back on (not the cursed one: bestGear,
// spareBracelet). Not with an enemy awake in sight (foesAwake): that takes
// turns. (Any enemy in sight stopped it: a 若木 rooted by a doorway came
// into sight a step on and went out of it a step back, and the bot walked
// to the trap and to the stairs by turns till the wind, far 99F 15F,
// 2026-12-18.)
func (b *Bot) stripTrap(g *Game) (string, []string) {
	if foesAwake(g) || b.cursedOn(g) == nil {
		return "", nil
	}
	return b.stepOnTrap(g, TrapStrip)
}

// bestGear is the weapon (or shield: c) carried worth most (gearWorth),
// for the bot with none equipped: not one known to be cursed, unless it
// is all it has. A bot whose gear was taken off (装備外し) put the first
// one back on, the cursed one taken off at last.
func bestGear(g *Game, c Category) *Item {
	var best *Item
	better := func(it *Item) bool {
		switch {
		case best == nil:
			return true
		case best.curseKnown() != it.curseKnown():
			return best.curseKnown()
		}
		return gearWorth(g, it) > gearWorth(g, best)
	}
	for _, it := range g.Inventory {
		if it.Def.Category == c && !it.Equipped && !it.ForSale && better(it) {
			best = it
		}
	}
	return best
}

// returnGoods puts down the goods of the shop the player carries not paid
// for, in the shop, the shopkeepers calm, that it does not pay for (pay:
// not gold enough, say): with them, it could not get out (the shopkeepers
// stand in the doors).
// Onto a tile of the shop with no item first (none can be put down on
// another).
func (b *Bot) returnGoods(g *Game) (string, []string) {
	if !g.inShop(g.Player) || !g.keepersCalm() || g.debt() == 0 {
		return "", nil
	}
	i := slices.IndexFunc(g.Inventory, func(it *Item) bool { return it.ForSale && !(it.Equipped && it.Cursed) })
	if i < 0 {
		return "", nil
	}
	free := func(p Point) bool {
		_, ok := g.ItemAt(p)
		return g.inShop(p) && !ok && !g.stairsAt(p)
	}
	if !free(g.Player) {
		return b.walk(g, free)
	}
	b.plan = []botStep{{item: g.Inventory[i]}, {label: commandDrop}}
	return "inventory", nil
}

// toShop walks into a shop it has seen, with no enemy in sight, to learn
// the prices of the kinds it carries and does not know (meet); not when
// the player may blow up (blasting), nor far off.
func (b *Bot) toShop(g *Game) (string, []string) {
	if g.Shop == nil || !g.keepersCalm() || b.dangerous(g, b.threats(g)) || b.blasting(g) {
		return "", nil
	}
	// (Or a bracelet not known whose curse its price would tell: tryOn.)
	if carried(g, func(it *Item) bool {
		return sellPrice(it) > 0 && !it.ForSale && (b.unsure(g, it) && !g.priced[it.Def.ID] ||
			it.Def.Category == CategoryBracelet && !it.Known && !g.identified[it.Def.ID] && !it.curseTold())
	}) == nil {
		return "", nil
	}
	shop := func(p Point) bool { return g.inShop(p) && g.IsSeen(p) }
	if _, n, ok := b.route(g, shop); !ok || n > 2*b.reach(g) {
		// Not far off, as buy: the bots walked to a shop across the floor
		// and back to the stairs, or to the items there, again and
		// again, till the wind.
		return "", nil
	}
	return b.walk(g, shop)
}

// mayWall says whether the staff s may be one of 壁作り (a wall on the
// tile in front of the player).
func (b *Bot) mayWall(g *Game, s *Item) bool {
	return slices.ContainsFunc(b.mayBe(g, s), func(def *ItemDef) bool { return def.Effect == EffectWall })
}

// wallCuts says whether a wall on p, next to the player, would cut it off
// from a part of the floor it has seen, or from what lies beyond p not
// seen yet: the bots waved unknown staffs in corridors, and a wall made
// left them nowhere to go till the wind (21 of their 31 deaths by the
// wind in 2400 runs, 2026-12-04).
func wallCuts(g *Game, p Point) bool {
	if frontier(g, p) {
		return true
	}
	return seenReach(g, Point{-1, -1}) > seenReach(g, p)+1
}

// seenReach is how many tiles seen the player can walk to, not through
// the tile shut.
func seenReach(g *Game, shut Point) int {
	l := g.Level
	seen := map[Point]bool{g.Player: true}
	queue := []Point{g.Player}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range around {
			q := p.Add(d)
			if seen[q] || q == shut || !g.Knows(q) || !l.At(q).Walkable() || !g.clearFrom(p, d) {
				continue
			}
			seen[q] = true
			queue = append(queue, q)
		}
	}
	return len(seen)
}

// earlyFloors: the first floors are the first 1/earlyFloors of the
// dungeon (identify).
const earlyFloors = 3

// identify reads a scroll of identification on an unknown item, and with
// no enemy in sight, reads unknown scrolls (anywhere with ReadAnywhere,
// else on the stairs, or anywhere on the first floors) and drinks unknown
// grasses (at DrinkAt% of HP, else at full HP, or at 70% on the first
// floors), to learn them; not b.Unknown.
func (b *Bot) identify(g *Game) (string, []string) {
	if b.Unknown || len(g.visibleEnemies()) > 0 || keeperInSight(g) {
		return "", nil
	}
	unknown := func(c Category) *Item {
		return carried(g, func(it *Item) bool { return it.Def.Category == c && b.unsure(g, it) && !spoiled(it) })
	}
	if s := carried(g, func(it *Item) bool { return b.known(g, it, EffectIdentify) }); s != nil {
		if carried(g, func(it *Item) bool { return b.unsure(g, it) }) != nil {
			return b.use(s, commandRead)
		}
	}
	// On the first floors, where a bad surprise costs little, it tries
	// what it does not know as soon as it is safe: a known healing grass
	// is worth more than an unknown one when it matters.
	early := g.Depth*earlyFloors <= g.Dungeon.Floors
	if s := unknown(CategoryScroll); s != nil && (g.Player == g.Stairs || b.ReadAnywhere) {
		// On the stairs only, on every floor: a scroll may not be undone
		// (the article "原始に続く穴 安定攻略への道"), and some bring the
		// monsters of the floor round the player (引き寄せ, 魔物部屋):
		// the bots read them anywhere on the first floors, and that was
		// three of seven of their deaths on 1-5F (2026-11-28).
		return b.use(s, commandRead)
	}
	// More often (Shougo 2026-12-07: unknown, a scroll is a card hardly
	// worth one, and the bots died in the big houses with one that may
	// have saved them): with one not known and the stairs near, it walks
	// there to read it, once a floor, at most readTrip steps off, the
	// careful bot.
	if s := unknown(CategoryScroll); s != nil && b.Style != BotReckless && b.readTripOn != g.Level && b.seesStairs(g) {
		if _, n, ok := b.route(g, func(p Point) bool { return p == g.Stairs }); ok && n <= readTrip {
			if action, args := b.approach(g, func(p Point) bool { return p == g.Stairs }); action != "" {
				return action, args
			}
		}
		b.readTripOn = g.Level
	}
	if s := unknown(CategoryGrass); s != nil && (g.HP == g.MaxHP || early && g.HP*10 >= g.MaxHP*7 || b.DrinkAt > 0 && g.HP*100 >= g.MaxHP*b.DrinkAt) {
		return b.use(s, commandDrink)
	}
	return "", nil
}

// drinkAt is DrinkAt as NewBot sets it: the player of issue #6 drank
// unknown grasses a little hurt (11F, 52 of 57 HP). With ReadAnywhere,
// careful, 1200 runs (GoFor and TrapEscape on): cave 959 -> 927 cleared,
// far 50F 112 -> 127; alone, 928 -> 922, 118 -> 113.
const drinkAt = 70

// readTrip is how many steps off the stairs the careful bot walks there
// to read a scroll it does not know (identify).
const readTrip = 15

// probeStaff waves a staff the bot does not know at an enemy to learn it,
// as a player does (Shougo 2026-12-02: the bots knew half of the staffs
// they carried at the end): with no danger, at an enemy on one of its
// lines two tiles away or more, the first the bolt meets; not a
// shopkeeper, nor one of synthesis (it swallows the bolt), nor a mirror
// (it sends it back); not where a wall made would cut the player off
// (wallCuts), the staff maybe one of 壁作り. Each staff once. Not
// b.Unknown.
func (b *Bot) probeStaff(g *Game) (string, []string) {
	if b.Unknown || keeperInSight(g) {
		return "", nil
	}
	s := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryStaff && !b.probed[it] && b.unsure(g, it) && !spoiled(it) && !(it.Known && it.Charges == 0)
	})
	if s == nil || b.dangerous(g, b.threats(g)) {
		return "", nil
	}
	for _, m := range g.visibleEnemies() {
		if m.Keeper || m.room() > 0 || sendsBack(g, m, reflectStaffs) {
			continue
		}
		d, _, ok := g.lineTo(g.Player, m.Pos, maxReach)
		if !ok || !firstOnLine(g, d, m) {
			continue
		}
		if b.mayWall(g, s) && wallCuts(g, g.Player.Add(d)) {
			continue
		}
		if name := directionName(d); g.Facing != name {
			return "turn", []string{name}
		}
		if b.probed == nil {
			b.probed = map[*Item]bool{}
		}
		b.probed[s] = true
		return b.use(s, commandWave)
	}
	return "", nil
}

// firstOnLine says whether m is the first creature from the player that
// way (d).
func firstOnLine(g *Game, d Point, m *Monster) bool {
	for p := g.Player.Add(d); p != m.Pos; p = p.Add(d) {
		if g.MonsterAt(p) != nil {
			return false
		}
	}
	return true
}

// tryTurns is how long the bot keeps a bracelet of a kind it does not
// know on, to learn it (tryOn): many tell themselves only when they work
// (a blow, a trap, a shop).
const tryTurns = 300

// tryOn puts on the bracelets of kinds the bot does not know, one at a
// time, with a way to lift a curse, to learn them, as a player does (Shougo 2026-12-14: the unknown
// first; the player of issue #6 put on each one found at once, the one
// worn taken off for it, and threw away the bad ones once known): one
// not tried yet, with no known one worn worth the most; the one worn
// with the least worth comes off first when the slots are full. One
// tried stays on tryTurns turns or until known. ok says whether the
// choice is made here (action "" to keep what is worn).
func (b *Bot) tryOn(g *Game, bs []*Item, worth map[*Item]int) (string, []string, bool) {
	if b.triedOn == nil {
		b.triedOn = map[*Item]int{}
	}
	unknown := func(it *Item) bool { return !it.Known && !g.identified[it.Def.ID] }
	for _, it := range bs {
		if t, ok := b.triedOn[it]; ok && unknown(it) && g.Turn-t < tryTurns {
			return "", nil, true
		}
	}
	// Only one known not to be cursed (a shop's price told it: meet), or
	// with a way to lift a curse known (canUncurse), as the player of
	// issue #6 carried one: tried with none, the bots wore cursed ones a
	// third longer, and cleared 293 of 400 runs of the cave, not 309
	// (2026-12-14).
	uncurse := b.canUncurse(g)
	next := carried(g, func(it *Item) bool {
		_, tried := b.triedOn[it]
		// (Not one its price tells is bad: braceletWorth.)
		return it.Def.Category == CategoryBracelet && !it.Equipped && !it.ForSale && !tried && unknown(it) && !it.curseKnown() &&
			worth[it] != worthNone && (uncurse || it.curseTold())
	})
	if next == nil || slices.ContainsFunc(bs, func(it *Item) bool { return worth[it] >= worthTop }) {
		return "", nil, false
	}
	if len(bs) >= maxBracelets {
		low := bs[0]
		for _, it := range bs {
			if worth[it] < worth[low] {
				low = it
			}
		}
		a, args := b.use(low, commandUnequip)
		return a, args, true
	}
	b.triedOn[next] = g.Turn
	a, args := b.use(next, commandEquip)
	return a, args, true
}

// canUncurse says whether the bot knows a way to be rid of a cursed
// bracelet put on (tryOn; Shougo 2026-12-14): a scroll of おはらい or a
// pot of 解呪 carried, or a trap of 装備外し found on the floor
// (stripTrap).
func (b *Bot) canUncurse(g *Game) bool {
	if carried(g, func(it *Item) bool { return b.known(g, it, EffectUncurse) || b.known(g, it, EffectClearPot) }) != nil {
		return true
	}
	return slices.ContainsFunc(g.Traps, func(t *Trap) bool { return t.Found && t.Def.Effect == TrapStrip })
}
