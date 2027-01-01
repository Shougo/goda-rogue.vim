package rogue

import (
	"fmt"
	"math"
	"slices"
)

// The body of a picture (picture.go), filled with a background: the color of
// the monster's element, or a gray, in three shades, the lightest at its top
// or where the light falls (litShade; Shougo 2026-12-30). It is worked out
// from the dots alone: the pictures say nothing of it. The element is read
// from what monsters.txt says of the monster, its abilities before its
// attributes.

// hlGlow is the start of the highlight groups: an element and a shade
// follow, 1 (the darkest on a dark background, at the bottom) to 3, or
// Gloss, the dots of its gloss.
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

// glow returns the lines of the picture name with the gloss, and their
// highlights: the backgrounds for element, its dots of gloss, and group for
// the dots of the picture itself.
func glow(name, element, group string) ([]string, map[string][]Span) {
	art := pictures()[name]
	body := bodyCells(art, openings[name])
	light := lightOn(art, body)
	gloss, glossy := glossDots(art, body, &light)
	if !glossy {
		gloss = [pictureHeight][pictureWidth]rune{}
	}
	hl := map[string][]Span{}
	lines := make([]string, len(art))
	for y, l := range art {
		runes := []rune(l)
		last := len(runes)
		for x := last; x < pictureWidth; x++ {
			if gloss[y][x] != 0 {
				last = x + 1
			}
		}
		line := ""
		for x := range last {
			r, fg := ' ', ""
			if x < len(runes) && runes[x] != ' ' {
				r, fg = runes[x], group
			} else if gloss[y][x] != 0 {
				r, fg = 0x2800+gloss[y][x], hlGlow+element+"Gloss"
			}
			at := len(line) + 1
			line += string(r)
			if fg != "" {
				addSpan(hl, fg, Span{y + 1, at, len(line) + 1})
			}
			if body[y][x] {
				shade := 3 - 3*y/pictureHeight
				if !glossy {
					shade = litShade(&light, x, y)
				}
				addSpan(hl, hlGlow+element+fmt.Sprint(shade), Span{y + 1, at, len(line) + 1})
			}
		}
		lines[y] = line
	}
	return lines, hl
}

// bodyCells tells which characters of a picture are its body: the dots, and
// what they enclose. Outside is what is reached from above and the sides
// (many pictures are cut at the bottom), not through gaps of 2 dots.
func bodyCells(lines []string, closed [][4]int) [][pictureWidth]bool {
	const pad = 4
	w, h := pictureWidth*2+2*pad, len(lines)*4+pad
	grid := dotGrid(lines)
	dot := func(x, y int) bool {
		x, y = x-pad, y-pad
		return x >= 0 && y >= 0 && x < pictureWidth*2 && y < len(lines)*4 && grid[y][x]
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

// dotBits are the bits of the dots of a braille character, by row.
var dotBits = [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}

// The room of a picture, in dots.
const dotsWide, dotsHigh = pictureWidth * 2, pictureHeight * 4

// dotGrid is the dots of a picture, [y][x].
func dotGrid(lines []string) [dotsHigh][dotsWide]bool {
	var grid [dotsHigh][dotsWide]bool
	for cy, l := range lines {
		for cx, r := range []rune(l) {
			for y, row := range dotBits {
				for x, bit := range row {
					grid[cy*4+y][cx*2+x] = r != ' ' && (r-0x2800)&bit != 0
				}
			}
		}
	}
	return grid
}

// dither is the order the dots of a 4 x 4 square light up in, of 16 (the
// matrix of Bayer): the pattern in which a color passes into the next.
var dither = [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// lightOn is how much light falls on each dot of a body, 0 to 1: the body
// is a rounded thing lit from the top left.
func lightOn(lines []string, body [][pictureWidth]bool) [dotsHigh][dotsWide]float64 {
	// The mask of the body, with a border outside.
	const w, h = dotsWide + 2, dotsHigh + 2
	const round = 14.0 // as far from the edge the body is flat
	grid := dotGrid(lines)
	in := func(x, y int) bool {
		if x < 1 || y < 1 || x > dotsWide || (y-1)/4 >= len(lines) {
			return false
		}
		return body[(y-1)/4][(x-1)/2] || grid[y-1][x-1]
	}
	// The distance to the outside: down the columns, then along the rows.
	var column [h][w]float64
	for x := range w {
		d := round
		for y := range h {
			if d++; !in(x, y) {
				d = 0
			}
			column[y][x] = d
		}
		d = round
		for y := h - 1; y >= 0; y-- {
			if d++; !in(x, y) {
				d = 0
			}
			column[y][x] = min(column[y][x], d)
		}
	}
	var height [dotsHigh][dotsWide]float64
	for y := range height {
		for x := range height[y] {
			d := round
			for o := max(x+1-int(round), 0); o <= min(x+1+int(round), w-1); o++ {
				d = min(d, math.Hypot(float64(o-x-1), column[y+1][o]))
			}
			height[y][x] = math.Sqrt(round*round - (round-d)*(round-d))
		}
	}
	at := func(x, y int) float64 {
		return height[min(max(y, 0), dotsHigh-1)][min(max(x, 0), dotsWide-1)]
	}
	for range 4 {
		smooth := height
		for y := range smooth {
			for x := range smooth[y] {
				smooth[y][x] = (at(x, y)*2 + at(x-1, y) + at(x+1, y) + at(x, y-1) + at(x, y+1)) / 6
			}
		}
		height = smooth
	}
	var light [dotsHigh][dotsWide]float64
	for y := range light {
		for x := range light[y] {
			dx, dy := (at(x+1, y)-at(x-1, y))/2, (at(x, y+1)-at(x, y-1))/2
			light[y][x] = min(max((.5*dx+.6*dy+.62)/math.Sqrt(dx*dx+dy*dy+1), 0), 1)
		}
	}
	return light
}

// glossDots are the dots of the gloss on a body, as the bits of a braille
// character for each of its characters: the brighter, the closer. (Shougo
// 2026-12-30, of four ways to shade.) A character that the picture draws in
// has none: it has one color only, so they would look like its lines. ok
// is false for a picture with hardly any room for them, minGloss.
func glossDots(lines []string, body [][pictureWidth]bool, light *[dotsHigh][dotsWide]float64) (dots [pictureHeight][pictureWidth]rune, ok bool) {
	n, room := 0, 0
	for cy, l := range lines {
		runes := []rune(l)
		for cx := range pictureWidth {
			if !body[cy][cx] {
				continue
			}
			room++
			if cx < len(runes) && runes[cx] != ' ' {
				continue
			}
			for y, row := range dotBits {
				for x, bit := range row {
					X, Y := cx*2+x, cy*4+y
					if min((light[Y][X]-.38)*1.1, .6) > dither[Y%4][X%4]/16+.03 {
						dots[cy][cx] |= bit
						n++
					}
				}
			}
		}
	}
	return dots, n*100 >= room*minGloss
}

// minGloss is the least dots of gloss a picture has, for 100 characters of
// its body. One with less is shaded by its background instead (litShade):
// some of rank 4, with its crown and small lines, and those drawn
// all over, as 影 (Shougo 2026-12-30).
const minGloss = 15

// litShade is the shade, 1 to 3, of the character cx, cy by its light.
func litShade(light *[dotsHigh][dotsWide]float64, cx, cy int) int {
	sum := 0.0
	for y := range 4 {
		for x := range 2 {
			sum += light[cy*4+y][cx*2+x]
		}
	}
	switch sum /= 8; {
	case sum > .64:
		return 3
	case sum > .44:
		return 2
	}
	return 1
}
