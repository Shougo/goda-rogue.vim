package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// put writes the files (by their paths in dir).
func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// out is what run prints, and must not fail.
func out(t *testing.T, dungeon, course, against, floors string, o options) string {
	t.Helper()
	var b bytes.Buffer
	if err := run(&b, dungeon, course, against, floors, o); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

const monsterHead = "floor\tkinds\thp_mean\tatk_mean\tmonsters\tsets\n"

// mine are the files of a small dungeon based on the cave.
func mine(rows string) map[string]string {
	return map[string]string{
		"header.txt":        "名前\t洞窟\n階数\t5\n元\tcave\n",
		"monster_table.txt": "開始\t終了\tID\t頻度\n1\t5\tnezumi1\t3\n1\t5\tnezumi2\t1\n" + rows,
		"courses/a.txt":     "コース\tA\n階\t2\n突破\t3\n",
		// (Those of the cave have floors past its last.)
		"category_tables.txt":  "表\t開始\t終了\t種類\t頻度\n床\t1\t5\t食料\t1\n床\t1\t5\t武器\t1\n",
		"item_tables.txt":      "表\t開始\t終了\tID\t頻度\n床\t1\t5\tonigiri\t1\n床\t1\t5\tbokutou\t1\n",
		"floors.txt":           "開始\t終了\t敵の数\t道具の数\n1\t5\t3-4\t3-4\n",
		"guaranteed_items.txt": "開始\t終了\tID\n",
		"shops.txt":            "ID\t名前\t品表\t店主\t店主の数\t番犬\t番犬の数\n",
		"shop_table.txt":       "開始\t終了\tID\t頻度\n",
		"trap_table.txt":       "開始\t終了\tID\t頻度\n",
	}
}

// TestAgainst: -against prints the monsters edited and one factor for the
// others, for another directory and for a revision of git, of a course too.
func TestAgainst(t *testing.T) {
	root := t.TempDir()
	was, is := filepath.Join(root, "was"), filepath.Join(root, "is")
	put(t, was, mine(""))
	put(t, is, mine("3\t4\tnezumi3\t4\n"))
	o := options{monsters: true}
	got := out(t, is, "", was, "", o)
	if !strings.HasPrefix(got, monsterHead+"3-4\t2→3\t") || !strings.Contains(got, "0%→50.0%, (others x0.500)\t-\n") ||
		strings.Count(got, "\n") != 2 {
		t.Errorf("another directory:\n%s", got)
	}
	if got := out(t, is, "a", was, "", o); !strings.HasPrefix(got, monsterHead+"3\t2→3\t") {
		t.Errorf("a course:\n%s", got)
	}
	if got := out(t, is, "", was, "1-2", o); got != monsterHead+"# no difference here, but the data files differ in something else\n" {
		t.Errorf("floors not edited:\n%s", got)
	}
	if got := out(t, is, "", is, "", o); got != monsterHead+"# no difference here\n" {
		t.Errorf("itself:\n%s", got)
	}

	// The dungeon in a repository of the user's, then a repository itself.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for _, repo := range []string{filepath.Join(root, "repo"), filepath.Join(root, "own", "d")} {
		dir := repo
		if filepath.Base(repo) == "repo" {
			dir = filepath.Join(repo, "dungeons", "d")
		}
		put(t, dir, mine(""))
		for _, args := range [][]string{
			{"init", "-q"}, {"add", "."},
			{"-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a"},
		} {
			cmd := exec.Command("git", args...)
			cmd.Dir = repo
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, b)
			}
		}
		put(t, dir, mine("3\t4\tnezumi3\t4\n"))
		if rev := out(t, dir, "", "HEAD", "", o); rev != out(t, is, "", was, "", o) {
			t.Errorf("%s against HEAD:\n%s", dir, rev)
		}
	}
	for _, bad := range []string{"no-such-revision", "--output=x", "HEAD:x"} {
		if err := run(&bytes.Buffer{}, filepath.Join(root, "own", "d"), "", bad, "", o); err == nil {
			t.Errorf("against %s: no error", bad)
		}
	}
}

// TestItems: -items has a line for each kind and floors alike, and against
// another the item edited and the kinds that came to be rarer for one.
func TestItems(t *testing.T) {
	o := options{items: true}
	got := out(t, "cave", "", "", "1-9", o)
	for _, want := range []string{"\n1-8\t食料\t14.8%\t", "\n9\t食料\t16.1%\t"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	table := func(food, sword string) map[string]string {
		m := mine("")
		m["category_tables.txt"] = "表\t開始\t終了\t種類\t頻度\n床\t1\t5\t食料\t" + food + "\n床\t1\t5\t武器\t1\n"
		m["item_tables.txt"] = "表\t開始\t終了\tID\t頻度\n床\t1\t5\tonigiri\t1\n床\t1\t5\tbokutou\t1\n床\t1\t5\ttetsuken\t" + sword + "\n"
		return m
	}
	root := t.TempDir()
	was, is := filepath.Join(root, "was"), filepath.Join(root, "is")
	put(t, was, table("1", "1"))
	put(t, is, table("1", "3"))
	want := "floor\tkind\tshare\titems\n1-5\t武器\t50.0%\t鉄の剣 25.0%→37.5%, (others x0.500)\n"
	if got := out(t, is, "", was, "", o); got != want {
		t.Errorf("an item:\n%s", got)
	}
	put(t, is, table("3", "1"))
	want = "floor\tkind\tshare\titems\n1-5\t武器\t50.0%→25.0%\t(all x0.500)\n1-5\t食料\t50.0%→75.0%\t(all x1.500)\n"
	if got := out(t, is, "", was, "", o); got != want {
		t.Errorf("a kind:\n%s", got)
	}
}

// TestDiffNumbers: a monster of the same share but other numbers is told.
func TestDiffNumbers(t *testing.T) {
	root := t.TempDir()
	was, is := filepath.Join(root, "was"), filepath.Join(root, "is")
	put(t, was, mine(""))
	files := mine("")
	files["strengths.txt"] = "対象\tHP\t攻撃\t防御\nnezumi2\t2\t-\t-\n"
	put(t, is, files)
	if got := out(t, is, "", was, "", options{monsters: true}); !strings.Contains(got, "25.0% [HP ") || strings.Contains(got, "others") {
		t.Errorf("got:\n%s", got)
	}
}
