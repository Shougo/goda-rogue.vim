package main

import (
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// The audit of the design (Shougo 2026-12-13,
// claude/design-principles-audit-2026-12-13.md): the shapes of what the
// runs did, with no line drawn; nothing of the game changed.
//
//   - grinding: by floor left, the turns stayed, the kills, the levels
//     and the items gained, and how the score of the deck grew in the
//     second half of the stay, by 100 turns: by the player's strength
//     (level, max HP, attack, defense) or by the cards (auditGrind);
//   - bracelets: by kind and band of auditBand floors, the share of the
//     turns worn, the effects, and how many of the runs that cleared and
//     of those that died wore it (auditBracelets);
//   - the hand at death: healing left or not, answers left or not
//     (auditDeaths).
//
// An answer is a card known whose kind answers some fights by the rates
// of the deck (DeckRates); an empty staff is none.

// auditBand is how many floors a band of -audit is for the bracelets
// and the deaths (as the spec: 1-10F, 11-20F...).
const auditBand = 10

// printAudit prints the three parts of the audit of rs on d.
func printAudit(w io.Writer, d *rogue.Dungeon, s rogue.BotStyle, rs []rogue.BotRun) {
	rates := rogue.BuiltinDeckRates(d.ID)
	fmt.Fprintf(w, "# audit %s %v: %d runs, %d cleared\n", d.ID, s, len(rs), count(rs, func(r rogue.BotRun) bool { return r.Cleared }))
	auditGrind(w, rates, rs)
	auditBracelets(w, d, rs)
	auditDeaths(w, d, rates, rs)
}

func count(rs []rogue.BotRun, f func(rogue.BotRun) bool) int {
	n := 0
	for _, r := range rs {
		if f(r) {
			n++
		}
	}
	return n
}

// stayed is the turns the run r stayed on its floor i.
func stayed(r rogue.BotRun, i int) int {
	if i+1 < len(r.Floors) {
		return r.Floors[i+1].Turn - r.Floors[i].Turn
	}
	return r.Turns - r.Floors[i].Turn
}

// snapScore is the score of the hand of the player s on the floor depth
// by rates (the lesser of against one and against many, as the bots
// score), with the HP full: the HP of the moment is not what a stay
// grows.
func snapScore(rates *rogue.DeckRates, defenseK, depth int, s rogue.BotSnap, cards []rogue.DeckCard) float64 {
	hand := rogue.DeckHand{Cards: cards, Depth: depth, MaxHP: s.MaxHP, Attack: s.Attack, Defense: s.Defense, Gear: true, HP: s.MaxHP, Regen: s.Regen, DefenseK: defenseK}
	one, many := rates.HandScores(hand)
	return min(one, many)
}

// grindFloor is a floor left (not the last of its run), for auditGrind.
type grindFloor struct {
	depth, turns, kills, levels, items int
	// The second half of the stay: its turns, and the score of the deck
	// grown by 100 of them, in all, by the player's strength (the cards
	// of the middle, the player of the end), and by the cards.
	half                  int
	grown, strong, played float64
}

// auditGrind prints the floors left, by band of curveBand floors: the
// quantiles of the turns stayed, the kills, the levels, the items gained
// (picked up less used), and of the growth of the deck by 100 turns in
// the second half of the stay; then, by quarter of the turns stayed in
// the band, the means, to see whether a longer stay buys strength or
// cards.
func auditGrind(w io.Writer, rates *rogue.DeckRates, rs []rogue.BotRun) {
	var fs []grindFloor
	for _, r := range rs {
		for i := 0; i+1 < len(r.Floors); i++ {
			f, next := r.Floors[i], r.Floors[i+1]
			g := grindFloor{depth: f.Depth, turns: stayed(r, i), kills: f.Kills, levels: next.Level - f.Level}
			for _, n := range f.Picked {
				g.items += n
			}
			for _, n := range f.Used {
				g.items -= n
			}
			if f.Mid != nil && rates != nil {
				end := rogue.BotSnap{Turn: next.Turn, Level: next.Level, MaxHP: next.MaxHP, Attack: next.Attack, Defense: next.Defense, Hand: next.Hand, Regen: next.Regen}
				g.half = end.Turn - f.Mid.Turn
				if g.half > 0 {
					mid := snapScore(rates, f.DefenseK, f.Depth, *f.Mid, f.Mid.Hand)
					strong := snapScore(rates, f.DefenseK, f.Depth, end, f.Mid.Hand)
					all := snapScore(rates, f.DefenseK, f.Depth, end, end.Hand)
					per := 100 / float64(g.half)
					g.grown, g.strong, g.played = (all-mid)*per, (strong-mid)*per, (all-strong)*per
				}
			}
			fs = append(fs, g)
		}
	}
	fmt.Fprintln(w, "## grind: floors left, by band (q10/q50/q90/max; deck by 100 turns of the second half, HP full)")
	fmt.Fprintln(w, strings.Join([]string{"band", "floors", "turns_q50", "turns_q90", "turns_q99", "turns_max", "kills_q50", "kills_q90", "levels_q50", "levels_q90", "levels_max", "items_q10", "items_q50", "items_q90",
		"half_q50", "grown_q10", "grown_q50", "grown_q90", "grown_mean", "strong_q90", "strong_mean", "cards_q10", "cards_q90", "cards_mean"}, "\t"))
	bands := map[int][]grindFloor{}
	for _, g := range fs {
		bands[bandOf(g.depth, curveBand)] = append(bands[bandOf(g.depth, curveBand)], g)
	}
	for _, lo := range slices.Sorted(maps.Keys(bands)) {
		b := bands[lo]
		of := func(f func(grindFloor) float64) []float64 {
			var vs []float64
			for _, g := range b {
				vs = append(vs, f(g))
			}
			return vs
		}
		turns := of(func(g grindFloor) float64 { return float64(g.turns) })
		kills := of(func(g grindFloor) float64 { return float64(g.kills) })
		levels := of(func(g grindFloor) float64 { return float64(g.levels) })
		items := of(func(g grindFloor) float64 { return float64(g.items) })
		var half, grown, strong, played []float64
		for _, g := range b {
			if g.half > 0 {
				half = append(half, float64(g.half))
				grown = append(grown, g.grown)
				strong = append(strong, g.strong)
				played = append(played, g.played)
			}
		}
		row := []string{fmt.Sprintf("%d-%d", lo, lo+curveBand-1), fmt.Sprint(len(b)),
			num(quantile(turns, 0.5)), num(quantile(turns, 0.9)), num(quantile(turns, 0.99)), num(slices.Max(turns)),
			num(quantile(kills, 0.5)), num(quantile(kills, 0.9)),
			num(quantile(levels, 0.5)), num(quantile(levels, 0.9)), num(slices.Max(levels)),
			num(quantile(items, 0.1)), num(quantile(items, 0.5)), num(quantile(items, 0.9)),
			num(quantile(half, 0.5)), num3(quantile(grown, 0.1)), num3(quantile(grown, 0.5)), num3(quantile(grown, 0.9)), num3(mean(grown)),
			num3(quantile(strong, 0.9)), num3(mean(strong)), num3(quantile(played, 0.1)), num3(quantile(played, 0.9)), num3(mean(played))}
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	// By quarter of the stay in the band: does a long stay buy more?
	fmt.Fprintln(w, "## grind: by quarter of the turns stayed in the band (means; deck: change of the score from the middle to the end, not by 100 turns)")
	fmt.Fprintln(w, strings.Join([]string{"band", "quarter", "floors", "turns_lo", "turns_hi", "turns", "kills", "levels", "items", "deck", "deck_strong", "deck_cards"}, "\t"))
	for _, lo := range slices.Sorted(maps.Keys(bands)) {
		b := slices.Clone(bands[lo])
		slices.SortStableFunc(b, func(x, y grindFloor) int { return x.turns - y.turns })
		for q := range 4 {
			part := b[len(b)*q/4 : len(b)*(q+1)/4]
			if len(part) == 0 {
				continue
			}
			var t, k, l, it, dk, ds, dc float64
			for _, g := range part {
				t += float64(g.turns)
				k += float64(g.kills)
				l += float64(g.levels)
				it += float64(g.items)
				per := float64(g.half) / 100
				dk += g.grown * per
				ds += g.strong * per
				dc += g.played * per
			}
			n := float64(len(part))
			fmt.Fprintf(w, "%d-%d\tQ%d\t%d\t%d\t%d\t%.0f\t%.2f\t%.2f\t%.2f\t%.3f\t%.3f\t%.3f\n", lo, lo+curveBand-1, q+1, len(part), part[0].turns, part[len(part)-1].turns,
				t/n, k/n, l/n, it/n, dk/n, ds/n, dc/n)
		}
	}
}

// bandOf is the first floor of the band of size floors depth is in.
func bandOf(depth, size int) int { return depth - (depth-1)%size }

func mean(vs []float64) float64 {
	if len(vs) == 0 {
		return math.NaN()
	}
	t := 0.0
	for _, v := range vs {
		t += v
	}
	return t / float64(len(vs))
}

// num3 is num with three decimals.
func num3(v float64) string {
	if math.IsNaN(v) {
		return "-"
	}
	return fmt.Sprintf("%.3f", v)
}

// auditBracelets prints, by band of auditBand floors and kind of
// bracelet worn in it: the share of the turns of the band it was worn
// (of all the runs), the runs that wore it, its effects by 100 turns
// worn and the floors it had one on; of the runs that cleared and of
// those that died later (in the band or deeper), the share that wore it
// in the band; the share of the runs wearing it, and of the others, that
// died in the band; and the deaths with it worn.
func auditBracelets(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	type use struct {
		worn, fired, had int
		runs             int
		wornCleared      int // runs that wore it in the band and cleared
		wornDied         int // ... and died, in the band or deeper
		wornDiedIn       int // ... and died in the band
		endWorn          int // deaths in the band with it worn
	}
	type band struct {
		turns, runs, cleared, died, diedIn int
		kinds                              map[string]*use
	}
	bands := map[int]*band{}
	for _, r := range rs {
		inBand := map[int]map[string]bool{}
		for i, f := range r.Floors {
			lo := bandOf(f.Depth, auditBand)
			b := bands[lo]
			if b == nil {
				b = &band{kinds: map[string]*use{}}
				bands[lo] = b
			}
			if inBand[lo] == nil {
				inBand[lo] = map[string]bool{}
			}
			b.turns += stayed(r, i)
			for id, n := range f.Worn {
				u := b.kinds[id]
				if u == nil {
					u = &use{}
					b.kinds[id] = u
				}
				u.worn += n
				if n > 0 {
					inBand[lo][id] = true
				}
			}
			for id, n := range f.Fired {
				if u := b.kinds[id]; u != nil {
					u.fired += n
				}
			}
			for id, had := range f.Had {
				if u := b.kinds[id]; u != nil && had {
					u.had++
				}
			}
		}
		for lo, worn := range inBand {
			b := bands[lo]
			b.runs++
			diedIn := !r.Cleared && bandOf(r.Depth, auditBand) == lo
			switch {
			case r.Cleared:
				b.cleared++
			default:
				b.died++
			}
			if diedIn {
				b.diedIn++
			}
			for id := range worn {
				u := b.kinds[id]
				u.runs++
				switch {
				case r.Cleared:
					u.wornCleared++
				default:
					u.wornDied++
				}
				if diedIn {
					u.wornDiedIn++
				}
			}
			if diedIn {
				for _, id := range r.EndBracelets {
					if u := b.kinds[id]; u != nil {
						u.endWorn++
					}
				}
			}
		}
	}
	fmt.Fprintln(w, "## bracelets: by band of 10 floors and kind worn (cleared/died: share of those runs that wore it in the band; died_in: of the runs that wore it, of the others)")
	fmt.Fprintln(w, strings.Join([]string{"band", "runs", "cleared", "died", "bracelet", "name", "turns_share", "runs_wore", "fired_per100", "floors_had", "wore_cleared", "wore_died", "gap", "died_in_wore", "died_in_not", "deaths_worn"}, "\t"))
	for _, lo := range slices.Sorted(maps.Keys(bands)) {
		b := bands[lo]
		ids := slices.Collect(maps.Keys(b.kinds))
		slices.SortFunc(ids, func(x, y string) int { return b.kinds[y].worn - b.kinds[x].worn })
		for _, id := range ids {
			u := b.kinds[id]
			if u.runs == 0 {
				continue
			}
			name := id
			if def := d.Item(id); def != nil {
				name = def.Name
			}
			share := func(n, of int) string {
				if of == 0 {
					return "-"
				}
				return fmt.Sprintf("%.3f", float64(n)/float64(of))
			}
			wc, wd := float64(u.wornCleared)/float64(max(b.cleared, 1)), float64(u.wornDied)/float64(max(b.died, 1))
			gap := "-"
			if b.cleared > 0 && b.died > 0 {
				gap = fmt.Sprintf("%+.3f", wc-wd)
			}
			fmt.Fprintf(w, "%d-%d\t%d\t%d\t%d\t%s\t%s\t%s\t%d\t%.2f\t%d\t%s\t%s\t%s\t%s\t%s\t%d\n", lo, lo+auditBand-1, b.runs, b.cleared, b.died, id, name,
				share(u.worn, b.turns), u.runs, 100*float64(u.fired)/float64(max(u.worn, 1)), u.had,
				share(u.wornCleared, b.cleared), share(u.wornDied, b.died), gap,
				share(u.wornDiedIn, u.runs), share(b.diedIn-u.wornDiedIn, b.runs-u.runs), u.endWorn)
		}
	}
}

// answerShare is the share of the fights, against one or against many
// (the more), a kind must answer by the rates of the deck to count as an
// answer in auditDeaths: in the rates every item answers a few fights of
// nothing in particular (far: food and the like 0.15-0.3%, cave up to
// 2%), and 1% is above those of far. A definition, not a judgement: the
// best answer left is printed by share too.
const answerShare = 0.01

// answerBuckets are the bounds of the shares of the best answer left at
// death (auditDeaths).
var answerBuckets = []float64{0, 0.01, 0.05, 0.1, 0.2, 0.3, 0.5}

// auditDeaths prints the hand of the runs that died, by band of auditBand
// floors and kind of death: healing left (grasses of healing known, room
// in pots of healing) or not, answers left (cards known, not food nor of
// healing, of a kind that answers answerShare of the fights or more by
// the rates of the deck) or not; how many of each held cards not known;
// the best answer left, by its share of the fights; and the answers left
// in the deaths with no healing, by kind.
func auditDeaths(w io.Writer, d *rogue.Dungeon, rates *rogue.DeckRates, rs []rogue.BotRun) {
	type key struct {
		lo    int
		cause string
	}
	const (
		heal0 = iota // answers, no healing: healing the bottleneck
		ans0         // healing, no answers: answers the bottleneck
		both0        // neither
		both         // both left
	)
	names := []string{"no_heal", "no_answer", "neither", "both"}
	type tally struct {
		n, unknown [4]int
		runs       int
	}
	ts := map[key]*tally{}
	add := func(k key, c int, unknown bool) {
		t := ts[k]
		if t == nil {
			t = &tally{}
			ts[k] = t
		}
		t.runs++
		t.n[c]++
		if unknown {
			t.unknown[c]++
		}
	}
	rate := func(id string) float64 {
		if rates == nil {
			return 0
		}
		if def := d.Item(id); def != nil && def.Category == rogue.CategoryFood {
			return 0
		}
		return max(rates.One[id], rates.ManyRate[id])
	}
	// The best answer left, by bucket, with healing left and without.
	best := [2][]int{make([]int, len(answerBuckets)+1), make([]int, len(answerBuckets)+1)}
	// The answers left in the deaths with no healing, by kind; and those
	// deaths with an answer against many.
	leftKinds, leftMany, noHeal := map[string]int{}, 0, 0
	split := &noHealSplit{byBand: map[int]*[splitKinds]int{}, unused: map[string]int{}}
	for _, r := range rs {
		if r.Cleared || r.Cause == "unfinished" {
			continue
		}
		heals, answers, unknown, top := r.EndPotHeals, 0, false, 0.0
		var kinds []string
		many := false
		// (An empty staff answers nothing, known or not: its card is
		// skipped, one by kind.)
		empty := slices.Clone(r.EndEmpty)
		for _, c := range r.EndHand {
			if len(c.Kinds) != 1 {
				unknown = true
				continue
			}
			id := c.Kinds[0]
			if i := slices.Index(empty, id); i >= 0 {
				empty = slices.Delete(empty, i, i+1)
				continue
			}
			if len(c.Heals) > 0 && c.Heals[0] > 0 {
				heals++
				continue
			}
			top = max(top, rate(id))
			if rate(id) >= answerShare {
				answers++
				kinds = append(kinds, id)
				many = many || rates.ManyRate[id] >= answerShare
			}
		}
		b := 0
		for b < len(answerBuckets) && top > answerBuckets[b] {
			b++
		}
		if heals > 0 {
			best[1][b]++
		} else {
			best[0][b]++
		}
		if heals == 0 && answers > 0 {
			splitNoHeal(split, r, kinds)
			noHeal++
			for _, id := range kinds {
				leftKinds[id]++
			}
			if many {
				leftMany++
			}
		}
		c := both
		switch {
		case heals == 0 && answers == 0:
			c = both0
		case heals == 0:
			c = heal0
		case answers == 0:
			c = ans0
		}
		lo := bandOf(r.Depth, auditBand)
		add(key{lo, r.Cause}, c, unknown)
		add(key{lo, "all"}, c, unknown)
		add(key{0, r.Cause}, c, unknown)
		add(key{0, "all"}, c, unknown)
	}
	fmt.Fprintf(w, "## deaths: the hand at death, by band of 10 floors and cause (an answer: %.0f%% of the fights or more); (u) of them held cards not known\n", 100*answerShare)
	head := []string{"band", "cause", "deaths"}
	for _, n := range names {
		head = append(head, n, n+"_share", n+"_u")
	}
	fmt.Fprintln(w, strings.Join(head, "\t"))
	keys := slices.Collect(maps.Keys(ts))
	slices.SortFunc(keys, func(x, y key) int {
		if x.lo != y.lo {
			return x.lo - y.lo
		}
		return strings.Compare(x.cause, y.cause)
	})
	for _, k := range keys {
		t := ts[k]
		band := "all"
		if k.lo > 0 {
			band = fmt.Sprintf("%d-%d", k.lo, k.lo+auditBand-1)
		}
		row := []string{band, k.cause, fmt.Sprint(t.runs)}
		for c := range names {
			row = append(row, fmt.Sprint(t.n[c]), fmt.Sprintf("%.3f", float64(t.n[c])/float64(t.runs)), fmt.Sprint(t.unknown[c]))
		}
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	fmt.Fprintln(w, "## deaths: the best answer left (the share of the fights its kind answers, the more of against one and many), healing left or not")
	fmt.Fprintln(w, "best\tno_heal\theal")
	for b := range best[0] {
		label := "0"
		switch {
		case b == len(answerBuckets):
			label = fmt.Sprintf(">%.2f", answerBuckets[b-1])
		case b > 0:
			label = fmt.Sprintf("%.2f-%.2f", answerBuckets[b-1], answerBuckets[b])
		}
		fmt.Fprintf(w, "%s\t%d\t%d\n", label, best[0][b], best[1][b])
	}
	split.print(w, d)
	fmt.Fprintf(w, "## deaths with no healing but answers: %d; with an answer against many: %d; the answers left (cards, by kind; one against one, many against many: the rates of the deck)\n", noHeal, leftMany)
	fmt.Fprintln(w, "kind\tname\tcards\tone\tmany")
	for _, id := range top(leftKinds, 25) {
		name := id
		if def := d.Item(id); def != nil {
			name = def.Name
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%.3f\t%.3f\n", id, name, leftKinds[id], rates.One[id], rates.ManyRate[id])
	}
}

// noHealSplit splits the deaths with no healing but answers left
// (Shougo 2026-12-13: did the bot not use them, or did they not fit?):
// starving at the end (fullness 0: the HP drained), else by the fight
// died in, as the bot reckons it (HandFight, with -hands): none (no
// danger seen in the turns before), and else whether an answer left
// would have lowered the chance of dying in it (HandFight.Best, had the
// bot held it known: fit) and whether the bot used items in it (used).
type noHealSplit struct {
	// By band of auditBand floors: the kinds of splitNames.
	byBand map[int]*[splitKinds]int
	// unused are the answers left that fitted, by kind; seeds some of
	// the runs of each kind of death, to trace (analyze -trace).
	unused map[string]int
	seeds  [splitKinds][]string
}

// auditHands says the runs of -audit were played with -hands (Bot.Hands).
var auditHands bool

// The kinds of the deaths of noHealSplit.
const (
	splitStarving = iota
	splitNoFight
	splitUsedFit
	splitUsedUnfit
	splitUnusedFit
	splitUnusedUnfit
	splitNoHands
	splitKinds
)

var splitNames = []string{"starving", "no_fight", "used_fit", "used_unfit", "unused_fit", "unused_unfit", "no_hands"}

func splitNoHeal(s *noHealSplit, r rogue.BotRun, kinds []string) {
	lo := bandOf(r.Depth, auditBand)
	if s.byBand[lo] == nil {
		s.byBand[lo] = &[splitKinds]int{}
	}
	var k int
	n := len(r.Hands)
	switch {
	case r.EndFed == 0:
		k = splitStarving
	case !auditHands:
		k = splitNoHands
	case n == 0 || !r.Hands[n-1].Died:
		k = splitNoFight
	default:
		f := r.Hands[n-1]
		fit := false
		for _, id := range kinds {
			if _, ok := f.Best[id]; ok {
				s.unused[id]++
				fit = true
			}
		}
		used := slices.ContainsFunc(r.UseTurns, func(t int) bool { return t >= f.Start })
		switch {
		case used && fit:
			k = splitUsedFit
		case used:
			k = splitUsedUnfit
		case fit:
			k = splitUnusedFit
		default:
			k = splitUnusedUnfit
		}
	}
	s.byBand[lo][k]++
	if len(s.seeds[k]) < 8 {
		s.seeds[k] = append(s.seeds[k], r.Seed)
	}
}

func (s *noHealSplit) print(w io.Writer, d *rogue.Dungeon) {
	fmt.Fprintln(w, "## deaths with no healing but answers: starving (fullness 0) / no danger seen before / in the fight died in, items used or not, an answer left lowering the chance of dying (fit) or not (HandFight, as the bot reckons)")
	fmt.Fprintln(w, "band\t"+strings.Join(splitNames, "\t"))
	var all [splitKinds]int
	for _, lo := range slices.Sorted(maps.Keys(s.byBand)) {
		row := []string{fmt.Sprintf("%d-%d", lo, lo+auditBand-1)}
		for k, n := range s.byBand[lo] {
			row = append(row, fmt.Sprint(n))
			all[k] += n
		}
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	row := []string{"all"}
	for _, n := range all {
		row = append(row, fmt.Sprint(n))
	}
	fmt.Fprintln(w, strings.Join(row, "\t"))
	for k, seeds := range s.seeds {
		if len(seeds) > 0 {
			fmt.Fprintf(w, "# %s: %s\n", splitNames[k], strings.Join(seeds, " "))
		}
	}
	fmt.Fprintln(w, "## the answers left that fitted the fight died in (cards, by kind)")
	for _, id := range top(s.unused, 20) {
		name := id
		if def := d.Item(id); def != nil {
			name = def.Name
		}
		fmt.Fprintf(w, "%s\t%s\t%d\n", id, name, s.unused[id])
	}
}
