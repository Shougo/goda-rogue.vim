package rogue

import (
	"slices"
	"testing"
)

// planned plays the bot's next action against a dragon next to the player (a
// fight it would likely lose, and an item can turn), with the item of the
// kind id carried and known, and returns the command it plans with it ("" if
// it does something else).
func planned(t *testing.T, id string) string {
	t.Helper()
	g, r := roomGame(t, 8, 3)
	b := NewBot(BotCareful, 1)
	// (What the reckoning picks: the look-ahead, at the hopeless moments,
	// tries others on copies.)
	b.LookAhead = false
	g.Player = Point{r.X + 1, r.Y + 1}
	g.Facing = "right"
	g.HP, g.MaxHP = 80, 80
	m := place(g, kind("ryu2"), Point{r.X + 2, r.Y + 1})
	if !b.dangerous(g, []*Monster{m}) {
		t.Fatal("not dangerous")
	}
	it := carry(g, id, 0)
	it.Charges = 3
	if a, _ := b.Next(g); a != "inventory" || len(b.plan) != 2 || b.plan[0].item != it {
		return ""
	}
	return b.plan[1].label
}

// TestBotUsesItems: in danger, the bots throw the grasses of sleep and
// of confusion (and of fire), drink the grass of warping (of 無敵),
// drink 韋駄天草, read the scrolls of the room (パワーアップ, 同士討ち),
// and wave the staffs that weaken; not what does not help.
func TestBotUsesItems(t *testing.T) {
	for id, want := range map[string]string{
		"suimin":     commandThrow,
		"konran":     commandThrow,
		"takatobi":   commandDrink,
		"bakusui":    commandRead,
		"konranmaki": commandRead,
		"fukou":      commandWave,
		"donsoku":    commandWave,
		// (Hasted, it strikes twice a turn: Shougo 2026-12-07.)
		"subayasa": commandDrink,
		"bashogae": "",
		"akari":    "",
		// (2026-12-02: the bots died with these carried, known.)
		"mutekisou": commandDrink,
		"kaensou":   commandThrow,
		"powerup":   commandRead,
		"zowazowa":  commandRead,
	} {
		if got := planned(t, id); got != want {
			t.Errorf("%s: the bot plans %q, want %q", id, got, want)
		}
	}
}

// TestAffected: what the bots reckon a bolt does to a fight.
func TestAffected(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.HP, g.MaxHP = 80, 80
	m := place(g, kind("ryu2"), Point{r.X + 2, r.Y + 1})
	ms := []*Monster{m}
	fight := fightDeath(g, ms, g.HP, 1)
	if len(affected(g, ms, m, MagicWarp)) != 0 {
		t.Error("warped, it is still in the fight")
	}
	for _, e := range []MagicEffect{MagicSleep, MagicConfuse, MagicSlow, MagicLevel1, MagicHalf} {
		after := affected(g, ms, m, e)
		if c := fightDeath(g, after, g.HP, 1); c >= fight {
			t.Errorf("%s: chance %.3f, not under %.3f", e, c, fight)
		}
		if after[0] == m || m.Asleep != 0 || m.Def.ID != "ryu2" {
			t.Errorf("%s changed the monster itself", e)
		}
	}
	// Hasted or enraged, it is worse.
	for _, e := range []MagicEffect{MagicHaste, MagicRage} {
		if c := fightDeath(g, affected(g, ms, m, e), g.HP, 1); c <= fight {
			t.Errorf("%s: chance %.3f, not above %.3f", e, c, fight)
		}
	}
	if after := affected(g, ms, m, MagicInvisible); after[0] != m {
		t.Error("invisible changes the fight")
	}
	// Asleep by a grass, the player is hit all the while.
	if c := drinkDeath(g, ms, g.Dungeon.Item("suimin")); c <= fight {
		t.Errorf("asleep: chance %.3f, not above %.3f", c, fight)
	}
	// Slowed by the wave, the fight is reckoned as the wave was
	// (foeAttacks: it was reckoned as fast as before).
	slowed := fightDeath(g, affected(g, ms, m, MagicSlow), g.HP, 1)
	m.Slowed = slowTurns
	if c := fightDeath(g, ms, g.HP, 1); c != slowed || c >= fight {
		t.Errorf("slowed: chance %.3f, want %.3f (under %.3f)", c, slowed, fight)
	}
	m.Slowed = 0
}

// TestBotReckonsHelp: what the bots reckon of the items that help with
// two enemies next to the player and HP short of its max (2026-12-02): bound by
// 金縛り and 救い (healed too), a level up; and of the states that keep
// enemies from harm (かなしばり till hit, 同士討ち, 無敵 of the player).
func TestBotReckonsHelp(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.HP, g.MaxHP = 70, 80
	ms := []*Monster{
		place(g, kind("ryu1"), Point{r.X + 2, r.Y + 1}),
		place(g, kind("ryu1"), Point{r.X + 1, r.Y + 2}),
	}
	none := fightDeath(g, ms, g.HP, 1)
	if none < 0.05 {
		t.Fatalf("death %.3f: no danger to answer", none)
	}
	for id, f := range map[string]func(*ItemDef) float64{
		"kanashibari": func(d *ItemDef) float64 { return readDeath(g, ms, d) },
		"komatta":     func(d *ItemDef) float64 { return readDeath(g, ms, d) },
		"zowazowa":    func(d *ItemDef) float64 { return readDeath(g, ms, d) },
		"powerup":     func(d *ItemDef) float64 { return readDeath(g, ms, d) },
		"mutekisou":   func(d *ItemDef) float64 { return drinkDeath(g, ms, d) },
		"shiawasesou": func(d *ItemDef) float64 { return drinkDeath(g, ms, d) },
	} {
		if got := f(g.Dungeon.Item(id)); got >= none {
			t.Errorf("%s: death %.3f, not below %.3f", id, got, none)
		}
	}
	if g.Unhurt != 0 || g.PowerUp != 0 || ms[0].Bound != 0 || ms[0].Zowa != 0 {
		t.Error("the reckoning changed the game")
	}
}

// TestBotSanctuary: in danger, the bot puts down a scroll of 聖域 it knows
// (not where it does not stay); on it, no enemy is a danger: it hits one
// next to it, else waits, up to sanctuaryWait turns.
func TestBotSanctuary(t *testing.T) {
	setup := func() (*Game, *Bot, *Item, []*Monster) {
		g, r := roomGame(t, 8, 3)
		g.Player = Point{r.X + 1, r.Y + 1}
		g.HP, g.MaxHP = 30, 80
		ms := []*Monster{
			place(g, kind("ryu2"), Point{r.X + 2, r.Y + 1}),
			place(g, kind("ryu2"), Point{r.X + 1, r.Y + 2}),
		}
		return g, NewBot(BotCareful, 1), carry(g, "seiiki", 0), ms
	}

	g, b, s, ms := setup()
	if fightDeath(g, ms, g.HP, 1) < 0.5 {
		t.Fatal("no danger")
	}
	if a, _ := b.danger(g); a != "inventory" || len(b.plan) != 2 || b.plan[0].item != s || b.plan[1].label != commandDrop {
		t.Fatalf("got %s, plan %+v", a, b.plan)
	}

	// Not where it would not stay.
	g, b, s, _ = setup()
	g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("yakusou"), Pos: g.Player})
	b.danger(g)
	if len(b.plan) == 2 && b.plan[0].item == s && b.plan[1].label == commandDrop {
		t.Error("put down on an item")
	}

	// Nor out of a pot, which has no such command.
	g, b, s, _ = setup()
	g.Sealed = true
	pot := carry(g, "hozon", 0)
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == s })
	pot.Contents = []*Item{s}
	b.danger(g)
	if slices.ContainsFunc(b.plan, func(st botStep) bool { return st.item == s }) && b.plan[len(b.plan)-1].label == commandDrop {
		t.Errorf("put down from a pot: %+v", b.plan)
	}

	// On it.
	g, b, s, ms = setup()
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == s })
	s.Pos, s.Stuck = g.Player, true
	g.Items = append(g.Items, s)
	if d := fightDeath(g, ms, g.HP, 1); d != 0 {
		t.Errorf("death %.3f on it", d)
	}
	if a, _ := b.holdSanctuary(g); a != "turn" && a != "attack" {
		t.Errorf("got %s, want to hit one next to it", a)
	}
	for _, m := range ms {
		m.Pos = m.Pos.Add(Point{4, 0})
	}
	for i := range sanctuaryWait {
		if a, _ := b.holdSanctuary(g); a != "wait" {
			t.Fatalf("turn %d: got %s, want to wait", i, a)
		}
	}
	if a, _ := b.holdSanctuary(g); a != "" {
		t.Errorf("got %s after %d turns", a, sanctuaryWait)
	}
}

// TestAffectedCounted: the staff of かなしばり, the blinding and 毒草 at an
// enemy lower the chance of dying (Shougo 2026-12-07: the bots did not
// count them).
func TestAffectedCounted(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Player = Point{r.X + 4, r.Y + 2}
	m := place(g, kind("oni1"), Point{r.X + 5, r.Y + 2})
	m2 := place(g, kind("oni1"), Point{r.X + 3, r.Y + 2})
	ms := []*Monster{m, m2}
	g.MaxHP = 200
	var base float64
	for g.HP = 5; g.HP < 200; g.HP++ {
		if base = fightDeath(g, ms, g.HP, 1); base < 0.6 {
			break
		}
	}
	for _, e := range []MagicEffect{MagicBind, MagicBlind, MagicPoison} {
		if c := fightDeath(g, affected(g, ms, m, e), g.HP, 1); c >= base {
			t.Errorf("%s: %v, %v without", e, c, base)
		}
	}
}

// TestHasteCounted: hasted, the player kills its enemies sooner: drinking
// 韋駄天草 lowers the chance of dying (Shougo 2026-12-07).
func TestHasteCounted(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Player = Point{r.X + 4, r.Y + 2}
	ms := []*Monster{place(g, kind("oni1"), Point{r.X + 5, r.Y + 2}), place(g, kind("oni1"), Point{r.X + 3, r.Y + 2})}
	g.MaxHP = 200
	var base float64
	for g.HP = 5; g.HP < 200; g.HP++ {
		if base = fightDeath(g, ms, g.HP, 1); base < 0.6 {
			break
		}
	}
	if c := drinkDeath(g, ms, g.Dungeon.Item("subayasa")); c >= base {
		t.Errorf("韋駄天草: %v, %v without", c, base)
	}
	if g.Hasted != 0 {
		t.Errorf("hasted %d after", g.Hasted)
	}
}

// TestSlowCounted: slowed, the player kills its enemies later: its chance
// of dying is higher (Shougo 2026-12-07).
func TestSlowCounted(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Player = Point{r.X + 4, r.Y + 2}
	ms := []*Monster{place(g, kind("oni1"), Point{r.X + 5, r.Y + 2}), place(g, kind("oni1"), Point{r.X + 3, r.Y + 2})}
	g.MaxHP = 200
	var base float64
	for g.HP = 5; g.HP < 200; g.HP++ {
		if base = fightDeath(g, ms, g.HP, 1); base < 0.6 {
			break
		}
	}
	g.Slowed = slowTurns
	if c := fightDeath(g, ms, g.HP, 1); c <= base {
		t.Errorf("slowed: %v, %v not", c, base)
	}
}

// TestDrainHeals: the staff of 吸収 heals the player by what it drains:
// the bots count it (Shougo 2026-12-07).
func TestDrainHeals(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Player = Point{r.X + 4, r.Y + 2}
	m := place(g, kind("oni1"), Point{r.X + 5, r.Y + 2})
	m.HP, m.MaxHP = 999, 999
	ms := []*Monster{m, place(g, kind("oni1"), Point{r.X + 3, r.Y + 2})}
	g.MaxHP = 300
	for g.HP = 5; g.HP < 300 && fightDeath(g, affected(g, ms, m, MagicDrain), g.HP, 1) >= 0.6; g.HP++ {
	}
	hurt := fightDeath(g, affected(g, ms, m, MagicDrain), g.HP, 1)
	if c := waveDeath(g, ms, m, g.Dungeon.Item("kyuushuuzue")); c >= hurt {
		t.Errorf("吸収: %v, %v without the HP taken", c, hurt)
	}
}
