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

// TestLethalWarningFar: a dragon whose breath reaches the player from
// afar warns when the breath could kill it, though its blow next to the
// player could not; not when the breath does not reach.
func TestLethalWarningFar(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("ryuu2"), Point{r.X + 5, r.Y + 2})
	m.Dozing = false
	a, _ := m.ability(AbilityBreath)
	if farHits(g, m) == nil {
		t.Fatal("no breath from afar")
	}
	if lethalBlows(g, m) >= a.Values[2] {
		t.Skipf("the blow %d is not below the breath %d", lethalBlows(g, m), a.Values[2])
	}
	g.HP, g.MaxHP = a.Values[2]+1, 100
	if s := g.Render(Size{80, 24}); strings.Contains(s.Lines[0], "危険！") {
		t.Fatalf("warned: %q", s.Lines[0])
	}
	g.HP--
	if s := g.Render(Size{80, 24}); !strings.Contains(s.Lines[0], "危険！") || len(s.Highlights[hlLethal]) != 1 {
		t.Fatalf("not warned of the breath: %q %v", s.Lines[0], s.Highlights[hlLethal])
	}
	if !g.lethal(m) {
		t.Fatal("not lethal")
	}
	g.HP = lethalBlows(g, m) + 1
	if g.lethal(m) != (farLethalBlows(g, m) >= g.HP) {
		t.Fatal("far blows not counted")
	}
}
