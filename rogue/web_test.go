package rogue

import (
	"strings"
	"testing"
)

// spider places a spider that never misses its chance at p, awake.
func spider(g *Game, p Point) (*Monster, Ability) {
	m := place(g, kind("kumo1"), p)
	m.Dozing = false
	a, _ := m.ability(AbilityWeb)
	a.Values = []int{5, 100, 3}
	return m, a
}

// TestWeb: in a web the player walks, and neither strikes, shoots nor
// uses an item, at no turn; no other web comes meanwhile, and it passes.
func TestWeb(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 999, 999
	m, a := spider(g, Point{r.X + 4, r.Y})
	if !g.webAt(m, a) || g.Webbed != 3 || !strings.Contains(g.Message, "糸に絡まった！") {
		t.Fatalf("webbed %d, %q", g.Webbed, g.Message)
	}
	if g.webAt(m, a) {
		t.Error("a web at a player in one")
	}
	g.Monsters = nil
	f := place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	f.HP, f.MaxHP = 999, 999
	g.Facing = "right"
	it := carry(g, "yakusou", 0)
	turn := g.Turn
	for _, action := range []string{"attack", "shoot"} {
		if err := g.Do(action, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(g.Message, "移動しかできない") {
			t.Errorf("%s: %q", action, g.Message)
		}
	}
	command(t, g, it, commandDrink)
	if g.Turn != turn || f.HP != 999 || len(g.Inventory) == 0 {
		t.Errorf("turn %d (was %d), HP of the enemy %d, items %d", g.Turn, turn, f.HP, len(g.Inventory))
	}
	g.Monsters = nil
	from := g.Player
	if err := g.Do("move", []string{"down"}); err != nil || g.Player == from {
		t.Errorf("did not walk: %v", err)
	}
	for range 2 {
		if err := g.Do("wait", nil); err != nil {
			t.Fatal(err)
		}
	}
	if g.Webbed != 0 || !strings.Contains(g.Message, "糸が取れた。") {
		t.Errorf("webbed %d, %q", g.Webbed, g.Message)
	}
}

// TestWebPrevented: the ward of 予防 keeps the web off.
func TestWebPrevented(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m, a := spider(g, Point{r.X + 4, r.Y})
	g.Prevent = true
	if !g.webAt(m, a) || g.Webbed != 0 {
		t.Errorf("webbed %d", g.Webbed)
	}
}

// TestWebInTheWay: an ally in front takes the web, and strikes no one in
// it; past another enemy none is shot, nor out of reach or next to the
// player.
func TestWebInTheWay(t *testing.T) {
	g, r := roomGame(t, 9, 3)
	m, a := spider(g, Point{r.X + 4, r.Y})
	f := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	f.Dozing = false
	if g.webAt(m, a) {
		t.Error("shot past an enemy")
	}
	f.Ally = true
	if !g.webAt(m, a) || g.Webbed != 0 || f.Webbed != 3 {
		t.Fatalf("webbed %d, the ally %d", g.Webbed, f.Webbed)
	}
	hp := m.HP
	for range 3 {
		if g.act(f) {
			t.Error("the ally in the web attacked")
		}
	}
	if f.Webbed != 0 || m.HP != hp {
		t.Errorf("the ally webbed %d, HP of the spider %d of %d", f.Webbed, m.HP, hp)
	}
	g.remove(f)
	for _, x := range []int{1, 6} {
		m.Pos = Point{r.X + x, r.Y}
		if g.webAt(m, a) {
			t.Errorf("shot from %d tiles", x)
		}
	}
}

// TestAllyWeb: an ally spider webs an enemy, which then comes near and
// strikes no one.
func TestAllyWeb(t *testing.T) {
	g, r := roomGame(t, 9, 3)
	m, a := spider(g, Point{r.X, r.Y + 2})
	m.Ally = true
	f := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	f.Dozing = false
	if !g.allyWeb(m, a, []*Monster{f}) || f.Webbed != 3 {
		t.Fatal("no web on the enemy")
	}
	if g.allyWeb(m, a, []*Monster{f}) {
		t.Error("a web on one in a web")
	}
	at := f.Pos
	if g.act(f) || f.Pos == at {
		t.Errorf("the enemy in the web at %v (was %v)", f.Pos, at)
	}
	g.Player = f.Pos.Add(Point{1, 0})
	if g.act(f) {
		t.Error("the enemy in the web struck")
	}
}

// TestBotWebbed: in a web, the bot steps away from an enemy next to it,
// waits with none near, and goes down on the stairs.
func TestBotWebbed(t *testing.T) {
	g, r := roomGame(t, 9, 3)
	b := NewBot(BotCareful, 1)
	g.Webbed = 3
	if action, _ := b.Next(g); action != "wait" {
		t.Errorf("alone: %s", action)
	}
	g.Player = Point{r.X + 4, r.Y + 1}
	f := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	f.Dozing = false
	action, args := b.Next(g)
	if action != "move" || chebyshev(g.Player.Add(Directions[args[0]]), f.Pos) <= 1 {
		t.Errorf("an enemy next to it: %s %v", action, args)
	}
	g.Stairs = g.Player
	if action, _ := b.Next(g); action != "stairs" {
		t.Errorf("on the stairs: %s", action)
	}
}
