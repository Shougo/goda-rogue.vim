package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestPictures: every family has a picture, and another at rank 4; they are
// in braille, of the size said, each of a family there is.
func TestPictures(t *testing.T) {
	noBlocks = true // (In braille.)
	defer func() { noBlocks = false }()
	families := map[string]bool{}
	for _, id := range []string{"cave", "far", "shura"} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range d.Monsters {
			families[m.Glyph] = true
			p := m.picture()
			if p == nil {
				t.Errorf("%s: no picture", m.Name)
			} else if own := !sameArt(p.Lines, pictures()[m.Glyph]); own != (m.Rank == 4) {
				t.Errorf("%s (rank %d): a picture of its own %v", m.Name, m.Rank, own)
			}
		}
	}
	for name, lines := range pictures() {
		glyph, _, _ := strings.Cut(name, " ")
		if !families[glyph] {
			t.Errorf("%s: no such family", glyph)
		}
		if len(lines) > pictureHeight {
			t.Errorf("%s: %d lines", glyph, len(lines))
		}
		for _, l := range lines {
			if cells(l) > pictureWidth || strings.Trim(l, " ") == "" || strings.ContainsFunc(l, func(r rune) bool { return r != ' ' && (r <= 0x2800 || r > 0x28ff) }) {
				t.Errorf("%s: line %q", glyph, l)
			}
		}
	}
}

// sameArt says whether lines are the picture art, but for the gloss: dots
// in characters it leaves blank.
func sameArt(lines, art []string) bool {
	return slices.EqualFunc(lines, art, func(l, a string) bool {
		rs, as := []rune(l), []rune(a)
		for i, r := range as {
			if i >= len(rs) || r != ' ' && r != rs[i] {
				return false
			}
		}
		return true
	})
}

// TestBestiaryPicture: a monster looked up comes with the picture of its
// family in the color of its rank, not without braille; the list has none.
func TestBestiaryPicture(t *testing.T) {
	noBlocks = true // (In braille.)
	defer func() { noBlocks = false }()
	look := func() *Picture {
		g := NewGame(cave(), "bestiary")
		if err := g.Do("monsters", nil); err != nil {
			t.Fatal(err)
		}
		if g.Prompt.Picture != nil {
			t.Error("a picture in the list")
		}
		n := slices.IndexFunc(g.Prompt.Choices, func(c string) bool { return strings.HasPrefix(c, "鼠") })
		g.lookUp(n)
		return g.Prompt.shown().Picture
	}
	if p := look(); p == nil || p.Group != hlRank+"1" || !sameArt(p.Lines, pictures()["鼠"]) {
		t.Errorf("picture %+v", p)
	}
	noBraille = true
	defer func() { noBraille = false }()
	if p := look(); p != nil {
		t.Errorf("without braille: %+v", p)
	}
	// In color, it needs none, and comes in two sizes.
	noBlocks = false
	p := look()
	if p == nil || p.Small == nil || p.Small.Small != nil {
		t.Fatalf("in color: %+v", p)
	}
	for i, of := range []*Picture{p, p.Small} {
		if width := []int{32, 24}[i]; len(of.Lines) != width/2 || cells(of.Lines[0]) != width || of.Group != hlRank+"1" {
			t.Errorf("in color: %d lines of %d cells", len(of.Lines), cells(of.Lines[0]))
		}
	}
}

// TestResultPicture: the result of a run a monster ended has its picture
// beside it, where the window is wide enough; one that starved has not.
func TestResultPicture(t *testing.T) {
	noBlocks = true // (In braille.)
	defer func() { noBlocks = false }()
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi2"), Point{r.X + 1, r.Y})
	g.HP = 1
	g.playerHurt(5, m)
	if g.Over == "" || g.slayer != m.Def {
		t.Fatalf("over %q, slayer %+v", g.Over, g.slayer)
	}
	art := g.slayer.picture().Lines
	drawn := func(s Screen) bool { return strings.Contains(strings.Join(s.Lines[:14], "\n"), art[0]) }
	wide := g.Render(Size{Width: 70, Height: 40}) // (Without the player.)
	at := slices.IndexFunc(wide.Lines, func(l string) bool { return strings.Contains(l, "冒険の結果") })
	col := -1
	for i, l := range art {
		line := wide.Lines[at+i]
		if !strings.HasSuffix(line, l) {
			t.Fatalf("line %d %q, want %q at its end", i, line, l)
		}
		c := cells(strings.TrimSuffix(line, l))
		if col >= 0 && c != col {
			t.Errorf("line %d at the column %d, not %d", i, c, col)
		}
		col = c
	}
	if wide.PictureEnd != at+len(art) {
		t.Errorf("the picture ends at %d, not %d", wide.PictureEnd, at+len(art))
	}
	if hl := wide.Highlights[hlRank+"2"]; len(hl) < len(art) {
		t.Errorf("highlights %+v", hl)
	}
	if s := g.Render(Size{Width: 50, Height: 40}); drawn(s) || s.PictureEnd != 0 {
		t.Error("a picture in a window too narrow")
	}
	g, _ = roomGame(t, 6, 3)
	g.end(false, "飢え死にした")
	if g.slayer != nil || drawn(g.Render(Size{Width: 100, Height: 40})) {
		t.Error("a picture of no monster")
	}
}

// TestFallenPicture: with half blocks, the player lies beside the monster,
// where there is room for both; the other ends have pictures of their own.
func TestFallenPicture(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi4"), Point{r.X + 1, r.Y})
	g.HP = 1
	g.playerHurt(5, m)
	fallen := blocks()[blocksFallen]
	last := func(s Screen) string { return s.Lines[max(s.PictureEnd, 1)-1] }
	art := g.slayer.picture().Lines
	wide, narrow, low := g.Render(Size{Width: 100, Height: 40}), g.Render(Size{Width: 70, Height: 40}), g.Render(Size{Width: 100, Height: largeResult - 1})
	if l := last(wide); !strings.Contains(l, art[len(art)-1]) || !strings.HasSuffix(l, fallen.lines[len(fallen.lines)-1]) {
		t.Errorf("wide: %q", l)
	}
	if l, small := last(low), g.slayer.picture().Small.Lines; !strings.Contains(l, small[len(small)-1]) || low.PictureEnd != wide.PictureEnd-4 {
		t.Errorf("low: %q", l)
	}
	if l := last(narrow); !strings.HasSuffix(l, art[len(art)-1]) {
		t.Errorf("narrow: %q", l)
	}
	for group, spans := range wide.Highlights {
		for _, sp := range spans {
			if sp.Col < 1 || sp.End > len(wide.Lines[sp.Line-1])+1 {
				t.Fatalf("%s %+v", group, sp)
			}
		}
	}
	noBraille, noBlocks = true, true
	if p := blocks()[g.endPicture()]; p != blocks()[blocksFallen] || len(g.slayer.pictureKeys()) > 0 {
		t.Error("no picture of the monster: not the player")
	}
	noBraille, noBlocks = false, false
	seen := map[*blockPicture]bool{}
	for _, why := range []string{"飢え死にした", "風に吹き飛ばされた", "落とし穴で倒れた", "毒で倒れた"} {
		g, _ := roomGame(t, 6, 3)
		g.end(false, "%s", why)
		p := blocks()[g.endPicture()]
		if p == nil || seen[p] {
			t.Errorf("%s: %v", why, p)
			continue
		}
		seen[p] = true
		if s := g.Render(Size{Width: 100, Height: 40}); !strings.HasSuffix(last(s), p.lines[len(p.lines)-1]) {
			t.Errorf("%s: %q", why, last(s))
		}
	}
	if !seen[blocks()[blocksGrave]] {
		t.Error("no grave")
	}
}
