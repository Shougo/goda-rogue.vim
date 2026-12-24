package rogue

import (
	"math"
	"slices"
)

// The bots and the pot of synthesis: nothing comes out of it, so a merge
// takes five steps, one a turn, with no enemy in sight: the weapon (or
// shield) equipped comes off (what is equipped does not go in a pot),
// and goes in first, as the base; then the others of its category worth
// merging (an ability born with, seals, an upgrade value known); then the
// pot is thrown at a wall next to the player, and breaks; the rules to
// pick up and to equip do the rest, the base worth more than before
// (gearWorth). Until then, the rule to equip leaves the category of the
// base alone (merging).

// synthesize is the step of a merge the bot is at, if any.
func (b *Bot) synthesize(g *Game) (string, []string) {
	pot, base := b.synthPot(g)
	if pot == nil {
		return "", nil
	}
	room := pot.Charges - len(pot.Contents)
	if base == nil {
		if off := b.takenOff(g); off != nil {
			if room >= 2 {
				return b.putIn(pot, off)
			}
			b.unworn = nil
			return "", nil
		}
		for _, c := range synthOrder(g) {
			worn := g.equipped(c)
			if room < 2 || worn == nil || worn.Cursed {
				continue
			}
			if hb := higherBase(g, worn); hb != nil && bringsSome(worn) {
				// The gear grown into a stronger base (Shougo
				// 2026-12-17): that base goes in first.
				return b.putIn(pot, hb)
			}
			if b.material(g, worn) != nil {
				b.unworn = worn
				return b.use(worn, commandUnequip)
			}
		}
		return "", nil
	}
	b.unworn = nil
	if m := b.material(g, base); m != nil && room > 0 {
		return b.putIn(pot, m)
	}
	if worn := g.equipped(base.Def.Category); room > 0 && worn != nil && !worn.Cursed && bringsSome(worn) && baseStrength(base) > baseStrength(worn) {
		// The gear worn, weaker of itself than the base, goes in too:
		// its upgrade and seals onto the stronger base.
		return b.use(worn, commandUnequip)
	}
	return b.breakPot(g, pot)
}

// synthPot returns the pot of synthesis the bot knows and carries, not
// known to be cursed, and the base of the merge in it (nil if none yet):
// the first weapon or shield in it (an item put in to try the pot may lie
// before it, merging with nothing). Nil with an enemy in sight or below
// half the max HP: no merge then.
func (b *Bot) synthPot(g *Game) (pot, base *Item) {
	if len(g.visibleEnemies()) > 0 || g.HP*2 < g.MaxHP {
		return nil, nil
	}
	pot = carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryPot && b.known(g, it, EffectSynthesis) && !it.curseKnown()
	})
	if pot == nil {
		return nil, nil
	}
	for _, it := range pot.Contents {
		if c := it.Def.Category; c == CategoryWeapon || c == CategoryShield {
			return pot, it
		}
	}
	return pot, nil
}

// takenOff is the weapon or shield the bot took off to put in the pot of
// synthesis as the base, if it still carries it, not equipped.
func (b *Bot) takenOff(g *Game) *Item {
	if b.unworn == nil || b.unworn.Equipped || !slices.Contains(g.Inventory, b.unworn) {
		return nil
	}
	return b.unworn
}

// merging says whether the bot is in the middle of a merge in a pot of
// synthesis of the category c: the base of c taken off, or in the pot.
// The rule to equip leaves c alone then: what it would put on, the base
// or a material, would have to come off again.
func (b *Bot) merging(g *Game, c Category) bool {
	pot, base := b.synthPot(g)
	if pot == nil {
		return false
	}
	if base == nil {
		base = b.takenOff(g)
	}
	return base != nil && base.Def.Category == c
}

// material is an item carried worth merging into base: of its category,
// not equipped (what is equipped does not go in a pot), not known to be
// cursed (a curse comes along), with an ability born with, seals, or an
// upgrade value known above 0, and room on base for what it brings.
func (b *Bot) material(g *Game, base *Item) *Item {
	return carried(g, func(it *Item) bool {
		if it == base || it.Def.Category != base.Def.Category || it.curseKnown() || it.Equipped {
			return false
		}
		seals := len(it.Seals)
		if it.Def.Seal != "" {
			seals++
		}
		// (An upgrade value not known: in the mean, more than 0. A player
		// merges those too.)
		return seals > 0 && len(base.Seals) < base.slots() || it.Known && it.Upgrade > 0 || !it.Known
	})
}

// materialsKept is how many weapons, and how many shields, weaker than
// the one worn the bots carry as materials to merge.
const materialsKept = 2

// isMaterial says whether it, a weapon or a shield, may bring something
// to a merge: an upgrade value not known or above 0, an ability born
// with, or seals; not one known to be cursed.
func isMaterial(it *Item) bool {
	return !it.curseKnown() && (!it.Known || it.Upgrade > 0 || it.Def.Seal != "" || len(it.Seals) > 0)
}

// canMerge says whether the bot carries a pot of synthesis it knows
// (keptPot), to merge with: the slots for seals free are worth something
// then only (gearWorth, keptBase).
func canMerge(g *Game) bool {
	return slices.ContainsFunc(g.Inventory, func(it *Item) bool {
		return it.Def.Category == CategoryPot && it.Def.Effect == EffectSynthesis && g.identified[it.Def.ID] && !it.ForSale
	})
}

// keptBase says whether the bots keep it, a weapon or a shield weaker
// than the one worn, as a base to merge into later (Shougo 2026-12-06):
// with more slots for seals than the one worn, not known to be cursed,
// with a pot of synthesis to merge with (canMerge), and the one of most
// slots of its category carried (one is kept; on the floor: more than
// those carried). Once worth more (gearWorth), the
// bot puts it on, and the one it wore, its seals, merges into it.
func keptBase(g *Game, it *Item) bool {
	worn := g.equipped(it.Def.Category)
	if worn == nil || !canMerge(g) || it.curseKnown() || it.slots() <= worn.slots() {
		return false
	}
	return !slices.ContainsFunc(g.Inventory, func(o *Item) bool {
		return o != it && !o.Equipped && !o.ForSale && o.Def.Category == it.Def.Category && !o.curseKnown() && o.slots() >= it.slots()
	})
}

// keptMaterial says whether the bots keep it, a weapon or a shield weaker
// than the one worn, as a material: one of the materialsKept best of its
// category carried (on the floor: better than the worst of them).
//
// Without a pot to merge in (Bot.NoMaterials), materials are kept only
// while the bot grows its gear (growing), and by quality (qualityKept).
func keptMaterial(g *Game, it *Item) bool {
	if !isMaterial(it) {
		return false
	}
	if g.noMaterials && !canMerge(g) {
		return growing(g) && qualityKept(g, it) || keptGrown(g, it)
	}
	better := 0
	for _, o := range g.Inventory {
		if o != it && !o.Equipped && !o.ForSale && o.Def.Category == it.Def.Category && isMaterial(o) && materialWorth(o) >= materialWorth(it) {
			better++
		}
	}
	return better < materialsKept
}

// meanUpgrade is the mean upgrade value of a weapon or a shield on the
// floors, as the bots reckon one not known (+0.37 on the floors of 果て).
const meanUpgrade = 0.4

// upgradeOf is the upgrade value of it as the bot reckons: known, or the
// mean and what it merged into it.
func upgradeOf(it *Item) float64 {
	if it.Known {
		return float64(it.Upgrade)
	}
	return meanUpgrade + it.guess
}

// materialWorth is what a material is worth to the bots, as a price: its
// upgrade value (upgradeOf), and its seals.
func materialWorth(it *Item) float64 {
	up := max(upgradeOf(it), 0)
	n := len(it.Seals)
	if it.Def.Seal != "" {
		n++
	}
	// (Low: a grass of healing is worth more than a weapon of +0.4,
	// and the cave's bots that swapped them died more.)
	return 50 + 150*up + 150*float64(n)
}

// keptPot says whether the bots keep it, an empty pot: one known to be
// of synthesis or of incense. (Carrying the pots not known, to try
// them, cost the cave's bots a tenth of their clears: their room and
// the items put in to try them.)
func keptPot(g *Game, it *Item) bool {
	e := it.Def.Effect
	return g.identified[it.Def.ID] && (e == EffectSynthesis || isIncense(e))
}

// probePot puts an item the bot has no use for in a pot whose kind it
// does not know, with no enemy in sight: putting in tells what a pot is,
// as a player tries one.
func (b *Bot) probePot(g *Game) (string, []string) {
	if len(g.visibleEnemies()) > 0 {
		return "", nil
	}
	unknown := func(it *Item) bool { return potToProbe(g, it) }
	pot := carried(g, unknown)
	if pot == nil {
		return "", nil
	}
	// What it has no use for, the item under its feet first (the pot
	// takes it from there too), then one carried, the cheapest: a weapon,
	// a shield or a bracelet of no use picked up with room left
	// (roomyPick). (Shougo 2026-12-07: of 60 runs of the cave, it put
	// food in 25 times, and grasses, staffs and scrolls it would use.)
	// A pot likely enough of healing, only with 70% of the HP or less
	// (Shougo 2026-12-07, B: of the pots tried with an arrow at any HP,
	// 34-42% were of healing, its healing lost; with an item of no
	// use too): tried, the first that is not (cheapPot).
	tried := b.cheapPot(g)
	fuel, how := g.foot(), "足元のいらない物"
	if tried == nil || fuel != nil && (fuel.ForSale || fuel.Stuck || g.NoPickup || fuel.Def.Category == CategoryPot || fuel.Def.Category == CategoryMoney || !useless(g, fuel)) {
		fuel = nil
	}
	if fuel == nil && tried != nil {
		how = "いらない物"
		low := math.Inf(1)
		for _, it := range g.Inventory {
			if it.ForSale || it.Equipped || it.Def.Category == CategoryPot || !useless(g, it) {
				continue
			}
			// (By what the player knows of its price: its true price
			// tells its kind, its upgrade value and its curse.)
			if w := b.meanPrice(g, b.mayBe(g, it)); w < low {
				fuel, low = it, w
			}
		}
	}
	// None such: money or an arrow (Shougo 2026-12-07: as a player
	// tries a pot). Money under its feet (the bot dashes onto
	// money to try a pot: walkOn), or an arrow there (one it shot at a
	// wall next to it), then an arrow of a kind it carries one of, then
	// one shot at a wall to fall at its feet.
	if fuel == nil && tried != nil {
		fuel = b.cheapFuel(g)
		if fuel != nil {
			how = string(fuel.Def.Category)
		} else if a, args := b.shootFuel(g); a != "" && !b.NoArrowFuel {
			return a, args
		}
	}
	if fuel != nil {
		pot = tried
	}
	// None such: with half its HP or less and nothing known to heal, a
	// pot that may be one of healing is tried with what it would miss
	// least: no food, no equipment, nothing worth probeWorth or more
	// (Shougo 2026-12-07: then the healing pays for
	// what goes in; Muse: tried with HP high, the healing was lost).
	if fuel == nil && g.HP*2 <= g.MaxHP && carried(g, func(it *Item) bool { return b.known(g, it, EffectHeal) }) == nil {
		heal := carried(g, func(it *Item) bool {
			return unknown(it) && slices.ContainsFunc(b.mayBe(g, it), func(def *ItemDef) bool { return def.Effect == EffectHealPot })
		})
		if heal == nil {
			return "", nil
		}
		pot, how = heal, "回復目当て"
		low := float64(probeWorth)
		for _, it := range g.Inventory {
			c := it.Def.Category
			if it.ForSale || it.Equipped || c == CategoryPot || c == CategoryFood || c == CategoryWeapon || c == CategoryShield || c == CategoryBracelet {
				continue
			}
			if w := b.worth(g, it, false); w < low {
				fuel, low = it, w
			}
		}
	}
	if fuel == nil {
		return "", nil
	}
	b.potProbed = &PotProbe{How: how, Fuel: fuel.Def.Name, Pot: pot.Def.Name, Heal: b.healChance(g, pot)}
	return b.putIn(pot, fuel)
}

// probing says whether the bot carries a pot to try with money
// (cheapPot) and nothing of no use to try it with: it dashes onto money
// then, to put it in the pot (walk), where a step puts money in the
// purse.
func (b *Bot) probing(g *Game) bool {
	return b.cheapPot(g) != nil &&
		carried(g, func(it *Item) bool { return !it.Equipped && it.Def.Category != CategoryPot && useless(g, it) }) == nil
}

// cheapPot is the pot the bot tries with an item of no use, money or an
// arrow (probePot): one not known not likely to be of healing (healChance
// under healLikely); with 70% of its HP or less, any; nil when none.
func (b *Bot) cheapPot(g *Game) *Item {
	low := g.HP*10 <= g.MaxHP*cheapHeal
	return carried(g, func(it *Item) bool {
		return potToProbe(g, it) && (low || b.healChance(g, it) < healLikely)
	})
}

// healChance is the chance that it, a pot, is one of healing, as the
// player knows: of the kinds it may be (mayBe), the share of those of
// healing by how often they come on the floor (floorWeight; Shougo
// 2026-12-07: not only whether it may be).
func (b *Bot) healChance(g *Game, it *Item) float64 {
	heal, all := 0, 0
	for _, def := range b.mayBe(g, it) {
		w := floorWeight(g, def)
		all += w
		if def.Effect == EffectHealPot {
			heal += w
		}
	}
	if all == 0 {
		return 0
	}
	return float64(heal) / float64(all)
}

// cheapHeal is the HP, in tenths of the max, at or under which the bots
// try a pot likely to be of healing (healLikely) with an item of no use,
// money or an arrow.
const cheapHeal = 7

// healLikely is the chance of being of healing (healChance) from which
// the bots keep a pot to try with HP low (cheapHeal). (A pot of healing
// is 1 of 19 of the pots of the cave's floors: with each kind known, the
// chance of those left grows.)
const healLikely = 0.2

// potToProbe says whether it is a pot the bot tries (probePot): of a kind
// not known, empty, not known to be cursed.
func potToProbe(g *Game, it *Item) bool {
	return it.Def.Category == CategoryPot && !it.ForSale && !g.identified[it.Def.ID] && len(it.Contents) == 0 && !it.curseKnown()
}

// purseFoot puts the money under the player in the purse: one it dashed
// onto to try a pot with (probing), when it did not.
func (b *Bot) purseFoot(g *Game) (string, []string) {
	it := g.foot()
	if it == nil || it.Def.Category != CategoryMoney || it.ForSale || it.Stuck || g.NoPickup {
		return "", nil
	}
	b.plan = []botStep{{item: it}, {label: commandPurse}}
	return "inventory", nil
}

// cheapFuel is money or an arrow to try a pot with: the one under the
// player, or a lone arrow carried (one of many is shot first:
// shootFuel); nil when none.
func (b *Bot) cheapFuel(g *Game) *Item {
	if b.NoArrowFuel {
		if it := g.foot(); it != nil && !it.ForSale && !it.Stuck && !g.NoPickup && it.Def.Category == CategoryMoney {
			return it
		}
		return nil
	}
	if it := g.foot(); it != nil && !it.ForSale && !it.Stuck && !g.NoPickup &&
		(it.Def.Category == CategoryMoney || it.Def.Category == CategoryArrow && it.Count == 1) {
		return it
	}
	return carried(g, func(it *Item) bool {
		return it.Def.Category == CategoryArrow && it.Count == 1 && !it.Equipped
	})
}

// shootFuel shoots, or throws, an arrow of many at a wall next to the
// player, to fall at its feet and go in a pot (cheapFuel): facing the
// wall first (no turn). Not on the stairs, nor in water, nor with an
// item there (it would fall elsewhere).
func (b *Bot) shootFuel(g *Game) (string, []string) {
	arrows := carried(g, func(it *Item) bool { return it.Def.Category == CategoryArrow && it.Count > 1 })
	if arrows == nil || g.foot() != nil || g.stairsAt(g.Player) || g.Level.At(g.Player) == TileWater {
		return "", nil
	}
	wall := func(name string) bool { return !g.Level.At(g.Player.Add(Directions[name])).Open() }
	if !wall(g.Facing) {
		for _, name := range []string{"up", "right", "down", "left"} {
			if wall(name) {
				return "turn", []string{name}
			}
		}
		return "", nil
	}
	if arrows.Equipped {
		return "shoot", nil
	}
	return b.use(arrows, commandThrow)
}

// probeWorth is the most an item put in a pot that may heal, to try it
// with HP low, is worth to the bot (a grass of healing is worth 200).
const probeWorth = 150

// breakPot throws pot at a wall next to the player, facing one first
// (facing costs no turn); with no wall next to it, ahead. The weapon or
// shield merged in it is noted, to pick up and put on again (wearFed): it
// falls up to 10 tiles away, and a bot on its way to the stairs left it
// there and went down bare-handed (the replay of issue 10, played on by
// the bot from before its merge on 9F: cleared 67 of 200, noting it 151;
// in runs of its own, 35 merges of 2096 went so, noting it 8 of 2136).
func (b *Bot) breakPot(g *Game, pot *Item) (string, []string) {
	if g.Level.At(g.Player) == TileWater {
		// (Broken at its feet, all in it would sink.)
		return "", nil
	}
	for _, it := range pot.Contents {
		if c := it.Def.Category; c == CategoryWeapon || c == CategoryShield {
			b.fed(g, it)
		}
	}
	wall := func(name string) bool { return !g.Level.At(g.Player.Add(Directions[name])).Open() }
	// (Nor over water, where it may break: a pot flies over it.)
	dry := func(name string) bool { return !overWater(g, Directions[name]) }
	for _, ok := range []func(string) bool{wall, dry} {
		if ok(g.Facing) {
			return b.use(pot, commandThrow)
		}
		for _, name := range []string{"up", "right", "down", "left"} {
			if ok(name) {
				return "turn", []string{name}
			}
		}
	}
	return "", nil
}

// overWater says whether what the player throws that way (d) flies over
// water.
func overWater(g *Game, d Point) bool {
	p := g.Player
	for range throwRange {
		if !g.clearFrom(p, d) || !g.Level.At(p.Add(d)).Open() {
			break
		}
		if p = p.Add(d); g.Level.At(p) == TileWater {
			return true
		}
	}
	return false
}

// feedSynth throws materials at a monster of synthesis in sight on one of
// the player's lines, with no other enemy near and HP to spare: first
// the base of the merge (synthBase, swallowed first), then the others of
// its category while it has room, the weapon and the shield worn too
// (Shougo 2026-12-12: the player of issue #6 fed the sword it wore to a
// 混ぜ虫, after the strongest it carried, and fought on bare-handed;
// before, the bots kept what they wore, to fight the monster with). It
// picks up what they drop (the base, merged), and wears it when it is
// worth more (strength: guess). A player feeds them so, for merges no
// pot would give.
func (b *Bot) feedSynth(g *Game) (string, []string) {
	if action, args := b.finishSynth(g); action != "" {
		return action, args
	}
	if g.HP*3 < g.MaxHP*2 {
		return "", nil
	}
	m := synthTarget(g)
	if m == nil {
		return "", nil
	}
	if b.feeding == nil {
		b.feeding = map[*Monster]*Item{}
	}
	base, fed := b.feeding[m]
	var it *Item
	// The gear worn, only with the monster held (synthHeld), or weak
	// enough for the bot to fight on bare-handed (bareSafe).
	worn := synthHeld(m) || bareSafe(g, m)
	if !worn && b.wantsWorn(g, m, base, fed) {
		// The gear worn would make a better merge: a staff that holds
		// the monster first, as the player of issue #6 blinded its 混ぜ虫
		// (Shougo 2026-12-12: staffs, not scrolls, too dear for it).
		if staff := holdStaff(g); staff != nil {
			d := m.Pos.Sub(g.Player)
			if name := directionName(Point{sign(d.X), sign(d.Y)}); g.Facing != name {
				return "turn", []string{name}
			}
			return b.use(staff, commandWave)
		}
	}
	if fed {
		it = synthFeed(g, base, worn)
		if it == nil {
			it = b.mixedFeed(g, base)
		}
	} else if m.swallowed == 0 {
		it = synthBase(g, worn)
		if it != nil {
			b.feeding[m] = it
			b.fed(g, it)
		}
	}
	if it == nil {
		return "", nil
	}
	d := m.Pos.Sub(g.Player)
	if name := directionName(Point{sign(d.X), sign(d.Y)}); g.Facing != name {
		return "turn", []string{name}
	}
	if fed {
		// (What it brings to the base, as the bot reckons.)
		base.guess += upgradeOf(it)
	}
	return b.use(it, commandThrow)
}

// synthHeld says whether m is held, for feeding it the gear worn: asleep,
// confused, blind, bound, slowed or fighting the others, or an ally.
func synthHeld(m *Monster) bool {
	return m.Ally || max(m.Asleep, m.Confused, m.Blind, m.Bound, m.Slowed, m.Zowa) > 0
}

// holdStaffs are the effects of the staffs that hold a monster (synthHeld).
var holdStaffs = []MagicEffect{MagicBlind, MagicBind, MagicSlow, MagicSleep, MagicConfuse}

// holdStaff is a staff the player knows, with charges left as far as it
// knows, that holds a monster (holdStaffs), or makes it an ally (仲間:
// safe to feed, Shougo 2026-12-12); nil if it carries none.
func holdStaff(g *Game) *Item {
	return knownStaff(g, func(e Effect) bool {
		return e == EffectRecruit || slices.Contains(holdStaffs, MagicEffect(e))
	})
}

// knownStaff is a staff the player knows of an effect ok, with charges
// left as far as it knows; nil if it carries none.
func knownStaff(g *Game, ok func(Effect) bool) *Item {
	return carried(g, func(o *Item) bool {
		return o.Def.Category == CategoryStaff && g.identified[o.Def.ID] && !(o.Known && o.Charges == 0) && ok(o.Def.Effect)
	})
}

// finishSynth kills a monster of synthesis the bot fed, full (or held
// as an ally, with nothing left to feed it), with arrows (Shougo
// 2026-12-12: it hits harder for what it swallowed, synthAttackRate): an
// enemy next to the player blown away first by a staff it knows, an ally
// (not to be struck) shot where it stands. Arrows it would swallow are
// not shot while it has room. A staff of 転び it knows comes first: what
// it merged drops, the monster standing (tripSynth).
func (b *Bot) finishSynth(g *Game) (string, []string) {
	if action, args := b.tripSynth(g); action != "" {
		return action, args
	}
	arrows := g.equipped(CategoryArrow)
	if arrows == nil || arrows.ForSale {
		return "", nil
	}
	for m := range b.feeding {
		if !slices.Contains(g.Monsters, m) || m.HP <= 0 {
			delete(b.feeding, m)
		}
	}
	// (By the monsters, in their order: not by the map's, which Go
	// shuffles, and a run would not play the same twice.)
	for _, m := range g.Monsters {
		base, ok := b.feeding[m]
		if !ok {
			continue
		}
		if m.room() > 0 && !(m.Ally && synthFeed(g, base, true) == nil) {
			continue
		}
		d := m.Pos.Sub(g.Player)
		if _, ok := throwLine(g, m.Pos); !ok {
			continue
		}
		name := directionName(Point{sign(d.X), sign(d.Y)})
		if m.Ally {
			if m.room() > 0 {
				// (It would swallow the arrow.)
				continue
			}
			if g.Facing != name {
				return "turn", []string{name}
			}
			return "shoot", nil
		}
		if chebyshev(m.Pos, g.Player) > 1 {
			// (Shot by the rule of arrows: shoot.)
			continue
		}
		if staff := knownStaff(g, func(e Effect) bool { return e == EffectBlowAway }); staff != nil {
			if g.Facing != name {
				return "turn", []string{name}
			}
			return b.use(staff, commandWave)
		}
	}
	return "", nil
}

// wantsWorn says whether feedSynth would feed m the gear worn, were m
// held: as the base (stronger than the best not worn), or as the next
// material when nothing else is left to feed.
func (b *Bot) wantsWorn(g *Game, m *Monster, base *Item, fed bool) bool {
	if fed {
		return synthFeed(g, base, false) == nil && synthFeed(g, base, true) != nil
	}
	return m.swallowed == 0 && synthBase(g, true) != synthBase(g, false)
}

// synthTarget is the monster feedSynth throws at: the first enemy (dozing
// and asleep too: seekSynth walks to them) with room the player throws at along a line, else
// an ally with room so, with nothing in the way; nil with another enemy
// near (no time for it).
func synthTarget(g *Game) *Monster {
	var m *Monster
	for _, e := range g.visibleEnemies() {
		// (Asleep too: put to sleep to feed it, synthHeld.)
		if e.room() > 0 {
			if _, ok := throwLine(g, e.Pos); ok && m == nil {
				m = e
				continue
			}
		}
		if chebyshev(e.Pos, g.Player) <= comeReach && !e.Dozing {
			return nil
		}
	}
	if m == nil {
		// An ally (made one to feed it: holdStaff).
		for _, a := range g.allies() {
			if _, ok := throwLine(g, a.Pos); ok && a.room() > 0 {
				m = a
				break
			}
		}
	}
	return m
}

// synthBase is the material feedSynth throws first, the base of the
// merge (Shougo 2026-12-17: synthesis grows the gear the player wears,
// or the one it is to switch to): of the first category (weapons, then
// shields), the stronger one carried to switch to (higherBase), with the
// gear worn too or two materials to feed after it; else the gear worn
// (worn) with a material; else, its seals full, the best of two spare
// materials at least, for a gear to switch to later (spareBase).
func synthBase(g *Game, worn bool) *Item {
	for _, c := range synthOrder(g) {
		w := g.equipped(c)
		if w == nil || w.ForSale {
			continue
		}
		mats := 0
		for _, o := range g.Inventory {
			if o != w && !o.ForSale && !o.Equipped && o.Def.Category == c && isMaterial(o) {
				mats++
			}
		}
		if hb := higherBase(g, w); hb != nil && !hb.Cursed {
			if worn || mats >= 2 {
				return hb
			}
			continue
		}
		if worn && mats >= 1 && !w.Cursed {
			return w
		}
		if w.slots()-len(w.Seals) <= 0 {
			if sp := spareBase(g, c); sp != nil {
				return sp
			}
		}
	}
	return nil
}

// spareBase is the best spare material of c (strength and upgrade), with
// another to feed after it; nil if none.
func spareBase(g *Game, c Category) *Item {
	var ms []*Item
	for _, o := range g.Inventory {
		if !o.ForSale && !o.Equipped && o.Def.Category == c && isMaterial(o) {
			ms = append(ms, o)
		}
	}
	if len(ms) < 2 {
		return nil
	}
	best := ms[0]
	for _, o := range ms[1:] {
		if float64(o.Def.Strength)+upgradeOf(o) > float64(best.Def.Strength)+upgradeOf(best) {
			best = o
		}
	}
	return best
}

// synthFeed is the material feedSynth throws after the base: another of
// its category, worn or not, the one bringing the most: both an upgrade
// and seals first (Shougo 2026-12-17), then by upgrade and seals.
func synthFeed(g *Game, base *Item, worn bool) *Item {
	score := func(o *Item) float64 {
		u, n := max(upgradeOf(o), 0), float64(len(o.Seals))
		if o.Def.Seal != "" {
			n++
		}
		if u > 0.5 && n > 0 {
			return 100 + u + n
		}
		return u + n
	}
	var best *Item
	for _, o := range g.Inventory {
		if o != base && !o.ForSale && (worn || !o.Equipped) && o.Def.Category == base.Def.Category && isMaterial(o) {
			if best == nil || score(o) > score(best) {
				best = o
			}
		}
	}
	return best
}

// throwLine is the direction from the player to p, if what it throws
// that way flies to p: on one of its lines within throwRange, next to it
// too, with no monster on the way (it would hit that one: a bot fed a
// 混ぜ虫 across a shop, hit the shopkeeper in between and angered it,
// 2026-12-16).
func throwLine(g *Game, p Point) (Point, bool) {
	if v := p.Sub(g.Player); chebyshev(p, g.Player) == 1 {
		return v, g.clearFrom(g.Player, v)
	}
	d, _, ok := g.lineTo(g.Player, p, throwRange)
	if !ok {
		return d, false
	}
	for q := g.Player.Add(d); q != p; q = q.Add(d) {
		if g.MonsterAt(q) != nil {
			return d, false
		}
	}
	return d, true
}
