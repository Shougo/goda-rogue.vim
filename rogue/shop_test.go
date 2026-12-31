package rogue

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// shopGame starts a run whose floors all have a shop, the shop id.
func shopGame(t *testing.T, id string) *Game {
	t.Helper()
	d := *cave()
	d.FloorRows = append([]FloorCounts(nil), d.FloorRows...)
	for i := range d.FloorRows {
		d.FloorRows[i].Shop = 100
		d.FloorRows[i].BigRoom, d.FloorRows[i].Maze, d.FloorRows[i].House = 0, 0, 0
	}
	d.ShopRows = []FloorRow{{First: 1, Last: d.Floors, ID: id, Weight: 1}}
	d.Rules.SpawnTurns = 1 << 30
	for seed := range 100 {
		g := NewGame(&d, "shop"+string(rune('a'+seed%26))+string(rune('0'+seed/26)))
		if g.Shop != nil && len(g.Shop.Keepers) > 0 {
			for _, it := range d.Items {
				g.identified[it.ID] = true
			}
			g.Monsters = append([]*Monster(nil), g.Shop.Keepers...)
			g.Traps = nil
			return g
		}
	}
	t.Fatal("no shop")
	return nil
}

// shopRoom is the room of the shop.
func (g *Game) shopRoom() Room { return g.Level.Rooms[g.Shop.Room] }

func forSale(g *Game) []*Item {
	var items []*Item
	for _, it := range g.Items {
		if it.ForSale {
			items = append(items, it)
		}
	}
	return items
}

func TestOpenShop(t *testing.T) {
	g := shopGame(t, "kusa")
	r := g.shopRoom()
	goods := forSale(g)
	if len(goods) == 0 {
		t.Fatal("nothing for sale")
	}
	for _, it := range goods {
		if !r.Contains(it.Pos) || it.Def.Category != CategoryGrass {
			t.Errorf("%s at %v", it.Def.ID, it.Pos)
		}
		if !strings.HasSuffix(g.Label(it), " "+itoa(price(it))+"G") {
			t.Errorf("label %q", g.Label(it))
		}
	}
	for _, k := range g.Shop.Keepers {
		if !k.Keeper || k.hostile() || !r.Contains(k.Pos) {
			t.Errorf("shopkeeper at %v, hostile %v", k.Pos, k.hostile())
		}
		if s, group := g.glyph(k.Pos); g.IsSeen(k.Pos) && (s != "商" || !strings.HasPrefix(group, hlKeeper)) {
			t.Errorf("shopkeeper shows as %q %q", s, group)
		}
	}
}

func itoa(n int) string {
	s := ""
	for {
		s = string(rune('0'+n%10)) + s
		n /= 10
		if n == 0 {
			return s
		}
	}
}

// pickUpGoods puts the player on an item for sale, and picks it up.
func pickUpGoods(t *testing.T, g *Game) *Item {
	t.Helper()
	it := forSale(g)[0]
	g.Player = it.Pos
	if !g.pickUp(false) {
		t.Fatal("cannot pick up")
	}
	return it
}

// TestGoodsFromUnderfoot: walking onto goods does not pick them up, but
// tells their price; from under the player, the foot command does, and the
// pickup key. A dash from afar stops on them.
func TestGoodsFromUnderfoot(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y + 1}
	it := item(g, "yakusou", Point{r.X + 3, r.Y + 1})
	it.ForSale, g.Shop = true, &Shop{}
	do := func(action string, args ...string) {
		t.Helper()
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
	}
	do("dash", "right")
	if g.Player != it.Pos || len(g.Inventory) != 0 {
		t.Fatalf("dashed to %v with %v, the goods at %v", g.Player, g.Inventory, it.Pos)
	}
	do("move", "left")
	do("move", "right")
	if g.Player != it.Pos || len(g.Inventory) != 0 || g.debt() != 0 {
		t.Fatalf("walked to %v with %v, owing %d", g.Player, g.Inventory, g.debt())
	}
	if want := fmt.Sprintf("薬草が%dGで売られている。", g.buyPrice(it)); !strings.Contains(g.Message, want) {
		t.Errorf("message %q, want %q", g.Message, want)
	}
	do("foot")
	chooseLabel(t, g, commandPickUp)
	if !slices.Equal(g.Inventory, []*Item{it}) || g.debt() != g.buyPrice(it) {
		t.Fatalf("from the foot: %v, owing %d", g.Inventory, g.debt())
	}

	g.Inventory, g.Items = nil, []*Item{it}
	do("pickup")
	if !slices.Equal(g.Inventory, []*Item{it}) {
		t.Errorf("by the key: %v", g.Inventory)
	}

	// What is the shop's no more is picked up by walking again.
	g.Inventory, g.Items = nil, []*Item{it}
	g.closeShop()
	do("move", "left")
	do("move", "right")
	if !slices.Equal(g.Inventory, []*Item{it}) {
		t.Errorf("the shop closed: %v", g.Inventory)
	}
}

func TestBuy(t *testing.T) {
	g := shopGame(t, "yorozu")
	it := pickUpGoods(t, g)
	if !it.ForSale || g.debt() != price(it) || !strings.Contains(g.Message, "店主「") {
		t.Fatalf("for sale %v, debt %d, message %q", it.ForSale, g.debt(), g.Message)
	}
	// The shopkeeper goes to its door.
	k := g.Shop.Keepers[0]
	wait(t, g, 20)
	if k.Pos != k.door {
		t.Errorf("shopkeeper at %v, its door %v", k.Pos, k.door)
	}
	// Walking into it asks to pay.
	g.Gold = 0
	g.talkTo(k)
	if g.Prompt == nil || g.Prompt.kind != promptPay {
		t.Fatalf("prompt %+v", g.Prompt)
	}
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if g.Message != "お金が足りない。" || !it.ForSale {
		t.Errorf("message %q", g.Message)
	}
	g.Gold = price(it) + 5
	g.talkTo(k)
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if it.ForSale || g.Gold != 5 || !strings.Contains(g.Message, "まいどありがとうございます") {
		t.Errorf("for sale %v, gold %d, message %q", it.ForSale, g.Gold, g.Message)
	}
	wait(t, g, 20)
	if k.Pos != k.home {
		t.Errorf("shopkeeper at %v, its place %v", k.Pos, k.home)
	}
}

func TestSell(t *testing.T) {
	g := shopGame(t, "yorozu")
	r := g.shopRoom()
	// A free tile of the shop.
	var spot Point
	found := false
	for y := r.Y; y < r.Y+r.H && !found; y++ {
		for x := r.X; x < r.X+r.W && !found; x++ {
			if p := (Point{x, y}); g.free(p) {
				spot, found = p, true
			}
		}
	}
	if !found {
		// A full shop: make room.
		spot = forSale(g)[0].Pos
		g.Items = g.Items[1:]
	}
	g.Player = spot
	grass := carry(g, "otogiri", 0)
	command(t, g, grass, commandDrop)
	if g.Prompt == nil || g.Prompt.kind != promptSell {
		t.Fatalf("prompt %+v, message %q", g.Prompt, g.Message)
	}
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if g.Gold != price(grass)/2 || !grass.ForSale {
		t.Errorf("gold %d, for sale %v", g.Gold, grass.ForSale)
	}
}

// TestNoGoodsInPot: the goods not paid for cannot be put in a pot, out of
// the debt.
func TestNoGoodsInPot(t *testing.T) {
	g := shopGame(t, "yorozu")
	pot := g.newItemOf(g.rng, g.Dungeon.Item("hozon"), g.Player)
	g.Inventory = append(g.Inventory, pot)
	it := pickUpGoods(t, g)
	command(t, g, pot, commandPutIn)
	if g.Prompt != nil && slices.Contains(g.Prompt.Choices, g.Entry(it)) {
		t.Errorf("%q in %q", g.Entry(it), g.Prompt.Choices)
	}
	if g.debt() != price(it) {
		t.Errorf("debt %d", g.debt())
	}
}

// TestProvokeIsTheft: attacking a shopkeeper makes the player a thief,
// as in Shiren: the goods are free, and guards come.
// TestProvokeAngers: hurting a shopkeeper angers all of the shop's, but
// is no theft (Shougo 2026-12-04): the goods carried are for sale still,
// no guard comes; leaving the shop with them is.
func TestProvokeAngers(t *testing.T) {
	g := shopGame(t, "yorozu")
	pickUpGoods(t, g)
	debt := g.debt()
	g.provoke(g.Shop.Keepers[0])
	for i := range g.Seen {
		g.Seen[i] = true
	}
	for _, k := range g.Shop.Keepers {
		if !k.Angry || !k.hostile() {
			t.Error("a shopkeeper is not angry")
		}
		// A red background, on the map and the mini-map.
		if _, group := g.glyph(k.Pos); g.Visible(k.Pos) && group != hlKeeperAngry {
			t.Errorf("an angry shopkeeper in %q", group)
		}
		if _, group := g.miniGlyph(k.Pos); g.Visible(k.Pos) && group != hlKeeperAngry {
			t.Errorf("an angry shopkeeper in %q on the mini-map", group)
		}
	}
	if g.debt() != debt || debt == 0 {
		t.Errorf("debt %d, was %d", g.debt(), debt)
	}
	if strings.Contains(strings.Join(g.Log, ""), "泥棒だ！") {
		t.Errorf("a thief: %q", g.Log)
	}
	for _, m := range g.Monsters {
		if m.Def.Kind == KindGuard {
			t.Error("a guard came")
		}
	}
	// Out with the goods: a thief.
	for i := range g.Level.Tiles {
		if p := (Point{i % g.Level.W, i / g.Level.W}); g.Level.At(p).Walkable() && !g.inShop(p) {
			g.Player = p
			break
		}
	}
	g.enterShop(true)
	if !strings.Contains(strings.Join(g.Log, ""), "泥棒だ！") {
		t.Errorf("no thief out of the shop: %q", g.Log)
	}
}

func TestSteal(t *testing.T) {
	g := shopGame(t, "yorozu")
	it := pickUpGoods(t, g)
	// Out of the shop by a warp: a thief.
	trap(g, "warp", g.Player.Add(Point{0, 0}))
	g.Traps[len(g.Traps)-1].Pos = g.Player
	g.stepOn(g.Traps[len(g.Traps)-1])
	if g.inShop(g.Player) {
		t.Skip("warped into the shop")
	}
	if it.ForSale {
		t.Error("still for sale")
	}
	checkThief(t, g)
}

// checkThief checks that the player is a thief: told so, the shopkeepers
// angry, guards after it.
func checkThief(t *testing.T, g *Game) {
	t.Helper()
	if !strings.Contains(strings.Join(g.Log, ""), "泥棒だ！") {
		t.Errorf("log %q", g.Log)
	}
	guards := 0
	for _, m := range g.Monsters {
		if m.Def.Kind == KindGuard {
			guards++
			if !m.Hunter || !m.hostile() || m.EXP != 0 && !m.Spawned {
				t.Errorf("a guard: hunter %v", m.Hunter)
			}
		}
		if m.Keeper && (!m.Angry || !m.hostile()) {
			t.Error("a shopkeeper is not angry")
		}
	}
	if guards < 2 {
		t.Errorf("%d guards", guards)
	}
	// Shopkeepers around the stairs (as many as the free tiles there,
	// four at most), waiting on the turn they came.
	free := 0
	for _, d := range around {
		p := g.Stairs.Add(d)
		if g.Level.At(p).Walkable() {
			free++
		}
	}
	stairs := 0
	for _, m := range g.Monsters {
		if m.Keeper && chebyshev(m.Pos, g.Stairs) == 1 && m.Spawned {
			stairs++
		}
	}
	if stairs == 0 || stairs > stairsGuards || stairs < min(free, stairsGuards)-2 {
		t.Errorf("%d shopkeepers by the stairs (%d free tiles)", stairs, free)
	}
}

func TestAttackKeeper(t *testing.T) {
	g := shopGame(t, "yorozu")
	k := g.Shop.Keepers[0]
	g.HP, g.MaxHP = 99999, 99999
	// Next to it.
	p, ok := g.freeNeighbor(k.Pos)
	if !ok {
		t.Skip("no room")
	}
	g.Player = p
	for name, d := range Directions {
		if g.Player.Add(d) == k.Pos {
			g.Facing = name
		}
	}
	// The attack button talks to it, and takes no turn.
	turn := g.Turn
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if k.Angry || g.Turn != turn || !strings.Contains(g.Message, sayWelcome) {
		t.Fatalf("attacked: angry %v, turn %d to %d, %q", k.Angry, turn, g.Turn, g.Message)
	}
	// Owing: it asks to pay.
	goods := forSale(g)
	g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == goods[0] })
	g.Inventory = append(g.Inventory, goods[0])
	g.Do("attack", nil)
	if k.Angry || g.Prompt == nil || !strings.Contains(g.Prompt.Title, "お代は") {
		t.Fatalf("owing: angry %v, prompt %+v", k.Angry, g.Prompt)
	}
	g.Prompt = nil
	// A thrown item makes it angry.
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 100 })
	command(t, g, carry(g, "bokutou", 0), commandThrow)
	if !k.Angry || !strings.Contains(strings.Join(g.Log, ""), "店主を怒らせてしまった！") {
		t.Errorf("angry %v, message %q", k.Angry, g.Message)
	}
	// Without shopkeepers, the goods are free.
	// (A clone: removing one takes it out of the list.)
	for _, m := range slices.Clone(g.Shop.Keepers) {
		g.remove(m)
	}
	if len(forSale(g)) != 0 {
		t.Error("goods still for sale")
	}
}

// TestShopEntrance checks that the shopkeepers stand beside the ways in,
// never on them: the player can always walk in.
func TestShopEntrance(t *testing.T) {
	d := *cave()
	d.FloorRows = append([]FloorCounts(nil), d.FloorRows...)
	for i := range d.FloorRows {
		d.FloorRows[i].Shop = 100
	}
	shops := 0
	for seed := range 300 {
		g := NewGame(&d, "entrance"+itoa(seed))
		if g.Shop == nil {
			continue
		}
		shops++
		for _, k := range g.Shop.Keepers {
			if g.isEntry(g.Shop.Room, k.Pos) {
				t.Errorf("seed %d: shopkeeper on the way in at %v", seed, k.Pos)
			}
			if chebyshev(g.entry(g.Shop.Room, k.door), k.Pos) != 1 {
				t.Errorf("seed %d: shopkeeper at %v, not beside its door %v", seed, k.Pos, k.door)
			}
		}
	}
	if shops < 50 {
		t.Fatalf("only %d shops", shops)
	}
}

// TestSwapInShop: in a shop, a swap puts what it picks up on the bill, and
// offers to buy what the player puts down of its own, not goods.
func TestSwapInShop(t *testing.T) {
	g := shopGame(t, "yorozu")
	g.Gold = 0
	goods := forSale(g)[:2]
	g.Player = goods[0].Pos
	grass := carry(g, "otogiri", 0)
	turn := g.Turn
	if err := g.Do("foot", nil); err != nil {
		t.Fatal(err)
	}
	chooseLabel(t, g, commandSwap)
	chooseLabel(t, g, g.Entry(grass))
	if !slices.Equal(g.Inventory, goods[:1]) || g.debt() != g.buyPrice(goods[0]) || g.Turn != turn+1 {
		t.Fatalf("inventory %v, debt %d, %d turns", g.Inventory, g.debt(), g.Turn-turn)
	}
	if !strings.Contains(g.Message, fmt.Sprintf("店主「%dG です。」", g.buyPrice(goods[0]))) {
		t.Errorf("message %q", g.Message)
	}
	if g.Prompt == nil || g.Prompt.kind != promptSell {
		t.Fatalf("no offer: %+v", g.Prompt)
	}
	// Not sold: it is the player's still, under it.
	chooseLabel(t, g, "売らない")
	if foot := g.foot(); foot != grass || grass.ForSale || g.Gold != 0 {
		t.Fatalf("not sold: under the player %v, for sale %v, gold %d", foot, grass.ForSale, g.Gold)
	}

	// The goods put back for its own: nothing owed, nothing offered.
	command(t, g, goods[0], commandSwap)
	if !slices.Equal(g.Inventory, []*Item{grass}) || g.debt() != 0 || g.Prompt != nil || !goods[0].ForSale {
		t.Fatalf("put back: inventory %v, debt %d, prompt %+v", g.Inventory, g.debt(), g.Prompt)
	}

	// Sold.
	command(t, g, grass, commandSwap)
	chooseLabel(t, g, "売る")
	if !grass.ForSale || g.Gold != sellPrice(grass) {
		t.Errorf("sold: for sale %v, gold %d", grass.ForSale, g.Gold)
	}

	// Goods for goods: only those carried are owed.
	g.Player = goods[1].Pos
	command(t, g, goods[0], commandSwap)
	if !slices.Equal(g.Inventory, goods[1:]) || g.debt() != g.buyPrice(goods[1]) || g.Prompt != nil {
		t.Errorf("goods for goods: inventory %v, debt %d, prompt %+v", g.Inventory, g.debt(), g.Prompt)
	}

	// A bag full: a swap needs no room.
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "yakusou", 0)
	}
	command(t, g, goods[1], commandSwap)
	if len(g.Inventory) != g.Dungeon.Rules.Capacity || !slices.Contains(g.Inventory, goods[0]) {
		t.Errorf("full: %d carried", len(g.Inventory))
	}
}

// TestSwapUsedGoods: goods used before paying are the player's, their price
// owed: put down in a swap, they are no goods put back, and it stays owed.
func TestSwapUsedGoods(t *testing.T) {
	g := shopGame(t, "yorozu")
	g.Gold = 0
	goods := forSale(g)[0]
	g.Player = goods.Pos
	staff := carry(g, "bashogae", 0)
	staff.Charges, staff.ForSale = 3, true
	owed := g.buyPrice(staff)
	command(t, g, staff, commandWave)
	if staff.ForSale || g.debt() != owed {
		t.Fatalf("waved: for sale %v, debt %d, want %d", staff.ForSale, g.debt(), owed)
	}
	command(t, g, staff, commandSwap)
	if g.debt() != owed+g.buyPrice(goods) || g.Prompt == nil || g.Prompt.kind != promptSell {
		t.Fatalf("swapped: debt %d, want %d and %d, prompt %+v", g.debt(), owed, g.buyPrice(goods), g.Prompt)
	}
	chooseLabel(t, g, "売る")
	if g.debt() != owed+g.buyPrice(goods) || g.Gold != sellPrice(staff) {
		t.Errorf("sold: debt %d, gold %d", g.debt(), g.Gold)
	}
}

// TestShopPrices: in a shop, the inventory shows what the shop pays, and
// the description of an item not identified the kinds it may be by its
// price.
func TestShopPrices(t *testing.T) {
	g := shopGame(t, "yorozu")
	r := g.shopRoom()
	g.Player = Point{r.X, r.Y}
	grass := carry(g, "otogiri", 0)
	// Two more grasses of its price: one identified, one not.
	for _, id := range []string{"yakusou", "chikarakusa"} {
		g.Dungeon.Item(id).Price = grass.Def.Price
	}
	g.identified["otogiri"], g.identified["chikarakusa"] = false, false
	want := fmt.Sprintf(" 売%dG", sellPrice(grass))
	if entries, _ := g.inventory(); !strings.HasSuffix(entries[len(g.Inventory)-1], want) {
		t.Errorf("%q", entries)
	}
	info := strings.Join(g.info(grass), "\n")
	for _, s := range []string{fmt.Sprintf("売値 %dG", sellPrice(grass)), "値段からの候補：上薬草、ちからの草"} {
		if !strings.Contains(info, s) {
			t.Errorf("no %q in\n%s", s, info)
		}
	}

	// Out of the shop: nothing of it.
	g.Player = Point{-1, -1}
	if entries, _ := g.inventory(); strings.Contains(entries[len(g.Inventory)-1], "売") {
		t.Errorf("%q", entries)
	}
	if info := strings.Join(g.info(grass), "\n"); strings.Contains(info, "候補") {
		t.Errorf("%s", info)
	}
}

// goodsGame is a player in a shop with an item of the kind id of it picked
// up, not paid for.
func goodsGame(t *testing.T, id string, n int) (*Game, *Item) {
	t.Helper()
	g := shopGame(t, "yorozu")
	g.Player = forSale(g)[0].Pos
	it := carry(g, id, n)
	it.ForSale = true
	return g, it
}

// TestUseGoods: goods are used before paying, and owed: their price as
// they were. The shopkeeper stands in its door, and paying is as for goods
// carried.
func TestUseGoods(t *testing.T) {
	g, it := goodsGame(t, "yakusou", 0)
	other := carry(g, "otogiri", 0)
	other.ForSale = true
	n, all := price(it), g.debt()
	g.HP = 1
	command(t, g, it, commandDrink)
	if g.HP == 1 || slices.Contains(g.Inventory, it) {
		t.Fatalf("not drunk: %q", g.Message)
	}
	if g.Shop.Owed != n || g.debt() != all || !strings.Contains(strings.Join(g.Log, "")+g.Message, "いただきます") {
		t.Errorf("owed %d of %d, debt %d of %d, log %q", g.Shop.Owed, n, g.debt(), all, g.Log)
	}
	// Putting back the rest leaves what was used.
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == other })
	if g.debt() != n {
		t.Errorf("debt %d, want %d", g.debt(), n)
	}
	wait(t, g, 20)
	if k := g.Shop.Keepers[0]; k.Pos != k.door {
		t.Errorf("shopkeeper at %v, its door %v", k.Pos, k.door)
	}
	g.Gold = n - 1
	g.pay()
	if g.debt() != n || g.Gold != n-1 {
		t.Errorf("paid with too little: debt %d, gold %d", g.debt(), g.Gold)
	}
	g.Gold = n + 5
	g.pay()
	if g.debt() != 0 || g.Gold != 5 {
		t.Errorf("debt %d, gold %d", g.debt(), g.Gold)
	}
}

// TestUseGoodsCancelled: a scroll not paid for that asks for an item is
// owed once one is chosen, not when the choice is cancelled; in a pot not
// paid for, the pot too.
func TestUseGoodsCancelled(t *testing.T) {
	g, it := goodsGame(t, "ten", 0)
	sword := carry(g, "bokutou", 0)
	n := price(it)
	command(t, g, it, commandRead)
	if g.Do("cancel", nil); g.Shop.Owed != 0 || !it.ForSale || !slices.Contains(g.Inventory, it) {
		t.Fatalf("cancelled: owed %d, for sale %v", g.Shop.Owed, it.ForSale)
	}
	command(t, g, it, commandRead)
	if choose(t, g, sword); g.Shop.Owed != n || sword.Upgrade != 1 {
		t.Errorf("chosen: owed %d of %d, %+d", g.Shop.Owed, n, sword.Upgrade)
	}

	g.Shop.Owed = 0
	p := pot(g, "hozon", 2)
	p.ForSale = true
	n = price(p)
	in := &Item{Def: g.Dungeon.Item("ten"), Glyph: "巻"}
	p.Contents = []*Item{in}
	i := slices.Index(g.Inventory, p)
	g.doInPot(i, 0, commandRead)
	if g.Do("cancel", nil); g.Shop.Owed != 0 || len(p.Contents) != 1 {
		t.Fatalf("in a pot, cancelled: owed %d, contents %v", g.Shop.Owed, p.Contents)
	}
	g.doInPot(i, 0, commandRead)
	if choose(t, g, sword); g.Shop.Owed < n || len(p.Contents) != 0 {
		t.Errorf("in a pot: owed %d of %d, contents %v", g.Shop.Owed, n, p.Contents)
	}
}

// TestUseGoodsStaff: a staff waved once is bought at its price with all its
// charges, and is the player's.
func TestUseGoodsStaff(t *testing.T) {
	g, it := goodsGame(t, "fukitobashi", 0)
	it.Charges = 5
	n := price(it)
	command(t, g, it, commandWave)
	if it.ForSale || it.Charges != 4 || g.debt() != n {
		t.Errorf("for sale %v, charges %d, debt %d of %d", it.ForSale, it.Charges, g.debt(), n)
	}
	command(t, g, it, commandWave)
	if g.debt() != n {
		t.Errorf("waved again, debt %d of %d", g.debt(), n)
	}
}

// TestUseGoodsFoot: goods used from under the player are owed too, and
// thrown ones.
func TestUseGoodsFoot(t *testing.T) {
	for _, c := range []string{commandDrink, commandThrow} {
		g, it := goodsGame(t, "yakusou", 0)
		g.Inventory = nil
		g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x.Pos == g.Player })
		it.Pos = g.Player
		g.Items = append(g.Items, it)
		n := price(it)
		// (Thrown at a wall, it lands under the player again.)
		if !g.doAtFoot(c) || g.debt() != n || it.ForSale || c == commandDrink && g.foot() == it {
			t.Errorf("%s: debt %d of %d, for sale %v, message %q", c, g.debt(), n, it.ForSale, g.Message)
		}
	}
}

// TestUseGoodsPot: a pot of the shop is owed once something is put in it,
// not when it is looked in.
func TestUseGoodsPot(t *testing.T) {
	g, pot := goodsGame(t, "hozon", 0)
	pot.Charges = 3
	n := price(pot)
	in := carry(g, "yakusou", 0)
	command(t, g, pot, commandLook)
	command(t, g, pot, commandPutIn)
	if !pot.ForSale || g.Prompt == nil {
		t.Fatalf("owed before anything is in: %q", g.Message)
	}
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(pot.Contents, in) || pot.ForSale || g.debt() != n {
		t.Errorf("contents %v, for sale %v, debt %d of %d", pot.Contents, pot.ForSale, g.debt(), n)
	}
}

// TestUseGoodsLeave: leaving the shop owing for goods used is a theft, and
// nothing is owed then.
func TestUseGoodsLeave(t *testing.T) {
	g, it := goodsGame(t, "yakusou", 0)
	command(t, g, it, commandDrink)
	for i := range g.Level.Tiles {
		if p := (Point{i % g.Level.W, i / g.Level.W}); g.Level.At(p).Walkable() && !g.inShop(p) {
			g.Player = p
			break
		}
	}
	g.enterShop(true)
	if !g.Shop.Robbed || g.debt() != 0 {
		t.Errorf("robbed %v, debt %d", g.Shop.Robbed, g.debt())
	}
}

// TestUseGoodsRevive: a grass of 復活 of the shop brings the player back,
// owed; one of its own goes first.
func TestUseGoodsRevive(t *testing.T) {
	g, it := goodsGame(t, "fukkatsu", 0)
	own := carry(g, "fukkatsu", 0)
	n := price(it)
	for i, want := range []int{n, n} {
		g.HP = 0
		if !g.revived() || g.HP != g.MaxHP || g.debt() != want {
			t.Fatalf("time %d: HP %d, debt %d of %d, log %q", i+1, g.HP, g.debt(), want, g.Log)
		}
		if i == 0 && (slices.Contains(g.Inventory, own) || g.Shop.Owed != 0) {
			t.Errorf("not its own first: owed %d", g.Shop.Owed)
		}
	}
	if g.Shop.Owed != n || slices.Contains(g.Inventory, it) {
		t.Errorf("owed %d of %d", g.Shop.Owed, n)
	}
	g.HP = 0
	if g.revived() {
		t.Error("revived with none left")
	}
}

// TestUseGoodsSealed: with its mouth sealed, the player pays neither by
// walking into the shopkeeper nor by the attack button, goods to put back
// carried; but it may pay, and sell to pay, for what it cannot put back
// (used, or worn and cursed), as it could only steal else.
func TestUseGoodsSealed(t *testing.T) {
	for _, tt := range []struct {
		name                string
		goods, cursed, owed bool
		pays, sells         bool
	}{
		{name: "goods", goods: true},
		{name: "used", owed: true, pays: true, sells: true},
		{name: "used, and goods", goods: true, owed: true, sells: true},
		{name: "worn and cursed", cursed: true, pays: true, sells: true},
	} {
		for _, action := range []string{"move", "attack"} {
			g := shopGame(t, "yorozu")
			g.Sealed = true
			if tt.goods {
				carry(g, "yakusou", 0).ForSale = true
			}
			if tt.cursed {
				it := carry(g, "seidoutachi", 0)
				it.ForSale, it.Equipped, it.Cursed = true, true, true
			}
			if tt.owed {
				g.Shop.Owed = 100
			}
			k, found := g.Shop.Keepers[0], false
			for _, name := range clockwise {
				d := Directions[name]
				if p := k.Pos.Sub(d); !found && g.inShop(p) && g.free(p) && g.clearFrom(p, d) {
					g.Player, g.Facing, found = p, name, true
				}
			}
			if !found {
				t.Fatal("no tile by the shopkeeper")
			}
			if action == "move" {
				g.step(Directions[g.Facing], true)
			} else {
				g.attack()
			}
			if pays := g.Prompt != nil && g.Prompt.kind == promptPay; pays != tt.pays {
				t.Errorf("%s, %s: asked to pay %v, message %q", tt.name, action, pays, g.Message)
			}
			g.Prompt = nil
			g.offer(carry(g, "otogiri", 0))
			if sells := g.Prompt != nil && g.Prompt.kind == promptSell; sells != tt.sells {
				t.Errorf("%s: asked to sell %v, message %q", tt.name, sells, g.Message)
			}
		}
	}
}

// TestSwapSealed: with its mouth sealed, the player puts goods back by a
// swap as by putting them down: they leave the bill, those picked up are on
// it, and what was used stays owed.
func TestSwapSealed(t *testing.T) {
	g := shopGame(t, "yorozu")
	goods := forSale(g)[:2]
	k := g.Shop.Keepers[0]
	pays := func() bool {
		g.Prompt = nil
		g.talkTo(k)
		pay := g.Prompt != nil && g.Prompt.kind == promptPay
		g.Prompt = nil
		return pay
	}
	g.Player = goods[0].Pos
	if !g.pickUp(false) {
		t.Fatal("cannot pick up")
	}
	g.Sealed = true
	g.Player = goods[1].Pos
	if !g.swap(goods[0]) || g.Prompt != nil {
		t.Fatalf("no swap, or a prompt %+v: %q", g.Prompt, g.Message)
	}
	if g.foot() != goods[0] || !goods[0].ForSale || g.debt() != price(goods[1]) || pays() {
		t.Errorf("swapped: at the feet %v, debt %d of %d, message %q", g.foot(), g.debt(), price(goods[1]), g.Message)
	}
	// Its own for goods: not sold, and still its own.
	own := carry(g, "yakusou", 0)
	if !g.swap(own) || g.Prompt != nil || own.ForSale || g.debt() != price(goods[0])+price(goods[1]) {
		t.Errorf("its own put down: prompt %+v, for sale %v, debt %d", g.Prompt, own.ForSale, g.debt())
	}
	// Goods for its own: one less on the bill; what was used stays there.
	g.Shop.Owed = 100
	if !g.swap(goods[0]) || g.debt() != price(goods[1])+100 || pays() {
		t.Errorf("goods put back: debt %d, message %q", g.debt(), g.Message)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == goods[1] })
	if g.debt() != 100 || !pays() {
		t.Errorf("only what was used left: debt %d, message %q", g.debt(), g.Message)
	}
}

// TestOwedState: what is owed for goods used is in the state of a game, and
// in a copy of it apart.
func TestOwedState(t *testing.T) {
	g, it := goodsGame(t, "yakusou", 0)
	command(t, g, it, commandDrink)
	if want := " つけ=" + strconv.Itoa(g.Shop.Owed); !strings.Contains(g.DumpState(), want) {
		t.Errorf("no %q in the state", want)
	}
	h := shopGame(t, "yorozu")
	if err := h.loadState(g.DumpState()); err != nil {
		t.Fatal(err)
	}
	if h.debt() != g.debt() {
		t.Errorf("read back, debt %d, want %d", h.debt(), g.debt())
	}
	c := g.Clone()
	c.Shop.Owed = 0
	if g.debt() == 0 {
		t.Error("the copy shares what is owed")
	}
}

// TestShopGoods: a shop sells as many goods as its kind says, in a block
// in the middle of its room; without a number, on every tile.
func TestShopGoods(t *testing.T) {
	count := func(g *Game) (n int, r Room) {
		r = g.Level.Rooms[g.Shop.Room]
		for _, it := range g.Items {
			if it.ForSale {
				n++
				if !r.Contains(it.Pos) {
					t.Errorf("goods at %v, out of the shop", it.Pos)
				}
			}
		}
		return n, r
	}
	g := shopGame(t, "yorozu")
	n, r := count(g)
	if def := g.Shop.Def; n == 0 || n > def.Goods[1] || (n < def.Goods[0] && r.W*r.H >= 30) {
		t.Fatalf("%d goods in a room of %dx%d, want %d-%d", n, r.W, r.H, def.Goods[0], def.Goods[1])
	}
	// In the middle: no farther from it than a tile left free.
	far := func(p Point) int { return shopFar(r, p) }
	worst := 0
	for _, it := range g.Items {
		if it.ForSale {
			worst = max(worst, far(it.Pos))
		}
	}
	doors := g.doors(g.Shop.Room)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			p := Point{x, y}
			_, item := g.ItemAt(p)
			if !item && g.MonsterAt(p) == nil && far(p) < worst &&
				!slices.ContainsFunc(doors, func(d Point) bool { return chebyshev(d, p) <= 1 }) {
				t.Errorf("%v is free, nearer to the middle than some goods", p)
			}
		}
	}
}

// TestKeeperBlocks: owing the shop, the player finds each shopkeeper in
// its door at once, and each door has one.
func TestKeeperBlocks(t *testing.T) {
	g := shopGame(t, "yorozu")
	if n := len(g.doors(g.Shop.Room)); len(g.Shop.Keepers) < n {
		t.Fatalf("%d shopkeepers for %d doors", len(g.Shop.Keepers), n)
	}
	r := g.shopRoom()
	g.Player = Point{r.X + r.W/2, r.Y + r.H/2}
	goods := forSale(g)
	if len(goods) == 0 {
		t.Fatal("no goods")
	}
	it := goods[0]
	g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == it })
	g.Inventory = append(g.Inventory, it)
	if err := g.Do("wait", nil); err != nil {
		t.Fatal(err)
	}
	for _, k := range g.Shop.Keepers {
		if k.Pos != k.door {
			t.Errorf("a shopkeeper at %v, its door at %v", k.Pos, k.door)
		}
	}
	if !strings.Contains(strings.Join(g.Log, ""), "店主が入り口に立ちふさがった。") {
		t.Errorf("%q", g.Log)
	}
}

// TestBigRoomKeepersOffStairs: the scroll of 大部屋 read owing a shop of
// three shopkeepers puts one on the stairs; paid, it goes to a place by
// them that none of the others has (it stayed on the stairs, its place
// taken, and nobody could go down).
func TestBigRoomKeepersOffStairs(t *testing.T) {
	g := shopGame(t, "yorozu")
	k := g.Shop.Keepers[0]
	for range 2 {
		m := newMonster(k.Def)
		m.Keeper = true
		p, ok := g.nearFor(m, k.Pos)
		if !ok {
			t.Fatal("no room for a shopkeeper")
		}
		m.Pos, m.home, m.door = p, p, k.door
		g.Monsters = append(g.Monsters, m)
		g.Shop.Keepers = append(g.Shop.Keepers, m)
	}
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return !m.Keeper })
	it := pickUpGoods(t, g)
	g.bigRoom()
	if m := g.MonsterAt(g.Stairs); m == nil || !m.Keeper {
		t.Fatalf("no shopkeeper on the stairs: %v", m)
	}
	homes := map[Point]bool{}
	for _, m := range g.Shop.Keepers {
		if homes[m.home] || m.home == g.Stairs {
			t.Errorf("a place shared, or on the stairs: %v", m.home)
		}
		homes[m.home] = true
	}
	// Paid.
	it.ForSale = false
	for range 5 {
		if err := g.Do("wait", nil); err != nil {
			t.Fatal(err)
		}
	}
	if m := g.MonsterAt(g.Stairs); m != nil {
		t.Errorf("%s on the stairs, paid", m.Name)
	}
}

// TestShopsNotCut: the shopkeepers of a shop do not cut its room in
// parts, nor a way in off it: in a room three tiles high with its three
// doors on one side, they stood across it, one by each door, and no one
// could get in from there.
func TestShopsNotCut(t *testing.T) {
	g, r := roomGame(t, 12, 3)
	room := g.Level.RoomAt(Point{r.X, r.Y})
	// The room, 12 by 3, in the rock; three doors on its right.
	for y := r.Y - 1; y <= r.Y+r.H; y++ {
		for x := r.X - 1; x <= r.X+r.W; x++ {
			g.Level.set(Point{x, y}, TileRock)
		}
	}
	s := Room{X: r.X, Y: r.Y, W: 12, H: 3}
	g.Level.Rooms[room] = s
	for y := s.Y; y < s.Y+s.H; y++ {
		for x := s.X; x < s.X+s.W; x++ {
			g.Level.set(Point{x, y}, TileRoom)
		}
		g.Level.set(Point{s.X + s.W, y}, TileCorridor)
	}
	doors := g.doors(room)
	if len(doors) != 3 {
		t.Fatalf("doors %v", doors)
	}
	for _, door := range doors {
		if p, ok := g.keeperHome(room, door); ok {
			m := newMonster(kind("shoten1"))
			m.Pos, m.Keeper = p, true
			g.Monsters = append(g.Monsters, m)
		}
	}
	if g.cutsShop(room, Point{-1, -1}) {
		var at []Point
		for _, m := range g.Monsters {
			at = append(at, m.Pos)
		}
		t.Errorf("the shop is cut: shopkeepers at %v", at)
	}
}

// TestKeeperTakesItsPlace: a shopkeeper next to its place, a monster on
// it, changes places with it (it stayed at the way in, and neither the
// player nor the monster could pass).
func TestKeeperTakesItsPlace(t *testing.T) {
	g := shopGame(t, "yorozu")
	k := g.Shop.Keepers[0]
	var at Point
	found := false
	for _, d := range around {
		if p := k.home.Add(d); g.inShop(p) && g.free(p) && g.clearFrom(p, k.home.Sub(p)) {
			at, found = p, true
			break
		}
	}
	if !found {
		t.Skip("no tile next to the place")
	}
	k.Pos = at
	m := place(g, kind("nezumi1"), k.home)
	g.actKeeper(k)
	if k.Pos != k.home || m.Pos != at {
		t.Errorf("shopkeeper at %v (place %v), monster at %v", k.Pos, k.home, m.Pos)
	}
}

// TestShopDoor: walking in from the doorway of the shop's room greets
// the player, and walking out to it with goods makes it a thief (the
// doorway is of the room, not of the shop: it went by the rooms entered,
// and neither happened).
func TestShopDoor(t *testing.T) {
	g := shopGame(t, "yorozu")
	var door, in Point
	var dir string
	for _, d := range g.doors(g.Shop.Room) {
		for _, name := range clockwise {
			q := d.Add(Directions[name])
			if g.inShop(q) && g.MonsterAt(q) == nil && g.clearFrom(d, Directions[name]) {
				door, in, dir = d, q, name
			}
		}
	}
	if dir == "" {
		t.Skip("no doorway")
	}
	g.Player = door
	g.Log = nil
	if err := g.Do("move", []string{dir}); err != nil || g.Player != in {
		t.Fatalf("not in: %v at %v", err, g.Player)
	}
	if !strings.Contains(strings.Join(g.Log, ""), sayWelcome) {
		t.Errorf("not greeted: %q", g.Log)
	}
	it := pickUpGoods(t, g)
	// The shopkeepers away from the door, asleep.
	for _, k := range g.Shop.Keepers {
		k.Pos, k.Dozing = Point{-5, -5}, true
	}
	g.Player = in
	g.shove(door)
	if it.ForSale || !g.Shop.Robbed {
		t.Errorf("out to the doorway with goods, no thief: %q", g.Log)
	}
}

// Of arrows for sale, those shot are owed one by one, and are the player's
// where they land; the rest stays for sale.
func TestShootGoods(t *testing.T) {
	g := shopGame(t, "yorozu")
	g.Player = forSale(g)[0].Pos
	a := arrows(g, "kiya", 3)
	a.ForSale, a.Equipped = true, true
	debt := g.debt()
	// The bot does not try it.
	if act, _ := (&Bot{}).shoot(g); act != "" {
		t.Errorf("the bot: %q", act)
	}
	if err := g.Do("shoot", nil); err != nil {
		t.Fatal(err)
	}
	if a.Count != 2 || !a.ForSale || g.Shop.Owed != a.Def.Price || g.debt() != debt {
		t.Errorf("count %d, for sale %v, owed %d, debt %d (%d)", a.Count, a.ForSale, g.Shop.Owed, g.debt(), debt)
	}
	for range 2 {
		if err := g.Do("shoot", nil); err != nil {
			t.Fatal(err)
		}
	}
	if g.Shop.Owed != debt || g.debt() != debt || a.ForSale {
		t.Errorf("all shot: owed %d, debt %d (%d)", g.Shop.Owed, g.debt(), debt)
	}
}

// TestKeeperSwap: a shopkeeper with no step toward its place changes
// places with an ally of the player next to it on the way (the ally stood
// between the door and the place round a corner).
func TestKeeperSwap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	k := place(g, kind("nezumi1"), Point{r.X, r.Y + 1})
	ally := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	other := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	to := Point{r.X + 4, r.Y + 1}
	g.keeperSwap(k, to)
	if k.Pos != (Point{r.X, r.Y + 1}) {
		t.Errorf("swapped with an enemy: %v", k.Pos)
	}
	ally.Ally = true
	g.keeperSwap(k, to)
	if k.Pos != (Point{r.X + 1, r.Y + 1}) || ally.Pos != (Point{r.X, r.Y + 1}) || other.Pos != (Point{r.X + 1, r.Y}) {
		t.Errorf("keeper %v, ally %v, other %v", k.Pos, ally.Pos, other.Pos)
	}
}

// TestBigRoomNoKeepers: the scroll of 大部屋 read with goods unpaid and
// no shopkeeper left does not panic (2026-12-21).
func TestBigRoomNoKeepers(t *testing.T) {
	g := shopGame(t, "yorozu")
	pickUpGoods(t, g)
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return m.Keeper })
	g.Shop.Keepers = nil
	g.bigRoom()
}

// TestKeeperGoesBy: a shopkeeper on its way back from the door, the
// player on the way with nothing owed, changes places with the player
// walking into it, its mouth sealed or not; owing, the player only talks.
func TestKeeperGoesBy(t *testing.T) {
	for _, owes := range []bool{false, true} {
		g := shopGame(t, "yorozu")
		k := g.Shop.Keepers[0]
		in, door := g.entry(g.Shop.Room, k.door), k.door
		g.Shop.Keepers, g.Monsters = []*Monster{k}, []*Monster{k}
		k.Pos, g.Player = door, in
		if owes {
			it := forSale(g)[0]
			g.Items = slices.DeleteFunc(g.Items, func(o *Item) bool { return o == it })
			g.Inventory = append(g.Inventory, it)
		} else {
			g.Sealed = true
		}
		if err := g.Do("move", []string{directionName(door.Sub(in))}); err != nil {
			t.Fatal(err)
		}
		if owes {
			if g.Player != in || k.Pos != door || g.Prompt == nil {
				t.Errorf("owing: player at %v (in %v), keeper at %v, prompt %v", g.Player, in, k.Pos, g.Prompt)
			}
		} else if g.Player != door || k.Pos != k.home {
			t.Errorf("nothing owed: player at %v (door %v), keeper at %v (place %v)", g.Player, door, k.Pos, k.home)
		}
	}
}

// besideKeeper puts the player in the shop next to the first shopkeeper, at
// its place, and returns the shopkeeper and the direction of it.
func besideKeeper(t *testing.T, g *Game) (*Monster, string) {
	t.Helper()
	k := g.Shop.Keepers[0]
	for _, name := range clockwise {
		d := Directions[name]
		p := Point{k.home.X - d.X, k.home.Y - d.Y}
		if g.inShop(p) && !g.occupied(p) && g.clearFrom(p, d) {
			g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return it.Pos == p || it.Pos == k.home })
			g.Player = p
			g.look()
			return k, name
		}
	}
	t.Fatal("no tile next to the shopkeeper")
	return nil, ""
}

// TestSwapWithKeeper: owing nothing, the player walking into a shopkeeper
// changes places with it, its mouth sealed or not; the shopkeeper goes back
// to its place once the player is off it.
func TestSwapWithKeeper(t *testing.T) {
	for _, sealed := range []bool{false, true} {
		g := shopGame(t, "yorozu")
		k, dir := besideKeeper(t, g)
		g.Sealed = sealed
		from, turn := g.Player, g.Turn
		if err := g.Do("move", []string{dir}); err != nil {
			t.Fatal(err)
		}
		if g.Player != k.home || k.Pos != from || g.Turn != turn+1 {
			t.Fatalf("sealed %v: player %v, shopkeeper %v (place %v), turn %d to %d, %q", sealed, g.Player, k.Pos, k.home, turn, g.Turn, g.Message)
		}
		if k.Angry || g.Prompt != nil {
			t.Errorf("sealed %v: angry %v, prompt %+v", sealed, k.Angry, g.Prompt)
		}
		// It waits next to its place while the player stands there.
		for range 5 {
			g.Do("wait", nil)
			if chebyshev(k.Pos, k.home) != 1 {
				t.Fatalf("strayed to %v from %v", k.Pos, k.home)
			}
		}
		// Back by it, and it is at its place.
		g.Do("move", []string{directionName(k.Pos.Sub(g.Player))})
		if k.Pos != k.home {
			t.Errorf("sealed %v: shopkeeper at %v, not %v", sealed, k.Pos, k.home)
		}
	}
}

// TestNoSwapOwing: owing, the player cannot get by the shopkeeper in the
// door: it asks to pay, and lets the player by once paid.
func TestNoSwapOwing(t *testing.T) {
	g := shopGame(t, "yorozu")
	k, _ := besideKeeper(t, g)
	it := forSale(g)[0]
	g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == it })
	g.Inventory = append(g.Inventory, it)
	g.Gold = 100000
	g.Do("wait", nil)
	if k.Pos != k.door {
		t.Fatalf("shopkeeper at %v, not in its door %v", k.Pos, k.door)
	}
	in := g.entry(g.Shop.Room, k.door)
	g.Player = in
	dir := directionName(k.door.Sub(in))
	turn := g.Turn
	g.Do("move", []string{dir})
	if g.Player != in || k.Pos != k.door || g.Turn != turn || g.Prompt == nil || g.Prompt.kind != promptPay {
		t.Fatalf("player %v, shopkeeper %v, prompt %+v", g.Player, k.Pos, g.Prompt)
	}
	g.Do("choose", []string{"0"})
	if g.debt() != 0 {
		t.Fatalf("not paid: %q", g.Message)
	}
	if k.Pos == k.door {
		g.Do("move", []string{dir})
		if g.Player != k.door || g.Shop.Robbed {
			t.Errorf("paid, not let by: player %v, robbed %v, %q", g.Player, g.Shop.Robbed, g.Message)
		}
	}
}

// TestDashStopsAtKeeper: a dash stops before a shopkeeper, as before an
// ally, and takes no turn.
func TestDashStopsAtKeeper(t *testing.T) {
	g := shopGame(t, "yorozu")
	k, dir := besideKeeper(t, g)
	from, turn := g.Player, g.Turn
	g.Do("dash", []string{dir})
	if g.Player != from || k.Pos != k.home || g.Turn != turn {
		t.Errorf("player %v from %v, shopkeeper %v", g.Player, from, k.Pos)
	}
}
