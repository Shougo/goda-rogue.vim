package rogue

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// TestBraceletRules: in 腕輪の迷宮 every bracelet is known as it is made
// (腕輪の識別 済み), no other item is, and those that do good are twice as
// strong (腕輪の強さ 200), those that harm as elsewhere.
func TestBraceletRules(t *testing.T) {
	d, err := LoadBuiltin("udewa")
	if err != nil {
		t.Fatal(err)
	}
	base := cave()
	for id, times := range map[string]int{"chikara": 2, "shiawase": 2, "ishukushou": 2, "kehai": 2,
		"tsuukon": 1, "takatobiu": 1, "bakuhatsu": 1, "taranagashi": 1, "kanetare": 1} {
		if got, want := d.Item(id).Strength, times*base.Item(id).Strength; got != want {
			t.Errorf("%s: strength %d, want %d", id, got, want)
		}
	}
	g := NewGame(d, "bracelets")
	if !g.identified["chikara"] || g.identified["yakusou"] {
		t.Error("want the bracelets known, not the grasses")
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		if it := g.newItem(rng, Point{}); it.Def.Category == CategoryBracelet && !it.Known {
			t.Fatalf("%s: its curse not known", it.Def.ID)
		}
	}
	// 会心の腕輪: the ability of the seal, twice; on a weapon, once.
	seal := d.Seal(d.Item("kaishinu").Seal)
	g.Inventory = nil
	g.Inventory = append(g.Inventory, &Item{Def: d.Item("kaishinu"), Equipped: true, Known: true})
	if got := g.sealStrength(SealCrit); got != 2*seal.Strength {
		t.Errorf("会心の腕輪: %d, want %d", got, 2*seal.Strength)
	}
	g.Inventory = []*Item{{Def: d.Item("kaishin"), Equipped: true, Known: true}}
	if got := g.sealStrength(SealCrit); got != seal.Strength {
		t.Errorf("a weapon of 会心: %d, want %d", got, seal.Strength)
	}
}

// TestBotPicksStrongBracelets: where the bracelets are known, the bot
// keeps the best one not worn, and wears the two that do the most, not the
// wards.
func TestBotPicksStrongBracelets(t *testing.T) {
	d, err := LoadBuiltin("udewa")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d, "strong")
	g.Monsters = nil
	add := func(id string) *Item {
		def := d.Item(id)
		it := &Item{Def: def, Glyph: def.Glyph, Known: true}
		g.Inventory = append(g.Inventory, it)
		return it
	}
	ward, sense, strong := add("suiminyoke"), add("kehai"), add("shiawase")
	if !uselessBracelet(g, ward) || !uselessBracelet(g, sense) || uselessBracelet(g, strong) {
		t.Error("want しあわせ kept, the others given up")
	}
	b := NewBot(BotCareful, 1)
	for range 20 {
		var action string
		var args []string
		if g.Prompt != nil {
			action, args = b.Next(g)
		} else if action, args = b.bracelet(g, nil); action == "" {
			break
		}
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		g.Monsters = nil
	}
	if worn := g.bracelets(); len(worn) != 2 || !slices.Contains(worn, strong) || !slices.Contains(worn, sense) {
		t.Errorf("wears %d, want しあわせ and 気配察知", len(worn))
	}
}
