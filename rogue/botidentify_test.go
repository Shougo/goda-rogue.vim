package rogue

import (
	"slices"
	"testing"
)

// forget makes the kinds of the category c unknown.
func forget(g *Game, c Category) {
	for _, def := range g.Dungeon.Items {
		if def.Category == c {
			delete(g.identified, def.ID)
		}
	}
}

// TestBotPriceIdentify: in a shop, the bot learns what an unknown item
// may be by its price; a price of one kind tells it.
func TestBotPriceIdentify(t *testing.T) {
	g := shopGame(t, "yorozu")
	forget(g, CategoryGrass)
	b := NewBot(BotCareful, 1)
	herb := carry(g, "yakusou", 0)
	if !b.unsure(g, herb) || b.known(g, herb, EffectHeal) {
		t.Fatal("known before the shop")
	}
	r := g.shopRoom()
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	b.Next(g)
	if b.unsure(g, herb) || !b.known(g, herb, EffectHeal) {
		t.Errorf("not known by its price: %v", b.mayBe(g, herb))
	}
	// A price of several kinds narrows them.
	eye := carry(g, "megusuri", 0)
	b.Next(g)
	for _, def := range b.mayBe(g, eye) {
		if def.Price != eye.Def.Price {
			t.Errorf("%s may be %s", eye.Def.Name, def.Name)
		}
	}
}

// TestBotEarlyIdentify: without ReadAnywhere and DrinkAt, on the first
// floors the bot tries an unknown grass at 70% of its HP, deeper only at
// full HP; it reads an unknown scroll on the stairs only, on every floor
// (2026-11-28). With them (NewBot), deep and off the stairs too.
func TestBotEarlyIdentify(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	forget(g, CategoryGrass)
	forget(g, CategoryScroll)
	b := NewBot(BotCareful, 1)
	g.Inventory = nil
	carry(g, "konran", 0)
	carry(g, "akari", 0)
	g.MaxHP, g.HP = 100, 80
	g.Depth = g.Dungeon.Floors
	if a, _ := b.identify(g); a != "inventory" {
		t.Errorf("NewBot, deep, 80%%, off the stairs: %s %+v", a, b.plan)
	}
	b.ReadAnywhere, b.DrinkAt = false, 0
	g.Inventory = nil
	grass := carry(g, "konran", 0)
	g.MaxHP, g.HP = 100, 80
	g.Depth = 2
	if a, _ := b.identify(g); a != "inventory" || b.plan[0].item != grass {
		t.Errorf("early, 80%%: %s %+v", a, b.plan)
	}
	g.Depth = g.Dungeon.Floors
	if a, _ := b.identify(g); a != "" {
		t.Errorf("deep, 80%%: %s %+v", a, b.plan)
	}
	g.Inventory = nil
	sc := carry(g, "akari", 0)
	g.Depth = 2
	if a, _ := b.identify(g); a != "" {
		t.Errorf("early scroll off the stairs: %s %+v", a, b.plan)
	}
	g.Stairs = g.Player
	if a, _ := b.identify(g); a != "inventory" || b.plan[0].item != sc {
		t.Errorf("early scroll on the stairs: %s %+v", a, b.plan)
	}
	g.Stairs = Point{-1, -1}
	g.Depth = g.Dungeon.Floors
	if a, _ := b.identify(g); a != "" {
		t.Errorf("deep scroll off the stairs: %s %+v", a, b.plan)
	}
}

// TestBotUnsureLast: in danger, the bot uses an item it does not know
// only when nothing it knows helps.
func TestBotUnsureLast(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	forget(g, CategoryGrass)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("nezumi2"), Point{r.X + 2, r.Y + 1})
	m.HP, m.MaxHP = 999, 999
	g.Inventory = nil
	g.HP = 2
	grass := carry(g, "yakusou", 0)
	staff := carry(g, "fukitobashi", 0)
	staff.Charges = 3
	if a, _ := b.Next(g); a == "inventory" && b.plan[0].item == grass {
		t.Errorf("the unknown grass before the staff: %+v", b.plan)
	}
	g.Inventory = []*Item{grass}
	b.plan = nil
	// (By the reckoning; the look-ahead tries none it is unsure of.)
	b.LookAhead = false
	if a, _ := b.Next(g); a != "inventory" || b.plan[0].item != grass {
		t.Errorf("the unknown grass alone: %s %+v", a, b.plan)
	}
}

// TestBotToShop: with an unknown item whose price it has not seen, the
// bot walks into a shop it has seen; then it goes on.
func TestBotToShop(t *testing.T) {
	g := shopGame(t, "yorozu")
	forget(g, CategoryGrass)
	b := NewBot(BotCareful, 1)
	r := g.shopRoom()
	carry(g, "yakusou", 0)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	// Out of the shop, not far off (TestBotToShopFar).
	near := false
	for i := range g.Level.Tiles {
		p := Point{i % g.Level.W, i / g.Level.W}
		if !g.Level.At(p).Walkable() || g.inShop(p) || g.MonsterAt(p) != nil {
			continue
		}
		g.Player = p
		b.begin()
		_, n, ok := b.route(g, func(p Point) bool { return g.inShop(p) })
		b.deciding = false
		if ok && n <= 2*b.reach(g) {
			near = true
			break
		}
	}
	if !near {
		t.Fatal("no tile near the shop")
	}
	if a, _ := b.toShop(g); a == "" {
		t.Fatal("not to the shop")
	}
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	b.Next(g)
	if a, _ := b.toShop(g); a != "" {
		t.Errorf("to the shop again: %s", a)
	}
}

// TestBotToShopFar: the bot walks to no shop far off, the stairs seen or
// not (a bot walked across the floor to a shop and back to the items
// there, again and again, till the wind).
func TestBotToShopFar(t *testing.T) {
	g := shopGame(t, "yorozu")
	forget(g, CategoryGrass)
	b := NewBot(BotCareful, 1)
	carry(g, "yakusou", 0)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Stairs = Point{-1, -1}
	shop := func(p Point) bool { return g.inShop(p) }
	for i := range g.Level.Tiles {
		p := Point{i % g.Level.W, i / g.Level.W}
		if !g.Level.At(p).Walkable() || g.MonsterAt(p) != nil {
			continue
		}
		g.Player = p
		b.begin()
		_, n, ok := b.route(g, shop)
		if !ok || n <= 2*b.reach(g) {
			continue
		}
		b.deciding = false
		if a, args := b.toShop(g); a != "" {
			t.Errorf("from %v, %d steps off: %s %v", p, n, a, args)
		}
		return
	}
	t.Skip("no tile far from the shop")
}

// TestBotProbesStaff: with no danger, the bot waves a staff it does not
// know at an enemy on one of its lines, two tiles away or more, to learn
// it; each staff once; not in danger, nor next to the enemy, nor playing
// the way of the unknown (Bot.Unknown).
func TestBotProbesStaff(t *testing.T) {
	setup := func() (*Game, *Bot, *Item, *Monster) {
		g, r := roomGame(t, 8, 3)
		g.Player = Point{r.X, r.Y + 1}
		g.Facing = "up"
		forget(g, CategoryStaff)
		s := carry(g, "donsoku", 0)
		s.Known, s.Charges = false, 3
		m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
		return g, NewBot(BotCareful, 1), s, m
	}

	g, b, s, _ := setup()
	if a, args := b.probeStaff(g); a != "turn" || len(args) != 1 || args[0] != "right" {
		t.Fatalf("got %s %v, want to turn right", a, args)
	}
	g.Facing = "right"
	if a, _ := b.probeStaff(g); a != "inventory" || len(b.plan) != 2 || b.plan[0].item != s || b.plan[1].label != commandWave {
		t.Fatalf("got %s, plan %+v", a, b.plan)
	}
	b.plan = nil
	if a, _ := b.probeStaff(g); a != "" {
		t.Errorf("waved the same staff again: %s", a)
	}

	g, b, _, m := setup()
	m.Pos = g.Player.Add(Point{1, 0})
	if a, _ := b.probeStaff(g); a != "" {
		t.Errorf("waved at the enemy next to it: %s", a)
	}

	g, b, _, m = setup()
	m.Def, m.Attack, m.HP, m.MaxHP = kind("ryu2"), 99, 999, 999
	g.HP = 5
	if a, _ := b.probeStaff(g); a != "" {
		t.Errorf("waved in danger: %s", a)
	}

	g, b, _, _ = setup()
	b.Unknown = true
	if a, _ := b.probeStaff(g); a != "" {
		t.Errorf("waved playing the way of the unknown: %s", a)
	}
}

// TestBotKeepsOffKeeper: a bot that may blow up (a bracelet of 爆発 it
// cannot take off) does not walk into a shop to see prices, nor rest next
// to a shopkeeper (it steps out first), nor walks by one, but on a floor
// where it has nothing else to do (passBy).
func TestBotKeepsOffKeeper(t *testing.T) {
	g := shopGame(t, "yorozu")
	forget(g, CategoryGrass)
	carry(g, "yakusou", 0)
	bracelet := carry(g, "bakuhatsu", 0)
	bracelet.Equipped, bracelet.Cursed = true, true
	// (It does not blow up in the test.)
	def := *bracelet.Def
	def.Strength = 0
	bracelet.Def = &def
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 1)
	if !b.blasting(g) {
		t.Fatal("not blasting")
	}
	if a, _ := b.toShop(g); a != "" {
		t.Errorf("to the shop: %s", a)
	}
	k := g.Shop.Keepers[0]
	zone := keeperZone(g)
	var next Point
	found := false
	for _, d := range around {
		p := k.Pos.Add(d)
		if g.Level.At(p).Walkable() && g.MonsterAt(p) == nil {
			next, found = p, true
			break
		}
	}
	if !found {
		t.Skip("no tile next to the shopkeeper")
	}
	g.Player = next
	g.HP = g.MaxHP / 2
	for range 3 {
		a, args := b.Next(g)
		if a == "wait" {
			break
		}
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if zone[g.Player] {
		t.Errorf("rests next to the shopkeeper, at %v [%s]", g.Player, b.rule)
	}
	// From afar: not by the shopkeeper; but where it must pass by.
	g.Player = Point{-1, -1}
	for i := range g.Level.Tiles {
		p := Point{i % g.Level.W, i / g.Level.W}
		if g.Level.At(p).Walkable() && !zone[p] && g.MonsterAt(p) == nil {
			g.Player = p
			break
		}
	}
	b.begin()
	if b.passable(g, next) {
		t.Error("walks by the shopkeeper")
	}
	b.begin()
	b.passBy = g.Level
	if !b.passable(g, next) {
		t.Error("does not pass by where it must")
	}
	b.deciding = false
}

// TestBotProbesNoWallAcross: a staff that may be one of 壁作り is not
// waved where a wall in front would cut the player off: in a corridor,
// at an enemy along it; it is in a room.
func TestBotProbesNoWallAcross(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	forget(g, CategoryStaff)
	s := carry(g, "kabezue", 0)
	s.Known, s.Charges = false, 3
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X, r.Y + 1}
	g.Facing = "right"
	place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	b := NewBot(BotCareful, 1)
	b.begin()
	if a, _ := b.probeStaff(g); a != "inventory" {
		t.Fatalf("not in a room: %q", a)
	}
	b.deciding = false
	// A wall across the room but for the tile in front of the player:
	// a wall there would cut it off from the rest. (Its own column and
	// the one on its left walled too, for no doorway on the left of the
	// room to lead round.)
	b = NewBot(BotCareful, 1)
	for y := r.Y - 1; y <= r.Y+r.H; y++ {
		g.Level.set(Point{r.X - 1, y}, TileRock)
		if y != r.Y+1 {
			g.Level.set(Point{r.X, y}, TileRock)
			g.Level.set(Point{r.X + 1, y}, TileRock)
		}
	}
	b.begin()
	if a, _ := b.probeStaff(g); a != "" {
		t.Errorf("waved across the way: %q", a)
	}
	b.deciding = false
}

// TestBotReturnsGoods: a bot in a shop with goods not paid for puts them
// down there, on a tile with no item (it walks to one first); the
// shopkeepers then let it out.
func TestBotReturnsGoods(t *testing.T) {
	g := shopGame(t, "yorozu")
	r := g.shopRoom()
	var goods []*Item
	for _, it := range g.Items {
		if it.ForSale {
			goods = append(goods, it)
		}
	}
	if len(goods) == 0 {
		t.Skip("no goods")
	}
	// On goods: it stands on an item, and carries another.
	it := goods[0]
	g.Player = it.Pos
	carried := carry(g, "yakusou", 0)
	carried.ForSale = true
	// (No gold to pay with: it puts them back.)
	g.Gold = 0
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return it.Def.Category == CategoryMoney })
	if g.debt() == 0 || !g.inShop(g.Player) {
		t.Fatalf("debt %d, in shop %v", g.debt(), g.inShop(g.Player))
	}
	b := NewBot(BotCareful, 1)
	for range 2 * (r.W + r.H) {
		if g.debt() == 0 {
			break
		}
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if g.debt() != 0 || slices.Contains(g.Inventory, carried) || !carried.ForSale {
		t.Errorf("debt %d, carried %v, for sale %v", g.debt(), slices.Contains(g.Inventory, carried), carried.ForSale)
	}
}

// TestBotBuys: a bot with gold in a shop picks up the goods worth most to
// it that it can pay for, and pays; with no gold, it buys nothing.
func TestBotBuys(t *testing.T) {
	for _, gold := range []int{0, 100000} {
		g := shopGame(t, "yorozu")
		for i := range g.Seen {
			g.Seen[i] = true
		}
		g.Gold = gold
		// (No gold on the floor to pick up.)
		g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return it.Def.Category == CategoryMoney })
		g.HP, g.MaxHP = 999, 999
		// In the shop: across the floor, with the stairs seen, the bot
		// does not walk to it (buy).
		r := g.shopRoom()
		for y := r.Y; y < r.Y+r.H && !g.inShop(g.Player); y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if p := (Point{x, y}); g.inShop(p) && g.MonsterAt(p) == nil && !keepersSpot(g, p) {
					g.Player = p
					break
				}
			}
		}
		b := NewBot(BotCareful, 1)
		before := len(g.Inventory)
		bought := 0
		for range 200 {
			// (Gone down, as a bot with no gold may: it bought
			// nothing here, and may find gold below.)
			if g.Depth != 1 {
				break
			}
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
			if b.rule == "代金を払う" && g.Prompt == nil && g.debt() == 0 {
				bought = len(g.Inventory) - before
				break
			}
		}
		switch {
		case gold == 0 && (g.debt() != 0 || bought > 0):
			t.Errorf("with no gold: gold %d, debt %d, bought %d", g.Gold, g.debt(), bought)
		case gold > 0 && (bought == 0 || g.Gold >= gold || g.debt() != 0):
			t.Errorf("gold %d of %d, debt %d, bought %d [%s]", g.Gold, gold, g.debt(), bought, b.rule)
		}
	}
}

// TestBotMakesWayForKeeper: a bot owing nothing, next to a shopkeeper away
// from its place, steps away for it to pass; it tries no unknown grass in
// sight of a calm shopkeeper (a grass of fire angered one).
func TestBotMakesWayForKeeper(t *testing.T) {
	g := shopGame(t, "yorozu")
	for i := range g.Seen {
		g.Seen[i] = true
	}
	k := g.Shop.Keepers[0]
	k.Pos = k.door
	for _, d := range around {
		p := k.Pos.Add(d)
		if g.Level.At(p).Walkable() && g.MonsterAt(p) == nil && p != k.home && g.inShop(p) {
			g.Player = p
			break
		}
	}
	if chebyshev(g.Player, k.Pos) != 1 {
		t.Skip("no tile next to the door")
	}
	b := NewBot(BotCareful, 1)
	b.begin()
	a, args := b.makeWay(g)
	b.deciding = false
	if a == "" {
		t.Fatal("no way made")
	}
	if p := g.Player.Add(Directions[args[0]]); p == k.home {
		t.Errorf("onto the place of the shopkeeper: %v", p)
	}
	// An unknown grass, the shopkeeper in sight: not drunk.
	forget(g, CategoryGrass)
	carry(g, "yakusou", 0)
	g.HP = g.MaxHP
	b.begin()
	if a, _ := b.identify(g); a != "" {
		t.Errorf("tried in sight of the shopkeeper: %s", a)
	}
	b.deciding = false
}

// TestBotBuysNoPickup: on a floor of 手ぶら (nothing picked up) the bot
// does not walk onto the goods to buy (one stepped on and off them 434
// times, 2026-12-16).
func TestBotBuysNoPickup(t *testing.T) {
	g := shopGame(t, "yorozu")
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Gold = 100000
	g.HP, g.MaxHP = 999, 999
	r := g.shopRoom()
	for y := r.Y; y < r.Y+r.H && !g.inShop(g.Player); y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if p := (Point{x, y}); g.inShop(p) && g.MonsterAt(p) == nil && !keepersSpot(g, p) {
				if _, ok := g.ItemAt(p); ok {
					continue
				}
				g.Player = p
				break
			}
		}
	}
	b := NewBot(BotCareful, 1)
	if a, _ := b.buy(g); a == "" {
		t.Fatal("does not buy at all")
	}
	g.NoPickup = true
	if a, args := b.buy(g); a != "" {
		t.Errorf("buys with nothing to pick up: %s %v", a, args)
	}
}
