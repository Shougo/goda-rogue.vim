package rogue

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

// The pictures of the monsters in braille (Shougo 2026-12-23, after the
// faces of a mahjong game drawn so): one a family, and one of its rank 4, where the player reads
// rather than moves, the monster looked up (lookUp) and the result of a run
// it ended. They are no data of the dungeons: the floors do not change
// with them.

//go:embed pictures.txt
var picturesText string

// The most room a picture takes, in characters.
const (
	pictureWidth  = 24
	pictureHeight = 12
)

// pictures are the lines of the pictures, by glyph, or glyph and rank
// ("鼠 4").
var pictures = sync.OnceValue(func() map[string][]string {
	all := map[string][]string{}
	glyph := ""
	for line := range strings.Lines(picturesText) {
		line = strings.TrimRight(line, " \r\n")
		if name, ok := strings.CutPrefix(line, "= "); ok {
			glyph = name
		} else if glyph != "" && line != "" {
			all[glyph] = append(all[glyph], line)
		}
	}
	return all
})

// Picture is the picture of a monster: its lines, and their highlight group
// (that of its rank, as its glyph on the map).
type Picture struct {
	Lines []string `json:"lines"`
	Group string   `json:"group"`
	// Highlights are the backgrounds: its body filled with the color of
	// its element, if any (glow.go).
	Highlights map[string][]Span `json:"highlights"`
}

// picture returns the picture of the rank of def, or of its family; nil for
// none, or without braille.
func (def *MonsterDef) picture() *Picture {
	name := fmt.Sprintf("%s %d", def.Glyph, def.Rank)
	if pictures()[name] == nil {
		name = def.Glyph
	}
	lines := pictures()[name]
	if noBraille || lines == nil {
		return nil
	}
	return &Picture{Lines: lines, Group: hlRank + string(rune('0'+def.Rank)), Highlights: glow(name, def.element())}
}

// slain ends the run, the player's HP gone by m (unless it is brought back).
func (g *Game) slain(m *Monster) {
	g.end(false, "%sに倒された", m.Name)
	if g.Over != "" {
		g.slayer = m.Def
	}
}

// The room of the picture beside the result of a run: from the line of the
// title on, pictureGap cells after the longest line.
const pictureGap = 4

// addPicture adds to s the picture of the monster that ended the run, to
// the right of the lines from the line first (from 0) on, if width cells
// hold both.
func (g *Game) addPicture(s *Screen, first, width int) {
	if g.slayer == nil {
		return
	}
	p := g.slayer.picture()
	if p == nil || first+len(p.Lines) > len(s.Lines) {
		return
	}
	beside := s.Lines[first : first+len(p.Lines)]
	col := 0
	for _, l := range beside {
		col = max(col, cells(l)+pictureGap)
	}
	if col+pictureWidth > width {
		return
	}
	s.PictureEnd = first + len(p.Lines)
	starts := make([]int, len(p.Lines))
	for i, l := range p.Lines {
		text := beside[i] + strings.Repeat(" ", col-cells(beside[i]))
		starts[i] = len(text)
		beside[i] = text + l
		addSpan(s.Highlights, p.Group, Span{first + i + 1, len(text) + 1, len(beside[i]) + 1})
	}
	for group, spans := range p.Highlights {
		for _, sp := range spans {
			off := starts[sp.Line-1]
			addSpan(s.Highlights, group, Span{first + sp.Line, off + sp.Col, off + sp.End})
		}
	}
}
