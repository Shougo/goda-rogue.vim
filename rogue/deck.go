package rogue

import (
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
}

// handCards are the cards of the items g's player carries, as the bot
// knows them.
func (b *Bot) handCards(g *Game) []DeckCard {
	var cards []DeckCard
	for _, it := range g.Inventory {
		if it.ForSale || !slices.Contains(handCategories, it.Def.Category) {
			continue
		}
		var ids []string
		for _, def := range b.mayBe(g, it) {
			ids = append(ids, def.ID)
		}
		uses := 1
		if it.Def.Category == CategoryStaff {
			switch {
			case it.Known:
				// An empty one is thrown (game: staffHits).
				uses = max(it.Charges, 1)
			default:
				uses = unknownCharges
			}
		}
		cards = append(cards, DeckCard{ids, uses})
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
	// The player's, and what more would have answered it (0 for none).
	hp, attack, defense             int
	needHP, needAttack, needDefense int
}

// DeckHand is what a hand is scored with: its cards, and the player's
// floor, max HP, attack and defense (with Gear, they answer the fights
// that so much would have, no card used).
type DeckHand struct {
	Cards                         []DeckCard
	Depth, MaxHP, Attack, Defense int
	Gear                          bool
}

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
			p.fights = append(p.fights, deckFight{ok, f.Depth, f.HP, f.Attack, f.Defense, f.NeedHP, f.NeedAttack, f.NeedDefense})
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

// near are the fights of floors near depth, the nearest giving enough.
func (p *DeckPool) near(depth int) []deckFight {
	for d := deckNear; ; d *= 2 {
		var fs []deckFight
		for _, f := range p.fights {
			if f.depth >= depth-d && f.depth <= depth+d {
				fs = append(fs, f)
			}
		}
		if len(fs) >= deckLeast || len(fs) == len(p.fights) {
			return fs
		}
	}
}

// Score is the score of the hand: the fights in a row it answers, on the
// mean of n draws, of the fights of floors near its own.
func (p *DeckPool) Score(hand DeckHand, n int, rng *rand.Rand) float64 {
	if len(p.fights) == 0 || n == 0 {
		return 0
	}
	fights := p.near(hand.Depth)
	total := 0
	for range n {
		total += p.play(hand, fights, rng)
	}
	return float64(total) / float64(n)
}

// byGear says whether the player of hand answers f by its HP (full) or
// its gear, no card used.
func (hand DeckHand) byGear(f deckFight) bool {
	return hand.Gear && (f.needHP > 0 && hand.MaxHP >= f.hp+f.needHP ||
		f.needAttack > 0 && hand.Attack >= f.attack+f.needAttack ||
		f.needDefense > 0 && hand.Defense >= f.defense+f.needDefense)
}

// play is one draw of Score.
func (p *DeckPool) play(hand DeckHand, fights []deckFight, rng *rand.Rand) int {
	type card struct {
		kind  string // "" while not known
		kinds []string
		uses  int
	}
	cards := make([]card, len(hand.Cards))
	for i, c := range hand.Cards {
		cards[i] = card{kinds: c.Kinds, uses: c.Uses}
		if len(c.Kinds) == 1 {
			cards[i].kind = c.Kinds[0]
		}
	}
	for n := range deckCap {
		f := fights[rng.IntN(len(fights))]
		if hand.byGear(f) {
			continue
		}
		fight := f.ok
		// The cheapest known card that answers it.
		best := -1
		for i, c := range cards {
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
			if c.uses == 0 || c.kind != "" || !slices.ContainsFunc(c.kinds, func(id string) bool { return fight[id] }) {
				continue
			}
			c.kind = c.kinds[rng.IntN(len(c.kinds))]
			c.uses--
			if fight[c.kind] {
				answered = true
				break
			}
		}
		if !answered {
			return n
		}
	}
	return deckCap
}
