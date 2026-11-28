package rogue

import (
	"math/rand/v2"
	"testing"
)

// TestSpecialHouse: a special monster house of 奈落 is of the monsters of
// its table, and the player is told its name.
func TestSpecialHouse(t *testing.T) {
	d, err := LoadBuiltin("deep")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Houses) == 0 || d.Rules.SpecialHouse != 33 || d.Rules.SpecialHouseScroll != 50 {
		t.Fatalf("houses %d, shares %d, %d", len(d.Houses), d.Rules.SpecialHouse, d.Rules.SpecialHouseScroll)
	}
	g := NewGame(d, "house")
	g.Depth = 20
	rng := rand.New(rand.NewPCG(1, 2))
	if h := g.specialHouse(rng, 0); h != nil {
		t.Errorf("share 0: %s", h.Name)
	}
	g.houseKind = g.specialHouse(rng, 100)
	if g.houseKind == nil {
		t.Fatal("share 100: none")
	}
	rows := d.MonsterTables[g.houseKind.Table]
	g.Monsters = nil
	room := 0
	for i, r := range g.Level.Rooms {
		if r.W*r.H > g.Level.Rooms[room].W*g.Level.Rooms[room].H {
			room = i
		}
	}
	g.Player = Point{-10, -10}
	g.stockHouse(rng, room, false)
	if len(g.Monsters) == 0 {
		t.Fatal("no monsters")
	}
	for _, m := range g.Monsters {
		found := false
		for _, r := range rows {
			found = found || r.ID == m.Def.ID && r.First <= 20 && 20 <= r.Last
		}
		if !found {
			t.Errorf("%s (%s) not of %s on 20F", m.Name, m.Def.ID, g.houseKind.Table)
		}
	}
	if got, want := g.houseName(), g.houseKind.Name+"だ！"; got != want {
		t.Errorf("name %q, want %q", got, want)
	}
	// The cave has none: no draw.
	c := NewGame(cave(), "house")
	if c.specialHouse(rng, 100) != nil || c.houseName() != "モンスターハウスだ！" {
		t.Error("a special house in the cave")
	}
}
