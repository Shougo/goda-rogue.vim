package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// TestStarsOfDirectory: -stars of a user's dungeon, by its directory: a
// line for each course, or for the one asked.
func TestStarsOfDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mine")
	for name, text := range map[string]string{
		"header.txt":    "名前\t洞窟\n階数\t30\n元\tcave\n",
		"courses/a.txt": "コース\tA\n突破\t1\n",
		"courses/b.txt": "コース\tB\n突破\t2\n",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := rogue.LoadNamed(dir)
	if err != nil {
		t.Fatal(err)
	}
	for only, want := range map[string][]string{"": {"a", "b"}, "b": {"b"}} {
		var out bytes.Buffer
		if err := printStars(&out, d, only, []string{"s", "t"}, 2, 5000, 2, func(*rogue.Bot) {}); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != len(want)+1 {
			t.Fatalf("course %q: %q", only, lines)
		}
		for i, id := range want {
			f := strings.Split(lines[i+1], "\t")
			if len(f) != 7 || f[0] != "user/mine" || f[1] != id || f[3] != "4" || !strings.HasPrefix(f[6], "★") {
				t.Errorf("course %q: %q", only, f)
			}
		}
	}
	if d, err := rogue.LoadNamed("cave"); err != nil || d.ID != "cave" {
		t.Errorf("cave: %v", err)
	}
	if _, err := rogue.LoadNamed(filepath.Join(dir, "courses")); err == nil {
		t.Error("a directory without header.txt loaded")
	}
}
