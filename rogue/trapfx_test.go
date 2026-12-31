package rogue

import (
	"maps"
	"slices"
	"testing"
)

// lossGame is a game with the player on a trap of the effect e and
// something in its inventory for each of them.
func lossGame(t *testing.T, e TrapEffect) (*Game, *Trap) {
	t.Helper()
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	g, _ := fxGame(t, "kani1", Point{9, 4})
	g.Dungeon, g.Player, g.HP, g.MaxHP, g.Fullness = d, Point{5, 5}, 50, 50, 100
	carry := func(c Category, worn bool) *Item {
		def := d.Items[slices.IndexFunc(d.Items, func(def *ItemDef) bool { return def.Category == c })]
		it := &Item{Def: def, Glyph: def.Glyph, Equipped: worn, Known: true}
		g.Inventory = append(g.Inventory, it)
		return it
	}
	carry(CategoryWeapon, true)
	carry(CategoryShield, true)
	carry(CategoryBracelet, true)
	g.identified[carry(CategoryScroll, false).Def.ID] = true
	o := d.plainOnigiri()
	g.Inventory = append(g.Inventory, &Item{Def: o, Glyph: o.Glyph})
	return g, &Trap{Def: &TrapDef{ID: "test", Name: "罠", Effect: e, Strength: 1}, Pos: g.Player}
}

// lossEffects are the traps shown by suffers, and the color of each.
var lossEffects = map[TrapEffect]string{TrapHunger: hlFxFlame, TrapRust: hlFxFire, TrapRot: hlFxVenom, TrapCurse: hlFxVenom,
	TrapOnigiri: hlFxMagic, TrapForget: hlFxMagic, TrapStrip: hlFxArrow, TrapCrack: hlFxArrow,
	TrapSnare: hlFxArrow, TrapWeb: hlFxArrow, TrapSleep: hlFxCold, TrapSeal: hlFxMagic, TrapWhiff: hlFxArrow}

// TestTrapLosses: what such a trap takes or changes is shown beside the
// player, who stays there; the game is the same without it.
func TestTrapLosses(t *testing.T) {
	for e, group := range lossEffects {
		g, trap := lossGame(t, e)
		g.stageFull()
		g.spring(trap, true)
		g.crumble()
		if n := len(g.stage.frames) - maxFrames; n != lossSteps {
			t.Errorf("%s: %d frames: %q", e, n, g.Log)
			continue
		}
		colored := 0
		for i, f := range g.stage.frames[maxFrames:] {
			if !shows(f, glyphPlayer) {
				t.Errorf("%s: no player in the frame %d", e, i)
			}
			if len(f.Highlights[group]) > 0 {
				colored++
			}
		}
		if colored < 2 {
			t.Errorf("%s: %d frames in %s", e, colored, group)
		}
		if g.overlay != nil {
			t.Errorf("%s: the overlay stays", e)
		}
		bare, trap := lossGame(t, e)
		bare.stage = nil
		bare.spring(trap, true)
		if !slices.Equal(bare.Log, g.Log) || bare.Fullness != g.Fullness || !maps.Equal(bare.identified, g.identified) ||
			bare.rng.Uint64() != g.rng.Uint64() {
			t.Errorf("%s: the frames changed the game", e)
		}
	}
}

// TestTrapLossesGlyphs: it is what it was first, and what it is now last.
func TestTrapLossesGlyphs(t *testing.T) {
	g, trap := lossGame(t, TrapForget)
	was := g.Inventory[3].Glyph
	g.spring(trap, true)
	g.crumble()
	first, last := g.stage.frames[0], g.stage.frames[lossSteps-1]
	if !shows(first, was) || shows(first, glyphSensed) || shows(last, was) || !shows(last, glyphSensed) {
		t.Error("nothing forgotten")
	}
	g, trap = lossGame(t, TrapStrip)
	g.spring(trap, true)
	g.crumble()
	for _, it := range g.Inventory[:3] {
		if !shows(g.stage.frames[0], it.Glyph) || shows(g.stage.frames[lossSteps-1], it.Glyph) {
			t.Errorf("%s does not come off", it.Def.Name)
		}
	}
}

// TestTrapLossesNone: with nothing taken or changed, with a ward, blind, or
// by a trap of a state it is in, nothing is shown.
func TestTrapLossesNone(t *testing.T) {
	for e := range lossEffects {
		g, trap := lossGame(t, e)
		g.Inventory, g.Fullness, g.identified = nil, 0, map[string]bool{}
		g.Prevent = true
		g.Stuck, g.Whiff = 20, 20
		if e == TrapSnare {
			continue
		}
		if g.springShown(trap); len(g.stage.frames) != 0 {
			t.Errorf("%s with nothing: %d frames", e, len(g.stage.frames))
		}
		g, trap = lossGame(t, e)
		g.Blind = 5
		if g.springShown(trap); len(g.stage.frames) != 0 {
			t.Errorf("%s blind: %d frames", e, len(g.stage.frames))
		}
	}
	g, trap := lossGame(t, TrapRust)
	g.Inventory = append(g.Inventory, &Item{Def: &ItemDef{ID: "ward", Name: "サビよけの腕輪", Category: CategoryBracelet, Effect: EffectNoRust}, Equipped: true, Known: true})
	if g.springShown(trap); len(g.stage.frames) != 0 {
		t.Errorf("a ward: %d frames", len(g.stage.frames))
	}
}

// springShown sets the trap t off and shows what it did.
func (g *Game) springShown(t *Trap) {
	g.spring(t, true)
	g.crumble()
}

// TestTrapsAllShown: every trap has its frames, on the player and, where it
// does something to it, on a monster; none of one unseen.
func TestTrapsAllShown(t *testing.T) {
	for _, e := range trapEffects {
		g, trap := lossGame(t, e)
		g.springShown(trap)
		if len(g.stage.frames) == 0 {
			t.Errorf("%s: nothing shown", e)
		}
		for _, unseen := range []bool{false, true} {
			g, trap = lossGame(t, e)
			m := g.Monsters[0]
			trap.Pos, m.Invisible = m.Pos, unseen
			g.monsterSprings(m, trap)
			g.crumble()
			nothing := unseen && e != TrapMine && e != TrapBigMine ||
				slices.Contains([]TrapEffect{TrapHunger, TrapRust, TrapRot, TrapCurse, TrapSeal, TrapStrip, TrapCrack}, e)
			if n := len(g.stage.frames); (n == 0) != nothing {
				t.Errorf("%s, a monster unseen %v: %d frames", e, unseen, n)
			}
		}
	}
}

// TestMonstersAsTraps: what a monster does as a trap would is shown as by
// the trap; what several do before the player acts again, all at once.
func TestMonstersAsTraps(t *testing.T) {
	always := func(name AbilityName, values ...int) Ability { return Ability{Name: name, Values: values} }
	for name, c := range map[string]struct {
		e  TrapEffect
		do func(g *Game, m *Monster)
	}{
		"rust":   {TrapRust, func(g *Game, _ *Monster) { g.rust([]Category{CategoryWeapon}, 1) }},
		"curse":  {TrapCurse, func(g *Game, m *Monster) { g.curser(m, always(AbilityCurse, 100, curseAny, 1)) }},
		"rot":    {TrapRot, func(g *Game, m *Monster) { g.spoil(m, always(AbilityRot, 100, 1, 0)) }},
		"forget": {TrapForget, func(g *Game, m *Monster) { g.forgetBy(m, always(AbilityForget, 100, 1)) }},
		"strip":  {TrapStrip, func(g *Game, m *Monster) { g.stripBy(m, always(AbilityStrip, 100, 1, 1)) }},
		"starve": {TrapHunger, func(g *Game, m *Monster) { g.starve(m, always(AbilityHunger, 100, 20, 0)) }},
		"top":    {TrapHunger, func(g *Game, m *Monster) { g.starve(m, always(AbilityHunger, 100, 0, 10)) }},
		"web":    {TrapWeb, func(g *Game, _ *Monster) { g.webPlayer(5) }},
		"mute":   {TrapSeal, func(g *Game, _ *Monster) { g.afflict(MagicSeal) }},
		"sleep":  {TrapSleep, func(g *Game, m *Monster) { g.magicOnPlayer(MagicSleep, Point{-1, 0}, m) }},
		"whiff":  {TrapWhiff, func(g *Game, m *Monster) { g.magicOnPlayer(MagicWhiff, Point{-1, 0}, m) }},
	} {
		g, _ := lossGame(t, c.e)
		c.do(g, g.Monsters[0])
		g.finish(nil)
		if n := len(g.stage.frames); n != lossSteps {
			t.Errorf("%s: %d frames: %q", name, n, g.Log)
			continue
		}
		if !slices.ContainsFunc(g.stage.frames, func(f Frame) bool { return len(f.Highlights[lossEffects[c.e]]) > 0 }) {
			t.Errorf("%s: not as the trap", name)
		}
	}
	g, _ := lossGame(t, TrapRust)
	g.rust([]Category{CategoryWeapon}, 1)
	g.webPlayer(5)
	g.leaves(g.Monsters[0], leftDead)
	g.Monsters = nil
	if g.finish(nil); len(g.stage.frames) != crumbleSteps+lossSteps {
		t.Errorf("together: %d frames", len(g.stage.frames))
	}
}
