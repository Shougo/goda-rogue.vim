package rogue

import (
	"cmp"
	"math"
	"slices"
)

// Who warps, and who falls down a pit (Shougo 2026-12-31): a ring closes in
// on the one who warps and a column of light takes it up; another brings it
// down where it lands. Down a pit it shrinks away, and the player drops onto
// the floor below. As the traces (effects.go), they are for the player's
// eyes only.

// warpSteps is in how many frames one who warps is gone, or there; and one
// who falls.
const warpSteps = 4

// leaving is a monster gone from its tile since the last frame, and how.
type leaving struct {
	// group is the color of its dots, and glyph what the map showed of it
	// (in glyphGroup).
	group, glyph, glyphGroup string
	how                      leavingHow
}

// leavingHow is how a monster leaves its tile.
type leavingHow int

const (
	leftDead leavingHow = iota // Defeated, it falls to pieces.
	leftWarp                   // Warped, a column of light takes it.
	leftPit                    // It falls down a pit.
)

// leaves notes that the monster m is about to leave its tile, for crumble.
func (g *Game) leaves(m *Monster, how leavingHow) {
	if g.stage == nil || g.hidden(m) || !g.Visible(m.Pos) {
		return
	}
	g.stageHere()
	if g.stage.left == nil {
		g.stage.left = map[Point]leaving{}
	}
	g.stage.left[m.Pos] = leaving{hlRank + string(rune('0'+m.Rank)), m.Glyph, monsterGroup(m), how}
}

// warpMonster puts m on p at once: it is seen to go, and to come where the
// player sees it (crumble).
func (g *Game) warpMonster(m *Monster, p Point) {
	g.leaves(m, leftWarp)
	m.Pos = p
	if g.stage == nil {
		return
	}
	g.stageHere()
	if !slices.Contains(g.stage.came, m) {
		g.stage.came = append(g.stage.came, m)
	}
}

// stageHere forgets the monsters noted for crumble on another floor.
func (g *Game) stageHere() {
	if g.stage.depth != g.Depth {
		g.stage.left, g.stage.came, g.stage.weak, g.stage.lost, g.stage.depth = nil, nil, nil, nil, g.Depth
	}
}

// weakenMonster notes that the monster m is poisoned, for crumble: it is
// shown as weakenPlayer.
func (g *Game) weakenMonster(m *Monster) {
	if g.stage == nil {
		return
	}
	g.stageHere()
	if !slices.Contains(g.stage.weak, m) {
		g.stage.weak = append(g.stage.weak, m)
	}
}

// warpPlayer runs move, which puts the player elsewhere on the floor at once
// and calls its argument when it is there: it is seen to go and to come.
func (g *Game) warpPlayer(move func(there func())) {
	g.playerFrames(warpDot, hlFxMagic, atFirst, false)
	move(func() {
		g.playerFrames(warpDot, hlFxMagic, atFirst, true)
	})
}

// fallPlayer shows the player falling down a pit.
func (g *Game) fallPlayer() {
	g.playerFrames(fallDot, hlPlayer, atFirst, false)
}

// landPlayer shows it coming down on the floor below.
func (g *Game) landPlayer() {
	g.playerFrames(landDot, hlFxArrow, atLast, false)
}

// atFirst and atLast are when the player shows in one of these effects
// (playerFrames): as it begins, or at its end.
func atFirst(f int) string { return standsIf(f == 0) }

func atLast(f int) string { return standsIf(f >= 2) }

func standsIf(stands bool) string {
	if stands {
		return hlPlayer
	}
	return ""
}

// showDart shows the arrow of a trap flying at the one on to: from the
// player's front, or from where the floor is open the farthest.
func (g *Game) showDart(to Point) {
	if g.stage == nil {
		return
	}
	from := to
	for _, d := range append([]Point{Directions[g.Facing]}, around...) {
		p := to
		for range dartTiles {
			if next := p.Add(d); g.Level.At(next).Open() && g.clearFrom(p, d) && g.IsSeen(next) {
				p = next
				continue
			}
			break
		}
		if chebyshev(p, to) > chebyshev(from, to) {
			from = p
		}
	}
	g.showTrace(fxDart, nil, from, to)
}

// dartTiles is from how far the arrow of a trap comes, at most.
const dartTiles = 5

// weakenPlayer shows the player losing strength to a poison (Shougo
// 2026-12-31, whatever brought it): itself in the
// color of venom, and drops falling around it.
func (g *Game) weakenPlayer() {
	g.playerFrames(weakDot, hlFxVenom, func(int) string { return hlFxVenom }, false)
}

// fxDot says whether an effect around a tile has the dot ex, ey from its
// middle in the frame f; noise (0 to 1) thins it.
type fxDot func(f int, ex, ey, noise float64) bool

// playerFrames adds the frames of dot around the player, in the color group,
// backward if so asked; stands gives the group the player shows in in each, "" for
// not at all. (Past
// maxFrames too: whatever flew before, it is seen where the player goes.)
func (g *Game) playerFrames(dot fxDot, group string, stands func(f int) string, backward bool) {
	if g.stage == nil || g.Blind > 0 || g.Over != "" {
		return
	}
	g.crumble()
	for i := range warpSteps {
		f := i
		if backward {
			f = warpSteps - 1 - i
		}
		tiles := map[Point]fxTile{}
		g.dotsAround(tiles, g.Player, f, dot, group)
		if as := stands(f); as != "" {
			tiles[g.Player] = fxTile{glyphPlayer, as}
		} else if _, ok := tiles[g.Player]; !ok {
			tiles[g.Player] = fxTile{glyphFloor, hlFloor}
		}
		g.takeFrame(tiles)
	}
}

// How far an effect goes around its tile, in tiles: aside, and up.
const (
	warpAside = 2
	warpUp    = 3
)

// dotsAround adds to tiles those of dot around the tile c in the frame f:
// what the player sees, not over a monster but on c.
func (g *Game) dotsAround(tiles map[Point]fxTile, c Point, f int, dot fxDot, group string) {
	for y := -warpUp; y <= 1; y++ {
		for x := -warpAside; x <= warpAside; x++ {
			p := c.Add(Point{x, y})
			if p != c && (p == g.Player || !g.IsSeen(p) || !g.facesView(p) || g.showsMonster(p)) {
				continue
			}
			text := dotTile(func(dx, dy int) bool {
				return dot(f, float64(4*x+dx)-1.5, float64(4*y+dy)-1.5, dotNoise(4*p.X+dx, 4*p.Y+dy, f))
			})
			if text != "" {
				tiles[p] = fxTile{text, group}
			}
		}
	}
}

// warpDot is one who warps going (backward, coming): a ring around it, a
// column of light over it, thinner, then the last of it up in the air.
func warpDot(f int, ex, ey, noise float64) bool {
	switch f {
	case 0:
		return math.Abs(math.Hypot(ex, ey)-4.6) < 0.9
	case 1:
		return math.Abs(ex) < 2 && ey < 2 && ey > -6 && noise < 0.9
	case 2:
		return math.Abs(ex) < 1 && ey < 2 && ey > -10
	}
	return math.Abs(ex) < 1 && ey < 0 && ey > -13 && (noise < 0.5 || ey > -1)
}

// fallDot is one who falls down a pit: the edge of the hole, and it smaller
// and smaller.
func fallDot(f int, ex, ey, noise float64) bool {
	away := math.Hypot(ex, ey)
	if math.Abs(away-3.8) < 0.8 {
		return f < warpSteps-1 || noise < 0.5
	}
	return away < [warpSteps]float64{0, 2.5, 1.7, 0.8}[f]
}

// landDot is the player coming down on a floor: its streak in the air, then
// the dust as it lands.
func landDot(f int, ex, ey, noise float64) bool {
	switch f {
	case 0:
		return math.Abs(ex) < 1 && ey < -4 && ey > -12
	case 1:
		return math.Abs(ex) < 1 && ey < 1 && ey > -8
	}
	near, far := 2.0, 5.0
	if f == 3 {
		near, far = 5, 9
	}
	return ey > 0 && ey < 2 && math.Abs(ex) > near && math.Abs(ex) < far && noise < 0.8
}

// weakDot is the drops of a poison: columns of them beside the player, going
// down.
func weakDot(f int, ex, ey, noise float64) bool {
	side := math.Abs(ex)
	return side > 2 && side < 6 && math.Abs(ey-(-4.5+3*float64(f))) < 2.5 && noise < 0.55
}

// crumble adds the frames of the monsters gone from their tiles, and come to
// others, since the last frame: one defeated falls to pieces, in dots of the
// color of its rank (Shougo 2026-12-30), one warped goes and comes in a
// column of light, one down a pit shrinks away, one poisoned turns to the color
// of venom. All at once, so that many of
// them take no longer than one: it is called as another trace begins, and at
// the end of the action.
func (g *Game) crumble() {
	if g.stage == nil {
		return
	}
	// (What the player suffered comes after what they show.)
	defer g.showLosses()
	if len(g.stage.left)+len(g.stage.came)+len(g.stage.weak) == 0 {
		return
	}
	left, came, weak := g.stage.left, g.stage.came, g.stage.weak
	g.stage.left, g.stage.came, g.stage.weak = nil, nil, nil
	if g.stage.depth != g.Depth || g.Over != "" {
		// (Another floor, or the result of the run, is shown.)
		return
	}
	unseen := func(m *Monster) bool {
		return !slices.Contains(g.Monsters, m) || !g.shown(m) || !g.Visible(m.Pos)
	}
	came, weak = slices.DeleteFunc(came, unseen), slices.DeleteFunc(weak, unseen)
	// (In order: where two of them meet, the frames are always the same.)
	from := make([]Point, 0, len(left))
	for p := range left {
		from = append(from, p)
	}
	slices.SortFunc(from, func(a, b Point) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })
	for f := range crumbleSteps {
		tiles := map[Point]fxTile{}
		for _, p := range from {
			if !g.Visible(p) || g.showsMonster(p) {
				// (Out of sight by now, or another took its place.)
				continue
			}
			switch l := left[p]; l.how {
			case leftDead:
				text := dotTile(func(dx, dy int) bool {
					return dotNoise(4*p.X+dx, 4*p.Y+dy, f) < crumbleDense(f, dy)
				})
				if text != "" {
					tiles[p] = fxTile{text, l.group}
				}
			case leftWarp, leftPit:
				dot, group := warpDot, hlFxMagic
				if l.how == leftPit {
					dot, group = fallDot, l.group
				}
				g.dotsAround(tiles, p, f, dot, group)
				if f == 0 {
					tiles[p] = fxTile{l.glyph, l.glyphGroup}
				}
			}
		}
		for _, m := range weak {
			g.dotsAround(tiles, m.Pos, f, weakDot, hlFxVenom)
			tiles[m.Pos] = fxTile{m.Glyph, hlFxVenom}
		}
		for _, m := range came {
			back := crumbleSteps - 1 - f
			g.dotsAround(tiles, m.Pos, back, warpDot, hlFxMagic)
			if _, ok := tiles[m.Pos]; back == 0 {
				delete(tiles, m.Pos)
			} else if !ok {
				tiles[m.Pos] = fxTile{glyphFloor, hlFloor}
			}
		}
		g.addFrame(tiles, true, true)
	}
}
