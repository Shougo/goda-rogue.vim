package rogue

import (
	_ "embed"
	"fmt"
	"hash/fnv"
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
// They are not drawn where ▀ is not one cell wide ('ambiwidth' "double",
// Setup.NoBlocks): they would come apart.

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

// noBlocks shows none of them (Setup.NoBlocks).
var noBlocks bool

// blocks are the pictures of blocks.txt, by name.
var blocks = sync.OnceValue(func() map[string]*blockPicture {
	all := map[string]*blockPicture{}
	var p *blockPicture
	var colors map[rune]string
	var rows [][]string
	for line := range strings.Lines(blocksText + "= \n") {
		line = strings.TrimSpace(line)
		name, start := strings.CutPrefix(line+" ", "= ")
		switch {
		case start:
			if p != nil {
				p.draw(rows)
			}
			p, colors, rows = &blockPicture{highlights: map[string][]Span{}}, map[rune]string{}, nil
			all[strings.TrimSpace(name)] = p
		case line == "" || p == nil || line[0] == '#':
		case len(line) == 9 && line[1] == ' ':
			colors[rune(line[0])] = line[3:]
		default:
			row := make([]string, 0, len(line))
			for _, r := range line {
				row = append(row, colors[r])
			}
			rows = append(rows, row)
		}
	}
	delete(all, "")
	return all
})

// blockPicture is a picture in half blocks: its lines, width cells wide, and
// their highlights.
type blockPicture struct {
	rows       [][]string // the pixels: rrggbb, "" for none
	lines      []string
	width      int
	highlights map[string][]Span
}

// draw makes the lines of the picture of its rows of pixels, their colors
// as rrggbb ("" for none).
func (p *blockPicture) draw(rows [][]string) {
	p.rows = rows
	for y := 0; y+1 < len(rows); y += 2 {
		var b strings.Builder
		for x, top := range rows[y] {
			bottom := rows[y+1][x]
			start := b.Len() + 1
			switch {
			case top == bottom:
				b.WriteString(" ")
			case top == "":
				b.WriteString("▄")
			default:
				b.WriteString("▀")
			}
			if top != "" || bottom != "" {
				addSpan(p.highlights, blockGroup(top, bottom), Span{y/2 + 1, start, b.Len() + 1})
			}
		}
		p.lines = append(p.lines, b.String())
		p.width = max(p.width, len(rows[y]))
	}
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
	for name, p := range blocks() {
		if isPart(name) {
			continue
		}
		for group := range p.highlights {
			cmds = append(cmds, blockCommand(group))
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
func termColor(rgb string) int {
	n, _ := strconv.ParseUint(rgb, 16, 32)
	want := [3]int{int(n >> 16), int(n >> 8 & 255), int(n & 255)}
	best, least := 0, 1<<30
	for c := 16; c < 256; c++ {
		var got [3]int
		if c >= 232 {
			v := 8 + 10*(c-232)
			got = [3]int{v, v, v}
		} else {
			for i, d := range [3]int{36, 6, 1} {
				if v := (c - 16) / d % 6; v > 0 {
					got[i] = 55 + 40*v
				}
			}
		}
		d := 0
		for i, w := range [3]int{3, 4, 2} {
			d += w * (got[i] - want[i]) * (got[i] - want[i])
		}
		if d < least {
			best, least = c, d
		}
	}
	return best
}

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
