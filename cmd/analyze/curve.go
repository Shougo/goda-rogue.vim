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

// printSynth prints how the runs merged (Shougo 2026-12-11: the bots
// merge little; for want of pots and materials, or by what they do?):
// the merges and the throws at a monster of synthesis; the pot of
// synthesis carried at the end of the runs that died, and the weapons
// and shields not worn then; by band of curveBand floors, the share of
// the floors arrived on with a pot known or not known, and the weapons
// and shields with seals (an ability born with too), and the pots of
// synthesis, seen and left on them, by run arriving.
func printSynth(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	var cleared, merged, merges, feeds, potSteps, clouds, pits, falls, stores, unstores int
	var died, endKnown, endUnknown, endBoth, materials int
	// The seals worn (weapon and shield, the abilities born with too): the
	// most on arriving on a floor, and on the last floor arrived on.
	var most, last int
	for _, r := range rs {
		top := 0
		for _, f := range r.Floors {
			top = max(top, f.Weapon.Seals+f.Armor.Seals)
		}
		if n := len(r.Floors); n > 0 {
			most += top
			last += r.Floors[n-1].Weapon.Seals + r.Floors[n-1].Armor.Seals
		}
		merges += r.Merges
		potSteps += r.PotSteps
		clouds += r.Clouds
		pits += r.Pits
		falls += r.PitFalls
		stores += r.Stores
		unstores += r.Unstores
		feeds += r.Feeds
		if r.Merges > 0 {
			merged++
		}
		if r.Cleared {
			cleared++
			continue
		}
		died++
		materials += r.EndMaterials
		switch r.EndPot {
		case rogue.PotKnown:
			endKnown++
			if r.EndMaterials > 0 {
				endBoth++
			}
		case rogue.PotUnknown:
			endUnknown++
		}
	}
	n := float64(max(len(rs), 1))
	dn := float64(max(died, 1))
	fmt.Fprintf(w, "# %s, %d runs, %d cleared\n", d.Name, len(rs), cleared)
	fmt.Fprintf(w, "merges a run\t%.2f\nruns with a merge\t%.1f%%\nactions throwing at a monster of synthesis a run\t%.2f\n", float64(merges)/n, 100*float64(merged)/n, float64(feeds)/n)
	fmt.Fprintf(w, "actions using a pot tried a run\t%.2f\npots of a cloud thrown a run\t%.2f\npots of 底抜け thrown a run\t%.2f\n  of them broken at the feet, falling\t%.2f\n", float64(potSteps)/n, float64(clouds)/n, float64(pits)/n, float64(falls)/n)
	fmt.Fprintf(w, "actions keeping an item in a pot as in a bag a run\t%.2f\nactions breaking a pot for the food in it a run\t%.2f\n", float64(stores)/n, float64(unstores)/n)
	fmt.Fprintf(w, "seals worn, the most of a run\t%.2f\nseals worn, on the last floor\t%.2f\n", float64(most)/n, float64(last)/n)
	fmt.Fprintf(w, "died\t%d\ndied with a pot known\t%.1f%%\ndied with a pot not known\t%.1f%%\ndied with a pot known and a weapon or shield not worn\t%.1f%%\nweapons and shields not worn at death\t%.2f\n",
		died, 100*float64(endKnown)/dn, 100*float64(endUnknown)/dn, 100*float64(endBoth)/dn, float64(materials)/dn)
	// What the pots not known cost (Bot.ProbePots): the pots tried, by
	// how and by kind; the floors left with the inventory full; the pots
	// and the items carried on arriving; the turns a floor; the causes.
	hows, kinds, causes := map[string]int{}, map[string]int{}, map[string]int{}
	var floors, full, pots, carried, turns int
	for _, r := range rs {
		causes[r.Cause]++
		for i, f := range r.Floors {
			floors++
			pots += f.Pots
			carried += f.Carried
			if f.LeftFull {
				full++
			}
			if i+1 < len(r.Floors) {
				turns += r.Floors[i+1].Turn - f.Turn
			}
			for _, p := range f.Probes {
				hows[p.How]++
				kinds[p.Pot]++
			}
		}
	}
	fl := float64(max(floors, 1))
	fmt.Fprintf(w, "pots on arriving a floor\t%.2f\nitems on arriving a floor\t%.2f\nfloors left full\t%.1f%%\nturns a floor\t%.0f\n", float64(pots)/fl, float64(carried)/fl, 100*float64(full)/fl, float64(turns)/fl)
	for _, k := range top(hows, 10) {
		fmt.Fprintf(w, "pots tried with %s a run\t%.2f\n", k, float64(hows[k])/n)
	}
	for _, k := range top(kinds, 20) {
		fmt.Fprintf(w, "pots tried: %s a run\t%.3f\n", k, float64(kinds[k])/n)
	}
	for _, k := range top(causes, 10) {
		fmt.Fprintf(w, "cause %s\t%d\n", k, causes[k])
	}
	fmt.Fprintln(w, "band\tarrived\tpot_known\tpot_unknown\tleft_sealed\tleft_sealed_pot_known\tleft_synth\tleft_synth_unknown")
	deepest := 0
	for _, r := range rs {
		deepest = max(deepest, r.Depth)
	}
	for lo := 1; lo <= deepest; lo += curveBand {
		var arrived, known, unknown, sealed, sealedKnown, synth, synthUnknown int
		for _, r := range rs {
			for _, f := range r.Floors {
				if f.Depth < lo || f.Depth >= lo+curveBand {
					continue
				}
				arrived++
				switch f.SynthPot {
				case rogue.PotKnown:
					known++
					sealedKnown += f.LeftSealed
				case rogue.PotUnknown:
					unknown++
				}
				sealed += f.LeftSealed
				synth += f.LeftSynth
				synthUnknown += f.LeftSynthUnknown
			}
		}
		a := float64(max(arrived, 1))
		fmt.Fprintf(w, "%d-%d\t%d\t%.1f%%\t%.1f%%\t%.2f\t%.2f\t%.3f\t%.3f\n", lo, lo+curveBand-1, arrived, 100*float64(known)/a, 100*float64(unknown)/a, float64(sealed)/a, float64(sealedKnown)/float64(max(known, 1)), float64(synth)/a, float64(synthUnknown)/a)
	}
}
