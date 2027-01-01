package rogue

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// wear puts on a new bracelet id, taking off the one worn.
func wear(g *Game, id string) *Item {
	if b := g.equipped(CategoryBracelet); b != nil {
		b.Equipped = false
	}
	it := carry(g, id, 0)
	it.Equipped = true
	return it
}

// TestWardBracelets: the bracelets of wards keep the curses, blindness,
// the seal of the mouth and weakening off.
func TestWardBracelets(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Player = Point{r.X, r.Y}
	g.HP, g.MaxHP = 999, 999
	near := place(g, kind("sennin1"), g.Player.Add(Point{1, 0}))
	weaken := Ability{Name: AbilityAfflict, Values: []int{100, 0, afflictWeaken, 7}}

	food := carry(g, "onigiri", 0)
	wear(g, "noroiyoke")
	if g.curse(food) || food.Cursed {
		t.Error("cursed with the bracelet")
	}
	wear(g, "metsubushiyoke")
	if g.afflict(MagicBlind); g.Blind != 0 {
		t.Error("blind with the bracelet")
	}
	wear(g, "kuchifuujiyoke")
	if g.afflict(MagicSeal); g.Sealed {
		t.Error("sealed with the bracelet")
	}
	wear(g, "yowariyoke")
	if g.afflictBy(near, weaken); g.AttackDown+g.DefenseDown != 0 {
		t.Error("weakened with the bracelet")
	}
	// And without.
	wear(g, "kehai")
	if !g.curse(food) {
		t.Error("not cursed without")
	}
	if g.afflict(MagicSeal); !g.Sealed {
		t.Error("not sealed without")
	}
	if g.afflictBy(near, weaken); g.AttackDown+g.DefenseDown == 0 {
		t.Error("not weakened without")
	}
}

// TestHungryBracelet: twice as hungry, blows 20% stronger.
func TestHungryBracelet(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Player = Point{r.X, r.Y}
	g.HP, g.MaxHP = 999, 999
	m := place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	hit := func() int {
		m.HP, m.MaxHP, m.Defense = 9999, 9999, 0
		total := 0
		for range 300 {
			before := m.HP
			g.blow(m, 1, true)
			total += before - m.HP
		}
		return total
	}
	plain := hit()
	wear(g, "haraheri")
	if strong := hit(); float64(strong) < float64(plain)*1.1 {
		t.Errorf("blows %d with the bracelet, %d without", strong, plain)
	}
	g.Fullness, g.hunger = 100, 0
	for range 10 * g.Dungeon.Rules.HungerTurns {
		g.getHungry()
	}
	if g.Fullness != 80 {
		t.Errorf("fullness %d after 10 hunger turns' time", g.Fullness)
	}
}

// TestDropBracelet: the monsters drop twice as often; the player lets
// its items fall now and then, not the equipped ones.
func TestDropBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	if g.dropRate(30) != 30 {
		t.Error("without the bracelet")
	}
	wear(g, "taranagashi")
	if g.dropRate(30) != 60 || g.dropRate(80) != 100 || g.dropRate(0) != 0 {
		t.Errorf("rates %d %d %d", g.dropRate(30), g.dropRate(80), g.dropRate(0))
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return !it.Equipped })
	for range 5 {
		carry(g, "yakusou", 0)
	}
	n := 0
	// (1000 tries: 5% a turn, a draw left to the seed of the floor.)
	for range 1000 {
		before := len(g.Inventory)
		g.leak()
		n += before - len(g.Inventory)
	}
	if n != 5 || len(g.Inventory) != 1 || !g.Inventory[0].Equipped {
		t.Errorf("fell %d, left %d", n, len(g.Inventory))
	}
	if _, ok := g.ItemAt(g.Player); !ok {
		t.Error("nothing at the feet")
	}
}

// TestGoldLeakBracelet: the player lets some of its money fall at its
// feet now and then, from 10% of it to the most of a pile on the floor,
// as a pile that, picked up, is carried and thrown.
func TestGoldLeakBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Gold = 1000
	g.leakGold()
	if g.Gold != 1000 {
		t.Error("without the bracelet")
	}
	wear(g, "kanetare")
	_, most := goldPile(g.Depth)
	for _, purse := range []int{1000, 100 * most, most / 2} {
		least := min(purse/10, most)
		lo, hi := most, 0
		for range 200 {
			g.Items, g.Gold = nil, purse
			for g.Gold == purse {
				g.leakGold()
			}
			n := purse - g.Gold
			lo, hi = min(lo, n), max(hi, n)
			if it, ok := g.ItemAt(g.Player); !ok || it.Def.Category != CategoryMoney || it.Amount != n {
				t.Fatalf("purse %dG: no pile of %dG at the feet", purse, n)
			}
		}
		if lo < least || hi > min(most, purse) || lo == hi && least < min(most, purse) {
			t.Errorf("purse %dG: piles %d-%dG, want %d-%dG", purse, lo, hi, least, min(most, purse))
		}
	}
	g.Items, g.Gold = nil, 0
	g.leakGold()
	if len(g.Items) != 0 {
		t.Error("a pile out of an empty purse")
	}
}

// TestSealBracelets: a bracelet of a seal has its ability at the
// strength the items are born with.
func TestSealBracelets(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	for _, c := range []struct {
		id string
		e  SealEffect
		n  float64
	}{
		{"kaishinu", SealCrit, 0.25}, {"mikiriu", SealDodge, 0.15}, {"hangekiu", SealCounter, 0.30},
		{"mikawashiu", SealDodgeThrown, 0.5}, {"haraherazuu", SealNoHunger, 0.5},
	} {
		wear(g, c.id)
		if got := g.sealShare(c.e); math.Abs(got-c.n) > 1e-9 {
			t.Errorf("%s: %s %v, want %v", c.id, c.e, got, c.n)
		}
		if lines := g.info(g.equipped(CategoryBracelet)); len(lines) < 2 || lines[1] == "特に効果はない。" {
			t.Errorf("%s: info %q", c.id, lines)
		}
	}
}

// TestTrapperBracelet: every trap shows, the player walks over them, and
// the monsters set them off.
func TestTrapperBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	hp := g.HP
	pit := trap(g, "otoshiana", Point{r.X + 1, r.Y})
	poison := trap(g, "dokuya", Point{r.X + 2, r.Y})
	// The monster may come either way.
	trap(g, "dokuya", Point{r.X + 2, r.Y + 1})
	wear(g, "wanashi")
	if err := g.Do("move", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.Depth != 1 || g.HP != hp || g.Player != pit.Pos {
		t.Fatalf("depth %d, HP %d, at %v: the pit went off", g.Depth, g.HP, g.Player)
	}
	if !pit.Found || !poison.Found {
		t.Error("traps hidden")
	}
	// A monster coming to the player over the poisoned arrows is hurt.
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	m.Dozing = false
	m.HP, m.MaxHP = 50, 50
	g.monstersAct()
	if m.Pos.X != r.X+2 || m.HP != 50-poison.Def.Strength {
		t.Errorf("monster at %v, HP %d: the arrows did not go off", m.Pos, m.HP)
	}
	// Without the bracelet, the monsters do not.
	g.equipped(CategoryBracelet).Equipped = false
	m.HP, m.Pos = 50, Point{r.X + 3, r.Y}
	g.monstersAct()
	if m.Pos.X != r.X+2 || m.HP < 50 {
		t.Errorf("without the bracelet: at %v, HP %d", m.Pos, m.HP)
	}
}

// TestSmallStomachBracelet: the blows of the monsters do 20% less (not
// other damage), 25 less fullness held.
func TestSmallStomachBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Fullness = 100
	wear(g, "ishukushou")
	if n := g.cushioned(10); n != 8 {
		t.Errorf("a blow of 10: %d, want 8", n)
	}
	if g.cushioned(1) != 1 {
		t.Error("a blow of 1 made 0")
	}
	if g.weakened(10) != 10 {
		t.Error("other damage lessened")
	}
	g.getHungry()
	if g.Fullness != 75 {
		t.Errorf("fullness %d, want 75", g.Fullness)
	}
	g.fill(50)
	if g.Fullness != 75 || g.fullnessLabel() != "75/75%" {
		t.Errorf("fullness %d, %q", g.Fullness, g.fullnessLabel())
	}
}

// TestCritTakenBracelet: half the blows on the player are critical, for
// 150%; a shield of 防恨 takes 2/3 off, its seal 1/2.
func TestCritTakenBracelet(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	count := func() (crit int) {
		for range 400 {
			if n := g.criticalOn(m, 30); n != 30 {
				crit++
			}
		}
		return crit
	}
	if count() != 0 {
		t.Error("critical blows without the bracelet")
	}
	wear(g, "tsuukon")
	if c := count(); c < 160 || c > 240 {
		t.Errorf("%d critical in 400", c)
	}
	n := 0
	for n != 45 {
		n = g.criticalOn(m, 30)
	}
	shield := carry(g, "bokon", 0)
	shield.Equipped = true
	for range 100 {
		if n := g.criticalOn(m, 30); n != 30 && n != 15 {
			t.Fatalf("damage %d with the shield, want 30 or 15", n)
		}
	}
	shield.Equipped = false
	plain := carry(g, "kitate", 0)
	plain.Seals = []string{"恨"}
	plain.Equipped = true
	for range 100 {
		if n := g.criticalOn(m, 30); n != 30 && n != 23 {
			t.Fatalf("damage %d with the seal, want 30 or 23", n)
		}
	}
}

// TestCallBracelet: the monsters of the floor wake and come.
func TestCallBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 2})
	m.Dozing = true
	wear(g, "mamonoyobi")
	g.call()
	if m.Dozing {
		t.Fatal("still dozing")
	}
	before := chebyshev(m.Pos, g.Player)
	g.monstersAct()
	if chebyshev(m.Pos, g.Player) >= before {
		t.Errorf("did not come: %v", m.Pos)
	}
}

// TestLeapBracelet: the player leaps away now and then.
func TestLeapBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	wear(g, "takatobiu")
	n := 0
	for range 1000 {
		at := g.Player
		if g.leap() {
			n++
			if g.Player == at {
				t.Log("leapt in place")
			}
		}
	}
	if n < 60 || n > 140 {
		t.Errorf("%d leaps in 1000 turns", n)
	}
}

// TestBlastBracelet: HP halves, the enemies around are gone, an ally's HP
// halves, the walls around crumble.
func TestBlastBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	g.HP, g.MaxHP = 100, 100
	enemy := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	ally := place(g, kind("nezumi1"), Point{r.X, r.Y + 1})
	ally.Ally = true
	ally.HP, ally.MaxHP = 20, 20
	far := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	near := carry(g, "yakusou", 0)
	g.drop(slices.Index(g.Inventory, near))
	kept := carry(g, "yakusou", 0)
	kept.Pos = Point{r.X + 3, r.Y + 1}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == kept })
	g.Items = append(g.Items, kept)
	wall := Point{r.X - 1, r.Y - 1}
	if g.Level.At(wall) != TileRock {
		t.Fatalf("no wall at %v", wall)
	}
	wear(g, "bakuhatsu")
	for !g.blast() {
	}
	if g.HP != 50 {
		t.Errorf("HP %d, want 50", g.HP)
	}
	if slices.Contains(g.Monsters, enemy) || !slices.Contains(g.Monsters, far) {
		t.Error("the enemy next to it stays, or the far one is gone")
	}
	if !slices.Contains(g.Monsters, ally) || ally.HP != 10 {
		t.Errorf("ally HP %d", ally.HP)
	}
	if g.Level.At(wall) != TileCorridor {
		t.Error("the wall stands")
	}
	if slices.Contains(g.Items, near) || !slices.Contains(g.Items, kept) {
		t.Error("the item under the player stays, or the far one is gone")
	}
}

// TestClumsyBracelet: a thrown item misses and falls at the feet of the
// monster, setting the trap there off on it.
func TestClumsyBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	g.Facing = "right"
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	m.HP, m.MaxHP = 50, 50
	poison := trap(g, "dokuya", m.Pos)
	wear(g, "hetanage")
	stone := carry(g, "yakusou", 0)
	g.throwItem(stone)
	if m.HP != 50-poison.Def.Strength || !poison.Found {
		t.Errorf("HP %d: the trap did not go off", m.HP)
	}
	if !slices.Contains(g.Items, stone) || stone.Pos != m.Pos {
		t.Errorf("the item at %v, the monster at %v", stone.Pos, m.Pos)
	}
}

// TestMissFalls: what misses, without 投げ下手, falls at the monster's
// feet too, and the trap there goes off on it; under 身かわしの香 too.
func TestMissFalls(t *testing.T) {
	for _, incense := range []bool{false, true} {
		g, r := trapGame(t)
		g.Player = Point{r.X, r.Y}
		g.Facing = "right"
		if incense {
			g.Incense, g.IncenseTurns = EffectIncenseDodge, 10
		} else {
			g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 0 })
		}
		m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
		m.HP, m.MaxHP = 50, 50
		poison := trap(g, "dokuya", m.Pos)
		stone := carry(g, "yakusou", 0)
		g.throwItem(stone)
		if m.HP != 50-poison.Def.Strength || !slices.Contains(g.Items, stone) || stone.Pos != m.Pos {
			t.Errorf("incense %v: HP %d, the item at %v, the monster at %v", incense, m.HP, stone.Pos, m.Pos)
		}
	}
}

// TestBlastGuardBracelet: half the damage of a mine and of a monster
// blowing up.
func TestBlastGuardBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	g.HP, g.MaxHP = 100, 100
	wear(g, "taibaku")
	mine := trap(g, "jirai", Point{r.X + 1, r.Y})
	g.spring(mine, true)
	if g.HP != 75 {
		t.Errorf("HP %d after a mine, want 75", g.HP)
	}
	g.HP = 100
	g.spring(trap(g, "oogatajirai", Point{r.X + 2, r.Y}), true)
	if g.HP != 63 {
		t.Errorf("HP %d after a big mine, want 63", g.HP)
	}
	g.HP = 100
	m := place(g, kind("bakudan1"), Point{r.X + 1, r.Y + 1})
	g.explode(m)
	if g.HP != 75 {
		t.Errorf("HP %d after a blast, want 75", g.HP)
	}
}

// TestNoStarveBracelet: a hungry ghost sucks nothing.
func TestNoStarveBracelet(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("gaki1"), Point{r.X + 1, r.Y})
	a, _ := m.ability(AbilityHunger)
	a.Values = []int{100, 10, 0}
	g.Fullness = 50
	wear(g, "harahetiyoke")
	g.starve(m, a)
	if g.Fullness != 50 {
		t.Errorf("fullness %d", g.Fullness)
	}
	for _, id := range []string{"harahe", "kuufuku"} {
		g.spring(trap(g, id, Point{r.X + 2, r.Y}), true)
		if g.Fullness != 50 {
			t.Errorf("fullness %d after %s", g.Fullness, id)
		}
		g.Traps = nil
	}
}

// TestPierceBracelet: a thrown item hits every monster on its line.
func TestPierceBracelet(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	g.Facing = "right"
	g.Dungeon.Rules.PlayerThrowRate = 100
	var ms []*Monster
	for i := 1; i <= 3; i++ {
		m := place(g, kind("nezumi1"), Point{r.X + i, r.Y})
		m.HP, m.MaxHP = 999, 999
		ms = append(ms, m)
	}
	wear(g, "entou")
	g.throwItem(carry(g, "kitate", 0))
	for i, m := range ms {
		if m.HP == 999 {
			t.Errorf("monster %d not hit", i)
		}
	}
}

// TestFarThrowShown: a bracelet of 遠投 known for one shows 遠投 on the
// status line, and 投げる as 遠投 for what it makes fly through (not a
// pot); choosing it throws, as 投げる. One not known shows nothing.
func TestFarThrowShown(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Facing = "right"
	b := wear(g, "entou")
	grass := carry(g, "yakusou", 0)
	pot := carry(g, "kaifukutsubo", 0)
	shown := func(it *Item) []string {
		t.Helper()
		g.chooseFromInventory(slices.Index(g.Inventory, it))
		defer func() { g.Prompt = nil }()
		if !slices.Contains(g.Prompt.Choices, commandThrow) {
			t.Fatalf("no %s in %q", commandThrow, g.Prompt.Choices)
		}
		return g.Prompt.shown().Choices
	}

	g.identified[b.Def.ID] = false
	if strings.Contains(g.Status(), "遠投") || slices.Contains(shown(grass), commandFarThrow) {
		t.Error("a bracelet not known shows 遠投")
	}

	g.identified[b.Def.ID] = true
	if !strings.Contains(g.Status(), "  遠投") {
		t.Errorf("status %q", g.Status())
	}
	if cs := shown(grass); !slices.Contains(cs, commandFarThrow) || slices.Contains(cs, commandThrow) {
		t.Errorf("grass: %q", cs)
	}
	if cs := shown(pot); slices.Contains(cs, commandFarThrow) || !slices.Contains(cs, commandThrow) {
		t.Errorf("pot: %q", cs)
	}

	// Under the player too, and choosing it throws.
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == grass })
	grass.Pos = g.Player
	g.Items = append(g.Items, grass)
	g.footPrompt(grass)
	i := slices.Index(g.Prompt.shown().Choices, commandFarThrow)
	if i < 0 || g.Prompt.Choices[i] != commandThrow {
		t.Fatalf("foot: %q, shown %q", g.Prompt.Choices, g.Prompt.shown().Choices)
	}
	turn := g.Turn
	if err := g.Do("choose", []string{fmt.Sprint(i)}); err != nil {
		t.Fatal(err)
	}
	if grass.Pos == g.Player || g.Turn != turn+1 {
		t.Errorf("not thrown: at %v, player %v, turns %d", grass.Pos, g.Player, g.Turn-turn)
	}
}

// TestHappyBracelet: 50% more EXP.
func TestHappyBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	if g.happy(10) != 10 {
		t.Error("without the bracelet")
	}
	wear(g, "shiawase")
	if g.happy(10) != 15 {
		t.Errorf("EXP %d", g.happy(10))
	}
}

// TestStealthBracelet: the monsters asleep in a room do not wake.
func TestStealthBracelet(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	wear(g, "shinobiashi")
	var ms []*Monster
	for i := range 6 {
		m := place(g, kind("nezumi1"), Point{r.X + 1 + i, r.Y + 2})
		m.Dozing = true
		ms = append(ms, m)
	}
	g.wake(g.Level.RoomAt(Point{r.X, r.Y}))
	for _, m := range ms {
		if !m.Dozing {
			t.Fatal("woke up")
		}
	}
}

// TestBigStomachBracelet: 50 more fullness held.
func TestBigStomachBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	wear(g, "ikakuchou")
	g.Fullness = 100
	g.fill(100)
	if g.Fullness != 150 {
		t.Errorf("fullness %d", g.Fullness)
	}
}

// TestBargainBracelet: goods cost 20% less.
func TestBargainBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	it := carry(g, "yakusou", 0)
	it.ForSale = true
	full := price(it)
	wear(g, "negiri")
	if n := g.buyPrice(it); n != full*80/100 || g.debt() != n {
		t.Errorf("price %d of %d, debt %d", n, full, g.debt())
	}
}

// TestSensedUnknown: a monster the player only senses (a bracelet of
// 気配察知, out of sight) shows where it is, not what it is: "？" on the
// map with no color of rank, no color on the mini-map, "何かの気配" to
// look at (Shougo 2026-12-04). One in sight shows as before.
func TestSensedUnknown(t *testing.T) {
	var far Point
	// (A floor with a tile out of sight within the reach.)
	sensed := func(g *Game) bool {
		for i, tt := range g.Level.Tiles {
			p := Point{i % g.Level.W, i / g.Level.W}
			if tt.Walkable() && !g.Visible(p) && g.MonsterAt(p) == nil && g.sensesMonster(p) {
				far = p
				return true
			}
		}
		return false
	}
	g, r := roomGameWhere(t, 8, 4, func(g *Game) bool {
		wear(g, "kehai")
		return sensed(g)
	})
	if !sensed(g) {
		t.Fatal("no tile out of sight within the reach")
	}
	m := place(g, kind("nezumi1"), far)
	if glyph, hl := g.glyph(far); glyph != glyphSensed || hl != "" {
		t.Errorf("map %q %q", glyph, hl)
	}
	if _, hl := g.miniGlyph(far); hl != "" {
		t.Errorf("mini-map %q", hl)
	}
	g.lookAround()
	if g.Prompt == nil || !slices.ContainsFunc(g.Prompt.Choices, func(c string) bool { return strings.HasPrefix(c, glyphSensed+" 何かの気配") }) {
		t.Fatalf("look %+v", g.Prompt)
	}
	i := slices.IndexFunc(g.sights, func(s sight) bool { return s.monster == m })
	g.Message = ""
	g.lookAt(i)
	if !strings.Contains(g.Message, "何かの気配がする。") || strings.Contains(g.Message, m.Name) {
		t.Errorf("look at %q", g.Message)
	}

	// One hidden in a sparkling wall, sensed: "？" too.
	q := Point{r.X - 1, r.Y + 1}
	g.Level.set(q, TileRock)
	g.Level.hide(q, HiddenSparkle)
	g.Level.Hidden[q].Monster = kind("nezumi1")
	if glyph, hl, _ := g.hiddenGlyph(q); glyph != glyphSensed || hl != "" {
		t.Errorf("hidden %q %q", glyph, hl)
	}

	// In sight, or seeing all: what it is.
	near := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	if glyph, _ := g.glyph(near.Pos); glyph != near.Glyph {
		t.Errorf("in sight %q", glyph)
	}
	g.Seer = true
	if glyph, _ := g.glyph(far); glyph != m.Glyph {
		t.Errorf("seer %q", glyph)
	}
}

// TestSureThrow: with a bracelet of 百発百中, what the player throws or
// shoots never misses, nor is dodged (Shougo 2026-12-04); the bracelet is
// no seal of 必中 (for the blows) any more.
func TestSureThrow(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerThrowRate = 0 })
	g.Player, g.Facing = Point{r.X, r.Y + 1}, "right"
	// What the throw says: missed or dodged, or "" when it hit.
	throw := func(id string) string {
		t.Helper()
		m := place(g, kind(id), Point{r.X + 3, r.Y + 1})
		g.Message = ""
		g.throwItem(carry(g, "yakusou", 0))
		g.Monsters = slices.DeleteFunc(g.Monsters, func(o *Monster) bool { return o == m })
		g.Items = nil
		for _, s := range []string{"に当たらなかった。", "は身をかわした！"} {
			if strings.Contains(g.Message, s) {
				return s
			}
		}
		return ""
	}
	if throw("nezumi1") == "" {
		t.Fatal("hit at a hit rate of 0 without the bracelet")
	}
	b := wear(g, "hicchuuu")
	if g.sealShare(SealSure) != 0 {
		t.Error("a seal of 必中")
	}
	g.identified[b.Def.ID] = false
	if s := throw("nezumi1"); s != "" {
		t.Errorf("with the bracelet: %s", s)
	}
	if !g.identified[b.Def.ID] {
		t.Error("not identified by its effect")
	}
	// One that dodges what is thrown (投げ避け 100).
	if s := throw("shoten2"); s != "" {
		t.Errorf("dodged with the bracelet: %s", s)
	}
}

// TestWardHint: falling into a state a bracelet of warding wards off, a
// bracelet of warding worn that is not known (it wards another) is
// identified one time in ten or so (wardHintChance; Shougo 2026-12-04).
func TestWardHint(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	b := wear(g, "konranyoke")
	if b.Def.Effect != EffectNoConfuse {
		t.Fatalf("effect %s", b.Def.Effect)
	}
	n := 0
	for range 1000 {
		g.identified[b.Def.ID] = false
		g.Asleep = 0
		g.afflict(MagicSleep)
		if g.identified[b.Def.ID] {
			n++
		}
	}
	if n < 50 || n > 150 {
		t.Errorf("identified %d times in 1000", n)
	}
	// Another bracelet: no hint.
	g.unequip(b)
	o := wear(g, "chikara")
	g.identified[o.Def.ID] = false
	for range 200 {
		g.afflict(MagicSleep)
	}
	if g.identified[o.Def.ID] {
		t.Error("a bracelet of strength identified")
	}
}

// TestSenseStairs: worn, the bracelet of 階段察知 shows the stairs within
// its reach as seen (the bracelet identified, used), not beyond it, nor
// blind.
func TestSenseStairs(t *testing.T) {
	g, r := roomGame(t, 3, 3)
	g.Player = Point{r.X, r.Y}
	b := wear(g, "kaidan")
	reach := b.Def.Strength
	// The stairs at a tile not seen, out of the reach, then in it.
	unseen := func(in bool) Point {
		for i, seen := range g.Seen {
			p := Point{i % g.Level.W, i / g.Level.W}
			if d := chebyshev(p, g.Player); !seen && g.Level.At(p).Walkable() && d > 1 && (d <= reach) == in {
				return p
			}
		}
		t.Fatalf("no tile not seen, in reach %v", in)
		return Point{}
	}
	g.Stairs = unseen(false)
	g.senseStairs()
	if g.IsSeen(g.Stairs) || b.used {
		t.Errorf("stairs at %v, %d tiles off, seen", g.Stairs, chebyshev(g.Stairs, g.Player))
	}
	g.Stairs = unseen(true)
	g.Blind = 5
	g.senseStairs()
	if g.IsSeen(g.Stairs) {
		t.Error("seen blind")
	}
	g.Blind = 0
	if err := g.Do("wait", nil); err != nil {
		t.Fatal(err)
	}
	if !g.IsSeen(g.Stairs) || !b.used || g.unknown(b) {
		t.Errorf("stairs at %v: seen %v, used %v, unknown %v", g.Stairs, g.IsSeen(g.Stairs), b.used, g.unknown(b))
	}
}

// TestCrackBy: a monster of 腕輪劣化 cracks a bracelet worn at once, one
// of two at random, breaks one with all its cracks, and fails with none
// worn; its reach is that of the states (afflictReaches).
func TestCrackBy(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Player = Point{r.X, r.Y}
	g.HP, g.MaxHP = 999, 999
	near := place(g, kind("sennin1"), g.Player.Add(Point{1, 0}))
	crack := Ability{Name: AbilityAfflict, Values: []int{100, 0, afflictCrack, 1}}

	if !g.afflictBy(near, crack) || !strings.Contains(g.Message, "何も起こらなかった") {
		t.Fatalf("no bracelet: %q", g.Message)
	}
	b := wear(g, "chikara")
	for want := 1; want <= g.Dungeon.Rules.CrackStages; want++ {
		g.afflictBy(near, crack)
		if b.Cracks != want {
			t.Fatalf("cracks %d, want %d", b.Cracks, want)
		}
	}
	g.afflictBy(near, crack)
	if slices.Contains(g.Inventory, b) {
		t.Fatal("not broken past the stages")
	}

	// Two worn: either may crack. (Mended after each crack, so neither
	// breaks however the dice fall.)
	one, two := carry(g, "kehai", 0), carry(g, "kaidan", 0)
	one.Equipped, two.Equipped = true, true
	crackedOne, crackedTwo := false, false
	for range 40 {
		g.afflictBy(near, crack)
		crackedOne, crackedTwo = crackedOne || one.Cracks > 0, crackedTwo || two.Cracks > 0
		one.Cracks, two.Cracks = 0, 0
		if crackedOne && crackedTwo {
			break
		}
	}
	if !crackedOne || !crackedTwo {
		t.Errorf("not at random: cracked %v and %v", crackedOne, crackedTwo)
	}

	// Rank 3 reaches 3 tiles it sees, not 4.
	g.Monsters = nil
	far3 := place(g, kind("sennin1"), g.Player.Add(Point{3, 0}))
	if !g.afflictReaches(far3, Ability{Name: AbilityAfflict, Values: []int{30, 3, afflictCrack, 1}}) {
		t.Error("rank 3 does not reach 3 tiles")
	}
	far3.Pos = g.Player.Add(Point{4, 0})
	if g.afflictReaches(far3, Ability{Name: AbilityAfflict, Values: []int{30, 3, afflictCrack, 1}}) {
		t.Error("rank 3 reaches 4 tiles")
	}
}

// TestCrackTrap: the trap of ひび割れ (果て) cracks the bracelet worn 強さ
// times at once, breaks it past its stages, and does nothing with none
// worn. It is in 果て's tables, not in those of the ゴーゴー果て
// dungeons (weights.txt 罠).
func TestCrackTrap(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Trap("hibiwarewana")
	if def == nil || def.Effect != TrapCrack || def.Strength != 1 {
		t.Fatalf("trap %+v", def)
	}
	for _, id := range []string{"far", "gogofar", "gogofar5"} {
		dd, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		in := slices.ContainsFunc(dd.TrapRows, func(r FloorRow) bool { return r.ID == def.ID })
		if in != (id == "far") {
			t.Errorf("%s: in the trap table %v", id, in)
		}
	}
	g.spring(&Trap{Def: def, Pos: g.Player}, true)
	if !strings.Contains(g.Message, "何も起こらなかった") {
		t.Errorf("no bracelet: %q", g.Message)
	}

	b := wear(g, "chikara")
	g.spring(&Trap{Def: def, Pos: g.Player}, true)
	if b.Cracks != 1 || !strings.Contains(g.Message, "ひびが入った") {
		t.Fatalf("cracks %d: %q", b.Cracks, g.Message)
	}
	strong := *def
	strong.Strength = g.Dungeon.Rules.CrackStages - 1
	g.spring(&Trap{Def: &strong, Pos: g.Player}, true)
	if !slices.Contains(g.Inventory, b) || b.Cracks != g.Dungeon.Rules.CrackStages {
		t.Fatalf("cracks %d, want %d", b.Cracks, g.Dungeon.Rules.CrackStages)
	}
	g.spring(&Trap{Def: def, Pos: g.Player}, true)
	if slices.Contains(g.Inventory, b) || !strings.Contains(g.Message, "壊れた") {
		t.Errorf("not broken past the stages: %q", g.Message)
	}
}
