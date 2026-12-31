package rogue

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The pictures of the monsters in braille, shown where those in color
// (sprite.go) are not: 'ambiwidth' "double" (Shougo 2026-12-23, after the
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
	// Small is the same, smaller, for where this one has no room; nil for
	// none.
	Small *Picture `json:"small,omitempty"`
}

// pictureKeys are the pictures of the rank of def, or of its family, the
// largest first: in color, or in braille where half blocks are not one cell
// wide; none without either.
func (def *MonsterDef) pictureKeys() []pictureKey {
	key := func(has func(name string) bool, end string) (pictureKey, bool) {
		name := fmt.Sprintf("%s %d", def.Glyph, def.Rank) + end
		if !has(name) {
			name = def.Glyph + end
		}
		return pictureKey{name, def.element(), hlRank + string(rune('0'+def.Rank))}, has(name)
	}
	var keys []pictureKey
	if noBlocks {
		if k, ok := key(func(name string) bool { return pictures()[name] != nil }, ""); ok && !noBraille {
			keys = append(keys, k)
		}
		return keys
	}
	for _, size := range spriteSizes {
		if k, ok := key(func(name string) bool { return sprites()[name].rows != nil }, size); ok {
			keys = append(keys, k)
		}
	}
	return keys
}

// still are the lines of the picture k as it does not move, without its
// margins, and their highlights.
func (k pictureKey) still() ([]string, map[string][]Span) {
	if _, ok := sprites()[k.name]; ok {
		return joinRows(spriteStep(k, -1, 0), 0)
	}
	return glow(k.name, k.element, k.group)
}

// picture returns the picture of def, still; nil for none.
func (def *MonsterDef) picture() *Picture {
	var p *Picture
	for _, k := range slices.Backward(def.pictureKeys()) {
		lines, hl := k.still()
		p = &Picture{Lines: lines, Group: k.group, Highlights: hl, Name: k.name, Element: k.element, Small: p}
	}
	return p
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

// largeResult is the least height of a window whose result has a picture
// higher than the lines beside it, pictureHeight: what follows them goes
// down, and so does the menu asked under the picture.
const largeResult = 36

// addPicture adds to s, to the right of its last pictureHeight lines, the
// picture of how the run ended, if a window of size holds both: that of
// the monster that ended it, and the player fallen beside it (Shougo
// 2026-12-30) where there is room for it too, or one of blocks.txt.  It is
// as it is at the step (resultanim.go).
func (g *Game) addPicture(s *Screen, size Size, step int) {
	first := len(s.Lines) - pictureHeight
	var keys []pictureKey
	if g.slayer != nil {
		keys = g.slayer.pictureKeys()
	}
	if len(keys) == 0 {
		if p := resultPicture(g.endPicture(), step); p != nil {
			s.addBeside(p.lines, p.highlights, first, p.width, size.Width, 0)
		}
		return
	}
	for _, fallen := range []bool{true, false} {
		for _, k := range keys {
			width, height := k.size()
			height = max(height, pictureHeight)
			if height > pictureHeight && size.Height < largeResult {
				continue
			}
			lines, highlights := k.still()
			margin := 0 // of the lines of the monster, on both sides
			if step >= 0 {
				margin = pictureMargin
				lines, highlights = joinRows(pictureStep(k, step), margin)
			}
			if fallen {
				// (On the same ground: the last line.)
				p := resultPicture(blocksFallen, step)
				pair := Screen{Lines: make([]string, height), Highlights: map[string][]Span{}}
				pair.join(lines, highlights, height-len(lines), 0)
				pair.join(p.lines, p.highlights, height-len(p.lines), margin+width+fallenGap)
				lines, highlights = pair.Lines, pair.Highlights
				width += fallenGap + p.width
			}
			was := len(s.Lines)
			for len(s.Lines) < first+height {
				s.Lines = append(s.Lines, "")
			}
			if s.addBeside(lines, highlights, first, width, size.Width, margin) {
				return
			}
			s.Lines = s.Lines[:was]
		}
	}
}

// endPicture is the name of the picture of blocks.txt for how the run ended:
// cleared, or the player's end.
func (g *Game) endPicture() string {
	name := blocksGrave
	switch {
	case g.Cleared:
		return g.clearPicture()
	case g.slayer != nil:
		// (There is no picture of it.)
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
