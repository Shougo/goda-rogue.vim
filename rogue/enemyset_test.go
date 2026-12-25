package rogue

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// setCourse is far with a course of text.
func setCourse(t *testing.T, text string) *Dungeon {
	t.Helper()
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseCourse(d, "x", "コース\tx\n突破\t20\n"+text)
	if err != nil {
		t.Fatal(err)
	}
	return d.WithCourse(c)
}

// TestEnemySets: a floor has as many sets as 組の数 says, each in sight of
// its first and asleep or not as it, in place of others of the floor; the
// floors out of 組の数, of one big room and of a maze have none.
func TestEnemySets(t *testing.T) {
	d := setCourse(t, "階\t9\n組の数\t10\t12\t2\n組\t10\t11\t1\tkumo1 hachi2 hachi2\n組\t11\t12\t3\tmiko1 oni2\n")
	seen := map[string]bool{}
	for i := range 40 {
		g := NewGame(d, RunSeed("sets", i))
		for ; g.Depth < 13; g.descend() {
			sets := map[int][]*Monster{}
			for _, m := range g.Monsters {
				if m.Set > 0 {
					sets[m.Set] = append(sets[m.Set], m)
				}
			}
			want := 0
			if g.Depth >= 10 && g.Depth <= 12 && !g.Level.Maze && !g.Level.big() {
				want = 2
			}
			// (A shop opens where no monster is left.)
			if len(sets) != want && (g.Shop == nil || len(sets) > want) {
				t.Errorf("%dF of %s: %d sets, want %d", g.Depth, g.Seed, len(sets), want)
			}
			for _, ms := range sets {
				var ids []string
				for _, m := range ms {
					ids = append(ids, m.Def.ID)
					if !g.sees(ms[0].Pos, m.Pos) || m.Dozing != ms[0].Dozing {
						t.Errorf("%dF of %s: %s at %v (dozing %v), its set at %v", g.Depth, g.Seed, m.Def.ID, m.Pos, m.Dozing, ms[0].Pos)
					}
				}
				seen[strings.Join(ids, " ")] = true
			}
		}
	}
	if !seen["kumo1 hachi2 hachi2"] || !seen["miko1 oni2"] {
		t.Errorf("sets seen: %v", seen)
	}
}

// TestEnemySetTogether: a set wakes together, and one of it that does not
// know of the player keeps to the first.
func TestEnemySetTogether(t *testing.T) {
	g, r := roomGame(t, 12, 6)
	a := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	b := place(g, kind("nezumi1"), Point{r.X + 9, r.Y + 1})
	other := place(g, kind("nezumi1"), Point{r.X + 9, r.Y + 4})
	a.Set, b.Set = 1, 1
	a.Dozing, b.Dozing, other.Dozing = false, true, true
	g.wakeSets()
	if b.Dozing || !other.Dozing {
		t.Errorf("dozing: the set %v, another %v", b.Dozing, other.Dozing)
	}
	if g.setLead(a) != nil || g.setLead(b) != a || g.setLead(other) != nil {
		t.Error("the first of the set leads it")
	}
	// (Out of their sight.)
	g.Player = Point{0, 0}
	from := chebyshev(a.Pos, b.Pos)
	g.head(b)
	if n := chebyshev(a.Pos, b.Pos); n != from-1 {
		t.Errorf("%d tiles from the first, %d before", n, from)
	}
	g.remove(a)
	if g.setLead(b) != nil {
		t.Error("led by one gone")
	}
}

// TestEnemySetErrors: lines of sets that cannot be.
func TestEnemySetErrors(t *testing.T) {
	d := cave()
	for _, bad := range []string{
		"組\t1\t5\t1\tnezumi1 nezumi1",               // no 組の数
		"組の数\t1\t5\t1",                              // no 組
		"組の数\t1\t5\t1\n組\t1\t4\t1\tnezumi1 nezumi1", // none on 5F
		"組の数\t1\t5\t2-1\n組\t1\t5\t1\tnezumi1 nezumi1",
		"組の数\t5\t1\t1\n組\t1\t5\t1\tnezumi1 nezumi1",
		"組の数\t1\t5\t1\n組\t1\t99\t1\tnezumi1 nezumi1",
		"組の数\t1\t5\t1\n組\t1\t5\t0\tnezumi1 nezumi1",
		"組の数\t1\t5\t1\n組\t1\t5\t1\tnezumi1",
		"組の数\t1\t5\t1\n組\t1\t5\t1\tnezumi1 none",
		"組の数\t1\t5\t1\n組\t1\t5\t1\tnezumi1 shoten1",
		"組\t1",
	} {
		if _, err := ParseCourse(d, "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}

// TestEnemySetState: the set of a monster is in the state of a run.
func TestEnemySetState(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	m := place(g, kind("oni1"), Point{r.X + 4, r.Y + 2})
	m.Set = 2
	if a := g.monsterMarks(m); !slices.Contains(a, "組=2") {
		t.Errorf("marks %v", a)
	}
	m.Ally = false
	g.recruitMonster(m)
	if !m.Ally || m.Set != 0 {
		t.Errorf("an ally of the set %d", m.Set)
	}
}

// setFS is the cave with an enemy_sets.txt of text.
func setFS(t *testing.T, text string) fstest.MapFS {
	t.Helper()
	m := copyFS(t)
	m[enemySetsFile] = &fstest.MapFile{Data: []byte(text)}
	return m
}

// TestDungeonEnemySets: a dungeon has sets of its own (enemy_sets.txt), a
// course of it those unless it has its own.
func TestDungeonEnemySets(t *testing.T) {
	d, err := LoadDungeon(setFS(t, "# sets\n組の数\t2\t9\t1\n組\t2\t9\t1\tnezumi1 rei1\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	if d.Hash == cave().Hash {
		t.Error("the hash of the cave")
	}
	own, err := ParseCourse(d, "own", "コース\town\n組の数\t1\t30\t1\n組\t1\t30\t1\toni1 oni1\n")
	if err != nil {
		t.Fatal(err)
	}
	deep, err := ParseCourse(d, "deep", "コース\tdeep\n突破\t5\n敵の階\t3\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		d     *Dungeon
		depth int
		want  string
	}{
		{d, 1, ""}, {d, 2, "nezumi1"}, {d, 9, "nezumi1"}, {d, 10, ""},
		{d.WithCourse(own), 2, "oni1"},
		// (3F has the monsters of 9F, 4F those of 12F.)
		{d.WithCourse(deep), 3, "nezumi1"}, {d.WithCourse(deep), 4, ""},
	} {
		c, floor := tc.d.enemySets()
		got := ""
		if least, _ := c.setCountOn(floor(tc.depth)); least > 0 {
			got = c.setsOn(floor(tc.depth))[0].IDs[0]
		}
		if got != tc.want {
			t.Errorf("%s %dF: a set of %q, want %q", tc.d.Name, tc.depth, got, tc.want)
		}
	}
	if c, _ := cave().enemySets(); c != nil {
		t.Error("the cave has sets")
	}
}

// TestDungeonEnemySetErrors: lines of enemy_sets.txt that cannot be.
func TestDungeonEnemySetErrors(t *testing.T) {
	for _, bad := range []string{
		"敵\t1\t5\t1\n",
		"組の数\t1\t5\t1\n組\t1\t5\t1\tnezumi1 none\n",
		"組の数\t1\t5\t1\n",
	} {
		if _, err := LoadDungeon(setFS(t, bad), "x"); err == nil || !strings.Contains(err.Error(), enemySetsFile) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
