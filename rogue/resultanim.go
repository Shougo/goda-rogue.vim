package rogue

import (
	"math"
	"slices"
	"strings"
)

// The pictures beside the result of a run move (Shougo 2026-12-30: "I want
// them to move too, of a run cleared and of a death"), a step every 100 ms
// (goda_rogue.vim s:result_tick): first how it came to the picture (the sun
// rises, the chest opens, the player falls beside the monster), for some three
// seconds, then small motions over and over. As the title screen
// (titleanim.go), a step is drawn from its number alone. The option effects
// off shows the still ones, which are those of blocks.txt.

// blocksPart starts the names in blocks.txt of what they move with: grounds
// with nobody on them, the player in several poses.
const blocksPart = "part "

// resultStill is the step of a picture that does not move.
const resultStill = -1

// resultScene is how a picture of blocks.txt moves: the steps of its start
// (intro), then loop steps again and again. draw draws the step t of the
// start (from 0; intro from then on) and u of the loop (0 before it) on c,
// the still picture.
type resultScene struct {
	intro, loop int
	draw        func(c canvas, t, u int)
}

// resultScenes are those of the pictures; one that has none stays still.
var resultScenes = map[string]resultScene{
	"clear sunrise": {26, 60, sceneSunrise},
	"clear chest":   {24, 48, sceneChest},
	"clear stairs":  {27, 40, sceneStairs},
	"clear camp":    {18, 60, sceneCamp},
	"clear sword":   {20, 48, sceneSword},
	blocksFallen:    {20, 48, sceneFallen},
	"end hunger":    {22, 80, sceneHunger},
	"end wind":      {16, 52, sceneWind},
	"end pit":       {14, 40, scenePit},
	blocksGrave:     {24, 60, sceneGrave},
}

// resultPicture is the picture name of blocks.txt at the step (resultStill:
// the still one).
func resultPicture(name string, step int) *blockPicture {
	still := blocks()[name]
	scene, ok := resultScenes[name]
	if !ok || step < 0 {
		return still
	}
	c := make(canvas, len(still.rows))
	for y, row := range still.rows {
		c[y] = slices.Clone(row)
	}
	t, u := min(step, scene.intro), 0
	if step > scene.intro {
		u = (step - scene.intro) % scene.loop
	}
	scene.draw(c, t, u)
	p := &blockPicture{highlights: map[string][]Span{}}
	p.draw(c, noBlocks)
	return p
}

// resultChanges is what changes on the screen of the result of the run g,
// for a window of size, from the step from (resultStill too) to the step to.
func (g *Game) resultChanges(size Size, from, to int) screenChange {
	change := newScreenChange()
	if g.Over == "" {
		return change
	}
	old, now := g.render(size, from), g.render(size, to)
	was, is := old.byLine(), now.byLine()
	for i := range now.PictureEnd {
		if i < len(old.Lines) && old.Lines[i] == now.Lines[i] && slices.Equal(was[i+1], is[i+1]) {
			continue
		}
		change.Lines = append(change.Lines, changedLine{i + 1, now.Lines[i]})
		for _, h := range is[i+1] {
			change.Highlights[h.group] = append(change.Highlights[h.group], h.Span)
		}
	}
	return change
}

// canvas is rows of pixels: rrggbb, "" for none.
type canvas [][]string

// at is the pixel x, y; "" out of c.
func (c canvas) at(x, y int) string {
	if y < 0 || y >= len(c) || x < 0 || x >= len(c[y]) {
		return ""
	}
	return c[y][x]
}

// set sets the pixel x, y, if it is in c.
func (c canvas) set(x, y int, color string) {
	if y >= 0 && y < len(c) && x >= 0 && x < len(c[y]) {
		c[y][x] = color
	}
}

// part draws the part name of blocks.txt with its top left at x, y.
func (c canvas) part(name string, x, y int) {
	for dy, row := range blocks()[blocksPart+name].rows {
		for dx, color := range row {
			if color != "" {
				c.set(x+dx, y+dy, color)
			}
		}
	}
}

// ground makes c the part name, as large as c.
func (c canvas) ground(name string) {
	for y, row := range blocks()[blocksPart+name].rows {
		copy(c[y], row)
	}
}

// clear leaves nothing on c.
func (c canvas) clear() {
	for _, row := range c {
		clear(row)
	}
}

// tint mixes color into the pixels of c, as much as share says (0 to 1), in
// few shades: each is a highlight group.
func (c canvas) tint(color string, share func(x, y int) float64) {
	for y, row := range c {
		for x, was := range row {
			if k := math.Round(min(max(share(x, y), 0), 1)*5) / 5; was != "" && k > 0 {
				row[x] = titleMix(was, color, k)
			}
		}
	}
}

// star draws a star at x, y, that lights up and goes out in the 7 steps from
// age 0 on.
func (c canvas) star(x, y, age int, bright, dim string) {
	if age < 0 || age > 6 {
		return
	}
	c.set(x, y, bright)
	if age < 1 || age > 5 {
		c.set(x, y, dim)
		return
	}
	for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		c.set(x+d[0], y+d[1], dim)
	}
}

// shake moves all of c by dx to the side.
func (c canvas) shake(dx int) {
	for _, row := range c {
		was := slices.Clone(row)
		for x := range row {
			row[x] = ""
			if x-dx >= 0 && x-dx < len(was) {
				row[x] = was[x-dx]
			}
		}
	}
}

// passes says whether the dither of the pixel x, y lets k (0 to 1) through.
func passes(k float64, x, y int) bool {
	return k > (titleDither[(y%4+4)%4][(x%4+4)%4]+0.5)/16
}

// progress is how far t is from the step from to the step to, 0 to 1.
func progress(t, from, to int) float64 {
	return min(max(float64(t-from)/float64(to-from), 0), 1)
}

// along is the whole number at k (0 to 1) between a and b.
func along(k float64, a, b int) int {
	return a + int(math.Round(k*float64(b-a)))
}

// swing is a sine of period steps at the step u.
func swing(u, period int) float64 {
	return math.Sin(2 * math.Pi * float64(u) / float64(period))
}

// pose is one of the two poses "name 1" and "name 2", every steps steps.
func pose(name string, t, steps int) string {
	if t/steps%2 == 0 {
		return name + " 1"
	}
	return name + " 2"
}

// ---------------------------------------------------------------------------
// A run cleared

// sceneSunrise: before the dawn, the sun rises and the player comes out of the
// cave; then the cape and the grass in the wind, and two birds.
func sceneSunrise(c canvas, t, u int) {
	const horizon, sunX = 16, 24
	c.ground("dawn")
	rim := []string{"", "33281f", "5b4431", "8a6238"}
	open := func(x, y int) bool { return !slices.Contains(rim, c.at(x, y)) }
	up := progress(t, 2, 16)
	sunY := horizon + 7*(1-up)
	halo := 6.1 + 0.5*swing(u, 20)
	sun := map[Point]bool{}
	for y := range horizon {
		for x := range c[y] {
			if d := math.Hypot(float64(x)+0.5-sunX, float64(y)+0.5-sunY); d < halo && open(x, y) {
				c[y][x] = "ffe79a"
				if d < 4.8 {
					c[y][x] = "fff6cf"
				}
				sun[Point{x, y}] = true
			}
		}
	}
	// The wind over the grass.
	for y := horizon + 1; y < len(c); y++ {
		for x, was := range c[y] {
			if d := (x + y*2 - u*2 + 240) % 40; t == 26 && d < 3 && slices.Contains([]string{"5c8f45", "3a6b3f", "284b38"}, was) {
				c[y][x] = titleMix(was, "8fb04e", 0.4)
			}
		}
	}
	for i := range 2 {
		x, y := u-6-i*5, 6-i*2-int(math.Round(1.4*swing(u+i*9, 30)))
		if u == 0 || !open(x, y) || !open(x-1, y) || !open(x+1, y) {
			continue
		}
		wing := y - 1
		if (u/2+i)%2 == 0 {
			wing = y
		}
		c.set(x-1, wing, "2a1c38")
		c.set(x, y, "2a1c38")
		c.set(x+1, wing, "2a1c38")
	}
	c.tint("0b1030", func(x, y int) float64 {
		if sun[Point{x, y}] {
			return 0
		}
		d := math.Hypot(float64(x)-sunX, float64(y)-sunY)
		return (1-up)*0.8 - max(0, 1-d/14)*0.2
	})
	if t < 9 {
		return
	}
	walked := progress(t, 9, 22)
	name := pose("walk", t, 2)
	if walked == 1 {
		name = pose("stand", (u+3)/4, 1)
	}
	was := make(canvas, len(c))
	for y, row := range c {
		was[y] = slices.Clone(row)
	}
	c.part(name, along(walked, 3, 14), 14)
	// (Behind the edge of the cave.)
	for y, row := range was {
		for x, color := range row {
			if slices.Contains(rim, color) {
				c[y][x] = color
			}
		}
	}
}

// sceneChest: the chest shakes, and opens in a burst of light and coins; then
// it gleams and glitters.
func sceneChest(c canvas, t, u int) {
	const opens = 10
	if t < opens {
		c.ground("chest shut")
		if t >= 3 {
			c.shake([]int{1, -1, 0, 0, 1, -1, 1}[t-3])
		}
		if t >= 7 {
			// Light through the gap of the lid.
			for x := 8; x < 28; x++ {
				if (x+t)%3 != 0 {
					c.set(x, 14, "fff2a8")
				}
			}
		}
		return
	}
	c.ground("chest")
	gold := []string{"fff2a8", "ffd34d", "e6a92a", "b97a17"}
	for y := range 14 {
		for x, was := range c[y] {
			d := x + y - (u-4)*2
			if u > 0 && d >= 0 && d < 3 && slices.Contains(gold, was) && x > 7 && x < 28 {
				c[y][x] = "fffbe8"
			}
		}
	}
	// The light: rays from the gold, then a glow that breathes.
	age := t - opens
	light := 1 - 0.75*progress(t, opens, 24) + 0.08*swing(u, 24)
	for y := range 14 {
		for x, was := range c[y] {
			if was != "" {
				continue
			}
			dx, dy := float64(x)+0.5-18, 13-float64(y)
			d := math.Hypot(dx, dy*1.1) / 19
			ray := 0.5 + 0.5*math.Cos(math.Atan2(dy, dx)*14+float64(u)*2*math.Pi/24)
			if k := light * (1.1 - d) * (0.45 + 0.55*ray); passes(k, x, y) {
				c[y][x] = titleShade([]string{"4a3a22", "7a5a28", "d9a441", "fff2a8"}, k, x, y)
			}
		}
	}
	// The coins.
	if t < 24 {
		for i := range 9 {
			at := float64(age) - float64(i%3)
			x := 18 + (dotNoise(i, 1, 7)*2-1)*2.4*at
			y := 11 - (2.6+dotNoise(i, 2, 7)*1.3)*at + 0.28*at*at
			if at > 0 && y < 22 {
				c.set(int(math.Round(x)), int(math.Round(y)), gold[(i+age)%3])
			}
		}
	}
	if age < 2 {
		c.tint("fffbe8", func(x, y int) float64 { return 0.6 - 0.4*float64(age) })
	}
	if t < 18 {
		return
	}
	for i, p := range []Point{{5, 3}, {30, 2}, {18, 1}, {33, 9}, {2, 10}} {
		c.star(p.X, p.Y, (u+i*19)%24-3, "fffbe0", "d9b45a")
	}
}

// sceneStairs: the player climbs to the light, and raises the sword in it.
func sceneStairs(c canvas, t, u int) {
	const top = 19
	climbed := min(t/3, 6)
	light := 0.35 + 0.65*progress(t, 0, 24)
	still := make(canvas, len(c))
	for y, row := range c {
		still[y] = slices.Clone(row)
	}
	c.ground("stairs")
	glows := []string{"fffbe6", "fff0b0", "ffd976"}
	for y := range c {
		for x, was := range c[y] {
			d := math.Hypot(float64(x)+0.5-30, float64(y)+0.5-6)
			switch {
			case slices.Contains(glows, was) && y < 11:
				c[y][x] = titleShade(glows, d/9+0.12*swing(u, 20)+(1-light)*0.6, x, y)
			case was == "d8c9a0":
				// The edges of the stairs catch it, one after the other.
				if (y-11)/2 == u-20 {
					c[y][x] = "fff6cf"
				}
			}
		}
	}
	c.tint("14131c", func(x, y int) float64 {
		d := math.Hypot(float64(x)-30, float64(y)-6)
		return (1 - light) * min(1, 0.2+d/16)
	})
	if t < 22 {
		if t < 2 {
			return
		}
		name := pose("climb", t, 1)
		if t >= top {
			name = "climb 1"
		}
		c.part(name, 26-3*(6-climbed), 1+2*(6-climbed))
		return
	}
	// The player with the sword raised, of the still picture.
	empty := blocks()[blocksPart+"stairs"].rows
	for y := 1; y < 11; y++ {
		for x := 26; x < 34; x++ {
			if color := still[y][x]; color != empty[y][x] {
				c[y][x] = color
			}
		}
	}
	if u/5%2 == 1 {
		c.set(25, 6, "2f6bd0") // the cape
	}
	for y := 1; y < 5; y++ {
		if g := u - 24; t == 22 || t == 23 || u > 0 && 4-y == g {
			c.set(33, y, "ffffff")
		}
	}
	age := u - 27
	if t < 27 {
		age = t - 22
	}
	c.star(33, 1, age, "ffffff", "e8f4ff")
}

// sceneCamp: the fire is lit in the night; it flickers under the stars, and
// one falls.
func sceneCamp(c canvas, t, u int) {
	const fireX, fireY = 27, 19
	stars := []string{"fffbe0", "8fa0d8"}
	c.ground("camp")
	lit := blocks()[blocksPart+"camp lit"].rows
	light := 1.15 * progress(t, 3, 13)
	if t == 18 {
		light = 1.05 + 0.1*swing(u, 6) + 0.08*swing(u, 10)
	}
	for y := range c {
		for x := range c[y] {
			d := math.Hypot(float64(x)+0.5-fireX, (float64(y)+0.5-fireY)*1.5) / 22
			if y > 8 && passes((light-d)*3, x, y) {
				c[y][x] = lit[y][x]
			} else if light < 1 && y >= 12 {
				c[y][x] = titleMix(c[y][x], "0c1020", math.Round((1-light)*3)/5)
			}
		}
	}
	for y := range 10 {
		for x, was := range c[y] {
			if slices.Contains(stars, was) && dotNoise(x, y, (t+u)/5) < 0.3 {
				c[y][x] = "4a5a94"
			}
		}
	}
	if fall := u - 24; fall >= 0 && fall < 9 {
		for i, color := range []string{"ffffff", "a9b8e8", "5a6aa8"} {
			if x, y := 8+(fall-i)*3, fall-i; fall >= i && y < 9 {
				c.set(x, y, color)
			}
		}
	}
	if t < 3 {
		return
	}
	flames := [][]string{
		{"...r...", "..ror..", "..oyr..", ".royor.", ".oywyo.", "..oyo.."},
		{"..r....", "..rr...", "..oor..", ".royo..", ".oywyr.", "..yyo.."},
		{"....r..", "...rr..", "..roo..", "..oyor.", ".rywyo.", "..oyy.."},
		{".......", "...r...", "..roo..", ".royor.", ".oywyo.", "..oyo.."},
	}
	flame := flames[int(dotNoise((t+u)/2, 3, 2)*4)]
	for y, row := range flame {
		if t < 8 && y < 5-(t-3) {
			continue // it grows
		}
		for x, px := range row {
			if color := titleFlameColors[px]; color != "" {
				c.set(fireX-3+x, fireY-5+y, color)
			}
		}
	}
	for i := range 4 {
		age := (t + u + i*5) % 20
		x := fireX + int(math.Round(math.Sin(float64(age)*0.7+float64(i)*2)*1.6))
		switch y := fireY - 6 - age; {
		case t < 6 || age > 10:
		case age < 5:
			c.set(x, y, titleSpark)
		default:
			c.set(x, y, titleEmber)
		}
	}
}

// sceneSword: the light falls on the sword in the stone; it gleams, and dust
// drifts in the light.
func sceneSword(c canvas, t, u int) {
	c.ground("sword")
	light := float64(t-3) * 2.4
	c.tint("0d0f18", func(x, y int) float64 {
		return min(0.7, (float64(y)-light+3)*0.15)
	})
	beam := []string{"e8f4ff", "a9cbe8", "5f86b4", "38506f"}
	for y := range 21 {
		if float64(y) > light {
			break
		}
		for x, was := range c[y] {
			w := 3.5 + float64(y)*0.42 + 0.5*swing(u, 24)
			d := math.Abs(float64(x)-17.5) / w
			// (The dust: the dither falls with the steps.)
			if was == "" && d < 1 && passes((1-d)*1.25/0.9, x, y-(t+u)/3+48) {
				c[y][x] = titleShade(beam, d*0.9+0.1*float64(y)/24, x, y)
			}
		}
	}
	gleam := (u - 8) * 2
	if t < 20 {
		gleam = (t - 12) * 3
	}
	for y := 4; y < 18; y++ {
		for x := 12; x < 24; x++ {
			d := y + (x-16)/2 - gleam
			if (t < 20 || u > 0) && d >= 0 && d < 3 && c[y][x] != "" && (y < 6 || x > 15 && x < 20) {
				c[y][x] = titleMix(c[y][x], "ffffff", 0.8)
			}
		}
	}
	if t < 16 {
		return
	}
	for i, p := range []Point{{8, 8}, {27, 6}, {6, 15}, {29, 14}} {
		c.star(p.X, p.Y, (u+i*7)%24-2, "ffffff", "a9cbe8")
	}
}

// ---------------------------------------------------------------------------
// The other ends

// sceneFallen: the player, sword drawn against the monster to the left, is
// struck, sinks to the knees and falls; the sword stays in the ground.
func sceneFallen(c canvas, t, u int) {
	const struck, lands = 5, 14
	ground := slices.Clone(c[23])
	c.clear()
	copy(c[23], ground)
	switch {
	case t < struck:
		c.part("drawn", 6, 14)
	case t < struck+3:
		c.part("empty hand", 7+t-struck, 14)
		if t < struck+2 {
			c.tint("ff4030", func(x, y int) float64 { return 0.6 * float64(1-y/23) })
		}
	case t < 13:
		c.part("knees", 7, 16)
	case t == 13:
		c.part("lie 1", 1, 17)
	default:
		c.part(pose("lie", u/6, 1), 0, 18)
	}
	switch {
	case t < struck:
	case t < lands:
		// The sword whirls up and down.
		k := progress(t, struck, lands)
		x := along(k, 6, 17)
		y := 13 + int(math.Round(4*k-14*4*k*(1-k)*0.8))
		if t%2 == 0 {
			c.part("blade", x, y)
		} else {
			c.part("blade side", x-1, y+2)
		}
	default:
		c.part("blade", 17, 16)
		if t == lands || t == lands+1 {
			for _, x := range []int{16, 21} {
				c.set(x, 22-(t-lands), "8d98ab")
			}
		}
	}
	for y := 19; y < 23; y++ {
		if u > 0 && y-19 == u-10 {
			c.set(19, y, "ffffff")
		}
	}
	c.star(19, 17, u-14, "ffffff", "ffe79a")
}

// sceneHunger: the player lying by the empty bowl is bones in the end; a fly
// is over the bowl, and a rat comes by.
func sceneHunger(c canvas, t, u int) {
	still := make(canvas, len(c))
	for y, row := range c {
		still[y] = slices.Clone(row)
	}
	c.ground("hunger")
	lying := make(canvas, len(c))
	for y, row := range c {
		lying[y] = slices.Clone(row)
	}
	name := "lie 1"
	if t == 3 || t == 5 {
		name = "lie 2"
	}
	lying.part(name, 2, 17)
	gone := progress(t, 7, 20)
	for y := range c {
		for x := range c[y] {
			c[y][x] = lying[y][x]
			if passes(gone, x, y) {
				c[y][x] = still[y][x]
			}
		}
	}
	if t < 22 {
		return
	}
	turn := 2 * math.Pi * float64(u) / 20
	fly := Point{27 + int(math.Round(5*math.Cos(turn))), 12 + int(math.Round(2*math.Sin(2*turn)))}
	c.set(fly.X, fly.Y, "8fa3ba")
	if u%2 == 0 {
		c.set(fly.X+1, fly.Y-1, "5b6275")
	}
	switch at := u - 26; {
	case at < 0:
	case at < 16:
		c.part(pose("rat", u, 2), 38-at, 20)
	case at < 30:
		// (It sniffs at the bowl.)
		c.part(pose("rat", u, 5), 22, 20)
	default:
		c.part(pose("rat back", u, 1), 22+(at-29)*2, 20)
	}
}

// sceneWind: the wind rises and carries the player off, who whirls in it.
func sceneWind(c canvas, t, u int) {
	c.clear()
	k := t + u
	for i, s := range [][3]int{{2, 30, 4}, {5, 36, 1}, {9, 26, 12}, {12, 38, 0}, {16, 30, 3}, {19, 34, 5}, {22, 24, 10}} {
		if t < i {
			break
		}
		for x := range c[0] {
			// The place in the gust, which runs to the right.
			at := ((x-2*k-i*17)%52 + 52*6) % 52
			y := int(math.Round(float64(s[0]) + 1.1*math.Sin(float64(x)*0.28+float64(i)*1.7-2*math.Pi*float64(k)/26)))
			if at < s[1] {
				c.set(x, y, titleShade([]string{"38506f", "5f86b4", "a9cbe8", "e8f4ff"}, float64(at)/float64(s[1]), x, y))
			}
		}
	}
	if t < 6 {
		c.part(pose("stand", t, 1), 4, 14)
		return
	}
	up := progress(t, 6, 16)
	x := along(up, 2, 16) + int(math.Round(3*swing(u, 52)))
	y := along(up, 14, 7) + int(math.Round(2*swing(u, 26)))
	c.part(pose("blown", t+u, 2), x, y)
	blade, bx, by := "blade", 31+int(math.Round(2*swing(u+20, 52))), 3+int(math.Round(1.6*swing(u+9, 26)))
	if (t+u)/3%2 == 1 {
		blade, bx, by = "blade side", bx-1, by+2
	}
	if t >= 10 {
		c.part(blade, bx, by)
	}
	cx, cy := 7+int(math.Round(2*swing(u+36, 52))), 16+int(math.Round(1.6*swing(u+15, 26)))
	for i := range 4 {
		if t < 10 {
			break
		}
		c.set(cx+i%2, cy+i/2, "8a5a2c")
	}
}

// scenePit: the player falls on the spikes; dust and a stone come after.
func scenePit(c canvas, t, u int) {
	const lands = 8
	c.ground("pit")
	switch {
	case t >= lands:
		c.part("lie 1", 10, 13)
		// (The spikes hold the player: the last row of it is behind them.)
		copy(c[17][10:28], blocks()[blocksPart+"pit"].rows[17][10:28])
	case t >= 3:
		c.part(pose("blown", t, 1), 13, -9+(t-2)*4)
	}
	// Dust, as it lands, and falling in the light from above.
	if age := t - lands; age >= 0 && age < 5 {
		for i := range 8 {
			side := 1 - 2*(i%2)
			c.set(18+side*(4+age*(1+i/2)/2), 16-age+i/2-i%3, []string{"8d98ab", "6b7488", "5b6275", "474d5e", "3c4252"}[age])
		}
	}
	if t == lands {
		c.shake(1)
	} else if t == lands+1 {
		c.shake(-1)
	}
	for i := range 5 {
		x, y := 8+int(dotNoise(i, 1, 9)*20), ((u*(1+i%2)/2+i*9)%20)-1
		if t == 14 && y < 12 && y > 2 {
			c.set(x, y, "4a4a56")
		}
	}
	for i := range 2 {
		// A stone from the edge.
		if y := (u - 12 - i*3) * 2; y >= 0 && y < 18 && u > 12 {
			c.set(7+i*22, y, "7b8498")
		}
	}
	for y := 17; y < 24; y++ {
		// A gleam over the spikes.
		x := 5 + (u-26)*3 + (23 - y)
		if u >= 26 && c.at(x, y) == "c9d2de" {
			c.set(x, y, "ffffff")
		}
	}
}

// sceneGrave: the moon rises over the grave, and the sword is there; clouds
// pass before the moon, and two lights of the dead drift.
func sceneGrave(c canvas, t, u int) {
	c.ground("grave")
	sky := func(x, y int) bool {
		return y < 17 && slices.Contains([]string{"0e1020", "171a34", "232549", "33305a", "8f98c8"}, c.at(x, y))
	}
	for y := range 17 {
		for x, was := range c[y] {
			if was == "8f98c8" && dotNoise(x, y, (t+u)/5) < 0.35 {
				c[y][x] = "4a5080"
			}
		}
	}
	up := progress(t, 1, 14)
	moonY := 5 + 14*(1-up)
	for y := range 17 {
		for x := range c[y] {
			d := math.Hypot(float64(x-34), float64(y)-moonY)
			switch {
			case !sky(x, y):
			case d < 3.6:
				c[y][x] = "e8e2c8"
				if (x*3+int(float64(y)-moonY+30)*5)%7 == 0 {
					c[y][x] = "c9c2a4"
				}
			case d < 6+0.4*swing(u, 30) && titleDither[y%4][x%4] < 6:
				c[y][x] = "4a4a72"
			}
		}
	}
	// The cloud: out of sight as the loop starts again.
	for y := 3; y < 9; y++ {
		for x := range c[y] {
			dx := float64(x) - (float64(u)*1.25 - 14)
			k := 1 - math.Hypot(dx/11, (float64(y)-6+0.8*math.Sin(dx*0.5))/2.4)
			if u > 0 && k > 0 && passes(k*2.2, x, y) && c[y][x] != "" && (x < 14 || x > 23 || y < 8) {
				c[y][x] = "3a3c5e"
			}
		}
	}
	c.tint("06070e", func(x, y int) float64 { return (1 - up) * 0.6 })
	if t >= 15 {
		// The sword falls into the ground.
		y := 11 - max(0, 18-t)*6
		c.part("blade", 28, y)
		if t >= 18 {
			c.set(30, 12, "ffe79a")
			c.set(30, 18, "8fa3ba")
			c.set(30, 19, "8fa3ba")
		}
	}
	if u/6%2 == 1 {
		c.set(35, 18, "2f6bd0")
		c.set(39, 21, "2f6bd0")
	}
	if t < 24 {
		return
	}
	for i := range 2 {
		x := 8 + i*18 + int(math.Round(4*swing(u+i*20, 60)))
		y := 14 - i*3 + int(math.Round(2*swing(u+i*11, 30)))
		c.set(x, y, "c8f0ff")
		tail := []string{"5a8ab0", "3a5a80"}
		for j, color := range tail {
			if u/3%2 == 0 || j == 0 {
				c.set(x+(u/4+j)%2, y-1-j, color)
			}
		}
	}
}

// moves says whether the picture beside the result of g moves.
func (g *Game) moves() bool {
	if g.slayer != nil && len(g.slayer.pictureKeys()) > 0 {
		return true
	}
	_, ok := resultScenes[g.endPicture()]
	return ok
}

// isPart says whether name in blocks.txt is of a part.
func isPart(name string) bool { return strings.HasPrefix(name, blocksPart) }
