package rogue

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCompareBot: the run of a bot compared with the same bot has no
// difference; compared with the careful bot, the reckless one went down
// where the other would have explored on, and the report says so.
func TestCompareBot(t *testing.T) {
	d := cave()
	// The floors change with the data: the first seed whose reckless
	// bot went down where the careful one would not have, and did no
	// chore (the comparison asks the bot without them: a pot tried with
	// an arrow made a difference with itself, from 2026-12-16).
	var path, seed string
	var rp *Replay
	var self *Comparison
	for i := 0; ; i++ {
		if i == 10 {
			t.Fatal("no seed where the bots differ")
		}
		seed = fmt.Sprintf("compare%d", i)
		path = filepath.Join(t.TempDir(), "run.replay")
		rp = botRun(t, d, seed, path)
		c, err := CompareBot(rp, d, BotCareful)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(c.Diffs, func(df Difference) bool { return df.Player.Kind == "階段を降りる" }) {
			continue
		}
		if self, err = CompareBot(rp, d, BotReckless); err != nil {
			t.Fatal(err)
		}
		if len(self.Chores) == 0 {
			break
		}
	}
	n := self.Decisions
	if n < 50 || len(self.Diffs) != 0 || len(self.Chores) != 0 {
		t.Fatalf("with itself: %d differences in %d decisions: %+v, chores %v", len(self.Diffs), n, self.Diffs, self.Chores)
	}
	c, err := CompareBot(rp, d, BotCareful)
	if err != nil || c.Decisions != n {
		t.Fatalf("with the careful bot: %+v, want %d decisions (%v)", c, n, err)
	}
	diffs := c.Diffs
	if !slices.ContainsFunc(diffs, func(df Difference) bool {
		return df.Player.Kind == "階段を降りる" && df.Bot.Kind == "移動" && df.Depth >= 1 && df.MaxHP > 0
	}) {
		t.Errorf("no descent the careful bot would not have made: %+v", diffs)
	}
	lines, err := CompareReport(path, BotCareful)
	if err != nil || len(lines) < 6 ||
		lines[0] != "リプレイと Bot（careful）の比較  "+d.Name+"  シード "+seed ||
		!strings.HasPrefix(lines[1], "判断 ") || !slices.ContainsFunc(lines, func(l string) bool {
		return strings.Contains(l, "階段を降りる → 移動［")
	}) {
		t.Errorf("report (%v):\n%s", err, strings.Join(lines, "\n"))
	}

	// A replay of another version of the dungeon is refused.
	rp.Hash = "0"
	if _, err := CompareBot(rp, d, BotCareful); err == nil {
		t.Error("a replay of another dungeon is compared")
	}
}

// botRun plays the reckless bot down to 6F of d with seed, recorded in
// path, and returns the replay.
func botRun(t *testing.T, d *Dungeon, seed, path string) *Replay {
	t.Helper()
	g := NewGame(d, seed)
	rec, err := NewRecorder(path, g)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBot(BotReckless, 0)
	for n := 0; n < 20000 && g.Over == "" && g.Depth < 6; n++ {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		if events := g.takeEvents(); recorded(a) {
			if err := rec.Action(g.PlayTime(), a, args, events); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}
	rp, err := ReadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	return rp
}

// TestBotDecisionPot: a pot the bot puts an item in is named with the
// item (Muse's comparison showed "inventory［壺を試す］" only).
func TestBotDecisionPot(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	b := NewBot(BotCareful, 1)
	pot, grass := carry(g, "hozon", 0), carry(g, "yakusou", 0)
	action, _ := b.putIn(pot, grass)
	d := botDecision(g, b, action)
	if d.Kind != commandPutIn || d.With != g.Name(pot)+"に"+g.Name(grass) {
		t.Errorf("%+v", d)
	}
}

// TestCompareKinds: a step with an enemy in sight is named by the way it
// goes; a blow at nothing on the floor is a turn waited, one at a monster
// or a wall a blow; a step onto a trap found, or 踏む, is on a trap.
func TestCompareKinds(t *testing.T) {
	// (Rock above the corner: a wall to swing at.)
	g, r := roomGameWhere(t, 5, 5, func(g *Game) bool { return g.Level.At(g.Player.Add(Point{0, -1})) == TileRock })
	enemy := []Point{{r.X + 4, r.Y}}
	from := g.Player
	for to, want := range map[Point]string{
		{r.X + 1, r.Y}:     "近づく",
		{r.X + 1, r.Y + 1}: "近づく",
		{r.X, r.Y + 1}:     "横に動く",
		{r.X - 1, r.Y}:     "離れる",
		from:               "移動",
	} {
		if got := sideOf(decision{Kind: "移動"}, enemy, from, to).Kind; got != want {
			t.Errorf("step to %v: %s, want %s", to, got, want)
		}
	}
	if got := sideOf(decision{Kind: "移動"}, nil, from, Point{r.X + 1, r.Y}).Kind; got != "移動" {
		t.Errorf("no enemy: %s", got)
	}
	if got := sideOf(decision{Kind: "攻撃"}, enemy, from, from).Kind; got != "攻撃" {
		t.Errorf("a blow: %s", got)
	}

	g.Player, g.Facing = Point{r.X + 1, r.Y + 1}, "right"
	if !whiff(g) {
		t.Error("a blow at the floor is not a whiff")
	}
	place(g, g.Dungeon.Monster("nezumi1"), Point{r.X + 2, r.Y + 1})
	if whiff(g) {
		t.Error("a blow at a monster is a whiff")
	}
	g.Player, g.Facing = Point{r.X, r.Y}, "up"
	if whiff(g) {
		t.Error("a blow at a wall is a whiff")
	}

	trap := &Trap{Def: g.Dungeon.Trap("sabi"), Pos: Point{r.X + 1, r.Y}, Found: true}
	g.Traps = []*Trap{trap}
	if trapAhead(g, ReplayAction{Action: "move", Args: []string{"right"}}) != trap {
		t.Error("a step onto a trap found")
	}
	if trapAhead(g, ReplayAction{Action: "move", Args: []string{"down"}}) != nil {
		t.Error("a step beside it")
	}
	g.Player = trap.Pos
	if trapAhead(g, ReplayAction{Action: "foot"}) != trap {
		t.Error("踏む")
	}
	trap.Found = false
	if trapAhead(g, ReplayAction{Action: "foot"}) != nil {
		t.Error("a trap not found")
	}
}
