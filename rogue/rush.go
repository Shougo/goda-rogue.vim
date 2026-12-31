package rogue

import "slices"

// A rush (便利ダッシュ, Shougo 2026-12-31, after Shiren 6) is a dash that
// finds its way: along a corridor around its corners, and in a room to the
// entrance the direction points at.

// rush moves the player by d and on, until something stops it as a dash
// (dashStep), an enemy is next to it, it comes to a fork or the end of the
// corridor, or to the entrance of a room. Where no way is to be found (in
// the rock or on the water, or a room with no entrance that way), it is a
// dash.
func (g *Game) rush(d Point) {
	if r, exit, ok := g.rushExit(d); ok {
		g.rushTo(r, exit)
		return
	}
	l := g.Level
	if l.RoomAt(g.Player) >= 0 || !l.At(g.Player).Walkable() || !l.At(g.Player.Add(d)).Walkable() {
		g.dash(d)
		return
	}
	// (Bounded: a corridor of a maze may go around.)
	for start := g.Player; ; {
		if !g.rushStep(d) || g.Player == start || g.atDoorway() {
			return
		}
		ways := g.ways(Point{-d.X, -d.Y})
		if len(ways) != 1 || g.itemAhead(ways[0]) {
			return
		}
		d = ways[0]
	}
}

// rushStep is a step of a rush by d; it says whether the rush goes on.
func (g *Game) rushStep(d Point) bool {
	g.Facing = directionName(d)
	to := g.Player.Add(d)
	// (Elsewhere: pulled, or sent away.)
	return g.dashStep(d) && g.Player == to && g.Confused == 0 && !g.enemyNext()
}

// enemyNext says whether an enemy the player sees is next to it, with no
// corner in between.
func (g *Game) enemyNext() bool {
	return slices.ContainsFunc(g.visibleEnemies(), func(m *Monster) bool {
		return chebyshev(m.Pos, g.Player) == 1 && g.clearFrom(g.Player, m.Pos.Sub(g.Player))
	})
}

// ways are the steps from the player by the floor, but back: straight
// ones, and a diagonal one only where neither of the straight ones beside
// it is a way (over a corner of water).
func (g *Game) ways(back Point) []Point {
	floor := func(d Point) bool {
		return g.Level.At(g.Player.Add(d)).Walkable() && g.clearFrom(g.Player, d)
	}
	var ways []Point
	for _, d := range around {
		if d == back || !floor(d) {
			continue
		}
		if d.X != 0 && d.Y != 0 && (floor(Point{d.X, 0}) || floor(Point{0, d.Y})) {
			continue
		}
		ways = append(ways, d)
	}
	return ways
}

// fork says whether the player, come by d along a corridor, has another way
// to go than on or back.
func (g *Game) fork(d Point) bool {
	return g.Level.RoomAt(g.Player) < 0 && g.Level.At(g.Player).Walkable() &&
		slices.ContainsFunc(g.ways(Point{-d.X, -d.Y}), func(w Point) bool { return w != d })
}

// besideDoorway says whether the player, come by d along a wall of a room,
// has an entrance of it at its side.
func (g *Game) besideDoorway(d Point) bool {
	l := g.Level
	if d.X != 0 && d.Y != 0 || l.RoomAt(g.Player) < 0 {
		return false
	}
	return slices.ContainsFunc([]Point{{d.Y, d.X}, {-d.Y, -d.X}}, func(side Point) bool {
		p := g.Player.Add(side)
		return l.At(p).Walkable() && l.RoomAt(p) < 0
	})
}

// atDoorway says whether the player is at an entrance of a room: on the
// wall ring around it.
func (g *Game) atDoorway() bool {
	return g.Level.RoomAt(g.Player) < 0 && slices.ContainsFunc(g.Level.Rooms, func(r Room) bool {
		return !r.Dummy && r.Faces(g.Player)
	})
}

// rushRoom is the room a rush by d goes through: the one the player is in,
// or at an entrance of it, the one d leads into.
func (g *Game) rushRoom(d Point) (Room, bool) {
	l := g.Level
	i := l.RoomAt(g.Player)
	if to := g.Player.Add(d); i < 0 && l.At(g.Player).Walkable() && l.At(to).Walkable() && g.clearFrom(g.Player, d) {
		i = l.RoomAt(to)
	}
	if i < 0 {
		return Room{}, false
	}
	return l.Rooms[i], true
}

// rushExit is the entrance a rush by d in a room goes to: of those the
// player knows and can walk to, on the side of d, the one the nearest to
// the line of d (by the angle), then the fewest steps away.
func (g *Game) rushExit(d Point) (Room, Point, bool) {
	r, ok := g.rushRoom(d)
	if !ok {
		return Room{}, Point{}, false
	}
	var best Point
	bestDot, bestLen, bestDist := 0, 1, 0
	for y := r.Y - 1; y <= r.Y+r.H; y++ {
		for x := r.X - 1; x <= r.X+r.W; x++ {
			p := Point{x, y}
			if r.Contains(p) || !r.Faces(p) || !g.Level.At(p).Walkable() || !g.Knows(p) {
				continue
			}
			v := p.Sub(g.Player)
			dot, length := v.X*d.X+v.Y*d.Y, v.X*v.X+v.Y*v.Y
			if dot <= 0 {
				continue
			}
			// (The squares of the cosines, over the same |d|.)
			a, b := dot*dot*bestLen, bestDot*bestDot*length
			if a < b {
				continue
			}
			dist, ok := g.roomDistances(r, p, nil)[g.Player]
			if !ok || a == b && dist >= bestDist {
				continue
			}
			best, bestDot, bestLen, bestDist = p, dot, length, dist
		}
	}
	return r, best, bestDot > 0
}

// rushDetour is how many steps longer the way of a rush through a room may
// be to keep off the items and the stairs, which stop it.
const rushDetour = 6

// rushTo walks through the room r to its entrance exit.
func (g *Game) rushTo(r Room, exit Point) {
	for last := -1; g.Player != exit; {
		d, dist := g.exitStep(r, exit)
		// (No way, or no nearer: something came in between. Or an item in
		// the only way: before it, as a dash.)
		if d == (Point{}) || last >= 0 && (dist >= last || g.itemAhead(d)) || !g.rushStep(d) {
			return
		}
		last = dist
	}
}

// exitStep is the step of the player through the room r to its entrance
// exit, and how many steps away that is: around the monsters it sees, and
// around the items and the stairs unless that is a long way about. With no
// way around the monsters, it leads into them, which stops the rush.
func (g *Game) exitStep(r Room, exit Point) (Point, int) {
	monster := func(p Point) bool {
		m := g.MonsterAt(p)
		return m != nil && g.Visible(p) && !g.hidden(m)
	}
	stops := func(p Point) bool {
		_, item := g.ItemAt(p)
		return g.IsSeen(p) && (item && g.itemShown(p) || g.stairsAt(p))
	}
	dist := g.roomDistances(r, exit, func(p Point) bool { return monster(p) || stops(p) })
	n, ok := dist[g.Player]
	straight := g.roomDistances(r, exit, monster)
	if m, open := straight[g.Player]; !open {
		dist = g.roomDistances(r, exit, nil)
	} else if !ok || n > m+rushDetour {
		dist = straight
	}
	n = dist[g.Player]
	for _, d := range around {
		if m, ok := dist[g.Player.Add(d)]; ok && m < n && g.clearFrom(g.Player, d) {
			return d, n
		}
	}
	return Point{}, n
}

// roomDistances are the steps to the entrance exit of the room r from the
// tiles of the room and its entrances, by the floor the player knows, but
// the traps found and the tiles aside says (nil: none); a tile with no way
// is not in it.
func (g *Game) roomDistances(r Room, exit Point, aside func(Point) bool) map[Point]int {
	dist := map[Point]int{exit: 0}
	for queue := []Point{exit}; len(queue) > 0; queue = queue[1:] {
		p := queue[0]
		for _, d := range around {
			q := p.Add(d)
			if _, done := dist[q]; done || !r.Faces(q) || !g.Knows(q) || !g.Level.At(q).Walkable() || !g.clearFrom(p, d) {
				continue
			}
			if q != g.Player && (g.foundTrapAt(q) != nil || aside != nil && aside(q)) {
				continue
			}
			dist[q] = dist[p] + 1
			queue = append(queue, q)
		}
	}
	return dist
}
