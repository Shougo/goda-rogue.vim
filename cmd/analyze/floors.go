package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// floorMeasures are the measures of -floors beyond those of -curve: what
// happened on the floor (the turns spent, the damage taken, the lowest
// HP as a percent of the max on arriving, the kills).
var floorMeasures = []curveMeasure{
	{"turns", nil},
	{"taken", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Taken) }},
	{"lowhp%", func(f rogue.BotFloor, _ deckScores) float64 { return 100 * float64(f.LowHP) / float64(max(f.MaxHP, 1)) }},
	{"kills", func(f rogue.BotFloor, _ deckScores) float64 { return float64(f.Kills) }},
}

// scoredFloor is a floor of a run, its hand scored (printCurve), and the
// turns the run stayed on it (-1 on the last floor of the run).
type scoredFloor struct {
	f     rogue.BotFloor
	s     deckScores
	turns float64
}

// scoreFloors scores the floors of r.
func scoreFloors(d *rogue.Dungeon, rates *rogue.DeckRates, r rogue.BotRun) []scoredFloor {
	fs := make([]scoredFloor, len(r.Floors))
	for i, f := range r.Floors {
		var s deckScores
		if rates != nil {
			hand := rogue.DeckHand{Cards: f.Hand, Depth: f.Depth, MaxHP: f.MaxHP, Attack: f.Attack, Defense: f.Defense, Gear: true, HP: f.HP, Regen: f.Regen, DefenseK: f.DefenseK}
			s.one, s.many = rates.HandScores(hand)
		}
		turns := -1.0
		if i+1 < len(r.Floors) {
			turns = float64(r.Floors[i+1].Turn - f.Turn)
		}
		fs[i] = scoredFloor{f, s, turns}
	}
	return fs
}

// measure is the value of the measure m of the floor x (NaN: not known,
// the turns of the last floor).
func (x scoredFloor) measure(m curveMeasure) (float64, bool) {
	if m.of == nil {
		return x.turns, x.turns >= 0
	}
	return m.of(x.f, x.s), true
}

// floorsReplay prints the run of the replay at path by floor (C14, C15:
// Shougo's list 2026-12-19, a tool to read a player's run floor by floor,
// the deck scored as the bots score it): on arriving, the measures of
// -curve; on the floor, the turns, the damage taken, the lowest HP and
// the kills; each with its rank among n runs of the careful bot on the
// dungeon arriving on the same floor (the percent of them below it, the
// ties half): low ranks are where the run fell behind the bots.
func floorsReplay(w io.Writer, path, seed string, n, jobs int) error {
	rp, err := rogue.ReadReplay(path)
	if err != nil {
		return err
	}
	base, d, err := rogue.ReplayDungeons(rp)
	if err != nil {
		return err
	}
	run, err := rogue.ReplayRun(rp, base)
	if err != nil {
		return err
	}
	rs, err := play(d, rogue.BotCareful, seed, n, 50000, jobs, func(*rogue.Bot) {})
	if err != nil {
		return err
	}
	rates := rogue.BuiltinDeckRates(d.ID)
	bots := map[int][]scoredFloor{}
	for _, r := range rs {
		for _, x := range scoreFloors(d, rates, r) {
			bots[x.f.Depth] = append(bots[x.f.Depth], x)
		}
	}
	measures := append(append([]curveMeasure{}, floorMeasures...), curveMeasures...)
	end := run.Over
	if end == "" {
		end = "not over"
	}
	fmt.Fprintf(w, "# %s, %s, %d floors, %d turns, %s; against %d runs of the careful bot (seed %s)\n", d.Name, rp.Seed, len(run.Floors), run.Turns, end, n, seed)
	fmt.Fprintln(w, "# each measure: the run's value, and the percent of the bots arriving on the floor below it (ties half)")
	if rates == nil {
		fmt.Fprintf(w, "# %s has no rates of the deck: the deck scores are 0\n", d.ID)
	}
	head := []string{"floor", "turn", "bots"}
	for _, m := range measures {
		head = append(head, m.name, m.name+"_rank")
	}
	fmt.Fprintln(w, strings.Join(head, "\t"))
	// The ranks by measure, for the summary.
	ranks := make([][]float64, len(measures))
	for _, x := range scoreFloors(d, rates, run) {
		others := bots[x.f.Depth]
		row := []string{fmt.Sprint(x.f.Depth), fmt.Sprint(x.f.Turn), fmt.Sprint(len(others))}
		for i, m := range measures {
			v, ok := x.measure(m)
			if !ok {
				row = append(row, "-", "-")
				continue
			}
			below, n := 0.0, 0
			for _, o := range others {
				ov, ok := o.measure(m)
				if !ok {
					continue
				}
				n++
				switch {
				case ov < v:
					below++
				case ov == v:
					below += 0.5
				}
			}
			rank := "-"
			if n > 0 {
				r := 100 * below / float64(n)
				rank = fmt.Sprintf("%.0f", r)
				ranks[i] = append(ranks[i], r)
			}
			row = append(row, num(v), rank)
		}
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	fmt.Fprintln(w, "\n# median rank by measure over the floors (50: as the bots)")
	for i, m := range measures {
		fmt.Fprintf(w, "%s\t%s\n", m.name, num(quantile(ranks[i], 0.5)))
	}
	return nil
}
