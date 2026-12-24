package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestAllyFights: an ally that follows stays by the player and strikes
// an enemy next to it, or goes to one near the player (allyJoinReach); a
// free one goes for an awake enemy it sees, and lets a sleeping one
// sleep.
func TestAllyFights(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	a.Ally = true
	e := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1})
	g.act(a)
	if a.Pos != (Point{r.X + 1, r.Y + 1}) {
		t.Errorf("following, the ally went to %v", a.Pos)
	}
	a.Order = OrderFree
	g.act(a)
	if d := chebyshev(a.Pos, e.Pos); d != 3 {
		t.Errorf("free, the ally at %v, %d from the enemy: want a step toward it", a.Pos, d)
	}
	a.Order = OrderFollow
	a.Pos = Point{r.X + 4, r.Y + 1}
	hp := e.HP
	for range 20 {
		if e.HP < hp || !slices.Contains(g.Monsters, e) {
			break
		}
		g.act(a)
	}
	if e.HP == hp && slices.Contains(g.Monsters, e) {
		t.Errorf("the ally never hit the enemy next to it")
	}

	// An awake enemy near the player: the ally that follows goes to it.
	g, r = roomGame(t, 8, 3)
	a = place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	a.Ally = true
	e = place(g, kind("nezumi1"), Point{r.X + 2, r.Y + allyJoinReach})
	e.HP, e.MaxHP = 9999, 9999
	g.act(a)
	if d := chebyshev(a.Pos, e.Pos); d > 1 {
		t.Errorf("following, the ally at %v, %d from the enemy near the player: want it next to it", a.Pos, d)
	}

	// A sleeping enemy: the ally stays with the player.
	g, r = roomGame(t, 8, 3)
	a = place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	a.Ally = true
	place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1}).Dozing = true
	g.act(a)
	if a.Pos != (Point{r.X + 1, r.Y + 1}) {
		t.Errorf("ally at %v, want it staying next to the player", a.Pos)
	}
}

// TestAllyHitRate: an ally attacks at the dungeon's 仲間の命中, and an
// enemy attacks the ally at 敵の命中.
func TestAllyHitRate(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	d := *g.Dungeon
	d.Rules.AllyHitRate, d.Rules.MonsterHitRate = 0, 100
	g.Dungeon = &d
	a := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	a.Ally = true
	a.HP, a.MaxHP = 9999, 9999
	e := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	e.HP, e.MaxHP = 9999, 9999
	for range 20 {
		g.hitMonster(a, e)
		g.hitMonster(e, a)
	}
	if e.HP != 9999 {
		t.Errorf("the ally hit at 仲間の命中 0: enemy HP %d", e.HP)
	}
	if a.HP == 9999 {
		t.Error("the enemy never hit the ally at 敵の命中 100")
	}
	d.Rules.AllyHitRate = 100
	g.hitMonster(a, e)
	if e.HP == 9999 {
		t.Error("the ally missed at 仲間の命中 100")
	}
}

// AllyHitRate defaults to 敵の命中 in a dungeon without 仲間の命中.
func TestAllyHitRateDefault(t *testing.T) {
	if r := frozen(t).Rules; r.AllyHitRate != r.MonsterHitRate {
		t.Errorf("仲間の命中 %d, want 敵の命中 %d", r.AllyHitRate, r.MonsterHitRate)
	}
}

// wave waves a staff of the kind id, with charges, to the player's front.
func wave(t *testing.T, g *Game, id string) {
	t.Helper()
	it := carry(g, id, 0)
	it.Charges = 2
	command(t, g, it, commandWave)
}

// TestRecruit: a staff of 仲間 makes the monster it hits an ally, up to
// the dungeon's limit; not a shopkeeper.
func TestRecruit(t *testing.T) {
	g, r := roomGame(t, 10, 3)
	g.Monsters = nil
	g.HP, g.MaxHP = 9999, 9999
	g.Facing = "right"
	limit := g.Dungeon.Rules.MaxAllies
	if limit != 3 {
		t.Fatalf("the cave's limit is %d, want 3", limit)
	}
	for i := range limit {
		m := place(g, kind("oni1"), Point{r.X + 2 + i, r.Y})
		m.Dozing = true
		// (Each one in the front row, behind those recruited: move the
		// recruited ones out of the bolt's way.)
		for _, a := range g.allies() {
			a.Pos = Point{r.X + 2 + i, r.Y + 2}
			a.Order = OrderWait
		}
		wave(t, g, "nakama")
		if !m.Ally || m.Dozing || !strings.Contains(g.Message, m.Name+"が仲間になった！") {
			t.Fatalf("ally %v, dozing %v, %q", m.Ally, m.Dozing, g.Message)
		}
	}
	g.allies()[0].Pos, g.allies()[1].Pos, g.allies()[2].Pos = Point{r.X + 5, r.Y + 2}, Point{r.X + 6, r.Y + 2}, Point{r.X + 7, r.Y + 2}
	e := place(g, kind("oni1"), Point{r.X + 3, r.Y})
	e.Dozing = true
	wave(t, g, "nakama")
	if e.Ally || !strings.Contains(g.Message, "これ以上仲間を連れて行けない。") {
		t.Errorf("a fourth ally %v, %q", e.Ally, g.Message)
	}

	g, r = roomGame(t, 10, 3)
	g.Monsters = nil
	g.Facing = "right"
	k := place(g, g.Dungeon.Shops[0].Keeper, Point{r.X + 2, r.Y})
	k.Keeper = true
	wave(t, g, "nakama")
	if k.Ally || !strings.Contains(g.Message, "には効かなかった。") {
		t.Errorf("a shopkeeper ally %v, %q", k.Ally, g.Message)
	}
}

// TestOrders: looking at an ally asks what to tell it; told to wait it
// stays, free it goes for a far enemy; a sealed mouth gives no orders.
func TestOrders(t *testing.T) {
	order := func(g *Game, o Order) {
		t.Helper()
		if err := g.Do("look", nil); err != nil {
			t.Fatal(err)
		}
		if err := g.Do("choose", []string{"0"}); err != nil {
			t.Fatal(err)
		}
		if g.Prompt == nil || !strings.HasPrefix(g.Prompt.Choices[0], "ついてきて [今]：") {
			t.Fatalf("prompt %+v", g.Prompt)
		}
		chooseOrder(t, g, string(o))
	}
	g, r := roomGame(t, 12, 3)
	g.Monsters = nil
	a := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	a.Ally = true
	// The prompt tells its status.
	g.Do("look", nil)
	g.Do("choose", []string{"0"})
	if want := fmt.Sprintf("鼠：ランク1  通常  仲間 Lv1  HP %d/%d  攻撃 %d  防御 %d  経験値 0（次まで %d）  命令：ついてきて",
		a.HP, a.MaxHP, a.Attack, a.Defense, g.Dungeon.Growth[a.Def.Growth][0].EXP); g.Prompt == nil || g.Prompt.Title != want {
		t.Fatalf("prompt %+v, want the title %q", g.Prompt, want)
	}
	g.Prompt = nil
	turn := g.Turn
	order(g, OrderWait)
	if a.Order != OrderWait || g.Turn != turn || !strings.Contains(g.Message, "鼠に「待って」と伝えた。") {
		t.Fatalf("order %q, turns %d, %q", a.Order, g.Turn-turn, g.Message)
	}
	g.Player = Point{r.X + 8, r.Y + 2}
	g.act(a)
	if a.Pos != (Point{r.X + 1, r.Y}) {
		t.Errorf("told to wait, it went to %v", a.Pos)
	}
	// Free: it goes for an enemy far from the player.
	g.Player = Point{r.X, r.Y + 2}
	e := place(g, kind("nezumi1"), Point{r.X + 10, r.Y})
	g.act(a)
	if a.Pos != (Point{r.X + 1, r.Y}) {
		t.Errorf("waiting, it went for a far enemy: %v", a.Pos)
	}
	a.Order = OrderFree
	g.act(a)
	if chebyshev(a.Pos, e.Pos) != 8 {
		t.Errorf("free, it is at %v: want a step to the enemy", a.Pos)
	}

	g, r = roomGame(t, 12, 3)
	g.Monsters = nil
	a = place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	a.Ally = true
	g.Sealed = true
	g.Do("look", nil)
	g.Do("choose", []string{"0"})
	if g.Prompt != nil || !strings.Contains(g.Message, "口が封じられていて命令できない。") {
		t.Errorf("prompt %+v, %q", g.Prompt, g.Message)
	}
}

// TestAlliesComeAlong: the allies next to the player, in its room or at
// an entrance of it go down the stairs with it, one told to wait
// following again; one farther stays behind.
func TestAlliesComeAlong(t *testing.T) {
	g, r := roomGame(t, 12, 3)
	g.Monsters = nil
	near := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	far := place(g, kind("nezumi2"), Point{r.X + 10, r.Y + 2})
	far.Order = OrderWait
	// A tile at an entrance of the room, and one farther out.
	room := g.Level.RoomAt(g.Player)
	door, out := Point{-1, -1}, Point{-1, -1}
	for i, tile := range g.Level.Tiles {
		p := Point{i % g.Level.W, i / g.Level.W}
		if !tile.Walkable() || g.Level.RoomAt(p) == room {
			continue
		}
		by := false
		for _, d := range around {
			by = by || g.Level.RoomAt(p.Add(d)) == room && g.clearFrom(p, d)
		}
		if by {
			door = p
		} else {
			out = p
		}
	}
	if door.X < 0 || out.X < 0 {
		t.Fatalf("no entrance (%v) or no tile farther (%v)", door, out)
	}
	entering := place(g, kind("nezumi1"), door)
	left := place(g, kind("nezumi3"), out)
	near.Ally, far.Ally, entering.Ally, left.Ally = true, true, true, true
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MaxAllies = 4 })
	if !g.comesAlong(near) || !g.comesAlong(far) || !g.comesAlong(entering) || g.comesAlong(left) {
		t.Fatalf("come along: near %v, far %v, entering %v, left %v", g.comesAlong(near), g.comesAlong(far), g.comesAlong(entering), g.comesAlong(left))
	}
	g.descend()
	// (As many as there are free tiles next to the player on the new
	// floor.)
	as := g.allies()
	if len(as) < 2 || slices.Contains(as, left) {
		t.Fatalf("%d allies came along", len(as))
	}
	for _, a := range as {
		if chebyshev(a.Pos, g.Player) != 1 || a.order() != OrderFollow {
			t.Errorf("%s at %v (the player at %v), order %s", a.Name, a.Pos, g.Player, a.order())
		}
	}
}

// TestAlliesRegen: an ally restores 1 HP every 回復ターン turns, an enemy
// does not.
func TestAlliesRegen(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("nezumi4"), Point{r.X + 3, r.Y})
	a.Ally = true
	e := place(g, kind("nezumi4"), Point{r.X + 6, r.Y + 2})
	a.HP, e.HP = 1, 1
	for range 2 * g.Dungeon.Rules.RegenTurns {
		g.alliesRegen()
	}
	if a.HP != 3 || e.HP != 1 {
		t.Errorf("ally %d, enemy %d", a.HP, e.HP)
	}
	a.HP = a.MaxHP
	g.alliesRegen()
	if a.HP != a.MaxHP {
		t.Errorf("over its max: %d", a.HP)
	}
}

// TestPart: 別れる, in the orders, takes a turn and the ally leaves the
// dungeon; 仲間を失わない starts with a 鼠, refuses parting with the last
// ally, and fails as one is defeated or left behind.
func TestPart(t *testing.T) {
	part := func(g *Game) {
		t.Helper()
		g.Do("look", nil)
		g.Do("choose", []string{"0"})
		if g.Prompt == nil || !strings.HasPrefix(g.Prompt.Choices[len(g.Prompt.Choices)-1], partChoice) {
			t.Fatalf("prompt %+v", g.Prompt)
		}
		chooseOrder(t, g, partChoice)
	}
	g, r := roomGame(t, 12, 3)
	g.Monsters = nil
	a := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	a.Ally = true
	turn := g.Turn
	part(g)
	if g.Turn != turn+1 || len(g.allies()) != 0 || !strings.Contains(g.Message, "鼠と別れた。") {
		t.Fatalf("turns %d, allies %d, %q", g.Turn-turn, len(g.allies()), g.Message)
	}

	// 仲間を失わない.
	g = challenged(t, "仲間を失わない")
	g.Monsters = nil
	c := g.Challenge
	if err := g.takeChallenge(c); err != nil || len(g.allies()) != 1 || g.allies()[0].Def.ID != "nezumi1" {
		t.Fatalf("the first ally: %v, %d", err, len(g.allies()))
	}
	turn = g.Turn
	part(g)
	if g.Turn != turn || len(g.allies()) != 1 || !strings.Contains(g.Message, "最後の仲間とは別れられない。") {
		t.Errorf("parted with the last: %q", g.Message)
	}
	b := place(g, kind("nezumi1"), g.allies()[0].Pos.Add(Point{0, 1}))
	b.Ally = true
	part(g)
	if len(g.allies()) != 1 || g.Over != "" {
		t.Errorf("two: allies %d, over %q", len(g.allies()), g.Over)
	}
	g.kill(g.allies()[0], nil, false, true)
	if g.Over != "縛りを破った（鼠が倒れた）" {
		t.Errorf("defeated: %q", g.Over)
	}

	g = challenged(t, "仲間を失わない")
	g.Monsters = nil
	g.takeChallenge(g.Challenge)
	// (In a room of its own: it does not come along.)
	a = g.allies()[0]
	for _, r := range g.Level.Rooms {
		if p := (Point{r.X, r.Y}); !r.Dummy && g.Level.RoomAt(p) != g.Level.RoomAt(g.Player) {
			a.Pos = p
			break
		}
	}
	if g.comesAlong(a) {
		t.Fatal("the ally comes along")
	}
	g.descend()
	if !strings.HasPrefix(g.Over, "縛りを破った（鼠を置いていった") {
		t.Errorf("left: %q", g.Over)
	}
	if _, err := NewChallenge("x", "X", "仲間を失わない:nothing"); err != nil {
		t.Error(err)
	}
	if c, _ := NewChallenge("x", "X", "仲間を失わない:nothing"); c.checkFor(g.Dungeon) == nil {
		t.Error("no such monster")
	}
}

// TestAllyDodgesLines: an ally that follows steps off the line of an
// enemy that shoots from afar, and stays by the player.
func TestAllyDodgesLines(t *testing.T) {
	g, r := roomGame(t, 10, 5)
	g.Monsters = nil
	g.Player = Point{r.X + 1, r.Y + 2}
	a := place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 2})
	a.Ally = true
	place(g, kind("shashu1"), Point{r.X + 8, r.Y + 2})
	g.act(a)
	if a.Pos.Y == r.Y+2 || chebyshev(a.Pos, g.Player) > 2 {
		t.Errorf("the ally at %v: want it off the line, by the player at %v", a.Pos, g.Player)
	}
	// Off the line, it stays.
	at := a.Pos
	g.act(a)
	if a.Pos != at && chebyshev(a.Pos, g.Player) > 1 {
		t.Errorf("the ally went to %v", a.Pos)
	}
}

// TestAlliesAllArrive: every ally that comes along is on the next floor,
// by the player, also where all the tiles next to it are taken (a corner,
// a maze, among monsters and items: they vanished without a word).
func TestAlliesAllArrive(t *testing.T) {
	d, err := LoadBuiltin("nakama")
	if err != nil {
		t.Fatal(err)
	}
	lost, floors, crowded := 0, 0, 0
	for i := range 10 {
		g := NewGame(d, fmt.Sprint("arrive", i))
		for g.Depth < d.Floors {
			g.Monsters = nil
			var along []*Monster
			for range 3 {
				p, ok := g.freeNear()
				if !ok {
					t.Fatalf("seed %d, %dF: no free tile", i, g.Depth)
				}
				a := place(g, kind("nezumi1"), p)
				a.Ally = true
				along = append(along, a)
			}
			g.Shop = nil
			for _, a := range along {
				// (Whatever the way down: they are taken along.)
				a.Pos = g.Player.Add(Point{1, 0})
			}
			g.descend()
			floors++
			for _, a := range along {
				steps := -1
				if slices.Contains(g.Monsters, a) {
					j, _ := g.index(a.Pos)
					steps = g.distances(g.Player, false)[j]
				}
				switch {
				case steps < 0:
					lost++
				case chebyshev(a.Pos, g.Player) > 1:
					crowded++
					if steps > 6 {
						t.Errorf("seed %d, %dF: an ally %d steps away", i, g.Depth, steps)
					}
				}
			}
		}
	}
	if lost > 0 {
		t.Errorf("%d allies lost over %d floors", lost, floors)
	}
	if crowded == 0 {
		t.Error("never a crowded arrival")
	}
	t.Logf("%d floors, %d allies not next to the player", floors, crowded)
}

// chooseOrder chooses the order (or 別れる) c of the prompt of an ally:
// each is followed by what it does.
func chooseOrder(t *testing.T, g *Game, c string) {
	t.Helper()
	i := slices.IndexFunc(g.Prompt.Choices, func(s string) bool { return strings.HasPrefix(s, c) })
	if i < 0 {
		t.Fatalf("no %q in %q", c, g.Prompt.Choices)
	}
	if err := g.Do("choose", []string{fmt.Sprint(i)}); err != nil {
		t.Fatal(err)
	}
}

// TestOrderAll: the action "order" tells all the allies of the floor, out
// of sight too, but not one split off; the prompt of one ally leads to it.
func TestOrderAll(t *testing.T) {
	g, r := roomGame(t, 12, 3)
	g.Monsters = nil
	if err := g.Do("order", nil); err != nil || g.Prompt != nil || !strings.Contains(g.Message, "命令できる仲間がいない。") {
		t.Fatalf("no ally: %v, %+v, %q", err, g.Prompt, g.Message)
	}
	a := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	b := place(g, kind("nezumi2"), g.Level.Rooms[(g.Level.RoomAt(g.Player)+1)%len(g.Level.Rooms)].center())
	c := place(g, kind("nezumi3"), Point{r.X + 3, r.Y})
	for _, m := range []*Monster{a, b, c} {
		m.Ally = true
	}
	c.splitOff, c.Order = true, OrderFree
	told := func(want Order) {
		t.Helper()
		if a.order() != want || b.order() != want || c.order() != OrderFree {
			t.Errorf("%s: %s, %s, the split one %s", want, a.order(), b.order(), c.order())
		}
	}
	turn := g.Turn
	if err := g.Do("order", nil); err != nil {
		t.Fatal(err)
	}
	chooseOrder(t, g, string(OrderWait))
	told(OrderWait)
	if err := g.Do("order", []string{string(OrderFollow)}); err != nil || g.Prompt != nil {
		t.Fatalf("%v, %+v", err, g.Prompt)
	}
	told(OrderFollow)
	g.askOrder(a, "")
	chooseOrder(t, g, "全員に")
	chooseOrder(t, g, string(OrderFree))
	told(OrderFree)
	if g.Turn != turn {
		t.Errorf("%d turns", g.Turn-turn)
	}
	if g.Do("order", []string{"nothing"}) == nil {
		t.Error("an unknown order")
	}
	// (With one ally, no choice of all.)
	g.Monsters = []*Monster{a}
	g.askOrder(a, "")
	if len(g.Prompt.Choices) != len(orders)+1 {
		t.Errorf("one ally: %q", g.Prompt.Choices)
	}
	g.Prompt, g.Sealed = nil, true
	g.Do("order", []string{string(OrderWait)})
	if a.order() == OrderWait || !strings.Contains(g.Message, "命令できない") {
		t.Errorf("sealed: %s, %q", a.order(), g.Message)
	}
}
