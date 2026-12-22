package rogue

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// mapGame is a game in a room of 8 x 8 tiles from 2,4, all of it seen: the
// player at 2,4.
func mapGame(t *testing.T) *Game {
	t.Helper()
	g := NewGame(cave(), "braille")
	g.Level = &Level{W: MapWidth, H: MapHeight, Tiles: make([]Tile, MapWidth*MapHeight), Rooms: []Room{{X: 2, Y: 4, W: 8, H: 8}}}
	g.Monsters, g.Items, g.Traps, g.Shop = nil, nil, nil, nil
	g.Player, g.Stairs = Point{2, 4}, Point{9, 11}
	g.Seen, g.Safe = make([]bool, MapWidth*MapHeight), make([]bool, MapWidth*MapHeight)
	for y := 4; y < 12; y++ {
		for x := 2; x < 10; x++ {
			g.Level.set(Point{x, y}, TileRoom)
			g.Seen[y*MapWidth+x] = true
		}
	}
	return g
}

func TestBrailleMap(t *testing.T) {
	g := mapGame(t)
	for _, c := range []struct {
		style string
		want  []string
	}{
		{mapSmall, []string{"@⣿⣿⣿", "⣿⣿⣿>"}},
		{mapLarge, []string{"@" + strings.Repeat("⣿", 7), strings.Repeat("⣿", 8), strings.Repeat("⣿", 8), strings.Repeat("⣿", 7) + ">"}},
	} {
		g.MapStyle = c.style
		m := g.minimap()
		if got := strings.Join(m.Lines, "\n"); got != strings.Join(c.want, "\n") {
			t.Errorf("%s:\n%s", c.style, got)
		}
		// The columns of the highlights are bytes.
		last := m.Lines[len(m.Lines)-1]
		if got := m.Highlights[hlStairs]; len(got) != 1 || got[0] != (Span{len(m.Lines), len(last), len(last) + 1}) {
			t.Errorf("%s: stairs %v", c.style, got)
		}
		for group, spans := range m.Highlights {
			for _, s := range spans {
				if !utf8.ValidString(m.Lines[s.Line-1][s.Col-1 : s.End-1]) {
					t.Errorf("%s: %s cuts a character: %v", c.style, group, s)
				}
			}
		}
	}

	// Single tiles, at their dots.
	g.MapStyle = mapSmall
	clear(g.Seen)
	for _, p := range []Point{{2, 4}, {5, 4}, {6, 7}, {8, 9}, {9, 9}} {
		g.Seen[p.Y*MapWidth+p.X] = true
	}
	if got := strings.Join(g.minimap().Lines, "\n"); got != "@⠈⡀ \n   ⠒" {
		t.Errorf("single tiles:\n%s", got)
	}
	// A floor known safe is so for a cell only if all of it is.
	g.Safe[9*MapWidth+8] = true
	if m := g.minimap(); len(m.Highlights[hlSafe]) != 0 {
		t.Errorf("safe %v", m.Highlights[hlSafe])
	}
	g.Safe[9*MapWidth+9] = true
	if m := g.minimap(); len(m.Highlights[hlSafe]) != 1 {
		t.Errorf("safe %v", m.Highlights[hlSafe])
	}
}

// TestBrailleMapWhole checks that the map of a whole floor fits in a window
// of 80 x 24, whatever the floor.
func TestBrailleMapWhole(t *testing.T) {
	g := NewGame(cave(), "whole")
	for i := range g.Seen {
		g.Seen[i] = true
	}
	for _, l := range g.minimap().Lines {
		if n := utf8.RuneCountInString(l); n > MapWidth/2 {
			t.Errorf("%d characters", n)
		}
	}
	if n := len(g.minimap().Lines); n > MapHeight/4 {
		t.Errorf("%d lines", n)
	}
}

func TestToggleMap(t *testing.T) {
	g := NewGame(cave(), "toggle")
	for i, c := range []struct {
		args  []string
		shown bool
		style string
	}{
		{nil, true, ""},
		{[]string{mapSmall}, false, mapSmall},
		{[]string{mapLarge}, true, mapLarge},
		{nil, false, mapLarge},
		{nil, true, mapLarge},
		{[]string{"+"}, true, mapASCII},
		{[]string{"+"}, true, mapASCII},
		{[]string{"-"}, true, mapLarge},
		{[]string{"-"}, true, mapSmall},
		{[]string{"-"}, true, mapSmall},
		{[]string{mapSmall}, false, mapSmall},
	} {
		if err := g.Do("map", c.args); err != nil {
			t.Fatal(err)
		}
		if g.ShowMap != c.shown || g.MapStyle != c.style {
			t.Errorf("%d: shown %v, %q", i, g.ShowMap, g.MapStyle)
		}
	}
	if err := g.Do("map", []string{"huge"}); err == nil {
		t.Error("no error for a style unknown")
	}
	if g.ShowMap {
		t.Error("shown by a style unknown")
	}
}
