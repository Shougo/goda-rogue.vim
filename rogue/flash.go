package rogue

import "fmt"

// The flashes of blows (Shougo 2026-12-30): the tile of the player flashes
// red as it is hurt, that of an enemy gold as it takes a critical blow; and
// so does the edge of the map when the player loses much at once, or takes
// or deals a critical blow. As the traces (effects.go), they are for the
// player's eyes only.

// flashSteps is in how many frames a flash fades.
const flashSteps = 4

// heavyShare is the share of the maximum HP, one over it, that makes a loss
// a heavy one.
const heavyShare = 4

// flash is the blows of an action.
type flash struct {
	// lost is the HP the player lost to them, and heavy that one of them
	// was critical.
	lost  int
	heavy bool
	// struck are the tiles where the player dealt a critical blow, on the
	// floor depth.
	struck []Point
	depth  int
	// on says that the frames being made show it, from the frame from.
	on   bool
	from int
}

// flashHurt notes that a blow took n HP of the player.
func (g *Game) flashHurt(n int) {
	if g.stage != nil {
		g.stage.flash.lost += max(n, 0)
	}
}

// flashCrit notes a critical blow of the player on m.
func (g *Game) flashCrit(m *Monster) {
	if g.stage == nil || g.hidden(m) || g.Blind > 0 {
		return
	}
	f := &g.stage.flash
	if f.depth != g.Depth {
		f.struck, f.depth = nil, g.Depth
	}
	f.struck = append(f.struck, m.Pos)
}

// finish adds the frames of the end of an action: the monsters that
// crumble, what glints but for known, and the flash over them, so that it
// takes no longer than one of them.
func (g *Game) finish(known map[Point]string) {
	if g.stage == nil {
		return
	}
	f := &g.stage.flash
	if f.depth != g.Depth {
		f.struck = nil
	}
	f.on, f.from = g.Over == "" && (f.lost > 0 || len(f.struck) > 0), len(g.stage.frames)
	g.crumble()
	g.glint(known)
	// (Past maxFrames too: a heavy blow shows, whatever flew before it.)
	for f.on && len(g.stage.frames) < f.from+flashSteps {
		g.takeFrame(nil)
	}
	*f = flash{}
}

// drawFlash adds to s the flash of the frame being made, over the map of
// tiles w wide from the tile at, of spans.
func (g *Game) drawFlash(s *Screen, spans []Span, w int, at Point) {
	f := g.stage.flash
	step := len(g.stage.frames) - f.from
	if !f.on || step >= flashSteps {
		return
	}
	h := len(spans) / w
	light := func(group string, level, x, y int) {
		if level >= flashSteps || x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		group += fmt.Sprint(level + 1)
		s.Highlights[group] = append(s.Highlights[group], spans[y*w+x])
	}
	// The edge, two tiles deep, the inner one dimmer.
	edge := ""
	switch {
	case f.lost > 0 && (f.heavy || f.lost*heavyShare >= g.MaxHP):
		edge = hlHurt
	case len(f.struck) > 0:
		edge = hlCrit
	}
	tiles := map[Point]string{}
	for _, p := range f.struck {
		tiles[p.Sub(at)] = hlCrit
	}
	if f.lost > 0 {
		tiles[g.Player.Sub(at)] = hlHurt
	}
	for p, group := range tiles {
		light(group, step, p.X, p.Y)
	}
	if edge == "" {
		return
	}
	for y := range h {
		for x := range w {
			depth := min(x, y, w-1-x, h-1-y)
			if _, ok := tiles[Point{x, y}]; !ok && depth < 2 {
				light(edge, step+depth, x, y)
			}
		}
	}
}
