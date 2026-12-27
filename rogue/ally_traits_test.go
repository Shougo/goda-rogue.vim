package rogue

import (
	"slices"
	"testing"
)

// traitsGame is a room with every blow hitting, and an ally of the kind
// id next to an enemy (鼠, hardy) to its right, both on the top row.
func traitsGame(t *testing.T, id string) (*Game, Room, *Monster, *Monster) {
	t.Helper()
	g, r := roomGame(t, 8, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.AllyHitRate, r.MonsterHitRate = 100, 100 })
	a := place(g, kind(id), Point{r.X + 3, r.Y})
	a.Ally = true
	a.HP, a.MaxHP = 9999, 9999
	e := place(g, kind("nezumi1"), Point{r.X + 4, r.Y})
	e.HP, e.MaxHP, e.Attack, e.Defense = 9999, 9999, 50, 50
	return g, r, a, e
}

// TestAllySteal: an ally of 盗み makes the enemy it strikes drop money (盗人)
// or an item (盗賊), once a floor, and the enemy drops nothing more.
func TestAllySteal(t *testing.T) {
	for _, c := range []struct {
		id    string
		money bool
	}{{"touzoku1", true}, {"touzoku2", false}} {
		g, _, a, e := traitsGame(t, c.id)
		g.hitMonster(a, e)
		if len(g.Items) != 1 || !e.robbed {
			t.Fatalf("%s: items %d after a blow, robbed %v: want one dropped", c.id, len(g.Items), e.robbed)
		}
		if money := g.Items[0].Def.Category == CategoryMoney; money != c.money {
			t.Errorf("%s dropped %s: money %v, want %v", c.id, g.Items[0].Def.Name, money, c.money)
		}
		e2 := place(g, kind("nezumi1"), Point{a.Pos.X - 1, a.Pos.Y})
		e2.HP, e2.MaxHP = 9999, 9999
		g.hitMonster(a, e2)
		if len(g.Items) != 1 {
			t.Errorf("%s: a second theft on the floor (stealsPerFloor %d)", c.id, stealsPerFloor)
		}
	}
}

// TestAllyIntoWall: an ally of ふらふら next to an enemy steps into the rock
// next to it, strikes it from there, and the enemy cannot strike back.
func TestAllyIntoWall(t *testing.T) {
	g, _, a, e := traitsGame(t, "rei1")
	g.act(a)
	if !g.inRock(a) {
		t.Fatalf("the ally at %v, out of rock: want it in the rock next to the enemy", a.Pos)
	}
	if d := a.Pos.Sub(e.Pos); abs(d.X)+abs(d.Y) != 1 {
		t.Fatalf("the ally at %v, not straight across from the enemy at %v", a.Pos, e.Pos)
	}
	hp := e.HP
	g.act(a)
	if e.HP == hp {
		t.Error("the ally in rock did not strike the enemy")
	}
	if g.attackAlly(e) {
		t.Error("the enemy struck the ally in rock")
	}
	// Once it is gone, the ally comes out to the player.
	g.remove(e)
	for range 5 {
		g.act(a)
	}
	if g.inRock(a) {
		t.Errorf("the ally stayed in rock at %v with no enemy", a.Pos)
	}
}

// TestAllyStrikesIntoRock: an ally strikes an enemy in rock if it goes
// through rock itself, whatever its kind, from the floor or from rock,
// straight or past a corner; no other ally does, nor goes for it.
func TestAllyStrikesIntoRock(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	tried := map[bool]int{}
	for _, def := range d.Monsters {
		if def.Kind != "" {
			continue
		}
		through := slices.ContainsFunc(def.Abilities, func(a Ability) bool {
			return a.Name == AbilityWalls || a.Name == AbilityErratic
		})
		tried[through]++
		for _, dx := range []int{0, 1} {
			for _, inRock := range []bool{false, true} {
				if inRock && !through {
					continue
				}
				g, r, a, e := traitsGame(t, def.ID)
				a.Pos, e.Pos = Point{r.X + 3, r.Y}, Point{r.X + 3 + dx, r.Y - 1}
				g.Level.set(e.Pos, TileRock)
				g.Level.set(Point{r.X + 3, r.Y - 1}, TileRock)
				if inRock {
					g.Level.set(a.Pos, TileRock)
				}
				if got := g.allyStrike(a); got != through {
					t.Errorf("%s (in rock: %v, to the side: %d) struck the enemy in rock: %v, want %v", def.ID, inRock, dx, got, through)
				}
				if !through && g.allyTarget(a) != nil {
					t.Errorf("%s goes for the enemy in rock", def.ID)
				}
			}
		}
	}
	if tried[true] < 12 || tried[false] == 0 {
		t.Errorf("allies tried: %v", tried)
	}
}

// TestAllySealedStrikesIntoRock: sealed, one that goes through rock does
// not reach there.
func TestAllySealedStrikesIntoRock(t *testing.T) {
	g, r, a, e := traitsGame(t, "mei1")
	a.Sealed = true
	a.Pos, e.Pos = Point{r.X + 3, r.Y}, Point{r.X + 3, r.Y - 1}
	g.Level.set(e.Pos, TileRock)
	if g.allyStrike(a) {
		t.Error("the sealed ally struck the enemy in rock")
	}
}

// TestAllyPosing: an ally of 擬態 is not struck until it attacks.
func TestAllyPosing(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("bake1"), Point{r.X + 3, r.Y + 1})
	g.recruitMonster(a)
	if !a.posing {
		t.Fatal("the new ally of 擬態 is not posing")
	}
	e := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	e.HP, e.MaxHP = 9999, 9999
	if g.attackAlly(e) {
		t.Error("the enemy struck the ally posing")
	}
	g.act(a)
	if a.posing {
		t.Error("the ally attacked and still poses")
	}
}

// TestAllySplit: an ally of 分裂 struck splits at a low chance into one
// that splits no more, takes no orders and goes where it likes; an enemy
// that defeats that one ranks not up.
func TestAllySplit(t *testing.T) {
	g, _, a, e := traitsGame(t, "doro1")
	for range 200 {
		if len(g.allies()) > 1 {
			break
		}
		g.hitMonster(e, a)
		a.HP = 9999
	}
	allies := g.allies()
	if len(allies) != 2 {
		t.Fatalf("allies %d after 200 blows: want a split", len(allies))
	}
	c := allies[1]
	if !c.splitOff || c.Order != OrderFree || a.splitOff {
		t.Errorf("split one: splitOff %v order %s; the first splitOff %v", c.splitOff, c.Order, a.splitOff)
	}
	g.askOrder(c, "")
	if g.Prompt != nil {
		t.Error("the split one takes orders")
	}
	c.HP = 9999
	n := len(g.allies())
	for range 300 {
		g.hitMonster(e, c)
		c.HP = 9999
	}
	if len(g.allies()) != n {
		t.Error("the split one split")
	}
	c.HP = 1
	def := e.Def
	g.kill(c, e, false, false)
	if e.Def != def {
		t.Errorf("the enemy ranked up to %s, defeating the split one", e.Name)
	}
}

// TestAllyBlowTraits: the blows of allies of 腐らせる, 飢え, 装備外し and 呪い
// weaken, slow, strip and halve the enemy they strike.
func TestAllyBlowTraits(t *testing.T) {
	for _, c := range []struct {
		id   string
		done func(e *Monster) bool
	}{
		{"doro2", func(e *Monster) bool { return e.Attack < 50 || e.Defense < 50 }},
		{"doro4", func(e *Monster) bool { return e.Sealed }},
		{"gaki1", func(e *Monster) bool { return e.Slowed > 0 }},
		{"hagi2", func(e *Monster) bool { return e.stripped && (e.Attack == 35 || e.Defense == 35) }},
		{"noroi1", func(e *Monster) bool { return e.hexed }},
	} {
		g, _, a, e := traitsGame(t, c.id)
		a.Attack = 1
		hp := 0
		for range 300 {
			if c.done(e) {
				break
			}
			hp = e.HP
			g.hitMonster(a, e)
		}
		if !c.done(e) {
			t.Errorf("%s: 300 blows did nothing to the enemy", c.id)
		}
		if c.id == "noroi1" {
			if e.HP > hp/2+1 {
				t.Errorf("cursed: HP %d of %d, want halved", e.HP, hp)
			}
			e.HP = 9999
			for range 300 {
				g.hitMonster(a, e)
			}
			if e.HP < 9999-300*5 {
				t.Errorf("cursed twice: HP %d", e.HP)
			}
		}
	}
}

// TestAllySeenNoTrap: an ally of 透明 is seen by the player; one of 罠
// leaves no trap where it falls.
func TestAllySeenNoTrap(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("kage1"), Point{r.X + 3, r.Y + 1})
	if !g.hidden(a) {
		t.Fatal("the enemy of 透明 is seen")
	}
	a.Ally = true
	if g.hidden(a) {
		t.Error("the ally of 透明 is hidden from the player")
	}
	e := place(g, kind("karakuri1"), Point{r.X + 5, r.Y + 1})
	g.kill(e, nil, false, false)
	if g.TrapAt(e.Pos) == nil {
		t.Fatal("the enemy of 罠 left no trap")
	}
	k := place(g, kind("karakuri1"), Point{r.X + 4, r.Y + 1})
	k.Ally = true
	g.kill(k, nil, false, false)
	if g.TrapAt(k.Pos) != nil {
		t.Error("the ally of 罠 left a trap")
	}
}

// TestAllyTraps: an ally of 罠 sets a seen trap toward an enemy once a
// floor, which the player does not set off; with it along, an enemy sets
// off a trap found.
func TestAllyTraps(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("karakuri1"), Point{r.X + 2, r.Y + 1})
	a.Ally = true
	e := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 1})
	e.Dozing = false
	if !g.allySetTrap(a) || len(g.Traps) != 1 {
		t.Fatalf("no trap set: %d", len(g.Traps))
	}
	tr := g.Traps[0]
	if !tr.Found || !tr.ForEnemies || chebyshev(tr.Pos, a.Pos) != 1 || chebyshev(tr.Pos, e.Pos) >= chebyshev(a.Pos, e.Pos) {
		t.Errorf("trap %+v at %v, ally at %v, enemy at %v", *tr, tr.Pos, a.Pos, e.Pos)
	}
	if g.allySetTrap(a) {
		t.Error("a second trap on the floor")
	}
	if g.spring(tr, false) {
		t.Error("the player set off the ally's trap")
	}
	found := &Trap{Def: tr.Def, Found: true}
	if !g.enemySetsOff(e, found) {
		t.Error("with an ally of 罠, an enemy does not set off a trap found")
	}
	a.Ally = false
	if g.enemySetsOff(e, found) || g.enemySetsOff(e, &Trap{Def: tr.Def}) {
		t.Error("without one, an enemy sets off traps")
	}
}

// TestAllyStillMoves: a monster of 不動 made an ally follows the player.
func TestAllyStillMoves(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("houdai1"), Point{r.X + 5, r.Y + 1})
	if !a.still() {
		t.Fatal("the enemy of 不動 moves")
	}
	a.Ally = true
	from := a.Pos
	g.act(a)
	if a.Pos == from {
		t.Error("the ally of 不動 did not move toward the player")
	}
}

// TestAllyUnseenPoses: an ally of 透明 is not struck until it attacks.
func TestAllyUnseenPoses(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("kage1"), Point{r.X + 3, r.Y + 1})
	g.recruitMonster(a)
	e := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	e.HP, e.MaxHP = 9999, 9999
	if !a.posing || g.attackAlly(e) {
		t.Errorf("posing %v: the enemy struck the new ally of 透明", a.posing)
	}
}

// TestAllyMoreTraits: 物忘れ makes the enemy lose the player, 荒らし
// takes its abilities a while, サビ lowers its defense (more a metal
// one's), 群れ hits harder by the allies next to the enemy, 燃える burns
// back the enemy that strikes it.
func TestAllyMoreTraits(t *testing.T) {
	g, _, a, e := traitsGame(t, "wasure1")
	a.Attack = 1
	for range 300 {
		if e.lost > 0 {
			break
		}
		g.hitMonster(a, e)
	}
	if e.lost == 0 || !g.unseenBy(e) {
		t.Errorf("物忘れ: lost %d", e.lost)
	}

	g, _, a, e = traitsGame(t, "karasu1")
	a.Attack = 1
	e.Def = kind("hebi1")
	for range 300 {
		if e.muted > 0 {
			break
		}
		g.hitMonster(a, e)
	}
	if _, ok := e.ability(AbilityPoison); ok || e.muted == 0 {
		t.Errorf("荒らし: muted %d, poison kept %v", e.muted, ok)
	}
	for range ruinTurns {
		g.act(e)
	}
	if _, ok := e.ability(AbilityPoison); !ok {
		t.Error("荒らし: the abilities did not come back")
	}

	for _, c := range []struct {
		foe  string
		want int
	}{{"nezumi1", 40}, {"sabimushi1", 30}} {
		g, _, a, e = traitsGame(t, "sabimushi1")
		e.Def = kind(c.foe)
		a.Attack = 1
		for range 300 {
			g.hitMonster(a, e)
		}
		if !e.rusted || e.Defense != c.want {
			t.Errorf("サビ on %s: defense %d, want %d", c.foe, e.Defense, c.want)
		}
	}

	g, r, a, e := traitsGame(t, "ari1")
	if g.packRate(a, e) != 100 {
		t.Errorf("群れ alone: %d", g.packRate(a, e))
	}
	o := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	o.Ally = true
	if got := g.packRate(a, e); got != 100+packShare {
		t.Errorf("群れ with another ally next to the enemy: %d", got)
	}

	g, _, a, e = traitsGame(t, "honoo1")
	e.Attack = 20
	hp := e.HP
	g.hitMonster(e, a)
	if e.HP >= hp {
		t.Error("燃える: the enemy that struck the ally did not burn")
	}
}

// TestRecruitSealedMirror: a mirror sealed takes the staff of 仲間.
func TestRecruitSealedMirror(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Facing = "right"
	m := place(g, kind("kagami1"), Point{r.X + 2, r.Y})
	m.Dozing = true
	m.Sealed = true
	wave(t, g, "nakama")
	if !m.Ally {
		t.Errorf("the sealed mirror is no ally: %q", g.Message)
	}
}

// TestMakeWay: an ally that follows at the mouth of the player's room
// steps in when another behind it in the corridor cannot pass (the
// player two tiles in: the one at the mouth comes along already).
func TestMakeWay(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Player = Point{r.X + 1, r.Y + 1}
	door := Point{r.X - 1, r.Y + 1}
	behind := Point{r.X - 2, r.Y + 1}
	// A corridor of one tile's width: rock round it.
	for _, p := range []Point{{r.X - 1, r.Y}, {r.X - 1, r.Y + 2}, {r.X - 2, r.Y}, {r.X - 2, r.Y + 2}, {r.X - 3, r.Y}, {r.X - 3, r.Y + 1}, {r.X - 3, r.Y + 2}} {
		g.Level.set(p, TileRock)
	}
	g.Level.set(door, TileCorridor)
	g.Level.set(behind, TileCorridor)
	a := place(g, kind("oni1"), door)
	o := place(g, kind("oni1"), behind)
	a.Ally, o.Ally = true, true
	a.Order, o.Order = OrderFollow, OrderFollow
	if g.withPlayer(o) {
		t.Fatal("the one behind comes along already")
	}
	if !g.makeWay(a) || a.Pos == door {
		t.Fatalf("makeWay: at %v, want out of the mouth", a.Pos)
	}
}

// TestOvertake: in a corridor, an ally that follows changes places with a
// slower one ahead, not with one as fast, nor one told to wait, nor with an
// enemy awake in sight.
func TestOvertake(t *testing.T) {
	start := func() (g *Game, front, behind *Monster) {
		g, r := roomGameWhere(t, 8, 4, func(g *Game) bool { return g.Player.X > 8 })
		y := r.Y + 1
		for x := r.X - 8; x < r.X; x++ {
			for _, dy := range []int{-1, 0, 1} {
				g.Level.set(Point{x, y + dy}, TileRock)
			}
		}
		for x := r.X - 7; x < r.X; x++ {
			g.Level.set(Point{x, y}, TileCorridor)
		}
		g.Player = Point{r.X + 4, y}
		front, behind = place(g, kind("oni1"), Point{r.X - 4, y}), place(g, kind("oni1"), Point{r.X - 5, y})
		front.Ally, behind.Ally = true, true
		front.Speed = SpeedSlow
		return g, front, behind
	}
	passes := func(g *Game, front, behind *Monster) bool {
		at := front.Pos
		g.actAlly(behind)
		return behind.Pos == at
	}
	g, front, behind := start()
	was := behind.Pos
	if !passes(g, front, behind) || front.Pos != was {
		t.Fatalf("a slow one ahead: %v and %v", front.Pos, behind.Pos)
	}
	// (Not back again.)
	if passes(g, behind, front) {
		t.Error("the slow one passed the fast one")
	}
	g, front, behind = start()
	front.Speed = SpeedNormal
	if passes(g, front, behind) {
		t.Error("passed one as fast")
	}
	front.Slowed = 5
	if !passes(g, front, behind) {
		t.Error("did not pass one slowed (鈍足)")
	}
	g, front, behind = start()
	front.Order = OrderWait
	if passes(g, front, behind) {
		t.Error("passed one told to wait")
	}
	g, front, behind = start()
	foe := place(g, kind("nezumi1"), g.Player.Add(Point{3, 1}))
	if passes(g, front, behind) {
		t.Error("passed with an enemy awake in sight")
	}
	foe.Dozing = true
	if !passes(g, front, behind) {
		t.Error("did not pass with the enemy asleep")
	}

	// Turns passing, those behind come along first.
	g, front, behind = start()
	third := place(g, kind("oni1"), behind.Pos.Add(Point{-1, 0}))
	third.Ally = true
	wait(t, g, 5)
	if !g.withPlayer(behind) || !g.withPlayer(third) || g.withPlayer(front) {
		t.Errorf("after 5 turns: %v and %v, the slow one %v", behind.Pos, third.Pos, front.Pos)
	}
}
