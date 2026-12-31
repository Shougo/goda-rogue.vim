package rogue

import (
	"strings"
	"testing"
)

// TestEarlyEXP: a monster that comes within the turns of 湧きの経験値 gives
// its EXP, however late it falls, but drops nothing; one that comes later,
// or called by a bracelet of 魔物呼び, gives none (Shougo 2026-12-31).
func TestEarlyEXP(t *testing.T) {
	for _, c := range []struct {
		name         string
		limit, came  int
		called, want bool
	}{
		{"on the last turn", 300, 300, false, true},
		{"a turn late", 300, 301, false, false},
		{"called", 300, 40, true, false},
		{"no such rule", 0, 40, false, false},
	} {
		g, _ := roomGame(t, 8, 5)
		g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.SpawnEXPTurns, r.DropRate = c.limit, 100 })
		g.FloorTurns = c.came
		m := g.spawn(kind("ryu1"), c.called)
		if m == nil {
			t.Fatalf("%s: no room", c.name)
		}
		if text := strings.Join(g.monsterLines(m), "\n"); strings.Contains(text, "経験値 0") == c.want {
			t.Errorf("%s: looking at it says %q", c.name, text)
		}
		g.FloorTurns = 700
		items, exp := len(g.Items), g.EXP
		g.kill(m, nil, true, true)
		if got := g.EXP - exp; got != 0 != c.want || c.want && got != m.EXP {
			t.Errorf("%s: %d EXP of %d", c.name, got, m.EXP)
		}
		if n := len(g.Items) - items; n != 0 && !c.called {
			t.Errorf("%s: %d items dropped", c.name, n)
		}
		if strings.Contains(g.Message, "経験値") == c.want {
			t.Errorf("%s: %q", c.name, g.Message)
		}
	}
}

// TestEarlyMimic: a mimic that hides among the items after the floor began
// gives its EXP by the turn it came, not the turn it shows itself.
func TestEarlyMimic(t *testing.T) {
	for came, want := range map[int]bool{300: true, 301: false} {
		g, _ := roomGame(t, 8, 5)
		g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.SpawnEXPTurns = 300 })
		g.Items, g.FloorTurns = nil, came
		def := kind("bake1")
		a, _ := mimicOf(def)
		for range 50 {
			if len(g.Items) == 0 {
				g.spawnHidden(def, a)
			}
		}
		if len(g.Items) == 0 {
			t.Fatal("no mimic came")
		}
		g.FloorTurns = 500
		it := g.Items[0]
		g.showUp(it)
		m := g.Monsters[len(g.Monsters)-1]
		if !m.Spawned || m.barren() == want {
			t.Errorf("came on %d: spawned %v, barren %v", came, m.Spawned, m.barren())
		}
	}
}
