package rogue

import (
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The pictures of the monsters move (Shougo 2026-12-30, of five ways) where
// one is looked up and in the book, a step every 100 ms (goda_rogue.vim
// s:picture_wait): the dots of the picture are shifted by one or two, as the
// body of the family is (motions), a light passes over the color of its
// element, and motes of it rise or fall around.  All of it is worked out from
// the still picture: a new one moves too.  Beside the result of a run
// too (resultanim.go).  Without the option effects they are still.
// So do those in color (sprite.go), by pixels; no light passes over them.

// pictureSteps are the steps of a picture, again and again.
const pictureSteps = 24

// pictureMargin is the cells left and right of a picture that moves, for the
// motes and what leans out.
const pictureMargin = 2

// pictureBox is the width of a picture with its margins.
const pictureBox = pictureWidth + 2*pictureMargin

// pictureBlank fills the cells of a picture with nothing in them: a space as
// long as a braille character, in bytes, so that the cursor and the text to
// the right of the picture stay where they are as it moves.
const pictureBlank = "\u2002"

// motion is how the dots of a picture move.
type motion int

const (
	motionBreath motion = iota // it breathes: its top sinks and rises
	motionSway                 // it bends to the sides, as a wave
	motionFloat                // it hovers
	motionRattle               // a thing: it shakes now and then
)

// motions are those of the families that do not breathe.
var motions = func() map[string]motion {
	all := map[string]motion{}
	for m, glyphs := range map[motion]string{
		motionSway:   "蛇龍蛟蛭樹炎泥",
		motionFloat:  "霊翼蝠鷲鴉梟霧眼蜂",
		motionRattle: "砲像鏡機鎧",
	} {
		for _, r := range glyphs {
			all[string(r)] = m
		}
	}
	return all
}()

// move is where the dot x, y goes at the phase t of the steps, from 0 to
// 2π, in a picture whose dots are in the rows from top to bottom. The top
// moves most, and the bottom row least: many pictures are cut there.
func (m motion) move(x, y, top, bottom int, t float64) (int, int) {
	up := float64(bottom-y) / float64(max(bottom-top, 1))
	round := func(f float64) int { return int(math.Round(f)) }
	switch m {
	case motionSway:
		x += round(2.3 * math.Sin(t+2.2*up) * up)
	case motionFloat:
		x += round(0.8 * math.Sin(t+5*up) * (1 - up))
		y = min(y+round(1-math.Cos(t)), bottom)
	case motionRattle:
		if step := round(t / (2 * math.Pi) * pictureSteps); step < 6 {
			x += [6]int{1, -1, 1, 0, -1, 1}[step]
		}
	default:
		y += round((1 - math.Cos(t)) * up)
	}
	return x, y
}

// pictureKey names a picture: that of sprites.txt or of pictures.txt, its
// element, and the group of its rank (that of its dots in braille).
type pictureKey struct{ name, element, group string }

// size is the width of the picture k in cells, and its lines; 0 for none.
func (k pictureKey) size() (width, height int) {
	if p, ok := sprites()[k.name]; ok {
		return len(p.rows[0]), len(p.rows) / 2
	}
	return pictureWidth, len(pictures()[k.name])
}

// box is the width of the picture k with its margins.
func (k pictureKey) box() int {
	width, _ := k.size()
	return width + 2*pictureMargin
}

// pictureRow is a line of a picture in its box: a character a cell, and the
// highlights of their places.
type pictureRow struct {
	text  string
	spans []groupSpan
}

// pictureCell is a cell of a picture: its character (0 for none), the group
// of its dots and that of its background.
type pictureCell struct {
	r      rune
	fg, bg string
}

// movingPictures are the pictures moved so far, their steps drawn; the last
// is the still one.
var movingPictures sync.Map // pictureKey -> func() [pictureSteps + 1][]pictureRow

// pictureStep is the picture k in its box at the step, or still (below 0);
// nil for none.
func pictureStep(k pictureKey, step int) []pictureRow {
	// (Not all in the same step, side by side.)
	if step >= 0 {
		h := fnv.New32a()
		h.Write([]byte(k.name))
		step = (step + int(h.Sum32()%pictureSteps)) % pictureSteps
	}
	if _, ok := sprites()[k.name]; ok {
		return spriteStep(k, step, pictureMargin)
	}
	if noBraille || pictures()[k.name] == nil {
		return nil
	}
	steps, _ := movingPictures.LoadOrStore(k, sync.OnceValue(func() [pictureSteps + 1][]pictureRow { return movePicture(k) }))
	all := steps.(func() [pictureSteps + 1][]pictureRow)()
	if step < 0 {
		return all[pictureSteps]
	}
	return all[step]
}

// movePicture draws the steps of k.
func movePicture(k pictureKey) (all [pictureSteps + 1][]pictureRow) {
	art := pictures()[k.name]
	still := stillCells(k)
	grid := dotGrid(art)
	bottom := len(art)*4 - 1
	top := slices.IndexFunc(grid[:], func(row [dotsWide]bool) bool { return slices.Contains(row[:], true) })
	glyph, _, _ := strings.Cut(k.name, " ")
	for step := range all {
		cells := make([][pictureBox]pictureCell, len(art))
		t := 2 * math.Pi * float64(step) / pictureSteps
		for y, row := range grid {
			for x, dot := range row {
				if !dot {
					continue
				}
				x, y := x, y
				if step < pictureSteps {
					x, y = motions[glyph].move(x, y, top, bottom, t)
				}
				x += 2 * pictureMargin
				if x < 0 || x >= 2*pictureBox || y < 0 || y > bottom {
					continue
				}
				c := &cells[y/4][x/2]
				c.r |= dotBits[y%4][x%2]
				c.fg = k.group
			}
		}
		// The body, and the gloss where the dots leave room for it: those of
		// the still picture, not worked out again, or they would flicker.
		var in, was [pictureBox]bool // below a dot of the column, now and still
		for y := range cells {
			for x := range cells[y] {
				c, s := &cells[y][x], still[y][x]
				in[x] = in[x] || c.r != 0
				was[x] = was[x] || s.r != 0 && s.fg == k.group
				if was[x] && !in[x] {
					// (Its outline sank below it.)
					continue
				}
				if c.r == 0 && s.fg != k.group {
					c.r, c.fg = s.r, s.fg
				}
				c.bg = s.bg
				if step < pictureSteps && c.bg != "" && k.element != "Plain" {
					c.bg = lighter(c.bg, math.Sin(t+2*math.Pi*float64(y)/pictureHeight))
				}
			}
		}
		if step < pictureSteps {
			addMotes(cells, k.element, step)
		}
		all[step] = pictureRows(cells)
	}
	return all
}

// lighter is the background bg, a shade of glow, in the light w from -1 to
// 1 that passes over it.
func lighter(bg string, w float64) string {
	last := len(bg) - 1
	shade := int(bg[last] - '0')
	switch {
	case w > 0.45:
		shade++
	case w < -0.75:
		shade--
	}
	return bg[:last] + strconv.Itoa(min(max(shade, 1), 3))
}

// stillCells are the cells of the picture k as glow draws it, in its box.
func stillCells(k pictureKey) [][pictureBox]pictureCell {
	lines, hl := glow(k.name, k.element, k.group)
	cells := make([][pictureBox]pictureCell, len(lines))
	at := make([]map[int]int, len(lines)) // the cell of a byte
	for y, l := range lines {
		at[y] = map[int]int{}
		x := pictureMargin
		for i, r := range l {
			at[y][i+1] = x
			if r != ' ' {
				cells[y][x].r = r - 0x2800
			}
			x++
		}
	}
	for group, spans := range hl {
		body := strings.HasPrefix(group, hlGlow) && !strings.HasSuffix(group, "Gloss")
		for _, sp := range spans {
			for col := sp.Col; col < sp.End; col++ {
				x, ok := at[sp.Line-1][col]
				switch {
				case !ok:
				case body:
					cells[sp.Line-1][x].bg = group
				default:
					cells[sp.Line-1][x].fg = group
				}
			}
		}
	}
	return cells
}

// pictureRows are the lines of cells.
func pictureRows(cells [][pictureBox]pictureCell) []pictureRow {
	rows := make([]pictureRow, len(cells))
	for y, line := range cells {
		row := &rows[y]
		var fg, bg *groupSpan // the last of each, to join the next to
		add := func(last **groupSpan, group string, start, end int) {
			if group == "" {
				*last = nil
				return
			}
			if *last != nil && (*last).group == group && (*last).End == start {
				(*last).End = end
				return
			}
			*last = &groupSpan{Span{y + 1, start, end}, group}
		}
		var spans []*groupSpan
		for _, c := range line {
			start := len(row.text) + 1
			if c.r == 0 {
				row.text += pictureBlank
				c.fg = ""
			} else {
				row.text += string(0x2800 + c.r)
			}
			for _, of := range []struct {
				last  **groupSpan
				group string
			}{{&bg, c.bg}, {&fg, c.fg}} {
				was := *of.last
				add(of.last, of.group, start, len(row.text)+1)
				if *of.last != nil && *of.last != was {
					spans = append(spans, *of.last)
				}
			}
		}
		for _, sp := range spans {
			row.spans = append(row.spans, *sp)
		}
	}
	return rows
}

// The motes of the elements: how many, how many rows of dots they rise a
// step (below 0: they fall), and how far they drift to the sides. "Cold" and
// "Metal" twinkle in place.
var motes = map[string]struct {
	n           int
	rise, drift float64
}{
	"Fire":   {40, 1.9, 1.2},
	"Venom":  {26, 1.4, 1},
	"Undead": {26, 1.3, 2.2},
	"Water":  {24, -2.2, 0},
	"Plant":  {16, -2, 2.5},
	"Cold":   {40, 0, 0},
	"Metal":  {24, 0, 0},
}

// moteColors is how many colors a mote goes through (hlGlow, the element,
// "Mote" and 1 to 3).
const moteColors = 3

// addMotes adds the motes of element at the step, in the cells with nothing
// in them.
func addMotes(cells [][pictureBox]pictureCell, element string, step int) {
	free := func(x, y int) bool {
		c := cells[y/4][x/2]
		return c.bg == "" && (c.r == 0 || strings.HasPrefix(c.fg, hlGlow))
	}
	put := func(x, y, color int) {
		// (None in the last column: text may follow.)
		if x < 0 || y < 0 || x >= 2*pictureBox-2 || y >= 4*len(cells) || !free(x, y) {
			return
		}
		c := &cells[y/4][x/2]
		// (A cell has one color: the brightest of its motes.)
		if group := hlGlow + element + "Mote" + strconv.Itoa(color); c.fg == "" || group < c.fg {
			c.fg = group
		}
		c.r |= dotBits[y%4][x%2]
	}
	moteDots(element, step, 2*pictureBox, 4*pictureHeight, put)
}

// moteDots puts the motes of element at the step in a picture width dots
// wide and height high: put is called with each of their dots, some out of
// it, and its color, 1 to moteColors.
func moteDots(element string, step, width, height int, put func(x, y, color int)) {
	of, ok := motes[element]
	if !ok {
		return
	}
	w, h := float64(width), float64(height)
	for i := range of.n {
		age := (step + i*pictureSteps/of.n) % pictureSteps
		x := dotNoise(i, 1, 1) * w
		if of.rise == 0 {
			y := int(dotNoise(i, 4, 1) * h)
			switch {
			case age == 2 || age == 3 || age == 4:
				put(int(x), y, 1)
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					put(int(x)+d[0], y+d[1], 2)
				}
			case age < 7:
				put(int(x), y, 3)
			}
			continue
		}
		x += math.Sin(float64(age)*0.6+float64(i)) * of.drift
		y := h - 2 - dotNoise(i, 2, 1)*8
		if of.rise < 0 {
			y = dotNoise(i, 2, 1) * 8
		}
		y -= float64(age) * of.rise
		color := 1 + age*moteColors/pictureSteps
		put(int(x), int(y), color)
		if element != "Undead" {
			put(int(x)+1, int(y), color)
		}
	}
}

// addRows adds rows and their highlights to c as the lines from the line
// first (from 1) on, but those of was.
func (c *screenChange) addRows(rows, was []pictureRow, first int) {
	for i, r := range rows {
		if i < len(was) && was[i].text == r.text && slices.Equal(was[i].spans, r.spans) {
			continue
		}
		c.Lines = append(c.Lines, changedLine{first + i, r.text})
		for _, sp := range r.spans {
			c.Highlights[sp.group] = append(c.Highlights[sp.group], Span{first + i, sp.Col, sp.End})
		}
	}
}

// joinRows are rows as lines and their highlights by group, without the margin
// to the right, which a window may have no room for.
func joinRows(rows []pictureRow, margin int) ([]string, map[string][]Span) {
	lines := make([]string, len(rows))
	highlights := map[string][]Span{}
	for i, r := range rows {
		end := len(r.text) - margin*len(pictureBlank)
		lines[i] = r.text[:end]
		for _, sp := range r.spans {
			if sp.Col <= end {
				addSpan(highlights, sp.group, Span{sp.Line, sp.Col, min(sp.End, end+1)})
			}
		}
	}
	return lines, highlights
}

// pictureChanges is what changes of the picture k from the step from (below 0:
// all of it) to the step to.
func pictureChanges(k pictureKey, from, to int) screenChange {
	c := newScreenChange()
	var was []pictureRow
	if from >= 0 {
		was = pictureStep(k, from)
	}
	c.addRows(pictureStep(k, to), was, 1)
	return c
}

// zukanPictures is a row of pictures of the book, side by side from the
// left: from its line first (from 1) on.
type zukanPictures struct {
	first int
	keys  []pictureKey
}

// box is the cells that the pictures take, and height the lines.
func (p zukanPictures) box() int { return len(p.keys) * p.keys[0].box() }
func (p zukanPictures) height() int {
	h := 0
	for _, k := range p.keys {
		_, lines := k.size()
		h = max(h, lines)
	}
	return h
}

// changes is what changes in the lines first to last of the book from the
// step from (below 0: all of them) to the step to, of its lines with
// pictures.
func (b *zukanBook) changes(first, last, from, to int) screenChange {
	c := newScreenChange()
	for _, pics := range b.pictures {
		if pics.first > last || pics.first+pics.height() <= first {
			continue
		}
		var was []pictureRow
		if from >= 0 {
			was = b.rows(pics, from)
		}
		c.addRows(b.rows(pics, to), was, pics.first)
	}
	return c
}

// rows are the lines of the book with pics at the step.
func (b *zukanBook) rows(pics zukanPictures, step int) []pictureRow {
	var rows []pictureRow
	box := pics.keys[0].box() // (All are of a size.)
	for n, k := range pics.keys {
		for y, r := range pictureStep(k, step) {
			for y >= len(rows) {
				// (A shorter picture before it.)
				rows = append(rows, pictureRow{text: strings.Repeat(pictureBlank, n*box)})
			}
			off := len(rows[y].text)
			rows[y].text += r.text
			for _, sp := range r.spans {
				rows[y].spans = append(rows[y].spans, groupSpan{Span{pics.first + y, off + sp.Col, off + sp.End}, sp.group})
			}
		}
		for y := range rows {
			if short := (n+1)*box*len(pictureBlank) - len(rows[y].text); short > 0 {
				rows[y].text += strings.Repeat(pictureBlank, short/len(pictureBlank))
			}
		}
	}
	// What the book has beside them.
	for y := range rows {
		line := pics.first + y
		at := pics.box() * len(pictureBlank)
		if text := b.Lines[line-1]; len(text) > at {
			rows[y].text += text[at:]
			for _, sp := range b.beside[line] {
				if sp.Col > at {
					rows[y].spans = append(rows[y].spans, sp)
				}
			}
		} else {
			// (No blanks at the end of a line.)
			end := 0
			for _, sp := range rows[y].spans {
				end = max(end, sp.End-1)
			}
			rows[y].text = rows[y].text[:end]
		}
	}
	return rows
}
