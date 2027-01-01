package rogue

// The bot fighting: hitting, guarding its allies, waiting for enemies,
// chasing them.

import "slices"

// sanctuaryWait is how many turns the bot waits on a scroll of 聖域 with
// no enemy next to it before it goes on (an enemy may never come).
const sanctuaryWait = 20

// holdSanctuary keeps the bot on a scroll of 聖域 while it sees enemies:
// no enemy attacks it there. It hits one next to it (fight), else waits
// (and heals), up to sanctuaryWait turns; not with one about to explode
// (fused).
func (b *Bot) holdSanctuary(g *Game) (string, []string) {
	ms := g.visibleEnemies()
	if !g.sanctuary(g.Player) || len(ms) == 0 || slices.ContainsFunc(ms, func(m *Monster) bool { return m.Fused }) {
		b.sanctuaryWaited = 0
		return "", nil
	}
	if len(b.adjacent(g)) > 0 {
		b.sanctuaryWaited = 0
		return b.fight(g)
	}
	if b.sanctuaryWaited >= sanctuaryWait {
		return "", nil
	}
	b.sanctuaryWaited++
	return "wait", nil
}

// fight attacks an enemy next to the player: the one that does the most
// damage for the turns it takes to kill (threat), then the weakest. (The
// weakest alone: a bot of HP 13 struck a 下忍 of HP 18 come up, not the
// 熊 of HP 19 next to it, and the 熊 killed it with a blow of 16.)
func (b *Bot) fight(g *Game) (string, []string) {
	ms := b.adjacent(g)
	if len(ms) == 0 {
		return "", nil
	}
	m := slices.MinFunc(ms, func(a, c *Monster) int {
		if ta, tc := threat(g, a), threat(g, c); ta != tc {
			return cmpFloat(tc, ta)
		}
		return a.HP - c.HP
	})
	// The one on an ally first (Shougo 2026-12-01: the bots keep their
	// allies alive, with 仲間を失わない or not).
	if i := slices.IndexFunc(ms, func(e *Monster) bool { return b.onAlly(g, e) }); i >= 0 {
		m = ms[i]
	}
	// One that ranks up or heals the others (鼓舞, 回復), awake, before
	// them (Brogue's conjurers, Shougo 2026-12-08).
	if i := slices.IndexFunc(ms, func(e *Monster) bool { return supporter(e) && !e.Dozing && len(ms) > 1 }); i >= 0 {
		m = ms[i]
	}
	name := directionName(m.Pos.Sub(g.Player))
	if g.Facing != name {
		return "turn", []string{name}
	}
	return "attack", nil
}

// threat is the mean damage m does the player in a turn for each turn it
// takes to kill (killTurns): 0 asleep.
func threat(g *Game, m *Monster) float64 {
	if m.asleep() {
		return 0
	}
	return meanHit(hitDamages(g, m)) * float64(m.Speed.attacks(g.Turn)) / max(killTurns(g, m), 1)
}

// onAlly says whether the enemy m is next to an ally.
func (b *Bot) onAlly(g *Game, m *Monster) bool {
	return slices.ContainsFunc(g.allies(), func(a *Monster) bool { return chebyshev(a.Pos, m.Pos) <= 1 })
}

// guard keeps the allies alive (Shougo 2026-12-01, with 仲間を失わない or
// not: under it, the bots lost their 鼠 on the first floor): a grass of
// HP thrown at one hurt next to the player, and a walk to the enemy on
// one (guardReach at most).
func (b *Bot) guard(g *Game) (string, []string) {
	for _, a := range g.allies() {
		if a.HP*2 >= a.MaxHP || chebyshev(a.Pos, g.Player) != 1 || !g.clearFrom(g.Player, a.Pos.Sub(g.Player)) {
			continue
		}
		grass := carried(g, func(it *Item) bool {
			return it.Def.Category == CategoryGrass && b.known(g, it, EffectHeal)
		})
		if grass == nil {
			break
		}
		if name := directionName(a.Pos.Sub(g.Player)); g.Facing != name {
			return "turn", []string{name}
		}
		return b.use(grass, commandThrow)
	}
	// (Out of sight too: the messages of its fight tell where it is.)
	var near *Monster
	for _, m := range g.Monsters {
		if !m.hostile() || m.Dozing || !b.onAlly(g, m) {
			continue
		}
		// (Next to the player already and struck from here, fight has
		// it. Next to it across a corner, it cannot be struck from
		// here: on to where it can (from a doorway, a bot went back and
		// forth while its ally was beaten).)
		d := chebyshev(m.Pos, g.Player)
		if d == 1 && g.clearFrom(g.Player, m.Pos.Sub(g.Player)) || d > guardReach {
			continue
		}
		if near == nil || d < chebyshev(near.Pos, g.Player) {
			near = m
		}
	}
	if near != nil {
		return b.walk(g, func(p Point) bool {
			return chebyshev(p, near.Pos) == 1 && g.clearFrom(p, near.Pos.Sub(p))
		})
	}
	// An ally away (hurt enough for the bot to rest for it, the bot able
	// to rest, or any under 仲間を失わない): to it, to keep together (and
	// rest by it). (Hurt less, or the bot hungry, rest does not wait for
	// it: the bot went back to it, explored away, and back again.)
	_, keep := g.rule(ChallengeKeepAllies)
	for _, a := range g.allies() {
		if (keep || allyHurt(a) && b.canRest(g)) && chebyshev(a.Pos, g.Player) > 2 && chebyshev(a.Pos, g.Player) <= guardReach {
			return b.walk(g, func(p Point) bool { return chebyshev(p, a.Pos) <= 1 })
		}
	}
	return "", nil
}

// allyHurt says whether the bots rest for the ally a (rest): below 70%
// of its HP.
func allyHurt(a *Monster) bool { return a.HP*10 < a.MaxHP*7 }

// guardReach is how far the bot goes to an enemy on an ally.
const guardReach = 8

// await waits for an enemy coming, two tiles away, so as to strike
// first when it steps next to the player, as players do (Shougo's replay
// of 2026-11-24: he swung at the air while one came). Not for one that
// does not come (still, fleeing, an archer or a mage: chase), nor
// twice for the same one when it did not come: any of them (a bot waited
// for four that did not come, one after the other, 700 turns).
func (b *Bot) await(g *Game) (string, []string) {
	b.awaitOn(g)
	for _, m := range g.visibleEnemies() {
		if m.Dozing || chebyshev(m.Pos, g.Player) != 2 || !g.sees(m.Pos, g.Player) || m.still() {
			continue
		}
		_, flees := m.ability(AbilityFlee)
		if strikesFromAfar(m) || flees || m.Fled {
			continue
		}
		if at, ok := b.awaited[m]; ok && at == m.Pos {
			// It did not come: go on.
			continue
		}
		b.awaited[m] = m.Pos
		if action, args := b.reachAt(g, m); action != "" {
			return action, args
		}
		return "wait", nil
	}
	return "", nil
}

// goForReach is how far the careful bot walks to an enemy (goForFoe).
const goForReach = 10

// goForFoe walks to the enemy in sight, the only one, awake, three tiles
// away or more and in reach, that the bot would beat one on one, to
// strike it, rather than explore or pick up on with it about, as the
// player of issue #6 did (66 times in the run; thieves the most): not to
// one that does not come (chase), flees, or is a shopkeeper; the
// careful bot, with GoFor. Careful, 1200 runs: cave 928 -> 956 cleared,
// far 50F 118 -> 115. One bound (かなしばり, until struck) does not come:
// the bot walks up to it from two tiles too, or it would step to it and
// away again, exploring, as long as it stays bound.
func (b *Bot) goForFoe(g *Game) (string, []string) {
	if !b.GoFor || b.Style == BotReckless {
		return "", nil
	}
	ms := g.visibleEnemies()
	if len(ms) != 1 {
		return "", nil
	}
	m := ms[0]
	_, flees := m.ability(AbilityFlee)
	near := 3
	if m.Bound > 0 {
		near = 2
	}
	if m.Dozing || m.Keeper || flees || m.Fled || strikesFromAfar(m) || m.still() || chebyshev(m.Pos, g.Player) < near || b.dangerous(g, ms) {
		return "", nil
	}
	next := func(p Point) bool { return chebyshev(p, m.Pos) == 1 && g.clearFrom(p, m.Pos.Sub(p)) }
	if _, n, ok := b.route(g, next); !ok || n > goForReach {
		return "", nil
	}
	return b.walk(g, next)
}

// arriveTurns is how many turns the bots wait on a floor they have come
// down to, in a room.
const arriveTurns = 5

// arrive waits a few turns on coming down to a floor where monsters of
// 壁抜け appear (wallsHere; not on 1F, where the run starts, nor on the
// last, where the stairs end it), in a room (not a shop: by the shopkeeper): the
// monsters awake come to the player there, where it fights them one by
// one, not in a corridor, where those of 壁抜け strike from the rock out
// of its reach (Shougo, 2026-12-06).
func (b *Bot) arrive(g *Game) (string, []string) {
	if g.Depth == 1 || g.Depth >= g.Dungeon.Floors || g.FloorTurns >= arriveTurns || g.Level.RoomAt(g.Player) < 0 || g.entrance(g.Player) || g.inShop(g.Player) || !wallsHere(g) {
		return "", nil
	}
	return "wait", nil
}

// wallsHere says whether monsters of 壁抜け appear on the floor, by its
// list of monsters (showBestiary) as a player would (Shougo, 2026-12-06:
// waiting is for them only).
func wallsHere(g *Game) bool {
	defs, _ := g.Dungeon.FloorMonsters(g.Depth)
	for _, d := range defs {
		for _, a := range d.Abilities {
			if a.Name == AbilityWalls {
				return true
			}
		}
	}
	return false
}

// awaitOn starts the enemies awaited (await, approach) afresh on a new
// floor.
func (b *Bot) awaitOn(g *Game) {
	if b.awaitedOn != g.Level {
		b.awaited, b.awaitedOn = map[*Monster]Point{}, g.Level
		b.lured, b.led = nil, nil
	}
}

// reachAt strikes m, coming two tiles away on a line, with a weapon of 間合い
// (長槍) as it comes, rather than waiting for it.
func (b *Bot) reachAt(g *Game, m *Monster) (string, []string) {
	if g.sealShare(SealReach) <= 0 {
		return "", nil
	}
	v := m.Pos.Sub(g.Player)
	if v.X != 0 && v.Y != 0 && abs(v.X) != abs(v.Y) {
		return "", nil
	}
	d := Point{sign(v.X), sign(v.Y)}
	mid := g.Player.Add(d)
	if !g.clearFrom(g.Player, d) || !g.Level.At(mid).Open() || !g.clearFrom(mid, d) || g.MonsterAt(mid) != nil {
		return "", nil
	}
	if name := directionName(d); g.Facing != name {
		// (Turning takes no turn: it waits on no longer.)
		delete(b.awaited, m)
		return "turn", []string{name}
	}
	return "attack", nil
}

// strikesFromAfar says whether m strikes the player from where it stands
// rather than coming next to it: an archer, a mage, one that swoops from
// a knight's move away (the eagles: the bots waited for one that hit them
// to death, never coming), one that strikes two tiles away.
func strikesFromAfar(m *Monster) bool {
	for _, a := range []AbilityName{AbilityShoot, AbilityMagic, AbilityKnight, AbilityLong, AbilityBreath, AbilityFrost, AbilityVenom} {
		if _, ok := m.ability(a); ok {
			return true
		}
	}
	return false
}

// chase goes for an enemy in sight, awake, that strikes from afar
// (strikesFromAfar): it does not come. The way keeps off its lines, if it
// can.
func (b *Bot) chase(g *Game) (string, []string) {
	var archer *Monster
	for _, m := range g.visibleEnemies() {
		if strikesFromAfar(m) && !m.Dozing &&
			(archer == nil || chebyshev(m.Pos, g.Player) < chebyshev(archer.Pos, g.Player)) {
			archer = m
		}
	}
	if archer == nil || chebyshev(archer.Pos, g.Player) <= 1 && g.clearFrom(g.Player, archer.Pos.Sub(g.Player)) {
		// (Next to it across a corner of the walls, it cannot be struck
		// from here, and fight leaves it: on to where it can (a bot went
		// back and forth next to a cannon).)
		return "", nil
	}
	if archer.still() && g.HP*2 < g.MaxHP {
		// One that never moves (a cannon), the bot hurt: out of its
		// lines rather than through them (the bots walked to cannons
		// under their fire and died on the way).
		lines := b.lines(g)
		if !lines[g.Player] {
			return "", nil
		}
		return b.walk(g, func(p Point) bool { return !lines[p] })
	}
	// Not with other enemies awake coming at it: they are next to it
	// by the time it is next to the archer. The bot stepped in between a
	// 鷲王 and two more, and died fighting the three at once; Claude
	// stood, let them come one by one, and lived (45F of far 50F,
	// 2026-12-14). Careful 400 runs: far 50F 129 -> 139 cleared, the
	// cave 327 -> 336.
	if slices.ContainsFunc(g.visibleEnemies(), func(m *Monster) bool {
		return m != archer && !m.Dozing && !strikesFromAfar(m) && chebyshev(m.Pos, g.Player) <= 3
	}) {
		return "", nil
	}
	if action, args := b.walk(g, func(p Point) bool {
		return chebyshev(p, archer.Pos) == 1 && g.clearFrom(p, archer.Pos.Sub(p))
	}); action != "" || !archer.still() {
		return action, args
	}
	// No tile next to a cannon seen yet (it stands in a dark room): on
	// toward it, through the tiles to explore nearer to it (a bot kept off
	// one on the stairs, its lines across the way in, till the wind).
	near := chebyshev(archer.Pos, g.Player)
	return b.walk(g, func(p Point) bool { return frontier(g, p) && chebyshev(p, archer.Pos) < near })
}

// fused steps away from an enemy next to the player that will explode at its
// next action (AbilityExplode; fuse gives a turn for it), out of its blast,
// rather than fight it: the explosion takes half the HP (the bots lost 74 of
// 149 so). The step keeps clear of the other enemies, if it can. Not from one
// bound (かなしばり), which acts, and so explodes, no more till a blow frees
// it: a bot kept off one in the way in to a monster house, 760 turns, till
// the wind (far analyze careful 26, 35F).
func (b *Bot) fused(g *Game) (string, []string) {
	var bombs []*Monster
	for _, m := range g.visibleEnemies() {
		if m.Fused && m.Bound == 0 && chebyshev(m.Pos, g.Player) <= 1 {
			bombs = append(bombs, m)
		}
	}
	if len(bombs) == 0 {
		return "", nil
	}
	best, bestNear := "", 99
	for _, name := range clockwise {
		d := Directions[name]
		p := g.Player.Add(d)
		if !g.canStep(d) || !g.Level.At(p).Walkable() || g.MonsterAt(p) != nil || g.TrapAt(p) != nil && g.TrapAt(p).Found {
			continue
		}
		clear := true
		for _, m := range bombs {
			if chebyshev(m.Pos, p) <= 1 {
				clear = false
			}
		}
		if !clear {
			continue
		}
		near := 0
		for _, m := range g.visibleEnemies() {
			if chebyshev(m.Pos, p) == 1 {
				near++
			}
		}
		if near < bestNear {
			best, bestNear = name, near
		}
	}
	if best == "" {
		return "", nil
	}
	return "move", []string{best}
}

// directionName returns the name of the direction d.
func directionName(d Point) string {
	for _, name := range clockwise {
		if Directions[name] == d {
			return name
		}
	}
	return ""
}

// supporter says whether m ranks up (鼓舞) or heals (回復) the others, or
// calls them (召喚).
func supporter(m *Monster) bool {
	_, cheer := m.ability(AbilityCheer)
	_, heal := m.ability(AbilityHeal)
	a, summons := m.ability(AbilitySummon)
	return cheer || heal || summons && m.summons < a.Values[1]
}
