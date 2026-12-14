package rogue

import "slices"

// The footprints (足跡): the tiles the player last stepped on, which a
// monster that lost sight of the player follows, as the 残り香 of
// Shiren 6 (14 tiles, no tile twice; a leap leaves them along its way;
// put out of its sight elsewhere, the player is lost: note
// feketerigo6 2024-02-07). Walking 15 tiles away from where a monster
// last saw the player loses it.

// defaultFootprints is rules.txt 足跡 when it is missing.
const defaultFootprints = 14

// leaveFootprint puts a footprint on p, where the player now is. A tile
// not next to the last footprint (a warp) starts them over.
func (g *Game) leaveFootprint(p Point) {
	n := g.Dungeon.Rules.Footprints
	if n <= 0 {
		g.footprints = g.footprints[:0]
		return
	}
	if k := len(g.footprints); k > 0 && chebyshev(g.footprints[k-1], p) > 1 {
		g.footprints = g.footprints[:0]
	}
	if i := slices.Index(g.footprints, p); i >= 0 {
		g.footprints = slices.Delete(g.footprints, i, i+1)
	}
	g.footprints = append(g.footprints, p)
	if k := len(g.footprints); k > n {
		g.footprints = slices.Delete(g.footprints, 0, k-n)
	}
}

// footprintsTo leaves the footprints of the player moved to to, not
// walking (pulled, blown away, leaping, swapping places, warped): along
// the line to it when it went straight over the floor, else on to alone.
func (g *Game) footprintsTo(to Point) {
	from := g.Player
	d := to.Sub(from)
	steps := max(abs(d.X), abs(d.Y))
	if steps > 1 && (d.X == 0 || d.Y == 0 || abs(d.X) == abs(d.Y)) {
		unit := Point{sign(d.X), sign(d.Y)}
		line := make([]Point, 0, steps)
		ok := true
		for p := from; p != to; {
			if !g.clearFrom(p, unit) {
				ok = false
				break
			}
			p = p.Add(unit)
			line = append(line, p)
		}
		if ok {
			for _, p := range line {
				g.leaveFootprint(p)
			}
			return
		}
	}
	if steps > 1 {
		g.footprints = g.footprints[:0]
	}
	g.leaveFootprint(to)
}

// followFootprints is where m, which lost sight of the player it was
// after, heads next: where it was going if a footprint is still there,
// else the footprint after the one it is on. False when it has lost the
// player (and it stops following).
func (g *Game) followFootprints(m *Monster) (Point, bool) {
	if !m.tracking {
		return Point{}, false
	}
	if m.hasTarget && m.Pos != m.target && slices.Contains(g.footprints, m.target) {
		return m.target, true
	}
	if i := slices.Index(g.footprints, m.Pos); i >= 0 && i+1 < len(g.footprints) {
		return g.footprints[i+1], true
	}
	m.tracking = false
	return Point{}, false
}
