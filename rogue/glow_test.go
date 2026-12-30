package rogue

import (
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
	for name, lines := range pictures() {
		filled := 0
		for group, spans := range glow(name, "Cold") {
			if !strings.Contains(cmds, " "+group+" ") {
				t.Errorf("%s not defined", group)
			}
			for _, s := range spans {
				l := lines[s.Line-1]
				if s.Col < 1 || s.End > len(l)+1 || s.End <= s.Col || (s.Col-1 < len(l) && l[s.Col-1]&0xc0 == 0x80) || (s.End-1 < len(l) && l[s.End-1]&0xc0 == 0x80) {
					t.Fatalf("%s: span %+v of %q", name, s, l)
				}
				filled += cells(l[s.Col-1 : s.End-1])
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

// TestResultGlow: beside the result, the filling lies on the picture.
func TestResultGlow(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi2"), Point{r.X + 1, r.Y})
	g.HP = 1
	g.playerHurt(5, m)
	s := g.Render(Size{Width: 100, Height: 40})
	at := slices.IndexFunc(s.Lines, func(l string) bool { return strings.Contains(l, "冒険の結果") })
	art := pictures()["鼠"]
	n := 0
	for group, spans := range glow("鼠", "Plain") {
		for _, want := range spans {
			n++
			off := len(s.Lines[at+want.Line-1]) - len(art[want.Line-1])
			if !slices.Contains(s.Highlights[group], Span{at + want.Line, off + want.Col, off + want.End}) {
				t.Errorf("%s: no %+v", group, want)
			}
		}
	}
	if n == 0 {
		t.Error("nothing filled")
	}
}
