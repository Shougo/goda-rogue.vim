package rogue

import (
	"strings"
	"testing"
)

// TestClearRates: every built-in dungeon, and every course of one with
// courses, has its rate in clearrates.tsv, and no other has.
func TestClearRates(t *testing.T) {
	rates, err := clearRates()
	if err != nil {
		t.Fatal(err)
	}
	want := map[[2]string]bool{}
	for _, id := range allDungeons() {
		if strings.HasPrefix(id, UserPrefix) {
			continue
		}
		d, err := loadDungeon(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Courses) == 0 {
			want[[2]string{id, ""}] = true
		}
		for _, c := range d.Courses {
			want[[2]string{id, c.ID}] = true
		}
	}
	for k := range want {
		if _, ok := rates[k]; !ok {
			t.Errorf("no rate of %q", k)
		}
	}
	for k := range rates {
		if !want[k] {
			t.Errorf("a rate of %q, not there", k)
		}
	}
}

// TestParseClearRates: the lines not read.
func TestParseClearRates(t *testing.T) {
	for _, text := range []string{"cave\t-\t3\n", "cave\t-\tx\t4\n", "cave\t-\t5\t4\n", "cave\t-\t0\t0\n", "cave\t-\t1\t4\ncave\t-\t1\t4\n"} {
		if _, err := parseClearRates(text); err == nil {
			t.Errorf("%q read", text)
		}
	}
	r, err := parseClearRates("# rates\n\nfar\t50f\t1\t4\ncave\t-\t3\t4\n")
	if err != nil || len(r) != 2 || r[[2]string{"cave", ""}] != (clearRate{3, 4}) {
		t.Errorf("%v %v", r, err)
	}
}

// TestStars: the half stars of the rates, past the ends too.
func TestStars(t *testing.T) {
	for _, c := range []struct {
		cleared, runs, stars int
		text                 string
	}{
		{400, 400, 2, "★☆☆☆☆"}, {80, 100, 2, "★☆☆☆☆"}, {71, 100, 3, "★½☆☆☆"}, {260, 400, 4, "★★☆☆☆"},
		{45, 100, 6, "★★★☆☆"}, {35, 100, 7, "★★★½☆"}, {20, 100, 8, "★★★★☆"}, {16, 100, 9, "★★★★½"},
		{5, 100, 10, "★★★★★"}, {0, 100, 10, "★★★★★"},
	} {
		n := clearRate{c.cleared, c.runs}.stars()
		if n != c.stars || starText(n) != c.text {
			t.Errorf("%d of %d: %d %s", c.cleared, c.runs, n, starText(n))
		}
	}
	if s := starSpan(2, 7); s != "★☆☆☆☆〜★★★½☆" {
		t.Errorf("span %q", s)
	}
	if difficulty("user/mycave", "") != 0 || starSpan(0, 0) != "" {
		t.Error("stars of a user's dungeon")
	}
	got := withStars([]string{"洞窟", "a", "ユーザーの洞窟"}, []string{"★", "☆", ""})
	if got[0] != "洞窟  ★" || got[1] != "a     ☆" || got[2] != "ユーザーの洞窟" {
		t.Errorf("column %q", got)
	}
}
