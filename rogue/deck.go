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
// items (IDs) that would have answered it; and how many fights each
// answers.
type DeckPool struct {
	fights  []map[string]bool
	answers map[string]int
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
			p.fights = append(p.fights, ok)
		}
	}
	return p
}

// Score is the score of the hand: the fights in a row it answers, on the
// mean of n draws.
func (p *DeckPool) Score(hand []DeckCard, n int, rng *rand.Rand) float64 {
	if len(p.fights) == 0 || n == 0 {
		return 0
	}
	total := 0
	for range n {
		total += p.play(hand, rng)
	}
	return float64(total) / float64(n)
}

// play is one draw of Score.
func (p *DeckPool) play(hand []DeckCard, rng *rand.Rand) int {
	type card struct {
		kind  string // "" while not known
		kinds []string
		uses  int
	}
	cards := make([]card, len(hand))
	for i, c := range hand {
		cards[i] = card{kinds: c.Kinds, uses: c.Uses}
		if len(c.Kinds) == 1 {
			cards[i].kind = c.Kinds[0]
		}
	}
	for n := range deckCap {
		fight := p.fights[rng.IntN(len(p.fights))]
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
