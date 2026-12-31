package rogue

import (
	"fmt"
	"slices"
)

// The commands of a pot, and of an item in it.
const (
	commandLook    = "見る"
	commandPutIn   = "入れる"
	commandTakeOut = "出す"
)

// The prompts of a pot: the item to put in it, an item in it, what to do
// with that item.
const (
	promptPutIn = "put in"
	promptPot   = "pot"
	promptInPot = "in pot"
)

// potLabel shows how many more items it holds, once known, and the icons
// of what is in it: "[2]【草巻】".
func (g *Game) potLabel(it *Item) string {
	s := ""
	switch {
	case !g.identified[it.Def.ID]:
	case !it.Known:
		s = "[?]"
	default:
		s = fmt.Sprintf("[%d]", it.Charges-len(it.Contents))
	}
	if len(it.Contents) > 0 {
		s += "【"
		for _, c := range it.Contents {
			s += c.Glyph
		}
		s += "】"
	}
	return s
}

// potAt is the pot at index i of the inventory, or the one under the
// player (footIndex: Shougo 2026-12-06, one there could not be used).
func (g *Game) potAt(i int) *Item {
	if i == footIndex {
		return g.foot()
	}
	return g.Inventory[i]
}

// hasPot says whether the player still has pot: carried, or under it.
func (g *Game) hasPot(pot *Item) bool {
	return slices.Contains(g.Inventory, pot) || g.foot() == pot
}

// askPutIn asks which item to put in the pot it (at index i, or under the
// player: potAt); it says whether the turn passes (a cursed pot takes
// nothing).
func (g *Game) askPutIn(i int) bool {
	pot := g.potAt(i)
	if g.curseStops(pot) {
		return true
	}
	if len(pot.Contents) >= pot.Charges {
		g.learn(pot)
		g.sayf("%sはいっぱいだ。", g.Name(pot))
		return false
	}
	p := &Prompt{Title: trf("%sに入れる", g.Name(pot)), Multi: true, kind: promptPutIn, item: i}
	// Not the goods not paid for: in the pot, they would be the
	// player's; nor what is equipped: it comes off first, a turn (and a
	// curse keeps it on).
	for j, it := range g.Inventory {
		if it.Def.Category != CategoryPot && !it.ForSale && !it.Equipped {
			p.Choices = append(p.Choices, g.Entry(it))
			p.items = append(p.items, j)
		}
	}
	// And the item under the player, last, as one that could be picked
	// up (Shougo 2026-12-06): money too (Shougo 2026-12-07: as in
	// Shiren, to try a pot with), not goods, nor one stuck there.
	if it := g.foot(); it != nil && it.Def.Category != CategoryPot &&
		!it.ForSale && !it.Stuck && !g.NoPickup {
		p.Choices = append(p.Choices, g.footEntry(it))
		p.items = append(p.items, footIndex)
	}
	if len(p.Choices) == 0 {
		g.say("入れるものがない。")
		return false
	}
	g.Prompt = p
	return false
}

// putInItem is the item of the entry n of the prompt p of a pot: one
// carried, or the one under the player.
func (g *Game) putInItem(p *Prompt, n int) *Item {
	if p.items[n] == footIndex {
		return g.foot()
	}
	return g.Inventory[p.items[n]]
}

// putIn puts it in pot: it is kept, merged with what is in a pot of
// synthesis, or paid to a pot of healing.
func (g *Game) putIn(pot, it *Item) {
	if it.Mimic != nil {
		g.unmask(it, true)
		return
	}
	g.owe(pot)
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == it })
	// (Or from under the player.)
	g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == it })
	g.sayf("%sを%sに入れた。", g.Name(it), g.Name(pot))
	// Putting things in tells what the pot is, and how much it holds.
	g.learn(pot)
	if pot.Def.Effect == EffectSynthesis {
		for _, base := range pot.Contents {
			if g.merge(base, it, false) {
				// What is merged takes its room all the same: two
				// items merged into one take two.
				pot.Charges--
				return
			}
		}
	}
	if pot.Def.Effect == EffectBottomless {
		// (As a pot of healing: its room goes with the item.)
		pot.Charges--
		g.sayf("%sは底から抜けて消えた。", g.Name(it))
		return
	}
	if isIncense(pot.Def.Effect) {
		g.burnIncense(pot, it)
		return
	}
	if g.moneyBack && pot.Def.Effect != EffectHealPot && it.Def.Category == CategoryMoney {
		// (Bot.MoneyBack, a measure: the money a pot is tried with goes
		// back to the purse.)
		g.Gold += it.Amount
		return
	}
	switch pot.Def.Effect {
	case EffectAppraise, EffectStronger, EffectWeaker, EffectCash, EffectChange,
		EffectBlessPot, EffectCursePot, EffectClearPot, EffectSlotPot, EffectMendPot, EffectSleepPot, EffectSmokePot:
		pot.Contents = append(pot.Contents, g.changedIn(pot, it))
		return
	}
	if pot.Def.Effect == EffectHealPot {
		// The item is gone, and its room with it: the pot heals as many
		// times as it holds, whatever is put in it.
		pot.Charges--
		g.HP = g.MaxHP
		g.sayf("%sは消えて、HPが全部回復した。", g.Name(it))
		return
	}
	pot.Contents = append(pot.Contents, it)
}

// merge merges it into base, and says whether it did: a weapon or a
// shield gets the seals (as many as its slots hold) and the upgrade value
// of another of its category; with mixed, also the seal of a material for
// its category (異種合成: a seal for weapons or for shields, items.txt
// 印); a bracelet is mended by the same bracelet. A pot of synthesis
// merges items of a kind only; mixed synthesis is left to a monster, as
// in Shiren.
func (g *Game) merge(base, it *Item, mixed bool) bool {
	c := base.Def.Category
	switch {
	case (c == CategoryWeapon || c == CategoryShield) && it.Def.Category == c:
		base.Sure = base.sure() + it.sure()
		base.Upgrade += it.Upgrade
		// The innate ability of the material becomes a seal; that of
		// the base stays as it was.
		if it.Def.Seal != "" {
			g.addSeal(base, it.Def.Seal)
		}
		for _, s := range it.Seals {
			g.addSeal(base, s)
		}
		base.Known = base.Known && it.Known
		// A curse and a blessing come along with the rest (Shougo
		// 2026-12-06: the blessing too), but one of either takes the
		// other's: none is left then.
		mergeCurse(base, it)
		g.sayf("%sと%sが合成された！", g.Name(base), g.Name(it))
		g.synthesized()
		return true
	case mixed && (c == CategoryWeapon || c == CategoryShield) && it.Def.Category != CategoryWeapon &&
		it.Def.Category != CategoryShield && g.Dungeon.SealOn(it.Def.Seal, c) != nil:
		// (Merged even with no room: the material is used up, as the
		// player chose to put it in.)
		g.addSeal(base, it.Def.Seal)
		// (The material's curse or blessing too, Shougo 2026-12-06.)
		mergeCurse(base, it)
		g.learn(it)
		g.sayf("%sと%sが合成された！", g.Name(base), g.Name(it))
		g.synthesized()
		return true
	case c == CategoryBracelet && it.Def == base.Def:
		base.Cracks = 0
		g.sayf("%sのひびが直った！", g.Name(base))
		return true
	}
	return false
}

// mergeCurse gives base, merged with it, the curse and the blessing of
// either (Shougo 2026-12-06: the blessing too), but one of either takes
// the other's: none is left then.
func mergeCurse(base, it *Item) {
	cursed, blessed := base.Cursed || it.Cursed, base.Blessed || it.Blessed
	base.Cursed, base.Blessed = cursed && !blessed, blessed && !cursed
}

// addSeal adds the seal glyph to base, if it has room (the same seal
// again too: they add up, seal.go), but サビよけ (錆), which does not add
// up (Shougo, 2026-11-27): not on one with サビよけ already.
func (g *Game) addSeal(base *Item, glyph string) {
	if s := g.Dungeon.SealOn(glyph, base.Def.Category); s != nil && s.Effect == SealNoRust && g.hasNoRust(base) {
		return
	}
	if s := g.Dungeon.SealOn(glyph, base.Def.Category); s != nil && s.AsSeal == 0 {
		// (An ability that is no seal: 掘る, a heavy shield's.)
		return
	}
	if len(base.Seals) < base.slots() {
		base.Seals = append(base.Seals, glyph)
	}
}

// holds says whether a pot of the effect e keeps what is put in it until
// it breaks: not one that uses it up.
func holds(e Effect) bool {
	return !isIncense(e) && e != EffectHealPot && e != EffectBottomless
}

// lookIn shows what is in the pot it (at index i), to choose one.
func (g *Game) lookIn(i int) {
	pot := g.potAt(i)
	if len(pot.Contents) == 0 {
		g.sayf("%sには何も入っていない。", g.Name(pot))
		return
	}
	p := &Prompt{Title: trf("%sの中", g.Name(pot)), kind: promptPot, item: i}
	for _, it := range pot.Contents {
		p.Choices = append(p.Choices, g.Entry(it))
	}
	g.Prompt = p
}

// inPotCommands returns what can be done with an item in pot: in a pot of
// keeping, it is used (or thrown) where it is, or taken out; from one of
// the others not known yet, taking it out is refused (doInPot), the pot
// told.
func (g *Game) inPotCommands(pot, it *Item) []string {
	var cs []string
	if pot.Def.Effect == EffectKeep {
		if c, ok := useCommands[it.Def.Category]; ok {
			cs = append(cs, c)
		}
		cs = append(cs, commandThrow)
	}
	if pot.Def.Effect == EffectKeep || !g.identified[pot.Def.ID] {
		// (Known for another pot, it would only be refused.)
		cs = append(cs, commandTakeOut)
	}
	if g.nameable(it) {
		cs = append(cs, commandName)
	}
	return append(cs, commandInfo)
}

// askInPot asks what to do with the item at index n in the pot at index i
// of the inventory.
func (g *Game) askInPot(i, n int) {
	pot := g.potAt(i)
	it := pot.Contents[n]
	g.Prompt = &Prompt{
		Title:   g.Label(it),
		Choices: g.inPotCommands(pot, it),
		kind:    promptInPot, item: i, items: []int{n},
	}
}

// doInPot does the command c with the item at index n in the pot at index
// i; it says whether the turn passes.
func (g *Game) doInPot(i, n int, c string) bool {
	pot := g.potAt(i)
	it := pot.Contents[n]
	if ok, turn := g.allowed(it, pot, placePot, c); !ok {
		return turn
	}
	switch c {
	case commandInfo:
		g.showInfo(it)
		return false
	case commandName:
		g.askName(it)
		return false
	case commandTakeOut:
		// Only a pot of keeping gives back what is in it (Shougo
		// 2026-12-11: from the others, it comes out by breaking the pot
		// or by a scroll of 吸い出し; taken out, a pot of 強化 raised an
		// item again and again).
		if pot.Def.Effect != EffectKeep {
			g.learn(pot)
			g.sayf("%sからは出せない。", g.Name(pot))
			return true
		}
		return g.takeOut(pot, n)
	case commandThrow:
		// (Only a pot of keeping lets what is in it be used: it is told,
		// as when something is taken out.)
		g.learn(pot)
		g.owe(pot)
		g.throwItem(it)
		return true
	case commandDrink, commandRead, commandWave, commandEat:
		g.learn(pot)
		g.owe(pot)
		g.useItem(it)
		return true
	}
	return false
}

// takeOut takes the item at index n out of pot, into the inventory.
func (g *Game) takeOut(pot *Item, n int) bool {
	if len(g.Inventory) >= g.Dungeon.Rules.Capacity {
		g.say("持ち物がいっぱいで、出せない。")
		return false
	}
	// (One forgotten, 物忘れ, showed itself so and stayed unknown.)
	g.learn(pot)
	it := pot.Contents[n]
	pot.Contents = slices.Delete(pot.Contents, n, n+1)
	g.Inventory = append(g.Inventory, it)
	g.sortInventory()
	g.sayf("%sを%sから出した。", g.Name(it), g.Name(pot))
	return true
}

// discard takes it away from where the player has it: the inventory, a
// pot in it, or under its feet (an item used or thrown).
func (g *Game) discard(it *Item) {
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == it })
	g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == it })
	for _, pot := range append(slices.Clone(g.Inventory), g.Items...) {
		pot.Contents = slices.DeleteFunc(pot.Contents, func(x *Item) bool { return x == it })
	}
}

// smash breaks a thrown pot on p: what was in it falls around; a pot of
// 底抜け leaves a pit there.
func (g *Game) smash(pot *Item, p Point) {
	g.sayf("%sは割れた。", g.Name(pot))
	for _, it := range pot.Contents {
		g.land(it, p)
	}
	pot.Contents = nil
	switch pot.Def.Effect {
	case EffectBottomless:
		g.pitAt(p)
	case EffectSleepPot:
		g.potCloud(p, MagicSleep)
	case EffectSmokePot:
		g.potCloud(p, MagicBlind)
	}
}

// potCloud brings the bolt e on the monsters of the room where a pot
// broke on p (in a corridor, those next to p), the allies too; not on
// the player (Shougo 2026-12-11: as a scroll, to be of use).
func (g *Game) potCloud(p Point, e MagicEffect) {
	room := g.Level.RoomAt(p)
	near := func(q Point) bool {
		if room >= 0 {
			return g.Level.RoomAt(q) == room
		}
		return chebyshev(q, p) <= 1
	}
	if e == MagicSleep {
		g.say("眠りの煙が広がった。")
	} else {
		g.say("煙が広がった。")
	}
	for _, m := range slices.Clone(g.Monsters) {
		if near(m.Pos) && m.HP > 0 {
			g.magicOn(m, e, Point{}, nil)
		}
	}
}

// pitAt opens a pit on p (a pot of 底抜け broken), seen: who stands on it
// falls, the player (forced) or a monster. Not on water or stairs, a trap
// already there, in a shop, nor on the last floor.
func (g *Game) pitAt(p Point) {
	var def *TrapDef
	for _, d := range g.Dungeon.Traps {
		if d.Effect == TrapPit {
			def = d
			break
		}
	}
	if g.inShop(p) || def != nil && g.Depth >= g.Dungeon.Floors {
		// (Told why: Claude's playtest, 2026-12-24.)
		g.say("ここには落とし穴ができない。")
		return
	}
	if def == nil || !g.Level.At(p).Walkable() {
		return
	}
	if g.stairsAt(p) || g.TrapAt(p) != nil {
		g.say("ここには落とし穴ができない。")
		return
	}
	t := &Trap{Def: def, Pos: p, Found: true}
	g.layTrap(t)
	g.say("落とし穴ができた。")
	switch m := g.MonsterAt(p); {
	case p == g.Player:
		g.spring(t, true)
	case m != nil:
		g.monsterSprings(m, t)
	}
}

// changedIn is what it becomes in pot, a pot of 鑑定 (identified, its
// curse told), 強化 or 弱化 (a weapon or a shield: its upgrade value by
// 1 to the pot's strength at random; a staff: its charges,
// Shougo 2026-11-29), 換金 (money: what a shop would pay for it) or 変化
// (an item of another kind: changedKind).
func (g *Game) changedIn(pot, it *Item) *Item {
	n := pot.Def.Strength
	switch pot.Def.Effect {
	case EffectAppraise:
		g.learn(it)
		it.CurseTold = true
	case EffectStronger, EffectWeaker:
		// 1 to its strength at random (Shougo 2026-12-11: 1-3), down
		// for 弱化.
		n = 1 + g.rng.IntN(max(n, 1))
		if pot.Def.Effect == EffectWeaker {
			n = -n
		}
		if it.Def.Category == CategoryStaff {
			it.Charges = max(it.Charges+n, 0)
			if n > 0 {
				g.sayf("%sの回数が%d増えた。", g.Name(it), n)
			} else {
				g.sayf("%sの回数が%d減った。", g.Name(it), -n)
			}
			break
		}
		if !it.upgradable() {
			break
		}
		it.Sure = it.sure() + n
		it.Upgrade += n
		if n > 0 {
			g.sayf("%sは%d強くなった。", g.Name(it), n)
		} else {
			g.sayf("%sは%d弱くなった。", g.Name(it), -n)
		}
	case EffectCash:
		money := g.Dungeon.moneyDef()
		if money == nil || it.Def.Category == CategoryMoney {
			break
		}
		cash := &Item{Def: money, Glyph: money.Glyph, Amount: max(sellPrice(it), 1)}
		g.sayf("%sは%dGになった。", g.Name(it), cash.Amount)
		return cash
	case EffectBlessPot:
		if it.cursable() && !it.Blessed {
			g.bless(it)
		}
	case EffectCursePot:
		// (Put in on purpose: no ward keeps it off.)
		switch {
		case !it.cursable() || it.Cursed:
		case it.Blessed:
			it.Blessed, it.CurseTold = false, true
			g.sayf("%sの祝福が消えた。", g.Name(it))
		default:
			it.Cursed, it.CurseTold = true, true
			g.sayf("%sは呪われた。", g.Name(it))
		}
	case EffectClearPot:
		if it.Cursed {
			it.Cursed, it.CurseTold = false, true
			g.sayf("%sの呪いが解けた。", g.Name(it))
		}
	case EffectSlotPot:
		if it.upgradable() && it.slots() < maxSlots {
			g.addSlot(it)
		}
	case EffectMendPot:
		if it.Cracks > 0 {
			it.Cracks = 0
			g.sayf("%sのひびが直った。", g.Name(it))
		}
	case EffectChange:
		def := g.changedKind(it.Def)
		if def == nil {
			g.say("何も起こらなかった。")
			break
		}
		to := g.newItemOf(g.rng, def, Point{})
		g.sayf("%sは別の物に変わった。", g.Name(it))
		return to
	}
	return it
}

// changeTable is the item table of the pots of 変化.
const changeTable = "変化"

// changeTries is how many times a pot of 変化 draws a kind until it is
// another than what was put in.
const changeTries = 50

// changedKind is the kind a pot of 変化 makes of one of the kind from on
// the floor, never the same (it said it changed): of its own
// table (変化), or where the dungeon has none there, of the table of the
// items of the floors, but a pot (one would be in a pot) and money
// (2026-12-24: only はじまりの洞窟 and ゴーゴー洞窟 have the table, and the
// pot did nothing in the others). Nil if there is none.
func (g *Game) changedKind(from *ItemDef) *ItemDef {
	t := g.changeItems()
	if t == nil {
		return nil
	}
	for range changeTries {
		if def := t.pick(g.rng, g.Dungeon, g.Depth); def != from {
			return def
		}
	}
	return nil
}

// changeItems is the table a pot of 変化 draws from on the floor, or nil.
func (g *Game) changeItems() *ItemTable {
	d := g.Dungeon
	if t := d.ItemTable(changeTable); t != nil && len(t.categories(g.Depth)) > 0 {
		return t
	}
	t := d.ItemTable(d.counts(g.Depth).ItemTable)
	if t == nil {
		return nil
	}
	floors := &ItemTable{Name: t.Name, Items: t.Items}
	for _, r := range t.Categories {
		if r.Category != CategoryPot && r.Category != CategoryMoney {
			floors.Categories = append(floors.Categories, r)
		}
	}
	if len(floors.categories(g.Depth)) == 0 {
		return nil
	}
	return floors
}

// moneyDef is the kind of money, or nil.
func (d *Dungeon) moneyDef() *ItemDef {
	for _, def := range d.Items {
		if def.Category == CategoryMoney {
			return def
		}
	}
	return nil
}
