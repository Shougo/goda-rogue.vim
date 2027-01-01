package rogue

import (
	"cmp"
	_ "embed"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The color pictures of the title screen and of the end of a run, in half
// blocks (Shougo 2026-12-30: "the colors are very good"): a character is two
// pixels, one over the other, each of a color of its own, the character's
// and its background. So a character has a highlight group of its two
// colors, blockGroup, which highlightCommands defines.
//
// Where ▀ is not one cell wide ('ambiwidth' "double", Setup.NoBlocks), they
// would come apart: there a character is a space, of one color, that of its
// two pixels together (flatPixel). They are as large, and half as fine from
// top to bottom.

//go:embed blocks.txt
var blocksText string

// The names of the pictures in blocks.txt.
const (
	blocksClear      = "clear " // (the start of several: clearPicture)
	blocksFallen     = "fallen"
	blocksGrave      = "end grave"
	blocksTitle      = "title"
	blocksTitleSmall = "title small"
)

// hlBlocks starts the groups of blockGroup.
const hlBlocks = "GodaRogueBlock"

// noBlocks draws them of spaces only (Setup.NoBlocks).
var noBlocks bool

// blocks are the pictures of blocks.txt, by name.
func blocks() map[string]*blockPicture {
	if noBlocks {
		return flatBlocks()
	}
	return halfBlocks()
}

var (
	halfBlocks = sync.OnceValue(func() map[string]*blockPicture { return readBlocks(false) })
	flatBlocks = sync.OnceValue(func() map[string]*blockPicture { return readBlocks(true) })
)

// readBlocks reads blocks.txt, for pictures of spaces only if flat.
func readBlocks(flat bool) map[string]*blockPicture {
	all := map[string]*blockPicture{}
	for name, art := range readPixels(blocksText) {
		p := &blockPicture{highlights: map[string][]Span{}}
		p.draw(art.paint(art.colors), flat)
		all[name] = p
	}
	return all
}

// pixels is a picture as it is written: its rows of keys, and their colors
// (rrggbb; none for the key of an empty pixel).
type pixels struct {
	colors map[rune]string
	rows   []string
}

// readPixels reads the pictures of text (blocks.txt says how), by name.
func readPixels(text string) map[string]pixels {
	all := map[string]pixels{}
	name := ""
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		p := all[name]
		if of, ok := strings.CutPrefix(line, "= "); ok {
			name, p = of, pixels{colors: map[rune]string{}}
		} else if name == "" || line == "" {
			continue
		} else if len(line) == 9 && line[1] == ' ' {
			p.colors[rune(line[0])] = line[3:]
		} else {
			p.rows = append(p.rows, line)
		}
		all[name] = p
	}
	return all
}

// paint is the rows of pixels of p in the colors of its keys.
func (p pixels) paint(colors map[rune]string) [][]string {
	rows := make([][]string, len(p.rows))
	for y, line := range p.rows {
		for _, r := range line {
			rows[y] = append(rows[y], colors[r])
		}
	}
	return rows
}

// blockPicture is a picture in half blocks: its lines, width cells wide, and
// their highlights.
type blockPicture struct {
	rows       [][]string // the pixels: rrggbb, "" for none
	lines      []string
	width      int
	highlights map[string][]Span
}

// draw makes the lines of the picture of its rows of pixels, their colors
// as rrggbb ("" for none), of spaces only if flat.
func (p *blockPicture) draw(rows [][]string, flat bool) {
	p.rows = rows
	for y := 0; y+1 < len(rows); y += 2 {
		var b strings.Builder
		for x, top := range rows[y] {
			bottom := rows[y+1][x]
			if flat {
				top = flatPixel(rows, x, y)
				bottom = top
			}
			start := b.Len() + 1
			b.WriteString(halfBlock(top, bottom, " "))
			if top != "" || bottom != "" {
				addSpan(p.highlights, blockGroup(top, bottom), Span{y/2 + 1, start, b.Len() + 1})
			}
		}
		p.lines = append(p.lines, b.String())
		p.width = max(p.width, len(rows[y]))
	}
}

// halfBlock is the character of the pixels top and bottom in the colors of
// blockGroup: blank where they are one.
func halfBlock(top, bottom, blank string) string {
	switch {
	case top == bottom:
		return blank
	case top == "":
		return "▄"
	}
	return "▀"
}

// flatAlike is how far apart (colorDistance) two colors may be to be mixed.
const flatAlike = 9 * 70 * 70

// flatAround is how many columns to each side are looked at for what stands
// out: with one, an edge between two colors comes out in teeth.
const flatAround = 2

// flatPixel is the color of the pixels x, y and x, y+1 of rows as one: of two
// alike (a sky, a wall) the one between them; else that which stands out
// from what is around, as a mix would blur the lines and what is small (an
// eye, a star). A color goes before none.
func flatPixel(rows [][]string, x, y int) string {
	top, bottom := rows[y][x], rows[y+1][x]
	switch {
	case top == bottom || bottom == "":
		return top
	case top == "":
		return bottom
	case colorDistance(top, bottom) < flatAlike:
		return titleMix(top, bottom, 0.5)
	}
	lead := 0.0 // of top
	for ny := y - 1; ny <= y+2; ny++ {
		for nx := x - flatAround; nx <= x+flatAround; nx++ {
			if nx == x && (ny == y || ny == y+1) || ny < 0 || ny >= len(rows) || nx < 0 || nx >= len(rows[ny]) {
				continue
			}
			c := cmp.Or(rows[ny][nx], flatGround)
			lead += math.Sqrt(float64(colorDistance(top, c))) - math.Sqrt(float64(colorDistance(bottom, c)))
		}
	}
	if lead < 0 {
		return bottom
	}
	return top
}

// flatGround is taken for the background of the screen, where there is no
// color.
const flatGround = "1e222e"

// rgb is the color rrggbb.
func rgb(color string) [3]int {
	n, _ := strconv.ParseUint(color, 16, 32)
	return [3]int{int(n >> 16), int(n >> 8 & 255), int(n & 255)}
}

// colorDistance is how far the colors a and b (rrggbb) are apart.
func colorDistance(a, b string) int { return distance(rgb(a), rgb(b)) }

// distance is how far the colors a and b are apart to the eye, squared.
func distance(a, b [3]int) int {
	d := 0
	for i, w := range [3]int{3, 4, 2} {
		d += w * (a[i] - b[i]) * (a[i] - b[i])
	}
	return d
}

// clearPicture is the name of the picture of the run g, cleared: one of several
// (Shougo 2026-12-30), another each run. It is of the seed and the length of
// the run, so that it stays as the screen is drawn again, and takes no
// random number of the game.
func (g *Game) clearPicture() string {
	var names []string
	for name := range blocks() {
		if strings.HasPrefix(name, blocksClear) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	h := fnv.New32a()
	fmt.Fprintf(h, "%s %d %d", g.Seed, g.Turn, g.Kills)
	return names[h.Sum32()%uint32(len(names))]
}

// blockGroup is the group of a character with the pixels top and bottom.
func blockGroup(top, bottom string) string {
	switch {
	case top == bottom:
		return hlBlocks + "_" + bottom
	case bottom == "":
		return hlBlocks + top
	case top == "":
		return hlBlocks + bottom
	}
	return hlBlocks + top + "_" + bottom
}

// blockCommands define the groups of all the still pictures; those of the
// steps of the ones that move are defined as they come (title_highlights).
var blockCommands = sync.OnceValue(func() []string {
	var cmds []string
	// (Of both kinds: 'ambiwidth' may change.)
	for _, all := range []map[string]*blockPicture{halfBlocks(), flatBlocks()} {
		for name, p := range all {
			if isPart(name) {
				continue
			}
			for group := range p.highlights {
				cmds = append(cmds, blockCommand(group))
			}
		}
	}
	slices.Sort(cmds)
	return slices.Compact(cmds)
})

// blockCommand defines group, one of blockGroup.
func blockCommand(group string) string {
	fg, bg, _ := strings.Cut(strings.TrimPrefix(group, hlBlocks), "_")
	cmd := "highlight default " + group
	if fg != "" {
		cmd += fmt.Sprintf(" ctermfg=%d guifg=#%s", termColor(fg), fg)
	}
	if bg != "" {
		cmd += fmt.Sprintf(" ctermbg=%d guibg=#%s", termColor(bg), bg)
	}
	return cmd
}

// termColor is the color of the 256 of a terminal nearest to rrggbb: of its
// cube or its grays, the first 16 being whatever the user made them.
func termColor(color string) int {
	want := rgb(color)
	// Of the cube, the nearest level of each of red, green and blue.
	best := 16
	var got [3]int
	for i, d := range [3]int{36, 6, 1} {
		near := 0
		for n, v := range cubeLevels {
			if abs(v-want[i]) < abs(cubeLevels[near]-want[i]) {
				near = n
			}
		}
		best += d * near
		got[i] = cubeLevels[near]
	}
	least := distance(got, want)
	for c := 232; c < 256; c++ {
		v := 8 + 10*(c-232)
		if d := distance([3]int{v, v, v}, want); d < least {
			best, least = c, d
		}
	}
	return best
}

// cubeLevels are how much red, green or blue the colors of the cube of a
// terminal have.
var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// addBeside adds lines, width cells wide, and their highlights to the right
// of the lines of s from the line first (from 0) on, if a window of window
// cells holds both; it says whether it did.  The lines may start with margin
// cells more, which go into the gap before them.
func (s *Screen) addBeside(lines []string, highlights map[string][]Span, first, width, window, margin int) bool {
	if first < 0 || first+len(lines) > len(s.Lines) {
		return false
	}
	col := 0
	for _, l := range s.Lines[first : first+len(lines)] {
		col = max(col, cells(l)+pictureGap)
	}
	if col+width > window {
		return false
	}
	s.PictureEnd = first + len(lines)
	s.join(lines, highlights, first, col-margin)
	return true
}

// join adds lines and their highlights at the column col (from 0) of the
// lines of s from the line first on, which end before it.
func (s *Screen) join(lines []string, highlights map[string][]Span, first, col int) {
	starts := make([]int, len(lines))
	for i, l := range lines {
		text := padCells(s.Lines[first+i], col)
		starts[i] = len(text)
		s.Lines[first+i] = text + l
	}
	for group, spans := range highlights {
		for _, sp := range spans {
			off := starts[sp.Line-1]
			addSpan(s.Highlights, group, Span{first + sp.Line, off + sp.Col, off + sp.End})
		}
	}
}
