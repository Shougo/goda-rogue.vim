package rogue

import (
	"fmt"
	"strings"
	"testing"
)

// trap hides the trap id on p.
func trap(g *Game, id string, p Point) *Trap {
	t := &Trap{Def: g.Dungeon.Trap(id), Pos: p}
	g.Traps = append(g.Traps, t)
	return t
}

// ownIdle gives the trap t a definition of its own, with the chance idle
// of not going off (traps.txt 不発率; -1 for the rules').
func ownIdle(t *Trap, idle int) *Trap {
	d := *t.Def
	d.Idle = idle
	t.Def = &d
	return t
}

// ownVanish gives the trap t a definition of its own, with the chance
// vanish of going once it went off (traps.txt 消える率; -1 for the
// rules').
func ownVanish(t *Trap, vanish int) *Trap {
	d := *t.Def
	d.Vanish = vanish
	t.Def = &d
	return t
}

// trapGame is a game in a room, with nothing coming to bother the player.
func trapGame(t *testing.T) (*Game, Room) {
	t.Helper()
	g, r := roomGame(t, 6, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.SpawnTurns = 1 << 30 })
	g.HP, g.MaxHP = 100, 100
	// No tile known safe (the start of the floor may be in the room).
	clear(g.Safe)
	return g, r
}

func move(t *testing.T, g *Game, dir string) {
	t.Helper()
	if err := g.Do("move", []string{dir}); err != nil {
		t.Fatal(err)
	}
}

func TestPlaceTraps(t *testing.T) {
	for _, seed := range []string{"a", "b", "c", "d"} {
		g := NewGame(cave(), seed)
		c := g.Dungeon.counts(1)
		if n := len(g.Traps); n > c.MaxTrap {
			t.Errorf("%s: %d traps", seed, n)
		}
		for _, tr := range g.Traps {
			p := tr.Pos
			if !g.Level.At(p).Walkable() || p == g.Player || p == g.Stairs || tr.Found {
				t.Errorf("%s: a trap at %v", seed, p)
			}
			if _, ok := g.ItemAt(p); ok {
				t.Errorf("%s: a trap under an item at %v", seed, p)
			}
		}
	}
}

func TestSwingChecks(t *testing.T) {
	g, r := trapGame(t)
	g.Facing = "right"
	front := Point{r.X + 1, r.Y}
	tr := trap(g, "dokuya", front)
	if s, _ := g.glyph(front); s == glyphTrap {
		t.Fatal("a hidden trap shows")
	}
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if !tr.Found || g.Message != "空振りした。毒矢の罠を見つけた！" || g.Turn != 1 {
		t.Errorf("found %v, message %q, turn %d", tr.Found, g.Message, g.Turn)
	}
	if s, group := g.glyph(front); s != glyphTrap || group != hlTrap {
		t.Errorf("%q %q", s, group)
	}
	if g.IsSafe(front) {
		t.Error("a trap is safe")
	}

	// Nothing there: the tile is safe.
	g.Facing = "down"
	below := Point{r.X, r.Y + 1}
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if !g.IsSafe(below) {
		t.Error("a checked tile is not safe")
	}

	// A found trap does not go off (as the rule says).
	hp := g.HP
	move(t, g, "right")
	if g.Player != front || g.HP != hp || !strings.Contains(g.Message, "毒矢の罠がある。") {
		t.Errorf("at %v, HP %d, message %q", g.Player, g.HP, g.Message)
	}
	// Unless the rule says it does.
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.FoundTrapsSafe = false })
	move(t, g, "left")
	move(t, g, "right")
	if g.HP >= hp {
		t.Errorf("HP %d", g.HP)
	}
}

func TestTraps(t *testing.T) {
	for _, tc := range []struct {
		id    string
		check func(*Game, Point) string
	}{
		{"otoshiana", func(g *Game, _ Point) string {
			if g.Depth != 2 || g.HP > 95 {
				return "not fallen"
			}
			return ""
		}},
		{"jirai", func(g *Game, _ Point) string {
			if g.HP != 50 {
				return "HP not halved"
			}
			return ""
		}},
		{"dokuya", func(g *Game, _ Point) string {
			if g.HP != 95 || g.Strength != 7 || g.MaxStrength != 8 {
				return "not poisoned"
			}
			if !strings.Contains(g.Status(), "  ちから 7/8  ") {
				return "status " + g.Status()
			}
			return ""
		}},
		{"suimin", func(g *Game, _ Point) string {
			if g.Turn != 6 || !strings.Contains(g.Message, "目が覚めた。") {
				return "not slept"
			}
			return ""
		}},
		{"warp", func(g *Game, p Point) string {
			if g.Player == p {
				return "not warped"
			}
			return ""
		}},
		{"harahe", func(g *Game, _ Point) string {
			if g.Fullness != 90 {
				return "not hungry"
			}
			return ""
		}},
	} {
		g, r := trapGame(t)
		p := Point{r.X + 1, r.Y}
		tr := trap(g, tc.id, p)
		move(t, g, "right")
		if !tr.Found || !strings.Contains(g.Message, tr.Def.Name+"だ！") {
			t.Errorf("%s: message %q", tc.id, g.Message)
		}
		if msg := tc.check(g, p); msg != "" {
			t.Errorf("%s: %s: HP %d, turn %d, message %q", tc.id, msg, g.HP, g.Turn, g.Message)
		}
	}
}

func TestSnare(t *testing.T) {
	g, r := trapGame(t)
	trap(g, "torabasami", Point{r.X + 1, r.Y})
	move(t, g, "right")
	n := g.Stuck
	if n != 10 {
		t.Fatalf("stuck %d", n)
	}
	at := g.Player
	for i := range n {
		move(t, g, "right")
		if (g.Player != at) != (i == n) {
			t.Fatalf("moved after %d turns", i+1)
		}
	}
	if g.Stuck != 0 || !strings.Contains(g.Message, "抜け出した") {
		t.Errorf("stuck %d, message %q", g.Stuck, g.Message)
	}
	move(t, g, "right")
	if g.Player == at {
		t.Error("cannot move after the snare")
	}
}

func TestRust(t *testing.T) {
	g, r := trapGame(t)
	sword := carry(g, "tetsuken", 1)
	shield := carry(g, "kitate", 0)
	sword.Equipped, shield.Equipped = true, true
	trap(g, "sabi", Point{r.X + 1, r.Y})
	move(t, g, "right")
	if sword.Upgrade != 0 || shield.Upgrade != -1 {
		t.Errorf("upgrades %d %d", sword.Upgrade, shield.Upgrade)
	}
}

func TestDashStopsAtTraps(t *testing.T) {
	g, r := trapGame(t)
	// (Off the walls: there, an entrance stops it.)
	g.Player = Point{r.X, r.Y + 1}
	tr := trap(g, "harahe", Point{r.X + 3, r.Y + 1})
	tr.Found = true
	if err := g.Do("dash", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.Player != (Point{r.X + 2, r.Y + 1}) {
		t.Errorf("at %v, before a trap at %v", g.Player, tr.Pos)
	}

	// A hidden trap stops a dash when it goes off.
	g.Player = Point{r.X, r.Y + 1}
	hidden := trap(g, "harahe", Point{r.X + 2, r.Y + 1})
	if err := g.Do("dash", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.Player != hidden.Pos {
		t.Errorf("at %v, the trap at %v", g.Player, hidden.Pos)
	}
}

// TestStepOnPurpose sets off a found trap on purpose from the inventory.
func TestStepOnPurpose(t *testing.T) {
	g, r := trapGame(t)
	tr := trap(g, "harahe", Point{r.X + 1, r.Y})
	tr.Found = true
	move(t, g, "right")
	full := g.Fullness
	if !strings.Contains(g.Message, "腹減りの罠がある。") {
		t.Fatalf("the found trap went off: %q", g.Message)
	}
	// The trap is listed under the player, even with nothing carried.
	if err := g.Do("inventory", nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"罠 腹減りの罠 [足元]"}; strings.Join(g.Prompt.Choices, ",") != strings.Join(want, ",") {
		t.Fatalf("choices %q", g.Prompt.Choices)
	}
	turn := g.Turn
	chooseLabel(t, g, "罠 腹減りの罠 [足元]")
	chooseLabel(t, g, commandStep)
	if g.Fullness >= full || g.Turn != turn+1 {
		t.Errorf("fullness %d (was %d), turn %d", g.Fullness, full, g.Turn)
	}
}

// TestLookTraps lists the found traps in sight, with their kinds.
func TestLookTraps(t *testing.T) {
	g, r := trapGame(t)
	g.Monsters = nil
	trap(g, "jirai", Point{r.X + 2, r.Y}).Found = true
	trap(g, "warp", Point{r.X + 3, r.Y})
	if err := g.Do("look", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt == nil || len(g.Prompt.Choices) != 1 || !strings.HasPrefix(g.Prompt.Choices[0], "罠 地雷  ") {
		t.Fatalf("prompt %+v", g.Prompt)
	}
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if g.Message != "地雷："+trapTexts[TrapMine] {
		t.Errorf("message %q", g.Message)
	}
}

// TestNoTrapAtEntrances: no trap is hidden on a tile of a room next to a
// corridor (the way in and out), monster houses included.
func TestNoTrapAtEntrances(t *testing.T) {
	traps := 0
	for i := range 40 {
		g := specialGame(t, fmt.Sprint("entrance", i), func(c *FloorCounts) {
			c.MinTrap, c.MaxTrap, c.House = 20, 20, 50
		})
		for _, tr := range g.Traps {
			traps++
			if g.entrance(tr.Pos) {
				t.Fatalf("seed %d: a trap at the entrance %v", i, tr.Pos)
			}
		}
	}
	if traps == 0 {
		t.Fatal("no trap")
	}
}

// TestFootCommand: the foot command goes straight to what is under the player:
// the item, else a found trap; with no turn.
func TestFootCommand(t *testing.T) {
	g, r := trapGame(t)
	if err := g.Do("foot", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt != nil || g.Message != "足元には何もない。" {
		t.Fatalf("prompt %+v, message %q", g.Prompt, g.Message)
	}

	trap(g, "harahe", Point{r.X + 1, r.Y}).Found = true
	move(t, g, "right")
	turn, full := g.Turn, g.Fullness
	if err := g.Do("foot", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt == nil || g.Prompt.Title != "腹減りの罠 [足元]" || g.Turn != turn {
		t.Fatalf("prompt %+v, turn %d", g.Prompt, g.Turn-turn)
	}
	chooseLabel(t, g, commandStep)
	if g.Fullness >= full {
		t.Errorf("fullness %d, was %d", g.Fullness, full)
	}

	g, _ = trapGame(t)
	it := item(g, "yakusou", g.Player)
	if err := g.Do("foot", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt == nil || g.Prompt.Title != g.Label(it)+" [足元]" {
		t.Fatalf("prompt %+v", g.Prompt)
	}
	chooseLabel(t, g, commandPickUp)
	if len(g.Inventory) != 1 || g.Inventory[0] != it {
		t.Errorf("inventory %v, want the grass picked up", g.Inventory)
	}
}

// TestBigMine: a big mine leaves a quarter of the HP, of the player and of
// a monster.
func TestBigMine(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X, r.Y}
	g.HP, g.MaxHP = 100, 100
	g.spring(trap(g, "oogatajirai", Point{r.X + 1, r.Y}), true)
	if g.HP != 25 {
		t.Errorf("HP %d, want 25", g.HP)
	}
	g.HP = 1
	g.spring(trap(g, "oogatajirai", Point{r.X + 2, r.Y}), true)
	if g.HP != 1 {
		t.Errorf("HP %d at 1, want 1", g.HP)
	}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	m.HP = 40
	g.monsterSprings(m, trap(g, "oogatajirai", m.Pos))
	if m.HP != 10 {
		t.Errorf("monster HP %d, want 10", m.HP)
	}
}

// TestUnseenSpring: a monster the player does not see setting a trap off
// leaves it unknown (Shougo 2026-12-06: a trap never seen showed); seen,
// it is found.
func TestUnseenSpring(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	tr := trap(g, "otoshiana", m.Pos)
	tr.Found = false
	g.Blind = 10
	g.monsterSprings(m, tr)
	if tr.Found {
		t.Error("found unseen")
	}
}

// TestTrapIdleVanish: rules.txt 罠の不発率 keeps a trap walked onto from
// going off (found then), not one stepped on on purpose; 罠の消える率
// takes a trap that went off away, on the player and on a monster.
func TestTrapIdleVanish(t *testing.T) {
	g, r := trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapIdle = 100 })
	tr := ownIdle(trap(g, "harahe", Point{r.X + 1, r.Y}), -1)
	full := g.Fullness
	move(t, g, "right")
	if !tr.Found || g.Fullness != full || !strings.Contains(g.Message, "腹減りの罠を踏んだが、何も起こらなかった。") {
		t.Errorf("idle: found %v, fullness %d, message %q", tr.Found, g.Fullness, g.Message)
	}
	if !g.spring(tr, true) || g.Fullness >= full {
		t.Errorf("on purpose: fullness %d", g.Fullness)
	}
	if len(g.Traps) != 1 {
		t.Errorf("%d traps, want 1", len(g.Traps))
	}

	g, r = trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapVanish = 100; r.TrapIdle = 0 })
	tr = ownVanish(trap(g, "harahe", Point{r.X + 1, r.Y}), -1)
	move(t, g, "right")
	if g.TrapAt(tr.Pos) != nil || !strings.Contains(g.Message, "腹減りの罠は消えた。") {
		t.Errorf("not vanished: message %q", g.Message)
	}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	g.monsterSprings(m, ownVanish(trap(g, "dokuya", m.Pos), -1))
	if g.TrapAt(m.Pos) != nil {
		t.Error("not vanished under the monster")
	}

	// A monster walking onto it with the bracelet of the trapper.
	g, r = trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapIdle = 100 })
	m = place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	m.HP = 40
	g.monsterWalksOn(m, ownIdle(trap(g, "oogatajirai", m.Pos), -1))
	if m.HP != 40 {
		t.Errorf("monster HP %d, want 40", m.HP)
	}
}

// TestTrapOwnIdle: a trap's own 不発率 (traps.txt) wins over the rules'
// 罠の不発率, both ways.
func TestTrapOwnIdle(t *testing.T) {
	g, r := trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapIdle = 100 })
	full := g.Fullness
	ownIdle(trap(g, "harahe", Point{r.X + 1, r.Y}), 0)
	move(t, g, "right")
	if g.Fullness >= full {
		t.Errorf("own 0 under rules 100: fullness %d, want below %d", g.Fullness, full)
	}

	g, r = trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapIdle = 0 })
	full = g.Fullness
	tr := ownIdle(trap(g, "harahe", Point{r.X + 1, r.Y}), 100)
	move(t, g, "right")
	if !tr.Found || g.Fullness != full {
		t.Errorf("own 100 under rules 0: found %v, fullness %d, want %d", tr.Found, g.Fullness, full)
	}

	// traps.txt: - for the rules', a number of its own.
	d := cave()
	if n := d.Trap("harahe").Idle; n != -1 {
		t.Errorf("harahe 不発率 %d, want -1", n)
	}
	if n := d.Trap("otoshiana").Idle; n != 0 {
		t.Errorf("otoshiana 不発率 %d, want 0", n)
	}
}

// TestTrapOwnVanish: a trap's own 消える率 (traps.txt) wins over the
// rules' 罠の消える率, both ways.
func TestTrapOwnVanish(t *testing.T) {
	g, r := trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapVanish = 100; r.TrapIdle = 0 })
	tr := ownIdle(ownVanish(trap(g, "harahe", Point{r.X + 1, r.Y}), 0), 0)
	move(t, g, "right")
	if g.TrapAt(tr.Pos) == nil {
		t.Error("own 0 under rules 100: gone")
	}

	g, r = trapGame(t)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.TrapVanish = 0; r.TrapIdle = 0 })
	tr = ownIdle(ownVanish(trap(g, "harahe", Point{r.X + 1, r.Y}), 100), 0)
	move(t, g, "right")
	if g.TrapAt(tr.Pos) != nil {
		t.Error("own 100 under rules 0: still there")
	}

	d := cave()
	if n := d.Trap("harahe").Vanish; n != -1 {
		t.Errorf("harahe 消える率 %d, want -1", n)
	}
	if n := d.Trap("onigiriwana").Vanish; n != 0 {
		t.Errorf("onigiriwana 消える率 %d, want 0", n)
	}
}

// TestLaidTrapUnmarksSafe: a trap laid on a tile walked on before, by an
// enemy of 罠 or a scroll, takes away its color of the safe floor.
func TestLaidTrapUnmarksSafe(t *testing.T) {
	g, r := trapGame(t)
	g.Depth = 10
	g.Traps = nil
	for y := range r.H {
		for x := range r.W {
			g.markSafe(Point{r.X + x, r.Y + y})
		}
	}
	m := place(g, kind("karakuri1"), Point{r.X + 4, r.Y + 1})
	if !g.setTrap(m) {
		t.Fatal("no trap set")
	}
	if g.IsSafe(m.Pos) || g.Traps[0].Found {
		t.Error("the tile of the hidden trap is still safe")
	}
	if !g.IsSafe(Point{r.X + 5, r.Y + 1}) {
		t.Error("the tile next to it is not safe any more")
	}
	g.Player = Point{r.X + 1, r.Y + 1}
	g.moreTraps()
	if len(g.Traps) < 2 {
		t.Fatal("the scroll added no trap")
	}
	for _, tr := range g.Traps {
		if g.IsSafe(tr.Pos) {
			t.Errorf("a trap on the safe tile %v", tr.Pos)
		}
	}
}

// TestFootStairs: the foot command on the stairs offers to go down, as the
// action stairs of a player at the keys does: at no turn until chosen, and
// asking before it leaves an ally behind.
func TestFootStairs(t *testing.T) {
	open := func(g *Game) {
		t.Helper()
		if err := g.Do("foot", nil); err != nil {
			t.Fatal(err)
		}
		if g.Prompt == nil || g.Prompt.Title != "階段 [足元]" || strings.Join(g.Prompt.Choices, ",") != commandDescend {
			t.Fatalf("prompt %+v", g.Prompt)
		}
	}
	g, _ := trapGame(t)
	g.Stairs = g.Player
	turn, floor := g.Turn, g.Depth
	open(g)
	if g.Turn != turn || g.Depth != floor {
		t.Fatalf("looking: turns %d, floor %d", g.Turn-turn, g.Depth)
	}
	if err := g.Do("cancel", nil); err != nil {
		t.Fatal(err)
	}
	if g.Turn != turn || g.Depth != floor || g.Prompt != nil {
		t.Fatalf("cancelled: turns %d, floor %d, prompt %+v", g.Turn-turn, g.Depth, g.Prompt)
	}
	// The same as the action stairs: a turn, the next floor.
	open(g)
	chooseLabel(t, g, commandDescend)
	if g.Turn != turn+1 || g.Depth != floor+1 {
		t.Errorf("went: turns %d, floor %d", g.Turn-turn, g.Depth)
	}

	// An ally far off: asked first.
	g, _ = trapGame(t)
	g.Stairs = g.Player
	far := g.Level.Rooms[(g.Level.RoomAt(g.Player)+1)%len(g.Level.Rooms)].center()
	a := place(g, g.Dungeon.Monsters[0], far)
	a.Ally = true
	open(g)
	chooseLabel(t, g, commandDescend)
	if g.Depth != floor || g.Prompt == nil || !strings.Contains(g.Prompt.Title, a.Name+"がまだ来ていない") {
		t.Fatalf("not asked: floor %d, prompt %+v", g.Depth, g.Prompt)
	}
	chooseLabel(t, g, commandDescend)
	if g.Depth != floor+1 {
		t.Errorf("floor %d", g.Depth)
	}

	// A decoy is offered the same, and shows itself.
	g, _ = trapGame(t)
	g.Decoys = append(g.Decoys, Decoy{Pos: g.Player, Def: g.Dungeon.Monsters[0]})
	open(g)
	chooseLabel(t, g, commandDescend)
	if g.Depth != floor || len(g.Decoys) != 0 || !strings.Contains(g.Message, "だった！") {
		t.Errorf("decoy: floor %d, decoys %d, %q", g.Depth, len(g.Decoys), g.Message)
	}
}
