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
