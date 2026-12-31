package rogue

import (
	"math"
	"slices"
)

// call wakes the monsters of the floor for the player wearing a bracelet
// of 魔物呼び: they come for it (act), and new ones come twice as often
// (linger). Not the allies nor a calm shopkeeper.
func (g *Game) call() {
	if !g.wears(EffectCall) {
		return
	}
	var woken []*Monster
	for _, m := range g.Monsters {
		if m.Dozing && !m.Ally && !(m.Keeper && !m.Angry) {
			m.Dozing = false
			woken = append(woken, m)
			g.use(EffectCall)
		}
	}
	g.sayWoken(woken...)
}

// leap is the player wearing a bracelet of 転移 sent somewhere on the
// floor, a turn in a hundred its strength; leaving a shop with what is not
// paid for is theft. It says whether it leapt.
func (g *Game) leap() bool {
	b := g.bracelet(EffectLeap)
	if b == nil || g.rng.IntN(100) >= b.Def.Strength {
		return false
	}
	g.use(EffectLeap)
	g.say("高く飛び上がった！")
	g.warpAway()
	return true
}

// warpAway sends the player to a tile of a room of the floor; leaving a
// shop with what is not paid for is theft.
func (g *Game) warpAway() {
	if g.grounded() {
		return
	}
	wasInShop, from := g.inShop(g.Player), g.Player
	g.warp()
	if g.Player == from {
		g.say("しかし何も起こらなかった。")
		return
	}
	g.say("どこかへ飛ばされた。")
	if wasInShop && !g.inShop(g.Player) && g.debt() > 0 {
		g.steal()
	}
}

// blast is the player wearing a bracelet of 爆発 blowing up, a turn in a
// hundred its strength (Shougo): its HP halves; the monsters around are
// gone (no EXP), an ally's HP halves, a shopkeeper's too and it is an
// attack on it; the items on the floor around (and under it) are gone;
// the walls around crumble (not the edge of the floor). It says whether
// it blew up.
func (g *Game) blast() bool {
	b := g.bracelet(EffectBlast)
	if b == nil || g.rng.IntN(100) >= b.Def.Strength {
		return false
	}
	g.use(EffectBlast)
	g.say("腕輪が爆発した！")
	g.showBlast(g.Player)
	if g.Unhurt == 0 && !g.scented(EffectIncenseFire) {
		g.HP = max((g.HP+1)/2, 1)
		g.say("HPが半分になった。")
	}
	g.grillCarried()
	g.event("blast")
	var gone []*Monster
	for _, m := range slices.Clone(g.Monsters) {
		if chebyshev(m.Pos, g.Player) != 1 {
			continue
		}
		switch {
		case m.Ally, m.Keeper:
			if m.Unhurt == 0 && !g.scented(EffectIncenseFire) {
				m.HP = max((m.HP+1)/2, 1)
				g.sayf("%sのHPが半分になった。", m.called())
			}
			g.provoke(m)
		default:
			g.sayf("%sは消し飛んだ。", m.called())
			g.remove(m)
			gone = append(gone, m)
		}
	}
	g.Items = slices.DeleteFunc(g.Items, func(it *Item) bool { return chebyshev(it.Pos, g.Player) <= 1 })
	// (After the items burned: what they had falls, and stays.)
	for _, m := range gone {
		g.dropStolen(m)
		g.dropBelly(m)
	}
	for _, d := range around {
		p := g.Player.Add(d)
		if g.Level.At(p) == TileRock && p.X > 0 && p.Y > 0 && p.X < g.Level.W-1 && p.Y < g.Level.H-1 {
			g.Level.set(p, TileCorridor)
		}
	}
	return true
}

// blastDamage is the damage n of an explosion on the player, halved with a
// bracelet of 耐爆 (not under 1).
func (g *Game) blastDamage(n int) int {
	if g.Unhurt > 0 || g.scented(EffectIncenseFire) {
		return 0
	}
	if n > 0 && g.wears(EffectBlastGuard) {
		g.use(EffectBlastGuard)
		g.say("耐爆の腕輪が爆風を和らげた。")
		n = max(n/2, 1)
	}
	if s := g.sealShare(SealBlastGuard); s > 0 && n > 0 {
		n = max(int(math.Round(float64(n)*(1-s))), 1)
	}
	return g.scentedDamage(n)
}

// clumsy is what the player threw or shot missing m, with a bracelet of
// 投げ下手: it falls at m's feet (a pot breaks there), and a trap under m
// goes off on it, as with a bracelet of the trapper.
func (g *Game) clumsy(it *Item, m *Monster) {
	g.use(EffectClumsy)
	g.missed(it, m)
}

// missed is the thrown item it missing m: it falls at m's feet (a pot
// breaks there), and a trap under m goes off on m.
func (g *Game) missed(it *Item, m *Monster) {
	g.sayf("%sに当たらなかった。", m.called())
	g.fallAt(it, m.Pos)
	if t := g.TrapAt(m.Pos); t != nil && slices.Contains(g.Monsters, m) {
		g.monsterSprings(m, t)
	}
}

// fallAt is the thrown item it falling at p, a pot breaking there.
func (g *Game) fallAt(it *Item, p Point) {
	if it.Def.Category == CategoryPot {
		g.smash(it, p)
	} else {
		g.land(it, p)
	}
}

// standsOn says whether the player can stand on the tile t at p: a
// floor; water with a bracelet of 水渡り or 浮遊; rock with a bracelet of
// 壁抜け, or from the rock (it stays in it without the bracelet), but the
// edge of the floor.
func (g *Game) standsOn(t Tile, p Point) bool {
	switch t {
	case TileWater:
		return g.wears(EffectWaterWalk) || g.floats()
	case TileRock:
		return (g.wears(EffectWalls) || g.Level.At(g.Player) == TileRock) &&
			p.X > 0 && p.Y > 0 && p.X < g.Level.W-1 && p.Y < g.Level.H-1
	}
	return t.Walkable()
}

// overboard is the player where it cannot stand any more, its bracelet
// taken off (or another put on, or blown there): in water it falls in and
// is washed away to a tile somewhere on the floor (Shougo). In the rock
// it stays, the bracelet of 壁抜け off: it cannot get out (Shougo
// 2026-12-04: no warp out of a wall, which would be a way to flee).
func (g *Game) overboard() {
	t := g.Level.At(g.Player)
	if g.standsOn(t, g.Player) || t != TileWater {
		return
	}
	g.say("水路に落ちてしまった！")
	g.warpAway()
}

// wallsDamage is the HP the player loses a turn in the rock.
const wallsDamage = 10

// inWalls is a turn of the player in the rock, with a bracelet of 壁抜け
// or not: wallsDamage HP lost (none unhurt), and the run over at 0
// (Shougo 2026-12-04).
func (g *Game) inWalls() {
	if g.Level.At(g.Player) != TileRock {
		return
	}
	g.use(EffectWalls)
	if g.Unhurt > 0 {
		return
	}
	g.HP -= wallsDamage
	g.sayf("壁の中で%dのダメージ。", wallsDamage)
	if g.HP <= 0 {
		g.HP = 0
		g.end(false, "壁の中で力尽きた")
	}
}

// reachesRock says whether the blows of the player and what it throws or
// waves reach a monster in the rock: with a bracelet of 壁抜け only
// (Shougo 2026-12-04).
func (g *Game) reachesRock(p Point) bool {
	return g.Level.At(p) != TileRock || g.wears(EffectWalls)
}

// cursePower is what a bracelet of 呪い力 adds to the strength (Shougo):
// its strength for each cursed item carried (the bracelet too), not those
// in pots.
func (g *Game) cursePower() int {
	b := g.bracelet(EffectCursePower)
	if b == nil {
		return 0
	}
	n := 0
	for _, it := range g.Inventory {
		if it.Cursed {
			n++
		}
	}
	return n * b.Def.Strength
}

// unknownPower is what a bracelet of 未知力 adds to the strength (Shougo
// 2026-12-02): its strength for each kind not identified among the items
// carried, not those in pots, nor goods for sale (to be bought, they do
// not count yet). The bracelet counts no more once it is known, which it
// is as soon as it adds to the strength.
func (g *Game) unknownPower() int {
	b := g.bracelet(EffectUnknownPower)
	if b == nil {
		return 0
	}
	return g.unknownKinds(b) * b.Def.Strength
}

// unknownKinds is how many kinds not identified the player carries, as
// the bracelet b of 未知力 counts them (unknownPower), itself left out.
func (g *Game) unknownKinds(b *Item) int {
	kinds := map[string]bool{}
	for _, it := range g.Inventory {
		if it != b && !it.ForSale && g.unidentified(it.Def) {
			kinds[it.Def.ID] = true
		}
	}
	return len(kinds)
}

// drain is the scroll of 干上がり read: the waterways of the floor dry up
// into floor; the islands are reached on foot then. It says whether there
// was water.
func (g *Game) drain() bool {
	dried := false
	for i, t := range g.Level.Tiles {
		if t == TileWater {
			g.Level.set(Point{i % g.Level.W, i / g.Level.W}, TileRoom)
			dried = true
		}
	}
	return dried
}

// happy is the EXP n of a defeat, more with a bracelet of しあわせ (its
// strength in %), and with the seal of しあわせ.
func (g *Game) happy(n int) int {
	if b := g.bracelet(EffectHappy); b != nil {
		g.use(EffectHappy)
		n = n * (100 + b.Def.Strength) / 100
	}
	if s := g.sealShare(SealHappy); s > 0 {
		n = int(math.Round(float64(n) * (1 + s)))
	}
	return n
}

// buyPrice is what an item for sale costs the player: less with a
// bracelet of 値切り (its strength in % off). The price no longer tells
// the kind as well, then.
func (g *Game) buyPrice(it *Item) int {
	n := price(it)
	if b := g.bracelet(EffectBargain); b != nil {
		return n * (100 - b.Def.Strength) / 100
	}
	return n
}

// crackBy is the monster m cracking a bracelet the player wears, by its
// ability of states (afflictCrack; Shougo 2026-12-13): crack, once. With
// no bracelet worn, it fails (its action spent).
func (g *Game) crackBy(m *Monster) {
	if len(g.bracelets()) == 0 {
		g.sayf("%sは腕輪を傷めようとした。しかし何も起こらなかった。", m.called())
		return
	}
	g.sayf("%sは腕輪を傷めつけた！", m.called())
	g.event("cracked %s", m.Def.ID)
	g.crack(1)
}

// crack cracks one of the bracelets the player wears, at random, n times
// at once; one with all its cracks (ひびの段階) breaks, as wearAndTear
// does. It says whether a bracelet was worn.
func (g *Game) crack(n int) bool {
	bs := g.bracelets()
	if len(bs) == 0 {
		return false
	}
	b := bs[g.rng.IntN(len(bs))]
	was := b.Cracks
	for range n {
		if b.Cracks >= g.Dungeon.Rules.CrackStages {
			g.suffers(TrapCrack, b.Glyph, "")
			g.lose(b)
			g.sayf("%sが壊れた。", g.Name(b))
			// (Off a bracelet of 水渡り over water, the player falls
			// in.)
			g.overboard()
			return true
		}
		b.Cracks++
	}
	g.suffers(TrapCrack, b.Glyph, b.Glyph)
	if was == 0 {
		g.sayf("%sにひびが入った。", g.Name(b))
	} else {
		g.sayf("%sのひびが広がった。", g.Name(b))
	}
	return true
}
