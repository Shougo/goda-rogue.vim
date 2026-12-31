package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// pot gives the player the pot id, holding n.
func pot(g *Game, id string, n int) *Item {
	p := carry(g, id, 0)
	p.Charges = n
	return p
}

// chooseLabel chooses the choice c of the prompt.
func chooseLabel(t *testing.T, g *Game, c string) {
	t.Helper()
	if g.Prompt == nil {
		t.Fatalf("no prompt for %q", c)
	}
	i := slices.Index(g.Prompt.Choices, c)
	if i < 0 {
		t.Fatalf("no %q in %q", c, g.Prompt.Choices)
	}
	if err := g.Do("choose", []string{fmt.Sprint(i)}); err != nil {
		t.Fatal(err)
	}
}

func TestKeepingPot(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "hozon", 2)
	grass := carry(g, "yakusou", 0)
	if g.Label(p) != "壺 保存の壺[2]" {
		t.Errorf("label %q", g.Label(p))
	}
	command(t, g, p, commandPutIn)
	turn := g.Turn
	chooseLabel(t, g, g.Entry(grass))
	if !slices.Equal(p.Contents, []*Item{grass}) || slices.Contains(g.Inventory, grass) || g.Turn != turn+1 {
		t.Fatalf("contents %v, turn %d", p.Contents, g.Turn)
	}
	if g.Label(p) != "壺 保存の壺[1]【草】" || g.Message != "薬草を保存の壺に入れた。" {
		t.Errorf("label %q, message %q", g.Label(p), g.Message)
	}
	command(t, g, p, commandLook)
	chooseLabel(t, g, "草   薬草")
	if !slices.Equal(g.Prompt.Choices, []string{commandDrink, commandThrow, commandTakeOut, commandInfo}) {
		t.Fatalf("choices %q", g.Prompt.Choices)
	}
	chooseLabel(t, g, commandTakeOut)
	if len(p.Contents) != 0 || !slices.Contains(g.Inventory, grass) || g.Label(p) != "壺 保存の壺[2]" {
		t.Errorf("contents %v, label %q", p.Contents, g.Label(p))
	}

	// Full.
	p.Contents = []*Item{carry(g, "onigiri", 0), carry(g, "onigiri", 0)}
	command(t, g, p, commandPutIn)
	if g.Prompt != nil || g.Message != "保存の壺はいっぱいだ。" {
		t.Errorf("prompt %+v, message %q", g.Prompt, g.Message)
	}
}

// TestUseInPot uses items kept in a pot of keeping where they are.
func TestUseInPot(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "hozon", 3)
	grass := carry(g, "yakusou", 0)
	food := carry(g, "onigiri", 0)
	g.discard(grass)
	g.discard(food)
	p.Contents = []*Item{grass, food}
	g.HP = 1

	turn := g.Turn
	command(t, g, p, commandLook)
	if g.Prompt.Title != "保存の壺の中" {
		t.Errorf("title %q", g.Prompt.Title)
	}
	chooseLabel(t, g, g.Entry(grass))
	chooseLabel(t, g, commandDrink)
	if g.HP == 1 || !slices.Equal(p.Contents, []*Item{food}) || g.Turn != turn+1 {
		t.Errorf("HP %d, contents %v, turn %d", g.HP, p.Contents, g.Turn)
	}
	if g.Label(p) != "壺 保存の壺[2]【食】" {
		t.Errorf("label %q", g.Label(p))
	}

	// Thrown from the pot.
	command(t, g, p, commandLook)
	chooseLabel(t, g, g.Entry(food))
	chooseLabel(t, g, commandThrow)
	if len(p.Contents) != 0 || len(g.Items) != 1 {
		t.Errorf("contents %v, items %v", p.Contents, g.Items)
	}

	// Nothing in it.
	command(t, g, p, commandLook)
	if g.Prompt != nil || g.Message != "保存の壺には何も入っていない。" {
		t.Errorf("prompt %+v, message %q", g.Prompt, g.Message)
	}
}

func TestSynthesis(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "gousei", 4)
	base := carry(g, "katana", 1)
	// Born with 会: it becomes a seal of the base.
	other := carry(g, "kaishin", 2)
	other.Seals = []string{"会", "必"}
	command(t, g, base, commandEquip)
	put := func(it *Item) {
		t.Helper()
		command(t, g, p, commandPutIn)
		chooseLabel(t, g, g.Entry(it))
	}
	// What is equipped is not offered: it comes off first.
	command(t, g, p, commandPutIn)
	if g.Prompt == nil || slices.Contains(g.Prompt.Choices, g.Entry(base)) {
		t.Fatalf("prompt %+v: the weapon equipped offered", g.Prompt)
	}
	if err := g.Do("cancel", nil); err != nil {
		t.Fatal(err)
	}
	command(t, g, base, commandUnequip)
	put(base)
	put(other)
	if len(p.Contents) != 1 || base.Upgrade != 3 || !slices.Equal(base.Seals, []string{"会", "会", "必"}) {
		t.Fatalf("contents %d, upgrade %d, seals %v", len(p.Contents), base.Upgrade, base.Seals)
	}
	if !strings.Contains(g.Message, "刀と鋭刃の剣が合成された！") {
		t.Errorf("message %q", g.Message)
	}
	// No more seals than the slots; the same seal again too.
	more := carry(g, "seidou", 0)
	more.Seals = []string{"錆"}
	put(more) // A shield: kept apart.
	sword := carry(g, "bokutou", 0)
	sword.Seals = []string{"会", "攻", "反"}
	put(sword)
	if !slices.Equal(base.Seals, []string{"会", "会", "必", "会"}) || len(p.Contents) != 2 {
		t.Errorf("seals %v, contents %d", base.Seals, len(p.Contents))
	}
	if g.describe(base) != "刀+3【会会必会】" {
		t.Errorf("label %q", g.describe(base))
	}
	// Four items went in, two merged: the pot is full.
	if n := p.Charges - len(p.Contents); n != 0 {
		t.Errorf("room for %d more, want 0", n)
	}
	command(t, g, p, commandPutIn)
	if g.Prompt != nil || !strings.Contains(g.Message, "いっぱいだ") {
		t.Errorf("a full pot: prompt %+v, message %q", g.Prompt, g.Message)
	}

	// Nothing comes out of it, nor is used in it: not offered, once the
	// pot is known.
	command(t, g, p, commandLook)
	chooseLabel(t, g, g.Entry(base))
	if !slices.Equal(g.Prompt.Choices, []string{commandInfo}) {
		t.Fatalf("known: choices %q", g.Prompt.Choices)
	}
	delete(g.identified, p.Def.ID)
	command(t, g, p, commandLook)
	chooseLabel(t, g, g.Entry(base))
	if !slices.Equal(g.Prompt.Choices, []string{commandTakeOut, commandInfo}) {
		t.Fatalf("choices %q", g.Prompt.Choices)
	}
	chooseLabel(t, g, commandTakeOut)
	if g.Prompt != nil || !strings.Contains(g.Message, "からは出せない。") {
		t.Errorf("message %q", g.Message)
	}
}

// TestMixedSynthesis: a material gives a weapon its seal for weapons and
// a shield its seal for shields (one glyph, two effects), by mixed
// synthesis; a pot of synthesis merges items of a kind only, so a
// material stays in it as it is.
func TestMixedSynthesis(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "gousei", 3)
	sword := carry(g, "katana", 0)
	grass := carry(g, "chikarakusa", 0)
	for _, it := range []*Item{sword, grass} {
		command(t, g, p, commandPutIn)
		chooseLabel(t, g, g.Entry(it))
	}
	if len(p.Contents) != 2 || len(sword.Seals) != 0 {
		t.Fatalf("pot: contents %d, seals %v", len(p.Contents), sword.Seals)
	}

	if !g.merge(sword, carry(g, "chikarakusa", 0), true) || !slices.Equal(sword.Seals, []string{"力"}) {
		t.Fatalf("seals %v", sword.Seals)
	}
	if !strings.Contains(g.Message, "刀とちからの草が合成された！") {
		t.Errorf("message %q", g.Message)
	}
	shield := carry(g, "tetsutate", 0)
	if !g.merge(shield, carry(g, "chikarakusa", 0), true) || !slices.Equal(shield.Seals, []string{"力"}) {
		t.Fatalf("seals %v", shield.Seals)
	}
	if g.merge(shield, carry(g, "yakusou", 0), true) {
		t.Error("merged a grass of no seal")
	}

	// The two sides: attack on the weapon, a counter on the shield.
	g.Inventory = nil
	sword.Equipped, shield.Equipped = true, true
	g.Inventory = append(g.Inventory, sword, shield)
	if n := g.sealStrength(SealAttack); n != 2 {
		t.Errorf("attack %d", n)
	}
	if n := g.sealStrength(SealCounter); n != 15 {
		t.Errorf("counter %d", n)
	}
	if n := g.sealStrength(SealDefense); n != 0 {
		t.Errorf("defense %d", n)
	}
	info := strings.Join(g.info(carry(g, "chikarakusa", 0)), "\n")
	for _, want := range []string{"武器に異種合成すると【力】力の印：攻撃力 +2。", "盾に異種合成すると【力】力の印：受けたダメージの 15% を相手に返す"} {
		if !strings.Contains(info, want) {
			t.Errorf("info %q, want %q", info, want)
		}
	}
}

func TestMendBracelet(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "gousei", 3)
	b := carry(g, "kehai", 0)
	b.Cracks = 2
	command(t, g, p, commandPutIn)
	chooseLabel(t, g, g.Entry(b))
	other := carry(g, "kehai", 0)
	command(t, g, p, commandPutIn)
	chooseLabel(t, g, g.Entry(other))
	if b.Cracks != 0 || len(p.Contents) != 1 || !strings.Contains(g.Message, "ひびが直った") {
		t.Errorf("cracks %d, contents %d, message %q", b.Cracks, len(p.Contents), g.Message)
	}
	if n := p.Charges - len(p.Contents); n != 1 {
		t.Errorf("room for %d more, want 1 (two of 3 taken)", n)
	}
}

func TestSmashPot(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Facing = "right"
	p := pot(g, "hozon", 3)
	p.Contents = []*Item{{Def: g.Dungeon.Item("yakusou"), Glyph: "草"}, {Def: g.Dungeon.Item("onigiri"), Glyph: "食"}}
	command(t, g, p, commandThrow)
	if len(g.Items) != 2 || !strings.Contains(g.Message, "保存の壺は割れた。") {
		t.Errorf("items %v, message %q", g.Items, g.Message)
	}
	for _, it := range g.Items {
		if it.Def.Category == CategoryPot || it.Pos.X <= r.X {
			t.Errorf("%s at %v", it.Def.ID, it.Pos)
		}
	}
}

func TestSeals(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.HP, g.MaxHP = 9999, 9999
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.SpawnTurns = 1 << 30 })
	// Born with 必中 and サビよけ: in full.
	sword := carry(g, "hicchuu", 0)
	shield := carry(g, "kintate", 0)
	sword.Equipped, shield.Equipped = true, true
	attack, defense := g.Attack(), g.Defense()
	sword.Seals = []string{"攻", "会"}
	shield.Seals = []string{"防", "反"}
	// As seals, 攻 and 防 add 2, not 3.
	if g.Attack() != attack+2 || g.Defense() != defense+2 {
		t.Errorf("attack %d, defense %d", g.Attack(), g.Defense())
	}

	// 必中 and 会心: every attack hits, some twice as hard.
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerHitRate = 0 })
	g.Facing = "right"
	m := place(g, kind("nezumi4"), Point{r.X + 1, r.Y})
	m.HP, m.MaxHP = 99999, 99999
	crit, counter := 0, 0
	for range 100 {
		hp := m.HP
		if err := g.Do("attack", nil); err != nil {
			t.Fatal(err)
		}
		if m.HP == hp && !strings.Contains(g.Message, "反撃") {
			t.Fatalf("missed: %q", g.Message)
		}
		if strings.Contains(g.Message, "会心の一撃！") {
			crit++
		}
		if strings.Contains(g.Message, "反撃した！") {
			counter++
		}
	}
	if crit == 0 || crit == 100 || counter == 0 {
		t.Errorf("%d critical hits, %d counters", crit, counter)
	}

	// サビよけ.
	g.Monsters = nil
	// (Never idle: the seal is what keeps the rust off.)
	ownIdle(trap(g, "sabi", Point{r.X + 1, r.Y}), 0)
	move(t, g, "right")
	if sword.Upgrade != 0 || !strings.Contains(g.Message, "サビよけの印で守られた。") {
		t.Errorf("upgrade %d, message %q", sword.Upgrade, g.Message)
	}

	// 節食, born with it: half as hungry.
	shield.Equipped = false
	carry(g, "kawa", 0).Equipped = true
	g.Fullness, g.hunger = 50, 0
	wait(t, g, g.Dungeon.Rules.HungerTurns*10)
	if g.Fullness != 45 {
		t.Errorf("fullness %d", g.Fullness)
	}
}

// TestPutInMany: several items chosen at once (commas) go in one by one,
// a turn each, until the pot is full.
func TestPutInMany(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "hozon", 2)
	a := carry(g, "yakusou", 0)
	b := carry(g, "otogiri", 0)
	c := carry(g, "onigiri", 0)
	command(t, g, p, commandPutIn)
	if g.Prompt == nil || !g.Prompt.Multi {
		t.Fatalf("prompt %+v: want several choices", g.Prompt)
	}
	idx := func(it *Item) string { return fmt.Sprint(slices.Index(g.Prompt.Choices, g.Entry(it))) }
	turn := g.Turn
	arg := idx(a) + "," + idx(b) + "," + idx(c)
	if err := g.Do("choose", []string{arg}); err != nil {
		t.Fatal(err)
	}
	if len(p.Contents) != 2 || p.Contents[0] != a || p.Contents[1] != b {
		t.Errorf("contents %v", p.Contents)
	}
	if !slices.Contains(g.Inventory, c) || !strings.Contains(g.Message, "いっぱいだ") {
		t.Errorf("the third: inventory %v, message %q", g.Inventory, g.Message)
	}
	if g.Turn != turn+2 {
		t.Errorf("turns %d, want 2", g.Turn-turn)
	}

	// A choice out of range is an error, and nothing goes in.
	q := pot(g, "hozon", 3)
	command(t, g, q, commandPutIn)
	if err := g.Do("choose", []string{"0,99"}); err == nil || len(q.Contents) != 0 {
		t.Errorf("error %v, contents %v", err, q.Contents)
	}
}

func TestHealingPot(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "kaifukutsubo", 2)
	g.identified[p.Def.ID], p.Known = true, true
	grass := carry(g, "yakusou", 0)
	g.HP, g.MaxHP = 3, 80
	command(t, g, p, commandPutIn)
	chooseLabel(t, g, g.Entry(grass))
	if g.HP != 80 || p.Charges != 1 || len(p.Contents) != 0 || slices.Contains(g.Inventory, grass) {
		t.Errorf("HP %d, holds %d, contents %v, inventory %v", g.HP, p.Charges, p.Contents, g.Inventory)
	}
	if g.Label(p) != "壺 回復の壺[1]" {
		t.Errorf("label %q", g.Label(p))
	}
	if !strings.Contains(g.Message, "HPが全部回復した。") {
		t.Errorf("message %q", g.Message)
	}
	// Used up, it takes no more.
	p.Charges = 0
	carry(g, "yakusou", 0)
	command(t, g, p, commandPutIn)
	if g.Prompt != nil || !strings.Contains(g.Message, "いっぱいだ") {
		t.Errorf("prompt %v, message %q", g.Prompt, g.Message)
	}
}

// TestPutInMimic: several put in a pot at once, the first of them a mimic:
// it shows itself, and the rest is not put in, the player choosing what to
// do next (Shougo 2026-12-31). So too when an enemy hurts the player.
func TestPutInMimic(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.HP, g.MaxHP = 500, 500
	p := pot(g, "hozon", 3)
	a, b := carry(g, "yakusou", 0), carry(g, "otogiri", 0)
	foot := putAtFoot(g, "ookiionigiri")
	foot.Mimic = kind("bake1")
	put := func(its ...*Item) {
		t.Helper()
		command(t, g, p, commandPutIn)
		var idx []string
		for _, it := range its {
			e := g.Entry(it)
			if it == foot {
				e = g.footEntry(it)
			}
			idx = append(idx, fmt.Sprint(slices.Index(g.Prompt.Choices, e)))
		}
		if err := g.Do("choose", []string{strings.Join(idx, ",")}); err != nil {
			t.Fatal(err)
		}
	}
	turn := g.Turn
	put(foot, a)
	if len(p.Contents) != 0 || !slices.Contains(g.Inventory, a) || len(g.visibleEnemies()) != 1 || g.Turn != turn+1 ||
		!strings.Contains(g.Message, "残りを入れるのをやめた。") {
		t.Fatalf("contents %v, turn %d -> %d, %q", p.Contents, turn, g.Turn, g.Message)
	}

	// An enemy in sight already that does nothing does not stop it; one
	// that hurts does.
	m := g.visibleEnemies()[0]
	m.Asleep = 100
	put(a, b)
	if len(p.Contents) != 2 {
		t.Errorf("an enemy asleep: %v, %q", p.Contents, g.Message)
	}
	g.Monsters = nil
	p.Contents = nil
	g.Inventory = append(g.Inventory, a, b)
	o := place(g, kind("oni1"), Point{r.X + 1, r.Y})
	o.Pos = g.Player.Add(Point{1, 0})
	for range 20 {
		// (It may miss.)
		p.Contents = nil
		for _, it := range []*Item{a, b} {
			if !slices.Contains(g.Inventory, it) {
				g.Inventory = append(g.Inventory, it)
			}
		}
		if put(a, b); len(p.Contents) == 1 {
			return
		}
	}
	t.Error("hurt, it went on")
}

// TestPutInFromFoot: the item under the player can be put in a pot too,
// last in the list (Shougo 2026-12-06), alone or with others; not one
// stuck there.
func TestPutInFromFoot(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "hozon", 3)
	a := carry(g, "yakusou", 0)
	foot := &Item{Def: g.Dungeon.Item("otogiri"), Glyph: "草", Pos: g.Player}
	g.Items = append(g.Items, foot)
	command(t, g, p, commandPutIn)
	c := g.Prompt.Choices
	if c[len(c)-1] != g.footEntry(foot) {
		t.Fatalf("choices %q", c)
	}
	if err := g.Do("choose", []string{fmt.Sprint(len(c) - 1)}); err != nil {
		t.Fatal(err)
	}
	if len(p.Contents) != 1 || p.Contents[0] != foot || g.foot() != nil {
		t.Errorf("contents %v, foot %v", p.Contents, g.foot())
	}

	foot = &Item{Def: g.Dungeon.Item("otogiri"), Glyph: "草", Pos: g.Player}
	g.Items = append(g.Items, foot)
	command(t, g, p, commandPutIn)
	idx := slices.Index(g.Prompt.Choices, g.Entry(a))
	if err := g.Do("choose", []string{fmt.Sprintf("%d,%d", idx, len(g.Prompt.Choices)-1)}); err != nil {
		t.Fatal(err)
	}
	if len(p.Contents) != 3 || p.Contents[1] != a || p.Contents[2] != foot || g.foot() != nil {
		t.Errorf("several: contents %v", p.Contents)
	}

	q := pot(g, "hozon", 3)
	stuck := &Item{Def: g.Dungeon.Item("otogiri"), Glyph: "草", Pos: g.Player, Stuck: true}
	g.Items = append(g.Items, stuck)
	command(t, g, q, commandPutIn)
	if g.Prompt != nil && slices.Contains(g.Prompt.Choices, g.footEntry(stuck)) {
		t.Errorf("stuck: %q", g.Prompt.Choices)
	}
}

// TestFootPot: a pot under the player can be looked in and put in, as one
// carried (Shougo 2026-12-06).
func TestFootPot(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := &Item{Def: g.Dungeon.Item("hozon"), Glyph: "壺", Pos: g.Player, Charges: 3, Known: true}
	g.Items = append(g.Items, p)
	a := carry(g, "yakusou", 0)
	if err := g.Do("foot", nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(g.Prompt.Choices, commandPutIn) || !slices.Contains(g.Prompt.Choices, commandLook) {
		t.Fatalf("commands %q", g.Prompt.Choices)
	}
	g.Do("choose", []string{fmt.Sprint(slices.Index(g.Prompt.Choices, commandPutIn))})
	if g.Prompt == nil || g.Prompt.kind != promptPutIn {
		t.Fatalf("prompt %+v", g.Prompt)
	}
	g.Do("choose", []string{fmt.Sprint(slices.Index(g.Prompt.Choices, g.Entry(a)))})
	if len(p.Contents) != 1 || p.Contents[0] != a || slices.Contains(g.Inventory, a) {
		t.Fatalf("contents %v", p.Contents)
	}
	g.Do("foot", nil)
	g.Do("choose", []string{fmt.Sprint(slices.Index(g.Prompt.Choices, commandLook))})
	if g.Prompt == nil || g.Prompt.kind != promptPot {
		t.Fatalf("look %+v", g.Prompt)
	}
	g.Do("choose", []string{"0"})
	g.Do("choose", []string{fmt.Sprint(slices.Index(g.Prompt.Choices, commandTakeOut))})
	if len(p.Contents) != 0 || !slices.Contains(g.Inventory, a) {
		t.Errorf("taken out: contents %v", p.Contents)
	}
}

// TestTakeOutKeepOnly: only a pot of keeping gives back what is in it
// (Shougo 2026-12-11): a pot of 強化 put in and taken out again raised an
// item again and again.
func TestTakeOutKeepOnly(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	p := pot(g, "kyoukatsubo", 2)
	g.identified[p.Def.ID] = true
	w := carry(g, "tetsuken", 0)
	command(t, g, p, commandPutIn)
	chooseLabel(t, g, g.Entry(w))
	if w.Upgrade < 1 || len(p.Contents) != 1 {
		t.Fatalf("upgrade %d, contents %d", w.Upgrade, len(p.Contents))
	}
	delete(g.identified, p.Def.ID)
	command(t, g, p, commandLook)
	chooseLabel(t, g, g.Entry(w))
	chooseLabel(t, g, commandTakeOut)
	if len(p.Contents) != 1 || slices.Contains(g.Inventory, w) || !strings.Contains(g.Message, "からは出せない。") {
		t.Errorf("taken out: contents %d, message %q", len(p.Contents), g.Message)
	}
}
