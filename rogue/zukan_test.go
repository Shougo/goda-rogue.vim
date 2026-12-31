package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestZukan: the book has every family once, with all its ranks; no line is
// wider than the window, and the highlights lie on
// the lines, in wide and narrow windows.
func TestZukan(t *testing.T) { bothBlocks(t, testZukan) }

func testZukan(t *testing.T) {
	families := map[string]bool{}
	for name := range pictures() {
		glyph, _, _ := strings.Cut(name, " ")
		families[glyph] = true
	}
	for _, width := range []int{160, 120, 80, 60} {
		s, err := zukanPage(nil, width)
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

// zukanLine is the line of the monster name in the book of g.
func zukanLine(t *testing.T, g *Game, name string) string {
	t.Helper()
	s, err := zukanPage(g, 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range s.Lines {
		if _, after, ok := strings.Cut(l, name+"  ランク"); ok {
			return after
		}
	}
	t.Fatalf("no %s", name)
	return ""
}

// TestZukanRun: in a run the numbers are corrected by the dungeon and the
// depth as those of a monster of the floor, and the floors are told; not
// from the menus.
func TestZukanRun(t *testing.T) {
	for _, c := range []struct {
		dungeon, course, name string
		depth                 int
		want                  string
	}{
		{"", "", "大鼠", 0, "2  通常  HP 20  攻撃 6  防御 4  経験値 10"},
		{"gogofar", "20f", "大鼠", 1, "2  通常  HP 30  攻撃 9  防御 4  経験値 10  "},
		{"cave", "", "鉄鼠", 11, "4  通常  HP 87  攻撃 20  防御 14  経験値 90"},
		{"shura", "", "鉄鼠2", 1, "4  通常  HP 48  攻撃 16  防御 10  経験値 90  "},
	} {
		var g *Game
		if c.dungeon != "" {
			d, err := LoadBuiltin(c.dungeon)
			if err != nil {
				t.Fatal(err)
			}
			if c.course != "" {
				d = d.WithCourse(d.Course(c.course))
			}
			g = newGame(d, "zukan")
			g.Depth = c.depth
		}
		got := zukanLine(t, g, c.name)
		numbers, floors := strings.CutSuffix(c.want, "  ")
		if !strings.HasPrefix(got, numbers) || strings.Contains(got, "F") != floors {
			t.Errorf("%s %s: %q, want %q", c.dungeon, c.name, got, c.want)
		}
	}
}

// TestFloorsOf: rows that touch are one span.
func TestFloorsOf(t *testing.T) {
	d := &Dungeon{Floors: 20, MonsterRows: []FloorRow{{1, 3, "a", 1}, {4, 6, "a", 2}, {9, 9, "a", 1}, {15, 99, "a", 1}, {12, 12, "a", 0}, {7, 7, "b", 1}}}
	if got := d.floorsOf("a"); got != "1〜6F 9F 15〜20F" {
		t.Errorf("%q", got)
	}
	// A course has the floors of deeper ones, from its start, and sets.
	d.course = &Course{Start: 2, MonsterFloors: 2, dungeonFloors: 20}
	d.course.Sets = []EnemySet{{5, 6, 1, []string{"b", "a"}}, {4, 4, 1, []string{"a"}}}
	d.course.setCounts = []setCount{{5, 6, 1, 1}}
	d.Floors = 14
	if got := d.floorsOf("a"); got != "2〜3F 5〜6F 8〜14F" {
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
