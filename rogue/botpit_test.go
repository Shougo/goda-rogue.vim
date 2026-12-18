package rogue

import "testing"

// TestFallDown: the careful bot that would leave, the stairs not found,
// steps on a pit it has found next to it, then on it on purpose; with
// no pit but a pot of 底抜け known, it breaks the pot at its feet and
// falls. Not with an enemy in sight, nor with HP low.
func TestFallDown(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.probePots = true
	b := NewBot(BotCareful, 0)
	pit := &Trap{Def: g.Dungeon.Trap("otoshiana"), Pos: Point{r.X + 1, r.Y + 1}, Found: true}
	if pit.Def == nil || pit.Def.Effect != TrapPit {
		t.Fatalf("trap %+v", pit.Def)
	}
	g.Traps = []*Trap{pit}
	if action, args := b.fallDown(g); action != "move" || len(args) != 1 || args[0] != "downright" {
		t.Fatalf("next to the pit: %s %v", action, args)
	}
	g.Player = pit.Pos
	if action, _ := b.fallDown(g); action != "foot" || len(b.plan) != 1 || b.plan[0].label != commandStep {
		t.Fatalf("on the pit: %s %+v", action, b.plan)
	}
	place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	if action, _ := b.fallDown(g); action != "" {
		t.Errorf("an enemy in sight: %s", action)
	}
	g.Monsters[0].Dozing = true
	if action, _ := b.fallDown(g); action != "foot" {
		t.Errorf("an enemy asleep in sight: %s", action)
	}
	g.Monsters = nil
	g.HP = g.MaxHP / 2
	if action, _ := b.fallDown(g); action != "" {
		t.Errorf("HP low: %s", action)
	}
	g.HP = g.MaxHP

	// No pit: a pot of 底抜け, broken at its feet (in a corner).
	g.Traps, g.Player = nil, Point{r.X, r.Y}
	pot := carry(g, "sokonuke", 0)
	g.identified[pot.Def.ID] = true
	dir, _, _ := pitFall(g)
	g.Facing = dir
	if action, _ := b.fallDown(g); action != "inventory" || len(b.plan) != 2 || b.plan[0].item != pot || b.plan[1].label != commandThrow {
		t.Fatalf("the pot: %s %+v", action, b.plan)
	}
	depth := g.Depth
	g.throwItem(pot)
	if g.Depth != depth+1 {
		t.Errorf("depth %d, was %d: %q", g.Depth, depth, g.Message)
	}
}

// TestQuickFloor: on the deep floors (QuickDown), the careful bot leaves
// once it sees the stairs, the floor not explored; not with an item it
// wants in reach, nor on the floors above.
func TestQuickFloor(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 0)
	g.Depth = g.Dungeon.Floors * quickDown / 100
	if b.quickFloor(g) {
		t.Errorf("%dF of %d: quick", g.Depth, g.Dungeon.Floors)
	}
	g.Depth++
	if !b.quickFloor(g) {
		t.Errorf("%dF of %d: not quick", g.Depth, g.Dungeon.Floors)
	}
	g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("yakusou"), Glyph: "草", Pos: Point{r.X + 2, r.Y + 1}})
	if b.quickFloor(g) {
		t.Error("an item it wants in reach: quick")
	}
	b.QuickDown = 0
	g.Items = nil
	if b.quickFloor(g) {
		t.Error("QuickDown 0: quick")
	}
}

// TestGoForFoe: the careful bot walks to the only enemy in sight, awake,
// that it would beat, three tiles off or more (GoFor); not to one asleep,
// nor with two in sight.
func TestGoForFoe(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X, r.Y + 2}
	b := NewBot(BotCareful, 0)
	b.GoFor = true
	m := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	m.Dozing = false
	if a, args := b.goForFoe(g); a != "move" || len(args) != 1 || args[0] != "right" {
		t.Fatalf("to it: %s %v", a, args)
	}
	m.Dozing = true
	if a, _ := b.goForFoe(g); a != "" {
		t.Errorf("asleep: %s", a)
	}
	m.Dozing = false
	o := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 4})
	o.Dozing = false
	if a, _ := b.goForFoe(g); a != "" {
		t.Errorf("two: %s", a)
	}
}

// TestHurryDown: with the mouth sealed and no food, or the wind near, the
// careful bot walks to no item and does not rest.
func TestHurryDown(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Inventory = nil
	b := NewBot(BotCareful, 0)
	item(g, "yakusou", Point{r.X + 5, r.Y + 3})
	if action, _ := b.pick(g); action == "" {
		t.Fatal("no walk to the grass")
	}
	b.plan = nil
	g.Sealed = true
	g.Fullness = 1
	if !b.sealedHungry(g) {
		t.Fatal("not sealed and hungry")
	}
	if action, _ := b.pick(g); action != "" || b.canRest(g) {
		t.Errorf("sealed and hungry: %s, rests %v", action, b.canRest(g))
	}
	g.Sealed = false
	g.Fullness = g.Dungeon.Rules.Fullness
	g.FloorTurns = g.Dungeon.Rules.WindTurns[0] - windSearch/2
	if action, _ := b.pick(g); action != "" || b.canRest(g) {
		t.Errorf("wind near: %s, rests %v", action, b.canRest(g))
	}
}

// TestUnexploredWater: a tile of water next to one not seen is not one
// to explore from; a floor is.
func TestUnexploredWater(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 0)
	water, floor := Point{r.X + 2, r.Y + 2}, Point{r.X + 5, r.Y + 2}
	g.Level.set(water, TileWater)
	for _, p := range []Point{water, floor} {
		i, _ := g.index(p.Add(Point{0, 1}))
		g.Seen[i] = false
	}
	if b.unexplored(g, water) || !b.unexplored(g, floor) {
		t.Errorf("water %v, floor %v", b.unexplored(g, water), b.unexplored(g, floor))
	}
}
