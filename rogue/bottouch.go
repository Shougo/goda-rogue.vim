package rogue

// guardTouch is the rule for a monster that harms the player by standing
// next to it (touchy: rots, curses, poisons, rusts, drains...; not a
// thief of items, guardThief), coming (Shougo 2026-12-17): fought as any
// other when two blows kill it; else shot with arrows before it comes
// next to the player; with other enemies awake near, stopped by an item
// (at most guardItems on one) once it is 2 tiles off or next to it;
// alone and no arrows, fought (a monster of rust: bareForRust). Careful
// 400 runs (rl..rl4), on bareForRust: far 99F mean floor 48.9 -> 49.5,
// cleared 2 -> 8; with both, far 50F 155 -> 156, cave 324 -> 322.
func (b *Bot) guardTouch(g *Game) (string, []string) {
	arrows := g.equipped(CategoryArrow)
	if arrows != nil && (arrows.ForSale || arrows.Count <= 0) {
		arrows = nil
	}
	for _, m := range g.visibleEnemies() {
		if !touchy(m) || itemThief(m) || m.Sealed || m.Dozing || m.Asleep > 0 {
			continue
		}
		if 2*meanBlow(g, m) >= float64(m.HP) {
			continue
		}
		d := chebyshev(m.Pos, g.Player)
		if d > 1 && arrows != nil && m.room() == 0 {
			if action, args := b.shootAt(g, m); action != "" {
				return action, args
			}
		}
		alone := true
		for _, o := range g.visibleEnemies() {
			if o != m && !o.Dozing && chebyshev(o.Pos, g.Player) <= comeReach {
				alone = false
			}
		}
		if alone || d > 2 || b.guarded[m] >= guardItems {
			continue
		}
		if a, ok := b.stopper(g, m); ok {
			if b.guarded == nil {
				b.guarded = map[*Monster]int{}
			}
			b.guarded[m]++
			return b.take(g, &a)
		}
	}
	return "", nil
}
