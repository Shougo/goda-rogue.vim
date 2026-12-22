package rogue

// The hunger and the armor of a shield as the bots value them: by the
// food at hand, not a price fixed for all (Shougo 2026-12-22: a heavy
// shield is worth wearing with much food, or late, when the floors are
// left early).

const (
	// hungerFloors is how many floors ahead the food is to last.
	hungerFloors = 8
	// hungerWorth is what running out of food at once would cost, as
	// strength of a shield.
	hungerWorth = 10
)

// shieldHunger is what the hunger with the shield it on costs, as
// strength: nothing while the food carried lasts the floors ahead, the
// more the shorter it falls. (By its own seals, not those of the shield
// worn: a bot with a shield of 節食 on took the heavy one for free, and
// changed back and forth.)
func shieldHunger(g *Game, it *Item) float64 {
	turns := 0
	for d := g.Depth; d < g.Depth+hungerFloors && d <= g.Dungeon.Floors; d++ {
		t := defaultFloorTurns
		if d*100 >= g.Dungeon.Floors*quickDown {
			// (It leaves the last floors early.)
			t /= 2
		}
		turns += t
	}
	rate := hungerWith(g.itemShare(it, SealNoHunger), g.itemShare(it, SealHeavy), g.itemShare(it, SealArmor))
	if hungerRate(g) > 1 {
		rate++
	}
	food := float64(foodTotal(g) * g.Dungeon.Rules.HungerTurns)
	return hungerWorth * max(1-food/(rate*float64(max(turns, 1))), 0)
}

// shieldArmor is what the share of the damage the shield it takes off is
// worth, as strength: how much more defense would take off as much.
func shieldArmor(g *Game, it *Item) float64 {
	s := min(g.itemShare(it, SealArmor), 0.9)
	if s <= 0 || g.Fullness <= 0 {
		return 0
	}
	return float64(g.Dungeon.Rules.DefenseK+strength(it)) * (1/(1-s) - 1)
}

// byHunger says whether shieldHunger and shieldArmor count the effect e,
// not abilityWorth.
func byHunger(e SealEffect) bool {
	return e == SealNoHunger || e == SealHeavy || e == SealArmor
}
