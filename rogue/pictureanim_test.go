package rogue

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestPictureSteps: each step of every picture is as large, in cells and
// bytes, as the still one, keeps nearly all its dots, and has highlights
// that are defined and lie on it.
func TestPictureSteps(t *testing.T) {
	noBlocks = true // (In braille.)
	defer func() { noBlocks = false }()
	d, err := LoadBuiltin("shura")
	if err != nil {
		t.Fatal(err)
	}
	defined := strings.Join(highlightCommands("dark"), "\n") + strings.Join(highlightCommands("light"), "\n")
	dots := func(rows []pictureRow, group string) int {
		n := 0
		for _, r := range rows {
			for _, sp := range r.spans {
				if sp.group != group {
					continue
				}
				for _, c := range r.text[sp.Col-1 : sp.End-1] {
					for _, row := range dotBits {
						for _, bit := range row {
							if (c-0x2800)&bit != 0 {
								n++
							}
						}
					}
				}
			}
		}
		return n
	}
	seen := map[string]bool{}
	for _, def := range d.Monsters {
		keys := def.pictureKeys()
		if len(keys) == 0 {
			t.Fatalf("%s: no picture", def.Name)
		}
		k := keys[0]
		if seen[k.name+k.element] {
			continue
		}
		seen[k.name+k.element] = true
		still := pictureStep(k, -1)
		if len(still) != len(pictures()[k.name]) {
			t.Fatalf("%s: %d lines", k.name, len(still))
		}
		moved := false
		for step := range pictureSteps {
			rows := pictureStep(k, step)
			for y, r := range rows {
				if cells(r.text) != pictureBox || len(r.text) != pictureBox*len(pictureBlank) {
					t.Fatalf("%s: line %d at %d of %d cells, %d bytes", k.name, y+1, step, cells(r.text), len(r.text))
				}
				for _, sp := range r.spans {
					if sp.Line != y+1 || sp.Col < 1 || sp.End <= sp.Col || sp.End > len(r.text)+1 {
						t.Fatalf("%s: %+v at %d", k.name, sp, step)
					}
					if !strings.Contains(defined, sp.group+" ") {
						t.Fatalf("%s: %s is not defined", k.name, sp.group)
					}
				}
				moved = moved || r.text != still[y].text
			}
			if n, all := dots(rows, k.group), dots(still, k.group); n*10 < all*8 {
				t.Errorf("%s: %d dots of %d at %d", k.name, n, all, step)
			}
		}
		if !moved {
			t.Errorf("%s does not move", k.name)
		}
	}
	for glyph := range motions {
		if pictures()[glyph] == nil {
			t.Errorf("motions: no picture of %s", glyph)
		}
	}
}

// TestZukanSteps: the changes of the steps, applied to the lines of the book
// in sight, give what it is at the last; the text beside the pictures stays,
// at the same bytes.
func TestZukanSteps(t *testing.T) { bothBlocks(t, testZukanSteps) }

func testZukanSteps(t *testing.T) {
	for _, width := range []int{120, 80, 70, 50} {
		b, err := zukanPage(nil, width)
		if err != nil {
			t.Fatal(err)
		}
		beside := func(l string) string {
			return strings.TrimLeftFunc(l, func(r rune) bool { return r >= 0x2800 && r < 0x2900 || strings.ContainsRune("▀▄"+pictureBlank, r) })
		}
		first, last := 20, 70
		lines, spans := slices.Clone(b.Lines), b.byLine()
		apply := func(c screenChange) {
			of := Screen{Highlights: c.Highlights}.byLine()
			for _, l := range c.Lines {
				was := lines[l.Line-1]
				if a, b := beside(was), beside(l.Text); a != b || a != "" && len(was) != len(l.Text) {
					t.Errorf("width %d: line %d: %q, not %q", width, l.Line, b, a)
				}
				lines[l.Line-1], spans[l.Line] = l.Text, of[l.Line]
			}
		}
		apply(b.changes(first, last, -1, 0))
		for step := range 30 {
			apply(b.changes(first, last, step, step+1))
		}
		n := 0
		for _, pics := range b.pictures {
			for i, r := range b.rows(pics, 30) {
				line := pics.first + i
				if line < first || line > last {
					continue
				}
				n++
				want := Screen{Highlights: map[string][]Span{}}
				for _, sp := range r.spans {
					addSpan(want.Highlights, sp.group, Span{line, sp.Col, sp.End})
				}
				if lines[line-1] != r.text || len(spans[line]) != len(want.byLine()[line]) {
					t.Fatalf("width %d: line %d", width, line)
				}
			}
		}
		if n == 0 {
			t.Errorf("width %d: no pictures", width)
		}
	}
	if c := pictureChanges(pictureKey{"鬼", "Plain", hlRank + "1"}, 3, 3); !reflect.DeepEqual(c, newScreenChange()) {
		t.Errorf("no step: %+v", c)
	}
}

func BenchmarkZukanStep(b *testing.B) {
	z, err := zukanPage(nil, 120)
	if err != nil {
		b.Fatal(err)
	}
	for i := range b.N {
		z.changes(20, 70, i, i+1)
	}
}
