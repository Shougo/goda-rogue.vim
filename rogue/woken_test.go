package rogue

import (
	"strings"
	"testing"
)

// TestWokenSaid: a monster dozing in sight that wakes by itself is told.
func TestWokenSaid(t *testing.T) {
	doze := func(g *Game, id string, p Point) *Monster {
		m := place(g, kind(id), p)
		def := *m.Def
		def.WakeEnter, def.WakeNear = 100, 100
		m.Def, m.Dozing = &def, true
		return m
	}
	const one, many = "が目を覚ました！", "体、目を覚ました！"

	t.Run("near", func(t *testing.T) {
		g, _ := roomGame(t, 8, 4)
		m := doze(g, "nezumi1", g.Player.Add(Point{1, 0}))
		g.Message = ""
		g.stir(m)
		if m.Dozing || g.Message != m.Name+one {
			t.Errorf("dozing %v: %q", m.Dozing, g.Message)
		}
	})
	t.Run("still asleep", func(t *testing.T) {
		g, _ := roomGame(t, 8, 4)
		m := doze(g, "nezumi1", g.Player.Add(Point{1, 0}))
		m.Def.WakeNear = 0
		g.Message = ""
		g.stir(m)
		if !m.Dozing || g.Message != "" {
			t.Errorf("dozing %v: %q", m.Dozing, g.Message)
		}
	})
	t.Run("hidden", func(t *testing.T) {
		g, _ := roomGame(t, 8, 4)
		m := doze(g, "nezumi1", g.Player.Add(Point{1, 0}))
		m.Invisible = true
		g.Message = ""
		g.stir(m)
		if m.Dozing || g.Message != "" {
			t.Errorf("dozing %v: %q", m.Dozing, g.Message)
		}
	})
	t.Run("entering", func(t *testing.T) {
		for n := 1; n <= 3; n++ {
			g, r := roomGame(t, 8, 4)
			for i := range n {
				doze(g, "nezumi1", Point{r.X + 4 + i, r.Y + 3})
			}
			g.Message = ""
			// (Come into the room from a corridor.)
			g.crossed(-1, false)
			if n == 1 && !strings.Contains(g.Message, one) || n > 1 && strings.Count(g.Message, many) != 1 {
				t.Errorf("%d woken: %q", n, g.Message)
			}
		}
	})
	t.Run("out of sight", func(t *testing.T) {
		g, r := roomGame(t, 8, 4)
		m := doze(g, "nezumi1", Point{r.X + 6, r.Y + 3})
		g.Blind = 5
		g.Message = ""
		g.crossed(-1, false)
		if m.Dozing || strings.Contains(g.Message, "目を覚ました") {
			t.Errorf("dozing %v: %q", m.Dozing, g.Message)
		}
	})
	t.Run("set", func(t *testing.T) {
		g, r := roomGame(t, 8, 4)
		a := doze(g, "nezumi1", Point{r.X + 6, r.Y + 1})
		b := doze(g, "nezumi1", Point{r.X + 6, r.Y + 3})
		a.Set, b.Set, a.Dozing = 1, 1, false
		g.Message = ""
		g.monstersAct()
		if b.Dozing || strings.Count(g.Message, one) != 1 {
			t.Errorf("dozing %v: %q", b.Dozing, g.Message)
		}
	})
}
