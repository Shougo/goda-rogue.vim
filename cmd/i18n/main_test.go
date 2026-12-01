package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestNoStale: every message of the English catalog is one the code says
// (a message changed in Japanese leaves its translation behind).
func TestNoStale(t *testing.T) {
	keys, err := Keys(filepath.Join("..", "..", "rogue"))
	if err != nil {
		t.Fatal(err)
	}
	have, err := catalog(filepath.Join("..", "..", "rogue", "lang", "en.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for k := range have {
		if !slices.Contains(keys, k) {
			t.Errorf("stale: %q", k)
		}
	}
}
