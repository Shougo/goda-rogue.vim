package main

import (
	"math"
	"testing"
)

// TestQuantile: as R's default (type 7).
func TestQuantile(t *testing.T) {
	vs := []float64{4, 1, 3, 2}
	for q, want := range map[float64]float64{0: 1, 0.25: 1.75, 0.5: 2.5, 0.75: 3.25, 1: 4} {
		if got := quantile(vs, q); got != want {
			t.Errorf("quantile %v = %v, want %v", q, got, want)
		}
	}
	if !math.IsNaN(quantile(nil, 0.5)) {
		t.Error("quantile of none is not NaN")
	}
	if num(math.NaN()) != "-" || num(3) != "3" || num(2.5) != "2.50" {
		t.Error("num")
	}
}
