package rogue

import (
	"strings"
	"testing"
)

// TestTitleScreen: the title in letters of walls where they fit and those in
// color do not, in a line where they do not either; each highlight on what it
// colors.
func TestTitleScreen(t *testing.T) {
	text := func(s Screen, sp Span) string { return s.Lines[sp.Line-1][sp.Col-1 : sp.End-1] }
	wide := titleScreen(Size{Width: 2 * titleWidth(), Height: 30}, titleStill)
	walls := wide.Highlights[hlWall]
	if len(walls) == 0 {
		t.Fatal("no walls")
	}
	for _, sp := range walls {
		if got := text(wide, sp); strings.Trim(got, glyphWall) != "" {
			t.Errorf("a wall span on %q", got)
		}
	}
	for group, want := range map[string]string{hlPlayer: "主", hlRank + "4": "龍", hlStairs: glyphStairs} {
		if sp := wide.Highlights[group]; len(sp) != 1 || text(wide, sp[0]) != want {
			t.Errorf("%s: %v", group, sp)
		}
	}
	if !strings.Contains(strings.Join(wide.Lines, "\n"), "goda-rogue.vim v"+Version()) {
		t.Error("no version")
	}
	// In the middle.
	if wide.Lines[0] != "" || len(wide.Lines) > 30 {
		t.Errorf("%d lines, the first %q", len(wide.Lines), wide.Lines[0])
	}
	for _, l := range wide.Lines {
		if cells(l) > 120 {
			t.Errorf("%d cells: %q", cells(l), l)
		}
	}

	narrow := titleScreen(Size{Width: 40, Height: 10}, titleStill)
	if len(narrow.Highlights[hlWall]) != 0 || !strings.Contains(strings.Join(narrow.Lines, "\n"), "goda-rogue\n") {
		t.Errorf("narrow: %q", narrow.Lines)
	}
}
