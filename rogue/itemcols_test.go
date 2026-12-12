package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// itemDungeon is a dungeon on the cave with the columns cols of items.txt,
// the values vals for the items ids ("-" for the others).
func itemDungeon(t *testing.T, cols string, vals map[string]string) (*Dungeon, error) {
	t.Helper()
	dir := t.TempDir()
	mine := filepath.Join(dir, "mine")
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "header.txt"), []byte("名前\tM\n階数\t30\n元\tcave\n"), 0o644)
	b, err := builtinFS.ReadFile("dungeons/cave/items.txt")
	if err != nil {
		t.Fatal(err)
	}
	none := strings.Repeat("\t-", strings.Count(cols, "\t")+1)
	var out []string
	head := false
	for ln := range strings.SplitSeq(string(b), "\n") {
		id, _, _ := strings.Cut(ln, "\t")
		switch {
		case ln == "" || strings.HasPrefix(ln, "#"):
		case !head:
			head = true
			ln += "\t" + cols
		case vals[id] != "":
			ln += "\t" + vals[id]
		default:
			ln += none
		}
		out = append(out, ln)
	}
	os.WriteFile(filepath.Join(mine, "items.txt"), []byte(strings.Join(out, "\n")), 0o644)
	return Load("user/mine", dir)
}

// TestItemCurseColumns: items.txt 呪い, an item's own chance (%) to be born
// cursed, over the rules' by kind; 識別 済み, a kind known from the start,
// with no fake name.
func TestItemCurseColumns(t *testing.T) {
	if it := cave().Item("katana"); it.CurseRate != -1 || it.Known {
		t.Errorf("defaults %d %v", it.CurseRate, it.Known)
	}
	d, err := itemDungeon(t, "呪い\t識別", map[string]string{
		"katana":  "100\t-",
		"bokutou": "0\t-",
		"yakusou": "-\t済み",
	})
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d, "curse")
	for range 20 {
		k := g.newItemOf(g.rng, d.Item("katana"), Point{})
		if !k.Cursed || k.Upgrade > 0 {
			t.Fatalf("katana cursed %v, upgrade %d", k.Cursed, k.Upgrade)
		}
		if b := g.newItemOf(g.rng, d.Item("bokutou"), Point{}); b.Cursed {
			t.Fatal("bokutou cursed")
		}
	}
	y := g.newItemOf(g.rng, d.Item("yakusou"), Point{})
	if !y.Known || g.Name(y) != "薬草" || g.unknown(y) {
		t.Errorf("yakusou: known %v, name %q", y.Known, g.Name(y))
	}
	if o := g.newItemOf(g.rng, d.Item("otogiri"), Point{}); o.Known || g.Name(o) == "上薬草" {
		t.Errorf("otogiri known: %q", g.Name(o))
	}
	if g.forget(1, nil) && !g.identified["yakusou"] {
		t.Error("forgot a kind known from the start")
	}

	if _, err := itemDungeon(t, "呪い", map[string]string{"kiya": "10"}); err == nil || !strings.Contains(err.Error(), "never cursed") {
		t.Errorf("arrows cursed: %v", err)
	}
	if _, err := itemDungeon(t, "識別", map[string]string{"yakusou": "はい"}); err == nil {
		t.Error("識別 はい read")
	}
}
