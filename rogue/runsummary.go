package rogue

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// RunSummary is what a replay tells of how its run went and ended, as
// text for a language model to read the cause of the end by
// (rl/classify.py; Shougo 2026-12-10: the API credit goes to reading
// why the runs of the learner died). The text gives the facts only, no
// reading of them: the floors, the last floor turn by turn (where the
// player was, the way to the stairs, its fullness, the enemies near) and
// the last messages.
type RunSummary struct {
	Seed    string `json:"seed"`
	Dungeon string `json:"dungeon"`
	Depth   int    `json:"depth"`
	Turns   int    `json:"turns"`
	Over    string `json:"over"`
	Text    string `json:"text"`
}

// summaryMessages is how many of the last messages a summary has, and
// summarySnapshots about how many looks at the last floor.
const (
	summaryMessages  = 30
	summarySnapshots = 30
)

// summaryFloor is what a summary keeps of a floor.
type summaryFloor struct {
	depth, arrive, full, hp, maxHP int
	level, attack, defense         int
	foodsPicked, eaten, picked     int
	// Of the last floor only.
	snaps   []string
	actions map[string]int
	facts   string
}

// SummarizeReplay plays the replay at path and sums up its run.
func SummarizeReplay(path string) (*RunSummary, error) {
	rp, err := ReadReplay(path)
	if err != nil {
		return nil, err
	}
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		return nil, err
	}
	// The first pass finds the turns on the last floor, for how often to
	// look at it.
	g, err := rp.NewReplayGame(d)
	if err != nil {
		return nil, err
	}
	arrive, depth := g.Turn, g.Depth
	for _, a := range rp.Actions {
		if err := g.replayAction(a); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if g.Depth != depth {
			depth, arrive = g.Depth, g.Turn
		}
	}
	every := max(25, (g.Turn-arrive)/summarySnapshots)

	g, _ = rp.NewReplayGame(d)
	held := func(want func(*Item) bool) int {
		n := 0
		for _, it := range g.Inventory {
			if want(it) {
				n++
			}
		}
		return n
	}
	food := func(it *Item) bool { return it.Def.Category == CategoryFood && !it.ForSale }
	own := func(it *Item) bool { return !it.ForSale }
	unpaid := func(it *Item) bool { return it.ForSale }

	var floors []*summaryFloor
	var messages []string
	var fl *summaryFloor
	next := 0
	arriveFloor := func() {
		fl = &summaryFloor{depth: g.Depth, arrive: g.Turn, full: g.percentFull(), hp: g.HP, maxHP: g.MaxHP,
			level: g.PlayerLevel, attack: g.Attack(), defense: g.Defense(), actions: map[string]int{}}
		fl.facts = g.summaryFacts()
		floors = append(floors, fl)
		next = g.Turn
	}
	arriveFloor()
	look := func() {
		if g.Turn >= next {
			fl.snaps = append(fl.snaps, g.summarySnap(held(food), held(unpaid)))
			next = g.Turn + every
		}
	}
	look()
	for _, a := range rp.Actions {
		foods, owned, fullness := held(food), held(own), g.Fullness
		if err := g.replayAction(a); err != nil {
			break
		}
		if g.Depth != fl.depth {
			arriveFloor()
		} else {
			key := a.Action
			if a.Action == "move" && len(a.Args) > 0 {
				key += " " + a.Args[0]
			}
			if a.Action != replaySuspend {
				fl.actions[key]++
			}
			if n := held(food); n > foods {
				fl.foodsPicked += n - foods
			} else if n < foods && g.Fullness > fullness {
				fl.eaten++
			}
			if n := held(own); n > owned {
				fl.picked += n - owned
			}
		}
		if m := strings.TrimSpace(g.Message); m != "" {
			messages = append(messages, fmt.Sprintf("T%d %dF: %s", g.Turn, g.Depth, m))
		}
		if g.Over == "" {
			look()
		}
	}
	fl.snaps = append(fl.snaps, g.summarySnap(held(food), held(unpaid))+" (end)")

	var b strings.Builder
	fmt.Fprintf(&b, "Run %s, dungeon %s. Reached floor %d, %d turns in all. End: %s.\n", rp.Seed, rp.Dungeon, g.Depth, g.Turn, g.Over)
	if r := g.Dungeon.Rules; r.Fullness > 0 {
		fmt.Fprintf(&b, "Fullness falls 1 point of %d each %d turns (100%% lasts %d turns); at 0 the player loses HP each turn and starves.\n", r.Fullness, r.HungerTurns, r.Fullness*r.HungerTurns)
	}
	b.WriteString("\n")
	b.WriteString("Floors (turn arrived, turns there, on arrival: fullness, HP, level, attack, defense; own items picked up, of which food, food eaten):\n")
	for i, f := range floors {
		end := g.Turn
		if i+1 < len(floors) {
			end = floors[i+1].arrive
		}
		fmt.Fprintf(&b, "  %dF: T%d, %d turns, full %d%%, HP %d/%d, Lv %d, atk %d, def %d; picked %d, food %d, ate %d\n",
			f.depth, f.arrive, end-f.arrive, f.full, f.hp, f.maxHP, f.level, f.attack, f.defense, f.picked, f.foodsPicked, f.eaten)
	}
	fmt.Fprintf(&b, "\nLast floor (%dF), on arrival: %s\n", fl.depth, fl.facts)
	fmt.Fprintf(&b, "Last floor, a look each %d turns (turn, position, walk to the stairs, place, fullness, HP, own food held, unpaid shop items held, enemies within 2 tiles):\n", every)
	for _, s := range fl.snaps {
		b.WriteString("  " + s + "\n")
	}
	type count struct {
		key string
		n   int
	}
	var counts []count
	for k, n := range fl.actions {
		counts = append(counts, count{k, n})
	}
	slices.SortFunc(counts, func(a, b count) int { return cmp.Or(b.n-a.n, strings.Compare(a.key, b.key)) })
	b.WriteString("Last floor, actions done (most first):")
	for i, c := range counts {
		if i == 12 {
			break
		}
		fmt.Fprintf(&b, " %s %d;", c.key, c.n)
	}
	b.WriteString("\n")
	var items []string
	for _, it := range g.Inventory {
		name := it.Def.Name
		if it.ForSale {
			name += " (unpaid)"
		}
		items = append(items, name)
	}
	fmt.Fprintf(&b, "Items held at the end: %s. Gold %d.\n", cmp.Or(strings.Join(items, ", "), "none"), g.Gold)
	gear := func(c Category) string {
		if it := g.equipped(c); it != nil {
			return fmt.Sprintf("%s (strength %d)", it.Def.Name, it.Strength())
		}
		return "-"
	}
	fmt.Fprintf(&b, "Player at the end: Lv %d, HP %d/%d, attack %d, defense %d, weapon %s, shield %s.\n",
		g.PlayerLevel, g.HP, g.MaxHP, g.Attack(), g.Defense(), gear(CategoryWeapon), gear(CategoryShield))
	var near []string
	for _, m := range g.Monsters {
		if !m.Ally && abs(m.Pos.X-g.Player.X) <= 2 && abs(m.Pos.Y-g.Player.Y) <= 2 {
			near = append(near, fmt.Sprintf("%s (HP %d/%d, attack %d, defense %d)", m.Name, m.HP, m.MaxHP, m.Attack, m.Defense))
		}
	}
	fmt.Fprintf(&b, "Enemies within 2 tiles at the end: %s.\n", cmp.Or(strings.Join(near, ", "), "none"))
	if len(messages) > summaryMessages {
		messages = messages[len(messages)-summaryMessages:]
	}
	b.WriteString("Last messages:\n")
	for _, m := range messages {
		b.WriteString("  " + m + "\n")
	}
	return &RunSummary{Seed: rp.Seed, Dungeon: rp.Dungeon, Depth: g.Depth, Turns: g.Turn, Over: g.Over, Text: b.String()}, nil
}

// percentFull is the fullness of the player, a percent of the most.
func (g *Game) percentFull() int {
	if g.MaxFullness <= 0 {
		return 0
	}
	return g.Fullness * 100 / g.MaxFullness
}

// walkToStairs is the number of steps from the player to the stairs, -1
// if they cannot be reached.
func (g *Game) walkToStairs() int {
	dist := g.distances(g.Stairs, false)
	if i, ok := g.index(g.Player); ok && dist[i] >= 0 && dist[i] < 1<<20 {
		return dist[i]
	}
	return -1
}

// summaryPlace says where p is: the monster house, the shop, a room or a
// corridor.
func (g *Game) summaryPlace(p Point) string {
	switch {
	case g.Shop != nil && g.inShop(p):
		return "shop"
	case g.House >= 0 && g.Level.RoomAt(p) == g.House:
		return "monster house"
	case g.Level.RoomAt(p) >= 0:
		return "room"
	}
	return "corridor"
}

// summaryFacts are the facts of the floor the player arrives on.
func (g *Game) summaryFacts() string {
	food, seen := 0, 0
	for _, it := range g.Items {
		if it.Def.Category == CategoryFood && !it.ForSale {
			food++
			if g.IsSeen(it.Pos) {
				seen++
			}
		}
	}
	enemies := 0
	for _, m := range g.Monsters {
		if !m.Ally && !m.Keeper {
			enemies++
		}
	}
	return fmt.Sprintf("walk to the stairs %d; stairs in %s; monster house %v; shop %v; enemies on the floor %d; food lying (not the shop's) %d, %d of them in sight",
		g.walkToStairs(), g.summaryPlace(g.Stairs), g.House >= 0, g.Shop != nil, enemies, food, seen)
}

// summarySnap is a look at the player now.
func (g *Game) summarySnap(foods, unpaid int) string {
	var near []string
	for _, m := range g.Monsters {
		if !m.Ally && !m.Keeper && abs(m.Pos.X-g.Player.X) <= 2 && abs(m.Pos.Y-g.Player.Y) <= 2 {
			near = append(near, m.Name)
		}
	}
	return fmt.Sprintf("T%d (%d,%d) stairs %d, %s, full %d%%, HP %d/%d, food %d, unpaid %d, near: %s",
		g.Turn, g.Player.X, g.Player.Y, g.walkToStairs(), g.summaryPlace(g.Player), g.percentFull(), g.HP, g.MaxHP,
		foods, unpaid, cmp.Or(strings.Join(near, ","), "-"))
}
