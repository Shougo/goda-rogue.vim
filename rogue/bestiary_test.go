package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestBestiary: the list of the monsters of the floor shows the names of
// those monster_table.txt has on it, each once, in the order of the
// table; it costs no turn and is not recorded.
func TestBestiary(t *testing.T) {
	g := NewGame(cave(), "bestiary")
	turn := g.Turn
	if err := g.Do("monsters", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt == nil || g.Prompt.Title != "この階に出るモンスター（1F）" || g.Turn != turn || recorded("monsters") {
		t.Fatalf("prompt %+v, turn %d to %d", g.Prompt, turn, g.Turn)
	}
	var want []string
	for _, r := range g.Dungeon.MonsterRows {
		if r.First <= 1 && 1 <= r.Last && r.Weight > 0 {
			if name := g.Dungeon.Monster(r.ID).Name; !slices.Contains(want, name) {
				want = append(want, name)
			}
		}
	}
	if !slices.Equal(g.Prompt.Choices, want) || !slices.Contains(want, "鼠") || slices.Contains(want, "大鼠") {
		t.Errorf("names %q, want %q", g.Prompt.Choices, want)
	}
}

// TestPriceUnits: an upgrade value, a charge of a staff or a room of a
// pot adds 5% to the price (a minus takes it off).
func TestPriceUnits(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	sword := carry(g, "tetsuken", 0)
	base := price(sword)
	sword.Upgrade = 2
	if p := price(sword); p != base*110/100 {
		t.Errorf("+2: %d, base %d", p, base)
	}
	sword.Upgrade = -2
	if p := price(sword); p != base*90/100 {
		t.Errorf("-2: %d, base %d", p, base)
	}
	staff := carry(g, "fukitobashi", 0)
	staff.Charges = 0
	base = price(staff)
	staff.Charges = 3
	if p := price(staff); p != base*115/100 {
		t.Errorf("3 charges: %d, base %d", p, base)
	}
}

// TestLookStats: looking at an enemy tells its max HP, attack, defense,
// EXP and states.
func TestLookStats(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi2"), Point{r.X + 1, r.Y})
	m.HP = 3
	m.Confused, m.Rage = 5, 5
	g.Do("look", nil)
	g.Do("choose", []string{"0"})
	// Its max HP, and its states.
	want := fmt.Sprintf("HP %d  攻撃 %d  防御 %d  経験値 %d  状態：混乱(5) 怒り(5)", m.MaxHP, m.Attack, m.Defense, m.EXP)
	if !strings.Contains(strings.Join(g.Log, "\n"), want) && (g.Prompt == nil || !strings.Contains(g.Prompt.Title, want)) {
		t.Errorf("no %q in %q / %+v", want, g.Log, g.Prompt)
	}
}

// TestNewEnemy: an enemy that came into sight is new; one seen before is
// not.
func TestNewEnemy(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	seen := g.visibleEnemies()
	if !slices.Contains(seen, m) || newEnemy(g, seen) {
		t.Fatalf("seen %v", seen)
	}
	if !newEnemy(g, nil) {
		t.Error("not new from nothing")
	}
}
