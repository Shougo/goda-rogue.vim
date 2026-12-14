package rogue

import "testing"

// TestDrops: a thief of rank 1 always drops money, of rank 2 an item;
// another monster drops an item as often as its row says (in the cave a
// rat of rank 1 2%, a dragon of rank 3 16%).
func TestDrops(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	// (The kinds looked up once: kind copies the dungeon, slow under -race.)
	kinds := map[string]*MonsterDef{}
	kill := func(id string) []*Item {
		t.Helper()
		if kinds[id] == nil {
			kinds[id] = kind(id)
		}
		before := len(g.Items)
		m := place(g, kinds[id], Point{r.X + 2, r.Y + 1})
		g.remove(m)
		g.defeated(m)
		dropped := g.Items[before:]
		g.Items = g.Items[:before]
		return dropped
	}
	if its := kill("touzoku1"); len(its) != 1 || its[0].Def.Category != CategoryMoney || its[0].Amount <= 0 {
		t.Errorf("a 盗人 dropped %v, want money", its)
	}
	// (An item of the floor's table, which may be money.)
	if its := kill("touzoku2"); len(its) != 1 {
		t.Errorf("a 盗賊 dropped %v, want an item", its)
	}
	for _, tc := range []struct {
		id      string
		low, hi int
	}{
		{"nezumi1", 5, 40},
		{"ryu3", 120, 200},
	} {
		n := 0
		for range 1000 {
			n += len(kill(tc.id))
		}
		if n < tc.low || n > tc.hi {
			t.Errorf("%s dropped %d items in 1000, want %d-%d", tc.id, n, tc.low, tc.hi)
		}
	}
}

// TestCalledDrops: a monster spawned after the floor began drops nothing
// and gives no EXP; one called by 魔物呼び drops items as any other, but
// gives no EXP either.
func TestCalledDrops(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	ryu := kind("ryu3")
	kill := func(called bool) (int, int) {
		t.Helper()
		items, exp := 0, g.EXP
		for range 1000 {
			before := len(g.Items)
			m := place(g, ryu, Point{r.X + 2, r.Y + 1})
			m.Spawned, m.Called = true, called
			g.remove(m)
			g.defeated(m)
			items += len(g.Items) - before
			g.Items = g.Items[:before]
		}
		return items, g.EXP - exp
	}
	if n, exp := kill(false); n != 0 || exp != 0 {
		t.Errorf("spawned: %d items, %d EXP", n, exp)
	}
	if n, exp := kill(true); n < 120 || n > 200 || exp != 0 {
		t.Errorf("called: %d items in 1000 (want 120-200), %d EXP", n, exp)
	}
}

// TestSpawnCalled: the monsters that come while the player wears a
// bracelet of 魔物呼び are called (Monster.Called); not without.
func TestSpawnCalled(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	for _, wear := range []bool{false, true} {
		g := NewGame(d, "called")
		if wear {
			g.equip(carry(g, "mamonoyobi", 0))
		}
		before := len(g.Monsters)
		for range 400 {
			g.FloorTurns++
			g.linger()
		}
		spawned, called := 0, 0
		for _, m := range g.Monsters[before:] {
			if m.Spawned {
				spawned++
			}
			if m.Called {
				called++
			}
		}
		if spawned == 0 || wear && called != spawned || !wear && called != 0 {
			t.Errorf("wearing %v: %d spawned, %d called", wear, spawned, called)
		}
	}
}
