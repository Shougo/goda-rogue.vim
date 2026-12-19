package rogue

import (
	"bytes"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func rlCourse(t *testing.T) *Dungeon {
	t.Helper()
	d, err := LoadBuiltin("gogo")
	if err != nil {
		t.Fatal(err)
	}
	return d.WithCourse(d.Course("5f"))
}

// The same seed and the same actions show the same: the runs can be
// played again.
func TestRLEnvSame(t *testing.T) {
	d := rlCourse(t)
	var obs [2][]byte
	var stats [2][]float64
	for k := range obs {
		e, err := NewRLEnv(d, DefaultRLConfig)
		if err != nil {
			t.Fatal(err)
		}
		e.Reset("same")
		rng := rand.New(rand.NewPCG(1, 2))
		for range 200 {
			if _, done, _, err := e.Step(RLRandom(rng, e.Mask())); err != nil {
				t.Fatal(err)
			} else if done {
				break
			}
			obs[k] = e.Observe(obs[k])
			stats[k] = e.Stats(stats[k])
		}
	}
	if !bytes.Equal(obs[0], obs[1]) {
		t.Error("the observations differ")
	}
	if len(stats[0]) != len(stats[1]) || len(stats[0]) == 0 {
		t.Fatal("no stats")
	}
	for i := range stats[0] {
		if stats[0][i] != stats[1][i] {
			t.Errorf("stat %d differs: %v, %v", i, stats[0][i], stats[1][i])
		}
	}
}

// Visible shows what the player knows of the full view, nothing else,
// and the stairs only once seen; the shapes are the same.
func TestRLEnvVisible(t *testing.T) {
	d := rlCourse(t)
	c := DefaultRLConfig
	c.View = 71
	full, err := NewRLEnv(d, c)
	if err != nil {
		t.Fatal(err)
	}
	c.Visible = true
	vis, _ := NewRLEnv(d, c)
	full.Reset("vis")
	vis.Reset("vis")
	g := vis.Game
	g.Stairs = Point{-1, -1}
	for i := range g.Seen {
		g.Seen[i] = false
	}
	g.Seen[g.Player.Y*g.Level.W+g.Player.X] = true
	full.Game = g
	fo, vo := full.Observe(nil), vis.Observe(nil)
	if len(fo) != len(vo) || len(vo) != len(RLChannels)*71*71 {
		t.Fatalf("the shapes differ: %d, %d", len(fo), len(vo))
	}
	n := 71 * 71
	known := 0
	for i := range n {
		if vo[i] == 1 {
			known++
		}
		for ch := range RLChannels {
			if vo[ch*n+i] != 0 && vo[ch*n+i] != fo[ch*n+i] {
				t.Errorf("channel %s at %d: %d, %d in full", RLChannels[ch], i, vo[ch*n+i], fo[ch*n+i])
			}
		}
	}
	if known != 1 {
		t.Errorf("known: %d tiles, want 1", known)
	}
	if s := vis.Stats(nil); s[19] != 0 || s[20] != 0 || s[21] != 0 {
		t.Errorf("the stairs unseen show: %v", s[19:22])
	}
}

// Going down earns the floor once; the end of the run its reward, the
// steps after none.
func TestRLEnvReward(t *testing.T) {
	d := rlCourse(t)
	e, _ := NewRLEnv(d, DefaultRLConfig)
	e.Reset("reward")
	g := e.Game
	g.Player = g.Stairs
	if e.Mask()&(1<<rlStairs) == 0 {
		t.Fatal("the stairs are not in the mask on them")
	}
	r, done, _, err := e.Step(rlStairs)
	if err != nil || done || r != (RLReward{Floor: 1}) || g.Depth != 2 {
		t.Fatalf("down: %+v, %v, %v, depth %d", r, done, err, g.Depth)
	}
	g.Fullness, g.HP = 0, 1
	for range 100 {
		r, done, _, err = e.Step(rlWait)
		if err != nil || done {
			break
		}
	}
	if !done || r.Death != -1 || r.Floor != 0 || e.Total != (RLReward{Floor: 1, Death: -1}) {
		t.Fatalf("starving: %+v, %v, %v, total %+v, over %q", r, done, err, e.Total, g.Over)
	}
	if _, _, _, err := e.Step(rlWait); err == nil {
		t.Error("a step after the end")
	}
}

// MaxSteps cuts a run, not over.
func TestRLEnvTruncated(t *testing.T) {
	c := DefaultRLConfig
	c.MaxSteps = 3
	e, _ := NewRLEnv(rlCourse(t), c)
	e.Reset("cut")
	for i := range 3 {
		_, done, truncated, err := e.Step(rlWait)
		if err != nil || done || truncated != (i == 2) {
			t.Fatalf("step %d: %v, %v, %v", i, done, truncated, err)
		}
	}
}

// The shaping Stairs earns a step nearer the stairs, loses a step away,
// and nothing for going there and back; none on going down.
func TestRLEnvStairsShaping(t *testing.T) {
	c := DefaultRLConfig
	c.Reward.Stairs = 1
	e, _ := NewRLEnv(rlCourse(t), c)
	e.Reset("shape")
	g := e.Game
	dist := g.distances(g.Stairs, false)
	at := func(p Point) int { i, _ := g.index(p); return dist[i] }
	// A tile next to the stairs, the player there.
	var near, dir Point
	for _, name := range clockwise {
		d := Directions[name]
		if p := g.Stairs.Add(d); at(p) == 1 && g.MonsterAt(p) == nil {
			near, dir = p, d
			break
		}
	}
	g.Player = near
	e.potential = e.stairsPotential()
	back := directionName(Point{-dir.X, -dir.Y})
	toward := slices.Index(clockwise, back)
	r, _, _, err := e.Step(toward)
	if err != nil || g.Player != g.Stairs || r.Stairs != 1.0/rlStairsWay {
		t.Fatalf("a step nearer: %+v, at %v (stairs %v), %v", r, g.Player, g.Stairs, err)
	}
	if r, _, _, _ = e.Step(rlStairs); r.Stairs != 0 || r.Floor != 1 {
		t.Fatalf("down: %+v", r)
	}
}

// Eating eats a food carried, a turn, the fullness back; the mask has it
// only with a food, the stats count them.
func TestRLEnvEat(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("eat")
	g := e.Game
	var food *ItemDef
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryFood && def.Effect != EffectRotten {
			food = def
			break
		}
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it.Def.Category == CategoryFood })
	if e.Mask()&(1<<rlEat) != 0 || e.Stats(nil)[24] != 0 {
		t.Fatal("eating without a food")
	}
	g.Inventory = append(g.Inventory, &Item{Def: food, Glyph: food.Glyph, Known: true})
	g.Fullness = 10
	turn := g.Turn
	if e.Mask()&(1<<rlEat) == 0 || e.Stats(nil)[24] != 1 {
		t.Fatal("no eating with a food")
	}
	if _, _, _, err := e.Step(rlEat); err != nil {
		t.Fatal(err)
	}
	if g.Fullness <= 10 || g.Turn != turn+1 || len(rlFoods(g)) != 0 {
		t.Errorf("after eating: fullness %d, turns %d, foods %d", g.Fullness, g.Turn-turn, len(rlFoods(g)))
	}
}

// The items lying show by their categories (food in food, a grass in
// grass), the shop's in shop only.
func TestRLEnvItemChannels(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("food")
	g := e.Game
	var food, grass *ItemDef
	for _, def := range g.Dungeon.Items {
		switch {
		case def.Category == CategoryFood && food == nil:
			food = def
		case def.Category == CategoryGrass && grass == nil:
			grass = def
		}
	}
	g.Items, g.Monsters = nil, nil
	g.Items = append(g.Items, &Item{Def: food, Glyph: food.Glyph, Pos: g.Player.Add(Point{1, 0})},
		&Item{Def: grass, Glyph: grass.Glyph, Pos: g.Player.Add(Point{-1, 0})},
		&Item{Def: grass, Glyph: grass.Glyph, Pos: g.Player.Add(Point{0, 1}), ForSale: true})
	obs := e.Observe(nil)
	v := e.Config.View
	n, c := v*v, v/2*v+v/2
	ch := func(name string) int { return slices.Index(RLChannels, name) * n }
	for _, tc := range []struct {
		at   int
		want string
	}{{c + 1, "food"}, {c - 1, "grass"}, {c + v, "shop"}} {
		for _, name := range RLChannels[5:] {
			got := obs[ch(name)+tc.at]
			if want := name == tc.want; (got == 1) != want {
				t.Errorf("the %s item: channel %s is %d", tc.want, name, got)
			}
		}
	}
	for cat, k := range rlCategories {
		if k < 11 || k >= len(RLChannels) {
			t.Errorf("%s: channel %d", cat, k)
		}
	}
	if RLChannels[11] != "food" || RLChannels[16] != "grass" || rlCategories[CategoryGrass] != 16 {
		t.Errorf("channels: %v", RLChannels)
	}
}

// The stats tell the way to the nearest food on foot; none without one.
func TestRLEnvNearestFood(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("nearest")
	g := e.Game
	var food *ItemDef
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryFood {
			food = def
			break
		}
	}
	at := slices.Index(RLStats, "food_known")
	g.Items = nil
	if s := e.Stats(nil); s[at] != 0 || s[at+1] != 0 || s[at+2] != 0 {
		t.Fatalf("no food: %v", s[at:at+3])
	}
	// One far on the floor, one next to the player: the next one.
	dist := g.distances(g.Player, false)
	var far, near Point
	for y := range g.Level.H {
		for x := range g.Level.W {
			p := Point{x, y}
			i, _ := g.index(p)
			if dist[i] > 5 && g.Level.At(p).Walkable() {
				far = p
			}
			if dist[i] == 1 && g.Level.At(p).Walkable() && near == (Point{}) {
				near = p
			}
		}
	}
	g.Items = []*Item{{Def: food, Glyph: food.Glyph, Pos: far}, {Def: food, Glyph: food.Glyph, Pos: near}}
	s := e.Stats(nil)
	if s[at] != 1 || s[at+1] != float64(near.X-g.Player.X) || s[at+2] != float64(near.Y-g.Player.Y) {
		t.Errorf("the nearest: %v, want the way to %v from %v", s[at:at+3], near, g.Player)
	}
	if len(s) != len(RLStats) {
		t.Errorf("%d stats for %d names", len(s), len(RLStats))
	}
}

// A food picked up earns Food, the first FoodLimit of a run; eating
// none.
func TestRLEnvFoodReward(t *testing.T) {
	c := DefaultRLConfig
	c.Reward.Food, c.FoodLimit = 0.2, 2
	e, _ := NewRLEnv(rlCourse(t), c)
	e.Reset("foodreward")
	g := e.Game
	var food *ItemDef
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryFood && def.Effect != EffectRotten {
			food = def
			break
		}
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it.Def.Category == CategoryFood })
	g.Fullness = 50
	var got []float64
	for range 3 {
		g.Items = append(g.Items, &Item{Def: food, Glyph: food.Glyph, Pos: g.Player})
		r, _, _, err := e.Step(rlPickup)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r.Food)
	}
	if !slices.Equal(got, []float64{0.2, 0.2, 0}) {
		t.Errorf("the rewards of 3 foods picked up, 2 at most: %v", got)
	}
	if r, _, _, _ := e.Step(rlEat); r.Food != 0 {
		t.Errorf("eating: %v", r.Food)
	}
	if e.Total.Food != 0.4 {
		t.Errorf("total: %v", e.Total.Food)
	}
}

// A run recorded replays as a replay file of the game: the same events
// (checked by Replay.Play), the same end; eating too.
func TestRLEnvReplay(t *testing.T) {
	d := rlCourse(t)
	c := DefaultRLConfig
	c.Record = true
	e, _ := NewRLEnv(d, c)
	ate := false
	for k := 0; k < 40 && !ate; k++ {
		e.Reset(fmt.Sprint("replay", k))
		rng := rand.New(rand.NewPCG(uint64(k), 4))
		for range 3000 {
			m := e.Mask()
			a := RLRandom(rng, m)
			if m&(1<<rlEat) != 0 {
				a, ate = rlEat, true
			}
			_, done, _, err := e.Step(a)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				break
			}
		}
		if k > 0 && !ate {
			continue
		}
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
	if !ate {
		t.Error("no run ate")
	}
	e.Config.Record = false
	if err := e.WriteReplay(io.Discard); err == nil {
		t.Error("a replay not recorded")
	}
}

// The first step of the way to the stairs: following it walks there, a
// step shorter each time.
func TestRLEnvStairsStep(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("way")
	g := e.Game
	g.Monsters = nil
	g.Traps = nil // a trap on the way can move the player off it
	at := slices.Index(RLStats, "stairs_step_dx")
	s := e.Stats(nil)
	walk := int(s[at+2])
	if walk <= 0 || len(s) != len(RLStats) {
		t.Fatalf("the walk %d, %d stats", walk, len(s))
	}
	for walk > 0 {
		step := Point{int(s[at]), int(s[at+1])}
		a := slices.IndexFunc(clockwise, func(n string) bool { return Directions[n] == step })
		if a < 0 {
			t.Fatalf("no step at %v, %d from the stairs", g.Player, walk)
		}
		g.Monsters = nil
		if _, done, _, err := e.Step(a); err != nil || done {
			t.Fatalf("stepping: %v %v", done, err)
		}
		g.Monsters = nil
		s = e.Stats(nil)
		if int(s[at+2]) != walk-1 {
			t.Fatalf("at %v the walk %v, want %d", g.Player, s[at+2], walk-1)
		}
		walk--
	}
	if g.Player != g.Stairs || s[at] != 0 || s[at+1] != 0 {
		t.Errorf("at %v, the stairs %v, step %v", g.Player, g.Stairs, s[at:at+2])
	}
}

// An item of a shop picked up can be put back, and the player owes
// nothing; the mask has it only with one and nothing underfoot.
func TestRLEnvPutBack(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	var shop *Item
	for k := 0; k < 200 && shop == nil; k++ {
		e.Reset(fmt.Sprint("shop", k))
		for _, it := range e.Game.Items {
			if it.ForSale {
				shop = it
				break
			}
		}
	}
	if shop == nil {
		t.Skip("no shop on the first floors")
	}
	g := e.Game
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return !m.Keeper })
	if e.Mask()&(1<<rlPutBack) != 0 {
		t.Fatal("putting back with nothing of the shop")
	}
	g.Player = shop.Pos
	if e.Mask()&(1<<rlPickup) != 0 {
		t.Error("picking up an item of the shop")
	}
	// (Taken all the same, as an item of the shop may come to the
	// inventory otherwise.)
	if _, _, _, err := e.Step(rlPickup); err != nil || rlUnpaid(g) != shop || g.debt() == 0 {
		t.Fatalf("picking up: %v, unpaid %v, owes %d", err, rlUnpaid(g), g.debt())
	}
	if e.Mask()&(1<<rlPutBack) == 0 {
		t.Fatal("no putting back with an item of the shop")
	}
	if _, _, _, err := e.Step(rlPutBack); err != nil {
		t.Fatal(err)
	}
	if it, ok := g.ItemAt(g.Player); !ok || it != shop || !it.ForSale || g.debt() != 0 || rlUnpaid(g) != nil {
		t.Errorf("put back: underfoot %v, owes %d, unpaid %v", it, g.debt(), rlUnpaid(g))
	}
	if e.Mask()&(1<<rlPutBack) != 0 {
		t.Error("putting back with nothing of the shop")
	}
}

// No step into a monster but an ally, no attack with no enemy next to
// the player: they take no turn, or a turn for nothing.
func TestRLEnvMaskMonsters(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("monsters")
	g := e.Game
	g.Monsters = nil
	var a int
	var to Point
	for i, name := range clockwise {
		if g.canStep(Directions[name]) {
			a, to = i, g.Player.Add(Directions[name])
			break
		}
	}
	m := e.Mask()
	if m&(1<<a) == 0 || m&(1<<rlAttack) != 0 {
		t.Fatalf("alone: mask %b", m)
	}
	def := g.Dungeon.Monsters[0]
	g.Monsters = []*Monster{{Def: def, Pos: to, HP: 10, MaxHP: 10}}
	m = e.Mask()
	if m&(1<<a) != 0 || m&(1<<rlAttack) == 0 {
		t.Errorf("an enemy there: mask %b", m)
	}
	g.Monsters[0].Ally = true
	m = e.Mask()
	if m&(1<<a) == 0 || m&(1<<rlAttack) != 0 {
		t.Errorf("an ally there: mask %b", m)
	}
}

// Healing drinks the grass that heals least first; the mask has it only
// with one, the stats count them.
func TestRLEnvHeal(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("heal")
	g := e.Game
	var heals []*ItemDef
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryGrass && def.Effect == EffectHeal {
			heals = append(heals, def)
		}
	}
	if len(heals) < 2 {
		t.Fatalf("%d grasses that heal", len(heals))
	}
	slices.SortFunc(heals, func(a, b *ItemDef) int { return b.Strength - a.Strength })
	at := slices.Index(RLStats, "heals")
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it.Def.Effect == EffectHeal })
	if e.Mask()&(1<<rlHeal) != 0 || e.Stats(nil)[at] != 0 {
		t.Fatal("healing with no grass")
	}
	// The most healing first in the inventory: the least is drunk.
	for _, def := range heals {
		g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph, Known: true})
		g.identified[def.ID] = true
	}
	if e.Mask()&(1<<rlHeal) == 0 || e.Stats(nil)[at] != float64(len(heals)) {
		t.Fatal("no healing with the grasses")
	}
	g.Sealed = true
	if e.Mask()&(1<<rlHeal) != 0 || e.Mask()&(1<<rlEat) != 0 {
		t.Error("healing or eating sealed")
	}
	g.Sealed = false
	g.HP = 1
	if _, _, _, err := e.Step(rlHeal); err != nil {
		t.Fatal(err)
	}
	least := heals[len(heals)-1]
	if slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def == least }) || g.HP <= 1 {
		t.Errorf("drunk: HP %d, the inventory still has %s", g.HP, least.Name)
	}
	if !slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def == heals[0] }) {
		t.Errorf("%s drunk", heals[0].Name)
	}
}

// The stats tell the way to the nearest grass that heals, on foot; not
// to another grass, nor to one of a shop.
func TestRLEnvNearestHeal(t *testing.T) {
	e, _ := NewRLEnv(rlCourse(t), DefaultRLConfig)
	e.Reset("nearestheal")
	g := e.Game
	var heal, other *ItemDef
	for _, def := range g.Dungeon.Items {
		switch {
		case def.Category == CategoryGrass && def.Effect == EffectHeal && heal == nil:
			heal = def
		case def.Category == CategoryGrass && def.Effect != EffectHeal && other == nil:
			other = def
		}
	}
	g.identified[heal.ID] = true
	at := slices.Index(RLStats, "heal_known")
	dist := g.distances(g.Player, false)
	var near, far Point
	for y := range g.Level.H {
		for x := range g.Level.W {
			p := Point{x, y}
			i, _ := g.index(p)
			if dist[i] > 5 && g.Level.At(p).Walkable() {
				far = p
			}
			if dist[i] == 1 && g.Level.At(p).Walkable() && near == (Point{}) {
				near = p
			}
		}
	}
	g.Items = []*Item{{Def: other, Glyph: other.Glyph, Pos: near}, {Def: heal, Glyph: heal.Glyph, Pos: near, ForSale: true}}
	if s := e.Stats(nil); s[at] != 0 || s[at+1] != 0 || s[at+2] != 0 {
		t.Fatalf("no grass that heals but the shop's: %v", s[at:at+3])
	}
	g.Items = append(g.Items, &Item{Def: heal, Glyph: heal.Glyph, Pos: far})
	s := e.Stats(nil)
	if s[at] != 1 || s[at+1] != float64(far.X-g.Player.X) || s[at+2] != float64(far.Y-g.Player.Y) {
		t.Errorf("the grass that heals: %v, want the way to %v from %v", s[at:at+3], far, g.Player)
	}
	if len(s) != len(RLStats) {
		t.Errorf("%d stats for %d names", len(s), len(RLStats))
	}
}

// A grass that heals, not identified (the cave), is known to a learner
// shown all the floor, not to one shown only what the player knows.
func TestRLEnvHealUnknown(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	at := slices.Index(RLStats, "heals")
	for _, visible := range []bool{false, true} {
		c := DefaultRLConfig
		c.Visible = visible
		e, _ := NewRLEnv(d, c)
		e.Reset("healunknown")
		g := e.Game
		i := slices.IndexFunc(g.Dungeon.Items, func(def *ItemDef) bool {
			return def.Category == CategoryGrass && def.Effect == EffectHeal
		})
		def := g.Dungeon.Items[i]
		if g.identified[def.ID] {
			t.Fatalf("%s identified at first", def.Name)
		}
		g.Inventory = append(g.Inventory, &Item{Def: def, Glyph: def.Glyph})
		healing := e.Mask()&(1<<rlHeal) != 0
		if n := e.Stats(nil)[at]; healing == visible || n != map[bool]float64{false: 1, true: 0}[visible] {
			t.Errorf("Visible %v: heal in the mask %v, heals %v", visible, healing, n)
		}
	}
}

// Reading reads the cheapest scroll for the room carried (not
// identified: known with all the floor shown), a turn; the mask has it
// only with one, not with the mouth sealed, nor with Visible before it
// is identified; the stats count them and tell the way to the nearest
// lying; picking one up earns Scroll, the first ScrollLimit of a run.
func TestRLEnvRead(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	var room []*ItemDef
	var other *ItemDef
	for _, def := range d.Items {
		switch {
		case rlRoomScroll(def):
			room = append(room, def)
		case def.Category == CategoryScroll && other == nil:
			other = def
		}
	}
	if len(room) < 2 || other == nil {
		t.Fatalf("%d scrolls for the room", len(room))
	}
	slices.SortFunc(room, func(a, b *ItemDef) int { return b.Price - a.Price })
	if room[0].Price == room[len(room)-1].Price {
		t.Fatal("the scrolls for the room at one price")
	}
	at := slices.Index(RLStats, "scrolls")
	c := DefaultRLConfig
	c.Reward.Scroll, c.ScrollLimit = 0.3, 1
	e, _ := NewRLEnv(d, c)
	e.Reset("read")
	g := e.Game
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it.Def.Category == CategoryScroll })
	g.Inventory = append(g.Inventory, &Item{Def: other, Glyph: other.Glyph})
	if e.Mask()&(1<<rlRead) != 0 || e.Stats(nil)[at] != 0 {
		t.Fatal("reading with no scroll for the room")
	}
	var got []float64
	for _, def := range []*ItemDef{room[0], room[len(room)-1]} {
		g.Items = append(g.Items, &Item{Def: def, Glyph: def.Glyph, Pos: g.Player})
		r, _, _, err := e.Step(rlPickup)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r.Scroll)
	}
	if !slices.Equal(got, []float64{0.3, 0}) {
		t.Errorf("the rewards of 2 scrolls picked up, 1 at most: %v", got)
	}
	if g.identified[room[0].ID] || g.identified[room[len(room)-1].ID] {
		t.Fatal("identified at first")
	}
	if e.Mask()&(1<<rlRead) == 0 || e.Stats(nil)[at] != 2 {
		t.Fatalf("no reading with 2 scrolls for the room: stats %v", e.Stats(nil)[at])
	}
	g.Sealed = true
	if e.Mask()&(1<<rlRead) != 0 {
		t.Error("reading sealed")
	}
	g.Sealed = false
	turn := g.Turn
	if _, _, _, err := e.Step(rlRead); err != nil {
		t.Fatal(err)
	}
	cheapest := room[len(room)-1]
	if g.Turn == turn || slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def == cheapest }) {
		t.Errorf("read: turns %d, the inventory still has %s", g.Turn-turn, cheapest.Name)
	}
	if !slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def == room[0] }) {
		t.Errorf("%s read", room[0].Name)
	}
	// The way to the nearest lying; none with Visible, not identified.
	g.Items = append(g.Items, &Item{Def: room[0], Glyph: room[0].Glyph, Pos: g.Player})
	if s := e.Stats(nil); s[at+1] != 1 || s[at+2] != 0 || s[at+3] != 0 {
		t.Errorf("the scroll underfoot: %v", s[at:at+4])
	}
	e.Config.Visible = true
	if e.Mask()&(1<<rlRead) != 0 || e.Stats(nil)[at] != 0 {
		t.Error("Visible: reading a scroll not identified")
	}
	if len(e.Stats(nil)) != len(RLStats) {
		t.Errorf("%d stats for %d names", len(e.Stats(nil)), len(RLStats))
	}
}

// Equipping: the strongest weapon carried first, then the shield; none
// weaker than the one equipped, cursed, or of the shop; none over a
// cursed one equipped.
func TestRLEnvEquip(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	var weapons []*ItemDef
	var shield *ItemDef
	for _, def := range d.Items {
		switch {
		case def.Category == CategoryWeapon && def.Strength > 0:
			weapons = append(weapons, def)
		case def.Category == CategoryShield && def.Strength > 0 && shield == nil:
			shield = def
		}
	}
	slices.SortFunc(weapons, func(a, b *ItemDef) int { return a.Strength - b.Strength })
	if len(weapons) < 2 || weapons[0].Strength == weapons[len(weapons)-1].Strength || shield == nil {
		t.Fatal("no weapons of two strengths and a shield")
	}
	weak, strong := weapons[0], weapons[len(weapons)-1]
	at := slices.Index(RLStats, "gear")
	e, _ := NewRLEnv(d, DefaultRLConfig)
	e.Reset("equip")
	g := e.Game
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool {
		return it.Def.Category == CategoryWeapon || it.Def.Category == CategoryShield
	})
	if e.Mask()&(1<<rlEquip) != 0 || e.Stats(nil)[at] != 0 {
		t.Fatal("equipping with nothing")
	}
	add := func(def *ItemDef) *Item {
		it := &Item{Def: def, Glyph: def.Glyph, Known: true}
		g.Inventory = append(g.Inventory, it)
		return it
	}
	w1, w2, s := add(weak), add(strong), add(shield)
	sale := add(strong)
	sale.Upgrade, sale.ForSale = 5, true
	bad := add(strong)
	bad.Upgrade, bad.Cursed = 5, true
	if e.Mask()&(1<<rlEquip) == 0 || e.Stats(nil)[at] != 2 {
		t.Fatalf("gear %v", e.Stats(nil)[at])
	}
	turn := g.Turn
	if _, _, _, err := e.Step(rlEquip); err != nil {
		t.Fatal(err)
	}
	if !w2.Equipped || w1.Equipped || g.Turn == turn {
		t.Fatalf("equipped %v %v, turns %d", w1.Equipped, w2.Equipped, g.Turn-turn)
	}
	if _, _, _, err := e.Step(rlEquip); err != nil {
		t.Fatal(err)
	}
	if !s.Equipped || sale.Equipped || bad.Equipped {
		t.Fatalf("shield %v, of the shop %v, cursed %v", s.Equipped, sale.Equipped, bad.Equipped)
	}
	if e.Mask()&(1<<rlEquip) != 0 || e.Stats(nil)[at] != 0 {
		t.Error("equipping still")
	}
	// Under a cursed weapon, none; with Visible, a curse not known.
	w2.Equipped, s.Equipped = false, false
	w1.Equipped, w1.Cursed = true, true
	if gear := e.gear(); len(gear) != 1 || gear[0] != s {
		t.Errorf("under a cursed weapon: %d", len(gear))
	}
	w1.Equipped, w1.Cursed = false, false
	e.Config.Visible = true
	if gear := e.gear(); len(gear) != 2 || gear[0] != bad {
		t.Errorf("Visible: the cursed one not known first: %d", len(gear))
	}
	bad.CurseTold = true
	if gear := e.gear(); len(gear) != 2 || gear[0] != w2 {
		t.Errorf("Visible: the cursed one known: %d", len(gear))
	}
}

// Fetching: steps toward the nearest item wanted, and picks it up there;
// not a weapon weaker than one carried, nothing with the inventory full.
func TestRLEnvFetch(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	var food, weapon *ItemDef
	for _, def := range d.Items {
		switch {
		case def.Category == CategoryFood && food == nil:
			food = def
		case def.Category == CategoryWeapon && def.Strength > 0 && weapon == nil:
			weapon = def
		}
	}
	at := slices.Index(RLStats, "fetch_walk")
	e, _ := NewRLEnv(d, DefaultRLConfig)
	e.Reset("fetch")
	g := e.Game
	g.Items, g.Monsters, g.Traps = nil, nil, nil
	if e.Mask()&(1<<rlFetch) != 0 || e.Stats(nil)[at] != 0 {
		t.Fatal("fetching nothing")
	}
	dist := g.distances(g.Player, false)
	var p Point
	for i, n := range dist {
		if n == 3 {
			p = Point{i % g.Level.W, i / g.Level.W}
			break
		}
	}
	// A weapon no stronger than one carried is not wanted.
	held := &Item{Def: weapon, Glyph: weapon.Glyph, Known: true}
	g.Inventory = append(g.Inventory, held)
	g.Items = append(g.Items, &Item{Def: weapon, Glyph: weapon.Glyph, Pos: p, Known: true})
	if e.Mask()&(1<<rlFetch) != 0 {
		t.Fatal("fetching a weapon as strong as one carried")
	}
	g.Items = []*Item{{Def: food, Glyph: food.Glyph, Pos: p}}
	carried := len(g.Inventory)
	for k := 3; k > 0; k-- {
		if s := e.Stats(nil); s[at] != float64(k) || e.Mask()&(1<<rlFetch) == 0 {
			t.Fatalf("%d steps away: walk %v", k, s[at])
		}
		if _, _, _, err := e.Step(rlFetch); err != nil {
			t.Fatal(err)
		}
	}
	if g.Player != p || len(g.Inventory) != carried+1 {
		t.Fatalf("at %v (the food at %v), carried %d of %d", g.Player, p, len(g.Inventory), carried+1)
	}
	g.Items = []*Item{{Def: food, Glyph: food.Glyph, Pos: g.Player.Add(Directions["left"])}}
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		g.Inventory = append(g.Inventory, &Item{Def: food, Glyph: food.Glyph})
	}
	if e.Mask()&(1<<rlFetch) != 0 {
		t.Error("fetching with the inventory full")
	}
}
