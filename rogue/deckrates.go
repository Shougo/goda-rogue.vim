package rogue

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"io"
	"math"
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
}

// NewDeckRates returns the rates of the fights of runs played with
// Bot.Hands.
func NewDeckRates(runs []BotRun) *DeckRates {
	r := &DeckRates{One: map[string]float64{}, ManyRate: map[string]float64{}}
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

// deckValue is the value of a hand (its cards, by the kinds each may be
// and its uses) by the rates r: the chance that a card of it answers a
// fight against one or two, and against many, by the shares of the two
// (each card answering alone, as if apart: 1 - the product of the chances
// that none does).
func (r *DeckRates) deckValue(cards []DeckCard) float64 {
	noneOne, noneMany := 1.0, 1.0
	for _, c := range cards {
		var one, many float64
		for _, id := range c.Kinds {
			one += r.One[id]
			many += r.ManyRate[id]
		}
		n := float64(max(len(c.Kinds), 1))
		noneOne *= math.Pow(1-min(one/n, 1), float64(c.Uses))
		noneMany *= math.Pow(1-min(many/n, 1), float64(c.Uses))
	}
	return (1-r.Many)*(1-noneOne) + r.Many*(1-noneMany)
}
