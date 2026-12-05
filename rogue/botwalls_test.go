package rogue

import "testing"

// TestBotOutOfRock: a bot in the rock with the bracelet of 壁抜け walks
// out first, to the nearest floor; it does not take the bracelet off
// there (there would be no way out).
func TestBotOutOfRock(t *testing.T) {
	g, r := roomGame(t, 4, 3)
	walls := carry(g, "kabenuke", 0)
	walls.Equipped = true
	// Hurt, with a bracelet of regeneration and food: out of the rock,
	// it would take the bracelet of 壁抜け off for it.
	carry(g, "kaifuku", 0)
	for range 4 {
		carry(g, "onigiri", 0)
	}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X - 1, r.Y}
	if g.Level.At(g.Player) != TileRock {
		t.Fatalf("%v is no rock", g.Player)
	}
	b := NewBot(BotCareful, 1)
	a, args := b.Next(g)
	if b.rule != "壁から出る" || a != "move" {
		t.Fatalf("%s %v [%s]", a, args, b.rule)
	}
	if err := g.Do(a, args); err != nil {
		t.Fatal(err)
	}
	if g.Level.At(g.Player) == TileRock {
		t.Errorf("still in the rock at %v", g.Player)
	}
	// In the rock, no bracelet comes off nor goes on.
	g.HP = g.MaxHP / 2
	b.begin()
	if a, _ := b.bracelet(g, walls); a == "" {
		t.Fatal("no swap out of the rock: the test proves nothing")
	}
	b.deciding = false
	g.Player = Point{r.X - 1, r.Y}
	b.begin()
	if a, _ := b.bracelet(g, walls); a != "" {
		t.Errorf("a bracelet in the rock: %s", a)
	}
	b.deciding = false
}

// TestBotThroughWalls: a bot cut off from the stairs it has seen by a
// wall walks through it with the bracelet of 壁抜け on (putting it on
// first), at the price of the rock it crosses; not with too little HP.
func TestBotThroughWalls(t *testing.T) {
	g, r := roomGame(t, 7, 3)
	// A wall across the room, the stairs beyond it. (The doorways of the
	// room walled too: no way round.)
	wall := r.X + 3
	for y := r.Y; y < r.Y+r.H; y++ {
		g.Level.set(Point{wall, y}, TileRock)
	}
	for _, d := range g.doors(g.Level.RoomAt(Point{r.X, r.Y})) {
		g.Level.set(d, TileRock)
	}
	g.Stairs = Point{r.X + r.W - 1, r.Y + 1}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X, r.Y + 1}
	g.HP, g.MaxHP = 100, 100
	walls := carry(g, "kabenuke", 0)
	b := NewBot(BotCareful, 1)
	b.begin()
	if a, _ := b.throughWalls(g); a != "inventory" || b.plan[1].label != commandEquip {
		t.Fatalf("not put on: %s %+v", a, b.plan)
	}
	b.deciding = false
	walls.Equipped = true
	b.begin()
	g.HP = 30 // 1 tile of rock, but a quarter of the HP kept: 0.
	if a, _ := b.throughWalls(g); a != "" {
		t.Errorf("with %d HP: %s", g.HP, a)
	}
	b.deciding = false
	g.HP = 100
	for range 20 {
		if g.Player == g.Stairs || g.Over != "" {
			break
		}
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if g.Player.X <= wall || g.HP < 100-wallsDamage {
		t.Errorf("at %v, HP %d", g.Player, g.HP)
	}
}
