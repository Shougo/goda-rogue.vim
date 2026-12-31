package rogue

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// reread is the scene of g written as a state file and read by another
// game, which writes the same.
func reread(t *testing.T, g *Game) *Game {
	t.Helper()
	text := g.DumpState()
	h := NewGame(g.Dungeon, "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if again := h.DumpState(); strings.SplitN(again, "\n", 2)[1] != strings.SplitN(text, "\n", 2)[1] {
		t.Errorf("dumped again:\n%s\nfirst:\n%s", again, text)
	}
	return h
}

// sameFields checks that a, read back as b, has each field set and the
// same, but the ones left out: a field added later has to be written in
// the state files (statemarks.go), or named there with why it is not.
func sameFields(t *testing.T, a, b any, leftOut map[string]string) {
	t.Helper()
	va, vb := reflect.ValueOf(a).Elem(), reflect.ValueOf(b).Elem()
	for i := range va.NumField() {
		name := va.Type().Field(i).Name
		if _, ok := leftOut[name]; ok {
			continue
		}
		x, y := va.Field(i), vb.Field(i)
		switch {
		case x.IsZero():
			t.Errorf("%s.%s: not set by the test", va.Type().Name(), name)
		case y.IsZero():
			t.Errorf("%s.%s: lost", va.Type().Name(), name)
		case x.Comparable() && x.Kind() != reflect.Pointer && !x.Equal(y):
			t.Errorf("%s.%s: %v read back as %v", va.Type().Name(), name, x, y)
		}
	}
}

// TestStateMonsterMarks: a state file keeps all of a monster: what happened
// to it once does not happen again in the scene read back.
func TestStateMonsterMarks(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.DebugMode = true
	g.Player = Point{r.X, r.Y}
	holder := place(g, kind("oni1"), Point{r.X + 4, r.Y + 1})
	potion := func() *Item {
		it, err := g.stateItem([]string{"yakusou"}, Point{})
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	on := floorCount{g.Depth, 2}
	m.Over, m.Deep, m.Ally, m.Order, m.HP, m.MaxHP, m.Attack, m.Defense, m.Speed = 2, 30, true, OrderWait, 7, 99, 77, 33, SpeedDouble
	m.Name = overName(m.Def, m.Over)
	m.Early = true
	m.Dozing, m.Spawned, m.Called, m.House, m.Hunter, m.tracking, m.Enraged = true, true, true, true, true, true, true
	m.Keeper, m.Angry, m.home, m.door = true, true, Point{r.X + 5, r.Y + 2}, Point{r.X + 6, r.Y + 2}
	m.Revived, m.Fused, m.Prayed, m.prayedOn, m.prayers, m.copied, m.summons = true, true, true, g.Depth, 3, stats{12, 5}, 4
	m.unhurts, m.levelUps, m.unseens, m.trapsSet, m.steals = on, on, on, on, on
	m.posing, m.splitOff, m.robbed, m.stripped, m.hexed, m.rusted, m.lost, m.muted = true, true, true, true, true, true, 6, 8
	m.snared, m.Asleep = true, 2
	m.tripped, m.regen, m.breathWait, m.Gained, m.Level, m.target, m.hasTarget, m.Set = true, 5, 2, 250, 4, Point{r.X + 1, r.Y + 3}, true, 2
	m.loot, m.waits, m.Fled, m.stolen, m.belly, m.swallowed = potion(), true, true, []*Item{potion()}, []*Item{potion()}, 2
	m.risen, m.poisoned, m.holder, m.heldFor = 3, 4, holder, 5
	m.Confused = 3
	h := reread(t, g)
	hm := h.MonsterAt(m.Pos)
	sameFields(t, m, hm, map[string]string{
		"struckOn": "a turn of the run, for a message",
	})
	if hm.holder != h.MonsterAt(holder.Pos) {
		t.Error("held by another monster")
	}

	// A holder gone lets go.
	g.Monsters = []*Monster{m}
	if hm := reread(t, g).MonsterAt(m.Pos); hm.heldFor != 0 || hm.holder != nil {
		t.Errorf("held by a monster gone: %d", hm.heldFor)
	}
}

// TestStateItemMarks: a state file keeps all of an item, and what the
// player does not know of its curse.
func TestStateItemMarks(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.DebugMode = true
	g.Player = Point{r.X, r.Y}
	in, err := g.stateItem([]string{"yakusou", "祝福", "判明"}, Point{})
	if err != nil {
		t.Fatal(err)
	}
	it, err := g.stateItem([]string{"katana"}, Point{r.X + 2, r.Y + 1})
	if err != nil {
		t.Fatal(err)
	}
	it.Amount, it.Upgrade, it.Sure, it.Equipped, it.Cracks, it.Charges, it.Waved, it.Count = 9, 3, 2, true, 1, 4, 2, 6
	it.ForSale, it.Seals, it.MoreSlots, it.Relic, it.RelicBonus, it.Contents = true, []string{"会"}, 2, RelicGold, 5, []*Item{in}
	it.Blessed, it.Stuck, it.CurseTold, it.used, it.paired = true, true, true, true, true
	it.Mimic, it.Unmasked, it.spawned, it.early = kind("oni1"), true, true, true
	it.Glyph = it.Mimic.Glyph
	g.Items = []*Item{it}
	h := reread(t, g)
	sameFields(t, it, h.Items[0], map[string]string{
		"guess":  "what a bot reckons",
		"Known":  "not with Sure",
		"Cursed": "not with Blessed",
	})
	if c := h.Items[0].Contents[0]; !c.Blessed || !c.CurseTold {
		t.Errorf("in it: %+v", c)
	}

	cursed, err := g.stateItem([]string{"katana", "呪い", "未判明"}, it.Pos)
	if err != nil {
		t.Fatal(err)
	}
	g.Items = []*Item{cursed}
	if c := reread(t, g).Items[0]; !c.Cursed || c.CurseTold {
		t.Errorf("a curse not known: %+v", c)
	}
}

// TestStatePlayerMarks: a state file keeps what holds the player, the
// incense, the winds and turns of the floor, the footprints.
func TestStatePlayerMarks(t *testing.T) {
	g, r := roomGame(t, 8, 5)
	g.DebugMode = true
	g.Player = Point{r.X + 1, r.Y}
	m := place(g, kind("oni1"), Point{r.X + 2, r.Y + 1})
	g.Stuck, g.heldBy = 4, m
	g.Clear, g.slept, g.hasteSkip, g.hunger, g.regen = true, true, true, 40, 300
	g.Incense, g.IncenseTurns, g.FloorTurns, g.Wind = EffectIncenseEcho, 12, 900, 1
	g.footprints = []Point{{r.X, r.Y + 1}, {r.X, r.Y}, g.Player}
	h := reread(t, g)
	if h.Stuck != 4 || h.heldBy != h.MonsterAt(m.Pos) || !h.Clear || !h.slept || !h.hasteSkip || h.hunger != 40 || h.regen != 300 ||
		!h.scented(EffectIncenseEcho) || h.IncenseTurns != 12 || h.FloorTurns != 900 || h.Wind != 1 || !reflect.DeepEqual(h.footprints, g.footprints) {
		t.Errorf("read back: %v", h.playerStates())
	}
	d := *g.Dungeon
	d.Houses = []HouseDef{{ID: "dragons", Name: "竜の巣"}}
	g.Dungeon = &d
	g.House, g.houseFound, g.houseKind = 0, true, &g.Dungeon.Houses[0]
	g.Shop = &Shop{Def: g.Dungeon.Shops[0], Area: Room{X: r.X, Y: r.Y, W: 3, H: 3}}
	if h := reread(t, g); h.houseKind != g.houseKind || h.Shop == nil {
		t.Errorf("the house %+v, the shop %+v", h.houseKind, h.Shop)
	}
	g.House, g.Shop = -1, nil
	if g.loadState(strings.ReplaceAll(g.DumpState(), "経過\t", fmt.Sprintf("モンスターハウス\t%d,%d 種類=none\n経過\t", r.X, r.Y))) == nil {
		t.Error("a house of no kind read")
	}
	// A pillar the scroll of 大部屋 made floor is no pillar.
	p := Point{r.X + 4, r.Y + 3}
	g.Level.hide(p, HiddenPillar)
	g.Level.Hidden[p].Monster = kind("oni1")
	if h := reread(t, g); h.Level.At(p) != TileRoom {
		t.Error("a pillar gone is back")
	}
	delete(g.Level.Hidden, p)
	// Charges alone known (a staff waved out) do not tell the kind.
	staff, err := g.stateItem([]string{"nakama", "回数=0"}, Point{})
	if err != nil {
		t.Fatal(err)
	}
	staff.Known = true
	delete(g.identified, "nakama")
	g.Inventory = append(g.Inventory, staff)
	if reread(t, g).identified["nakama"] {
		t.Error("a kind not known is")
	}
	// In a snare; held by a monster gone, not even that.
	if g.heldBy = nil; reread(t, g).Stuck != 4 {
		t.Error("out of the snare")
	}
	if g.heldBy = kindMonster("oni1"); reread(t, g).Stuck != 0 {
		t.Error("held by a monster gone")
	}
}

// kindMonster is a monster of the kind id, on no floor.
func kindMonster(id string) *Monster { return newMonster(kind(id)) }

// TestStateMarkErrors: a wrong mark is told.
func TestStateMarkErrors(t *testing.T) {
	g := NewGame(cave(), "state")
	g.DebugMode = true
	for _, text := range []string{"敵\t1,1 oni1 命令=走れ", "敵\t1,1 oni1 目的=x", "敵\t1,1 oni1 召喚=-1", "敵\t1,1 oni1 後から=1", "敵\t1,1 oni1 捕まり=2 捕まえ手=0,0",
		"道具\t1,1 yakusou 見破り", "経過\t3", "足跡\t1", "状態\t山彦の香"} {
		if err := g.Do("debug", []string{"state", text}); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

// TestStateOfRuns: the scenes of runs of a bot in each dungeon are the same
// written, read, and written again.
func TestStateOfRuns(t *testing.T) {
	// (The order of the items carried is of no matter, nor whether one is
	// known where all are, as an arrow shot is not; the room of the monster
	// house is one of those around its floor, once the scroll of 大部屋 joined
	// them.)
	scene := func(g *Game) []string {
		lines := strings.Split(g.DumpState(), "\n")[1:]
		for i, l := range lines {
			key, rest, _ := strings.Cut(l, "\t")
			if g.Dungeon.Rules.AllKnown {
				lines[i] = strings.ReplaceAll(strings.ReplaceAll(l, " 識別", ""), "/識別", "")
			}
			if key == "モンスターハウス" {
				lines[i] = key + strings.Join(strings.Fields(rest)[1:], " ")
			}
		}
		slices.Sort(lines[:len(lines)-MapHeight-1])
		return lines
	}
	for _, id := range BuiltinDungeons() {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			d, err := LoadBuiltin(id)
			if err != nil {
				t.Fatal(err)
			}
			b, g := NewBot(BotReckless, 1), NewGame(d, "scenes")
			g.DebugMode, g.Invincible = true, true
			for n := 1; n <= 2000 && g.Over == ""; n++ {
				action, args := b.Next(g)
				if err := g.Do(action, args); err != nil {
					t.Fatal(err)
				}
				if n%20 != 0 || g.Over != "" {
					continue
				}
				h := NewGame(d, "other")
				if err := h.loadState(g.DumpState()); err != nil {
					t.Fatalf("%dF, turn %d: %v", g.Depth, g.Turn, err)
				}
				want, got := scene(g), scene(h)
				for i, l := range want {
					if i >= len(got) || got[i] != l {
						t.Fatalf("%dF, turn %d: read back\n%s\nwritten\n%s", g.Depth, g.Turn, got[min(i, len(got)-1)], l)
					}
				}
			}
		})
	}
}
