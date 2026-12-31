package rogue

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// What the audit of the whole code of 2026-12-24 found.

// TestDashConfusedInSnare: a dash of a confused player does not take it out
// of a snare.
func TestDashConfusedInSnare(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X + 2, r.Y + 1}
	g.Stuck, g.Confused = 5, 5
	from := g.Player
	if err := g.Do("dash", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.Player != from {
		t.Errorf("out of the snare: %q", g.Message)
	}
}

// TestSnareStaysBehind: warped or pulled out of a snare, the player is free;
// moved next to what holds it, it is not.
func TestSnareStaysBehind(t *testing.T) {
	g, r := trapGame(t)
	g.Stuck = 5
	g.shove(Point{r.X + 3, r.Y})
	if g.Stuck != 0 {
		t.Error("in the snare after a shove")
	}
	g.Stuck = 5
	g.warp()
	if g.Stuck != 0 {
		t.Error("in the snare after a warp")
	}
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	g.Stuck, g.heldBy = 5, m
	g.shove(Point{r.X + 1, r.Y})
	if g.Stuck != 5 {
		t.Error("let go of, next to what holds it")
	}
	g.shove(Point{r.X + 4, r.Y})
	if g.Stuck != 0 || g.heldBy != nil {
		t.Error("held from afar")
	}
	// Onto another snare: caught by it.
	trap(g, "torabasami", Point{r.X + 2, r.Y})
	g.Stuck = 1
	g.shove(Point{r.X + 2, r.Y})
	if g.Stuck <= 1 {
		t.Errorf("not caught: %d, %q", g.Stuck, g.Message)
	}
}

// TestSwapAllyOffLand: the player on the water does not change places with an
// ally that cannot stand there.
func TestSwapAllyOffLand(t *testing.T) {
	g, r := waterGame(t)
	wear(g, "mizugumo")
	water, land := Point{r.X + 3, r.Y + 1}, Point{r.X + 4, r.Y + 1}
	g.Player = water
	a := place(g, kind("nezumi1"), land)
	a.Ally = true
	if g.step(Directions["right"], false) || g.Player != water || a.Pos != land {
		t.Errorf("the ally at %v, the player at %v", a.Pos, g.Player)
	}
	g.Player = Point{r.X + 5, r.Y + 1}
	if !g.step(Directions["left"], false) || a.Pos != (Point{r.X + 5, r.Y + 1}) {
		t.Error("no change of places on land")
	}
}

// TestPulledIntoWater: a monster pulled onto the water that does not swim is
// washed away, as one blown there.
func TestPulledIntoWater(t *testing.T) {
	g, r := waterGame(t)
	m := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1})
	g.magicOn(m, MagicPull, Directions["right"], nil)
	if g.Level.At(m.Pos) == TileWater {
		t.Errorf("in the water: %q", g.Message)
	}
}

// TestPulledIntoPit: pulled over a pit to the next floor, the player is not
// hit by the one that pulled, left behind.
func TestPulledIntoPit(t *testing.T) {
	for i := range 300 {
		g, r := trapGame(t)
		g.Seed = "pit" + itoa(i)
		g.HP, g.MaxHP = 5000, 5000
		g.Player = Point{r.X + 3, r.Y}
		m := place(g, kind("nezumi1"), Point{r.X, r.Y})
		m.Attack = 1000
		trap(g, "otoshiana", Point{r.X + 1, r.Y})
		if !g.pull(m, Ability{Values: []int{9, 100, 1}}) || g.Depth != 2 {
			t.Fatalf("not pulled: %dF %q", g.Depth, g.Message)
		}
		if g.HP < 4900 {
			t.Fatalf("hit from the floor above: %d HP, %q", g.HP, g.Message)
		}
	}
}

// TestSealedDoesNotExplode: sealed once about to explode, it does not.
func TestSealedDoesNotExplode(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 100, 100
	m := place(g, kind("bakudan1"), Point{r.X + 1, r.Y})
	g.hurt(m, m.HP-1)
	g.magicOn(m, MagicSeal, Point{}, nil)
	g.act(m)
	if !slices.Contains(g.Monsters, m) || g.HP < 50 {
		t.Errorf("exploded: HP %d, %q", g.HP, g.Message)
	}
}

// TestWardsOfTrapAndRot: the bracelet of 睡眠よけ keeps from the trap of
// sleep, and that of 混乱よけ from what a rotten onigiri brings.
func TestWardsOfTrapAndRot(t *testing.T) {
	g, r := trapGame(t)
	wear(g, "suiminyoke")
	turn := g.Turn
	g.stepOn(trap(g, "suimin", Point{r.X, r.Y}))
	if g.Turn != turn || !strings.Contains(g.Message, "睡眠よけの腕輪") {
		t.Errorf("asleep %d turns: %q", g.Turn-turn, g.Message)
	}
	g, _ = trapGame(t)
	wear(g, "konranyoke")
	for range 30 {
		g.eatRotten(1)
		if g.Confused > 0 {
			t.Fatalf("confused: %q", g.Message)
		}
	}
}

// TestGrilledStaysForSale: an onigiri of a shop not paid for, grilled by a
// blast, is owed still.
func TestGrilledStaysForSale(t *testing.T) {
	g := shopGame(t, "yorozu")
	it := carry(g, "onigiri", 0)
	it.ForSale = true
	g.grillCarried()
	if !it.ForSale || g.debt() == 0 {
		t.Errorf("%s free", g.Name(it))
	}
}

// TestSwappedSanctuarySticks: a scroll of 聖域 put down in exchange for what
// lies there sticks, as one put down.
func TestSwappedSanctuarySticks(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	item(g, "yakusou", g.Player)
	it := carry(g, "seiiki", 0)
	if !g.swap(it) || !it.Stuck {
		t.Errorf("stuck %v, %q", it.Stuck, g.Message)
	}
}

// TestBlessedBlankStays: a blessed scroll of 白紙 written and read stays, as
// the scroll written, not blessed any more.
func TestBlessedBlankStays(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	it := carry(g, "hakushi", 0)
	it.Blessed = true
	g.askBlank(it)
	name := ""
	for _, d := range g.Dungeon.Items {
		if d.Effect == EffectLight {
			name = d.Name
		}
	}
	if err := g.Do("name", []string{name}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(g.Inventory, it) || it.Def.Name != name || it.Blessed {
		t.Errorf("carried %v: %q", g.Inventory, g.Message)
	}
	if g.askBlank(carry(g, "hakushi", 0)); g.Prompt == nil {
		t.Fatal("no prompt")
	}
	if err := g.Do("name", []string{name}); err != nil {
		t.Fatal(err)
	}
	if n := len(g.Inventory); n != 1 {
		t.Errorf("%d carried after one not blessed", n)
	}
}

// TestBlastBraceletSpares: the bracelet of 爆発 does not halve the HP of who takes
// no damage, and what a 混ぜ虫 merged falls when it is blown away.
func TestBlastBraceletSpares(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X + 1, r.Y + 1}
	b := wear(g, "bakuhatsu")
	def := *b.Def
	def.Strength = 100
	b.Def = &def
	m := place(g, kind("gou1"), Point{r.X + 2, r.Y + 1})
	fed := &Item{Def: g.Dungeon.Item("katana"), Glyph: "剣"}
	m.belly = []*Item{fed}
	g.Unhurt = 5
	if !g.blast() || g.HP != 100 {
		t.Errorf("HP %d with 無敵", g.HP)
	}
	// (What falls near is not burned by the blast that made it fall.)
	if !slices.Contains(g.Items, fed) {
		t.Errorf("what it merged is gone: %q", g.Message)
	}
}

// TestUnhurtLosesNoHP: 無敵 keeps the HP from the bolts that drain and
// halve it.
func TestUnhurtLosesNoHP(t *testing.T) {
	for _, e := range []MagicEffect{MagicDrain, MagicHalf, MagicQuarter} {
		g, r := trapGame(t)
		g.HP = 50
		m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y})
		m.HP, m.MaxHP, m.Unhurt = 20, 40, 5
		g.magicOn(m, e, Directions["right"], nil)
		if m.HP != 20 || g.HP != 50 {
			t.Errorf("%s: monster %d of 20, player %d of 50", e, m.HP, g.HP)
		}
		g.Unhurt = 5
		g.magicOnPlayer(e, Directions["left"], m)
		if m.HP != 20 || g.HP != 50 {
			t.Errorf("%s on the player: monster %d of 20, player %d of 50", e, m.HP, g.HP)
		}
	}
}

// TestMineLeavesHP: a mine leaves 1 HP at least, under 攻めの香 too (all the
// damage twice), and hurts no monster under 耐炎耐爆.
func TestMineLeavesHP(t *testing.T) {
	g, r := trapGame(t)
	burn := func(e Effect) { g.Incense, g.IncenseTurns = e, 100 }
	burn(EffectIncenseAttack)
	for _, id := range []string{"jirai", "oogatajirai"} {
		g.HP = 100
		g.stepOn(trap(g, id, Point{r.X, r.Y}))
		if g.HP < 1 {
			t.Errorf("%s: %d HP, over %q", id, g.HP, g.Over)
		}
	}
	burn(EffectIncenseFire)
	m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y})
	hp := m.HP
	g.monsterSprings(m, trap(g, "jirai", m.Pos))
	if m.HP != hp {
		t.Errorf("a monster hurt by a mine under 耐炎耐爆: %d of %d", m.HP, hp)
	}
}

// TestThrownStaffKills: what the bolt of a thrown staff or of the player's
// seal kills is the player's (its EXP); what a monster's bolt kills is not.
func TestThrownStaffKills(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X + 1, r.Y}
	g.Facing = "left"
	m := place(g, kind("nezumi4"), Point{r.X, r.Y})
	m.HP = 1
	exp := g.EXP
	g.staffHits(carry(g, "fukitobashi", 0), m)
	if slices.Contains(g.Monsters, m) || g.EXP == exp {
		t.Errorf("EXP %d after %d: %q", g.EXP, exp, g.Message)
	}
	by := place(g, kind("nezumi1"), Point{r.X + 4, r.Y})
	m = place(g, kind("nezumi4"), Point{r.X + 3, r.Y})
	m.HP = 1
	exp, g.HP, by.HP = g.EXP, 50, 1
	g.magicOn(m, MagicDrain, Directions["left"], by)
	if slices.Contains(g.Monsters, m) || g.EXP != exp || g.HP != 50 {
		t.Errorf("a monster's drain: EXP %d after %d, HP %d", g.EXP, exp, g.HP)
	}
}

// TestKeepersPushPlayerAside: the player on the stairs, a shopkeeper coming
// there, steps aside onto a tile with no one on it.
func TestKeepersPushPlayerAside(t *testing.T) {
	g := shopGame(t, "yorozu")
	pickUpGoods(t, g)
	g.Player = g.Stairs
	for _, d := range around {
		if p := g.Player.Add(d); g.Level.At(p).Walkable() && g.MonsterAt(p) == nil {
			place(g, kind("nezumi1"), p)
		}
	}
	g.bigRoom()
	if m := g.MonsterAt(g.Player); m != nil {
		t.Errorf("the player on %s", m.Name)
	}
}

// TestGravityKeepsAll: under 重力の香 no one is warped: not a thief, nor a
// monster on a trap of warp, nor one that blinks.
func TestGravityKeepsAll(t *testing.T) {
	g, r := trapGame(t)
	g.Incense, g.IncenseTurns = EffectIncenseGravity, 100
	m := place(g, kind("nezumi4"), Point{r.X + 4, r.Y})
	g.monsterSprings(m, trap(g, "warp", m.Pos))
	if m.Pos != (Point{r.X + 4, r.Y}) {
		t.Error("a trap warped a monster")
	}
	thief := place(g, kind("touzoku1"), Point{r.X + 1, r.Y})
	g.Gold = 1000
	carry(g, "yakusou", 0)
	if !g.thieve(thief, Ability{Values: []int{100, stealGold, 0, 0}}) || thief.Pos != (Point{r.X + 1, r.Y}) || !thief.Fled {
		t.Errorf("the thief at %v: %q", thief.Pos, g.Message)
	}
}

// TestMenuBotCourse: a bot watched from the menus plays a course of a dungeon
// that has some, as the player does: the only one, or the one chosen.
func TestMenuBotCourse(t *testing.T) {
	for _, c := range []struct {
		id    string
		asked bool
	}{{"gogofar5", false}, {"gogo", true}} {
		m := &menu{opts: MenuOptions{Options: map[string]any{}}}
		d, err := LoadBuiltin(c.id)
		if err != nil {
			t.Fatal(err)
		}
		m.dungeonMenu(menuDungeon{c.id, d, nil})
		r := menuStep(t, m, 5)
		if c.asked {
			if len(r.Prompt.Choices) != len(d.Courses)+1 {
				t.Fatalf("%s: no course asked: %q", c.id, r.Prompt.Choices)
			}
			r = menuStep(t, m, 1)
		}
		if r = menuStep(t, m, 1); r.Call != menuWatchBot || r.Options["course"] != d.Courses[0].ID || r.Options["dungeon"] != c.id {
			t.Errorf("%s: %+v", c.id, r)
		}
	}
}

// TestPickWithoutRows: a floor without traps in the trap table makes no trap
// out of a pillar, a monster house or the scroll of 罠, and a special house
// whose table has nothing for the floor of 敵の階 does not come.
func TestPickWithoutRows(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	d := *g.Dungeon
	g.Dungeon = &d
	d.TrapRows = []FloorRow{{First: 5, Last: 9, ID: "jirai", Weight: 1}}
	d.Rules.HiddenItems, d.Rules.HiddenTraps = 0, 100
	g.Level.Hidden = map[Point]*Hidden{{1, 1}: {Kind: HiddenPillar}}
	g.fillHidden(g.rng)
	g.stockHouse(g.rng, g.Level.RoomAt(g.Player), true)
	g.moreTraps()
	if len(g.Traps) > 0 {
		t.Errorf("%d traps", len(g.Traps))
	}
	d.course = &Course{MonsterFloors: 2, dungeonFloors: 30}
	d.MonsterTables = map[string][]FloorRow{"x": {{First: 1, Last: 3, ID: "nezumi1", Weight: 1}}}
	d.Houses = []HouseDef{{First: 1, Last: 3, Weight: 1, Table: "x"}}
	g.Depth = 1
	if g.specialHouse(g.rng, 100) == nil {
		t.Error("no special house on 1F")
	}
	g.Depth = 2
	if g.specialHouse(g.rng, 100) != nil {
		t.Error("a special house with no monster for the floor")
	}
}

// TestRetryKeepsChallenge: at the end of a run, the same dungeon again is
// with the same challenge and its number, and a problem is tried again.
func TestRetryKeepsChallenge(t *testing.T) {
	d := cave()
	i := slices.IndexFunc(d.Challenges, func(c *Challenge) bool { return c.Ask != "" })
	c, err := d.Challenges[i].WithNumber(77)
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d, "retry")
	if err := g.takeChallenge(c); err != nil {
		t.Fatal(err)
	}
	p := &Plugin{game: g}
	var s Screen
	p.overChoices()[0].set(&s)
	if s.Next != nextRetry || s.Challenge != c.ID || s.ChallengeNumber != 77 {
		t.Errorf("retry with %q, %d", s.Challenge, s.ChallengeNumber)
	}
	p.game = solve(t, "basics/01")
	s = Screen{}
	cs := p.overChoices()
	if cs[0].set(&s); s.Problem != "basics/01" || len(cs) != 3 {
		t.Errorf("a problem again: %+v", s)
	}
}

// TestScreensTranslated: what the screens say around the names is in the
// language of the messages.
func TestScreensTranslated(t *testing.T) {
	saved := Language
	t.Cleanup(func() { Language = saved })
	Language = "en"
	g := shopGame(t, "yorozu")
	g.Player = forSale(g)[0].Pos
	carry(g, "yakusou", 0)
	p := &Plugin{game: g, driver: NewBot(BotCareful, 0)}
	size := Size{100, 30}
	drive := p.driveScreen(size)
	p.driver, p.watching = nil, &watch{bot: NewBot(BotCareful, 0)}
	watched := p.watchScreen(size)
	g.showCatalog()
	texts := []string{last(map[string]any{"lines": []any{drive.Lines[len(drive.Lines)-1]}}), watched.Lines[len(watched.Lines)-1],
		g.itemList().Title, g.Prompt.Choices[0], g.Summary()}
	texts = append(texts, recordLines([]Record{{Dungeon: "cave", Result: "x"}}, nil)...)
	for _, s := range texts {
		for _, w := range []string{"遊んで", "手", "持ち物", "識別", "ターン", "シード", "記録", "ベスト"} {
			if strings.Contains(s, w) {
				t.Errorf("%q in %q", w, s)
			}
		}
	}
	g.Challenge = &Challenge{Rules: []ChallengeRule{{Kind: ChallengeNoSynthesis}}}
	if g.synthesized(); g.OverText() != "broke the challenge (synthesized)" || g.Over != "縛りを破った（合成した）" {
		t.Errorf("over %q, %q", g.OverText(), g.Over)
	}
}

// TestTrapTexts: every kind of trap has its text to look at.
func TestTrapTexts(t *testing.T) {
	for _, e := range trapEffects {
		if trapTexts[e] == "" {
			t.Errorf("no text of %s", e)
		}
	}
}

// TestWarpTellsHouse: warped into a monster house, the player is told so, as
// it is walking in.
func TestWarpTellsHouse(t *testing.T) {
	g, r := trapGame(t)
	for i := range g.Level.Rooms {
		if g.Level.Rooms[i].Contains(Point{r.X, r.Y}) {
			g.House = i
		} else {
			g.Level.Rooms[i].Dummy = true
		}
	}
	g.houseFound = false
	g.warp()
	if !g.houseFound {
		t.Errorf("not told: %q", g.Message)
	}
}

// TestSanctuarySparesUnseen: a monster driven to the player's side by the
// scroll of 聖域 does not find an ally made unseen either.
func TestSanctuarySparesUnseen(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 7, r.Y}
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	a := place(g, kind("nezumi1"), Point{r.X, r.Y})
	a.Ally, a.Invisible = true, true
	if g.actSanctuary(m); strings.Contains(g.Message, a.called()) {
		t.Errorf("struck: %q", g.Message)
	}
}

// TestReachNotIntoRock: 間合い does not strike a monster in the rock, as no
// blow does.
func TestReachNotIntoRock(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	carry(g, "nagayari", 0).Equipped = true
	g.Player = Point{r.X + r.W - 2, r.Y + 1}
	p := Point{r.X + r.W, r.Y + 1}
	g.Level.set(p, TileRock)
	m := place(g, kind("nezumi1"), p)
	if g.reachAhead(Directions["right"]) {
		t.Errorf("struck in the rock: %d HP", m.HP)
	}
	g.Level.set(p, TileCorridor)
	if !g.reachAhead(Directions["right"]) {
		t.Error("not struck on the floor")
	}
}

// TestHastedAsleep: a hasted player that falls asleep sleeps at once, not
// after one more action.
func TestHastedAsleep(t *testing.T) {
	g, _ := trapGame(t)
	g.Hasted = 10
	turn := g.Turn
	g.Asleep = 5
	g.endTurn(false)
	if g.Asleep != 0 || g.Turn < turn+5 {
		t.Errorf("asleep %d, %d turns", g.Asleep, g.Turn-turn)
	}
}

// TestMaxFullnessLostBigStomach: the max fullness sucked, the player with a
// bracelet of 胃拡張 stays as full as it can be.
func TestMaxFullnessLostBigStomach(t *testing.T) {
	g, r := trapGame(t)
	b := wear(g, "ikakuchou")
	g.Fullness = g.fullnessCap()
	m := place(g, kind("gaki3"), Point{r.X, r.Y})
	g.starve(m, Ability{Values: []int{100, 0, 10}})
	if g.Fullness != g.MaxFullness+b.Def.Strength {
		t.Errorf("fullness %d, max %d + %d", g.Fullness, g.MaxFullness, b.Def.Strength)
	}
}

// TestGoodsOutOfShop: goods that fall out of the shop (from a thief
// defeated) or in one robbed are anyone's.
func TestGoodsOutOfShop(t *testing.T) {
	g := shopGame(t, "yorozu")
	var out Point
	for i, r := range g.Level.Rooms {
		if i != g.Shop.Room && !r.Dummy {
			out = Point{r.X, r.Y}
		}
	}
	in := g.Shop.Area
	drop := func(p Point) bool {
		it := g.newItemOf(g.rng, g.Dungeon.Item("yakusou"), p)
		it.ForSale = true
		g.land(it, p)
		return it.ForSale
	}
	if drop(out) {
		t.Error("still for sale out of the shop")
	}
	if !drop(Point{in.X, in.Y}) {
		t.Error("free in the shop")
	}
	g.steal()
	if drop(Point{in.X, in.Y}) {
		t.Error("still for sale in the shop robbed")
	}
}

// TestPoisonedSynthRises: a monster of synthesis poisoned rises from the
// attack it has left.
func TestPoisonedSynthRises(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	m.HP, m.MaxHP = 100, 100
	m.Attack, m.swallowed = 40, 4
	m.rise()
	g.magicOn(m, MagicPoison, Point{}, nil)
	if m.Attack != 40 {
		t.Fatalf("attack %d", m.Attack)
	}
	m.swallowed++
	if m.rise(); m.Attack != 45 {
		t.Errorf("attack %d after another item, want 20 + 125%%", m.Attack)
	}
}

// TestWarpAwayStays: with nowhere to go, the player is not told it was sent
// somewhere.
func TestWarpAwayStays(t *testing.T) {
	g, _ := trapGame(t)
	for y := range g.Level.H {
		for x := range g.Level.W {
			if p := (Point{x, y}); p != g.Player && g.Level.At(p) == TileRoom {
				g.Traps = append(g.Traps, &Trap{Def: g.Dungeon.Trap("suimin"), Pos: p})
			}
		}
	}
	from := g.Player
	if g.warpAway(); g.Player != from || strings.Contains(g.Message, "どこかへ") {
		t.Errorf("at %v from %v: %q", g.Player, from, g.Message)
	}
}

// TestUnseenOverItem: an unseen monster on an item does not take it off what
// the player sees: the map shows the item.
func TestUnseenOverItem(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y}
	p := Point{r.X + 3, r.Y}
	g.Items = append(g.Items, g.newItemOf(g.rng, g.Dungeon.Item("yakusou"), p))
	m := place(g, kind("nezumi1"), p)
	m.Invisible = true
	g.look()
	seen := func() (n int) {
		for _, s := range g.seen() {
			if s.pos == p {
				n++
			}
		}
		return n
	}
	if seen() != 1 {
		t.Error("the item is not seen")
	}
	m.Invisible = false
	if s := g.seen(); seen() != 1 || s[0].monster != m {
		t.Error("the monster hides the item")
	}
}

// TestHurtByTrapGetsAngry: a monster a poison arrow, a mine or a bolt that
// halves its HP leaves low gets angry, as by a blow.
func TestHurtByTrapGetsAngry(t *testing.T) {
	for name, hurt := range map[string]func(*Game, *Monster){
		"poison": func(g *Game, m *Monster) { g.monsterSprings(m, trap(g, "dokuya", m.Pos)) },
		"mine":   func(g *Game, m *Monster) { g.monsterSprings(m, trap(g, "jirai", m.Pos)) },
		"half":   func(g *Game, m *Monster) { g.magicOn(m, MagicHalf, Point{}, nil) },
	} {
		g, r := roomGame(t, 8, 3)
		m := place(g, kind("oni1"), Point{r.X + 1, r.Y})
		m.MaxHP, m.HP = 300, 101
		if hurt(g, m); !m.Enraged {
			t.Errorf("%s: not angry at %d HP: %q", name, m.HP, g.Message)
		}
	}
}

// TestHitRateToldDodge: the chance told of a blow of a monster reckons with
// a shield of 見切り.
func TestHitRateToldDodge(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	_, was := g.damageTexts(m)
	carry(g, "mikiri", 0).Equipped = true
	rate := func(s string) string { return s[strings.LastIndex(s, "命中"):] }
	if _, now := g.damageTexts(m); rate(now) == rate(was) {
		t.Errorf("%q", now)
	}
}

// TestThrowerLeavesMimic: a monster does not throw a mimic hidden as an item.
func TestThrowerLeavesMimic(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	it := g.newItemOf(g.rng, g.Dungeon.Item("yakusou"), m.Pos)
	it.Mimic = kind("bake1")
	g.Items = append(g.Items, it)
	if g.throwAt(m, Ability{Values: []int{9, 100, 1}}) {
		t.Errorf("thrown: %q", g.Message)
	}
}

// TestStartFailedKeepsRun: a state that cannot be read leaves the run being
// played, and a seed of two lines is one in the replay.
func TestStartFailedKeepsRun(t *testing.T) {
	p := New()
	path := filepath.Join(t.TempDir(), "last.replay")
	t.Cleanup(p.stop)
	size := map[string]any{"width": 80, "height": 24}
	request(t, p, "start", map[string]any{"dungeon": "cave", "seed": "a\nb", "replay": path}, size)
	g := p.game
	if rp, err := ReadReplay(path); err != nil || rp.Seed != g.Seed {
		t.Errorf("replay %+v, %v", rp, err)
	}
	if _, err := p.Handlers()["start"](t.Context(), nil, []any{map[string]any{"state": "階\tx"}, size}); err == nil {
		t.Fatal("read")
	}
	if p.game != g || p.rec == nil {
		t.Error("the run is gone")
	}
}

// TestThrownRefreshWeb: 元気草 thrown at a monster takes the web off it too,
// as it does off the player.
func TestThrownRefreshWeb(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	m.Webbed = 5
	grass := g.newItemOf(g.rng, g.Dungeon.Item("genki"), m.Pos)
	grass.Cursed = false
	if g.hitBy(grass, m); m.Webbed != 0 {
		t.Errorf("in the web: %q", g.Message)
	}
}

// TestBotReckonsAfresh: what the bot remembers of a fight one on one, and of
// the worst blow of the floor, goes with the states of both sides.
func TestBotReckonsAfresh(t *testing.T) {
	g, r := trapGame(t)
	g.HP, g.MaxHP = 40, 40
	m := place(g, kind("oni1"), Point{r.X + 1, r.Y})
	ms := []*Monster{m}
	b := NewBot(BotCareful, 1)
	reckon := func(what string, set, unset func()) {
		t.Helper()
		// (At an HP where the state decides.)
		for hp := 1; hp <= 200; hp++ {
			g.HP = hp
			calm := deathChance(g, ms) >= b.risk()
			set()
			changed := deathChance(g, ms) >= b.risk()
			b.dangerous(g, ms)
			if got := NewBot(BotCareful, 1).dangerous(g, ms); got != b.dangerous(g, ms) {
				t.Errorf("%s, HP %d: %v as remembered, %v afresh", what, hp, !got, got)
			}
			unset()
			if got := NewBot(BotCareful, 1).dangerous(g, ms); got != b.dangerous(g, ms) {
				t.Errorf("after %s, HP %d: %v as remembered, %v afresh", what, hp, !got, got)
			}
			if calm != changed {
				return
			}
		}
		t.Errorf("%s changes nothing", what)
	}
	reckon("whiffing", func() { g.Whiff = 15 }, func() { g.Whiff = 0 })
	reckon("powered up", func() { g.PowerUp = 15 }, func() { g.PowerUp = 0 })
	reckon("slowed", func() { m.Slowed = 10 }, func() { m.Slowed = 0 })
	reckon("twice as fast", func() { m.Speed = SpeedDouble }, func() { m.Speed = SpeedNormal })

	g.HP = 40
	worst, scent := b.worstTurn(g), func() { g.Incense, g.IncenseTurns = EffectIncenseAttack, 100 }
	scent()
	if got := b.worstTurn(g); got <= worst {
		t.Errorf("the worst blow %d under 攻め, %d before", got, worst)
	}
	g.IncenseTurns = 0
	b.floorDanger(g)
	g.Whiff = 50
	if got, want := b.floorDanger(g), NewBot(BotCareful, 1).floorDanger(g); got != want {
		t.Errorf("the danger of the floor %v as remembered, %v afresh", got, want)
	}
}

// TestBotNoWarpUnderGravity: under 重力, no warp is an answer of the bot to a
// danger.
func TestBotNoWarpUnderGravity(t *testing.T) {
	g, r := trapGame(t)
	g.HP, g.MaxHP = 8, 40
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("oni1"), Point{r.X, r.Y + 1})
	ms := []*Monster{m}
	fight := fightDeath(g, ms, g.HP, 1)
	b := NewBot(BotCareful, 1)
	g.Traps = append(g.Traps, &Trap{Def: trapOf(t, g, TrapWarp), Pos: Point{r.X + 2, r.Y + 1}, Found: true})
	lost := g.Dungeon.Items[slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool { return d.Effect == EffectLost })]
	warp := g.Dungeon.Items[slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool {
		return d.Category == CategoryGrass && d.Effect == Effect(MagicWarp)
	})]
	if readDeath(g, ms, lost) >= fight || drinkDeath(g, ms, warp) >= fight || len(affected(g, ms, m, MagicWarp)) != 0 || len(b.trapAnswers(g, ms)) == 0 {
		t.Fatal("a warp is no answer with no incense")
	}
	g.Incense, g.IncenseTurns = EffectIncenseGravity, 100
	if n := readDeath(g, ms, lost); n < fight {
		t.Errorf("reading %s: %v, fighting %v", lost.Name, n, fight)
	}
	if n := drinkDeath(g, ms, warp); n < fight {
		t.Errorf("drinking %s: %v, fighting %v", warp.Name, n, fight)
	}
	if len(affected(g, ms, m, MagicWarp)) != 1 {
		t.Error("a bolt of warp takes the enemy away")
	}
	if a := b.trapAnswers(g, ms); len(a) != 0 {
		t.Errorf("a trap of warp answers: %+v", a)
	}
	if a, _ := b.warpOff(g); a != "" {
		t.Errorf("onto the trap of warp: %s", a)
	}
	// (A pit still takes it.)
	g.Depth = 1
	if n := pitDeath(g, ms, m); n >= fight {
		t.Errorf("a pit under it: %v, fighting %v", n, fight)
	}
}

// trapOf is the trap of the dungeon with the effect e.
func trapOf(t *testing.T, g *Game, e TrapEffect) *TrapDef {
	t.Helper()
	for _, d := range g.Dungeon.Traps {
		if d.Effect == e {
			return d
		}
	}
	t.Fatalf("no trap of %s", e)
	return nil
}

// TestBotBreaksPotOffWater: a pot with the gear merged in it is not thrown
// over water, where all would sink.
func TestBotBreaksPotOffWater(t *testing.T) {
	g, r := roomGame(t, 7, 5)
	g.Player, g.Facing = Point{r.X + 2, r.Y + 2}, "right"
	for x := g.Player.X + 1; x < r.X+r.W; x++ {
		for y := r.Y; y < r.Y+r.H; y++ {
			g.Level.set(Point{x, y}, TileWater)
		}
	}
	b := NewBot(BotCareful, 1)
	p := pot(g, "gousei", 3)
	p.Contents = append(p.Contents, g.newItemOf(g.rng, g.Dungeon.Item("katana"), Point{}))
	merged := p.Contents[0]
	for range 8 {
		action, args := b.breakPot(g, p)
		for len(b.plan) > 0 || action != "" {
			if err := g.Do(action, args); err != nil {
				t.Fatal(err)
			}
			if action = ""; len(b.plan) > 0 && g.Prompt != nil {
				action, args = b.Next(g)
			}
		}
		if !slices.Contains(g.Inventory, p) {
			break
		}
	}
	if !slices.Contains(g.Items, merged) {
		t.Errorf("the merged weapon is not on the floor: %q", g.Message)
	}
	g.Player = Point{r.X + r.W - 1, r.Y}
	if a, _ := b.breakPot(g, pot(g, "gousei", 3)); a != "" {
		t.Errorf("a pot broken in the water: %s", a)
	}
}

// TestPitPotOnTrap: a pot of 底抜け broken on a trap says that no pit
// opens; the bot reckons with the traps found only.
func TestPitPotOnTrap(t *testing.T) {
	g, r := trapGame(t)
	g.Depth = 1
	p := Point{r.X + 3, r.Y + 1}
	hidden := &Trap{Def: trapOf(t, g, TrapSleep), Pos: p}
	g.Traps = append(g.Traps, hidden)
	if !pitOpens(g, p) {
		t.Error("the bot knows of the trap not found")
	}
	hidden.Found = true
	if pitOpens(g, p) {
		t.Error("a pit on a trap found")
	}
	g.Message = ""
	g.pitAt(p)
	if g.Message == "" {
		t.Error("nothing told")
	}
}

// TestBotTrustsWards: a bracelet that wards off a state takes the turns
// lost to it out of the reckoning.
func TestBotTrustsWards(t *testing.T) {
	g, r := trapGame(t)
	m := place(g, kind("oni1"), Point{r.X + 1, r.Y})
	def := *m.Def
	def.Abilities = []Ability{{Name: AbilityAfflict, Values: []int{50, 0, afflictSleep, 5}}}
	m.Def = &def
	ms := []*Monster{m}
	if heldShare(g, ms) <= 1 {
		t.Fatal("no turn lost to sleep")
	}
	ward := g.Dungeon.Items[slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool { return d.Effect == EffectNoSleep })]
	carry(g, ward.ID, 0).Equipped = true
	if n := heldShare(g, ms); n != 1 {
		t.Errorf("warded, the fight takes %v times", n)
	}
}

// TestBotRecruitsNoMirror: the staff of 仲間 is not waved at one that sends
// its bolt back or that magic does not touch, nor at one not in sight.
func TestBotRecruitsNoMirror(t *testing.T) {
	g, r := trapGame(t)
	g.Player, g.Facing = Point{r.X + 1, r.Y + 1}, "right"
	staff := carry(g, "nakama", 0)
	staff.Charges = 6
	m := place(g, kind("oni1"), Point{r.X + 3, r.Y + 1})
	b := NewBot(BotCareful, 1)
	if a, _ := b.recruit(g); a == "" {
		t.Fatal("not waved at an oni")
	}
	b.plan = nil
	for _, a := range []Ability{{Name: AbilityReflect, Values: []int{100, reflectAll}}, {Name: AbilityNoMagic}} {
		def := *kind("oni1")
		def.Abilities = []Ability{a}
		m.Def = &def
		if act, _ := b.recruit(g); act != "" {
			t.Errorf("waved at one of %s", a.Name)
		}
		b.plan = nil
	}
	m.Def = kind("oni1")
	g.Blind = 5
	if act, _ := b.recruit(g); act != "" {
		t.Error("waved, blind, at one not seen")
	}
}

// TestBotGoesByStairsSeen: with only a mimic that looks like stairs seen,
// and no way to it known, the bot makes for it, not for the real stairs it
// has not seen; and it does not try to drop an item on it.
func TestBotGoesByStairsSeen(t *testing.T) {
	for _, real := range []int{2, 29} {
		g, _ := trapGame(t)
		l := g.Level
		for y := range l.H {
			for x := range l.W {
				l.set(Point{x, y}, TileRock)
			}
		}
		clear(g.Seen)
		g.Monsters, g.Items, g.Traps = nil, nil, nil
		for x := 5; x <= 25; x++ {
			l.set(Point{x, 8}, TileCorridor)
			if x >= 9 && x <= 21 {
				for y := 7; y <= 9; y++ {
					g.markSeen(Point{x, y})
				}
			}
		}
		g.Player = Point{15, 8}
		l.set(Point{30, 8}, TileRoom)
		g.Stairs = Point{real, 8}
		g.Decoys = []Decoy{{Pos: Point{30, 8}, Def: kind("oni1")}}
		g.markSeen(Point{30, 8})
		b := NewBot(BotReckless, 1)
		if action, args := b.towardStairs(g); action != "move" || !slices.Equal(args, []string{"right"}) {
			t.Errorf("the stairs unseen at x %d: %s %v", real, action, args)
		}

		// Gear with a spare weaker than it: junk.
		g.Player, g.Inventory = Point{30, 8}, nil
		carry(g, "katana", 3).Equipped = true
		for len(g.Inventory) < g.Dungeon.Rules.Capacity {
			carry(g, "bokutou", 0)
		}
		it := g.newItemOf(g.rng, g.Dungeon.Item("yakusou"), Point{21, 8})
		g.Items = append(g.Items, it)
		if action, args := b.tidy(g); action != "" {
			t.Errorf("tidies on the mimic: %s %v", action, args)
		}
	}
}

// TestCatalogOnce: no text has two translations (the last one won: the
// command 拾う of the inventory was "picks it up").
func TestCatalogOnce(t *testing.T) {
	b, err := os.ReadFile("lang/en.txt")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(string(b), "\n") {
		ja, _, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		if seen[ja] {
			t.Errorf("%q is there twice", ja)
		}
		seen[ja] = true
	}
}

// TestTrapLeavesHeld: a monster gone by a pit or turned into an onigiri
// leaves at its feet what it stole and what it swallowed.
func TestTrapLeavesHeld(t *testing.T) {
	for _, e := range []TrapEffect{TrapPit, TrapOnigiri} {
		g, r := trapGame(t)
		g.Player = Point{r.X, r.Y + 1}
		p := Point{r.X + 3, r.Y + 1}
		m := place(g, kind("oni1"), p)
		staff := g.newItemOf(g.rng, g.Dungeon.Item("nakama"), p)
		sword := g.newItemOf(g.rng, g.Dungeon.Item("katana"), p)
		m.stolen, m.belly = []*Item{staff}, []*Item{sword}
		g.monsterSprings(m, &Trap{Def: trapOf(t, g, e), Pos: p})
		if slices.Contains(g.Monsters, m) {
			t.Fatalf("%s: still there", e)
		}
		for _, it := range []*Item{staff, sword} {
			if !slices.Contains(g.Items, it) || chebyshev(it.Pos, p) > 1 {
				t.Errorf("%s: %s is not at its feet", e, it.Def.Name)
			}
		}
		if n := len(m.stolen) + len(m.belly); n != 0 {
			t.Errorf("%s: it still holds %d", e, n)
		}
	}
}

// TestHouseKindByMonsterFloor: in a course of 敵の階, the kinds of special
// monster houses are those of the floor of its monsters.
func TestHouseKindByMonsterFloor(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	d := *g.Dungeon
	g.Dungeon = &d
	d.course = &Course{MonsterFloors: 2, dungeonFloors: 30}
	d.MonsterTables = map[string][]FloorRow{"x": {{First: 1, Last: 30, ID: "nezumi1", Weight: 1}}}
	d.Houses = []HouseDef{{First: 5, Last: 10, Weight: 1, Table: "x"}}
	for _, c := range []struct {
		depth int
		want  bool
	}{{2, false}, {3, true}, {5, true}, {6, false}} {
		g.Depth = c.depth
		if got := g.specialHouse(g.rng, 100) != nil; got != c.want {
			t.Errorf("%dF: a special house %v, want %v", c.depth, got, c.want)
		}
	}
	// 3F has the monsters of 6F, also in a course that starts at 3F.
	d.course.Start = 3
	g.Depth = 3
	if f := g.monsterFloor(); f != 6 {
		t.Errorf("3F has the monsters of %dF, want 6F", f)
	}
}

// TestHasteBegunAnew: slowed or not between the two actions of a haste, the
// next haste begins with an action the monsters wait out.
func TestHasteBegunAnew(t *testing.T) {
	g, _ := roomGame(t, 8, 5)
	acts := func() bool {
		turn := g.Turn
		g.endTurn(false)
		return g.Turn > turn
	}
	g.magicOnPlayer(MagicHaste, Point{1, 0}, nil)
	if acts() {
		t.Fatal("the monsters acted after the first action")
	}
	// Slowed in the second action.
	g.magicOnPlayer(MagicSlow, Point{1, 0}, nil)
	acts()
	for g.Slowed > 0 {
		acts()
	}
	g.magicOnPlayer(MagicHaste, Point{1, 0}, nil)
	if acts() {
		t.Error("the next haste began at its second action")
	}
	if !acts() {
		t.Error("the monsters never act")
	}
}

// TestZowaSparesKeeper: a monster of 同士討ち looks away with a shopkeeper
// not angry behind it, and strikes any other.
func TestZowaSparesKeeper(t *testing.T) {
	for _, angry := range []bool{false, true} {
		g, r := roomGame(t, 8, 5)
		g.Dungeon.Rules.MonsterHitRate = 100
		g.Player = Point{r.X + 1, r.Y + 1}
		m := place(g, kind("oni1"), Point{r.X + 2, r.Y + 1})
		k := place(g, kind("nezumi4"), Point{r.X + 3, r.Y + 1})
		k.Keeper, k.Angry = true, angry
		k.HP, k.MaxHP, k.Defense, m.Attack, m.Zowa = 200, 200, 0, 50, 5
		for range 20 {
			g.actZowa(m)
		}
		if hurt := k.HP < 200; hurt != angry {
			t.Errorf("angry %v: hurt %v", angry, hurt)
		}
	}
}

// TestAntidoteGivesBackAll: a grass of 解毒 thrown gives a monster back the
// attack it had before the poison: corrected by the depth, beyond rank 4,
// enraged after it, fed; and nothing the poison did not take.
func TestAntidoteGivesBackAll(t *testing.T) {
	throw := func(g *Game, m *Monster) { g.hitBy(carry(g, "gedoku", 0), m) }
	for _, c := range []struct {
		name         string
		kind         string
		before       func(m *Monster)
		after        func(m *Monster)
		attack, want int
	}{
		{"plain", "oni1", nil, nil, 20, 20},
		{"stronger than its kind", "oni1", nil, nil, 90, 90},
		{"enraged after", "oni1", nil, func(m *Monster) { m.scaleAttack(150, 100) }, 40, 60},
		{"fed before", "oni1", func(m *Monster) { m.swallowed = 2; m.rise() }, nil, 40, 60},
		{"fed after", "oni1", nil, func(m *Monster) { m.swallowed = 2; m.rise() }, 40, 60},
	} {
		g, r := roomGame(t, 8, 5)
		m := place(g, kind(c.kind), Point{r.X + 3, r.Y + 1})
		m.Attack, m.HP, m.MaxHP = c.attack, 200, 200
		if c.before != nil {
			c.before(m)
		}
		g.magicOn(m, MagicPoison, Point{1, 0}, nil)
		if c.after != nil {
			c.after(m)
		}
		throw(g, m)
		if m.Attack != c.want {
			t.Errorf("%s: attack %d, want %d", c.name, m.Attack, c.want)
		}
	}
	// Weaker by its armor stripped, not by a poison: the grass does nothing.
	g, r := roomGame(t, 8, 5)
	m := place(g, kind("oni1"), Point{r.X + 3, r.Y + 1})
	m.Attack = 3
	throw(g, m)
	if m.Attack != 3 {
		t.Errorf("not poisoned: attack %d", m.Attack)
	}
}

// TestDumpStateDetails: a state file keeps the cracks of a bracelet, the
// items in a pot as they are, a staff with no charge, the walls made and what
// they stand on, the stairs of a mimic, and the numbers of a monster.
func TestDumpStateDetails(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.DebugMode = true
	g.Player = Point{r.X, r.Y}
	mimic := ""
	for _, d := range g.Dungeon.Monsters {
		if _, ok := mimicOf(d); ok {
			mimic = d.ID
			break
		}
	}
	of := func(c Category) *ItemDef {
		for _, d := range g.Dungeon.Items {
			if d.Category == c {
				return d
			}
		}
		t.Fatalf("no item of %s", c)
		return nil
	}
	item := func(d *ItemDef) *Item {
		it := g.newItemOf(g.rng, d, Point{})
		it.Cursed, it.Blessed, it.Upgrade, it.Mimic, it.Relic, it.RelicBonus, it.MoreSlots, it.Seals = false, false, 0, nil, 0, 0, 0, nil
		return it
	}
	ring, staff, pot, sword := item(of(CategoryBracelet)), item(of(CategoryStaff)), item(of(CategoryPot)), item(g.Dungeon.Item("katana"))
	ring.Cracks, staff.Charges = 2, 0
	sword.Upgrade, sword.Seals, sword.Known = 3, []string{"会", "錆"}, true
	inPot := item(of(CategoryStaff))
	inPot.Charges = 7
	pot.Contents, pot.Charges = []*Item{sword, inPot}, 1
	g.Inventory = []*Item{ring, staff, pot}
	g.Decoys = []Decoy{{Pos: Point{r.X + 5, r.Y + 3}, Def: g.Dungeon.Monster(mimic)}}
	floor, water := Point{r.X + 2, r.Y + 2}, Point{r.X + 4, r.Y + 2}
	for _, p := range []Point{floor, water} {
		if p == water {
			g.Level.set(p, TileWater)
		}
		g.Player, g.Facing = p.Sub(Point{1, 0}), "right"
		g.makeWall()
	}
	m := place(g, kind("oni4"), Point{r.X + 6, r.Y + 1})
	m.MaxHP, m.HP, m.Attack, m.Defense, m.Level, m.Gained, m.Over, m.Deep = m.Def.HP+50, 7, 77, 33, 4, 250, 2, 30
	m.Name = overName(m.Def, 2)

	text := g.DumpState()
	h := NewGame(g.Dungeon, "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if again := h.DumpState(); strings.SplitN(again, "\n", 2)[1] != strings.SplitN(text, "\n", 2)[1] {
		t.Errorf("dumped again:\n%s\nfirst:\n%s", again, text)
	}
	hm := h.MonsterAt(m.Pos)
	if hm == nil || hm.HP != 7 || hm.MaxHP != m.MaxHP || hm.Attack != 77 || hm.Defense != 33 || hm.Level != 4 || hm.Gained != 250 || hm.Over != 2 || hm.Deep != 30 || hm.Name != m.Name {
		t.Errorf("monster %+v", hm)
	}
	for _, it := range h.Inventory {
		switch it.Def.Category {
		case CategoryBracelet:
			if it.Cracks != 2 {
				t.Errorf("cracks %d", it.Cracks)
			}
		case CategoryStaff:
			if it.Charges != 0 {
				t.Errorf("charges %d", it.Charges)
			}
		case CategoryPot:
			if len(it.Contents) != 2 || it.Contents[0].Upgrade != 3 || strings.Join(it.Contents[0].Seals, "") != "会錆" || it.Contents[1].Charges != 7 {
				t.Errorf("in the pot: %s", stateItemText(it))
			}
		}
	}
	if h.decoyAt(Point{r.X + 5, r.Y + 3}) < 0 {
		t.Error("no stairs of a mimic")
	}
	for _, p := range []Point{floor, water} {
		if h.Level.At(p) != TileRock || !h.breakWall(p) || h.Level.At(p) != TileRoom || h.wasWater(p) != (p == water) {
			t.Errorf("the wall at %v: %v", p, h.Level.At(p))
		}
	}
}

// TestBrokenChallenges: a line of the user's challenges.txt that cannot be
// read leaves the dungeons and the other challenges, and the menu says why.
func TestBrokenChallenges(t *testing.T) {
	saved := userDungeonDir
	t.Cleanup(func() { userDungeonDir = saved })
	dir := t.TempDir()
	userDungeonDir = filepath.Join(dir, "dungeons")
	os.WriteFile(filepath.Join(dir, "challenges.txt"),
		[]byte("ID\t名前\t縛り\t説明\nbad\tX\t知らない\t-\ngood\tY\t合成なし\t-\n"), 0o644)
	d, err := loadDungeon("cave")
	if err != nil {
		t.Fatal(err)
	}
	if d.Challenge("user/good") == nil || d.Challenge("user/bad") != nil {
		t.Error("not the good one alone")
	}
	m := &menu{opts: MenuOptions{Options: map[string]any{}}}
	r := m.challenges(menuDungeon{"cave", d, nil}, nil)
	line := slices.IndexFunc(r.Prompt.Choices, func(c string) bool {
		return strings.Contains(c, "[読めない]") && strings.Contains(c, "challenges.txt")
	})
	if line < 0 {
		t.Fatalf("not told: %q", r.Prompt.Choices)
	}
	// Chosen, it starts nothing.
	if again := menuStep(t, m, line+1); again.Call != "" || again.Prompt == nil || again.Prompt.Title != r.Prompt.Title {
		t.Errorf("%+v", again)
	}
	if _, err := startChallenge(d, StartOptions{Challenge: "user/bad"}); err == nil || !strings.Contains(err.Error(), "知らない") {
		t.Errorf("the broken one: %v", err)
	}
}

// TestStateOnCourse: a state file and a course given together: the scene is
// played on the course.
func TestStateOnCourse(t *testing.T) {
	// (The directory first: it is removed after the replay in it is closed,
	// which Windows asks.)
	dir := t.TempDir()
	p := &Plugin{}
	t.Cleanup(p.stop)
	start := func(course string) error {
		_, err := p.handleStart(context.Background(), nil, []any{
			map[string]any{"dungeon": "gogo", "course": course, "state": "階\t2\nお金\t77", "seed": "x", "replay": filepath.Join(dir, "x.replay")},
			map[string]any{"width": 80, "height": 24}})
		return err
	}
	if err := start("5f"); err != nil {
		t.Fatal(err)
	}
	if c := p.game.Dungeon.course; c == nil || c.ID != "5f" || p.game.Depth != 2 || p.game.Gold != 77 {
		t.Errorf("course %v, %dF, %d G", c, p.game.Depth, p.game.Gold)
	}
	if err := start("none"); err == nil {
		t.Error("a course that is not there is said nothing of")
	}
}

// TestCompareReportEnglish: the report of a comparison is in the language of
// the messages.
func TestCompareReportEnglish(t *testing.T) {
	saved := Language
	t.Cleanup(func() { Language = saved })
	Language = "en"
	c := &Comparison{Decisions: 9, Chores: map[string]int{}, Diffs: []Difference{{
		Depth: 3, Turn: 5, Last: 5, Times: 1, HP: 9, MaxHP: 20, Rule: "戦う",
		Player: decision{Kind: "階段を降りる"}, Bot: decision{Kind: "投げる", With: "yakusou"}}}}
	for _, l := range compareLines(&Replay{Seed: "s"}, "cave", BotCareful, c) {
		for _, r := range l {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) {
				t.Errorf("not in English: %q", l)
				break
			}
		}
	}
	for _, rule := range botRules {
		if tr(rule.name) == rule.name {
			t.Errorf("the rule %q has no English", rule.name)
		}
	}
}

// TestCauseChallenge: a run that ended by breaking its challenge is no death
// by a monster.
func TestCauseChallenge(t *testing.T) {
	g, _ := roomGame(t, 5, 5)
	g.failChallenge("縛りを破った（合成した）")
	if c := cause(g); c != "challenge" {
		t.Errorf("%q", c)
	}
}

// TestDumpStateHeld: a state file keeps what a thief stole, a pot with items
// in it too, what a monster of synthesis swallowed, what a mimic looked like,
// the attack lost to poison, the item in a pillar as it is and the trap an
// ally set: read again, they fall and come back.
func TestDumpStateHeld(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.DebugMode = true
	g.Player = Point{r.X, r.Y}
	item := func(attrs ...string) *Item {
		it, err := g.stateItem(attrs, Point{})
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	thief := place(g, kind("oni1"), Point{r.X + 2, r.Y + 1})
	pot := item("hozon", "回数=2")
	pot.Contents = []*Item{item("katana", "+3", "印=会,錆"), item("yakusou")}
	thief.stolen = []*Item{pot, item("nakama", "回数=5")}
	eater := place(g, kind("oni1"), Point{r.X + 5, r.Y + 1})
	eater.belly, eater.swallowed = []*Item{item("katana", "+4")}, 2
	eater.rise()
	eater.poison()
	eater.loot = item("yakusou", "祝福")
	pillar := Point{r.X + 7, r.Y + 3}
	g.Level.set(pillar, TileRock)
	g.Level.hide(pillar, HiddenPillar)
	g.Level.Hidden[pillar] = &Hidden{Kind: HiddenPillar, Item: item("katana", "+2", "呪い")}
	g.Traps = append(g.Traps, &Trap{Def: trapOf(t, g, TrapPit), Pos: Point{r.X + 3, r.Y + 3}, Found: true, ForEnemies: true})

	text := g.DumpState()
	h := NewGame(g.Dungeon, "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if again := h.DumpState(); strings.SplitN(again, "\n", 2)[1] != strings.SplitN(text, "\n", 2)[1] {
		t.Errorf("dumped again:\n%s\nfirst:\n%s", again, text)
	}
	a, b := h.MonsterAt(thief.Pos), h.MonsterAt(eater.Pos)
	if len(a.stolen) != 2 || len(a.stolen[0].Contents) != 2 || a.stolen[0].Contents[0].Upgrade != 3 ||
		strings.Join(a.stolen[0].Contents[0].Seals, "") != "会錆" || a.stolen[1].Charges != 5 {
		t.Fatalf("stolen: %s", stateItemsText(a.stolen))
	}
	if len(b.belly) != 1 || b.belly[0].Upgrade != 4 || b.swallowed != 2 || b.risen != eater.risen || b.poisoned != eater.poisoned || b.loot == nil || !b.loot.Blessed {
		t.Errorf("swallowed: %+v", b)
	}
	if hid := h.Level.Hidden[pillar]; hid == nil || hid.Item == nil || hid.Item.Upgrade != 2 || !hid.Item.Cursed {
		t.Errorf("in the pillar: %+v", hid)
	}
	if tr := h.TrapAt(Point{r.X + 3, r.Y + 3}); tr == nil || !tr.ForEnemies {
		t.Errorf("the trap of an ally: %+v", tr)
	}
	n := len(h.Items)
	h.dropHeld(a)
	h.dropHeld(b)
	if len(h.Items) != n+3 {
		t.Errorf("%d items fell, want 3", len(h.Items)-n)
	}
	for _, bad := range []string{"盗品=none", "腹=", "飲み込み=x"} {
		if err := h.monsterAttr(b, bad); err == nil {
			t.Errorf("%q read", bad)
		}
	}
}

// TestBreathStopsAtFirst: a breath along a line takes the creature in its
// way, an ally or an enemy, not the player; one that flies over the walls
// takes the player.
func TestBreathStopsAtFirst(t *testing.T) {
	for _, c := range []struct {
		id    string
		kind  AbilityName
		ally  bool
		reach int
	}{
		{"ryuu1", AbilityBreath, true, 0}, {"ryuu1", AbilityBreath, false, 0}, {"ryuu1", AbilityBreath, true, 1},
		{"hyouryu1", AbilityFrost, true, 0}, {"dokuryu1", AbilityVenom, false, 0},
	} {
		g, r := roomGame(t, 8, 3)
		g.Player = Point{r.X, r.Y}
		g.HP, g.MaxHP = 100, 100
		m := place(g, kind(c.id), Point{r.X + 5, r.Y})
		f := place(g, kind("oni1"), Point{r.X + 3, r.Y})
		f.Ally, f.Dozing, f.HP, f.MaxHP, f.Attack = c.ally, true, 200, 200, 50
		a, _ := m.ability(c.kind)
		a.Values = slices.Clone(a.Values)
		a.Values[0], a.Values[1] = c.reach, 100
		if through := breathReaches(g, m, a); through != (c.reach > 0) {
			t.Errorf("%s %d: the bots reckon it reaches the player: %v", c.id, c.reach, through)
		}
		if !g.breatheAt(m, a, c.kind) {
			t.Fatalf("%s: no breath", c.id)
		}
		if c.reach > 0 {
			if g.HP == 100 || f.HP != 200 {
				t.Errorf("over the walls: HP %d, the one between %d", g.HP, f.HP)
			}
			continue
		}
		if g.HP != 100 || f.HP != 200-a.Values[2] || f.Dozing {
			t.Errorf("%s: the player %d, the one in the way %d", c.id, g.HP, f.HP)
		}
		if slow := f.Slowed > 0; slow != (c.kind == AbilityFrost) {
			t.Errorf("%s: slow %v", c.id, slow)
		}
		if weak := f.Attack < 50; weak != (c.kind == AbilityVenom) {
			t.Errorf("%s: attack %d", c.id, f.Attack)
		}
		// One it kills is no defeat of the player's.
		f.HP = 1
		exp := g.EXP
		m.breathWait = 0
		if !g.breatheAt(m, a, c.kind) || slices.Contains(g.Monsters, f) || g.EXP != exp || g.HP != 100 {
			t.Errorf("%s: killed: EXP %d, HP %d", c.id, g.EXP-exp, g.HP)
		}
	}
}

// TestCrackedPrice: each crack takes a quarter off the price of a bracelet,
// which never sells for nothing.
func TestCrackedPrice(t *testing.T) {
	g, _ := roomGame(t, 5, 5)
	var def *ItemDef
	for _, d := range g.Dungeon.Items {
		if d.Category == CategoryBracelet && d.Price > 0 {
			def = d
			break
		}
	}
	it := &Item{Def: def}
	full := price(it)
	for cracks, want := range []int{full, full * 75 / 100, full * 50 / 100, full * 25 / 100, full * 25 / 100} {
		it.Cracks = cracks
		if price(it) != want || sellPrice(it) != want/2 {
			t.Errorf("%d cracks: %d, want %d", cracks, price(it), want)
		}
	}
}

// TestMergeKeepsSure: a sword known to be +3 merged with one not identified
// shows what is known of it, "+3?", until it is equipped or identified.
func TestMergeKeepsSure(t *testing.T) {
	g, _ := roomGame(t, 5, 5)
	sword := func(up int, known bool) *Item {
		it := carry(g, "katana", up)
		it.Known, it.Cursed, it.Blessed = known, false, false
		return it
	}
	g.identified["katana"] = true
	base := sword(3, true)
	g.merge(base, sword(2, false), false)
	if s := g.describe(base); !strings.Contains(s, "刀+3?") || base.Upgrade != 5 {
		t.Errorf("%q, really %+d", s, base.Upgrade)
	}
	if s := g.upName(base); !strings.HasSuffix(s, "+3?") {
		t.Errorf("picked up: %q", s)
	}
	if s := strings.Join(g.info(base), "\n"); !strings.Contains(s, "分かっている修正値 +3") || strings.Contains(s, "+5") {
		t.Errorf("described: %q", s)
	}
	// More known comes on it.
	g.merge(base, sword(1, true), false)
	if s := g.describe(base); !strings.Contains(s, "刀+4?") {
		t.Errorf("one known more: %q", s)
	}
	// None known: as before.
	plain := sword(1, false)
	g.merge(plain, sword(1, false), false)
	if s := g.describe(plain); !strings.Contains(s, "刀?") || strings.Contains(s, "+") {
		t.Errorf("none known: %q", s)
	}
	it, err := g.stateItem(strings.Fields(stateItemText(base)), Point{})
	if err != nil || it.Sure != 4 || it.Upgrade != 6 || it.Known {
		t.Errorf("in a state file: %+v, %v", it, err)
	}
	g.learn(base)
	if s := g.describe(base); !strings.Contains(s, "刀+6") || strings.Contains(s, "?") {
		t.Errorf("identified: %q", s)
	}
}
