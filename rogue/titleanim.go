package rogue

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The title screen moves (Shougo 2026-12-30: "the title screen is the face of
// the game"), a step every 80 ms (goda_rogue.vim s:title_tick) while the
// menus over it wait: in the dark, eyes for a moment; the torches are lit,
// one after the other; the letters are forged in their light.  Then, over and
// over, the torches flicker, a gleam runs over the letters, the eyes open
// again, and the player in the corridor under it defeats a monster of each
// rank and takes the stairs.
//
// A step is drawn from its number alone (titleAt): no state, no random
// numbers. The option effects off shows the still one (titleStill).

// titleStill is the step of the title screen that does not move.
const titleStill = -1

// titleIntro is how many steps the start takes; from then on the steps of
// titleMarch come again and again.
// (goda_rogue.vim s:title_intro is the same.)
const titleIntro = 34

// titleForge is how many columns of the letters are forged a step.
const titleForge = 5.2

// titleStep is what is shown at a step.
type titleStep struct {
	tick  int
	light [2]float64 // of the torches: 0 out, 1 burning
	forge float64    // the letters are there up to here (their column)
	gleam float64    // the column of the gleam on them, below 0 for none
	eyes  int        // in the dark: 0 closed, 1 half open, 2 open
	march titleWalk
}

// titleWalk is the corridor at a step: the tile of the player (outside of it
// once down the stairs) and for how many steps each monster has been
// falling apart, by its tile.
type titleWalk struct {
	hero   int
	fallen map[int]int
}

// titleMarch is the walks of a time through the corridor, a step each: two
// before a monster, the steps of crumble as it falls apart, three on a tile.
var titleMarch = func() []titleWalk {
	var walks []titleWalk
	fallen := map[int]int{}
	add := func(hero, steps int) {
		for range steps {
			of := make(map[int]int, len(fallen))
			for at, n := range fallen {
				of[at] = n
			}
			walks = append(walks, titleWalk{hero, of})
		}
	}
	last := len(titleCorridor) - 1
	add(0, 4)
	for hero := range last {
		if next := hero + 1; next < last && titleCorridor[next].glyph != glyphFloor {
			add(hero, 2)
			for step := range crumbleSteps + 1 {
				fallen[next] = step
				if step < crumbleSteps {
					add(hero, 1)
				}
			}
		}
		add(hero+1, 3)
	}
	add(last+1, 6)
	return walks
}()

// titleAt is the step tick, from 0, of the title screen.
func titleAt(tick int) titleStep {
	s := titleStep{tick: tick, forge: math.Inf(1), gleam: -1}
	flicker := func(torch int) float64 {
		// (With the flames, every other step: the light is on every line of
		// the picture, and a terminal over a network is sent each of them.)
		t, i := float64(tick/2*2), float64(torch)
		return 1 + 0.10*math.Sin(t*1.7+i*2) + 0.07*math.Sin(t*2.9+i) + 0.05*(dotNoise(tick/2, torch, 5)-0.5)
	}
	s.light = [2]float64{flicker(0), flicker(1)}
	if tick < titleIntro {
		for i, lit := range [2]int{4, 9} {
			if tick < lit+6 {
				s.light[i] = max(0, min(1.15, float64(tick-lit+1)*0.22))
			}
		}
		s.forge = float64(tick-14) * titleForge
		if tick == 2 || tick == 3 {
			s.eyes = 2
		}
		return s
	}
	t := (tick - titleIntro) % len(titleMarch)
	s.march = titleMarch[t]
	if t >= 20 && t < 45 {
		s.gleam = float64(t-20) * 4.5
	}
	switch {
	case t < 50 || t > 75:
	case t < 52 || t == 66 || t == 67 || t == 75: // (They blink.)
		s.eyes = 1
	default:
		s.eyes = 2
	}
	return s
}

// The colors of the cave, from the dark to the light of the torches, and of
// what is in it.
var (
	titleWallColors  = []string{"14131c", "221d2a", "3a2a30", "5d3f38", "8a5b3c", "b98048"}
	titleFloorColors = []string{"1a1a22", "2c2a30", "4a3d3a", "745640", "a07848"}
	titleFlameColors = map[rune]string{'r': "d8432a", 'o': "ff8a2a", 'y': "ffd24a", 'w': "fffbe0"}
)

const (
	titleWood    = "6d4226"
	titleBowl    = "a9824f"
	titleSpark   = "ff8a2a"
	titleEmber   = "8a3a22"
	titleEye     = "ff5030"
	titlePupil   = "ffe060"
	titleBrow    = "a03020"
	titleEyeHalf = "7a2420"
	titleHot     = "fffbe8" // the letters as they are forged
	titleWarm    = "ffe080"
)

// titleFlames are the shapes of the flame of a torch.
var titleFlames = [][]string{
	{"..r..", ".ror.", ".oyo.", "royor", ".ywy.", ".oyo."},
	{".r...", ".rr..", ".ooy.", "royo.", ".ywyr", ".oyo."},
	{"...r.", "..rr.", ".yoo.", ".oyor", "rywy.", ".oyo."},
	{".....", "..r..", ".roo.", "royor", ".ywy.", ".oyo."},
}

// The torches of the large picture: their columns, and the row under their
// flames; the row of the eyes.
var titleTorches = [2]int{3, 72}

const (
	titleTorchRow = 16
	titleEyesRow  = 29
)

// titleEdges are the colors of the edges and shadows of the letters in the
// pictures of blocks.txt.
var titleEdges = []string{"3a1015", "150d14", "5a1f22"}

// titleLetters says whether the pixel x, y of the large picture is of a
// letter of the title.
var titleLetters = func() map[Point]bool {
	letters := map[Point]bool{}
	for i, left := range []int{14, 8} {
		for j, c := range titleWords[i] {
			for r, row := range titleFont[c] {
				for q, px := range row {
					for k := range 4 {
						if px == '#' {
							letters[Point{left + (j*6+q)*2 + k%2, 2 + i*12 + r*2 + k/2}] = true
						}
					}
				}
			}
		}
	}
	return letters
}()

// titleShade is the color of colors for the light l, from 0 to 1, on the
// pixel x, y.
func titleShade(colors []string, l float64, x, y int) string {
	l = min(max(l, 0), 0.9999) * float64(len(colors)-1)
	i := int(l)
	if l-float64(i) > (dither[y%4][x%4]+0.5)/16 {
		i++
	}
	return colors[min(i, len(colors)-1)]
}

// titleMix is the color a with the share k of b in it.
func titleMix(a, b string, k float64) string {
	mixed := ""
	for i := 0; i < 6; i += 2 {
		p, _ := strconv.ParseUint(a[i:i+2], 16, 8)
		q, _ := strconv.ParseUint(b[i:i+2], 16, 8)
		mixed += fmt.Sprintf("%02x", int(math.Round(float64(p)*(1-k)+float64(q)*k)))
	}
	return mixed
}

// animate is the picture p of the title at the step s.
func (p *blockPicture) animate(s titleStep) *blockPicture {
	cave := p == blocks()[blocksTitle]
	if !cave && s.tick < titleIntro {
		// (The letters alone have no torches to wait for.)
		s.forge = float64(s.tick) * titleForge
	}
	rows := make([][]string, len(p.rows))
	for y, row := range p.rows {
		rows[y] = make([]string, len(row))
		for x, was := range row {
			edge := slices.Contains(titleEdges, was)
			letter := was != "" && !edge && (!cave || titleLetters[Point{x, y}])
			forged := s.forge - float64(x) - float64(y%5)*0.7
			switch {
			case (edge || letter) && forged >= 0:
				rows[y][x] = titleLetter(was, letter, forged, s.gleam, x, y)
			case cave:
				rows[y][x] = titleCave(s.light, x, y, len(p.rows))
			}
		}
	}
	if cave {
		for i := range titleTorches {
			s.drawTorch(rows, i)
		}
		s.drawEyes(rows)
	}
	moved := &blockPicture{highlights: map[string][]Span{}}
	moved.draw(rows, noBlocks)
	return moved
}

// titleLetter is the color of the pixel x, y of the letters and their edges,
// was in the still picture: white-hot as it is forged (forged columns ago),
// and white in the gleam.
func titleLetter(was string, letter bool, forged, gleam float64, x, y int) string {
	if !letter {
		return was
	}
	if forged < 3 {
		return titleHot
	}
	if forged < 7 {
		was = titleMix(was, titleWarm, 0.6)
	}
	if d := float64(x) + float64(y)*0.8 - gleam; gleam >= 0 && d >= 0 && d < 4 {
		was = titleMix(was, "ffffff", 0.75)
	}
	return was
}

// titleCave is the color of the pixel x, y of the wall and the floor of the
// cave, height rows high, in the light of the torches.
func titleCave(light [2]float64, x, y, height int) string {
	l := 0.0
	for i, torch := range titleTorches {
		if k := light[i]; k > 0 {
			d := math.Hypot(float64(x-torch), float64(y-titleTorchRow)*1.1)
			l += max(0, 1-d/(32*k)) * min(k, 1.05)
		}
	}
	if y >= height-5 {
		l *= 0.9
		if (x*3+y*7)%11 == 0 {
			l -= 0.2
		}
		return titleShade(titleFloorColors, l, x, y)
	}
	l *= 0.95
	if y%3 == 2 || (x+y/3%2*3)%6 == 5 {
		l -= 0.16 // between the bricks
	}
	return titleShade(titleWallColors, l, x, y)
}

// drawTorch draws the torch i on rows: its flame and sparks if it burns.
func (s titleStep) drawTorch(rows [][]string, i int) {
	left := titleTorches[i]
	for y := titleTorchRow + 2; y < titleTorchRow+7; y++ {
		rows[y][left] = titleWood
	}
	for x := left - 1; x <= left+1; x++ {
		rows[titleTorchRow+2][x] = titleBowl
	}
	if s.light[i] == 0 {
		return
	}
	flame := titleFlames[int(dotNoise(s.tick/2, i+1, i+3)*float64(len(titleFlames)))]
	for y, row := range flame {
		for x, px := range row {
			if c := titleFlameColors[px]; c != "" {
				rows[titleTorchRow-4+y][left-2+x] = c
			}
		}
	}
	if s.light[i] < 0.5 {
		return
	}
	for spark := range 3 {
		age := (s.tick + spark*5 + i*7) % 15
		y := titleTorchRow - 5 - age
		x := left + int(math.Round(math.Sin(float64(age)*0.8+float64(spark)*2)*1.4))
		switch {
		case age < 5:
			rows[y][x] = titleSpark
		case age < 9:
			rows[y][x] = titleEmber
		}
	}
}

// drawEyes draws the eyes in the dark under the letters.
func (s titleStep) drawEyes(rows [][]string) {
	if s.eyes == 0 {
		return
	}
	for i, left := range []int{33, 40} {
		for x := left; x < left+3; x++ {
			rows[titleEyesRow][x] = titleEyeHalf
			if s.eyes == 2 {
				rows[titleEyesRow][x] = titleEye
			}
		}
		if s.eyes == 2 {
			rows[titleEyesRow][left+1] = titlePupil
			rows[titleEyesRow-1][left+2*i] = titleBrow
		}
	}
}

// corridor is the row under the title at the step s.
func (s titleStep) corridor() []titleCell {
	var row []titleCell
	for i, c := range titleCorridor {
		cell := titleCell{c.glyph, c.group}
		step, fallen := s.march.fallen[i]
		switch {
		case i == s.march.hero:
			cell = titleCell{titleCorridor[0].glyph, titleCorridor[0].group}
		case fallen && step < crumbleSteps && !noBraille:
			dots := dotTile(func(dx, dy int) bool {
				return dotNoise(4*i+dx, dy, step) < crumbleDense(step, dy)
			})
			if dots != "" {
				cell.text = dots
			}
		case i == 0 || fallen:
			cell = titleCell{glyphFloor, hlFloor}
		}
		row = append(row, cell)
	}
	return row
}

// titleGroup is the names of blockGroup: a step has pairs of colors that no
// picture of blocks.txt has, defined as they come (title_highlights).
var titleGroup = regexp.MustCompile("^" + hlBlocks + "([0-9a-f]{6})?(_[0-9a-f]{6})?$")

// screenChange is what a step of a screen that moves changes: the lines, by
// their numbers from 1, and all the highlights on them.
type screenChange struct {
	Lines      []changedLine     `json:"lines"`
	Highlights map[string][]Span `json:"highlights"`
}

type changedLine struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

func newScreenChange() screenChange {
	return screenChange{Lines: []changedLine{}, Highlights: map[string][]Span{}}
}

// titleChanges is what changes on the title screen for a window of size from
// the step from (titleStill too) to the step to.
func titleChanges(size Size, from, to int) screenChange {
	now := titleScreen(size, to)
	return now.changesFrom(titleScreen(size, from), len(now.Lines))
}

// changesFrom is what changes in the first n lines of s from those of old.
func (s Screen) changesFrom(old Screen, n int) screenChange {
	was, is := old.byLine(), s.byLine()
	change := newScreenChange()
	for i, l := range s.Lines[:n] {
		if i < len(old.Lines) && old.Lines[i] == l && slices.Equal(was[i+1], is[i+1]) {
			continue
		}
		change.Lines = append(change.Lines, changedLine{i + 1, l})
		for _, h := range is[i+1] {
			change.Highlights[h.group] = append(change.Highlights[h.group], h.Span)
		}
	}
	return change
}

// groupSpan is a highlight of a line.
type groupSpan struct {
	Span
	group string
}

// byLine are the highlights of each line of s, from the left.
func (s Screen) byLine() map[int][]groupSpan {
	lines := map[int][]groupSpan{}
	for group, spans := range s.Highlights {
		for _, sp := range spans {
			lines[sp.Line] = append(lines[sp.Line], groupSpan{sp, group})
		}
	}
	for _, l := range lines {
		// (Two may start together: always in the same order.)
		slices.SortFunc(l, func(a, b groupSpan) int {
			return cmp.Or(a.Col-b.Col, strings.Compare(a.group, b.group))
		})
	}
	return lines
}
