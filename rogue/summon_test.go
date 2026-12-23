package rogue

import (
	"strings"
	"testing"
)

// summonGame is a game of 修羅の洞窟 with a summoner of rank in the
// player's room, sure to call, and a function that puts a monster out of
// the player's sight.
func summonGame(t *testing.T, id string) (*Game, *Monster, func(id string) *Monster) {
	t.Helper()
	g, r := roomGame(t, 10, 4)
	d, err := LoadBuiltin("shura")
	if err != nil {
		t.Fatal(err)
	}
	g.Dungeon = d
	m := place(g, d.Monster(id), Point{r.X + 6, r.Y})
	var far Point
	for y := range g.Level.H {
		for x := range g.Level.W {
			if p := (Point{x, y}); !g.sees(g.Player, p) {
				far = p
			}
		}
	}
	return g, m, func(id string) *Monster { return place(g, d.Monster(id), far) }
}

// calls is how many times m calls in many actions, those it calls sent
// back out of sight each time.
func calls(g *Game, m *Monster) int {
	n := 0
	back := map[*Monster]Point{}
	for _, f := range g.Monsters {
		back[f] = f.Pos
	}
	for range 400 {
		if g.summon(m) {
			n++
		}
		for f, p := range back {
			f.Pos = p
		}
	}
	return n
}

// TestSummon: a summoner warps a monster out of sight next to the player,
// which then waits an action.
func TestSummon(t *testing.T) {
	g, m, far := summonGame(t, "shoukan4")
	f := far("kuma1")
	for range 200 {
		if g.summon(m) {
			break
		}
	}
	if chebyshev(f.Pos, g.Player) != 1 || !f.waits {
		t.Errorf("at %v (the player %v), waits %v", f.Pos, g.Player, f.waits)
	}
	if !strings.Contains(g.Message, "召喚王は子熊を呼び寄せた！") {
		t.Errorf("not said: %q", g.Message)
	}
	if g.summon(m) {
		t.Error("called one the player sees")
	}
}

// TestSummonTimes: as many times as its rank.
func TestSummonTimes(t *testing.T) {
	for rank, id := range []string{"shoukan1", "shoukan2", "shoukan3", "shoukan4"} {
		g, m, far := summonGame(t, id)
		far("kuma1")
		if n := calls(g, m); n != rank+1 {
			t.Errorf("%s: called %d times, want %d", id, n, rank+1)
		}
		if supporter(m) {
			t.Errorf("%s: the bots still take it for one that calls", id)
		}
	}
}

// TestSummonWhom: not one asleep, one that stays, flees or summons, an
// ally or a shopkeeper; nor with the player out of its sight.
func TestSummonWhom(t *testing.T) {
	for _, c := range []struct {
		name, id string
		change   func(g *Game, m, f *Monster)
		want     bool
	}{
		{"awake", "kuma1", func(g *Game, m, f *Monster) {}, true},
		{"dozing", "kuma1", func(g *Game, m, f *Monster) { f.Dozing = true }, false},
		{"asleep", "kuma1", func(g *Game, m, f *Monster) { f.Asleep = 5 }, false},
		{"an ally", "kuma1", func(g *Game, m, f *Monster) { f.Ally = true }, false},
		{"a tree", "ki1", func(g *Game, m, f *Monster) {}, false},
		{"a rabbit", "usagi1", func(g *Game, m, f *Monster) {}, false},
		{"a summoner", "shoukan1", func(g *Game, m, f *Monster) {}, false},
		{"a shopkeeper", "shoten1", func(g *Game, m, f *Monster) { f.Keeper = true }, false},
		{"unseen player", "kuma1", func(g *Game, m, f *Monster) { m.Pos = f.Pos }, false},
	} {
		g, m, far := summonGame(t, "shoukan4")
		c.change(g, m, far(c.id))
		if got := calls(g, m) > 0; got != c.want {
			t.Errorf("%s: called %v, want %v", c.name, got, c.want)
		}
	}
}
