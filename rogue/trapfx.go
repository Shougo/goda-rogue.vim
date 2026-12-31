package rogue

import (
	"math"
	"slices"
)

// What the traps do (Shougo 2026-12-31: those only a message told of went
// unnoticed), and the monsters that do the same: what is taken or changed
// comes up around the player, and there turns into what it is now; jaws
// close on it, threads spread, gas rises. It is noted where it happens
// (suffers), whatever brought it, and shown by crumble, all at once. As the
// other traces (effects.go), for the player's eyes only.

// lossSteps is in how many frames: twice those of a warp, as what it was
// has to be read too. lossTurns is the one it turns in.
const (
	lossSteps = 8
	lossTurns = 3
)

// lossItems is how many items come up at most, and hungerItem the fullness
// that each onigiri of a trap of hunger stands for.
const (
	lossItems  = 3
	hungerItem = 20
)

// loss is something lost or changed as by a trap of the effect e: its glyph
// before and after ("": gone). For what the player itself is in, was is the
// sign over it at first and now later ("": none).
type loss struct {
	e        TrapEffect
	was, now string
}

// lossSpots are where they come up, from the player, the best first.
var lossSpots = []Point{{0, -1}, {-1, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {1, 1}, {0, 1}}

// suffers notes that the player is about to be shown (crumble) suffering
// the effect e, on what shows as was, and as now from then on.
func (g *Game) suffers(e TrapEffect, was, now string) {
	if g.stage == nil {
		return
	}
	g.stageHere()
	g.stage.lost = append(g.stage.lost, loss{e, was, now})
}

// suffersState is suffers for a state of the player itself.
func (g *Game) suffersState(e TrapEffect) {
	g.suffers(e, trapSign(e, 0), trapSign(e, lossTurns+1))
}

// hungers is suffers for n of the fullness lost.
func (g *Game) hungers(n int) {
	if o := g.Dungeon.plainOnigiri(); o != nil {
		for range min((n+hungerItem-1)/hungerItem, lossItems) {
			g.suffers(TrapHunger, o.Glyph, "")
		}
	}
}

// showLosses adds the frames of what the player suffered since the last
// ones: what comes up is on the tiles around it with no monster on them.
// (Past maxFrames too, but once: it is what must not go unnoticed.)
func (g *Game) showLosses() {
	if len(g.stage.lost) == 0 {
		return
	}
	losses := g.stage.lost
	g.stage.lost = nil
	if g.Blind > 0 || g.Over != "" || g.stage.depth != g.Depth {
		return
	}
	// The states of the player are around it, once each.
	var bodies []TrapEffect
	var shown []loss
	for _, l := range losses {
		if dot, _ := trapDot(l.e); dot != nil {
			if slices.Contains(bodies, l.e) {
				continue
			}
			bodies = append(bodies, l.e)
		}
		if l.was+l.now != "" && len(shown) < lossItems {
			shown = append(shown, l)
		}
	}
	var at []Point
	for _, d := range lossSpots {
		if p := g.Player.Add(d); len(at) < len(shown) && g.IsSeen(p) && g.facesView(p) && !g.showsMonster(p) {
			at = append(at, p)
		}
	}
	if len(at)+len(bodies) == 0 {
		return
	}
	for f := 0; f < lossSteps && len(g.stage.frames) < maxFrames+lossSteps; f++ {
		tiles := map[Point]fxTile{}
		for _, e := range bodies {
			dot, group := trapDot(e)
			g.dotsAround(tiles, g.Player, f, dot, group)
		}
		for i, p := range at {
			own := map[Point]fxTile{}
			g.lossTiles(own, shown[i], p, f)
			for q, tile := range own {
				// (The dots of one leave the others to be read.)
				if q == p || !slices.Contains(at, q) {
					tiles[q] = tile
				}
			}
		}
		// (It stays there under what comes off.)
		tiles[g.Player] = fxTile{glyphPlayer, hlPlayer}
		g.takeFrame(tiles)
	}
}

// lossTiles adds to tiles those of the loss l, come up at p, in the frame f.
func (g *Game) lossTiles(tiles map[Point]fxTile, l loss, p Point, f int) {
	e := l.e
	if dot, group := trapDot(e); dot != nil {
		// The sign of a state.
		if glyph := trapSign(e, f); glyph != "" {
			tiles[p] = fxTile{glyph, group}
		}
		return
	}
	if f < lossTurns && e != TrapCurse {
		tiles[p] = fxTile{l.was, hlPlayer}
		return
	}
	turned := f - lossTurns
	dots := func(p Point, group string, dot func(x, y int, noise float64) bool) {
		text := dotTile(func(dx, dy int) bool { return dot(dx, dy, dotNoise(4*p.X+dx, 4*p.Y+dy, f)) })
		if text != "" {
			tiles[p] = fxTile{text, group}
		}
	}
	// apart is it falling to pieces, from the top down.
	apart := func(group string) {
		dots(p, group, func(_, dy int, noise float64) bool {
			return turned < crumbleSteps && noise < crumbleDense(turned, dy)
		})
	}
	switch e {
	case TrapHunger:
		apart(hlFxFlame)
	case TrapRust, TrapRot:
		// Flakes of rust fall off it; it drips with rot.
		group := hlFxFire
		if e == TrapRot {
			group = hlFxVenom
		}
		if turned < warpSteps {
			g.dotsAround(tiles, p, turned, weakDot, group)
		}
		tiles[p] = fxTile{l.now, group}
	case TrapCurse:
		// A ring closes in on it, and it takes its color.
		group := hlPlayer
		if radius := 8 - 2*float64(f); radius > 1 {
			g.dotsAround(tiles, p, f, func(_ int, ex, ey, _ float64) bool {
				return math.Abs(math.Hypot(ex, ey)-radius) < 0.9
			}, hlFxVenom)
		} else {
			group = hlFxVenom
		}
		tiles[p] = fxTile{l.now, group}
	case TrapOnigiri, TrapForget:
		// A puff, and it is another thing, or nobody knows what.
		if turned < 2 {
			dots(p, hlFxMagic, func(_, _ int, noise float64) bool { return noise < 0.8-0.4*float64(turned) })
		} else {
			tiles[p] = fxTile{l.now, hlFxMagic}
		}
	case TrapStrip:
		// Off it comes, a tile farther, and out of sight: it is still
		// carried.
		out := p.Add(p.Sub(g.Player))
		if turned < 3 {
			if g.IsSeen(out) && g.facesView(out) && !g.showsMonster(out) {
				p = out
			}
			tiles[p] = fxTile{l.was, hlFxArrow}
		}
	case TrapCrack:
		switch {
		case turned < 3:
			// The crack, from the top to the bottom.
			dots(p, hlPlayer, func(x, y int, _ float64) bool { return x == 1+y%2 || turned > 0 && x == 3-y })
		case l.now == "":
			turned = 2 * (turned - 3)
			apart(hlFxArrow)
		default:
			tiles[p] = fxTile{l.now, hlFxArrow}
		}
	}
}

// showTrap adds the frames of a trap of the effect e on the monster m, if it
// is seen: as those of the player in it.
func (g *Game) showTrap(e TrapEffect, m *Monster) {
	if g.stage == nil || g.Blind > 0 || !g.shown(m) || !g.Visible(m.Pos) {
		return
	}
	g.crumble()
	dot, group := trapDot(e)
	above := m.Pos.Add(Point{0, -1})
	free := above != g.Player && g.IsSeen(above) && g.facesView(above) && !g.showsMonster(above)
	for f := 0; f < lossSteps && len(g.stage.frames) < maxFrames; f++ {
		tiles := map[Point]fxTile{}
		g.dotsAround(tiles, m.Pos, f, dot, group)
		tiles[m.Pos] = fxTile{m.Glyph, monsterGroup(m)}
		if glyph := trapSign(e, f); glyph != "" && free {
			tiles[above] = fxTile{glyph, group}
		}
		g.takeFrame(tiles)
	}
}

// showOnigiri adds the frames of the monster m, gone from its tile, turning
// into an onigiri o there.
func (g *Game) showOnigiri(m *Monster, o *ItemDef) {
	if g.stage == nil || g.Blind > 0 || !g.shown(m) || !g.Visible(m.Pos) {
		return
	}
	g.crumble()
	for f := 0; f < lossSteps && len(g.stage.frames) < maxFrames; f++ {
		tiles := map[Point]fxTile{}
		g.lossTiles(tiles, loss{TrapOnigiri, m.Glyph, o.Glyph}, m.Pos, f)
		g.takeFrame(tiles)
	}
}

// trapSign is what shows over the one in a trap of the effect e in the
// frame f: the mouth and its seal, the breath of one asleep, a blow that
// hits nothing.
func trapSign(e TrapEffect, f int) string {
	switch {
	case e == TrapSeal && f < lossTurns:
		return "口"
	case e == TrapSeal:
		return "封"
	case e == TrapSleep && f > lossTurns:
		return "眠"
	case e == TrapWhiff && f > lossTurns:
		return "空"
	}
	return ""
}

// trapDot returns the dots of a trap of the effect e, around the one in it,
// and their group.
func trapDot(e TrapEffect) (fxDot, string) {
	switch e {
	case TrapSnare:
		// Two jaws with teeth, closing from both sides.
		return func(f int, ex, ey, _ float64) bool {
			gap := max(8.5-2*float64(f), 2.5)
			side := math.Abs(ex) - gap
			return math.Abs(ey) < 4 && (side == 1 || side == 0 && int(math.Floor(ey))%2 == 0)
		}, hlFxArrow
	case TrapWeb:
		// Threads going out, and the rings between them.
		return func(f int, ex, ey, _ float64) bool {
			x, y := math.Abs(ex), math.Abs(ey)
			away := math.Hypot(ex, ey)
			if away > 3+2*float64(f) || away > 8.5 {
				return false
			}
			return x < 1 && ex > 0 || y < 1 && ey > 0 || x == y || math.Abs(max(x, y)-3.5) < 0.1 || f > 2 && math.Abs(max(x, y)-6.5) < 0.1 && x+y < 11
		}, hlFxArrow
	case TrapSleep:
		// A cloud, wider and thinner.
		return func(f int, ex, ey, noise float64) bool {
			return math.Hypot(ex, ey) < 2.5+1.5*float64(f) && noise < 0.75-0.09*float64(f)
		}, hlFxCold
	case TrapWhiff:
		// The sweep of a blade around it, that hits nothing.
		return func(f int, ex, ey, noise float64) bool {
			turn := math.Atan2(ex, -ey)/(2*math.Pi) + 0.5
			head := float64(f+1) / 5
			return math.Abs(math.Hypot(ex, ey)-5) < 1 && turn <= head && turn > head-0.45 && noise < 0.95
		}, hlFxArrow
	case TrapSeal:
		// A ring that closes on its mouth.
		return func(f int, ex, ey, _ float64) bool {
			radius := 9 - 2*float64(f)
			return radius > 2 && math.Abs(math.Hypot(ex, ey+4)-radius) < 0.8
		}, hlFxMagic
	}
	return nil, ""
}
