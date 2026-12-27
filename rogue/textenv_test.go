package rogue

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// textPlay plays a run of TextEnv at random: travels to the edges and the
// stairs, moves, attacks, opens the inventory and chooses.
func textPlay(t *testing.T, e *TextEnv, rng *rand.Rand, n int) {
	t.Helper()
	dirs := clockwise
	for range n {
		if e.Game.Over != "" {
			return
		}
		var a []TextAction
		switch r := rng.IntN(10); {
		case e.Game.Prompt != nil && len(e.Game.Prompt.Choices) > 0:
			a = []TextAction{{Action: "choose", Args: []string{fmt.Sprint(rng.IntN(len(e.Game.Prompt.Choices)))}}}
		case r < 3:
			a = []TextAction{{Action: "travel", Args: []string{"stairs"}}, {Action: "stairs"}}
		case r < 5:
			obs := e.Observe()
			_, edge, ok := strings.Cut(obs, "unexplored edge (")
			if !ok {
				continue
			}
			xy, _, _ := strings.Cut(edge, ")")
			a = []TextAction{{Action: "travel", Args: []string{xy}}}
		case r < 7:
			a = []TextAction{{Action: "turn"}, {Action: "attack"}}
		case r < 8:
			a = []TextAction{{Action: "inventory"}}
		default:
			a = []TextAction{{Action: "move", Args: []string{dirs[rng.IntN(len(dirs))]}}}
		}
		e.Act(a)
	}
}

// A run of TextEnv replays as a replay file of the game: the same events
// (checked by Replay.Play), the same end.
func TestTextEnvReplay(t *testing.T) {
	d := rlCourse(t)
	deeper := false
	for k := range 6 {
		e := NewTextEnv(d, fmt.Sprint("text", k))
		textPlay(t, e, rand.New(rand.NewPCG(uint64(k), 7)), 400)
		deeper = deeper || e.Deepest() > 1
		var b strings.Builder
		if err := e.WriteReplay(&b); err != nil {
			t.Fatal(err)
		}
		rp, err := ParseReplay(strings.NewReader(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		base, _ := LoadBuiltin("gogo")
		g, err := rp.Play(base, len(rp.Actions))
		if err != nil {
			t.Fatalf("%s: %v", e.Game.Seed, err)
		}
		if g.Turn != e.Game.Turn || g.Depth != e.Game.Depth || g.Over != e.Game.Over || g.Player != e.Game.Player {
			t.Errorf("%s: replayed turn %d depth %d %q at %v, played turn %d depth %d %q at %v", e.Game.Seed,
				g.Turn, g.Depth, g.Over, g.Player, e.Game.Turn, e.Game.Depth, e.Game.Over, e.Game.Player)
		}
	}
	if !deeper {
		t.Error("no run went down the stairs")
	}
}

// Travel walks to a tile seen, by the tiles seen; one not seen is refused.
func TestTextEnvTravel(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "travel")
	g := e.Game
	// (No monster nor hidden trap in the way.)
	g.Monsters, g.Traps = nil, nil
	to := g.Player
	for x := g.Player.X + 1; g.Level.At(Point{x, g.Player.Y}).Walkable() && g.IsSeen(Point{x, g.Player.Y}); x++ {
		to = Point{x, g.Player.Y}
	}
	if to == g.Player {
		t.Skip("no floor to the right")
	}
	r := e.Act([]TextAction{{Action: "travel", Args: []string{fmt.Sprintf("%d,%d", to.X, to.Y)}}})
	if r.Done != 1 || g.Player != to {
		t.Errorf("travel to %v: %+v, at %v", to, r, g.Player)
	}
	r = e.Act([]TextAction{{Action: "travel", Args: []string{"0,0"}}})
	if r.Done != 0 || !strings.Contains(r.Stopped, "not a floor tile known") {
		t.Errorf("travel to 0,0: %+v", r)
	}
}

// textCorridor is a run in a floor of one corridor all seen, from (2,y)
// to (12,y) of the row y, and a way around it of 2*down more steps; the
// player stands at its left end.
func textCorridor(t *testing.T, down int) (*TextEnv, int) {
	t.Helper()
	e := NewTextEnv(rlCourse(t), "corridor")
	g := e.Game
	g.Monsters, g.Traps, g.Items = nil, nil, nil
	g.Level.Rooms = nil
	y := 5
	for i := range g.Level.Tiles {
		g.Level.Tiles[i] = TileRock
	}
	dig := func(p Point) { g.Level.set(p, TileCorridor) }
	for x := 2; x <= 12; x++ {
		dig(Point{x, y})
		dig(Point{x, y + down})
	}
	for dy := range down {
		dig(Point{2, y + dy})
		dig(Point{12, y + dy})
	}
	g.Player = Point{2, y}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	return e, y
}

// A trap found that never goes off does not close a corridor to travel.
func TestTextEnvTravelTrap(t *testing.T) {
	e, y := textCorridor(t, 0)
	g := e.Game
	g.Traps = []*Trap{{Def: g.Dungeon.Trap("warp"), Pos: Point{6, y}, Found: true}}
	go12 := []TextAction{{Action: "travel", Args: []string{fmt.Sprintf("12,%d", y)}}}
	if r := e.Act(go12); g.Player != (Point{12, y}) {
		t.Errorf("over a trap found: at %v, %+v", g.Player, r)
	}
	g.Player = Point{2, y}
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.FoundTrapsSafe = false })
	if r := e.Act(go12); g.Player != (Point{2, y}) || !strings.Contains(r.Stopped, "no known way") {
		t.Errorf("a trap found that goes off: at %v, %+v", g.Player, r)
	}
}

// Travel goes around an item by a short way, over it if the way around is
// long.
func TestTextEnvTravelItem(t *testing.T) {
	for _, c := range []struct {
		down int
		over bool
	}{{2, false}, {10, true}} {
		e, y := textCorridor(t, c.down)
		g := e.Game
		g.Inventory = nil
		g.Items = []*Item{{Def: g.Dungeon.Item("onigiri"), Pos: Point{6, y}}}
		e.Act([]TextAction{{Action: "travel", Args: []string{fmt.Sprintf("12,%d", y)}}})
		if got := len(g.Inventory) == 1; got != c.over {
			t.Errorf("%d down: picked up %v, want %v (at %v)", c.down, got, c.over, g.Player)
		}
	}
}

// An attack with a direction is refused: it would go where the player
// faces.
func TestTextEnvAttackDirection(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "direction")
	r := e.Act([]TextAction{{Action: "attack", Args: []string{"down"}}})
	if r.Done != 0 || !strings.Contains(r.Stopped, "turn first") || e.Game.Turn != 0 {
		t.Errorf("attack down: %+v, turn %d", r, e.Game.Turn)
	}
}

// The messages are news past the last the log keeps too.
func TestTextEnvLogFull(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "log")
	for i := range maxLog + 10 {
		e.Game.say(fmt.Sprint("m", i))
	}
	e.Observe()
	e.Game.say("news")
	if obs := e.Observe(); !strings.Contains(obs, "\nnews\n") || strings.Contains(obs, fmt.Sprint("m", maxLog+9)) {
		t.Errorf("the messages after a full log:\n%s", obs)
	}
}

// The observation numbers the choices of a prompt, and tells the
// messages once.
func TestTextEnvObserve(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "observe")
	obs := e.Observe()
	for _, want := range []string{"== status", "you are at (", "== mini-map", "== places to travel to"} {
		if !strings.Contains(obs, want) {
			t.Errorf("no %q in\n%s", want, obs)
		}
	}
	if strings.Contains(e.Observe(), "に着いた") {
		t.Error("a message told twice")
	}
	e.Act([]TextAction{{Action: "wait"}, {Action: "catalog"}})
	if obs := e.Observe(); e.Game.Prompt != nil && !strings.Contains(obs, "0: ") {
		t.Errorf("prompt choices not numbered:\n%s", obs)
	}
}

// A move into a wall says it did nothing, and stops the actions after it.
func TestTextEnvBlocked(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "blocked")
	g := e.Game
	g.Monsters = nil
	for _, name := range clockwise {
		if !g.canStep(Directions[name]) && g.MonsterAt(g.Player.Add(Directions[name])) == nil {
			r := e.Act([]TextAction{{Action: "dash", Args: []string{name}}, {Action: "wait"}})
			if r.Done != 1 || !strings.Contains(r.Stopped, "did nothing") || g.Turn != 0 {
				t.Errorf("dash %s into a wall: %+v, turn %d", name, r, g.Turn)
			}
			return
		}
	}
	t.Skip("no wall next to the player")
}

// A run resumed from its replay goes on as the run itself would, and its
// replay holds both parts.
func TestTextEnvResume(t *testing.T) {
	d := rlCourse(t)
	whole := NewTextEnv(d, "resume")
	first := NewTextEnv(d, "resume")
	textPlay(t, whole, rand.New(rand.NewPCG(3, 3)), 60)
	textPlay(t, first, rand.New(rand.NewPCG(3, 3)), 30)
	if first.Game.Over != "" {
		t.Skip("the run ended early")
	}
	var b strings.Builder
	if err := first.WriteReplay(&b); err != nil {
		t.Fatal(err)
	}
	e, err := ResumeTextEnv(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if e.Game.Turn != first.Game.Turn || e.Game.Player != first.Game.Player || e.Steps != first.Steps {
		t.Fatalf("resumed at turn %d %v step %d, the run at turn %d %v step %d",
			e.Game.Turn, e.Game.Player, e.Steps, first.Game.Turn, first.Game.Player, first.Steps)
	}
	b.Reset()
	e.Act([]TextAction{{Action: "wait"}, {Action: "travel", Args: []string{"stairs"}}})
	if err := e.WriteReplay(&b); err != nil {
		t.Fatal(err)
	}
	rp, err := ParseReplay(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := LoadBuiltin("gogo")
	g, err := rp.Play(base, len(rp.Actions))
	if err != nil {
		t.Fatal(err)
	}
	if g.Turn != e.Game.Turn || g.Player != e.Game.Player {
		t.Errorf("replayed turn %d %v, played turn %d %v", g.Turn, g.Player, e.Game.Turn, e.Game.Player)
	}
}

// An enemy next to the player shows as DANGER, and the actions go a turn
// at a time.
func TestTextEnvDanger(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "danger")
	g := e.Game
	if len(g.Monsters) == 0 {
		t.Skip("no monster")
	}
	m := g.Monsters[0]
	g.Monsters = []*Monster{m}
	for _, name := range clockwise {
		d := Directions[name]
		if g.canStep(d) {
			m.Pos, m.Dozing = g.Player.Add(d), false
			break
		}
	}
	next, fall := e.Danger()
	if next != 1 || fall < 1 || !strings.Contains(e.Observe(), "DANGER: 1 enemies") {
		t.Fatalf("danger %d %d", next, fall)
	}
	r := e.Act([]TextAction{{Action: "wait"}, {Action: "wait"}, {Action: "wait"}})
	if g.Over == "" && (r.Done != 1 || !strings.Contains(r.Stopped, "a turn at a time")) && !strings.Contains(r.Stopped, "HP went down") {
		t.Errorf("three waits beside an enemy: %+v", r)
	}
}

// Enemies whose blows do no damage (無敵) are not told to fell the player
// in 0 turns.
func TestTextEnvDangerNoDamage(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "danger")
	g := e.Game
	if len(g.Monsters) == 0 {
		t.Fatal("no monster")
	}
	m := g.Monsters[0]
	g.Monsters = []*Monster{m}
	for _, name := range clockwise {
		if d := Directions[name]; g.canStep(d) {
			m.Pos, m.Dozing = g.Player.Add(d), false
			break
		}
	}
	g.Unhurt = 5
	obs := e.Observe()
	if !strings.Contains(obs, "DANGER: 1 enemies next to you; their blows do you no damage now") || strings.Contains(obs, "your HP is 0") {
		t.Errorf("無敵 beside an enemy:\n%s", obs)
	}
}

// What is in sight and what is only remembered of the floor are told
// apart; and an item not seen, under a monster sensed, is not told.
func TestTextEnvSights(t *testing.T) {
	e := NewTextEnv(rlCourse(t), "sights")
	g := e.Game
	g.Monsters, g.Traps, g.Level.Hidden = nil, nil, nil
	var far []Point
	for y := range g.Level.H {
		for x := range g.Level.W {
			p := Point{x, y}
			if g.Level.At(p).Walkable() && !g.Visible(p) && p != g.Stairs {
				far = append(far, p)
			}
		}
	}
	var near Point
	for _, name := range clockwise {
		if d := Directions[name]; g.canStep(d) && g.Player.Add(d) != g.Stairs {
			near = g.Player.Add(d)
			break
		}
	}
	if len(far) < 2 || near == (Point{}) {
		t.Fatal("no room for the items")
	}
	at := func(p Point) *Item { return g.newItemOf(g.rng, g.Dungeon.Item("onigiri"), p) }
	remembered, unseen := far[0], far[len(far)-1]
	g.Items = []*Item{at(near), at(remembered), at(unseen)}
	for i := range g.Seen {
		g.Seen[i] = false
	}
	for _, p := range []Point{near, remembered} {
		i, _ := g.index(p)
		g.Seen[i] = true
	}
	split := func() (now, before string) {
		obs := e.Observe()
		_, rest, ok := strings.Cut(obs, "== in sight now")
		if !ok {
			t.Fatalf("no sights:\n%s", obs)
		}
		rest, _, _ = strings.Cut(rest, "== places")
		now, before, _ = strings.Cut(rest, "== seen before")
		return now, before
	}
	coord := func(p Point) string { return fmt.Sprintf("(%d,%d)", p.X, p.Y) }
	now, before := split()
	if !strings.Contains(now, coord(near)) || strings.Contains(now, coord(remembered)) {
		t.Errorf("in sight now: %s", now)
	}
	if !strings.Contains(before, coord(remembered)) || strings.Contains(before, coord(near)) {
		t.Errorf("seen before: %s", before)
	}

	// 千里眼 senses a monster over the item not seen: the monster only.
	m := newMonster(g.Dungeon.Monsters[0])
	m.Pos = unseen
	g.Monsters, g.Seer = []*Monster{m}, true
	now, before = split()
	if n := strings.Count(now+before, coord(unseen)); n != 1 {
		t.Errorf("%d sights at the monster sensed, want it alone: %s%s", n, now, before)
	}
}

// The memo line counts the turns rested on the floor, and tells the
// turns the fullness lasts: fewer after turns pass.
func TestTextEnvMemo(t *testing.T) {
	// (A seed whose start gear has no seal of 腹 nor 重: as the plain
	// hunger.)
	var e *TextEnv
	for i := 0; e == nil || e.Game.sealShare(SealNoHunger) > 0 || e.Game.sealShare(SealHeavy) > 0; i++ {
		e = NewTextEnv(rlCourse(t), fmt.Sprint("memo", i))
	}
	full := e.Game.fullnessTurns()
	if want := e.Game.Dungeon.Rules.HungerTurns * e.Game.Fullness; full < want-e.Game.Dungeon.Rules.HungerTurns || full > want {
		t.Errorf("fullness lasts %d turns, want about %d", full, want)
	}
	// (No monster to stop the waits.)
	e.Game.Monsters = nil
	e.Act([]TextAction{{Action: "wait"}, {Action: "wait"}, {Action: "wait"}})
	obs := e.Observe()
	if !strings.Contains(obs, "memo: 3 turns on this floor, 3 of them resting") {
		t.Errorf("no memo of 3 turns rested in:\n%s", obs)
	}
	if !strings.Contains(obs, "next wind") || !strings.Contains(obs, "runs out in about") {
		t.Errorf("no wind or fullness in the memo:\n%s", obs)
	}
}
