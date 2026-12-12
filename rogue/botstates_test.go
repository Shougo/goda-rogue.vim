package rogue

import "testing"

// TestBotAfflicters: the enemies that may bring a state now are those
// awake next to the player, or seeing it with the reach to.
func TestBotAfflicters(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	b := NewBot(BotCareful, 1)
	for _, c := range []struct {
		name   string
		id     string
		dx     int
		asleep int
		want   bool
	}{
		{"an owl next to it", "fukurou1", 1, 0, true},
		{"an owl two tiles off", "fukurou1", 2, 0, false},
		{"an owl of reach 3, seeing it 3 tiles off", "fukurou3", 3, 0, true},
		{"an owl of reach 3, seeing it 4 tiles off", "fukurou3", 4, 0, false},
		{"an owl of sight, seeing it 4 tiles off", "fukurou4", 4, 0, true},
		{"an owl asleep next to it", "fukurou1", 1, 5, false},
		{"a rat next to it", "nezumi1", 1, 0, false},
	} {
		g.Monsters = nil
		m := place(g, kind(c.id), Point{g.Player.X + c.dx, g.Player.Y})
		m.Asleep = c.asleep
		if got := b.afflicters(g); (len(got) == 1 && got[0] == m) != c.want || len(got) > 1 {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// TestBotStopper: the cheapest item the bot knows to stop an enemy that
// brings a state: a scroll read next to it, a grass thrown or a staff
// waved along a line.
func TestBotStopper(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("fukurou1"), Point{g.Player.X + 3, g.Player.Y})
	b := NewBot(BotCareful, 1)
	stop := func() (string, *Item) {
		a, ok := b.stopper(g, m)
		if !ok {
			return "", nil
		}
		if a.target != m {
			t.Errorf("at %v", a.target)
		}
		return a.command, a.item
	}

	if c, _ := stop(); c != "" {
		t.Errorf("with nothing: %q", c)
	}
	// Not a grass that stops nothing.
	carry(g, "megusuri", 0)
	if c, _ := stop(); c != "" {
		t.Errorf("with a grass of eye drops: %q", c)
	}
	// A scroll: read next to it only.
	scroll := carry(g, "bakusui", 0)
	if c, _ := stop(); c != "" {
		t.Errorf("a scroll from afar: %q", c)
	}
	m.Pos = Point{g.Player.X + 1, g.Player.Y}
	if c, it := stop(); c != commandRead || it != scroll {
		t.Errorf("a scroll next to it: %q %v", c, it)
	}
	g.Inventory = nil
	m.Pos = Point{g.Player.X + 3, g.Player.Y}
	// A staff known empty: not waved.
	staff := carry(g, "suiminzue", 0)
	if c, _ := stop(); c != "" {
		t.Errorf("an empty staff: %q", c)
	}
	staff.Charges = 3
	if c, it := stop(); c != commandWave || it != staff {
		t.Errorf("a staff: %q %v", c, it)
	}
	// A grass too: the cheaper of the two.
	grass := carry(g, "suimin", 0)
	want, wantCommand := staff, commandWave
	if b.worth(g, grass, false) < b.worth(g, staff, false) {
		want, wantCommand = grass, commandThrow
	}
	if c, it := stop(); c != wantCommand || it != want {
		t.Errorf("a staff and a grass: %q %v, want %q %v", c, it, wantCommand, want)
	}
	// Off the line: neither.
	m.Pos = Point{g.Player.X + 3, g.Player.Y + 1}
	if c, _ := stop(); c != "" {
		t.Errorf("off the line: %q", c)
	}
}

// TestBotAfflicted: the rule of the states. Low on HP, an item at an
// enemy that brings one; confused or blind with no enemy next to it, it
// waits; blind, it drinks a grass of eye drops, and hit from out of sight
// it flees.
func TestBotAfflicted(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player, g.Facing = Point{r.X + 1, r.Y + 1}, "right"
	b := NewBot(BotCareful, 1)
	// Its action, not hit since the last.
	act := func() (string, []string) {
		b.plan = nil
		b.lastHP = g.HP
		return b.afflicted(g)
	}
	// The item and the command it plans.
	planned := func(it *Item, command string) bool {
		return len(b.plan) == 2 && b.plan[0].item == it && b.plan[1].label == command
	}

	// An owl next to it: fought as any enemy, with half the HP or more.
	place(g, kind("fukurou1"), Point{g.Player.X + 1, g.Player.Y})
	staff := carry(g, "suiminzue", 0)
	staff.Charges = 3
	if a, _ := act(); a != "" {
		t.Errorf("full HP: %q", a)
	}
	g.HP = g.MaxHP/2 - 1
	if a, _ := act(); a != "inventory" || !planned(staff, commandWave) {
		t.Errorf("low HP: %q %+v", a, b.plan)
	}
	// Facing away: it turns first.
	g.Facing = "left"
	if a, args := act(); a != "turn" || len(args) != 1 || args[0] != "right" {
		t.Errorf("facing away: %q %v", a, args)
	}
	g.Facing = "right"
	g.Monsters = nil
	g.Inventory = nil
	g.HP = g.MaxHP

	// Confused: it waits with no enemy next to it, not with one.
	g.Confused = 3
	if a, _ := act(); a != "wait" {
		t.Errorf("confused alone: %q", a)
	}
	place(g, kind("nezumi1"), Point{g.Player.X + 1, g.Player.Y})
	if a, _ := act(); a == "wait" {
		t.Error("confused next to a rat: waits")
	}
	g.Confused = 0
	g.Monsters = nil

	// Blind: a grass of eye drops, unless its mouth is sealed.
	g.Blind = 3
	drops := carry(g, "megusuri", 0)
	if a, _ := act(); a != "inventory" || !planned(drops, commandDrink) {
		t.Errorf("blind with eye drops: %q %+v", a, b.plan)
	}
	g.Sealed = true
	if a, _ := act(); a != "wait" {
		t.Errorf("blind and sealed: %q", a)
	}
	g.Sealed = false
	g.Inventory = nil
	if a, _ := act(); a != "wait" {
		t.Errorf("blind: %q", a)
	}

	// Hit from out of sight: a grass of warp, or the stairs it saw.
	hit := func() (string, []string) {
		b.plan = nil
		b.lastHP = g.HP + 1
		return b.afflicted(g)
	}
	warp := carry(g, "takatobi", 0)
	if a, _ := hit(); a != "inventory" || !planned(warp, commandDrink) {
		t.Errorf("hit, with a grass of warp: %q %+v", a, b.plan)
	}
	g.Inventory = nil
	if a, _ := hit(); a != "wait" {
		t.Errorf("hit, no stairs seen: %q", a)
	}
	g.Stairs = Point{g.Player.X + 3, g.Player.Y}
	g.markSeen(g.Stairs)
	if a, args := hit(); a != "move" || len(args) != 1 || args[0] != "right" {
		t.Errorf("hit, the stairs seen: %q %v", a, args)
	}
	g.Player = g.Stairs
	if a, _ := hit(); a != "stairs" {
		t.Errorf("hit, on the stairs: %q", a)
	}
}
