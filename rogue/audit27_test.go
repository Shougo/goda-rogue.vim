package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// What the audit of the code changed from 2026-12-24 to 2027-01-01 found,
// most of it by random actions, each scene written as a state file and
// read again.

// reload reads the scene of g written as a state file into another run.
func reload(t *testing.T, g *Game) *Game {
	t.Helper()
	text := g.DumpState()
	h := NewGame(g.Dungeon, "another")
	h.DebugMode = true
	// (What another game left does not show.)
	h.Hasted, h.Rage, h.PowerUp, h.hunger, h.slept = 5, 5, 5, 7, true
	if err := h.Do("debug", []string{debugState, text}); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if got := h.DumpState(); withoutTurn(got) != withoutTurn(text) {
		t.Errorf("written again:\n%s\nwas:\n%s", got, text)
	}
	return h
}

// withoutTurn is the state text without its first line, that tells the turn.
func withoutTurn(text string) string {
	_, rest, _ := strings.Cut(text, "\n")
	return rest
}

// loadGame is a run of the dungeon id, in the debug mode.
func loadGame(t *testing.T, id string) *Game {
	t.Helper()
	d, err := LoadBuiltin(id)
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d, "audit27")
	g.DebugMode = true
	return g
}

// TestStateNothingCarried: a scene with nothing carried is read so, not
// with the first gear of the dungeon.
func TestStateNothingCarried(t *testing.T) {
	g := loadGame(t, "forget")
	if len(g.Inventory) == 0 {
		t.Fatal("no first gear")
	}
	g.Inventory = nil
	if h := reload(t, g); len(h.Inventory) != 0 {
		t.Errorf("carries %d", len(h.Inventory))
	}
}

// TestStateInRock: the player in the rock, a bracelet of 壁抜け taken off
// there; a state by hand still may not put it there by mistake.
func TestStateInRock(t *testing.T) {
	g := loadGame(t, "cave")
	p := Point{1, 1}
	for g.Level.At(p) != TileRock {
		p.X++
	}
	g.Player = p
	if h := reload(t, g); h.Player != p {
		t.Errorf("at %v, not %v", h.Player, p)
	}
	text := strings.Replace(g.DumpState(), " "+stateInRock, "", 1)
	if err := g.Do("debug", []string{debugState, text}); err == nil {
		t.Error("in the rock with no word of it")
	}
}

// TestStateRooms: what the player sees is the same in a scene read again,
// with water all around the rooms (水路全体), a room in another, and in a
// maze.
func TestStateRooms(t *testing.T) {
	flooded := loadGame(t, "cave")
	flooded.Level.floodAll()
	nested := loadGame(t, "cave")
	l := &Level{W: MapWidth, H: MapHeight, Tiles: make([]Tile, MapWidth*MapHeight)}
	inner := Room{X: 20, Y: 10, W: 5, H: 5}
	outer := Room{X: 1, Y: 1, W: MapWidth - 2, H: MapHeight - 2}
	for y := range l.H {
		for x := range l.W {
			p := Point{x, y}
			wall := Room{X: inner.X - 1, Y: inner.Y - 1, W: inner.W + 2, H: inner.H + 2}.Contains(p) && !inner.Contains(p)
			if outer.Contains(p) && !wall {
				l.set(p, TileRoom)
			}
		}
	}
	l.Rooms = []Room{inner, outer}
	nested.Level, nested.Player, nested.Stairs = l, Point{22, 12}, Point{2, 2}
	nested.Monsters, nested.Items, nested.Traps, nested.footprints = nil, nil, nil, nil
	maze := loadGame(t, "cave")
	maze.Level = GenerateMaze(maze.rng)
	maze.Player = Point{-1, -1}
	maze.Monsters, maze.Items, maze.Traps, maze.footprints = nil, nil, nil, nil
	maze.Player, _ = maze.freeFloor(Point{10, 10})
	maze.Stairs = maze.Player
	for name, g := range map[string]*Game{"flooded": flooded, "nested": nested, "maze": maze} {
		g.House, g.Shop = -1, nil
		h := reload(t, g)
		if h.Level.Maze != g.Level.Maze {
			t.Errorf("%s: maze %v", name, h.Level.Maze)
		}
		for i := range g.Level.Tiles {
			p := Point{i % g.Level.W, i / g.Level.W}
			if g.Visible(p) != h.Visible(p) {
				t.Errorf("%s: %v visible %v, was %v", name, p, h.Visible(p), g.Visible(p))
				break
			}
		}
	}
	for _, bad := range []string{"1,1,0,3", "1,1,99,3", "-1,1,3,3", "x"} {
		if err := maze.Do("debug", []string{debugState, "部屋\t" + bad + "\n地形\n...\n"}); err == nil {
			t.Errorf("部屋 %s: no error", bad)
		}
	}
}

// TestCloneAnswers: a copy of a game that asks goes on as the game: the
// things looked at, the kinds of the floor, and a scroll of 白紙, its own.
func TestCloneAnswers(t *testing.T) {
	g := loadGame(t, "cave")
	for _, action := range []string{"look", "monsters"} {
		if action == "look" {
			g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("yakusou"), Pos: g.Player})
		}
		if err := g.Do(action, nil); err != nil || g.Prompt == nil {
			t.Fatalf("%s: %v, prompt %v", action, err, g.Prompt)
		}
		c := g.Clone()
		for _, x := range []*Game{g, c} {
			if err := x.Do("choose", []string{"0"}); err != nil {
				t.Fatal(err)
			}
		}
		if g.Message != c.Message {
			t.Errorf("%s: %q, the copy %q", action, g.Message, c.Message)
		}
		g.Prompt = nil
	}
	blank := &Item{Def: g.Dungeon.Item("hakushi")}
	g.Inventory = []*Item{blank}
	g.identified["akari"] = true
	g.askBlank(blank)
	if g.Prompt == nil {
		t.Fatal(g.Message)
	}
	c := g.Clone()
	if err := c.Do("name", []string{g.Prompt.Complete[0]}); err != nil {
		t.Fatal(err)
	}
	if blank.Def.Effect != EffectBlank || len(c.Inventory) != 0 {
		t.Errorf("the scroll of the game is %s, the copy has %d", blank.Def.Name, len(c.Inventory))
	}
}

// TestSellToAngryKeeper: a shopkeeper that asked to buy, and was robbed as
// the monsters acted after (the player sent out of the shop with goods),
// does not buy.
func TestSellToAngryKeeper(t *testing.T) {
	g := shopGame(t, "yorozu")
	sword := &Item{Def: g.Dungeon.Item("katana"), Pos: g.Player}
	g.Items = append(g.Items, sword)
	g.offer(sword)
	if g.Prompt == nil {
		t.Fatal(g.Message)
	}
	g.steal()
	if g.Prompt != nil {
		t.Errorf("still asks: %s", g.Prompt.Title)
	}
	g.selling = sword
	g.sell()
	if g.Gold != 0 || sword.ForSale {
		t.Errorf("sold for %dG", g.Gold)
	}
}

// TestBornKnown: where every item is known from the first, so is what
// something turned into, and an arrow shot.
func TestBornKnown(t *testing.T) {
	g := loadGame(t, "gogo")
	if !g.Dungeon.Rules.AllKnown {
		t.Fatal("not all known")
	}
	g.Inventory = nil
	for _, id := range []string{"onigiri", "tetsuya"} {
		def := g.Dungeon.Item(id)
		g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Known: true, Count: def.Charges[0]})
	}
	g.rotOnigiri(1)
	g.land(g.arrowOf(g.Dungeon.Item("tetsuya")), g.Player)
	for _, it := range slices.Concat(g.Inventory, g.Items) {
		if !it.Known {
			t.Errorf("%s is not known", it.Def.Name)
		}
	}
	reload(t, g)
}

// TestChangedItemsSorted: what an item carried turns into goes to its place
// in the inventory.
func TestChangedItemsSorted(t *testing.T) {
	g := loadGame(t, "cave")
	g.Inventory = nil
	for _, id := range []string{"yakusou", "onigiri", "otogiri"} {
		def := g.Dungeon.Item(id)
		g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph})
	}
	g.sortInventory()
	g.toOnigiri(g.Inventory[0])
	got := slices.Clone(g.Inventory)
	g.sortInventory()
	if !slices.Equal(got, g.Inventory) {
		t.Error("out of order")
	}
}

// The color of a terminal is the nearest of all it has (termColor works it
// out from the cube and the grays apart).
func TestTermColorNearest(t *testing.T) {
	var colors [256][3]int
	for c := 16; c < 232; c++ {
		n := c - 16
		colors[c] = [3]int{cubeLevels[n/36], cubeLevels[n/6%6], cubeLevels[n%6]}
	}
	for c := 232; c < 256; c++ {
		v := 8 + 10*(c-232)
		colors[c] = [3]int{v, v, v}
	}
	for n := 0; n < 1<<24; n += 4099 {
		color := fmt.Sprintf("%06x", n)
		want := 16
		for c := 17; c < 256; c++ {
			if distance(colors[c], rgb(color)) < distance(colors[want], rgb(color)) {
				want = c
			}
		}
		if got := termColor(color); got != want {
			t.Errorf("termColor(%s) = %d, want %d", color, got, want)
		}
	}
}
