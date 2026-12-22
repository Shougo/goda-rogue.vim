package rogue

import (
	"slices"
	"testing"
)

// TestBotSynthesis: a bot with a pot of synthesis it knows puts the
// weapon it has equipped in, then another worth merging, breaks the pot
// on a wall, and equips the weapon merged.
func TestBotSynthesis(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	b := NewBot(BotCareful, 1)
	g.HP, g.MaxHP = 50, 50
	katana := carry(g, "katana", 0)
	katana.Equipped, katana.Known = true, true
	carry(g, "kaishin", 0)
	p := pot(g, "gousei", 3)
	g.identified[p.Def.ID] = true
	var rules []string
	for range 40 {
		action, args := b.Next(g)
		if g.Prompt == nil {
			rules = append(rules, b.rule)
		}
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		if katana.Equipped && slices.Contains(katana.Seals, "会") && slices.Contains(g.Inventory, katana) {
			return
		}
	}
	t.Errorf("katana %+v, seals %v, carried %v; rules %q", katana.Equipped, katana.Seals, slices.Contains(g.Inventory, katana), rules)
}

// TestBotFetchesMerged: a bot with no wall next to it throws the pot far;
// on its way to the stairs (hungry), it fetches the weapon merged first.
func TestBotFetchesMerged(t *testing.T) {
	g, r := roomGame(t, 6, 4)
	b := NewBot(BotCareful, 1)
	g.HP, g.MaxHP = 50, 50
	g.Player, g.Facing = Point{r.X + 1, r.Y + 1}, "right"
	g.Stairs = Point{r.X, r.Y + r.H - 1}
	b.leaving.depth, b.leaving.until = g.Depth, g.Turn+100
	katana := carry(g, "katana", 0)
	katana.Equipped, katana.Known = true, true
	carry(g, "kaishin", 0)
	p := pot(g, "gousei", 2)
	g.identified[p.Def.ID] = true
	far := 0
	var rules []string
	for range 40 {
		action, args := b.Next(g)
		if g.Prompt == nil {
			rules = append(rules, b.rule)
		}
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(g.Items, katana) {
			far = max(far, chebyshev(g.Player, katana.Pos))
		}
		if far > 0 && katana.Equipped && slices.Contains(g.Inventory, katana) {
			if far < 2 {
				t.Errorf("fell %d away", far)
			}
			return
		}
		if g.Over != "" || g.Depth > 1 {
			break
		}
	}
	t.Errorf("fell %d away, not fetched; depth %d, rules %q", far, g.Depth, rules)
}

// TestBotFeedsSynth: a bot that sees a monster of synthesis on its line,
// the seals of the weapon it wears full, with materials of a category
// (two at least), throws the best of them first (the base, a weapon to
// switch to later), then the other, and reckons what it brought to the
// base (guess); not the weapon it wears. With a slot free on the weapon
// worn, spare materials alone are no merge.
func TestBotFeedsSynth(t *testing.T) {
	g, m := synthGame(t, "gou2")
	m.Asleep = 0
	g.HP, g.MaxHP = 100, 100
	worn := carry(g, "katana", 0)
	worn.Equipped, worn.Known = true, true
	weak := carry(g, "bokutou", 0)
	strong := carry(g, "tetsuken", 0)
	// (Picked up: their upgrade values not known.)
	weak.Known, strong.Known = false, false
	b := NewBot(BotCareful, 1)
	if action, _ := b.feedSynth(g); action != "" {
		t.Fatalf("a slot free: %s %+v", action, b.plan)
	}
	worn.Seals = []string{"会", "会", "会", "会"}
	for range 20 {
		if len(m.belly) > 0 && m.swallowed >= 2 {
			break
		}
		action, args := b.Next(g)
		if err := g.Do(action, args); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.belly) == 0 || m.belly[0] != strong {
		t.Fatalf("belly %v", m.belly)
	}
	if slices.Contains(g.Inventory, weak) || !worn.Equipped || !slices.Contains(g.Inventory, worn) {
		t.Errorf("weak carried %v, worn %v", slices.Contains(g.Inventory, weak), worn.Equipped)
	}
	if strong.guess < meanUpgrade {
		t.Errorf("guess %v", strong.guess)
	}
}

// TestKeptMaterials: weaker weapons are kept as materials, the
// materialsKept best; one known +0 with no seals is not.
func TestKeptMaterials(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	worn := carry(g, "katana", 3)
	worn.Equipped, worn.Known = true, true
	a := carry(g, "bokutou", 0)
	a.Known = false
	plain := carry(g, "bokutou", 0)
	if useless(g, a) || !useless(g, plain) {
		t.Errorf("unknown kept %v, +0 known kept %v", !useless(g, a), !useless(g, plain))
	}
	b2 := carry(g, "bokutou", 2)
	b2.Known = true
	b3 := carry(g, "bokutou", 1)
	b3.Known = true
	if !useless(g, a) || useless(g, b2) || useless(g, b3) {
		t.Errorf("the two best: a %v, +2 %v, +1 %v", !useless(g, a), !useless(g, b2), !useless(g, b3))
	}
}

// TestUpgradeGear: with GearAt, the weapon and the shield worn get the
// upgrade of the floor if theirs is lower (and are known then); one
// higher is left, as is the gear carried.
func TestUpgradeGear(t *testing.T) {
	g, _ := roomGame(t, 6, 4)
	b := NewBot(BotCareful, 1)
	b.GearAt = func(depth int) int { return 3 }
	katana := carry(g, "katana", 0)
	katana.Equipped, katana.Upgrade, katana.Known = true, -1, false
	spare := carry(g, "kaishin", 0)
	b.upgradeGear(g)
	if katana.Upgrade != 3 || !katana.Known || spare.Upgrade != 0 {
		t.Errorf("worn %+d (known %v), carried %+d", katana.Upgrade, katana.Known, spare.Upgrade)
	}
	katana.Upgrade = 5
	b.upgradeGear(g)
	if katana.Upgrade != 5 {
		t.Errorf("worn %+d, want +5", katana.Upgrade)
	}
}

// TestSynthWorn: the bots feed a monster of synthesis the weapon they
// wear too, as the player of issue #6 did: the strongest first (the base,
// worn here), then another; a sword known to be cursed is no material.
func TestSynthWorn(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	g.Inventory = nil
	worn := carry(g, "katana", 1)
	g.equip(worn)
	other := carry(g, "kaishin", 0)
	cursed := carry(g, "tetsuken", 2)
	cursed.Cursed, cursed.Known = true, true
	if !worn.Equipped {
		t.Fatal("not worn")
	}
	base := synthBase(g, true)
	if base != worn {
		t.Fatalf("base %v, want the sword worn", base)
	}
	if feed := synthFeed(g, base, true); feed != other {
		t.Errorf("fed %v, want %s", feed, g.Name(other))
	}
	// The monster not held: not the gear worn (a sword alone is no
	// merge).
	if base := synthBase(g, false); base != nil {
		t.Errorf("base %s, the monster not held", g.Name(base))
	}
}

// TestSynthHold: the sword worn stronger than the one carried, the bot
// waves a staff of 目つぶし it knows at the monster of synthesis first;
// the monster blind, it throws the sword worn, the base; without the
// staff, nothing with one sword not worn, the better of two.
func TestSynthHold(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Inventory = nil
	worn := carry(g, "katana", 1)
	g.equip(worn)
	carry(g, "kaishin", 0)
	other := carry(g, "tetsuken", 0)
	staff := carry(g, "metsubushizue", 0)
	g.identified[staff.Def.ID] = true
	staff.Charges = 3
	g.Player, g.Facing = Point{r.X, r.Y}, "right"
	m := place(g, kind("gou1"), Point{r.X + 3, r.Y})
	b := NewBot(BotCareful, 0)
	if action, _ := b.feedSynth(g); action != "inventory" || len(b.plan) != 2 || b.plan[0].item != staff || b.plan[1].label != commandWave {
		t.Fatalf("not held: %s %+v", action, b.plan)
	}
	m.Blind = 5
	b.plan = nil
	if action, _ := b.feedSynth(g); action != "inventory" || b.plan[0].item != worn || b.plan[1].label != commandThrow {
		t.Fatalf("held: %s %+v", action, b.plan)
	}

	// No staff, the monster not held: one sword not worn is no merge.
	m.Blind = 0
	g.discard(staff)
	b = NewBot(BotCareful, 0)
	if action, _ := b.feedSynth(g); action != "" {
		t.Errorf("no staff: %s %+v", action, b.plan)
	}
	// Another material not worn: still none, the sword worn with a slot
	// free; its seals full, the best of those (a sword to switch to).
	other.Upgrade = 1
	if action, _ := b.feedSynth(g); action != "" {
		t.Errorf("two not worn, a slot free: %s %+v", action, b.plan)
	}
	worn.Seals = []string{"会", "会", "会", "会"}
	if action, _ := b.feedSynth(g); action != "inventory" || b.plan[0].item != other {
		t.Errorf("two not worn, seals full: %s %+v", action, b.plan)
	}
}

// TestSynthFinish: a monster of synthesis the bot fed, full, next to
// it, is blown away by a staff it knows (then shot by the rule of
// arrows); an ally fed full is shot where it stands; one with room is
// not shot (it would swallow the arrow). A staff of 仲間 holds it too.
func TestSynthFinish(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Inventory = nil
	arrows := carry(g, "kiya", 0)
	arrows.Count = 9
	g.equip(arrows)
	blow := carry(g, "fukitobashi", 0)
	g.identified[blow.Def.ID] = true
	blow.Charges = 3
	g.Player, g.Facing = Point{r.X, r.Y}, "up"
	m := place(g, kind("gou1"), Point{r.X + 1, r.Y})
	b := NewBot(BotCareful, 0)
	b.feeding = map[*Monster]*Item{m: carry(g, "katana", 0)}
	g.discard(b.feeding[m])
	if action, _ := b.finishSynth(g); action != "" {
		t.Errorf("with room: %s", action)
	}
	m.swallowed = 2
	if action, args := b.finishSynth(g); action != "turn" || args[0] != "right" {
		t.Fatalf("full: %s %v", action, args)
	}
	g.Facing = "right"
	if action, _ := b.finishSynth(g); action != "inventory" || b.plan[0].item != blow || b.plan[1].label != commandWave {
		t.Fatalf("full, faced: %s %+v", action, b.plan)
	}
	b.plan = nil
	m.Ally = true
	if action, _ := b.finishSynth(g); action != "shoot" {
		t.Errorf("an ally full: %s", action)
	}

	recruit := carry(g, "nakama", 0)
	g.identified[recruit.Def.ID] = true
	recruit.Charges = 3
	g.discard(blow)
	if staff := holdStaff(g); staff != recruit {
		t.Errorf("holdStaff %v", staff)
	}
}

// TestThrowLineBlocked: a monster between the player and the one it
// throws at takes the throw: no line then (a bot fed a 混ぜ虫 across a
// shop and hit the shopkeeper in between, 2026-12-16).
func TestThrowLineBlocked(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 1})
	if d, ok := throwLine(g, m.Pos); !ok || d != (Point{1, 0}) {
		t.Fatalf("no line to it: %v %v", d, ok)
	}
	place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 1})
	if _, ok := throwLine(g, m.Pos); ok {
		t.Error("a line through another monster")
	}
}
