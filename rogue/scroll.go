package rogue

import (
	"slices"
)

// The scrolls of the second batch (Shougo, 2026-11-25: more scrolls than
// Shiren 6). Those that act on the enemies reach those of the room, or
// those next to the player in a corridor (enemiesAround), as the scrolls
// of a bolt do; those that ask for an item ask after the scroll is read,
// as 識別 does (the scroll is gone either way).

// The prompts of the scrolls that ask for an item.
const (
	promptOnigiri = "onigiri"
	promptPotUp   = "pot up"
	promptSuck    = "suck"
	promptBless   = "bless"
	promptPlate   = "plate"
	// The scrolls of 武器強化 and 盾強化 (Shougo 2026-12-06: the one
	// equipped only, before).
	promptUpWeapon = "up weapon"
	promptUpShield = "up shield"
)

// slash is the scroll of 斬撃: n damage to each enemy around, from the
// player (its EXP, when one dies). The weakness of the player (仙) does
// not lessen it: it is the scroll's.
func (g *Game) slash(n int) {
	ms := g.enemiesAround()
	if len(ms) == 0 {
		g.say("何も起こらなかった。")
		return
	}
	g.say("真空の刃が敵を切り裂いた！")
	for _, m := range ms {
		if !slices.Contains(g.Monsters, m) {
			// (One that split or died of another already.)
			continue
		}
		m.Dozing = false
		g.provoke(m)
		k := g.harm(m, n)
		m.lose(k)
		g.sayf("%sに%dのダメージ。", m.called(), k)
		g.stands(m, nil, true, true)
	}
}

// wipe is the scroll of 全滅: the enemies around die, their EXP to the
// player; a shopkeeper (or a guard) is not touched, angry or not.
func (g *Game) wipe() {
	var ms []*Monster
	for _, m := range g.enemiesAround() {
		if !m.Keeper {
			ms = append(ms, m)
		}
	}
	if len(ms) == 0 {
		g.say("何も起こらなかった。")
		return
	}
	for _, m := range ms {
		if slices.Contains(g.Monsters, m) {
			g.kill(m, nil, true, true)
		}
	}
}

// clearTraps is the scroll of 罠消し: every trap of the floor is gone,
// found or not.
func (g *Game) clearTraps() {
	if len(g.Traps) == 0 {
		g.say("何も起こらなかった。")
		return
	}
	g.Traps = nil
	g.say("フロアの罠がすべて消えた。")
}

// seer is the scroll of 千里眼: the player senses the monsters of the
// floor until it leaves it (as a bracelet of sensing of the whole floor).
func (g *Game) seer() {
	g.Seer = true
	g.say("フロアの敵の気配が分かるようになった。")
}

// gather is the scroll of 道具寄せ: the items of the floor (not the goods
// of a shop) come to the tiles around the player, nearest first; those
// with no room left stay where they are.
func (g *Game) gather() {
	if g.gatherItems() == 0 {
		g.say("何も起こらなかった。")
		return
	}
	g.say("フロアの道具が引き寄せられた。")
}

// gatherItems brings the items of the floor (not goods, nor one stuck)
// to the nearest free tiles around the player, the nearest first, and
// says how many came.
func (g *Game) gatherItems() int {
	var its []*Item
	for _, it := range g.Items {
		if !it.ForSale && !it.Stuck && chebyshev(it.Pos, g.Player) > 0 {
			its = append(its, it)
		}
	}
	slices.SortStableFunc(its, func(a, b *Item) int { return chebyshev(a.Pos, g.Player) - chebyshev(b.Pos, g.Player) })
	moved := 0
	for _, it := range its {
		// (Its own tile is free while it moves.)
		from := it.Pos
		it.Pos = Point{-1, -1}
		p, ok := g.freeFloor(g.Player)
		if !ok || chebyshev(p, g.Player) >= chebyshev(from, g.Player) {
			it.Pos = from
			continue
		}
		it.Pos = p
		moved++
	}
	return moved
}

// freeFloor returns the nearest tile to p on which an item may lie: the
// floor (no water, no rock), no stairs, no item.
func (g *Game) freeFloor(p Point) (Point, bool) {
	return g.nearest(p, 0, func(q Point) bool {
		_, taken := g.ItemAt(q)
		return !taken && g.Level.At(q).Walkable() && !g.stairsAt(q)
	})
}

// nearest returns the tile nearest to p that ok says will do, r tiles off
// or more: ring by ring, each from its top left.
func (g *Game) nearest(p Point, r int, ok func(Point) bool) (Point, bool) {
	for ; r < max(g.Level.W, g.Level.H); r++ {
		for y := -r; y <= r; y++ {
			for x := -r; x <= r; x++ {
				if q := p.Add(Point{x, y}); chebyshev(p, q) == r && ok(q) {
					return q, true
				}
			}
		}
	}
	return Point{}, false
}

// lost is the scroll of 迷子: the player is sent somewhere on the floor
// (leaving a shop unpaid is theft, as with a warp).
func (g *Game) lost() {
	g.warpAway()
}

// A scroll that chooses (Shougo, 2026-11-27) lists every item carried,
// whatever it does: unknown, the scroll must not tell by its choices.
// One it cannot work on (nor the goods of a shop) does nothing, but the
// scroll is known then too (Shougo 2026-12-24: it was gone, and the player
// none the wiser). Known, it lists the kinds of items it works on
// (Claude's playtest, 2026-12-24: 17 items to choose the one weapon
// from).
type chooser struct {
	title string
	// fits says whether it works on items of the kind of it, by what the
	// player sees: not what is not known of the item.
	fits func(it *Item) bool
	// valid says whether it works on the item.
	valid func(g *Game, it *Item) bool
	apply func(g *Game, it *Item)
}

// choosesOnly say what the scrolls that choose work on: told when one did
// nothing (Claude's playtest, 2026-12-24: the scroll was gone, and nothing
// told why).
var choosesOnly = map[string]string{
	promptOnigiri:   phrase("装備中の物は、おにぎりにできない。"),
	promptPotUp:     phrase("壺にしか効かない。"),
	promptSuck:      phrase("中身の入った壺にしか効かない。"),
	promptBless:     phrase("お金と矢と、もう祝福された物には効かない。"),
	promptPlate:     phrase("効くのは、印の枠が空いていてサビよけのない武器か盾と、ひびの入った腕輪だけ。"),
	promptSlot:      phrase("武器と盾にしか効かない（印の枠は 10 まで）。"),
	promptUncurse:   phrase("お金と矢には効かない。"),
	promptEraseItem: phrase("印の付いた武器か盾にしか効かない。"),
	promptUpWeapon:  phrase("武器にしか効かない。"),
	promptUpShield:  phrase("盾にしか効かない。"),
}

// promptEraseItem asks for the item of the scroll of 印消し, and then
// promptErase for its seal (seals.go).
const promptEraseItem = "erase item"

var choosers = map[string]chooser{
	promptOnigiri: {phrase("どれをおにぎりにする？"), func(it *Item) bool { return !it.Equipped }, func(g *Game, it *Item) bool { return !it.Equipped && g.Dungeon.plainOnigiri() != nil }, (*Game).toOnigiri},
	promptPotUp:   {phrase("どの壺を大きくする？"), isPot, func(g *Game, it *Item) bool { return it.Def.Category == CategoryPot }, (*Game).potUp},
	promptSuck: {phrase("どの壺の中身を出す？"), isPot, func(g *Game, it *Item) bool {
		return it.Def.Category == CategoryPot && len(it.Contents) > 0
	}, (*Game).suckOut},
	promptBless: {phrase("どれを祝福する？"), (*Item).cursable, func(g *Game, it *Item) bool { return it.cursable() && !it.Blessed }, (*Game).bless},
	promptPlate: {phrase("どれをメッキする？"), func(it *Item) bool { return it.upgradable() || it.Def.Category == CategoryBracelet }, func(g *Game, it *Item) bool {
		if it.Def.Category == CategoryBracelet {
			return it.Cracks > 0
		}
		return it.upgradable() && len(it.Seals) < it.slots() && !g.hasNoRust(it)
	}, (*Game).plate},
	promptSlot: {phrase("どれの印の枠を増やす？"), (*Item).upgradable, func(g *Game, it *Item) bool {
		return it.upgradable() && it.slots() < maxSlots
	}, (*Game).addSlot},
	// (Any that can be cursed: not cursed, it says so.)
	promptUncurse:   {phrase("どれの呪いを解く？"), (*Item).cursable, func(g *Game, it *Item) bool { return it.cursable() }, (*Game).uncurseOne},
	promptEraseItem: {phrase("どれの印を消す？"), (*Item).upgradable, func(g *Game, it *Item) bool { return it.upgradable() && len(it.Seals) > 0 }, nil},
	promptUpWeapon:  {phrase("どの武器を強化する？"), func(it *Item) bool { return it.Def.Category == CategoryWeapon }, func(g *Game, it *Item) bool { return it.Def.Category == CategoryWeapon }, nil},
	promptUpShield:  {phrase("どの盾を強化する？"), func(it *Item) bool { return it.Def.Category == CategoryShield }, func(g *Game, it *Item) bool { return it.Def.Category == CategoryShield }, nil},
}

// isPot says whether it is a pot.
func isPot(it *Item) bool { return it.Def.Category == CategoryPot }

// ask asks for an item carried, for the scroll read that chooses, of
// kind; it says whether there is any.
func (g *Game) ask(scroll *Item, kind string) bool {
	c := choosers[kind]
	p := &Prompt{Title: c.title, kind: kind}
	known := g.identified[scroll.Def.ID]
	for i, it := range g.Inventory {
		if known && (it.ForSale || !c.fits(it)) {
			continue
		}
		p.Choices = append(p.Choices, g.Entry(it))
		p.items = append(p.items, i)
		p.targets = append(p.targets, it)
	}
	if len(p.Choices) == 0 {
		return false
	}
	g.Prompt = p
	return true
}

// chosen is it chosen for the scroll of the prompt p: its effect, if it
// works on it; the scroll is known then.
func (g *Game) chosen(p *Prompt, it *Item) {
	c := choosers[p.kind]
	if !slices.Contains(g.Inventory, it) {
		g.say("それはもう手元にない。")
		return
	}
	if it.ForSale || !c.valid(g, it) {
		g.used(p)
		g.say("何も起こらなかった。")
		if it.ForSale {
			g.say("店の品には効かない。")
		} else {
			g.say(choosesOnly[p.kind])
		}
		return
	}
	if p.kind == promptEraseItem {
		g.askSeal(it, p.scroll)
		return
	}
	if p.kind == promptUpWeapon || p.kind == promptUpShield {
		g.upgradeItem(it, p.upgrade, p.lucky)
		g.used(p)
		return
	}
	c.apply(g, it)
	g.used(p)
}

// plainOnigiri returns the kind of the onigiri: the food of the effect
// 満腹 that fills least, or nil.
func (d *Dungeon) plainOnigiri() *ItemDef {
	var o *ItemDef
	for _, def := range d.Items {
		if def.Category == CategoryFood && def.Effect == EffectFood && (o == nil || def.Strength < o.Strength) {
			o = def
		}
	}
	return o
}

// toOnigiri turns it, carried, into an onigiri (a mimic hidden as it
// too: it is gone).
func (g *Game) toOnigiri(it *Item) {
	o := g.Dungeon.plainOnigiri()
	name := g.Name(it)
	*it = Item{Def: o, Glyph: o.Glyph}
	g.sayf("%sがおにぎりになった。", name)
}

// potUp makes the pot it hold one more.
func (g *Game) potUp(it *Item) {
	it.Charges++
	g.sayf("%sが大きくなった。", g.Name(it))
}

// suckOut takes everything out of the pot it, to the tiles around the
// player (a pot of 合成 or 普通 too); those with no room left are lost.
// The pot keeps its size.
func (g *Game) suckOut(it *Item) {
	for _, in := range it.Contents {
		p, ok := g.freeFloor(g.Player)
		if !ok {
			g.sayf("%sは消えてしまった。", g.Name(in))
			continue
		}
		in.Pos = p
		g.Items = append(g.Items, in)
	}
	it.Contents = nil
	g.sayf("%sの中身が飛び出した。", g.Name(it))
}

// bless blesses it; a cursed item loses its curse instead (an item is
// never both).
func (g *Game) bless(it *Item) {
	it.CurseTold = true
	if it.Cursed {
		it.Cursed = false
		g.sayf("%sの呪いが解けた。", g.Name(it))
		return
	}
	it.Blessed = true
	g.sayf("%sは祝福された。", g.Name(it))
}

// plate puts 錆 on it (Shougo, 2026-11-27: 錆止め is a seal, as in
// Shiren 6; 錆 does not add up, and its risk is a monster of rust taking
// it away); a bracelet, its cracks go (Shougo 2026-11-30: the scroll of
// メッキ mends too, as in Asuka, so that it is never of no use).
func (g *Game) plate(it *Item) {
	if it.Def.Category == CategoryBracelet {
		it.Cracks = 0
		g.sayf("%sのひびが直った。", g.Name(it))
		return
	}
	it.Seals = append(it.Seals, "錆")
	g.sayf("%sにサビよけの印が付いた。", g.Name(it))
}

// hasNoRust says whether it has サビよけ, as a seal or born with it.
func (g *Game) hasNoRust(it *Item) bool {
	for _, glyph := range append([]string{it.Def.Seal}, it.Seals...) {
		if s := g.Dungeon.SealOn(glyph, it.Def.Category); s != nil && s.Effect == SealNoRust {
			return true
		}
	}
	return false
}

// gatherFoes is the scroll of 引き寄せ (Shougo, 2026-11-27): the enemies of
// the floor (not a shopkeeper, angry or not) come to the tiles around the
// player, the nearest first, each where it can stand; those with no room
// left stay. Asleep, they stay asleep. The items of the floor come too, as
// by the scroll of 道具寄せ (Shougo 2026-12-06: else a scroll of harm
// only).
func (g *Game) gatherFoes() {
	var ms []*Monster
	for _, m := range g.Monsters {
		if m.hostile() && !m.Keeper && chebyshev(m.Pos, g.Player) > 1 {
			ms = append(ms, m)
		}
	}
	slices.SortStableFunc(ms, func(a, b *Monster) int { return chebyshev(a.Pos, g.Player) - chebyshev(b.Pos, g.Player) })
	moved := 0
	for _, m := range ms {
		if p, ok := g.nearFor(m, g.Player); ok && chebyshev(p, g.Player) < chebyshev(m.Pos, g.Player) {
			m.Pos = p
			moved++
		}
	}
	items := g.gatherItems()
	switch {
	case moved > 0 && items > 0:
		g.say("フロアの敵と道具が引き寄せられた！")
	case moved > 0:
		g.say("フロアの敵が引き寄せられた！")
	case items > 0:
		g.say("フロアの道具が引き寄せられた。")
	default:
		g.say("何も起こらなかった。")
	}
}

// nearFor returns the nearest tile to p (not p) where m can stand, with
// no creature on it.
func (g *Game) nearFor(m *Monster, p Point) (Point, bool) {
	return g.nearest(p, 1, func(q Point) bool { return g.passable(m, q) && !g.occupied(q) })
}

// trouble is the scroll of 救い (Shougo, 2026-11-27): the HP comes back
// in full, and one of the troubles the player is in, at random, is
// solved.
func (g *Game) trouble() {
	g.HP = g.MaxHP
	g.say("HPが全回復した。")
	var fixes []func()
	if adjacent := g.adjacentEnemies(); len(adjacent) >= 2 {
		fixes = append(fixes, func() { g.bind(adjacent) })
	}
	if c := g.fullnessCap(); g.Fullness*2 <= c && g.Fullness < c {
		fixes = append(fixes, func() {
			g.Fullness, g.hunger = c, 0
			g.say("お腹がいっぱいになった。")
		})
	}
	var cursed []*Item
	for _, it := range g.Inventory {
		if it.Equipped && it.Cursed {
			cursed = append(cursed, it)
		}
	}
	if len(cursed) > 0 {
		fixes = append(fixes, func() {
			for _, it := range g.Inventory {
				if it.Equipped {
					it.Cursed, it.CurseTold = false, true
				}
			}
			g.say("装備の呪いが解けた。")
		})
	}
	if g.badStates() {
		fixes = append(fixes, g.cure)
	}
	if g.Strength < g.MaxStrength {
		fixes = append(fixes, func() {
			g.Strength = g.MaxStrength
			g.say("ちからが元に戻った。")
		})
	}
	if len(fixes) > 0 {
		fixes[g.rng.IntN(len(fixes))]()
	}
}

// bind binds the monsters ms (かなしばり).
func (g *Game) bind(ms []*Monster) {
	for _, m := range ms {
		m.Bound = boundTurns
		m.Dozing = false
	}
	g.say("敵がかなしばりになった！")
}

// adjacentEnemies are the enemies next to the player (those hidden in
// the walls too).
func (g *Game) adjacentEnemies() []*Monster {
	var ms []*Monster
	for _, m := range g.Monsters {
		if m.hostile() && !magicProof(m) && chebyshev(m.Pos, g.Player) == 1 {
			ms = append(ms, m)
		}
	}
	return ms
}

// bindAround is the scroll of 金縛り (Shougo, 2026-11-27: the binding of
// 救い): the enemies next to the player are bound.
func (g *Game) bindAround() {
	ms := g.adjacentEnemies()
	if len(ms) == 0 {
		g.say("何も起こらなかった。")
		return
	}
	g.bind(ms)
}

// badStates says whether the player is in a bad state (those 予防 wards
// off; 睡眠 and 口封じ keep it from reading a scroll anyway).
func (g *Game) badStates() bool {
	return g.Confused > 0 || g.Slowed > 0 || g.Blind > 0 || g.Webbed > 0 || g.AttackDown > 0 || g.DefenseDown > 0
}

// cure takes the bad states of the player away.
func (g *Game) cure() {
	g.Confused, g.Slowed, g.Blind, g.Webbed, g.AttackDown, g.DefenseDown = 0, 0, 0, 0, 0, 0
	g.say("体の調子が元に戻った。")
}

// powerUpRate is the damage (%) of a blow of the player powered up.
const powerUpRate = 150

// powerUp is the scroll of パワーアップ (Shougo, 2026-11-27): n turns (50)
// of blows of 1.5 times the damage.
func (g *Game) powerUp(n int) {
	g.PowerUp = n
	g.say("力がみなぎってきた！")
}

// prevent is the scroll of 予防 (Shougo, 2026-11-27): the bad states pass,
// and none comes on the player for the floor.
func (g *Game) prevent() {
	if g.badStates() {
		g.cure()
	}
	g.Prevent = true
	g.say("悪い状態を防ぐようになった。")
}

// prevents says, with the ward of 予防, that the state e does not come on
// the player (a good one, as 倍速, does).
func (g *Game) prevents(e MagicEffect) bool {
	if !g.Prevent || !slices.Contains([]MagicEffect{MagicConfuse, MagicSlow, MagicSleep, MagicSeal, MagicBlind, MagicBind, MagicPoison}, e) {
		return false
	}
	g.say("予防の力で防いだ。")
	return true
}

// zowa is the scroll of 同士討ち (Shougo, 2026-11-27: the enemies next to
// the player, as 金縛り): for n turns (10), they attack the other way
// (actZowa).
func (g *Game) zowa(n int) {
	ms := g.adjacentEnemies()
	if len(ms) == 0 {
		g.say("何も起こらなかった。")
		return
	}
	for _, m := range ms {
		m.Zowa = n
	}
	g.say("敵は同士討ちしている……。")
}

// zowaPasses is a turn passing for the monsters of 同士討ち.
func (g *Game) zowaPasses() {
	for _, m := range g.Monsters {
		if m.Zowa > 0 {
			m.Zowa--
		}
	}
}

// actZowa is a turn of the enemy m of 同士討ち: no
// ability; next to the player, it attacks the tile on its other side
// (another monster there takes the blow, but a shopkeeper not angry); else
// it comes on.
func (g *Game) actZowa(m *Monster) bool {
	for _, d := range around {
		if m.Pos.Add(d) != g.Player || !g.clearFrom(m.Pos, d) {
			continue
		}
		back := Point{-d.X, -d.Y}
		if f := g.MonsterAt(m.Pos.Add(back)); f != nil && (!f.Keeper || f.Angry) && g.clearFrom(m.Pos, back) {
			g.hitMonster(m, f)
			return true
		}
		if g.sees(g.Player, m.Pos) {
			g.sayf("%sはそっぽを向いて攻撃した。", m.called())
		}
		return true
	}
	m.target, m.hasTarget = g.Player, true
	g.stepToward(m, m.target)
	return false
}

// bigRoom is the scroll of 大部屋: the floor is one big room, but for its
// edge and its water. The shopkeepers come by the stairs, the first on
// them while the player owes the shop (Shougo, 2026-11-27: before the
// player, even on them), and the shop is the whole floor; a monster
// house, too.
func (g *Game) bigRoom() {
	l := g.Level
	r := Room{X: 1, Y: 1, W: l.W - 2, H: l.H - 2}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if p := (Point{x, y}); l.At(p) != TileWater && l.At(p) != TileRoom {
				l.set(p, TileRoom)
			}
		}
	}
	l.Rooms, l.Maze = []Room{r}, false
	if g.House >= 0 {
		g.House = 0
	}
	g.say("フロアが大部屋になった！")
	if g.Shop != nil {
		g.Shop.Room, g.Shop.Area = 0, r
		g.keepersToStairs()
	}
	g.look()
}

// keepersToStairs moves the shopkeepers not angry by the stairs (a big
// room): the first on them if the player owes (the player, there, steps
// aside), the others next to them; that is their place from then on, the
// stairs their door.
func (g *Game) keepersToStairs() {
	owes := g.debt() > 0
	for i, m := range g.Shop.Keepers {
		if m.Angry || !slices.Contains(g.Monsters, m) {
			continue
		}
		to := g.Stairs
		if i > 0 || !owes {
			p, ok := g.nearFor(m, g.Stairs)
			if !ok {
				continue
			}
			to = p
		}
		if to == g.Player {
			if p, ok := g.stepAside(); ok {
				g.Player = p
				g.loosened()
				g.leaveFootprint(p)
			}
		}
		if o := g.MonsterAt(to); o != nil && o != m {
			if p, ok := g.nearFor(o, to); ok {
				o.Pos = p
			}
		}
		m.Pos, m.door, m.home = to, g.Stairs, to
	}
	if len(g.Shop.Keepers) == 0 {
		// (None left, the goods carried unpaid: 果て 30F, 2026-12-21,
		// the bot read it so and Keepers[0] panicked.)
		return
	}
	if k := g.Shop.Keepers[0]; owes && k.Pos == g.Stairs {
		// Its place is still by the stairs, once paid: a tile none of
		// the others stands on (it stayed on the stairs, its place
		// taken, and nobody could go down).
		if p, ok := g.nearFor(k, g.Stairs); ok {
			k.home = p
		}
	}
}

// stepAside is the nearest tile the player may be moved to: a floor with
// no creature, no item, no trap and no stairs.
func (g *Game) stepAside() (Point, bool) {
	return g.nearest(g.Player, 1, func(q Point) bool {
		_, taken := g.ItemAt(q)
		return !taken && g.Level.At(q).Walkable() && !g.stairsAt(q) && !g.occupied(q) && g.TrapAt(q) == nil
	})
}

// monsterRoom is the scroll of 魔物部屋 (Shougo, 2026-11-27: for EXP and
// items): the room the player is in becomes the monster house of the
// floor, its monsters asleep and its items, no traps. Not in a corridor,
// nor in a shop.
func (g *Game) monsterRoom() {
	i := g.Level.RoomAt(g.Player)
	if i < 0 || g.inShop(g.Player) {
		g.say("何も起こらなかった。")
		return
	}
	g.House, g.houseFound = i, true
	g.houseKind = g.specialHouse(g.rng, g.Dungeon.Rules.SpecialHouseScroll)
	g.stockHouse(g.rng, i, false)
	g.say(g.houseName())
}

// curseCarried is the scroll of 呪い (Shougo, 2026-11-27: with 呪い力): n
// of the items carried (3), at random, are cursed, equipped or not (a
// blessed one loses its blessing instead).
func (g *Game) curseCarried(n int) {
	done := false
	for range max(n, 1) {
		var can []*Item
		for _, it := range g.Inventory {
			if !it.Cursed && it.cursable() && !it.ForSale {
				can = append(can, it)
			}
		}
		if len(can) == 0 {
			break
		}
		done = true
		g.curseShown(can[g.rng.IntN(len(can))])
	}
	if !done {
		g.say("何も起こらなかった。")
	}
}

// trapsAround is the scroll of 罠 (Shougo, 2026-11-27: for the traps, and
// with 罠使い): traps of the floor's kinds on the tiles around the player
// where one may lie, found (seen).
func (g *Game) trapsAround() {
	d := g.Dungeon
	n := 0
	if !anyOn(d.TrapRows, g.Depth) {
		g.say("何も起こらなかった。")
		return
	}
	for _, dir := range around {
		p := g.Player.Add(dir)
		def := d.Trap(pick(g.rng, d.TrapRows, g.Depth))
		if def == nil || !g.Level.At(p).Walkable() || !g.trapSpot(p, def) || g.inShop(p) {
			continue
		}
		g.layTrap(&Trap{Def: def, Pos: p, Found: true})
		n++
	}
	if n == 0 {
		g.say("何も起こらなかった。")
		return
	}
	g.say("周りに罠ができた！")
}

// moreTraps is the scroll of 罠増やし (Shougo, 2026-12-28): n more traps of
// the floor's kinds in its rooms, as those of a new floor (placeTraps), but
// found (seen). Where a tile takes none, another is tried.
func (g *Game) moreTraps(n int) {
	d := g.Dungeon
	laid := 0
	if anyOn(d.TrapRows, g.Depth) && len(g.Level.Rooms) > 0 {
		rooms := make([]int, len(g.Level.Rooms))
		for i := range rooms {
			rooms[i] = i
		}
		for range 5 * n {
			if laid == n {
				break
			}
			p := g.spot(g.rng, rooms)
			def := d.Trap(pick(g.rng, d.TrapRows, g.Depth))
			if def == nil || !g.trapSpot(p, def) || g.inShop(p) {
				continue
			}
			g.layTrap(&Trap{Def: def, Pos: p, Found: true})
			laid++
		}
	}
	if laid == 0 {
		g.say("何も起こらなかった。")
		return
	}
	g.say("フロアに罠が増えた！")
}

// sanctuary says whether a scroll of 聖域 lies on p.
func (g *Game) sanctuary(p Point) bool {
	it, ok := g.ItemAt(p)
	return ok && it.Mimic == nil && it.Def.Effect == EffectSanctuary
}

// actSanctuary is a turn of the enemy m while the player stands on a
// scroll of 聖域: it attacks no one but an ally next to it, uses no
// ability on the player, and comes on.
func (g *Game) actSanctuary(m *Monster) bool {
	if g.attackAlly(m) {
		return true
	}
	if chebyshev(m.Pos, g.Player) > 1 {
		m.target, m.hasTarget = g.Player, true
		g.stepToward(m, m.target)
	}
	return false
}
