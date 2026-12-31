package rogue

import (
	"math/bits"
	"slices"
	"strings"
	"testing"
)

// TestElement: the element of a monster is by its abilities, then by its
// attributes.
func TestElement(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		"ryuu1": "Fire", "honoo4": "Fire", "hyouryu1": "Cold", "hebi1": "Venom", "kani1": "Water",
		"kinoko1": "Plant", "gaikotsu1": "Undead", "yoroi1": "Metal", "ookami1": "Plain",
	} {
		if got := d.Monster(id).element(); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
}

// TestGlow: the body of every picture is filled, all it draws over but
// what stands apart, and not the whole of its room; the spans are whole
// characters of its lines, in groups that are defined.
func TestGlow(t *testing.T) {
	cmds := strings.Join(highlightCommands("dark"), "\n")
	for name := range pictures() {
		filled := 0
		lines, hl := glow(name, "Cold", hlRank+"1")
		if !sameArt(lines, pictures()[name]) {
			t.Errorf("%s: other dots", name)
		}
		for group, spans := range hl {
			if !strings.Contains(cmds, " "+group+" ") {
				t.Errorf("%s not defined", group)
			}
			for _, s := range spans {
				l := lines[s.Line-1]
				if s.Col < 1 || s.End > len(l)+1 || s.End <= s.Col || (s.Col-1 < len(l) && l[s.Col-1]&0xc0 == 0x80) || (s.End-1 < len(l) && l[s.End-1]&0xc0 == 0x80) {
					t.Fatalf("%s: span %+v of %q", name, s, l)
				}
				if strings.HasPrefix(group, hlGlow) && !strings.HasSuffix(group, "Gloss") {
					filled += cells(l[s.Col-1 : s.End-1])
				}
			}
		}
		if room := pictureWidth * len(lines); filled*100 < room*35 || filled*100 > room*92 {
			t.Errorf("%s: %d of %d characters filled", name, filled, room)
		}
	}
	for name := range openings {
		if pictures()[name] == nil {
			t.Errorf("no picture %s", name)
		}
	}
}

// TestGlowInside: the inside of the skull is filled, its corners not; the
// opening of the reaper's robe is closed.
func TestGlowInside(t *testing.T) {
	skull := bodyCells(pictures()["骸"], nil)
	if !skull[2][pictureWidth/2] || skull[0][0] || skull[0][pictureWidth-1] {
		t.Errorf("skull %v", skull)
	}
	robe := pictures()["冥"]
	inside := func(closed [][4]int) bool { return bodyCells(robe, closed)[8][4] }
	if inside(nil) || !inside(openings["冥"]) {
		t.Error("robe")
	}
}

// TestGloss: more dots of light on the upper left of a skull than on its
// lower right, none in a character with a line, nor outside the body.
func TestGloss(t *testing.T) {
	art := pictures()["骸"]
	body := bodyCells(art, nil)
	var light, dark int
	on := lightOn(art, body)
	dots, ok := glossDots(art, body, &on)
	if !ok {
		t.Error("no gloss")
	}
	for y, row := range dots {
		for x, r := range row {
			if r == 0 {
				continue
			}
			if l := []rune(art[y]); !body[y][x] || x < len(l) && l[x] != ' ' {
				t.Errorf("a dot at %d,%d", x, y)
			}
			if n := bits.OnesCount32(uint32(r)); x < pictureWidth/2 && y < pictureHeight/2 {
				light += n
			} else if x >= pictureWidth/2 && y >= pictureHeight/2 {
				dark += n
			}
		}
	}
	if light < 20 || dark*3 > light {
		t.Errorf("%d dots upper left, %d lower right", light, dark)
	}
}

// TestLitShade: a picture with no room for the gloss has none, and is
// lighter on its upper left than on its lower right instead.
func TestLitShade(t *testing.T) {
	_, hl := glow("龍 4", "Fire", hlRank+"4")
	if len(hl[hlGlow+"FireGloss"]) > 0 {
		t.Error("gloss")
	}
	corner := func(shade string) (upper, lower int) {
		for _, s := range hl[hlGlow+"Fire"+shade] {
			// (A character of the picture is three bytes at most.)
			if s.Line <= 4 {
				upper += s.End - s.Col
			} else if s.Line > 7 {
				lower += s.End - s.Col
			}
		}
		return upper, lower
	}
	if u, l := corner("3"); u <= l {
		t.Errorf("lightest: %d above, %d below", u, l)
	}
	if u, l := corner("1"); u >= l {
		t.Errorf("darkest: %d above, %d below", u, l)
	}
}

// TestResultGlow: beside the result, the filling lies on the picture.
func TestResultGlow(t *testing.T) {
	noBlocks = true // (In braille.)
	defer func() { noBlocks = false }()
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi2"), Point{r.X + 1, r.Y})
	g.HP = 1
	g.playerHurt(5, m)
	s := g.Render(Size{Width: 100, Height: 40})
	at := slices.IndexFunc(s.Lines, func(l string) bool { return strings.Contains(l, "冒険の結果") })
	art, hl := glow("鼠", "Plain", hlRank+"2")
	n := 0
	for group, spans := range hl {
		for _, want := range spans {
			n++
			// (The player fallen may lie to the right of the picture.)
			off := strings.Index(s.Lines[at+want.Line-1], strings.TrimRight(art[want.Line-1], " "))
			if !slices.Contains(s.Highlights[group], Span{at + want.Line, off + want.Col, off + want.End}) {
				t.Errorf("%s: no %+v", group, want)
			}
		}
	}
	if n == 0 {
		t.Error("nothing filled")
	}
}
