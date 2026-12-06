package rogue

// breakHidden is the careful bot breaking the pillars and the sparkling
// walls it has seen (hidden.go: an item, a trap or a monster in them),
// once nothing more pressing is to be done (Shougo 2026-12-06: it passed
// them by, and played weaker than a player for it). It stands next to
// one, square (a blow round a corner is stopped), and strikes it; not in
// a shop. The reckless bot leaves them.
func (b *Bot) breakHidden(g *Game) (string, []string) {
	if b.Style != BotCareful {
		return "", nil
	}
	// hit is the direction from q to a hidden thing it strikes square.
	hit := func(q Point) (string, bool) {
		for _, name := range []string{"up", "down", "left", "right"} {
			p := q.Add(Directions[name])
			if h := g.Level.Hidden[p]; h != nil && g.Level.At(p) == TileRock && g.IsSeen(p) && !g.inShop(p) && !g.inShop(q) {
				return name, true
			}
		}
		return "", false
	}
	if name, ok := hit(g.Player); ok {
		if g.Facing != name {
			return "turn", []string{name}
		}
		return "attack", nil
	}
	return b.approach(g, func(q Point) bool {
		_, ok := hit(q)
		return ok && g.Level.At(q).Walkable() && g.MonsterAt(q) == nil
	})
}
