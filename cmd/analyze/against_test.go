package main

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// TestRateRange: the range holds the true difference about 95 times in 100,
// worked out over every outcome, near 0% too.
func TestRateRange(t *testing.T) {
	const n = 100
	binomial := func(p float64) []float64 {
		v := make([]float64, n+1)
		for k := range v {
			a, _ := math.Lgamma(n + 1)
			b, _ := math.Lgamma(float64(k + 1))
			c, _ := math.Lgamma(float64(n - k + 1))
			v[k] = math.Exp(a - b - c + float64(k)*math.Log(p) + float64(n-k)*math.Log(1-p))
		}
		return v
	}
	for _, c := range []struct{ p, q float64 }{{0.84, 0.84}, {0.84, 0.7}, {0.05, 0.05}, {0.05, 0.15}, {0.3, 0.5}} {
		a, b := binomial(c.p), binomial(c.q)
		held := 0.0
		for i, x := range a {
			for j, y := range b {
				if lo, hi := rateRange(i, n, j, n); lo <= c.q-c.p && c.q-c.p <= hi {
					held += x * y
				}
			}
		}
		if held < 0.94 || held > 0.985 {
			t.Errorf("%v and %v: held %.3f of the time", c.p, c.q, held)
		}
	}
	// (The table of Newcombe 1998, method 10: 56/70 and 48/80.)
	if lo, hi := rateRange(48, 80, 56, 70); math.Abs(lo-0.0524) > 0.0001 || math.Abs(hi-0.3339) > 0.0001 {
		t.Errorf("56/70 less 48/80: %.4f to %.4f", lo, hi)
	}
	// (The usual number for 50% and 60%.)
	if n := runsToTell(0.5, 0.6); n < 385 || n > 390 {
		t.Errorf("%d runs to tell 50%% and 60%% apart", n)
	}
}

// TestCompareRuns: a difference larger than the draw is told, one within it
// is not.
func TestCompareRuns(t *testing.T) {
	d, err := rogue.LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	of := func(cleared int) []rogue.BotRun {
		rs := make([]rogue.BotRun, 100)
		for i := range rs {
			rs[i] = rogue.BotRun{Depth: 23}
			if i < cleared {
				rs[i] = rogue.BotRun{Depth: 30, Cleared: true}
			}
		}
		return rs
	}
	for _, c := range []struct {
		now         int
		want, never string
	}{
		{82, "=> cannot tell", "for the bot"},
		{84, "=> cannot tell", "runs each would"},
		{60, "=> harder for the bot", "cannot tell"},
		{98, "=> easier for the bot", "cannot tell"},
	} {
		var b bytes.Buffer
		compareRuns(&b, "HEAD", d, d, rogue.BotCareful, of(84), of(c.now))
		got := b.String()
		if !strings.Contains(got, c.want) || strings.Contains(got, c.never) {
			t.Errorf("84 and %d of 100:\n%s", c.now, got)
		}
		if !strings.Contains(got, "  21-25F        16/100  16%") {
			t.Errorf("no deaths by floors:\n%s", got)
		}
	}
}
