package rogue

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

// The score of a deck (Shougo 2026-12-07: the items carried are a hand of
// cards; picking up and letting go is building a deck, and dying makes
// it worth 0). Of the fights with a danger the bots met (bot_hands.go),
// each with the items that would have answered it, the score of a hand is
// how many such fights in a row it answers, on the mean: fights drawn at
// random, each answered by the card of the hand that answers the fewest
// fights of all (the cheapest that is enough: the deck left the
// strongest), till one it cannot answer, deckCap at most. A staff is a
// card for each charge; an item not identified is tried when no card
// known answers, one of the kinds it may be drawn then, used up trying.
// It only measures.

// deckCap is the most fights a deck is counted to answer.
const deckCap = 10

// DeckCard is a card of a hand: an item carried, the kinds it may be (one
// if identified) and how many times it can be used.
type DeckCard struct {
	Kinds []string
	Uses  int
	// Weights are how often each of Kinds comes on the floor
	// (floorWeight): the card not known is drawn by them (none: alike).
	Weights []int
	// Heals are the HP each of Kinds brings back drunk (0: none).
	Heals []int
}

// heal is the HP the card c brings back as the kind id (DeckHand.HP).
func (c DeckCard) heal(id string) int {
	if i := slices.Index(c.Kinds, id); i >= 0 && i < len(c.Heals) {
		return c.Heals[i]
	}
	return 0
}

// draw is a kind of the card c, drawn by its weights.
func (c DeckCard) draw(rng *rand.Rand) string {
	if len(c.Weights) != len(c.Kinds) {
		return c.Kinds[rng.IntN(len(c.Kinds))]
	}
	total := 0
	for _, w := range c.Weights {
		total += w
	}
	n := rng.IntN(max(total, 1))
	for i, w := range c.Weights {
		if n < w {
			return c.Kinds[i]
		}
		n -= w
	}
	return c.Kinds[len(c.Kinds)-1]
}

// share is the share of the kind i of the card c, by its weights.
func (c DeckCard) share(i int) float64 {
	if len(c.Weights) != len(c.Kinds) {
		return 1 / float64(len(c.Kinds))
	}
	total := 0
	for _, w := range c.Weights {
		total += w
	}
	return float64(c.Weights[i]) / float64(max(total, 1))
}

// handCards are the cards of the items g's player carries, as the bot
// knows them.
func (b *Bot) handCards(g *Game) []DeckCard {
	var cards []DeckCard
	for _, it := range g.Inventory {
		if it.ForSale || !slices.Contains(handCategories, it.Def.Category) {
			continue
		}
		cards = append(cards, b.cardOf(g, it))
	}
	return cards
}

// DeckPool is the fights of the runs, to score decks with: by fight, the
// items (IDs) that would have answered it, the player then and what more
// of HP, attack or defense would have; and how many fights each item
// answers.
type DeckPool struct {
	fights  []deckFight
	answers map[string]int
}

// deckFight is a fight of a DeckPool.
type deckFight struct {
	ok    map[string]bool
	depth int
	many  bool
	// The player's, and what more would have answered it (0 for none).
	hp, attack, defense             int
	needHP, needAttack, needDefense int
	// The HP lost in it, and the turns before it; the blows that hit and
	// the HP they took (HandFight).
	lost, gap, hits, blowHP int
	// through is the HP the fight would take fought through (HandFight).
	through float64
}

// DeckHand is what a hand is scored with: its cards, and the player's
// floor, max HP, attack and defense (with Gear, they answer the fights
// that so much would have, no card used).
type DeckHand struct {
	Cards                         []DeckCard
	Depth, MaxHP, Attack, Defense int
	Gear                          bool
	// Against is the fights it is scored on (AgainstAll, ...).
	Against int
	// HP is the player's to start with, and Regen the HP back a turn:
	// with HP, the HP is carried from fight to fight (Shougo 2026-12-07,
	// A: the HP is a resource, a grass of healing worth what it brings
	// back), less what each fight cost (lost), more what the turns before
	// it brought back (gap); a known card of healing brings it back to
	// what the fight began with. Without, every fight begins with the HP
	// full.
	HP    int
	Regen float64
	// DefenseK is the rules' (rules.txt 防御K): with it, the HP a fight
	// takes is by the hand's defense and attack (lostIn). Cap is the
	// most fights in a row a draw counts (0: deckCap; Shougo 2026-12-08:
	// to tell the strong hands apart, analyze counts more).
	DefenseK, Cap int
}

// What a hand is scored against (DeckHand.Against): the fights as they
// come (the total), those against one or two enemies, those against many
// (HandFight.Many).
const (
	AgainstAll = iota
	AgainstOne
	AgainstMany
)

// NewDeckPool returns the pool of the fights of runs played with
// Bot.Hands.
func NewDeckPool(runs []BotRun) *DeckPool {
	p := &DeckPool{answers: map[string]int{}}
	for _, r := range runs {
		for _, f := range r.Hands {
			ok := map[string]bool{}
			for id, best := range f.Best {
				if best < f.Risk {
					ok[id] = true
					p.answers[id]++
				}
			}
			p.fights = append(p.fights, deckFight{ok, f.Depth, f.Many(), f.HP, f.Attack, f.Defense, f.NeedHP, f.NeedAttack, f.NeedDefense, f.Lost, f.Gap, f.Hits, f.BlowHP, f.Through})
		}
	}
	return p
}

// deckNear is how many floors from the hand's the fights it is scored on
// are, at first; deckLeast how many such fights at least, else further.
const (
	deckNear  = 2
	deckLeast = 30
)

// lostIn is the HP the fight f takes from the hand: the HP it took the
// player of the fight, the blows that hit by the hand's defense (Shougo
// 2026-12-08: of a better shield, every fight takes less; the HP of a
// blow is its attack times K / (K + the defense), damage), and fought
// through (fought: by the HP and the gear), by its attack too (the enemies
// fall sooner, in as many blows of the player as its attack is less, and
// strike as many times less). Without DefenseK, as the fight took it.
func (hand DeckHand) lostIn(f deckFight, fought bool) float64 {
	lost := float64(f.lost)
	if hand.DefenseK <= 0 || f.blowHP <= 0 {
		return lost
	}
	k := float64(hand.DefenseK)
	// (The blows of the HP lost: HP healed in the fight may make them
	// more.)
	blows := min(float64(f.blowHP), lost)
	ratio := (k + float64(f.defense)) / (k + float64(max(hand.Defense, 0)))
	if fought && f.attack > 0 && hand.Attack > 0 {
		ratio *= float64(f.attack) / float64(hand.Attack)
	}
	return max(lost-blows+blows*ratio, 0)
}

// throughIn is the HP the fight f takes from the hand fought through on
// the gear with no card: what the bot reckoned it would (through), by the
// hand's defense and attack as the blows of lostIn. (A fight of a file
// of before it, with none: lostIn, fought through.)
func (hand DeckHand) throughIn(f deckFight) float64 {
	if f.through <= 0 {
		return hand.lostIn(f, true)
	}
	if hand.DefenseK <= 0 {
		return f.through
	}
	k := float64(hand.DefenseK)
	ratio := (k + float64(f.defense)) / (k + float64(max(hand.Defense, 0)))
	if f.attack > 0 && hand.Attack > 0 {
		ratio *= float64(f.attack) / float64(hand.Attack)
	}
	return f.through * ratio
}

// near are the fights of floors near depth, of those against (Against),
// the nearest giving enough.
func (p *DeckPool) near(depth, against int) []deckFight {
	of := func(f deckFight) bool { return against == AgainstAll || f.many == (against == AgainstMany) }
	all := 0
	for _, f := range p.fights {
		if of(f) {
			all++
		}
	}
	for d := deckNear; ; d *= 2 {
		var fs []deckFight
		for _, f := range p.fights {
			if f.depth >= depth-d && f.depth <= depth+d && of(f) {
				fs = append(fs, f)
			}
		}
		if len(fs) >= deckLeast || len(fs) == all {
			return fs
		}
	}
}

// Score is the score of the hand: the fights in a row it answers, on the
// mean of n draws, of the fights of floors near its own; with the HP
// carried (DeckHand.HP), the fights in a row it lives through, a fight
// no card answers taken on the HP.
func (p *DeckPool) Score(hand DeckHand, n int, rng *rand.Rand) float64 {
	return p.scoreOn(p.near(hand.Depth, hand.Against), hand, n, rng)
}

// scoreOn is Score on the fights given (near): for hand after hand of the
// same floor, picked out once.
func (p *DeckPool) scoreOn(fights []deckFight, hand DeckHand, n int, rng *rand.Rand) float64 {
	if len(fights) == 0 || n == 0 {
		return 0
	}
	total := 0
	cards := make([]playedCard, len(hand.Cards))
	for range n {
		total += p.play(hand, fights, cards, rng)
	}
	return float64(total) / float64(n)
}

// byGear says whether the player of hand answers f by its HP (full) or
// its gear, no card used.
func (hand DeckHand) byGear(f deckFight) bool {
	hp := hand.MaxHP
	if hand.HP > 0 {
		hp = hand.HP
	}
	return hand.Gear && (f.needHP > 0 && hp >= f.hp+f.needHP ||
		f.needAttack > 0 && hand.Attack >= f.attack+f.needAttack ||
		f.needDefense > 0 && hand.Defense >= f.defense+f.needDefense)
}

// playedCard is a card of a hand as a draw goes on: the kind it is (""
// while not known) and the uses left.
type playedCard struct {
	kind string
	uses int
	of   *DeckCard
}

// play is one draw of Score (cards: room for those of the hand).
func (p *DeckPool) play(hand DeckHand, fights []deckFight, cards []playedCard, rng *rand.Rand) int {
	for i := range hand.Cards {
		c := &hand.Cards[i]
		cards[i] = playedCard{uses: c.Uses, of: c}
		if len(c.Kinds) == 1 {
			cards[i].kind = c.Kinds[0]
		}
	}
	carry := hand.HP > 0
	hp := float64(hand.HP)
	limit := deckCap
	if hand.Cap > 0 {
		limit = hand.Cap
	}
	for n := range limit {
		f := fights[rng.IntN(len(fights))]
		if carry {
			hp = min(hp+hand.Regen*float64(f.gap), float64(hand.MaxHP))
			// Below the HP the fight began with: the known cards of
			// healing, the least first, till there.
			for hp < float64(f.hp) {
				best, most := -1, 0
				for i := range cards {
					c := &cards[i]
					if h := c.of.heal(c.kind); c.uses > 0 && c.kind != "" && h > 0 && (best < 0 || h < most) {
						best, most = i, h
					}
				}
				if best < 0 {
					break
				}
				cards[best].uses--
				hp = min(hp+float64(most), float64(hand.MaxHP))
			}
			h := hand
			h.HP = int(hp)
			gear := h.byGear(f)
			hp -= hand.lostIn(f, gear)
			if hp <= 0 {
				return n
			}
			if gear {
				continue
			}
		} else if hand.byGear(f) {
			continue
		}
		fight := f.ok
		// The cheapest known card that answers it.
		best := -1
		for i := range cards {
			c := &cards[i]
			if c.uses > 0 && c.kind != "" && fight[c.kind] && (best < 0 || p.answers[c.kind] < p.answers[cards[best].kind]) {
				best = i
			}
		}
		if best >= 0 {
			cards[best].uses--
			continue
		}
		// None: a card not known is tried, what it may be (Shougo: an
		// item not identified is the last bet), used up trying.
		answered := false
		for i := range cards {
			c := &cards[i]
			if c.uses == 0 || c.kind != "" || !slices.ContainsFunc(c.of.Kinds, func(id string) bool { return fight[id] }) {
				continue
			}
			c.kind = c.of.draw(rng)
			c.uses--
			if fight[c.kind] {
				answered = true
				break
			}
		}
		if !answered {
			if !carry {
				return n
			}
			// None answers it: taken on the HP (Shougo 2026-12-08: not
			// the end of the draw; a hand of better gear lives through
			// more), as fought through by the HP and the gear: the HP
			// it takes so in place of what it took answered.
			hp += hand.lostIn(f, false) - hand.throughIn(f)
			if hp <= 0 {
				return n
			}
		}
	}
	return limit
}

// FightHand is the hand of the fight f at its first moment, to score:
// the HP then, not the max (what the player has to spend).
func FightHand(f HandFight) DeckHand {
	return DeckHand{Cards: f.Cards, Depth: f.Depth, MaxHP: f.MaxHP, Attack: f.Attack, Defense: f.Defense, Gear: true, HP: f.HP, Regen: f.Regen, DefenseK: f.DefenseK}
}

// JudgeReplay is the fights with a danger of the replay rp, played again
// on d, as a careful bot would have reckoned them: each time the chance
// of dying fighting on (the enemies the bot reckons) comes to what the
// bot accepts or more, after none, a fight begins; it records the
// player's hand then, and whether the run ended in it (Shougo
// 2026-12-07: a high score and a death is a bad judgement).
func JudgeReplay(rp *Replay, d *Dungeon) ([]HandFight, error) {
	g, err := rp.NewReplayGame(d)
	if err != nil {
		return nil, err
	}
	b := NewBot(BotCareful, 0)
	var fights []HandFight
	in := false
	for _, a := range rp.Actions {
		if g.Over != "" {
			break
		}
		if g.Prompt == nil {
			ms := b.threats(g)
			fight := fightDeath(g, ms, g.HP, 0)
			switch {
			case fight >= b.risk() && !in:
				fights = append(fights, HandFight{Depth: g.Depth, Fight: fight, Risk: b.risk(), HP: g.HP, MaxHP: g.MaxHP,
					Attack: g.Attack(), Defense: g.Defense(), Cards: b.handCards(g), last: g.Turn})
				in = true
			case fight >= b.risk():
				fights[len(fights)-1].last = g.Turn
			case len(ms) == 0:
				in = false
			}
		}
		if err := g.replayAction(a); err != nil {
			return fights, err
		}
	}
	if n := len(fights); n > 0 && g.Over != "" && !g.Cleared && cause(g) == "monster" && g.Turn-fights[n-1].last <= 3 {
		fights[n-1].Died = true
	}
	return fights, nil
}

// ReplayDungeons are the dungeon of the replay rp (of the binary or the
// user's), and the one its run is played on (its course, if any): the
// first to play it again on, the second for bots to play.
func ReplayDungeons(rp *Replay) (*Dungeon, *Dungeon, error) {
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		return nil, nil, err
	}
	if rp.CourseText == "" {
		return d, d, nil
	}
	c, err := ParseCourse(d, rp.CourseID, rp.CourseText)
	if err != nil {
		return nil, nil, fmt.Errorf("course %s: %w", rp.CourseID, err)
	}
	return d, d.WithCourse(c), nil
}

// lossKey is an item of an answer, and the command (deckLosses): a staff
// waved keeps its card, thrown it does not.
type lossKey struct {
	item    *Item
	command string
}

// deckLosses returns the loss of each item of answers, a card (a
// grass, a scroll or a staff carried: deckCategories): how much less the
// hand scores (DeckRates.handScore: the fights in a row it answers)
// without it, or with a use less of a staff. With no rates for the
// dungeon, none. (Shougo 2026-12-07: the card that costs the deck least,
// not the cheapest.)
func (b *Bot) deckLosses(g *Game, answers []botAnswer) map[lossKey]float64 {
	r := g.Dungeon.DeckRates()
	if r == nil || r.Pool == nil {
		return nil
	}
	cards := b.handCards(g)
	var items []*Item
	for _, it := range g.Inventory {
		if !it.ForSale && slices.Contains(handCategories, it.Def.Category) {
			items = append(items, it)
		}
	}
	if len(items) != len(cards) {
		return nil
	}
	var base float64
	scored := false
	losses := map[lossKey]float64{}
	for i := range answers {
		a := &answers[i]
		if a.item == nil || a.fuel != nil || !slices.Contains(deckCategories, a.item.Def.Category) {
			continue
		}
		if _, ok := losses[lossKey{a.item, a.command}]; ok {
			continue
		}
		j := slices.Index(items, a.item)
		if j < 0 {
			continue
		}
		if !scored {
			base, scored = r.handScore(g, cards), true
		}
		after := slices.Clone(cards)
		if after[j].Uses > 1 && a.command == commandWave {
			after[j].Uses--
		} else {
			after = slices.Delete(after, j, j+1)
		}
		losses[lossKey{a.item, a.command}] = max(base-r.handScore(g, after), 0)
	}
	return losses
}

// ReplayRun plays the replay rp again on d (the first of ReplayDungeons)
// and counts its run by floor as PlayBot counts the bots' (BotRun.Floors:
// the player on arriving, its hand among it, the kills, the damage taken
// and the lowest HP on each floor), for analyze -floors to set against
// the bots' (C14, C15: a player's run by floor, its deck scored).
func ReplayRun(rp *Replay, d *Dungeon) (BotRun, error) {
	g, err := rp.NewReplayGame(d)
	if err != nil {
		return BotRun{}, err
	}
	b := NewBot(BotCareful, 0)
	r := BotRun{Seed: rp.Seed, Picked: map[Category]int{}, Used: map[Category]int{}}
	r.Floors = append(r.Floors, b.arriving(g))
	for _, a := range rp.Actions {
		if g.Over != "" {
			break
		}
		depth := g.Depth
		events, err := g.replayEvents(a)
		if err != nil {
			return r, err
		}
		r.Actions++
		r.count(g.Dungeon, events)
		if g.Depth != depth && g.Over == "" {
			r.Floors = append(r.Floors, b.arriving(g))
		} else if fl := &r.Floors[len(r.Floors)-1]; g.Depth == depth {
			fl.LowHP = min(fl.LowHP, g.HP)
		}
	}
	r.Cleared, r.Over, r.Depth, r.Turns, r.Level = g.Cleared, g.Over, g.Depth, g.Turn, g.PlayerLevel
	r.Cause = cause(g)
	return r, nil
}
