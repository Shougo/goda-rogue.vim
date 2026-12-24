package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// What Claude's playtests of 2026-12-24 found.

// TestReviveStaffWaved: the staff of 復活 waved at an ally has its effect
// (the grass of the same name took its place: nothing happened).
func TestReviveStaffWaved(t *testing.T) {
	d, err := LoadBuiltin("nakama")
	if err != nil {
		t.Fatal(err)
	}
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("oni1"), Point{r.X + 3, r.Y})
	a.Ally = true
	g.Facing = "right"
	def := d.Item("fukkatsuzue")
	staff := &Item{Def: def, Glyph: def.Glyph, Charges: 2, Known: true}
	g.Inventory = append(g.Inventory, staff)
	g.useItem(staff)
	if !a.Revival || staff.Charges != 1 {
		t.Errorf("revival %v, charges %d, %q", a.Revival, staff.Charges, g.Message)
	}
}

// TestChangePotEverywhere: the pot of 変化 changes what is put in it in
// every dungeon that has it.
func TestChangePotEverywhere(t *testing.T) {
	for _, id := range BuiltinDungeons() {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(d.Items, func(def *ItemDef) bool { return def.Effect == EffectChange })
		if i < 0 {
			continue
		}
		g := NewGame(d, "change")
		for _, floor := range []int{1, d.Floors / 2, d.Floors} {
			g.Depth = floor
			changed := 0
			for range 20 {
				it := &Item{Def: d.Items[0], Glyph: d.Items[0].Glyph}
				to := g.changedIn(&Item{Def: d.Items[i]}, it)
				if to.Def != it.Def {
					changed++
				}
				if c := to.Def.Category; c == CategoryPot || c == CategoryMoney {
					t.Errorf("%s %dF: a %s came out", d.ID, floor, to.Def.Name)
				}
			}
			if changed < 15 {
				t.Errorf("%s %dF: changed %d of 20", d.ID, floor, changed)
			}
		}
	}
}

// TestMazeShop: a shop on a floor of a maze has goods, its keeper, and
// the ways in clear; the player who steps out owing is warned once.
func TestMazeShop(t *testing.T) {
	d, err := LoadBuiltin("udewa")
	if err != nil {
		t.Fatal(err)
	}
	shops := 0
	for i := 0; shops < 5 && i < 60; i++ {
		g := NewGame(d, fmt.Sprint("maze", i))
		for g.Depth < g.Dungeon.Floors && g.Over == "" {
			if g.Level.Maze && g.Shop != nil {
				shops++
				mazeShop(t, g)
				break
			}
			g.Shop = nil
			g.descend()
		}
	}
	if shops < 5 {
		t.Fatalf("%d shops on floors of a maze", shops)
	}
}

func mazeShop(t *testing.T, g *Game) {
	t.Helper()
	r := g.Level.Rooms[g.Shop.Room]
	var goods []*Item
	for _, it := range g.Items {
		if it.ForSale {
			goods = append(goods, it)
		}
	}
	if len(goods) < 3 || len(g.Shop.Keepers) == 0 {
		t.Fatalf("%s %dF: %d goods, %d keepers", g.Seed, g.Depth, len(goods), len(g.Shop.Keepers))
	}
	for _, p := range []Point{{r.X + 1, r.Y}, {r.X, r.Y + 1}, {r.X + 2, r.Y + 1}, {r.X + 1, r.Y + 2}} {
		if !g.free(p) {
			t.Errorf("%s: the way in at %v is taken", g.Seed, p)
		}
	}
	// Owing, out by the corner the goods lay on.
	it := goods[0]
	it.Mimic = nil
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return !m.Keeper })
	g.Traps = nil
	g.Player = it.Pos
	g.Inventory = nil
	g.pickUp(true)
	if g.debt() == 0 {
		t.Fatalf("nothing owed: %q", g.Message)
	}
	out := ""
	for _, name := range clockwise {
		if p := g.Player.Add(Directions[name]); !r.Contains(p) && g.canStep(Directions[name]) {
			out = name
			break
		}
	}
	if out == "" {
		t.Fatal("no way out of the corner")
	}
	if g.step(Directions[out], true) || !strings.Contains(g.Message, "まだお金を払っていない") || g.Shop.Robbed {
		t.Fatalf("no warning: %q", g.Message)
	}
	if !g.step(Directions[out], true) || !g.Shop.Robbed {
		t.Errorf("the second step out: robbed %v, %q", g.Shop.Robbed, g.Message)
	}
}

// TestStairsAsk: a player at the keys is asked before it goes down with an
// ally far off, and told of the ally left; a bot, a replay of before
// (no argument) and one with all its allies near are not asked.
func TestStairsAsk(t *testing.T) {
	start := func(far bool) (*Game, *Monster) {
		g, r := roomGame(t, 5, 3)
		g.Stairs = g.Player
		p := Point{r.X + 1, r.Y}
		if far {
			p = g.Level.Rooms[(g.Level.RoomAt(g.Player)+1)%len(g.Level.Rooms)].center()
		}
		a := place(g, kind("oni1"), p)
		a.Ally = true
		return g, a
	}
	args := atKeys("stairs", nil)

	g, a := start(true)
	turn, floor := g.Turn, g.Depth
	g.Do("stairs", args)
	if g.Prompt == nil || g.Depth != floor || g.Turn != turn || !strings.Contains(g.Prompt.Title, a.Name+"がまだ来ていない") {
		t.Fatalf("not asked: %+v, floor %d, turn %d", g.Prompt, g.Depth, g.Turn-turn)
	}
	chooseLabel(t, g, "待つ")
	if g.Depth != floor || g.Turn != turn || g.Prompt != nil {
		t.Fatalf("waited: floor %d, turns %d", g.Depth, g.Turn-turn)
	}
	g.Do("stairs", args)
	chooseLabel(t, g, "降りる")
	if g.Depth != floor+1 || g.Turn != turn+1 || len(g.allies()) != 0 || !strings.Contains(g.Message, a.Name+"とはぐれた") {
		t.Errorf("went: floor %d, turns %d, allies %d, %q", g.Depth, g.Turn-turn, len(g.allies()), g.Message)
	}

	g, _ = start(false)
	g.Do("stairs", args)
	if g.Prompt != nil || g.Depth != floor+1 || len(g.allies()) != 1 || strings.Contains(g.Message, "はぐれた") {
		t.Errorf("an ally near: %+v, floor %d, %q", g.Prompt, g.Depth, g.Message)
	}

	g, _ = start(true)
	g.Do("stairs", nil)
	if g.Prompt != nil || g.Depth != floor+1 || !strings.Contains(g.Message, "はぐれた") {
		t.Errorf("no argument: %+v, floor %d, %q", g.Prompt, g.Depth, g.Message)
	}
}

func (r Room) center() Point { return Point{r.X + r.W/2, r.Y + r.H/2} }

// TestQueueOfAllies: three allies in a row at the mouth of a room all come
// in (the last one was held up behind two for good).
func TestQueueOfAllies(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.Player = Point{r.X + 1, r.Y + 1}
	y := r.Y + 1
	for x := r.X - 5; x < r.X; x++ {
		for _, dy := range []int{-1, 0, 1} {
			g.Level.set(Point{x, y + dy}, TileRock)
		}
	}
	for x := r.X - 4; x < r.X; x++ {
		g.Level.set(Point{x, y}, TileCorridor)
	}
	// Next to the player, at the mouth, and in the corridor.
	var as []*Monster
	for _, x := range []int{r.X, r.X - 1, r.X - 2} {
		a := place(g, kind("oni1"), Point{x, y})
		a.Ally = true
		as = append(as, a)
	}
	if g.comesAlong(as[2]) {
		t.Fatal("the last one comes along already")
	}
	wait(t, g, 6)
	for i, a := range as {
		if !g.comesAlong(a) {
			t.Errorf("ally %d is still at %v", i, a.Pos)
		}
	}
}

// TestHasteTwice: a monster as fast as can be gets no faster, and the
// message says so; a slowed one does.
func TestHasteTwice(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("oni1"), Point{r.X + 3, r.Y})
	m.Speed = SpeedDouble
	g.magicOn(m, MagicHaste, Point{1, 0})
	if strings.Contains(g.Message, "速くなった") || !strings.Contains(g.Message, "これ以上速くならない") {
		t.Errorf("%q", g.Message)
	}
	m.Slowed = 5
	g.magicOn(m, MagicHaste, Point{1, 0})
	if m.Slowed != 0 || !strings.Contains(g.Message, "速くなった！") {
		t.Errorf("slowed %d, %q", m.Slowed, g.Message)
	}
}

// TestArrowsBought: arrows bought join those carried.
func TestArrowsBought(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	i := slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool { return d.Category == CategoryArrow })
	def := g.Dungeon.Items[i]
	g.Inventory = []*Item{{Def: def, Count: 5}, {Def: def, Count: 7, ForSale: true, Equipped: true}}
	g.Gold = 100000
	g.pay()
	if len(g.Inventory) != 1 || g.Inventory[0].Count != 12 || !g.Inventory[0].Equipped {
		t.Errorf("%d places, %+v", len(g.Inventory), g.Inventory[0])
	}
}

// TestCandidatesOutOfShop: the kinds an item may be by its price, seen in
// a shop, are still told out of it.
func TestCandidatesOutOfShop(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	b := carry(g, "chikara", 0)
	delete(g.identified, b.Def.ID)
	if s := strings.Join(g.info(b), "\n"); strings.Contains(s, "値段") {
		t.Fatalf("never priced: %q", s)
	}
	g.priced[b.Def.ID] = true
	if s := strings.Join(g.info(b), "\n"); !strings.Contains(s, "値段からの候補") {
		t.Errorf("priced: %q", s)
	}
}

// TestAllyText: an ally looked at tells what its ability does as one.
func TestAllyText(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	m := place(g, kind("touzoku1"), Point{r.X + 1, r.Y})
	foe := strings.Join(g.monsterLines(m), "\n")
	m.Ally = true
	ally := strings.Join(g.monsterLines(m), "\n")
	if !strings.Contains(foe, "ワープして逃げる") || strings.Contains(ally, "ワープして逃げる") || !strings.Contains(ally, "落とさせる") {
		t.Errorf("a foe %q\nan ally %q", foe, ally)
	}
	if name, _ := g.sightName(sight{pos: m.Pos, monster: m}); !strings.Contains(name, "（仲間 Lv1）") {
		t.Errorf("in the list: %q", name)
	}
}

// TestStairsAskReplay: the question and its answer are in the replay, and
// play the same run again.
func TestStairsAskReplay(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	d = withRules(d, func(r *Rules) { r.FirstAlly = "kame1" })
	for i := range 40 {
		seed := fmt.Sprint("ask", i)
		e := NewTextEnv(d, seed)
		// (A bot walks to the stairs, the slow ally far behind.)
		b := NewBot(BotReckless, 1)
		for range 2000 {
			action, args := b.Next(e.Game)
			if action == "stairs" || e.Game.Over != "" {
				break
			}
			if err := e.do(action, args); err != nil {
				t.Fatal(err)
			}
		}
		if e.Game.Player != e.Game.Stairs || e.Game.Depth != 1 || e.Game.Over != "" {
			continue
		}
		e.Act([]TextAction{{Action: "stairs"}})
		if e.Game.Prompt == nil {
			continue
		}
		if e.Act([]TextAction{{Action: "choose", Args: []string{"0"}}}); e.Game.Depth != 2 {
			t.Fatalf("%s: on %dF after 降りる", seed, e.Game.Depth)
		}
		var out strings.Builder
		if err := e.WriteReplay(&out); err != nil {
			t.Fatal(err)
		}
		rp, err := ParseReplay(strings.NewReader(out.String()))
		if err != nil {
			t.Fatal(err)
		}
		g, err := rp.Play(d, len(rp.Actions))
		if err != nil {
			t.Fatal(err)
		}
		if g.Turn != e.Game.Turn || g.Depth != 2 || g.Player != e.Game.Player {
			t.Errorf("replayed to %dF turn %d, played to %dF turn %d", g.Depth, g.Turn, e.Game.Depth, e.Game.Turn)
		}
		return
	}
	t.Fatal("never asked")
}
