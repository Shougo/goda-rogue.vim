package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// shows says whether the frame f has glyph on its map (its first lines: the
// messages under it name the monsters).
func shows(f Frame, glyph string) bool {
	return strings.Contains(strings.Join(f.Lines[:15], "\n"), glyph)
}

// TestWarpPlayer: the player who warps goes in a column of light and comes
// down in another, on the tile the game put it, with and without a stage
// alike.
func TestWarpPlayer(t *testing.T) {
	for name, warp := range map[string]func(g *Game, m *Monster){
		"a trap":      func(g *Game, _ *Monster) { g.warp() },
		"a scroll":    func(g *Game, _ *Monster) { g.warpAway() },
		"a bolt":      func(g *Game, m *Monster) { g.magicOnPlayer(MagicWarp, Point{-1, 0}, m) },
		"an ability":  func(g *Game, m *Monster) { g.warpBy(m, Ability{Name: AbilityWarp, Values: []int{100, 0}}) },
		"a swap":      func(g *Game, m *Monster) { g.swapWith(m) },
		"a bracelet":  func(g *Game, _ *Monster) { g.leapNow() },
		"a scroll 迷子": func(g *Game, _ *Monster) { g.lost() },
		"many before": func(g *Game, _ *Monster) { g.stageFull(); g.warp() },
	} {
		g, m := fxGame(t, "kani1", Point{9, 4})
		from := g.Player
		warp(g, m)
		if g.Player == from {
			t.Errorf("%s: no warp", name)
			continue
		}
		frames := g.stage.frames
		if len(frames) < 2*warpSteps {
			t.Errorf("%s: %d frames", name, len(frames))
			continue
		}
		for i, f := range frames[len(frames)-2*warpSteps:] {
			if stands := i == 0 || i == 2*warpSteps-1; shows(f, glyphPlayer) != stands {
				t.Errorf("%s: the player in the frame %d: %v", name, i, !stands)
			}
			if len(f.Highlights[hlFxMagic]) == 0 {
				t.Errorf("%s: no light in the frame %d", name, i)
			}
		}
		if g.overlay != nil {
			t.Errorf("%s: the overlay stays", name)
		}
		bare, n := fxGame(t, "kani1", Point{9, 4})
		bare.stage = nil
		warp(bare, n)
		if bare.Player != g.Player || !slices.Equal(bare.Log, g.Log) {
			t.Errorf("%s: the frames changed the game", name)
		}
	}
	// Blind, nothing shows.
	g, _ := fxGame(t, "kani1", Point{9, 4})
	g.Blind = 5
	g.warp()
	if len(g.stage.frames) != 0 {
		t.Errorf("blind: %d frames", len(g.stage.frames))
	}
}

// leapNow is the bracelet of 転移 going off.
func (g *Game) leapNow() {
	it := &Item{Def: &ItemDef{ID: "leap", Name: "転移の腕輪", Category: CategoryBracelet, Effect: EffectLeap, Strength: 100}, Equipped: true, Known: true}
	g.Inventory = append(g.Inventory, it)
	g.leap()
}

// stageFull fills the stage to maxFrames.
func (g *Game) stageFull() {
	if g.stage != nil {
		g.stage.frames = make([]Frame, maxFrames)
	}
}

// TestWarpMonsters: monsters that warp go and come in the same frames; one
// out of sight in the end is only seen to go, one unseen not at all.
func TestWarpMonsters(t *testing.T) {
	g, m := fxGame(t, "kani1", Point{7, 4})
	o := *m
	o.Pos = Point{8, 5}
	g.Monsters = append(g.Monsters, &o)
	g.warpMonster(m, Point{4, 5})
	g.warpMonster(&o, Point{6, 5})
	if m.Pos != (Point{4, 5}) || o.Pos != (Point{6, 5}) {
		t.Fatal("not there")
	}
	g.finish(nil)
	if n := len(g.stage.frames); n != warpSteps {
		t.Fatalf("%d frames", n)
	}
	for i, f := range g.stage.frames {
		if shows(f, m.Glyph) != (i == 0 || i == warpSteps-1) || traced(f) == "" {
			t.Errorf("the frame %d:\n%s", i, strings.Join(f.Lines, "\n"))
		}
	}
	if g.finish(nil); len(g.stage.frames) != warpSteps {
		t.Error("twice")
	}

	g, m = fxGame(t, "kani1", Point{7, 4})
	m.Invisible = true
	g.warpMonster(m, Point{4, 5})
	if g.finish(nil); len(g.stage.frames) != 0 {
		t.Errorf("unseen: %d frames", len(g.stage.frames))
	}
}

// TestFall: the player falls down a pit on one floor and lands on the next;
// a monster is seen to fall.
func TestFall(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	pit := &Trap{Def: d.Traps[slices.IndexFunc(d.Traps, func(t *TrapDef) bool { return t.Effect == TrapPit })]}
	// (Both floors with the player in the lines shows looks at.)
	var g *Game
	for i := 0; ; i++ {
		g = NewGame(d, fmt.Sprint("fall", i))
		g.stage = &stage{size: Size{80, 24}}
		pit.Pos = g.Player
		if y := g.Player.Y; g.spring(pit, true) && max(y, g.Player.Y) < 14 || i == 100 {
			break
		}
	}
	if g.Depth != 2 {
		t.Fatalf("%dF", g.Depth)
	}
	frames := g.stage.frames
	if len(frames) != 2*warpSteps {
		t.Fatalf("%d frames", len(frames))
	}
	for i, f := range frames {
		if stands := i == 0 || i >= warpSteps+2; shows(f, glyphPlayer) != stands {
			t.Errorf("the player in the frame %d: %v", i, !stands)
		}
	}

	g, m := fxGame(t, "kani1", Point{7, 4})
	g.monsterSprings(m, &Trap{Def: pit.Def, Pos: m.Pos})
	g.finish(nil)
	if n := len(g.stage.frames); n != warpSteps {
		t.Fatalf("a monster: %d frames", n)
	}
	if !shows(g.stage.frames[0], m.Glyph) || shows(g.stage.frames[1], m.Glyph) || len(g.stage.frames[1].Highlights[hlRank+"1"]) == 0 {
		t.Error("a monster does not fall")
	}
}

// TestPoisonTrap: the arrow of a trap flies at the player, from its front,
// and its strength falls away from it; not when a ward keeps the strength.
// At a monster, it flies too.
func TestPoisonTrap(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Traps[slices.IndexFunc(d.Traps, func(t *TrapDef) bool { return t.Effect == TrapPoison })]
	spring := func(ward, staged bool) *Game {
		g, _ := fxGame(t, "kani1", Point{9, 4})
		g.Player, g.Facing, g.HP, g.MaxHP, g.Prevent = Point{5, 5}, "right", 50, 50, ward
		if !staged {
			g.stage = nil
		}
		g.spring(&Trap{Def: def, Pos: g.Player}, true)
		return g
	}
	for _, ward := range []bool{false, true} {
		g := spring(ward, true)
		want := traceSteps + 1
		if !ward {
			want += warpSteps
		}
		if n := len(g.stage.frames); n != want {
			t.Fatalf("ward %v: %d frames, want %d", ward, n, want)
		}
		for i, f := range g.stage.frames {
			if len(f.Highlights[hlFxVenom]) == 0 || !shows(f, glyphPlayer) {
				t.Errorf("ward %v: no venom, or no player, in the frame %d", ward, i)
			}
		}
		bare := spring(ward, false)
		if bare.HP != g.HP || bare.Strength != g.Strength || !slices.Equal(bare.Log, g.Log) {
			t.Errorf("ward %v: the frames changed the game", ward)
		}
	}
	g, m := fxGame(t, "kani1", Point{7, 4})
	g.monsterSprings(m, &Trap{Def: def, Pos: m.Pos})
	if n := len(g.stage.frames); n != traceSteps+1 {
		t.Errorf("a monster: %d frames", n)
	}
	g, m = fxGame(t, "kani1", Point{7, 4})
	m.Invisible = true
	g.monsterSprings(m, &Trap{Def: def, Pos: m.Pos})
	if n := len(g.stage.frames); n != 0 {
		t.Errorf("a monster unseen: %d frames", n)
	}
}

// TestPoison: whatever poison takes strength from the player is shown, and a
// monster poisoned; 毒草 thrown flies in the color of venom once known only.
func TestPoison(t *testing.T) {
	venom := func(g *Game) int {
		n := 0
		for _, f := range g.stage.frames {
			n += min(len(f.Highlights[hlFxVenom]), 1)
		}
		return n
	}
	g, _ := fxGame(t, "kani1", Point{9, 4})
	g.HP, g.MaxHP = 50, 50
	if g.poisoned(nil); venom(g) != warpSteps {
		t.Errorf("drunk: %d frames of venom", venom(g))
	}
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	for _, known := range []bool{false, true} {
		g, m := fxGame(t, "kani1", Point{6, 4})
		g.Facing = "right"
		g.Player = Point{3, 4}
		m.Attack = 10
		it := &Item{Def: d.Item("dokusou"), Known: known, Count: 1}
		g.Inventory = []*Item{it}
		g.Dungeon.Rules.PlayerThrowRate = 100
		g.throwItem(it)
		g.finish(nil)
		if g.poisonedCount() != 1 {
			t.Fatalf("known %v: it did not hit", known)
		}
		want := warpSteps
		if known {
			want += traceSteps + 1
		}
		if n := venom(g); n != want {
			t.Errorf("known %v: %d frames of venom, want %d", known, n, want)
		}
	}
}

// poisonedCount is how many monsters a poison has slowed.
func (g *Game) poisonedCount() int {
	n := 0
	for _, m := range g.Monsters {
		if m.Slowed > 0 {
			n++
		}
	}
	return n
}
