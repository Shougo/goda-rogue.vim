package rogue

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestSharedSeed: a seed shared is read back, for every dungeon and course,
// whatever the challenge and the state of the run; its floors changed, or a
// part of it, it is refused.
func TestSharedSeed(t *testing.T) {
	for _, id := range allDungeons() {
		base, err := loadDungeon(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range append([]*Course{nil}, base.Courses...) {
			d := base
			if c != nil {
				d = base.WithCourse(c)
			}
			text := NewGame(d, "a:b 1").SharedSeed()
			s, err := parseSharedSeed(text)
			if err != nil || s.seed != "a:b 1" || s.String() != text {
				t.Fatalf("%q: %+v, %v", text, s, err)
			}
			if _, got, err := s.find(); err != nil || (got == nil) != (c == nil) || c != nil && got.ID != c.ID {
				t.Errorf("%q: course %v, %v", text, got, err)
			}
			other := s
			other.seed = "a:b 2"
			if _, _, err := other.find(); !errors.Is(err, errSeedFloors) {
				t.Errorf("another seed with the check of %q: %v", text, err)
			}
		}
	}
	d, _ := loadDungeon("cave")
	want := NewGame(d, "12345").SharedSeed()
	g := NewGame(d, "12345")
	if err := g.takeChallenge(d.Challenges[0]); err != nil {
		t.Fatal(err)
	}
	g.Do("wait", nil)
	g.descend()
	if got := g.SharedSeed(); got != want {
		t.Errorf("later in a run with a challenge: %q, want %q", got, want)
	}
	for _, s := range []string{want[:len(want)-1], "12345#cave", "#", strings.Replace(want, "12345", "", 1)} {
		if _, err := parseSharedSeed(s); !errors.Is(err, errSeedForm) || !isShared(s) {
			t.Errorf("%q: %v", s, err)
		}
	}
}

// TestStartSharedSeed: goda_rogue#start() and a bot take a shared seed: its
// dungeon and course; refused for others, and when its floors differ.
func TestStartSharedSeed(t *testing.T) {
	size := map[string]any{"width": 80, "height": 24}
	far, _ := loadDungeon("far")
	good := shareSeed(far.WithCourse(far.Courses[0]), "12345")
	p := New()
	t.Cleanup(p.stop)
	for _, method := range []string{"start", "bot"} {
		request(t, p, method, map[string]any{"seed": good.String()}, size)
		if g := p.game; g.Seed != "12345" || g.Dungeon.ID != "far" || g.Dungeon.course.ID != far.Courses[0].ID {
			t.Errorf("%s: seed %q of %s", method, g.Seed, g.Dungeon.Name)
		}
		if request(t, p, "share_seed", size); p.game.SharedSeed() != good.String() {
			t.Errorf("%s: shared again %q", method, p.game.SharedSeed())
		}
		older := good
		older.version = "0.1.0"
		request(t, p, method, map[string]any{"seed": older.String()}, size)
		if log := strings.Join(p.game.Log, "\n"); !strings.Contains(log, "シードは別の版のもの（0.1.0、") {
			t.Errorf("%s: another version not told: %q", method, log)
		}
		other := good
		other.check = "00000000"
		for _, o := range []map[string]any{
			{"seed": other.String()},
			{"seed": good.String(), "dungeon": "cave"},
			{"seed": good.String(), "dungeon": "far", "course": far.Courses[1].ID},
			{"seed": "12345#far"},
		} {
			if _, err := p.Handlers()[method](context.Background(), nil, []any{o, size}); err == nil {
				t.Errorf("%s: started %v", method, o)
			}
		}
	}
}

// TestMenuSharedSeed: a shared seed typed leads to its dungeon and course;
// one of other floors is refused, one of another version told of.
func TestMenuSharedSeed(t *testing.T) {
	far, _ := loadDungeon("far")
	good := shareSeed(far.WithCourse(far.Courses[1]), "12345")
	title := "果ての洞窟（99F）・" + far.Courses[1].Name + "  シード 12345（照合済み）"
	m, _, err := newMenu(MenuOptions{Mode: "start"}, LastRun{State: "none"})
	if err != nil {
		t.Fatal(err)
	}
	// Typed in the menu of another dungeon.
	typed := func(s string) MenuReply {
		t.Helper()
		m.dungeonMenu(menuDungeonOf(t, "cave"))
		menuStep(t, m, 3)
		return menuStep(t, m, s)
	}
	if r := typed(good.String() + "\n"); r.Prompt.Title != title {
		t.Fatalf("typed %+v", r.Prompt)
	}
	if r := menuStep(t, m, 1); r.Call != menuStart || r.Options["seed"] != "12345" || r.Options["dungeon"] != "far" || r.Options["course"] != far.Courses[1].ID {
		t.Errorf("start %+v", r)
	}
	typed(good.String())
	menuStep(t, m, 2)
	if r := menuStep(t, m, 0); r.Prompt.Title != title {
		t.Errorf("back from the challenges %+v", r.Prompt)
	}

	other := good
	other.check, other.version = "00000000", "0.1.0"
	same := other
	same.version = Version()
	gone := good
	gone.dungeon = "user/none"
	for s, want := range map[string]string{
		other.String():     "階が変わる。シードの版は 0.1.0、こちらは " + Version(),
		same.String():      "階が変わる。版はどちらも " + Version() + " だが、中身が違う",
		gone.String():      reasonNoDungeon,
		good.String()[:20]: "共有用のシードの一部が欠けている",
	} {
		r := typed(s)
		if r.Prompt.Title != "このシードでは遊べない（"+want+"）" || r.Message == "" {
			t.Errorf("%q: %+v", s, r)
		}
		if r = menuStep(t, m, 1); r.Prompt.Title == title || !strings.HasPrefix(r.Prompt.Title, "はじまりの洞窟") {
			t.Errorf("back %+v", r.Prompt)
		}
	}
	older := good
	older.version = "0.1.0"
	if r := typed(older.String()); r.Prompt.Title != "階は同じだが、版が違う（シードは 0.1.0、こちらは "+Version()+"）" {
		t.Errorf("another version %+v", r.Prompt)
	}
	if r := menuStep(t, m, 1); r.Prompt.Title != title {
		t.Errorf("gone on %+v", r.Prompt)
	}

	// Given to goda_rogue#start(): its dungeon at once, then the others,
	// without it.
	m, r, err := newMenu(MenuOptions{Mode: "start", Options: map[string]any{"seed": good.String()}}, LastRun{State: "none"})
	if err != nil || r.Prompt.Title != title {
		t.Fatalf("given %+v, %v", r.Prompt, err)
	}
	menuStep(t, m, 0)
	menuStep(t, m, 1)
	menuStep(t, m, 1)
	if r = menuStep(t, m, 1); r.Call != menuStart || r.Options["dungeon"] != "cave" || r.Options["seed"] != nil {
		t.Errorf("another dungeon %+v", r)
	}
}
