package rogue

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestDeepen: from 深さ補正開始, the monsters born on a floor get the
// correction of its band, by steps; the floor where it grows says so; a
// rank-up there is corrected too; allies and shopkeepers are not.
func TestDeepen(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.DeepFrom, r.DeepRate, r.DeepEvery = 10, 10, 5 })
	d := g.Dungeon
	for _, c := range []struct{ depth, share int }{{9, 0}, {10, 10}, {14, 10}, {15, 20}, {24, 30}} {
		if s := d.deepShare(c.depth); s != c.share {
			t.Errorf("%dF: %d%%, want %d%%", c.depth, s, c.share)
		}
	}
	g.Depth = 15
	def := kind("kuma1")
	m := g.deepen(place(g, def, Point{r.X + 3, r.Y}))
	if m.MaxHP != def.HP*120/100 && m.MaxHP != (def.HP*120+50)/100 || m.HP != m.MaxHP || m.Deep != 20 {
		t.Errorf("max HP %d of %d, HP %d, deep %d", m.MaxHP, def.HP, m.HP, m.Deep)
	}
	if m.Attack != g.deeper(def.Attack) {
		t.Errorf("attack %d of %d", m.Attack, def.Attack)
	}
	g.sights, g.Message = []sight{{pos: m.Pos, monster: m}}, ""
	g.lookAt(0)
	if !strings.Contains(g.Message, "深さ補正 HP・攻撃 +20%") {
		t.Errorf("look: %q", g.Message)
	}
	g.rankUp(m)
	if next := m.Def; m.MaxHP != g.deeper(next.HP) || m.Deep != 20 {
		t.Errorf("ranked up: %d of %d", m.MaxHP, next.HP)
	}
	a := place(g, def, Point{r.X + 4, r.Y})
	a.Ally = true
	if g.deepen(a); a.MaxHP != def.HP {
		t.Error("an ally corrected")
	}
	g.Depth = 14
	g.Message = ""
	g.descend()
	if !strings.Contains(g.Message, "+20%") {
		t.Errorf("not told: %q", g.Message)
	}
}

// TestExtraRules: extra_rules.txt overrides keys of rules.txt; without
// it, there is no correction by depth.
func TestExtraRules(t *testing.T) {
	m := copyFS(t)
	// (The cave has one of its own.)
	delete(m, "extra_rules.txt")
	d, err := LoadDungeon(m, "x")
	if err != nil {
		t.Fatal(err)
	}
	if d.deepShare(99) != 0 {
		t.Errorf("corrected without the keys: %d", d.deepShare(99))
	}
	m["extra_rules.txt"] = &fstest.MapFile{Data: []byte("深さ補正開始\t20\n深さ補正\t5\n最大HP\t30\n")}
	d, err = LoadDungeon(m, "x")
	if err != nil {
		t.Fatal(err)
	}
	if r := d.Rules; r.PlayerHP != 30 || r.DeepFrom != 20 || r.DeepRate != 5 || r.DeepEvery != 1 || d.deepShare(21) != 10 {
		t.Errorf("rules %+v", r)
	}
	m["extra_rules.txt"].Data = []byte("速さ\t3\n")
	if _, err := LoadDungeon(m, "x"); err == nil || !strings.Contains(err.Error(), "速さ") {
		t.Errorf("unknown key: %v", err)
	}
	m["extra_rules.txt"].Data = []byte("深さ補正\t5\n深さ補正の対象\t防御\n")
	if _, err := LoadDungeon(m, "x"); err == nil || !strings.Contains(err.Error(), "深さ補正の対象") {
		t.Errorf("bad target: %v", err)
	}
}

// TestDeepenAttackOnly: with 深さ補正の対象 攻撃, only the attack grows;
// the floor and a look say so.
func TestDeepenAttackOnly(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) {
		r.DeepFrom, r.DeepRate, r.DeepEvery, r.DeepAttackOnly = 10, 10, 5, true
	})
	g.Depth = 15
	def := kind("kuma1")
	m := g.deepen(place(g, def, Point{r.X + 3, r.Y}))
	if m.MaxHP != def.HP || m.Attack != g.deeper(def.Attack) || m.Attack == def.Attack {
		t.Errorf("max HP %d of %d, attack %d of %d", m.MaxHP, def.HP, m.Attack, def.Attack)
	}
	g.sights, g.Message = []sight{{pos: m.Pos, monster: m}}, ""
	g.lookAt(0)
	if !strings.Contains(g.Message, "深さ補正 攻撃 +20%") {
		t.Errorf("look: %q", g.Message)
	}
	g.Depth, g.Message = 19, ""
	g.descend()
	if !strings.Contains(g.Message, "攻撃 +30%") {
		t.Errorf("not told: %q", g.Message)
	}
}
