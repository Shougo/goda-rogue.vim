package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestResultScenes: every step of every picture is as large as the still one,
// in groups that the Vim script can have defined, and it does move, in its
// start and after it; the still one is that of blocks.txt.
func TestResultScenes(t *testing.T) {
	for name, scene := range resultScenes {
		still := blocks()[name]
		if still == nil {
			t.Errorf("%s: no such picture", name)
			continue
		}
		if resultPicture(name, resultStill) != still {
			t.Errorf("%s: not still", name)
		}
		moved := [2]bool{}
		var last *blockPicture
		for step := range scene.intro + 2*scene.loop {
			p := resultPicture(name, step)
			if p.width != still.width || len(p.lines) != len(still.lines) {
				t.Fatalf("%s: step %d of %d x %d", name, step, p.width, len(p.lines))
			}
			for group := range p.highlights {
				if !titleGroup.MatchString(group) {
					t.Errorf("%s: step %d: %s", name, step, group)
				}
			}
			if last != nil && !slices.EqualFunc(last.rows, p.rows, slices.Equal) {
				moved[min(step/(scene.intro+1), 1)] = true
			}
			last = p
		}
		if moved != [2]bool{true, true} {
			t.Errorf("%s: moves %v", name, moved)
		}
	}
	// A picture that has no scene.
	if resultPicture(blocksTitle, 3) != blocks()[blocksTitle] {
		t.Error("the title has a scene")
	}
}

// TestResultChanges: the changes from a step to another make the screen of
// the one that of the other, beside the text, which stays, as it does under
// the picture; no line is wider than the window.
func TestResultChanges(t *testing.T) {
	slain := func() *Game {
		g, _ := roomGame(t, 6, 3)
		for _, def := range g.Dungeon.Monsters {
			if def.Glyph == "龍" {
				g.end(false, "%sに倒された", def.Name)
				g.slayer = def
				break
			}
		}
		if g.slayer == nil {
			t.Fatal("no dragon")
		}
		return g
	}
	hungry, _ := roomGame(t, 6, 3)
	hungry.end(false, "飢え死にした")
	for name, g := range map[string]*Game{"slain": slain(), "hungry": hungry} {
		for width := 40; width <= 100; width++ {
			size := Size{Width: width, Height: 40}
			still := g.Render(size)
			if still.PictureMoves != (still.PictureEnd > 0) {
				t.Errorf("%s: %d: moves %v", name, width, still.PictureMoves)
			}
			shown := g.render(size, resultStill)
			lines, spans := shown.Lines, shown.byLine()
			from := resultStill
			for _, to := range []int{0, 1, 13, 40, 41} {
				c := g.resultChanges(size, from, to)
				hl := Screen{Highlights: c.Highlights}.byLine()
				for _, l := range c.Lines {
					if l.Line > still.PictureEnd {
						t.Fatalf("%s: %d: line %d", name, width, l.Line)
					}
					lines[l.Line-1], spans[l.Line] = l.Text, hl[l.Line]
				}
				want := g.render(size, to)
				if !slices.Equal(lines, want.Lines) {
					t.Fatalf("%s: %d: step %d: other lines", name, width, to)
				}
				for i, of := range want.byLine() {
					if !slices.Equal(spans[i], of) {
						t.Fatalf("%s: %d: step %d: line %d: %v, not %v", name, width, to, i, spans[i], of)
					}
				}
				for _, l := range lines[:still.PictureEnd] {
					if cells(strings.TrimRight(l, " ")) > width {
						t.Fatalf("%s: %d: step %d: %d cells", name, width, to, cells(l))
					}
				}
				from = to
			}
		}
	}
	// A run going on, and one in half blocks and braille no more.
	going, _ := roomGame(t, 6, 3)
	if c := going.resultChanges(Size{Width: 100, Height: 40}, resultStill, 0); len(c.Lines) > 0 {
		t.Error("a run going on has a result")
	}
	noBlocks, noBraille = true, true
	defer func() { noBlocks, noBraille = false, false }()
	if s := hungry.Render(Size{Width: 100, Height: 40}); s.PictureMoves {
		t.Error("no picture, and it moves")
	}
}

// BenchmarkResultStep: a step of the largest of them, as the plugin serves it.
func BenchmarkResultStep(b *testing.B) {
	g := NewGame(mustDungeon(b), "bench")
	g.end(true, "%dF を踏破した", g.Depth)
	for i := 0; b.Loop(); i++ {
		g.resultChanges(Size{Width: 100, Height: 40}, i, i+1)
	}
}

func mustDungeon(b *testing.B) *Dungeon {
	d, err := LoadBuiltin("cave")
	if err != nil {
		b.Fatal(err)
	}
	return d
}
