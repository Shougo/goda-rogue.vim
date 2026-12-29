package rogue

import (
	"slices"
	"testing"
)

// TestOverRank: a monster of rank 4 that defeats another ranks up beyond
// its rank: its attack and defense grow, its max HP stays, its name gets
// the level.
func TestOverRank(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.HP, g.MaxHP = 999, 999
	bear := place(g, kind("kuma4"), Point{r.X + 4, r.Y + 2})
	def := bear.Def
	hp := bear.MaxHP
	for n := 2; n <= 3; n++ {
		rat := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 2})
		g.kill(rat, bear, false, true)
		want := def.Name + string(rune('0'+n))
		if bear.Name != want || bear.Over != n-1 || bear.Rank != 4 || bear.MaxHP != hp {
			t.Fatalf("level %d: %s, over %d, rank %d, max HP %d", n, bear.Name, bear.Over, bear.Rank, bear.MaxHP)
		}
	}
	if bear.Attack != overStat(def.Attack, 130, 2) || bear.Defense != overStat(def.Defense, 120, 2) ||
		bear.Attack <= def.Attack || bear.Defense <= def.Defense {
		t.Errorf("attack %d (was %d), defense %d (was %d)", bear.Attack, def.Attack, bear.Defense, def.Defense)
	}
	if !slices.Contains(g.Log, def.Name+"2は"+def.Name+"3になった！") {
		t.Errorf("not said: %v", g.Log)
	}
	// On the screen: its own highlight.
	if _, hl := g.glyph(bear.Pos); hl != hlOver {
		t.Errorf("highlight %q", hl)
	}
	// A monster of a lower rank ranks up as before.
	rat := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	g.rankUp(rat)
	if rat.Rank != 2 || rat.Over != 0 {
		t.Errorf("a rat: rank %d, over %d", rat.Rank, rat.Over)
	}
}

// TestOverRankWays: every way up takes a monster of rank 4 to the same
// one beyond its rank, the number after its name too (Shougo 2026-12-30):
// a defeat, a bolt of レベル+1 and a prayer.
func TestOverRankWays(t *testing.T) {
	for way, up := range map[string]func(*Game, *Monster, Point){
		"defeat": func(g *Game, m *Monster, p Point) { g.kill(place(g, kind("nezumi1"), p), m, false, true) },
		"bolt":   func(g *Game, m *Monster, _ Point) { g.magicOn(m, MagicLevelUp, Point{1, 0}, nil) },
		"prayer": func(g *Game, _ *Monster, p Point) {
			for miko, n := place(g, kind("miko4"), p), 0; n < 200; n++ {
				g.support(miko)
			}
		},
	} {
		g, r := roomGame(t, 8, 4)
		g.Dungeon, _ = LoadBuiltin("far")
		m := place(g, kind("ryu4"), Point{r.X + 4, r.Y + 2})
		up(g, m, Point{r.X + 5, r.Y + 2})
		if m.Name != "竜王2" || m.Over != 1 || m.Attack != overStat(m.Def.Attack, g.Dungeon.Rules.OverAttack, 1) {
			t.Errorf("%s: %s, over %d, attack %d", way, m.Name, m.Over, m.Attack)
		}
	}
}

// TestOverRankDown: a monster beyond its rank that goes a rank down is one
// of the rank below like any other, its levels beyond gone: up again, it is
// of rank 4, then the first beyond it.
func TestOverRankDown(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Dungeon, _ = LoadBuiltin("far")
	m := place(g, kind("ryu4"), Point{r.X + 4, r.Y + 2})
	for i, c := range []struct {
		e    MagicEffect
		name string
		rank int
		over int
	}{
		{MagicLevelUp, "竜王2", 4, 1}, {MagicLevelUp, "竜王3", 4, 2}, {MagicLevel1, "火竜", 3, 0},
		{MagicLevelUp, "竜王", 4, 0}, {MagicLevelUp, "竜王2", 4, 1},
	} {
		g.magicOn(m, c.e, Point{1, 0}, nil)
		if m.Name != c.name || m.Rank != c.rank || m.Over != c.over {
			t.Errorf("%d, %s: %s, rank %d, over %d, want %s, %d, %d", i, c.e, m.Name, m.Rank, m.Over, c.name, c.rank, c.over)
		}
		if _, hl := g.glyph(m.Pos); (hl == hlOver) != (c.over > 0) {
			t.Errorf("%d, %s: highlight %q", i, m.Name, hl)
		}
	}
}

// TestBotOverRank: the bot reckons a bolt of レベル+1 on a monster of rank
// 4, and on one beyond it, as the game does it, and the monster itself is
// left as it is.
func TestBotOverRank(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Dungeon, _ = LoadBuiltin("far")
	g.Depth = 80
	m := g.deepen(place(g, kind("ryu4"), Point{r.X + 4, r.Y + 2}))
	for n := 1; n <= 2; n++ {
		before := *m
		got := affected(g, g.Monsters, m, MagicLevelUp)[0]
		if m.Attack != before.Attack || m.Over != before.Over {
			t.Fatalf("the monster itself changed: over %d, attack %d", m.Over, m.Attack)
		}
		g.magicOn(m, MagicLevelUp, Point{1, 0}, nil)
		if got.Over != n || got.Attack != m.Attack || got.Defense != m.Defense || got.HP != m.HP || got.Attack <= before.Attack {
			t.Errorf("level %d: reckoned over %d, attack %d, defense %d, HP %d, want %d, %d, %d, %d",
				n, got.Over, got.Attack, got.Defense, got.HP, m.Over, m.Attack, m.Defense, m.HP)
		}
	}
}

// TestOverStat: the growth by levels.
func TestOverStat(t *testing.T) {
	for _, c := range []struct{ base, pct, levels, want int }{
		{10, 130, 0, 10}, {10, 130, 1, 13}, {10, 130, 2, 17}, {20, 120, 3, 35},
	} {
		if got := overStat(c.base, c.pct, c.levels); got != c.want {
			t.Errorf("overStat(%d, %d, %d) = %d, want %d", c.base, c.pct, c.levels, got, c.want)
		}
	}
}

// TestOverInTables: a monster table may have a monster beyond the last
// rank (ryu4+1), which comes as one that ranked up there.
func TestOverInTables(t *testing.T) {
	d, err := LoadBuiltin("shura")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Monster("ari4+1")
	if def == nil || def.Name != "女王蟻2" || def.Rank != maxRank {
		t.Fatalf("ari4+1: %+v", def)
	}
	if slices.Contains(d.Monsters, def) {
		t.Error("among the monsters of the dungeon")
	}
	g, r := roomGame(t, 8, 4)
	g.Dungeon = d
	m := newMonster(def)
	base := d.Monster("ari4")
	if m.Def != base || m.Over != 1 || m.Attack != overStat(base.Attack, d.Rules.OverAttack, 1) ||
		m.Defense != overStat(base.Defense, d.Rules.OverDefense, 1) || m.MaxHP != base.HP {
		t.Errorf("born: %+v", m)
	}
	up := newMonster(base)
	g.rankUp(up)
	if up.Name != m.Name || up.Attack != g.deeper(m.Attack) || up.Defense != m.Defense || up.Over != m.Over {
		t.Errorf("ranked up: %+v, born: %+v", up, m)
	}
	// The others of its pack are as far beyond.
	m.Pos = Point{r.X + 4, r.Y + 2}
	g.Monsters = append(g.Monsters, m)
	pack := g.pack(m)
	if len(pack) == 0 {
		t.Fatal("no pack")
	}
	for _, f := range pack {
		if f.Over != 1 || f.Name != m.Name {
			t.Errorf("of the pack: %s, over %d", f.Name, f.Over)
		}
	}
	for _, id := range []string{"ryu3+1", "ryu4+0", "ryu4+9", "ryu4+x", "none4+1", "shoten4+1"} {
		if d.tableMonster(id) != nil {
			t.Errorf("%s: a monster", id)
		}
	}
}
