package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestBlocks: the pictures of blocks.txt are whole: rows of the same width,
// an even number of them, of colors that it has; every group is defined.
func TestBlocks(t *testing.T) {
	width, rows, name := 0, 0, ""
	colors := map[rune]bool{'.': true}
	end := func() {
		if rows%2 != 0 || name != "" && rows == 0 {
			t.Errorf("%s: %d rows", name, rows)
		}
		width, rows, colors = 0, 0, map[rune]bool{'.': true}
	}
	for line := range strings.Lines(blocksText) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "= "):
			end()
			name = line[2:]
		case line == "" || line[0] == '#':
		case len(line) == 9 && line[1] == ' ':
			colors[rune(line[0])] = true
		default:
			rows++
			if width == 0 {
				width = len(line)
			}
			if len(line) != width {
				t.Errorf("%s: row %d of %d, not %d", name, rows, len(line), width)
			}
			for _, r := range line {
				if !colors[r] {
					t.Errorf("%s: no color %c", name, r)
				}
			}
		}
	}
	end()
	defined := strings.Join(blockCommands(), "\n") + "\n"
	for flat, all := range map[bool]map[string]*blockPicture{false: halfBlocks(), true: flatBlocks()} {
		for name, p := range all {
			for group := range p.highlights {
				if !isPart(name) && !strings.Contains(defined, "highlight default "+group+" cterm") {
					t.Errorf("%s: %s is not defined", name, group)
				}
			}
			for i, l := range p.lines {
				if cells(l) != p.width {
					t.Errorf("%s: line %d of %d cells, not %d", name, i+1, cells(l), p.width)
				}
				if flat && strings.Trim(l, " ") != "" {
					t.Errorf("%s: %q is not of spaces", name, l)
				}
			}
			if half := halfBlocks()[name]; p.width != half.width || len(p.lines) != len(half.lines) {
				t.Errorf("%s: %d x %d, of half blocks %d x %d", name, p.width, len(p.lines), half.width, len(half.lines))
			}
		}
	}
	if blocks()[blocksTitle] == nil || blocks()[blocksTitleSmall] == nil {
		t.Error("no title")
	}
}

// TestBlockGroup: the two colors of a character, and the one of the 256.
func TestBlockGroup(t *testing.T) {
	p := &blockPicture{highlights: map[string][]Span{}}
	p.draw([][]string{{"ff0000", "ff0000", "", "", "ff0000"}, {"ff0000", "0000ff", "0000ff", "", ""}}, false)
	if p.lines[0] != " ▀▄ ▀" {
		t.Errorf("%q", p.lines[0])
	}
	for group, at := range map[string]int{"_ff0000": 1, "ff0000_0000ff": 2, "0000ff": 5, "ff0000": 9} {
		if s := p.highlights[hlBlocks+group]; len(s) != 1 || s[0].Col != at {
			t.Errorf("%s: %v", group, s)
		}
	}
	for rgb, want := range map[string]int{"ff0000": 196, "0000ff": 21, "ffffff": 231, "080808": 232, "5f87af": 67} {
		if got := termColor(rgb); got != want {
			t.Errorf("%s: %d, not %d", rgb, got, want)
		}
	}
}

// bothBlocks runs test with half blocks and without.
func bothBlocks(t *testing.T, test func(*testing.T)) {
	defer func() { noBlocks = false }()
	for _, noBlocks = range []bool{false, true} {
		t.Run(fmt.Sprintf("no half blocks: %v", noBlocks), test)
	}
}

// TestFlatPixel: two pixels as one: alike, the color between them; else the
// one that stands out, whichever of them it is; a color before none.
func TestFlatPixel(t *testing.T) {
	const sky, haze, star, line = "101040", "202050", "ffffff", "000000"
	rows := [][]string{
		{sky, sky, sky, "", sky, star, star, star},
		{sky, haze, star, sky, "", star, line, star},
		{sky, sky, sky, sky, sky, star, star, star},
		{sky, sky, sky, sky, sky, star, star, star},
	}
	for x, want := range []string{sky, "181848", star, sky, sky, star, line, star} {
		if got := flatPixel(rows, x, 0); got != want {
			t.Errorf("%d: %s, not %s", x, got, want)
		}
	}
}

// TestClearPicture: a run cleared has one of the pictures beside its result,
// the same as it is drawn again, and all of them come; none where there is no
// room.  Without half blocks it is of spaces.
func TestClearPicture(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	drawn := func(s Screen) bool {
		return slices.ContainsFunc(s.Lines, func(l string) bool { return strings.ContainsAny(l, "▀▄") })
	}
	size := Size{Width: 100, Height: 50}
	came := map[*blockPicture]bool{}
	for i := range 200 {
		g := NewGame(d, fmt.Sprint(i))
		g.end(true, "%dF を踏破した", g.Depth)
		came[blocks()[g.clearPicture()]] = true
		if i > 0 {
			continue
		}
		s := g.Render(size)
		if !drawn(s) || s.PictureEnd == 0 {
			t.Error("no picture")
		}
		if !slices.Equal(s.Lines, g.Render(size).Lines) {
			t.Error("another picture")
		}
		if drawn(g.Render(Size{Width: 50, Height: 50})) {
			t.Error("a picture with no room for it")
		}
		noBlocks = true
		if s := g.Render(size); drawn(s) || s.PictureEnd == 0 || !s.PictureMoves {
			t.Error("no picture of spaces with no half blocks")
		}
		noBlocks = false
	}
	for name, p := range blocks() {
		if !strings.HasPrefix(name, blocksClear) {
			continue
		}
		if !came[p] {
			t.Errorf("%s never came", name)
		}
		if p.width > 48 || len(p.lines) != pictureHeight {
			t.Errorf("%s: %d x %d", name, p.width, len(p.lines))
		}
	}
}

// TestTitlePicture: the larger one with room for the menus, else the
// letters; the title screen is no wider than its window.
func TestTitlePicture(t *testing.T) {
	for _, c := range []struct {
		size Size
		want string
	}{
		{Size{120, 45}, blocksTitle}, {Size{80, 37}, blocksTitle}, {Size{80, 36}, blocksTitleSmall},
		{Size{70, 45}, blocksTitleSmall}, {Size{50, 45}, ""},
	} {
		if got := titlePicture(c.size); got != blocks()[c.want] {
			t.Errorf("%v: not %q", c.size, c.want)
		}
		s := titleScreen(c.size, titleStill)
		for group, spans := range s.Highlights {
			for _, sp := range spans {
				if sp.End > len(s.Lines[sp.Line-1])+1 {
					t.Errorf("%v: %s past the end of line %d", c.size, group, sp.Line)
				}
			}
		}
		for _, l := range s.Lines {
			if cells(l) > c.size.Width {
				t.Errorf("%v: %d cells", c.size, cells(l))
			}
		}
	}
}
