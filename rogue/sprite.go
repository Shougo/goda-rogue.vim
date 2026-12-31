package rogue

import (
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

// The color pictures of the monsters, in half blocks as those of the title
// screen (blocks.go; Shougo 2026-12-31): one a family, and one of its rank 4,
// with a crown, each in two sizes. The body has other colors at each rank,
// as the same monster in old role-playing games; the element is told by its
// motes and in the book. Where ▀ is not one cell wide (noBlocks), faces
// would be too coarse in spaces: the pictures in braille (picture.go) are
// shown there.

//go:embed sprites.txt
var spritesText string

// spriteSizes are the ends of the names in sprites.txt, the larger first.
var spriteSizes = []string{" large", " small"}

// sprites are the pictures of sprites.txt, by name.
var sprites = sync.OnceValue(func() map[string]pixels { return readPixels(spritesText) })

// rankBodies are the colors of a body at the ranks 2 to 4: the keys 1 to 5
// of sprites.txt. (Shougo 2026-12-31, of three ways to tell the ranks.)
var rankBodies = map[byte][5]string{
	'2': {"1c2a52", "2f4a8c", "4a70c4", "7ba0e8", "bcd4ff"},
	'3': {"3a1a4e", "633084", "9450b8", "c284e0", "ecc4ff"},
	'4': {"4a1218", "80222a", "b83c3c", "e47060", "ffb8a0"},
}

// bodyColor is the color of the key r of a body whose colors are of: 1 to 5,
// or 6 and 7, its shadows.
func bodyColor(of [5]string, r rune) string {
	switch r {
	case '6':
		return titleMix(of[0], of[1], 0.25)
	case '7':
		return titleMix(of[0], of[1], 0.6)
	}
	return of[r-'1']
}

// sprite returns the pixels of the picture k in the colors of its rank, and
// whether it is one in color.
func (k pictureKey) sprite() ([][]string, bool) {
	p, ok := sprites()[k.name]
	if !ok {
		return nil, false
	}
	if rows, ok := spriteRows.Load(k); ok {
		return rows.([][]string), true
	}
	colors := p.colors
	if body, ok := rankBodies[k.group[len(k.group)-1]]; ok {
		colors = map[rune]string{}
		for r, c := range p.colors {
			if r >= '1' && r <= '7' {
				c = bodyColor(body, r)
			}
			colors[r] = c
		}
	}
	rows := p.paint(colors)
	spriteRows.Store(k, rows)
	return rows, true
}

// spriteRows are the pixels of the pictures painted so far.
var spriteRows sync.Map // pictureKey -> [][]string

// shift is where the pixels of the row y go at the phase t of the steps,
// from 0 to 2π, as move of the dots: a pixel is two of them.
func (m motion) shift(y, bottom int, t float64) (dx, dy int) {
	up := float64(bottom-y) / float64(max(bottom, 1))
	switch m {
	case motionSway:
		dx = int(math.Round(1.4 * math.Sin(t+2.2*up) * up))
	case motionFloat:
		dy = int(math.Round((1 - math.Cos(t)) / 2))
	case motionRattle:
		if step := int(math.Round(t / (2 * math.Pi) * pictureSteps)); step < 6 {
			dx = [6]int{1, -1, 1, 0, -1, 1}[step]
		}
	default:
		dy = int(math.Round((1 - math.Cos(t)) / 2 * up))
	}
	return dx, dy
}

// spriteStep is the color picture k at the step, or still (below 0), with
// margin cells to its left and right. (Not kept, as those in braille are:
// all the steps of all the pictures of the book would be many.)
func spriteStep(k pictureKey, step, margin int) []pictureRow {
	still, _ := k.sprite()
	width := len(still[0]) + 2*margin
	c := make([][]string, len(still))
	for y := range c {
		c[y] = make([]string, width)
	}
	glyph, _, _ := strings.Cut(k.name, " ")
	bottom := len(still) - 1
	for y, row := range still {
		dx, dy := 0, 0
		if step >= 0 {
			dx, dy = motions[glyph].shift(y, bottom, 2*math.Pi*float64(step)/pictureSteps)
		}
		if y+dy > bottom {
			continue
		}
		// (A row that sinks onto another goes under it.)
		to := c[y+dy]
		clear(to)
		for x, color := range row {
			if color != "" && x+dx+margin >= 0 && x+dx+margin < width {
				to[x+dx+margin] = color
			}
		}
	}
	if step >= 0 {
		spriteMotes(c, k.element, step)
	}
	rows := make([]pictureRow, len(c)/2)
	for y := range rows {
		rows[y] = spriteLine(c[2*y], c[2*y+1], y+1)
	}
	return rows
}

// spriteLine is the line of the screen of two rows of pixels. All its
// characters are as long, in bytes, as pictureBlank.
func spriteLine(top, bottom []string, line int) pictureRow {
	var row pictureRow
	var text strings.Builder
	for x, a := range top {
		b := bottom[x]
		start := text.Len() + 1
		switch {
		case a == b:
			text.WriteString(pictureBlank)
		case a == "":
			text.WriteString("▄")
		default:
			text.WriteString("▀")
		}
		if a == "" && b == "" {
			continue
		}
		group := blockGroup(a, b)
		if n := len(row.spans); n > 0 && row.spans[n-1].group == group && row.spans[n-1].End == start {
			row.spans[n-1].End = text.Len() + 1
			continue
		}
		row.spans = append(row.spans, groupSpan{Span{line, start, text.Len() + 1}, group})
	}
	row.text = text.String()
	return row
}

// spriteMotes adds the motes of element at the step to the pixels c, in the
// characters with nothing in them: one color each.
func spriteMotes(c [][]string, element string, step int) {
	colors, ok := palettes["dark"].motes[element]
	if !ok {
		return
	}
	free := make([]bool, len(c)/2*len(c[0]))
	for i := range free {
		x, y := i%len(c[0]), i/len(c[0])*2
		free[i] = c[y][x] == "" && c[y+1][x] == ""
	}
	moteDots(element, step, 2*len(c[0]), 2*len(c), func(x, y, color int) {
		x, y = x/2, y/2
		// (None in the last column: text may follow.)
		if x < 0 || y < 0 || x >= len(c[0])-1 || y >= len(c) || !free[y/2*len(c[0])+x] || c[y^1][x] != "" {
			return
		}
		c[y][x] = strings.TrimPrefix(colors[color-1].gui, "#")
	})
}

// elementNames are the elements as the book tells them.
var elementNames = map[string]string{
	"Fire": phrase("炎"), "Cold": phrase("冷気"), "Venom": phrase("毒"), "Water": phrase("水"), "Plant": phrase("植物"), "Undead": phrase("不死"), "Metal": phrase("金属"),
}

// elementTags are the elements of the ranks of a family as they stand after
// their names, each with its highlight group.
func elementTags(ranks []*MonsterDef) (tags, groups []string) {
	for _, def := range ranks {
		e := def.element()
		if name, ok := elementNames[e]; ok {
			if tag := fmt.Sprintf("[%s]", tr(name)); !slices.Contains(tags, tag) {
				tags, groups = append(tags, tag), append(groups, hlGlow+e+"Mote1")
			}
		}
	}
	return tags, groups
}
