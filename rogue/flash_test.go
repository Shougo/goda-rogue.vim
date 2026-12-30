package rogue

import (
	"strings"
	"testing"
)

// flashed returns how many tiles of the frame f have a group of prefix.
func flashed(f Frame, prefix string) int {
	n := 0
	for group, spans := range f.Highlights {
		if strings.HasPrefix(group, prefix) {
			n += len(spans)
		}
	}
	return n
}

// TestFlash: a blow taken flashes on the player's tile, a heavy one and a
// critical one on the edge of the map too, and a critical one dealt on the
// enemy's.
func TestFlash(t *testing.T) {
	for name, c := range map[string]struct {
		do         func(g *Game, m *Monster)
		hurt, crit bool
		edge       string
	}{
		"nothing":       {func(*Game, *Monster) {}, false, false, ""},
		"unhurt":        {func(g *Game, m *Monster) { g.playerHurt(0, m) }, false, false, ""},
		"light":         {func(g *Game, m *Monster) { g.playerHurt(5, m) }, true, false, ""},
		"heavy":         {func(g *Game, m *Monster) { g.playerHurt(25, m) }, true, false, hlHurt},
		"two":           {func(g *Game, m *Monster) { g.playerHurt(13, m); g.playerHurt(13, m) }, true, false, hlHurt},
		"痛恨":            {func(g *Game, m *Monster) { g.stage.flash.heavy = true; g.playerHurt(5, m) }, true, false, hlHurt},
		"会心":            {func(g *Game, m *Monster) { g.flashCrit(m) }, false, true, hlCrit},
		"both":          {func(g *Game, m *Monster) { g.flashCrit(m); g.playerHurt(5, m) }, true, true, hlCrit},
		"blind":         {func(g *Game, m *Monster) { g.Blind = 5; g.flashCrit(m) }, false, false, ""},
		"another floor": {func(g *Game, m *Monster) { g.flashCrit(m); g.Depth++ }, false, false, ""},
		"over":          {func(g *Game, m *Monster) { g.playerHurt(1000, m) }, false, false, ""},
	} {
		g, m := fxGame(t, "kani1", Point{7, 4})
		g.HP, g.MaxHP = 100, 100
		c.do(g, m)
		g.finish(nil)
		if !c.hurt && !c.crit {
			if len(g.stage.frames) > 0 {
				t.Errorf("%s: %d frames", name, len(g.stage.frames))
			}
			continue
		}
		if len(g.stage.frames) != flashSteps {
			t.Fatalf("%s: %d frames", name, len(g.stage.frames))
		}
		f := g.stage.frames[0]
		hurt, crit := flashed(f, hlHurt), flashed(f, hlCrit)
		if (hurt > 0) != (c.hurt || c.edge == hlHurt) || (crit > 0) != (c.crit || c.edge == hlCrit) {
			t.Errorf("%s: %d red, %d gold", name, hurt, crit)
		}
		if (hurt+crit > 2) != (c.edge != "") {
			t.Errorf("%s: %d tiles", name, hurt+crit)
		}
		if last := g.stage.frames[flashSteps-1]; len(last.Highlights[hlHurt+"1"])+len(last.Highlights[hlCrit+"1"]) > 0 {
			t.Errorf("%s: does not fade", name)
		}
	}
	// Over the frames of a monster that crumbles, not after them.
	g, m := fxGame(t, "kani1", Point{7, 4})
	g.flashCrit(m)
	g.kill(m, nil, true, true)
	g.finish(nil)
	if n := len(g.stage.frames); n != flashSteps || flashed(g.stage.frames[0], hlCrit) == 0 {
		t.Errorf("%d frames with a monster defeated", n)
	}
	if s := g.Render(Size{80, 24}); len(s.Highlights[hlCrit+"1"]) > 0 {
		t.Error("it stays")
	}
}
