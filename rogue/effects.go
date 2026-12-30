package rogue

import (
	"cmp"
	"maps"
	"math"
	"slices"
)

// The traces of what flies and burns (Shougo 2026-12-23), and who rushes,
// is pulled or blown away on its way (Shougo 2026-12-24): frames of the
// map with braille over it, shown before the screen of the action. A tile
// is two braille characters, 4 x 4 square dots. They are for the player's
// eyes only: nothing of the game depends on them, and none is made for the
// bots or a replay (Game.stage is nil then).

// noEffects makes no traces (Setup.NoEffects).
var noEffects bool

// fxKind is a kind of trace.
type fxKind int

const (
	fxArrow  fxKind = iota // An arrow, or anything thrown.
	fxMagic                // A magic bolt.
	fxFire                 // Fire breathed.
	fxCold                 // The breath of cold.
	fxVenom                // The breath of venom.
	fxRush                 // The wake of who rushes or flies (showMove).
	fxKindsN               // (How many there are.)
)

// The highlight groups of the traces.
const (
	hlFxArrow = "GodaRogueFxArrow"
	hlFxMagic = "GodaRogueFxMagic"
	hlFxFire  = "GodaRogueFxFire"
	// hlFxFlame is the brighter part of a fire or an explosion.
	hlFxFlame = "GodaRogueFxFlame"
	hlFxCold  = "GodaRogueFxCold"
	hlFxVenom = "GodaRogueFxVenom"
)

// fxGroups are the groups of the kinds: every other tile takes the second.
var fxGroups = [fxKindsN][2]string{
	fxArrow: {hlFxArrow, hlFxArrow},
	fxMagic: {hlFxMagic, hlFxMagic},
	fxFire:  {hlFxFire, hlFxFlame},
	fxCold:  {hlFxCold, hlFxCold},
	fxVenom: {hlFxVenom, hlFxVenom},
	fxRush:  {hlFxArrow, hlFxArrow},
}

// breathFx are the traces of the breaths.
var breathFx = map[AbilityName]fxKind{AbilityBreath: fxFire, AbilityFrost: fxCold, AbilityVenom: fxVenom}

// Frame is the screen for a moment: its lines and highlights, and where the
// cursor is on it (Screen.Cursor).
type Frame struct {
	Lines      []string          `json:"lines"`
	Cursor     [2]int            `json:"cursor"`
	Highlights map[string][]Span `json:"highlights"`
}

// stage is where the traces of an action go: the size of the window, and
// the frames.
type stage struct {
	size   Size
	frames []Frame
	// fallen are the monsters defeated since the last frame, by the tile
	// they were on, on the floor depth (crumble).
	fallen map[Point]string
	depth  int
	// flash is the blows of the action, shown at its end (flash.go).
	flash flash
}

// maxFrames is how many frames an action makes at most: in a room full of
// archers, the player does not wait for all of them.
const maxFrames = 12

// fxTile is a tile of a trace: its two characters and their group.
type fxTile struct{ text, group string }

// traceSteps is in how many frames a trace reaches its end; it fades in
// one more.
const traceSteps = 3

// showTrace adds the frames of a trace of kind that by (nil: the player)
// sends from a tile to another: a straight line between their middles. One
// of a monster unseen would tell where it is: none.
func (g *Game) showTrace(kind fxKind, by *Monster, from, to Point) {
	if g.stage == nil || from == to || by != nil && g.hidden(by) {
		return
	}
	g.crumble()
	v := to.Sub(from)
	dist := math.Hypot(float64(v.X), float64(v.Y))
	ux, uy := float64(v.X)/dist, float64(v.Y)/dist
	for f := 1; f <= traceSteps+1; f++ {
		fading := f > traceSteps
		head := (4*dist + 2) * float64(min(f, traceSteps)) / traceSteps
		tiles := map[Point]fxTile{}
		for y := min(from.Y, to.Y) - 1; y <= max(from.Y, to.Y)+1; y++ {
			for x := min(from.X, to.X) - 1; x <= max(from.X, to.X)+1; x++ {
				p := Point{x, y}
				if p == from || !g.Level.At(p).Open() {
					continue
				}
				text := dotTile(func(dx, dy int) bool {
					// Along the line from the middle of from, and off it.
					ex, ey := float64(4*(x-from.X)+dx)-1.5, float64(4*(y-from.Y)+dy)-1.5
					t, off := ex*ux+ey*uy, ex*uy-ey*ux
					return t > 1 && t <= head && traceDot(kind, t, off, dotNoise(4*x+dx, 4*y+dy, f), fading)
				})
				if text != "" {
					tiles[p] = fxTile{text, fxGroups[kind][(chebyshev(from, p)+f)%2]}
				}
			}
		}
		g.addFrame(tiles, false, by == nil)
	}
}

// traceDot says whether a trace of kind has a dot t along it and off its
// middle; noise (0 to 1) thins it.
func traceDot(kind fxKind, t, off, noise float64, fading bool) bool {
	switch kind {
	case fxArrow:
		return math.Abs(off) < 0.8 && (!fading || noise < 0.35)
	case fxMagic:
		return math.Abs(off-1.4*math.Sin(t*0.8)) < 0.8 && (!fading || noise < 0.4)
	}
	if kind == fxRush {
		// Two lines, thinned.
		return math.Abs(math.Abs(off)-1.4) < 0.7 && noise < 0.75
	}
	dense := 0.85
	if fading {
		dense = 0.3
	}
	return math.Abs(off) < min(0.9+0.12*t, 2) && noise < dense
}

// showBlast adds the frames of an explosion around c, a tile far.
func (g *Game) showBlast(c Point) {
	if g.stage == nil {
		return
	}
	g.crumble()
	radii := []float64{2.5, 4.5, 6.5, 6.5}
	for f, r := range radii {
		tiles := map[Point]fxTile{}
		for y := -1; y <= 1; y++ {
			for x := -1; x <= 1; x++ {
				p := c.Add(Point{x, y})
				text := dotTile(func(dx, dy int) bool {
					away := math.Hypot(float64(4*x+dx)-1.5, float64(4*y+dy)-1.5)
					noise := dotNoise(4*p.X+dx, 4*p.Y+dy, f)
					if f == len(radii)-1 {
						return away <= r && away > 3 && noise < 0.35
					}
					return away <= r && (away > r-2 || noise < 0.7)
				})
				group := hlFxFire
				if p == c || f == 1 {
					group = hlFxFlame
				}
				if text != "" {
					tiles[p] = fxTile{text, group}
				}
			}
		}
		g.addFrame(tiles, true, false)
	}
}

// addFrame adds the frame of the map now with tiles over it: those the
// player sees, or, with own (what the player sends, down a corridor too),
// has seen; not over the player, and over the monsters only with cover.
func (g *Game) addFrame(tiles map[Point]fxTile, cover, own bool) {
	if len(g.stage.frames) >= maxFrames || g.Blind > 0 {
		return
	}
	for p := range tiles {
		if p == g.Player || !g.IsSeen(p) || !own && !g.Visible(p) || !cover && g.showsMonster(p) {
			delete(tiles, p)
		}
	}
	if len(tiles) > 0 {
		g.takeFrame(tiles)
	}
}

// takeFrame adds the frame of the map now, with tiles over it.
func (g *Game) takeFrame(tiles map[Point]fxTile) {
	g.overlay = tiles
	s := g.Render(g.stage.size)
	g.overlay = nil
	g.stage.frames = append(g.stage.frames, Frame{s.Lines, s.Cursor, s.Highlights})
}

// moveSteps is in how many frames one who rushes or flies gets where it
// goes, at most (a frame a tile when it is nearer), and wakeTiles how long
// its wake is.
const (
	moveSteps = 4
	wakeTiles = 3
)

// showMove adds the frames of m (nil: the player) going straight from a
// tile to another at once, by a rush, a pull or a blow, with a wake behind
// it. Where it is in the game stays as it was.
func (g *Game) showMove(m *Monster, from, to Point) {
	if g.stage == nil || from == to || g.Blind > 0 || m != nil && g.hidden(m) {
		return
	}
	g.crumble()
	at := &g.Player
	if m != nil {
		at = &m.Pos
	}
	defer func(p Point) { *at = p }(*at)
	v := to.Sub(from)
	dist := math.Hypot(float64(v.X), float64(v.Y))
	ux, uy := float64(v.X)/dist, float64(v.Y)/dist
	steps := min(chebyshev(from, to), moveSteps)
	for f := 1; f <= steps && len(g.stage.frames) < maxFrames; f++ {
		share := float64(f) / float64(steps)
		*at = from.Add(Point{int(math.Round(float64(v.X) * share)), int(math.Round(float64(v.Y) * share))})
		head := 4 * dist * share
		tiles := map[Point]fxTile{}
		for y := min(from.Y, at.Y); y <= max(from.Y, at.Y); y++ {
			for x := min(from.X, at.X); x <= max(from.X, at.X); x++ {
				p := Point{x, y}
				if p == *at || p == g.Player || !g.Level.At(p).Open() || !g.IsSeen(p) || m != nil && !g.Visible(p) || g.showsMonster(p) {
					continue
				}
				text := dotTile(func(dx, dy int) bool {
					ex, ey := float64(4*(x-from.X)+dx)-1.5, float64(4*(y-from.Y)+dy)-1.5
					t, off := ex*ux+ey*uy, ex*uy-ey*ux
					return t > max(head-4*wakeTiles, -2) && t < head-1 && traceDot(fxRush, t, off, dotNoise(4*x+dx, 4*y+dy, f), false)
				})
				if text != "" {
					tiles[p] = fxTile{text, fxGroups[fxRush][0]}
				}
			}
		}
		if len(tiles) > 0 || m == nil || g.showsMonster(*at) {
			g.takeFrame(tiles)
		}
	}
}

// crumbleSteps is in how many frames a monster defeated is gone.
const crumbleSteps = 4

// falls notes the monster m, about to leave the floor defeated, for
// crumble.
func (g *Game) falls(m *Monster) {
	if g.stage == nil || g.hidden(m) || !g.Visible(m.Pos) {
		return
	}
	if g.stage.fallen == nil || g.stage.depth != g.Depth {
		g.stage.fallen, g.stage.depth = map[Point]string{}, g.Depth
	}
	g.stage.fallen[m.Pos] = hlRank + string(rune('0'+m.Rank))
}

// crumble adds the frames of the monsters defeated since the last frame:
// each falls to pieces on its tile, in dots of the color of its rank
// (Shougo 2026-12-30). All at once, so that many of them take no longer than
// one: it is called as another trace begins, and at the end of the action.
func (g *Game) crumble() {
	if g.stage == nil || len(g.stage.fallen) == 0 {
		return
	}
	fallen := g.stage.fallen
	g.stage.fallen = nil
	if g.stage.depth != g.Depth || g.Over != "" {
		// (Another floor, or the result of the run, is shown.)
		return
	}
	for f := range crumbleSteps {
		tiles := map[Point]fxTile{}
		for p, group := range fallen {
			text := dotTile(func(dx, dy int) bool {
				return dotNoise(4*p.X+dx, 4*p.Y+dy, f) < crumbleDense(f, dy)
			})
			if text != "" {
				tiles[p] = fxTile{text, group}
			}
		}
		g.addFrame(tiles, false, false)
	}
}

// crumbleDense is the share of the dots left in the row dy (from the top) of
// a tile in the frame f: they go from the top down.
func crumbleDense(f, dy int) float64 {
	return [crumbleSteps][4]float64{
		{0.95, 0.95, 0.95, 0.95},
		{0.35, 0.55, 0.75, 0.95},
		{0.05, 0.3, 0.55, 0.75},
		{0, 0, 0.2, 0.45},
	}[f][dy]
}

// glintSteps is in how many frames a glint is gone, and glintTiles how far
// its rays go.
const (
	glintSteps = 4
	glintTiles = 2
)

// shiny returns what glints as the player finds it, on the tiles seen, with
// the group of its glint: money, relics, pillars and sparkling walls.
func (g *Game) shiny() map[Point]string {
	found := map[Point]string{}
	if g.Blind > 0 {
		return found
	}
	for _, it := range g.Items {
		switch {
		case !g.IsSeen(it.Pos):
		case it.Relic == RelicBlue:
			found[it.Pos] = hlFxCold
		case it.Relic == RelicGold, it.Def.Category == CategoryMoney:
			found[it.Pos] = hlSparkle
		}
	}
	for p := range g.Level.Hidden {
		if g.IsSeen(p) && g.Level.At(p) == TileRock {
			found[p] = hlSparkle
		}
	}
	return found
}

// glint adds the frames of what shines and was not found before the action
// (known): rays go out of each at once (Shougo 2026-12-30), over the bare
// floor only. Those of money, found so often, are thinner.
func (g *Game) glint(known map[Point]string) {
	if g.stage == nil || g.Over != "" {
		return
	}
	found := g.shiny()
	maps.DeleteFunc(found, func(p Point, _ string) bool {
		_, ok := known[p]
		return ok || p == g.Player || !g.facesView(p)
	})
	if len(found) == 0 {
		return
	}
	// (In order: where two glints meet, the frames are always the same.)
	from := slices.SortedFunc(maps.Keys(found), func(a, b Point) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X))
	})
	for f := range glintSteps {
		tiles := map[Point]fxTile{}
		for _, c := range from {
			it, onFloor := g.ItemAt(c)
			money := onFloor && it.Def.Category == CategoryMoney
			if glyph, group := g.glyph(c); f == 0 && group != hlRelicBlue && group != hlRelicGold {
				// It flashes.
				tiles[c] = fxTile{glyph, hlPlayer}
			}
			for y := -glintTiles; y <= glintTiles; y++ {
				for x := -glintTiles; x <= glintTiles; x++ {
					p := c.Add(Point{x, y})
					if _, ok := tiles[p]; ok {
						continue
					}
					if glyph, _ := g.glyph(p); glyph != glyphFloor || !g.Visible(p) {
						continue
					}
					text := dotTile(func(dx, dy int) bool {
						return glintDot(f, 4*x+dx, 4*y+dy) && (!money || dotNoise(4*p.X+dx, 4*p.Y+dy, 0) < 0.45)
					})
					if text != "" {
						tiles[p] = fxTile{text, found[c]}
					}
				}
			}
		}
		g.addFrame(tiles, false, true)
	}
}

// facesView says whether the player sees p, or, of rock, a floor beside it:
// from the doorway of a room, its walls are not in Visible.
func (g *Game) facesView(p Point) bool {
	if g.Visible(p) || g.Level.At(p) != TileRock {
		return g.Visible(p)
	}
	for _, d := range Directions {
		if q := p.Add(d); g.Level.At(q).Open() && g.Visible(q) {
			return true
		}
	}
	return false
}

// glintDot says whether a glint has the dot x, y, from the upper left of its
// tile, in the frame f: four rays going out, and four short ones between
// them.
func glintDot(f, x, y int) bool {
	ex, ey := math.Abs(float64(x)-1.5), math.Abs(float64(y)-1.5)
	long, short := max(ex, ey), min(ex, ey)
	ray := [glintSteps][2]float64{{2, 3.6}, {2.6, 5.6}, {4.6, 7.6}, {6.6, 8.6}}[f]
	if short < 1 && long >= ray[0] && long <= ray[1] {
		// They thin as they go: a dot wide, not two.
		return f < 2 || x == 2 || y == 2
	}
	slant := [glintSteps][2]float64{{}, {2.4, 3.6}, {3.4, 4.6}, {}}[f]
	return ex == ey && ex >= slant[0] && ex <= slant[1]
}

// showsMonster says whether the map shows a monster at p.
func (g *Game) showsMonster(p Point) bool {
	m := g.MonsterAt(p)
	return m != nil && !g.hidden(m) && (m.Ally || g.Visible(p) || g.sensesMonster(p))
}

// dotNoise is a number from 0 to 1 for the dot x, y of the frame f: always
// the same (the random source of the game is not touched).
func dotNoise(x, y, f int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(f)*2246822519
	h = (h ^ h>>13) * 1274126177
	return float64((h^h>>16)&0xffff) / 0x10000
}
