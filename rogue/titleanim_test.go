package rogue

import (
	"reflect"
	"strings"
	"testing"
)

// TestTitleSteps: each step of the title screen is as large as the still one
// and its highlights are defined; the changes of a step, applied to the one
// before, give it.
func TestTitleSteps(t *testing.T) { bothBlocks(t, testTitleSteps) }

func testTitleSteps(t *testing.T) {
	for _, size := range []Size{{120, 45}, {70, 45}, {40, 20}} {
		still := titleScreen(size, titleStill)
		shown := titleScreen(size, 0)
		for tick := range titleIntro + len(titleMarch) + 1 {
			s := titleScreen(size, tick)
			if len(s.Lines) != len(still.Lines) {
				t.Fatalf("%v: %d lines at %d, not %d", size, len(s.Lines), tick, len(still.Lines))
			}
			for i, l := range s.Lines {
				if cells(l) > size.Width {
					t.Errorf("%v: %d cells at %d", size, cells(l), tick)
				}
				if strings.Contains(l, "goda-rogue.vim") && l != still.Lines[i] {
					t.Errorf("%v: the version moves at %d", size, tick)
				}
			}
			for group := range s.Highlights {
				if strings.HasPrefix(group, hlBlocks) && !titleGroup.MatchString(group) {
					t.Errorf("not a group of blockGroup: %s", group)
				}
			}
			if tick > 0 {
				was, now := shown.byLine(), s.byLine()
				change := titleChanges(size, tick-1, tick)
				of := Screen{Highlights: change.Highlights}.byLine()
				for _, l := range change.Lines {
					shown.Lines[l.Line-1] = l.Text
					was[l.Line] = of[l.Line]
				}
				for i := range s.Lines {
					if shown.Lines[i] != s.Lines[i] || !reflect.DeepEqual(was[i+1], now[i+1]) {
						t.Fatalf("%v: line %d at %d", size, i+1, tick)
					}
				}
			}
			shown = s
		}
	}
}

// TestTitleStart: dark at first, the letters there at the end of the start.
func TestTitleStart(t *testing.T) {
	letters := func(tick int) int {
		n := 0
		for y, row := range blocks()[blocksTitle].animate(titleAt(tick)).rows {
			for x, c := range row {
				if titleLetters[Point{x, y}] && c == blocks()[blocksTitle].rows[y][x] {
					n++
				}
			}
		}
		return n
	}
	if n := letters(0); n != 0 {
		t.Errorf("%d pixels of the letters at first", n)
	}
	if n := letters(titleIntro); n != len(titleLetters) {
		t.Errorf("%d pixels of %d of the letters", n, len(titleLetters))
	}
}

// TestTitleMarch: the player passes every tile to the stairs, no monster
// before it is defeated, then goes down.
func TestTitleMarch(t *testing.T) {
	at := 0
	for i, w := range titleMarch {
		if w.hero != at && w.hero != at+1 {
			t.Errorf("from %d to %d", at, w.hero)
		}
		at = w.hero
		if at == len(titleCorridor) {
			break
		}
		if g := titleCorridor[at].group; strings.HasPrefix(g, hlRank) && w.fallen[at] != crumbleSteps {
			t.Errorf("step %d: on the monster at %d", i, at)
		}
	}
	if at != len(titleCorridor) {
		t.Errorf("ends at %d", at)
	}
}
