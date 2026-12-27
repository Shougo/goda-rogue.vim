package rogue

import (
	"slices"
	"testing"
)

// TestTripBolt: the bolt of 転び makes an enemy lose its next action and
// drop what it carries once (a thief of money its money); one of
// synthesis, an ally too, drops what it merged and stays; the player
// drops an item not worn.
func TestTripBolt(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	e := place(g, kind("touzoku1"), Point{r.X + 3, r.Y})
	g.magicOn(e, MagicTrip, Point{1, 0}, nil)
	if !e.tripped || !e.robbed || len(g.Items) != 1 || g.Items[0].Def.Category != CategoryMoney {
		t.Fatalf("tripped %v robbed %v, items %d: want its money dropped", e.tripped, e.robbed, len(g.Items))
	}
	at := e.Pos
	if acted, _ := g.actState(e); !acted || e.Pos != at || e.tripped {
		t.Errorf("the tripped one: acted %v, at %v (was %v), still tripped %v", acted, e.Pos, at, e.tripped)
	}
	g.magicOn(e, MagicTrip, Point{1, 0}, nil)
	if len(g.Items) != 1 {
		t.Errorf("dropped again: %d items", len(g.Items))
	}

	a := place(g, kind("gou1"), Point{r.X + 5, r.Y + 2})
	a.Ally = true
	it := g.newItemOf(g.rng, g.Dungeon.Item("bokutou"), a.Pos)
	a.belly = []*Item{it}
	g.magicOn(a, MagicTrip, Point{1, 0}, nil)
	if !slices.Contains(g.Items, it) || len(a.belly) != 0 || !slices.Contains(g.Monsters, a) {
		t.Errorf("the ally of synthesis: merged dropped %v, belly %d, on the floor %v", slices.Contains(g.Items, it), len(a.belly), slices.Contains(g.Monsters, a))
	}

	worn := g.newItemOf(g.rng, g.Dungeon.Item("bokutou"), g.Player)
	worn.Equipped = true
	loose := g.newItemOf(g.rng, g.Dungeon.Item("yakusou"), g.Player)
	g.Inventory = []*Item{worn, loose}
	g.magicOnPlayer(MagicTrip, Point{1, 0}, nil)
	if len(g.Inventory) != 1 || g.Inventory[0] != worn || !slices.Contains(g.Items, loose) {
		t.Errorf("the player tripped: inventory %d, the loose item on the floor %v", len(g.Inventory), slices.Contains(g.Items, loose))
	}
}

// TestTripStaffEverywhere: the staff of 転び is an item of every dungeon.
func TestTripStaffEverywhere(t *testing.T) {
	for _, id := range []string{"cave", "far", "forget", "gogo", "gogofar", "gogofar5", "udewa", "wana", "nakama", "kurayami", "shura"} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		if def := d.Item("korobizue"); def == nil || def.Effect != Effect(MagicTrip) {
			t.Errorf("%s: no staff of 転び", id)
		}
	}
}

// TestBotTrips: the bot waves a staff of 転び it knows at an enemy on its
// line for its drop (keeping a charge, not pressed), and at a monster of
// synthesis it fed, full, to empty it.
func TestBotTrips(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	b := NewBot(BotCareful, 1)
	g.Player = Point{r.X + 1, r.Y + 1}
	g.Facing = directionName(Point{1, 0})
	e := place(g, kind("nezumi1"), Point{r.X + 4, r.Y + 1})
	staff := carry(g, "korobizue", 0)
	staff.Known, staff.Charges = true, 3
	if act, _ := b.tripForDrop(g); act != "inventory" || b.plan[0].item != staff {
		t.Fatalf("tripForDrop: %s %+v, want the staff waved", act, b.plan)
	}
	b.plan = nil
	e.robbed = true
	if act, _ := b.tripForDrop(g); act != "" {
		t.Errorf("at one robbed: %s", act)
	}
	e.robbed = false
	staff.Charges = 1
	if act, _ := b.tripForDrop(g); act != "" {
		t.Errorf("with the last charge: %s", act)
	}

	// A monster of synthesis fed, full, as an ally.
	g.Monsters = nil
	a := place(g, kind("gou1"), Point{r.X + 4, r.Y + 1})
	a.Ally = true
	a.belly = []*Item{g.newItemOf(g.rng, g.Dungeon.Item("bokutou"), a.Pos)}
	sa, _ := a.ability(AbilitySynthesis)
	a.swallowed = sa.Values[0]
	b.feeding = map[*Monster]*Item{a: a.belly[0]}
	if act, _ := b.tripSynth(g); act != "inventory" || b.plan[0].item != staff {
		t.Fatalf("tripSynth: %s %+v, want the staff waved", act, b.plan)
	}
}
