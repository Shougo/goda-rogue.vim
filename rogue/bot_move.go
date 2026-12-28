package rogue

// The bot moving: resting, leaving the floor, picking items up,
// exploring, and the routes it walks.

import (
	"container/heap"
	"maps"
	"math"
	"slices"
)

// rest waits to heal (the careful bot), with no enemy in sight and the
// wind still far.
func (b *Bot) rest(g *Game) (string, []string) {
	// (For a hurt ally too, whatever the bot.)
	hurtAlly := slices.ContainsFunc(g.allies(), allyHurt)
	// Once it began, the careful bot rests to full HP, as the player of
	// issue #6 did (Shougo 2026-12-12; it stopped at 70% before, and
	// went on hurt).
	b.resting = b.resting && g.HP < g.MaxHP && b.canRest(g)
	if !hurtAlly && (b.Style == BotReckless || g.HP*10 >= g.MaxHP*7 && !b.resting) {
		return "", nil
	}
	if b.noRestOn != g.Level {
		b.noRest, b.noRestOn = nil, g.Level
	}
	if !b.canRest(g) {
		if room := g.Level.EnteredRoom(g.Player); room >= 0 && len(g.visibleEnemies()) > 0 {
			// Not in this room for a while: an enemy seen in it (one
			// that does not come, say) kept the bot from resting, it
			// stepped out to the corridor, rested, and back in. (From
			// its doorway too, where the room is all seen.)
			if b.noRest == nil {
				b.noRest = map[int]int{}
			}
			b.noRest[room] = g.Turn + shutTurns
		}
		return "", nil
	}
	if action, args := b.keepOff(g); action != "" {
		return action, args
	}
	b.resting = b.Style != BotReckless
	// Rest in a room, not in a corridor, where whatever comes is seen
	// coming (the articles on 浜辺の魔洞, shiren2424), and next to its
	// way out, not in the open (Brogue, Shougo 2026-12-08: in the open,
	// what comes surrounds the player; a step from there takes it into
	// the corridor, to fight one at a time: the answer of a corridor).
	restOn := func(p Point, byDoor bool) bool {
		room := g.Level.RoomAt(p)
		return room >= 0 && !g.entrance(p) && !b.keepersNear(g)[p] && g.Turn >= b.noRest[room] && (!byDoor || nextToEntrance(g, p))
	}
	if !restOn(g.Player, true) {
		for _, byDoor := range []bool{true, false} {
			if !byDoor && g.Level.RoomAt(g.Player) >= 0 {
				break
			}
			if step, n, ok := b.route(g, func(p Point) bool { return restOn(p, byDoor) }); ok && n <= restWalk && g.MonsterAt(step) == nil {
				return "move", []string{directionName(step.Sub(g.Player))}
			}
		}
	}
	return "wait", nil
}

// nextToEntrance says whether p is next to a tile of its room at its way
// out (Game.entrance).
func nextToEntrance(g *Game, p Point) bool {
	for _, d := range Directions {
		if q := p.Add(d); g.Level.RoomAt(q) == g.Level.RoomAt(p) && g.entrance(q) {
			return true
		}
	}
	return false
}

// restWalk is how far the bot walks to rest in a room.
const restWalk = 10

// canRest says whether the player can rest: no enemy in sight, the wind
// far, and food enough (resting costs food): fullness over 40%, or below
// half its HP, over restHungry with food carried (in pots too).
func (b *Bot) canRest(g *Game) bool {
	// (Not on a floor of one big room that is a monster house: they
	// wake about it, Shougo 2026-12-07.)
	if b.windShort(g) || b.sealedHungry(g) {
		return false
	}
	return len(g.visibleEnemies()) == 0 && len(struck(g)) == 0 && !b.windNear(g) && !(g.House >= 0 && g.Level.big()) &&
		(g.Fullness*100 > g.Dungeon.Rules.Fullness*40 || g.HP*2 < g.MaxHP && g.Fullness*100 > g.Dungeon.Rules.Fullness*restHungry && foodTotal(g) > g.Fullness)
}

// restHungry is the fullness, in % of the max, over which the bot rests
// below half its HP with food carried (D3, Shougo 2026-12-19: far 99F, it
// explored 93F at 87 of 428 HP and 32% full, food carried, and met 魔鎧).
const restHungry = 15

// windNear says whether the first wind is near: time to leave.
func (b *Bot) windNear(g *Game) bool {
	return g.FloorTurns >= g.Dungeon.Rules.WindTurns[0]-100
}

// leave goes to the stairs and down: the reckless bot as soon as it knows
// where they are, the careful one when the wind is near, it is hungry with
// nothing to eat, it sees an enemy it would likely lose to, the floor is
// a dangerous one, or it is the last one (nothing found there is of any
// use: the stairs clear the dungeon).
func (b *Bot) leave(g *Game) (string, []string) {
	last := g.Depth >= g.Dungeon.Floors
	if !b.seesStairs(g) {
		return "", nil
	}
	if !last && !b.alliesAlong(g) {
		return "", nil
	}
	// Once on its way, it keeps on for a few turns: a reason that holds
	// on one tile and not on the next (an enemy in sight from there)
	// would send it back and forth.
	if !last && !b.wantsDown(g) {
		return "", nil
	}
	if !last && b.gearLeft(g) {
		return "", nil
	}
	if !last && b.allyLags(g) {
		// (Its allies follow it: a few turns bring them.)
		return "wait", nil
	}
	b.goDown(g)
	return b.toStairs(g)
}

// wantsDown says whether the bot would leave the floor, the way down
// found: on its way already (goDown), else not with food near and little
// carried (food first, for the reckless bot too: pick); the reckless bot
// then, the careful one with a reason (the wind near, hungry, threatened,
// a dangerous or a costly floor) or the floor explored as far as it is
// worth (exploredNear).
func (b *Bot) wantsDown(g *Game) bool {
	if b.leaving.depth == g.Depth && g.Turn < b.leaving.until {
		return true
	}
	if !b.windNear(g) && !g.Sealed && b.lowOnFood(g) && b.foodNear(g) {
		return false
	}
	return b.Style == BotReckless || b.windNear(g) || b.hungry(g) || b.threatened(g) ||
		b.dangerousFloor(g) || b.costlyFloor(g) || b.exploredNear(g) || b.quickFloor(g)
}

// quickDown is QuickDown as NewBot sets it. From 23F of 30 in the cave,
// the floors took the bot 165 turns, not 270 (the player of issue #6
// 182), for as many cleared (1200 runs: 936, 928; far 50F 93, 118).
const quickDown = 75

// quickFloor says whether the floor is deep enough to go down once the
// stairs are seen (QuickDown), and none of the items the bot wants is in
// reach. Leaving those too made no odds (cave 932).
func (b *Bot) quickFloor(g *Game) bool {
	if b.QuickDown <= 0 || g.Depth*100 < g.Dungeon.Floors*b.QuickDown {
		return false
	}
	_, n, ok := b.route(g, func(p Point) bool { return b.wants(g, p) })
	return !ok || n > 2*b.reach(g)
}

// goDown marks the bot on its way down, for leaveTurns turns, unless it
// is already.
func (b *Bot) goDown(g *Game) {
	if !(b.leaving.depth == g.Depth && g.Turn < b.leaving.until) {
		b.leaving.depth, b.leaving.until = g.Depth, g.Turn+leaveTurns
	}
}

// alliesAlong says whether the bot may go down for 仲間を失わない: every
// ally would come along (else it waits; they follow it).
func (b *Bot) alliesAlong(g *Game) bool {
	if _, ok := g.rule(ChallengeKeepAllies); !ok {
		return true
	}
	return !slices.ContainsFunc(g.allies(), func(m *Monster) bool { return !g.comesAlong(m) })
}

// allyLags says whether the bot waits for an ally before it goes down
// (Shougo 2026-12-21: the bots use their allies): one near (guardReach)
// that would not come along, for allyWaitTurns a floor at most, and none
// awake enemy in sight.
func (b *Bot) allyLags(g *Game) bool {
	if b.allyWait.depth != g.Depth {
		b.allyWait.depth, b.allyWait.turns = g.Depth, 0
	}
	if b.allyWait.turns >= allyWaitTurns || foesAwake(g) {
		return false
	}
	if !slices.ContainsFunc(g.allies(), func(m *Monster) bool {
		return !g.comesAlong(m) && chebyshev(m.Pos, g.Player) <= guardReach && m.order() == OrderFollow
	}) {
		return false
	}
	b.allyWait.turns++
	return true
}

// allyWaitTurns is how many turns a floor the bot waits for its allies at
// its way down (allyLags).
const allyWaitTurns = 20

// leaveTurns is for how many turns a bot that turned to the stairs keeps
// going to them.
const leaveTurns = 10

// toStairs goes to the stairs, and down them.
func (b *Bot) toStairs(g *Game) (string, []string) {
	// (Also on what looks like stairs: a mimic the player came to stand
	// on without walking there, which walking has no step to.)
	if g.stairsAt(g.Player) {
		if action, args := b.useUp(g); action != "" {
			return action, args
		}
		return "stairs", nil
	}
	return b.walk(g, func(p Point) bool { return b.stairs(g, p) })
}

// useUp uses, on the stairs, what it carries that would be gone on the
// floor below (a course of 支給 毎階, Shougo 2026-12-06: the bot knows the
// rules of its dungeon), for what stays there: its parameters and its
// money (each use costs a turn, and fullness). The food it knows, but
// rotten (full, the stomach grows); the grasses it knows that do no harm
// that stays (any fills a little; one of HP at full HP raises its max);
// a known pot of 換金 for the rest (the money carried, in a pot too, goes
// to the purse: resupply). Not merging nor the scrolls of upgrade: the
// gear is gone too. Not with an enemy in sight that would beat it.
func (b *Bot) useUp(g *Game) (string, []string) {
	if !g.losesItems() || g.Sealed || b.threatened(g) {
		return "", nil
	}
	if it := carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryFood && !spoiled(it) && !b.unsure(g, it) && it.Def.Effect != EffectRotten
	}); it != nil {
		return b.use(it, commandEat)
	}
	if it := carried(g, func(it *Item) bool {
		if it.Def.Category != CategoryGrass || spoiled(it) {
			return false
		}
		def, n := b.kindsOf(g, it)
		return n == 1 && !harmfulGrass(def.Effect)
	}); it != nil {
		return b.use(it, commandDrink)
	}
	pot := carried(g, func(it *Item) bool { return b.known(g, it, EffectCash) })
	if pot == nil || len(pot.Contents) >= pot.Charges {
		return "", nil
	}
	// (Not a pot: a pot holds none.)
	if it := carried(g, func(it *Item) bool {
		return !it.Equipped && it.Def.Category != CategoryMoney && it.Def.Category != CategoryPot
	}); it != nil {
		return b.putIn(pot, it)
	}
	return "", nil
}

// harmfulGrass says whether a grass of the effect e does the player harm
// on the stairs (useUp): a bad state (gone on the floor below, but a
// danger there), a warp off the stairs, or a loss that stays (what is
// known, the max fullness, the level).
func harmfulGrass(e Effect) bool {
	switch m := MagicEffect(e); {
	case e == EffectForget || e == EffectLessFull:
		return true
	case m == MagicHaste || m == MagicLevelUp || m == MagicUnhurt:
		return false
	case slices.Contains(magicEffects, m):
		return true
	}
	return false
}

// stairs says whether p looks like stairs to the bot: the stairs or a
// mimic that looks like them, seen (it cannot tell them apart).
func (b *Bot) stairs(g *Game, p Point) bool {
	return g.stairsAt(p) && g.IsSeen(p)
}

// leaveBigHouse heads for the stairs it sees, and goes down, on a floor of
// one big room that is a monster house: its monsters wake about the
// player one by one, the stairs in sight; a player leaves before they
// surround it (Shougo 2026-12-07: they took the careful bot's runs of the
// cave from 88% to 78%). The careful bot only; a danger answered first.
func (b *Bot) leaveBigHouse(g *Game) (string, []string) {
	if b.Style == BotReckless || !bigHouseFloor(g) || !b.seesStairs(g) {
		return "", nil
	}
	// Several awake coming: a scroll for the whole room first, before
	// they surround it (Shougo 2026-12-07: of the deaths of the cave, half
	// were on these floors, surrounded, every answer hopeless then, the
	// cards for one enemy at a time of no use).
	awake := 0
	for _, m := range g.visibleEnemies() {
		if !m.Dozing && chebyshev(m.Pos, g.Player) <= bigHouseNear {
			awake++
		}
	}
	if awake >= bigHouseAwake {
		if it := carried(g, func(it *Item) bool { return roomScroll(b, g, it) }); it != nil {
			b.bigHouseDid = "read"
			return b.take(g, &botAnswer{item: it, command: commandRead})
		}
		// No scroll: a pot for the whole room (housePot).
		if a, ok := b.housePot(g); ok {
			return b.take(g, &a)
		}
		// None known: a scroll not identified that may be one, a bet
		// (Shougo 2026-12-07: an unknown item is the last bet; 7 of the 8
		// floors the bots carried one on, they died).
		if it := carried(g, func(it *Item) bool { return b.mayBeRoomScroll(g, it) }); it != nil {
			b.bigHouseDid = "read"
			return b.take(g, &botAnswer{item: it, command: commandRead})
		}
	}
	// A way to the stairs not next to a monster asleep, if there is one:
	// a step by one wakes it by its chance (Shougo 2026-12-07: the bot
	// walked straight on, past them).
	avoid := map[Point]bool{}
	// (Those in sight: one out of sight, or invisible, the player does
	// not know of.)
	for _, m := range g.visibleEnemies() {
		if m.Dozing {
			avoid[m.Pos] = true
			for _, d := range around {
				avoid[m.Pos.Add(d)] = true
			}
		}
	}
	if !avoid[g.Player] {
		if step, _, ok := b.routeAvoiding(g, func(p Point) bool { return b.stairs(g, p) }, avoid); ok && g.MonsterAt(step) == nil {
			if name := directionName(step.Sub(g.Player)); name != "" {
				if direct, args := b.toStairs(g); direct != "move" || len(args) != 1 || args[0] != name {
					// (Another way than the straight one.)
					b.bigHouseDid = "detour"
				}
				return "move", []string{name}
			}
		}
	}
	action, args := b.toStairs(g)
	if action != "move" {
		return action, args
	}
	// A monster in the way (asleep, say: the bot tried the step on and
	// on): round it, a step no farther from the stairs; else at it.
	step := g.Player.Add(Directions[args[0]])
	m := g.MonsterAt(step)
	if m == nil || m.Ally {
		return action, args
	}
	stairs := b.stairsSeen(g)
	best, far := "", chebyshev(g.Player, stairs)
	for _, name := range clockwise {
		q := g.Player.Add(Directions[name])
		if d := chebyshev(q, stairs); d <= far && g.Level.At(q).Walkable() && !g.occupied(q) && g.clearFrom(g.Player, Directions[name]) && g.foundTrapAt(q) == nil {
			best, far = name, d
		}
	}
	if best != "" {
		return "move", []string{best}
	}
	if g.Facing != args[0] {
		return "turn", args
	}
	return "attack", nil
}

// bigHouseFloor says whether the floor is one big room that is a monster
// house.
func bigHouseFloor(g *Game) bool {
	return g.House >= 0 && g.Level.big()
}

// On a floor of one big room that is a monster house: with
// bigHouseAwake monsters awake within bigHouseNear tiles or more, the bot
// reads a scroll for the whole room it has.
const (
	bigHouseAwake = 3
	bigHouseNear  = 4
)

// roomScroll says whether it is a scroll the bot knows that takes the
// enemies of the whole room: 全滅, or of sleep or confusion.
func roomScroll(b *Bot, g *Game, it *Item) bool {
	if it.Def.Category != CategoryScroll {
		return false
	}
	return b.known(g, it, EffectWipe) || b.known(g, it, Effect(MagicSleep)) || b.known(g, it, Effect(MagicConfuse))
}

// mayBeRoomScroll says whether it is a scroll not identified that may be
// one for the whole room (roomScroll).
func (b *Bot) mayBeRoomScroll(g *Game, it *Item) bool {
	if it.Def.Category != CategoryScroll || spoiled(it) || !b.unsure(g, it) {
		return false
	}
	return slices.ContainsFunc(b.mayBe(g, it), func(def *ItemDef) bool {
		return def.Effect == EffectWipe || def.Effect == Effect(MagicSleep) || def.Effect == Effect(MagicConfuse)
	})
}

// seesStairs says whether the bot has seen stairs, or what looks like
// them.
func (b *Bot) seesStairs(g *Game) bool {
	if g.IsSeen(g.Stairs) {
		return true
	}
	return slices.ContainsFunc(g.Decoys, func(d Decoy) bool { return g.IsSeen(d.Pos) })
}

// stairsSeen is the nearest tile of what seesStairs has seen. (Not
// g.Stairs: with only a mimic seen, the bot would know where the real ones
// are.)
func (b *Bot) stairsSeen(g *Game) Point {
	best, found := g.Stairs, g.IsSeen(g.Stairs)
	for _, d := range g.Decoys {
		if g.IsSeen(d.Pos) && (!found || chebyshev(d.Pos, g.Player) < chebyshev(best, g.Player)) {
			best, found = d.Pos, true
		}
	}
	return best
}

// pick walks to the nearest item seen that it can take: not for sale, and
// with room in the inventory (money always). The careful bot that knows
// the stairs leaves one too far to be worth the walk, as exploredEnough
// counts it: else it would walk toward the item, find the floor explored
// enough a step farther from the rest of it, turn to the stairs, and so
// on, back and forth.
func (b *Bot) pick(g *Game) (string, []string) {
	if b.sealedHungry(g) || b.Style != BotReckless && b.windShort(g) {
		return "", nil
	}
	want := func(p Point) bool { return b.wants(g, p) }
	if b.Style != BotReckless && b.seesStairs(g) {
		if _, n, ok := b.route(g, want); !ok || n > 2*b.reach(g) {
			return "", nil
		}
	}
	return b.approach(g, want)
}

// wanted says whether an item the bots would pick up lies on p (seen, not
// under the player).
func wanted(g *Game, p Point) bool {
	full := len(g.Inventory) >= g.Dungeon.Rules.Capacity
	it, ok := g.ItemAt(p)
	return ok && g.IsSeen(p) && p != g.Player && !it.ForSale && !it.Stuck && !g.NoPickup && (!useless(g, it) || roomyPick(g, it)) &&
		(!full || it.Def.Category == CategoryMoney) && !keepersSpot(g, p)
}

// roomLeft is how much room in the inventory the bots keep, picking up
// what they have no use for yet (roomyPick).
const roomLeft = 4

// roomyPick says whether the bots pick up it, of no use to them yet,
// with roomLeft room or more in the inventory: a pot not known, a
// bracelet, a weapon or a shield (Shougo 2026-12-07: with room on the
// first floors, they left 0.44 pots a floor, 0.28 bracelets, 0.24
// shields and 0.14 weapons, of the cave). A pot is tried (probePot);
// all are the first to go when the inventory is full (worth nothing:
// tidy, the trades).
func roomyPick(g *Game, it *Item) bool {
	if spoiled(it) || len(g.Inventory) > g.Dungeon.Rules.Capacity-roomLeft {
		return false
	}
	switch it.Def.Category {
	case CategoryPot:
		return !g.identified[it.Def.ID]
	case CategoryBracelet, CategoryWeapon, CategoryShield:
		return true
	}
	return false
}

// keepersSpot says whether p is where a shopkeeper stands (its place):
// it goes back there, and a bot after an item there walked in and out of
// the shop for good.
func keepersSpot(g *Game, p Point) bool {
	return g.Shop != nil && slices.ContainsFunc(g.Shop.Keepers, func(k *Monster) bool { return !k.Angry && k.home == p })
}

// explore walks to the nearest tile seen next to one not seen yet, that
// may lead somewhere (promising); with no such tile and no way to the
// stairs yet, to any.
func (b *Bot) explore(g *Game) (string, []string) {
	if action, args := b.towardStairs(g); action != "" {
		return action, args
	}
	if action, args := b.senseItems(g); action != "" {
		return action, args
	}
	if action, args := b.approach(g, func(p Point) bool { return b.unexplored(g, p) }); action != "" {
		return action, args
	}
	// (Stairs seen from afar, by a scroll of light say, may have no way
	// to them yet.)
	if _, _, ok := b.route(g, func(p Point) bool { return b.stairs(g, p) }); ok {
		return "", nil
	}
	return b.approach(g, func(p Point) bool { return frontier(g, p) })
}

// unexplored says whether p is a tile to explore from: next to one not
// seen yet, not on water, and promising. (Water walked, with a bracelet
// of 水渡り, holds no room nor item: a bot swept a dark lake tile by tile
// for 700 turns, the way to the stairs by land not taken, till the wind,
// far 99F 58F, 2026-12-18. With nothing else left, explore goes on to
// any frontier, the water's too.)
func (b *Bot) unexplored(g *Game, p Point) bool {
	return frontier(g, p) && g.Level.At(p) != TileWater && b.promising(g, p)
}

// promising says whether exploring on from p may find a room: a floor is
// three by three sections with a room at most each, and a corridor runs
// between two sections next to each other, so a corridor in a section
// whose room is seen, with the rooms of the sections around it seen too,
// leads to nothing new (a player knows the floor has no more rooms
// there). Any tile is promising in a room, in a maze, in a big room, and
// where the layout is known (frontier).
func (b *Bot) promising(g *Game, p Point) bool {
	l := g.Level
	if l.Maze || len(l.Rooms) <= 1 || l.At(p) != TileCorridor || g.Dungeon.Rules.Layout {
		return true
	}
	if !b.deciding || !b.hasRooms {
		b.seenRooms = [gridCols * gridRows]bool{}
		for _, r := range l.Rooms {
			if g.IsSeen(Point{r.X, r.Y}) || g.IsSeen(Point{r.X + r.W - 1, r.Y + r.H - 1}) || g.IsSeen(Point{r.X + r.W/2, r.Y + r.H/2}) {
				b.seenRooms[section(Point{r.X, r.Y})] = true
			}
		}
		b.hasRooms = true
	}
	s := section(p)
	for _, d := range []Point{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		x, y := s%gridCols+d.X, s/gridCols+d.Y
		if x >= 0 && y >= 0 && x < gridCols && y < gridRows && !b.seenRooms[y*gridCols+x] {
			return true
		}
	}
	return false
}

// section returns the section of the floor p is in.
func section(p Point) int {
	return min(p.Y/secHeight, gridRows-1)*gridCols + min(p.X/secWidth, gridCols-1)
}

// approach walks toward goal as walk does, but waits instead of a step
// next to an enemy coming at the player, so that the enemy steps next to
// it and the player strikes first (the articles on 浜辺の魔洞, shiren2424:
// lead the enemy, take the first move). A fast enemy acts twice whatever
// the player does: no waiting for it. Nor twice for one that did not
// come, as await (a bot waited 330 turns for one in a room, seen from its
// doorway, that did not come).
func (b *Bot) approach(g *Game, goal func(Point) bool) (string, []string) {
	action, args := b.walk(g, goal)
	if action != "move" && action != "dash" || len(args) != 1 {
		return action, args
	}
	p := g.Player.Add(Directions[args[0]])
	b.awaitOn(g)
	for _, m := range g.visibleEnemies() {
		// (Not for one that never moves: it would wait for ever.)
		// Nor for one that strikes from afar: it does not come.
		if !m.Dozing && !m.Speed.fast() && !m.still() && !strikesFromAfar(m) && chebyshev(m.Pos, g.Player) == 2 && chebyshev(m.Pos, p) == 1 {
			if at, ok := b.awaited[m]; ok && at == m.Pos {
				continue
			}
			b.awaited[m] = m.Pos
			return "wait", nil
		}
	}
	if b.checkFirst(g, p) {
		// A swing at nothing checks the tile for a trap.
		if g.Facing != args[0] {
			return "turn", args
		}
		return "attack", nil
	}
	return action, args
}

// checkFirst says whether the bot checks the tile p for a trap before
// stepping on it: a tile not known safe in a monster house whose monsters
// sleep (a monster house has more traps; a sleeping trap or a mine among
// them can end the run), or next to an enemy asleep (a trap of sleep or
// confusion there wakes it next to a player who cannot act: the stream
// on 超神髄 of 2026-12-14, Shougo).
func (b *Bot) checkFirst(g *Game, p Point) bool {
	if g.IsSafe(p) || g.MonsterAt(p) != nil {
		return false
	}
	house := g.House >= 0 && g.Level.RoomAt(p) == g.House
	for _, m := range g.visibleEnemies() {
		if !m.Dozing || m.Keeper {
			continue
		}
		if house && m.House || b.CheckBySleepers && chebyshev(m.Pos, p) == 1 {
			return true
		}
	}
	return false
}

// frontier says whether p, known, is next to a tile not seen yet that is
// worth a look (unlooked).
func frontier(g *Game, p Point) bool {
	if p == g.Player {
		return false
	}
	// (around, not the map Directions: going through a map is slow, and
	// the bots ask this of every tile they can reach.)
	for _, d := range around {
		q := p.Add(d)
		if g.unlooked(q) {
			return true
		}
	}
	return false
}

// unlooked says whether q is a tile not seen yet that may show something:
// any, or where the layout is known, the floor of a room (what lies on
// the floor lies in the rooms: the corridors only lead there) or of a
// maze.
func (g *Game) unlooked(q Point) bool {
	if _, ok := g.index(q); !ok || g.IsSeen(q) {
		return false
	}
	if !g.Dungeon.Rules.Layout {
		return true
	}
	t := g.Level.At(q)
	return t == TileRoom || g.Level.Maze && t.Walkable()
}

// exploreReach is how far the nearest tile to explore can be, in steps,
// for a careful bot that knows the stairs to go on exploring, with food
// for a few floors: beyond, the rest of the floor is not worth the walk
// (and the food, and the wind). An item it wants is worth twice the walk.
const exploreReach = 12

// exploredNear says whether the floor is explored enough to leave: no
// item the bot wants nor tile to explore worth the steps within its
// reach (the article "シレン5で上達するための思考法": no step without a
// reason), the stairs found or not.
func (b *Bot) exploredNear(g *Game) bool {
	reach := b.reach(g)
	if _, n, ok := b.route(g, func(p Point) bool { return b.wants(g, p) }); ok && n <= 2*reach {
		return false
	}
	_, n, ok := b.route(g, func(p Point) bool { return b.unexplored(g, p) })
	return !ok || n > reach
}

// reach returns how far a tile to explore is worth walking to, by the
// food, in pots too (bank; not rotten): half as far with food for fewer
// than three floors, half again as far with food for five or more.
func (b *Bot) reach(g *Game) int {
	r := g.Dungeon.Rules
	food := foodTotal(g)
	switch floors := food * r.HungerTurns / hungerRate(g) / max(b.floorTurns(), 1); {
	case floors < 3:
		return exploreReach / 2
	case floors >= 5:
		return exploreReach * 3 / 2
	}
	return exploreReach
}

// walk steps toward the nearest tile that goal accepts, over the tiles
// seen, around the traps found and the monsters; "" when none is
// reachable.
func (b *Bot) walk(g *Game, goal func(Point) bool) (string, []string) {
	p, _, ok := b.route(g, goal)
	if !ok {
		return "", nil
	}
	// Onto the goods of a shop or an item of no use, a dash: it stops on
	// them without picking them up (leaving with goods is stealing). Not
	// onto an ally, nor a trap found: a dash stops before them, taking no
	// turn, where a step changes places with the ally, or steps on the
	// trap (an ally, following, stood on a heavy pot in the way out of a
	// dead end: the bot waited 700 turns, till the wind; a bot dashed
	// toward a scroll it had put down on a trap till it was lost).
	// Onto money too, with a pot to try (probing): put in the pot, not
	// in the purse; or to carry, to throw (wantsPile).
	if it, ok := g.ItemAt(p); ok && (it.ForSale || useless(g, it) && !roomyPick(g, it) || it.Def.Category == CategoryMoney && (b.probing(g) || wantsPile(g, it))) &&
		g.MonsterAt(p) == nil && g.foundTrapAt(p) == nil {
		return "dash", []string{directionName(p.Sub(g.Player))}
	}
	return "move", []string{directionName(p.Sub(g.Player))}
}

// route finds the nearest tile that goal accepts, as walk does, and
// returns the first step toward it and how many steps it is away.
func (b *Bot) route(g *Game, goal func(Point) bool) (Point, int, bool) {
	// Around the lines of an enemy that charges, pulls or shoots, if
	// there is a way: on one, it reaches the player from afar. Not far
	// round, the bot fit (detourMax), but by the keepers where it may blow
	// up (passBy): a bot walked 79 steps round a cannon's lines to stairs
	// 5 steps off, lost sight of the cannon on the way, and came back.
	lines := b.lines(g)
	if b.AvoidSleepers {
		lines = b.withSleepers(g, lines)
	}
	if len(lines) == 0 {
		return b.routeAvoiding(g, goal, nil)
	}
	p, n, ok := b.routeAvoiding(g, goal, lines)
	if ok && (b.passBy == g.Level || g.HP*2 < g.MaxHP) {
		return p, n, true
	}
	q, m, direct := b.routeAvoiding(g, goal, nil)
	if ok && (!direct || n <= detourMax(m)) {
		return p, n, true
	}
	return q, m, direct
}

// foundTraps are where the traps of e the player has found lie, with no
// item on them (one to step on).
func foundTraps(g *Game, e TrapEffect) []Point {
	var at []Point
	for _, t := range g.Traps {
		if _, item := g.ItemAt(t.Pos); t.Found && t.Def.Effect == e && !item {
			at = append(at, t.Pos)
		}
	}
	return at
}

// routeIf is route when some tile may be a goal (any): else no way.
func (b *Bot) routeIf(g *Game, any bool, goal func(Point) bool) (Point, int, bool) {
	if !any {
		return Point{}, 0, false
	}
	return b.route(g, goal)
}

// withSleepers returns lines and the tiles next to the enemies in
// sight asleep that may wake there (WakeNear), as a new map: a step
// there may wake them, so round them too if there is a way (Shougo,
// 2026-12-20).
func (b *Bot) withSleepers(g *Game, lines map[Point]bool) map[Point]bool {
	var out map[Point]bool
	for _, m := range g.visibleEnemies() {
		if !m.Dozing || m.Def.WakeNear == 0 {
			continue
		}
		if out == nil {
			out = maps.Clone(lines)
		}
		for _, d := range around {
			out = addLine(out, m.Pos.Add(d))
		}
	}
	if out == nil {
		return lines
	}
	return out
}

// detourMax is how many steps the bots go round the lines of enemies
// for a way of n steps through them.
func detourMax(n int) int { return 2*n + 10 }

// lines is reachLines, and keepersNear where the bot passes by them (it
// walks round them too, if it can), worked out once an action.
func (b *Bot) lines(g *Game) map[Point]bool {
	if b.deciding && b.hasLines {
		return b.enemyLines
	}
	lines := b.senseLines(g, reachLines(g))
	if b.passBy == g.Level {
		for p := range b.keepersNear(g) {
			lines = addLine(lines, p)
		}
	}
	if b.deciding {
		b.enemyLines, b.hasLines = lines, true
	}
	return lines
}

// reachLines returns the tiles from where the enemies in sight, awake,
// would charge, pull or shoot the player.
func reachLines(g *Game) map[Point]bool { return linesOf(g, g.visibleEnemies()) }

// linesOf returns the tiles from where the enemies ms, awake, would
// charge, pull or shoot (the player, or an ally in the way).
func linesOf(g *Game, ms []*Monster) map[Point]bool {
	var lines map[Point]bool
	for _, m := range ms {
		if m.Dozing {
			continue
		}
		if a, ok := m.ability(AbilityAfflict); ok && a.Values[1] == 0 {
			// Next to one that brings a state: kept off (afflict.go).
			for _, d := range around {
				lines = addLine(lines, m.Pos.Add(d))
			}
		}
		reach := lineReach(m)
		for _, d := range around {
			p := m.Pos
			for range reach {
				p = p.Add(d)
				if _, _, ok := g.lineTo(m.Pos, p, reach); ok {
					lines = addLine(lines, p)
				} else if chebyshev(m.Pos, p) > 1 {
					break
				}
			}
		}
	}
	return lines
}

// lineReach is how far m charges, pulls or shoots along a line (0 if it
// does none).
func lineReach(m *Monster) int {
	reach := 0
	for _, n := range lineAbilities {
		if a, ok := m.ability(n); ok {
			reach = max(reach, a.Values[0])
		}
	}
	return reach
}

// addLine adds p to lines, made when the first comes (most turns have
// none: no map then).
func addLine(lines map[Point]bool, p Point) map[Point]bool {
	if lines == nil {
		lines = map[Point]bool{}
	}
	lines[p] = true
	return lines
}

// botWays are the ways from the player to every tile the bot can walk
// to: the tiles in the order a search from the player reaches them
// (nearest first), and the tile each is reached from, by index (-1: not
// reached). The search goes on only as far as asked (reach): a goal near
// the player is found without searching the whole floor; the order is
// the same.
type botWays struct {
	order, from []int
	// blocked says, by index, whether the search may not step onto a tile
	// (avoided, or not passable): 0 not asked yet, 1 open, 2 blocked. A
	// tile is asked once, not from each of its neighbors.
	blocked []int8
	start   int
	// next is the index in order of the next tile to search from; the
	// search is over when it reaches its end.
	next int
	b    *Bot
	g    *Game
	// avoid are the tiles avoided.
	avoid map[Point]bool
	// zone is what the search keeps out of by the keepers (keptOut).
	zone map[Point]bool
	// steps and offsets are those of the level (Level.steps,
	// aroundOffsets).
	steps   []uint8
	offsets [8]int
}

// ways returns the ways from the player, not through the tiles avoid.
// The search does not depend on where the bot wants to go, so while it
// decides on an action (Next) there is one search for all its rules, and
// one more for each other set of tiles to avoid: the lines of the enemies
// (route), the monsters asleep (leaveBigHouse).
func (b *Bot) ways(g *Game, avoid map[Point]bool) *botWays {
	w := &botWays{}
	if b.deciding {
		for _, w := range b.searched[:b.searches] {
			if maps.Equal(w.avoid, avoid) {
				return w
			}
		}
		if b.searches == len(b.searched) {
			b.searched = append(b.searched, w)
		}
		w = b.searched[b.searches]
		b.searches++
	}
	l := g.Level
	if cap(w.from) < len(l.Tiles) {
		w.from = make([]int, len(l.Tiles))
	}
	w.from = w.from[:len(l.Tiles)]
	for i := range w.from {
		w.from[i] = -1
	}
	if cap(w.blocked) < len(l.Tiles) {
		w.blocked = make([]int8, len(l.Tiles))
	}
	w.blocked = w.blocked[:len(l.Tiles)]
	clear(w.blocked)
	w.order, w.next = w.order[:0], 0
	w.b, w.g, w.avoid, w.zone = b, g, avoid, b.keptOut(g)
	for p, no := range avoid {
		if i, ok := g.index(p); ok && no {
			w.blocked[i] = 2
		}
	}
	// (The few monsters now, not looked for on every tile.)
	for _, m := range g.Monsters {
		if i, ok := g.index(m.Pos); ok && !b.stepsBy(g, m.Pos) {
			w.blocked[i] = 2
		}
	}
	w.steps, w.offsets = l.steps(), aroundOffsets(l.W)
	start, ok := g.index(g.Player)
	if !ok {
		return w
	}
	w.start = start
	w.from[start] = start
	w.order = append(w.order, start)
	return w
}

// reach searches on until the order has more than n tiles, or the search
// is over: whether it has.
func (w *botWays) reach(n int) bool {
	for len(w.order) <= n && w.next < len(w.order) {
		w.searchFrom(w.order[w.next])
		w.next++
	}
	return len(w.order) > n
}

// searchFrom adds the tiles next to the tile pi the search reaches.
func (w *botWays) searchFrom(pi int) {
	g, l := w.g, w.g.Level
	m := w.steps[pi]
	for _, k := range straightFirstAround {
		if m&(1<<k) == 0 {
			continue
		}
		qi := pi + w.offsets[k]
		if w.from[qi] >= 0 {
			continue
		}
		if w.blocked[qi] == 0 {
			w.blocked[qi] = 1
			q := Point{qi % l.W, qi / l.W}
			if !w.b.passableTile(g, q, w.zone) {
				w.blocked[qi] = 2
			}
		}
		if w.blocked[qi] == 2 {
			continue
		}
		w.from[qi] = pi
		w.order = append(w.order, qi)
	}
}

// straightFirstAround are straightFirst, as indexes of around.
var straightFirstAround = func() []int {
	var ks []int
	for _, d := range straightFirst {
		ks = append(ks, slices.Index(around, d))
	}
	return ks
}()

// all searches the whole floor (for what is not reached).
func (w *botWays) all() {
	w.reach(len(w.from))
}

// straightFirst are the directions of the search of the ways: the four
// straight ones before the diagonals, so that of the ways of a same
// length the search finds a straight one (four steps to the right, not
// up-right, right, right, down-right, which is as short and looks lost).
var straightFirst = []Point{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {1, 1}, {-1, 1}, {-1, -1}}

// routeAvoiding is route, not through the tiles avoid.
func (b *Bot) routeAvoiding(g *Game, goal func(Point) bool, avoid map[Point]bool) (Point, int, bool) {
	l := g.Level
	w := b.ways(g, avoid)
	for k := 0; w.reach(k); k++ {
		i := w.order[k]
		if !goal(Point{i % l.W, i / l.W}) {
			continue
		}
		n := 1
		for w.from[i] != w.start {
			i = w.from[i]
			n++
		}
		return Point{i % l.W, i / l.W}, n, true
	}
	return Point{}, 0, false
}

// passable says whether the bot walks through p: not onto a trap found
// (unless found traps are safe, or it does not spring them), nor into a
// calm shopkeeper; over the water with a bracelet for it (Shougo
// 2026-12-13: to lose enemies, to take a short cut).
func (b *Bot) passable(g *Game, p Point) bool {
	return b.passableTile(g, p, b.keptOut(g)) && b.stepsBy(g, p)
}

// keptOut is the tiles by the keepers the bot does not walk through
// (keepersNear), or nil.
func (b *Bot) keptOut(g *Game) map[Point]bool {
	if b.passBy == g.Level {
		return nil
	}
	zone := b.keepersNear(g)
	if zone[g.Player] {
		// (In it, the way out may be through it.)
		return nil
	}
	return zone
}

// passableTile is passable but for who is on p (stepsBy), the tiles kept
// out of (keptOut) worked out: a search asks it of every tile.
func (b *Bot) passableTile(g *Game, p Point, zone map[Point]bool) bool {
	if !g.Knows(p) {
		return false
	}
	if t := g.Level.At(p); !t.Walkable() && !(t == TileWater && g.standsOn(t, p)) {
		return false
	}
	if g.foundTrapAt(p) != nil && !g.Dungeon.Rules.FoundTrapsSafe && !g.wears(EffectTrapper) && !g.floats() {
		return false
	}
	// (The maps are empty but for a few floors: not looked into.)
	if len(b.shut) > 0 && g.Turn < b.shut[p] {
		return false
	}
	return len(zone) == 0 || !zone[p]
}

// stepsBy says whether the bot walks through p for all of the monster on
// it, if any.
func (b *Bot) stepsBy(g *Game, p Point) bool {
	// An enemy is no wall: next to it, the bot fights it (a monster asleep
	// in a corridor would cut the floor off). A calm shopkeeper is one
	// (walking into it asks to pay).
	m := g.MonsterAt(p)
	if m != nil && m.Ally && g.Visible(p) {
		// Not onto an ally on goods: walk dashes onto them, not to pick
		// them up, and a dash stops before an ally, taking no turn (a bot
		// dashed so 3000 times). (Onto one on an item of no use, it
		// steps: walk.)
		if it, ok := g.ItemAt(p); ok && it.ForSale {
			return false
		}
	}
	return m == nil || !g.Visible(p) || m.Ally || m.hostile()
}

// outOfRock walks the player out of the rock, where it loses wallsDamage
// HP a turn, through the rock (with the bracelet of 壁抜け: without it,
// there is no way out): to the tile it set out for (throughWalls), else
// to the nearest tile it can stand on. First of the rules: nothing done
// there is worth the HP.
func (b *Bot) outOfRock(g *Game) (string, []string) {
	if g.Level.At(g.Player) != TileRock || !g.wears(EffectWalls) {
		return "", nil
	}
	if b.digOn == g.Level {
		if step, _, ok := b.rockWay(g, func(p Point) bool { return p == b.dig }, 0, math.MaxInt); ok {
			return "move", []string{step}
		}
	}
	if step, _, ok := b.rockWay(g, func(p Point) bool { return g.Level.At(p) != TileRock }, 0, math.MaxInt); ok {
		return "move", []string{step}
	}
	return "", nil
}

// rockWay is the first step of the way with the fewest tiles of rock,
// then the fewest steps, to a tile goal accepts, through the rock (the
// player wearing the bracelet of 壁抜け), over the tiles seen (no monster
// on them), with at least least and at most rock tiles of rock on the
// way; and the tile. Not round a corner from a floor to a floor (as the
// ways of the bot: a way it would not see). The fewest rock, not the
// shortest: once in the rock, the bot keeps to the way it set out on (it
// took a shorter one through more rock, and died there).
func (b *Bot) rockWay(g *Game, goal func(Point) bool, least, rock int) (string, Point, bool) {
	l := g.Level
	cost := func(rock, steps int) int { return rock*len(l.Tiles) + steps }
	best := map[Point]int{g.Player: 0}
	first := map[Point]string{}
	q := &rockQueue{{p: g.Player}}
	for q.Len() > 0 {
		n := heap.Pop(q).(rockNode)
		if best[n.p] < cost(n.rock, n.steps) {
			continue
		}
		if n.p != g.Player && n.rock >= least && goal(n.p) {
			return first[n.p], n.p, true
		}
		for _, name := range clockwise {
			d := Directions[name]
			to := n.p.Add(d)
			if !g.Knows(to) || !g.standsOn(l.At(to), to) || g.MonsterAt(to) != nil {
				continue
			}
			if it, ok := g.ItemAt(to); ok && it.ForSale {
				// (Stepped on, goods are picked up.)
				continue
			}
			r := n.rock
			if l.At(to) == TileRock {
				r++
			} else if l.At(n.p) != TileRock && !g.clearFrom(n.p, d) {
				continue
			}
			c := cost(r, n.steps+1)
			if old, ok := best[to]; r > rock || ok && old <= c {
				continue
			}
			best[to] = c
			if n.p == g.Player {
				first[to] = name
			} else {
				first[to] = first[n.p]
			}
			heap.Push(q, rockNode{to, r, n.steps + 1})
		}
	}
	return "", Point{}, false
}

// rockNode is a tile of the search of rockWay: the rock and the steps on
// the way to it.
type rockNode struct {
	p           Point
	rock, steps int
}

// rockQueue is the queue of rockWay: the fewest rock first, then the
// fewest steps.
type rockQueue []rockNode

func (q rockQueue) Len() int { return len(q) }
func (q rockQueue) Less(i, j int) bool {
	return q[i].rock < q[j].rock || q[i].rock == q[j].rock && q[i].steps < q[j].steps
}
func (q rockQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *rockQueue) Push(x any)   { *q = append(*q, x.(rockNode)) }
func (q *rockQueue) Pop() any {
	old := *q
	n := old[len(old)-1]
	*q = old[:len(old)-1]
	return n
}

// throughWalls is the bot with nothing else to do, cut off from the rest
// of the floor (a wall made, a room closed): with the bracelet of 壁抜け
// on, it walks through the rock to the stairs seen, or to the nearest
// tile to explore on from (unexplored), that it cannot reach otherwise,
// if the HP lasts (wallsDamage a tile of rock, a quarter of the max HP
// kept); and on to it, once set out (dig: it went back and forth between
// two others). With such a bracelet known carried, it puts it on.
func (b *Bot) throughWalls(g *Game) (string, []string) {
	if !g.wears(EffectWalls) {
		if len(g.bracelets()) >= maxBracelets {
			return "", nil
		}
		if it := carried(g, func(it *Item) bool {
			return it.Def.Category == CategoryBracelet && !it.Equipped && b.known(g, it, EffectWalls)
		}); it != nil {
			b.wallsOn = g.Level
			return b.use(it, commandEquip)
		}
		return "", nil
	}
	if g.debt() > 0 {
		// Out of a shop with goods through a wall is stealing.
		return "", nil
	}
	l := g.Level
	if b.digOn == l && b.dig == g.Player {
		b.digOn = nil
	}
	if b.digOn == l {
		if step, _, ok := b.rockWay(g, func(p Point) bool { return p == b.dig }, 0, (g.HP-g.MaxHP/4)/wallsDamage); ok {
			return "move", []string{step}
		}
	}
	b.digOn = nil
	w := b.ways(g, nil)
	w.all()
	cut := func(p Point) bool {
		i, ok := g.index(p)
		return ok && l.At(p).Walkable() && w.from[i] < 0 && b.passable(g, p) && (p == g.Stairs || b.unexplored(g, p))
	}
	step, to, ok := b.rockWay(g, cut, 1, (g.HP-g.MaxHP/4)/wallsDamage)
	if !ok {
		return "", nil
	}
	b.dig, b.digOn = to, l
	return "move", []string{step}
}

// warpOff is the bot with nothing else to do (cut off on an island, say:
// one has a trap of warp, islandWarp) stepping on a trap of warp it has
// found (stepOnTrap).
func (b *Bot) warpOff(g *Game) (string, []string) {
	if g.scented(EffectIncenseGravity) {
		return "", nil
	}
	return b.stepOnTrap(g, TrapWarp)
}

// stepOnTrap goes to a trap of e the bot has found, with no item on it,
// and steps on it: next to it, onto it, and on it on purpose
// (commandStep) if it did not go off (the rule 見つけた罠 安全).
func (b *Bot) stepOnTrap(g *Game, e TrapEffect) (string, []string) {
	// (Gathered once, not looked for round every tile the walk reaches.)
	traps := foundTraps(g, e)
	if len(traps) == 0 {
		return "", nil
	}
	trap := func(p Point) bool { return slices.Contains(traps, p) }
	if trap(g.Player) {
		b.plan = []botStep{{label: commandStep}}
		return "foot", nil
	}
	for _, name := range clockwise {
		d := Directions[name]
		if p := g.Player.Add(d); trap(p) && g.canStep(d) && g.MonsterAt(p) == nil {
			return "move", []string{name}
		}
	}
	return b.walk(g, func(p Point) bool {
		// (Not where it stands: next to it already, it cannot step on
		// it from there, a monster on it or a corner in the way.)
		if p == g.Player {
			return false
		}
		return slices.ContainsFunc(traps, func(q Point) bool { return chebyshev(p, q) == 1 })
	})
}

// Hurrying down (Shougo 2026-12-18): with the mouth sealed (for the
// floor) and food low, the stairs come first, and with the wind near no
// rest nor walk to an item. Far 99F, 26 starved of 400, 8 of them with
// food they could not eat on a floor of 口封じ, the stairs seen and no
// way to them yet. With the stalls of 2F and 11F (keeperSwap, fallDown)
// careful 400 runs (rl..rl4) on far 99F: starved 26 -> 14, blown away
// 8 -> 6, mean floor 48.8 -> 49.4, cleared 7 -> 6.

// windShort says whether the wind comes too soon for a rest or a walk to
// an item: windNear, or the way down not known yet with less than
// windSearch turns before the first wind.
func (b *Bot) windShort(g *Game) bool {
	if b.windNear(g) {
		return true
	}
	if _, _, ok := b.route(g, func(p Point) bool { return b.stairs(g, p) }); ok {
		return false
	}
	return g.FloorTurns >= g.Dungeon.Rules.WindTurns[0]-windSearch
}

// windSearch is how many turns before the first wind a bot not knowing
// the way down stops resting and picking up.
const windSearch = 400

// sealedHungry says whether the player's mouth is sealed with food low:
// nothing carried can be eaten, the stairs open it.
func (b *Bot) sealedHungry(g *Game) bool {
	return g.Sealed && b.lowOnFood(g)
}

// towardStairs explores, the stairs seen with no way to them yet and the
// bot wanting down (or sealedHungry), toward the tiles not seen nearest
// the stairs.
func (b *Bot) towardStairs(g *Game) (string, []string) {
	if !b.seesStairs(g) || !b.wantsDown(g) && !b.sealedHungry(g) {
		return "", nil
	}
	if _, _, ok := b.route(g, func(p Point) bool { return b.stairs(g, p) }); ok {
		return "", nil
	}
	stairs := b.stairsSeen(g)
	best := -1
	// (Of the tiles it can reach: counting every tile, those by the stairs
	// themselves were the nearest, and the bot explored toward the stairs
	// only when already a few steps from them.)
	b.routeAvoiding(g, func(p Point) bool {
		if frontier(g, p) {
			if d := chebyshev(p, stairs); best < 0 || d < best {
				best = d
			}
		}
		return false
	}, nil)
	if best < 0 {
		return "", nil
	}
	return b.approach(g, func(p Point) bool { return frontier(g, p) && chebyshev(p, stairs) <= best+stairsSlack })
}

// stairsSlack is how much farther from the stairs than the nearest a tile
// not seen towardStairs walks to may be.
const stairsSlack = 3
