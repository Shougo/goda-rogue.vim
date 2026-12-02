package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEditColumns: items.txt 増加率 and monsters.txt 入室で起きる and 隣で
// 起きる, optional columns of a dungeon (Shougo 2026-12-01).
func TestEditColumns(t *testing.T) {
	d := cave()
	if it := d.Item("katana"); it.UnitRate != unitRate {
		t.Errorf("default rate %d", it.UnitRate)
	}
	if m := d.Monster("nezumi1"); m.WakeEnter != wakeShare || m.WakeNear != wakeShare {
		t.Errorf("default wakes %d %d", m.WakeEnter, m.WakeNear)
	}

	// A user's dungeon with the columns.
	dir := t.TempDir()
	mine := filepath.Join(dir, "mine")
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "header.txt"), []byte("名前\tM\n階数\t30\n元\tcave\n"), 0o644)
	add := func(file, col, id, value string) {
		t.Helper()
		b, err := builtinFS.ReadFile("dungeons/cave/" + file)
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
				ln += "\t" + col
			case strings.HasPrefix(ln, id+"\t"):
				ln += "\t" + value
			default:
				ln += "\t-"
			}
			out = append(out, ln)
		}
		os.WriteFile(filepath.Join(mine, file), []byte(strings.Join(out, "\n")), 0o644)
	}
	add("items.txt", "増加率", "katana", "20")
	add("monsters.txt", "隣で起きる", "nezumi1", "0")
	d, err := Load("user/mine", dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Item("katana").UnitRate != 20 || d.Item("bokutou").UnitRate != unitRate {
		t.Errorf("rates %d %d", d.Item("katana").UnitRate, d.Item("bokutou").UnitRate)
	}
	k := &Item{Def: d.Item("katana"), Upgrade: 2}
	if p := price(k); p != d.Item("katana").Price*140/100 {
		t.Errorf("price %d of %d", p, d.Item("katana").Price)
	}
	if m := d.Monster("nezumi1"); m.WakeNear != 0 || m.WakeEnter != wakeShare {
		t.Errorf("wakes %d %d", m.WakeEnter, m.WakeNear)
	}

	// Never waking next to the player.
	g := NewGame(d, "wake")
	g.Monsters = nil
	g.Player = g.Stairs
	m := newMonster(d.Monster("nezumi1"))
	m.Pos, m.Dozing = g.Player.Add(Point{1, 0}), true
	g.Monsters = append(g.Monsters, m)
	for range 50 {
		g.stir(m)
	}
	if !m.Dozing {
		t.Error("woke")
	}
}
