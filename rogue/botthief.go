package rogue

import "slices"

// The thieves of items (Shougo 2026-12-17): a thief takes what the player
// carries the moment it is next to it, then warps away and flees, twice
// as fast for the higher ranks; it drops all of it when defeated, but the
// careful bot got 1 in 10 items back (far 99F, 400 runs: ~22 items
// stolen a run). So the bot deals with a thief as soon as it sees it
// (guardThief), and goes after one that fled with something it needs
// (chaseThief). Careful 400 runs (rl..rl4): far 99F mean floor 49.7 ->
// 50.4, cleared 2 -> 5 (items got back 10.8% -> ~15% in the trial);
// far 50F 159 -> 154, cave 335 -> 334 (both within noise).

// itemThief says whether m steals items (not money only).
func itemThief(m *Monster) bool {
	a, ok := m.ability(AbilitySteal)
	return ok && a.Values[1] != stealGold
}

// guardThief is the rule against a thief of items awake in sight, not
// fled, not held (asleep, confused, blind, bound): next to the player,
// struck if a blow kills it; afar, shot when the arrows kill it before it
// comes; else stopped by an item (stopper, at most guardItems on one);
// else shot to wear it down. Nothing to do with 目配り on the floor.
func (b *Bot) guardThief(g *Game) (string, []string) {
	if g.unstealable() {
		return "", nil
	}
	var m *Monster
	for _, e := range g.visibleEnemies() {
		if itemThief(e) && !e.Fled && !e.Dozing && !e.Sealed && max(e.Asleep, e.Confused, e.Blind, e.Bound, e.Zowa) == 0 {
			if m == nil || chebyshev(e.Pos, g.Player) < chebyshev(m.Pos, g.Player) {
				m = e
			}
		}
	}
	if m == nil {
		return "", nil
	}
	d := chebyshev(m.Pos, g.Player)
	arrows := g.equipped(CategoryArrow)
	if arrows != nil && arrows.ForSale {
		arrows = nil
	}
	if d == 1 && oneBlow(g, m) {
		return b.strikeAt(g, m)
	}
	if d > 1 && arrows != nil && arrowsKill(g, m, arrows) {
		if action, args := b.shootAt(g, m); action != "" {
			return action, args
		}
	}
	if b.guarded[m] < guardItems {
		if a, ok := b.stopper(g, m); ok {
			if b.guarded == nil {
				b.guarded = map[*Monster]int{}
			}
			b.guarded[m]++
			return b.take(g, &a)
		}
	}
	if d > 1 && arrows != nil {
		return b.shootAt(g, m)
	}
	return "", nil
}

// chaseThief is the rule after a thief fled with an item the bot needs
// (dearLoot), in sight, no other enemy awake near: shot along a line,
// struck next to it, else walked after.
func (b *Bot) chaseThief(g *Game) (string, []string) {
	var m *Monster
	for _, e := range g.visibleEnemies() {
		if e.Fled && len(e.stolen) > 0 && b.dearLoot(g, e) {
			m = e
		} else if !e.Dozing && chebyshev(e.Pos, g.Player) <= comeReach {
			return "", nil
		}
	}
	if m == nil {
		return "", nil
	}
	if arrows := g.equipped(CategoryArrow); arrows != nil && !arrows.ForSale {
		if action, args := b.shootAt(g, m); action != "" {
			return action, args
		}
	}
	if chebyshev(m.Pos, g.Player) == 1 {
		return b.strikeAt(g, m)
	}
	next := func(p Point) bool { return chebyshev(p, m.Pos) == 1 && g.clearFrom(p, m.Pos.Sub(p)) }
	if _, n, ok := b.route(g, next); !ok || n > 2*goForReach {
		return "", nil
	}
	return b.walk(g, next)
}

// dearLoot says whether m stole an item worth as much as the top quarter
// of the items the player carries, not equipped nor pots (Shougo
// 2026-12-17: chased by how much the loot matters).
func (b *Bot) dearLoot(g *Game, m *Monster) bool {
	var ws []float64
	for _, it := range g.Inventory {
		if !it.Equipped && it.Def.Category != CategoryPot {
			ws = append(ws, b.worth(g, it, false))
		}
	}
	if len(ws) == 0 {
		return true
	}
	slices.Sort(ws)
	q := ws[len(ws)*3/4]
	for _, it := range m.stolen {
		if it != nil && it.Def.Category != CategoryMoney && b.worth(g, it, false) >= q {
			return true
		}
	}
	return false
}

// strikeAt turns to m, next to the player, and attacks it, if a blow
// reaches it.
func (b *Bot) strikeAt(g *Game, m *Monster) (string, []string) {
	d := m.Pos.Sub(g.Player)
	if !g.clearFrom(g.Player, d) {
		return "", nil
	}
	if name := directionName(d); g.Facing != name {
		return "turn", []string{name}
	}
	return "attack", nil
}

// shootAt turns to m and shoots, along a clear line (throwLine), unless
// m sends arrows back.
func (b *Bot) shootAt(g *Game, m *Monster) (string, []string) {
	if sendsBack(g, m, reflectArrows) {
		return "", nil
	}
	v, ok := throwLine(g, m.Pos)
	if !ok {
		return "", nil
	}
	if name := directionName(Point{sign(v.X), sign(v.Y)}); g.Facing != name {
		return "turn", []string{name}
	}
	return "shoot", nil
}

// arrowsKill says whether the arrows a worn kill m before it comes next to
// the player: its HP within the mean damage of the shots it leaves time
// for (one a turn, while it comes as many tiles as it moves a turn).
func arrowsKill(g *Game, m *Monster, a *Item) bool {
	r := g.Dungeon.Rules
	k := float64(r.DefenseK)
	attack := float64(playerAttack(g.PlayerLevel, g.CurrentStrength())/2 + a.Def.Strength)
	mean := max(attack*k/(k+float64(m.Defense)), 1) * float64(evaded(r.PlayerHitRate, m, false)) / 100
	moves := 1
	if m.Speed.fast() {
		moves = 2
	}
	shots := (chebyshev(m.Pos, g.Player) - 1 + moves - 1) / moves
	return float64(shots)*mean >= float64(m.HP) && shots <= a.Count
}

// oneBlow says whether a blow of the player kills m, next to it, as the
// mean damage goes (a miss aside).
func oneBlow(g *Game, m *Monster) bool {
	return !outOfReach(g, m) && meanBlow(g, m) >= float64(m.HP)
}
