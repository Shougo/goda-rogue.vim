package rogue

import "testing"

// TestBotBridges: with a staff of 壁作り, the bot bridges the water to an
// island for an item it wants there, and picks it up.
func TestBotBridges(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Monsters = nil
	b := NewBot(BotCareful, 1)
	g.Inventory = nil
	staff := carry(g, "kabezue", 0)
	staff.Charges = 3
	g.identified[staff.Def.ID] = true
	g.Player = Point{r.X + 1, r.Y + 2}
	// A moat at r.X+4, the island beyond it.
	g.Level.Island = map[Point]bool{}
	for y := r.Y; y < r.Y+r.H; y++ {
		g.Level.set(Point{r.X + 4, y}, TileWater)
		for x := r.X + 5; x < r.X+r.W; x++ {
			g.Level.Island[Point{x, y}] = true
		}
	}
	grass := &Item{Def: g.Dungeon.Item("yakusou"), Glyph: "草", Pos: Point{r.X + 7, r.Y + 2}}
	g.Items = append(g.Items, grass)
	for range 40 {
		action, args := b.Next(g)
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		for _, it := range g.Inventory {
			if it == grass {
				if staff.Charges != 2 {
					t.Errorf("%d charges left", staff.Charges)
				}
				return
			}
		}
	}
	t.Fatalf("not picked up: at %v, last rule %s, %q", g.Player, b.rule, g.Message)
}

// TestFoesAwake: an enemy asleep, or rooted farther than a step, keeps
// the bot from no bridge nor pit; one awake, or rooted next to it, does.
func TestFoesAwake(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Monsters = nil
	g.Player = Point{r.X, r.Y + 2}
	tree := place(g, kind("ki2"), Point{r.X + 4, r.Y + 2})
	if !tree.still() || foesAwake(g) {
		t.Fatalf("a tree rooted afar: still %v, awake %v", tree.still(), foesAwake(g))
	}
	g.Player = Point{r.X + 3, r.Y + 2}
	if !foesAwake(g) {
		t.Error("a tree rooted next to the player")
	}
	g.Monsters = nil
	g.Player = Point{r.X, r.Y + 2}
	rat := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	if !foesAwake(g) {
		t.Error("a rat awake")
	}
	rat.Dozing = true
	if foesAwake(g) {
		t.Error("a rat asleep")
	}
}
