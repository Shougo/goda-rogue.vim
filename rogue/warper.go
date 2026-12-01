package rogue

import "fmt"

// warpBy is m next to the player warping it to another room, by its
// ability a (AbilityWarp), instead of a blow (Shougo 2026-12-01): the
// allies are left behind; the higher ranks send it to the room with the
// most enemies. It says whether it did something.
func (g *Game) warpBy(m *Monster, a Ability) bool {
	if g.rng.IntN(100) >= a.Values[0] {
		return false
	}
	g.event("warped %s", m.Def.ID)
	g.sayf("%sはワープさせようとしてきた！", m.Name)
	if g.grounded() {
		return true
	}
	p, ok := g.warpTarget(a.Values[1] == 1)
	if !ok {
		g.say("しかし何も起こらなかった。")
		return true
	}
	g.say("どこかへ飛ばされた。")
	g.shove(p)
	return true
}

// warpTarget is where warpBy sends the player: a free tile of another
// room than its own, of the one with the most enemies if crowded (and
// one has any), or anywhere free on a floor of one room.
func (g *Game) warpTarget(crowded bool) (Point, bool) {
	here := g.Level.RoomAt(g.Player)
	var rooms []int
	most := 0
	for i, r := range g.Level.Rooms {
		if r.Dummy || i == here {
			continue
		}
		if !crowded {
			rooms = append(rooms, i)
			continue
		}
		n := 0
		for _, e := range g.Monsters {
			if !e.Ally && r.Contains(e.Pos) {
				n++
			}
		}
		switch {
		case n > most:
			most, rooms = n, []int{i}
		case n == most:
			rooms = append(rooms, i)
		}
	}
	if len(rooms) == 0 {
		return g.freeTile()
	}
	r := g.Level.Rooms[rooms[g.rng.IntN(len(rooms))]]
	if p, ok := g.find(func() Point { return Point{r.X + g.rng.IntN(r.W), r.Y + g.rng.IntN(r.H)} }, needNoCreature); ok {
		return p, true
	}
	return g.freeTile()
}

// warpText describes the ability.
func warpText(v []int) string {
	where := "別の部屋"
	if v[1] == 1 {
		where = "敵の多い部屋"
	}
	return fmt.Sprintf("隣にいると%d%%で、殴る代わりに%sへワープさせる（仲間は置いていかれる）", v[0], where)
}
