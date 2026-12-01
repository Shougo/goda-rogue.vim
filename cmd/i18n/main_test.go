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
	data, err := DataKeys(filepath.Join("..", "..", "rogue"))
	if err != nil {
		t.Fatal(err)
	}
	keys = append(keys, data...)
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

// TestDataKeys: the descriptions of the data are found, of a dungeon, a
// challenge and a problem (the monsters of the built-in dungeons have
// none yet).
func TestDataKeys(t *testing.T) {
	keys, err := DataKeys(filepath.Join("..", "..", "rogue"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"30階を目指す、持ち込みなしの素潜りダンジョン。",
		"復活の草で生き返らない。",
		"子熊にはかなわない。草を一本使って、階段にたどり着こう。",
	} {
		if !slices.Contains(keys, k) {
			t.Errorf("no %q", k)
		}
	}
}
