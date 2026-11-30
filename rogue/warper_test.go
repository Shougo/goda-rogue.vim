package rogue

import (
	"strings"
	"testing"
)

// TestWarper: next to the player, a fox warps it to another room instead
// of a blow; the higher ranks to the room with the most enemies.
func TestWarper(t *testing.T) {
	g, _ := roomGame(t, 6, 6)
	if len(g.Level.Rooms) < 3 {
		t.Skip("too few rooms")
	}
	g.HP, g.MaxHP = 999, 999
	here := g.Level.RoomAt(g.Player)
	m := place(g, kind("kitsune1"), g.Player.Add(Point{1, 0}))
	a := Ability{Name: AbilityWarp, Values: []int{100, 0}}
	if !g.warpBy(m, a) || g.Level.RoomAt(g.Player) == here || g.HP != 999 || !strings.Contains(strings.Join(g.Log, " "), "どこかへ飛ばされた。") {
		t.Fatalf("room %d (was %d), HP %d", g.Level.RoomAt(g.Player), here, g.HP)
	}

	// Crowded: to the room with the most enemies.
	var crowd int
	for i, room := range g.Level.Rooms {
		if !room.Dummy && i != g.Level.RoomAt(g.Player) {
			crowd = i
			break
		}
	}
	c := g.Level.Rooms[crowd]
	for i := range 3 {
		place(g, kind("nezumi1"), Point{c.X + i, c.Y})
	}
	m.Pos = g.Player.Add(Point{1, 0})
	if g.MonsterAt(m.Pos) != m {
		m.Pos = g.Player.Add(Point{-1, 0})
	}
	a.Values[1] = 1
	g.warpBy(m, a)
	if g.Level.RoomAt(g.Player) != crowd {
		t.Errorf("room %d, want the crowded %d", g.Level.RoomAt(g.Player), crowd)
	}

	// Its chance.
	a.Values[0] = 1
	n := 0
	for range 200 {
		if g.warpBy(m, a) {
			n++
		}
	}
	if n > 20 {
		t.Errorf("%d warps of 200 at 1%%", n)
	}
}
