package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestPoisonArrow: a poisoned arrow shot halves the attack of the enemy it
// hits, once, and 解毒草 gives it back; shot at the player, it takes a point
// of strength but for a ward. It flies in the color of venom.
func TestPoisonArrow(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	def := d.Item("dokunoya")
	g, m := fxGame(t, "kani1", Point{6, 4})
	g.Player, g.Facing = Point{3, 4}, "right"
	g.Dungeon.Rules.PlayerThrowRate = 100
	m.HP, m.MaxHP, m.Attack = 500, 500, 20
	it := &Item{Def: def, Glyph: def.Glyph, Known: true, Equipped: true, Count: 3}
	g.Inventory = []*Item{it}
	g.shoot()
	if m.Attack != 10 || m.HP >= 500 || it.Count != 2 {
		t.Errorf("attack %d, HP %d, %d left", m.Attack, m.HP, it.Count)
	}
	if len(g.stage.frames) == 0 || len(g.stage.frames[0].Highlights[hlFxVenom]) == 0 {
		t.Error("no trace of venom")
	}
	g.shoot()
	if m.Attack != 10 {
		t.Errorf("attack %d after another", m.Attack)
	}
	if !m.cure() || m.Attack != 20 {
		t.Errorf("attack %d cured", m.Attack)
	}

	for _, ward := range []bool{false, true} {
		g, m := fxGame(t, "kani1", Point{6, 4})
		g.HP, g.MaxHP, g.Prevent = 500, 500, ward
		g.Dungeon.Rules.MonsterThrowRate = 100
		had := g.Strength
		g.arrowAtPlayer(arrow{from: m, def: def, attack: 10})
		if lost := had - g.Strength; lost != 1 && !ward || lost != 0 && ward {
			t.Errorf("ward %v: %d of strength lost", ward, lost)
		}
	}

	if info := strings.Join(g.info(it), "\n"); !strings.Contains(info, "攻撃力を半分") {
		t.Errorf("told as:\n%s", info)
	}
	// Found and sold by every dungeon's tables that have arrows.
	if !slices.ContainsFunc(d.Items, func(x *ItemDef) bool { return x == def }) {
		t.Error("not an item of the cave")
	}
}
