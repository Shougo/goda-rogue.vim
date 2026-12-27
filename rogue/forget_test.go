package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// deepDef returns the definition of the item id of 奈落 (the cave has
// none of these).
func deepDef(t *testing.T, id string) *ItemDef {
	t.Helper()
	d, err := loadDeep()
	if err != nil {
		t.Fatal(err)
	}
	def := d.Item(id)
	if def == nil {
		t.Fatalf("no %s", id)
	}
	return def
}

// knownFakes returns the kinds with a fake name the player knows.
func knownFakes(g *Game) []*ItemDef {
	var defs []*ItemDef
	for _, def := range g.Dungeon.Items {
		if g.identified[def.ID] && g.fakeNames[def.ID] != "" {
			defs = append(defs, def)
		}
	}
	return defs
}

// TestUnknownPowerBracelet: each kind not identified among the items
// carried adds to the strength (Shougo 2026-12-02), not one in a pot nor
// goods for sale, nor a kind identified; it tells what the bracelet is.
func TestUnknownPowerBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	s := g.CurrentStrength()
	def := deepDef(t, "michi")
	b := &Item{Def: def, Glyph: def.Glyph, Known: true, Equipped: true}
	g.Inventory = append(g.Inventory, b)
	if g.CurrentStrength() != s {
		t.Errorf("strength %d with nothing unknown, want %d", g.CurrentStrength(), s)
	}
	for _, id := range []string{"yakusou", "otogiri", "shikibetsu", "kaifukutsubo"} {
		g.identified[id] = false
	}
	carry(g, "yakusou", 0)
	carry(g, "yakusou", 0)    // the same kind again
	carry(g, "shikibetsu", 0) // a scroll
	carry(g, "dokusou", 0)    // identified
	pot := carry(g, "hozon", 0)
	pot.Contents = append(pot.Contents, &Item{Def: g.Dungeon.Item("otogiri")})
	carry(g, "kaifukutsubo", 0).ForSale = true
	want := s + 2*def.Strength // two kinds
	if g.CurrentStrength() != want {
		t.Errorf("strength %d, want %d", g.CurrentStrength(), want)
	}
	if !strings.Contains(g.Status(), "ちから") {
		t.Fatalf("status %q", g.Status())
	}
	g.tick(false)
	if !g.identified["michi"] {
		t.Error("the bracelet adding to the strength is not identified")
	}
	if g.CurrentStrength() != want {
		t.Errorf("strength %d once identified, want %d", g.CurrentStrength(), want)
	}
}

// TestForget: n kinds are forgotten, the first any, the others of its
// category; each is told; with none known, nothing.
func TestForget(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	all := knownFakes(g)
	for range 30 {
		for _, def := range all {
			g.identified[def.ID] = true
		}
		g.Message = ""
		if !g.forget(3, nil) {
			t.Fatal("nothing forgotten")
		}
		var gone []*ItemDef
		for _, def := range all {
			if !g.identified[def.ID] {
				gone = append(gone, def)
			}
		}
		if len(gone) != 3 {
			t.Fatalf("%d forgotten, want 3", len(gone))
		}
		for _, def := range gone {
			if def.Category != gone[0].Category {
				t.Errorf("forgot %s (%s) with %s (%s)", def.Name, def.Category, gone[0].Name, gone[0].Category)
			}
			if !strings.Contains(g.Message, def.Name+"が何だったか忘れてしまった（") {
				t.Errorf("%s not told: %q", def.Name, g.Message)
			}
		}
	}
	// More than its category has: as many as it has.
	for _, def := range all {
		g.identified[def.ID] = def.Category == CategoryPot && def.ID == "kaifukutsubo"
	}
	if !g.forget(4, nil) || g.identified["kaifukutsubo"] || len(knownFakes(g)) != 0 {
		t.Errorf("left %d known", len(knownFakes(g)))
	}
	if g.forget(1, nil) {
		t.Error("forgot with nothing known")
	}
}

// TestForgetTrap: the trap of 物忘れ makes the player forget a kind; a
// monster stepping on it (with a bracelet of the trapper) has its
// abilities sealed, as by 物忘れ草 thrown.
func TestForgetTrap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Trap("wasurewana")
	if def == nil || def.Effect != TrapForget {
		t.Fatalf("trap %+v", def)
	}
	known := len(knownFakes(g))
	g.stepOn(&Trap{Def: def, Pos: g.Player})
	if len(knownFakes(g)) != known-1 {
		t.Errorf("known %d, want %d: %q", len(knownFakes(g)), known-1, g.Message)
	}

	m := place(g, kind("noroi1"), Point{r.X + 2, r.Y})
	g.monsterSprings(m, &Trap{Def: def, Pos: m.Pos})
	if !m.Sealed {
		t.Error("the monster not sealed")
	}
}

// TestForgetSpell: next to the player, instead of a blow, a monster of
// 忘 makes it forget kinds by its ability; with none known, it attacks.
func TestForgetSpell(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("wasure4"), Point{r.X + 1, r.Y})
	a, ok := m.ability(AbilityForget)
	if !ok || a.Values[1] != 4 {
		t.Fatalf("ability %+v", a)
	}
	a.Values = []int{100, 4}
	known := len(knownFakes(g))
	if !g.forgetBy(m, a) {
		t.Fatal("no spell")
	}
	if left := len(knownFakes(g)); left != known-4 {
		t.Errorf("known %d, want %d", left, known-4)
	}
	if !strings.Contains(g.Message, m.Name+"は物忘れの呪文をとなえた！") {
		t.Errorf("messages %q", g.Message)
	}
	for _, def := range knownFakes(g) {
		g.identified[def.ID] = false
	}
	if g.forgetBy(m, a) {
		t.Error("a spell with nothing to forget")
	}
}

// TestForgetOnFloor: with 階で物忘れ, a new floor makes the player forget
// a kind by its chance; without it, nothing (no draw either: the runs of
// the other dungeons keep their course). 物忘れの迷宮 has it.
func TestForgetOnFloor(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	known := len(knownFakes(g))
	g.descend()
	if len(knownFakes(g)) != known {
		t.Errorf("forgot without the rule: %q", g.Message)
	}
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.FloorForget = 100 })
	g.descend()
	if len(knownFakes(g)) != known-1 || !strings.Contains(g.Message, "が何だったか忘れてしまった（") {
		t.Errorf("known %d, want %d: %q", len(knownFakes(g)), known-1, g.Message)
	}

	// Above 100, one for each 100, and one more by the rest.
	for _, c := range []struct{ chance, min, max int }{{300, 3, 3}, {250, 2, 3}} {
		for range 5 {
			for _, def := range g.Dungeon.Items {
				g.identified[def.ID] = true
			}
			known = len(knownFakes(g))
			g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.FloorForget = c.chance })
			g.forgetOnFloor()
			if n := known - len(knownFakes(g)); n < c.min || n > c.max {
				t.Errorf("階で物忘れ %d: %d forgotten, want %d to %d", c.chance, n, c.min, c.max)
			}
		}
	}

	d, err := LoadBuiltin("forget")
	if err != nil {
		t.Fatal(err)
	}
	if d.Rules.FloorForget != 300 || d.Floors != 30 || d.Base != "far" {
		t.Errorf("物忘れの迷宮: 階で物忘れ %d, %d floors, base %q", d.Rules.FloorForget, d.Floors, d.Base)
	}
	if d.Item("michi") == nil || d.Trap("wasurewana") == nil || d.Monster("wasure1") == nil {
		t.Error("物忘れの迷宮 lacks its items, traps or monsters")
	}
}

// TestBotUnknown: a bot playing the way of the unknown wears a bracelet of
// 未知力 from the first floor, and does not identify.
func TestBotUnknown(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Dungeon = deepOf(t)
	b := NewBot(BotCareful, 1)
	b.Unknown = true
	b.wearUnknown(g)
	if w := g.bracelet(EffectUnknownPower); w == nil || !g.identified[w.Def.ID] {
		t.Fatal("no bracelet of 未知力 worn")
	}
	forget(g, CategoryGrass)
	carry(g, "yakusou", 0)
	b.begin()
	if action, _ := b.identify(g); action != "" {
		t.Errorf("identifies: %s", action)
	}
	// (Another bot would.)
	if action, _ := NewBot(BotCareful, 1).identify(g); action == "" {
		t.Error("a bot that identifies does not: the test sees nothing")
	}
}

// deepOf returns 奈落 for a test game of the cave (its items are 奈落's
// too).
func deepOf(t *testing.T) *Dungeon {
	t.Helper()
	d, err := loadDeep()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestBotWear: a bot with Wear set starts wearing that bracelet, known;
// a kind that is not a bracelet gives nothing.
func TestBotWear(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	b.Wear = "chikara"
	b.wearFirst(g)
	w := g.equipped(CategoryBracelet)
	if w == nil || w.Def.ID != "chikara" || !w.Known || !g.identified["chikara"] {
		t.Fatalf("worn: %v", w)
	}
	g, _ = roomGame(t, 6, 3)
	b.Wear = "yakusou"
	n := len(g.Inventory)
	b.wearFirst(g)
	if len(g.Inventory) != n {
		t.Error("a grass worn as a bracelet")
	}
}

// TestForgetFeedsBracelet: a kind carried that is forgotten adds to the
// strength with a bracelet of 未知力, and the message says so; one not
// carried does not.
func TestForgetFeedsBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	def := deepDef(t, "michi")
	g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Known: true, Equipped: true})
	g.identified["yakusou"] = false
	carry(g, "yakusou", 0)
	carry(g, "shikibetsu", 0)
	s := g.CurrentStrength()
	g.Message = ""
	g.forgetKind(g.Dungeon.Item("otogiri"))
	if g.CurrentStrength() != s || strings.Contains(g.Message, "未知の力") {
		t.Errorf("not carried: strength %d, want %d: %q", g.CurrentStrength(), s, g.Message)
	}
	g.forgetKind(g.Dungeon.Item("shikibetsu"))
	if g.CurrentStrength() != s+def.Strength || !strings.Contains(g.Message, "未知の力が増した（ちから+2）") {
		t.Errorf("carried: strength %d, want %d: %q", g.CurrentStrength(), s+def.Strength, g.Message)
	}
	// At work, it is not forgotten itself.
	for id := range g.identified {
		delete(g.identified, id)
	}
	g.identified[def.ID], g.fakeNames[def.ID] = true, "金の腕輪"
	if g.forget(1, nil) || !g.identified[def.ID] {
		t.Errorf("the bracelet at work forgotten: %q", g.Message)
	}
}

// TestForgetStartsWithBracelet: a run of 物忘れの迷宮 starts with 未知の腕輪
// worn, known and not cursed (最初の装備, Shougo 2026-12-28); one of the
// cave, with nothing.
func TestForgetStartsWithBracelet(t *testing.T) {
	d, err := LoadBuiltin("forget")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d, "a")
	b := g.bracelet(EffectUnknownPower)
	if b == nil || !b.Known || b.Cursed || !g.identified[b.Def.ID] || len(g.bracelets()) != 1 {
		t.Fatalf("worn at the start: %+v", b)
	}
	c, err := NewChallenge("x", "x", "使用禁止:腕輪")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.takeChallenge(c); err != nil {
		t.Fatal(err)
	}
	if len(g.bracelets()) != 0 {
		t.Error("worn though the challenge forbids bracelets")
	}
	cave, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	if g := NewGame(cave, "a"); len(g.bracelets()) != 0 {
		t.Error("a bracelet at the start of the cave")
	}
}

// TestFirstGearErrors: 最初の装備 names items that can be worn together.
func TestFirstGearErrors(t *testing.T) {
	for gear, want := range map[string]string{
		"bokutou kitate chikara michi": "",
		"nothing":                      `no item "nothing"`,
		"yakusou":                      "yakusou cannot be worn",
		"bokutou tetsuken":             "tetsuken cannot be worn",
	} {
		dir := t.TempDir()
		for name, text := range map[string]string{
			"header.txt":      "名前\tX\n説明\tx\n階数\t99\n元\tfar\n",
			"extra_rules.txt": "最初の装備\t" + gear + "\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_, err := LoadDir(dir)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, want %q", gear, err, want)
		}
	}
}

// TestBotRemembersForgotten: the bot still knows a kind forgotten, as a
// player who read the message does, till it is identified again; not one
// never identified.
func TestBotRemembersForgotten(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	for _, id := range []string{"otogiri", "dokusou"} {
		g.identified[id] = false
	}
	it, other := carry(g, "yakusou", 0), carry(g, "otogiri", 0)
	g.forgetKind(it.Def)
	if !b.known(g, it, EffectHeal) || !g.unidentified(it.Def) {
		t.Error("the kind forgotten not remembered, or still identified")
	}
	if !b.unsure(g, other) {
		t.Error("a kind never identified known")
	}
	if kinds := b.mayBe(g, other); len(kinds) != 2 {
		t.Errorf("%d kinds it may be, want the 2 never identified", len(kinds))
	}
	g.identify(it)
	if g.forgotten[it.Def.ID] {
		t.Error("identified, still noted as forgotten")
	}
}

// TestBotUnknownPower: a bracelet of 未知力 is worth more to the bot with
// more kinds not identified carried, and a spare one is kept, one only.
func TestBotUnknownPower(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	def := deepDef(t, "michi")
	if w := b.kindWorth(g, def); w != worthLow {
		t.Errorf("worth %d with nothing unknown, want %d", w, worthLow)
	}
	for _, id := range []string{"yakusou", "otogiri", "shikibetsu"} {
		g.identified[id] = false
		carry(g, id, 0)
	}
	if w := b.kindWorth(g, def); w != worthTop {
		t.Errorf("worth %d with 3 kinds unknown, want %d", w, worthTop)
	}
	// (Not known itself, it does not count.)
	g.identified[def.ID] = false
	first := &Item{Def: def, Glyph: def.Glyph}
	g.Inventory = append(g.Inventory, first)
	if n := unknownCarried(g); n != 3 {
		t.Errorf("%d kinds counted, want 3", n)
	}
	g.identified[def.ID] = true
	second := &Item{Def: def, Glyph: def.Glyph}
	g.Inventory = append(g.Inventory, second)
	if useless(g, first) || !useless(g, second) {
		t.Errorf("useless: the first %v, the second %v", useless(g, first), useless(g, second))
	}
}
