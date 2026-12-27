package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// incensePot gives the player the pot of incense id of 奈落 (the cave has
// none), holding two.
func incensePot(t *testing.T, g *Game, id string) *Item {
	t.Helper()
	d, err := loadDeep()
	if err != nil {
		t.Fatal(err)
	}
	def := d.Item(id)
	if def == nil {
		t.Fatalf("no %s", id)
	}
	it := &Item{Def: def, Glyph: def.Glyph, Charges: 2, Known: true}
	g.Inventory = append(g.Inventory, it)
	return it
}

// TestIncenseGuard: what is put in burns, gone with its room; the
// incense halves the damage anyone takes, for incenseTurns turns; burnt
// again, it lasts no longer; it passes with the floor.
func TestIncenseGuard(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	pot := incensePot(t, g, "mamorikou")
	grass := carry(g, "yakusou", 0)
	g.putIn(pot, grass)
	if slices.Contains(g.Inventory, grass) || len(pot.Contents) != 0 || pot.Charges != 1 {
		t.Fatalf("inventory %d, contents %d, room %d", len(g.Inventory), len(pot.Contents), pot.Charges)
	}
	if !g.scented(EffectIncenseGuard) || g.IncenseTurns != incenseTurns {
		t.Fatalf("incense %q %d", g.Incense, g.IncenseTurns)
	}
	if !strings.Contains(g.Status(), "守りの香") {
		t.Errorf("status %q", g.Status())
	}
	if n := g.weakened(9); n != 5 {
		t.Errorf("player takes %d of 9", n)
	}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	if n := g.harm(m, 9); n != 5 {
		t.Errorf("monster takes %d of 9", n)
	}
	g.IncenseTurns = 10
	g.putIn(pot, carry(g, "yakusou", 0))
	if g.IncenseTurns != 10 {
		t.Errorf("burnt again: %d turns", g.IncenseTurns)
	}
	for range 10 {
		g.incensePasses()
	}
	if g.scented(EffectIncenseGuard) || g.weakened(9) != 9 {
		t.Error("not passed")
	}
	g.Incense, g.IncenseTurns = EffectIncenseAttack, 5
	if n := g.weakened(9); n != 18 {
		t.Errorf("攻め: %d of 9", n)
	}
	g.descend()
	if g.IncenseTurns != 0 {
		t.Error("kept on the next floor")
	}
}

// TestIncenseWards: 耐炎耐爆 keeps fire and blasts off, 身かわし what is
// thrown, 目配り thieves, strippers and the monsters of synthesis.
func TestIncenseWards(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 50, 50
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	g.Incense, g.IncenseTurns = EffectIncenseFire, 10
	g.burnPlayer(20, m)
	if g.HP != 50 || g.blastDamage(20) != 0 || g.fireHarm(m, 20) != 0 {
		t.Errorf("fire: HP %d", g.HP)
	}
	g.Incense = EffectIncenseDodge
	arrow := &Item{Def: g.Dungeon.Items[0], Count: 1}
	if !g.dodgeThrown(arrow) {
		t.Error("thrown hit")
	}
	g.Incense = EffectIncenseWatch
	if !g.unstealable() {
		t.Error("watch: stolen")
	}
	// Nor stripped (Shougo 2026-12-17).
	sword := carry(g, "katana", 0)
	g.equip(sword)
	hagi := place(g, kind("hagi4"), Point{r.X + 1, r.Y})
	if a, ok := hagi.ability(AbilityStrip); !ok {
		t.Error("no 装備外し")
	} else if a.Values[0] = 100; g.stripBy(hagi, a) || !sword.Equipped {
		t.Error("watch: stripped")
	}
	// Nor sucked in by a monster of synthesis.
	g2, s := synthGame(t, "gou4")
	s.Asleep = 0
	s.Pos = g2.Player.Add(Point{1, 0})
	for i := range s.Def.Abilities {
		if s.Def.Abilities[i].Name == AbilitySynthesis {
			def := *s.Def
			def.Abilities = slices.Clone(def.Abilities)
			def.Abilities[i].Values = []int{2, 100}
			s.Def = &def
		}
	}
	sword = carry(g2, "katana", 0)
	g2.Incense, g2.IncenseTurns = EffectIncenseWatch, 10
	if g2.suck(s) || !slices.Contains(g2.Inventory, sword) {
		t.Error("watch: sucked in")
	}
	g2.IncenseTurns = 0
	if !g2.suck(s) {
		t.Error("no incense: not sucked in")
	}
}

// TestIncenseEchoFogGravity: under 山彦 any monster sends a bolt back
// (not an arrow); under 視界不良 no one sees past the next tiles; under 重
// 力 the player is not warped.
func TestIncenseEchoFogGravity(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	g.Incense, g.IncenseTurns = EffectIncenseEcho, 10
	if !g.reflects(m, reflectStaffs) || g.reflects(m, reflectArrows) {
		t.Error("echo")
	}
	g.Incense = EffectIncenseFog
	far := Point{r.X + 3, r.Y}
	if g.Visible(far) || g.sees(m.Pos, g.Player) || !g.Visible(Point{r.X + 1, r.Y}) {
		t.Error("fog")
	}
	g.Incense = EffectIncenseGravity
	at := g.Player
	g.warpAway()
	if g.Player != at || !strings.Contains(g.Message, "ワープしなかった") {
		t.Errorf("gravity: %v, %q", g.Player, g.Message)
	}
	g.IncenseTurns = 0
	if !g.Visible(far) {
		t.Error("no incense: not seen")
	}
}

// TestBotBurnsIncense: a bot under the fire of a dragon from afar
// reckons a known pot of 耐炎耐爆 an answer that lowers its chance of
// dying; one of 守り changes little in a fight (both sides do half, the
// fight lasts twice as long).
func TestBotBurnsIncense(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 40, 40
	m := place(g, kind("ryuu2"), Point{r.X + 5, r.Y + 2})
	pot := incensePot(t, g, "taienkou")
	g.identified[pot.Def.ID] = true
	carry(g, "yakusou", 0)
	b := NewBot(BotCareful, 0)
	ms := []*Monster{m}
	answers := b.incenseAnswers(g, ms)
	if len(answers) != 1 || answers[0].item != pot || answers[0].fuel == nil {
		t.Fatalf("answers %+v", answers)
	}
	if fight := fightDeath(g, ms, g.HP, 0); answers[0].chance >= fight {
		t.Errorf("burnt %v, fight %v", answers[0].chance, fight)
	}
	if g.IncenseTurns != 0 {
		t.Error("the reckoning left the incense on")
	}
}

// TestBotBurnsFog: 視界不良 is an answer to a crowd (Shougo 2026-12-17:
// for a monster house, as a scroll), reckoned with the enemies next to
// the player only: the others no longer see it.
func TestBotBurnsFog(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 30, 30
	ms := []*Monster{place(g, kind("nezumi1"), Point{r.X + 1, r.Y})}
	for i := range 4 {
		ms = append(ms, place(g, kind("ryuu2"), Point{r.X + 3 + i, r.Y + 2}))
	}
	pot := incensePot(t, g, "shikaikou")
	g.identified[pot.Def.ID] = true
	carry(g, "yakusou", 0)
	answers := NewBot(BotCareful, 0).incenseAnswers(g, ms)
	if len(answers) != 1 || answers[0].item != pot {
		t.Fatalf("answers %+v", answers)
	}
	if fight := fightDeath(g, ms, g.HP, 0); answers[0].chance >= fight {
		t.Errorf("burnt %v, fight %v", answers[0].chance, fight)
	}
	if g.IncenseTurns != 0 {
		t.Error("the reckoning left the incense on")
	}
}

// TestBotKeepsPots: which pots known the bots keep (keptPotKnown):
// 保存 always, 換金 never, 目配り with a thief, a stripper or a monster
// that sucks the gear in ahead, 攻め with room to spare only.
func TestBotKeepsPots(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	pot := func(id string) *Item {
		it := incensePot(t, g, id)
		g.identified[it.Def.ID] = true
		return it
	}
	keep, cash, watch, attack := pot("hozon"), pot("kankin"), pot("mekubarikou"), pot("semekou")
	if useless(g, keep) || !useless(g, cash) || useless(g, watch) != !monstersAhead(g, watchDef) {
		t.Errorf("保存 %v, 換金 %v, 目配り %v", useless(g, keep), useless(g, cash), useless(g, watch))
	}
	if useless(g, attack) {
		t.Error("攻め dropped with room")
	}
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "yakusou", 0)
	}
	if !useless(g, attack) {
		t.Error("攻め kept in a full inventory")
	}
}

// TestBotBurnsEcho: 山彦 is burnt with a caster of magic awake in sight,
// not with a scent on.
func TestBotBurnsEcho(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	pot := incensePot(t, g, "yamabikokou")
	g.identified[pot.Def.ID] = true
	carry(g, "yakusou", 0)
	b := NewBot(BotCareful, 0)
	if action, _ := b.burnEcho(g); action != "" {
		t.Fatalf("no caster: %s", action)
	}
	place(g, kind("mahou1"), Point{r.X + 4, r.Y})
	if action, _ := b.burnEcho(g); action != "inventory" || b.plan[0].item != pot {
		t.Fatalf("caster: %s %+v", action, b.plan)
	}
	b.plan = nil
	g.Incense, g.IncenseTurns = EffectIncenseGuard, 5
	if action, _ := b.burnEcho(g); action != "" {
		t.Errorf("a scent on: %s", action)
	}
}

// TestHousePot: with no scroll, a pot of 煙 thrown at the nearest awake
// on a line; without one, 視界不良 burnt.
func TestHousePot(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player, g.probePots = Point{r.X, r.Y}, true
	near := place(g, kind("nezumi1"), Point{r.X + 2, r.Y})
	place(g, kind("nezumi1"), Point{r.X + 5, r.Y})
	smoke := pot(g, "kemuritsubo", 3)
	g.identified[smoke.Def.ID] = true
	fog := incensePot(t, g, "shikaikou")
	g.identified[fog.Def.ID] = true
	carry(g, "yakusou", 0)
	b := NewBot(BotCareful, 0)
	if a, ok := b.housePot(g); !ok || a.item != smoke || a.target != near || a.command != commandThrow {
		t.Fatalf("smoke: %+v", a)
	}
	g.discard(smoke)
	if a, ok := b.housePot(g); !ok || a.item != fog || a.command != commandPutIn || a.fuel == nil {
		t.Errorf("fog: %+v", a)
	}
}

// TestOneIncenseOfKind: of two pots of the same incense, the one with
// more room is kept.
func TestOneIncenseOfKind(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	a := incensePot(t, g, "shikaikou")
	b := incensePot(t, g, "shikaikou")
	g.identified[a.Def.ID] = true
	a.Charges, b.Charges = 2, 4
	if keep, _ := keptPotKnown(g, a); keep {
		t.Error("the smaller kept")
	}
	if keep, _ := keptPotKnown(g, b); !keep {
		t.Error("the bigger not kept")
	}
	// One on the floor of the same room as the one carried is not
	// kept (it was, and the bots swapped the two back and forth); one
	// of more room is.
	c := incensePot(t, g, "shikaikou")
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == c })
	c.Charges = 4
	if keep, _ := keptPotKnown(g, c); keep {
		t.Error("the one on the floor of the same room kept")
	}
	c.Charges = 5
	if keep, _ := keptPotKnown(g, c); !keep {
		t.Error("the one on the floor of more room not kept")
	}
}

// TestFogRule: in a dungeon of rules.txt 視界 隣 (暗闇の回廊) no one sees
// past the next tiles, with no incense, and every floor is dark; the
// dungeon has no bracelet of 気配察知 nor incense of 視界不良.
func TestFogRule(t *testing.T) {
	d, err := LoadBuiltin("kurayami")
	if err != nil {
		t.Fatal(err)
	}
	if !d.Rules.Fog {
		t.Fatal("kurayami: no fog")
	}
	for _, tb := range d.ItemTables {
		for _, r := range tb.Items {
			if (r.ID == "kehai" || r.ID == "shikaikou") && r.Weight > 0 {
				t.Errorf("%s: %s", tb.Name, r.ID)
			}
		}
	}
	if g := NewGame(d, "fog"); !g.Dark || g.Lit {
		t.Errorf("dark %v, lit %v", g.Dark, g.Lit)
	}
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	far := Point{r.X + 3, r.Y}
	if !g.Visible(far) || !g.sees(m.Pos, g.Player) {
		t.Fatal("no fog: not seen")
	}
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.Fog = true })
	if g.Visible(far) || g.sees(m.Pos, g.Player) || !g.Visible(Point{r.X + 1, r.Y}) {
		t.Error("fog rule: seen from afar")
	}
	g.light()
	if g.Visible(far) {
		t.Error("fog rule, lit: seen from afar")
	}
}

// TestFogReach: in the fog no one rushes up or pulls from out of sight,
// an ally no more than an enemy; a breath comes, and tells from where.
func TestFogReach(t *testing.T) {
	for _, fog := range []bool{false, true} {
		game := func(id string, at Point) (*Game, *Monster) {
			g, r := roomGame(t, 9, 5)
			g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.Fog = fog })
			g.Player = Point{r.X, r.Y + 2}
			g.HP, g.MaxHP = 999, 999
			return g, place(g, kind(id), g.Player.Add(at))
		}
		always := func(m *Monster, n AbilityName, i int) Ability {
			a, ok := m.ability(n)
			if !ok {
				t.Fatalf("%s: no %s", m.Name, n)
			}
			a.Values = slices.Clone(a.Values)
			if i > 0 {
				a.Values[i] = 100
			}
			return a
		}
		g, m := game("inoshishi1", Point{4, 0})
		if a := always(m, AbilityCharge, 0); chargeReaches(g, m, a) == fog || g.charge(m, a) == fog {
			t.Errorf("fog %v: charge", fog)
		}
		g, m = game("kaeru1", Point{3, 0})
		if g.pull(m, always(m, AbilityPull, 1)) == fog {
			t.Errorf("fog %v: pull", fog)
		}
		for _, id := range []string{"inoshishi1", "kaeru1"} {
			g, m = game(id, Point{1, 0})
			m.Ally = true
			f := place(g, kind("nezumi1"), m.Pos.Add(Point{3, 0}))
			f.HP, f.MaxHP = 999, 999
			var did bool
			if id == "kaeru1" {
				did = g.allyPull(m, always(m, AbilityPull, 1), []*Monster{f})
			} else {
				did = g.allyCharge(m, always(m, AbilityCharge, 0), []*Monster{f})
			}
			if did == fog {
				t.Errorf("fog %v: the ally %s", fog, id)
			}
		}
		g, m = game("ryuu2", Point{5, -1})
		if !g.breathe(m, always(m, AbilityBreath, 1)) || strings.Contains(g.Message, "右から飛んできた。") != fog {
			t.Errorf("fog %v: breath, %q", fog, g.Message)
		}
	}
	g, _ := roomGame(t, 3, 3)
	for _, c := range []struct {
		d    Point
		want string
	}{{Point{3, 0}, "右"}, {Point{3, 2}, "右下"}, {Point{0, -4}, "上"}, {Point{-3, -3}, "左上"}, {Point{-5, 2}, "左"}, {Point{-2, 2}, "左下"}, {Point{2, -3}, "右上"}, {Point{1, 7}, "下"}} {
		if got := g.side(g.Player.Add(c.d)); got != c.want {
			t.Errorf("side of %v: %s, want %s", c.d, got, c.want)
		}
	}
}

// TestLayoutRule: with rules.txt 地形 既知 (暗闇の回廊) the terrain of the
// whole floor shows on reaching it, for the bots, the map and travel, but
// nothing on it, the stairs neither, till the player is next to it.
func TestLayoutRule(t *testing.T) {
	d, err := LoadBuiltin("kurayami")
	if err != nil {
		t.Fatal(err)
	}
	if !d.Rules.Layout {
		t.Fatal("kurayami: the layout not known")
	}
	g, r := roomGame(t, 8, 3)
	clear(g.Seen)
	g.Dark = true
	g.look()
	far := Point{r.X + 6, r.Y}
	foe := place(g, kind("nezumi1"), Point{r.X + 4, r.Y})
	g.Stairs = far
	it := &Item{Def: g.Dungeon.Item("onigiri"), Pos: Point{r.X + 5, r.Y}}
	it.Glyph = it.Def.Glyph
	g.Items = []*Item{it}
	if s, _ := g.glyph(far); g.Knows(far) || s != glyphUnknown {
		t.Fatalf("the rule off: %q", s)
	}
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.Fog, r.Layout = true, true })
	for _, p := range []Point{far, foe.Pos, it.Pos, {r.X + 7, r.Y}} {
		if s, hl := g.glyph(p); s != glyphFloor || hl != hlUnseen {
			t.Errorf("%v: %q in %s, want the floor not seen", p, s, hl)
		}
		if c, hl := g.miniGlyph(p); c != miniFloor || hl != hlUnseen {
			t.Errorf("%v on the mini-map: %q in %s", p, c, hl)
		}
	}
	if s, _ := g.glyph(Point{r.X + 6, r.Y - 1}); s == glyphUnknown {
		t.Error("the wall far off not shown")
	}
	if n := len(g.seen()); n != 0 {
		t.Errorf("%d sights from afar", n)
	}
	b := NewBot(BotCareful, 1)
	if b.seesStairs(g) {
		t.Error("the bot knows the stairs")
	}
	if !frontier(g, Point{r.X + 3, r.Y}) {
		t.Error("the middle of the room not looked at: nothing to explore")
	}
	e := &TextEnv{Game: g}
	if _, err := e.travelTarget("stairs"); err == nil {
		t.Error("travel to stairs not seen")
	}
	if _, err := e.travelTarget(fmt.Sprintf("%d,%d", far.X, far.Y)); err != nil {
		t.Errorf("travel over the layout: %v", err)
	}
	g.Player = Point{r.X + 5, r.Y + 1}
	g.look()
	for p, want := range map[Point]string{far: glyphStairs, foe.Pos: foe.Glyph, it.Pos: it.Glyph} {
		if s, _ := g.glyph(p); s != want {
			t.Errorf("%v from next to it: %q, want %q", p, s, want)
		}
	}
	// All of the room looked at: the rock around it and the corridors
	// are nothing to explore.
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			g.markSeen(Point{x, y})
		}
	}
	if frontier(g, Point{r.X + 3, r.Y}) {
		t.Error("the room looked at: still to explore")
	}
}
