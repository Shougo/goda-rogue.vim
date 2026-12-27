package rogue

import (
	"math"
	"slices"
)

// The worth of a bracelet to the careful bot is not fixed: it is worked
// out when the bot decides what to wear, from the floor and the player
// (Shougo 2026-12-13, claude/bracelets-2026-12-13.md). It comes in
// steps, as a player weighs them:
const (
	worthNone = iota // only a price: taken off
	worthLow         // harmless, little use here
	worthMid         // of use on the floors near, or a little here
	worthHigh        // of use here
	worthTop         // the best there is
)

// nearFloors is how many floors ahead the bot looks to the monster table
// for the enemies a bracelet of warding wards off ("near floors").
const nearFloors = 3

// braceletWorth is the worth of the bracelet it to the bot now. One it
// does not know is worth the mean of the kinds it may be, when its price
// narrows them to narrowKinds or fewer (Shougo 2026-12-14: the prices
// tell the kinds apart); else little: it is tried on (tryOn).
func (b *Bot) braceletWorth(g *Game, it *Item) int {
	if spoiled(it) && !it.Equipped {
		return worthNone
	}
	def, n := b.kindsOf(g, it)
	if n == 1 && def != nil {
		return b.kindWorth(g, def)
	}
	kinds := b.mayBe(g, it)
	if len(kinds) == 0 || len(kinds) > narrowKinds {
		return worthLow
	}
	sum := 0
	for _, def := range kinds {
		sum += b.kindWorth(g, def)
	}
	return int(math.Round(float64(sum) / float64(len(kinds))))
}

// narrowKinds is how many kinds a bracelet not known may be, at most, for
// the bot to weigh it by them (braceletWorth): those of a price.
const narrowKinds = 4

// measuredWorth is the worth of a bracelet of the kind def where the
// bracelets are known from the start (Rules.BraceletsKnown), by what each
// one worn from 1F to the end does (腕輪の迷宮 50F, 300 runs each,
// 2026-12-28: 47% cleared with none, 64% with しあわせ, 60% with 力,
// 見切り, 罠使い and 浮遊, 55-57% with 胃縮小, 会心, 反撃 and 節食, 49% with
// those that sense; the ten wards 2 or 3 points each). kindWorth
// puts the wards first, and the bot wore the eight strongest a
// twentieth of the time. ok is false for the kinds not measured, those
// worth something only now and then, and elsewhere: not known, choosing
// better changes nothing (47.5% cleared, 48% as before).
func measuredWorth(g *Game, def *ItemDef) (worth int, ok bool) {
	if !g.Dungeon.Rules.BraceletsKnown {
		return 0, false
	}
	if s := g.Dungeon.Seal(def.Seal); s != nil {
		switch s.Effect {
		case SealDodge:
			return worthTop, true
		case SealCrit, SealCounter, SealNoHunger:
			return worthHigh, true
		}
		return worthLow, true
	}
	switch def.Effect {
	case EffectStrength, EffectHappy, EffectTrapper:
		return worthTop, true
	case EffectFloat, EffectSmallStomach:
		return worthHigh, true
	case EffectSenseEnemy, EffectSenseStairs, EffectBigStomach:
		return worthMid, true
	case EffectHungry:
		// (Without the worth of food it starves: nothing gained.)
		return worthNone, true
	case EffectNoSleep, EffectNoConfuse, EffectNoBlind, EffectNoSeal, EffectNoWeak, EffectNoCurse,
		EffectNoTheft, EffectNoRust, EffectNoStarve, EffectBlastGuard:
		return worthLow, true
	}
	return 0, false
}

// kindWorth is the worth of a bracelet of the kind def to the bot now.
func (b *Bot) kindWorth(g *Game, def *ItemDef) int {
	if w, ok := measuredWorth(g, def); ok {
		return w
	}
	if s := g.Dungeon.Seal(def.Seal); s != nil {
		return b.sealBraceletWorth(g, s)
	}
	switch e := def.Effect; e {
	case EffectStrength:
		return fightWorth(g, braceletBoost{strength: def.Strength})
	case EffectCursePower:
		return fightWorth(g, braceletBoost{strength: cursedCarried(g) * def.Strength})
	case EffectUnknownPower:
		n := unknownCarried(g)
		if n >= manyUnknown {
			return worthTop
		}
		return fightWorth(g, braceletBoost{strength: n * def.Strength})
	case EffectHungry:
		// Food much and the enemies strong: the blows do more.
		w := fightWorth(g, braceletBoost{rate: float64(def.Strength) / 100})
		switch ff := b.foodFloors(g); {
		case ff < regenOff:
			return worthNone
		case ff < 2*regenOn:
			w = min(w-1, worthMid)
		}
		return max(w, worthLow)
	case EffectRegen:
		// Late, trading blows with strong enemies, with food enough;
		// otherwise only to heal (bracelet).
		if late(g) && tableLoss(g, braceletBoost{}) >= strongLoss && b.foodFloors(g) >= regenOn {
			return worthHigh
		}
		return worthNone
	case EffectNoSleep, EffectNoConfuse, EffectNoBlind, EffectNoSeal, EffectNoWeak, EffectNoCurse,
		EffectNoTheft, EffectNoRust, EffectNoStarve, EffectBlastGuard:
		return wardWorth(g, func(m *MonsterDef) bool { return slices.Contains(monsterWards(m), e) })
	case EffectBigStomach:
		return b.foodWorth(g)
	case EffectHappy:
		// To level up early and in the middle; nothing late.
		if late(g) {
			return worthLow
		}
		return worthHigh
	case EffectTrapper:
		// Always very good, but on the first floors a trap does not kill.
		if early(g) {
			return worthLow
		}
		return worthTop
	case EffectFloat:
		// Better than 水渡り: deep, where traps kill, or over water.
		if early(g) && !hasWater(g) {
			return worthLow
		}
		return worthHigh
	case EffectWaterWalk:
		// Where there is water: an island, a short cut.
		if hasWater(g) {
			return worthHigh
		}
		return worthLow
	case EffectWalls:
		// Deep, to get away (throughWalls); nothing on the first floors.
		switch {
		case early(g):
			return worthLow
		case late(g) || tableLoss(g, braceletBoost{}) >= strongLoss:
			return worthHigh
		}
		return worthMid
	case EffectStealth:
		// Late, the sleeping enemies left asleep are those not fled from.
		switch {
		case !late(g):
			return worthLow
		case tableLoss(g, braceletBoost{}) >= strongLoss:
			return worthHigh
		}
		return worthMid
	case EffectSureThrow:
		return throwWorth(g, false)
	case EffectPierce, EffectShooter:
		// The more arrows, the more; in a monster house, above all.
		w := throwWorth(g, true)
		if inHouse(g) && w >= worthMid {
			w = worthTop
		}
		return w
	case EffectSenseStairs, EffectSenseEnemy:
		// Always among the best, the more the stronger the enemies are
		// than the player (the stairs within reach are seen: senseStairs;
		// the bot walks round the enemies sensed: senseLines).
		if tableLoss(g, braceletBoost{}) >= strongLoss {
			return worthTop
		}
		return worthHigh
	case EffectSenseItem:
		// About half of 気配察知: the bot explores toward the items it
		// senses (senseItems).
		if tableLoss(g, braceletBoost{}) >= strongLoss {
			return worthHigh
		}
		return worthMid
	case EffectCritTaken:
		// With a shield of 防恨 only: the critical blows of the enemies
		// (1.5 times) do less than their others then, a guard against
		// damage.
		c, guard := float64(def.Strength)/100, float64(min(g.sealStrength(SealCritGuard), 100))/100
		cut := 1 - (1 - c + c*critTakenRate/100*(1-guard))
		if cut <= 0 {
			return worthNone
		}
		return fightWorth(g, braceletBoost{cut: cut})
	case EffectSmallStomach:
		// Less damage from the blows, but less room for food.
		// Deep, against strong enemies, it is the way to get through
		// (Shougo: high when fleeing deep).
		w := fightWorth(g, braceletBoost{cut: float64(def.Strength) / 100})
		ff := b.foodFloors(g)
		if late(g) && tableLoss(g, braceletBoost{}) >= strongLoss && ff >= 2*regenOn {
			w = max(w, worthHigh)
		}
		if ff < 2*regenOn {
			w--
		}
		return max(w, worthLow)
	case EffectBargain:
		// Money, and a shop to spend it on.
		if g.Shop != nil && g.Gold >= bargainGold {
			return worthHigh
		}
		return worthLow
	case EffectDrops:
		// Short of goods: what the enemies drop is worth the leaks.
		if supplies(g) < fewSupplies {
			return worthMid
		}
		return worthNone
	case EffectGoldLeak:
		// Piles of money to throw (botmoney.go), as the floors have.
		return worthLow
	case EffectClumsy:
		// Only with a trap found near, and something to throw at an
		// enemy on it (clumsyThrow).
		if nearLureTrap(g) && junkToThrow(g) != nil {
			return worthMid
		}
		return worthNone
	case EffectCall, EffectLeap, EffectBlast:
		// 転移 and 爆発 are put on as answers to a danger (leapAnswers).
		return worthNone
	}
	return worthLow
}

// sealBraceletWorth is the worth of a bracelet with the ability s: 会心,
// 見切り, 反撃 by the fight, 節食 by the food, 身躱し a guard against the
// enemies that shoot or throw.
func (b *Bot) sealBraceletWorth(g *Game, s *SealDef) int {
	share := float64(min(g.Dungeon.Rules.braceletSeal(s), 100)) / 100
	switch s.Effect {
	case SealCrit:
		return fightWorth(g, braceletBoost{crit: share})
	case SealDodge:
		// Blows missing are as much less damage.
		return fightWorth(g, braceletBoost{cut: share})
	case SealCounter:
		return fightWorth(g, braceletBoost{counter: share})
	case SealNoHunger:
		return b.foodWorth(g)
	case SealDodgeThrown:
		return wardWorth(g, func(m *MonsterDef) bool {
			return slices.ContainsFunc(m.Abilities, func(a Ability) bool { return a.Name == AbilityShoot || a.Name == AbilityThrow })
		})
	}
	return worthLow
}

// bargainGold is the money from which a bracelet of 値切り is worth it in
// a shop, and fewSupplies the items carried below which one of 垂れ流し
// is.
const (
	bargainGold = 500
	fewSupplies = 8
)

// hasWater says whether the player has seen water on the floor.
func hasWater(g *Game) bool {
	l := g.Level
	for i, t := range l.Tiles {
		if t == TileWater && g.Knows(Point{i % l.W, i / l.W}) {
			return true
		}
	}
	return false
}

// supplies is how many items the player carries, not equipped, but
// bracelets: one put on or taken off would change the worth of 垂れ流し
// (腕輪の迷宮 2026-12-21: with one carried at the edge of fewSupplies,
// the bot took it off for 垂れ流し, then, 垂れ流し worth nothing, put it
// on again, 200 times on a floor).
func supplies(g *Game) int {
	n := 0
	for _, it := range g.Inventory {
		if !it.Equipped && !it.ForSale && it.Def.Category != CategoryBracelet {
			n++
		}
	}
	return n
}

// cursedCarried is how many cursed items the player carries (in pots
// not counted), as 呪い力 counts them.
func cursedCarried(g *Game) int {
	n := 0
	for _, it := range g.Inventory {
		if it.Cursed {
			n++
		}
	}
	return n
}

// unknownCarried is how many kinds not identified the player carries, as
// 未知力 counts them, bracelets of 未知力 left out (the one weighed is
// one).
func unknownCarried(g *Game) int {
	n := g.unknownKinds(nil)
	if slices.ContainsFunc(g.Inventory, func(it *Item) bool {
		return it.Def.Effect == EffectUnknownPower && !it.ForSale && g.unidentified(it.Def)
	}) {
		n--
	}
	return n
}

// manyUnknown is from how many kinds not identified a bracelet of 未知力
// is worth the most: at 3, 6 of strength, twice the bracelet of ちから.
// fightWorth alone puts it below the bracelets that show the stairs or
// the enemies, and the bot carried it to the end not worn (物忘れの迷宮,
// 200 runs: worn on 9% of the last floors, 41.5% cleared; so, 67% and
// 53.5%, 2026-12-28).
const manyUnknown = 3

// early and late are the first third and the last third of the course.
func early(g *Game) bool { return g.Depth*3 <= g.Dungeon.Floors }
func late(g *Game) bool  { return g.Depth*3 > g.Dungeon.Floors*2 }

// foodWorth is the worth of a bracelet that is as food (節食, 胃拡張):
// the less food, the more.
func (b *Bot) foodWorth(g *Game) int {
	switch ff := b.foodFloors(g); {
	case ff < regenOff:
		return worthTop
	case ff < 2*regenOn:
		return worthMid
	}
	return worthLow
}

// throwWorth is the worth of a bracelet for throwing (百発百中) or for
// arrows only (遠投, 射撃): by how much there is to throw.
func throwWorth(g *Game, arrows bool) int {
	n := 0
	for _, it := range g.Inventory {
		switch {
		case it.Def.Category == CategoryArrow:
			n += max(it.Count, 1)
		case !arrows && throwsFor(it):
			n++
		}
	}
	switch {
	case n >= manyThrows:
		return worthHigh
	case n >= manyThrows/2:
		return worthMid
	}
	return worthLow
}

// manyThrows is how much to throw makes a bracelet for it worth wearing.
const manyThrows = 20

// throwsFor says whether it is a thing the bots throw for damage.
func throwsFor(it *Item) bool {
	return !it.Equipped && (it.Def.Category == CategoryWeapon || it.Def.Category == CategoryShield)
}

// monsterWards are the effects of the bracelets that ward off what the
// monster m does to the player.
func monsterWards(m *MonsterDef) []Effect {
	var es []Effect
	for _, a := range m.Abilities {
		switch a.Name {
		case AbilityAfflict:
			if e, ok := afflictWards[a.Values[2]]; ok {
				es = append(es, e)
			}
		case AbilityMagic:
			for _, me := range a.Effects {
				if e, ok := magicWards[me]; ok {
					es = append(es, e)
				}
			}
		case AbilitySteal, AbilityRuin:
			es = append(es, EffectNoTheft)
		case AbilityRust:
			es = append(es, EffectNoRust)
		case AbilityCurse:
			es = append(es, EffectNoCurse)
		case AbilityHunger:
			es = append(es, EffectNoStarve)
		case AbilityExplode:
			es = append(es, EffectBlastGuard)
		}
	}
	return es
}

// afflictWards and magicWards are the bracelets that ward off the states
// of AbilityAfflict and the bolts of AbilityMagic.
var (
	afflictWards = map[int]Effect{afflictBlind: EffectNoBlind, afflictSleep: EffectNoSleep, afflictConfuse: EffectNoConfuse,
		afflictWeaken: EffectNoWeak, afflictMute: EffectNoSeal}
	magicWards = map[MagicEffect]Effect{MagicSleep: EffectNoSleep, MagicConfuse: EffectNoConfuse, MagicBlind: EffectNoBlind,
		MagicSeal: EffectNoSeal}
)

// wardWorth is the worth of a bracelet of warding against the monsters
// for which wards says so: high when the monster table has one on this
// floor, middling when on one of the nearFloors next, low otherwise.
func wardWorth(g *Game, wards func(*MonsterDef) bool) int {
	for d := g.Depth; d <= min(g.Depth+nearFloors, g.Dungeon.Floors); d++ {
		f := g.Dungeon.monsterFloor(d)
		for _, r := range g.Dungeon.MonsterRows {
			if r.First > f || f > r.Last || r.Weight <= 0 {
				continue
			}
			if def := g.Dungeon.Monster(r.ID); def != nil && wards(def) {
				if d == g.Depth {
					return worthHigh
				}
				return worthMid
			}
		}
	}
	return worthLow
}

// braceletBoost is what a bracelet adds to a fight: strength, a rate of
// more damage (大食い), the shares of critical blows and of damage sent
// back, and a share less of damage taken, counted as the defense that
// does as much (Shougo 2026-12-13).
type braceletBoost struct {
	strength      int
	rate          float64
	crit, counter float64
	cut           float64
}

// cutDefense is the defense to add to d for the damage taken to be cut
// by the share cut: the damage goes as k / (k + defense).
func cutDefense(k, d int, cut float64) int {
	if cut <= 0 {
		return 0
	}
	return int(math.Round(float64(k+d)/(1-min(cut, 0.9)))) - k - d
}

// strongLoss is the tableLoss from which the enemies are strong.
const strongLoss = 0.3

// tableLoss is the share of the max HP the player expects to lose
// fighting a monster of the table of the floor one on one, as the mean of
// the table by weight, with the boost x and no bracelet else: its blows
// (the hits to kill counted whole), its hit rate, the blows of the monster
// (speed counted).
func tableLoss(g *Game, x braceletBoost) float64 {
	r := g.Dungeon.Rules
	k := float64(r.DefenseK)
	s := g.Strength + x.strength
	attack := float64(g.attackWith(s))
	total, loss := 0.0, 0.0
	for _, row := range g.floorTables().monsters {
		if row.weight <= 0 {
			continue
		}
		m := row.Monster
		blow := max(attack*k/(k+float64(m.Defense)), 1) * (1 + x.crit) * (1 + x.rate)
		hit := float64(max(evaded(r.PlayerHitRate, m, false), 1)) / 100
		taken := meanHit(asIfHit(g, cutDefense(r.DefenseK, g.Defense(), x.cut), m))
		if m.Speed == SpeedDouble {
			taken *= 2
		}
		// The damage sent back is as more blows.
		per := blow + x.counter*taken/hit
		turns := math.Ceil(float64(m.MaxHP)/per-1e-9) / hit
		loss += float64(row.weight) * min(taken*turns/float64(max(g.MaxHP, 1)), 2)
		total += float64(row.weight)
	}
	if total == 0 {
		return 0
	}
	return loss / total
}

// asIfHit is hitDamages with the defense of the player more by n.
func asIfHit(g *Game, n int, m *Monster) []float64 {
	was := g.asIfDefense
	g.asIfDefense += n
	defer func() { g.asIfDefense = was }()
	return hitDamages(g, m)
}

// fightWorth is the worth of a bracelet that boosts the fight by x: by
// how much less of the max HP the player loses to a monster of the table,
// against no bracelet. A blow fewer to kill (the hits counted whole) is
// what it is worth: the stronger the enemies, the more.
func fightWorth(g *Game, x braceletBoost) int {
	gain := tableLoss(g, braceletBoost{}) - tableLoss(g, x)
	switch {
	case gain >= 0.2:
		return worthHigh
	case gain >= 0.07:
		return worthMid
	}
	return worthLow
}

// inHouse says whether the player is in the monster house of the floor,
// found.
func inHouse(g *Game) bool {
	return g.House >= 0 && g.Level.RoomAt(g.Player) == g.House
}

// clumsyReach is how far from the player a trap found makes a bracelet of
// 投げ下手 worth wearing.
const clumsyReach = 4

// nearLureTrap says whether a trap found that does something to a
// monster (lureTraps) is within clumsyReach of the player.
func nearLureTrap(g *Game) bool {
	for _, t := range g.Traps {
		if t.Found && lureTraps[t.Def.Effect] && chebyshev(t.Pos, g.Player) <= clumsyReach {
			return true
		}
	}
	return false
}

// junkToThrow is an item carried of no use to the bot, to throw: not a
// bracelet of 投げ下手 (off, it was the junk that made it worth wearing,
// and on, none was left: the bot put it on and took it off each turn
// till the wind, far 99F 10F, 2026-12-18).
func junkToThrow(g *Game) *Item {
	return carried(g, func(it *Item) bool {
		return !it.Equipped && !it.ForSale && it.Def.Category != CategoryPot && !(it.Def.Category == CategoryBracelet && it.Def.Effect == EffectClumsy) &&
			useless(g, it)
	})
}

// clumsyThrow throws, wearing a bracelet of 投げ下手 (what is thrown
// misses and falls at the feet of the monster aimed at, setting off the
// trap it stands on), an item of no use at an enemy on a trap found that
// does something to it (lureTraps), the first creature on its line.
func (b *Bot) clumsyThrow(g *Game) (string, []string) {
	if !g.wears(EffectClumsy) {
		return "", nil
	}
	junk := junkToThrow(g)
	if junk == nil {
		return "", nil
	}
	for _, m := range g.visibleEnemies() {
		t := g.foundTrapAt(m.Pos)
		if m.Keeper || t == nil || !lureTraps[t.Def.Effect] {
			continue
		}
		d, ok := Point{}, false
		if chebyshev(m.Pos, g.Player) == 1 {
			d, ok = m.Pos.Sub(g.Player), g.clearFrom(g.Player, m.Pos.Sub(g.Player))
		} else {
			var n int
			d, n, ok = g.lineTo(g.Player, m.Pos, throwRange)
			for i, p := 1, g.Player; ok && i < n; i++ {
				p = p.Add(d)
				ok = g.MonsterAt(p) == nil
			}
		}
		if !ok {
			continue
		}
		if name := directionName(d); g.Facing != name {
			return "turn", []string{name}
		}
		return b.use(junk, commandThrow)
	}
	return "", nil
}

// senseReach is how near to an enemy sensed, dangerous, the bot does not
// walk (senseLines), round it if it can.
const senseReach = 2

// senseLines are, wearing a bracelet of 気配察知, the tiles near the
// enemies sensed out of sight, awake and dangerous to the player one on
// one: the bot walks round them (lines), as a player who sees them on the
// map does (Shougo 2026-12-13).
func (b *Bot) senseLines(g *Game, lines map[Point]bool) map[Point]bool {
	if !g.wears(EffectSenseEnemy) {
		return lines
	}
	for _, m := range g.Monsters {
		if !m.hostile() || m.asleep() || g.Visible(m.Pos) || !g.sensesMonster(m.Pos) || g.hidden(m) ||
			!b.dangerous(g, []*Monster{m}) {
			continue
		}
		for y := -senseReach; y <= senseReach; y++ {
			for x := -senseReach; x <= senseReach; x++ {
				lines = addLine(lines, m.Pos.Add(Point{x, y}))
			}
		}
	}
	return lines
}

// senseItems explores, wearing a bracelet of 道具感知, toward the nearest
// item sensed out of sight that the bot would take: to a tile to explore
// from near it (senseItemNear).
func (b *Bot) senseItems(g *Game) (string, []string) {
	if !g.wears(EffectSenseItem) || g.Blind > 0 {
		return "", nil
	}
	var near *Item
	for _, it := range g.Items {
		if g.IsSeen(it.Pos) || it.ForSale || useless(g, it) {
			continue
		}
		if near == nil || chebyshev(it.Pos, g.Player) < chebyshev(near.Pos, g.Player) {
			near = it
		}
	}
	if near == nil {
		return "", nil
	}
	return b.approach(g, func(p Point) bool { return b.unexplored(g, p) && chebyshev(p, near.Pos) <= senseItemNear })
}

// senseItemNear is how near to an item sensed a tile to explore from
// leads the bot (senseItems).
const senseItemNear = 6
