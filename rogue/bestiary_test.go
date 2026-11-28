package rogue

import (
	"slices"
	"testing"
)

// TestBestiary: the list of the monsters of the floor shows the names of
// those monster_table.txt has on it, each once, in the order of the
// table; it costs no turn and is not recorded.
func TestBestiary(t *testing.T) {
	g := NewGame(cave(), "bestiary")
	turn := g.Turn
	if err := g.Do("monsters", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt == nil || g.Prompt.Title != "この階に出るモンスター（1F）" || g.Turn != turn || recorded("monsters") {
		t.Fatalf("prompt %+v, turn %d to %d", g.Prompt, turn, g.Turn)
	}
	var want []string
	for _, r := range g.Dungeon.MonsterRows {
		if r.First <= 1 && 1 <= r.Last && r.Weight > 0 {
			if name := g.Dungeon.Monster(r.ID).Name; !slices.Contains(want, name) {
				want = append(want, name)
			}
		}
	}
	if !slices.Equal(g.Prompt.Choices, want) || !slices.Contains(want, "鼠") || slices.Contains(want, "大鼠") {
		t.Errorf("names %q, want %q", g.Prompt.Choices, want)
	}
}
