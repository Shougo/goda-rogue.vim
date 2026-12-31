package rogue

import (
	"cmp"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestBotsPlay: the bots play runs to their end through Do only, without
// an error, without stealing, the game sound after every action
// (checkGame): the bots are random play too.
func TestBotsPlay(t *testing.T) {
	d := cave()
	// With the race detector, one run of each bot, its first actions: the
	// bots go deep, and it is several times slower.
	runs, actions := 3, 30000
	if raceDetector {
		runs, actions = 1, 1500
	}
	for style := range botStyles {
		for i := range runs {
			t.Run(fmt.Sprint(BotStyle(style), i), func(t *testing.T) {
				t.Parallel()
				g := NewGame(d, fmt.Sprint("bot", i))
				b := NewBot(BotStyle(style), uint64(i))
				for n := 0; g.Over == ""; n++ {
					if n == actions {
						if !raceDetector {
							t.Fatalf("not over after %d actions, %dF", n, g.Depth)
						}
						break
					}
					action, args := b.Next(g)
					if err := g.Do(action, args); err != nil {
						t.Fatalf("%s %v: %v", action, args, err)
					}
					if strings.Contains(g.Message, sayThief) && b.thief == nil {
						// (Meant, by the trick of steal, it may.)
						t.Fatalf("stole, %dF turn %d", g.Depth, g.Turn)
					}
					if err := checkGame(g); err != nil {
						t.Fatalf("%dF turn %d, after %s %v: %v", g.Depth, g.Turn, action, args, err)
					}
				}
			})
		}
	}
}

// TestPlayBot: a run is the same for the same seed and bot, and is
// counted.
func TestPlayBot(t *testing.T) {
	d := cave()
	// (Its first actions: whole runs are long now that the bots go deep.
	// A seed whose run gets past 1F, whatever the floors are now.)
	var a BotRun
	var err error
	seed := ""
	for i := 0; i < 10 && a.Depth < 2; i++ {
		seed = fmt.Sprint("same", i)
		if a, err = PlayBot(d, seed, NewBot(BotReckless, 7), 1500); err != nil {
			t.Fatal(err)
		}
	}
	b, err := PlayBot(d, seed, NewBot(BotReckless, 7), 1500)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%+v\n%+v", a, b)
	}
	// Its replay plays to the same end (the events checked), and does not
	// change the run.
	rb := NewBot(BotReckless, 7)
	rb.Replay = &strings.Builder{}
	r, err := PlayBot(d, seed, rb, 1500)
	if err != nil {
		t.Fatal(err)
	}
	// (Where the run was lost is told in the replay only.)
	if r.Cause == "monster" && (r.Position <= 0 || r.Position > rb.Replay.Len()) {
		t.Errorf("lost at %d of the replay's %d", r.Position, rb.Replay.Len())
	}
	r.Position = 0
	if !reflect.DeepEqual(a, r) {
		t.Fatalf("with a replay:\n%+v\n%+v", a, r)
	}
	rp, err := ParseReplay(strings.NewReader(rb.Replay.String()))
	if err != nil {
		t.Fatal(err)
	}
	g, err := rp.Play(d, len(rp.Actions))
	if err != nil {
		t.Fatal(err)
	}
	if g.Depth != a.Depth || g.Turn != a.Turns {
		t.Errorf("replayed: depth %d turn %d, played depth %d turn %d", g.Depth, g.Turn, a.Depth, a.Turns)
	}
	if a.Kills == 0 || a.Damage == 0 || len(a.Floors) != a.Depth || a.Depth < 2 ||
		a.Floors[0].Depth != 1 || a.Floors[0].Turn != 0 {
		t.Errorf("%+v", a)
	}
	picked := 0
	for _, f := range a.Floors {
		for _, n := range f.Picked {
			picked += n
		}
	}
	if total := sumCounts(a.Picked); picked != total || total == 0 {
		t.Errorf("picked %d on the floors, %d in all", picked, total)
	}
	// A trace plays the same run.
	if over := TraceBot(d, seed, NewBot(BotReckless, 7), 1500, func(string) {}); over != a.Over {
		t.Errorf("traced: %q, played: %q", over, a.Over)
	}
	// The kills by floor add up; every floor left has its middle, within
	// its turns (the audit, analyze -audit).
	kills := 0
	for i, f := range a.Floors {
		kills += f.Kills
		if i+1 == len(a.Floors) {
			continue
		}
		if m := f.Mid; m == nil || m.Turn < f.Turn || m.Turn > a.Floors[i+1].Turn {
			t.Errorf("floor %d (turn %d to %d): middle %+v", f.Depth, f.Turn, a.Floors[i+1].Turn, f.Mid)
		}
	}
	if kills != a.Kills {
		t.Errorf("killed %d on the floors, %d in all", kills, a.Kills)
	}
	// Too few actions: unfinished.
	c, err := PlayBot(d, "same", NewBot(BotReckless, 7), 10)
	if err != nil {
		t.Fatal(err)
	}
	if c.Cause != "unfinished" || c.Actions != 10 {
		t.Errorf("%+v", c)
	}
}

func TestBotRunCount(t *testing.T) {
	d := cave()
	r := BotRun{Picked: map[Category]int{}, Used: map[Category]int{}}
	r.count(d, []string{"3 pickup yakusou", "4 use yakusou", "5 kill nezumi1", "6 hurt 4 nezumi1", "7 hurt 2 落とし穴", "8 floor 2"})
	if r.Picked[CategoryGrass] != 1 || r.Used[CategoryGrass] != 1 || r.Kills != 1 || r.Damage != 6 {
		t.Errorf("%+v", r)
	}
}

// TestBotShoots: arrows at an enemy in a line worth them, facing it
// first; at any enemy with plenty of arrows; not at a weak one with few.
func TestBotShoots(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	arrows(g, "kiya", 5)
	g.Inventory[0].Equipped = true
	m := place(g, kind("kuma1"), Point{r.X + 3, r.Y + 3})
	g.Facing = "up"
	if a, args := b.Next(g); a != "turn" || !slices.Equal(args, []string{"downright"}) {
		t.Fatalf("%s %v", a, args)
	}
	g.Facing = "downright"
	if a, _ := b.Next(g); a != "shoot" {
		t.Fatalf("%s", a)
	}

	m.Def = kind("nezumi1")
	m.HP, m.MaxHP, m.Attack, m.Defense = m.Def.HP, m.Def.HP, m.Def.Attack, m.Def.Defense
	if a, _ := b.Next(g); a == "shoot" {
		t.Fatal("a weak one shot")
	}
	g.Inventory[0].Count = plentyArrows
	if a, _ := b.Next(g); a != "shoot" {
		t.Fatalf("plenty: %s", a)
	}
}

// TestBotShootsPressed: no arrow at an enemy farther off while an awake
// one is next to the player; one dozing there does not stop it.
func TestBotShootsPressed(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	arrows(g, "kiya", plentyArrows)
	g.Inventory[0].Equipped = true
	place(g, kind("kuma1"), Point{r.X + 3, r.Y + 3})
	next := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	next.Dozing = false
	g.Facing = "downright"
	if a, args := b.shoot(g); a != "" {
		t.Fatalf("pressed: %s %v", a, args)
	}
	next.Dozing = true
	if a, _ := b.shoot(g); a != "shoot" {
		t.Fatalf("one next to it dozing: %s", a)
	}
}

// TestBotShootsByBlows: with ArrowHP 4, arrows only at an enemy whose
// blows in a turn could kill the player, many arrows or few.
func TestBotShootsByBlows(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	b.ArrowHP = 4
	arrows(g, "kiya", plentyArrows)
	g.Inventory[0].Equipped = true
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 3})
	g.Facing = "downright"
	if a, _ := b.Next(g); a == "shoot" {
		t.Fatal("shot one that cannot kill")
	}
	g.HP = lethalBlows(g, m)
	if a, _ := b.Next(g); a != "shoot" {
		t.Fatalf("low HP: %s", a)
	}
}

// TestBotShootsAny: with ArrowHP 6, arrows at any awake enemy in line,
// with one arrow left too; not at one dozing.
func TestBotShootsAny(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	arrows(g, "kiya", 1)
	g.Inventory[0].Equipped = true
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 3})
	m.Dozing = false
	g.Facing = "downright"
	if a, _ := b.Next(g); a == "shoot" {
		t.Fatal("ArrowHP 0: shot a rat with one arrow")
	}
	b.ArrowHP = 6
	if a, _ := b.Next(g); a != "shoot" {
		t.Fatalf("ArrowHP 6: %s", a)
	}
	m.Dozing = true
	if a, _ := b.Next(g); a == "shoot" {
		t.Fatal("ArrowHP 6: shot one dozing")
	}
}

// TestBotDanger: an enemy next to the player it would lose to is blown
// away with a staff, or left by the stairs.
func TestBotDanger(t *testing.T) {
	// (No doorway by the player: it would step out.)
	g, r := roomGameWhere(t, 8, 3, walledCorner)
	b := NewBot(BotCareful, 1)
	// (By the reckoning: what the look-ahead tries depends on the room.)
	b.LookAhead = false
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("ryu4"), Point{r.X + 2, r.Y + 1})
	if !b.dangerous(g, []*Monster{m}) {
		t.Fatal("not dangerous")
	}
	staff := carry(g, "fukitobashi", 0)
	staff.Charges = 3
	g.Facing = "right"
	if a, _ := b.Next(g); a != "inventory" || len(b.plan) != 2 || b.plan[1].label != commandWave {
		t.Fatalf("%s %+v", a, b.plan)
	}

	// Against the wall, the dragon would not fly: no staff (by the
	// reckoning: the look-ahead may try it, hopeless as it is).
	b.plan = nil
	// A row with rock on the right of the room (not a doorway).
	y := r.Y + 1
	for g.Level.At(Point{r.X + r.W, y}).Walkable() {
		y++
	}
	g.Player = Point{r.X + r.W - 2, y}
	m.Pos = Point{r.X + r.W - 1, y}
	if n := blowAwayFlight(g, m); n != 0 {
		t.Fatalf("flight against the wall: %d", n)
	}
	if a, _ := b.Next(g); a == "inventory" && len(b.plan) == 2 && b.plan[1].label == commandWave {
		t.Fatalf("waved at a dragon against the wall: %+v", b.plan)
	}
	g.Player = Point{r.X + 1, y}
	m.Pos = Point{r.X + 2, y}
	// (The room is the first big enough on the floors of the cave: its
	// width and doorways change with the data.)
	if n, want := blowAwayFlight(g, m), min(r.W-3, blowAwayTiles); n != want {
		t.Fatalf("flight across the room: %d, want %d", n, want)
	}

	// No staff: to the stairs, away from it.
	b.plan = nil
	g.Inventory = nil
	g.Stairs = Point{r.X, y}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	if a, args := b.Next(g); a != "move" || !slices.Equal(args, []string{"left"}) {
		t.Fatalf("%s %v", a, args)
	}
}

// TestDangerousFloor: a floor is dangerous when enough of its monsters
// (by the table) would beat the player.
func TestDangerousFloor(t *testing.T) {
	g := NewGame(cave(), "floor")
	b := NewBot(BotCareful, 1)
	if b.dangerousFloor(g) {
		t.Error("1F dangerous")
	}
	g.Depth = 30
	if !b.dangerousFloor(g) {
		t.Error("30F at level 1 not dangerous")
	}
}

// TestDangerousFar: one on one is reckoned next to the player, wherever
// the monster is: far away or of the table, it is as dangerous.
func TestDangerousFar(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y}
	near := place(g, kind("kuma2"), Point{r.X + 1, r.Y})
	far := place(g, kind("kuma2"), Point{r.X + 7, r.Y + 2})
	// Across the floor: it would come after the turns reckoned.
	far.Pos = Point{g.Level.W - 1 - r.X, g.Level.H - 1 - r.Y}
	if chebyshev(far.Pos, g.Player) <= riskTurns {
		far.Pos = Point{r.X + riskTurns + 2, r.Y}
	}
	if !NewBot(BotCareful, 1).dangerous(g, []*Monster{far}) {
		t.Error("far: not dangerous")
	}
	if !NewBot(BotCareful, 1).dangerous(g, []*Monster{near}) {
		t.Error("near: not dangerous")
	}
}

// TestUseless: the bots keep only what they use, and drop the rest when
// the inventory is full and something is in sight.
func TestUseless(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	sword := carry(g, "katana", 0)
	sword.Equipped = true
	weak := carry(g, "tetsuken", 0)
	strong := carry(g, "katana", 2)
	if !useless(g, weak) || useless(g, strong) || useless(g, sword) {
		t.Errorf("useless: weak %v, strong %v, equipped %v", useless(g, weak), useless(g, strong), useless(g, sword))
	}
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "yakusou", 0)
	}
	putAtFoot(g, "onigiri").Pos = Point{r.X + 3, r.Y}
	strong.Equipped, sword.Equipped = true, false
	if a, _ := b.tidy(g); a != "inventory" || b.plan[1].label != commandDrop || (b.plan[0].item != weak && b.plan[0].item != sword) {
		t.Errorf("%s %+v", a, b.plan)
	}
}

// TestDeathChance: the chances of an attack add up to 1, and the chance of
// dying grows with the enemies and falls with the HP.
func TestDeathChance(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("kuma1"), Point{r.X + 2, r.Y + 1})
	var sum float64
	for _, p := range hitDamages(g, m) {
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatalf("sum %v", sum)
	}
	g.HP = 1
	if d := deathChance(g, []*Monster{m}); d < 0.5 {
		t.Errorf("1 HP: %v", d)
	}
	g.HP = 1000
	if d := deathChance(g, []*Monster{m}); d != 0 {
		t.Errorf("1000 HP: %v", d)
	}
	g.HP = 30
	one := deathChance(g, []*Monster{m})
	n := place(g, kind("kuma1"), Point{r.X + 2, r.Y + 2})
	two := deathChance(g, []*Monster{m, n})
	if two <= one {
		t.Errorf("one %v, two %v", one, two)
	}
}

// sumCounts returns the sum of the counts of m.
func sumCounts(m map[Category]int) int {
	n := 0
	for _, k := range m {
		n += k
	}
	return n
}

// TestBotCheapestAnswer: in danger, the bot uses the cheapest answer that
// is enough: a healing grass before a staff, the staff without the grass;
// out of danger, neither.
func TestBotCheapestAnswer(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 1, r.Y + 1}
	place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 1})
	g.Inventory = nil
	staff := carry(g, "fukitobashi", 0)
	staff.Charges = 3
	grass := carry(g, "yakusou", 0)
	// (A player strong enough that the grass heals a third of its HP:
	// worth less than a wave of the staff.)
	g.MaxHP = 150

	g.HP = g.MaxHP
	if a, _ := b.Next(g); a == "inventory" {
		t.Fatalf("full HP: %s %+v", a, b.plan)
	}
	g.HP = 2
	if a, _ := b.Next(g); a != "inventory" || b.plan[0].item != grass {
		t.Fatalf("with a grass: %s %+v", a, b.plan)
	}
	g.Inventory = []*Item{staff}
	g.Facing = "right"
	if a, _ := b.Next(g); a != "inventory" || b.plan[0].item != staff || b.plan[1].label != commandWave {
		t.Fatalf("with a staff: %s %+v", a, b.plan)
	}
}

// TestBotFirstStrike: the bot waits for an enemy two steps away to come
// next to it rather than step next to it; not for a dozing one (by a
// tile it checks for a trap first: CheckBySleepers).
func TestBotFirstStrike(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 1})
	goal := func(p Point) bool { return p == Point{r.X + 4, r.Y + 1} }
	if a, _ := b.approach(g, goal); a != "wait" {
		t.Errorf("awake: %s", a)
	}
	m.Dozing = true
	g.markSafe(Point{r.X + 1, r.Y + 1})
	if a, _ := b.approach(g, goal); a != "move" {
		t.Errorf("dozing: %s", a)
	}
}

// TestBotStepBack: two enemies next to the player in a room, a corridor
// behind it: the bot steps back into the corridor to fight them one by
// one, if that is enough.
func TestBotStepBack(t *testing.T) {
	g := find(t, func(g *Game) bool { return len(g.Level.Rooms) > 1 })
	b := NewBot(BotCareful, 1)
	g.Monsters, g.Items, g.Traps = nil, nil, nil
	g.Stairs = Point{-1, -1}
	// A corridor tile next to a room tile: the player on the room
	// tile, two enemies on the other side.
	var at, back Point
	found := false
	for y := 1; y < g.Level.H-1 && !found; y++ {
		for x := 1; x < g.Level.W-1 && !found; x++ {
			p := Point{x, y}
			if !g.Level.At(p).Walkable() || g.Level.RoomAt(p) < 0 {
				continue
			}
			for _, d := range []Point{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				q := p.Add(d)
				o := p.Sub(d)
				if g.Level.At(q).Walkable() && g.Level.RoomAt(q) < 0 && g.Level.RoomAt(o) >= 0 &&
					g.Level.RoomAt(o.Add(Point{d.Y, d.X})) >= 0 {
					at, back, found = p, q, true
					place(g, kind("kuma1"), o)
					place(g, kind("kuma1"), o.Add(Point{d.Y, d.X}))
					break
				}
			}
		}
	}
	if !found {
		t.Skip("no room door")
	}
	g.Player = at
	ms := b.adjacent(g)
	if len(ms) != 2 {
		t.Fatalf("%d next", len(ms))
	}
	// (Into the corridor: back, or another tile of it the layout gives.)
	name, ok := b.stepBack(g, ms)
	to := at.Add(Directions[name])
	if !ok || to != back && (g.Level.RoomAt(to) >= 0 || !g.Level.At(to).Walkable()) {
		t.Fatalf("%v %v to %v, back %v", name, ok, to, back)
	}
	if oneByOneDeath(g, ms, g.HP) >= deathChance(g, ms) {
		t.Error("one by one is not safer")
	}
}

// TestBotChecksHouse: in a monster house whose monsters sleep, the bot
// swings at a tile not known safe before stepping on it.
func TestBotChecksHouse(t *testing.T) {
	g := specialGame(t, "bighouse", func(c *FloorCounts) { c.BigRoom, c.House, c.BigHouse = 100, 100, 100 })
	b := NewBot(BotCareful, 1)
	var p Point
	found := false
	for _, name := range clockwise {
		d := Directions[name]
		if q := g.Player.Add(d); g.canStep(d) && g.MonsterAt(q) == nil && !g.IsSafe(q) {
			p, found = q, true
			break
		}
	}
	if !found {
		t.Skip("no tile to check")
	}
	if !b.checkFirst(g, p) {
		t.Fatal("no check")
	}
	g.markSafe(p)
	if b.checkFirst(g, p) {
		t.Error("checks a safe tile")
	}
	for _, m := range g.Monsters {
		m.Dozing = false
	}
	i, _ := g.index(p)
	g.Safe[i] = false
	if b.checkFirst(g, p) {
		t.Error("checks with the house awake")
	}
}

// TestBotItemCost: an item costs less the more of its kind the bot
// carries and the deeper it is; a staff's last wave costs the most.
func TestBotItemCost(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	b := NewBot(BotCareful, 1)
	g.Inventory = nil
	grass := carry(g, "yakusou", 0)
	kinds := []*ItemDef{grass.Def}
	one := b.itemCost(g, grass, kinds)
	carry(g, "yakusou", 0)
	if two := b.itemCost(g, grass, kinds); two >= one {
		t.Errorf("two %v, one %v", two, one)
	}
	g.Depth = g.Dungeon.Floors
	if deep := b.itemCost(g, grass, kinds); deep >= one/2 {
		t.Errorf("deep %v, one %v", deep, one)
	}
	staff := carry(g, "fukitobashi", 0)
	staff.Charges = 4
	many := b.itemCost(g, staff, []*ItemDef{staff.Def})
	staff.Charges = 1
	if last := b.itemCost(g, staff, []*ItemDef{staff.Def}); last <= many {
		t.Errorf("last %v, many %v", last, many)
	}
}

// TestBotRestsInRoom: with low HP in a corridor, the careful bot walks
// into a room to rest.
func TestBotRestsInRoom(t *testing.T) {
	g := find(t, func(g *Game) bool { return len(g.Level.Rooms) > 1 })
	b := NewBot(BotCareful, 1)
	g.Monsters, g.Items, g.Traps = nil, nil, nil
	var corridor Point
	found := false
	for y := 1; y < g.Level.H-1 && !found; y++ {
		for x := 1; x < g.Level.W-1 && !found; x++ {
			p := Point{x, y}
			if g.Level.At(p) == TileCorridor {
				for _, d := range Directions {
					if g.entrance(p.Add(d)) {
						corridor, found = p, true
					}
				}
			}
		}
	}
	if !found {
		t.Skip("no corridor by a room")
	}
	g.Player = corridor
	for i := range g.Seen {
		g.Seen[i] = true
	}
	g.HP = g.MaxHP / 4
	if a, _ := b.rest(g); a != "move" {
		t.Fatalf("in a corridor: %s", a)
	}
	// (A plain tile of a room next to its way out, where the bot rests:
	// not water, nor by a shop.)
	for _, r := range g.Level.Rooms {
		for y := r.Y + 1; y < r.Y+r.H-1; y++ {
			for x := r.X + 1; x < r.X+r.W-1; x++ {
				if p := (Point{x, y}); g.Level.At(p) == TileRoom && !g.inShop(p) && !b.keepersNear(g)[p] &&
					!g.entrance(p) && nextToEntrance(g, p) {
					g.Player = p
				}
			}
		}
	}
	if a, _ := b.rest(g); a != "wait" {
		t.Fatalf("in a room at %v: %s", g.Player, a)
	}
}

// TestBotThreats: enemies coming at the player count in a fight from
// when they come; a monster house awake is answered before contact.
func TestBotThreats(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X, r.Y + 1}
	g.HP = 12
	near := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	alone := fightDeath(g, []*Monster{near}, g.HP, 0)
	far := place(g, kind("kuma1"), Point{r.X + 4, r.Y + 1})
	if arrival(g, far) != 3 {
		t.Errorf("arrival %d", arrival(g, far))
	}
	if ms := b.threats(g); len(ms) != 2 {
		t.Fatalf("%d threats", len(ms))
	}
	if both := fightDeath(g, b.threats(g), g.HP, 0); both <= alone {
		t.Errorf("both %v, alone %v", both, alone)
	}
	far.Dozing = true
	if ms := b.threats(g); len(ms) != 1 {
		t.Errorf("a dozing one counts: %d", len(ms))
	}
}

// TestBotNoPacing: the careful bot does not walk back and forth between
// two tiles, as it did between an item far away and the stairs (some 8
// times a run).
func TestBotNoPacing(t *testing.T) {
	d := cave()
	// With the race detector, the first actions of each run: a run may
	// come on a floor where each action of the bot takes a second without
	// it (origin/main ebcfcae, pace1 on 17F), ten with it.
	actions := 60000
	if raceDetector {
		actions = 1500
	}
	paced := 0
	for i := range 4 {
		g := NewGame(d, fmt.Sprint("pace", i))
		b := NewBot(BotCareful, uint64(i))
		var pos []Point
		for n := 0; n < actions && g.Over == ""; n++ {
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
			if a != "move" && a != "dash" {
				pos = nil
				continue
			}
			pos = append(pos, g.Player)
			// Seven steps on two tiles.
			if k := len(pos); k >= 7 && pos[k-1] != pos[k-2] && pos[k-1] == pos[k-3] && pos[k-1] == pos[k-5] &&
				pos[k-1] == pos[k-7] && pos[k-2] == pos[k-4] && pos[k-2] == pos[k-6] {
				paced++
				pos = nil
			}
		}
	}
	if paced > 6 {
		t.Errorf("paced %d times in 4 runs", paced)
	}
}

// TestBotLastFloor: on the last floor, the careful bot goes to the stairs
// it sees, whatever lies around; on another, it does not yet.
func TestBotLastFloor(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Stairs = Point{r.X + 6, r.Y + 1}
	g.Player = Point{r.X + 2, r.Y + 1}
	g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("yakusou"), Glyph: "草", Pos: Point{r.X, r.Y + 1}})
	g.look()
	b := NewBot(BotCareful, 1)
	if a, args := b.leave(g); a != "" {
		t.Fatalf("on %dF it leaves already: %s %v", g.Depth, a, args)
	}
	g.Depth = g.Dungeon.Floors
	for range 4 {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if g.Player != g.Stairs {
		t.Errorf("on the last floor: at %v after 4 actions, the stairs at %v", g.Player, g.Stairs)
	}
}

// full fills the inventory of g with grasses of confusion, and returns
// one of them.
func full(g *Game) *Item {
	var it *Item
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		it = carry(g, "konran", 0)
	}
	return it
}

// TestBotTrade: with no room left, the bot does not walk past food: it
// walks to it, and on it eats it if none is wasted, else swaps what it
// values least for it; it gives an empty staff up first, and nothing for
// what is worth no more than what it carries.
func TestBotTrade(t *testing.T) {
	setup := func() (*Game, *Bot, *Item) {
		g, r := roomGame(t, 8, 3)
		g.Player = Point{r.X + 1, r.Y + 1}
		food := &Item{Def: g.Dungeon.Item("ookiionigiri"), Glyph: "食", Pos: Point{r.X + 3, r.Y + 1}}
		g.Items = append(g.Items, food)
		full(g)
		g.look()
		return g, NewBot(BotCareful, 1), food
	}
	step := func(g *Game, b *Bot) string {
		t.Helper()
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		for g.Prompt != nil {
			pa, pargs := b.Next(g)
			if err := g.Do(pa, pargs); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}

	// Hungry enough: it walks to the food and eats it where it lies.
	g, b, food := setup()
	g.Fullness = g.Dungeon.Rules.Fullness - food.Def.Strength
	for range 3 {
		step(g, b)
	}
	if slices.Contains(g.Items, food) || g.Fullness < g.Dungeon.Rules.Fullness-1 || len(g.Inventory) != g.Dungeon.Rules.Capacity {
		t.Fatalf("food on the floor %v, fullness %d, %d carried", slices.Contains(g.Items, food), g.Fullness, len(g.Inventory))
	}

	// Full: it swaps an empty staff for it, before any grass (one known
	// to do nothing thrown: an empty staff of a bolt is thrown still).
	g, b, food = setup()
	staff := g.Inventory[len(g.Inventory)-1]
	*staff = Item{Def: g.Dungeon.Item("tonneru"), Glyph: "杖", Known: true}
	g.identified["tonneru"] = true
	g.sortInventory()
	for range 3 {
		step(g, b)
	}
	if !slices.Contains(g.Inventory, food) || !slices.Contains(g.Items, staff) || len(g.Inventory) != g.Dungeon.Rules.Capacity {
		t.Fatalf("carried food %v, staff on the floor %v", slices.Contains(g.Inventory, food), slices.Contains(g.Items, staff))
	}
	// Nothing more: the staff it stands on is worth nothing.
	if a, _ := b.trade(g); a != "" {
		t.Errorf("it trades again: %s", a)
	}

	// With grasses only, one of them goes.
	g, b, food = setup()
	for range 3 {
		step(g, b)
	}
	if !slices.Contains(g.Inventory, food) {
		t.Error("no grass given up for the food")
	}

	// Another grass of the kind it is full of is not worth a trade.
	g, b, food = setup()
	*food = Item{Def: g.Dungeon.Item("konran"), Glyph: "草", Pos: food.Pos}
	if b.wants(g, food.Pos) || b.least(g, food) != nil {
		t.Error("it wants one more grass of confusion for one of them")
	}
}

// TestBotHealsNotFull: at full HP the bot does not drink a healing grass
// to heal, hungry (no rest) as it is (gogo 10F: 63 of 592 heals so);
// with no room left, it drinks one rather than leave it for food.
func TestBotHealsNotFull(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.HP, g.MaxHP = 5, 5
	g.Fullness = g.Dungeon.Rules.Fullness / 5
	g.identified["yakusou"] = true
	carry(g, "yakusou", 0)
	b := NewBot(BotCareful, 1)
	if a, _ := b.heal(g); a != "" {
		t.Errorf("at full HP it heals: %s", a)
	}
	g.HP = 2
	if a, _ := b.heal(g); a != "inventory" {
		t.Errorf("at 2 of 5 HP it does not heal: %q", a)
	}

	// No room: a healing grass is drunk, not left, for food.
	g, r = roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.identified["yakusou"] = true
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "yakusou", 0)
	}
	food := &Item{Def: g.Dungeon.Item("ookiionigiri"), Glyph: "食", Pos: g.Player}
	g.Items = append(g.Items, food)
	b = NewBot(BotCareful, 1)
	if a, _ := b.trade(g); a != "inventory" || len(b.plan) != 2 || b.plan[1].label != commandDrink {
		t.Errorf("it does %q, plan %+v: want to drink a grass", a, b.plan)
	}
}

// TestBotTradesNotBack: the bot does not walk to an item it gave up in
// a trade on the floor (far s2 careful 76 walked back and forth across a
// maze for the same few); to food it may.
func TestBotTradesNotBack(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	full(g)
	g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("senrigan"), Glyph: "巻", Pos: g.Player})
	b := NewBot(BotCareful, 1)
	if a, _ := b.trade(g); a != "inventory" || !b.gaveUp[b.plan[0].item] {
		t.Fatalf("%s %+v", a, b.plan)
	}
	if tr := b.traded; tr == nil || tr.TookCat != CategoryScroll || tr.Gave != tradeName(g, b.plan[0].item) {
		t.Errorf("noted: %+v", tr)
	}
	other := &Item{Def: g.Dungeon.Item("senrigan"), Glyph: "巻", Pos: Point{r.X + 3, r.Y + 1}}
	g.Items = append(g.Items, other)
	g.look()
	if !b.wants(g, other.Pos) {
		t.Fatal("not worth a trade")
	}
	b.gaveUp[other] = true
	if b.wants(g, other.Pos) {
		t.Error("it walks back to one given up")
	}
	*other = Item{Def: g.Dungeon.Item("ookiionigiri"), Glyph: "食", Pos: other.Pos}
	g.Fullness = 0
	if !b.wants(g, other.Pos) {
		t.Error("it does not walk back to food given up, hungry")
	}
}

// TestBotDeckTradeNotBack: with DeckTrade, standing on an item it gave up
// on the floor, the bot does not trade for it again; by the price, it
// may (the margin keeps it from going back and forth).
func TestBotDeckTradeNotBack(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	full(g)
	foot := &Item{Def: g.Dungeon.Item("senrigan"), Glyph: "巻", Pos: g.Player}
	g.Items = append(g.Items, foot)
	b := NewBot(BotCareful, 1)
	b.gaveUp, b.gaveUpOn = map[*Item]bool{foot: true}, g.Level
	if a, _ := b.trade(g); a != "inventory" {
		t.Errorf("by the price: %s", a)
	}
	b = NewBot(BotCareful, 1)
	b.DeckTrade = true
	b.gaveUp, b.gaveUpOn = map[*Item]bool{foot: true}, g.Level
	if a, _ := b.trade(g); a != "" {
		t.Errorf("DeckTrade, given up: %s", a)
	}
}

// TestFoodWorth: food is worth more to the bot the less fullness it
// holds, in its belly, its bag and its pots: a lot below 200, little
// above 300.
func TestFoodWorth(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	big := &Item{Def: g.Dungeon.Item("ookiionigiri")}
	noNeed := math.Inf(1)
	g.Fullness = 50
	hungry := foodWorth(g, big, noNeed)
	carry(g, "ookiionigiri", 0)
	some := foodWorth(g, big, noNeed) // 150
	p := pot(g, "hozon", 3)
	p.Contents = []*Item{{Def: g.Dungeon.Item("ookiionigiri")}}
	base := foodWorth(g, big, noNeed) // 250
	carry(g, "ookiionigiri", 0)
	plenty := foodWorth(g, big, noNeed) // 350
	if !(hungry > some && some > 5 && base < 5 && base > 1 && plenty == foodSpare) {
		t.Errorf("worth %.2f at 50, %.2f at 150, %.2f at 250, %.2f at 350", hungry, some, base, plenty)
	}
	// What it carries is worth what it would hold without it.
	own := g.Inventory[slices.IndexFunc(g.Inventory, func(it *Item) bool { return it.Def.Category == CategoryFood })]
	if w := foodWorth(g, own, noNeed); w != base {
		t.Errorf("an onigiri carried at 350: %.2f, want %.2f (250 without it)", w, base)
	}
	// With plenty, it does not give a grass up for one more.
	g.Fullness = g.Dungeon.Rules.Fullness
	full(g)
	b := NewBot(BotCareful, 1)
	if b.least(g, big) != nil {
		t.Error("with 400 of fullness it trades for one more onigiri")
	}
}

// TestBotStraight: of the ways of a same length, the bot takes a
// straight one.
func TestBotStraight(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.Stairs = Point{r.X + 5, r.Y + 1}
	g.look()
	g.Depth = g.Dungeon.Floors
	b := NewBot(BotCareful, 1)
	for range 4 {
		a, args := b.Next(g)
		if a != "move" || args[0] != "right" {
			t.Fatalf("%s %v, want four steps to the right", a, args)
		}
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
}

// TestBotPromising: a corridor is worth exploring while a room of its
// section or of one next to it is not seen; in a room, always.
func TestBotPromising(t *testing.T) {
	g := find(t, func(g *Game) bool { return !g.Level.Maze && len(g.Level.Rooms) >= 8 })
	b := NewBot(BotCareful, 1)
	var corridor Point
	for i, tile := range g.Level.Tiles {
		if tile == TileCorridor {
			corridor = Point{i % g.Level.W, i / g.Level.W}
			break
		}
	}
	if !b.promising(g, corridor) {
		t.Fatal("a corridor of a floor just arrived on is not promising")
	}
	for i := range g.Level.Tiles {
		g.markSeen(Point{i % g.Level.W, i / g.Level.W})
	}
	// Every room seen: with no section without a room around, nothing.
	dummy := map[int]bool{}
	for s := range gridCols * gridRows {
		dummy[s] = true
	}
	for _, r := range g.Level.Rooms {
		delete(dummy, section(Point{r.X, r.Y}))
	}
	near := false
	s := section(corridor)
	for _, d := range []int{0, 1, -1, gridCols, -gridCols} {
		near = near || dummy[s+d]
	}
	if got := b.promising(g, corridor); got != near {
		t.Errorf("all seen: promising %v, a section without a room around %v", got, near)
	}
	// (Not a dummy room: one tile of a corridor.)
	i := slices.IndexFunc(g.Level.Rooms, func(r Room) bool { return !r.Dummy })
	r := g.Level.Rooms[i]
	if !b.promising(g, Point{r.X, r.Y}) {
		t.Error("a tile of a room is not promising")
	}
}

// TestBotPacingShut: after walking back and forth between two tiles, the
// bot keeps off both for a while.
func TestBotPacingShut(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.look()
	b := NewBot(BotCareful, 1)
	a, c := Point{r.X + 1, r.Y + 1}, Point{r.X + 2, r.Y + 1}
	for i := range 7 {
		g.Player = []Point{a, c}[i%2]
		b.pacing(g)
	}
	if b.passable(g, a) || b.passable(g, c) {
		t.Fatalf("shut %v: the tiles are still open", b.shut)
	}
	g.Turn += shutTurns
	if !b.passable(g, a) {
		t.Error("the tiles stay shut")
	}
}

// TestBotOnDecoy: standing on what looks like stairs (blown there), the
// bot goes down them; it does not ask for a step to where it stands.
func TestBotOnDecoy(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Stairs = Point{r.X + 4, r.Y}
	g.look()
	g.Decoys = []Decoy{{Pos: g.Player, Def: kind("nezumi1")}}
	b := NewBot(BotReckless, 0)
	if a, args := b.toStairs(g); a != "stairs" {
		t.Errorf("%s %v", a, args)
	}
}

// TestBotAwait: the bot waits for an enemy two tiles away, coming, to
// strike first; not twice when it did not come.
func TestBotAwait(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.HP, g.MaxHP = 999, 999
	g.Player = Point{r.X + 1, r.Y + 1}
	place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	b := NewBot(BotCareful, 1)
	if a, _ := b.Next(g); a != "wait" || b.rule != "敵を待つ" {
		t.Fatalf("%s [%s]", a, b.rule)
	}
	if a, _ := b.Next(g); a == "wait" && b.rule == "敵を待つ" {
		t.Errorf("waited again for one that did not come")
	}
}

// TestBotAwaitsEachOnce: with two enemies that do not come, the bot does
// not wait for them in turn (cave s2 careful 137: 700 turns on 30F).
func TestBotAwaitsEachOnce(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.HP, g.MaxHP = 999, 999
	g.Player = Point{r.X + 2, r.Y + 2}
	place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	place(g, kind("nezumi1"), Point{r.X, r.Y + 2})
	b := NewBot(BotCareful, 1)
	for i := range 2 {
		if a, _ := b.await(g); a != "wait" {
			t.Fatalf("%d: %s", i, a)
		}
	}
	if a, _ := b.await(g); a != "" {
		t.Errorf("waited again: %s", a)
	}
}

// TestBotApproachWaitsOnce: walking, the bot waits for an enemy about to
// step next to it once; not again when it did not come (a bot waited
// 330 turns for one in a room, seen from its doorway).
func TestBotApproachWaitsOnce(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.HP, g.MaxHP = 999, 999
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("nezumi1"), Point{r.X + 2, r.Y})
	m.Dozing = false
	goal := func(p Point) bool { return p == Point{r.X + 5, r.Y + 1} }
	b := NewBot(BotCareful, 1)
	if a, _ := b.approach(g, goal); a != "wait" {
		t.Fatalf("%s", a)
	}
	if a, _ := b.approach(g, goal); a == "wait" {
		t.Errorf("waited again for one that did not come")
	}
}

// TestBotGuardsHurtAlly: the bot goes back to an ally away hurt enough
// for it to rest for (rest), not one hurt less: it went back to it,
// explored away, and back again, not resting for it.
func TestBotGuardsHurtAlly(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	a := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	a.Ally, a.Dozing = true, false
	b := NewBot(BotCareful, 1)
	a.HP = a.MaxHP * 9 / 10
	if act, args := b.guard(g); act != "" {
		t.Errorf("to an ally hurt little: %s %v", act, args)
	}
	a.HP = a.MaxHP / 2
	if act, _ := b.guard(g); act != "move" {
		t.Errorf("not to an ally hurt: %s", act)
	}
	g.Fullness = g.Dungeon.Rules.Fullness / 4
	if act, args := b.guard(g); act != "" {
		t.Errorf("to an ally hurt, hungry, unable to rest by it: %s %v", act, args)
	}
}

// TestBotGuardsFromDoorway: in a doorway, an enemy on an ally next to
// the player across a corner cannot be struck from there: the bot goes
// where it can (it went back and forth while its ally was beaten).
func TestBotGuardsFromDoorway(t *testing.T) {
	g, r := roomGame(t, 6, 4)
	door := Point{r.X - 1, r.Y + 1}
	g.Level.set(door, TileCorridor)
	g.Level.set(Point{r.X - 1, r.Y + 2}, TileRock)
	g.Player = door
	a := place(g, kind("nezumi1"), Point{r.X, r.Y + 1})
	a.Ally, a.Dozing = true, false
	m := place(g, kind("nezumi1"), Point{r.X, r.Y + 2})
	m.Dozing = false
	g.look()
	b := NewBot(BotCareful, 1)
	act, args := b.guard(g)
	if act != "move" {
		t.Fatalf("%s %v", act, args)
	}
	if p := g.Player.Add(Directions[args[0]]); !g.clearFrom(p, m.Pos.Sub(p)) {
		t.Errorf("to %v, where it cannot strike %v either", p, m.Pos)
	}
}

// TestBotStepsOntoFoundTrap: onto an item of no use on a trap found (safe
// on such floors), the bot steps rather than dash: a dash stops before
// the trap, taking no turn (a bot dashed so till it was lost).
func TestBotStepsOntoFoundTrap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.FoundTrapsSafe = true })
	g.Player = Point{r.X, r.Y}
	p := Point{r.X + 1, r.Y}
	g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("futsuu"), Glyph: "壺", Pos: p})
	trap(g, "noroi", p).Found = true
	b := NewBot(BotCareful, 1)
	if a, args := b.walk(g, func(q Point) bool { return q == p }); a != "move" {
		t.Errorf("onto a trap found: %s %v", a, args)
	}
}

// TestBotChasesAcrossCorner: next to a cannon across a corner of the
// walls, the bot cannot strike it: it goes where it can (it went back and
// forth next to one).
func TestBotChasesAcrossCorner(t *testing.T) {
	g, r := roomGame(t, 6, 4)
	door := Point{r.X - 1, r.Y + 1}
	g.Level.set(door, TileCorridor)
	g.Level.set(Point{r.X - 1, r.Y + 2}, TileRock)
	g.Player = door
	m := place(g, kind("houdai1"), Point{r.X, r.Y + 2})
	m.Dozing = false
	g.look()
	b := NewBot(BotCareful, 1)
	a, args := b.chase(g)
	if a != "move" {
		t.Fatalf("%s %v", a, args)
	}
	if p := g.Player.Add(Directions[args[0]]); !g.clearFrom(p, m.Pos.Sub(p)) {
		t.Errorf("to %v, where it cannot strike %v either", p, m.Pos)
	}
}

// TestBotCrossesLinesRatherThanFarRound: the bot fit goes through the
// lines of a cannon rather than far round them (a bot walked 79 steps
// round to stairs 5 steps off, lost sight of the cannon, and came back);
// round them when it is hurt.
func TestBotCrossesLinesRatherThanFarRound(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	if r.Y+r.H+12 >= g.Level.H || r.X+9 >= g.Level.W || r.X < 1 {
		t.Skip("no room below")
	}
	at := func(x, y int) Point { return Point{r.X + x, r.Y + y} }
	// The room walled in, a wall across it with a gap on the line of a
	// cannon, and a long way round below.
	for y := -1; y <= 14; y++ {
		for x := -1; x <= 8; x++ {
			if y < 0 || y > 2 || x < 0 || x > 7 {
				g.Level.set(at(x, y), TileRock)
			}
		}
	}
	g.Level.set(at(2, 0), TileRock)
	g.Level.set(at(2, 2), TileRock)
	for y := 3; y <= 10; y++ {
		g.Level.set(at(0, y), TileCorridor)
		g.Level.set(at(3, y), TileCorridor)
	}
	for x := 1; x <= 2; x++ {
		g.Level.set(at(x, 10), TileCorridor)
	}
	g.Player = at(0, 1)
	m := place(g, kind("houdai1"), at(7, 1))
	m.Dozing = false
	g.HP, g.MaxHP = 100, 100
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 1)
	goal := func(p Point) bool { return p == at(3, 2) }
	if !b.lines(g)[at(2, 1)] {
		t.Fatal("the gap is not on its line")
	}
	_, n, ok := b.routeAvoiding(g, goal, b.lines(g))
	_, d, _ := b.routeAvoiding(g, goal, nil)
	if !ok || n <= detourMax(d) {
		t.Fatalf("round %d (%v), through %d", n, ok, d)
	}
	if p, k, _ := b.route(g, goal); k != d {
		t.Errorf("round the lines (%d steps, %v) rather than through (%d)", k, p, d)
	}
	g.HP = 40
	b = NewBot(BotCareful, 1)
	if _, k, _ := b.route(g, goal); k != n {
		t.Errorf("hurt, through the lines (%d steps) rather than round (%d)", k, n)
	}
}

// TestBotLeavesLeaked: wearing a bracelet of drops, the bot does not walk
// back for an item it let fall, but food (the bots walked back for them
// all over the floor, till the wind).
func TestBotLeavesLeaked(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	wear(g, "taranagashi")
	staff := carry(g, "bashogae", 0)
	food := carry(g, "ookiionigiri", 0)
	b := NewBot(BotCareful, 1)
	b.leaks(g)
	for _, it := range []*Item{staff, food} {
		g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == it })
		g.land(it, g.Player)
	}
	b.leaks(g)
	g.Player = Point{r.X + 5, r.Y + 1}
	if b.wants(g, staff.Pos) {
		t.Errorf("walks back for %s", g.Name(staff))
	}
	if !b.wants(g, food.Pos) {
		t.Errorf("not back for %s", g.Name(food))
	}
}

// TestBotOntoAllyOnItem: onto an ally standing on an item of no use, or on
// goods, the bot steps, changing places with it: a dash stops before an
// ally, taking no turn (a bot dashed so 3000 times; one in the way out of a
// dead end kept a bot there till the wind).
func TestBotOntoAllyOnItem(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	p := Point{r.X + 1, r.Y}
	ally := place(g, kind("nezumi1"), p)
	ally.Ally = true
	b := NewBot(BotCareful, 1)
	if !b.passable(g, p) {
		t.Fatal("not onto an ally")
	}
	pot := &Item{Def: g.Dungeon.Item("futsuu"), Glyph: "壺", Pos: p}
	g.Items = append(g.Items, pot)
	if !useless(g, pot) {
		t.Fatal("an empty pot of use")
	}
	if a, _ := b.walk(g, func(q Point) bool { return q == p }); a != "move" {
		t.Errorf("onto an ally on an item of no use: %s", a)
	}
	pot.ForSale = true
	if a, _ := b.walk(g, func(q Point) bool { return q == p }); a != "move" {
		t.Errorf("onto an ally on goods: %s", a)
	}
}

// TestBotChasesEagle: the bot does not wait for an eagle a knight's move
// away, which swoops from there and never comes: it goes next to it.
func TestBotChasesEagle(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.HP, g.MaxHP = 999, 999
	g.Player = Point{r.X + 1, r.Y + 1}
	place(g, kind("washi1"), Point{r.X + 3, r.Y + 2})
	b := NewBot(BotCareful, 1)
	a, args := b.Next(g)
	if a != "move" || b.rule != "離れて打つ敵を追う" {
		t.Fatalf("%s %v [%s]", a, args, b.rule)
	}
}

// TestBotChaseNotIntoOthers: with another enemy awake within 3 tiles,
// coming, the bot does not go for the eagle: it lets them come (45F of
// far 50F, 2026-12-14).
func TestBotChaseNotIntoOthers(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.HP, g.MaxHP = 999, 999
	g.Player = Point{r.X + 1, r.Y + 1}
	place(g, kind("washi1"), Point{r.X + 3, r.Y + 2})
	place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	b := NewBot(BotCareful, 1)
	if a, args := b.chase(g); a != "" {
		t.Fatalf("chased into another: %s %v", a, args)
	}
}

// TestBotChasesCannonInTheDark: the bot goes for a cannon whose tiles
// around are not seen yet, on through the tiles to explore toward it
// (deep s2 careful 183: kept off one on the stairs till the wind).
func TestBotChasesCannonInTheDark(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	g.HP, g.MaxHP = 999, 999
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("houdai2"), Point{r.X + 3, r.Y + 1})
	clear(g.Seen)
	for _, d := range around {
		g.markSeen(g.Player.Add(d))
	}
	b := NewBot(BotCareful, 1)
	a, args := b.chase(g)
	if a != "move" {
		t.Fatalf("%s %v", a, args)
	}
	if p := g.Player.Add(Directions[args[0]]); chebyshev(p, m.Pos) >= chebyshev(g.Player, m.Pos) {
		t.Errorf("not toward it: %v", args)
	}
}

// TestBotSealedMouth: with its mouth sealed, the hungry bot does not try
// to eat, again and again.
func TestBotSealedMouth(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	carry(g, "ookiionigiri", 0)
	g.Fullness = 0
	b := NewBot(BotCareful, 1)
	if a, _ := b.Next(g); a != "inventory" || b.rule != "食べる" {
		t.Fatalf("not sealed: %s [%s]", a, b.rule)
	}
	g.Sealed = true
	if a, _ := b.Next(g); a == "inventory" {
		t.Errorf("sealed: %s [%s] %+v", a, b.rule, b.plan)
	}
}

// TestBotRegenBracelet: the bot wears a bracelet of regeneration only to
// heal, and wears another one the rest of the time.
func TestBotRegenBracelet(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	regen := carry(g, "kaifuku", 0)
	regen.Known = true
	other := carry(g, "sabiyoke", 0)
	other.Equipped = true
	g.Fullness = g.Dungeon.Rules.Fullness
	carry(g, "ookiionigiri", 0)
	if a, _ := b.equip(g); a != "" {
		t.Errorf("at full HP: %s", a)
	}
	// (It wears one bracelet: the worn one comes off first.)
	g.HP = g.MaxHP / 2
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != other || b.plan[1].label != commandUnequip {
		t.Errorf("hurt: %s %+v", a, b.plan)
	}
	b.plan = nil
	other.Equipped = false
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != regen || b.plan[1].label != commandEquip {
		t.Errorf("hurt, none worn: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.equip(regen)
	g.HP = g.MaxHP
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != regen || b.plan[1].label != commandUnequip {
		t.Errorf("healed: %s %+v", a, b.plan)
	}
	b.plan = nil
	regen.Equipped = false
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != other || b.plan[1].label != commandEquip {
		t.Errorf("healed, none worn: %s %+v", a, b.plan)
	}
	// Neither is useless: one of each use.
	if useless(g, regen) || useless(g, other) {
		t.Errorf("useless: regen %v, other %v", useless(g, regen), useless(g, other))
	}
	// Hurt with no food to spare: it does not put it on.
	b.plan = nil
	g.equip(other)
	g.HP, g.Fullness = g.MaxHP/2, 10
	for i := len(g.Inventory) - 1; i >= 0; i-- {
		if g.Inventory[i].Def.Category == CategoryFood {
			g.Inventory = slices.Delete(g.Inventory, i, i+1)
		}
	}
	if a, _ := b.equip(g); a != "" {
		t.Errorf("hungry: %s", a)
	}
}

// TestGearWorth: the bots count the ability born with and the seals of a
// weapon, not its strength only.
func TestGearWorth(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	plain := carry(g, "tetsuken", 0) // 7
	sure := carry(g, "hicchuu", 0)   // 4, and 必中: 4
	sealed := carry(g, "tetsuken", 0)
	sealed.Seals = []string{"会", "会"}
	if !(gearWorth(g, sure) > gearWorth(g, plain) && gearWorth(g, sealed) > gearWorth(g, plain)) {
		t.Errorf("worth: plain %.1f, 必中の剣 %.1f, with 2 seals 会 %.1f", gearWorth(g, plain), gearWorth(g, sure), gearWorth(g, sealed))
	}
	plain.Equipped = true
	// (Another of +0, of no more slots: neither a material nor a base.)
	if useless(g, sure) || !useless(g, carry(g, "tetsuken", 0)) {
		t.Error("useless: wrong weapon")
	}
}

// TestTraceBot: the trace of a run tells each choice and its rule.
func TestTraceBot(t *testing.T) {
	var lines []string
	over := TraceBot(cave(), "trace", NewBot(BotCareful, 1), 30, func(l string) { lines = append(lines, l) })
	// (A line of the danger may come before that of the turn.)
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "1F T0") })
	if over != "" || i < 0 || !strings.Contains(lines[i], "[") {
		t.Errorf("over %q, lines %q", over, lines)
	}
}

// TestBotFusedStepsAway: the bot steps out of the blast of a monster
// about to explode, rather than hit it.
func TestBotFusedStepsAway(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.Player = Point{r.X + 3, r.Y + 2}
	m := place(g, kind("bakudan1"), g.Player.Add(Point{1, 0}))
	m.Fused = true
	b := NewBot(BotCareful, 1)
	a, args := b.Next(g)
	if a != "move" || b.rule != "爆発から離れる" {
		t.Fatalf("%s %v [%s]", a, args, b.rule)
	}
	if p := g.Player.Add(Directions[args[0]]); chebyshev(p, m.Pos) < 2 {
		t.Errorf("stepped to %v, next to the bomb at %v", p, m.Pos)
	}
}

// TestBotFusedBound: a bomb bound (かなしばり) explodes no more till a blow
// frees it: the bot fights it rather than keep off it (far analyze careful
// 26 kept off one in a doorway till the wind).
func TestBotFusedBound(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.Player = Point{r.X + 3, r.Y + 2}
	m := place(g, kind("bakudan1"), g.Player.Add(Point{1, 0}))
	m.Fused, m.Dozing, m.Bound = true, false, 20
	b := NewBot(BotCareful, 1)
	if a, args := b.Next(g); b.rule == "爆発から離れる" {
		t.Errorf("%s %v [%s]", a, args, b.rule)
	}
}

// TestBotCannonHurt: hurt, the bot leaves the lines of a cannon rather
// than walk to it under its fire.
func TestBotCannonHurt(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Player = Point{r.X, r.Y + 2}
	m := place(g, kind("houdai1"), Point{r.X + 6, r.Y + 2})
	m.Dozing = false
	g.HP = g.MaxHP / 3
	b := NewBot(BotCareful, 1)
	a, args := b.Next(g)
	if a != "move" {
		t.Fatalf("%s %v [%s]", a, args, b.rule)
	}
	p := g.Player.Add(Directions[args[0]])
	if p.Y == m.Pos.Y || p.X == m.Pos.X || abs(p.X-m.Pos.X) == abs(p.Y-m.Pos.Y) {
		t.Errorf("stepped to %v, on a line of the cannon at %v [%s]", p, m.Pos, b.rule)
	}
}

// TestBotPulledBack tests that walking away from a crab beside a frog,
// which pulls the player back next to it, counts as staying under the
// crab's blows.
func TestBotPulledBack(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 2, r.Y}
	crab := place(g, kind("kani1"), Point{r.X + 3, r.Y})
	ms := []*Monster{crab}
	step := Point{r.X + 1, r.Y}
	away := fleeDeath(g, ms, 3, 5, step)
	frog := place(g, kind("kaeru1"), Point{r.X + 4, r.Y})
	pulled := fleeDeath(g, append(ms, frog), 3, 5, step)
	if !pulledBack(g, step) || pulled <= away {
		t.Errorf("flee death %.2f with a frog, %.2f without", pulled, away)
	}
}

// TestBotTwoRats tests the reckoning of a fight at the start: two rats
// next to a player of level 1 with 12 HP are no death to gamble an
// unknown staff on (the bots reckoned 89%: each rat attacking on the
// turn it dies too, the turns rounded up).
func TestBotTwoRats(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	a := place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 1})
	c := place(g, kind("nezumi1"), Point{r.X, r.Y + 1})
	g.HP = 12
	if d := fightDeath(g, []*Monster{a, c}, g.HP, 0); d > 0.2 {
		t.Errorf("death %.2f", d)
	}
}

// TestBotTwoBracelets: the bot wears the bracelet worth the most now
// (braceletWorth), a second one only when both are worth much, and not two
// of a kind; one of a kind it does not know, it tries on.
func TestBotTwoBracelets(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Depth = g.Dungeon.Floors / 2
	b := NewBot(BotCareful, 1)
	carry(g, "oharai", 0)
	worn := carry(g, "sabiyoke", 0)
	g.equip(worn)
	same := carry(g, "sabiyoke", 0)
	if a, _ := b.equip(g); a != "" {
		t.Errorf("two of a kind: %s %+v", a, b.plan)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == same })
	happy := carry(g, "shiawase", 0)
	// (Two kinds not known: it may be either.)
	delete(g.identified, happy.Def.ID)
	delete(g.identified, "bakuhatsu")
	happy.Known = false
	// (Tried on, to learn it: tryOn.)
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != happy || b.plan[1].label != commandEquip {
		t.Errorf("an unknown one: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.identified[happy.Def.ID], happy.Known = true, true
	if w := b.braceletWorth(g, happy); w != worthTop {
		t.Fatalf("しあわせ in the middle of the course: worth %d", w)
	}
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != worn || b.plan[1].label != commandUnequip {
		t.Errorf("a better one known, the worn one off: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.unequip(worn)
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != happy || b.plan[1].label != commandEquip {
		t.Errorf("the better one on: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.equip(happy)
	if a, _ := b.equip(g); a != "" {
		t.Errorf("a low one as a second: %s %+v", a, b.plan)
	}
	trapper := carry(g, "wanashi", 0)
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != trapper || b.plan[1].label != commandEquip {
		t.Errorf("two worth much: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.equip(trapper)
	if a, _ := b.equip(g); a != "" {
		t.Errorf("both worn: %s %+v", a, b.plan)
	}
}

// TestBotStaffWorse: the bots count the staffs that make an enemy worse
// (faster, enraged) as worse than waving nothing, and one of drain as
// better.
func TestBotStaffWorse(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("kuma1"), Point{r.X + 2, r.Y + 1})
	ms := []*Monster{m}
	g.HP = 20
	none := fightDeath(g, ms, g.HP, 1)
	for _, c := range []struct {
		id     string
		better bool
	}{{"kasokuzue", false}, {"ikarizue", false}, {"shiawasezue", false}, {"kyuushuuzue", true}} {
		d := waveDeath(g, ms, m, g.Dungeon.Item(c.id))
		if c.better && d >= none || !c.better && d <= none {
			t.Errorf("%s: death %.3f, %.3f waving nothing", c.id, d, none)
		}
	}
}

// TestBotFoodBeforeStairs: hungry with no food carried, the bots pick up
// the food they see not far off before going down (they left a big
// onigiri two tiles off for the stairs, and starved on 5F).
func TestBotFoodBeforeStairs(t *testing.T) {
	for _, style := range botStyles {
		g, r := roomGame(t, 8, 3)
		g.Stairs = Point{r.X + 6, r.Y + 1}
		g.Player = Point{r.X + 3, r.Y + 1}
		food := &Item{Def: g.Dungeon.Item("ookiionigiri"), Glyph: "食", Pos: Point{r.X, r.Y + 1}}
		g.Items = append(g.Items, food)
		g.look()
		// Hungry for the bots (two floors' turns left), not starving.
		g.Fullness = g.MaxFullness * 35 / 100
		b := NewBot(style, 1)
		if !b.lowOnFood(g) {
			t.Fatalf("fullness %d: not hungry", g.Fullness)
		}
		for range 6 {
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
		}
		// (Picked up, and maybe eaten.)
		if g.Depth != 1 || slices.Contains(g.Items, food) {
			t.Errorf("%v: on %dF, the food left on 1F", style, g.Depth)
		}
	}
}

// TestBotWallsDanger: a monster of 壁抜け next to the player where its
// blows do not reach it (in the rock), with no tile to step out to,
// strikes on, and is not killed in the fight the bot reckons: the bots
// fought on, a 冥使 striking from round a corner, at a chance of dying
// reckoned 0.
func TestBotWallsDanger(t *testing.T) {
	deep, err := loadDeep()
	if err != nil {
		t.Fatal(err)
	}
	g, r := roomGame(t, 5, 3)
	g.Player = Point{r.X, r.Y + 1}
	rock := Point{r.X - 1, r.Y + 1}
	if g.Level.At(rock) != TileRock {
		t.Skip("no rock left of the room")
	}
	// (No free tile of the floor next to both, for it to step out to: a
	// doorway beside the rock, say.)
	for _, p := range []Point{{r.X, r.Y}, {r.X, r.Y + 2}, {r.X - 1, r.Y}, {r.X - 1, r.Y + 2}} {
		g.Level.set(p, TileRock)
	}
	m := place(g, deep.Monster("mei2"), rock)
	g.look()
	if !outOfReach(g, m) || !slices.Contains(unreached(g), m) || killTurns(g, m) != riskTurns {
		t.Fatalf("out of reach %v, unreached %v, kill turns %v", outOfReach(g, m), unreached(g), killTurns(g, m))
	}
	if b := NewBot(BotCareful, 1); !slices.Contains(b.threats(g), m) {
		t.Errorf("not a threat")
	}
	// A free tile next to both: it steps out there.
	g.Level.set(Point{r.X, r.Y + 2}, TileRoom)
	if outOfReach(g, m) {
		t.Errorf("out of reach with a tile to step out to")
	}
	g.Level.set(Point{r.X, r.Y + 2}, TileRock)
	// Out of the rock, next to the player: an enemy as any other.
	m.Pos = Point{r.X + 1, r.Y + 1}
	if outOfReach(g, m) || killTurns(g, m) >= riskTurns {
		t.Errorf("in the room: out of reach %v, kill turns %v", outOfReach(g, m), killTurns(g, m))
	}
	// With little HP, the fight is one the careful bot does not take.
	m.Pos = rock
	g.HP = 10
	b := NewBot(BotCareful, 1)
	if d := fightDeath(g, b.threats(g), g.HP, 0); d < b.risk() {
		t.Errorf("a chance of dying of %.2f with %d HP", d, g.HP)
	}
}

// TestBotArrive: come down to a floor where monsters of 壁抜け appear,
// in a room, the bot waits a few turns, not in a corridor nor later.
func TestBotArrive(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	g.Player = Point{r.X + 2, r.Y + 1}
	g.FloorTurns = 0
	b := NewBot(BotCareful, 1)
	if a, _ := b.arrive(g); a != "" {
		t.Errorf("%q on 1F", a)
	}
	// A floor without monsters of 壁抜け (none in the cave), and one with
	// (deep).
	g.Depth = 2
	if a, _ := b.arrive(g); a != "" {
		t.Errorf("%q in the cave", a)
	}
	deep, err := loadDeep()
	if err != nil {
		t.Fatal(err)
	}
	g.Dungeon = deep
	without, with := 0, 0
	for f := 2; f < g.Dungeon.Floors; f++ {
		g.Depth = f
		if wallsHere(g) {
			with = cmp.Or(with, f)
		} else {
			without = cmp.Or(without, f)
		}
	}
	if without > 0 {
		g.Depth = without
		if a, _ := b.arrive(g); a != "" {
			t.Errorf("%q on %dF, without monsters of 壁抜け", a, without)
		}
	}
	if with == 0 {
		t.Fatal("no floor of deep with monsters of 壁抜け")
	}
	g.Depth = with
	if a, _ := b.arrive(g); a != "wait" {
		t.Errorf("%q on arriving", a)
	}
	g.FloorTurns = arriveTurns
	if a, _ := b.arrive(g); a != "" {
		t.Errorf("%q after %d turns", a, arriveTurns)
	}
	g.FloorTurns = 0
	for i, tile := range g.Level.Tiles {
		if tile == TileCorridor {
			g.Player = Point{i % g.Level.W, i / g.Level.W}
			break
		}
	}
	if a, _ := b.arrive(g); a != "" {
		t.Errorf("%q in a corridor", a)
	}
}

// TestWallsHereOfCourse: on a course of 敵の階 the bot goes by the monsters
// of the floors it has, not of those of the same number (2026-12-26: on
// 6-9F of gogofar 10f it did not await those of 壁抜け).
func TestWallsHereOfCourse(t *testing.T) {
	d, err := LoadCourse("gogofar", "10f")
	if err != nil {
		t.Fatal(err)
	}
	walls := 0
	for f := 1; f <= d.Floors; f++ {
		g := NewGame(d, "walls")
		g.Depth = f
		defs, _ := d.FloorKinds(2 * f)
		want := slices.ContainsFunc(defs, func(m *MonsterDef) bool {
			return slices.ContainsFunc(m.Abilities, func(a Ability) bool { return a.Name == AbilityWalls })
		})
		if want {
			walls++
		}
		if wallsHere(g) != want {
			t.Errorf("%dF: wallsHere %v, want %v", f, !want, want)
		}
	}
	if walls == 0 {
		t.Error("no floor of the course has them")
	}
}

// TestBotSameTurn: the bot counts its actions in a turn of the game, and
// starts over in the next.
func TestBotSameTurn(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	b := NewBot(BotCareful, 1)
	for i := 1; i <= 3; i++ {
		if n := b.sameTurn(g); n != i {
			t.Fatalf("%d, not %d", n, i)
		}
	}
	g.Turn++
	if n := b.sameTurn(g); n != 1 {
		t.Errorf("%d in the next turn", n)
	}
}

// TestBotBreaksHidden: the careful bot breaks a pillar it has seen,
// standing square next to it (Shougo 2026-12-06: it passed them by).
func TestBotBreaksHidden(t *testing.T) {
	g, r := roomGame(t, 7, 5)
	p := Point{r.X + 3, r.Y + 2}
	g.Level.set(p, TileRock)
	g.Level.hide(p, HiddenPillar)
	g.Player = Point{r.X + 2, r.Y + 2}
	g.look()
	b := NewBot(BotCareful, 1)
	for range 4 {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		if g.Level.At(p) != TileRock {
			return
		}
	}
	t.Errorf("not broken: %s", b.rule)
}

// TestKeptBase: a weapon weaker than the one worn, of more slots, is kept
// as a base to merge into, one (Shougo 2026-12-06: the bots left the
// weapons of +0 of a dungeon where all is known); worth more for its
// slots free, it is put on.
func TestKeptBase(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	sword := carry(g, "katana", 0)
	sword.Equipped = true
	sword.Seals = []string{"攻", "攻", "攻", "攻"}
	base := putAtFoot(g, "bokutou")
	base.Pos = Point{r.X + 3, r.Y}
	base.Known = true
	// (Little room left: no weapon picked up for room's sake, roomyPick.)
	for len(g.Inventory) <= g.Dungeon.Rules.Capacity-roomLeft {
		carry(g, "yakusou", 0)
	}
	// No pot of synthesis: no base.
	if wanted(g, base.Pos) {
		t.Fatal("a base wanted without a pot")
	}
	pot := carry(g, "gousei", 0)
	g.identified[pot.Def.ID] = true
	base.Pos = Point{r.X + 3, r.Y}
	base.Known = true
	if !wanted(g, base.Pos) {
		t.Fatal("a base of 5 slots left")
	}
	if useless(g, carry(g, "bokutou", 0)) {
		t.Error("the base carried: useless")
	}
	if wanted(g, base.Pos) {
		t.Error("a second base of as many slots wanted")
	}
	// Its slots free count; the sword, its seals, still worth more.
	if gearWorth(g, base) != 3+5*slotWorth || gearWorth(g, sword) <= gearWorth(g, base) {
		t.Errorf("base %v, sword %v", gearWorth(g, base), gearWorth(g, sword))
	}
}

// TestPickAnswerRounding: with death sure fighting on, an answer as sure
// but for a rounding is not taken (Shougo 2026-12-06: the bot drank a
// grass of sleep among its enemies); one that helps is.
func TestPickAnswerRounding(t *testing.T) {
	b := NewBot(BotCareful, 1)
	answers := []botAnswer{{cost: 57, chance: 1 - 1e-15}}
	if p := b.pickAnswer(answers, 1, false); p != nil {
		t.Errorf("picked %+v", *p)
	}
	answers = append(answers, botAnswer{cost: 90, chance: 0.6})
	if p := b.pickAnswer(answers, 1, false); p == nil || p.chance != 0.6 {
		t.Errorf("picked %v", p)
	}
}

// TestBotReadsLost: sure to die fighting, the bot reads its scroll of 迷子
// to warp away (Shougo 2026-12-07: it did not count the warp).
func TestBotReadsLost(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 1, r.Y + 1}
	m := place(g, kind("nezumi2"), Point{r.X + 2, r.Y + 1})
	m.HP, m.MaxHP, m.Attack = 999, 999, 99
	g.Inventory = nil
	g.HP = 20
	lost := carry(g, "maigo", 0)
	if a, _ := b.Next(g); a != "inventory" || b.plan[0].item != lost {
		t.Errorf("%s %+v", a, b.plan)
	}
}

// TestDeathCache: the chances of dying kept on a turn are those worked
// out, told apart by the HP, the blows and the turns of the foes, and
// forgotten on the next turn.
func TestDeathCache(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	m := &Monster{Speed: SpeedNormal}
	hits := []float64{0.1, 0, 0, 0.6, 0.3}
	cases := [][]foe{
		{{hits, 1, 3, m, 0}},
		{{hits, 1, 4, m, 0}},
		{{hits, 1, 3, m, 0.5}},
		{{[]float64{0.1, 0, 0, 0.3, 0.6}, 1, 3, m, 0}},
		{{hits, 1, 3, m, 0}, {hits, 2, 3, m, 0}},
	}
	for _, hp := range []int{5, 9} {
		for i, foes := range cases {
			want := workOutDeath(g, hp, foes)
			for range 2 {
				if got := deathDP(g, hp, foes); got != want {
					t.Errorf("hp %d, case %d: %v, want %v", hp, i, got, want)
				}
			}
		}
	}
	if n := len(g.deaths.chances); n != 2*len(cases) {
		t.Errorf("%d chances kept, want %d", n, 2*len(cases))
	}
	g.Turn++
	deathDP(g, 5, cases[0])
	if n := len(g.deaths.chances); n != 1 {
		t.Errorf("%d chances kept on the next turn, want 1", n)
	}
}

// TestBotHands: with Hands, the bot records its fights with a danger and
// the items that would have helped, and plays the same.
func TestBotHands(t *testing.T) {
	d := cave()
	for n := range 3 {
		seed := fmt.Sprint("hands", n)
		plain, err := PlayBot(d, seed, NewBot(BotCareful, uint64(n)), 50000)
		if err != nil {
			t.Fatal(err)
		}
		b := NewBot(BotCareful, uint64(n))
		b.Hands = true
		r, err := PlayBot(d, seed, b, 50000)
		if err != nil {
			t.Fatal(err)
		}
		if r.Turns != plain.Turns || r.Depth != plain.Depth || r.Over != plain.Over {
			t.Fatalf("%s: played %d turns to %dF, %d to %dF without Hands", seed, r.Turns, r.Depth, plain.Turns, plain.Depth)
		}
		for _, f := range r.Hands {
			for id, best := range f.Best {
				if d.Item(id) == nil || best < 0 || best > 1 {
					t.Errorf("%s: %q %v", seed, id, best)
				}
			}
			if len(f.Best) > 0 {
				return
			}
		}
	}
	t.Fatal("no fight with a danger in 3 runs")
}

// TestBotStruck: an enemy that attacked the player lately counts, unseen
// or in the rock (the messages tell it): the bot reckons it a threat and
// does not rest under its blows; after 2 turns it is forgotten.
func TestBotStruck(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.HP = g.MaxHP / 2
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("nezumi1"), Point{r.X - 1, r.Y})
	g.Level.set(m.Pos, TileRock)
	b := NewBot(BotCareful, 1)
	if len(struck(g)) != 0 || !b.canRest(g) && len(g.visibleEnemies()) == 0 {
		t.Fatalf("struck %v before a blow", struck(g))
	}
	g.hitPlayer(m)
	if !slices.Contains(struck(g), m) || !slices.Contains(b.threats(g), m) || b.canRest(g) {
		t.Errorf("after a blow: struck %v, threats %v, rests %v", struck(g), b.threats(g), b.canRest(g))
	}
	g.Turn += 3
	if len(struck(g)) != 0 {
		t.Errorf("remembered after 3 turns: %v", struck(g))
	}
}

// TestBotAway: a ghost of 冥 striking from the wall next to the player:
// the bot has the answer of walking off the rock, where it must come out
// to strike; in the middle of the room, none.
func TestBotAway(t *testing.T) {
	// (Rock left of the room there, not a doorway: the ghost stands in it.)
	g, r := roomGameWhere(t, 7, 5, func(g *Game) bool {
		return g.Level.At(g.Player.Add(Point{-1, 2})) == TileRock
	})
	g.Player = Point{r.X, r.Y + 2}
	m := place(g, kind("mei1"), Point{r.X - 1, r.Y + 2})
	g.Turn = 10
	g.hitPlayer(m)
	b := NewBot(BotCareful, 1)
	if !exposed(g, unanswered(g), g.Player) {
		t.Fatal("not exposed by the wall")
	}
	a, ok := b.awayAnswer(g, b.threats(g))
	if !ok || a.command != "move right" && a.command != "move upright" && a.command != "move downright" {
		t.Fatalf("answer %+v, %v", a, ok)
	}
	g.Player = Point{r.X + 3, r.Y + 2}
	if exposed(g, unanswered(g), g.Player) {
		t.Error("exposed in the middle of the room")
	}
}

// TestBotReadTrip: the careful bot with a scroll it does not know walks
// to the stairs near to read it, once a floor (not ReadAnywhere).
func TestBotReadTrip(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	g.Stairs = Point{r.X + 5, r.Y + 1}
	for i := range g.Seen {
		g.Seen[i] = true
	}
	s := carry(g, "bakusui", 0)
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryScroll {
			delete(g.identified, def.ID)
		}
	}
	b := NewBot(BotCareful, 1)
	b.ReadAnywhere = false
	if !b.unsure(g, s) {
		t.Fatal("the scroll known")
	}
	if a, args := b.identify(g); a != "move" && a != "dash" {
		t.Fatalf("%s %v, not to the stairs", a, args)
	}
	g.Player = g.Stairs
	if a, _ := b.identify(g); a != "inventory" {
		t.Errorf("%s on the stairs, not reading", a)
	}
}

// TestRoomyPick: with room left, the bots pick up a pot not known, a
// bracelet, a weapon or a shield of no use to them, the first to go; a
// pot not known is tried with what is of no use only, never food.
func TestRoomyPick(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	pot := putAtFoot(g, "hozon")
	pot.Pos = Point{r.X + 3, r.Y}
	delete(g.identified, pot.Def.ID)
	if !wanted(g, pot.Pos) {
		t.Fatal("a pot not known left, with room")
	}
	for len(g.Inventory) <= g.Dungeon.Rules.Capacity-roomLeft {
		carry(g, "onigiri", 0)
	}
	if wanted(g, pot.Pos) {
		t.Error("a pot not known picked up, with little room")
	}
	g.Inventory = nil
	carry(g, "hozon", 0)
	carry(g, "onigiri", 0)
	b := NewBot(BotCareful, 1)
	if a, _ := b.probePot(g); a != "" {
		t.Errorf("tried with food: %s", a)
	}
	sword := carry(g, "katana", 0)
	sword.Equipped = true
	spare := carry(g, "bokutou", 0)
	spare.Known = true
	if !useless(g, spare) {
		t.Skip("the spare weapon of use")
	}
	if a, _ := b.probePot(g); a != "inventory" || b.plan[2].item != spare {
		t.Errorf("not tried with the spare weapon: %s %+v", a, b.plan)
	}
}

// TestProbePotWhen: a pot not known is tried with what lies under the
// player, of no use, first; with nothing of no use, only with half the
// HP or less and nothing known to heal, a pot that may heal, with what
// the bot would miss least, no food.
func TestProbePotWhen(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryPot {
			delete(g.identified, def.ID)
		}
	}
	pot := carry(g, "hozon", 0)
	pot.Charges = 3
	carry(g, "onigiri", 0)
	sword := carry(g, "katana", 0)
	sword.Equipped = true
	b := NewBot(BotCareful, 1)
	if a, _ := b.probePot(g); a != "" {
		t.Fatalf("tried with nothing of no use: %s", a)
	}
	// Under the player, a spare weapon.
	spare := putAtFoot(g, "bokutou")
	spare.Known = true
	if a, _ := b.probePot(g); a != "inventory" || b.plan[2].item != spare {
		t.Fatalf("not tried with the weapon under the player: %s %+v", a, b.plan)
	}
	if err := g.Do("inventory", nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6 && g.Prompt != nil; i++ {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if len(pot.Contents) != 1 || pot.Contents[0] != spare && pot.Contents[0].Def != spare.Def {
		t.Errorf("in the pot: %v", pot.Contents)
	}
	// Nothing of no use: with HP low, a pot that may heal, a grass.
	g.Items = nil
	g.Inventory = nil
	carry(g, "onigiri", 0)
	grass := carry(g, "konran", 0)
	heal := carry(g, "kaifukutsubo", 0)
	heal.Charges = 3
	g.HP = g.MaxHP / 2
	b = NewBot(BotCareful, 1)
	if a, _ := b.probePot(g); a != "inventory" || b.plan[0].item != heal || b.plan[2].item != grass {
		t.Errorf("with HP low: %s %+v", a, b.plan)
	}
}

// TestProbePotCheap: with nothing of no use, a pot not known is tried
// with money (dashed onto, not put in the purse) or one arrow
// (shot at a wall to fall at the player's feet); money dashed onto and
// not put in a pot goes in the purse.
func TestProbePotCheap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	// Of the pots, 保存 (3 of the floor) and 回復 (1) not known: the
	// chance of healing 1/4.
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryPot {
			g.identified[def.ID] = def.ID != "hozon" && def.ID != "kaifukutsubo"
		}
	}
	run := func(b *Bot, n int) {
		t.Helper()
		for range n {
			a, args := b.Next(g)
			if err := g.Do(a, args); err != nil {
				t.Fatal(err)
			}
		}
	}
	pot := carry(g, "hozon", 0)
	pot.Charges = 3
	sword := carry(g, "katana", 0)
	sword.Equipped = true
	b := NewBot(BotCareful, 1)
	// Money two tiles off: a dash onto it. (A pile carried already, to
	// throw: not one to pick up, wantsPile.)
	money := &Item{Def: g.Dungeon.moneyDef(), Pos: g.Player.Add(Point{2, 0}), Amount: 50}
	money.Glyph = money.Def.Glyph
	g.Inventory = append(g.Inventory, &Item{Def: money.Def, Glyph: money.Glyph, Amount: 10})
	g.Items = append(g.Items, money)
	g.Player = g.Player.Add(Point{1, 0})
	b0 := NewBot(BotCareful, 1)
	if c := b0.healChance(g, pot); c != 0.25 {
		t.Fatalf("the chance of healing %v", c)
	}
	// With full HP, a pot likely of healing is not tried so, nor with
	// an item of no use.
	spare := carry(g, "bokutou", 0)
	spare.Known = true
	if a, _ := b.probePot(g); a != "" || !useless(g, spare) {
		t.Fatalf("tried with full HP: %s", a)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == spare })
	if a, args := b.walk(g, func(p Point) bool { return p == money.Pos }); a != "move" {
		t.Fatalf("dashed onto money with full HP: %s %v", a, args)
	}
	g.HP = g.MaxHP * cheapHeal / 10
	if a, args := b.walk(g, func(p Point) bool { return p == money.Pos }); a != "dash" {
		t.Fatalf("not dashed onto money with HP low: %s %v", a, args)
	}
	// The pot of healing known: at any HP.
	g.HP = g.MaxHP
	g.identified[g.Dungeon.Item("kaifukutsubo").ID] = true
	if a, args := b.walk(g, func(p Point) bool { return p == money.Pos }); a != "dash" {
		t.Fatalf("not dashed onto money: %s %v", a, args)
	}
	if err := g.Do("dash", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.foot() != money || g.Gold != 0 {
		t.Fatalf("not on the money: %v, %dG", g.foot(), g.Gold)
	}
	gold := g.Gold
	run(b, 4)
	if len(pot.Contents) != 1 || pot.Contents[0].Def.Category != CategoryMoney || g.Gold != gold {
		t.Fatalf("in the pot: %v, %dG", pot.Contents, g.Gold)
	}
	if b.potProbed == nil || b.potProbed.How != string(CategoryMoney) {
		t.Errorf("noted: %+v", b.potProbed)
	}
	// Money under the player, no pot to try: in the purse.
	pot.Contents = nil
	g.identified[pot.Def.ID] = true
	g.Items = append(g.Items, &Item{Def: money.Def, Glyph: money.Glyph, Pos: g.Player, Amount: 30})
	b = NewBot(BotCareful, 1)
	if a, _ := b.purseFoot(g); a != "inventory" {
		t.Fatalf("money not put in the purse: %s", a)
	}
	run(b, 3)
	if g.Gold != gold+30 || g.foot() != nil {
		t.Fatalf("%dG, under the player %v", g.Gold, g.foot())
	}
	// Arrows: one shot at the wall next to the player, then put in.
	delete(g.identified, pot.Def.ID)
	g.Player = Point{r.X, r.Y}
	arrows := carry(g, "kiya", 0)
	arrows.Count = 5
	b = NewBot(BotCareful, 1)
	for range 10 {
		if len(pot.Contents) > 0 {
			break
		}
		run(b, 1)
	}
	if len(pot.Contents) != 1 || pot.Contents[0].Def != arrows.Def || pot.Contents[0].Count != 1 || arrows.Count != 4 {
		t.Fatalf("in the pot: %v, %d arrows left", pot.Contents, arrows.Count)
	}
}

// TestBotRestsByDoor: with low HP in the open of a room, the careful bot
// walks next to the room's way out to rest, and rests there.
func TestBotRestsByDoor(t *testing.T) {
	g := find(t, func(g *Game) bool {
		r := g.Level.Rooms[g.Level.RoomAt(g.Player)]
		// (Small enough to walk to a way out within restWalk.)
		if r.W < 7 || r.H < 5 || r.W > restWalk+1 || r.H > restWalk+1 {
			return false
		}
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if g.entrance(Point{x, y}) {
					return true
				}
			}
		}
		return false
	})
	g.Monsters, g.Items, g.Traps = nil, nil, nil
	for i := range g.Seen {
		g.Seen[i] = true
	}
	b := NewBot(BotCareful, 1)
	g.HP = g.MaxHP / 4
	// From the tile farthest from the ways out.
	r := g.Level.Rooms[g.Level.RoomAt(g.Player)]
	far, most := g.Player, -1
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			p := Point{x, y}
			if g.Level.At(p) != TileRoom {
				continue
			}
			least := 1 << 30
			for yy := r.Y; yy < r.Y+r.H; yy++ {
				for xx := r.X; xx < r.X+r.W; xx++ {
					if q := (Point{xx, yy}); g.entrance(q) {
						least = min(least, chebyshev(p, q))
					}
				}
			}
			if least > most {
				far, most = p, least
			}
		}
	}
	g.Player = far
	if most < 2 {
		t.Skip("no tile away from the ways out")
	}
	for range 20 {
		a, args := b.rest(g)
		if a != "move" {
			break
		}
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if !nextToEntrance(g, g.Player) || g.entrance(g.Player) {
		t.Errorf("rests at %v, not by a way out", g.Player)
	}
	if a, _ := b.rest(g); a != "wait" {
		t.Errorf("by the way out: %s", a)
	}
}

// TestBotStrikesSupporter: next to a 僧 (回復) and a weaker enemy, the bot
// turns to the 僧 to strike it first.
func TestBotStrikesSupporter(t *testing.T) {
	g, r := roomGame(t, 5, 4)
	g.Player = Point{r.X + 1, r.Y + 1}
	weak := place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	weak.HP = 1
	monk := place(g, kind("sou2"), g.Player.Add(Point{0, 1}))
	g.look()
	g.Facing = "up"
	b := NewBot(BotCareful, 1)
	a, args := b.fight(g)
	if a != "turn" || args[0] != directionName(monk.Pos.Sub(g.Player)) {
		t.Errorf("%s %v: not at the 僧", a, args)
	}
}

// TestGearWorn: the strength of the gear worn on arriving (analyze
// -curve, Shougo 2026-12-11, D) counts 攻撃 and 防御 innate and as seals,
// and the seals, the innate one too.
func TestGearWorn(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	if w := gearWorn(g, CategoryWeapon); w != (GearWorn{}) {
		t.Errorf("no weapon: %+v", w)
	}
	g.Inventory = append(g.Inventory,
		&Item{Def: g.Dungeon.Item("seme"), Upgrade: 2, Seals: []string{"攻", "会"}, Equipped: true},
		&Item{Def: g.Dungeon.Item("tetsutate"), Upgrade: -1, Seals: []string{"防"}, Equipped: true})
	w := gearWorn(g, CategoryWeapon)
	if want := (GearWorn{ID: "seme", Base: 5, Upgrade: 2, Added: 4 + 2, Seals: 3, Slots: 3}); w != want {
		t.Errorf("weapon: %+v, want %+v", w, want)
	}
	s := gearWorn(g, CategoryShield)
	if want := (GearWorn{ID: "tetsutate", Base: 7, Upgrade: -1, Added: 2, Seals: 1, Slots: 3}); s != want {
		t.Errorf("shield: %+v, want %+v", s, want)
	}
}

// TestSynthPotHeld: the pot of synthesis carried, known or not (analyze
// -synth); a weapon or shield with an ability is a sealed one.
func TestSynthPotHeld(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	if synthPotHeld(g) != PotNone {
		t.Error("a pot with none")
	}
	g.Inventory = append(g.Inventory, &Item{Def: g.Dungeon.Item("gousei"), Charges: 3})
	g.identified["gousei"] = false
	if synthPotHeld(g) != PotUnknown {
		t.Error("not a pot not known")
	}
	if pot := g.Inventory[len(g.Inventory)-1]; !useless(g, pot) {
		t.Error("a pot not known kept")
	} else if g.probePots = true; useless(g, pot) {
		t.Error("with ProbePots, a pot not known not kept")
	}
	g.identified["gousei"] = true
	if synthPotHeld(g) != PotKnown {
		t.Error("not a pot known")
	}
	// DropTried: a pot known but of synthesis (incense, healing), holding
	// something, is of no use.
	plain := &Item{Def: g.Dungeon.Item("futsuu"), Charges: 3, Contents: []*Item{{Def: g.Dungeon.Item("tetsuken")}}}
	g.identified["futsuu"] = true
	g.probePots = false
	if useless(g, plain) {
		t.Error("a pot holding something of no use")
	} else if g.dropTried = true; !useless(g, plain) || useless(g, g.Inventory[len(g.Inventory)-1]) {
		t.Error("DropTried")
	}
	if !sealedGear(&Item{Def: g.Dungeon.Item("seme")}) || sealedGear(&Item{Def: g.Dungeon.Item("tetsuken")}) {
		t.Error("sealedGear")
	}
}

// TestUsePot: the bots with ProbePots put the items they are unsure of in
// a pot of 識別 known, then break it to have them back (botpots.go).
func TestUsePot(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	b := NewBot(BotCareful, 0)
	g.probePots = true
	p := carry(g, "shikibetsutsubo", 0)
	p.Charges = 3
	g.identified[p.Def.ID] = true
	// A grass the player does not know.
	var grass *Item
	for _, def := range g.Dungeon.Items {
		if def.Category != CategoryGrass {
			continue
		}
		it := &Item{Def: def, Glyph: def.Glyph}
		g.identified[def.ID] = false
		if b.unsure(g, it) {
			g.Inventory = append(g.Inventory, it)
			g.sortInventory()
			grass = it
			break
		}
	}
	if grass == nil {
		t.Fatal("no grass not known")
	}
	if a, _ := b.usePot(g); a != "inventory" || len(b.plan) != 3 || b.plan[2].item != grass {
		t.Fatalf("put in: %s %+v", a, b.plan)
	}
	for g.Prompt == nil || len(b.plan) > 0 {
		if g.Prompt == nil {
			if err := g.Do("inventory", nil); err != nil {
				t.Fatal(err)
			}
			continue
		}
		pa, args := b.Next(g)
		if err := g.Do(pa, args); err != nil {
			t.Fatal(err)
		}
		if len(b.plan) == 0 {
			break
		}
	}
	if len(p.Contents) != 1 || !g.identified[grass.Def.ID] {
		t.Fatalf("contents %d, known %v", len(p.Contents), g.identified[grass.Def.ID])
	}
	if a, args := b.usePot(g); a == "" {
		t.Errorf("no break: %s %v", a, args)
	}
	// A plain pot known: one with room is a bag (store), the one that
	// holds most; not one with no room, nor a second.
	bag := carry(g, "futsuu", 0)
	bag.Charges = 3
	small := carry(g, "futsuu", 0)
	small.Charges = 2
	if useless(g, bag) || !useless(g, small) {
		t.Errorf("bag of no use %v, second kept %v", useless(g, bag), !useless(g, small))
	}
	bag.Contents = make([]*Item, 3)
	if !useless(g, &Item{Def: g.Dungeon.Item("futsuu"), Known: true}) {
		t.Error("a plain pot known with no room kept")
	}
	if useless(g, p) {
		t.Error("a pot of 識別 of no use")
	}
}

// TestPitPot: a pot of 底抜け known is an answer to a danger, thrown at
// the enemy, which falls through the pit where it breaks.
func TestPitPot(t *testing.T) {
	g, _ := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 0)
	g.probePots = true
	m := place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	pot := carry(g, "sokonuke", 0)
	g.identified[pot.Def.ID] = false
	// (Too tough for a pot to hurt much.)
	m.HP, m.MaxHP = 100, 100
	ms := []*Monster{m}
	g.HP = 1
	fight := fightDeath(g, ms, g.HP, 1)
	best := func() float64 {
		least := 1.0
		for _, a := range b.itemAnswers(g, ms, ms, pot, []*ItemDef{pot.Def}) {
			if a.command == commandThrow && a.target == m {
				least = min(least, a.chance)
			}
		}
		return least
	}
	// (Not known, a pot thrown only hurts a little.)
	pit := (1 - throwHit(g)) * fight
	if c := best(); c <= pit {
		t.Fatalf("not known: %v, fighting %v", c, fight)
	}
	g.identified[pot.Def.ID] = true
	if c := best(); c > pit+1e-9 {
		t.Fatalf("known: %v, want %v", c, pit)
	}
	g.smash(pot, m.Pos)
	if slices.Contains(g.Monsters, m) {
		t.Errorf("not fallen: %q", g.Message)
	}
}

// TestPitFall: a pot of 底抜け known, broken at the player's feet by a
// throw at the wall next to it, takes the player to the next floor: an
// answer to a danger.
func TestPitFall(t *testing.T) {
	// (At the corner of the room: walls next to it.)
	g, _ := roomGame(t, 8, 5)
	g.probePots = true
	b := NewBot(BotCareful, 0)
	pot := carry(g, "sokonuke", 0)
	g.identified[pot.Def.ID] = true
	dir, chance, ok := pitFall(g)
	if !ok || chance != 0 {
		t.Fatalf("pitFall %q %v %v", dir, chance, ok)
	}
	m := place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	ms := []*Monster{m}
	if !slices.ContainsFunc(b.itemAnswers(g, ms, ms, pot, []*ItemDef{pot.Def}), func(a botAnswer) bool {
		return a.target == nil && a.dir == dir && a.command == commandThrow
	}) {
		t.Fatal("no answer of falling")
	}
	depth := g.Depth
	g.Facing = dir
	g.throwItem(pot)
	if g.Depth != depth+1 {
		t.Errorf("depth %d, was %d: %q", g.Depth, depth, g.Message)
	}
}

// TestStorePot: with the inventory full and an item wanted in sight, the
// bot keeps its second onigiri in a plain pot, not in a pot of 変化;
// hungry with no food out, it breaks the pot.
func TestStorePot(t *testing.T) {
	g, _ := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 0)
	g.probePots = true
	g.Inventory = nil
	change := carry(g, "henka", 0)
	change.Charges = 3
	plain := carry(g, "futsuu", 0)
	plain.Charges = 2
	food := carry(g, "onigiri", 0)
	carry(g, "onigiri", 0)
	for len(g.Inventory) < g.Dungeon.Rules.Capacity {
		carry(g, "yakusou", 0)
	}
	def := g.Dungeon.Item("ookiionigiri")
	g.Items = append(g.Items, &Item{Def: def, Glyph: def.Glyph, Pos: g.Player.Add(Point{3, 0})})
	if i, ok := g.index(g.Player.Add(Point{3, 0})); ok {
		g.Seen[i] = true
	}
	if a, _ := b.store(g); a != "inventory" || len(b.plan) != 3 || b.plan[0].item != plain || b.plan[2].item.Def != food.Def {
		t.Fatalf("store: %s %+v", a, b.plan)
	}
	if storePot(g, change, food) {
		t.Error("food kept in a pot of 変化")
	}
	plain.Contents = []*Item{food}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it.Def.Category == CategoryFood })
	g.Fullness = 0
	b.plan = nil
	if a, _ := b.unstore(g); a == "" {
		t.Error("hungry, the food left in the pot")
	}
}

// TestUnstoreKeep: hungry, the bot eats its food in a pot of keeping, the
// pot kept; with two onigiri out, it puts one in (bank).
func TestUnstoreKeep(t *testing.T) {
	g, _ := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 0)
	g.probePots = true
	g.Inventory = nil
	pot := carry(g, "hozon", 0)
	pot.Charges = 3
	def := g.Dungeon.Item("onigiri")
	food := &Item{Def: def, Glyph: def.Glyph, Known: true}
	pot.Contents = []*Item{food}
	g.Fullness = 0
	a, args := b.unstore(g)
	for range 6 {
		if a == "" {
			break
		}
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
		if g.Prompt == nil {
			break
		}
		a, args = b.answer(g)
	}
	if slices.Contains(g.Inventory, food) || !slices.Contains(g.Inventory, pot) || len(pot.Contents) != 0 || g.Fullness == 0 {
		t.Errorf("food out %v, pot kept %v, in it %d, fullness %d: %q", slices.Contains(g.Inventory, food), slices.Contains(g.Inventory, pot), len(pot.Contents), g.Fullness, g.Message)
	}
	big := carry(g, "ookiionigiri", 0)
	carry(g, "onigiri", 0)
	b.plan = nil
	if a, _ := b.bank(g); a != "inventory" || len(b.plan) != 3 || b.plan[2].item != big {
		t.Errorf("bank: %s %+v", a, b.plan)
	}
}

// TestUnkeep: with room, the bot takes out of a pot of keeping what it
// stored there, not only food: a grass it does not know (one it knows to
// answer a danger is used there, TestStoreCards).
func TestUnkeep(t *testing.T) {
	g, _ := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 0)
	g.probePots = true
	g.Inventory = nil
	pot := carry(g, "hozon", 0)
	pot.Charges = 3
	def := g.Dungeon.Item("yakusou")
	grass := &Item{Def: def, Glyph: def.Glyph, Known: true}
	delete(g.identified, "yakusou")
	pot.Contents = []*Item{grass}
	if a, _ := b.unkeep(g); a != "inventory" || len(b.plan) != 4 || b.plan[2].item != grass || b.plan[3].label != commandTakeOut {
		t.Fatalf("unkeep: %s %+v", a, b.plan)
	}
	for len(g.Inventory) < g.Dungeon.Rules.Capacity-1 {
		carry(g, "onigiri", 0)
	}
	b.plan = nil
	if a, _ := b.unkeep(g); a != "" {
		t.Errorf("one slot left: %s %+v", a, b.plan)
	}
}

// TestBraceletWorthWards: a bracelet of warding, as one of the kinds of one
// not known (known, measuredWorth), is worth much on a floor
// whose monster table has what it wards off, less a few floors before,
// little otherwise; a bracelet of strength makes the fights of the table
// cost less.
func TestBraceletWorthWards(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	g.Dungeon = d
	b := NewBot(BotCareful, 1)
	ward := carry(g, "metsubushiyoke", 0)
	first := 0
	for f := 1; f <= d.Floors && first == 0; f++ {
		for _, r := range d.MonsterRows {
			if m := d.Monster(r.ID); r.First <= f && f <= r.Last && m != nil && slices.Contains(monsterWards(m), EffectNoBlind) {
				first = f
				break
			}
		}
	}
	if first <= nearFloors+2 {
		t.Fatalf("first blinding monster on %dF", first)
	}
	for _, c := range []struct{ depth, want int }{{first, worthHigh}, {first - nearFloors, worthMid}, {first - nearFloors - 1, worthLow}} {
		g.Depth = c.depth
		if w := b.kindWorth(g, ward.Def); w != c.want {
			t.Errorf("%dF (blinding from %dF): worth %d, want %d", c.depth, first, w, c.want)
		}
	}
	g.Depth = 30
	if none, more := tableLoss(g, braceletBoost{}), tableLoss(g, braceletBoost{strength: 3}); more >= none {
		t.Errorf("strength +3: loss %.3f, %.3f without", more, none)
	}
	// Damage cut by a share: as the defense that does as much.
	k, def := d.Rules.DefenseK, 20
	if n := cutDefense(k, def, 0.2); math.Abs(float64(k+def)/float64(k+def+n)-0.8) > 0.01 {
		t.Errorf("a cut of 20%%: defense +%d", n)
	}
	if none, cut := tableLoss(g, braceletBoost{}), tableLoss(g, braceletBoost{cut: 0.2}); cut >= none {
		t.Errorf("damage cut 20%%: loss %.3f, %.3f without", cut, none)
	}
}

// TestClumsyThrow: wearing a bracelet of 投げ下手, the bot throws an item
// of no use at an enemy on a trap found (it falls at its feet and the
// trap goes off), the enemy first on the line; not at one off a trap.
func TestClumsyThrow(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	g.Facing = "left"
	b := NewBot(BotCareful, 1)
	g.equip(carry(g, "hetanage", 0))
	junk := carry(g, "tonneru", 0)
	junk.Known, junk.Charges = true, 0
	if !useless(g, junk) {
		t.Fatal("an empty staff of トンネル known is of use")
	}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	if a, _ := b.clumsyThrow(g); a != "" {
		t.Errorf("off a trap: %s", a)
	}
	trap(g, "jirai", m.Pos).Found = true
	if a, args := b.clumsyThrow(g); a != "turn" || len(args) != 1 || args[0] != "right" {
		t.Fatalf("not turned to it: %s %v", a, args)
	}
	g.Facing = "right"
	if a, _ := b.clumsyThrow(g); a != "inventory" || b.plan[0].item != junk || b.plan[1].label != commandThrow {
		t.Errorf("not thrown: %s %+v", a, b.plan)
	}
	b.plan = nil
	place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	if a, _ := b.clumsyThrow(g); a != "" {
		t.Errorf("another enemy in the way: %s", a)
	}
}

// TestClumsyWorthOwnJunk: a bracelet of 投げ下手 is not worth wearing
// with only itself to throw (put on and taken off each turn, 2026-12-18).
func TestClumsyWorthOwnJunk(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	g.Inventory = nil
	b := NewBot(BotCareful, 1)
	it := carry(g, "hetanage", 0)
	g.identified[it.Def.ID] = true
	// (Another spare bracelet: with it, the one of 投げ下手 is of no use.)
	carry(g, "tsuukon", 0)
	if !useless(g, it) {
		t.Fatal("the bracelet of 投げ下手 is of use")
	}
	trap(g, "jirai", Point{r.X + 2, r.Y + 1}).Found = true
	if w := b.braceletWorth(g, it); w != worthNone {
		t.Errorf("only itself to throw: worth %d", w)
	}
	junk := carry(g, "tonneru", 0)
	junk.Known, junk.Charges = true, 0
	if w := b.braceletWorth(g, it); w == worthNone {
		t.Error("an empty staff to throw: worth none")
	}
}

// TestBraceletWorthSense: the bracelets of sense are of use, 道具感知 no
// more than 気配察知; those of arrows most in a monster house.
func TestBraceletWorthSense(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	enemy, item := carry(g, "kehai", 0), carry(g, "dougu", 0)
	if we, wi := b.braceletWorth(g, enemy), b.braceletWorth(g, item); we < worthMid || wi > we {
		t.Errorf("気配察知 %d, 道具感知 %d", we, wi)
	}
	shooter := carry(g, "shageki", 0)
	arrows := carry(g, "kiya", 0)
	arrows.Count = manyThrows
	out := b.braceletWorth(g, shooter)
	g.House = g.Level.RoomAt(Point{r.X, r.Y})
	if in := b.braceletWorth(g, shooter); in != worthTop || out >= worthTop {
		t.Errorf("射撃: %d in a house, %d out", in, out)
	}
}

// TestBotTryOn: the bot tries on a bracelet of a kind it does not know,
// with a scroll of おはらい,
// the one worn off first with both slots full, keeps it on tryTurns
// turns, and not with one worn worth the most.
func TestBotTryOn(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Depth = g.Dungeon.Floors / 2
	b := NewBot(BotCareful, 1)
	g.equip(carry(g, "sabiyoke", 0))
	g.equip(carry(g, "negiri", 0))
	unknown := carry(g, "shiawase", 0)
	delete(g.identified, unknown.Def.ID)
	unknown.Known = false
	if a, _ := b.equip(g); a == "inventory" && b.plan[0].item == unknown {
		t.Fatalf("no way to lift a curse: %+v", b.plan)
	}
	b.plan = nil
	// (Known not cursed: tried with no way.)
	unknown.CurseTold = true
	if a, _ := b.equip(g); a != "inventory" {
		t.Errorf("known not cursed: %s %+v", a, b.plan)
	}
	b.plan = nil
	unknown.CurseTold = false
	carry(g, "oharai", 0)
	delete(g.identified, unknown.Def.ID)
	unknown.Known = false
	if a, _ := b.equip(g); a != "inventory" || b.plan[1].label != commandUnequip {
		t.Fatalf("full: %s %+v", a, b.plan)
	}
	off := b.plan[0].item
	b.plan = nil
	g.unequip(off)
	if a, _ := b.equip(g); a != "inventory" || b.plan[0].item != unknown || b.plan[1].label != commandEquip {
		t.Fatalf("tried on: %s %+v", a, b.plan)
	}
	b.plan = nil
	g.equip(unknown)
	if a, _ := b.equip(g); a != "" {
		t.Errorf("kept on: %s %+v", a, b.plan)
	}
	// Worth the most worn: not tried.
	g.unequip(unknown)
	delete(b.triedOn, unknown)
	for _, it := range g.bracelets() {
		g.unequip(it)
	}
	g.equip(carry(g, "kaidan", 0))
	if _, _, ok := b.tryOn(g, g.bracelets(), map[*Item]int{g.bracelets()[0]: worthTop}); ok {
		t.Error("tried with the best worn")
	}
}

// TestBraceletPriced: a bracelet not known whose price narrows it to a
// few kinds is worth their mean; one of bad kinds only is not tried on.
func TestBraceletPriced(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	g.Depth = g.Dungeon.Floors / 2
	b := NewBot(BotCareful, 1)
	for _, def := range g.Dungeon.Items {
		if def.Category == CategoryBracelet {
			delete(g.identified, def.ID)
		}
	}
	bad := carry(g, "tsuukon", 0)
	bad.Known = false
	if w := b.braceletWorth(g, bad); w != worthLow {
		t.Errorf("not priced: %d", w)
	}
	g.priced[bad.Def.ID] = true
	if w := b.braceletWorth(g, bad); w != worthNone {
		t.Errorf("priced among the bad: %d", w)
	}
	if a, _ := b.equip(g); a != "" {
		t.Errorf("tried on: %s %+v", a, b.plan)
	}
	sense := carry(g, "kehai", 0)
	sense.Known = false
	g.priced[sense.Def.ID] = true
	if w := b.braceletWorth(g, sense); w < worthHigh {
		t.Errorf("priced among the sensing: %d", w)
	}
}

// TestCanUncurse: the ways the bot knows to be rid of a cursed bracelet
// tried on: a scroll of おはらい, or a trap of 装備外し found.
func TestCanUncurse(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	b := NewBot(BotCareful, 1)
	if b.canUncurse(g) {
		t.Fatal("none")
	}
	tr := &Trap{Def: g.Dungeon.Trap("sougihazushi"), Pos: Point{r.X + 4, r.Y + 1}}
	g.Traps = append(g.Traps, tr)
	if b.canUncurse(g) {
		t.Error("a trap not found")
	}
	tr.Found = true
	if !b.canUncurse(g) {
		t.Error("a trap found")
	}
	g.Traps = nil
	carry(g, "oharai", 0)
	if !b.canUncurse(g) {
		t.Error("a scroll")
	}
}

// TestBotChecksBySleeper: the bot swings at a tile not known safe next to
// an enemy asleep before stepping on it (CheckBySleepers), not at one
// known safe, nor next to one awake.
func TestBotChecksBySleeper(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	m := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 2})
	m.Dozing = true
	p := Point{r.X + 4, r.Y + 2}
	if !b.checkFirst(g, p) {
		t.Fatal("no check next to a sleeper")
	}
	if b.checkFirst(g, Point{r.X + 2, r.Y + 2}) {
		t.Error("checks away from it")
	}
	b.CheckBySleepers = false
	if b.checkFirst(g, p) {
		t.Error("checks with CheckBySleepers off")
	}
	b.CheckBySleepers = true
	m.Dozing = false
	if b.checkFirst(g, p) {
		t.Error("checks next to one awake")
	}
	m.Dozing = true
	g.markSafe(p)
	if b.checkFirst(g, p) {
		t.Error("checks a safe tile")
	}
}

// TestBotShootsSappers: arrows at an awake enemy that lowers the strength
// or two levels (saps), with one arrow too (ShootSappers); one that takes
// a level is no sapper.
func TestBotShootsSappers(t *testing.T) {
	for id, want := range map[string]bool{"hebi1": true, "hebi4": true, "baku1": false, "baku3": true, "nezumi1": false} {
		if got := saps(newMonster(kind(id))); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	arrows(g, "kiya", 1)
	g.Inventory[0].Equipped = true
	m := place(g, kind("hebi1"), Point{r.X + 3, r.Y + 3})
	m.Dozing = false
	g.Facing = "downright"
	if a, _ := b.Next(g); a != "shoot" {
		t.Fatalf("%s", a)
	}
	b.ShootSappers = false
	if a, _ := b.Next(g); a == "shoot" {
		t.Fatal("shot with ShootSappers off")
	}
}

// TestBotCuresMaxLowerer: a grass of 解毒 known is thrown at an awake
// enemy whose poison lowers the max strength (大蛇), not at one that
// lowers the strength only (Shougo 2026-12-21).
func TestBotCuresMaxLowerer(t *testing.T) {
	for id, want := range map[string]bool{"hebi1": false, "hebi3": false, "hebi4": true} {
		if got := lowersMax(newMonster(kind(id))); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
	for _, id := range []string{"hebi3", "hebi4"} {
		g, r := roomGame(t, 8, 5)
		b := NewBot(BotCareful, 1)
		antidote := carry(g, "gedoku", 0)
		g.identified[antidote.Def.ID] = true
		m := place(g, kind(id), Point{r.X + 3, r.Y + 3})
		m.Dozing = false
		g.Facing = "downright"
		a, _ := b.shoot(g)
		if thrown := a == "inventory" && b.plan[0].item == antidote; thrown != (id == "hebi4") {
			t.Errorf("%s: %q %+v", id, a, b.plan)
		}
	}
}

// TestPoisonMaxStrength: the blow of 大蛇 poisoning takes the max
// strength too, not under 1.
func TestPoisonMaxStrength(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	g.Strength, g.MaxStrength = 8, 10
	g.loseMaxStrength(1)
	if g.Strength != 8 || g.MaxStrength != 9 {
		t.Errorf("%d/%d", g.Strength, g.MaxStrength)
	}
	g.loseMaxStrength(2)
	if g.Strength != 7 || g.MaxStrength != 7 {
		t.Errorf("%d/%d", g.Strength, g.MaxStrength)
	}
	g.Strength, g.MaxStrength = 1, 1
	g.loseMaxStrength(1)
	if g.MaxStrength != 1 {
		t.Errorf("max %d", g.MaxStrength)
	}
}

// TestBotFillsSucker: arrows at an awake monster of synthesis that sucks
// the gear in, while it has room (FillSuckers); not at one that does not
// suck, nor with FillSuckers off.
func TestBotFillsSucker(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	b := NewBot(BotCareful, 1)
	arrows(g, "kiya", 1)
	g.Inventory[0].Equipped = true
	m := place(g, kind("gou3"), Point{r.X + 3, r.Y + 3})
	m.Dozing = false
	g.Facing = "downright"
	if !sucker(m) {
		t.Fatal("混ぜ主 is no sucker")
	}
	if a, _ := b.Next(g); a != "shoot" {
		t.Fatalf("%s", a)
	}
	b.FillSuckers = false
	if a, _ := b.Next(g); a == "shoot" {
		t.Fatal("shot with FillSuckers off")
	}
	b.FillSuckers = true
	m.swallowed = 4
	if sucker(m) {
		t.Error("full, still a sucker")
	}
	if sucker(newMonster(kind("gou1"))) {
		t.Error("混ぜ虫 sucks")
	}
}

// TestBotAntidote: with the strength lowered, the bots drink a grass of
// 解毒 known first, and keep a grass of strength till the strength is
// back to its max (Shougo 2026-12-21).
func TestBotAntidote(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	b := NewBot(BotCareful, 0)
	strength := carry(g, "chikarakusa", 0)
	for _, it := range g.Inventory {
		g.identified[it.Def.ID] = true
	}
	g.Strength = g.MaxStrength - 1
	if a, args := b.boost(g); a != "" {
		t.Errorf("weak, no 解毒: %s %v", a, args)
	}
	antidote := carry(g, "gedoku", 0)
	g.identified[antidote.Def.ID] = true
	if a, _ := b.boost(g); a != "inventory" || b.plan[0].item != antidote {
		t.Fatalf("weak with 解毒: %q %+v", a, b.plan)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == antidote })
	g.Strength, b.plan = g.MaxStrength, nil
	if a, _ := b.boost(g); a == "" {
		t.Errorf("at max: %v kept", strength)
	}
}

// TestBotBlessPot: with a pot of 祝福 known with room, the bots keep a
// grass of strength for it, put it in before the rest, and empty the pot
// by a scroll of 吸い出し known, to keep it (Shougo 2026-12-18).
func TestBotBlessPot(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	b := NewBot(BotCareful, 0)
	g.probePots = true
	pot := carry(g, "shukufukutsubo", 0)
	pot.Charges = 1
	strength := carry(g, "chikarakusa", 0)
	carry(g, "yakusou", 0)
	for _, it := range g.Inventory {
		g.identified[it.Def.ID] = true
	}
	if a, args := b.boost(g); a != "" {
		t.Errorf("boost with the pot: %s %v", a, args)
	}
	if it := b.toBless(g); it != strength {
		t.Fatalf("to bless %v", it)
	}
	// In the second half, the grass is drunk.
	depth := g.Depth
	g.Depth = g.Dungeon.Floors - 1
	if a, _ := b.boost(g); a == "" {
		t.Error("late: growth kept")
	}
	g.Depth, b.plan = depth, nil
	b.putForUse = map[*Item]bool{strength: true}
	g.putIn(pot, strength)
	if !strength.Blessed || blessPot(g) != nil {
		t.Fatalf("blessed %v, pot with room %v", strength.Blessed, blessPot(g) != nil)
	}
	suck := carry(g, "suidashi", 0)
	g.identified[suck.Def.ID] = true
	if a, _ := b.usePot(g); a != "inventory" || len(b.plan) != 3 || b.plan[0].item != suck || b.plan[2].item != pot {
		t.Fatalf("empty: %s %+v", a, b.plan)
	}
	if err := g.Do("inventory", nil); err != nil {
		t.Fatal(err)
	}
	for len(b.plan) > 0 && g.Prompt != nil {
		a, args := b.Next(g)
		if err := g.Do(a, args); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Contains(g.Inventory, pot) || len(pot.Contents) != 0 || slices.Contains(g.Inventory, suck) || !slices.Contains(g.Items, strength) {
		t.Fatalf("pot kept %v, contents %d, scroll %v, grass out %v: %q",
			slices.Contains(g.Inventory, pot), len(pot.Contents), slices.Contains(g.Inventory, suck), slices.Contains(g.Items, strength), g.Message)
	}
	// With no scroll, the pot is broken.
	g.Items = nil
	g.putIn(pot, strength)
	if a, _ := b.usePot(g); a == "" || len(b.plan) > 0 && b.plan[0].item == suck {
		t.Errorf("break: %s %+v", a, b.plan)
	}
}

// TestBotAvoidsSleeper: the bot walks across a room round the tiles next
// to an enemy asleep (AvoidSleepers), not round one awake nor with
// AvoidSleepers off, and still walks to a goal next to it.
func TestBotAvoidsSleeper(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	m := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 2})
	m.Dozing = true
	start := Point{r.X, r.Y + 2}
	goal := func(p Point) bool { return p == Point{r.X + 8, r.Y + 2} }
	// walk reports whether the way to goal passes next to m.
	walk := func(b *Bot) (bool, bool) {
		g.Player = start
		near := false
		for range 20 {
			if goal(g.Player) {
				return near, true
			}
			p, _, ok := b.route(g, goal)
			if !ok {
				return near, false
			}
			g.Player = p
			near = near || chebyshev(p, m.Pos) <= 1
		}
		return near, false
	}
	b := NewBot(BotCareful, 1)
	if near, ok := walk(b); !ok || near {
		t.Errorf("asleep: next to it %v, got there %v", near, ok)
	}
	b.AvoidSleepers = false
	if near, ok := walk(b); !ok || !near {
		t.Errorf("off: next to it %v, got there %v", near, ok)
	}
	b.AvoidSleepers = true
	g.Player = start
	if _, _, ok := b.route(g, func(p Point) bool { return p == Point{r.X + 3, r.Y + 2} }); !ok {
		t.Error("no way to a goal next to it")
	}
}

// TestBotFightsThreat: of two enemies next to the player, it strikes the
// one that does the most damage for the turns it takes to kill, not the
// one with the fewer HP; asleep, that one comes after.
func TestBotFightsThreat(t *testing.T) {
	g, r := roomGame(t, 4, 3)
	b := NewBot(BotCareful, 1)
	rat := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	bear := place(g, kind("kuma1"), Point{r.X, r.Y + 1})
	rat.Dozing, bear.Dozing = false, false
	bear.HP = rat.HP + 1
	g.Facing = "right"
	if a, args := b.fight(g); a != "turn" || !slices.Equal(args, []string{"down"}) {
		t.Fatalf("%s %v", a, args)
	}
	bear.Asleep = 5
	if a, _ := b.fight(g); a != "attack" {
		t.Fatalf("bear asleep: %s", a)
	}
}
