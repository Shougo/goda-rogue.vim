package rogue

// The bot on a floor: how dangerous it is, how long it stays, its pace.

// dangerousFloorShare is the share of the monsters of a floor (by the
// weights of its table) that the player would likely lose to, from which
// the floor is dangerous: a careful player goes on at once.
const dangerousFloorShare = 0.25

// dangerousFloor says whether the floor is dangerous, by its monster
// table, as a player who knows the table of the dungeon would judge: the
// share of the monsters (by weight) that would likely beat the player one
// on one, at its HP now.
func (b *Bot) dangerousFloor(g *Game) bool {
	return b.floorDanger(g) >= dangerousFloorShare
}

// floorDanger is the share of the monsters of the floor (by the weights
// of its table) that would likely beat the player one on one, at its HP
// now.
func (b *Bot) floorDanger(g *Game) float64 {
	// (It depends on what dangerous asks of the player: remembered, as
	// it is asked at every choice.)
	attack, defense := g.Attack(), g.Defense()
	key := floorDangerKey{g.Depth, g.HP, attack, defense, g.Turn % 2}
	if d, ok := b.floorDangers[key]; ok {
		return d
	}
	if len(b.floorDangers) > 4096 {
		clear(b.floorDangers)
	}
	total, bad := 0, 0
	f := g.monsterFloor()
	for _, r := range g.Dungeon.MonsterRows {
		def := g.Dungeon.Monster(r.ID)
		if r.First > f || f > r.Last || def == nil {
			continue
		}
		total += r.Weight
		if b.dangerousOne(g, g.deepen(newMonster(def)), attack, defense) {
			bad += r.Weight
		}
	}
	d := float64(bad) / float64(max(total, 1))
	b.floorDangers[key] = d
	return d
}

// floorDangerKey is what floorDanger depends on: the floor, and the
// player as dangerous sees it.
type floorDangerKey struct{ depth, hp, attack, defense, parity int }

// threatened says whether an enemy in sight would likely beat the player
// one on one.
func (b *Bot) threatened(g *Game) bool {
	for _, m := range g.visibleEnemies() {
		if b.dangerous(g, []*Monster{m}) {
			return true
		}
	}
	return false
}

// hungry says whether the player is hungry with nothing to eat: time to
// go down and find food, not to rest. With its mouth sealed (for the
// floor), what it carries cannot be eaten: going down opens it. Food
// seen not far off is something to eat: the bots left it for the
// stairs, two tiles from a big onigiri at 42% (9 of their 41 deaths of
// hunger in deep and far in 2400 runs, 2026-12-05, were on 1F to 9F).
func (b *Bot) hungry(g *Game) bool {
	return b.lowOnFood(g) && (g.Sealed || !b.foodNear(g))
}

// lowOnFood says whether the player is hungry, but for food on the floor:
// not for two floors' turns, and no food carried, in pots too (bank; or
// none that it can eat, its mouth sealed).
func (b *Bot) lowOnFood(g *Game) bool {
	r := g.Dungeon.Rules
	return g.Fullness*r.HungerTurns/hungerRate(g) < 2*b.floorTurns() &&
		(g.Sealed || foodTotal(g) == g.Fullness && carried(g, func(it *Item) bool { return it.Def.Category == CategoryFood }) == nil)
}

// foodNear says whether food the bot would pick up is seen not far off
// (within as far as pick walks with the stairs seen).
func (b *Bot) foodNear(g *Game) bool {
	_, n, ok := b.route(g, func(p Point) bool {
		it, ok := g.ItemAt(p)
		return ok && it.Def.Category == CategoryFood && b.wants(g, p)
	})
	return ok && n <= 2*b.reach(g)
}

// defaultFloorTurns are the turns the bot expects to spend on a floor
// before it has left one.
const defaultFloorTurns = 200

// floorTurns returns the mean turns the bot has spent on the floors it
// left.
func (b *Bot) floorTurns() int {
	if b.floors == 0 {
		return defaultFloorTurns
	}
	return b.floorsTurns / b.floors
}

// track keeps the turns spent on the floors the bot left.
func (b *Bot) track(g *Game) {
	if g.Depth != b.depth {
		if b.depth != 0 {
			b.floors++
			b.floorsTurns += g.Turn - b.arrived
		}
		b.depth, b.arrived = g.Depth, g.Turn
		b.answersIn, b.consumed, b.spent = answersCarried(g), 0, 0
		b.trail, b.shut = nil, nil
	}
}

// shutTurns is for how many turns the bot keeps off the tiles it walked
// back and forth between, or stepped away from a danger on.
const shutTurns = 50

// pacing notes where the bot stands, and when it has walked back and
// forth between two tiles (seven times on them in a row: two of its
// rules undo each other there, one stepping away from a danger, say, and
// the other back to what lies beyond), shuts both for a while: its ways
// go around them, to something else.
func (b *Bot) pacing(g *Game) {
	if n := len(b.trail); n == 0 || b.trail[n-1] != g.Player {
		b.trail = append(b.trail, g.Player)
	}
	n := len(b.trail)
	if n < 7 {
		return
	}
	b.trail = b.trail[n-7:]
	t := b.trail
	if t[0] != t[1] && t[0] == t[2] && t[0] == t[4] && t[0] == t[6] && t[1] == t[3] && t[1] == t[5] {
		if b.shut == nil {
			b.shut = map[Point]int{}
		}
		b.shut[t[0]], b.shut[t[1]] = g.Turn+shutTurns, g.Turn+shutTurns
		b.trail = nil
	}
}

// answersCarried counts the answers carried: grasses, scrolls and staffs.
func answersCarried(g *Game) int {
	n := 0
	for _, it := range g.Inventory {
		if c := it.Def.Category; !it.ForSale && (c == CategoryGrass || c == CategoryScroll || c == CategoryStaff) {
			n++
		}
	}
	return n
}

// costlyFloor says whether the floor has cost the bot more answers in
// fights than it has given (the article "原始に続く穴 安定攻略への道",
// platinasun: go down at once when the answers a floor costs outweigh
// what it gives).
func (b *Bot) costlyFloor(g *Game) bool {
	found := answersCarried(g) - b.answersIn + b.consumed
	return b.spent > 0 && b.spent > found
}

// adjacent returns the enemies next to the player that it can attack.
func (b *Bot) adjacent(g *Game) []*Monster {
	var ms []*Monster
	// An invisible one next to it too: its blows tell it is there (a
	// player swings at where they come from).
	for _, m := range g.Monsters {
		if !m.hostile() || !g.Visible(m.Pos) {
			continue
		}
		if chebyshev(m.Pos, g.Player) == 1 && (g.clearFrom(g.Player, m.Pos.Sub(g.Player)) || g.wears(EffectWalls)) && g.reachesRock(m.Pos) {
			ms = append(ms, m)
		}
	}
	return ms
}

// plentyArrows is the count of arrows from which the bot shoots any
// enemy; with fewer, only those worth them.
const plentyArrows = 10

// worthArrows says whether an enemy is worth arrows (the article "原始に
// 続く穴 安定攻略への道", platinasun: do not spend arrows on enemies the
// player can outheal; shoot the costly ones while they are far): fighting
// it from full HP would kill the player at a chance of a tenth of what the
// bot accepts or more.
func (b *Bot) worthArrows(g *Game, m *Monster, hp int) bool {
	return fightDeath(g, []*Monster{m}, hp, 0) >= b.risk()/10
}

// arrowTaste is how many arrows the bot shoots at an enemy worth them
// from full HP when its HP is high and it has many (ArrowHP 3), before
// it strikes.
const arrowTaste = 2

// wantsToShoot says whether the bot, with count arrows, shoots m (by
// b.ArrowHP).
func (b *Bot) wantsToShoot(g *Game, m *Monster, count int) bool {
	if b.ShootSappers && saps(m) && !m.Dozing {
		return true
	}
	switch b.ArrowHP {
	case 6:
		return !m.Dozing
	case 0:
		return count >= plentyArrows || b.worthArrows(g, m, g.MaxHP)
	case 1:
		return count >= plentyArrows || b.worthArrows(g, m, g.HP)
	case 4, 5:
		if lethalBlows(g, m) >= g.HP {
			return true
		}
		return b.ArrowHP == 5 && count >= plentyArrows && b.shots[m] < arrowTaste && b.worthArrows(g, m, g.MaxHP)
	}
	if b.worthArrows(g, m, g.HP) {
		return true
	}
	return b.ArrowHP == 3 && count >= plentyArrows && b.shots[m] < arrowTaste && b.worthArrows(g, m, g.MaxHP)
}

// saps says whether m's blows lower what the player is for good: its
// strength (毒), or two levels or more at once (レベル). The bot keeps
// out of blows with those, shooting them (Shougo 2026-12-14: a lower
// strength weakens the deck; one level is fine, two are not).
func saps(m *Monster) bool {
	if m.Sealed {
		return false
	}
	if a, ok := m.ability(AbilityPoison); ok && a.Values[1] > 0 {
		return true
	}
	a, ok := m.ability(AbilityLevelDrain)
	return ok && a.Values[1] >= 2
}

// lowersMax says whether m's poison takes the max strength of the player
// too (大蛇): the bots throw a grass of 解毒 known at it, which kills it
// (Shougo 2026-12-21: only at such a one; else drinking it is quicker).
func lowersMax(m *Monster) bool {
	a, ok := m.ability(AbilityPoison)
	return ok && a.Values[2] > 0
}

// pulledBackMax is how many times in a row the bot flees and is back on
// the tile it fled from (pulled back: a frog of 引き寄せ, its reach 3, at
// 100%) before it stops fleeing for shutTurns: a bot did so 860 times in a
// monster house, none of the others able to reach it, till the wind.
const pulledBackMax = 3

// fled notes a flight from the player's tile (the rule 危険に答える): back
// there pulledBackMax times in a row, the bot stops fleeing a while.
func (b *Bot) fled(g *Game) {
	if g.Player == b.fledFrom {
		b.pulledBack++
	} else {
		b.fledFrom, b.pulledBack = g.Player, 1
	}
	if b.pulledBack >= pulledBackMax {
		b.noFleeTill, b.pulledBack = g.Turn+shutTurns, 0
		b.pulledBy = puller(g) != nil
	}
}

// puller returns an awake enemy in sight that pulls (a frog), or nil.
func puller(g *Game) *Monster {
	for _, m := range g.visibleEnemies() {
		if _, ok := m.ability(AbilityPull); ok && !m.Dozing {
			return m
		}
	}
	return nil
}
