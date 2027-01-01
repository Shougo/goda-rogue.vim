package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMonsterHitColumns: monsters.txt 命中 and 回避, optional columns: a
// monster's own hit rate, and how much of the blows at it, awake, it
// dodges (Avalanches' rule).
func TestMonsterHitColumns(t *testing.T) {
	if m := cave().Monster("nezumi1"); m.HitRate != -1 || m.Evade != 0 {
		t.Errorf("defaults %d %d", m.HitRate, m.Evade)
	}
	dir := t.TempDir()
	mine := filepath.Join(dir, "mine")
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "header.txt"), []byte("名前\tM\n階数\t30\n元\tcave\n"), 0o644)
	b, err := builtinFS.ReadFile("dungeons/cave/monsters.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	head := false
	for ln := range strings.SplitSeq(string(b), "\n") {
		switch {
		case ln == "" || strings.HasPrefix(ln, "#"):
		case !head:
			head = true
			ln += "\t命中\t回避"
		case strings.HasPrefix(ln, "nezumi1\t"):
			ln += "\t50\t30"
		default:
			ln += "\t-\t-"
		}
		out = append(out, ln)
	}
	os.WriteFile(filepath.Join(mine, "monsters.txt"), []byte(strings.Join(out, "\n")), 0o644)
	d, err := Load("user/mine", dir)
	if err != nil {
		t.Fatal(err)
	}
	if m := d.Monster("nezumi1"); m.HitRate != 50 || m.Evade != 30 {
		t.Errorf("nezumi1 %d %d", m.HitRate, m.Evade)
	}
	if m := d.Monster("nezumi2"); m.HitRate != -1 || m.Evade != 0 {
		t.Errorf("nezumi2 %d %d", m.HitRate, m.Evade)
	}

	r := d.Rules
	m := newMonster(d.Monster("nezumi1"))
	if got := r.monsterHitRate(m); got != 50 {
		t.Errorf("hit rate %d", got)
	}
	if got := evaded(r.PlayerHitRate, m, false); got != (r.PlayerHitRate*70+50)/100 {
		t.Errorf("evaded %d of %d", got, r.PlayerHitRate)
	}
	if got := evaded(r.PlayerHitRate, m, true); got != r.PlayerHitRate {
		t.Errorf("asleep: %d", got)
	}
	o := newMonster(d.Monster("nezumi2"))
	if r.monsterHitRate(o) != r.MonsterHitRate || evaded(80, o, false) != 80 {
		t.Error("nezumi2 not as the rules")
	}
	o.Ally = true
	if r.monsterHitRate(o) != r.AllyHitRate {
		t.Error("ally not as 仲間の命中")
	}
}

// TestEvadeAndMiss: a monster that dodges everything awake is never hit
// by the player's blows, but asleep it is; one that never hits never
// hurts the player.
func TestEvadeAndMiss(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	def := *kind("nezumi1")
	def.HP, def.Evade, def.HitRate = 1000, 100, 0
	m := place(g, &def, Point{r.X + 1, r.Y})
	m.HP = 1000
	for range 30 {
		g.blow(m, 1, true)
	}
	if m.HP != 1000 {
		t.Errorf("hit awake: HP %d", m.HP)
	}
	// (Asleep, at the player's rate of hits: not every blow, so a few.)
	m.Dozing = true
	for range 10 {
		g.blow(m, 1, true)
		m.Dozing = true
	}
	if m.HP == 1000 {
		t.Error("missed asleep")
	}
	g.HP, g.MaxHP = 100, 100
	for range 30 {
		g.hitPlayer(m)
	}
	if g.HP != 100 {
		t.Errorf("hit the player: HP %d", g.HP)
	}
}
