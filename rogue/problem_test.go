package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// solve starts the problem id and plays the actions (action, or action
// and an argument).
func solve(t *testing.T, id string, actions ...[]string) *Game {
	t.Helper()
	p, err := FindProblem(id, "")
	if err != nil {
		t.Fatal(err)
	}
	d, err := LoadBuiltin(StateDungeon(p.Text))
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewProblemGame(d, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actions {
		switch a[0] {
		case "use":
			// (use an item: its index and the command.)
			g.Do("inventory", nil)
			g.Do("choose", []string{a[1]})
			chooseLabel(t, g, a[2])
			continue
		}
		if err := g.Do(a[0], a[1:]); err != nil {
			t.Fatalf("%v: %v", a, err)
		}
	}
	return g
}

// TestProblems: the built-in problems are solved by their solutions.
func TestProblems(t *testing.T) {
	sets, err := ProblemSets("")
	if err != nil || len(sets) == 0 || sets[0].Name != "はじめての問題" || len(sets[0].Problems) < 8 {
		t.Fatalf("sets %v, %v", sets, err)
	}
	// 01: the grass of sleep thrown at the bear, then to the stairs.
	right := []string{"move", "right"}
	g := solve(t, "basics/01", []string{"turn", "right"},
		[]string{"use", "0", "投げる"},
		[]string{"move", "downright"}, right, right, right, right, right, []string{"stairs"})
	if g.Over != "問題を解いた" || !g.Cleared {
		t.Errorf("01: %q at %v, HP %d, log %q", g.Over, g.Player, g.HP, g.Log)
	}
	// Fighting it fails.
	g = solve(t, "basics/01", []string{"attack"}, []string{"attack"}, []string{"attack"})
	if g.Over == "" || g.Cleared {
		t.Errorf("01 fighting: %q", g.Over)
	}
	// 02: the tunnel from the third row.
	g = solve(t, "basics/02",
		[]string{"move", "down"}, []string{"move", "down"}, []string{"turn", "right"},
		[]string{"use", "0", "振る"},
		right, right, right, right, right, right, right, []string{"move", "downright"}, []string{"stairs"})
	if g.Over != "問題を解いた" {
		t.Errorf("02: %q at %v, log %q", g.Over, g.Player, g.Log)
	}
	// 03: 激減, then a blow; blows alone fail.
	g = solve(t, "basics/03", []string{"turn", "right"}, []string{"use", "0", "振る"}, []string{"attack"}, []string{"attack"})
	if g.Over != "問題を解いた" {
		t.Errorf("03: %q, log %q", g.Over, g.Log)
	}
	g = solve(t, "basics/03", []string{"turn", "right"}, []string{"attack"}, []string{"attack"}, []string{"attack"}, []string{"attack"})
	if g.Over == "" || g.Cleared {
		t.Errorf("03 by blows: %q, log %q", g.Over, g.Log)
	}
	// 04: 韋駄天草, then ten steps in five turns; walking fails.
	steps := [][]string{{"use", "0", "飲む"}}
	for range 10 {
		steps = append(steps, right)
	}
	g = solve(t, "basics/04", append(steps, []string{"stairs"})...)
	if g.Over != "問題を解いた" || g.Turn > 6 {
		t.Errorf("04: %q in %d turns, log %q", g.Over, g.Turn, g.Log)
	}
	g = solve(t, "basics/04", append(steps[1:], []string{"stairs"})...)
	if g.Over != "6ターンで解けなかった" {
		t.Errorf("04 walking: %q in %d turns", g.Over, g.Turn)
	}
	// 05: break the sparkling wall, out to the stairs.
	g = solve(t, "basics/05", right, right, []string{"attack"}, right, right, right, right, []string{"stairs"})
	if g.Over != "問題を解いた" {
		t.Errorf("05: %q at %v, log %q", g.Over, g.Player, g.Log)
	}
	// 06: in line with the 鼠 across the water, and a swap.
	g = solve(t, "basics/06", []string{"move", "down"}, []string{"move", "down"}, right, right,
		[]string{"use", "0", "振る"}, []string{"move", "upright"}, []string{"stairs"})
	if g.Over != "問題を解いた" {
		t.Errorf("06: %q at %v, log %q", g.Over, g.Player, g.Log)
	}
	// 07: 千里眼 tells the pillar of the staff; 激減, then blows.
	g = solve(t, "basics/07", []string{"use", "0", "読む"},
		[]string{"move", "downright"}, []string{"move", "down"}, right, []string{"turn", "down"}, []string{"attack"},
		[]string{"move", "down"}, right, right, right, right, right,
		[]string{"use", "0", "振る"}, []string{"attack"}, []string{"attack"}, []string{"attack"})
	if g.Over != "問題を解いた" {
		t.Errorf("07: %q at %v, HP %d, log %q", g.Over, g.Player, g.HP, g.Log)
	}
	// The other pillar: the other bear, and no staff.
	g = solve(t, "basics/07", right, right, []string{"turn", "down"}, []string{"attack"})
	if len(g.Monsters) != 2 {
		t.Errorf("07, the wrong pillar: %d monsters, log %q", len(g.Monsters), g.Log)
	}
	// 08: the goods, 大部屋 (the shopkeeper to the stairs), a swap with
	// it, and down: a thief.
	g = solve(t, "basics/08", []string{"move", "downright"}, right, []string{"pickup"}, []string{"use", "1", "読む"},
		[]string{"move", "downright"}, []string{"move", "downright"}, []string{"turn", "right"},
		[]string{"use", "1", "振る"}, []string{"stairs"})
	if g.Over != "問題を解いた" || !g.Shop.Robbed {
		t.Errorf("08: %q at %v, log %q", g.Over, g.Player, g.Log)
	}
	// Swapped out of the door with the goods, a thief kept from the
	// stairs: the guards come.
	g = solve(t, "basics/08", []string{"move", "downright"}, right, []string{"pickup"}, []string{"turn", "right"},
		[]string{"use", "2", "振る"})
	if !g.Shop.Robbed || g.Player != (Point{6, 2}) {
		t.Errorf("08 swapped out: robbed %v at %v, log %q", g.Shop.Robbed, g.Player, g.Log)
	}
	// The stairs before stealing are no goal.
	g = solve(t, "basics/08")
	g.Player = g.Stairs
	if g.Do("stairs", nil); g.Over != "" || g.Turn != 0 {
		t.Errorf("08, stairs before stealing: %q, %d", g.Over, g.Turn)
	}
	// The stairs of a problem of 全滅 are no goal.
	g = solve(t, "basics/03")
	g.Player = g.Stairs
	if g.Do("stairs", nil); g.Over != "" || g.Turn != 0 {
		t.Errorf("stairs of 全滅: %q, %d", g.Over, g.Turn)
	}
}

// TestProblemRules: a problem has no luck, nor wind, nor lingering, nor
// debug; its replay replays it; a pit fails it.
func TestProblemRules(t *testing.T) {
	g := solve(t, "basics/02")
	r := g.Dungeon.Rules
	if r.PlayerHitRate != 100 || r.MonsterThrowRate != 100 || !r.Fixed || g.debugAllowed() {
		t.Errorf("rules %+v", r)
	}
	if n := damage(g.rng, 40, 10, r); n != damage(g.rng, 40, 10, r) {
		t.Error("damage spread")
	}
	if !strings.Contains(strings.Join(g.Log, " "), "問題「壁の向こう」。") {
		t.Errorf("log %q", g.Log)
	}
	for range 3000 {
		g.Do("wait", nil)
	}
	if len(g.Monsters) != 0 || g.Wind != 0 {
		t.Errorf("monsters %d, wind %d", len(g.Monsters), g.Wind)
	}

	// Its replay.
	g = solve(t, "basics/01")
	path := filepath.Join(t.TempDir(), "p.replay")
	rec, err := NewRecorder(path, g)
	if err != nil {
		t.Fatal(err)
	}
	g.Do("attack", nil)
	rec.Action(g.PlayTime(), "attack", nil, g.takeEvents())
	rec.Close()
	rp, err := ReadReplay(path)
	if err != nil || rp.Problem == nil || rp.Problem.ID() != "basics/01" {
		t.Fatalf("replay %+v, %v", rp, err)
	}
	if _, err := rp.Play(g.Dungeon, len(rp.Actions)); err != nil {
		t.Errorf("replayed: %v", err)
	}

	// A pit fails it.
	g = solve(t, "basics/02")
	g.descend()
	if g.Over != "問題の階から落ちた" || g.Cleared {
		t.Errorf("pit: %q", g.Over)
	}

	// The user's problems; a broken one.
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mine"), 0o755)
	b, _ := builtinProblems.ReadFile("problems/basics/02.txt")
	os.WriteFile(filepath.Join(dir, "mine", "a.txt"), b, 0o644)
	if p, err := FindProblem("user/mine/a", dir); err != nil || p.Title != "壁の向こう" {
		t.Errorf("user's: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "mine", "b.txt"), []byte("問題\tX\n"), 0o644)
	sets, err := ProblemSets(dir)
	if err != nil {
		t.Fatal(err)
	}
	mine := sets[len(sets)-1]
	if len(mine.Problems) != 1 || len(mine.Broken) != 1 || !strings.Contains(mine.Broken[0].Error(), "b.txt") {
		t.Errorf("one broken: %d problems, %v", len(mine.Problems), mine.Broken)
	}
	if _, err := FindProblem("user/mine/a", dir); err != nil {
		t.Errorf("the good one by a broken one: %v", err)
	}
	if _, err := FindProblem("user/mine/b", dir); err == nil || !strings.Contains(err.Error(), "目標") {
		t.Errorf("the broken one: %v", err)
	}
}
