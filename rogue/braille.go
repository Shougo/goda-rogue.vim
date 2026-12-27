package rogue

import (
	"fmt"
	"slices"
	"strings"
)

// The mini-map in braille (Shougo 2026-12-23, after a puyo game drawn so):
// a braille character is 2 x 4 dots in a half-width cell, so a floor takes
// far less room than with a character a tile, and the dots being square, it
// keeps its shape.

// noBraille shows nothing in braille (Setup.NoBraille): the mini-map as
// mapASCII, the walls as glyphWall, no traces (effects.go).
var noBraille bool

// The styles of the mini-map (the argument of the action "map").
const (
	// mapSmall is a dot a tile; a cell with something in it is the
	// character of mapASCII instead. The default.
	mapSmall = "small"
	// mapLarge is as mapSmall, of 2 x 2 dots a tile: as wide as mapASCII,
	// and half as high.
	mapLarge = "large"
	// mapASCII is a character a tile, for a font without braille.
	mapASCII = "ascii"
)

// mapStyles are the styles, from the smallest.
var mapStyles = []string{mapSmall, mapLarge, mapASCII}

// toggleMap shows the mini-map, or hides it; with an argument, a style,
// shows it so, or hides it if it is so already; with "+" or "-", shows it
// a size larger or smaller, if there is one.
func (g *Game) toggleMap(args []string) error {
	if len(args) == 0 {
		g.ShowMap = !g.ShowMap
		return nil
	}
	now := max(slices.Index(mapStyles, g.MapStyle), 0)
	switch arg := args[0]; arg {
	case "+":
		g.ShowMap, g.MapStyle = true, mapStyles[min(now+1, len(mapStyles)-1)]
	case "-":
		g.ShowMap, g.MapStyle = true, mapStyles[max(now-1, 0)]
	default:
		i := slices.Index(mapStyles, arg)
		if i < 0 {
			return fmt.Errorf(`map: "+", "-" or one of %q expected: %q`, mapStyles, arg)
		}
		g.ShowMap, g.MapStyle = !g.ShowMap || i != now, arg
	}
	return nil
}

// minimap returns the mini-map of the floor: what the player has seen, and
// the monsters it sees now.
func (g *Game) minimap() *Minimap {
	switch {
	case noBraille || g.MapStyle == mapASCII:
		return g.asciiMap()
	case g.MapStyle == mapLarge:
		return g.brailleMap(1, 2)
	}
	return g.brailleMap(2, 4)
}

// brailleDots are the bits of the dots of a braille character, by row and
// column.
var brailleDots = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// miniOrder is which character of the mini-map a cell shows, of those of
// its tiles: the first.
var miniOrder = string([]byte{miniPlayer, miniStairs, miniMonster, miniItem, miniTrap, miniWater, miniFloor})

// brailleMap returns the mini-map in braille, a cell of w x h tiles.
func (g *Game) brailleMap(w, h int) *Minimap {
	x0, y0, x1, y1 := g.seenBounds()
	// (The cells stay where they are on the floor as more of it is seen.)
	x0, y0 = x0/w*w, y0/h*h
	m := &Minimap{Highlights: map[string][]Span{}}
	for y := y0; y <= y1; y += h {
		var line strings.Builder
		for x := x0; x <= x1; x += w {
			text, group := g.brailleCell(Point{x, y}, w, h)
			start := line.Len() + 1
			line.WriteString(text)
			if group == "" {
				continue
			}
			addSpan(m.Highlights, group, Span{len(m.Lines) + 1, start, line.Len() + 1})
		}
		m.Lines = append(m.Lines, line.String())
	}
	return m
}

// brailleCell returns the cell of the w x h tiles from p, and its highlight
// group: a character of the mini-map if one of them has something on it,
// else their floors as dots, in the color of the first of them in
// miniOrder.
func (g *Game) brailleCell(p Point, w, h int) (string, string) {
	best, group := len(miniOrder), ""
	dots := rune(0)
	for y := range 4 {
		for x := range 2 {
			q := Point{p.X + x*w/2, p.Y + y*h/4}
			if q.X >= g.Level.W || q.Y >= g.Level.H {
				continue
			}
			c, hl := g.miniGlyph(q)
			i := strings.IndexByte(miniOrder, c)
			if i < 0 {
				continue
			}
			dots |= brailleDots[y][x]
			// (A floor known safe is so only if all of the cell is; one with
			// a tile not seen yet has something left to see.)
			if i < best || i == best && c == miniFloor && (hl == hlUnseen || hl == hlFloor && group == hlSafe) {
				best, group = i, hl
			}
		}
	}
	switch {
	case dots == 0:
		return " ", ""
	case miniOrder[best] != miniFloor && miniOrder[best] != miniWater:
		return miniOrder[best : best+1], group
	}
	return string(0x2800 + dots), group
}

// addSpan adds s to the spans of group, joined to the last one if it goes
// on from it.
func addSpan(hl map[string][]Span, group string, s Span) {
	spans := hl[group]
	if n := len(spans); n > 0 && spans[n-1].Line == s.Line && spans[n-1].End == s.Col {
		spans[n-1].End = s.End
		return
	}
	hl[group] = append(spans, s)
}

// wallText is the wall at p, known: a line on its sides toward the floor (or
// water) known, two braille characters of 4 x 4 dots together; so the lines
// of the walls join around the rooms and the corridors (Shougo
// 2026-12-23). A wall with no floor known next to it is blank.
func (g *Game) wallText(p Point) string {
	open := func(dx, dy int) bool {
		q := p.Add(Point{dx, dy})
		return g.Knows(q) && g.Level.At(q).Open()
	}
	// The side a dot is on, of 0 to 3: -1, 1, or 0 between them.
	side := func(i int) int { return i/3 - (3-i)/3 }
	text := dotTile(func(x, y int) bool {
		dx, dy := side(x), side(y)
		return dx != 0 && open(dx, 0) || dy != 0 && open(0, dy) || dx != 0 && dy != 0 && open(dx, dy)
	})
	if text == "" {
		return glyphUnknown
	}
	return text
}

// dotTile is the two braille characters of a tile with the dots that on
// says, of 4 x 4 from its top left; "" for none.
func dotTile(on func(x, y int) bool) string {
	var cells [2]rune
	for y := range 4 {
		for x := range 4 {
			if on(x, y) {
				cells[x/2] |= brailleDots[y][x%2]
			}
		}
	}
	if cells == [2]rune{} {
		return ""
	}
	// (A space for no dot: some fonts draw the blank braille character.)
	for i := range cells {
		if cells[i] == 0 {
			cells[i] = ' '
		} else {
			cells[i] += 0x2800
		}
	}
	return string(cells[:])
}
