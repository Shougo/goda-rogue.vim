package rogue

import (
	"math/rand/v2"
	"slices"
)

// TrapDef is a kind of trap.
type TrapDef struct {
	ID     string
	Name   string
	Effect TrapEffect
	// Strength is how much its effect does.
	Strength int
	// Idle is the chance, a percent, that it does not go off when walked
	// onto (traps.txt 不発率, optional: -1 for the rules' 罠の不発率);
	// Vanish that it is gone once it went off (消える率, optional: -1 for
	// the rules' 罠の消える率).
	Idle, Vanish int
}

// TrapEffect is what a trap does when the player steps on it.
type TrapEffect string

// The effects of traps.
const (
	TrapPit  TrapEffect = "落とし穴"
	TrapMine TrapEffect = "地雷"
	// TrapBigMine: as a mine, down to a quarter of the HP.
	TrapBigMine TrapEffect = "大型地雷"
	TrapSnare   TrapEffect = "トラばさみ"
	TrapWeb     TrapEffect = "糸"
	TrapPoison  TrapEffect = "毒矢"
	TrapSleep   TrapEffect = "睡眠"
	TrapWarp    TrapEffect = "ワープ"
	TrapHunger  TrapEffect = "腹減り"
	TrapRust    TrapEffect = "サビ"
	TrapRot     TrapEffect = "腐り"
	TrapCurse   TrapEffect = "呪い"
	// TrapOnigiri: an item carried turns into an onigiri, a monster too;
	// the trap breaks then with a chance of its strength (Shougo,
	// 2026-11-27: no endless food).
	TrapOnigiri TrapEffect = "おにぎり"
	// TrapSeal seals the mouth of the player for the floor (口封じ).
	TrapSeal TrapEffect = "封印"
	// TrapWhiff: the blows of the player miss for 強さ turns (空振り,
	// Shougo 2026-12-01).
	TrapWhiff TrapEffect = "空振り"
	// TrapForget: so many kinds of item identified are forgotten, as by
	// 物忘れ草 (forget; Shougo 2026-12-02).
	TrapForget TrapEffect = "物忘れ"
	// TrapStrip takes the weapon, the shield and the bracelets equipped
	// off, cursed or not (strip; Shougo 2026-12-04).
	TrapStrip TrapEffect = "装備外し"
	// TrapCrack cracks a bracelet the player wears, one of two at random,
	// 強さ times, breaking it past ひびの段階, as 砕 does (Shougo
	// 2026-12-20).
	TrapCrack TrapEffect = "ひび"
)

var trapEffects = []TrapEffect{TrapPit, TrapMine, TrapBigMine, TrapSnare, TrapWeb, TrapPoison, TrapSleep, TrapWarp, TrapHunger, TrapRust, TrapRot, TrapCurse, TrapOnigiri, TrapSeal, TrapWhiff, TrapForget, TrapStrip, TrapCrack}

// Trap is a trap on the floor; Found says whether the player knows it.
type Trap struct {
	Def   *TrapDef
	Pos   Point
	Found bool
	// ForEnemies says that an ally of 罠 set it: only the enemies set it
	// off (allySetTrap).
	ForEnemies bool
}

const (
	glyphTrap = "罠"
	hlTrap    = "GodaRogueTrap"
	miniTrap  = '^'
)

// TrapAt returns the trap on p, or nil.
func (g *Game) TrapAt(p Point) *Trap {
	for _, t := range g.Traps {
		if t.Pos == p {
			return t
		}
	}
	return nil
}

// layTrap puts t on the floor. A tile walked on before is known to have no
// trap no more (Shougo 2026-12-24: the color of the floor told it was safe,
// and the player stepped on the trap hidden there since).
func (g *Game) layTrap(t *Trap) {
	if g.Dungeon.Rules.SharedTraps {
		t.Found = true
	}
	g.Traps = append(g.Traps, t)
	if i, ok := g.index(t.Pos); ok {
		g.Safe[i] = false
	}
}

// foundTrapAt returns the trap the player knows on p, or nil.
func (g *Game) foundTrapAt(p Point) *Trap {
	if t := g.TrapAt(p); t != nil && t.Found {
		return t
	}
	return nil
}

// islandWarp puts a trap of warp, found from the start, on the first of
// free, the tiles of the island left with no item (Shougo 2026-12-04):
// pulled or blown onto the island, with nothing to cross the water, the
// player would have no way off it but the wind. None in a dungeon with no
// trap of warp.
func (g *Game) islandWarp(free []Point) {
	if len(free) == 0 {
		return
	}
	i := slices.IndexFunc(g.Dungeon.Traps, func(def *TrapDef) bool { return def.Effect == TrapWarp })
	if i < 0 {
		return
	}
	g.layTrap(&Trap{Def: g.Dungeon.Traps[i], Pos: free[0], Found: true})
}

// placeTraps hides the traps of a new floor in its rooms (trapSpot), not
// in a shop.
func (g *Game) placeTraps(rng *rand.Rand, rooms []int) {
	d := g.Dungeon
	c := d.counts(g.Depth)
	for range between(rng, c.MinTrap, c.MaxTrap) {
		p := g.spot(rng, rooms)
		def := d.Trap(pick(rng, d.TrapRows, g.Depth))
		if !g.trapSpot(p, def) || g.inShop(p) {
			continue
		}
		g.layTrap(&Trap{Def: def, Pos: p})
	}
}

// trapSpot says whether a trap of the kind def can be hidden on p: a tile
// with no trap, item, player or stairs (a monster may stand on it), not
// the entrance of a room (a tile of it next to a corridor: as in Shiren,
// the way in and out is never trapped), and no pit on the last floor.
func (g *Game) trapSpot(p Point, def *TrapDef) bool {
	if p == g.Player || g.blocked(p, needNoStairs|needNoTrap|needNoItem) || def.Effect == TrapPit && g.Depth >= g.Dungeon.Floors {
		return false
	}
	// Under a monster is fine: monsters do not set traps off.
	return !g.entrance(p)
}

// entrance says whether p is a tile of a room next to a corridor.
func (g *Game) entrance(p Point) bool {
	if g.Level.At(p) != TileRoom {
		return false
	}
	for _, d := range Directions {
		if g.Level.At(p.Add(d)) == TileCorridor {
			return true
		}
	}
	return false
}

// check is a swing at nothing: it checks the tile in front of the player,
// finding a trap there, or marking the tile safe.
func (g *Game) check(p Point) {
	if !g.Level.At(p).Walkable() {
		return
	}
	t := g.TrapAt(p)
	switch {
	case t == nil:
		g.markSafe(p)
	case !t.Found:
		t.Found = true
		g.sayf("%sを見つけた！", t.Def.Name)
	}
}

// trapTexts say what each kind of trap does, for look.
var trapTexts = map[TrapEffect]string{
	TrapPit:     phrase("落ちて次の階へ。少しダメージを受ける。"),
	TrapMine:    phrase("爆発して HP が半分になる。"),
	TrapBigMine: phrase("大爆発して HP が 1/4 になる。"),
	TrapSnare:   phrase("しばらく動けなくなる。"),
	TrapWeb:     phrase("糸に絡まり、しばらく移動しかできなくなる。"),
	TrapPoison:  phrase("毒矢でダメージを受け、ちからが下がる。"),
	TrapSleep:   phrase("しばらく眠ってしまう。"),
	TrapWarp:    phrase("フロアのどこかへ飛ばされる。"),
	TrapHunger:  phrase("お腹が減る。"),
	TrapRust:    phrase("装備している武器と盾がさびる。"),
	TrapRot:     phrase("持っているおにぎりがすべて腐る（壺の中は無事）。"),
	TrapCurse:   phrase("装備以外の持ち物がどれか呪われる。"),
	TrapSeal:    phrase("口が封じられる（そのフロアの間、食べる・飲む・読むができない）。"),
	TrapWhiff:   phrase("しばらく攻撃が当たらなくなる（空振り）。"),
	TrapForget:  phrase("識別した道具を何だったか忘れる（敵が踏むと、その敵の特技が封印される）。"),
	TrapStrip:   phrase("装備している武器・盾・腕輪がすべて外れる（呪われていても外れる）。"),
	TrapCrack:   phrase("装備している腕輪にひびが入る（ひびが多いと壊れる）。"),
	TrapOnigiri: phrase("持ち物が 1 つおにぎりになる（装備中の物、壺、食料はならない。敵が踏むと、その敵がおにぎりになる）。踏むと壊れることがある。"),
}

// commandStep steps on the trap under the player on purpose.
const commandStep = "踏む"

// sayTrap tells of the trap t the player walked onto, that did not go off;
// of a pit, how to go down by it (Claude's playtest, 2026-12-24: it stood
// on one to flee, and was killed there).
func (g *Game) sayTrap(t *Trap) {
	if t.Def.Effect == TrapPit {
		g.sayf("%sがある（足元の「踏む」で、下の階へ落ちる）。", t.Def.Name)
		return
	}
	g.sayf("%sがある。", t.Def.Name)
}

// stepOn is the player stepping on the trap t; it says whether the trap
// went off.
func (g *Game) stepOn(t *Trap) bool { return g.spring(t, false) }

// spring sets off the trap t under the player; a found trap does not go
// off by itself with the rule 見つけた罠 安全, but stepping on it on
// purpose (force) does. It says whether the trap went off.
func (g *Game) spring(t *Trap, force bool) bool {
	if t.ForEnemies {
		// An ally's: not for the player.
		g.sayf("%sがある。", t.Def.Name)
		return false
	}
	if !force && g.floats() {
		// Floating over it: nothing.
		g.use(EffectFloat)
		return false
	}
	if !force && g.wears(EffectTrapper) {
		// A bracelet of the trapper: the player never sets a trap off
		// by walking.
		t.Found = true
		g.use(EffectTrapper)
		g.sayTrap(t)
		return false
	}
	if !force && g.sealChance(SealNoTrap) {
		// A ward of the shield: the trap is found, and does not go off.
		t.Found = true
		g.sayf("%sを踏んだが、盾が守った。", t.Def.Name)
		return false
	}
	if t.Found && g.Dungeon.Rules.FoundTrapsSafe && !force {
		g.sayTrap(t)
		return false
	}
	if !force && g.idles(t) {
		t.Found = true
		g.sayf("%sを踏んだが、何も起こらなかった。", t.Def.Name)
		return false
	}
	t.Found = true
	g.sprung = true
	g.sayf("%sだ！", t.Def.Name)
	if g.vanishes(t) {
		depth := g.Depth
		defer func() {
			if g.Over == "" && g.Depth == depth {
				g.sayf("%sは消えた。", t.Def.Name)
			}
		}()
	}
	n := t.Def.Strength
	switch t.Def.Effect {
	case TrapPit:
		g.say("落とし穴に落ちた。")
		g.fallPlayer()
		if g.trapDamage(n, "落とし穴") {
			return true
		}
		g.wearAndTear()
		depth := g.Depth
		if g.descend(); g.Depth > depth {
			g.landPlayer()
		}
	case TrapMine, TrapBigMine:
		g.say("爆発に巻き込まれた！")
		g.showBlast(g.Player)
		// (1 left at least, under 攻めの香 too: twice the half was all.)
		lost := min(g.blastDamage(g.HP-mineLeft(t.Def.Effect, g.HP)), g.HP-1)
		g.HP -= lost
		g.flashHurt(lost)
		g.sayf("%dのダメージを受けた。", lost)
		g.grillCarried()
	case TrapWeb:
		g.webPlayer(n)
	case TrapSnare:
		g.Stuck, g.heldBy = n, nil
		g.suffersState(TrapSnare)
		g.say("トラばさみにかかった。")
	case TrapPoison:
		g.say("毒矢が刺さった。")
		g.showDart(g.Player)
		if g.trapDamage(n, "毒矢") {
			return true
		}
		if !g.poisonWarded() {
			g.loseStrength(1)
		}
	case TrapSleep:
		if g.wards(MagicSleep) {
			break
		}
		g.say("眠ってしまった……。")
		// (Before the turns it sleeps.)
		g.suffersState(TrapSleep)
		g.crumble()
		g.slept = true
		for i := range n {
			g.trapSleep, g.waking = i < n-1, i == n-1
			g.endTurn(false)
			if g.Over != "" {
				return true
			}
		}
		g.wakeUp()
	case TrapWarp:
		g.warpAway()
	case TrapHunger:
		if g.wears(EffectNoStarve) {
			g.use(EffectNoStarve)
			g.say("空腹よけの腕輪が守った。")
			break
		}
		if g.sealChance(SealNoStarve) {
			g.say("盾が守った。")
			break
		}
		n = min(n, g.Fullness)
		g.Fullness -= n
		g.hungers(n)
		g.say("お腹が減った。")
	case TrapRust:
		if !g.rust([]Category{CategoryWeapon, CategoryShield}, 1) {
			g.say("何も起こらなかった。")
		}
	case TrapRot:
		g.rotTrap()
	case TrapCurse:
		g.curseTrap(n)
	case TrapOnigiri:
		g.onigiriTrap()
		g.mayBreak(t)
	case TrapSeal:
		g.afflict(MagicSeal)
	case TrapWhiff:
		if g.Whiff > 0 {
			// (A state it is in stays: States.take.)
			g.say(stillTexts[MagicWhiff].player)
			break
		}
		g.Whiff = n
		g.suffersState(TrapWhiff)
		g.say(stateTexts[MagicWhiff].player)
	case TrapForget:
		if !g.forget(max(n, 1), nil) {
			g.say("何も起こらなかった。")
		}
	case TrapStrip:
		if g.strip(stripAll, true) == 0 {
			g.say("何も起こらなかった。")
		}
	case TrapCrack:
		if !g.crack(max(n, 1)) {
			g.say("何も起こらなかった。")
		}
	}
	return true
}

// onigiriTrap is the trap of おにぎり on the player: an item carried, at
// random, turns into an onigiri; not one equipped, a pot (Shougo,
// 2026-11-27: too unfair), food or goods for sale.
func (g *Game) onigiriTrap() {
	var can []*Item
	for _, it := range g.Inventory {
		switch it.Def.Category {
		case CategoryPot, CategoryFood:
			continue
		}
		if !it.Equipped && !it.ForSale {
			can = append(can, it)
		}
	}
	if len(can) == 0 || g.Dungeon.plainOnigiri() == nil {
		g.say("何も起こらなかった。")
		return
	}
	g.toOnigiri(can[g.rng.IntN(len(can))])
}

// idles says whether the trap t walked onto does not go off, by its own
// chance (traps.txt 不発率) or else that of the dungeon (rules.txt
// 罠の不発率); no roll without one.
func (g *Game) idles(t *Trap) bool {
	n := t.Def.Idle
	if n < 0 {
		n = g.Dungeon.Rules.TrapIdle
	}
	return n > 0 && g.rng.IntN(100) < n
}

// vanishes takes the trap t that went off away, by its own chance
// (traps.txt 消える率) or else that of the dungeon (rules.txt
// 罠の消える率; no roll without one), and says whether it did.
func (g *Game) vanishes(t *Trap) bool {
	n := t.Def.Vanish
	if n < 0 {
		n = g.Dungeon.Rules.TrapVanish
	}
	if n == 0 || g.rng.IntN(100) >= n {
		return false
	}
	g.Traps = slices.DeleteFunc(g.Traps, func(x *Trap) bool { return x == t })
	return true
}

// mayBreak breaks the trap t, with the chance of its strength (not one
// gone already).
func (g *Game) mayBreak(t *Trap) {
	if !slices.Contains(g.Traps, t) || g.rng.IntN(100) >= t.Def.Strength {
		return
	}
	g.Traps = slices.DeleteFunc(g.Traps, func(x *Trap) bool { return x == t })
	if g.sees(g.Player, t.Pos) {
		g.sayf("%sは壊れた。", t.Def.Name)
	}
}

// trapperSees shows every trap of the floor to the player wearing a
// bracelet of the trapper (罠使い).
func (g *Game) trapperSees() {
	if !g.wears(EffectTrapper) {
		return
	}
	for _, t := range g.Traps {
		if !t.Found {
			t.Found = true
			g.use(EffectTrapper)
		}
	}
}

// monsterSprings is the monster m setting off the trap t (enemySetsOff,
// landsOnTrap, missed; never an ally, nor a calm shopkeeper). What it does
// to m: a pit takes it off the floor (for its EXP where the
// traps are shared), a mine halves its HP, or kills it
// where the traps are shared (blownUp), the poisoned arrow hurts it, a
// snare holds it and the trap of sleep puts it to sleep (both: turns of
// sleep), the warp sends it away, 物忘れ seals its abilities (as 物忘れ草
// thrown; Shougo 2026-12-02); the others do nothing to a monster. A
// monster it kills is defeated by the player.
func (g *Game) monsterSprings(m *Monster, t *Trap) {
	if m.Ally || m.Keeper && !m.Angry {
		return
	}
	shown := g.sees(g.Player, m.Pos)
	say := func(format string, args ...any) {
		if shown {
			g.sayf(format, args...)
		}
	}
	// (Found only when seen: Shougo 2026-12-06, a trap the player never
	// saw showed.)
	if g.Visible(t.Pos) {
		t.Found = true
	}
	say("%sは%sを踏んだ！", m.called(), t.Def.Name)
	if g.vanishes(t) {
		defer func() {
			if g.Visible(t.Pos) {
				g.sayf("%sは消えた。", t.Def.Name)
			}
		}()
	}
	n := t.Def.Strength
	switch t.Def.Effect {
	case TrapPit:
		say("%sは落とし穴に落ちていった。", m.called())
		g.leaves(m, leftPit)
		g.remove(m)
		g.dropHeld(m)
		if g.trapsCatch(m) && !m.Keeper && !m.barren() {
			// (Shougo 2026-12-28. What it would drop falls with it.)
			g.experience(m)
		}
	case TrapMine, TrapBigMine:
		g.showBlast(m.Pos)
		if g.blownUp(m, shown) {
			break
		}
		m.HP -= min(g.fireHarm(m, m.HP-mineLeft(t.Def.Effect, m.HP)), m.HP-1)
		say("%sは爆発に巻き込まれた。", m.called())
		g.wounded(m)
	case TrapPoison:
		if shown && !g.hidden(m) {
			g.showDart(m.Pos)
		}
		n = g.harm(m, n)
		m.lose(n)
		say("毒矢が刺さった。%sに%dのダメージ。", m.called(), n)
		g.stands(m, nil, true, shown)
	case TrapWeb:
		g.showTrap(t.Def.Effect, m)
		g.web(m, n)
	case TrapSnare, TrapSleep:
		g.showTrap(t.Def.Effect, m)
		if m.Asleep == 0 {
			m.Asleep, m.snared = n, t.Def.Effect == TrapSnare
		}
		say("%sは動けなくなった。", m.called())
	case TrapWhiff:
		if m.Whiff > 0 {
			say(stillTexts[MagicWhiff].monster, m.called())
			break
		}
		m.Whiff = n
		g.showTrap(t.Def.Effect, m)
		say(stateTexts[MagicWhiff].monster, m.called())
	case TrapForget:
		g.showTrap(TrapSeal, m)
		g.magicOn(m, MagicSeal, Point{}, nil)
	case TrapWarp:
		if g.scented(EffectIncenseGravity) {
			say("しかし何も起こらなかった。")
			break
		}
		if p, ok := g.freeTile(); ok {
			g.warpMonster(m, p)
			say("%sはどこかへ飛ばされた。", m.called())
		}
	case TrapOnigiri:
		// (No EXP: it is not defeated.)
		if o := g.Dungeon.plainOnigiri(); o != nil {
			say("%sはおにぎりになった！", m.called())
			p := m.Pos
			g.remove(m)
			g.showOnigiri(m, o)
			g.land(&Item{Def: o, Glyph: o.Glyph}, p)
			g.dropHeld(m)
		}
		g.mayBreak(t)
	default:
		say("しかし何も起こらなかった。")
	}
}

// monsterWalksOn is the monster m walking onto the trap t, that enemies
// set off (enemySetsOff): it may not go off (traps.txt
// 不発率, rules.txt 罠の不発率), as for the player.
func (g *Game) monsterWalksOn(m *Monster, t *Trap) {
	if m.Ally || m.Keeper && !m.Angry {
		return
	}
	if g.idles(t) {
		if g.Visible(t.Pos) {
			t.Found = true
		}
		if g.sees(g.Player, m.Pos) {
			g.sayf("%sは%sを踏んだが、何も起こらなかった。", m.called(), t.Def.Name)
		}
		return
	}
	g.monsterSprings(m, t)
}

// mineLeft is what is left of hp after a mine (e): a half, a quarter for
// a big one, at least 1.
func mineLeft(e TrapEffect, hp int) int {
	if e == TrapBigMine {
		return max((hp+3)/4, 1)
	}
	return max((hp+1)/2, 1)
}

// trapDamage hurts the player by n, by the trap why; it says whether the
// player fell.
func (g *Game) trapDamage(n int, why string) bool {
	n = g.weakened(n)
	g.HP -= n
	g.flashHurt(n)
	g.sayf("%dのダメージ。", n)
	g.event("hurt %d %s", n, why)
	if g.HP <= 0 {
		g.HP = 0
		g.end(false, "%sで倒れた", why)
		// (Brought back by 復活の草, it did not.)
		return g.Over != ""
	}
	return false
}

// warp sends the player to a free tile of a room of the floor.
func (g *Game) warp() {
	if g.grounded() {
		return
	}
	var rooms []int
	for i, r := range g.Level.Rooms {
		if !r.Dummy {
			rooms = append(rooms, i)
		}
	}
	p, ok := g.find(func() Point { return g.randomTile(g.rng, rooms[g.rng.IntN(len(rooms))]) }, needFree|needNoTrap)
	if !ok {
		return
	}
	from := g.Level.RoomAt(g.Player)
	wasInShop := g.inShop(g.Player)
	var woken []*Monster
	g.warpPlayer(func(there func()) {
		g.Player = p
		g.loosened()
		g.leaveFootprint(p)
		if room := g.Level.RoomAt(p); room != from {
			woken = append(g.wake(from), g.wake(room)...)
		}
		g.enterShop(wasInShop)
		g.look()
		there()
	})
	g.enterHouse()
	g.sayWoken(woken...)
	g.relicGlint()
	g.markSafe(p)
}
