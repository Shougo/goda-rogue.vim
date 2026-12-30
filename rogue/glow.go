package rogue

import (
	"fmt"
	"slices"
)

// The body of a picture (picture.go), filled with a background: the color of
// the monster's element, or a gray, in three shades, the lightest at its top
// (Shougo 2026-12-30). It is worked out from the dots alone: the pictures
// say nothing of it. The element is read from what monsters.txt says of the
// monster, its abilities before its attributes.

// hlGlow is the start of the highlight groups: an element and a shade
// follow, 1 (the darkest on a dark background, at the bottom) to 3.
const hlGlow = "GodaRogueGlow"

// elements are the ends of the groups.
var elements = []string{"Fire", "Cold", "Venom", "Water", "Plant", "Undead", "Metal", "Plain"}

// element is the element of def; "Plain", a gray, for none.
func (def *MonsterDef) element() string {
	for _, a := range def.Abilities {
		switch a.Name {
		case AbilityBreath, AbilityBurn, AbilityExplode:
			return "Fire"
		case AbilityFrost:
			return "Cold"
		case AbilityVenom, AbilityPoison:
			return "Venom"
		}
	}
	for _, a := range []struct{ attr, element string }{
		{AttrAquatic, "Water"}, {AttrPlant, "Plant"}, {AttrUndead, "Undead"}, {AttrMetal, "Metal"},
	} {
		if slices.Contains(def.Attrs, a.attr) {
			return a.element
		}
	}
	return "Plain"
}

// openings are where the outline of a picture, by its name in pictures.txt,
// is left open: lines between two dots (x and y of each) that close it for
// the filling, not drawn.
var openings = map[string][][4]int{
	"鷲": {{45, 13, 47, 47}},
	"冥": {{0, 40, 0, 47}},
	"盗": {{47, 20, 47, 40}},
}

// glow returns the backgrounds of the picture name for element.
func glow(name, element string) map[string][]Span {
	lines := pictures()[name]
	hl := map[string][]Span{}
	for y, row := range bodyCells(lines, openings[name]) {
		shade := 3 - 3*y/pictureHeight
		at := 1
		x := 0
		for _, r := range lines[y] {
			end := at + len(string(r))
			if row[x] {
				addSpan(hl, hlGlow+element+fmt.Sprint(shade), Span{y + 1, at, end})
			}
			at = end
			x++
		}
	}
	return hl
}

// bodyCells tells which characters of a picture are its body: the dots, and
// what they enclose. Outside is what is reached from above and the sides
// (many pictures are cut at the bottom), not through gaps of 2 dots.
func bodyCells(lines []string, closed [][4]int) [][pictureWidth]bool {
	const pad = 4
	w, h := pictureWidth*2+2*pad, len(lines)*4+pad
	dot := func(x, y int) bool {
		x, y = x-pad, y-pad
		if x < 0 || y < 0 || x >= pictureWidth*2 || y >= len(lines)*4 {
			return false
		}
		runes := []rune(lines[y/4])
		if x/2 >= len(runes) || runes[x/2] == ' ' {
			return false
		}
		bit := [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}[y%4][x%2]
		return (runes[x/2]-0x2800)&bit != 0
	}
	walls := map[[2]int]bool{}
	for _, l := range closed {
		n := max(abs(l[2]-l[0]), abs(l[3]-l[1]))
		for i := range n + 1 {
			walls[[2]int{l[0] + (l[2]-l[0])*i/n + pad, l[1] + (l[3]-l[1])*i/n + pad}] = true
		}
	}
	wall := func(x, y int) bool { return walls[[2]int{x, y}] || dot(x, y) }
	near := func(x, y int, f func(x, y int) bool) bool {
		return f(x, y) || f(x-1, y) || f(x+1, y) || f(x, y-1) || f(x, y+1)
	}
	out := make([]bool, w*h)
	outside := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h && out[y*w+x] }
	stack := [][2]int{{0, 0}}
	out[0] = true
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, y := p[0]+d[0], p[1]+d[1]
			if x < 0 || y < 0 || x >= w || y >= h || out[y*w+x] || near(x, y, wall) {
				continue
			}
			out[y*w+x] = true
			stack = append(stack, [2]int{x, y})
		}
	}
	cells := make([][pictureWidth]bool, len(lines))
	for cy := range cells {
		for cx := range cells[cy] {
			n := 0
			for y := range 4 {
				for x := range 2 {
					X, Y := cx*2+x+pad, cy*4+y+pad
					if dot(X, Y) || !near(X, Y, outside) {
						n++
					}
				}
			}
			cells[cy][cx] = n >= 4
		}
	}
	return cells
}
