package rogue

import (
	"slices"
	"testing"
)

// TestBotRestsOutOfSight: a careful bot hurt, in a room where an enemy
// that does not come is seen, cannot rest there; stepped out to the
// corridor, it rests there, not back into the room (it went in and out,
// again and again, an enemy seen in the room and not in the corridor).
func TestBotRestsOutOfSight(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	room := g.Level.RoomAt(Point{r.X, r.Y})
	doors := g.doors(room)
	if len(doors) == 0 {
		t.Skip("no door")
	}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	door := doors[0]
	g.Player = g.entry(room, door)
	m := place(g, kind("nezumi1"), Point{r.X + r.W - 1, r.Y + r.H - 1})
	if m.Pos == g.Player {
		t.Skip("no room for the enemy")
	}
	m.Dozing = true
	g.HP = g.MaxHP / 2
	b := NewBot(BotCareful, 1)
	b.begin()
	if !g.Visible(m.Pos) {
		t.Skip("the enemy is not seen")
	}
	if a, _ := b.rest(g); a != "" {
		t.Errorf("rests with an enemy in sight: %s", a)
	}
	b.deciding = false
	// (Another room near, the bot would go and rest there: not this
	// test's.)
	for i := range g.Level.Rooms {
		if i != room {
			b.noRest[i] = 1 << 30
		}
	}
	// One out of the door: the room not seen from there.
	out := door.Add(door.Sub(g.entry(room, door)))
	g.Player = out
	if !g.Level.At(out).Walkable() || g.Level.RoomAt(out) >= 0 || g.Visible(m.Pos) {
		t.Skip("no corridor out of the door, or the enemy seen from it")
	}
	b.begin()
	if a, args := b.rest(g); a != "wait" {
		t.Errorf("back into the room: %s %v", a, args)
	}
	b.deciding = false
}

// TestBotStaysPulledBack: a bot that flees and is back on the same tile,
// pulledBackMax times in a row (a frog pulled it back), stops fleeing a
// while: it did so 860 times in a monster house, till the wind.
func TestBotStaysPulledBack(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	b := NewBot(BotCareful, 1)
	for range pulledBackMax {
		b.fled(g)
		g.Turn++
	}
	if g.Turn >= b.noFleeTill {
		t.Errorf("still fleeing: till %d, turn %d", b.noFleeTill, g.Turn)
	}
	// Fleeing from elsewhere is no pull back.
	b = NewBot(BotCareful, 1)
	for i := range pulledBackMax {
		g.Player = Point{r.X + i%2, r.Y}
		b.fled(g)
	}
	if b.noFleeTill > g.Turn {
		t.Error("stopped fleeing, not pulled back")
	}
}

// TestBotNoRestFromDoorway: a careful bot hurt, in the doorway of a room
// where an enemy is seen, does not walk into that room to rest for a
// while (it went from the doorway to the corridor and back, again and
// again).
func TestBotNoRestFromDoorway(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	room := g.Level.RoomAt(Point{r.X, r.Y})
	doors := g.doors(room)
	if len(doors) == 0 {
		t.Skip("no door")
	}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = doors[0]
	if g.Level.RoomAt(g.Player) >= 0 || g.Level.EnteredRoom(g.Player) != room {
		t.Skip("the door is in the room")
	}
	m := place(g, kind("nezumi1"), Point{r.X + r.W - 1, r.Y + r.H - 1})
	m.Dozing = true
	g.HP = g.MaxHP / 2
	b := NewBot(BotCareful, 1)
	if !g.Visible(m.Pos) {
		t.Skip("the enemy is not seen")
	}
	if a, _ := b.rest(g); a != "" {
		t.Errorf("rests with an enemy in sight: %s", a)
	}
	if b.noRest[room] <= g.Turn {
		t.Errorf("the room is not left out: %v", b.noRest)
	}
}

// TestRestToFull: the careful bot that began resting rests on to full
// HP, past 70%, as the player of issue #6 did; an enemy in sight stops
// it, and it does not begin again above 70%.
func TestRestToFull(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X + 2, r.Y + 2}
	b := NewBot(BotCareful, 0)
	g.HP = g.MaxHP / 2
	if action, _ := b.rest(g); action == "" || !b.resting {
		t.Fatalf("hurt: %q, resting %v", action, b.resting)
	}
	g.HP = g.MaxHP * 8 / 10
	if action, _ := b.rest(g); action == "" {
		t.Error("stopped at 80%")
	}
	m := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	if action, _ := b.rest(g); action != "" || b.resting {
		t.Errorf("an enemy in sight: %q, resting %v", action, b.resting)
	}
	g.Monsters = slices.DeleteFunc(g.Monsters, func(o *Monster) bool { return o == m })
	if action, _ := b.rest(g); action != "" {
		t.Errorf("began again at 80%%: %q", action)
	}
}

// TestRestHungry: below half its HP the bot rests with 15% to 40% of
// fullness if it carries food, not without food, nor at half or more.
func TestRestHungry(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X + 2, r.Y + 2}
	b := NewBot(BotCareful, 0)
	g.Fullness = g.Dungeon.Rules.Fullness * 30 / 100
	g.HP = g.MaxHP / 3
	if b.canRest(g) {
		t.Error("rests hungry with no food")
	}
	g.Inventory = append(g.Inventory, &Item{Def: g.Dungeon.Item("onigiri")})
	if !b.canRest(g) {
		t.Error("does not rest hurt and hungry with food")
	}
	g.HP = g.MaxHP * 6 / 10
	if b.canRest(g) {
		t.Error("rests hungry at 60% HP")
	}
	g.HP = g.MaxHP / 3
	g.Fullness = g.Dungeon.Rules.Fullness * 10 / 100
	if b.canRest(g) {
		t.Error("rests at 10% fullness")
	}
}
