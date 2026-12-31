package rogue

import (
	"math"
	"slices"
)

// useItem uses it: drinks a grass, reads a scroll, waves a staff, eats
// food. All but a staff are used up; goods not paid for are owed (owe). It
// says whether the turn passes: not yet for a scroll that asks for an item
// (asks), which is read once one is chosen (readOn).
func (g *Game) useItem(it *Item) bool {
	if g.curseStops(it) {
		return true
	}
	if g.refuses(it, it.Def) || g.asks(it, it.Def) {
		return false
	}
	g.useUp(it, func(lucky bool) { g.effectOf(it, lucky) })
	return true
}

// useUp is it used, bought first if it is goods, or in a pot that is: work
// is its effect, lucky or not.
func (g *Game) useUp(it *Item, work func(lucky bool)) {
	for _, pot := range slices.Concat(g.Inventory, g.Items) {
		if slices.Contains(pot.Contents, it) {
			g.owe(pot)
		}
	}
	g.owe(it)
	name := g.Name(it)
	// (The name before the blessing shows.)
	blessed := it.Blessed
	spared := false
	if it.Def.Category != CategoryStaff {
		if spared = g.kept(it); !spared {
			g.discard(it)
		}
	}
	g.event("use %s", it.Def.ID)
	switch it.Def.Category {
	case CategoryGrass:
		g.sayf("%sを飲んだ。", name)
	case CategoryScroll:
		g.sayf("%sを読んだ。", name)
	case CategoryStaff:
		g.sayf("%sを振った。", name)
		if it.Charges == 0 {
			// It does not tell what it is, but it is empty.
			it.Known = true
			g.say("何も起こらなかった。")
			return
		}
		it.CurseTold = true
		if !blessed {
			it.Charges--
			it.Waved++
			break
		}
		g.say("祝福の力で回数は減らなかった。")
		if g.rng.IntN(100) < blessedStaff {
			it.Blessed = false
			g.sayf("%sの祝福が解けた。", name)
		}
	case CategoryFood:
		g.sayf("%sを食べた。", name)
	}

	if spared {
		g.sayf("祝福の力で%sはなくならなかった。", name)
	}

	// Using it tells what it is; a scroll that chooses, once its effect
	// is had (readOn).
	if choosingEffects[it.Def.Effect] == "" {
		g.identify(it)
	}

	// Food eaten full makes the stomach bigger (its 回数, Shougo
	// 2026-12-06: as in Shiren); a grass drunk fills a little.
	// (Bigger first: it fills the new room.)
	if it.Def.Category == CategoryFood && g.Fullness >= g.MaxFullness && it.Def.Charges[0] > 0 {
		g.stomach(it.Def.Charges[0])
	}
	work(g.lucky(it, blessed))
	if it.Def.Category == CategoryGrass {
		// (Not as food: it brings no lost room back.)
		g.Fullness = min(g.Fullness+g.Dungeon.Rules.GrassFullness, g.fullnessCap())
	}
}

// defaultGrassFullness is the fullness a grass drunk restores, without
// rules.txt 草の満腹度 (Shougo 2026-12-06).
const defaultGrassFullness = 5

// choosingEffects are those of the scrolls that ask for an item, with the
// kind of their prompt: the scroll is identified once an item is chosen,
// not when it is read (Shougo, 2026-11-27; whether it works on it or not,
// 2026-12-24); with nothing to choose, or the choice cancelled, it stays
// unknown.
var choosingEffects = map[Effect]string{
	EffectIdentify:  promptIdentify,
	EffectUncurse:   promptUncurse,
	EffectMoreSlots: promptSlot,
	EffectEraseSeal: promptEraseItem,
	EffectOnigiri:   promptOnigiri,
	EffectPotUp:     promptPotUp,
	EffectSuck:      promptSuck,
	EffectBless:     promptBless,
	EffectPlate:     promptPlate,
	EffectUpWeapon:  promptUpWeapon,
	EffectUpShield:  promptUpShield,
}

// asks opens the prompt of the scroll it, read as one of def (its own
// kind, or the one to write on a scroll of 白紙), and says whether it did:
// not if it chooses nothing, nor with nothing to choose. Unknown, the
// prompt does not tell what it is for. Nothing is done before an item is
// chosen: cancelled, the scroll is not used up, and no turn passes (Shougo
// 2026-12-31: it was gone). So whether it is lucky is not rolled here
// either: it could be read again and again till it was.
func (g *Game) asks(it *Item, def *ItemDef) bool {
	kind := choosingEffects[def.Effect]
	if kind == "" {
		return false
	}
	if it.Blessed && (kind == promptUncurse || kind == promptIdentify && slices.ContainsFunc(g.Inventory, func(o *Item) bool {
		return o != it && o.Mimic == nil && g.unknown(o)
	})) {
		// Sure to be lucky: it works on everything carried.
		return false
	}
	return g.ask(it, def)
}

// refuses says, and tells, that reading the scroll it as one of def would
// do nothing: it is not read, and no turn passes.
func (g *Game) refuses(it *Item, def *ItemDef) bool {
	if !g.pointless(it, def) {
		return false
	}
	if def.Effect == EffectIdentify {
		g.say("識別するものはなかった。")
		return true
	}
	g.sayf("%sを使える物を持っていない。", def.Name)
	g.say(choosesOnly[choosingEffects[def.Effect]])
	return true
}

// readOn reads the scroll of the prompt p, an item chosen: it is used up,
// has its effect (work), and is identified.
func (g *Game) readOn(p *Prompt, work func(lucky bool)) {
	if p.writing != nil {
		g.write(p.scroll, p.writing)
	}
	g.useUp(p.scroll, work)
	g.identify(p.scroll)
}

// effectOf is the effect of it, used by the player (or a grass thrown at
// it, which then has its effect on the player), lucky or not.
func (g *Game) effectOf(it *Item, lucky bool) {
	n := it.Def.Strength
	switch it.Def.Effect {
	case EffectHeal:
		if g.HP >= g.MaxHP {
			up := max(n/50, 1)
			g.MaxHP += up
			g.HP = g.MaxHP
			g.sayf("最大HPが%d上がった。", up)
			return
		}
		healed := min(n, g.MaxHP-g.HP)
		g.HP += healed
		g.sayf("HPが%d回復した。", healed)
	case EffectStrength:
		// Under its max, the strength comes back (not above it); at its
		// max, both go up (as Shiren).
		if g.Strength < g.MaxStrength {
			up := min(n, g.MaxStrength-g.Strength)
			g.Strength += up
			g.sayf("ちからが%d回復した。", up)
			return
		}
		g.MaxStrength += n
		g.Strength += n
		g.sayf("ちからが%d上がった。", n)
	case EffectLight:
		g.light()
		g.say("フロアが明るくなった。")
	case EffectDrain:
		if g.drain() {
			g.say("フロアの水路の水がかれた。")
		} else {
			g.say("しかし何も起こらなかった。")
		}
	case EffectIdentify:
		switch {
		case lucky && g.identifyAll():
			g.identify(it)
		default:
			g.say("識別するものはなかった。")
		}
	case EffectBlowAway:
		g.blowAway()
	case EffectRecruit:
		g.recruit()
	case EffectEyeDrops:
		g.eyeDrops()
	case EffectRefresh:
		if g.badStates() {
			g.cure()
		} else {
			g.say("しかし何も起こらなかった。")
		}
	case EffectForget:
		if !g.forget(1, it.Def) {
			g.say("しかし何も起こらなかった。")
		}
	case EffectAntidote:
		if g.Strength < g.MaxStrength {
			g.sayf("ちからが%d回復した。", g.MaxStrength-g.Strength)
			g.Strength = g.MaxStrength
		} else {
			g.say("しかし何も起こらなかった。")
		}
	case EffectFood:
		g.fill(n)
		g.say("お腹がふくれた。")
	case EffectRotten:
		g.eatRotten(n)
	case EffectGrilled:
		g.fill(n)
		healed := min(n, g.MaxHP-g.HP)
		if healed == 0 {
			g.say("お腹がふくれた。")
			break
		}
		g.HP += healed
		g.sayf("お腹がふくれて、HPが%d回復した。", healed)
	case EffectMaxHP:
		g.MaxHP += n
		g.HP += n
		g.sayf("最大HPが%d上がった。", n)
	case EffectMaxFull:
		g.stomach(n)
	case EffectLessFull:
		g.stomach(-n)
	case EffectRevive:
		if it.Def.Category == CategoryStaff {
			// (The staff of 復活 has the name of the effect of the grass:
			// it did nothing, waved, 2026-12-24.)
			g.cast(CategoryStaff, MagicRevive)
			break
		}
		// (It works carried: drunk, it does nothing, as in Shiren.)
		g.say("何も起こらなかった。")
	case EffectFire:
		g.breatheFire(n)
	case EffectUpWeapon, EffectUpShield:
		// (Here, as the others of choosers, with nothing to choose.)
		g.say("何も起こらなかった。")
	case EffectSwap:
		g.swapPlaces()
	case EffectTunnel:
		g.tunnel(n)
	case EffectWall:
		g.makeWall()
	case EffectLeapTo:
		g.leapTo()
	case EffectGuide:
		g.guide()
	case EffectUncurse:
		gone := g.exorcise()
		if gone {
			g.identify(it)
		}
		switch {
		case lucky:
			g.say(sayLucky)
			g.uncurse()
			g.identify(it)
		case !gone:
			g.say("何も起こらなかった。")
		}
	case EffectSlash:
		g.slash(n)
	case EffectWipe:
		g.wipe()
	case EffectNoTraps:
		g.clearTraps()
	case EffectSeer:
		g.seer()
	case EffectGather:
		g.gather()
	case EffectLost:
		g.lost()
	case EffectGatherFoes:
		if it.Def.Category == CategoryStaff {
			g.pullStaff()
			break
		}
		g.gatherFoes()
	case EffectTrouble:
		g.trouble()
	case EffectPowerUp:
		g.powerUp(n)
	case EffectPrevent:
		g.prevent()
	case EffectBind:
		g.bindAround()
	case EffectZowa:
		g.zowa(n)
	case EffectBigRoom:
		g.bigRoom()
	case EffectMonsterRoom:
		g.monsterRoom()
	case EffectCurse:
		g.curseCarried(n)
	case EffectTraps:
		g.moreTraps()
	case EffectNoPickup:
		g.NoPickup = true
		g.say("道具を拾えなくなった！")
	case EffectMute:
		g.afflict(MagicSeal)
	case EffectSanctuary:
		// (Read, it does nothing: it works put down. Told:
		// Claude's playtest, 2026-12-24.)
		g.say("何も起こらなかった。読まずに床に置くと効く巻物だ。")
	default:
		if e := MagicEffect(it.Def.Effect); castable(it.Def.Category, e) {
			g.cast(it.Def.Category, e)
			return
		}
		g.say("何も起こらなかった。")
	}
}

// castable says whether an item of the category c can have the effect e
// of a bolt (monsters.txt 魔法): a grass has it on who drinks it or on
// the monster it is thrown at, a scroll on the enemies of the room, a
// staff on the monster its bolt hits. Only a staff blows away.
func castable(c Category, e MagicEffect) bool {
	switch c {
	case CategoryGrass, CategoryScroll:
		return e != MagicBlow && slices.Contains(magicEffects, e)
	case CategoryStaff:
		return slices.Contains(magicEffects, e)
	}
	return false
}

// cast is the effect e of a bolt, of an item of the category c the
// player uses.
func (g *Game) cast(c Category, e MagicEffect) {
	d := Directions[g.Facing]
	switch c {
	case CategoryGrass:
		g.magicOnPlayer(e, d, nil)
	case CategoryStaff:
		if m := g.bolt(); m != nil {
			if g.reflects(m, reflectStaffs) {
				g.magicOnPlayer(e, back(d), m)
				return
			}
			g.provoke(m)
			g.magicOn(m, e, d, nil)
		}
	case CategoryScroll:
		ms := g.enemiesAround()
		if len(ms) == 0 {
			g.say("何も起こらなかった。")
		}
		for _, m := range ms {
			g.magicOn(m, e, d, nil)
		}
	}
}

// enemiesAround returns the enemies a scroll reaches: those of the
// player's room, or those next to it in a corridor.
func (g *Game) enemiesAround() []*Monster {
	room := g.Level.RoomAt(g.Player)
	var ms []*Monster
	for _, m := range g.Monsters {
		if !m.hostile() || magicProof(m) {
			continue
		}
		if room >= 0 && g.Level.RoomAt(m.Pos) == room || chebyshev(m.Pos, g.Player) <= 1 {
			ms = append(ms, m)
		}
	}
	return ms
}

// upgradeItem raises the upgrade value of it, a weapon or a shield chosen
// for a scroll of upgrade, by n; lucky says that n is more than the
// scroll gives (lucky.go).
func (g *Game) upgradeItem(it *Item, n int, lucky bool) {
	if lucky {
		g.say(sayLucky)
	}
	it.Upgrade += n
	it.Known = true
	// The blessing takes the curse away too.
	cursed := it.Cursed
	it.Cursed = false
	g.sayf("%sが強くなった。", g.describe(it))
	if cursed {
		g.sayf("%sの呪いが解けた。", g.Name(it))
	}
}

// swapPlaces sends a bolt that makes the player and the monster it hits
// change places.
func (g *Game) swapPlaces() {
	m := g.bolt()
	if m == nil || g.reflects(m, reflectStaffs) {
		// (Sent back, it changes the player with itself.)
		return
	}
	g.swapWith(m)
}

// swapWith makes the player and m change places (the staff of 入れ替え,
// waved or thrown).
func (g *Game) swapWith(m *Monster) {
	m.Dozing = false
	g.provoke(m)
	if !g.bears(m, g.Player) {
		// (The player in the rock, with a bracelet of 壁抜け: the
		// monster would be put there.)
		g.sayf("%sとは入れ替われなかった。", m.called())
		return
	}
	to := m.Pos
	g.sayf("%sと場所が入れ替わった。", m.called())
	g.warpPlayer(func(there func()) {
		m.Pos = g.Player
		g.shoveThen(to, there)
	})
	g.landsOnTrap(m)
}

// bolt sends a magic bolt from the player to its front, and returns the
// monster it hits (nil if none: it stops at a wall).
func (g *Game) bolt() *Monster {
	d := Directions[g.Facing]
	last := g.Player
	for p := g.Player; ; {
		// Into the rock, at a monster there, with a bracelet of 壁抜け.
		into := g.MonsterAt(p.Add(d)) != nil && g.Level.At(p.Add(d)) == TileRock && g.wears(EffectWalls)
		if !into && !g.clearFrom(p, d) {
			break
		}
		p = p.Add(d)
		if !into && !g.Level.At(p).Open() {
			break
		}
		last = p
		if m := g.MonsterAt(p); m != nil {
			g.showTrace(fxMagic, nil, g.Player, p)
			if magicProof(m) {
				g.sayf("%sには魔法が効かない！", m.called())
				return nil
			}
			return m
		}
	}
	g.showTrace(fxMagic, nil, g.Player, last)
	g.say("魔法弾は何にも当たらなかった。")
	return nil
}

// pullStaff is the staff of 引き寄せ (Shougo 2026-12-06: it drew the
// enemies of the floor around, as the scroll, a staff of harm only): its
// bolt pulls the first thing on its way, a monster to before the player,
// as a monster's bolt pulls it, or an item to the player's feet (around,
// with one there). Goods and an item stuck to the floor stay, the bolt
// going on.
func (g *Game) pullStaff() {
	d := Directions[g.Facing]
	last := g.Player
	for p := g.Player; ; {
		// (As bolt: into the rock, with a bracelet of 壁抜け.)
		into := g.MonsterAt(p.Add(d)) != nil && g.Level.At(p.Add(d)) == TileRock && g.wears(EffectWalls)
		if !into && !g.clearFrom(p, d) {
			break
		}
		p = p.Add(d)
		if !into && !g.Level.At(p).Open() {
			break
		}
		last = p
		if m := g.MonsterAt(p); m != nil {
			g.showTrace(fxMagic, nil, g.Player, p)
			switch {
			case magicProof(m):
				g.sayf("%sには魔法が効かない！", m.called())
			case g.reflects(m, reflectStaffs):
				g.magicOnPlayer(MagicPull, back(d), m)
			default:
				g.provoke(m)
				g.magicOn(m, MagicPull, d, nil)
			}
			return
		}
		if it, ok := g.ItemAt(p); ok && !it.ForSale && !it.Stuck {
			g.showTrace(fxMagic, nil, g.Player, p)
			g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == it })
			g.sayf("%sを引き寄せた。", g.Name(it))
			g.land(it, g.Player)
			return
		}
	}
	g.showTrace(fxMagic, nil, g.Player, last)
	g.say("魔法弾は何にも当たらなかった。")
}

// blowAwayTiles is how far a blow-away bolt sends a monster.
const blowAwayTiles = 10

// blowAwayDamage is the damage a monster blown away takes when it hits
// something.
const blowAwayDamage = 5

// blowAway sends a bolt that blows the monster it hits away from the
// player; hitting a wall or another monster on the way hurts it.
func (g *Game) blowAway() {
	m := g.bolt()
	if m == nil {
		return
	}
	if g.reflects(m, reflectStaffs) {
		g.say("吹き飛ばされた。")
		g.flingPlayer(back(Directions[g.Facing]), m)
		return
	}
	m.Dozing = false
	g.provoke(m)
	g.sayf("%sを吹き飛ばした。", m.called())
	g.fling(m, Directions[g.Facing], true)
}

// fling sends m flying by d, up to blowAwayTiles; hitting a wall or another
// creature on the way hurts it. byPlayer says whether the player (a staff)
// sent it, who then defeats it. It flies over water; one that does not
// swim, landing in it, is washed away somewhere on the floor.
func (g *Game) fling(m *Monster, d Point, byPlayer bool) {
	defer g.landsOnTrap(m)
	defer g.washedAway(m)
	from := m.Pos
	for range blowAwayTiles {
		next := m.Pos.Add(d)
		if g.clearFrom(m.Pos, d) && g.Level.At(next).Open() && !g.occupied(next) {
			m.Pos = next
			if g.caughtAt(m, next) {
				break
			}
			continue
		}
		g.showMove(m, from, m.Pos)
		n := g.harm(m, blowAwayDamage)
		m.lose(n)
		g.sayf("%sはぶつかって%dのダメージ。", m.called(), n)
		g.stands(m, nil, byPlayer, true)
		return
	}
	g.showMove(m, from, m.Pos)
}

// washedAway is m having landed (blown away, pulled) on water: one that
// does not swim is washed away somewhere on the floor.
func (g *Game) washedAway(m *Monster) {
	if g.Level.At(m.Pos) != TileWater || g.passable(m, m.Pos) || !slices.Contains(g.Monsters, m) {
		return
	}
	if p, ok := g.freeTile(); ok {
		m.Pos = p
		g.sayf("%sは水路に落ちて、どこかへ流された。", m.called())
	}
}

// starveWarning is every how many turns the starving player is told.
const starveWarning = 10

// hungerMessages are said as the fullness falls to them.
var hungerMessages = []struct {
	fullness int
	msg      string
}{
	{30, phrase("お腹が減ってきた。")},
	{10, phrase("早く何か食べないと……。")},
	{0, phrase("お腹が減って倒れそうだ！")},
}

// getHungry makes the player hungrier as turns pass (twice as fast with a
// 回復 or 大食い bracelet), and hurts it once it is starving: no HP
// comes back, and a point goes every turn.
func (g *Game) getHungry() {
	// A bracelet of 胃縮小 put on: what is over its cap is gone.
	g.Fullness = min(g.Fullness, g.fullnessCap())
	if g.Fullness == 0 {
		// Said again now and then: it is easy to miss once.
		if g.Turn%starveWarning == 0 {
			g.say("空腹でHPが減っている！　何か食べないと……。")
		}
		g.HP--
		if g.HP <= 0 {
			g.HP = 0
			g.end(false, "飢え死にした")
		}
		return
	}
	// In hundredths of a turn's hunger: 節食 takes its share off.
	// A heavy shield (腹減り, 重装) adds its share.
	g.hunger += int(math.Round(100 * g.sealHunger()))
	// (節食 has its effect every turn.)
	g.useSeal(SealNoHunger)
	if g.wears(EffectRegen) || g.wears(EffectHungry) {
		g.hunger += 100
	}
	if g.hunger < 100*g.Dungeon.Rules.HungerTurns {
		return
	}
	g.hunger -= 100 * g.Dungeon.Rules.HungerTurns
	g.Fullness--
	for _, h := range hungerMessages {
		if g.Fullness == h.fullness {
			g.say(h.msg)
		}
	}
}

// light lights the floor: the player sees all of it.
func (g *Game) light() {
	g.Lit, g.Dark = true, false
	for i := range g.Seen {
		g.Seen[i] = true
	}
}

// The bounds of the max fullness (胃拡張の種 and 胃縮小の種), as in Shiren.
const (
	leastFullness = 50
	mostFullness  = 200
)

// stomach is 胃拡張の種 or 胃縮小の種: the max fullness by n (5 or -5),
// within its bounds; the fullness stays under it.
func (g *Game) stomach(n int) {
	from := g.MaxFullness
	g.MaxFullness = min(max(g.MaxFullness+n, leastFullness), mostFullness)
	g.Fullness = min(g.Fullness, g.fullnessCap())
	switch {
	case g.MaxFullness > from:
		g.sayf("最大満腹度が%d上がった。", g.MaxFullness-from)
	case g.MaxFullness < from:
		g.sayf("最大満腹度が%d下がった。", from-g.MaxFullness)
	default:
		g.say("何も起こらなかった。")
	}
}
