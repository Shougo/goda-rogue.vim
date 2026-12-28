package rogue

import "slices"

// Growing the gear by synthesis (Shougo 2026-12-17): in a long dungeon a
// player gives up some safety on the first floors to grow the gear it
// wears, and never wastes a chance of synthesis; that is where the gap to
// the bots opened (far 99F: the bots' weapon stopped growing at 40F).
// So the bots feed a monster of synthesis the gear worn (or the one to
// switch to) as the base, with the materials bringing the most after it,
// and the seals of known items of other categories (異種合成, the most
// useful seal first); they walk to the monster to feed it, wear the base
// again once it is back, and keep materials without a pot only while
// growing, by quality. Careful 400 runs (rl..rl4): far 99F cleared 5 ->
// 10, mean floor 50.4 -> 50.0, deaths at 51-60F 38% -> 26%, weapon seals
// at 40F 1 -> 2; far 50F 154 -> 145, cave 334 -> 329 (within noise).

// growing says whether the bots put the growth of the gear first: a
// monster of synthesis seen on this floor, or in the first half of the
// dungeon one in the monster table within incenseAhead floors (Shougo
// 2026-12-17: synthesis first up to about half the last floor).
func growing(g *Game) bool {
	if g.synthSeen == g.Level && g.Level != nil {
		return true
	}
	return g.Depth*2 < g.Dungeon.Floors && monstersAhead(g, func(m *MonsterDef) bool {
		return m.has(AbilitySynthesis)
	})
}

// qualityKept says whether the bots keep it, a material, without a pot
// (Shougo 2026-12-17: the room is wanted): of its category the best one
// with seals, and up to upgradedKept with an upgrade known above 0
// (without seals); no plain ones.
func qualityKept(g *Game, it *Item) bool {
	sealed := func(o *Item) bool { return len(o.Seals) > 0 || o.Def.Seal != "" }
	upgraded := func(o *Item) bool { return o.Known && o.Upgrade > 0 && !sealed(o) }
	var class func(*Item) bool
	kept := 1
	switch {
	case sealed(it):
		class = sealed
	case upgraded(it):
		class, kept = upgraded, upgradedKept
	default:
		return false
	}
	better := 0
	for _, o := range g.Inventory {
		if o != it && !o.Equipped && !o.ForSale && o.Def.Category == it.Def.Category && isMaterial(o) && class(o) && materialWorth(o) >= materialWorth(it) {
			better++
		}
	}
	return better < kept
}

// upgradedKept is how many materials of a category with an upgrade (and
// no seals) qualityKept keeps.
const upgradedKept = 2

// baseStrength is the strength of it of itself: its kind's and a relic's.
func baseStrength(it *Item) int { return it.Def.Strength + it.RelicBonus }

// higherBase is the weapon or shield carried, of worn's category, the
// strongest of itself above worn (baseStrength), not known to be cursed,
// with slots free for the seals worn brings: the gear the player is to
// switch to, the base it merges the gear it grew into; nil if none. To the
// bot that farms, a relic comes first, be its slots short of all the seals
// (relicBase).
func higherBase(g *Game, worn *Item) *Item {
	for _, it := range g.Inventory {
		if !it.Equipped && !it.ForSale && it.Def.Category == worn.Def.Category && relicBase(g, it) {
			return it
		}
	}
	need := len(worn.Seals)
	if worn.Def.Seal != "" {
		need++
	}
	var best *Item
	for _, it := range g.Inventory {
		if it == worn || it.Equipped || it.ForSale || it.Def.Category != worn.Def.Category || it.curseKnown() {
			continue
		}
		if baseStrength(it) <= baseStrength(worn) || it.slots()-len(it.Seals) < need {
			continue
		}
		if best == nil || baseStrength(it) > baseStrength(best) {
			best = it
		}
	}
	return best
}

// bareSafe says whether the player may feed m its gear worn and fight on
// without it: the damage m deals over the feeding and the kill (three
// turns and half again the turns to kill it) under bareRisk of the HP.
func bareSafe(g *Game, m *Monster) bool {
	return meanHit(hitDamages(g, m))*(3+1.5*killTurns(g, m)) < float64(g.HP)*g.bareRisk()
}

// mixedFeed is what feedSynth throws after the gear of base's category
// (異種合成, Shougo 2026-12-17): a known item carried whose seal base
// takes and has not (the staffs and scrolls of answers too), while base
// has a slot free; the most useful seal first, the item worth least on a
// tie.
func (b *Bot) mixedFeed(g *Game, base *Item) *Item {
	if base.slots()-len(base.Seals) <= 0 {
		return nil
	}
	var best *Item
	bw, bu := 0.0, 0.0
	for _, o := range g.Inventory {
		if o.Equipped || o.ForSale || !g.identified[o.Def.ID] || o.curseKnown() || !g.isMaterial(o.Def) {
			continue
		}
		sd := g.Dungeon.SealOn(o.Def.Seal, base.Def.Category)
		if sd == nil || o.Def.Seal == base.Def.Seal || slices.Contains(base.Seals, o.Def.Seal) {
			continue
		}
		u := traitWorth(g, sd, sd.AsSeal, base.Def.Category)
		w := b.worth(g, o, false)
		if best == nil || u > bu || u == bu && w < bw {
			best, bw, bu = o, w, u
		}
	}
	return best
}

// fed notes it, the base of a merge thrown at a monster of synthesis on
// this floor, or merged in a pot about to be broken (breakPot): wearFed
// puts it on again once it is back.
func (b *Bot) fed(g *Game, it *Item) {
	if b.fedBases == nil {
		b.fedBases = map[*Item]*Level{}
	}
	b.fedBases[it] = g.Level
}

// noteGrowth, each action: a monster of synthesis in sight is seen on
// this floor (growing); a base fed is forgotten once worn again or on
// another floor.
func (b *Bot) noteGrowth(g *Game) {
	for _, m := range g.visibleEnemies() {
		if m.room() > 0 {
			g.synthSeen = g.Level
		}
	}
	for it, lv := range b.fedBases {
		if lv != g.Level || it.Equipped && slices.Contains(g.Inventory, it) {
			delete(b.fedBases, it)
		}
	}
}

// wearFed picks up a base the bot fed to a monster of synthesis on this
// floor, dropped where the monster fell, with no enemy awake in sight and
// room for it (Shougo 2026-12-18, S2: far 99F, 40 of 788 bases fed were
// left on the floor), not on a floor of 手ぶら (it tried each turn till
// the wind), nor one of no use now (tidy put it down again at once, and
// so on till the wind); and puts it on again once back in the inventory (merged,
// picked up), unless the gear worn of its category is known cursed.
func (b *Bot) wearFed(g *Game) (string, []string) {
	if action, args := b.fetchGrown(g); action != "" {
		return action, args
	}
	if len(g.Inventory) < g.Dungeon.Rules.Capacity && !g.NoPickup && !foesAwake(g) {
		// (By the items on the floor, in their order: not by the map's.)
		for _, it := range g.Items {
			if lv, ok := b.fedBases[it]; !ok || lv != g.Level || !g.IsSeen(it.Pos) || it.Stuck || useless(g, it) {
				continue
			}
			if it.Pos == g.Player {
				return "pickup", nil
			}
			if action, args := b.walk(g, func(p Point) bool { return p == it.Pos }); action != "" {
				return action, args
			}
		}
	}
	for _, it := range g.Inventory {
		if _, ok := b.fedBases[it]; !ok || it.Equipped || it.curseKnown() {
			continue
		}
		if w := g.equipped(it.Def.Category); w != nil && w.Cursed && w.curseKnown() {
			continue
		}
		return b.use(it, commandEquip)
	}
	return "", nil
}

// seekSynth walks to a monster of synthesis in sight, the nearest, with
// HP to spare, no other enemy awake near and something to feed it: to a
// tile with a throwing line to it, within twice goForReach; feedSynth
// throws from there.
func (b *Bot) seekSynth(g *Game) (string, []string) {
	if !g.feedHP() {
		return "", nil
	}
	var m *Monster
	for _, e := range g.visibleEnemies() {
		if e.room() > 0 && !e.Ally && !e.Fled {
			if m == nil || chebyshev(e.Pos, g.Player) < chebyshev(m.Pos, g.Player) {
				m = e
			}
		}
	}
	if m == nil {
		return "", nil
	}
	for _, e := range g.visibleEnemies() {
		if e != m && !e.Dozing && chebyshev(e.Pos, g.Player) <= comeReach {
			return "", nil
		}
	}
	if !b.feeds(g, m) {
		return "", nil
	}
	if _, ok := throwLine(g, m.Pos); ok {
		return "", nil
	}
	next := func(p Point) bool {
		if p == g.Player {
			return false
		}
		if chebyshev(p, m.Pos) == 1 {
			return g.clearFrom(p, m.Pos.Sub(p))
		}
		d, _, ok := g.lineTo(p, m.Pos, throwRange)
		if !ok {
			return false
		}
		for q := p.Add(d); q != m.Pos; q = q.Add(d) {
			if g.MonsterAt(q) != nil {
				return false
			}
		}
		return true
	}
	if _, n, ok := b.route(g, next); !ok || n > 2*goForReach {
		return "", nil
	}
	return b.walk(g, next)
}

// feeds says whether feedSynth has something to throw at m, once on a line
// to it: the gear worn only with m held, a staff to hold it, or m weak
// (else the bot came onto the line, threw nothing, went back to what it
// did and came again, 48 times on a floor: TestBotNoPacing, 2026-12-24).
func (b *Bot) feeds(g *Game, m *Monster) bool {
	worn := synthHeld(m) || bareSafe(g, m) || holdStaff(g) != nil
	if base, fed := b.feeding[m]; fed {
		return synthFeed(g, base, worn) != nil || b.mixedFeed(g, base) != nil
	}
	return m.swallowed == 0 && synthBase(g, worn) != nil
}

// bringsSome says whether it brings something to a merge as a material:
// an upgrade value above 0 (as the bot reckons), or seals.
func bringsSome(it *Item) bool {
	return upgradeOf(it) > 0.5 || len(it.Seals) > 0 || it.Def.Seal != ""
}

// (B, Shougo 2026-12-17: the gear grown merged into a stronger base in a
// pot, seals to the weapon and upgrades to the shield. Careful 400 runs
// (rl..rl4): far 99F mean floor 49.5 -> 49.0, cleared 8 -> 6; far 50F
// 156 -> 150; cave 322 -> 333: within noise. Keeping the stronger base
// on a full inventory as well cost far 99F 1.7 floors: the bot let go of
// sealed materials for it, seals at 40F 2 -> 1; so it is not kept.)

// synthOrder is the order of the categories to merge (Shougo 2026-12-17:
// seals to the weapon, upgrades to the shield): the weapon first when a
// weapon carried brings seals, the shield first otherwise.
func synthOrder(g *Game) []Category {
	if slices.ContainsFunc(g.Inventory, func(it *Item) bool {
		return it.Def.Category == CategoryWeapon && !it.ForSale && (len(it.Seals) > 0 || it.Def.Seal != "")
	}) {
		return []Category{CategoryWeapon, CategoryShield}
	}
	return []Category{CategoryShield, CategoryWeapon}
}

// Merging before switching (Shougo 2026-12-18): a player switching to a
// stronger base gear merges the gear it grew into it, not leaving it on
// the floor (far 99F: the seals merged into the weapon at 40F, 1.74 in
// the runs reaching 71F, were 0.75 there, the old gear left on the floor
// 70% of the time). So with a pot of synthesis to merge in, the bots keep
// the grown gear worn on and the stronger one aside (mergeFirst), and keep
// a grown spare (keptGrown) as a material without a pot too. Careful 400
// runs (rl..rl4) on far 99F: cleared 7 -> 11, mean floor 48.8 -> 49.9,
// shield seals at 71F 0.32 -> 0.61 (weapon 0.75 -> 0.79), deaths down in
// every 5-floor band of 51-85F; merges in pots 0.50 -> 0.47 a run.

// grown says whether it, a weapon or a shield, was grown: seals merged
// into it, or an upgrade of 2 or more known; not known to be cursed.
func grown(it *Item) bool {
	return !it.curseKnown() && (len(it.Seals) > 0 || it.Known && it.Upgrade >= grownUpgrade)
}

// grownUpgrade is the upgrade known from which gear counts as grown.
const grownUpgrade = 2

// keptGrown says whether the bots keep it, grown gear not worn, as a
// material to merge into the gear worn later: the best one carried of its
// category (materialWorth).
func keptGrown(g *Game, it *Item) bool {
	if !grown(it) {
		return false
	}
	for _, o := range g.Inventory {
		if o != it && !o.Equipped && !o.ForSale && o.Def.Category == it.Def.Category && grown(o) && materialWorth(o) > materialWorth(it) {
			return false
		}
	}
	return true
}

// mergeFirst says whether the bot leaves it, gear stronger than worn,
// unequipped: worn grew, it is of a higher base with the slots free for
// the seals worn brings, and a known pot of synthesis carried has room for
// both, so the bot merges worn into it (synthPot) before wearing it.
func mergeFirst(g *Game, worn, it *Item) bool {
	if worn == nil || worn.Cursed || !grown(worn) || it.curseKnown() || baseStrength(it) <= baseStrength(worn) {
		return false
	}
	need := len(worn.Seals)
	if worn.Def.Seal != "" {
		need++
	}
	if it.slots()-len(it.Seals) < need {
		return false
	}
	return slices.ContainsFunc(g.Inventory, func(p *Item) bool {
		return p.Def.Category == CategoryPot && p.Def.Effect == EffectSynthesis && g.identified[p.Def.ID] &&
			!p.ForSale && !p.curseKnown() && p.Charges-len(p.Contents) >= 2
	})
}
