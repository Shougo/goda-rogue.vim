package rogue

import "slices"

// The bot that farms (BotFarming, Shougo 2026-12-28: a third bot, which
// puts strengthening its gear and itself first, not its clears, to play
// nearer to people). The careful bot clears on little gear, as one who
// plays well does: 1 seal merged into the weapon in the mean at a clear of
// the cave, where the player of issue #12 had 8. This one is for the
// balance of the deep floors: how hard they are to one who grows its gear.
//
// It is the careful bot, but it
//   - keeps the weapons and shields with seals for the monsters of
//     synthesis ahead (farmedKept), the gear it took off first;
//   - takes the relics it finds as the base of its merges, to the end
//     (relicBase), and sells and buys for them in shops (gearToBuy);
//   - feeds them at less HP, its gear worn too (feedHP, bareRisk);
//   - values the seals merged and the slots free of the gear it wears
//     (farmedWorth), so that it stays with the gear it grew;
//   - fetches the gear left on the floor or in a belly before it goes down
//     (fetchGrown, gearLeft);
//   - waits by the stairs of a floor explored for a monster of synthesis
//     (awaitSynth).
//
// The careful bot and it, 400 runs each (2026-12-28): of the cave, seals
// merged into the weapon at a clear 1.0 and 2.4, monsters of synthesis fed
// 1.6 and 3.5, cleared 348 and 303; of far 50F, 1.2 and 2.5, 1.6 and 3.2,
// 121 and 87. The seals are held down by the slots (most weapons have 3)
// and, on far, by how few monsters of synthesis its tables have.
// Since the relics are the base, and have more slots (relic.go), again 400
// runs each: seals on the weapon at a clear, those of gold relics too, 2.6
// and 2.6 (4.9 and 4.1 on a gold relic), 315 and 88 cleared. Since it buys
// relics, and far has more monsters of synthesis from 24F on (2026-12-29),
// 2.5 and 3.8, 322 and 98 cleared. Most clears are still on a weapon that is
// no relic.

// farmedMaterials is how many weapons and shields with seals farmedKept
// keeps for the monsters of synthesis, both categories together. Seven
// gave as many seals at a clear (2.5 of the cave, 2.4 of far 50F), and took
// the room of what saves it: 63 of 400 cleared far 50F, not 87.
const farmedMaterials = 4

// sealed says whether it, a weapon or a shield, brings a seal to a merge.
func sealed(it *Item) bool { return len(it.Seals) > 0 || it.Def.Seal != "" }

// isGear says whether it is a weapon or a shield.
func isGear(it *Item) bool {
	return it.Def.Category == CategoryWeapon || it.Def.Category == CategoryShield
}

// synthesisAhead says whether monsters of synthesis are on this floor or
// near below.
func synthesisAhead(g *Game) bool {
	return monstersAhead(g, func(m *MonsterDef) bool { return m.has(AbilitySynthesis) })
}

// farmedKept is keptMaterial for the bot that farms: what the careful bot
// keeps with no pot, the stronger base to merge the gear worn into
// (higherBase; a relic first, relicBase), and, for the monsters of synthesis
// ahead, the best with seals (farmedMaterials). The gear it took off, with
// the seals merged into it, comes before new materials (materialWorth): the
// next merge brings them all to the gear worn (Shougo 2026-12-28).
func farmedKept(g *Game, it *Item) bool {
	if it.curseKnown() {
		return false
	}
	if isMaterial(it) && (growing(g) && qualityKept(g, it) || keptGrown(g, it)) {
		return true
	}
	if !synthesisAhead(g) {
		return false
	}
	if relicBase(g, it) {
		return true
	}
	if worn := g.equipped(it.Def.Category); worn != nil && len(worn.Seals) > 0 && higherBase(g, worn) == it {
		return true
	}
	if !sealed(it) {
		return false
	}
	better := 0
	for _, o := range g.Inventory {
		if o != it && !o.Equipped && !o.ForSale && isGear(o) && isMaterial(o) && sealed(o) && materialWorth(o) >= materialWorth(it) {
			better++
		}
	}
	return better < farmedMaterials
}

// farmedSeal and farmedSlot are how much strength a seal merged, and a slot
// free with a merge to come, are worth to the bot that farms
// (farmedWorth), besides what the seal does. A slot worth 3 or 5 gave
// no more seals, and fewer clears.
const (
	farmedSeal = 6.0
	farmedSlot = 1.5
)

// farmedWorth is what gearWorth adds for the bot that farms: the gear it
// grew is not left for one a little stronger, and most weapons have only 3
// slots, full early.
func farmedWorth(g *Game, it *Item) float64 {
	w := farmedSeal * float64(len(it.Seals))
	if synthesisAhead(g) || canMerge(g) {
		w += farmedSlot * float64(max(it.slots()-len(it.Seals), 0))
	}
	return w
}

// feedHP says whether the player has the HP to feed a monster of
// synthesis: two thirds; the bot that farms, half.
func (g *Game) feedHP() bool {
	if g.farming {
		return g.HP*2 >= g.MaxHP
	}
	return g.HP*3 >= g.MaxHP*2
}

// bareRisk is how much of the HP the blows of a monster of synthesis may
// take, reckoned, for the player to feed it the gear worn (bareSafe): half;
// for the bot that farms, more than all of it, as a player feeds one as it
// comes and heals. The reckoning is of the worst: the gear comes back when
// the monster falls, and the bot flees or heals as in any fight. (6 in 10
// of the monsters met and not fed on far 50F were for this alone.)
func (g *Game) bareRisk() float64 {
	if g.farming {
		return 2
	}
	return 0.5
}

// leftGear says whether it, seen on the floor, is gear grown worth going
// back for: more seals merged into it than into any carried of its
// category.
func leftGear(g *Game, it *Item) bool {
	if !isGear(it) || len(it.Seals) == 0 || !g.IsSeen(it.Pos) || it.Stuck || it.ForSale || it.curseKnown() {
		return false
	}
	return !slices.ContainsFunc(g.Inventory, func(o *Item) bool {
		return o.Def.Category == it.Def.Category && len(o.Seals) >= len(it.Seals)
	})
}

// gearLeft says whether the bot that farms would leave gear it grew behind:
// in a monster of synthesis it fed, or on the floor (leftGear). It stays to
// fetch it, but for the wind, hunger and enemies too strong.
func (b *Bot) gearLeft(g *Game) bool {
	if !g.farming || b.windNear(g) || b.hungry(g) || b.threatened(g) || b.dangerousFloor(g) {
		return false
	}
	for _, m := range g.Monsters {
		if base, ok := b.feeding[m]; ok && m.HP > 0 && slices.Contains(m.belly, base) {
			return true
		}
	}
	return !g.NoPickup && slices.ContainsFunc(g.Items, func(it *Item) bool { return leftGear(g, it) })
}

// fetchGrown is the bot that farms fetching the gear it grew (leftGear),
// with no enemy awake in sight: with no room for it, it swaps it for what
// it carries of the least worth.
func (b *Bot) fetchGrown(g *Game) (string, []string) {
	if !g.farming || g.NoPickup || foesAwake(g) {
		return "", nil
	}
	for _, it := range g.Items {
		if !leftGear(g, it) {
			continue
		}
		if it.Pos != g.Player {
			if action, args := b.walk(g, func(p Point) bool { return p == it.Pos }); action != "" {
				return action, args
			}
			continue
		}
		if len(g.Inventory) < g.Dungeon.Rules.Capacity {
			return "pickup", nil
		}
		if low, _ := b.cheapest(g, func(o *Item) bool { return !o.Equipped }); low != nil && !g.inShop(g.Player) && g.canSwap() {
			b.plan = []botStep{{item: low}, {label: commandSwap}}
			return "inventory", nil
		}
	}
	return "", nil
}

// farmTurns is till what turn of a floor awaitSynth waits (the first wind
// is at 800).
const farmTurns = 780

// awaitSynth waits next to the stairs of a floor explored for a monster of
// synthesis to come, with gear to feed it and food for as long: a new
// monster comes every so many turns. (Hardly a level is gained by it: those
// that come past the first turns, 湧きの経験値, give no EXP.) Not where the bot
// would leave for another reason than the floor explored.
func (b *Bot) awaitSynth(g *Game) (string, []string) {
	if !g.farming || g.FloorTurns >= farmTurns || g.Depth >= g.Dungeon.Floors || len(g.visibleEnemies()) > 0 || !b.seesStairs(g) ||
		g.Sealed || foodTotal(g) < g.Dungeon.Rules.Fullness || b.leaving.depth == g.Depth && g.Turn < b.leaving.until {
		return "", nil
	}
	if b.windNear(g) || b.hungry(g) || b.dangerousFloor(g) || b.costlyFloor(g) || !b.exploredNear(g) {
		return "", nil
	}
	feeds := func(it *Item) bool { return !it.Equipped && !it.ForSale && isGear(it) && isMaterial(it) && sealed(it) }
	if !synthesisHere(g) || !slices.ContainsFunc(g.Inventory, feeds) {
		return "", nil
	}
	near := func(p Point) bool {
		for _, d := range Directions {
			if b.stairs(g, p.Add(d)) {
				return true
			}
		}
		return false
	}
	if !near(g.Player) {
		return b.walk(g, near)
	}
	return "wait", nil
}

// synthesisHere says whether the monster table of this floor has a monster
// of synthesis.
func synthesisHere(g *Game) bool {
	f := g.Dungeon.monsterFloor(g.Depth)
	return slices.ContainsFunc(g.Dungeon.MonsterRows, func(r FloorRow) bool {
		m := g.Dungeon.Monster(r.ID)
		return r.First <= f && f <= r.Last && r.Weight > 0 && m != nil && m.has(AbilitySynthesis)
	})
}

// relicBase says whether it, a relic not worn, is what the bot that farms
// merges the gear it wears into (Shougo 2026-12-28: the seals gathered go
// into a relic in the end): a better base than that gear, and than the
// other relics carried (baseScore).
func relicBase(g *Game, it *Item) bool {
	if !g.farming || it.Relic == 0 || !isGear(it) || it.curseKnown() {
		return false
	}
	if worn := g.equipped(it.Def.Category); worn != nil && baseScore(it) <= baseScore(worn) {
		return false
	}
	return !slices.ContainsFunc(g.Inventory, func(o *Item) bool {
		return o != it && !o.Equipped && !o.ForSale && o.Relic > 0 && o.Def.Category == it.Def.Category && !o.curseKnown() && baseScore(o) >= baseScore(it)
	})
}

// baseScore is what it is worth as a base to merge into: its strength of
// itself, and its slots, filled or not, each as 2 of strength.
func baseScore(it *Item) float64 {
	return float64(baseStrength(it)) + 2*float64(it.slots())
}
