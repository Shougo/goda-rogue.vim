package rogue

import "slices"

// The bots help their allies (Shougo 2026-12-21: make more of the
// allies): an ally fighting an enemy next to it, the bot not, on one of
// its lines, gets a staff the bot knows that helps it: 回復 when it is
// under half its HP, else 復活 under a third, else レベル+1 (Shougo
// 2026-12-30: the staff of しあわせ) below its top level, else 倍速 when it
// is not at its fastest, else 怒り when it is not angry already. Careful bot, 仲間の洞窟 15F, 400 runs: 184
// cleared against 181 (noise: 1.5 staffs waved a run, few known staffs
// carried; Shougo: in, the deeper courses will tell).

// support waves a helping staff at an ally that fights, if one helps it.
func (b *Bot) support(g *Game) (string, []string) {
	if pressed(g) {
		return "", nil
	}
	allies := g.allies()
	slices.SortStableFunc(allies, func(x, y *Monster) int { return allyWorth(y) - allyWorth(x) })
	for _, a := range allies {
		if !allyFighting(g, a) {
			continue
		}
		d, ok := Point{}, false
		if chebyshev(a.Pos, g.Player) == 1 {
			d = a.Pos.Sub(g.Player)
			ok = g.clearFrom(g.Player, d)
		} else if line, _, onLine := g.lineTo(g.Player, a.Pos, maxReach); onLine && firstOnLine(g, line, a) {
			d, ok = line, true
		}
		if !ok {
			continue
		}
		staff := b.helpStaff(g, a)
		if staff == nil {
			continue
		}
		if name := directionName(d); g.Facing != name {
			return "turn", []string{name}
		}
		return b.use(staff, commandWave)
	}
	return "", nil
}

// helpStaff returns the staff the bot knows, not known empty, that helps
// the ally a most now (support), or nil.
func (b *Bot) helpStaff(g *Game, a *Monster) *Item {
	has := func(e MagicEffect) *Item {
		return carried(g, func(it *Item) bool {
			return it.Def.Category == CategoryStaff && b.known(g, it, Effect(e)) && !(it.Known && it.Charges <= 0) && !it.Cursed
		})
	}
	if a.HP*2 < a.MaxHP {
		if it := has(MagicHeal); it != nil {
			return it
		}
	}
	if a.HP*3 < a.MaxHP && !a.Revival {
		if it := has(MagicRevive); it != nil {
			return it
		}
	}
	if a.Level-1 < len(g.Dungeon.Growth[a.Def.Growth]) {
		if it := has(MagicLevelUp); it != nil {
			return it
		}
	}
	if a.Speed != a.Speed.faster() {
		if it := has(MagicHaste); it != nil {
			return it
		}
	}
	if a.Rage == 0 {
		return has(MagicRage)
	}
	return nil
}

// allyFighting says whether the ally a has an awake enemy next to it.
func allyFighting(g *Game, a *Monster) bool {
	for _, d := range around {
		if f := g.MonsterAt(a.Pos.Add(d)); f != nil && f.hostile() && !f.Dozing && g.clearFrom(a.Pos, d) {
			return true
		}
	}
	return false
}

// pressed says whether an awake enemy is next to the player.
func pressed(g *Game) bool {
	for _, d := range around {
		if f := g.MonsterAt(g.Player.Add(d)); f != nil && f.hostile() && !f.Dozing && g.clearFrom(g.Player, d) {
			return true
		}
	}
	return false
}
