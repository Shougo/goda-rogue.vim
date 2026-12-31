package rogue

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// BotStyle is how a bot plays.
type BotStyle int

const (
	// BotCareful explores, rests to heal, heals early and leaves a floor
	// when it is explored or the wind comes.
	BotCareful BotStyle = iota
	// BotReckless never rests, heals late and goes down as soon as it
	// finds the stairs.
	BotReckless
	// BotFarming is BotCareful, but puts the growth of its gear before
	// its clears, as people play (botfarm.go).
	BotFarming
)

// botStyles are the styles in the order the menu shows them.
var botStyles = []BotStyle{BotCareful, BotReckless, BotFarming}

// BotStyles are the styles by name.
var BotStyles = map[string]BotStyle{"careful": BotCareful, "reckless": BotReckless, "farming": BotFarming}

func (s BotStyle) String() string {
	for name, t := range BotStyles {
		if t == s {
			return name
		}
	}
	return fmt.Sprint(int(s))
}

// Bot plays a run by rules, through Do only, like a player: it knows what
// the player knows (the tiles seen, the monsters in sight, the items seen,
// the kinds identified), not the floor itself. It is meant to measure the
// balance of dungeons (cmd/analyze), not to play well.
type Bot struct {
	Style BotStyle
	// LookAhead turns the look-ahead on (lookahead.go; on by default
	// since 2026-12-07, Shougo; at every moment to be feared, not the
	// hopeless ones only, since 2026-12-22); rollout says it plays one:
	// it does not look ahead itself.
	LookAhead, rollout bool
	// ahead is what the look-ahead keeps between the turns.
	ahead aheadState
	// Replay, if set, gets the replay of the run PlayBot plays, as the
	// game writes one (Shougo 2026-12-10: the deaths of the careful bot
	// read as those of the learners are, cmd/runsummary).
	Replay *strings.Builder
	// Trace, if set, gets a line on each of its choices: the rule that
	// gave the action, and the answers to a danger it weighed (analyze
	// -trace).
	Trace func(string)
	// Skip, if set, is asked of each rule that answers (by its name,
	// botRules, and its action): true leaves the rule out of the
	// decision, its plan dropped (compare.go: the chores of the bot are
	// not what a player is compared with).
	Skip func(rule, action string) bool
	// GearAt, if set, is the upgrade the weapon and the shield worn get
	// at least on arriving on each floor (PlayBot): to measure the later
	// floors with the gear a player has there (analyze -gear). The bots
	// merge far less than a player: they do not learn what pots are by
	// trying them.
	GearAt func(depth int) int
	// Hands, if set, records the fights with a danger and what each item
	// would have left in them (bot_hands.go, analyze -hands).
	Hands bool
	hands []HandFight
	// DeckTrade, if set, trades cards for cards on the floor by the score
	// of the deck (leastCard: the fights in a row the hand answers), not by
	// their prices: a trial (Shougo 2026-12-07; it played no better, the
	// cave 80 → 78% and 79 → 77%, the deep cave 11 → 17% and 16 → 9% of
	// 100 runs), analyze -decktrade.
	DeckTrade bool
	// DeckUse, if set, answers a danger with what costs the score of the
	// deck least (deckLoss), not the cheapest by price: a trial (Shougo
	// 2026-12-07), analyze -deckuse.
	DeckUse bool
	// losses are what the items of the answers to the danger cost the
	// score of the deck (deckLosses), with DeckUse.
	losses map[lossKey]float64
	// tradeOn is the action after the last one of the rule 入れ替える (a
	// trade takes several: PlayBot counts the first).
	tradeOn int
	// bigHouseDid is what leaveBigHouse did last: "read" a scroll for the
	// whole room, a "detour" round the monsters asleep (PlayBot counts
	// them).
	bigHouseDid string
	// potProbed is the last pot tried (probePot), and traded the last trade
	// (trade): PlayBot notes them.
	potProbed *PotProbe
	traded    *Trade
	// readTripOn is the level the bot gave up walking to the stairs to
	// read a scroll on, or read there (identify).
	readTripOn *Level
	// Unknown, if set, plays with a bracelet of 未知力 worn from the first
	// floor, and does not identify (no scroll of identification, no item
	// tried to learn it): the way of fighting with what is not
	// identified, to measure against the bots that identify (analyze
	// -unknown; 物忘れの迷宮, Shougo 2026-12-02).
	Unknown bool
	// Wear, if set, is the kind (ID) of a bracelet the bot wears from the
	// first floor, known and not cursed, as if found and worn (analyze
	// -wear; Shougo 2026-12-13: what is each bracelet worth?). It comes
	// off and cracks as any other.
	Wear string
	// SynthKnown, if set, knows the pots of synthesis from the start (as
	// identified), and SealWorth adds so much to the worth of a weapon
	// or a shield (gearWorth) by seal it has, the ability born with too:
	// to measure how much of the bots' few seals is their merging
	// (analyze -synthknown, -sealworth; Shougo 2026-12-11).
	SynthKnown bool
	SealWorth  float64
	// ProbePots, set by NewBot, keeps the empty pots of a kind not known
	// to try them (probePot), and uses those tried as a player does
	// (botpots.go; Shougo 2026-12-11: rules nearer a human's; the bots did
	// not keep them from keptPot to then, analyze -probepots=false).
	ProbePots bool
	// SkipPots are the effects of the pots tried the bot does not use
	// (botpots.go), to measure each use (analyze -skippots).
	SkipPots []Effect
	// DropTried, if set, has no use for a pot known (not of synthesis,
	// incense nor healing), even holding something: what ProbePots costs
	// by the room of the pots tried and kept (analyze -droptried).
	DropTried bool
	// NoArrowFuel, if set, tries no pot with an arrow (probePot): what
	// ProbePots costs by the arrows (analyze -noarrowfuel).
	NoArrowFuel bool
	// The room of the inventory (Shougo 2026-12-13: each measured apart,
	// 400 runs): NoMaterials, set by NewBot, keeps no weapon nor shield as
	// a material to merge (keptMaterial) without a pot of synthesis
	// carried (H1; 1200 runs: far 50F 161 -> 196 cleared, cave 908 ->
	// 952, 2026-12-14);
	// StoreMore keeps in pots (store) also the materials and the cards
	// known that answer no fight by the rates of the deck (wards), never
	// those that do (H3); MoneyBack has the money a pot is tried with go
	// back to the purse (H4). Analyze -nomaterials, -storemore,
	// -moneyback.
	NoMaterials, StoreMore, MoneyBack bool
	// QuickDown, if above 0, sends the careful bot down from the floors
	// that deep, in percent of the course, once it sees the stairs: no
	// more exploring, the items it wants in reach still picked up, as the
	// player of issue #6 did from 23F of 30 (Shougo 2026-12-12). NewBot
	// sets quickDown (analyze -quickdown).
	QuickDown int
	// ReadAnywhere, if set, reads an unknown scroll anywhere with no enemy
	// in sight, not on the stairs only, as the player of issue #6 did
	// (analyze -readanywhere). Off: one read on 25F was 引き寄せ, and the
	// monsters of the floor, a house's with them, killed the bot (Shougo
	// 2026-12-16: try unknown scrolls, but not just anywhere); careful,
	// 400 runs: cave 324 -> 338, far 50F 117 -> 141 cleared. DrinkAt, if
	// above 0, drinks an unknown grass at that percent of HP or more, not
	// at full HP only, as that player did (Shougo 2026-12-12; NewBot sets
	// it, analyze -drinkat).
	ReadAnywhere bool
	// GoFor, set by NewBot, walks to the only enemy in sight it would
	// beat (goForFoe) rather than go on exploring (analyze -gofor).
	GoFor bool
	// TrapEscape, set by NewBot, has the answers of the traps of warp and
	// the pits found to a danger (trapAnswers; analyze -trapescape).
	TrapEscape bool
	// Lure, set by NewBot, lures an enemy onto a trap wearing a bracelet
	// of the trapper (lure; analyze -lure); lured are the enemies it waited for
	// there, and where they stood.
	Lure  bool
	lured map[*Monster]Point
	// led is how many steps it walked with each enemy behind it to
	// lead it onto a trap (leadOver), on the same floor.
	led map[*Monster]int
	// CheckBySleepers, set by NewBot, checks a tile next to an enemy
	// asleep for a trap before stepping on it (checkFirst; analyze
	// -checksleepers).
	CheckBySleepers bool
	// AvoidSleepers, set by NewBot, walks round the tiles next to an
	// enemy asleep, if there is a way not much longer (route; analyze
	// -avoidsleepers).
	AvoidSleepers bool
	// ShootSappers, set by NewBot, shoots an enemy that lowers the
	// strength or two levels (saps) whenever it can (wantsToShoot;
	// analyze -shootsappers).
	ShootSappers bool
	// bridged is how many times the bot waved a staff of 壁作り to bridge
	// on the floor bridgedOn (bridge).
	bridged   int
	bridgedOn *Level
	// FillSuckers, set by NewBot, fills a monster of synthesis that
	// sucks the gear in with arrows or junk before it comes (shoot;
	// analyze -fillsuckers).
	FillSuckers bool
	// ArrowHP is how the bot weighs its HP shooting (wantsToShoot;
	// analyze -arrowhp): 0 as before (an enemy is worth arrows by a fight
	// from full HP; any enemy with plentyArrows or more); 1 worth by the
	// HP it has; 2 worth by the HP it has, with many arrows too; 3 as 2,
	// and with many arrows a few shots (arrowTaste) at an enemy worth
	// them from full HP; 4 only an enemy that could kill it in one turn
	// next to it (lethalBlows), with any count; 5 as 4, and the few shots
	// of 3. The strategy video "20分で上級者になれる立ち回り
	// 解説" (しらたきch, Shiren 6): shoot one or two, then strike; with HP
	// low, shoot it dead (Shougo 2026-12-14). Careful, 400 runs (rl..rl4,
	// 026eb42): cave 319, far 50F 86 cleared; 4: 315, 78; 5: 317, 85
	// (noise: the bots never run out of arrows, so saving them gains
	// nothing yet; kept for the deep floors). 6: any awake enemy in line,
	// with any count, as Claude played gogo 10F (shooting at those coming,
	// a few arrows left; Shougo 2026-12-14): careful 400 runs (with the
	// HP left, 復活 and no heal at full HP): cave 327 -> 325, far 50F 123
	// -> 118, noise again. shots counts the shots at each enemy, on the
	// floor shotsOn.
	ArrowHP int
	shots   map[*Monster]int
	shotsOn *Level
	DrinkAt int
	// probed are the staffs it waved to learn them (probeStaff): once
	// each, as a staff waved may not tell what it is.
	probed map[*Item]bool
	// sanctuaryWaited is how long it has waited on a scroll of 聖域 with
	// no enemy next to it (holdSanctuary).
	sanctuaryWaited int
	// steps is how many things it did playing a player's run (the
	// plugin's drive).
	steps int
	rng   *rand.Rand
	// plan is what to answer to the prompts it opened: an item of the
	// inventory, then a command.
	plan []botStep
	// lastHP is the HP at its last choice (afflicted: hit unseen).
	lastHP int
	// rule is the name of the rule that gave the last action (botRules).
	rule string
	// leaving is the floor it turned to the stairs on, and until which
	// turn it keeps going to them (leave).
	leaving struct{ depth, until int }
	// allyWait counts the turns the bot waited on a floor at its way down
	// for an ally to come along (leave).
	allyWait struct{ depth, turns int }
	// fronted is the turn until which the bot lets an ally it put in
	// front fight (allyFront).
	fronted int
	// seenRooms are the sections whose room it has seen, worked out once
	// an action (promising).
	seenRooms [gridCols * gridRows]bool
	hasRooms  bool
	// trail are the last tiles it stood on, and shut the tiles it walked
	// back and forth between, with the turn until which it keeps off
	// them (pacing).
	trail []Point
	shut  map[Point]int
	// deciding says whether the bot is deciding on an action (Next): the
	// game does not change meanwhile, so the ways from the player
	// (searched) and the lines of the enemies (enemyLines) are worked out
	// once for all its rules: the first searches of searched, one for
	// each set of tiles avoided (ways); the rest is room to search in.
	deciding   bool
	searched   []*botWays
	searches   int
	enemyLines map[Point]bool
	hasLines   bool
	// stuck counts the actions without moving, to get out of a loop.
	last  Point
	stuck int
	// inTurn counts the actions in the turn turnOf of the floor turnOn
	// (sameTurn).
	inTurn int
	turnOf int
	turnOn *Level
	// risks remembers whether fights one on one are dangerous.
	risks map[riskKey]bool
	// feeding are the monsters of synthesis the bot feeds, and the base
	// of the merge it threw first (botsynth.go).
	feeding map[*Monster]*Item
	// fedBases are the bases fed on the floor, to put on again (wearFed).
	fedBases map[*Item]*Level
	// rustOff is the gear bareForRust took off, to put on again.
	rustOff []*Item
	// zone is keepersNear, worked out once an action (hasZone).
	zone    map[Point]bool
	hasZone bool
	// passBy is the floor where the bot found nothing to do but by a
	// shopkeeper, the player able to blow up: it walks by them there.
	passBy *Level
	// dig is the tile the bot walks to through the rock (throughWalls),
	// on the floor digOn.
	dig   Point
	digOn *Level
	// triedOn is the turn the bot put on each bracelet of a kind it did
	// not know, to learn it (tryOn).
	triedOn map[*Item]int
	// wallsOn is the floor where the bot put a bracelet of 壁抜け on to
	// get through the rock (throughWalls): it keeps it on there.
	wallsOn *Level
	// fledFrom is the tile the bot last fled from (危険に答える), and
	// pulledBack how many times in a row it was back there at its next
	// action; noFleeTill is till when it does not flee (fled).
	fledFrom   Point
	pulledBack int
	noFleeTill int
	// pulledBy says a puller was in sight when it stopped fleeing: with
	// none left (struck down), it flees again.
	pulledBy bool
	// noRest is till when the bot does not walk into a room to rest in
	// (rest: an enemy seen there), on the floor noRestOn.
	noRest   map[int]int
	noRestOn *Level
	// resting says that the careful bot rests to full HP: it began
	// (rest), and nothing stopped it.
	resting bool
	// thief is the floor where the bot waved the staff of 入れ替え at the
	// shopkeeper on the stairs: it goes down at once (stealDown).
	thief *Level
	// guarded counts the items guardGear and guardThief spent on each
	// monster.
	guarded map[*Monster]int
	// unworn is the weapon or shield the bot took off to put in a pot of
	// synthesis, as the base of a merge (botsynth.go).
	unworn *Item
	// offForPot is the weapon or shield the bot took off to put in a pot
	// of 強化 (botpots.go).
	offForPot *Item
	// putForUse are the items it put in such a pot, to have them back by
	// breaking it.
	putForUse map[*Item]bool
	// lastRisk is the chance of dying of the fight with the enemies
	// that can attack the player (attackers) at its last choice (0 with
	// none); fightRisk at the first choice of this fight (since the
	// player last had no enemy next to it).
	lastRisk, fightRisk float64
	// worst remembers worstTurn.
	worst map[worstKey]int
	// floorDangers remembers floorDanger.
	floorDangers map[floorDangerKey]float64
	// leasts remembers least while the bot decides on an action: the
	// rules of walking ask it of an item on every tile they look at.
	leasts map[*Item]*Item
	// kinds remembers kindsOf while the bot decides on an action, by the
	// kind of the item: its rules ask it of the items carried again and
	// again.
	kinds map[*ItemDef]kindCount
	// itemTiles says, by index, whether an item lies on a tile, while the
	// bot decides on an action (hasItemTiles): the rules of walking ask
	// wants of every tile they can reach, most with nothing on them.
	itemTiles    []bool
	hasItemTiles bool
	// leaked are the items the bot let fall, wearing a bracelet of drops
	// (垂れ流し), on the floor leakedOn; carried is what it carried, and
	// where it was, at its last decision (leaks).
	leaked    map[*Item]bool
	leakedOn  *Level
	carried   []*Item
	carriedAt Point
	// gaveUp are the items the bot gave up in a trade on the floor
	// gaveUpOn: it does not trade for them again (trade).
	gaveUp   map[*Item]bool
	gaveUpOn *Level
	// sold are what it sold on the floor soldOn (sellFor).
	sold   []*Item
	soldOn *Level
	// awaited is where each enemy the bot waited for was then (await),
	// on the floor awaitedOn.
	awaited   map[*Monster]Point
	awaitedOn *Level

	// depth is the floor the bot is on, arrived the turn it arrived;
	// floors and floorsTurns count the floors it left and the turns it
	// spent on them.
	depth, arrived, floors, floorsTurns int
	// answersIn are the answers carried on arriving on this floor;
	// consumed counts the grasses and scrolls used on it, spent the
	// answers used against a danger.
	answersIn, consumed, spent int
}

// botStep is an answer to a prompt: the item it (in the inventory), or
// the choice labeled label.
type botStep struct {
	item  *Item
	label string
}

// NewBot returns a bot of style, with its randomness from seed.
func NewBot(style BotStyle, seed uint64) *Bot {
	return &Bot{Style: style, LookAhead: true, rng: rand.New(rand.NewPCG(seed, 0x60da)), risks: map[riskKey]bool{}, worst: map[worstKey]int{},
		floorDangers: map[floorDangerKey]float64{}, leasts: map[*Item]*Item{},
		kinds: map[*ItemDef]kindCount{}, ProbePots: true, NoMaterials: true, SkipPots: defaultSkipPots, QuickDown: quickDown,
		DrinkAt: drinkAt, GoFor: true, TrapEscape: true, Lure: true, CheckBySleepers: true, AvoidSleepers: true, ShootSappers: true, FillSuckers: true}
}

// Next returns the next action of the bot in g, and its arguments.
func (b *Bot) Next(g *Game) (string, []string) {
	if !b.LookAhead || b.rollout || g.Prompt != nil || g.pcg == nil {
		return b.byRules(g)
	}
	return b.lookAhead(g)
}

// byRules is Next by the rules alone, without the look-ahead.
func (b *Bot) byRules(g *Game) (string, []string) {
	g.farming = b.Style == BotFarming
	if g.Prompt != nil {
		return b.answer(g)
	}
	b.begin()
	defer func() { b.deciding = false }()
	b.noteGrowth(g)
	b.leaks(g)
	if b.reckon(g) {
		// Going round in circles: a random step, onto a floor (not into
		// the rock, with a bracelet of 壁抜け known or not: the bots died
		// there so, 20 in 2400 runs, 2026-12-04).
		var ways []string
		for _, name := range clockwise {
			d := Directions[name]
			p := g.Player.Add(d)
			if g.Level.At(p).Walkable() && g.clearFrom(g.Player, d) && g.MonsterAt(p) == nil {
				ways = append(ways, name)
			}
		}
		if len(ways) > 0 {
			b.stuck, b.rule = 0, phrase("迷った")
			return "move", []string{ways[b.rng.IntN(len(ways))]}
		}
	}
	if g.Webbed > 0 {
		return b.webbed(g)
	}
	if b.sameTurn(g) > sameTurnMax {
		// Rules undoing each other in the turn (one turns to an enemy,
		// another back to another, a turn taking no turn): a bot did so
		// for ever, two enemies next to it (2026-12-06). It strikes where
		// it faces; at an ally or a shopkeeper, which it does not strike
		// (that takes no turn either), it waits.
		b.rule = phrase("同じ手番で迷った")
		if m := g.MonsterAt(g.Player.Add(Directions[g.Facing])); m != nil && !m.hostile() {
			return "wait", nil
		}
		return "attack", nil
	}
	if action, args := b.decide(g); action != "" {
		return action, args
	}
	if b.reopen(g) {
		// Nothing to do but through the tiles it keeps off (shut): on
		// through them rather than wait there.
		b.searches, b.hasLines = 0, false
		if action, args := b.decide(g); action != "" {
			return action, args
		}
	}
	if b.keepersNear(g) != nil && b.passBy != g.Level {
		// Nothing to do but by a shopkeeper: the way on is by it, and
		// the bot passes by (not staying: keepOff).
		b.passBy = g.Level
		b.searches, b.hasLines = 0, false
		if action, args := b.decide(g); action != "" {
			return action, args
		}
	}
	if action, args := b.throughWalls(g); action != "" {
		b.rule = phrase("壁を抜ける")
		return action, args
	}
	if action, args := b.warpOff(g); action != "" {
		b.rule = phrase("ワープの罠を踏む")
		return action, args
	}
	b.rule = phrase("することがない")
	return "wait", nil
}

// decide is the action of the first of the rules that has one ("" if
// none), and its arguments; b.rule its name.
func (b *Bot) decide(g *Game) (string, []string) {
	for _, r := range botRules {
		if b.challengeSkips(g, r.name) {
			continue
		}
		action, args := r.act(b, g)
		if action == "" || b.refused(g) {
			continue
		}
		if r.name == ruleDanger && action == "move" && g.Turn < b.noFleeTill {
			// Pulled back (fled): stay.
			continue
		}
		if b.Skip != nil && b.Skip(r.name, action) {
			b.plan = nil
			continue
		}
		b.rule = r.name
		if r.name == ruleDanger && action == "move" {
			b.shutBehind(g)
			b.fled(g)
		}
		return action, args
	}
	if b.seesStairs(g) && (g.Depth >= g.Dungeon.Floors || b.alliesAlong(g)) {
		if action, args := b.toStairs(g); action != "" {
			b.rule = phrase("階段へ向かう")
			return action, args
		}
	}
	if action, args := b.makeWay(g); action != "" {
		b.rule = phrase("店主に道を空ける")
		return action, args
	}
	if action, args := b.keepOff(g); action != "" {
		b.rule = phrase("店主から離れる")
		return action, args
	}
	return "", nil
}

// begin begins a decision: what the bot remembers while it decides
// (deciding) is forgotten.
func (b *Bot) begin() {
	b.plan = nil
	b.deciding, b.hasLines, b.hasRooms, b.hasZone = true, false, false, false
	b.searches = 0
	clear(b.leasts)
	clear(b.kinds)
	b.hasItemTiles = false
}

// sameTurnMax is how many actions the bots take in one turn of the game
// at most, all taking no turn, before they strike (Next).
const sameTurnMax = 30

// sameTurn counts the actions of the bot in this turn of the game.
func (b *Bot) sameTurn(g *Game) int {
	if g.Turn != b.turnOf || g.Level != b.turnOn {
		b.turnOf, b.turnOn, b.inTurn = g.Turn, g.Level, 0
	}
	b.inTurn++
	return b.inTurn
}

// reckon takes the state of g in before a decision: the monsters met,
// the pace, the chance of dying now and in the fight, and for how long
// the player has not moved. It says whether the bot is lost (going round
// in circles).
func (b *Bot) reckon(g *Game) bool {
	b.track(g)
	b.pacing(g)
	g.meet()
	if b.lastRisk = deathChance(g, b.attackers(g)); b.lastRisk == 0 {
		b.fightRisk = 0
	} else if b.fightRisk == 0 {
		b.fightRisk = b.lastRisk
	}
	if g.Player == b.last {
		b.stuck++
	} else {
		b.last, b.stuck = g.Player, 0
	}
	return b.stuck > 30
}

// refused says whether the plan of the bot cannot be carried out, and
// then drops it: it breaks the challenge (refused, it would try again and
// again), or it eats, drinks or reads with a sealed mouth (the bots tried
// again and again, and starved on the floor).
func (b *Bot) refused(g *Game) bool {
	if !b.breaksChallenge(g) && !(g.Sealed && b.needsMouth()) && !b.planSpoiled() && !b.planPointless(g) {
		return false
	}
	if it := b.plan[0].item; it != nil && (it.Def.Category == CategoryGrass || it.Def.Category == CategoryScroll) {
		b.consumed-- // (counted by use)
	}
	b.plan = nil
	return true
}

// planSpoiled says whether the plan of the bot uses an item the player
// knows to be cursed: the curse stops it (curseStops), a turn lost, and
// the bot would do it again, turn after turn (a pot of 山彦 cursed by a
// 呪い師: put in 20 times under the blows of two enemies, 203 HP to 0).
func (b *Bot) planSpoiled() bool {
	if len(b.plan) < 2 || b.plan[0].item == nil || !spoiled(b.plan[0].item) {
		return false
	}
	switch b.plan[1].label {
	case commandEat, commandDrink, commandRead, commandWave, commandPutIn:
		return true
	}
	return false
}

// planPointless says whether the plan of the bot reads a scroll known to
// do nothing now: it is not read, and no turn passes.
func (b *Bot) planPointless(g *Game) bool {
	return len(b.plan) >= 2 && b.plan[0].item != nil && b.plan[1].label == commandRead &&
		g.pointless(b.plan[0].item, b.plan[0].item.Def)
}

// shutBehind marks the tile the player steps away from a danger from: it
// does not walk back into it the next turn, as the rules below would, to
// what lies beyond (and then away again).
func (b *Bot) shutBehind(g *Game) {
	if b.shut == nil {
		b.shut = map[Point]int{}
	}
	b.shut[g.Player] = g.Turn + shutTurns
}

// reopen opens the tiles the bot keeps off (shutBehind, pacing) again,
// and says whether there were any still shut. A step away from a danger
// in the only way on left the bot nothing to do for shutTurns: it stood
// there, 50 turns at times, till the enemies came (100 runs of gogofar
// 20F: 633 turns, 568 HP lost).
func (b *Bot) reopen(g *Game) bool {
	shut := false
	for _, until := range b.shut {
		shut = shut || g.Turn < until
	}
	b.shut, b.trail = nil, nil
	return shut
}

// challengeSkips says whether the bot leaves the rule out, for the
// challenge of the run: 合成なし, the rules that synthesize.
func (b *Bot) challengeSkips(g *Game, rule string) bool {
	if _, ok := g.rule(ChallengeNoSynthesis); ok {
		switch rule {
		case "合成する", "合成の敵に投げる":
			return true
		}
	}
	return false
}

// breaksChallenge says whether the plan of the bot breaks the challenge
// of the run: a command 使用禁止 refuses, or (最大HP以下) a grass of max HP.
func (b *Bot) breaksChallenge(g *Game) bool {
	if g.Challenge == nil {
		return false
	}
	breaks := func(it *Item, c string) bool {
		_, atMost := g.rule(ChallengeMaxHPAtMost)
		// (A grass that may be one of max HP, as the player knows it.)
		return g.challengeForbids(it, c) || atMost && c == commandDrink &&
			slices.ContainsFunc(b.mayBe(g, it), func(def *ItemDef) bool { return def.Effect == EffectMaxHP })
	}
	// (A plan of the item at its feet: the command only.)
	if len(b.plan) > 0 && b.plan[0].item == nil && g.foot() != nil && breaks(g.foot(), b.plan[0].label) {
		return true
	}
	for i, s := range b.plan {
		if s.item != nil && i+1 < len(b.plan) && breaks(s.item, b.plan[i+1].label) {
			return true
		}
	}
	return false
}

// needsMouth says whether the plan of the bot eats, drinks or reads.
func (b *Bot) needsMouth() bool {
	for _, s := range b.plan {
		switch s.label {
		case commandEat, commandDrink, commandRead:
			return true
		}
	}
	return false
}

// ruleDanger is the name of the rule danger, which decide treats apart.
const ruleDanger = "危険に答える"

// botRule is a rule of the bot: its name, what the bot is doing, for a
// reader (compare.go), and the action it has now, "" for none.
type botRule struct {
	name string
	act  func(*Bot, *Game) (string, []string)
}

// botRules are the rules of the bot, in their order (decide).
var botRules []botRule

// (Set here, not with the variable: the rules look ahead by the rules.)
func init() {
	botRules = []botRule{
		{phrase("盗んで降りる"), (*Bot).stealDown},
		{phrase("壁から出る"), (*Bot).outOfRock},
		{phrase("聖域にとどまる"), (*Bot).holdSanctuary},
		{phrase("回復する"), (*Bot).heal},
		{phrase("状態異常の敵や状態に答える"), (*Bot).afflicted},
		{phrase("爆発から離れる"), (*Bot).fused},
		{phrase("仲間を前に出す"), (*Bot).allyFront},
		{phrase("敵を罠へ送る"), (*Bot).sendToTrap},
		{phrase(ruleDanger), (*Bot).danger},
		{phrase("盗賊に備える"), (*Bot).guardThief},
		{phrase("大部屋ハウスから降りる"), (*Bot).leaveBigHouse},
		{phrase("吸い込む敵に備える"), (*Bot).guardGear},
		{phrase("山彦を焚く"), (*Bot).burnEcho},
		{phrase("触ると害がある敵に備える"), (*Bot).guardTouch},
		{phrase("サビの敵に装備を外す"), (*Bot).bareForRust},
		{phrase("合成の敵に投げる"), (*Bot).feedSynth},
		{phrase("合成の敵に近づく"), (*Bot).seekSynth},
		{phrase("合成した武具を装備する"), (*Bot).wearFed},
		{phrase("仲間を作る"), (*Bot).recruit},
		{phrase("仲間を助ける"), (*Bot).support},
		{phrase("転ばせて落とさせる"), (*Bot).tripForDrop},
		{phrase("矢を撃つ"), (*Bot).shoot},
		{phrase("杖を試す"), (*Bot).probeStaff},
		{phrase("罠に誘う"), (*Bot).lure},
		{phrase("戦う"), (*Bot).fight},
		{phrase("盗まれた物を取り返す"), (*Bot).chaseThief},
		{phrase("仲間を守る"), (*Bot).guard},
		{phrase("離れて打つ敵を追う"), (*Bot).chase},
		{phrase("敵を待つ"), (*Bot).await},
		{phrase("敵に近づく"), (*Bot).goForFoe},
		{phrase("降りて待つ"), (*Bot).arrive},
		{phrase("食べる"), (*Bot).eat},
		{phrase("壺を割って食料を出す"), (*Bot).unstore},
		{phrase("強化する"), (*Bot).boost},
		{phrase("装備する"), (*Bot).equip},
		{phrase("装備外しの罠を踏む"), (*Bot).stripTrap},
		{phrase("合成する"), (*Bot).synthesize},
		{phrase("壺を使う"), (*Bot).usePot},
		{phrase("壺を試す"), (*Bot).probePot},
		{phrase("投げるお金を拾う"), (*Bot).pickPile},
		{phrase("お金を財布に入れる"), (*Bot).purseFoot},
		{phrase("識別する"), (*Bot).identify},
		{phrase("盗む"), (*Bot).steal},
		{phrase("品物を買う"), (*Bot).buy},
		{phrase("代金を払う"), (*Bot).pay},
		{phrase("品物を戻す"), (*Bot).returnGoods},
		{phrase("店で値段を見る"), (*Bot).toShop},
		{phrase("あかりを使う"), (*Bot).light},
		{phrase("壺にしまう"), (*Bot).store},
		{phrase("保存の壺に食料を入れる"), (*Bot).bank},
		{phrase("保存の壺から出す"), (*Bot).unkeep},
		{phrase("不要品を置く"), (*Bot).tidy},
		{phrase("入れ替える"), (*Bot).trade},
		{phrase("休む"), (*Bot).rest},
		{phrase("柱やキラキラ壁を壊す"), (*Bot).breakHidden},
		{phrase("落とし穴から降りる"), (*Bot).fallDown},
		{phrase("橋を架ける"), (*Bot).bridge},
		{phrase("合成の敵を待つ"), (*Bot).awaitSynth},
		{phrase("階段へ向かう"), (*Bot).leave},
		{phrase("拾いに行く"), (*Bot).pick},
		{phrase("探索する"), (*Bot).explore},
	}
}

// answer answers the prompt of g by the plan, or cancels it: but the one
// of a scroll read, which would be read again and again, no turn passing.
// There it chooses an item the scroll does nothing to, or else the last.
func (b *Bot) answer(g *Game) (string, []string) {
	action, args := b.answerPrompt(g)
	p := g.Prompt
	if action != "cancel" || p.scroll == nil {
		return action, args
	}
	i := len(p.targets) - 1
	if c, ok := choosers[p.kind]; ok {
		if j := slices.IndexFunc(p.targets, func(it *Item) bool { return it.ForSale || !c.valid(g, it) }); j >= 0 {
			i = j
		}
	}
	return "choose", []string{fmt.Sprint(i)}
}

// answerPrompt is answer, that may cancel any prompt.
func (b *Bot) answerPrompt(g *Game) (string, []string) {
	p := g.Prompt
	// (A scroll that chooses lists every item: it picks one the scroll
	// works on.)
	pick := func(oks ...func(*Item) bool) (string, []string) {
		for _, ok := range oks {
			if i := slices.IndexFunc(p.targets, ok); i >= 0 {
				return "choose", []string{fmt.Sprint(i)}
			}
		}
		return "cancel", nil
	}
	if action, args := b.answerKnown(g, p); action != "" {
		return action, args
	}
	switch p.kind {
	case promptBlank:
		// What helps most of what it knows; else the first.
		for _, want := range []string{"救いの巻物", "全滅の巻物", "武器強化の巻物", "識別の巻物"} {
			if slices.Contains(p.Complete, want) && !g.pointlessName(want) {
				return "name", []string{want}
			}
		}
		for _, name := range p.Complete {
			if !g.pointlessName(name) {
				return "name", []string{name}
			}
		}
		return "cancel", nil
	case promptIdentify:
		// A kind it does not know first; else whether one is cursed.
		// (A bracelet first: many never tell themselves worn; the
		// inventory sorted lists them before the other kinds already.)
		return pick(func(it *Item) bool { return it.Def.Category == CategoryBracelet && !g.identified[it.Def.ID] },
			func(it *Item) bool { return !g.identified[it.Def.ID] }, g.unknown)
	case promptUncurse:
		// What it knows to be cursed.
		return pick((*Item).curseKnown, (*Item).cursable)
	case promptSlot:
		// The weapon or the shield equipped first.
		ok := choosers[promptSlot].valid
		return pick(func(it *Item) bool { return it.Equipped && ok(g, it) }, func(it *Item) bool { return ok(g, it) })
	case promptBless:
		// What it knows to be cursed, else the weapon equipped.
		return pick((*Item).curseKnown, func(it *Item) bool { return it.Equipped && it.Def.Category == CategoryWeapon && !it.Blessed })
	case promptUpWeapon, promptUpShield:
		// The weapon or the shield equipped, else one of its kind.
		ok := choosers[p.kind].valid
		return pick(func(it *Item) bool { return it.Equipped && ok(g, it) }, func(it *Item) bool { return ok(g, it) })
	case promptPotUp:
		return pick(func(it *Item) bool { return it.Def.Category == CategoryPot })
	case promptPlate:
		// A bracelet worn about to break, else the shield equipped, else
		// the weapon, else a bracelet cracked.
		ok := choosers[promptPlate].valid
		bracelet := func(it *Item) bool { return it.Def.Category == CategoryBracelet && ok(g, it) }
		return pick(func(it *Item) bool { return it.Equipped && bracelet(it) && it.Cracks >= g.Dungeon.Rules.CrackStages },
			func(it *Item) bool { return it.Equipped && it.Def.Category == CategoryShield && ok(g, it) },
			func(it *Item) bool { return it.Equipped && it.Def.Category != CategoryBracelet && ok(g, it) },
			bracelet)
	}
	// (The prompt of おにぎり, and of 吸い出し read by no plan: it keeps
	// what it has.)
	if len(b.plan) == 0 {
		return "cancel", nil
	}
	step := b.plan[0]
	b.plan = b.plan[1:]
	i := -1
	switch {
	case step.item != nil && (p.kind == promptInventory || p.kind == promptPutIn):
		// (Not the item under the player, footIndex, for one not
		// carried.)
		if j := slices.Index(g.Inventory, step.item); j >= 0 {
			i = slices.Index(p.items, j)
		} else if step.item == g.foot() {
			// (The item under the player: to put in a pot, probePot,
			// or money to put in the purse, purseFoot.)
			i = slices.Index(p.items, footIndex)
		} else if pot := potOf(g, step.item); pot != nil && p.kind == promptInventory {
			// In a pot of keeping: used there (as takeOutOf).
			i = slices.Index(p.items, slices.Index(g.Inventory, pot))
			b.plan = append([]botStep{{label: commandLook}, step}, b.plan...)
		}
	case step.item != nil && p.kind == promptSuck:
		// The pot to empty (emptyPot).
		i = slices.Index(p.targets, step.item)
	case step.item != nil && p.kind == promptPot:
		// What is in the pot looked in (takeOutOf).
		i = slices.Index(g.potAt(p.item).Contents, step.item)
	case step.item == nil:
		i = slices.Index(p.Choices, step.label)
	}
	if i < 0 {
		b.plan = nil
		return "cancel", nil
	}
	return "choose", []string{fmt.Sprint(i)}
}

// use plans to do command with it (carried): the inventory, it, command.
func (b *Bot) use(it *Item, command string) (string, []string) {
	b.plan = []botStep{{item: it}, {label: command}}
	if c := it.Def.Category; c == CategoryGrass || c == CategoryScroll {
		b.consumed++
	}
	return "inventory", nil
}

// carried returns the first item carried that f accepts, or nil.
func carried(g *Game, f func(*Item) bool) *Item {
	for _, it := range g.Inventory {
		if !it.ForSale && f(it) {
			return it
		}
	}
	return nil
}

// known says whether the bot knows the kind of it, with the effect e:
// identified, or the only kind it may be (mayBe).
func (b *Bot) known(g *Game, it *Item, e Effect) bool {
	if spoiled(it) {
		return false
	}
	def, n := b.kindsOf(g, it)
	return n == 1 && def.Effect == e
}

// unsure says whether the bot does not know the kind of it: it may be
// several.
func (b *Bot) unsure(g *Game, it *Item) bool {
	_, n := b.kindsOf(g, it)
	return n > 1
}

// spoiled says whether it is an item the player knows it cannot use: a
// curse is on it.
func spoiled(it *Item) bool {
	return it.curseKnown() && !it.worn()
}
