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
	// Highlights are all its colors: those of its body, filled with the
	// color of its element, and its gloss (glow.go), and Group elsewhere.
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
	group := hlRank + string(rune('0'+def.Rank))
	lines, hl := glow(name, def.element(), group)
	return &Picture{Lines: lines, Group: group, Highlights: hl}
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

// addPicture adds to s, to the right of the lines from the line first (from
// 0) on, the picture of the monster that ended the run, or that of a run
// cleared (blocks.go), if width cells hold both.
func (g *Game) addPicture(s *Screen, first, width int) {
	if g.Cleared && !noBlocks {
		p := g.clearPicture()
		s.addBeside(p.lines, p.highlights, first, p.width, width)
		return
	}
	if g.slayer == nil {
		return
	}
	if p := g.slayer.picture(); p != nil {
		s.addBeside(p.Lines, p.Highlights, first, pictureWidth, width)
	}
}
