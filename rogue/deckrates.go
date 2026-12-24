package rogue

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The rates of the deck (Shougo 2026-12-07: a deck needs both cards for
// one enemy and for many, and the value of an item is that of both): for
// a dungeon, of the fights with a danger of the careful bot's runs
// (analyze -hands -rates), the share against many, and by item, the
// share of the fights against one or two and against many it answers
// (held known, alone). The bots weigh a hand with them (deckValue). Not
// data of the dungeon: written by analyze, they change no floor.

//go:embed deckrates
var deckRatesFS embed.FS

// DeckRates are the rates of the deck of a dungeon.
type DeckRates struct {
	// Many is the share of the fights against many.
	Many float64
	// One and ManyRate are, by item ID, the share of the fights against
	// one or two, and against many, it answers.
	One, ManyRate map[string]float64
	// Pool is the fights themselves, to score a hand on (DeckPool.Score:
	// the fights in a row it answers, a card used up as it is used, the
	// HP and the gear counted).
	Pool *DeckPool
}

// NewDeckRates returns the rates of the fights of runs played with
// Bot.Hands.
func NewDeckRates(runs []BotRun) *DeckRates {
	r := &DeckRates{One: map[string]float64{}, ManyRate: map[string]float64{}, Pool: NewDeckPool(runs)}
	var one, many int
	for _, run := range runs {
		for _, f := range run.Hands {
			rates := r.One
			if f.Many() {
				many++
				rates = r.ManyRate
			} else {
				one++
			}
			for id, best := range f.Best {
				if best < f.Risk {
					rates[id]++
				}
			}
		}
	}
	for id := range r.One {
		r.One[id] /= float64(max(one, 1))
	}
	for id := range r.ManyRate {
		r.ManyRate[id] /= float64(max(many, 1))
	}
	r.Many = float64(many) / float64(max(one+many, 1))
	return r
}

// Write writes r, as a file of deckrates.
func (r *DeckRates) Write(w io.Writer) error {
	fmt.Fprintf(w, "# The rates of the deck (deckrates.go), written by analyze -hands -rates.\n")
	fmt.Fprintf(w, "多数\t%.4f\n", r.Many)
	ids := map[string]bool{}
	for id := range r.One {
		ids[id] = true
	}
	for id := range r.ManyRate {
		ids[id] = true
	}
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	slices.Sort(sorted)
	for _, id := range sorted {
		if _, err := fmt.Fprintf(w, "%s\t%.4f\t%.4f\n", id, r.One[id], r.ManyRate[id]); err != nil {
			return err
		}
	}
	if r.Pool == nil {
		return nil
	}
	// The fights: 戦い, the floor, 1 if against many, the HP, the attack
	// and the defense then, the more of each that would have answered it
	// (0 for none), the items that would have; the HP lost in it and the
	// turns before it; the blows that hit and the HP they took; the HP it
	// would take fought through (a file of before them: 0).
	for _, f := range r.Pool.fights {
		many := 0
		if f.many {
			many = 1
		}
		ok := make([]string, 0, len(f.ok))
		for id := range f.ok {
			ok = append(ok, id)
		}
		slices.Sort(ok)
		if _, err := fmt.Fprintf(w, "戦い\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\t%d\t%d\t%d\t%d\t%.1f\n", f.depth, many, f.hp, f.attack, f.defense,
			f.needHP, f.needAttack, f.needDefense, strings.Join(ok, ","), f.lost, f.gap, f.hits, f.blowHP, f.through); err != nil {
			return err
		}
	}
	return nil
}

// readDeckRates reads a file of deckrates.
func readDeckRates(data []byte) (*DeckRates, error) {
	r := &DeckRates{One: map[string]float64{}, ManyRate: map[string]float64{}}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		var err error
		switch {
		case len(f) == 2 && f[0] == "多数":
			r.Many, err = strconv.ParseFloat(f[1], 64)
		case f[0] == "戦い" && (len(f) == 10 || len(f) == 12 || len(f) == 14 || len(f) == 15):
			if r.Pool == nil {
				r.Pool = &DeckPool{answers: map[string]int{}}
			}
			var n [8]int
			for i := range n {
				if n[i], err = strconv.Atoi(f[i+1]); err != nil {
					break
				}
			}
			ok := map[string]bool{}
			for _, id := range strings.Split(f[9], ",") {
				if id != "" {
					ok[id] = true
					r.Pool.answers[id]++
				}
			}
			var more [4]int
			for i := 10; err == nil && i < min(len(f), 14); i++ {
				more[i-10], err = strconv.Atoi(f[i])
			}
			var through float64
			if err == nil && len(f) == 15 {
				through, err = strconv.ParseFloat(f[14], 64)
			}
			r.Pool.fights = append(r.Pool.fights, deckFight{ok, n[0], n[1] == 1, n[2], n[3], n[4], n[5], n[6], n[7], more[0], more[1], more[2], more[3], through})
		case len(f) == 3:
			var one, many float64
			if one, err = strconv.ParseFloat(f[1], 64); err == nil {
				many, err = strconv.ParseFloat(f[2], 64)
			}
			r.One[f[0]], r.ManyRate[f[0]] = one, many
		default:
			err = fmt.Errorf("bad line %q", line)
		}
		if err != nil {
			return nil, err
		}
	}
	return r, sc.Err()
}

var deckRatesCache sync.Map // dungeon ID → *DeckRates (nil: none)

// deckRatesOf returns the rates of the deck of the built-in dungeon id,
// or of its base (元), the nearest; nil for none.
func deckRatesOf(id string) *DeckRates {
	if v, ok := deckRatesCache.Load(id); ok {
		return v.(*DeckRates)
	}
	var r *DeckRates
	if data, err := deckRatesFS.ReadFile("deckrates/" + id + ".tsv"); err == nil {
		r, _ = readDeckRates(data)
	} else if d, err := LoadBuiltin(id); err == nil && d.Base != "" && d.Base != id {
		r = deckRatesOf(d.Base)
	}
	deckRatesCache.Store(id, r)
	return r
}

// DeckRates returns the rates of the deck of d (deckrates/), or of its
// base, the nearest; nil for none. A user's dungeon has those of the
// built-in one it is based on, as bots play it as well as that one.
func (d *Dungeon) DeckRates() *DeckRates { return deckRatesOf(d.builtinID()) }

// deckValue is the value of a hand (its cards, by the kinds each may be
// and its uses) by the rates r: the chance that a card of it answers a
// fight against one or two, and against many, by the shares of the two
// (each card answering alone, as if apart: 1 - the product of the chances
// that none does).
func (r *DeckRates) deckValue(cards []DeckCard) float64 {
	noneOne, noneMany := 1.0, 1.0
	for _, c := range cards {
		// (By the shares of the kinds it may be: draw.)
		var one, many float64
		for i, id := range c.Kinds {
			one += c.share(i) * r.One[id]
			many += c.share(i) * r.ManyRate[id]
		}
		noneOne *= math.Pow(1-min(one, 1), float64(c.Uses))
		noneMany *= math.Pow(1-min(many, 1), float64(c.Uses))
	}
	return (1-r.Many)*(1-noneOne) + r.Many*(1-noneMany)
}

// deckDraws is how many draws a row the bots score a hand with, and
// deckRows how many rows (handScore): the same rows for every hand, to
// compare them without luck.
const (
	deckDraws = 100
	deckRows  = 4
)

// handScore is the score of the hand cards for the player of g by the
// pool of r (DeckPool.Score, the HP and the gear counted), the lesser of
// against one enemy and against many: the same draws for every hand, to
// compare them without luck.
func (r *DeckRates) handScore(g *Game, cards []DeckCard) float64 {
	hand := DeckHand{Cards: cards, Depth: g.Depth, MaxHP: g.MaxHP, Attack: g.Attack(), Defense: g.Defense(), Gear: true, HP: g.HP, Regen: g.regenRate(), DefenseK: g.Dungeon.Rules.DefenseK}
	// The mean of deckRows rows of draws (Shougo 2026-12-07: with the HP
	// carried, the order the fights come in counts; a row of 100 draws
	// put a card of healing at 0.14 ± 0.04 fights, at half the HP).
	one, many := r.scores(hand, g.Depth)
	return min(one, many)
}

// HandScores are the scores of hand against one enemy and against many,
// as the bots score a hand (handScore: deckRows rows of deckDraws draws,
// the same for every hand of a floor): what analyze -curve prints.
func (r *DeckRates) HandScores(hand DeckHand) (one, many float64) {
	return r.scores(hand, hand.Depth)
}

// scores is HandScores, the draws seeded by the floor depth.
func (r *DeckRates) scores(hand DeckHand, depth int) (one, many float64) {
	score := func(fights []deckFight) float64 {
		t := 0.0
		for k := range deckRows {
			t += r.Pool.scoreOn(fights, hand, deckDraws, rand.New(rand.NewPCG(uint64(depth), uint64(7+k))))
		}
		return t / deckRows
	}
	// The lesser of the scores against one enemy and against many
	// (Shougo 2026-12-08, b: a deck needs cards for both; the weaker side
	// is what it lacks). With no fights of one, against all.
	ones, manies := r.Pool.near(depth, AgainstOne), r.Pool.near(depth, AgainstMany)
	if len(ones) == 0 || len(manies) == 0 {
		all := score(r.Pool.near(depth, AgainstAll))
		return all, all
	}
	return score(ones), score(manies)
}
