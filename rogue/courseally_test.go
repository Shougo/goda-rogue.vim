package rogue

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

// TestCourseAllies: 仲間 of a course starts the run with those allies by
// the player, grown as they say; once only.
func TestCourseAllies(t *testing.T) {
	d := cave()
	d.Rules.FirstAlly = "nezumi1"
	c, err := ParseCourse(d, "a", "コース\tx\n階\t3\n仲間\toni1 レベル=5\n仲間\tnezumi2 レベル=2 HP=60 攻撃=20 防御=0\n仲間\tnezumi1\n")
	if err != nil {
		t.Fatal(err)
	}
	dc := d.WithCourse(c)
	for i := range 2000 {
		g := NewGame(dc, fmt.Sprint(i))
		as := g.allies()
		if len(as) != 3 || g.Depth != 3 {
			t.Fatalf("seed %d: %d allies on %dF", i, len(as), g.Depth)
		}
		for _, a := range as {
			if chebyshev(a.Pos, g.Player) > 3 {
				t.Fatalf("seed %d: %s far from the player", i, a.Name)
			}
		}
	}
	g := NewGame(dc, "allies")
	as := g.allies()
	// The first is as one that gained the EXP of its level.
	def := d.Monster("oni1")
	want := newMonster(def)
	want.Ally = true
	g.allyGains(want, d.Growth[def.Growth][3].EXP)
	a := as[0]
	if a.Def.ID != "oni1" || a.Level != 5 || want.Level != 5 || a.Gained != want.Gained || a.HP != want.MaxHP || a.MaxHP != want.MaxHP || a.Attack != want.Attack || a.Defense != want.Defense {
		t.Errorf("%+v, want as %+v", a, want)
	}
	if a := as[1]; a.Def.ID != "nezumi2" || a.Level != 2 || a.HP != 60 || a.MaxHP != 60 || a.Attack != 20 || a.Defense != 0 {
		t.Errorf("%+v", a)
	}
	if a := as[2]; a.Def.ID != "nezumi1" || a.Level != 1 || a.HP != a.Def.HP || a.Attack != a.Def.Attack {
		t.Errorf("%+v", a)
	}
	// They come along; no more of them on the floors below.
	g.descend()
	if len(g.allies()) != 3 {
		t.Errorf("%d allies on the next floor", len(g.allies()))
	}
	g.Depth = 2
	g.Monsters = nil
	if g.descend(); len(g.allies()) != 0 {
		t.Error("they came again")
	}
	// The challenge keeps those, and brings no other.
	g = NewGame(dc, "allies")
	k, err := NewChallenge("x", "X", "仲間を失わない")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.takeChallenge(k); err != nil || len(g.allies()) != 3 {
		t.Errorf("%v, %d allies", err, len(g.allies()))
	}
	g.kill(g.allies()[0], nil, false, true)
	if g.Over == "" {
		t.Error("one lost, the challenge goes on")
	}
}

// TestCourseAlliesBad: what a line 仲間 may not say.
func TestCourseAlliesBad(t *testing.T) {
	d := cave()
	keeper := ""
	for _, m := range d.Monsters {
		if m.Kind != "" {
			keeper = m.ID
		}
	}
	if keeper == "" {
		t.Fatal("no shopkeeper")
	}
	for _, bad := range []string{
		"", "nothing", keeper, "nezumi1 レベル=0", "nezumi1 レベル=x", "nezumi1 レベル=9999", "nezumi1 HP=0",
		"nezumi1 攻撃=-1", "nezumi1 眠り", "nezumi1 レベル=5 レベル=9", "nezumi1\n仲間\tnezumi1\n仲間\tnezumi1\n仲間\tnezumi1",
	} {
		if _, err := ParseCourse(d, "x", "コース\tx\n仲間\t"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
	// To the last level of the table.
	top := len(d.Growth[d.Monster("nezumi1").Growth]) + 1
	if _, err := ParseCourse(d, "x", fmt.Sprintf("コース\tx\n仲間\tnezumi1 レベル=%d\n", top)); err != nil {
		t.Error(err)
	}
}

// TestCourseAllyTexts: a name for an ID tells the ID; an error of a course
// tells its file and line; the only course of a dungeon, and its
// companions with their numbers, are in the description of the menu.
func TestCourseAllyTexts(t *testing.T) {
	_, err := ParseCourse(cave(), "x", "コース\tx\n仲間\t小鬼\n")
	if err == nil || !strings.Contains(err.Error(), `"oni1"`) {
		t.Errorf("a name: %v", err)
	}
	fsys := copyFS(t)
	fsys["courses/a.txt"] = &fstest.MapFile{Data: []byte("コース\t旅\n説明\t三人で\n仲間\toni1 レベル=5\n")}
	d, err := LoadDungeon(fsys, "x")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(d.courseTexts(), "\n")
	for _, want := range []string{"コース：旅（30F）：三人で", "小鬼 Lv5  HP "} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
	fsys["courses/a.txt"] = &fstest.MapFile{Data: []byte("コース\t旅\n仲間\tnothing\n")}
	if _, err = LoadDungeon(fsys, "x"); err == nil || !strings.Contains(err.Error(), "courses/a.txt:2: 仲間") {
		t.Errorf("where: %v", err)
	}
}
