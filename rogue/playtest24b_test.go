package rogue

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// What Claude's second round of playtests of 2026-12-24 found (はじまりの
// 洞窟, やりくり, 物忘れの迷宮).

// labelAt chooses the command c of the item under the player.
func labelAt(t *testing.T, g *Game, c string) {
	t.Helper()
	g.footPrompt(g.foot())
	chooseLabel(t, g, c)
}

// TestEffectTextsAll: every item with an effect tells it, and says when
// it happens once ("飲むと、持っていると、…").
func TestEffectTextsAll(t *testing.T) {
	for _, id := range BuiltinDungeons() {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, def := range d.Items {
			if def.Effect == "" {
				continue
			}
			got := effectText(def)
			if got == "特に効果はない。" {
				t.Errorf("%s %s: no text", id, def.Name)
			}
			for _, twice := range []string{"読むと、読むと", "飲むと、持っていると"} {
				if strings.Contains(got, twice) {
					t.Errorf("%s %s: %q", id, def.Name, got)
				}
			}
		}
	}
}

// TestPriceOfGoodsPutBack: the price of an item of a shop, picked up and
// put back, is remembered.
func TestPriceOfGoodsPutBack(t *testing.T) {
	g, r := roomGame(t, 6, 4)
	g.Shop = &Shop{Room: g.Level.RoomAt(g.Player), Area: r}
	g.Shop.Keepers = []*Monster{place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})}
	g.Shop.Keepers[0].Keeper = true
	if !g.shopOpen() {
		t.Fatal("the shop is closed")
	}
	it := carry(g, "chikara", 0)
	it.ForSale = true
	delete(g.identified, it.Def.ID)
	g.meet()
	if !g.priced[it.Def.ID] {
		t.Error("the price is forgotten")
	}
}

// TestChangedNeverSame: the pot of 変化 never makes the same kind.
func TestChangedNeverSame(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	i := slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool { return d.Effect == EffectChange })
	p := &Item{Def: g.Dungeon.Items[i]}
	food := g.Dungeon.plainOnigiri()
	for range 300 {
		if to := g.changedIn(p, &Item{Def: food}); to.Def == food {
			t.Fatalf("changed into the same: %q", g.Message)
		}
	}
}

// TestNoEXPTold: an enemy that came later and swallowed something is not
// told to drop nothing, and the reason is told once a floor.
func TestNoEXPTold(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	fed := place(g, kind("nezumi1"), Point{r.X + 2, r.Y})
	fed.Spawned = true
	fed.belly = []*Item{{Def: g.Dungeon.Item("yakusou")}}
	g.Message = ""
	g.kill(fed, nil, true, true)
	if strings.Contains(g.Message, "落とし物もない") || !strings.Contains(g.Message, "が落ちた") {
		t.Errorf("fed: %q", g.Message)
	}
	kill := func() string {
		m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
		m.Spawned = true
		g.Message = ""
		g.kill(m, nil, true, true)
		return g.Message
	}
	if got := kill(); strings.Contains(got, "後から湧いた") || !strings.Contains(got, "経験値なし") {
		t.Errorf("again on the floor: %q", got)
	}
	g.Depth++
	if got := kill(); !strings.Contains(got, "後から湧いた敵なので、経験値も落とし物もない。") {
		t.Errorf("on the next floor: %q", got)
	}
}

// TestRelicInfo: a relic tells what it is, and how much stronger once
// known.
func TestRelicInfo(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	it := carry(g, "tetsuken", 0)
	it.Relic, it.RelicBonus = RelicBlue, 6
	if got := strings.Join(g.info(it), "\n"); !strings.Contains(got, "神器 +6、修正値 +0") || !strings.Contains(got, "神器：") {
		t.Errorf("known: %q", got)
	}
	it.Known = false
	got := strings.Join(g.info(it), "\n")
	if !strings.Contains(got, "+5〜+10") || strings.Contains(got, "+6") {
		t.Errorf("not known: %q", got)
	}
}

// TestPotInfoLost: a pot that holds things tells that they may be lost
// when it breaks; one that burns them does not.
func TestPotInfoLost(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	for id, want := range map[string]bool{"hozon": true, "gousei": true, "kaifukutsubo": false} {
		if g.Dungeon.Item(id) == nil {
			t.Fatalf("no %s", id)
		}
		p := pot(g, id, 3)
		g.identified[id] = true
		if got := strings.Contains(strings.Join(g.info(p), "\n"), "空きが足りない分は消える"); got != want {
			t.Errorf("%s: told %v", id, got)
		}
	}
}

// TestSynthesisTellsAttack: a monster of synthesis tells, before it is
// fed, that its attack rises.
func TestSynthesisTellsAttack(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	i := slices.IndexFunc(g.Dungeon.Monsters, func(d *MonsterDef) bool {
		return slices.ContainsFunc(d.Abilities, func(a Ability) bool { return a.Name == AbilitySynthesis })
	})
	m := place(g, g.Dungeon.Monsters[i], Point{r.X + 2, r.Y})
	if got := strings.Join(g.monsterLines(m), "\n"); !strings.Contains(got, "1個飲むごとに攻撃が25%上がる") {
		t.Errorf("%q", got)
	}
}

// TestChosenWhy: a scroll that did nothing to the item chosen tells what
// it works on.
func TestChosenWhy(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	sword := carry(g, "tetsuken", 0)
	sword.Equipped = true
	grass := carry(g, "yakusou", 0)
	for _, x := range []struct {
		scroll, want string
		it           *Item
	}{{"onigirimaki", "装備中の物は、おにぎりにできない。", sword}, {"chi", "盾にしか効かない。", grass}} {
		if g.Dungeon.Item(x.scroll) == nil {
			t.Fatalf("no %s", x.scroll)
		}
		delete(g.identified, x.scroll)
		command(t, g, carry(g, x.scroll, 0), commandRead)
		choose(t, g, x.it)
		if !strings.Contains(g.Message, x.want) {
			t.Errorf("%s: %q", x.scroll, g.Message)
		}
	}
}

// TestGlanceUnhurt: no blows to no HP are told while the player takes no
// damage; the states of an enemy, and a charge as a knight, are.
func TestGlanceUnhurt(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	m := place(g, kind("oni1"), Point{r.X + 2, r.Y})
	g.Unhurt = 5
	if got := g.monsterGlance(m); strings.Contains(got, "受 0（") || !strings.Contains(got, "受 0") {
		t.Errorf("unhurt: %q", got)
	}
	if got := g.damageText(m); strings.Contains(got, "尽きるまで") {
		t.Errorf("unhurt, looked at: %q", got)
	}
	g.Unhurt = 0
	m.Whiff = 4
	if got := g.monsterGlance(m); !strings.Contains(got, "空振り(4)") {
		t.Errorf("whiffing: %q", got)
	}
	d := *m.Def
	d.Abilities = []Ability{{Name: AbilityKnight, Values: []int{7}}}
	m.Def = &d
	if got := g.monsterGlance(m); !strings.Contains(got, "特殊") {
		t.Errorf("knight: %q", got)
	}
}

// TestSuppliesTold: the floors of a course that changes the items tell
// it, and that what is left goes; the arrows of a kind given twice are
// one; a bracelet that goes with the floor is not told to crack.
func TestSuppliesTold(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "s", "コース\tやりくり\n突破\t3\n支給\t毎階\t床\t30\t種類=矢\n")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d.WithCourse(c), "told")
	if !strings.Contains(g.Message, "次の階に着くと消える") {
		t.Errorf("1F: %q", g.Message)
	}
	kinds := map[*ItemDef]int{}
	for _, it := range g.Inventory {
		kinds[it.Def]++
		if kinds[it.Def] > 1 {
			t.Errorf("%s in %d slots", it.Def.Name, kinds[it.Def])
		}
	}
	if len(kinds) == 0 {
		t.Fatal("nothing given")
	}
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.Wear = 1000 })
	b := carry(g, "chikara", 0)
	b.used = true
	takeStairs(t, g)
	if !strings.Contains(g.Message, "入れ替わった") || strings.Contains(g.Message, "ひび") {
		t.Errorf("2F: %q", g.Message)
	}
}

// takeStairs leaves the floor by the stairs.
func takeStairs(t *testing.T, g *Game) {
	t.Helper()
	g.Player, g.Message = g.Stairs, ""
	if err := g.Do("stairs", nil); err != nil {
		t.Fatal(err)
	}
}

// TestFootUseMet: a scroll read where it lies keeps its fake name in the
// catalog.
func TestFootUseMet(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	it := item(g, "akari", g.Player)
	delete(g.identified, "akari")
	g.useItem(it)
	g.showCatalog()
	want := it.Def.Name + " ← " + g.fakeNames["akari"]
	if !strings.Contains(strings.Join(g.Prompt.Choices, "\n"), want) {
		t.Errorf("no %q", want)
	}
}

// TestNameAnywhere: a kind is named from the item under the player, and
// from one in a pot.
func TestNameAnywhere(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	it := item(g, "akari", g.Player)
	delete(g.identified, "akari")
	labelAt(t, g, commandName)
	if g.Prompt == nil || !g.Prompt.Input {
		t.Fatal("no name asked for the item under the player")
	}
	g.nameKind("灯")
	if !strings.Contains(g.Name(it), "灯") {
		t.Errorf("name %q", g.Name(it))
	}
	p := pot(g, "hozon", 3)
	p.Contents = []*Item{{Def: it.Def}}
	command(t, g, p, commandLook)
	chooseLabel(t, g, g.Prompt.Choices[0])
	chooseLabel(t, g, commandName)
	if g.Prompt == nil || !g.Prompt.Input {
		t.Error("no name asked in the pot")
	}
}

// TestForgetTellsFake: forgetting a kind tells the fake name it goes by.
func TestForgetTellsFake(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	def := g.Dungeon.Item("akari")
	g.identified["akari"] = true
	g.Message = ""
	g.forgetKind(def)
	if !strings.Contains(g.Message, g.fakeNames["akari"]) {
		t.Errorf("%q", g.Message)
	}
}

// TestTakeOutTellsPot: a pot not known gives back an item: it is one of
// 保存.
func TestTakeOutTellsPot(t *testing.T) {
	for _, c := range []string{commandTakeOut, commandDrink, commandThrow} {
		g, _ := roomGame(t, 4, 3)
		p := pot(g, "hozon", 3)
		delete(g.identified, "hozon")
		p.Contents = []*Item{{Def: g.Dungeon.Item("yakusou")}}
		command(t, g, p, commandLook)
		chooseLabel(t, g, g.Prompt.Choices[0])
		chooseLabel(t, g, c)
		if !g.identified["hozon"] {
			t.Errorf("%s: not known: %q", c, g.Message)
		}
	}
}

// TestStateAgainTold: a state brought again, which is not prolonged, is
// told so: to the player and of a monster, by a bolt and a trap.
func TestStateAgainTold(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	m := place(g, kind("oni1"), Point{r.X + 2, r.Y})
	for _, e := range []MagicEffect{MagicConfuse, MagicSlow, MagicSleep, MagicSeal, MagicBlind, MagicBind, MagicUnhurt, MagicWhiff} {
		tell := func(f func()) string {
			g.Message = ""
			f()
			return g.Message
		}
		on := func() { g.magicOn(m, e, Point{1, 0}, nil) }
		if first, again := tell(on), tell(on); first == again || !strings.Contains(again, "すでに") || strings.Contains(first, "すでに") {
			t.Errorf("%s: %q, then %q", e, first, again)
		}
		me := func() { g.slept = false; g.afflict(e) }
		if first, again := tell(me), tell(me); first == again || !strings.Contains(again, "すでに") || strings.Contains(first, "すでに") {
			t.Errorf("%s, the player: %q, then %q", e, first, again)
		}
	}
	// By its own doing it is prolonged: told as new.
	g.Confused = 1
	g.Message = ""
	g.afflictAs(MagicConfuse, true)
	if strings.Contains(g.Message, "すでに") || g.Confused != confuseTurns {
		t.Errorf("drunk again: %d, %q", g.Confused, g.Message)
	}
}

// TestGlanceCritical: the most of a critical blow of an enemy is told in
// the list, beside its plain blow.
func TestGlanceCritical(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	m := place(g, kind("oni1"), Point{r.X + 2, r.Y})
	d := *m.Def
	d.Abilities = []Ability{{Name: AbilityCritical, Values: []int{33, 250}}}
	m.Def = &d
	_, hi := g.hitRange(m)
	if got, want := g.monsterGlance(m), fmt.Sprintf("＋痛恨 %d", hi*250/100); !strings.Contains(got, want) || strings.Contains(got, "特殊") {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestHolderGone: the player is not told held once the monster that held
// it is gone, and another may hold it then.
func TestHolderGone(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	m := place(g, kind("oni1"), Point{r.X + 1, r.Y})
	g.Stuck, g.heldBy = 3, m
	held := func() bool {
		return strings.Contains(g.Status(), "捕まっている")
	}
	if !held() {
		t.Fatal("not told held")
	}
	g.kill(m, nil, true, true)
	if held() {
		t.Error("still told held")
	}
	d := *kind("oni1")
	d.Abilities = []Ability{{Name: AbilityHold, Values: []int{100, 3, 0}}}
	o := place(g, &d, Point{r.X + 1, r.Y})
	if g.holdBy(o); g.heldBy != o {
		t.Error("another does not hold it")
	}
}

// TestSameBraceletTold: two bracelets of a kind tell that they do not add
// up.
func TestSameBraceletTold(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	b := carry(g, "chikara", 0)
	g.identified["chikara"] = true
	told := func() bool { return strings.Contains(strings.Join(g.info(b), "\n"), "効果は 1 つぶん") }
	if told() {
		t.Error("told of one")
	}
	carry(g, "chikara", 0)
	if !told() {
		t.Error("not told of two")
	}
}

// TestTextEnvTravelKeeper: travel changes places with a shopkeeper on its
// way back to its place.
func TestTextEnvTravelKeeper(t *testing.T) {
	e, y := textCorridor(t, 5)
	g := e.Game
	g.Player = Point{6, y}
	k := place(g, kind("nezumi1"), Point{7, y})
	k.Keeper, k.home = true, Point{3, y}
	if !g.keeperGoesBy(k) {
		t.Fatal("it does not go by")
	}
	r := e.Act([]TextAction{{Action: "travel", Args: []string{fmt.Sprintf("12,%d", y)}}})
	if strings.Contains(r.Stopped, "no known way") {
		t.Errorf("%+v", r)
	}
}

// TestBlessedRevival: a blessed grass of 復活 is kept once, its blessing
// gone, as any grass used.
func TestBlessedRevival(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	grass := carry(g, "fukkatsu", 0)
	grass.Blessed = true
	for i, left := range []bool{true, false} {
		g.HP = 0
		if !g.revived() || g.HP != g.MaxHP {
			t.Fatalf("fall %d: not brought back", i+1)
		}
		if slices.Contains(g.Inventory, grass) != left || grass.Blessed {
			t.Errorf("fall %d: %q", i+1, g.Message)
		}
	}
	if g.revived() {
		t.Error("brought back a third time")
	}
}

// TestSureHitTold: the chance to hit told counts the seal of 必中.
func TestSureHitTold(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	m := place(g, kind("oni1"), Point{r.X + 2, r.Y})
	sword := carry(g, "tetsuken", 0)
	sword.Equipped = true
	plain := g.damageText(m)
	i := slices.IndexFunc(g.Dungeon.Seals, func(s *SealDef) bool { return s.Effect == SealSure && s.AsSeal > 0 })
	s := g.Dungeon.Seals[i]
	sword.Seals = []string{s.Glyph}
	rate := g.Dungeon.Rules.PlayerHitRate
	want := fmt.Sprintf("命中 %d%%  受ける", int(math.Round(float64(rate)+float64(100-rate)*float64(s.AsSeal)/100)))
	if got := g.damageText(m); got == plain || !strings.Contains(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestWakeOrder: the player is told awake before the sleep it withstands.
func TestWakeOrder(t *testing.T) {
	sleeper := func(g *Game, r Room) {
		m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
		def := *m.Def
		def.Abilities = []Ability{{Name: AbilityAfflict, Values: []int{100, 0, afflictSleep, 3}}}
		m.Def = &def
		g.HP, g.MaxHP = 9999, 9999
	}
	check := func(name, msg string) {
		woke, kept := strings.Index(msg, "目が覚めた。"), strings.Index(msg, "続けては眠らなかった。")
		if woke < 0 || kept < woke || strings.Count(msg, "目が覚めた。") != 1 {
			t.Errorf("%s: %q", name, msg)
		}
	}
	g, r := roomGame(t, 6, 3)
	sleeper(g, r)
	wait(t, g, 1)
	check("a monster", g.Message)
	g, r = roomGame(t, 6, 3)
	sleeper(g, r)
	g.Message = ""
	g.stepOn(&Trap{Def: &TrapDef{Name: "睡眠", Effect: TrapSleep, Strength: 4}, Pos: g.Player})
	check("the trap", g.Message)
}

// TestDebtWarnedAgain: in a maze, the player owing is warned again at the
// way out, once it went back inside the shop.
func TestDebtWarnedAgain(t *testing.T) {
	g, r := roomGame(t, 6, 4)
	g.Level.Maze = true
	g.Shop = &Shop{Room: g.Level.RoomAt(g.Player), Area: Room{X: r.X, Y: r.Y, W: 3, H: 3}}
	k := place(g, kind("nezumi1"), Point{r.X, r.Y + 2})
	k.Keeper = true
	g.Shop.Keepers = []*Monster{k}
	carry(g, "chikara", 0).ForSale = true
	g.Player = Point{r.X + 2, r.Y}
	out, in := Point{r.X + 3, r.Y}, Point{r.X + 1, r.Y}
	if !g.warnsDebt(out) {
		t.Fatal("not warned")
	}
	if g.warnsDebt(out) {
		t.Error("the next step is held back too")
	}
	g.Shop.warned = true
	g.warnsDebt(in)
	if !g.warnsDebt(out) {
		t.Error("not warned again, back from inside")
	}
}

// TestTextEnvTravelHidden: travel does not tell of a monster the player
// does not see, but walks into it.
func TestTextEnvTravelHidden(t *testing.T) {
	e, y := textCorridor(t, 5)
	g := e.Game
	m := place(g, kind("nezumi1"), Point{g.Player.X + 1, y})
	m.Invisible = true
	r := e.Act([]TextAction{{Action: "travel", Args: []string{"12,5"}}})
	if strings.Contains(r.Stopped, "no known way") {
		t.Errorf("%+v", r)
	}
}
