package main

import (
	"fmt"
	"io"
	"math"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// The runs of two dungeons, or of one before and after an edit of its data
// (-against), beside each other, and whether the difference may be of the
// draw alone (Shougo 2026-12-26).
//
// The runs are not paired by their seeds: an edit of any data file changes
// the floors of every seed (Dungeon.Hash), so the run i before and the run
// i after are no closer than two others. (Cave with a dragon more on
// 18-20F, 100 runs each: 28 of the pairs ended differently, as many as of
// two draws of 84% and 82%.)

// z95 is how many standard deviations a range of 95% reaches to each side;
// zPower how many more the runs needed (runsToTell) leave, to find a
// difference 4 times in 5.
const (
	z95    = 1.96
	zPower = 0.84
)

// wilson is the range of 95% of the chance of which k of n came out (the
// score interval of Wilson: right near 0% and 100% too).
func wilson(k, n int) (lo, hi float64) {
	p, m := float64(k)/float64(n), float64(n)
	mid := (p + z95*z95/(2*m)) / (1 + z95*z95/m)
	half := z95 / (1 + z95*z95/m) * math.Sqrt(p*(1-p)/m+z95*z95/(4*m*m))
	return max(mid-half, 0), min(mid+half, 1)
}

// rateRange is the range of 95% of the difference of two chances, the
// second less the first, of which k1 of n1 and k2 of n2 came out
// (Newcombe's, from the two of wilson).
func rateRange(k1, n1, k2, n2 int) (lo, hi float64) {
	p1, p2 := float64(k1)/float64(n1), float64(k2)/float64(n2)
	l1, h1 := wilson(k1, n1)
	l2, h2 := wilson(k2, n2)
	d := p2 - p1
	return d - math.Hypot(p2-l2, h1-p1), d + math.Hypot(h2-p2, p1-l1)
}

// meanRange is the difference of the means of two samples, the second less
// the first, and its range of 95%.
func meanRange(a, b []float64) (d, lo, hi float64) {
	ma, va := meanVar(a)
	mb, vb := meanVar(b)
	half := z95 * math.Sqrt(va/float64(len(a))+vb/float64(len(b)))
	return mb - ma, mb - ma - half, mb - ma + half
}

// meanVar are the mean and the variance of v.
func meanVar(v []float64) (mean, variance float64) {
	for _, x := range v {
		mean += x
	}
	mean /= float64(len(v))
	for _, x := range v {
		variance += (x - mean) * (x - mean)
	}
	return mean, variance / float64(max(len(v)-1, 1))
}

// runsToTell is about how many runs of each it takes to tell the chances p
// and q apart 4 times in 5, if they are those.
func runsToTell(p, q float64) int {
	m := (p + q) / 2
	s := z95*math.Sqrt(2*m*(1-m)) + zPower*math.Sqrt(p*(1-p)+q*(1-q))
	return int(math.Ceil(s * s / ((p - q) * (p - q))))
}

// about is n rounded to two digits, up.
func about(n int) int {
	unit := 1
	for n/unit >= 100 {
		unit *= 10
	}
	return (n + unit - 1) / unit * unit
}

// told says whether the range tells a difference from none.
func told(lo, hi float64) string {
	if lo > 0 || hi < 0 {
		return "differs"
	}
	return "cannot tell"
}

// bandWidth is how many floors a line of the deaths is for: 10 lines at most.
func bandWidth(floors int) int {
	for _, b := range []int{1, 2, 5, 10} {
		if floors <= 10*b {
			return b
		}
	}
	return 20
}

// compareRuns prints the runs of the bot s on old and on d beside each
// other, and what they tell. name is what -against says.
func compareRuns(w io.Writer, name string, old, d *rogue.Dungeon, s rogue.BotStyle, was, now []rogue.BotRun) {
	fmt.Fprintf(w, "== %s, bot %v, %d runs each: before (%s) and after\n", d.Name, s, len(now), name)
	cleared := func(r rogue.BotRun) bool { return r.Cleared }
	k1, k2, n1, n2 := runs(was).count(cleared), runs(now).count(cleared), len(was), len(now)
	p1, p2 := float64(k1)/float64(n1), float64(k2)/float64(n2)
	lo, hi := rateRange(k1, n1, k2, n2)

	fmt.Fprintf(w, "%-14s %12s %12s   %s\n", "", "before", "after", "difference (range of 95%)")
	fmt.Fprintf(w, "%-14s %12s %12s   %+.1f points (%+.1f to %+.1f): %s\n", "cleared",
		fmt.Sprintf("%.1f%%", 100*p1), fmt.Sprintf("%.1f%%", 100*p2), 100*(p2-p1), 100*lo, 100*hi, told(lo, hi))
	depths := func(rs []rogue.BotRun) (v []float64) {
		for _, r := range rs {
			v = append(v, float64(r.Depth))
		}
		return v
	}
	a, b := depths(was), depths(now)
	m1, _ := meanVar(a)
	m2, _ := meanVar(b)
	dm, dlo, dhi := meanRange(a, b)
	fmt.Fprintf(w, "%-14s %12.1f %12.1f   %+.1f floors (%+.1f to %+.1f): %s\n", "floor reached", m1, m2, dm, dlo, dhi, told(dlo, dhi))

	fmt.Fprintln(w, "fell / reached the first floor of (not judged: a few of many lines always differ)")
	first, last := min(old.FirstFloor(), d.FirstFloor()), max(old.Floors, d.Floors)
	band := bandWidth(last - first + 1)
	for from := first - (first-1)%band; from <= last; from += band {
		to := min(from+band-1, last)
		label := fmt.Sprintf("  %d-%dF", from, to)
		if from == to {
			label = fmt.Sprintf("  %dF", from)
		}
		fmt.Fprintf(w, "%-14s %12s %12s\n", label, fell(was, from, to), fell(now, from, to))
	}

	switch {
	case lo > 0:
		fmt.Fprintf(w, "=> easier for the bot: cleared %.1f to %.1f points more often\n", 100*lo, 100*hi)
	case hi < 0:
		fmt.Fprintf(w, "=> harder for the bot: cleared %.1f to %.1f points less often\n", -100*hi, -100*lo)
	default:
		fmt.Fprintf(w, "=> cannot tell easier from harder: two draws of the same dungeon may differ as much\n   (the true change is likely within %+.1f to %+.1f points)\n", 100*lo, 100*hi)
		if k1*n2 != k2*n1 {
			fmt.Fprintf(w, "   if it is the %+.1f points seen, about %d runs each would tell it 4 times in 5 (-runs)\n", 100*(p2-p1), about(runsToTell(p1, p2)))
		}
	}
	fmt.Fprintln(w)
}

// fell is how many of the runs ended on the floors from to to, not cleared,
// of those that reached the first of them.
func fell(rs []rogue.BotRun, from, to int) string {
	reached, k := 0, 0
	for _, r := range rs {
		if r.Depth < from {
			continue
		}
		reached++
		if !r.Cleared && r.Depth <= to {
			k++
		}
	}
	if reached == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d %3.0f%%", k, reached, 100*float64(k)/float64(reached))
}
