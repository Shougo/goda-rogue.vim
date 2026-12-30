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
	// Name and Element are for its steps as it moves (pictureanim.go).
	Name    string `json:"name"`
	Element string `json:"element"`
}

// pictureKey is the picture of the rank of def, or of its family; false for
// none, or without braille.
func (def *MonsterDef) pictureKey() (pictureKey, bool) {
	name := fmt.Sprintf("%s %d", def.Glyph, def.Rank)
	if pictures()[name] == nil {
		name = def.Glyph
	}
	return pictureKey{name, def.element(), hlRank + string(rune('0'+def.Rank))}, !noBraille && pictures()[name] != nil
}

// picture returns the picture of def, still; nil for none, or without
// braille.
func (def *MonsterDef) picture() *Picture {
	k, ok := def.pictureKey()
	if !ok {
		return nil
	}
	lines, hl := glow(k.name, k.element, k.group)
	return &Picture{Lines: lines, Group: k.group, Highlights: hl, Name: k.name, Element: k.element}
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

// fallenGap is between the monster and the player it felled.
const fallenGap = 2

// addPicture adds to s, to the right of the lines from the line first (from
// 0) on, the picture of how the run ended, if width cells hold both: that of
// the monster that ended it, and the player fallen beside it (Shougo
// 2026-12-30) where there is room for it too, or one of blocks.txt.  It is
// as it is at the step (resultanim.go).
func (g *Game) addPicture(s *Screen, first, width, step int) {
	var lines []string
	var highlights map[string][]Span
	margin := 0 // of the lines of the monster, on both sides
	if g.slayer != nil {
		if k, ok := g.slayer.pictureKey(); ok && step >= 0 {
			lines, highlights = joinRows(pictureStep(k, step))
			margin = pictureMargin
		} else if monster := g.slayer.picture(); monster != nil {
			lines, highlights = monster.Lines, monster.Highlights
		}
	}
	if lines == nil {
		if p := resultPicture(g.endPicture(), step); p != nil {
			s.addBeside(p.lines, p.highlights, first, p.width, width, 0)
		}
		return
	}
	if !noBlocks {
		// (On the same ground: the last line.)
		p := resultPicture(blocksFallen, step)
		pair := Screen{Lines: make([]string, pictureHeight), Highlights: map[string][]Span{}}
		pair.join(lines, highlights, pictureHeight-len(lines), 0)
		pair.join(p.lines, p.highlights, 0, margin+pictureWidth+fallenGap)
		if s.addBeside(pair.Lines, pair.Highlights, first, pictureWidth+fallenGap+p.width, width, margin) {
			return
		}
	}
	s.addBeside(lines, highlights, first, pictureWidth, width, margin)
}

// endPicture is the name of the picture of blocks.txt for how the run ended:
// cleared, or the player's end; "" without half blocks.
func (g *Game) endPicture() string {
	name := blocksGrave
	switch {
	case noBlocks:
		return ""
	case g.Cleared:
		return g.clearPicture()
	case g.slayer != nil:
		// (Its picture is in braille, and there is none.)
		name = blocksFallen
	case strings.HasPrefix(g.Over, "飢え死に"):
		name = "end hunger"
	case strings.HasPrefix(g.Over, "風に"):
		name = "end wind"
	case strings.HasPrefix(g.Over, "落とし穴"):
		name = "end pit"
	}
	return name
}
