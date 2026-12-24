package rogue

import (
	"slices"
	"testing"
)

// TestReviveBolt: the bolt of 復活 makes a monster get up once where it
// falls, with full HP, one of synthesis dropping what it merged; the
// player too; an ally that comes along to the next floor loses it.
func TestReviveBolt(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	a := place(g, kind("gou1"), Point{r.X + 3, r.Y})
	a.Ally = true
	it := g.newItemOf(g.rng, g.Dungeon.Item("bokutou"), a.Pos)
	a.belly = []*Item{it}
	g.magicOn(a, MagicRevive, Point{1, 0}, nil)
	if !a.Revival {
		t.Fatal("no revival after the bolt")
	}
	a.HP = 0
	g.kill(a, nil, false, false)
	if !slices.Contains(g.Monsters, a) || a.HP != a.MaxHP || a.Revival {
		t.Fatalf("after falling: on the floor %v, HP %d/%d, revival %v", slices.Contains(g.Monsters, a), a.HP, a.MaxHP, a.Revival)
	}
	if !slices.Contains(g.Items, it) || len(a.belly) != 0 {
		t.Errorf("what it merged did not drop: items %d, belly %d", len(g.Items), len(a.belly))
	}
	a.HP = 0
	g.kill(a, nil, false, false)
	if slices.Contains(g.Monsters, a) {
		t.Error("it got up twice")
	}

	// The player.
	g.magicOnPlayer(MagicRevive, Point{1, 0}, nil)
	g.HP = 0
	if !g.revived() || g.HP != g.MaxHP || g.Revival {
		t.Errorf("the player: HP %d/%d, revival %v", g.HP, g.MaxHP, g.Revival)
	}

	// Along to the next floor: gone.
	b := newMonster(kind("oni1"))
	b.Ally, b.Revival = true, true
	g.bringAllies([]*Monster{b})
	if b.Revival {
		t.Error("an ally kept its revival on the next floor")
	}
}

// TestReviveStaffInNakama: the staff of 復活 is an item of 仲間の洞窟 only,
// in the tables of its courses.
func TestReviveStaffInNakama(t *testing.T) {
	d, err := LoadBuiltin("nakama")
	if err != nil {
		t.Fatal(err)
	}
	if def := d.Item("fukkatsuzue"); def == nil || def.Effect != Effect(MagicRevive) {
		t.Fatalf("仲間の洞窟's staff of 復活: %+v", def)
	}
	if cave().Item("fukkatsuzue") != nil {
		t.Error("the cave has the staff of 復活")
	}
}
