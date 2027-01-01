package rogue

// A run played by a bot to its end (PlayBot), and what it counts.

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// BotRun is what a bot did in a run, for cmd/analyze.
type BotRun struct {
	// Position is how much of the replay (bytes of Bot.Replay) leads to
	// the moment the run was lost, for a run killed by a monster or a
	// trap: the first danger the bot answered (危険に答える) on the floor
	// of its death, within positionTurns of the end, else positionLead
	// turns before it (deathPosition). 0 for none.
	Position int
	Seed     string
	Style    BotStyle
	Cleared  bool
	// Over is how the run ended ("" if the bot gave up: too many
	// actions); Cause its kind: monster, trap, hunger, wind, cleared,
	// unfinished.
	Over, Cause string
	Depth       int
	Turns       int
	Level       int
	Actions     int
	// Floors are the floors reached, in order: the turn and the HP on
	// arriving.
	Floors []BotFloor
	// Unfair says the death was unfair: from full HP in one action, or
	// within unfairTurns of arriving on the floor.
	Unfair bool
	// Picked and Used count the items picked up and used, by category;
	// Kills the monsters killed, Damage the damage taken.
	Picked, Used map[Category]int
	Kills        int
	Damage       int
	// Left counts the items carried at the end, by category.
	Left map[Category]int
	// Heals counts the heals used: healing grasses drunk, and items put
	// in a pot of healing; HealsLeft those left at the end (the grasses,
	// and the room left in pots of healing).
	Heals, HealsLeft int
	// Merges are the pots of synthesis the bot broke merging (合成する),
	// Feeds the items it threw at a monster of synthesis; EndPot is the
	// pot of synthesis it carried at the end (PotNone, PotUnknown: not
	// known to be one, PotKnown), and EndMaterials the weapons and
	// shields not worn (Shougo 2026-12-11: does the bot not merge for
	// want of pots and materials, or by what it does?).
	Merges, Feeds int
	// PotSteps are the actions of the rule 壺を使う (botpots.go), Clouds
	// the pots of 眠り and 煙 thrown, Pits those of 底抜け, PitFalls those
	// the player fell through; Stores the actions keeping an item in a pot
	// as in a bag, Unstores those breaking a pot for the food in it.
	PotSteps, Clouds, Pits, PitFalls int
	Stores, Unstores                 int
	EndPot, EndMaterials             int
	// Risk is the chance of dying the bot reckoned at its last choice,
	// of the fight with the enemies that can attack the player (0 with
	// none: a death by surprise); FightRisk at the first choice of that
	// fight.
	Risk, FightRisk float64
	// Hands are the fights with a danger, with Bot.Hands (bot_hands.go).
	Hands []HandFight
	// EndHand is the cards carried at the end (handCards), EndPotHeals
	// the room left in the pots of healing then, and EndBracelets the
	// kinds of the bracelets worn (Shougo 2026-12-13, the audit of the
	// design: what the hand lacked at death).
	EndHand      []DeckCard
	EndPotHeals  int
	EndBracelets []string
	// EndEmpty are the kinds of the staffs carried at the end that are
	// empty, known or not (their cards in EndHand count a use or more
	// still): the audit asks what the hand held, not what the bot knew.
	EndEmpty []string
	// EndFed is the player's fullness at the end.
	EndFed int
	// UseTurns are the turns the player used an item on (the events
	// "use"), in order.
	UseTurns []int
}

// BotSnap is the player at a moment of a floor: what a hand is scored
// with (DeckHand), and the turn.
type BotSnap struct {
	Turn, Level, MaxHP, Attack, Defense int
	Hand                                []DeckCard
	Regen                               float64
}

// snapEvery is how many turns apart the bots' runs note the player on a
// floor (BotFloor.Mid).
const snapEvery = 20

// snap is the player of g now, its hand by b.
func (b *Bot) snap(g *Game) BotSnap {
	return BotSnap{Turn: g.Turn, Level: g.PlayerLevel, MaxHP: g.MaxHP, Attack: g.Attack(), Defense: g.Defense(), Hand: b.handCards(g), Regen: g.regenRate()}
}

// BotFloor is a floor of a bot's run: on arriving (the turn, HP, level,
// attack and defense), and the items picked up and used on it, by
// category.
type BotFloor struct {
	Depth, Turn, HP, MaxHP int
	Level, Attack, Defense int
	Picked, Used           map[Category]int
	// Hand is the cards carried on arriving, with Bot.Hands (deck.go),
	// and Regen the HP coming back a turn then (Game.regenRate).
	Hand  []DeckCard
	Regen float64
	// DefenseK is the rules' (DeckHand.DefenseK); Shield the upgrade value
	// of the shield worn on arriving (noShield for none).
	DefenseK, Shield int
	// BigHouse says it is one big room that is a monster house; on it,
	// the careful bot read RoomReads scrolls for the whole room and took
	// Detours steps round the monsters asleep (leaveBigHouse).
	BigHouse           bool
	RoomReads, Detours int
	// Strength is the player's on arriving, and Weaker the attack with
	// 1 and 3 less of it (Shougo 2026-12-07: the score of the deck with
	// them tells what a monster lowering it takes away).
	Strength int
	Weaker   [2]int
	// Trades are how many times the bot traded an item carried for one
	// on the floor (the rule 入れ替える). Left are the items it saw on
	// leaving and did not take, by category (not of a shop, nor money);
	// LeftFull says its inventory was full then, Fullness its fullness
	// (Shougo 2026-12-07: does it take the items on the first floors?).
	Trades   int
	Swaps    []Trade
	Probes   []PotProbe
	Left     map[Category]int
	LeftFull bool
	Fullness int
	// Weapon and Armor are the weapon and the shield worn on arriving
	// (ID "" for none); Fed the fullness then, and Food and FoodFull the
	// food carried, in pots too: how many, and the fullness they bring
	// back (Shougo 2026-12-11: the curves of a run by floor, analyze
	// -curve).
	// SynthPot is the pot of synthesis carried on arriving (PotNone...).
	// LeftSealed are the weapons and shields with an ability or seals it
	// saw on leaving and did not take, LeftSynth the pots of synthesis
	// (LeftSynthUnknown those of them the player did not know to be).
	SynthPot int
	// Pots are the pots carried on arriving, and Carried the items
	// (Shougo 2026-12-11: what do the pots not known cost? their room).
	Pots, Carried                           int
	LeftSealed, LeftSynth, LeftSynthUnknown int
	Weapon, Armor                           GearWorn
	Fed                                     int
	// MaxStrength is the player's max strength then, as the status line
	// shows it (the bracelet, curses and the like counted as in Strength).
	MaxStrength    int
	Food, FoodFull int
	// Kills are the monsters killed on the floor. Mid is the player at
	// about half the turns spent on it (the note of every snapEvery turns
	// nearest), nil on the last floor (Shougo 2026-12-13: does the deck
	// grow while the player stays, not going deeper?). Worn are, by kind,
	// the turns a bracelet was worn on it, Fired the times it had its
	// effect, and Had those that had it on the floor (as they crack:
	// wearAndTear).
	Kills int
	// Taken is the damage the player took on the floor, and LowHP its
	// lowest HP there (analyze -floors: a run by floor against the bots').
	Taken, LowHP int
	Mid          *BotSnap
	Worn         map[string]int
	Fired        map[string]int
	Had          map[string]bool
}

// GearWorn is a weapon or a shield worn: its kind, the strength of its
// kind, its upgrade value and the bonus of a relic; Added the abilities
// of 攻撃 (a weapon) or 防御 (a shield) on it, innate and seals; Seals
// how many it has (the innate one counted), and Slots its slots.
type GearWorn struct {
	ID                   string
	Base, Upgrade, Relic int
	Added, Seals, Slots  int
}

// gearWorn returns the item of the category c g's player wears.
func gearWorn(g *Game, c Category) GearWorn {
	it := g.equipped(c)
	if it == nil {
		return GearWorn{}
	}
	w := GearWorn{ID: it.Def.ID, Base: it.Def.Strength, Upgrade: it.Upgrade, Relic: it.RelicBonus, Seals: len(it.Seals), Slots: it.slots()}
	e := SealAttack
	if c == CategoryShield {
		e = SealDefense
	}
	if g.Dungeon.SealOn(it.Def.Seal, c) != nil {
		w.Seals++
	}
	w.Added = g.itemAdded(it, e)
	return w
}

// Trade is what the bot gave for what, trading an item carried for one
// on the floor (the rule 入れ替える; Shougo 2026-12-07: what does it
// swap?): the names of their kinds, "?" after one the player does not
// know, and their categories; Food the food carried then, and Fullness
// the player's fullness.
type Trade struct {
	Gave, Took       string
	GaveCat, TookCat Category
	Food, Fullness   int
}

// PotProbe is a pot the bot tried (probePot): How it chose what went in
// (the item of no use under it, one carried, money, an arrow, or for
// healing), the kinds of that and of the pot, and the chance, as the bot
// saw it, that the pot was of healing (healChance).
type PotProbe struct {
	How, Fuel, Pot string
	Heal           float64
}

// newBotFloor returns the floor g is on, as the player arrives.
func newBotFloor(g *Game) BotFloor {
	return BotFloor{
		Depth: g.Depth, Turn: g.Turn, HP: g.HP, MaxHP: g.MaxHP, LowHP: g.HP,
		Level: g.PlayerLevel, Attack: g.Attack(), Defense: g.Defense(),
		Picked: map[Category]int{}, Used: map[Category]int{},
		Shield: shieldUpgrade(g),
		Worn:   map[string]int{}, Fired: map[string]int{}, Had: map[string]bool{},
	}
}

// What pot of synthesis the player carries (BotFloor.SynthPot,
// BotRun.EndPot): none, one not known to be (the kind not identified),
// one known.
const (
	PotNone = iota
	PotUnknown
	PotKnown
)

// synthPotHeld is the pot of synthesis g's player carries (PotNone...).
func synthPotHeld(g *Game) int {
	held := PotNone
	for _, it := range g.Inventory {
		if it.ForSale || it.Def.Category != CategoryPot || it.Def.Effect != EffectSynthesis {
			continue
		}
		if !g.identified[it.Def.ID] {
			held = max(held, PotUnknown)
			continue
		}
		held = PotKnown
	}
	return held
}

// sealedGear says whether it is a weapon or a shield with an ability
// born with or seals: a material that brings seals to a merge.
func sealedGear(it *Item) bool {
	c := it.Def.Category
	return (c == CategoryWeapon || c == CategoryShield) && (it.Def.Seal != "" || len(it.Seals) > 0)
}

// noShield is BotFloor.Shield with no shield worn.
const noShield = -100

// shieldUpgrade is the upgrade value of the shield the player wears, or
// noShield.
func shieldUpgrade(g *Game) int {
	if s := g.equipped(CategoryShield); s != nil {
		return s.Upgrade
	}
	return noShield
}

// arriving is the floor g is on, as the player arrives, with the hand
// carried for Bot.Hands.
func (b *Bot) arriving(g *Game) BotFloor {
	f := newBotFloor(g)
	f.BigHouse = g.House >= 0 && g.Level.big()
	s := g.CurrentStrength()
	f.Strength, f.Weaker = s, [2]int{g.attackWith(s - 1), g.attackWith(s - 3)}
	// (The hand always: analyze -curve scores it.)
	f.Hand, f.Regen, f.DefenseK = b.handCards(g), g.regenRate(), g.Dungeon.Rules.DefenseK
	f.MaxStrength = g.MaxStrength + s - g.Strength
	f.SynthPot = synthPotHeld(g)
	for _, it := range g.Inventory {
		if !it.ForSale {
			f.Carried++
			if it.Def.Category == CategoryPot {
				f.Pots++
			}
		}
	}
	f.Weapon, f.Armor, f.Fed = gearWorn(g, CategoryWeapon), gearWorn(g, CategoryShield), g.Fullness
	// (In pots too: the bots keep food in a pot of keeping, bank.)
	eachItem(g.Inventory, func(it *Item) {
		if !it.ForSale && it.Def.Category == CategoryFood {
			f.Food++
			f.FoodFull += it.Def.Strength
		}
	})
	return f
}

// unfairTurns are the turns after arriving on a floor in which a death
// is unfair.
const unfairTurns = 10

// RunSeed returns the seed of the run i of the runs of the prefix seed:
// the prefix, and digits that have nothing in common from a run to the
// next. Seeds alike ("analyze0", "analyze1", ...) make runs alike: the
// share of clears of 300 such runs moved by 5 points from a prefix to
// another, twice what chance alone gives.
func RunSeed(seed string, i int) string {
	sum := sha256.Sum256(fmt.Append(nil, seed, "\x00", i))
	return fmt.Sprintf("%s-%x", seed, sum[:8])
}

// PlayBot plays a run of d with seed by b, up to maxActions actions.
func PlayBot(d *Dungeon, seed string, b *Bot, maxActions int) (BotRun, error) {
	g := b.newGame(d, seed)
	g.fired = map[string]int{}
	r := BotRun{Seed: seed, Style: b.Style, Picked: map[Category]int{}, Used: map[Category]int{}}
	if b.Replay != nil {
		b.Replay.Reset()
		writeReplayHeader(b.Replay, g, nil)
		writeEvents(b.Replay, g.publicEvents(g.takeEvents()))
	}
	r.Floors = append(r.Floors, b.arriving(g))
	// The notes of the player on the floor, every snapEvery turns (Mid).
	snaps := []BotSnap{b.snap(g)}
	// The moments of the floor (where the replay stands before each
	// thing done), and the first danger answered on it, for Position.
	var marks []positionMark
	danger := -1
	for r.Actions < maxActions && g.Over == "" {
		hp, depth, pots, turn := g.HP, g.Depth, potHeals(g), g.Turn
		if b.Replay != nil && g.Prompt == nil {
			marks = append(marks, positionMark{g.Turn, b.Replay.Len()})
		}
		worn := g.bracelets()
		fired := maps.Clone(g.fired)
		for _, it := range worn {
			if it.used {
				r.Floors[len(r.Floors)-1].Had[it.Def.ID] = true
			}
		}
		items, seen, full, fullness := g.Items, g.Seen, len(g.Inventory) >= g.Dungeon.Rules.Capacity, g.Fullness
		w, h := g.Level.W, g.Level.H
		b.potProbed, b.traded = nil, nil
		synths, clouds, pits := synthPots(g), carriedPots(g, cloudPot), carriedPots(g, pitPot)
		action, args := b.Next(g)
		if b.rule == "危険に答える" && danger < 0 && len(marks) > 0 && g.Prompt == nil {
			danger = len(marks) - 1
		}
		r.noteDecided(b)
		records := g.Records(action)
		if err := g.Do(action, args); err != nil {
			return r, fmt.Errorf("%s %s: action %d %s %v: %w", d.ID, seed, r.Actions, action, args, err)
		}
		events := g.takeEvents()
		if b.Replay != nil && records {
			// (The play time: an action a tenth of a second.)
			writeAction(b.Replay, time.Duration(r.Actions)*100*time.Millisecond, action, args, g.publicEvents(events))
		}
		r.Actions++
		r.noteDone(b, synthPots(g) < synths)
		if carriedPots(g, cloudPot) < clouds {
			r.Clouds++
		}
		if carriedPots(g, pitPot) < pits {
			r.Pits++
			if g.Depth > depth {
				r.PitFalls++
			}
		}
		b.noteLost(g)
		r.count(d, events)
		if fl := &r.Floors[len(r.Floors)-1]; g.Depth == depth {
			fl.LowHP = min(fl.LowHP, g.HP)
		}
		if potHeals(g) < pots {
			r.Heals++
		}
		if g.Depth != depth {
			fl := &r.Floors[len(r.Floors)-1]
			fl.LeftFull, fl.Fullness = full, fullness
			fl.noteLeft(g, items, func(p Point) bool {
				return p.X >= 0 && p.Y >= 0 && p.X < w && p.Y < h && seen[p.Y*w+p.X]
			})
		}
		fl := &r.Floors[len(r.Floors)-1]
		for _, it := range worn {
			fl.Worn[it.Def.ID] += g.Turn - turn
		}
		for id, n := range g.fired {
			if n > fired[id] {
				fl.Fired[id] += n - fired[id]
			}
		}
		if g.Depth != depth {
			marks, danger = marks[:0], -1
		}
		if g.Depth != depth && g.Over == "" {
			// The note nearest half the turns on the floor left.
			mid := (fl.Turn + g.Turn) / 2
			best := slices.MinFunc(snaps, func(x, y BotSnap) int { return abs(x.Turn-mid) - abs(y.Turn-mid) })
			fl.Mid = &best
			b.upgradeGear(g)
			r.Floors = append(r.Floors, b.arriving(g))
			snaps = append(snaps[:0], b.snap(g))
		} else if g.Over == "" && g.Turn >= snaps[len(snaps)-1].Turn+snapEvery {
			snaps = append(snaps, b.snap(g))
		}
		if g.Over != "" && !g.Cleared && (cause(g) == "monster" || cause(g) == "trap") {
			arrived := r.Floors[len(r.Floors)-1].Turn
			r.Unfair = hp == g.MaxHP || g.Turn-arrived <= unfairTurns
		}
	}
	r.Cleared, r.Over, r.Depth, r.Turns, r.Level = g.Cleared, g.Over, g.Depth, g.Turn, g.PlayerLevel
	r.Cause = cause(g)
	if r.Cause == "monster" || r.Cause == "trap" {
		r.Position = deathPosition(marks, danger, g.Turn)
	}
	r.Risk, r.FightRisk = b.lastRisk, b.fightRisk
	r.Hands = b.hands
	// The run ended in its last fight if killed a few turns after.
	if n := len(r.Hands); n > 0 && r.Cause == "monster" && g.Turn-r.Hands[n-1].last <= 3 {
		r.Hands[n-1].Died = true
	}
	r.noteHeld(g, b)
	return r, nil
}

// noteDecided notes on its floor what the bot is about to do.
func (r *BotRun) noteDecided(b *Bot) {
	fl := &r.Floors[len(r.Floors)-1]
	switch b.rule {
	case "壺を試す":
		if b.potProbed != nil {
			fl.Probes = append(fl.Probes, *b.potProbed)
		}
	case "入れ替える":
		if b.traded != nil {
			fl.Swaps = append(fl.Swaps, *b.traded)
		}
		if b.tradeOn != r.Actions {
			fl.Trades++
		}
		b.tradeOn = r.Actions + 1
	}
}

// noteDone counts what the bot did; merged says that it used up a pot of
// synthesis.
func (r *BotRun) noteDone(b *Bot, merged bool) {
	switch b.rule {
	case "合成する":
		if merged {
			r.Merges++
		}
	case "合成の敵に投げる":
		r.Feeds++
	case "壺を使う":
		r.PotSteps++
	case "壺にしまう":
		r.Stores++
	case "壺を割って食料を出す":
		r.Unstores++
	case "大部屋ハウスから降りる":
		fl := &r.Floors[len(r.Floors)-1]
		switch b.bigHouseDid {
		case "read":
			fl.RoomReads++
		case "detour":
			fl.Detours++
		}
	}
	b.bigHouseDid = ""
}

// noteLeft counts the items left behind, those of items on a tile seen.
func (fl *BotFloor) noteLeft(g *Game, items []*Item, seen func(Point) bool) {
	fl.Left = map[Category]int{}
	for _, it := range items {
		// (A nil at the end: an item taken off the floor in the action,
		// slices.Delete clearing the slot it left; the others moved down,
		// in this slice too.)
		if it == nil || !seen(it.Pos) || it.ForSale || it.Def.Category == CategoryMoney {
			continue
		}
		fl.Left[it.Def.Category]++
		if sealedGear(it) {
			fl.LeftSealed++
		}
		if it.Def.Category == CategoryPot && it.Def.Effect == EffectSynthesis {
			fl.LeftSynth++
			if !g.identified[it.Def.ID] {
				fl.LeftSynthUnknown++
			}
		}
	}
}

// noteHeld notes what the player carries at the end of the run.
func (r *BotRun) noteHeld(g *Game, b *Bot) {
	r.EndPot = synthPotHeld(g)
	r.Left = map[Category]int{}
	for _, it := range g.Inventory {
		if it.ForSale {
			continue
		}
		c := it.Def.Category
		r.Left[c]++
		if it.Def.Effect == EffectHeal {
			r.HealsLeft++
		}
		if !it.Equipped && (c == CategoryWeapon || c == CategoryShield) {
			r.EndMaterials++
		}
		if c == CategoryStaff && it.Charges <= 0 {
			r.EndEmpty = append(r.EndEmpty, it.Def.ID)
		}
	}
	r.HealsLeft += potHeals(g)
	r.EndHand, r.EndPotHeals, r.EndFed = b.handCards(g), potHeals(g), g.Fullness
	for _, it := range g.bracelets() {
		r.EndBracelets = append(r.EndBracelets, it.Def.ID)
	}
}

// newGame starts a run of d with seed for b, as b's settings make it
// (PlayBot, TraceBot: the run traced is the one played).
func (b *Bot) newGame(d *Dungeon, seed string) *Game {
	g := NewGame(d, seed)
	b.upgradeGear(g)
	b.wearUnknown(g)
	b.wearFirst(g)
	g.sealWorth, g.probePots, g.dropTried, g.skipPots = b.SealWorth, b.ProbePots, b.DropTried, b.SkipPots
	g.noMaterials, g.moneyBack = b.NoMaterials, b.MoneyBack
	if b.SynthKnown {
		for _, def := range g.Dungeon.Items {
			if def.Category == CategoryPot && def.Effect == EffectSynthesis {
				g.identified[def.ID] = true
			}
		}
	}
	return g
}

// upgradeGear raises the upgrade of the weapon and the shield worn to
// b.GearAt of the floor, if lower, as merging would (known then).
func (b *Bot) upgradeGear(g *Game) {
	if b.GearAt == nil {
		return
	}
	up := b.GearAt(g.Depth)
	for _, c := range []Category{CategoryWeapon, CategoryShield} {
		if it := g.equipped(c); it != nil && it.Upgrade < up {
			it.Upgrade, it.Known = up, true
		}
	}
}

// wearUnknown gives b.Unknown a bracelet of 未知力 worn, known (as if
// found and worn), if the dungeon has one.
func (b *Bot) wearUnknown(g *Game) {
	if !b.Unknown {
		return
	}
	for _, def := range g.Dungeon.Items {
		if def.Effect == EffectUnknownPower {
			g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Known: true, CurseTold: true, Equipped: true})
			g.identified[def.ID] = true
			g.sortInventory()
			return
		}
	}
}

// wearFirst gives b.Wear's bracelet worn, known, if the dungeon has it.
func (b *Bot) wearFirst(g *Game) {
	def := g.Dungeon.Item(b.Wear)
	if b.Wear == "" || def == nil || def.Category != CategoryBracelet {
		return
	}
	g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Known: true, CurseTold: true, Equipped: true})
	g.identified[def.ID] = true
	g.sortInventory()
}

// potHeals is the room left in the pots of healing carried.
func potHeals(g *Game) int {
	n := 0
	for _, it := range g.Inventory {
		if !it.ForSale && it.Def.Effect == EffectHealPot {
			n += max(it.Charges-len(it.Contents), 0)
		}
	}
	return n
}

// countItem counts the item it picked up (else used) in r, and on its
// last floor.
func (r *BotRun) countItem(it *ItemDef, picked bool) {
	counts := r.Used
	if picked {
		counts = r.Picked
	}
	counts[it.Category]++
	if !picked && it.Effect == EffectHeal {
		r.Heals++
	}
	if len(r.Floors) == 0 {
		return
	}
	fl := r.Floors[len(r.Floors)-1]
	if picked {
		fl.Picked[it.Category]++
	} else {
		fl.Used[it.Category]++
	}
}

// count counts the events of an action in r.
func (r *BotRun) count(d *Dungeon, events []string) {
	for _, e := range events {
		// "turn event args...": "12 pickup yakusou".
		f := strings.Fields(e)
		turn := -1
		if len(f) > 0 {
			if n, err := strconv.Atoi(f[0]); err == nil {
				turn = n
			}
			f = f[1:]
		}
		if len(f) == 2 && f[0] == "use" && turn >= 0 {
			r.UseTurns = append(r.UseTurns, turn)
		}
		switch {
		case len(f) == 2 && (f[0] == "pickup" || f[0] == "use"):
			if it := d.Item(f[1]); it != nil {
				r.countItem(it, f[0] == "pickup")
			}
		case len(f) == 2 && f[0] == "kill":
			r.Kills++
			if n := len(r.Floors); n > 0 {
				r.Floors[n-1].Kills++
			}
		case len(f) >= 3 && f[0] == "hurt":
			// The damage the player took ("hurt 3 nezumi1").
			var n int
			if _, err := fmt.Sscan(f[1], &n); err == nil {
				r.Damage += n
				if k := len(r.Floors); k > 0 {
					r.Floors[k-1].Taken += n
				}
			}
		}
	}
}

// cause is the kind of the end of g.
func cause(g *Game) string {
	switch o := g.Over; {
	case g.Cleared:
		return "cleared"
	case o == "":
		return "unfinished"
	case strings.HasPrefix(o, "縛りを破った"):
		return "challenge"
	case strings.Contains(o, "風に吹き飛ばされた"):
		return "wind"
	case strings.Contains(o, "飢え死に"):
		return "hunger"
	case strings.HasSuffix(o, "で倒れた"), strings.Contains(o, "壁の中"):
		return "trap"
	}
	return "monster"
}

// reachesNow says whether m can reach the player from where it is on its
// next action: a charge, a pull or a shot along its line.
func reachesNow(g *Game, m *Monster) bool {
	for _, n := range lineAbilities {
		if a, ok := m.ability(n); ok && a.Values[0] > 0 {
			if _, _, ok := g.lineTo(m.Pos, g.Player, a.Values[0]); ok {
				return true
			}
		}
	}
	return false
}

// synthPots is how many pots of synthesis g's player carries.
func synthPots(g *Game) int {
	return carriedPots(g, func(_ *Game, it *Item) bool {
		return it.Def.Category == CategoryPot && it.Def.Effect == EffectSynthesis
	})
}

// carriedPots is how many pots of the kind of is (cloudPot, pitPot) g's
// player carries.
func carriedPots(g *Game, is func(*Game, *Item) bool) int {
	n := 0
	for _, it := range g.Inventory {
		if is(g, it) {
			n++
		}
	}
	return n
}

// positionMark is a moment of a bot's run: the turn, and how much of the
// replay leads to it.
type positionMark struct{ turn, at int }

// The moment a run was lost (BotRun.Position): the first danger answered
// on the floor of the death, when it was positionTurns turns before the
// end or fewer (a danger answered long before was another fight), else
// positionLead turns before the end.
const (
	positionTurns = 100
	positionLead  = 20
)

// deathPosition returns where the replay stands at the moment the run
// was lost, of the marks of the floor of its death (danger: the index of
// the first danger answered, -1 for none), the run over on the turn end.
func deathPosition(marks []positionMark, danger, end int) int {
	if len(marks) == 0 {
		return 0
	}
	if danger >= 0 && end-marks[danger].turn <= positionTurns {
		return marks[danger].at
	}
	at := marks[0].at
	for _, m := range marks {
		if m.turn > end-positionLead {
			break
		}
		at = m.at
	}
	return at
}
