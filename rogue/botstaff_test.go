package rogue

import "testing"

// TestBotWallOff: the bot walls off an enemy coming along a corridor with
// a staff of 壁作り, not one in a room (it walks round).
func TestBotWallOff(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	b := NewBot(BotCareful, 1)
	if _, ok := b.wallOff(g, []*Monster{m}); ok {
		t.Error("walled off in a room")
	}
	g.Level.set(Point{r.X + 2, r.Y + 1}, TileCorridor)
	if got, ok := b.wallOff(g, []*Monster{m}); !ok || got != m {
		t.Error("not walled off along a corridor")
	}
	staff := carry(g, "kabezue", 0)
	staff.Charges = 3
	answers := b.staffAnswers(g, []*Monster{m}, staff, staff.Def, 0)
	if len(answers) != 1 || answers[0].target != m || answers[0].chance != 0 {
		t.Errorf("answers %+v", answers)
	}
}

// TestBotLeapAway: with a staff of 飛びつき, the bot leaps the way that
// takes it to the stairs.
func TestBotLeapAway(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	g.Stairs = Point{r.X + r.W - 1, r.Y + 1}
	g.markSeen(g.Stairs)
	// Rock past the stairs (not a doorway, the leap would fly out of it).
	g.Level.set(Point{r.X + r.W, r.Y + 1}, TileRock)
	place(g, kind("kuma1"), Point{r.X, r.Y})
	b := NewBot(BotCareful, 1)
	b.deciding = true
	dir, chance, ok := b.leapAway(g)
	if !ok || dir != "right" || chance != 0 {
		t.Errorf("leap %q %.2f %v, want right to the stairs", dir, chance, ok)
	}
	// The ways it worked out from where it would land are not kept as
	// the player's (the bots walked a step of nowhere).
	if step, _, ok := b.route(g, func(p Point) bool { return b.stairs(g, p) }); !ok || chebyshev(step, g.Player) != 1 {
		t.Errorf("then a step to %v from %v", step, g.Player)
	}
}

// TestBotGuide: with nothing left to explore and no stairs in sight, the
// bot waves a staff of 導き.
func TestBotGuide(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	for y := range g.Level.H {
		for x := range g.Level.W {
			g.markSeen(Point{x, y})
		}
	}
	g.Stairs = Point{-1, -1}
	staff := carry(g, "michibikizue", 0)
	staff.Charges = 2
	b := NewBot(BotCareful, 1)
	if a, _ := b.light(g); a != "inventory" || b.plan[0].item != staff || b.plan[1].label != commandWave {
		t.Errorf("%s %+v", a, b.plan)
	}
}

// TestBotWallNotOnlyWay: the bot does not wall off an enemy on the only
// way to the stairs (a bot walled the only corridor to them, till the
// wind).
func TestBotWallNotOnlyWay(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	// The room cut in two by rock, a corridor tile the one way through,
	// the left part with no other way out.
	for y := r.Y - 1; y <= r.Y+r.H; y++ {
		g.Level.set(Point{r.X + 2, y}, TileRock)
		g.Level.set(Point{r.X - 1, y}, TileRock)
	}
	for x := r.X - 1; x <= r.X+2; x++ {
		g.Level.set(Point{x, r.Y - 1}, TileRock)
		g.Level.set(Point{x, r.Y + r.H}, TileRock)
	}
	g.Level.set(Point{r.X + 2, r.Y + 1}, TileCorridor)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	g.Stairs = Point{r.X + 6, r.Y + 1}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 1)
	if _, ok := b.wallOff(g, []*Monster{m}); ok {
		t.Error("walled off the only way to the stairs")
	}
	g.Stairs = Point{r.X, r.Y}
	if _, ok := b.wallOff(g, []*Monster{m}); !ok {
		t.Error("not walled off, the stairs on its side")
	}
}

// TestBotSwapAway: held by a bear in a corner, the stairs across the room
// past a rat, the bot waves its staff of 入れ替え at the rat: out of the
// bear's reach, on to the stairs (Shougo 2026-12-07).
func TestBotSwapAway(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	g.Stairs = Point{r.X + r.W - 1, r.Y + 1}
	g.markSeen(g.Stairs)
	place(g, kind("kuma1"), Point{r.X, r.Y})
	place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1})
	b := NewBot(BotCareful, 1)
	b.deciding = true
	dir, chance, ok := b.swapAway(g)
	if !ok || dir != "right" || chance >= fightDeath(g, b.threats(g), g.HP, 1) {
		t.Errorf("swap %q %.2f %v, want right", dir, chance, ok)
	}
	// In danger, it does.
	staff := carry(g, "bashogae", 0)
	staff.Charges = 3
	g.HP = 4
	b = NewBot(BotCareful, 1)
	if a, args := b.Next(g); b.rule != "危険に答える" || !(a == "turn" && args[0] == "right" || a == "inventory" && b.plan[0].item == staff) {
		t.Errorf("in danger: %s %+v (%s)", a, b.plan, b.rule)
	}
	// Not at one next to the player, the stairs not in sight past it.
	g.Monsters = g.Monsters[:1]
	place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	g.Stairs = Point{-1, -1}
	if dir, _, ok := b.swapAway(g); ok {
		t.Errorf("swap %q with one next to it", dir)
	}
}

// TestBotSwapPast: a bear in the way to the stairs in a corridor, the bot
// waves its staff of 入れ替え at it, to get past it (Shougo 2026-12-07).
func TestBotSwapPast(t *testing.T) {
	g, r := roomGame(t, 10, 1)
	g.Player = Point{r.X, r.Y}
	g.Stairs = Point{r.X + r.W - 1, r.Y}
	g.markSeen(g.Stairs)
	bear := place(g, kind("kuma2"), Point{r.X + 1, r.Y})
	staff := carry(g, "bashogae", 0)
	staff.Charges = 3
	b := NewBot(BotCareful, 1)
	for g.HP = 1; g.HP < g.MaxHP && fightDeath(g, []*Monster{bear}, g.HP, 0) > 0.5; g.HP++ {
	}
	for range 6 {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		if g.Player.X > bear.Pos.X {
			return
		}
	}
	t.Errorf("not past the bear: %v, the bear %v (%s)", g.Player, bear.Pos, b.rule)
}

// TestBotTunnelAway: four bears next to it against the wall, the bot digs
// into the wall with its staff of トンネル, to fight them one at a time
// (Shougo 2026-12-07).
func TestBotTunnelAway(t *testing.T) {
	// (Rock above the four tiles it fights on: no door there.)
	g, r := roomGameWhere(t, 8, 4, func(g *Game) bool {
		for dx := 1; dx <= 5; dx++ {
			if g.Level.At(Point{g.Player.X + dx, g.Player.Y - 1}) != TileRock {
				return false
			}
		}
		return true
	})
	g.Player = Point{r.X + 3, r.Y}
	a := place(g, kind("kuma1"), Point{r.X + 2, r.Y})
	c := place(g, kind("kuma1"), Point{r.X + 4, r.Y})
	ms := []*Monster{a, c, place(g, kind("kuma1"), Point{r.X + 2, r.Y + 1}), place(g, kind("kuma1"), Point{r.X + 4, r.Y + 1})}
	b := NewBot(BotCareful, 1)
	dir, chance, ok := b.tunnelAway(g, ms, 5)
	if !ok || dir != "up" || chance >= fightDeath(g, ms, g.HP, 0) {
		t.Errorf("tunnel %q %.2f %v (fighting: %.2f)", dir, chance, ok, fightDeath(g, ms, g.HP, 0))
	}
	if g.Level.At(Point{r.X + 3, r.Y - 1}) != TileRock {
		t.Error("dug the floor itself")
	}
	// One alone: no need.
	if _, _, ok := b.tunnelAway(g, ms[:1], 5); ok {
		t.Error("for one")
	}
	// In danger, it digs, and steps in.
	staff := carry(g, "tonneru", 0)
	staff.Charges = 3
	g.MaxHP = 300
	for g.HP = 1; g.HP < g.MaxHP && fightDeath(g, ms, g.HP, 0) > 0.5; g.HP++ {
	}
	for range 6 {
		action, args := b.Next(g)
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		if g.Player.Y < r.Y {
			return
		}
	}
	t.Errorf("not in a tunnel: %v, %v", g.Player, g.Level.At(Point{r.X + 3, r.Y - 1}))
}
