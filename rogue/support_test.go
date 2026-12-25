package rogue

import (
	"strings"
	"testing"
)

// TestSupport: a priest heals a hurt monster it sees; a shrine maiden
// ranks one up, not another shrine maiden.
func TestSupport(t *testing.T) {
	g, r := roomGame(t, 10, 4)
	g.Dungeon, _ = LoadBuiltin("far")
	p := place(g, kind("sou1"), Point{r.X + 6, r.Y})
	f := place(g, kind("nezumi1"), Point{r.X + 8, r.Y})
	a, _ := p.ability(AbilityHeal)
	if g.support(p) {
		t.Fatal("healed a monster not hurt")
	}
	f.HP = 1
	for range 100 {
		if g.support(p) {
			break
		}
	}
	if f.HP != min(1+a.Values[1], f.MaxHP) || !strings.Contains(g.Message, "小僧は鼠のHPを") {
		t.Errorf("HP %d, %q", f.HP, g.Message)
	}

	g.Monsters = nil
	m := place(g, kind("miko1"), Point{r.X + 6, r.Y})
	place(g, kind("miko1"), Point{r.X + 7, r.Y + 1})
	f = place(g, kind("nezumi1"), Point{r.X + 8, r.Y})
	for range 100 {
		if g.support(m) {
			break
		}
	}
	if f.Def.ID != "nezumi2" || !strings.Contains(g.Message, "巫女の祈りで鼠は大鼠になった！") {
		t.Errorf("%s, %q", f.Def.ID, g.Message)
	}
}

// TestPrayOnce: a prayer ranks a monster up once only.
func TestPrayOnce(t *testing.T) {
	g, r := roomGame(t, 10, 4)
	g.Dungeon, _ = LoadBuiltin("far")
	m := place(g, kind("miko1"), Point{r.X + 6, r.Y})
	f := place(g, kind("nezumi1"), Point{r.X + 8, r.Y})
	for range 200 {
		g.support(m)
	}
	if f.Def.ID != "nezumi2" || !f.Prayed {
		t.Errorf("%s (prayed %v), want nezumi2 ranked up once", f.Def.ID, f.Prayed)
	}
}

// TestPrayUnseen: a prayer the player sees nothing of is heard, and does
// not tell who prayed nor who rose; one it sees is told as it is.
func TestPrayUnseen(t *testing.T) {
	const heard = "どこかで祈りの声がした。敵が強くなったようだ。"
	for _, seen := range []bool{true, false} {
		g, r := roomGame(t, 10, 4)
		g.Dungeon, _ = LoadBuiltin("far")
		m := place(g, kind("miko1"), Point{r.X + 6, r.Y})
		f := place(g, kind("nezumi1"), Point{r.X + 8, r.Y})
		if !seen {
			g.Player = Point{1, 1}
			g.Level.set(g.Player, TileCorridor)
			if g.sees(g.Player, m.Pos) || g.sees(g.Player, f.Pos) {
				t.Fatal("the player sees them")
			}
		}
		for range 200 {
			g.support(m)
		}
		if f.Def.ID != "nezumi2" {
			t.Fatalf("%s, want nezumi2", f.Def.ID)
		}
		if got := strings.Count(g.Message, heard); got != map[bool]int{false: 1}[seen] || strings.Contains(g.Message, "巫女の祈りで") != seen {
			t.Errorf("seen %v: %q", seen, g.Message)
		}
	}
}

// TestPrayForPlayer: a shrine maiden as an ally prays for the player:
// a share of the EXP from its level to the next, so many times a floor,
// and again on the next floor.
func TestPrayForPlayer(t *testing.T) {
	g, r := roomGame(t, 10, 4)
	g.Dungeon, _ = LoadBuiltin("far")
	m := place(g, kind("miko1"), Point{r.X + 2, r.Y})
	m.Ally = true
	a, _ := m.ability(AbilityCheer)
	if a.Values[1] != 15 || a.Values[2] != 1 {
		t.Fatalf("鼓舞 %v, want 15%% once a floor", a.Values)
	}
	growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]
	g.PlayerLevel, g.EXP = 3, g.levelEXP(3)
	want := g.EXP + (growth[2].EXP-growth[1].EXP)*15/100
	n := 0
	for range 200 {
		if g.pray(m) {
			n++
		}
	}
	if n != 1 || g.EXP != want || !strings.Contains(g.Message, "巫女の祈りで主は経験値を") {
		t.Errorf("%d prayers, EXP %d (want 1, %d), %q", n, g.EXP, want, g.Message)
	}
	g.Depth++
	for range 200 {
		if g.pray(m) {
			break
		}
	}
	if m.prayers != 1 || g.EXP <= want {
		t.Errorf("no prayer on the next floor: EXP %d", g.EXP)
	}
	// An enemy shrine maiden does not pray for the player.
	e := place(g, kind("miko1"), Point{r.X + 4, r.Y})
	g.Depth++
	exp := g.EXP
	for range 200 {
		g.support(e)
	}
	if g.EXP != exp {
		t.Errorf("an enemy gave EXP: %d to %d", exp, g.EXP)
	}
}
