package rogue

import (
	"slices"
	"testing"
)

// specialGame starts a run in the built-in dungeon whose floors are all of
// the chances c changes.
func specialGame(t *testing.T, seed string, f func(*FloorCounts)) *Game {
	t.Helper()
	d := *cave()
	d.FloorRows = append([]FloorCounts(nil), d.FloorRows...)
	for i := range d.FloorRows {
		f(&d.FloorRows[i])
	}
	return NewGame(&d, seed)
}

// connected says whether every walkable tile of l can be reached from p.
func connected(l *Level, p Point) bool {
	from := reachable(l, p)
	for i, t := range l.Tiles {
		if t.Walkable() && !from[Point{i % l.W, i / l.W}] {
			return false
		}
	}
	return true
}

func TestBigRoom(t *testing.T) {
	g := specialGame(t, "big", func(c *FloorCounts) { c.BigRoom = 100 })
	if len(g.Level.Rooms) != 1 {
		t.Fatalf("%d rooms", len(g.Level.Rooms))
	}
	if !g.Visible(g.Stairs) {
		t.Error("the stairs are out of sight in a big room")
	}
	if g.Player == g.Stairs {
		t.Error("the player starts on the stairs")
	}
}

func TestMaze(t *testing.T) {
	for _, seed := range []string{"a", "b", "c"} {
		g := specialGame(t, seed, func(c *FloorCounts) { c.Maze = 100 })
		l := g.Level
		if len(l.Rooms) != mazeRooms {
			t.Errorf("%s: %d rooms", seed, len(l.Rooms))
		}
		if !connected(l, g.Player) {
			t.Errorf("%s: a part of the maze cannot be reached", seed)
		}
		corridors := 0
		for _, tile := range l.Tiles {
			if tile == TileCorridor {
				corridors++
			}
		}
		// The maze is a part of the floor: about half of its tiles are
		// corridors.
		if want := (2*mazeCols + 1) * (2*mazeRows + 1) / 3; corridors < want {
			t.Errorf("%s: %d corridor tiles, want %d at least", seed, corridors, want)
		}
	}
}

func TestMonsterHouse(t *testing.T) {
	g := specialGame(t, "house", func(c *FloorCounts) { c.House = 100 })
	if g.House < 0 || g.House == g.Level.RoomAt(g.Player) {
		t.Fatalf("house %d, player in %d", g.House, g.Level.RoomAt(g.Player))
	}
	r := g.Level.Rooms[g.House]
	var house []*Monster
	for _, m := range g.Monsters {
		if m.House {
			house = append(house, m)
			if !m.Dozing || !r.Contains(m.Pos) {
				t.Errorf("a monster of the house at %v, dozing %v", m.Pos, m.Dozing)
			}
		}
	}
	if len(house) < 5 {
		t.Errorf("%d monsters in the house", len(house))
	}
	traps := 0
	for _, tr := range g.Traps {
		if r.Contains(tr.Pos) {
			traps++
		}
	}
	// A trap has a few tries to find its tile, so a crowded house may
	// get fewer than the minimum, but not none.
	if traps == 0 {
		t.Errorf("no trap in the house (want %d)", g.Dungeon.counts(g.Depth).MinHouseTrap)
	}

	// Its doorway, where it is all seen, is in it: stepping there from
	// the corridor wakes them all (Shougo 2026-12-04).
	door := Point{r.X - 1, r.Y}
	g.Player = Point{r.X - 2, r.Y}
	g.Level.set(g.Player, TileCorridor)
	g.Level.set(door, TileCorridor)
	if g.Level.EnteredRoom(g.Player) == g.House || g.Level.EnteredRoom(door) != g.House {
		t.Fatalf("rooms: corridor %d, doorway %d, house %d", g.Level.EnteredRoom(g.Player), g.Level.EnteredRoom(door), g.House)
	}
	if err := g.Do("move", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.Player != door {
		t.Skipf("could not step to the doorway: %q", g.Message)
	}
	if !slices.Contains(g.Log, "モンスターハウスだ！") {
		t.Errorf("log %q", g.Log)
	}
	for _, m := range house {
		if m.Dozing && slices.Contains(g.Monsters, m) {
			t.Error("a monster of the house sleeps on")
		}
	}
}

func TestBigRoomHouse(t *testing.T) {
	g := specialGame(t, "bighouse", func(c *FloorCounts) { c.BigRoom, c.House, c.BigHouse = 100, 100, 100 })
	if g.House != 0 || !slices.Contains(g.Log, "モンスターハウスだ！") {
		t.Fatalf("house %d, log %q", g.House, g.Log)
	}
	asleep := func() int {
		n := 0
		for _, m := range g.Monsters {
			if m.House && m.Dozing {
				n++
			}
		}
		return n
	}
	before := asleep()
	if before == 0 {
		t.Fatal("no monster asleep")
	}
	g.HP, g.MaxHP = 99999, 99999
	wait(t, g, 30)
	if after := asleep(); after >= before {
		t.Errorf("%d asleep, then %d", before, after)
	}
}

// TestBigHouse: the monster house of a big room holds several times what
// that of a room does: monsters (more than a room's most), items and
// traps.
func TestBigHouse(t *testing.T) {
	g := specialGame(t, "bighouse", func(c *FloorCounts) { c.House, c.BigRoom, c.BigHouse = 100, 100, 100 })
	if g.House < 0 || len(g.Level.Rooms) != 1 {
		t.Fatalf("house %d, %d rooms", g.House, len(g.Level.Rooms))
	}
	house := 0
	for _, m := range g.Monsters {
		if m.House {
			house++
		}
	}
	if house <= houseMonsters || house > bigHouseMonsters || len(g.Items) < 24 || len(g.Traps) < 12 {
		t.Errorf("%d monsters of the house, %d items, %d traps", house, len(g.Items), len(g.Traps))
	}
}

// TestBotLeavesBigHouse: on a floor of one big room that is a monster
// house, the careful bot makes for the stairs it sees (Shougo 2026-12-07).
func TestBotLeavesBigHouse(t *testing.T) {
	g := specialGame(t, "bighouse", func(c *FloorCounts) { c.House, c.BigRoom, c.BigHouse = 100, 100, 100 })
	for i := range g.Seen {
		g.Seen[i] = true
	}
	for _, m := range g.Monsters {
		m.Dozing = true
	}
	b := NewBot(BotCareful, 1)
	if a, _ := b.Next(g); b.rule != "大部屋ハウスから降りる" {
		t.Errorf("%s: %s", a, b.rule)
	}
	// It rests not there.
	g.HP = 1
	if b.canRest(g) {
		t.Error("rests in a big monster house")
	}
	// Several awake near: a scroll for the whole room first (the player
	// in the middle: by a wall some of them would stand in the rock).
	g.HP = g.MaxHP
	r := g.Level.Rooms[0]
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	n := 0
	for _, m := range g.Monsters {
		if n < bigHouseAwake {
			m.Dozing = false
			m.Pos = g.Player.Add(knightMoves[n])
			n++
		}
	}
	it := carry(g, "bakusui", 0)
	if it.Def == nil || it.Def.Category != CategoryScroll {
		t.Fatal("no scroll of sleep")
	}
	g.identified[it.Def.ID] = true
	if a, _ := b.leaveBigHouse(g); a != "inventory" && a != "read" {
		t.Errorf("%s, not reading the scroll of sleep", a)
	}
	// Not identified, it is a bet: read too.
	delete(g.identified, it.Def.ID)
	b = NewBot(BotCareful, 1)
	if !b.mayBeRoomScroll(g, it) {
		t.Fatal("an unknown scroll that may be of sleep, not a bet")
	}
	if a, _ := b.leaveBigHouse(g); a != "inventory" && a != "read" {
		t.Errorf("%s, not reading the unknown scroll", a)
	}
}

// TestBotFleesBigHouse: on a floor of one big room that is a monster
// house, the careful bot's answer of the stairs costs nothing (leaving is
// its aim there), so it is picked over an item no better (Shougo
// 2026-12-14).
func TestBotFleesBigHouse(t *testing.T) {
	g := specialGame(t, "bighouse", func(c *FloorCounts) { c.House, c.BigRoom, c.BigHouse = 100, 100, 100 })
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 1)
	stairsCost := func() (float64, bool) {
		for _, a := range b.moveAnswers(g, g.visibleEnemies()) {
			if a.item == nil && a.command == "" {
				return a.cost, true
			}
		}
		return 0, false
	}
	if c, ok := stairsCost(); !ok || c != 0 {
		t.Errorf("big house: stairs answer %v, cost %v", ok, c)
	}
	g.House = -1
	if c, ok := stairsCost(); !ok || c != leaveCost {
		t.Errorf("no house: stairs answer %v, cost %v", ok, c)
	}
}
