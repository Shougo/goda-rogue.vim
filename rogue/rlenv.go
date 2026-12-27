package rogue

import (
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// RLEnv is a run of the game as an environment for reinforcement
// learning (Shougo 2026-12-08: a player to measure the dungeons with, free
// of the rules of the bots): Reset starts a run, Step plays an action of
// RLActions and tells the reward, Observe and Stats what the learner
// sees. It plays the game itself (Game.Do), as the replays do, without
// Vim.
type RLEnv struct {
	// Dungeon is the dungeon of the runs, with its course.
	Dungeon *Dungeon
	Config  RLConfig
	// Game is the run.
	Game *Game
	// Steps are the steps of the run; Total its rewards so far.
	Steps int
	Total RLReward
	// deepest is the deepest floor reached; potential that of the shaping
	// Stairs after the last step.
	deepest   int
	potential float64
	// foods is how many foods earned the reward Food in the run.
	foods int
	// scrolls is how many scrolls earned the reward Scroll in the run.
	scrolls int
	// replay is the replay of the run so far, with Config.Record: its
	// header, the events of its start, its actions (as a replay file).
	replay strings.Builder
}

// RLConfig is what an RLEnv shows and rewards.
type RLConfig struct {
	// View is the side of the square of the floor shown around the
	// player (odd: the player at its center).
	View int
	// Visible shows only what the player knows (the map of the screen):
	// the same channels, the rest of the floor as unknown. Otherwise all
	// of the floor, as it is.
	Visible bool
	// MaxSteps ends a run (truncated) after so many steps; 0 for none.
	MaxSteps int
	// FoodLimit is how many foods picked up a run earn the reward Food.
	FoodLimit int
	// ScrollLimit is how many scrolls for the room (rlRoomScroll) picked
	// up a run earn the reward Scroll.
	ScrollLimit int
	// Record keeps the replay of the run (WriteReplay).
	Record bool
	// Reward weighs the rewards.
	Reward RLReward
}

// RLReward is a reward, by what it is for: a floor reached the first
// time, the course cleared, the run over otherwise (a death, starving);
// Stairs is the shaping by the way to the stairs (rlStairsWay), Food a
// food the player can eat picked up (the first RLConfig.FoodLimit of a
// run: Shougo 2026-12-08, the learners starved never carrying one),
// Scroll a scroll for the room known picked up (the first
// RLConfig.ScrollLimit of a run: Shougo 2026-12-09, the learners that
// wandered on a floor, the way to its stairs through a monster house,
// carried none). As a weight, what each is worth.
type RLReward struct {
	Floor  float64 `json:"floor"`
	Clear  float64 `json:"clear"`
	Death  float64 `json:"death"`
	Stairs float64 `json:"stairs"`
	Food   float64 `json:"food"`
	Scroll float64 `json:"scroll"`
}

// Sum is the reward.
func (r RLReward) Sum() float64 { return r.Floor + r.Clear + r.Death + r.Stairs + r.Food + r.Scroll }

func (r *RLReward) add(o RLReward) {
	r.Floor += o.Floor
	r.Clear += o.Clear
	r.Death += o.Death
	r.Stairs += o.Stairs
	r.Food += o.Food
	r.Scroll += o.Scroll
}

// rlStairsWay is the walk to the stairs that the shaping Stairs counts as
// all of its weight: a step nearer them earns weight/rlStairsWay, a step
// away loses as much (a potential, Ng et al. 1999: going and coming back
// earns nothing, so that it cannot be farmed). Its sum on a floor is what
// the walk from where the player arrived was worth: a floor's begins
// again, not lost on going down. With Visible, the stairs count only
// once seen.
const rlStairsWay = 100.0

// stairsPotential is the potential of the shaping Stairs now: minus the
// walk to the stairs, 0 when they are not known or not reached on foot.
func (e *RLEnv) stairsPotential() float64 {
	g := e.Game
	if e.Config.Reward.Stairs == 0 || g.Over != "" || (e.Config.Visible && !g.IsSeen(g.Stairs)) {
		return 0
	}
	i, ok := g.index(g.Player)
	if !ok {
		return 0
	}
	d := g.distances(g.Stairs, false)[i]
	if d < 0 {
		return 0
	}
	return -e.Config.Reward.Stairs * float64(min(d, rlStairsWay)) / rlStairsWay
}

// DefaultRLConfig is the config of an RLEnv by default.
var DefaultRLConfig = RLConfig{View: 21, MaxSteps: 3000, FoodLimit: 3, ScrollLimit: 3, Reward: RLReward{Floor: 1, Clear: 1, Death: -1}}

// RLActions are the actions of an RLEnv, by number: the steps (as the
// clock goes), an attack (facing the enemy next to the player, if one is:
// as Vim's attack key with the auto-facing), waiting, going down the
// stairs, picking up what is under the player, eating a food carried (the
// one rlFood chooses), putting back an item of a shop not paid for (so
// that a player with no gold can leave: Shougo 2026-12-09, a learner
// starved in a shop, asked to pay at its door), drinking a grass that
// heals the HP (the one RLEnv.heals chooses: Shougo 2026-12-09, the
// first of the items to use, as the spec has it), reading a scroll for
// the room (the one RLEnv.roomScrolls chooses: Shougo 2026-12-09, the
// learners stopped before the monster houses with no answer to them),
// equipping a weapon or a shield stronger than the one equipped (the one
// RLEnv.gear chooses: Shougo 2026-12-10, the learners fought
// bare-handed), a step toward the nearest item the player wants (the one
// RLEnv.wanted accepts: Shougo 2026-12-10, they took 6 to 7% of the
// items lying, and fell bare-handed and hungry; rewards for picking up
// did not change it, the way to the nearest food did a little).
var RLActions = append(append([]string{}, clockwise...), "attack", "wait", "stairs", "pickup", "eat", "put_back", "heal", "read", "equip", "fetch")

const (
	rlAttack = 8 + iota // (after the steps of clockwise)
	rlWait
	rlStairs
	rlPickup
	rlEat
	rlPutBack
	rlHeal
	rlRead
	rlEquip
	rlFetch
)

// RLChannels are the channels of Observe, by number: each a byte by tile.
var RLChannels = []string{
	// known: the tile is shown (all of them without Visible).
	"known",
	// floor: one can walk there; water: a waterway.
	"floor", "water",
	"stairs", "trap",
	// shop: an item of a shop, for sale (Shougo 2026-12-09: the items
	// lying are by their categories below, the player's to take).
	"shop",
	// enemy: the rank of an enemy there (1 to 4, 5 over), enemy_hp its
	// HP, a percent of its max, enemy_asleep whether it sleeps or dozes.
	"enemy", "enemy_hp", "enemy_asleep",
	// friend: an ally, or a shopkeeper at peace.
	"friend",
	// safe: known to have no trap (walked on).
	"safe",
	// food: a food lying there (not the shop's): an item channel did not
	// tell it from the others (Shougo 2026-12-08: the learners starved
	// never carrying one).
	"food",
	// The other items lying there (not the shop's), by their categories
	// (rlCategories), as food: the learners hardly took a grass that
	// heals (Shougo 2026-12-09).
	"weapon", "shield", "bracelet", "arrow", "grass", "scroll", "staff", "pot", "money",
}

// rlCategories are the channels of the items lying, by category.
var rlCategories = map[Category]int{
	CategoryFood: 11, CategoryWeapon: 12, CategoryShield: 13, CategoryBracelet: 14, CategoryArrow: 15,
	CategoryGrass: 16, CategoryScroll: 17, CategoryStaff: 18, CategoryPot: 19, CategoryMoney: 20,
}

// RLStats are the numbers of Stats, by number.
var RLStats = []string{
	"depth", "last_floor", "hp", "max_hp", "level", "strength", "max_strength",
	"fullness", "max_fullness", "attack", "defense", "gold", "carried", "capacity",
	"confused", "blind", "asleep", "slowed", "stuck",
	"stairs_known", "stairs_dx", "stairs_dy", "on_stairs", "item_here",
	// food: the foods carried that the player can eat (rlFoods).
	"food",
	// food_known: a food lies on the floor that the player can walk to
	// (not the shop's; with Visible, one it sees), food_dx and food_dy the
	// way to the nearest of them on foot (0 without one): the grid shows
	// a part of the floor only (Shougo 2026-12-08).
	"food_known", "food_dx", "food_dy",
	// stairs_step_dx and stairs_step_dy: the first step of the way to the
	// stairs on foot, stairs_walk its length (0 when the stairs are not
	// known or not reached on foot): stairs_dx and stairs_dy are as the
	// crow flies, and the learners went to and fro where the way goes
	// round (Shougo 2026-12-09). With Visible, once the stairs are seen,
	// over all the floor, as the shaping Stairs.
	"stairs_step_dx", "stairs_step_dy", "stairs_walk",
	// heals: the grasses carried that heal the HP (RLEnv.heals).
	"heals",
	// heal_known, heal_dx and heal_dy: as food_known, food_dx and
	// food_dy, of a grass that heals the HP (RLEnv.knows): seen by their
	// category, the learners did not take them more, and for the foods
	// the way to the nearest is what did (Shougo 2026-12-09).
	"heal_known", "heal_dx", "heal_dy",
	// scrolls: the scrolls for the room carried (RLEnv.roomScrolls);
	// scroll_known, scroll_dx and scroll_dy: as food_known, food_dx and
	// food_dy, of a scroll for the room (RLEnv.knows).
	"scrolls", "scroll_known", "scroll_dx", "scroll_dy",
	// gear: the weapons and shields carried that are stronger than
	// those equipped (RLEnv.gear).
	"gear",
	// fetch_step_dx and fetch_step_dy: the first step of the way to the
	// nearest item wanted (RLEnv.wanted) on foot, fetch_walk its length (0
	// without one): the action fetch takes that step.
	"fetch_step_dx", "fetch_step_dy", "fetch_walk",
}

// NewRLEnv returns an environment of d (a course of it, or all of it).
func NewRLEnv(d *Dungeon, c RLConfig) (*RLEnv, error) {
	if c.View < 1 || c.View%2 == 0 {
		return nil, fmt.Errorf("rlenv: the view %d is not odd", c.View)
	}
	return &RLEnv{Dungeon: d, Config: c}, nil
}

// Reset starts a run of seed.
func (e *RLEnv) Reset(seed string) {
	e.Game = NewGame(e.Dungeon, seed)
	e.Steps, e.Total, e.deepest, e.foods, e.scrolls = 0, RLReward{}, e.Game.Depth, 0, 0
	e.potential = e.stairsPotential()
	e.replay.Reset()
	events := e.Game.takeEvents()
	if e.Config.Record {
		writeReplayHeader(&e.replay, e.Game, nil)
		writeEvents(&e.replay, e.Game.publicEvents(events))
	}
}

// do does the action of the game (Game.Do), and keeps it in the replay
// with Config.Record. (The events are taken either way: they would pile
// up all the run.)
func (e *RLEnv) do(action string, args ...string) error {
	g := e.Game
	records := g.Records(action)
	if err := g.Do(action, args); err != nil {
		return err
	}
	events := g.takeEvents()
	if e.Config.Record && records {
		// (The play time: a step a tenth of a second, the turns of a
		// replay as it is watched.)
		writeAction(&e.replay, time.Duration(e.Steps)*100*time.Millisecond, action, args, g.publicEvents(events))
	}
	return nil
}

// WriteReplay writes the replay of the run so far (Config.Record), a
// replay file as the game's: goda_rogue#replay() plays it in Vim.
func (e *RLEnv) WriteReplay(w io.Writer) error {
	if !e.Config.Record {
		return fmt.Errorf("rlenv: the run is not recorded")
	}
	_, err := io.WriteString(w, e.replay.String())
	return err
}

// Step plays the action a (of RLActions) and returns its reward, whether
// the run is over (done), and whether it was cut at Config.MaxSteps
// (truncated, not done). A choice the game asks for after it is
// declined: the actions have none.
func (e *RLEnv) Step(a int) (r RLReward, done, truncated bool, err error) {
	g := e.Game
	if g.Over != "" {
		return r, true, false, fmt.Errorf("rlenv: the run is over")
	}
	depth, foods, scrolls := g.Depth, len(rlFoods(g)), len(e.roomScrolls())
	switch {
	case a >= 0 && a < len(clockwise):
		err = e.do("move", clockwise[a])
	case a == rlAttack:
		if err = e.do("turn"); err == nil {
			err = e.do("attack")
		}
	case a == rlWait:
		err = e.do("wait")
	case a == rlStairs:
		err = e.do("stairs")
	case a == rlPickup:
		err = e.do("pickup")
	case a == rlEat:
		err = e.eat()
	case a == rlPutBack:
		err = e.putBack()
	case a == rlHeal:
		if heals := e.heals(); len(heals) > 0 {
			err = e.useCarried(heals[0], commandDrink)
		}
	case a == rlRead:
		if scrolls := e.roomScrolls(); len(scrolls) > 0 {
			err = e.useCarried(scrolls[0], commandRead)
		}
	case a == rlEquip:
		if gear := e.gear(); len(gear) > 0 {
			err = e.useCarried(gear[0], commandEquip)
		}
	case a == rlFetch:
		if step, _, ok := e.fetchStep(); ok {
			err = e.do("move", directionName(step))
		}
	default:
		return r, false, false, fmt.Errorf("rlenv: no action %d", a)
	}
	if err != nil {
		return r, false, false, err
	}
	for i := 0; g.Prompt != nil && g.Over == "" && i < 4; i++ {
		if err := e.do("cancel"); err != nil {
			return r, false, false, err
		}
	}
	e.Steps++
	w := e.Config.Reward
	potential := e.stairsPotential()
	if g.Depth == depth && g.Over == "" {
		r.Stairs = potential - e.potential
	}
	e.potential = potential
	if n := len(rlFoods(g)) - foods; n > 0 && w.Food != 0 {
		// (Picked up, on foot or by stepping there.)
		n = min(n, max(e.Config.FoodLimit-e.foods, 0))
		r.Food = w.Food * float64(n)
		e.foods += n
	}
	if n := len(e.roomScrolls()) - scrolls; n > 0 && w.Scroll != 0 {
		n = min(n, max(e.Config.ScrollLimit-e.scrolls, 0))
		r.Scroll = w.Scroll * float64(n)
		e.scrolls += n
	}
	if g.Depth > e.deepest {
		r.Floor = w.Floor * float64(g.Depth-e.deepest)
		e.deepest = g.Depth
	}
	if g.Over != "" {
		done = true
		if g.Cleared {
			r.Clear = w.Clear
		} else {
			r.Death = w.Death
		}
	}
	truncated = !done && e.Config.MaxSteps > 0 && e.Steps >= e.Config.MaxSteps
	e.Total.add(r)
	return r, done, truncated, nil
}

// Deepest is the deepest floor of the run.
func (e *RLEnv) Deepest() int { return e.deepest }

// Mask says which actions of RLActions do something now (a bit for each),
// so that a learner does not spend its steps on those that take no turn
// (Shougo 2026-12-08: without it, three actions of four did nothing):
// a step where the player can step, not into a monster but an ally (into
// one, it says it is there; into a shopkeeper, it talks); an attack with
// an enemy next to the player (as the attack faces one: an attack into
// the air takes a turn for nothing); going down where the stairs are;
// picking up where an item lies, not one of a shop (Shougo 2026-12-09:
// with no action to pay, the learners took the shop's items and put them
// back again and again, and starved in the shop, 9 runs of 100 in the
// cave); eating with a food; putting back with an item of a shop not
// paid for and nothing under the player; healing
// with a grass that heals; reading with a scroll for the room; eating,
// healing and reading not with the mouth sealed (it says so, no turn: a
// learner tried 185 times); waiting always.
//
// The monsters are as they are, seen or not: right with all the floor
// shown, not with Visible, where a step into an invisible monster or an
// attack into the air where one may be means something (Shougo
// 2026-12-09): to be weighed again with it.
func (e *RLEnv) Mask() uint32 {
	g := e.Game
	var m uint32
	for i, name := range clockwise {
		d := Directions[name]
		if !g.canStep(d) {
			continue
		}
		if o := g.MonsterAt(g.Player.Add(d)); o != nil && !o.Ally {
			continue
		}
		m |= 1 << i
	}
	m |= 1 << rlWait
	if rlEnemyNext(g) {
		m |= 1 << rlAttack
	}
	if g.Player == g.Stairs {
		m |= 1 << rlStairs
	}
	if it, ok := g.ItemAt(g.Player); ok && !it.ForSale {
		m |= 1 << rlPickup
	}
	// (Sealed, the mouth can neither eat nor drink: no turn.)
	if len(rlFoods(g)) > 0 && !g.Sealed {
		m |= 1 << rlEat
	}
	if rlUnpaid(g) != nil && g.foot() == nil {
		m |= 1 << rlPutBack
	}
	if len(e.heals()) > 0 && !g.Sealed {
		m |= 1 << rlHeal
	}
	if len(e.roomScrolls()) > 0 && !g.Sealed {
		m |= 1 << rlRead
	}
	if len(e.gear()) > 0 {
		m |= 1 << rlEquip
	}
	if _, _, ok := e.fetchStep(); ok {
		m |= 1 << rlFetch
	}
	if g.Webbed > 0 {
		// (In a web it only walks: no turn otherwise.)
		m &^= 1<<rlAttack | 1<<rlEat | 1<<rlPutBack | 1<<rlHeal | 1<<rlRead | 1<<rlEquip
	}
	return m
}

// rlEnemyNext says whether an enemy is next to the player, one the attack
// faces (faceEnemy).
func rlEnemyNext(g *Game) bool {
	for _, d := range Directions {
		if m := g.MonsterAt(g.Player.Add(d)); m != nil && m.hostile() && g.clearFrom(g.Player, d) {
			return true
		}
	}
	return false
}

// heals are the grasses carried that heal the HP, known to (the
// player's own, e.knows): the least healing first (Shougo 2026-12-09:
// the cheapest answer first, the law of the value of the deck).
func (e *RLEnv) heals() []*Item {
	g := e.Game
	var heals []*Item
	for _, it := range g.Inventory {
		if it.Def.Category == CategoryGrass && it.Def.Effect == EffectHeal && !it.ForSale && e.knows(it.Def) {
			heals = append(heals, it)
		}
	}
	slices.SortStableFunc(heals, func(a, b *Item) int { return a.Def.Strength - b.Def.Strength })
	return heals
}

// rlHolding are the effects of the bolts that hold an enemy back, which
// a scroll has on the enemies of the room.
var rlHolding = []MagicEffect{MagicWarp, MagicConfuse, MagicSlow, MagicSleep, MagicSeal, MagicHalf, MagicQuarter,
	MagicLevel1, MagicLevel3, MagicBlind, MagicBind, MagicPoison, MagicDrain, MagicWhiff}

// rlRoomScroll says whether def is a scroll for the room: one that works
// on the enemies of the room (斬撃, 全滅, and the bolts that hold an enemy
// back, as the bots count them: botitems.go).
func rlRoomScroll(def *ItemDef) bool {
	if def.Category != CategoryScroll {
		return false
	}
	return def.Effect == EffectWipe || def.Effect == EffectSlash || slices.Contains(rlHolding, MagicEffect(def.Effect))
}

// roomScrolls are the scrolls for the room carried, known to (the
// player's own, e.knows): the cheapest first (the law of the value of
// the deck, as heals).
func (e *RLEnv) roomScrolls() []*Item {
	var scrolls []*Item
	for _, it := range e.Game.Inventory {
		if rlRoomScroll(it.Def) && !it.ForSale && e.knows(it.Def) {
			scrolls = append(scrolls, it)
		}
	}
	slices.SortStableFunc(scrolls, func(a, b *Item) int { return a.Def.Price - b.Def.Price })
	return scrolls
}

// gear are the weapons and shields carried (the player's own) that are
// stronger than the one of their kind equipped, the weapons first: the
// learners had no action to equip, and all those killed by monsters
// fought bare-handed (Shougo 2026-12-10). Not where the one equipped is
// cursed (it does not come off), nor one known to be cursed (with all
// the floor shown, any cursed one): it would stick. The strength is the
// one the player knows: with Visible, the upgrade value once known.
func (e *RLEnv) gear() []*Item {
	g := e.Game
	strength := func(it *Item) int {
		if it == nil {
			return -1
		}
		return e.strength(it)
	}
	cursed := func(it *Item) bool { return it.Cursed && (!e.Config.Visible || it.CurseTold) }
	var gear []*Item
	for _, c := range []Category{CategoryWeapon, CategoryShield} {
		worn := g.equipped(c)
		if worn != nil && worn.Cursed {
			continue
		}
		var best *Item
		for _, it := range g.Inventory {
			if it.Def.Category == c && !it.Equipped && !it.ForSale && !cursed(it) &&
				strength(it) > strength(worn) && strength(it) > strength(best) {
				best = it
			}
		}
		if best != nil {
			gear = append(gear, best)
		}
	}
	return gear
}

// strength is the strength of a weapon or a shield as the player knows
// it: with Visible, the upgrade value once known.
func (e *RLEnv) strength(it *Item) int {
	if !e.Config.Visible || it.Known {
		return it.Strength()
	}
	return max(it.Def.Strength+it.RelicBonus, 0)
}

// knows tells whether the kind of an item is known to the learner: all
// of them with all the floor shown (Shougo 2026-12-09: in the cave the
// grasses that heal are not identified at first, and nothing taught the
// learners to identify them; with all the floor shown, what the grasses
// are is shown too), the identified ones with Visible.
func (e *RLEnv) knows(def *ItemDef) bool {
	return !e.Config.Visible || e.Game.identified[def.ID]
}

// rlUnpaid returns the first item of a shop carried, not paid for, or
// nil.
func rlUnpaid(g *Game) *Item {
	for _, it := range g.Inventory {
		if it.ForSale {
			return it
		}
	}
	return nil
}

// rlFoods are the foods carried the player can eat: its own (not the
// shop's), with no curse known on them; the rotten last (keepOnigiri, as
// the bots).
func rlFoods(g *Game) []*Item {
	var foods []*Item
	for _, it := range g.Inventory {
		if it.Def.Category == CategoryFood && !it.ForSale && !spoiled(it) {
			foods = append(foods, it)
		}
	}
	return keepOnigiri(foods)
}

// eat eats the first of rlFoods as the player does, so that a replay has
// it: the inventory, the food, 食べる (nothing without one).
func (e *RLEnv) eat() error {
	foods := rlFoods(e.Game)
	if len(foods) == 0 {
		return nil
	}
	return e.useCarried(foods[0], commandEat)
}

// putBack puts the first item of a shop not paid for down, as the player
// does (nothing without one).
func (e *RLEnv) putBack() error {
	it := rlUnpaid(e.Game)
	if it == nil {
		return nil
	}
	return e.useCarried(it, commandDrop)
}

// useCarried does command with it, carried, as the player does: the
// inventory, it, command.
func (e *RLEnv) useCarried(it *Item, command string) error {
	g := e.Game
	if err := e.do("inventory"); err != nil || g.Prompt == nil {
		return err
	}
	i := slices.Index(g.Prompt.items, slices.Index(g.Inventory, it))
	if i < 0 {
		return e.do("cancel")
	}
	if err := e.do("choose", fmt.Sprint(i)); err != nil || g.Prompt == nil {
		return err
	}
	if i = slices.Index(g.Prompt.Choices, command); i < 0 {
		return e.do("cancel")
	}
	return e.do("choose", fmt.Sprint(i))
}

// Observe appends to buf the floor around the player: RLChannels by
// rows by columns, View by View, a byte each. Off the floor is unknown
// (0 in every channel).
func (e *RLEnv) Observe(buf []byte) []byte {
	g, v := e.Game, e.Config.View
	n := v * v
	start := len(buf)
	buf = append(buf, make([]byte, len(RLChannels)*n)...)
	obs := buf[start:]
	x0, y0 := g.Player.X-v/2, g.Player.Y-v/2
	// at is the index of p in a channel, or -1 out of the view or off the
	// floor or (Visible) not known.
	at := func(p Point) int {
		x, y := p.X-x0, p.Y-y0
		if x < 0 || y < 0 || x >= v || y >= v {
			return -1
		}
		if obs[y*v+x] == 0 {
			return -1
		}
		return y*v + x
	}
	for y := range v {
		for x := range v {
			p := Point{x0 + x, y0 + y}
			i := y*v + x
			if _, ok := g.index(p); !ok {
				continue
			}
			if e.Config.Visible && !g.IsSeen(p) && !g.senses(p) && p != g.Player {
				if !g.Knows(p) {
					continue
				}
				// (The terrain only: not marked seen, so nothing on it is.)
			} else {
				obs[i] = 1
			}
			switch t := g.Level.At(p); {
			case t.Walkable():
				obs[n+i] = 1
			case t == TileWater:
				obs[2*n+i] = 1
			}
			if g.IsSafe(p) {
				obs[10*n+i] = 1
			}
		}
	}
	vis := e.Config.Visible
	if i := at(g.Stairs); i >= 0 {
		obs[3*n+i] = 1
	}
	if vis {
		for _, d := range g.Decoys {
			if i := at(d.Pos); i >= 0 {
				obs[3*n+i] = 1
			}
		}
	}
	for _, t := range g.Traps {
		if i := at(t.Pos); i >= 0 && (!vis || t.Found) {
			obs[4*n+i] = 1
		}
	}
	for _, it := range g.Items {
		i := at(it.Pos)
		if i < 0 || (vis && !g.itemShown(it.Pos)) {
			continue
		}
		if it.ForSale {
			obs[5*n+i] = 1
		} else if c, ok := rlCategories[it.Def.Category]; ok {
			obs[c*n+i] = 1
		}
	}
	for _, m := range g.Monsters {
		i := at(m.Pos)
		if i < 0 || (vis && (g.hidden(m) || !(m.Ally || g.Visible(m.Pos) || g.sensesMonster(m.Pos)))) {
			continue
		}
		switch {
		case m.Ally || (m.Keeper && !m.Angry):
			obs[9*n+i] = 1
		case vis && g.onlySensed(m):
			// (A presence: not even its rank.)
			obs[6*n+i] = 1
		default:
			obs[6*n+i] = byte(min(m.Rank+min(m.Over, 1), 5))
			obs[7*n+i] = byte(100 * max(m.HP, 0) / max(m.MaxHP, 1))
			if m.Dozing || m.Asleep > 0 {
				obs[8*n+i] = 1
			}
		}
	}
	return buf
}

// Stats appends RLStats to buf.
func (e *RLEnv) Stats(buf []float64) []float64 {
	g := e.Game
	flag := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}
	known := !e.Config.Visible || g.IsSeen(g.Stairs)
	var dx, dy float64
	if known {
		dx, dy = float64(g.Stairs.X-g.Player.X), float64(g.Stairs.Y-g.Player.Y)
	}
	_, here := g.ItemAt(g.Player)
	food := e.nearest(func(it *Item) bool { return it.Def.Category == CategoryFood })
	var fdx, fdy float64
	if food != nil {
		fdx, fdy = float64(food.Pos.X-g.Player.X), float64(food.Pos.Y-g.Player.Y)
	}
	buf = append(buf,
		float64(g.Depth), float64(e.Dungeon.Floors), float64(g.HP), float64(g.MaxHP), float64(g.PlayerLevel),
		float64(g.Strength), float64(g.MaxStrength), float64(g.Fullness), float64(g.MaxFullness),
		float64(g.Attack()), float64(g.Defense()), float64(g.Gold), float64(len(g.Inventory)), float64(g.Dungeon.Rules.Capacity),
		float64(g.Confused), float64(g.Blind), float64(g.Asleep), float64(g.Slowed), float64(g.Stuck),
		flag(known), dx, dy, flag(g.Player == g.Stairs), flag(here),
		float64(len(rlFoods(g))),
		flag(food != nil), fdx, fdy,
	)
	step, walk := e.stairsStep(known)
	buf = append(buf, float64(step.X), float64(step.Y), float64(walk), float64(len(e.heals())))
	heal := e.nearest(func(it *Item) bool {
		return it.Def.Category == CategoryGrass && it.Def.Effect == EffectHeal && e.knows(it.Def)
	})
	var hdx, hdy float64
	if heal != nil {
		hdx, hdy = float64(heal.Pos.X-g.Player.X), float64(heal.Pos.Y-g.Player.Y)
	}
	buf = append(buf, flag(heal != nil), hdx, hdy, float64(len(e.roomScrolls())))
	scroll := e.nearest(func(it *Item) bool { return rlRoomScroll(it.Def) && e.knows(it.Def) })
	var sdx, sdy float64
	if scroll != nil {
		sdx, sdy = float64(scroll.Pos.X-g.Player.X), float64(scroll.Pos.Y-g.Player.Y)
	}
	fstep, fwalk, _ := e.fetchStep()
	return append(buf, flag(scroll != nil), sdx, sdy, float64(len(e.gear())),
		float64(fstep.X), float64(fstep.Y), float64(fwalk))
}

// stairsStep returns the first step of the way to the stairs on foot,
// and its length; none when the stairs are not known (known) or not
// reached. A step the player can take first (not into a monster), in
// the order of clockwise.
func (e *RLEnv) stairsStep(known bool) (Point, int) {
	if !known {
		return Point{}, 0
	}
	return e.stepToward(e.Game.Stairs)
}

// stepToward returns the first step of the way to to on foot (one the
// player can take, if one is), and its length; none when to is not
// reached on foot, or is where the player is.
func (e *RLEnv) stepToward(to Point) (Point, int) {
	g := e.Game
	i, ok := g.index(g.Player)
	if !ok {
		return Point{}, 0
	}
	dist := g.distances(to, false)
	d := dist[i]
	if d <= 0 {
		return Point{}, 0
	}
	var blocked Point
	for _, name := range clockwise {
		step := Directions[name]
		j, ok := g.index(g.Player.Add(step))
		if !ok || dist[j] != d-1 {
			continue
		}
		if g.canStep(step) {
			return step, d
		}
		if blocked == (Point{}) {
			blocked = step
		}
	}
	return blocked, d
}

// wanted says whether the player wants the item lying it: a food, a
// grass that heals the HP or a scroll for the room (known to, e.knows), a
// weapon or a shield stronger than the strongest of its kind carried (as
// RLEnv.gear counts them, not one known to be cursed). Nothing with the
// inventory full.
func (e *RLEnv) wanted(it *Item) bool {
	g := e.Game
	if len(g.Inventory) >= g.Dungeon.Rules.Capacity {
		return false
	}
	switch c := it.Def.Category; {
	case c == CategoryFood:
		return true
	case c == CategoryGrass && it.Def.Effect == EffectHeal, rlRoomScroll(it.Def):
		return e.knows(it.Def)
	case c == CategoryWeapon || c == CategoryShield:
		if it.Cursed && (!e.Config.Visible || it.CurseTold) {
			return false
		}
		best := -1
		for _, held := range g.Inventory {
			if held.Def.Category == c && !held.ForSale {
				best = max(best, e.strength(held))
			}
		}
		return e.strength(it) > best
	}
	return false
}

// fetchStep returns the first step of the way to the nearest item wanted
// (RLEnv.wanted) on foot, and its length; ok says whether there is one
// the player can take (not into an enemy).
func (e *RLEnv) fetchStep() (step Point, walk int, ok bool) {
	it := e.nearest(e.wanted)
	if it == nil {
		return Point{}, 0, false
	}
	step, walk = e.stepToward(it.Pos)
	return step, walk, walk > 0 && e.Game.canStep(step) && e.Game.MonsterAt(e.Game.Player.Add(step)) == nil
}

// nearest returns the item lying nearest to the player on foot that want
// accepts (not the shop's; with Visible, one shown), or nil.
func (e *RLEnv) nearest(want func(*Item) bool) *Item {
	g := e.Game
	i, ok := g.index(g.Player)
	if !ok {
		return nil
	}
	var best *Item
	bestD := 0
	for _, it := range g.Items {
		if it.ForSale || !want(it) {
			continue
		}
		if e.Config.Visible && (!g.IsSeen(it.Pos) || !g.itemShown(it.Pos)) && !g.sensesItem(it.Pos) {
			continue
		}
		d := g.distances(it.Pos, false)[i]
		if d < 0 || (best != nil && d >= bestD) {
			continue
		}
		best, bestD = it, d
	}
	return best
}

// RLRandom returns a random action of those m allows (RLEnv.Mask), by
// rng: the player to measure the others against.
func RLRandom(rng *rand.Rand, m uint32) int {
	var can [32]int
	n := 0
	for a := range RLActions {
		if m&(1<<a) != 0 {
			can[n] = a
			n++
		}
	}
	return can[rng.IntN(n)]
}
