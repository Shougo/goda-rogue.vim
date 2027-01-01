package rogue

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// Game is one run.
type Game struct {
	// Dungeon is what the run is in.
	Dungeon *Dungeon
	// starting says that the first floor of the run is not made yet
	// (bringAllies).
	starting bool
	// Seed is the text the run was started from: the same seed makes the
	// same floors.
	Seed string
	// sharedSeed is SharedSeed, once asked for.
	sharedSeed string
	Depth      int
	Turn       int
	Level      *Level
	Player     Point
	Facing     string
	Stairs     Point
	Monsters   []*Monster
	// Items are the items on the floor, Inventory those the player
	// carries (sorted), and Gold its money.
	Items     []*Item
	Inventory []*Item
	Gold      int
	// Prompt is the choice the game waits for, if any.
	Prompt *Prompt
	// Seen are the tiles the player has seen, Safe those known to have
	// no trap: walked on (a trap there would have gone off and shown).
	Seen []bool
	Safe []bool
	// Message is the messages of the last action, Log all of them (the
	// last maxLog); the last action's begin at actionStart.
	Message     string
	Log         []string
	actionStart int
	// logged counts all the messages of the run (Log keeps the last).
	logged int
	// ShowMap says whether the mini-map is shown; ShowItems the list of
	// the items carried; ShowMessages the last messages (Shougo
	// 2026-12-06: the three under the map told too little).
	ShowMap, ShowItems, ShowMessages bool
	// MapStyle is the style of the mini-map (braille.go; "" as mapSmall).
	MapStyle string
	// stage takes the traces of an action for the player's eyes (nil: none
	// made), and overlay is that being drawn (effects.go).
	stage   *stage
	overlay map[Point]fxTile
	// ShowSights shows the window of what the player sees (sights.go).
	ShowSights bool

	// The player.
	HP, MaxHP   int
	PlayerLevel int
	// Strength is the strength of the player now, MaxStrength what it
	// comes back to (poison lowers the first).
	Strength, MaxStrength int
	// regen counts toward the next HP restored, in thousandths of one
	// (regenerate).
	regen int
	// Fullness is how full the player is, up to the rule; hunger counts
	// the turns toward the next point of it lost.
	Fullness int
	// MaxFullness is how full the player can be: the rule (rules.txt
	// 満腹度) at the start, less after a hungry ghost (ghost.go).
	MaxFullness int
	hunger      int
	// Lit says whether the floor is lit (a scroll): the player sees it
	// all.
	Lit bool
	// Seer says whether the player senses the monsters of the floor (the
	// scroll of 千里眼).
	Seer bool
	// sights are what the prompt of look lists.
	sights []sight
	// kinds are the kinds of the bestiary prompt (showBestiary).
	kinds []*MonsterDef
	// slayer is the kind of the monster that ended the run (slain), nil
	// for none.
	slayer *MonsterDef
	// ordered is the ally the prompt of orders is about.
	ordered *Monster
	// Dark says whether the floor is dark: the player sees only around.
	Dark bool
	// Clear says whether eye drops cleared the player's eyes on the
	// floor: it sees invisible monsters (shade.go).
	Clear bool
	// Traps are the traps of the floor.
	Traps []*Trap
	// Decoys are the mimics that look like the stairs.
	Decoys []Decoy
	// House is the room of the monster house of the floor (-1 for none);
	// houseFound says whether the player has entered it.
	House      int
	houseFound bool
	// houseKind is the kind of the special monster house, nil for a
	// plain one (specialhouse.go).
	houseKind *HouseDef
	// glinted are the rooms of the floor glintDepth where a relic was
	// told of (relic.go).
	glinted    map[int]bool
	glintDepth int
	// noEXPDepth is the floor where the player was told that an enemy
	// that came later gives no EXP (kill).
	noEXPDepth int
	// States are the states of the player that pass with time
	// (state.go). hasteSkip says whether the monsters skip the next
	// action of a fast player.
	States
	hasteSkip bool
	// slept says that the player has just slept (or sleeps in a trap) and
	// has not acted since: nothing puts it to sleep again (afflictAs)
	// until its next action (Do; Shougo 2026-12-24: put to sleep as it
	// woke, it died without a turn of its own).
	slept bool
	// waking says that the last turn of its sleep passes, and that it wakes
	// up is not told yet (wakeUp); trapSleep that it sleeps in a trap, for
	// more turns than this one. (Within an action only.)
	waking, trapSleep bool
	// distCache keeps the distances worked out (distances).
	distCache distCache
	// deaths keeps the chances of dying worked out on this turn (deathDP).
	deaths deathCache
	// tables keeps what the tables of the floor say (floorTables).
	tables *floorTables
	// asIfAttack and asIfDefense are added to the attack and the defense
	// of the player, reckoning what more would do (bot_hands.go): 0 in
	// play.
	asIfAttack, asIfDefense int
	// sealWorth is Bot.SealWorth, for gearWorth: 0 in play.
	sealWorth float64
	// probePots is Bot.ProbePots, for useless: false in play.
	probePots, dropTried bool
	// noMaterials and moneyBack are Bot.NoMaterials and Bot.MoneyBack:
	// false in play.
	noMaterials, moneyBack bool
	// farming says that a bot of the style BotFarming decides (byRules).
	farming bool
	// synthSeen is the floor a bot last saw a monster of synthesis on
	// (growing).
	synthSeen *Level
	// skipPots is Bot.SkipPots, for changingPot and cloudPot.
	skipPots []Effect
	// distQueue is the queue of workOutDistances, kept for the next one.
	distQueue []int
	// footprints are the tiles the player last stepped on, on this floor,
	// the oldest first (footprints.go).
	footprints []Point
	// Stuck is how many more turns the player is caught in a snare;
	// sprung says whether a trap went off on the last step.
	Stuck int
	// AttackDown and DefenseDown are the turns left weakened (仙,
	// afflict.go): the player deals 30% less damage, takes 30% more.
	AttackDown, DefenseDown int
	// PowerUp is the turns left powered up (the scroll of パワーアップ):
	// the blows of the player deal 1.5 times the damage.
	PowerUp int
	// Prevent says whether the player is warded against bad states for
	// the floor (the scroll of 予防).
	Prevent bool
	// NoPickup says that the player picks nothing up for the floor (the
	// scroll of 手ぶら).
	NoPickup bool
	// Incense is the incense that fills the floor (incense.go), for
	// IncenseTurns turns more.
	Incense      Effect
	IncenseTurns int
	sprung       bool
	// heldBy is the monster that holds the player (AbilityHold), while
	// Stuck; nil for a snare.
	heldBy *Monster
	// identified are the item kinds (IDs) the player knows; fakeNames the
	// names of the others, for this run.
	identified map[string]bool
	fakeNames  map[string]string
	// forgotten are the kinds identified once and forgotten since: the
	// message told their fake names, so a player who reads it, and the
	// bots, still know them, while they count as not identified
	// (unknownPower).
	forgotten map[string]bool
	// fired counts, by kind, the times a bracelet worn had its effect
	// (wore), when not nil: for the runs of the bots (PlayBot; Shougo
	// 2026-12-13, the audit of the bracelets).
	fired map[string]int
	// met are the kinds whose fake names the player carried; priced
	// those whose prices it saw in a shop (catalog.go).
	met, priced map[string]bool
	// names are what the player named the kinds not identified, and
	// naming the kind it is naming now (naming.go).
	names  map[string]string
	naming string
	// blanking is the scroll of 白紙 the player is writing (blank.go).
	blanking *Item
	// blown says that the wind of the floor blew the player away: 復活の
	// 草 does not help then.
	blown bool
	// Over is why the run is over ("" while it goes on), and Cleared
	// whether the player went down the last stairs.
	Over string
	// overFormat and overArgs make Over, to show it in the language of
	// the messages (OverText).
	overFormat string
	overArgs   []any
	Cleared    bool
	EXP        int
	// Kills are the enemies the player and its allies defeated.
	Kills int
	// Started and Ended are when the run began (or was resumed) and
	// ended; Played is the play time before Started (a resumed run).
	Started, Ended time.Time
	Played         time.Duration
	// events are what happened in the run, for its replay file (see
	// event).
	events []string
	// blows and blowHP are how many blows of monsters (their attack on
	// the player's defense: damage) hit the player in the run, and the
	// HP they took: for the score of a deck (HandFight.Hits).
	blows, blowHP int
	// guaranteed are the guaranteed items of each floor
	// (planGuaranteed).
	guaranteed map[int][]string
	// Axis says whether the line the player faces shows (after turning:
	// the axis of a throw, an arrow or a bolt).
	Axis bool
	// DebugMode says whether the run may use the debug mode (debug.go),
	// Debugged whether it did, and Invincible whether the player cannot
	// fall (a debug command).
	DebugMode bool
	Debugged  bool
	// Continued says that the run goes on from the replay of another run
	// (Continue); Botted that a bot played some of it (the actions
	// actionBot and actionHuman mark where). The records tell them.
	Continued, Botted bool
	// Retry is the floor the run plays again from its arrival there, the
	// other playing it, a bot or the player (retry.go): through it (its
	// stairs, a pit), the run is over.
	Retry int
	// Challenge is the challenge of the run (縛り), if any (challenge.go).
	Challenge *Challenge
	// Problem is the problem the run is, if any (problem.go).
	Problem *Problem
	// Frozen says that the monsters do nothing, and none comes (the debug
	// command freeze, as the dojo of Shiren 6).
	Frozen bool
	// debugInput is the prompt of the debug mode waiting for a text: the
	// item or the monster to put (with completion).
	debugInput string
	Invincible bool
	// Steps are the steps the player has taken.
	Steps int
	// Shop is the shop of the floor (nil for none); selling the item the
	// shopkeeper offers to buy.
	Shop    *Shop
	selling *Item
	// FloorTurns are the turns on this floor, and Wind how many times
	// Kron's wind has blown on it.
	FloorTurns int
	Wind       int

	// rng is the random source of everything but the layout of the
	// floors (combat, for now), so that what the player does never
	// changes the floors of a seed.
	rng *rand.Rand
	// pcg is the source of rng, to copy its state (Clone).
	pcg *rand.PCG
}

// Directions are the names of the eight directions.
var Directions = map[string]Point{
	"left": {-1, 0}, "right": {1, 0}, "up": {0, -1}, "down": {0, 1},
	"upleft": {-1, -1}, "upright": {1, -1}, "downleft": {-1, 1}, "downright": {1, 1},
}

// directionArrows are the directions as the status line shows them. The
// arrows are of ambiguous width, which is fine there: the status line is
// not a part of the map.
var directionArrows = map[string]string{
	"left": "←", "right": "→", "up": "↑", "down": "↓",
	"upleft": "↖", "upright": "↗", "downleft": "↙", "downright": "↘",
}

// NewGame starts a run in the dungeon d on its first floor (of its
// course, if it plays one: WithCourse).
func NewGame(d *Dungeon, seed string) *Game {
	g := newGame(d, seed)
	if c := d.course; c != nil {
		// (Its lines checked as it was read: ParseCourse.)
		if err := g.startCourse(c); err != nil {
			panic(err)
		}
	}
	g.descend()
	return g
}

// newGame is a run of d with the seed before its first floor.
func newGame(d *Dungeon, seed string) *Game {
	r := d.Rules
	g := &Game{
		Dungeon: d, Seed: seed, Facing: "down", starting: true,
		HP: r.PlayerHP, MaxHP: r.PlayerHP, PlayerLevel: 1, Strength: r.Strength, MaxStrength: r.Strength,
		Fullness: r.Fullness, MaxFullness: r.Fullness,
		Started:    time.Now(),
		identified: map[string]bool{}, forgotten: map[string]bool{}, met: map[string]bool{}, priced: map[string]bool{}, names: map[string]string{},
	}
	g.pcg = rand.NewPCG(seedHash(d, seed), math.MaxUint64)
	g.rng = rand.New(g.pcg)
	g.nameItems()
	g.planGuaranteed()
	g.firstGear()
	return g
}

// firstGear gives the player the gear of the rule 最初の装備, worn, known
// and not cursed.
func (g *Game) firstGear() {
	for _, id := range g.Dungeon.Rules.FirstGear {
		def := g.Dungeon.Item(id)
		g.identified[id] = true
		g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Known: true, CurseTold: true, Equipped: true})
	}
	g.sortInventory()
}

// planGuaranteed decides on which floor each guaranteed item appears
// (guaranteed_items.txt), by a random source of its own: the other floors
// stay as they are without them.
func (g *Game) planGuaranteed() {
	rng := rand.New(rand.NewPCG(seedHash(g.Dungeon, g.Seed), math.MaxUint64-2))
	g.guaranteed = map[int][]string{}
	for _, r := range g.Dungeon.Guaranteed {
		f := between(rng, r.First, min(r.Last, g.Dungeon.Floors))
		g.guaranteed[f] = append(g.guaranteed[f], r.ID)
	}
}

// floorRNG is the random source of the layout of the floor depth: the
// same for the same seed whatever the player did before.
func (g *Game) floorRNG(depth int) *rand.Rand {
	return rand.New(rand.NewPCG(seedHash(g.Dungeon, g.Seed), uint64(depth)))
}

// seedHash is the seed of the random sources: the seed, in the dungeon as
// it is defined (the same seed with another definition makes other
// floors). A hash that mixes well: with FNV, seeds alike ("1", "2", "3")
// made runs alike (the share of clears of 300 runs of a bot went from 44%
// to 57% from a set of such seeds to another, twice what chance gives).
func seedHash(d *Dungeon, seed string) uint64 {
	sum := sha256.Sum256([]byte(d.ID + "\x00" + d.Hash + "\x00" + seed))
	return binary.LittleEndian.Uint64(sum[:8])
}

// descend makes the next floor. The allies in the player's room or a few
// steps off come along (comesAlong).
func (g *Game) descend() {
	if g.Retry > 0 && g.Depth >= g.Retry {
		g.end(true, "%dF をやりなおして突破した", g.Depth)
		return
	}
	if g.Problem != nil {
		// (A pit: out of the problem.)
		g.problemDescends(false)
		return
	}
	if g.Shop != nil && g.debt() > 0 {
		// Leaving the floor with what it owes (a pit).
		g.steal()
	}
	var along []*Monster
	var left []string
	for _, m := range g.allies() {
		if g.comesAlong(m) {
			along = append(along, m)
		} else {
			if !m.splitOff {
				left = append(left, m.Name)
			}
			g.lostAlly(m, "縛りを破った（%sを置いていった）")
		}
	}
	if g.Over != "" {
		return
	}

	g.grow()
	g.Depth++
	g.event("floor %d", g.Depth)
	g.gearEvent()
	// (One generator for the floor: the steps below draw from it in this
	// order, which the seed of a run depends on.)
	rng := g.floorRNG(g.Depth)
	g.newLevel(rng)
	rooms, start := g.placeStairs(rng)
	g.populate(rng, rooms, start)
	new := g.bringAllies(along)
	gold := g.resupply()
	g.look()
	g.markSafe(g.Player)
	g.footprints = append(g.footprints[:0], g.Player)
	g.sayf("%dF に着いた。", g.Depth)
	g.tellBare()
	g.tellSupply(gold)
	if len(new) > 0 {
		var names []string
		for _, m := range new {
			names = append(names, trf("%s Lv%d", m.Name, m.Level))
		}
		g.sayf("一緒に来た仲間：%s。", strings.Join(names, tr("、")))
	}
	if len(left) > 0 {
		// (By a pit too: the ally was gone without a word.)
		g.sayf("仲間の%sとはぐれた。", strings.Join(left, tr("、")))
	}
	g.forgetOnFloor()
	g.tellDeep()
	g.enterHouse()
	g.relicGlint()
	g.arriveWithMimics()
}

// newLevel makes the map of a new floor (big room, maze or rooms, as
// floors.txt says), and leaves the state of the last floor behind.
func (g *Game) newLevel(rng *rand.Rand) {
	g.FloorTurns, g.Wind, g.Lit, g.Dark, g.Seer = 0, 0, false, false, false
	// Weakness (仙) passes with the floor, and the ward of 予防.
	g.AttackDown, g.DefenseDown, g.Prevent, g.NoPickup = 0, 0, false, false
	// (And the incense.)
	g.Incense, g.IncenseTurns = "", 0
	// (The seal of the mouth is for the floor.)
	g.Sealed, g.Revival = false, false
	// The bad states pass with the floor too (Shougo 2026-12-01, as マカ:
	// a state may be heavy, but for the floor only); the good ones
	// (倍速, 無敵, 怒り, パワーアップ) last.
	g.Confused, g.Slowed, g.Asleep, g.Blind, g.Bound, g.Zowa, g.Whiff, g.Webbed = 0, 0, 0, 0, 0, 0, 0, 0
	c := g.Dungeon.counts(g.Depth)
	switch n := c.BigRoom + c.Maze; {
	case n == 0:
		// No roll: the floors stay as they were without these.
		g.Level = generateGrid(rng, g.Dungeon.layout(rng, g.Depth))
	default:
		switch roll := rng.IntN(100); {
		case roll < c.BigRoom:
			g.Level = GenerateBigRoom()
		case roll < n:
			g.Level = GenerateMaze(rng)
		default:
			g.Level = generateGrid(rng, g.Dungeon.layout(rng, g.Depth))
		}
	}
	if c.Water > 0 && !g.Level.Maze && len(g.Level.Rooms) > 1 && rng.IntN(100) < c.Water {
		// (No roll without 水路全体: the floors stay as they were.)
		if c.WholeWater > 0 && rng.IntN(100) < c.WholeWater {
			g.Level.floodAll()
		} else {
			g.Level.flood(rng)
		}
	}
	// (No roll without them: the floors stay as they were.)
	if c.Pillars > 0 && !g.Level.Maze {
		g.Level.raisePillars(rng, c.Pillars)
	}
	if c.MaxSparkles > 0 && !g.Level.Maze {
		g.Level.sparkle(rng, between(rng, c.MinSparkles, c.MaxSparkles))
	}
	g.House, g.houseFound, g.houseKind = -1, false, nil
	g.Shop, g.selling = nil, nil
	g.Seen = make([]bool, len(g.Level.Tiles))
	g.Safe = make([]bool, len(g.Level.Tiles))
	g.Clear = false
	switch d := c.Brightness; {
	case g.Dungeon.Rules.Fog:
		// (視界 隣: every floor dark, even one of 明るい.)
		g.Dark = true
	case d == BrightnessBright:
		g.light()
	default:
		g.Dark = d == BrightnessDark
	}
	g.Monsters = nil
	g.Items = nil
	g.Traps = nil
	g.Decoys = nil
	g.Stuck, g.heldBy = 0, nil
}

// placeStairs puts the player in a room of the new floor and the stairs
// in another (if there is another), and returns the rooms (not dummies)
// and the player's.
func (g *Game) placeStairs(rng *rand.Rand) (rooms []int, start int) {
	// (Where the player and the stairs were on the last floor must not
	// count: the floor would depend on them, not on the seed alone.)
	g.Player, g.Stairs = Point{-1, -1}, Point{-1, -1}
	for i, r := range g.Level.Rooms {
		if !r.Dummy {
			rooms = append(rooms, i)
		}
	}
	start = rooms[rng.IntN(len(rooms))]
	g.Player = g.randomTile(rng, start)
	stairsRoom := start
	if len(rooms) > 1 {
		for stairsRoom == start {
			stairsRoom = rooms[rng.IntN(len(rooms))]
		}
	}
	g.Stairs = g.randomTile(rng, stairsRoom)
	return rooms, start
}

// populate puts the monsters, items, monster house, shop, guaranteed
// items, traps and mimics of the new floor; none dozes in start, the
// player's room.
func (g *Game) populate(rng *rand.Rand, rooms []int, start int) {
	d := g.Dungeon
	c := d.counts(g.Depth)
	n := between(rng, c.MinMonster, c.MaxMonster)
	for range max(n-g.placeSets(rng, rooms, start), 0) {
		pos := g.spot(rng, rooms)
		m := g.deepen(newMonster(d.Monster(pick(rng, d.MonsterRows, g.monsterFloor()))))
		m.Pos = pos
		// Some of them doze (a third, or as monsters.txt 眠り says),
		// but never in the player's room.
		m.Dozing = m.dozes(rng) && g.Level.RoomAt(pos) != start
		g.Monsters = append(g.Monsters, m)
		g.pack(m)
	}
	items, island := g.floorItems(rng, c)
	for range items {
		pos := g.spot(rng, rooms)
		g.Items = append(g.Items, g.newItem(rng, pos))
	}
	// The items of an island: as those of the floor, rare ones more
	// often (newTreasure); a tile left for the trap of warp.
	isles := slices.Clone(g.Level.Isles)
	rng.Shuffle(len(isles), func(i, j int) { isles[i], isles[j] = isles[j], isles[i] })
	island = max(0, min(len(isles)-1, island))
	for _, p := range isles[:island] {
		g.Items = append(g.Items, g.newTreasure(rng, p))
	}
	g.islandWarp(isles[island:])
	house := c.House
	if g.Level.big() {
		// (Shougo 2026-12-07: a big room was thought a monster house
		// always; as Shiren's, it is one more often.)
		house = c.BigHouse
	}
	if house > 0 && rng.IntN(100) < house {
		g.fillHouse(rng, rooms, start)
	}
	// (None in a maze, Shougo 2026-12-24: its rooms are open all around, so
	// the shopkeepers can neither hold a thief back nor be paid from inside.)
	if c.Shop > 0 && !g.Level.Maze && rng.IntN(100) < c.Shop {
		g.openShop(rng, rooms, start)
	}
	// The guaranteed items: free, so not in the shop. None where a
	// course leaves no items on the floors (床の道具 0, Shougo
	// 2026-12-06: as its description says).
	guaranteed := g.guaranteed[g.Depth]
	if co := d.course; co != nil && co.FloorItems && co.MaxFloorItem == 0 {
		guaranteed = nil
	}
	for _, id := range guaranteed {
		if pos, ok := g.find(func() Point { return g.spot(rng, rooms) }, needFree|needNoShop); ok {
			g.Items = append(g.Items, g.newItemOf(rng, d.Item(id), pos))
		}
	}
	g.placeTraps(rng, rooms)
	g.hideMimics(rng, rooms)
	if len(g.Level.Hidden) > 0 {
		g.fillHidden(rng)
	}
}

// bringAllies puts the allies that came along (and the first one, on
// the first floor, or those of the course, as the run starts) next to the
// player, or near it where the tiles next to it are taken. It returns the
// new ones, of the start.
func (g *Game) bringAllies(along []*Monster) []*Monster {
	d := g.Dungeon
	old := len(along)
	switch c := d.course; {
	case g.starting && c != nil && len(c.Allies) > 0:
		for _, a := range c.Allies {
			along = append(along, g.courseAlly(a))
		}
	case g.Depth == 1 && d.Rules.FirstAlly != "":
		ally := newMonster(d.Monster(d.Rules.FirstAlly))
		ally.Ally = true
		along = append(along, ally)
	}
	g.starting = false
	for _, ally := range along {
		if p, ok := g.freeNear(); ok {
			ally.Pos = p
			// One that waited came along: it follows again.
			if ally.Order == OrderWait {
				ally.Order = OrderFollow
			}
			ally.hasTarget, ally.Revival = false, false
			ally.poses()
			g.Monsters = append(g.Monsters, ally)
		}
	}
	return along[old:]
}

// randomTile returns a free tile of the room i.
func (g *Game) randomTile(rng *rand.Rand, i int) Point {
	r := g.Level.Rooms[i]
	if p, ok := g.find(func() Point { return Point{r.X + rng.IntN(r.W), r.Y + rng.IntN(r.H)} }, needFree); ok {
		return p
	}
	return Point{r.X, r.Y}
}

// freeNear returns a free walkable tile next to the player, or where all
// are taken (by a wall, in a maze, among monsters and items), the nearest
// by the way there: an ally never vanishes for want of one.
func (g *Game) freeNear() (Point, bool) {
	if p, ok := g.freeNeighbor(g.Player); ok {
		return p, true
	}
	var at Point
	best := -1
	for i, steps := range g.distances(g.Player, false) {
		if steps < 0 || best >= 0 && steps >= best {
			continue
		}
		if p := (Point{i % g.Level.W, i / g.Level.W}); g.Level.At(p).Walkable() && g.free(p) {
			at, best = p, steps
		}
	}
	return at, best >= 0
}

// freeNeighbor returns a free walkable tile next to p.
func (g *Game) freeNeighbor(p Point) (Point, bool) {
	for _, d := range []Point{{0, 1}, {1, 0}, {0, -1}, {-1, 0}, {1, 1}, {-1, 1}, {1, -1}, {-1, -1}} {
		q := p.Add(d)
		if g.Level.At(q).Walkable() && g.free(q) {
			return q, true
		}
	}
	return Point{}, false
}

// MonsterAt returns the monster on p, or nil.
func (g *Game) MonsterAt(p Point) *Monster {
	for _, m := range g.Monsters {
		if m.Pos == p {
			return m
		}
	}
	return nil
}

// ItemAt returns the item on p.
func (g *Game) ItemAt(p Point) (*Item, bool) {
	for _, it := range g.Items {
		if it.Pos == p {
			return it, true
		}
	}
	return nil, false
}

// look marks what the player sees as seen: the whole room it is in, or
// whose doorway it stands in (EnteredRoom: it sees the monsters there),
// with its walls, and the tiles around it; blind, only those.
func (g *Game) look() {
	l := g.Level
	if i := l.EnteredRoom(g.Player); i >= 0 && !g.Dark && g.Blind == 0 {
		r := l.Rooms[i]
		for y := r.Y - 1; y <= r.Y+r.H; y++ {
			for x := r.X - 1; x <= r.X+r.W; x++ {
				g.markSeen(Point{x, y})
			}
		}
	}
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			g.markSeen(g.Player.Add(Point{dx, dy}))
		}
	}
}

func (g *Game) markSeen(p Point) {
	if i, ok := g.index(p); ok {
		g.Seen[i] = true
	}
}

func (g *Game) markSafe(p Point) {
	if i, ok := g.index(p); ok {
		g.Safe[i] = true
	}
}

// index returns the index of p in Level.Tiles, Seen and Safe.
func (g *Game) index(p Point) (int, bool) {
	if p.X < 0 || p.Y < 0 || p.X >= g.Level.W || p.Y >= g.Level.H {
		return 0, false
	}
	return p.Y*g.Level.W + p.X, true
}

// IsSeen says whether the player has seen p.
func (g *Game) IsSeen(p Point) bool {
	i, ok := g.index(p)
	return ok && g.Seen[i]
}

// Knows says whether the player knows the terrain of p: seen, or of a
// dungeon whose layouts are known (rules.txt 地形 既知). What lies on it
// shows only once seen (IsSeen).
func (g *Game) Knows(p Point) bool {
	i, ok := g.index(p)
	return ok && (g.Dungeon.Rules.Layout || g.Seen[i])
}

// IsSafe says whether p is known to have no trap: walked on or checked,
// and no trap laid on it since (layTrap).
func (g *Game) IsSafe(p Point) bool {
	i, ok := g.index(p)
	return ok && g.Safe[i]
}

// Visible says whether the player sees what is on p now: in the same room
// (walls and doorways included, not the corners: Room.Faces), or next to it,
// or anywhere on a lit floor; only next to it on a dark one.
func (g *Game) Visible(p Point) bool {
	switch {
	case g.Lit && g.Blind == 0 && !g.fogged():
		return true
	case g.Dark, g.Blind > 0, g.fogged():
		return chebyshev(g.Player, p) <= 1
	}
	return g.sees(g.Player, p)
}

func chebyshev(a, b Point) int {
	return max(abs(a.X-b.X), abs(a.Y-b.Y))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Do runs the action with its arguments.
func (g *Game) Do(action string, args []string) error {
	if g.Over != "" {
		return g.doOver(action, args)
	}
	switch action {
	case actionBot:
		return g.doBot(action, args)
	case actionHuman:
		g.beginAction()
		g.say("Bot から交代した。")
		return nil
	}
	g.slept = false
	// Any other action drops the choice the game was waiting for.
	switch action {
	case "redraw", "log", "map", "items", "messages", "sights", "choose", "cancel", "back":
	default:
		g.Prompt = nil
	}
	do, ok := actions[action]
	if !ok {
		return fmt.Errorf("unknown action %q", action)
	}
	return do(g, action, args)
}

// actions are the actions of the player (Do), by name: each gets the
// name and its arguments.
var actions = map[string]func(g *Game, action string, args []string) error{
	// (The Vim script asks for the log with the screen.)
	"redraw": func(*Game, string, []string) error { return nil },
	"log":    func(*Game, string, []string) error { return nil },
	"name":   (*Game).doName,
	// The list of the monsters of the floor costs no turn.
	"monsters": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		g.showBestiary()
		return nil
	},
	// Nor telling the allies what to do.
	"order": (*Game).doOrder,
	// Nor reading the catalog.
	"catalog": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		g.meet()
		g.showCatalog()
		return nil
	},
	// Nor looking at the items carried.
	"inventory": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		g.openInventory()
		return nil
	},
	// Nor looking under the player.
	"foot": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		g.openFoot()
		return nil
	},
	"choose": (*Game).doChoose,
	"cancel": func(g *Game, _ string, _ []string) error {
		g.Prompt, g.blanking, g.debugInput = nil, nil, ""
		return nil
	},
	// Back to the prompt this one was opened from (the inventory, what
	// to do with an item), or closed as by cancel (Shougo 2026-12-06:
	// no choice went out of the items). No turn.
	"back": func(g *Game, _ string, _ []string) error {
		var back *Prompt
		if g.Prompt != nil {
			back = g.Prompt.back
		}
		g.Prompt, g.blanking, g.debugInput = back, nil, ""
		return nil
	},
	"pickup": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		if !g.pickUp(false) {
			g.say("足元には何もない。")
			return nil
		}
		g.endTurn(false)
		return nil
	},
	// Showing the mini-map costs no turn.
	"map": func(g *Game, _ string, args []string) error { return g.toggleMap(args) },
	// Nor showing the items.
	"items": func(g *Game, _ string, _ []string) error {
		g.ShowItems = !g.ShowItems
		return nil
	},
	// Nor showing the last messages.
	"messages": func(g *Game, _ string, _ []string) error {
		g.ShowMessages = !g.ShowMessages
		return nil
	},
	// Nor showing what the player sees.
	"sights": func(g *Game, _ string, _ []string) error {
		g.ShowSights = !g.ShowSights
		return nil
	},
	// Nor looking around.
	"look": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		g.lookAround()
		return nil
	},
	"move": (*Game).doMove,
	"turn": (*Game).doTurn,
	"dash": func(g *Game, action string, args []string) error { return g.doDash(action, args, g.dash) },
	"rush": func(g *Game, action string, args []string) error { return g.doDash(action, args, g.rush) },
	"attack": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		if g.webBlocks("") {
			return nil
		}
		if g.Confused > 0 {
			g.Facing, _ = g.confusedDirection()
		}
		if g.attack() {
			g.endTurn(false)
		}
		return nil
	},
	"shoot": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		if !g.webBlocks("") && g.shoot() {
			g.endTurn(false)
		}
		return nil
	},
	"wait": func(g *Game, _ string, _ []string) error {
		g.beginAction()
		g.endTurn(true)
		return nil
	},
	// The debug mode costs no turn.
	"debug": func(g *Game, _ string, args []string) error {
		g.beginAction()
		return g.debug(args)
	},
	"stairs": (*Game).doStairs,
}

// doOver is the action on a run that is over: only what shows the screen.
func (g *Game) doOver(action string, args []string) error {
	switch action {
	case "redraw", "log":
	case "map":
		return g.toggleMap(args)
	case "items":
		g.ShowItems = !g.ShowItems
	case "messages":
		g.ShowMessages = !g.ShowMessages
	case "sights":
		g.ShowSights = !g.ShowSights
	default:
		g.beginAction()
		g.say("冒険は終わった。")
	}
	return nil
}

// doBot marks the actions after it as a bot's (of the style of args),
// until actionHuman: they are as the player's, and cost nothing
// themselves.
func (g *Game) doBot(action string, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%s: a style of bot expected", action)
	}
	s, ok := BotStyles[args[0]]
	if !ok {
		return fmt.Errorf("%s: unknown style %q", action, args[0])
	}
	g.Botted = true
	g.beginAction()
	g.sayf("Bot（%s）に交代した。", botShortNames[s])
	return nil
}

// direction reads the direction of the action from its arguments: its
// name and its step.
func direction(action string, args []string) (string, Point, error) {
	if len(args) != 1 {
		return "", Point{}, fmt.Errorf("%s: a direction expected", action)
	}
	d, ok := Directions[args[0]]
	if !ok {
		return "", Point{}, fmt.Errorf("%s: unknown direction %q", action, args[0])
	}
	return args[0], d, nil
}

// doName answers a text prompt: the debug mode's, a scroll of 白紙 to
// write, or the name of a kind of item.
func (g *Game) doName(_ string, args []string) error {
	text := strings.Join(args, " ")
	g.beginAction()
	switch {
	case g.debugInput != "":
		// (The debug mode costs no turn.)
		return g.debugText(text)
	case g.blanking != nil:
		// Writing a scroll of 白紙: reading it, a turn.
		if g.writeBlank(text) {
			g.endTurn(false)
		}
	default:
		// Naming costs no turn.
		g.nameKind(text)
	}
	return nil
}

// doChoose answers the prompt with the choice of args.
func (g *Game) doChoose(_ string, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("choose: a choice expected")
	}
	g.beginAction()
	p := g.Prompt
	turn, err := g.choose(args[0])
	if err != nil {
		return err
	}
	if q := g.Prompt; !turn && q != nil && q != p && p != nil && opensBack(p.kind) {
		// (Not when a turn passed: what was chosen from may be gone.)
		q.back, q.Cancel = p, cancelBack
	}
	if turn {
		g.endTurn(false)
	}
	return nil
}

// cancelBack is the Cancel of a prompt with one to go back to.
const cancelBack = "back"

// opensBack says whether a prompt of the kind is gone back to from the
// prompts opened by its choices: the inventory, what to do with an item
// (carried or under the player), what is in a pot.
func opensBack(kind string) bool {
	switch kind {
	case promptInventory, promptItem, promptFoot, promptPot:
		return true
	}
	return false
}

// doMove steps the player in the direction of args (at random,
// confused).
func (g *Game) doMove(action string, args []string) error {
	name, d, err := direction(action, args)
	if err != nil {
		return err
	}
	g.beginAction()
	if g.Confused > 0 {
		name, d = g.confusedDirection()
	}
	g.Facing = name
	if g.Stuck > 0 && g.canStep(d) && g.stillHeld() {
		g.struggle()
		return nil
	}
	if g.step(d, true) || g.Confused > 0 {
		// (Confused, a step into a wall costs the turn too.)
		g.endTurn(true)
	}
	return nil
}

// doTurn faces the direction of args, or the enemy next to the player
// with none. Facing costs no turn; the axis shows until another action.
func (g *Game) doTurn(action string, args []string) error {
	if len(args) == 0 {
		again := g.Axis
		g.beginAction()
		g.faceEnemy(again)
		g.Axis = true
		return nil
	}
	name, _, err := direction(action, args)
	if err != nil {
		return err
	}
	g.Facing = name
	g.Axis = true
	return nil
}

// doDash dashes by dash (dash or rush) in the direction of args (a step at
// random, confused).
func (g *Game) doDash(action string, args []string, dash func(Point)) error {
	name, d, err := direction(action, args)
	if err != nil {
		return err
	}
	g.beginAction()
	if g.Confused > 0 {
		name, d = g.confusedDirection()
		g.Facing = name
		if g.Stuck > 0 && g.canStep(d) && g.stillHeld() {
			g.struggle()
			return nil
		}
		g.step(d, true)
		g.endTurn(true)
		return nil
	}
	g.Facing = name
	dash(d)
	return nil
}

// doStairs goes down the stairs under the player: to the next floor, the
// end of the dungeon, or of the problem.
func (g *Game) doStairs(_ string, args []string) error {
	g.beginAction()
	if i := g.decoyAt(g.Player); i >= 0 {
		g.unmaskDecoy(i, true)
		g.endTurn(false)
		return nil
	}
	if g.Player != g.Stairs {
		g.say("ここに階段はない。")
		return nil
	}
	if slices.Equal(args, []string{stairsAsk}) && g.asksStairs() {
		return nil
	}
	g.goDown()
	return nil
}

// stairsAsk is the argument of the action stairs of a player at the
// keys: it asks before it leaves allies behind. Without it (a bot, a
// replay of before) the player goes down.
const stairsAsk = "ask"

// atKeys returns the args of the action of a player at the keys (or one
// that plays by them, TextEnv).
func atKeys(action string, args []string) []string {
	if action == "stairs" && len(args) == 0 {
		return []string{stairsAsk}
	}
	return args
}

// promptStairs asks whether to go down without the allies far off.
const promptStairs = "stairs"

// commandDescend goes down the stairs, chosen in a prompt.
const commandDescend = "降りる"

// asksStairs asks before the stairs, with allies that would be left
// behind (Shougo 2026-12-24, Claude's playtest: they were gone without a
// word, one two steps off); it says whether it asked. It costs no turn.
func (g *Game) asksStairs() bool {
	if g.Problem != nil || g.Depth >= g.Dungeon.Floors || g.Retry > 0 && g.Depth >= g.Retry {
		return false
	}
	var left []string
	for _, m := range g.allies() {
		if !m.splitOff && !g.comesAlong(m) {
			left = append(left, m.Name)
		}
	}
	if len(left) == 0 {
		return false
	}
	g.Prompt = &Prompt{
		Title:   trf("%sがまだ来ていない。置いて降りる？", strings.Join(left, tr("、"))),
		Choices: []string{phrase(commandDescend), phrase("待つ")},
		kind:    promptStairs,
	}
	return true
}

// goDown takes the player down the stairs it stands on.
func (g *Game) goDown() {
	g.Turn++
	if g.Problem != nil {
		g.problemDescends(true)
		return
	}
	if g.Depth >= g.Dungeon.Floors {
		g.end(true, "%dF を踏破した", g.Depth)
		return
	}
	g.wearAndTear()
	g.descend()
}

// clockwise are the directions clockwise from up.
var clockwise = []string{"up", "upright", "right", "downright", "down", "downleft", "left", "upleft"}

// faceEnemy faces the next enemy next to the player that it can attack,
// clockwise from the direction it faces: again and again, it faces each of
// them in turn. With none, it faces the nearest enemy in a straight line
// that a throw would reach; again (right after turning), the next nearest
// (Shougo 2026-12-22: a player pressed it over and over at enemies farther
// off, to shoot them; issue 10).
func (g *Game) faceEnemy(again bool) {
	i := slices.Index(clockwise, g.Facing)
	for n := 1; n <= len(clockwise); n++ {
		name := clockwise[(i+n)%len(clockwise)]
		d := Directions[name]
		if m := g.MonsterAt(g.Player.Add(d)); m != nil && m.hostile() && g.clearFrom(g.Player, d) {
			g.Facing = name
			return
		}
	}
	names := g.farTargets()
	switch {
	case len(names) > 0:
		n := 0
		if again {
			// (Not found, -1: the nearest.)
			n = (slices.Index(names, g.Facing) + 1) % len(names)
		}
		g.Facing = names[n]
	case len(g.visibleEnemies()) > 0:
		g.say("まっすぐ狙える敵はいない。")
	default:
		g.say("周りに敵はいない。")
	}
}

// farTargets returns the directions in which a throw would reach an enemy
// the player sees, not next to it, the nearest enemy first (clockwise from
// up as far): not one behind another creature, an ally or a shopkeeper,
// that the throw would hit first.
func (g *Game) farTargets() []string {
	far := map[string]int{}
	var names []string
	seen := g.visibleEnemies()
	for _, name := range clockwise {
		d := Directions[name]
		for p, n := g.Player, 1; n <= throwRange && g.clearFrom(p, d) && g.Level.At(p.Add(d)).Open(); n++ {
			p = p.Add(d)
			m := g.MonsterAt(p)
			if m == nil || g.hidden(m) {
				continue
			}
			if n > 1 && slices.Contains(seen, m) {
				names, far[name] = append(names, name), n
			}
			break
		}
	}
	slices.SortStableFunc(names, func(a, b string) int { return far[a] - far[b] })
	return names
}

// attack attacks the tile the player faces; it says whether it took the
// turn: always, even when it hits nothing, but an ally is not attacked,
// and a calm shopkeeper is talked to.
func (g *Game) attack() bool {
	d := Directions[g.Facing]
	m := g.MonsterAt(g.Player.Add(d))
	if m != nil && m.Ally {
		g.say("仲間は攻撃しない。")
		return false
	}
	if m != nil && m.Keeper && !m.Angry && g.clearFrom(g.Player, d) {
		// Facing a shopkeeper, the attack button talks, as in Shiren:
		// a thrown item or a staff is what makes it angry.
		g.talkTo(m)
		return false
	}
	if m == nil && g.breakWall(g.Player.Add(d)) {
		return true
	}
	if m == nil && g.breakHidden(g.Player.Add(d)) {
		return true
	}
	if m == nil && g.sealShare(SealDig) > 0 && g.digAhead(d) {
		return true
	}
	if m == nil && g.reachAhead(d) {
		return true
	}
	if m != nil && !g.reachesRock(m.Pos) {
		g.sayf("%sは壁の中にいて、攻撃が届かない。", m.called())
		return true
	}
	// No attack around a corner of rock (but with a bracelet of 壁抜け).
	if m != nil && !g.clearFrom(g.Player, d) && !g.wears(EffectWalls) {
		// (Said so, not as a blow at the air: a player struck at an enemy
		// round a corner time and again, thinking it missed, Muse
		// 2026-12-06.)
		g.say("壁の角にはばまれた。")
		return true
	}
	if m == nil {
		g.say("空振りした。")
		if g.clearFrom(g.Player, d) {
			g.check(g.Player.Add(d))
		}
		return true
	}
	g.blow(m, 1, true)
	if g.sealChance(SealDouble) && m.HP > 0 && slices.Contains(g.Monsters, m) && g.Over == "" {
		// (A second blow, without the states of the seals: they come once
		// a turn, so that 連撃 does not double their worth.)
		g.say("連続攻撃！")
		g.blow(m, 1, false)
	}
	if share := g.sealShare(SealThree); share > 0 {
		// The two tiles beside it, ahead: the enemies there too.
		i := slices.Index(clockwise, g.Facing)
		for _, turn := range []int{len(clockwise) - 1, 1} {
			sd := Directions[clockwise[(i+turn)%len(clockwise)]]
			if o := g.MonsterAt(g.Player.Add(sd)); o != nil && !o.Ally && !(o.Keeper && !o.Angry) && (g.clearFrom(g.Player, sd) || g.wears(EffectWalls)) && g.reachesRock(o.Pos) && g.Over == "" {
				g.blow(o, share, false)
			}
		}
	}
	return true
}

// strike is a blow of the player on the monster m, with the share of its
// damage (the side blows of 三方向 deal less): it may miss; a hit may be
// a critical one.
func (g *Game) strike(m *Monster, share float64) { g.blow(m, share, share >= 1) }

// blow is strike, with the states of the seals of the weapon (sealBolts)
// when ahead says so: the blow ahead, once a turn.
func (g *Game) blow(m *Monster, share float64, ahead bool) {
	asleep := m.asleep()
	m.Dozing = false
	g.provoke(m)
	r := g.Dungeon.Rules
	if g.Whiff > 0 {
		g.say("攻撃は空振りした。")
		return
	}
	if !hits(g.rng, evaded(r.PlayerHitRate, m, asleep)) && !g.sealChance(SealSure) {
		g.sayf("%sにかわされた。", m.called())
		return
	}
	n := damage(g.rng, g.Attack(), m.Defense, r)
	if share < 1 {
		n = max(int(math.Round(float64(n)*share)), 1)
	}
	crit := g.sealChance(SealCrit)
	if crit {
		n *= 2
		g.say("会心の一撃！")
	}
	g.use(EffectStrength)
	if b := g.bracelet(EffectHungry); b != nil {
		n = int(math.Round(float64(n) * float64(100+b.Def.Strength) / 100))
		g.use(EffectHungry)
	}
	if g.PowerUp > 0 {
		n = n * powerUpRate / 100
	}
	if g.Rage > 0 {
		n = n * rageRate / 100
	}
	if s := g.slayShare(m); s > 0 {
		n = int(math.Round(float64(n) * (1 + s)))
	}
	if s := g.sealShare(SealDesperate); s > 0 && g.HP*3 <= g.MaxHP {
		n = int(math.Round(float64(n) * (1 + s)))
	}
	n = g.harm(m, g.weakening(n))
	m.lose(n)
	if crit {
		g.flashCrit(m)
	}
	g.sayf("%sに%dのダメージ。", m.called(), n)
	if m.HP > 0 {
		g.wounded(m)
		g.split(m)
	}
	if m.HP <= 0 {
		g.kill(m, nil, true, true)
		return
	}
	if ahead {
		g.sealBlow(m)
	}
}

// sealBlow brings the states of the seals of the weapon (sealBolts) on m,
// which a blow hit and left alive: each by its chance, while m is still
// there (a poison may kill it, a blow away send it off).
func (g *Game) sealBlow(m *Monster) {
	d := Point{m.Pos.X - g.Player.X, m.Pos.Y - g.Player.Y}
	for _, sb := range sealBolts {
		if m.HP <= 0 || !slices.Contains(g.Monsters, m) || chebyshev(m.Pos, g.Player) != 1 || g.Over != "" {
			return
		}
		if g.sealChance(sb.seal) {
			g.magicOn(m, sb.bolt, d, nil)
		}
	}
}

// reachAhead is a blow of a weapon of 間合い (長槍) with no one next to
// the player ahead (d): it reaches the enemy two tiles ahead, for the
// share of the damage, with nothing but floor between; it says whether it
// struck. Not a shopkeeper at peace, nor an ally.
func (g *Game) reachAhead(d Point) bool {
	share := g.sealShare(SealReach)
	if share <= 0 || !g.clearFrom(g.Player, d) {
		return false
	}
	mid := g.Player.Add(d)
	if !g.Level.At(mid).Open() || !g.clearFrom(mid, d) {
		return false
	}
	o := g.MonsterAt(mid.Add(d))
	if o == nil || o.Ally || o.Keeper && !o.Angry || !g.reachesRock(o.Pos) {
		return false
	}
	g.blow(o, share, false)
	return true
}

// digAhead is a blow at the rock ahead (d) with a weapon of 掘る: it digs
// the tile into a corridor, and says whether it did (not the edge of the
// floor, nor a shop).
func (g *Game) digAhead(d Point) bool {
	p := g.Player.Add(d)
	if g.Level.At(p) != TileRock || p.X <= 0 || p.Y <= 0 || p.X >= g.Level.W-1 || p.Y >= g.Level.H-1 ||
		g.Shop != nil && g.Shop.Area.Around(p) {
		return false
	}
	w := g.equipped(CategoryWeapon)
	if w == nil {
		return false
	}
	// A pillar or a sparkling wall breaks to any blow, bare hands too:
	// it wears nothing (Shougo 2026-12-07).
	if g.breakHidden(p) {
		return true
	}
	if w.Strength() <= 0 {
		g.sayf("%sでは壁を掘れない。", g.Name(w))
		return true
	}
	defer g.wearDigging(w)
	if d.X != 0 && d.Y != 0 && !g.clearFrom(g.Player, d) {
		// Diagonally past a corner: the tile beside first, as the staff.
		side := g.Player.Add(Point{d.X, 0})
		if g.Level.At(side) == TileRock {
			p = side
		}
	}
	g.Level.set(p, TileCorridor)
	g.say("壁を掘った。")
	return true
}

// wearDigging is the weapon w worn by a dig: its upgrade goes down by 1
// by the chance of the abilities of 掘る (Shougo 2026-12-07: 5% born with
// it, 10% as a seal).
func (g *Game) wearDigging(w *Item) {
	if g.rng.Float64() >= g.sealShare(SealDig) {
		return
	}
	w.Upgrade--
	g.sayf("%sの修正値が下がった。", g.Name(w))
}

// endTurn ends a turn of the player: walking or waiting restores HP (other
// actions do not), and then the monsters act.
func (g *Game) endTurn(rest bool) {
	g.copyPlayer()
	defer g.copyPlayer()
	g.checkMaxHP()
	g.checkProblem()
	if g.Over != "" {
		// It ended in the action (a trap).
		return
	}
	g.meet()
	g.tellByPrice()
	g.showsBargain()
	if g.Hasted > 0 {
		g.Hasted--
		if g.Hasted == 0 {
			g.say("体の速さが元に戻った。")
		}
		// (Asleep or bound, there is no second action to wait for.)
		skip := !g.hasteSkip && g.Asleep == 0 && g.Bound == 0
		g.hasteSkip = skip && g.Hasted > 0
		if skip {
			// The monsters wait for the second action.
			return
		}
	} else {
		// (Slowed between the two actions: the next haste begins anew,
		// not at its second action.)
		g.hasteSkip = false
	}
	turns := 1
	if g.Slowed > 0 {
		turns = 2
		g.Slowed--
		if g.Slowed == 0 {
			g.say("体が軽くなった。")
		}
	}
	for range turns {
		if g.Over != "" {
			return
		}
		g.tick(rest)
	}
	for g.Asleep > 0 && g.Over == "" {
		g.Asleep--
		g.slept, g.waking = g.Asleep == 0, g.Asleep == 0
		g.tick(true)
		if g.Asleep == 0 && g.Over == "" {
			g.wakeUp()
		}
	}
	// Bound (かなしばり), the player waits until it loses HP (a blow,
	// hunger), or for boundTurns (Shougo, 2026-11-27).
	for g.Bound > 0 && g.Over == "" {
		hp := g.HP
		g.Bound--
		g.tick(true)
		if g.HP < hp {
			g.Bound = 0
		}
		if g.Bound == 0 && g.Over == "" {
			g.say("かなしばりが解けた。")
		}
	}
}

// wakeUp tells that the player wakes up, once: as its last turn of sleep
// ends, or in it, before a sleep that it withstands is told (afflictAs).
func (g *Game) wakeUp() {
	if g.waking {
		g.waking = false
		g.say("目が覚めた。")
	}
}

// wearOff counts a turn of the state of the player turns down, and says
// ended (a phrase) when it is over.
func (g *Game) wearOff(turns *int, ended string) {
	if *turns <= 0 {
		return
	}
	if *turns--; *turns == 0 {
		g.say(ended)
	}
}

// regenerate is the HP of the player coming back on a turn of rest: the
// max HP in FullRegen turns, but 1 HP every RegenTurns turns at least, and
// regenCap a turn at most; twice as fast with a bracelet of regeneration;
// none with the HP full or hungry.
func (g *Game) regenerate() {
	if g.HP >= g.MaxHP || g.Fullness <= 0 {
		return
	}
	r := g.Dungeon.Rules
	// (In thousandths of an HP.)
	step := regenUnit / r.RegenTurns
	if r.FullRegen > 0 {
		step = min(max(step, g.MaxHP*regenUnit/r.FullRegen), regenCap*regenUnit)
	}
	if g.wears(EffectRegen) {
		step *= 2
		g.use(EffectRegen)
	}
	g.regen += step
	if n := g.regen / regenUnit; n > 0 {
		g.regen -= n * regenUnit
		g.HP = min(g.HP+n, g.MaxHP)
	}
}

// regenRate is the HP coming back on a turn of rest (regenerate), without
// a bracelet of regeneration: for the score of a deck (DeckHand.Regen).
func (g *Game) regenRate() float64 {
	r := g.Dungeon.Rules
	step := regenUnit / max(r.RegenTurns, 1)
	if r.FullRegen > 0 {
		step = min(max(step, g.MaxHP*regenUnit/r.FullRegen), regenCap*regenUnit)
	}
	return float64(step) / regenUnit
}

// The regeneration of the player (regenerate): regenUnit is an HP in its
// count, regenCap the most HP a turn, defaultFullRegen the turns of rest
// from 0 to the max HP without rules.txt 全回復ターン.
const (
	regenUnit        = 1000
	regenCap         = 2
	defaultFullRegen = 150
)

// tick is a turn passing: HP and fullness, the monsters, the floor.
func (g *Game) tick(rest bool) {
	if g.checkMaxHP(); g.Over != "" {
		return
	}
	g.wearOff(&g.Confused, phrase("混乱が治った。"))
	g.wearOff(&g.Blind, phrase("目が見えるようになった。"))
	g.wearOff(&g.Unhurt, phrase("無敵の効果が切れた。"))
	g.wearOff(&g.Unseen, phrase("姿が見えるようになった。"))
	g.wearOff(&g.Whiff, phrase("攻撃が当たるようになった。"))
	g.wearOff(&g.Webbed, phrase("糸が取れた。"))
	for _, w := range []*int{&g.AttackDown, &g.DefenseDown} {
		if *w > 0 {
			*w--
		}
	}
	g.wearOff(&g.PowerUp, phrase("パワーアップの効果が切れた。"))
	g.wearOff(&g.Rage, phrase("怒りがおさまった。"))
	g.zowaPasses()
	g.incensePasses()
	g.Turn++
	if rest {
		g.regenerate()
	}
	g.getHungry()
	if g.Over != "" {
		return
	}
	g.leak()
	g.leakGold()
	g.overboard()
	g.inWalls()
	if g.cursePower() > 0 {
		// The strength it adds tells what it is.
		g.use(EffectCursePower)
	}
	if g.unknownPower() > 0 {
		// So does this one.
		g.use(EffectUnknownPower)
	}
	g.trapperSees()
	g.call()
	if g.leap() || g.blast() {
		if g.Over != "" {
			return
		}
	}
	g.alliesRegen()
	g.alliesBound()
	if !g.Frozen {
		g.monstersAct()
		// A bracelet of 大食い stripped (剥ぎ取り屋) or stolen: what is
		// over the cap is gone now, not at the next turn.
		g.Fullness = min(g.Fullness, g.fullnessCap())
	}
	g.sense()
	g.showSensed()
	if g.Over == "" {
		g.FloorTurns++
		g.linger()
	}
}

// linger is what lingering on a floor brings: new monsters now and then,
// and Kron's wind.
func (g *Game) linger() {
	d := g.Dungeon
	r := d.Rules
	spawn, most := d.lingering(g.Depth)
	if r.Fixed {
		// (A problem: neither monsters nor wind.)
		return
	}
	if g.wears(EffectCall) {
		spawn = max(spawn/2, 1)
	}
	if g.FloorTurns%spawn == 0 && len(g.Monsters) < most && !g.Frozen {
		def := d.Monster(pick(g.rng, d.MonsterRows, g.monsterFloor()))
		if a, ok := mimicOf(def); ok {
			g.spawnHidden(def, a)
		} else {
			// (Called by 魔物呼び: the spawn comes twice as often.)
			g.spawn(def, g.wears(EffectCall))
		}
	}
	if g.Wind >= len(r.WindTurns) || g.FloorTurns < r.WindTurns[g.Wind] {
		return
	}
	g.Wind++
	switch g.Wind {
	case 1:
		g.say("風が吹いてきた……。")
	case 2:
		g.say("強い風が吹いてきた！　フロアの敵が強くなり、何かが近づいてくる。")
		if len(r.WindTurns) > g.Wind {
			// (Claude's playtest, 2026-12-24: nothing told it.)
			g.say("次に風が吹くと、吹き飛ばされて冒険が終わる。")
		}
		for _, m := range g.Monsters {
			if !m.Ally && m.Def.Kind == "" {
				g.rankUp(m)
			}
		}
		// A monster ranks above the floor's.
		rank := d.Monster(pick(g.rng, d.MonsterRows, g.monsterFloor())).Rank + r.StrongerBy
		kinds := d.ofRank(min(rank, maxRank))
		if m := g.spawn(kinds[g.rng.IntN(len(kinds))], false); m != nil {
			m.Hunter = true
		}
	case 3:
		// (No grass of 復活 against it.)
		g.blown = true
		g.end(false, "風に吹き飛ばされた")
	}
}

// spawn puts a new monster of the kind def on a free tile out of the
// player's sight, and returns it (nil if there is no room); called says
// that a bracelet of 魔物呼び called it (Monster.Called).
func (g *Game) spawn(def *MonsterDef, called bool) *Monster {
	p, ok := g.find(g.wanderTarget, needNoCreature|needUnseen)
	if !ok {
		return nil
	}
	m := g.deepen(newMonster(def))
	m.Pos = p
	m.Spawned, m.Called = true, called
	m.Early = !called && g.early()
	g.Monsters = append(g.Monsters, m)
	for _, f := range g.pack(m) {
		f.Spawned, f.Called, f.Early = true, m.Called, m.Early
	}
	return m
}

// early says whether a monster that comes now still gives EXP
// (Monster.Early).
func (g *Game) early() bool {
	return g.FloorTurns <= g.Dungeon.Rules.SpawnEXPTurns
}

// end ends the run, for why.
func (g *Game) end(cleared bool, format string, args ...any) {
	if !cleared && (g.spared() || !g.blown && g.revived()) {
		return
	}
	if cleared && !g.clearsChallenge() {
		return
	}
	g.Cleared, g.Ended = cleared, time.Now()
	g.setOver(format, args...)
}

// setOver makes the run over, for the reason of the format with args:
// Over is it in Japanese (the records, the replays), and it is said, as
// OverText shows it, in the language of the messages.
func (g *Game) setOver(format string, args ...any) {
	g.Over = fmt.Sprintf(format, args...)
	g.overFormat, g.overArgs = format, args
	g.say(capitalize(trf("%s。", g.OverText())))
	g.event("end %v %s", g.Cleared, g.Over)
}

// OverText is why the run is over, in the language of the messages.
func (g *Game) OverText() string {
	if g.overFormat == "" {
		return tr(g.Over)
	}
	return trf(g.overFormat, g.overArgs...)
}

// event notes what happened, for the replay file: a line of words, the
// turn first. The events are written as comments, for the analysis of
// replays without replaying them, and to check that a replay replays the
// same (see Replay).
func (g *Game) event(format string, args ...any) {
	g.events = append(g.events, fmt.Sprintf("%d ", g.Turn)+fmt.Sprintf(format, args...))
}

// takeEvents returns the events since the last call, and forgets them.
func (g *Game) takeEvents() []string {
	e := g.events
	g.events = nil
	return e
}

// beginAction starts the messages of an action.
func (g *Game) beginAction() {
	g.Message = ""
	g.Axis = false
	g.actionStart = len(g.Log)
}

// say adds msg (a sentence) to the messages of the action, and to the log.
func (g *Game) say(msg string) {
	// (A whole message, as it is: its translation, if any (i18n.go).)
	msg = tr(msg)
	g.Message += msg
	g.Log = append(g.Log, msg)
	g.logged++
	if n := len(g.Log) - maxLog; n > 0 {
		// (Resliced, not moved: the next growth copies only what is
		// kept.)
		g.Log = g.Log[n:]
		g.actionStart = max(g.actionStart-n, 0)
	}
}

// maxLog is how many messages the log keeps.
const maxLog = 1000

// canStep says whether the player can go from its tile by d: onto a
// tile it can stand on (standsOn), and not diagonally around a corner of
// rock (but through the walls).
func (g *Game) canStep(d Point) bool {
	to := g.Player.Add(d)
	if g.wears(EffectWalls) {
		// Through the rock, around its corners too.
		return g.standsOn(g.Level.At(to), to)
	}
	if g.Level.At(g.Player) == TileRock {
		// In the rock without the bracelet: in the rock only (Shougo
		// 2026-12-04), any way (it is all rock).
		return g.Level.At(to) == TileRock && g.standsOn(TileRock, to)
	}
	return g.standsOn(g.Level.At(to), to) && g.clearFrom(g.Player, d)
}

// step moves the player by d; it says whether it moved. With pick, it
// picks up the item it steps on.
func (g *Game) step(d Point, pick bool) bool {
	if !g.canStep(d) {
		return false
	}
	to := g.Player.Add(d)
	if m := g.MonsterAt(to); m != nil {
		if m.Keeper && !m.Angry && g.debt() > 0 {
			g.talkTo(m)
			return false
		} else if m.hostile() {
			g.sayf("%sがいる。", m.called())
			return false
		} else if !g.bears(m, g.Player) {
			g.sayf("%sとは入れ替われなかった。", m.called())
			return false
		} else {
			// Change places with an ally, or a shopkeeper owed nothing.
			m.Pos = g.Player
		}
	}
	from := g.Level.EnteredRoom(g.Player)
	wasInShop := g.inShop(g.Player)
	g.Player = to
	g.leaveFootprint(to)
	if g.Level.At(to) == TileWater {
		g.use(EffectWaterWalk)
		g.use(EffectFloat)
	}
	if g.Level.At(to) == TileRock {
		g.use(EffectWalls)
	}
	g.Steps++
	g.crossed(from, wasInShop)
	if t := g.TrapAt(to); t != nil {
		depth := g.Depth
		if g.stepOn(t) && (g.Over != "" || g.Depth != depth || g.Player != to) {
			// It fell, went down, or was sent away.
			return true
		}
	} else {
		g.markSafe(to)
	}
	if it, ok := g.ItemAt(to); ok {
		// Walking onto an item picks it up; a dash only stops on it. The
		// goods of a shop are picked up on purpose only, from under the
		// player (Shougo 2026-12-31): walking through a shop took them.
		if !pick || it.ForSale || !g.pickUp(true) {
			g.sayLying(it)
		}
	}
	if to == g.Stairs {
		g.say("階段がある。")
	}
	if i := g.decoyAt(to); i >= 0 {
		g.unmaskDecoy(i, true)
	}
	return true
}

// crossed is the player come to its tile from the room from (EnteredRoom,
// -1 for none) and, wasInShop says, a shop: entering or leaving a room (its
// doorway too) wakes the monsters dozing in it, and it sees where it is.
func (g *Game) crossed(from int, wasInShop bool) {
	if room := g.Level.EnteredRoom(g.Player); room != from {
		woken := append(g.wake(from), g.wake(room)...)
		g.enterHouse()
		g.sayWoken(woken...)
		g.relicGlint()
	}
	g.enterShop(wasInShop)
	g.look()
}

// shove puts the player on to, as moved by a monster (pulled, blown away):
// as a step, but nothing is picked up.
func (g *Game) shove(to Point) {
	g.shoveThen(to, func() {})
}

// warpTo puts the player on to, as warped by a monster: as shove, and it is
// seen to go and to come (warpfx.go).
func (g *Game) warpTo(to Point) {
	g.warpPlayer(func(there func()) { g.shoveThen(to, there) })
}

// shoveThen is shove, calling there once the player is on to, before what
// waits for it there.
func (g *Game) shoveThen(to Point, there func()) {
	from := g.Level.EnteredRoom(g.Player)
	wasInShop := g.inShop(g.Player)
	g.footprintsTo(to)
	g.Player = to
	g.loosened()
	g.crossed(from, wasInShop)
	there()
	if t := g.TrapAt(to); t != nil {
		if g.stepOn(t) {
			return
		}
	} else {
		g.markSafe(to)
	}
	if it, ok := g.ItemAt(to); ok {
		g.sayLying(it)
	}
}

// sayLying says that it lies under the player: for goods, with the price.
func (g *Game) sayLying(it *Item) {
	if it.ForSale {
		g.sayf("%sが%dGで売られている。", g.Name(it), g.buyPrice(it))
		return
	}
	g.sayf("%sが落ちている。", g.Name(it))
}

// dash moves the player by d until something stops it: rock or a monster
// ahead, the stairs under it or an item, entering or leaving a room, an
// entrance of the room at its side, a fork of a corridor, an enemy coming
// into sight, or getting hurt.
func (g *Game) dash(d Point) {
	for range g.Level.W * g.Level.H {
		room := g.Level.RoomAt(g.Player)
		if !g.dashStep(d) || g.Level.RoomAt(g.Player) != room || g.fork(d) || g.besideDoorway(d) || g.itemAhead(d) {
			return
		}
	}
}

// itemAhead says whether the player sees an item on the next tile by d: a
// dash that came from further away stops before it (Shougo 2026-12-31), for
// a step to pick it up, a turn less than from on it (pickup). A dash from
// next to it goes onto it. Not the goods of a shop, which a step does not
// pick up: the dash stops on them, where they are picked up.
func (g *Game) itemAhead(d Point) bool {
	p := g.Player.Add(d)
	it, ok := g.ItemAt(p)
	return ok && !it.ForSale && g.IsSeen(p) && g.itemShown(p)
}

// dashStep is a step of a dash by d, with its turn; it says whether the
// dash goes on: not with something ahead or under the player that stops
// it, an enemy come into sight or, in sight, awake now (Shougo
// 2026-12-31), or the player hurt.
func (g *Game) dashStep(d Point) bool {
	ahead := g.MonsterAt(g.Player.Add(d))
	if ahead != nil && (ahead.Ally || g.keeperGoesBy(ahead)) {
		return false
	}
	// A dash stops before a trap the player knows.
	if g.foundTrapAt(g.Player.Add(d)) != nil {
		return false
	}
	if g.Stuck > 0 && g.stillHeld() {
		g.struggle()
		return false
	}
	seen := g.visibleEnemies()
	var dozed []*Monster
	for _, m := range seen {
		if m.asleep() {
			dozed = append(dozed, m)
		}
	}
	hp := g.HP
	g.sprung = false
	if !g.step(d, false) {
		return false
	}
	g.endTurn(true)
	if g.Over != "" || g.HP < hp || g.sprung {
		return false
	}
	if _, ok := g.ItemAt(g.Player); ok || g.Player == g.Stairs {
		return false
	}
	return !slices.ContainsFunc(g.visibleEnemies(), func(m *Monster) bool {
		return !slices.Contains(seen, m) || !m.asleep() && slices.Contains(dozed, m)
	})
}

// visibleEnemies returns the enemies the player sees.
func (g *Game) visibleEnemies() []*Monster {
	var ms []*Monster
	for _, m := range g.Monsters {
		if m.hostile() && g.Visible(m.Pos) && !g.hidden(m) {
			ms = append(ms, m)
		}
	}
	return ms
}

// expText is the EXP exp of one at level of growth, with the EXP to
// its next level (none at the last).
func expText(exp int, growth []GrowthRow, level int) string {
	if level-1 < len(growth) {
		return trf("経験値 %d（次まで %d）", exp, max(growth[level-1].EXP-exp, 0))
	}
	return trf("経験値 %d", exp)
}

// Status is the status line, under the map.
func (g *Game) Status() string {
	texts := make([]string, 0, 16)
	for _, it := range g.statusItems() {
		texts = append(texts, it.text)
	}
	return strings.Join(texts, "  ")
}

// statusItem is an item of the status line, and how soon it is left out
// where the line does not fit (foldStatus): 0 never, the highest first.
type statusItem struct {
	text string
	drop int
}

// statusItems are the items of the status line. Where it does not fit,
// the seed goes first, then the time, the steps and the facing (Shougo,
// 2026-12-05): the states at its end were cut before.
func (g *Game) statusItems() []statusItem {
	attack, defense := trf("攻撃 %d", g.Attack()), trf("防御 %d", g.Defense())
	// (Bare, said so, in a warning color: Shougo 2026-12-06 played three
	// floors after a trap took the gear off, not knowing it.)
	if g.equipped(CategoryWeapon) == nil {
		attack += tr("（武器なし）")
	}
	if g.equipped(CategoryShield) == nil {
		defense += tr("（盾なし）")
	}
	items := []statusItem{
		{attack, 0},
		{defense, 0},
		{expText(g.EXP, g.Dungeon.Growth[g.Dungeon.Rules.Growth], g.PlayerLevel), 0},
		{trf("ちから %d/%d", g.CurrentStrength(), g.MaxStrength+g.braceletStrength()+g.cursePower()+g.unknownPower()), 0},
		{trf("持ち物 %d/%d", len(g.Inventory), g.Dungeon.Rules.Capacity), 0},
		{trf("ターン %d（この階 %d）", g.Turn, g.FloorTurns), 0},
		{trf("歩数 %d", g.Steps), 2},
		{trf("時間 %s", playTime(g.PlayTime())), 3},
		{trf("向き %s", directionArrows[g.Facing]), 1},
		{trf("シード %s", g.Seed), 4},
	}
	add := func(text string) { items = append(items, statusItem{text, 0}) }
	if w := g.Dungeon.Rules.WindTurns; g.Wind > 0 && g.Wind < len(w) {
		add(trf("次の風まで %d", w[g.Wind]-g.FloorTurns))
	}
	for _, name := range g.States.names(phrase("口封じ"), true) {
		add(name)
	}
	if g.Stuck > 0 && !g.letGo() {
		// (Counted by the tries to move only.)
		if g.heldBy != nil {
			add(trf("捕まっている(%d)", g.Stuck))
		} else {
			add(trf("トラばさみ(%d)", g.Stuck))
		}
	}
	if g.AttackDown > 0 {
		add(trf("攻撃ダウン(%d)", g.AttackDown))
	}
	if g.DefenseDown > 0 {
		add(trf("防御ダウン(%d)", g.DefenseDown))
	}
	if g.PowerUp > 0 {
		add(trf("パワーアップ(%d)", g.PowerUp))
	}
	if g.Prevent {
		add(tr("予防"))
	}
	if g.farThrowKnown() {
		add(tr("遠投"))
	}
	if g.NoPickup {
		add(tr("手ぶら"))
	}
	if g.IncenseTurns > 0 {
		add(fmt.Sprintf("%s(%d)", incenseNames[g.Incense], g.IncenseTurns))
	}
	if g.Debugged {
		add(tr("デバッグ"))
	}
	if g.Frozen {
		add(tr("停止"))
	}
	return items
}

// struggle is a turn caught in a snare: the player tries to move, and
// cannot.
func (g *Game) struggle() {
	g.Stuck--
	switch {
	case g.heldBy != nil && g.Stuck == 0:
		g.sayf("%sから抜け出した。", g.heldBy.called())
		g.heldBy = nil
	case g.heldBy != nil:
		g.sayf("%sに捕まっていて動けない。", g.heldBy.called())
	case g.Stuck == 0:
		g.say("トラばさみから抜け出した。")
	default:
		g.say("トラばさみにかかっていて動けない。")
	}
	g.endTurn(true)
}

// PlayTime is how long the run has been played: until now, or until its
// end.
func (g *Game) PlayTime() time.Duration {
	end := g.Ended
	if end.IsZero() {
		end = time.Now()
	}
	return g.Played + end.Sub(g.Started)
}

// playTime formats d as h:mm:ss.
func playTime(d time.Duration) string {
	d = d.Truncate(time.Second)
	return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}
