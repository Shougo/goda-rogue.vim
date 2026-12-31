package rogue

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// Category is what an item is; it decides what the item can do.
type Category string

// The categories, in the order of the inventory.
const (
	CategoryWeapon   Category = "武器"
	CategoryShield   Category = "盾"
	CategoryBracelet Category = "腕輪"
	CategoryArrow    Category = "矢"
	CategoryGrass    Category = "草"
	CategoryScroll   Category = "巻物"
	CategoryStaff    Category = "杖"
	CategoryPot      Category = "壺"
	CategoryFood     Category = "食料"
	// CategoryMoney adds to the player's money when walked on; picked up
	// (or swapped), it is carried, to throw.
	CategoryMoney Category = "お金"
)

var categories = []Category{
	CategoryWeapon, CategoryShield, CategoryBracelet, CategoryArrow, CategoryGrass,
	CategoryScroll, CategoryStaff, CategoryPot, CategoryFood, CategoryMoney,
}

// Categories returns the categories of items, in the order of the
// inventory.
func Categories() []Category { return slices.Clone(categories) }

// Item is an item, lying on the floor or carried.
type Item struct {
	Def   *ItemDef
	Pos   Point
	Glyph string
	// Amount is how much money it is, for money.
	Amount int
	// Upgrade is the upgrade value of a weapon or a shield (+3, -1).
	Upgrade int
	// Sure is the part of Upgrade the player knows while it is not Known:
	// what was known of the items merged (merge), and what a pot changed.
	Sure     int
	Equipped bool
	// Cracks are the cracks of a bracelet.
	Cracks int
	// Charges are how many more times a staff can be waved; Waved how
	// many times the player waved it (shown while Charges are unknown).
	Charges, Waved int
	// Count is how many arrows it is.
	Count int
	// ForSale says whether it belongs to the shop: lying there, or
	// carried and not paid for.
	ForSale bool
	// Seals are the seals of a weapon or a shield (their glyphs).
	Seals []string
	// MoreSlots are the slots for seals a scroll of 印増大 added to those
	// of its kind (seals.go), and those of a gold relic.
	MoreSlots int
	// Relic says whether it is a 神器 (relic.go): RelicBlue or RelicGold;
	// RelicBonus is what it adds to the strength of its kind.
	Relic      int
	RelicBonus int
	// Contents are the items in a pot; Charges is how many it holds.
	Contents []*Item
	// Known says whether the player knows the upgrade value of a weapon
	// or a shield, the charges of a staff.
	Known bool
	// guess is, for a weapon or a shield whose upgrade value the player
	// does not know, what the bots reckon merges brought it: the upgrade
	// values (or their mean) of what they merged into it (botsynth.go).
	guess float64
	// Cursed says whether it is cursed: once equipped, it does not come
	// off (curse.go). The player knows by equipping or identifying it.
	Cursed bool
	// Blessed says whether it is blessed (bless.go); never with Cursed.
	Blessed bool
	// Stuck says that it sticks to the floor: a scroll of 聖域 the player
	// put down, which can be picked up no more.
	Stuck bool
	// CurseTold says whether the player knows if it is cursed or
	// blessed, without knowing the rest (Known): it equipped the item
	// or tried to use it (curse.go).
	CurseTold bool
	// used says whether a bracelet had its effect on this floor, the
	// switch of its wear (wearAndTear); paired whether it had it with
	// two worn. Taken off, put down or in a pot, it keeps it.
	used, paired bool
	// Mimic is the kind of monster that looks like this item (mimic.go;
	// nil for an item); Unmasked says whether the player knows (it is
	// then listed as the monster); spawned whether it came after the
	// floor began, early whether it gives EXP for all that
	// (Monster.Early).
	Mimic    *MonsterDef
	Unmasked bool
	spawned  bool
	early    bool
}

// equipment says whether the item is worn: a weapon, a shield or a
// bracelet.
func (it *Item) equipment() bool {
	switch it.Def.Category {
	case CategoryWeapon, CategoryShield, CategoryBracelet, CategoryArrow:
		return true
	}
	return false
}

// upgradable says whether the item has an upgrade value: a weapon or a
// shield.
func (it *Item) upgradable() bool {
	return it.Def.Category == CategoryWeapon || it.Def.Category == CategoryShield
}

// Strength is the strength of a weapon or a shield, upgrade included.
func (it *Item) Strength() int { return max(it.Def.Strength+it.RelicBonus+it.Upgrade, 0) }

// Label is the item as the inventory shows it: its glyph as an icon, its
// name ("?" after the name of an unidentified kind), its upgrade value or
// charges once known, its cracks, and whether it is equipped.
func (g *Game) Label(it *Item) string {
	return it.Glyph + " " + g.describe(it)
}

// upName is the name of it with its upgrade value, when known (Shougo
// 2026-12-06: "攻めの剣を拾えない" said not which one): for the messages
// of picking up.
func (g *Game) upName(it *Item) string {
	s := g.Name(it)
	if it.upgradable() && !it.Unmasked {
		if n := it.sure(); n != 0 {
			s += fmt.Sprintf("%+d", n)
			if !it.Known {
				s += "?"
			}
		}
	}
	return s
}

// sure is what the player knows of the upgrade value of it: all of it once
// Known, else the part it is sure of (Sure).
func (it *Item) sure() int {
	if it.Known {
		return it.Upgrade
	}
	return it.Sure
}

// Entry is the line of it in a list of items: its icon, a column that marks
// equipped items with E, and its description, so the names line up.
func (g *Game) Entry(it *Item) string {
	mark := " "
	if it.Equipped {
		mark = "E"
	}
	return it.Glyph + " " + mark + " " + g.describe(it)
}

// describe is the label of it without its icon.
func (g *Game) describe(it *Item) string {
	if it.Unmasked {
		return it.Mimic.Name
	}
	s := g.Name(it)
	if !g.identified[it.Def.ID] {
		s += "?"
	}
	switch {
	case it.upgradable():
		switch {
		case !it.Known && g.identified[it.Def.ID]:
			// Not equipped nor identified yet: "木刀?", as a bracelet;
			// merged, with what is known of it: "木刀+3?" (Shougo
			// 2026-12-24: a value known was lost with an item not
			// identified).
			if it.Sure != 0 {
				s += fmt.Sprintf("%+d", it.Sure)
			}
			s += "?"
		case it.Known && it.Upgrade != 0:
			s += fmt.Sprintf("%+d", it.Upgrade)
		}
		s += g.sealsLabel(it)
		s += relicLabel(it)
	case it.Def.Category == CategoryPot:
		s += g.potLabel(it)
	case it.Def.Category == CategoryArrow:
		s += fmt.Sprintf("[%d]", it.Count)
	case it.Def.Category == CategoryStaff && g.identified[it.Def.ID]:
		switch {
		case it.Known:
			s += fmt.Sprintf("[%d]", it.Charges)
		case it.Waved > 0:
			// The charges unknown, the waves counted: "[-2]".
			s += fmt.Sprintf("[-%d]", it.Waved)
		default:
			s += "[?]"
		}
	}
	if g.identified[it.Def.ID] && g.isMaterial(it.Def) {
		// A material shows the seal it gives in mixed synthesis
		// (Shougo 2026-12-06: which items could was not told).
		s += "〈" + it.Def.Seal + "〉"
	}
	if it.Cracks > 0 {
		s += fmt.Sprintf(" [ひび%d]", it.Cracks)
	}
	if it.curseKnown() {
		s += "（呪）"
	}
	if it.blessKnown() {
		s += "（祝）"
	}
	if it.ForSale {
		s += fmt.Sprintf(" %dG", g.buyPrice(it))
	}
	return s
}

// rollUpgrade returns the upgrade value of a weapon or a shield found on
// the floor, by the weights upgrades (rules.txt 修正値): mostly 0.
func rollUpgrade(rng *rand.Rand, upgrades []upgradeWeight) int {
	total := 0
	for _, u := range upgrades {
		total += u.weight
	}
	n := rng.IntN(total)
	for _, u := range upgrades {
		if n < u.weight {
			return u.value
		}
		n -= u.weight
	}
	return 0
}

// upgradeWeight is how likely a weapon or a shield is made with the
// upgrade value (rules.txt 修正値).
type upgradeWeight struct{ value, weight int }

// defaultUpgrades are the weights of the upgrade values without rules.txt
// 修正値: +0 14, +1 3, +2 1, +3 1, -1 1 (of 20).
var defaultUpgrades = []upgradeWeight{{0, 14}, {1, 3}, {2, 1}, {3, 1}, {-1, 1}}

// Prompt is a choice the game asks the player for: the Vim script shows
// it with the editor's selection UI, and answers with the "choose" action
// (the index of the choice, from 0) or "cancel".
type Prompt struct {
	Title   string   `json:"title"`
	Choices []string `json:"choices"`
	// Multi says whether several choices may be chosen at once (the
	// action "choose" with them separated by commas: "0,2,5").
	Multi bool `json:"multi,omitempty"`
	// Input says that it asks for a text, not a choice: the answer is the
	// action "name" with it (naming).
	Input bool `json:"input,omitempty"`
	// Default is the text an Input prompt starts with.
	Default string `json:"default,omitempty"`
	// Complete are the texts an Input prompt completes (the scroll of
	// 白紙: the names of the scrolls known).
	Complete []string `json:"complete,omitempty"`
	// File says that the text of an Input prompt is the path of a file:
	// the command line completes it, and the answer is a full path.
	File bool `json:"file,omitempty"`
	// Cancel is what no choice does (the prompt says it): "quit" leaves
	// the menus before a run (the dungeons), "back" goes back a menu
	// (those after it; in a run, a prompt opened from the inventory, the
	// action "back"). None: the prompt is closed.
	Cancel string `json:"cancel,omitempty"`
	// Groups are the highlight groups of the glyphs the choices start
	// with, as on the map ("" for none; none at all for a prompt with no
	// glyphs): the sights of look (Shougo 2026-12-06).
	Groups []string `json:"groups,omitempty"`
	// Picture is shown above the choices, if there is room: that of the
	// monster they tell about.
	Picture *Picture `json:"picture,omitempty"`
	// back is the prompt "back" goes back to (Shougo 2026-12-06).
	back *Prompt

	// farThrow says that 投げる of an item prompt shows as 遠投
	// (farThrows), the choice the same.
	farThrow bool
	// What the choice is for: the inventory, what to do with the item at
	// index item, or which item to identify (items are the indexes of
	// the choices in the inventory).
	kind  string
	item  int
	items []int
	// targets are the items to choose from, of a scroll that chooses.
	targets []*Item
	// scroll is the scroll that asks (a scroll that chooses): it is read,
	// and identified, once an item is chosen (readOn; Shougo,
	// 2026-11-27). writing is the kind to write on it first, one of 白紙.
	scroll  *Item
	writing *ItemDef
	// unrecorded says that the prompt was opened by an action not in the
	// replay (a list: monsters, catalog), and so is the answer to it
	// (Game.Records).
	unrecorded bool
}

// chooseMany answers the prompt p with the choices of arg, separated by
// commas: the items are put in the pot one by one, a turn each, until it
// is full or an enemy bursts in (burstIn), one of them a mimic, say: the
// player had no say before the next (Shougo 2026-12-31).
func (g *Game) chooseMany(p *Prompt, arg string) (bool, error) {
	var its []*Item
	for f := range strings.SplitSeq(arg, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil || n < 0 || n >= len(p.Choices) {
			return false, fmt.Errorf("choose: no choice %q", f)
		}
		if it := g.putInItem(p, n); it != nil && !slices.Contains(its, it) {
			its = append(its, it)
		}
	}
	g.Prompt = nil
	pot := g.potAt(p.item)
	enemies, hp := g.visibleEnemies(), g.HP
	stop := func() bool {
		if !g.burstIn(enemies, hp) {
			return false
		}
		g.say("残りを入れるのをやめた。")
		return true
	}
	for i, it := range its {
		if i > 0 && stop() {
			return true, nil
		}
		if len(pot.Contents) >= pot.Charges {
			g.sayf("%sはいっぱいだ。", g.Name(pot))
			return i > 0, nil
		}
		if i > 0 {
			hp = g.HP
			g.endTurn(false)
			if g.Over != "" || !g.hasPot(pot) || !slices.Contains(g.Inventory, it) && g.foot() != it || stop() {
				return false, nil
			}
			hp = g.HP
		}
		g.putIn(pot, it)
	}
	return true, nil
}

// burstIn says whether there is an enemy in sight that was not among
// before, or one in sight and the HP under hp: something done over several
// turns stops there.
func (g *Game) burstIn(before []*Monster, hp int) bool {
	now := g.visibleEnemies()
	return len(now) > 0 && g.HP < hp || slices.ContainsFunc(now, func(m *Monster) bool { return !slices.Contains(before, m) })
}

// The kinds of prompts.
const (
	promptInventory = "inventory"
	promptItem      = "item"
	promptIdentify  = "identify"
	promptUncurse   = "uncurse"
	promptSlot      = "slot"
	promptErase     = "erase"
	promptFoot      = "foot"
	promptFootTrap  = "foot trap"
	// promptFootStairs is the stairs under the player.
	promptFootStairs = "foot stairs"
	promptSwap       = "swap"
	promptName       = "name"
)

// shown is the prompt as the screen shows it: its title and choices
// translated (the texts of the prompt stay as they are, which the answers
// are checked against: doAtFoot, say).
func (p *Prompt) shown() *Prompt {
	if p == nil {
		return nil
	}
	q := *p
	q.Title = tr(p.Title)
	q.Choices = make([]string, len(p.Choices))
	for i, c := range p.Choices {
		if c == commandThrow && p.farThrow {
			c = commandFarThrow
		}
		q.Choices[i] = tr(c)
	}
	return &q
}

// The commands of an item.
const (
	commandEquip   = "装備する"
	commandUnequip = "外す"
	commandDrop    = "置く"
	commandDrink   = "飲む"
	commandRead    = "読む"
	commandWave    = "振る"
	commandEat     = "食べる"
	commandThrow   = "投げる"
	commandPickUp  = "拾う"
	commandPurse   = "財布に入れる"
	commandName    = "名前をつける"
	commandSwap    = "交換"
	// commandFarThrow is how 投げる shows when what is thrown flies
	// through the monsters (farThrows): the same command, told apart so
	// as not to hit an ally or a shopkeeper beyond by mistake.
	commandFarThrow = "遠投"
)

// (The commands and the categories are texts that a prompt shows
// translated: Prompt.shown. cmd/i18n finds them here.)
var _ = []string{
	phrase(commandEquip), phrase(commandUnequip), phrase(commandDrop), phrase(commandDrink),
	phrase(commandRead), phrase(commandWave), phrase(commandEat), phrase(commandThrow),
	phrase(commandPickUp), phrase(commandPurse), phrase(commandName), phrase(commandSwap),
	phrase(commandFarThrow),
	phrase(commandLook), phrase(commandPutIn), phrase(commandTakeOut), phrase(commandStep),
	phrase(commandInfo), phrase(partChoice),
	phrase(string(CategoryWeapon)), phrase(string(CategoryShield)), phrase(string(CategoryBracelet)),
	phrase(string(CategoryArrow)), phrase(string(CategoryGrass)), phrase(string(CategoryScroll)),
	phrase(string(CategoryStaff)), phrase(string(CategoryPot)), phrase(string(CategoryFood)),
	phrase(string(CategoryMoney)),
	phrase(string(OrderFollow)), phrase(string(OrderFree)), phrase(string(OrderWait)),
}

// useCommands are the commands that use an item, by its category.
var useCommands = map[Category]string{
	CategoryGrass:  commandDrink,
	CategoryScroll: commandRead,
	CategoryStaff:  commandWave,
	CategoryFood:   commandEat,
}

// commands returns what can be done with it.
func (it *Item) commands() []string {
	var cs []string
	if c, ok := useCommands[it.Def.Category]; ok {
		cs = append(cs, c)
	}
	if it.Def.Category == CategoryPot {
		cs = append(cs, commandLook, commandPutIn)
	}
	if it.Def.Category == CategoryMoney {
		cs = append(cs, commandPurse)
	}
	if it.equipment() {
		if it.Equipped {
			cs = append(cs, commandUnequip)
		} else {
			cs = append(cs, commandEquip)
		}
	}
	return append(cs, commandThrow, commandDrop, commandInfo)
}

// sortInventory sorts the inventory by category, and by the order of the
// items of the dungeon in it.
func (g *Game) sortInventory() {
	order := func(it *Item) (int, int) {
		return slices.Index(categories, it.Def.Category), slices.Index(g.Dungeon.Items, it.Def)
	}
	slices.SortStableFunc(g.Inventory, func(a, b *Item) int {
		ca, ia := order(a)
		cb, ib := order(b)
		if ca != cb {
			return ca - cb
		}
		return ia - ib
	})
}

// pickUp picks up the item under the player, if any; it says whether
// there was one to try. Money walked on goes to the purse (the gold), as
// in Shiren; picked up on purpose, it is carried.
func (g *Game) pickUp(walked bool) bool {
	i := slices.IndexFunc(g.Items, func(it *Item) bool { return it.Pos == g.Player })
	if i < 0 {
		return false
	}
	it := g.Items[i]
	if it.shallow() {
		g.unmask(it, true)
		return true
	}
	if it.Stuck {
		g.sayf("%sは床に貼りついていて拾えない。", g.Name(it))
		return true
	}
	if g.NoPickup {
		g.sayf("%sを拾えない！", g.Name(it))
		return true
	}
	if it.Def.Category == CategoryMoney && walked {
		g.toPurse(it)
		return true
	}
	// Arrows join those of their kind.
	if it.Def.Category == CategoryArrow {
		if j := slices.IndexFunc(g.Inventory, func(x *Item) bool { return x.Def == it.Def && x.ForSale == it.ForSale }); j >= 0 {
			g.Items = slices.Delete(g.Items, i, i+1)
			g.Inventory[j].Count += it.Count
			g.sayf("%sを%d本拾った。", g.Name(it), it.Count)
			return true
		}
	}
	if len(g.Inventory) >= g.Dungeon.Rules.Capacity {
		g.sayf("持ち物がいっぱいで、%sを拾えない。", g.upName(it))
		return true
	}
	g.Items = slices.Delete(g.Items, i, i+1)
	g.Inventory = append(g.Inventory, it)
	g.sortInventory()
	g.sayf("%sを拾った。", g.upName(it))
	g.event("pickup %s", it.Def.ID)
	if it.ForSale {
		g.sayf("店主「%dG です。」", g.buyPrice(it))
	}
	return true
}

// foot is the item under the player, to choose from the inventory as in
// Shiren, or nil. Money is there only when the player did not walk on it
// (a dash stops on it without picking it up).
func (g *Game) foot() *Item {
	it, ok := g.ItemAt(g.Player)
	if !ok {
		return nil
	}
	return it
}

// toPurse puts the money it (carried, or on the floor) in the purse.
func (g *Game) toPurse(it *Item) {
	g.discard(it)
	g.Gold += it.Amount
	g.sayf("%dG を財布に入れた。", it.Amount)
}

// footIndex and footTrapIndex stand for the item and the found trap under
// the player in the items of a prompt.
const (
	footIndex     = -1
	footTrapIndex = -2
)

// footEntry is the line of the item under the player in a list of items.
func (g *Game) footEntry(it *Item) string { return trf("%s [足元]", g.Entry(it)) }

// footPrompt asks what to do with the item it under the player.
func (g *Game) footPrompt(it *Item) {
	g.Prompt = &Prompt{
		Title:    trf("%s [足元]", g.Label(it)),
		Choices:  g.footCommands(it),
		kind:     promptFoot,
		farThrow: g.farThrows(it),
	}
}

// footTrapPrompt asks whether to step on the found trap t under the
// player.
func (g *Game) footTrapPrompt(t *Trap) {
	g.Prompt = &Prompt{
		Title:   trf("%s [足元]", t.Def.Name),
		Choices: []string{commandStep},
		kind:    promptFootTrap,
	}
}

// footStairsPrompt asks whether to go down the stairs under the player
// (or what looks like them: a decoy is asked about the same).
func (g *Game) footStairsPrompt() {
	g.Prompt = &Prompt{
		Title:   trf("%s [足元]", tr("階段")),
		Choices: []string{commandDescend},
		kind:    promptFootStairs,
	}
}

// openFoot asks what to do with what is under the player: the item, else
// a found trap, else the stairs.
func (g *Game) openFoot() {
	if it := g.foot(); it != nil {
		g.footPrompt(it)
		return
	}
	if t := g.foundTrapAt(g.Player); t != nil {
		g.footTrapPrompt(t)
		return
	}
	if g.stairsAt(g.Player) {
		g.footStairsPrompt()
		return
	}
	g.say("足元には何もない。")
}

// openInventory asks which item: one carried, or the one under the
// player, last (and the trap the player stands on, if found).
func (g *Game) openInventory() {
	choices, items := g.inventory()
	if len(choices) == 0 {
		g.say("何も持っていない。")
		return
	}
	g.Prompt = &Prompt{Title: phrase("持ち物"), Choices: choices, kind: promptInventory, items: items}
}

// inventory returns the entries of the inventory, and the indexes of
// their items: those carried, then the item under the player and the
// found trap there.
func (g *Game) inventory() (entries []string, items []int) {
	open := g.shopOpen()
	for i, it := range g.Inventory {
		e := g.Entry(it)
		if open && !it.ForSale && sellPrice(it) > 0 {
			// In a shop: what it pays.
			e += trf(" 売%dG", sellPrice(it))
		}
		entries = append(entries, e)
		items = append(items, i)
	}
	if foot := g.foot(); foot != nil {
		entries = append(entries, g.footEntry(foot))
		items = append(items, footIndex)
	}
	if t := g.foundTrapAt(g.Player); t != nil {
		entries = append(entries, glyphTrap+" "+t.Def.Name+tr(" [足元]"))
		items = append(items, footTrapIndex)
	}
	return entries, items
}

// itemList is the list of the items shown beside the map.
func (g *Game) itemList() *ItemList {
	l := &ItemList{Title: trf("持ち物 %d/%d", len(g.Inventory), g.Dungeon.Rules.Capacity)}
	l.Lines, _ = g.inventory()
	if len(l.Lines) == 0 {
		l.Lines = []string{tr("何も持っていない")}
	}
	return l
}

// footCommands returns what can be done with the item under the player:
// pick it up, swap it with one carried, use it where it is, throw it.
func (g *Game) footCommands(it *Item) []string {
	cs := []string{commandPickUp}
	if it.Def.Category == CategoryMoney {
		cs = append(cs, commandPurse)
	}
	if g.canSwap() && len(g.Inventory) > 0 {
		cs = append(cs, commandSwap)
	}
	if c, ok := useCommands[it.Def.Category]; ok {
		cs = append(cs, c)
	}
	if it.Def.Category == CategoryPot {
		// (Used where it is, as carried: Shougo 2026-12-06.)
		cs = append(cs, commandLook, commandPutIn)
	}
	cs = append(cs, commandThrow)
	if g.nameable(it) {
		cs = append(cs, commandName)
	}
	return append(cs, commandInfo)
}

// itemCommands returns what can be done with it, carried: with an item
// under the player, swapping them too.
func (g *Game) itemCommands(it *Item) []string {
	cs := it.commands()
	if g.nameable(it) {
		// Before 説明, the last.
		cs = slices.Insert(cs, len(cs)-1, commandName)
	}
	if g.canSwap() && g.foot() != nil {
		// Before 説明, the last.
		cs = slices.Insert(cs, len(cs)-1, commandSwap)
	}
	return cs
}

// canSwap says whether the player can swap an item it carries with the
// one under it (in a shop too, Shougo 2026-12-31: swap).
func (g *Game) canSwap() bool {
	foot := g.foot()
	return !g.NoPickup && (foot == nil || !foot.Stuck)
}

// swap puts it (carried) down where the player stands, and picks up the
// item that was there, in one turn (as in Shiren). In a shop, each is as by
// itself: goods picked up go on the bill, goods put down off it, and the
// shopkeeper offers to buy what is the player's (drop).
func (g *Game) swap(it *Item) bool {
	foot := g.foot()
	if foot == nil || !g.canSwap() || g.curseBlocks(it, commandSwap) {
		return false
	}
	// A mimic put down, or a shallow one picked up, shows itself.
	switch {
	case it.Mimic != nil:
		g.unmask(it, true)
		return true
	case foot.shallow():
		g.unmask(foot, true)
		return true
	}
	if it.Equipped {
		g.unequip(it)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == it })
	g.Items = slices.DeleteFunc(g.Items, func(x *Item) bool { return x == foot })
	it.Pos = g.Player
	it.stick()
	g.Items = append(g.Items, it)
	g.Inventory = append(g.Inventory, foot)
	g.sortInventory()
	g.sayf("%sを置いて、%sを拾った。", g.Name(it), g.Name(foot))
	g.event("pickup %s", foot.Def.ID)
	if foot.ForSale {
		g.sayf("店主「%dG です。」", g.buyPrice(foot))
	}
	if g.inShop(g.Player) {
		g.offer(it)
	}
	return true
}

// askSwap asks which carried item to swap with the one under the player.
func (g *Game) askSwap() {
	p := &Prompt{Title: phrase("どれと交換する？"), kind: promptSwap}
	for _, it := range g.Inventory {
		p.Choices = append(p.Choices, g.Entry(it))
	}
	g.Prompt = p
}

// choose answers the prompt with the choice n; it says whether the turn
// passes.
func (g *Game) choose(arg string) (bool, error) {
	p := g.Prompt
	if p == nil {
		return false, fmt.Errorf("choose: nothing to choose")
	}
	if p.Multi && strings.Contains(arg, ",") {
		return g.chooseMany(p, arg)
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 0 || n >= len(p.Choices) {
		return false, fmt.Errorf("choose: no choice %q", arg)
	}
	g.Prompt = nil
	switch p.kind {
	case promptInventory:
		g.chooseFromInventory(p.items[n])
		return false, nil
	case promptFoot:
		return g.doAtFoot(p.Choices[n]), nil
	case promptSwap:
		return g.swap(g.Inventory[n]), nil
	case promptFootTrap:
		// Stepped on on purpose: it goes off even when found traps are
		// safe.
		if t := g.foundTrapAt(g.Player); t != nil {
			g.spring(t, true)
		}
		return true, nil
	case promptFootStairs:
		// (As the action of a player at the keys, a turn of its own: it
		// asks before it leaves allies behind.)
		return false, g.doStairs("stairs", []string{stairsAsk})
	case promptInfo:
		return false, nil
	case promptDebug, promptDebugFloor, promptDebugItem, promptDebugMonster:
		return false, g.chooseDebug(p, n)
	case promptLook:
		g.lookAt(n)
		return false, nil
	case promptBestiary:
		g.lookUp(n)
		return false, nil
	case promptOrder:
		return g.giveOrder(p, n), nil
	case promptOrderAll:
		g.orderAll(orders[n])
		return false, nil
	case promptPutIn:
		it := g.putInItem(p, n)
		if it == nil {
			return false, nil
		}
		g.putIn(g.potAt(p.item), it)
		return true, nil
	case promptPot:
		g.askInPot(p.item, n)
		return false, nil
	case promptInPot:
		return g.doInPot(p.item, p.items[0], p.Choices[n]), nil
	case promptOnigiri, promptPotUp, promptSuck, promptBless, promptPlate, promptSlot, promptUncurse, promptEraseItem, promptUpWeapon, promptUpShield:
		return g.chosen(p, p.targets[n]), nil
	case promptIdentify:
		g.readOn(p, func(lucky bool) { g.identifyChosen(p.targets[n], lucky) })
		return true, nil
	case promptErase:
		g.readOn(p, func(bool) { g.eraseSeal(p.targets[n], p.items[n]) })
		return true, nil
	case promptStairs:
		if n == 0 {
			// (A turn of its own, as the action.)
			g.goDown()
		}
		return false, nil
	case promptPay:
		if n == 0 {
			g.pay()
		}
		return false, nil
	case promptSell:
		if n == 0 {
			g.sell()
		}
		g.selling = nil
		return false, nil
	case promptItem:
		return g.doCarried(p.item, p.Choices[n]), nil
	}
	return false, nil
}

// chooseFromInventory asks what to do with the entry i of the list of
// the inventory: an item carried (its index), the item under the player
// (footIndex) or the trap there (footTrapIndex).
func (g *Game) chooseFromInventory(i int) {
	switch i {
	case footTrapIndex:
		g.footTrapPrompt(g.foundTrapAt(g.Player))
	case footIndex:
		g.footPrompt(g.foot())
	default:
		it := g.Inventory[i]
		g.Prompt = &Prompt{
			Title:   g.Label(it),
			Choices: g.itemCommands(it),
			kind:    promptItem, item: i,
			farThrow: g.farThrows(it),
		}
	}
}

// identifyChosen identifies it, chosen for a scroll of identifying;
// lucky, everything carried.
func (g *Game) identifyChosen(it *Item, lucky bool) {
	switch {
	case lucky && g.identifyAll():
	case it.Mimic != nil:
		g.label(it)
	case !g.unknown(it):
		g.say("何も起こらなかった。")
	default:
		g.learn(it)
		g.sayf("%sを識別した。", g.describe(it))
	}
}

// doCarried does the command c with the item i of the inventory (as
// doAtFoot with the item under the player); it says whether the turn
// passes.
func (g *Game) doCarried(i int, c string) bool {
	it := g.Inventory[i]
	if ok, turn := g.allowed(it, nil, placeCarried, c); !ok {
		return turn
	}
	switch c {
	// Arrows are equipped and taken off without a turn, as in Shiren.
	case commandEquip:
		g.equip(it)
		return it.Def.Category != CategoryArrow
	case commandUnequip:
		g.unequip(it)
		return it.Def.Category != CategoryArrow
	case commandDrop:
		return g.drop(i)
	case commandSwap:
		return g.swap(it)
	case commandPutIn:
		return g.askPutIn(i)
	case commandLook:
		g.lookIn(i)
	case commandInfo:
		g.showInfo(it)
	case commandName:
		g.askName(it)
	case commandPurse:
		// Putting money away costs no turn.
		g.toPurse(it)
	// (These take the item again after allowed, as they always did.)
	case commandThrow:
		g.throwItem(g.Inventory[i])
		return true
	case commandDrink, commandRead, commandWave, commandEat:
		if g.blank(g.Inventory[i]) {
			return g.askBlank(g.Inventory[i])
		}
		return g.useItem(g.Inventory[i])
	}
	return false
}

// doAtFoot does the command c with the item under the player; it says
// whether the turn passes.
func (g *Game) doAtFoot(c string) bool {
	it := g.foot()
	if it == nil {
		return false
	}
	if ok, turn := g.allowed(it, nil, placeFoot, c); !ok {
		return turn
	}
	switch c {
	case commandPickUp:
		return g.pickUp(false)
	case commandPurse:
		g.toPurse(it)
		return false
	case commandSwap:
		g.askSwap()
		return false
	case commandName:
		g.askName(it)
		return false
	case commandInfo:
		g.showInfo(it)
		return false
	case commandThrow:
		g.throwItem(it)
	case commandDrink, commandRead, commandWave, commandEat:
		if g.blank(it) {
			return g.askBlank(it)
		}
		return g.useItem(it)
	case commandPutIn:
		return g.askPutIn(footIndex)
	case commandLook:
		g.lookIn(footIndex)
		return false
	default:
		return false
	}
	return true
}

// drop puts the item at index i of the inventory under the player; it
// says whether it did (and the turn passes).
func (g *Game) drop(i int) bool {
	it := g.Inventory[i]
	if _, ok := g.ItemAt(g.Player); ok || g.stairsAt(g.Player) {
		g.say("ここには置けない。")
		return false
	}
	g.Inventory = slices.Delete(g.Inventory, i, i+1)
	it.Equipped = false
	if !g.Level.At(g.Player).Walkable() {
		// In water (it sinks) or in the rock (it falls by).
		g.land(it, g.Player)
		return true
	}
	it.Pos = g.Player
	g.Items = append(g.Items, it)
	g.sayf("%sを置いた。", g.Name(it))
	it.stick()
	if g.inShop(g.Player) {
		g.offer(it)
	}
	return true
}

// stick is it put down by the player: a scroll of 聖域 sticks to the floor
// (as in Shiren).
func (it *Item) stick() {
	if it.Def.Effect == EffectSanctuary {
		it.Stuck = true
	}
}

// equipped returns the equipped item of the category c, or nil.
func (g *Game) equipped(c Category) *Item {
	for _, it := range g.Inventory {
		if it.Equipped && it.Def.Category == c {
			return it
		}
	}
	return nil
}

// equip equips it, in place of the item of its category.
func (g *Game) equip(it *Item) {
	if it.Def.Category == CategoryBracelet {
		// Up to two bracelets: a third takes the place of the first
		// worn that is not cursed.
		if bs := g.bracelets(); len(bs) >= maxBracelets {
			for _, b := range bs {
				if !b.Cursed {
					b.Equipped = false
					break
				}
			}
		}
	} else if old := g.equipped(it.Def.Category); old != nil {
		old.Equipped = false
	}
	it.Equipped, it.CurseTold = true, true
	g.sayf("%sを装備した。", g.Name(it))
	if it.Cursed {
		g.sayf("%sは呪われていた！", g.Name(it))
	}
	// Wearing a weapon or a shield tells its upgrade value; a bracelet
	// tells what it is only when its effect shows (use), for some at once.
	if it.Def.Category == CategoryBracelet {
		g.showsWorn()
	} else {
		g.learn(it)
	}
}

// showsWorn is a bracelet just put on that changes a number of the screen
// having its effect: the strength (and the attack), or how full the player
// can be, give it away (Shougo 2026-12-24). Those of 呪い力 and 未知力 do
// so as the turn passes (they may add nothing yet).
func (g *Game) showsWorn() {
	g.use(EffectStrength)
	if g.wears(EffectSmallStomach) {
		// (With it, one of 胃拡張 does nothing: fullnessCap.)
		g.use(EffectSmallStomach)
	} else {
		g.use(EffectBigStomach)
	}
}

func (g *Game) unequip(it *Item) {
	it.Equipped = false
	g.sayf("%sを外した。", g.Name(it))
}

// wears says whether the player wears a bracelet with the effect e.
func (g *Game) wears(e Effect) bool { return g.bracelet(e) != nil }

// farThrowKnown says whether the player wears a bracelet of 遠投 it knows
// for one: the status line says 遠投 then. One not known yet tells
// nothing, as wearing does not identify it (equip).
func (g *Game) farThrowKnown() bool {
	b := g.bracelet(EffectPierce)
	return b != nil && g.identified[b.Def.ID]
}

// farThrows says whether it, thrown, flies through the monsters it hits
// as far as the player knows (farThrowKnown): not a pot (throwItem).
func (g *Game) farThrows(it *Item) bool {
	return it != nil && it.Def.Category != CategoryPot && g.farThrowKnown()
}

// maxBracelets is how many bracelets the player can wear (Shougo,
// 2026-11-28: two, at the cost of the cracks: braceletWear).
const maxBracelets = 2

// braceletWear is how much more easily bracelets crack with two worn.
const braceletWear = 2

// bracelets are the bracelets the player wears, in the order of the
// inventory.
func (g *Game) bracelets() []*Item {
	var bs []*Item
	for _, it := range g.Inventory {
		if it.Equipped && it.Def.Category == CategoryBracelet {
			bs = append(bs, it)
		}
	}
	return bs
}

// bracelet is the bracelet with the effect e the player wears, if any
// (two of the same kind do as much as one).
func (g *Game) bracelet(e Effect) *Item {
	// (Over the inventory, not bracelets: asked many times for each blow
	// reckoned, it makes no list.)
	for _, it := range g.Inventory {
		if it.Equipped && it.Def.Effect == e && it.Def.Category == CategoryBracelet {
			return it
		}
	}
	return nil
}

// onlySensed says whether the player knows of m, not an ally, only by a
// bracelet of sensing (not seen, nor seeing all): where it is, not what
// it is (Shougo 2026-12-04, as the ring of 透視 of トルネコ2: the map
// shows "？", look "何かの気配").
func (g *Game) onlySensed(m *Monster) bool {
	return !m.Ally && !g.Seer && !g.Visible(m.Pos)
}

// sensesMonster says whether a bracelet of sensing shows a monster on p:
// within its reach (items.txt 強さ, in tiles; 0 for the whole floor).
func (g *Game) sensesMonster(p Point) bool {
	if g.Blind > 0 {
		// Blind, nothing is sensed (the light neither: Visible).
		return false
	}
	if g.Seer {
		return true
	}
	b := g.bracelet(EffectSenseEnemy)
	if b == nil {
		return false
	}
	return b.Def.Strength == 0 || chebyshev(p, g.Player) <= b.Def.Strength
}

// CurrentStrength is the strength of the player, with what its bracelet
// adds.
func (g *Game) CurrentStrength() int {
	return g.Strength + g.braceletStrength() + g.cursePower() + g.unknownPower()
}

// braceletStrength is what the bracelet worn adds to the strength.
func (g *Game) braceletStrength() int {
	if b := g.bracelet(EffectStrength); b != nil {
		return b.Def.Strength
	}
	return 0
}

// Attack is the attack of the player: its level and strength, and its
// weapon (as Shiren 6: weapon x (0.75 + strength / 32)).
func (g *Game) Attack() int {
	return g.attackWith(g.CurrentStrength())
}

// attackWith is the attack of the player with the strength s.
func (g *Game) attackWith(s int) int {
	a := playerAttack(g.PlayerLevel, s)
	if w := g.equipped(CategoryWeapon); w != nil {
		a += weaponAttack(w, s)
	}
	return a + g.sealStrength(SealAttack) + g.asIfAttack
}

// weaponAttack is what the strength of the weapon w adds to the attack of
// the player with the strength s, its abilities left out.
func weaponAttack(w *Item, s int) int {
	return int(float64(w.Strength()) * (0.75 + float64(s)/32))
}

// gives is what the weapon or the shield it adds to the attack or the
// defense of the player worn, its abilities (攻撃, 防御) included.
func (g *Game) gives(it *Item) int {
	if it.Def.Category == CategoryShield {
		return it.Strength() + g.itemAdded(it, SealDefense)
	}
	return weaponAttack(it, g.CurrentStrength()) + g.itemAdded(it, SealAttack)
}

// Defense is the defense of the player: its shield.
func (g *Game) Defense() int {
	d := g.sealStrength(SealDefense) + g.asIfDefense
	if s := g.equipped(CategoryShield); s != nil {
		d += s.Strength()
	}
	return d
}

// use notes that the bracelet with the effect e, if the player wears it,
// had its effect (Shougo 2026-11-30: its effect showing, its being
// identified and its wear are one moment): that tells what it is, and
// it cracks maybe as the player leaves the floor (wearAndTear).
func (g *Game) use(e Effect) {
	if b := g.bracelet(e); b != nil {
		g.wore(b)
	}
}

// useSeal is use for the bracelets with the seal of the effect e (会心の
// 腕輪...).
func (g *Game) useSeal(e SealEffect) {
	for _, b := range g.bracelets() {
		if s := g.Dungeon.Seal(b.Def.Seal); s != nil && s.Effect == e {
			g.wore(b)
		}
	}
}

// wore notes that the bracelet b worn had its effect.
func (g *Game) wore(b *Item) {
	b.used = true
	b.paired = b.paired || len(g.bracelets()) > 1
	if g.fired != nil {
		g.fired[b.Def.ID]++
	}
	g.identify(b)
}

// sense notes whether the sensing bracelets had their effect: whether they
// show what the player would not see.
func (g *Game) sense() {
	for _, m := range g.Monsters {
		if m.hostile() && !g.Visible(m.Pos) && g.sensesMonster(m.Pos) && !g.hidden(m) {
			g.use(EffectSenseEnemy)
			break
		}
	}
	for _, it := range g.Items {
		if !g.IsSeen(it.Pos) {
			g.use(EffectSenseItem)
			break
		}
	}
	g.senseStairs()
}

// senseStairs shows the stairs, not seen yet, within the reach of a
// bracelet of 階段察知 worn, as seen: the player knows where they are
// from then on, the bracelet taken off or not (blind, it senses
// nothing).
func (g *Game) senseStairs() {
	b := g.bracelet(EffectSenseStairs)
	if b == nil || g.Blind > 0 || g.IsSeen(g.Stairs) {
		return
	}
	if b.Def.Strength > 0 && chebyshev(g.Stairs, g.Player) > b.Def.Strength {
		return
	}
	g.markSeen(g.Stairs)
	g.use(EffectSenseStairs)
	g.say("階段の場所が分かった。")
}

// wearAndTear cracks, as the player leaves the floor, the bracelets that
// had their effect on it (Shougo 2026-11-30: worn or not by now, so that
// taking one off before the stairs does not spare it): with ひび x
// (cracks + 1) % times the wear of the dungeon, twice that if it had it
// with two worn (braceletWear). A crack is more likely with each crack,
// and one crack too many breaks a bracelet (a cursed one too: a way to
// be rid of it).
func (g *Game) wearAndTear() {
	var its []*Item
	for _, it := range g.Inventory {
		its = append(its, it)
		its = append(its, it.Contents...)
	}
	for _, it := range its {
		used, paired := it.used, it.paired
		it.used, it.paired = false, false
		if !used || it.Def.Category != CategoryBracelet {
			continue
		}
		chance := it.Def.Crack * (it.Cracks + 1) * g.Dungeon.Rules.Wear // in 1/10000
		if paired {
			chance *= braceletWear
		}
		if chance == 0 || g.rng.IntN(10000) >= chance {
			continue
		}
		switch {
		case g.losesItems():
			// (Gone with the others: nothing to tell.)
		case it.Cracks >= g.Dungeon.Rules.CrackStages:
			g.lose(it)
			g.sayf("%sが壊れた。", g.Name(it))
		case it.Cracks == 0:
			it.Cracks++
			g.sayf("%sにひびが入った。", g.Name(it))
		default:
			it.Cracks++
			g.sayf("%sのひびが広がった。", g.Name(it))
		}
	}
}

// lose takes it away, carried or in a pot carried.
func (g *Game) lose(it *Item) {
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == it })
	for _, p := range g.Inventory {
		p.Contents = slices.DeleteFunc(p.Contents, func(x *Item) bool { return x == it })
	}
}
