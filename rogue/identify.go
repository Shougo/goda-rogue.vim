package rogue

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// nameItems gives the item kinds of the categories with fake names one
// each, for this run (from its seed, with a random source of its own),
// and identifies the others.
func (g *Game) nameItems() {
	d := g.Dungeon
	rng := rand.New(rand.NewPCG(seedHash(d, g.Seed), math.MaxUint64-1))
	g.fakeNames = map[string]string{}
	for _, c := range categories {
		names := append([]string(nil), d.FakeNames[c]...)
		rng.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
		for _, it := range d.Items {
			if it.Category != c {
				continue
			}
			if len(names) == 0 || d.Rules.AllKnown || it.Known {
				g.identified[it.ID] = true
				continue
			}
			g.fakeNames[it.ID], names = names[0], names[1:]
		}
	}
}

// Name is the name of the item as the player knows it: its fake name until
// its kind is identified.
func (g *Game) Name(it *Item) string {
	if it.Unmasked {
		return it.Mimic.Name
	}
	if it.Def.Category == CategoryMoney {
		return fmt.Sprintf("%dG", it.Amount)
	}
	if g.identified[it.Def.ID] {
		return it.Def.Name
	}
	return g.fakeLabel(it.Def.ID)
}

// identify makes the kind of it known, and says what it was.
func (g *Game) identify(it *Item) {
	if g.identified[it.Def.ID] {
		return
	}
	fake := g.Name(it)
	g.identified[it.Def.ID] = true
	delete(g.forgotten, it.Def.ID)
	if g.fakeNames[it.Def.ID] != "" {
		// (Used under the player too, never carried: its fake name is
		// told now, and the catalog keeps it.)
		g.met[it.Def.ID] = true
	}
	g.event("identify %s", it.Def.ID)
	g.sayf("%sは%sだった。", fake, it.Def.Name)
}

// learn makes it known: its kind, and its upgrade value or charges.
func (g *Game) learn(it *Item) {
	g.identify(it)
	it.Known = true
}

// unknown says whether there is something to identify about it.
func (g *Game) unknown(it *Item) bool {
	if it.Unmasked {
		return false
	}
	if !g.identified[it.Def.ID] {
		return true
	}
	if it.Known {
		return false
	}
	// Whether it is cursed, where such items are, unless the player knows.
	return it.upgradable() || it.Def.Category == CategoryStaff || g.curses(it) && !it.curseTold()
}

// curses says whether an item like it may be cursed or blessed in the
// dungeon.
func (g *Game) curses(it *Item) bool {
	r := g.Dungeon.Rules
	switch {
	case !it.cursable():
		return false
	case r.Bless > 0:
		return true
	case it.Def.CurseRate >= 0:
		return it.Def.CurseRate > 0
	case it.upgradable():
		return r.CurseGear > 0
	case it.Def.Category == CategoryBracelet:
		return r.CurseBracelet > 0
	case it.Def.Category == CategoryFood:
		return r.CurseFood > 0
	}
	return r.CurseItem > 0
}

// askIdentify asks which item to identify (a scroll): any carried, and
// the one under the player (one known already: nothing happens). It says
// whether there is any.
func (g *Game) askIdentify() bool {
	p := &Prompt{Title: phrase("何を識別する？"), kind: promptIdentify}
	for i, it := range g.Inventory {
		p.Choices = append(p.Choices, g.Entry(it))
		p.items = append(p.items, i)
		p.targets = append(p.targets, it)
	}
	if foot := g.foot(); foot != nil {
		p.Choices = append(p.Choices, g.footEntry(foot))
		p.items = append(p.items, footIndex)
		p.targets = append(p.targets, foot)
	}
	if len(p.Choices) == 0 {
		return false
	}
	g.Prompt = p
	return true
}

// unidentified says whether the kind def is not identified: its items
// show their fake name.
func (g *Game) unidentified(def *ItemDef) bool { return !g.identified[def.ID] }

// forget makes n kinds of item with a fake name the player knows, at
// random, unknown again: 物忘れ草 (but itself, used up), the trap and the
// spell of 物忘れ (Shougo 2026-12-02). The first is any of them, the
// others of its category (fewer if it has fewer). It says whether one was
// forgotten.
func (g *Game) forget(n int, except *ItemDef) bool {
	known := slices.DeleteFunc(g.forgettable(), func(def *ItemDef) bool { return def == except })
	if len(known) == 0 {
		return false
	}
	// (One draw for the first, as 物忘れ草 always made: the runs before
	// keep their course.)
	first := known[g.rng.IntN(len(known))]
	g.forgetKind(first)
	for range n - 1 {
		var can []*ItemDef
		for _, def := range known {
			if g.identified[def.ID] && def.Category == first.Category {
				can = append(can, def)
			}
		}
		if len(can) == 0 {
			break
		}
		g.forgetKind(can[g.rng.IntN(len(can))])
	}
	return true
}

// forgetKind makes the kind def unknown again, and says so, with the
// fake name it goes by from now on.
func (g *Game) forgetKind(def *ItemDef) {
	power := g.unknownPower()
	delete(g.identified, def.ID)
	g.forgotten[def.ID] = true
	// (Its price too: else it could tell the kind at once, tellByPrice.)
	delete(g.priced, def.ID)
	g.event("forget %s", def.ID)
	g.sayf("%sが何だったか忘れてしまった（%s）。", def.Name, g.fakeLabel(def.ID))
	if n := g.unknownPower() - power; power > 0 && n > 0 {
		// (From nothing, the bracelet tells itself: use, tick.)
		g.sayf("未知の力が増した（ちから+%d）。", n)
	}
}

// forgetBy is the monster m next to the player casting the spell of
// 物忘れ, by its ability a (AbilityForget), instead of a blow. It says
// whether it did: with nothing to forget, it attacks.
func (g *Game) forgetBy(m *Monster, a Ability) bool {
	if g.rng.IntN(100) >= a.Values[0] || !g.knowsFakes() {
		return false
	}
	g.sayf("%sは物忘れの呪文をとなえた！", m.called())
	g.event("forgetting %s", m.Def.ID)
	return g.forget(a.Values[1], nil)
}

// forgettable are the kinds of item with a fake name the player knows,
// not that of a bracelet of 未知力 worn: with a kind not identified in
// hand, it would tell what it is at once.
func (g *Game) forgettable() []*ItemDef {
	worn := g.bracelet(EffectUnknownPower)
	var defs []*ItemDef
	for _, def := range g.Dungeon.Items {
		if g.identified[def.ID] && g.fakeNames[def.ID] != "" && (worn == nil || def != worn.Def) {
			defs = append(defs, def)
		}
	}
	return defs
}

// knowsFakes says whether there is something to forget.
func (g *Game) knowsFakes() bool { return len(g.forgettable()) > 0 }

// forgetOnFloor is the rule 階で物忘れ, on a new floor: by its chance,
// the player forgets a kind of item identified, one for each 100 above
// too. (No draw without the rule: the runs of the other dungeons keep
// their course.)
func (g *Game) forgetOnFloor() {
	c := g.Dungeon.Rules.FloorForget
	if c <= 0 || !g.knowsFakes() {
		return
	}
	n := c / 100
	if g.rng.IntN(100) < c%100 {
		n++
	}
	if n == 0 {
		return
	}
	g.say("頭がぼんやりする……。")
	for range n {
		// (Each of any category, unlike the spell; fewer with fewer
		// known.)
		g.forget(1, nil)
	}
}
