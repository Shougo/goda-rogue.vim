package rogue

import "slices"

// The staff of 転び (Shougo 2026-12-21: tripping enemies to farm their
// drops). The one its bolt takes trips and loses its next action
// (Monster.tripped). One of synthesis drops what it merged, an ally too,
// without being defeated; another enemy drops what it carries, once
// (robDrop): a thief of money its money.

// trip is the bolt of 転び taking f.
func (g *Game) trip(f *Monster) {
	f.tripped = true
	if len(f.belly) > 0 {
		g.dropBelly(f)
		return
	}
	if f.Ally || f.Keeper || f.robbed || f.Def.Kind != "" {
		return
	}
	a, ok := f.ability(AbilitySteal)
	g.robDrop(f, ok && a.Values[1] == stealGold)
}

// tripPlayer is the bolt of 転び taking the player: an item it carries,
// not worn, falls at its feet (or near).
func (g *Game) tripPlayer() {
	var loose []int
	for i, it := range g.Inventory {
		if !it.Equipped {
			loose = append(loose, i)
		}
	}
	if len(loose) == 0 {
		return
	}
	i := loose[g.rng.IntN(len(loose))]
	it := g.Inventory[i]
	g.Inventory = slices.Delete(g.Inventory, i, i+1)
	g.sayf("%sを落とした。", g.Name(it))
	g.land(it, g.Player)
}

// tripStaff is a staff of 転び the bot knows, with charges left as far
// as it knows; nil if it carries none.
func tripStaff(g *Game) *Item {
	return knownStaff(g, func(e Effect) bool { return MagicEffect(e) == MagicTrip })
}

// tripLine is the way to wave a staff at m: the direction of the line it
// is the first creature on, if any.
func tripLine(g *Game, m *Monster) (Point, bool) {
	if chebyshev(m.Pos, g.Player) == 1 {
		d := m.Pos.Sub(g.Player)
		return d, g.clearFrom(g.Player, d)
	}
	line, _, ok := g.lineTo(g.Player, m.Pos, maxReach)
	return line, ok && firstOnLine(g, line, m)
}

// tripSynth empties with a staff of 転び it knows a monster of synthesis
// it fed, full (or held as an ally with nothing left to feed it): what it
// merged drops, and the monster, an ally above all, is not defeated for
// it (Shougo 2026-12-21).
func (b *Bot) tripSynth(g *Game) (string, []string) {
	staff := tripStaff(g)
	if staff == nil {
		return "", nil
	}
	for _, m := range g.Monsters {
		base, ok := b.feeding[m]
		if !ok || len(m.belly) == 0 || m.room() > 0 && !(m.Ally && synthFeed(g, base, true) == nil) {
			continue
		}
		d, ok := tripLine(g, m)
		if !ok {
			continue
		}
		if name := directionName(d); g.Facing != name {
			return "turn", []string{name}
		}
		delete(b.feeding, m)
		return b.use(staff, commandWave)
	}
	return "", nil
}

// tripForDrop waves a staff of 転び it knows at an enemy on one of its
// lines for what it drops (Shougo 2026-12-21: to farm the drops), not
// pressed: one awake, not robbed yet, not a shopkeeper; the tripped one
// loses an action for the turn. It keeps a charge (a monster of
// synthesis to empty: tripSynth).
func (b *Bot) tripForDrop(g *Game) (string, []string) {
	staff := tripStaff(g)
	if staff == nil || staff.Known && staff.Charges <= 1 || pressed(g) {
		return "", nil
	}
	for _, m := range g.visibleEnemies() {
		if m.Dozing || m.robbed || m.Keeper || m.Def.Kind != "" || g.hidden(m) || len(m.belly) > 0 {
			continue
		}
		d, ok := tripLine(g, m)
		if !ok {
			continue
		}
		if name := directionName(d); g.Facing != name {
			return "turn", []string{name}
		}
		return b.use(staff, commandWave)
	}
	return "", nil
}
