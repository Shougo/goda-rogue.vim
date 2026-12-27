package rogue

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// sharedGame is a game in a room of 8 by 3 where the traps are shared
// (みんなの罠), with no trap, item nor monster.
func sharedGame(t *testing.T) (*Game, Room) {
	t.Helper()
	g, r := roomGame(t, 8, 3)
	d := *g.Dungeon
	d.Rules.SharedTraps, d.Rules.TrapIdle, d.Rules.TrapVanish = true, 0, 0
	g.Dungeon = &d
	return g, r
}

// trapped puts a trap of the kind id on p.
func trapped(g *Game, id string, p Point) *Trap {
	t := &Trap{Def: g.Dungeon.Trap(id), Pos: p}
	g.layTrap(t)
	return t
}

// awake places an awake monster of the kind id on p.
func awake(g *Game, id string, p Point) *Monster {
	m := place(g, kind(id), p)
	m.Dozing = false
	return m
}

// TestSharedTrapWalked: an enemy coming for the player sets off a trap, seen
// from the start; a mine kills it, for its EXP.
func TestSharedTrapWalked(t *testing.T) {
	g, r := sharedGame(t)
	g.Player = Point{r.X, r.Y + 1}
	tr := trapped(g, "jirai", Point{r.X + 2, r.Y + 1})
	if !tr.Found {
		t.Error("the trap is hidden")
	}
	m := awake(g, "nezumi1", Point{r.X + 3, r.Y + 1})
	exp := g.EXP
	wait(t, g, 1)
	if slices.Contains(g.Monsters, m) || g.EXP <= exp {
		t.Errorf("the mine left it: HP %d at %v, EXP %d -> %d", m.HP, m.Pos, exp, g.EXP)
	}
}

// TestSharedTrapFloating: one that floats sets off no trap, walking nor
// blown over it.
func TestSharedTrapFloating(t *testing.T) {
	g, r := sharedGame(t)
	g.Player = Point{r.X, r.Y + 1}
	trapped(g, "jirai", Point{r.X + 3, r.Y + 1})
	m := awake(g, "honoo1", Point{r.X + 1, r.Y + 1})
	g.fling(m, Point{1, 0}, true)
	if !slices.Contains(g.Monsters, m) || m.Pos.X <= r.X+3 {
		t.Errorf("caught at %v, HP %d", m.Pos, m.HP)
	}
	if g.sharedSetsOff(m) {
		t.Error("it sets traps off walking")
	}
}

// TestSharedTrapSent: an enemy blown away, pulled or swapped is caught by
// the first trap on its way; not where the traps are the player's alone,
// but with a bracelet of 罠使い there.
func TestSharedTrapSent(t *testing.T) {
	for _, tt := range []struct {
		name            string
		shared, wearing bool
		caught          bool
	}{
		{"shared", true, false, true},
		{"not shared", false, false, false},
		{"bracelet", false, true, true},
	} {
		for how, send := range map[string]func(*Game, *Monster){
			"blown":   func(g *Game, m *Monster) { g.fling(m, Point{1, 0}, true) },
			"pulled":  func(g *Game, m *Monster) { g.magicOn(m, MagicPull, Point{1, 0}, nil) },
			"swapped": func(g *Game, m *Monster) { g.swapWith(m) },
		} {
			g, r := sharedGame(t)
			g.Dungeon.Rules.SharedTraps = tt.shared
			g.Player = Point{r.X, r.Y + 1}
			from, at := Point{r.X + 1, r.Y + 1}, Point{r.X + 3, r.Y + 1}
			switch how {
			case "pulled":
				from = Point{r.X + 5, r.Y + 1}
			case "swapped":
				at = g.Player
			}
			if tt.wearing {
				wear(g, "wanashi")
			}
			trapped(g, "otoshiana", at).Found = true
			m := awake(g, "nezumi1", from)
			send(g, m)
			if got := !slices.Contains(g.Monsters, m); got != tt.caught {
				t.Errorf("%s, %s: caught %v, want %v (at %v)", tt.name, how, got, tt.caught, m.Pos)
			}
		}
	}
}

// TestSharedTrapUnseen: an enemy out of the player's sight walks over the
// traps.
func TestSharedTrapUnseen(t *testing.T) {
	g, _ := sharedGame(t)
	m := awake(g, "nezumi1", g.Player)
	for _, r := range g.Level.Rooms {
		if c := (Point{r.X, r.Y}); !r.Dummy && !g.sees(c, g.Player) {
			m.Pos = c
			if g.sharedSetsOff(m) {
				t.Errorf("out of sight at %v, it sets traps off", c)
			}
			return
		}
	}
	t.Skip("one room")
}

// TestSharedTrapLook: look tells what a trap does to an enemy.
func TestSharedTrapLook(t *testing.T) {
	g, _ := sharedGame(t)
	for _, def := range g.Dungeon.Traps {
		g.Message = ""
		g.sayEnemyTrap(&Trap{Def: def})
		if def.Effect == TrapOnigiri || def.Effect == TrapForget {
			continue
		}
		if !strings.Contains(g.Message, "敵が踏") {
			t.Errorf("%s: %q", def.Name, g.Message)
		}
	}
}

// TestBotSendsToTrap: the bot blows an enemy long to kill over a mine, and
// leads one that follows over it with no staff.
func TestBotSendsToTrap(t *testing.T) {
	g, r := sharedGame(t)
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.Player = Point{r.X + 1, r.Y + 1}
	g.Facing = "right"
	trapped(g, "jirai", Point{r.X + 5, r.Y + 1})
	m := awake(g, "nezumi1", Point{r.X + 2, r.Y + 1})
	m.HP, m.MaxHP = 200, 200
	staff := carry(g, "fukitobashi", 0)
	staff.Charges, staff.Known = 3, true
	g.identified["fukitobashi"] = true
	b := NewBot(BotCareful, 0)
	if a, _ := b.sendToTrap(g); a != "inventory" || len(b.plan) == 0 || b.plan[0].item != staff {
		t.Errorf("with a staff: %s %v", a, b.plan)
	}
	g.Inventory = nil
	m.Pos, g.Player = Point{r.X, r.Y + 1}, Point{r.X + 1, r.Y + 1}
	a, args := b.sendToTrap(g)
	if a != "move" || len(args) != 1 {
		t.Fatalf("with none: %s %v", a, args)
	}
	for range leadReach {
		if a, args = b.sendToTrap(g); a == "" {
			break
		}
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(g.Monsters, m) {
		t.Errorf("not led onto the mine: at %v, the player at %v", m.Pos, g.Player)
	}
	if err := g.Do("wait", nil); err != nil {
		t.Fatal(err)
	}
}

// TestMoreTraps: the scroll of 罠増やし adds the traps of its 強さ to the
// floor, all seen, one a tile.
func TestMoreTraps(t *testing.T) {
	d, err := LoadBuiltin("wana")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Item("wanafuyashi")
	for i := range 20 {
		seed := strconv.Itoa(i)
		g := NewGame(d, seed)
		before := len(g.Traps)
		g.moreTraps(def.Strength)
		if n := len(g.Traps) - before; n < def.Strength-3 || n > def.Strength {
			t.Errorf("seed %s: %d traps more, want about %d", seed, n, def.Strength)
		}
		at := map[Point]bool{}
		for _, tr := range g.Traps {
			if !tr.Found || at[tr.Pos] {
				t.Errorf("seed %s: the trap at %v: found %v, two there %v", seed, tr.Pos, tr.Found, at[tr.Pos])
			}
			at[tr.Pos] = true
		}
	}
}

// TestSharedPit: an enemy that falls into a shared pit gives its EXP, but one
// that came later; where the traps are not shared, none does.
func TestSharedPit(t *testing.T) {
	for _, c := range []struct {
		shared, spawned, gives bool
	}{{true, false, true}, {true, true, false}, {false, false, false}} {
		g, r := sharedGame(t)
		g.Dungeon.Rules.SharedTraps = c.shared
		g.Player = Point{r.X, r.Y + 1}
		m := awake(g, "nezumi1", Point{r.X + 3, r.Y + 1})
		m.Spawned = c.spawned
		tr := trapped(g, "otoshiana", m.Pos)
		exp := g.EXP
		g.monsterSprings(m, tr)
		if slices.Contains(g.Monsters, m) || (g.EXP > exp) != c.gives {
			t.Errorf("%+v: EXP %d -> %d", c, exp, g.EXP)
		}
	}
}
