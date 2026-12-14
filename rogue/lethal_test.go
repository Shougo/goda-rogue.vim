package rogue

import (
	"strings"
	"testing"
)

// TestLethalWarning: an enemy in sight awake that could kill the player
// in its next turn gets a background on the map, and the top line says
// 危険！ with the HP bar in the color of low HP; not asleep, nor with HP
// above its blows.
func TestLethalWarning(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 3})
	g.HP, g.MaxHP = lethalBlows(g, m)+1, 100
	s := g.Render(Size{80, 24})
	if strings.Contains(s.Lines[0], "危険！") || len(s.Highlights[hlLethal]) != 0 {
		t.Fatalf("warned: %q %v", s.Lines[0], s.Highlights[hlLethal])
	}
	g.HP--
	s = g.Render(Size{80, 24})
	if !strings.Contains(s.Lines[0], "危険！") || len(s.Highlights[hlLethal]) != 1 || len(s.Highlights[hlLethalText]) != 1 || len(s.Highlights[hlHPLow]) != 1 {
		t.Fatalf("not warned: %q %v", s.Lines[0], s.Highlights)
	}
	m.Asleep = 5
	if s = g.Render(Size{80, 24}); strings.Contains(s.Lines[0], "危険！") {
		t.Fatal("warned of one asleep")
	}
}
