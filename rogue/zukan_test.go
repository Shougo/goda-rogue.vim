package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestZukan: the book has every family once, with all its ranks; no line is
// wider than the window, and the highlights lie on
// the lines, in wide and narrow windows.
func TestZukan(t *testing.T) {
	families := map[string]bool{}
	for name := range pictures() {
		glyph, _, _ := strings.Cut(name, " ")
		families[glyph] = true
	}
	for _, width := range []int{160, 120, 80, 60} {
		s, err := zukanPage(width)
		if err != nil {
			t.Fatal(err)
		}
		page := strings.Join(s.Lines, "\n")
		for glyph := range families {
			n := 0
			for _, l := range s.Lines {
				if strings.HasPrefix(l, glyph+"  ") && strings.Contains(l, "・") && !strings.Contains(l, "ランク") {
					n++
				}
			}
			if n != 1 {
				t.Errorf("width %d: %s %d times", width, glyph, n)
			}
		}
		for _, name := range []string{"鼠", "龍帝", "写し王"} {
			if !strings.Contains(page, name+"  ランク") {
				t.Errorf("width %d: no %s", width, name)
			}
		}
		for i, l := range s.Lines {
			if cells(l) > width {
				t.Errorf("width %d: line %d of %d cells: %q", width, i+1, cells(l), l)
			}
		}
		for group, spans := range s.Highlights {
			for _, sp := range spans {
				if sp.Line < 1 || sp.Line > len(s.Lines) || sp.Col < 1 || sp.End <= sp.Col || sp.End > len(s.Lines[sp.Line-1])+1 {
					t.Fatalf("width %d: %s %+v", width, group, sp)
				}
			}
		}
	}
}

// TestFloorsOf: rows that touch are one span.
func TestFloorsOf(t *testing.T) {
	d := &Dungeon{Floors: 20, MonsterRows: []FloorRow{{1, 3, "a", 1}, {4, 6, "a", 2}, {9, 9, "a", 1}, {15, 99, "a", 1}, {12, 12, "a", 0}, {7, 7, "b", 1}}}
	if got := d.floorsOf("a"); got != "1〜6F 9F 15〜20F" {
		t.Errorf("%q", got)
	}
}

// TestWrapCells: a closing mark does not begin a line, and a field is not
// cut.
func TestWrapCells(t *testing.T) {
	if got := wrapCells("あいう。えお", 6); !slices.Equal(got, []string{"あいう。", "えお"}) {
		t.Errorf("%q", got)
	}
	if got := wrapFields("ab  cd  ef", 6); !slices.Equal(got, []string{"ab  cd", "  ef"}) {
		t.Errorf("%q", got)
	}
}
