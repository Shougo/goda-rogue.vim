package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestBestiary: the list of the monsters of the floor shows those
// monster_table.txt has on it, each once, in the order of the table, with
// their ranks; one chosen is told as looking at it tells, as it comes on
// the floor, in a window. It costs no turn and is not recorded.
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
			def := g.Dungeon.Monster(r.ID)
			if line := fmt.Sprintf("%s %s  ランク%d", def.Glyph, def.Name, def.Rank); !slices.Contains(want, line) {
				want = append(want, line)
			}
		}
	}
	if !slices.Equal(g.Prompt.Choices, want) || !slices.Contains(want, "鼠 鼠  ランク1") {
		t.Errorf("kinds %q, want %q", g.Prompt.Choices, want)
	}
	log := len(g.Log)
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	def := g.Dungeon.Monster("nezumi1")
	if g.Prompt == nil || len(g.Prompt.Choices) < 2 || g.Turn != turn || len(g.Log) != log {
		t.Fatalf("prompt %+v, turn %d, log %q", g.Prompt, g.Turn, g.Log[log:])
	}
	first := fmt.Sprintf("鼠：ランク1  通常  HP %d/%d  攻撃 %d  防御 %d  経験値 %d", def.HP, def.HP, def.Attack, def.Defense, def.EXP)
	if !strings.HasPrefix(g.Prompt.Choices[0], first) || len(g.Prompt.Choices) < 3 ||
		!strings.HasPrefix(g.Prompt.Choices[1], "与えるダメージ") || !strings.HasPrefix(g.Prompt.Choices[2], "受けるダメージ") {
		t.Errorf("told %q, want %q first", g.Prompt.Choices, first)
	}
	if err := g.Do("choose", []string{"0"}); err != nil || g.Prompt != nil {
		t.Errorf("the window stays: %v, %+v", err, g.Prompt)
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
	// Its HP now and max, and its states; the damage of a blow either
	// way, and how many blows to 0 HP (Shougo 2026-12-07).
	log := strings.Join(g.Log, "\n")
	want := fmt.Sprintf("HP 3/%d  攻撃 %d  防御 %d  経験値 %d  状態：混乱(5) 怒り(5)", m.MaxHP, m.Attack, m.Defense, m.EXP)
	if !strings.Contains(log, want) {
		t.Errorf("no %q in %q", want, g.Log)
	}
	lo, hi := g.blowRange(m)
	tlo, thi := g.hitRange(m)
	if lo < 1 || lo > hi || tlo < 1 || tlo > thi || !strings.Contains(log, fmt.Sprintf("与えるダメージ %s（あと 1 発）", span(lo, hi))) ||
		!strings.Contains(log, "受けるダメージ（通常攻撃）"+span(tlo, thi)) || strings.Contains(log, "ほかに") {
		t.Errorf("damage %d-%d, %d-%d: %q", lo, hi, tlo, thi, g.Log)
	}
	// As a blow does: one hit takes so much.
	hp := m.HP
	m.HP = 999
	g.Player = Point{r.X, r.Y}
	g.Facing = "right"
	for range 20 {
		before := m.HP
		g.blow(m, 1, false)
		if n := before - m.HP; n != 0 && (n < lo || n > hi) {
			t.Errorf("a blow of %d, not %d-%d", n, lo, hi)
		}
	}
	m.HP = hp
	// The abilities that hurt otherwise are named: they are not in it.
	w := place(g, kind("mahou1"), Point{r.X + 3, r.Y + 2})
	if text := g.damageText(w); !strings.Contains(text, "ほかに 魔法（予測に含まない）") {
		t.Errorf("魔術師: %q", text)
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
