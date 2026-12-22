package rogue

import "strings"

// The title screen, shown by goda_rogue#start() under the menus before a
// run (Shougo, 2026-12-06: "a title screen at least"): the name in
// letters of walls, a corridor from the player to the stairs with a
// monster of each rank on the way, the version.

// titleFont is the letters of the title, five rows of five: # a wall.
var titleFont = map[rune][5]string{
	'G': {".###.", "#....", "#.###", "#...#", ".###."},
	'O': {".###.", "#...#", "#...#", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "####."},
	'A': {".###.", "#...#", "#####", "#...#", "#...#"},
	'R': {"####.", "#...#", "####.", "#..#.", "#...#"},
	'U': {"#...#", "#...#", "#...#", "#...#", ".###."},
	'E': {"#####", "#....", "####.", "#....", "#####"},
}

// titleWords are the words of the title, a block of letters each.
var titleWords = []string{"GODA", "ROGUE"}

// titleCorridor is the row under the title: the player, the floor, a
// monster of each rank (its color), the stairs.
var titleCorridor = []struct{ glyph, group string }{
	{"主", hlPlayer}, {glyphFloor, hlFloor}, {glyphFloor, hlFloor},
	{"鼠", hlRank + "1"}, {glyphFloor, hlFloor}, {glyphFloor, hlFloor},
	{"蛙", hlRank + "2"}, {glyphFloor, hlFloor}, {glyphFloor, hlFloor},
	{"鬼", hlRank + "3"}, {glyphFloor, hlFloor}, {glyphFloor, hlFloor},
	{"龍", hlRank + "4"}, {glyphFloor, hlFloor}, {glyphFloor, hlFloor},
	{glyphStairs, hlStairs},
}

// titleMenuRoom is the rows left under the title screen for the menus:
// the window of the first menu (seven choices and its borders) and a
// blank line (Shougo 2026-12-06: the menu covered the title).
const titleMenuRoom = 10

// TitleScreen is the title screen for a window of size: in the middle of
// it, the title in letters of walls where it fits, else in a line; as
// high as leaves room for the menus under it.
func TitleScreen(size Size) Screen {
	s := Screen{Highlights: map[string][]Span{}}
	var rows [][]titleCell
	if titleWidth()*2 <= size.Width {
		for i, word := range titleWords {
			if i > 0 {
				rows = append(rows, nil)
			}
			for r := range 5 {
				var row []titleCell
				for j, c := range word {
					if j > 0 {
						row = append(row, titleCell{"　", ""})
					}
					for _, px := range titleFont[c][r] {
						if px == '#' {
							row = append(row, titleCell{glyphWall, hlWall})
						} else {
							row = append(row, titleCell{"　", ""})
						}
					}
				}
				rows = append(rows, row)
			}
		}
	} else {
		rows = append(rows, []titleCell{{"goda-rogue", ""}})
	}
	rows = append(rows, nil)
	var corridor []titleCell
	for _, c := range titleCorridor {
		corridor = append(corridor, titleCell{c.glyph, c.group})
	}
	rows = append(rows, corridor, nil,
		[]titleCell{{"goda-rogue.vim v" + Version(), ""}},
		[]titleCell{{tr("Vim と Neovim で遊ぶローグライク"), ""}})

	// Room under it for the window of the menus (goda_rogue.vim
	// s:prompt_row: it opens under the title, not over it), where the
	// window is high enough.
	room := 0
	if size.Height >= len(rows)+titleMenuRoom {
		room = titleMenuRoom
	}
	top := max((size.Height-len(rows)-room)/2, 0)
	for range top {
		s.Lines = append(s.Lines, "")
	}
	for _, row := range rows {
		width := 0
		for _, c := range row {
			width += cells(c.text)
		}
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", max((size.Width-width)/2, 0)))
		lnum := len(s.Lines) + 1
		var last *Span
		lastGroup := ""
		for _, c := range row {
			start := b.Len() + 1
			b.WriteString(c.text)
			if c.group == "" {
				last = nil
				continue
			}
			// (A span joined to the one before it of the same group.)
			if last != nil && lastGroup == c.group && last.End == start {
				last.End = start + len(c.text)
				continue
			}
			s.Highlights[c.group] = append(s.Highlights[c.group], Span{lnum, start, start + len(c.text)})
			spans := s.Highlights[c.group]
			last, lastGroup = &spans[len(spans)-1], c.group
		}
		s.Lines = append(s.Lines, strings.TrimRight(b.String(), " 　"))
	}
	s.Cursor = [2]int{1, 1}
	return s
}

// titleCell is a part of a row of the title screen, and its highlight
// group ("" for none).
type titleCell struct{ text, group string }

// titleWidth is the width of the widest word of the title, in tiles.
func titleWidth() int {
	w := 0
	for _, word := range titleWords {
		n := len([]rune(word))
		w = max(w, n*5+n-1)
	}
	return w
}
