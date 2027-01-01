package rogue

import (
	"math/rand/v2"
	"slices"
	"strings"
)

// ShopDef is a kind of shop.
type ShopDef struct {
	ID   string
	Name string
	// Table is the item table it sells from.
	Table string
	// Keeper is the shopkeeper, Keepers how many: from, to.
	Keeper  *MonsterDef
	Keepers [2]int
	// Guard is the guard that comes after a thief (nil for none), Guards
	// how many: from, to.
	Guard  *MonsterDef
	Guards [2]int
	// Goods is how many goods it sells: from, to (shops.txt 品数; 0 to 0,
	// as without the column, for the whole room).
	Goods [2]int
}

// Shop is the shop of a floor.
type Shop struct {
	Def  *ShopDef
	Room int
	// Area is where the shop is: its room, or the whole floor once it is
	// a big room (the scroll of 大部屋).
	Area Room
	// Keepers are its shopkeepers.
	Keepers []*Monster
	// Robbed says whether the player stole from it (steal).
	Robbed bool
	// Owed is what the player owes for the goods it used before paying
	// (owe).
	Owed int
}

// The prompts of a shop: paying, selling.
const (
	promptPay  = "pay"
	promptSell = "sell"
)

// The shopkeepers say.
const (
	sayWelcome = "店主「いらっしゃいませ。」"
	sayThanks  = "店主「まいどありがとうございます。」"
	sayThief   = "店主「泥棒だ！」"
)

// price is the price of it in a shop (arrows: all of them); a cursed
// item is cheaper and a blessed one dearer, which tells them to a player
// who knows the prices.
func price(it *Item) int {
	if it.Def.Category == CategoryArrow {
		return it.Def.Price * max(it.Count, 1)
	}
	p := it.Def.Price * relicPrice(it) / 100
	// 5% more for each upgrade value of a weapon or a shield (less for a
	// minus), each charge of a staff and each room of a pot (as Asuka's:
	// the price tells them, Shougo 2026-11-29).
	switch it.Def.Category {
	case CategoryWeapon, CategoryShield:
		p = max(p*(100+it.Def.UnitRate*it.Upgrade)/100, min(p, 1))
	case CategoryStaff, CategoryPot:
		p = p * (100 + it.Def.UnitRate*it.Charges) / 100
	case CategoryBracelet:
		p = p * max(100-crackRate*it.Cracks, crackRate) / 100
	}
	switch {
	case it.Cursed:
		return p * curseRate / 100
	case it.Blessed:
		return p * blessRate / 100
	}
	return p
}

// unitRate is how much (in %) an upgrade value, a charge or a room of a
// pot adds to the price, unless the item says (ItemDef.UnitRate).
const unitRate = 5

// crackRate is the percent a crack takes off the price of a bracelet, which
// keeps as much at least (Shougo 2026-12-24: one about to break sold as a new
// one). With the 3 stages of the built-in dungeons (ひびの段階), it is the
// share of its life each crack takes: the fourth breaks it.
const crackRate = 25

// sellPrice is what a shop pays for it.
func sellPrice(it *Item) int { return price(it) / 2 }

// hostile says whether m fights the player: an enemy, or a shopkeeper
// made angry.
func (m *Monster) hostile() bool {
	return !m.Ally && (!m.Keeper || m.Angry)
}

// openShop makes a room of the floor a shop, by its shop table: a room
// that is not where the player starts, nor the monster house, without
// the stairs, with a door. Its items are for sale; its shopkeepers stand
// inside, by its doors.
func (g *Game) openShop(rng *rand.Rand, rooms []int, start int) {
	var candidates []int
	for _, i := range rooms {
		r := g.Level.Rooms[i]
		if i != start && i != g.House && !r.Contains(g.Stairs) && r.W*r.H >= 6 && len(g.doors(i)) > 0 && !g.Level.wet(r) && !g.Level.pillared(r) {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return
	}
	d := g.Dungeon
	room := candidates[rng.IntN(len(candidates))]
	def := d.Shop(pick(rng, d.ShopRows, g.Depth))
	table := d.ItemTable(def.Table)
	r := g.Level.Rooms[room]
	// The shop has the room to itself.
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return r.Contains(m.Pos) })
	g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return r.Contains(it.Pos) })
	g.Shop = &Shop{Def: def, Room: room, Area: r}
	g.Level.dull(r)

	doors := g.doors(room)
	// (A shopkeeper for each door at least: each stands in one when the
	// player owes.)
	for i := range max(between(rng, def.Keepers[0], def.Keepers[1]), len(doors)) {
		door := doors[i%len(doors)]
		home, ok := g.keeperHome(room, door)
		if !ok {
			continue
		}
		m := newMonster(def.Keeper)
		m.Pos, m.Keeper, m.home, m.door = home, true, home, door
		g.Monsters = append(g.Monsters, m)
		g.Shop.Keepers = append(g.Shop.Keepers, m)
	}

	// The goods: on the tiles of the room, but next to the doors (the way
	// in). With a number of goods, on the tiles nearest to the middle of
	// the room: a block (three by three for nine).
	var tiles []Point
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			p := Point{x, y}
			if g.free(p) && !slices.ContainsFunc(doors, func(d Point) bool { return chebyshev(d, p) <= 1 }) {
				tiles = append(tiles, p)
			}
		}
	}
	if def.Goods[1] > 0 {
		slices.SortStableFunc(tiles, func(a, b Point) int { return shopFar(r, a) - shopFar(r, b) })
		tiles = tiles[:min(between(rng, def.Goods[0], def.Goods[1]), len(tiles))]
	}
	var more []FloorRow
	if d.course != nil {
		more = d.course.Goods
	}
	for _, p := range tiles {
		it := g.newItemAt(rng, table.pickTreasure(rng, d, g.Depth, more...), p, d.Rules.TreasureRelic)
		it.ForSale = true
		g.Items = append(g.Items, it)
	}
}

// shopFar is how far p is from the middle of the room r, twice (no
// halves): the goods are put nearest to it.
func shopFar(r Room, p Point) int {
	return max(abs(2*p.X-(2*r.X+r.W-1)), abs(2*p.Y-(2*r.Y+r.H-1)))
}

// entry returns the tile of the room i the door leads to.
func (g *Game) entry(i int, door Point) Point {
	r := g.Level.Rooms[i]
	return Point{min(max(door.X, r.X), r.X+r.W-1), min(max(door.Y, r.Y), r.Y+r.H-1)}
}

// keeperHome returns the place of a shopkeeper of the room i by the door:
// beside the tile the door leads to, along the wall, so that the way in
// stays open (as in Shiren); it says whether there is one.
func (g *Game) keeperHome(i int, door Point) (Point, bool) {
	r := g.Level.Rooms[i]
	e := g.entry(i, door)
	// Along the wall first, then the other tiles around the entry.
	side := []Point{{0, -1}, {0, 1}}
	if door.Y < r.Y || door.Y >= r.Y+r.H {
		side = []Point{{-1, 0}, {1, 0}}
	}
	around := append(side, Point{-1, -1}, Point{1, -1}, Point{-1, 1}, Point{1, 1},
		Point{0, -1}, Point{0, 1}, Point{-1, 0}, Point{1, 0})
	for _, d := range around {
		p := e.Add(d)
		if r.Contains(p) && g.free(p) && !g.isEntry(i, p) && !g.cutsShop(i, p) {
			return p, true
		}
	}
	return Point{}, false
}

// cutsShop says whether a shopkeeper on p, with the ones in the room i,
// would cut the room in parts, or a way in off it: three of them stood
// across a room three tiles high, by its three doors on one side, and no
// one could get in from there.
func (g *Game) cutsShop(i int, p Point) bool {
	r := g.Level.Rooms[i]
	walls := func(q Point) bool { return q == p || g.MonsterAt(q) != nil }
	var start []Point
	for _, d := range g.doors(i) {
		if e := g.entry(i, d); !walls(e) {
			start = append(start, e)
		}
	}
	if len(start) == 0 {
		return true
	}
	// From one way in, all of the room free (the other ways in too).
	seen := map[Point]bool{start[0]: true}
	for queue := []Point{start[0]}; len(queue) > 0; {
		q := queue[0]
		queue = queue[1:]
		for _, d := range around {
			n := q.Add(d)
			if !r.Contains(n) || seen[n] || walls(n) || !g.Level.At(n).Walkable() || !g.clearFrom(q, d) {
				continue
			}
			seen[n] = true
			queue = append(queue, n)
		}
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if q := (Point{x, y}); !seen[q] && !walls(q) && g.Level.At(q).Walkable() {
				return true
			}
		}
	}
	return false
}

// isEntry says whether p is a tile a door of the room i leads to.
func (g *Game) isEntry(i int, p Point) bool {
	return slices.ContainsFunc(g.doors(i), func(d Point) bool { return g.entry(i, d) == p })
}

// doors returns the doors of the room i: the walkable tiles of its wall.
func (g *Game) doors(i int) []Point {
	r := g.Level.Rooms[i]
	var doors []Point
	for y := r.Y - 1; y <= r.Y+r.H; y++ {
		for x := r.X - 1; x <= r.X+r.W; x++ {
			p := Point{x, y}
			if !r.Contains(p) && g.Level.At(p).Walkable() {
				doors = append(doors, p)
			}
		}
	}
	return doors
}

// inShop says whether p is in the shop of the floor.
func (g *Game) inShop(p Point) bool {
	return g.Shop != nil && g.Shop.Area.Contains(p)
}

// debt is what the player owes the shop: the items for sale it carries,
// and the goods it used.
func (g *Game) debt() int {
	n := 0
	if g.Shop != nil {
		n = g.Shop.Owed
	}
	for _, it := range g.Inventory {
		if it.ForSale {
			n += g.buyPrice(it)
		}
	}
	return n
}

// owe is the player using the goods it before paying (drunk, waved,
// thrown, ...; Shougo 2026-12-31: before, the shop wanted its money first):
// used, it is bought, its price as it was owed until the player pays, and
// what is left of it (the charges of a staff, an item that landed) is the
// player's. So a staff waved once cannot go back to the shop for the price
// of a charge.
func (g *Game) owe(it *Item) {
	if !it.ForSale {
		return
	}
	n := g.buyPrice(it)
	it.ForSale = false
	if g.Shop == nil {
		return
	}
	g.Shop.Owed += n
	if g.keepersCalm() {
		g.sayf("店主「%dG いただきます。お代は合わせて %dG です。」", n, g.debt())
	}
}

// sayBlocks is said as the shopkeepers stand in their doors.
const sayBlocks = "店主が入り口に立ちふさがった。"

// actKeeper is a turn of a shopkeeper not angry: it stands at its place
// inside, or in its door while the player owes the shop.
func (g *Game) actKeeper(m *Monster) {
	to := m.home
	if g.debt() > 0 && g.inShop(g.Player) {
		to = m.door
		// At once, as in Shiren: the player owing cannot slip out
		// before it gets there, only talk to it (talkTo).
		if m.Pos != to && !g.occupied(to) {
			m.Pos = to
			// (Once for all of them.)
			if !strings.Contains(g.Message, tr(sayBlocks)) {
				g.say(sayBlocks)
			}
			return
		}
	}
	if m.Pos != to {
		// A monster on its place, next to it: they change places (one in
		// the shop stood on it, the shopkeeper stayed at the way in, and
		// neither the player nor the monster could pass).
		if o := g.MonsterAt(to); o != nil && !o.Keeper && chebyshev(m.Pos, to) == 1 && g.clearFrom(m.Pos, to.Sub(m.Pos)) {
			o.Pos, m.Pos = m.Pos, to
			return
		}
		if !g.stepToward(m, to) {
			g.keeperSwap(m, to)
		}
	}
}

// keeperSwap: a shopkeeper with no step toward to changes places with an
// ally of the player next to it on a shorter way (Shougo 2026-12-18: an
// ally stood between the door and the keeper's place round a corner; the
// keeper stayed in the door, the player inside, till the wind).
func (g *Game) keeperSwap(m *Monster, to Point) {
	dist := g.distances(to, false)
	here, ok := g.index(m.Pos)
	if !ok || dist[here] < 0 {
		return
	}
	for _, d := range around {
		p := m.Pos.Add(d)
		i, ok := g.index(p)
		o := g.MonsterAt(p)
		if !ok || o == nil || !o.Ally || dist[i] < 0 || dist[i] >= dist[here] || !g.clearFrom(m.Pos, d) {
			continue
		}
		o.Pos, m.Pos = m.Pos, p
		return
	}
}

// keeperGoesBy says whether m is a calm shopkeeper that changes places with
// the player walking into it, as an ally does: the player owes nothing
// (Shougo 2026-12-31; before, only one on its way back to its place did,
// the player in its way).
func (g *Game) keeperGoesBy(m *Monster) bool {
	return m.Keeper && !m.Angry && g.debt() == 0 && g.bears(m, g.Player)
}

// talkTo is the player talking to the shopkeeper m, by walking into it
// owing something, or by the attack button: it asks to pay what the player
// owes; not while the player is unseen, nor with its mouth sealed (for the
// whole floor) and goods to put back: by either way (Shougo 2026-12-31: the
// attack button let it pay). What cannot be put back it may pay for, as it
// could only steal else (bound).
func (g *Game) talkTo(m *Monster) {
	if g.Unseen > 0 {
		// (Shougo 2026-12-21: unseen, the player cannot talk with it.)
		g.say("姿が見えないので、店主と話せない。")
		return
	}
	debt := g.debt()
	if debt == 0 {
		g.say(sayWelcome)
		return
	}
	if g.Sealed && slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.ForSale && !it.held() }) {
		g.say("口が封じられていて払えない。品物を床に戻せば通してくれる。")
		return
	}
	g.Prompt = &Prompt{
		Title:   trf("店主「お代は %dG です。」", debt),
		Choices: []string{phrase("払う"), phrase("やめる")},
		kind:    promptPay,
	}
}

// held says whether it does not come off for its curse: goods worn so
// cannot be put back.
func (it *Item) held() bool { return it.Equipped && it.Cursed }

// bound says whether the player owes for what it cannot put back: goods
// used, or worn and cursed.
func (g *Game) bound() bool {
	return g.Shop != nil && g.Shop.Owed > 0 ||
		slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.ForSale && it.held() })
}

// pay pays what the player owes, if it can.
func (g *Game) pay() {
	debt := g.debt()
	if g.Gold < debt {
		g.say("お金が足りない。")
		return
	}
	g.Gold -= debt
	g.Shop.Owed = 0
	for _, it := range g.Inventory {
		it.ForSale = false
	}
	g.joinArrows()
	// What was bought cost less.
	g.use(EffectBargain)
	g.sayf("%dG 払った。", debt)
	g.say(sayThanks)
}

// joinArrows joins the arrows carried of a kind: those bought with those
// the player had (each took a place of the inventory).
func (g *Game) joinArrows() {
	have := map[*ItemDef]*Item{}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool {
		if it.Def.Category != CategoryArrow || it.ForSale {
			return false
		}
		o := have[it.Def]
		if o == nil {
			have[it.Def] = it
			return false
		}
		o.Count += it.Count
		o.Equipped = o.Equipped || it.Equipped
		return true
	})
}

// offer is the player putting it down in the shop: the shopkeeper offers
// to buy it; not with the player's mouth sealed, as it cannot pay either
// (Shougo 2026-12-24: it sold its things for a shield, and then could not
// buy it), but to pay for what it cannot put back (bound).
func (g *Game) offer(it *Item) {
	if it.ForSale || sellPrice(it) == 0 || len(g.Shop.Keepers) == 0 || g.Shop.Keepers[0].Angry {
		return
	}
	if g.Sealed && !g.bound() {
		g.say("口が封じられていて売れない。")
		return
	}
	g.selling = it
	g.Prompt = &Prompt{
		Title:   trf("店主「%sを %dG で買い取りましょう。」", g.Name(it), sellPrice(it)),
		Choices: []string{phrase("売る"), phrase("売らない")},
		kind:    promptSell,
	}
}

// sell sells the item the shopkeeper offered to buy.
func (g *Game) sell() {
	it := g.selling
	g.selling = nil
	if it == nil || !slices.Contains(g.Items, it) || g.Shop == nil || g.Shop.Robbed {
		// (Stolen, or the shopkeeper angry: the monsters acted since it
		// asked, one of them sent the player out of the shop.)
		return
	}
	it.ForSale = true
	g.Gold += sellPrice(it)
	g.sayf("%sを %dG で売った。", g.Name(it), sellPrice(it))
}

// steal makes the player a thief, leaving the shop with what it owes or
// attacking a shopkeeper (as in Shiren): the shopkeepers get angry and
// sell no more (what the shop sold is anyone's, so the player owes them
// nothing), and they and their guards come after it.
func (g *Game) steal() {
	g.say(sayThief)
	g.Shop.Robbed = true
	if p := g.Prompt; p != nil && (p.kind == promptSell || p.kind == promptPay) {
		// (It asked before the monsters acted.)
		g.Prompt, g.selling = nil, nil
	}
	for _, k := range g.Shop.Keepers {
		k.Angry, k.Hunter, k.Dozing = true, true, false
	}
	g.closeShop()
	def := g.Shop.Def
	g.guardStairs(def.Keeper)
	if def.Guard == nil {
		return
	}
	for range between(g.rng, def.Guards[0], def.Guards[1]) {
		if m := g.spawnNear(def.Guard); m != nil {
			m.Hunter = true
		}
	}
	g.say("番犬が放たれた！")
}

// stairsGuards is how many shopkeepers stand around the stairs at most
// when the player becomes a thief.
const stairsGuards = 4

// guardStairs puts up to stairsGuards angry shopkeepers of def on the
// tiles around the stairs with no creature (Shougo 2026-11-29, as Shiren
// 6's 盗賊番: some four, fewer with monsters there). They do not act on
// the turn they come: a thief on the stairs can still go down.
func (g *Game) guardStairs(def *MonsterDef) {
	if def == nil || g.Stairs == (Point{-1, -1}) {
		return
	}
	n := 0
	for _, d := range around {
		p := g.Stairs.Add(d)
		if n >= stairsGuards || !g.Level.At(p).Walkable() || g.occupied(p) || p == g.Player {
			continue
		}
		m := newMonster(def)
		m.Pos, m.Spawned = p, true
		m.Keeper, m.Angry, m.Hunter, m.waits = true, true, true, true
		g.Monsters = append(g.Monsters, m)
		n++
	}
	if n > 0 {
		g.say("階段の周りに店主が現れた！")
	}
}

// spawnNear puts a monster of def on a tile with no creature a few tiles
// from the player (guards after a thief), and returns it (nil if there is
// none). An item there is no obstacle: a shop full of goods has room for
// the guards.
func (g *Game) spawnNear(def *MonsterDef) *Monster {
	for range 200 {
		p := g.Player.Add(Point{g.rng.IntN(13) - 6, g.rng.IntN(13) - 6})
		if !g.Level.At(p).Walkable() || g.occupied(p) || chebyshev(p, g.Player) < 3 {
			continue
		}
		m := newMonster(def)
		m.Pos, m.Spawned = p, true
		g.Monsters = append(g.Monsters, m)
		return m
	}
	return nil
}

// enterShop greets the player coming into the shop, and makes it a thief
// going out of it with what it owes, however it moved (walking, sent by a
// staff or a trap). (It went by the rooms entered: the doorway of the
// shop's room is of the room, not of the shop, and a player walked out of
// it, or was swapped out, with goods, no thief, 2026-12-05.)
func (g *Game) enterShop(wasIn bool) {
	in := g.inShop(g.Player)
	switch {
	case in && !wasIn && g.keepersCalm():
		g.sayf("%sだ。", g.Shop.Def.Name)
		g.say(sayWelcome)
	case !in && wasIn && g.debt() > 0:
		g.steal()
	}
}

// keepersCalm says whether the shop has shopkeepers, and none is angry.
func (g *Game) keepersCalm() bool {
	return g.Shop != nil && len(g.Shop.Keepers) > 0 && !g.Shop.Keepers[0].Angry
}

// shopOpen says whether the player is in a shop that trades: its
// shopkeepers are there, and none is angry.
func (g *Game) shopOpen() bool {
	return g.keepersCalm() && g.inShop(g.Player)
}

// priceCandidates returns the names of the kinds an unidentified item it
// may be by its price, as a player who knows the prices of the kinds
// reckons in a shop: the kinds of its category of the same price, not
// identified yet.
func (g *Game) priceCandidates(it *Item) []string {
	var names []string
	for _, def := range g.priceKinds(it.Def) {
		names = append(names, def.Name)
	}
	return names
}

// priceKinds are the kinds not identified of the category and the price of
// def.
func (g *Game) priceKinds(def *ItemDef) []*ItemDef {
	var kinds []*ItemDef
	for _, k := range g.Dungeon.Items {
		if k.Category == def.Category && k.Price == def.Price && !g.identified[k.ID] {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// tellByPrice identifies the kinds whose price leaves one candidate
// (Shougo 2026-12-24: the player had to read it off the description): of
// the prices seen in a shop, there or out of it once the other candidates
// are identified, and of the goods in sight in the shop the player is in.
func (g *Game) tellByPrice() {
	var told []*Item
	tell := func(it *Item) {
		if def := it.Def; def.Price > 0 && !g.identified[def.ID] && len(g.priceKinds(def)) == 1 {
			told = append(told, it)
		}
	}
	for id := range g.priced {
		if def := g.Dungeon.Item(id); def != nil {
			tell(&Item{Def: def})
		}
	}
	if g.shopOpen() {
		for _, it := range g.Items {
			if it.ForSale && it.Mimic == nil && g.inShop(it.Pos) && g.sees(g.Player, it.Pos) {
				tell(it)
			}
		}
	}
	slices.SortFunc(told, func(a, b *Item) int { return strings.Compare(a.Def.ID, b.Def.ID) })
	for _, it := range told {
		if g.identified[it.Def.ID] {
			continue
		}
		g.say("値段からの候補が1つに決まった。")
		g.identify(it)
	}
}

// showsBargain identifies a bracelet of 値切り the player wears in a shop
// whose goods it sees: their prices fell (Shougo 2026-12-24: a bracelet
// that changes a number of the screen is known by it). It wears only by
// paying less (pay).
func (g *Game) showsBargain() {
	b := g.bracelet(EffectBargain)
	if b == nil || g.identified[b.Def.ID] || !g.shopOpen() {
		return
	}
	if slices.ContainsFunc(g.Items, func(it *Item) bool {
		return it.ForSale && it.Mimic == nil && g.sees(g.Player, it.Pos)
	}) {
		g.identify(b)
	}
}

// shopInfo returns the lines of the description of it about a shop: its
// price for sale, or what the shop the player is in pays for it; and, not
// identified, the kinds it may be by that price.
func (g *Game) shopInfo(it *Item) []string {
	var lines []string
	switch {
	case it.ForSale:
		lines = append(lines, trf("値段 %dG（店の商品）", g.buyPrice(it)))
	case g.shopOpen() && sellPrice(it) > 0:
		lines = append(lines, trf("売値 %dG（値段 %dG）", sellPrice(it), price(it)))
	case g.priced[it.Def.ID] && it.Def.Price > 0:
		// The price seen in a shop before (Claude's playtest,
		// 2026-12-24: gone from here on leaving it).
		lines = append(lines, trf("店で見た値段 %dG", it.Def.Price))
	default:
		return nil
	}
	if !g.identified[it.Def.ID] && it.Def.Price > 0 {
		lines = append(lines, trf("値段からの候補：%s", strings.Join(g.priceCandidates(it), tr("、"))))
	}
	return lines
}

// provoke angers the shopkeepers at an attack on one of them (a blow, a
// staff, a thing thrown): all of the shop's fight the player from then
// on. Not a theft (Shougo 2026-12-04: that was too hard): the player is a
// thief only leaving the shop, or the floor, with goods (enterShop,
// descend); the goods are for sale still, and there is no paying now.
func (g *Game) provoke(m *Monster) {
	if !m.Keeper || m.Angry || g.Shop == nil {
		return
	}
	g.say("店主を怒らせてしまった！")
	for _, k := range g.Shop.Keepers {
		k.Angry, k.Hunter, k.Dozing = true, true, false
	}
}

// closeShop is the shop without shopkeepers, or with them angry: what it
// sold is anyone's.
func (g *Game) closeShop() {
	g.Shop.Owed = 0
	for _, it := range g.Items {
		it.ForSale = false
	}
	for _, it := range g.Inventory {
		it.ForSale = false
	}
}
