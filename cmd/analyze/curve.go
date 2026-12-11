package main

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// curveBand is how many floors a band of -curve is.
const curveBand = 5

// curveMeasure is a column group of -curve: a measure of the player on
// arriving on a floor.
type curveMeasure struct {
	name string
	of   func(rogue.BotFloor, deckScores) float64
}

// deckScores are the scores of the hand on arriving on a floor, against
// one enemy and against many (DeckRates.HandScores).
type deckScores struct{ one, many float64 }

// strength is the strength of a weapon or a shield worn (Shougo
// 2026-12-11, D): of its kind, its upgrade value, the bonus of a relic,
// and its abilities of 攻撃 or 防御; 0 for none. The other seals are
// counted apart (GearWorn.Seals).
func strength(w rogue.GearWorn) float64 {
	if w.ID == "" {
		return 0
	}
	return float64(w.Base + w.Upgrade + w.Relic + w.Added)
}

var curveMeasures = []curveMeasure{
	{"level", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Level) }},
	{"maxhp", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.MaxHP) }},
	{"str", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Strength) }},
	{"strmax", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.MaxStrength) }},
	{"weapon", func(f rogue.BotFloor, _ deckScores) float64 { return strength(f.Weapon) }},
	{"wseals", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Weapon.Seals) }},
	{"shield", func(f rogue.BotFloor, _ deckScores) float64 { return strength(f.Armor) }},
	{"sseals", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Armor.Seals) }},
	{"deck1", func(_ rogue.BotFloor, s deckScores) float64 { return s.one }},
	{"deckN", func(_ rogue.BotFloor, s deckScores) float64 { return s.many }},
	{"deckmin", func(_ rogue.BotFloor, s deckScores) float64 { return min(s.one, s.many) }},
	{"fed", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Fed) }},
	{"food", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.FoodFull) }},
	{"fed+food", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Fed + f.FoodFull) }},
}

// printCurve prints, by floor, the runs on arriving on it (Shougo
// 2026-12-11: the measured curves to set target curves of other dungeons
// against, as Shiren is made: a level and gear to have by floor): the
// runs that arrived, cleared the dungeon after, and died on it; the share
// of the runs arriving on the band of curveBand floors that died in it
// (every floor of the band the same); and for each measure, the quartiles
// and median of the runs that cleared the dungeon, and the median of all.
// The deck is scored as the bots score it (DeckRates.HandScores, on the
// rates of the deck of the dungeon, the HP on arriving counted).
func printCurve(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	rates := rogue.BuiltinDeckRates(d.ID)
	type floor struct {
		f       rogue.BotFloor
		s       deckScores
		cleared bool
	}
	byDepth := map[int][]floor{}
	died := map[int]int{}
	most := 0
	for _, r := range rs {
		for _, f := range r.Floors {
			var s deckScores
			if rates != nil {
				hand := rogue.DeckHand{Cards: f.Hand, Depth: f.Depth, MaxHP: f.MaxHP, Attack: f.Attack, Defense: f.Defense, Gear: true, HP: f.HP, Regen: f.Regen, DefenseK: f.DefenseK}
				s.one, s.many = rates.HandScores(hand)
			}
			byDepth[f.Depth] = append(byDepth[f.Depth], floor{f, s, r.Cleared})
			most = max(most, f.Depth)
		}
		if !r.Cleared {
			died[r.Depth]++
		}
	}
	// The band: of the runs that arrived on a floor of it, those that
	// ended on one of its floors without clearing.
	bandRate := map[int]float64{}
	for lo := 1; lo <= most; lo += curveBand {
		arrived := map[string]bool{}
		dead := 0
		for _, r := range rs {
			for _, f := range r.Floors {
				if f.Depth >= lo && f.Depth < lo+curveBand {
					arrived[r.Seed] = true
				}
			}
			if !r.Cleared && r.Depth >= lo && r.Depth < lo+curveBand {
				dead++
			}
		}
		bandRate[lo] = float64(dead) / float64(max(len(arrived), 1))
	}
	if rates == nil {
		fmt.Fprintf(w, "# %s has no rates of the deck: the deck scores are 0\n", d.ID)
	}
	head := []string{"floor", "band", "arrived", "cleared", "died", "band_died"}
	for _, m := range curveMeasures {
		head = append(head, m.name+"_q1", m.name+"_med", m.name+"_q3", m.name+"_all")
	}
	fmt.Fprintln(w, strings.Join(head, "\t"))
	for depth := 1; depth <= most; depth++ {
		fs := byDepth[depth]
		if len(fs) == 0 {
			continue
		}
		lo := depth - (depth-1)%curveBand
		var ncl int
		for _, f := range fs {
			if f.cleared {
				ncl++
			}
		}
		row := []string{fmt.Sprint(depth), fmt.Sprintf("%d-%d", lo, lo+curveBand-1), fmt.Sprint(len(fs)), fmt.Sprint(ncl), fmt.Sprint(died[depth]), fmt.Sprintf("%.3f", bandRate[lo])}
		for _, m := range curveMeasures {
			var cl, all []float64
			for _, f := range fs {
				v := m.of(f.f, f.s)
				all = append(all, v)
				if f.cleared {
					cl = append(cl, v)
				}
			}
			row = append(row, num(quantile(cl, 0.25)), num(quantile(cl, 0.5)), num(quantile(cl, 0.75)), num(quantile(all, 0.5)))
		}
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
}

// quantile is the q quantile of vs, between the two values next to it
// (as R's default, type 7); NaN for none.
func quantile(vs []float64, q float64) float64 {
	if len(vs) == 0 {
		return math.NaN()
	}
	s := slices.Clone(vs)
	slices.Sort(s)
	h := q * float64(len(s)-1)
	i := int(h)
	if i+1 >= len(s) {
		return s[len(s)-1]
	}
	return s[i] + (h-float64(i))*(s[i+1]-s[i])
}

// num is v for a TSV: "-" for NaN, no decimals for a whole number.
func num(v float64) string {
	switch {
	case math.IsNaN(v):
		return "-"
	case v == math.Trunc(v):
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}
