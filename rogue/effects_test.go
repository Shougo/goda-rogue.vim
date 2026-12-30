package rogue

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// fxGame is a game in the room of mapGame, with a stage and an enemy of id
// at p, awake.
func fxGame(t *testing.T, id string, p Point) (*Game, *Monster) {
	t.Helper()
	g := mapGame(t)
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	m := &Monster{Pos: p, Def: d.Monster(id)}
	if m.Def == nil {
		t.Fatalf("no monster %s", id)
	}
	m.Glyph, m.Name, m.Rank, m.HP, m.MaxHP = m.Def.Glyph, m.Def.Name, m.Def.Rank, 50, 50
	g.Monsters = []*Monster{m}
	g.stage = &stage{size: Size{80, 24}}
	return g, m
}

// traced returns the tiles with a trace in the frame f: the characters of
// each line that are in a group of the traces.
func traced(f Frame) string {
	var b strings.Builder
	for group, spans := range f.Highlights {
		if !strings.HasPrefix(group, "GodaRogueFx") {
			continue
		}
		for _, s := range spans {
			b.WriteString(f.Lines[s.Line-1][s.Col-1 : s.End-1])
		}
	}
	return b.String()
}

func TestTrace(t *testing.T) {
	g, m := fxGame(t, "kani1", Point{7, 4})
	g.showTrace(fxArrow, nil, g.Player, m.Pos)
	if n := len(g.stage.frames); n != traceSteps+1 {
		t.Fatalf("%d frames", n)
	}
	// It grows to the monster, which stays in sight.
	full := g.stage.frames[traceSteps-1]
	if got := traced(full); got != "⠶⠶⠶⠶⠶⠶⠶⠶" {
		t.Errorf("trace %q", got)
	}
	if first := traced(g.stage.frames[0]); len(first) == 0 || len(first) >= len(traced(full)) {
		t.Errorf("first frame %q", first)
	}
	if !strings.Contains(strings.Join(full.Lines, ""), m.Glyph) {
		t.Error("the trace covers the monster")
	}
	if g.overlay != nil {
		t.Error("the overlay stays")
	}
	// The screen after it has none.
	if s := g.Render(Size{80, 24}); traced(Frame{Lines: s.Lines, Highlights: s.Highlights}) != "" {
		t.Error("a trace on the screen")
	}
}

// TestTraceUnseen: what the player does not see shows no trace.
func TestTraceUnseen(t *testing.T) {
	for name, set := range map[string]func(g *Game, m *Monster){
		"blind":     func(g *Game, _ *Monster) { g.Blind = 5 },
		"invisible": func(_ *Game, m *Monster) { m.Invisible = true },
		"not seen":  func(g *Game, _ *Monster) { clear(g.Seen) },
		"no stage":  func(g *Game, _ *Monster) { g.stage = nil },
	} {
		g, m := fxGame(t, "kani1", Point{7, 4})
		set(g, m)
		g.showTrace(fxMagic, m, m.Pos, g.Player)
		if g.stage != nil && len(g.stage.frames) != 0 {
			t.Errorf("%s: %d frames", name, len(g.stage.frames))
		}
	}
}

func TestBlast(t *testing.T) {
	g, m := fxGame(t, "kani1", Point{6, 8})
	g.showBlast(m.Pos)
	if len(g.stage.frames) != 4 {
		t.Fatalf("%d frames", len(g.stage.frames))
	}
	for i, f := range g.stage.frames {
		if traced(f) == "" {
			t.Errorf("frame %d: nothing", i)
		}
	}
	// No more than maxFrames an action.
	for range 10 {
		g.showBlast(m.Pos)
	}
	if n := len(g.stage.frames); n != maxFrames {
		t.Errorf("%d frames", n)
	}
}

// TestTracesOfActions: the actions of the player and of the monsters leave
// theirs, by the "do" of the plugin.
func TestTracesOfActions(t *testing.T) {
	for _, c := range []struct {
		name, state string
		actions     [][]string
		group       string
	}{
		{"arrow", "持ち物\tkiya 数=5 装備\n敵\t7,1 kani1 眠り\n", [][]string{{"turn", "right"}, {"shoot"}}, hlFxArrow},
		{"mine", "罠\t2,1 jirai\n", [][]string{{"move", "right"}}, hlFxFire},
		{"dragon", "敵\t7,1 ryuu1\n", [][]string{{"wait"}, {"wait"}, {"wait"}, {"wait"}, {"wait"}, {"wait"}}, hlFxFire},
	} {
		text := "ダンジョン\tcave\n階\t12\n主人公\t1,1\nレベル\t30\nHP\t200/200\n" + c.state +
			"地形\n############\n#..........#\n#..........#\n#.........>#\n############\n"
		// (Its chances: some of the seeds do it.)
		found := false
		for range 20 {
			p := New()
			size := map[string]any{"width": 80, "height": 24}
			request(t, p, "start", map[string]any{"state": text}, size)
			for _, a := range c.actions {
				args := []any{}
				for _, s := range a[1:] {
					args = append(args, s)
				}
				s := request(t, p, "do", a[0], args, size)
				frames, _ := s["frames"].([]any)
				for _, f := range frames {
					hl, _ := f.(map[string]any)["highlights"].(map[string]any)
					found = found || hl[c.group] != nil
				}
				if p.game.stage != nil {
					t.Fatal("the stage stays")
				}
			}
			if found {
				break
			}
		}
		if !found {
			t.Errorf("%s: no trace", c.name)
		}
	}
}

// TestTracesChangeNothing: a run with the traces made is the same run. (By
// the floors, a run may have none: the next seed then.)
func TestTracesChangeNothing(t *testing.T) {
	made := 0
	play := func(seed string, st *stage) string {
		d, err := LoadBuiltin("far")
		if err != nil {
			t.Fatal(err)
		}
		g := NewGame(d, seed)
		g.DebugMode, g.Invincible = true, true
		if err := g.Do("debug", []string{debugFloor, "20"}); err != nil {
			t.Fatal(err)
		}
		g.stage = st
		p := &player{g: g, rng: rand.New(rand.NewPCG(1, 2)), stairs: 3}
		for range 400 {
			action, args := p.next()
			if err := g.Do(action, args); err != nil {
				t.Fatal(err)
			}
			if st != nil {
				made += len(st.frames)
				st.frames = nil
			}
		}
		g.stage = nil
		return strings.Join(g.Log, "\n") + screenText(g.Render(Size{80, 24}))
	}
	for i := 0; i < 20 && made == 0; i++ {
		seed := fmt.Sprintf("traces%d", i)
		if play(seed, nil) != play(seed, &stage{size: Size{80, 24}}) {
			t.Errorf("%s: the runs differ", seed)
		}
	}
	if made == 0 {
		t.Error("no traces were made")
	}
}

// TestMoves: who rushes, is pulled or blown away is seen on its way, a
// frame a tile up to moveSteps, and is in the end where the game put it,
// with and without a stage alike.
func TestMoves(t *testing.T) {
	where := func(f Frame, glyph string) string {
		for i, l := range f.Lines {
			if at := strings.Index(l, glyph); at >= 0 {
				return fmt.Sprint(i, " ", at)
			}
		}
		return ""
	}
	for name, c := range map[string]struct {
		id    string
		at    Point
		glyph string
		frame int
		do    func(g *Game, m *Monster)
	}{
		"rush, then the player flies": {"inoshishi1", Point{8, 4}, "", 5, func(g *Game, m *Monster) {
			a, _ := m.ability(AbilityCharge)
			g.Player = Point{5, 4}
			g.charge(m, a)
		}},
		"the player is pulled": {"kani1", Point{9, 4}, glyphPlayer, moveSteps, func(g *Game, m *Monster) {
			g.magicOnPlayer(MagicPull, Point{-1, 0}, m)
		}},
		"a monster is pulled": {"kani1", Point{6, 4}, "", 3, func(g *Game, m *Monster) {
			g.magicOn(m, MagicPull, Point{1, 0}, nil)
		}},
		"a monster is blown away": {"kani1", Point{3, 4}, "", moveSteps, func(g *Game, m *Monster) {
			g.fling(m, Point{1, 0}, true)
		}},
		"the player leaps": {"kani1", Point{9, 4}, glyphPlayer, moveSteps, func(g *Game, _ *Monster) {
			g.Facing = "right"
			g.leapTo()
		}},
	} {
		g, m := fxGame(t, c.id, c.at)
		g.HP, g.MaxHP = 500, 500
		c.do(g, m)
		frames := g.stage.frames
		if len(frames) != c.frame {
			t.Errorf("%s: %d frames, want %d", name, len(frames), c.frame)
			continue
		}
		glyph := c.glyph
		if glyph == "" {
			glyph = m.Glyph
		}
		if where(frames[0], glyph) == where(frames[1], glyph) || traced(frames[len(frames)-1]) == "" {
			t.Errorf("%s: it does not move, or has no wake", name)
		}
		bare, n := fxGame(t, c.id, c.at)
		bare.HP, bare.MaxHP = 500, 500
		bare.stage = nil
		c.do(bare, n)
		if bare.Player != g.Player || n.Pos != m.Pos || bare.HP != g.HP || n.HP != m.HP {
			t.Errorf("%s: the frames changed the game", name)
		}
	}
	// One unseen is not seen on its way.
	g, m := fxGame(t, "kani1", Point{3, 4})
	m.Invisible = true
	g.fling(m, Point{1, 0}, true)
	if len(g.stage.frames) != 0 {
		t.Errorf("unseen: %d frames", len(g.stage.frames))
	}
}

// TestCrumble: monsters defeated fall to pieces, all in the same frames, in
// the color of their rank; before the trace that comes next.
func TestCrumble(t *testing.T) {
	dots := func(f Frame, group string) int {
		n := 0
		for _, s := range f.Highlights[group] {
			for _, r := range f.Lines[s.Line-1][s.Col-1 : s.End-1] {
				if r > 0x2800 && r < 0x2900 {
					n += bits.OnesCount(uint(r - 0x2800))
				}
			}
		}
		return n
	}
	g, m := fxGame(t, "kani1", Point{7, 4})
	o := *m
	o.Pos, o.Rank = Point{7, 5}, 3
	g.Monsters = append(g.Monsters, &o)
	g.kill(m, nil, true, true)
	g.kill(&o, nil, true, true)
	g.crumble()
	if n := len(g.stage.frames); n != crumbleSteps {
		t.Fatalf("%d frames", n)
	}
	for _, group := range []string{hlRank + "1", hlRank + "3"} {
		last := 17
		for i, f := range g.stage.frames {
			n := dots(f, group)
			if n > last || i == 0 && n < 12 || i == crumbleSteps-1 && n > 5 {
				t.Errorf("%s: %d dots in the frame %d, %d before", group, n, i, last)
			}
			last = n
		}
	}
	if g.crumble(); len(g.stage.frames) != crumbleSteps {
		t.Error("twice")
	}

	g, m = fxGame(t, "kani1", Point{7, 4})
	g.kill(m, nil, true, true)
	g.showTrace(fxArrow, nil, g.Player, Point{7, 4})
	if n := len(g.stage.frames); n != crumbleSteps+traceSteps+1 || dots(g.stage.frames[0], hlRank+"1") == 0 {
		t.Errorf("%d frames, not first", n)
	}

	for name, set := range map[string]func(g *Game, m *Monster){
		"blind":     func(g *Game, _ *Monster) { g.Blind = 5 },
		"invisible": func(_ *Game, m *Monster) { m.Invisible = true },
		"no stage":  func(g *Game, _ *Monster) { g.stage = nil },
	} {
		g, m := fxGame(t, "kani1", Point{7, 4})
		set(g, m)
		g.kill(m, nil, true, true)
		if g.crumble(); g.stage != nil && len(g.stage.frames) > 0 {
			t.Errorf("%s: %d frames", name, len(g.stage.frames))
		}
	}
	// On another floor, or with the run over: none.
	g, m = fxGame(t, "kani1", Point{7, 4})
	g.kill(m, nil, true, true)
	g.Depth++
	if g.crumble(); len(g.stage.frames) > 0 {
		t.Error("on another floor")
	}
}

// TestGlint: money, a relic, a pillar and a sparkling wall glint as they come
// in sight, once.
func TestGlint(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	at := Point{7, 4}
	put := func(g *Game, set func(it *Item)) {
		it := &Item{Pos: at, Def: d.Item("doutanuki")}
		set(it)
		g.Items = append(g.Items, it)
	}
	money := d.Items[slices.IndexFunc(d.Items, func(i *ItemDef) bool { return i.Category == CategoryMoney })]
	count := func(f Frame, group string) int {
		n := 0
		for _, s := range f.Highlights[group] {
			for _, r := range f.Lines[s.Line-1][s.Col-1 : s.End-1] {
				if r > 0x2800 && r < 0x2900 {
					n += bits.OnesCount(uint(r - 0x2800))
				}
			}
		}
		return n
	}
	dots := map[string]int{}
	for name, c := range map[string]struct {
		set   func(g *Game)
		group string
	}{
		"money":     {func(g *Game) { put(g, func(it *Item) { it.Def = money }) }, hlSparkle},
		"blue":      {func(g *Game) { put(g, func(it *Item) { it.Relic = RelicBlue }) }, hlFxCold},
		"gold":      {func(g *Game) { put(g, func(it *Item) { it.Relic = RelicGold }) }, hlSparkle},
		"plain":     {func(g *Game) { put(g, func(*Item) {}) }, ""},
		"underfoot": {func(g *Game) { put(g, func(it *Item) { it.Relic, it.Pos = RelicBlue, g.Player }) }, ""},
		"unseen": {func(g *Game) {
			put(g, func(it *Item) { it.Relic = RelicBlue })
			g.Seen[at.Y*g.Level.W+at.X] = false
		}, ""},
		"blind": {func(g *Game) { put(g, func(it *Item) { it.Relic = RelicBlue }); g.Blind = 5 }, ""},
		"pillar": {func(g *Game) {
			g.Level.set(at, TileRock)
			g.Level.Hidden = map[Point]*Hidden{at: {Kind: HiddenPillar}}
		}, hlSparkle},
		"wall, from a doorway": {func(g *Game) {
			r := g.Level.Rooms[g.Level.RoomAt(at)]
			g.Level.Hidden = map[Point]*Hidden{{at.X, r.Y - 1}: {Kind: HiddenSparkle}}
			g.Player = Point{r.X - 1, at.Y}
			g.Level.set(g.Player, TileCorridor)
			g.look()
		}, hlSparkle},
	} {
		g, _ := fxGame(t, "kani1", Point{7, 5})
		g.Monsters = nil
		c.set(g)
		g.glint(nil)
		if c.group == "" {
			if len(g.stage.frames) > 0 {
				t.Errorf("%s: glints", name)
			}
			continue
		}
		if n := len(g.stage.frames); n != glintSteps {
			t.Errorf("%s: %d frames", name, n)
			continue
		}
		dots[name] = count(g.stage.frames[1], c.group)
		if dots[name] == 0 {
			t.Errorf("%s: no rays", name)
		}
		if g.glint(g.shiny()); len(g.stage.frames) != glintSteps {
			t.Errorf("%s: twice", name)
		}
	}
	if dots["money"] >= dots["gold"] {
		t.Errorf("money %d dots, a relic %d", dots["money"], dots["gold"])
	}
}
