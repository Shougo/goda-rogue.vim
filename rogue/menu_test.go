package rogue

import (
	"slices"
	"strings"
	"testing"
)

// menuStep answers the menu m with a, and returns the reply.
func menuStep(t *testing.T, m *menu, a any) MenuReply {
	t.Helper()
	r, err := m.answer(menuAnswer(a))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestMenuDungeons: the dungeons, what to do with one, its description and
// challenges and back, and a run started with a challenge asking its
// number.
func TestMenuDungeons(t *testing.T) {
	m, r, err := newMenu(MenuOptions{Mode: "start", Options: map[string]any{"seed": "s"}}, LastRun{State: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Prompt == nil || r.Prompt.Title != "ダンジョン（goda-rogue "+Version()+"）" {
		t.Fatalf("dungeons %+v", r)
	}
	if c := r.Prompt.Choices; !strings.HasPrefix(c[0], "はじまりの洞窟（30F） ") || !strings.HasSuffix(c[0], "  "+starText(difficulty("cave", ""))) ||
		!strings.HasPrefix(c[1], "果ての洞窟（99F） ") || !strings.Contains(c[1], "〜★") || !slices.Equal(c[len(c)-3:], []string{"問題を解く", "リプレイの続きを遊ぶ", "モンスター図鑑を見る"}) {
		t.Errorf("choices %q", c)
	}
	r = menuStep(t, m, 1)
	want := []string{"冒険に出る", "縛りを選んで冒険に出る", "シードを指定する", "説明を見る", "Bot の冒険を見る", "戻る"}
	if r.Prompt.Title != "はじまりの洞窟（30F）  シード s（版の照合なし）" || !slices.Equal(r.Prompt.Choices, want) {
		t.Fatalf("dungeon menu %+v", r.Prompt)
	}
	// Back to the dungeons, by 戻る or no choice (Shougo 2026-12-06:
	// やめる left the menus); no choice there leaves them.
	if r.Prompt.Cancel != menuBack {
		t.Errorf("cancel %q", r.Prompt.Cancel)
	}
	for _, a := range []any{6, nil} {
		if r = menuStep(t, m, a); r.Prompt == nil || !strings.HasPrefix(r.Prompt.Title, "ダンジョン（") || r.Prompt.Cancel != menuQuit {
			t.Fatalf("back to the dungeons (%v) %+v", a, r)
		}
		menuStep(t, m, 1)
	}
	m.dungeons()
	if r = menuStep(t, m, nil); r.Prompt != nil || r.Call != "" {
		t.Errorf("no dungeon %+v", r)
	}
	r = menuStep(t, m, 1)
	r = menuStep(t, m, 4)
	if r.Prompt.Title != "はじまりの洞窟（30F）" || !slices.Equal(r.Prompt.Choices, []string{"30階を目指す、持ち込みなしの素潜りダンジョン。", "30F： 深さ補正：11F から 5 階ごとに 敵のHP・攻撃 +12% ずつ", "戻る"}) {
		t.Errorf("description %+v", r.Prompt)
	}
	// The challenges of the 30 floors, asked first: 縛りなし too.
	r = menuStep(t, m, 1)
	menuStep(t, m, 2)
	r = menuStep(t, m, 2)
	if r.Prompt.Title != "はじまりの洞窟・30Fの縛り" || r.Prompt.Choices[0] != "縛りなし" || !strings.HasPrefix(r.Prompt.Choices[1], "合成なし：") || r.Prompt.Choices[len(r.Prompt.Choices)-1] != "戻る" {
		t.Fatalf("challenges %q", r.Prompt.Choices)
	}
	if r = menuStep(t, m, len(r.Prompt.Choices)); !strings.HasSuffix(r.Prompt.Title, "のコース") {
		t.Fatalf("戻る from challenges %+v", r.Prompt)
	}
	r = menuStep(t, m, 2)
	low := slices.IndexFunc(r.Prompt.Choices, func(c string) bool { return strings.HasPrefix(c, "最大HP ? 以下") })
	menuStep(t, m, 0)
	if r = menuStep(t, m, 0); r.Prompt.Choices[0] != "冒険に出る" {
		t.Fatalf("back from the courses %+v", r.Prompt)
	}
	menuStep(t, m, 2)
	menuStep(t, m, 2)
	r = menuStep(t, m, low+1)
	if !r.Prompt.Input || r.Prompt.Title != "最大HP ? 以下（? に入れる数）" {
		t.Fatalf("number %+v", r.Prompt)
	}
	// Cancelled, or not a number: the challenges again.
	if r = menuStep(t, m, nil); r.Prompt == nil || r.Prompt.Input {
		t.Fatalf("cancelled %+v", r)
	}
	menuStep(t, m, low+1)
	if r = menuStep(t, m, "x"); r.Prompt == nil || r.Prompt.Input {
		t.Fatalf("not a number %+v", r)
	}
	menuStep(t, m, low+1)
	r = menuStep(t, m, "80")
	if r.Call != menuStart || r.Options["dungeon"] != "cave" || r.Options["challenge"] != "lowhp" ||
		r.Options["challenge_number"] != 80 || r.Options["course"] != nil || r.Options["seed"] != "s" {
		t.Errorf("start %+v", r)
	}
}

// TestMenuSeed: the seed typed is that of a run, of one with a challenge and
// of a bot's; an empty text or another dungeon forgets it.
func TestMenuSeed(t *testing.T) {
	m, _, err := newMenu(MenuOptions{Mode: "start"}, LastRun{State: "none"})
	if err != nil {
		t.Fatal(err)
	}
	const plain, seeded = "はじまりの洞窟（30F）", "はじまりの洞窟（30F）  シード 12345（版の照合なし）"
	menuStep(t, m, 1)
	r := menuStep(t, m, 3)
	if r.Prompt == nil || !r.Prompt.Input || r.Prompt.Title != "シード（空ならランダム）" || r.Prompt.Default != "" {
		t.Fatalf("seed %+v", r.Prompt)
	}
	// (Pasted, with spaces around it.)
	if r = menuStep(t, m, " 12345\t\n"); r.Prompt == nil || r.Prompt.Title != seeded {
		t.Fatalf("seed typed %+v", r.Prompt)
	}
	menuStep(t, m, 1)
	if r = menuStep(t, m, 2); r.Call != menuStart || r.Options["seed"] != "12345" || r.Options["dungeon"] != "cave" || r.Options["course"] != nil {
		t.Errorf("start %+v", r)
	}
	m.dungeonMenu(menuDungeonOf(t, "cave"))
	menuStep(t, m, 2)
	menuStep(t, m, 1)
	if r = menuStep(t, m, 2); r.Call != menuStart || r.Options["seed"] != "12345" || r.Options["challenge"] == nil || r.Options["course"] != "10f" {
		t.Errorf("challenge %+v", r)
	}
	m.dungeonMenu(menuDungeonOf(t, "cave"))
	menuStep(t, m, 5)
	menuStep(t, m, 1)
	if r = menuStep(t, m, 1); r.Call != menuWatchBot || r.Options["seed"] != "12345" {
		t.Errorf("bot %+v", r)
	}
	// Cancelled, it stays; asked again, it is there to change.
	m.dungeonMenu(menuDungeonOf(t, "cave"))
	if r = menuStep(t, m, 3); r.Prompt.Default != "12345" {
		t.Errorf("default %+v", r.Prompt)
	}
	if r = menuStep(t, m, nil); r.Prompt.Title != seeded {
		t.Errorf("cancelled %+v", r.Prompt)
	}
	menuStep(t, m, 3)
	if r = menuStep(t, m, ""); r.Prompt.Title != plain {
		t.Errorf("empty %+v", r.Prompt)
	}
	menuStep(t, m, 3)
	menuStep(t, m, "12345")
	menuStep(t, m, 0)
	menuStep(t, m, 1)
	menuStep(t, m, 1)
	if r = menuStep(t, m, 1); r.Call != menuStart || r.Options["seed"] != nil {
		t.Errorf("another dungeon %+v", r)
	}
	// A dungeon with courses: the course asked shows the seed too.
	m.dungeonMenu(menuDungeonOf(t, "far"))
	menuStep(t, m, 3)
	menuStep(t, m, "12345")
	if r = menuStep(t, m, 1); r.Prompt == nil || !strings.HasSuffix(r.Prompt.Title, "  シード 12345（版の照合なし）のコース") {
		t.Errorf("courses %+v", r)
	}
	if r = menuStep(t, m, 1); r.Call != menuStart || r.Options["seed"] != "12345" || r.Options["course"] == nil {
		t.Errorf("start of a course %+v", r)
	}
}

// menuDungeonOf is the dungeon id of the menus.
func menuDungeonOf(t *testing.T, id string) menuDungeon {
	t.Helper()
	d, err := loadDungeon(id)
	if err != nil {
		t.Fatal(err)
	}
	return menuDungeon{id: id, d: d}
}

// TestMenuCourseStars: the courses of a dungeon, each with its stars before
// its description.
func TestMenuCourseStars(t *testing.T) {
	m, _, err := newMenu(MenuOptions{Mode: "start"}, LastRun{State: "none"})
	if err != nil {
		t.Fatal(err)
	}
	menuStep(t, m, 2)
	r := menuStep(t, m, 1)
	if r.Prompt.Title != "果ての洞窟（99F）のコース" {
		t.Fatalf("courses %+v", r.Prompt)
	}
	i := slices.IndexFunc(r.Prompt.Choices, func(c string) bool { return strings.HasPrefix(c, "99F（99F） ") })
	if i < 0 || !strings.Contains(r.Prompt.Choices[i], "  "+starText(difficulty("far", "99f"))+"：99階を目指す。") {
		t.Errorf("choices %q", r.Prompt.Choices)
	}
	if r = menuStep(t, m, i+1); r.Call != menuStart || r.Options["course"] != "99f" {
		t.Errorf("start %+v", r)
	}
}

// TestMenuBotsProblems: a bot to watch; the problems, and back.
func TestMenuBotsProblems(t *testing.T) {
	m, _, err := newMenu(MenuOptions{Mode: "start"}, LastRun{State: "none"})
	if err != nil {
		t.Fatal(err)
	}
	menuStep(t, m, 1)
	menuStep(t, m, 5)
	r := menuStep(t, m, 2)
	if r.Prompt.Title != "Bot" || len(r.Prompt.Choices) != 4 || r.Prompt.Choices[3] != "戻る" {
		t.Fatalf("bots %+v", r.Prompt)
	}
	if r = menuStep(t, m, 4); r.Prompt.Title != "はじまりの洞窟（30F）" {
		t.Fatalf("back from the bots %+v", r.Prompt)
	}
	menuStep(t, m, 5)
	menuStep(t, m, 2)
	if r = menuStep(t, m, nil); r.Prompt.Title != "はじまりの洞窟（30F）" {
		t.Fatalf("no bot %+v", r.Prompt)
	}
	menuStep(t, m, 5)
	menuStep(t, m, 2)
	if r = menuStep(t, m, 2); r.Call != menuWatchBot || r.Options["style"] != "reckless" || r.Options["dungeon"] != "cave" || r.Options["course"] != nil {
		t.Errorf("bot %+v", r)
	}

	m, r, _ = newMenu(MenuOptions{Mode: "start", DataDir: t.TempDir()}, LastRun{State: "none"})
	r = menuStep(t, m, len(r.Prompt.Choices)-2)
	if r.Prompt.Title != "問題集" || r.Prompt.Choices[0] != "はじめての問題（0/8）" {
		t.Fatalf("problem sets %+v", r.Prompt)
	}
	if r = menuStep(t, m, len(r.Prompt.Choices)); !strings.HasPrefix(r.Prompt.Title, "ダンジョン（") {
		t.Fatalf("back from the problem sets %+v", r.Prompt)
	}
	menuStep(t, m, len(r.Prompt.Choices)-2)
	r = menuStep(t, m, 1)
	if c := r.Prompt.Choices; c[len(c)-1] != "戻る" {
		t.Fatalf("problems %q", c)
	}
	if r = menuStep(t, m, len(r.Prompt.Choices)); r.Prompt.Title != "問題集" {
		t.Fatalf("戻る %+v", r.Prompt)
	}
	r = menuStep(t, m, 1)
	if r = menuStep(t, m, 0); r.Prompt.Title != "問題集" {
		t.Fatalf("back %+v", r.Prompt)
	}
	menuStep(t, m, 1)
	if r = menuStep(t, m, 2); r.Call != menuStart || r.Options["problem"] != "basics/02" {
		t.Errorf("problem %+v", r)
	}
}

// TestMenuLastRun: the run left behind, resumed or not; one that cannot
// be, saved first; a dungeon given starts at once; continue.
func TestMenuLastRun(t *testing.T) {
	last := LastRun{State: "suspended", Name: "はじまりの洞窟", Depth: 3, Turn: 120, Time: "0:05"}
	m, r, _ := newMenu(MenuOptions{Mode: "start", Options: map[string]any{"dungeon": "cave"}}, last)
	if r.Prompt.Title != "中断した冒険があります（はじまりの洞窟 3F  120ターン  0:05）" {
		t.Errorf("suspended %q", r.Prompt.Title)
	}
	if r := menuStep(t, m, 1); r.Call != menuResume {
		t.Errorf("resume %+v", r)
	}
	m, _, _ = newMenu(MenuOptions{Mode: "start", Options: map[string]any{"dungeon": "cave"}}, last)
	if r := menuStep(t, m, 2); r.Call != menuStart || r.Options["dungeon"] != "cave" {
		t.Errorf("new run %+v", r)
	}

	broken := LastRun{State: "broken", Name: "user/mycave", Reason: reasonNoDungeon, Error: "no such dungeon"}
	m, r, _ = newMenu(MenuOptions{Mode: "start"}, broken)
	if r.Prompt.Title != "再開できない冒険があります（user/mycave：ダンジョンがない）" || r.Message != "no such dungeon" {
		t.Errorf("broken %+v", r)
	}
	if r = menuStep(t, m, 1); r.Call != menuSaveReplay {
		t.Fatalf("save %+v", r)
	}
	if r = menuStep(t, m, true); r.Prompt == nil || !strings.HasPrefix(r.Prompt.Title, "ダンジョン") {
		t.Errorf("after saving %+v", r)
	}

	m, r, _ = newMenu(MenuOptions{Mode: "continue", Options: map[string]any{"from": "f"}}, last)
	if !slices.Equal(r.Prompt.Choices, []string{"捨てて続きを遊ぶ", "やめる"}) {
		t.Errorf("continue %q", r.Prompt.Choices)
	}
	if r = menuStep(t, m, 1); r.Call != menuContinue || r.Options["from"] != "f" {
		t.Errorf("continued %+v", r)
	}
	if _, r, _ = newMenu(MenuOptions{Mode: "continue"}, LastRun{State: "none"}); r.Call != menuContinue {
		t.Errorf("continue at once %+v", r)
	}
}

// TestMenuAnswer: the answers of the Vim script.
func TestMenuAnswer(t *testing.T) {
	for _, c := range []struct {
		a      any
		choice int
		text   string
		ok     bool
	}{
		{int64(2), 1, "", true}, {uint64(1), 0, "", true}, {int64(0), -1, "", true}, {int64(-1), -1, "", true},
		{float64(3), 2, "", true}, {"80", -1, "80", true}, {nil, -1, "", false}, {true, -1, "", true},
	} {
		choice, text, ok := menuAnswer(c.a)
		if choice != c.choice || text != c.text || ok != c.ok {
			t.Errorf("%#v: %d %q %v", c.a, choice, text, ok)
		}
	}
}

// TestMenuZukan: the book of the monsters, after the problems.
func TestMenuZukan(t *testing.T) {
	m, r, err := newMenu(MenuOptions{Mode: "start"}, LastRun{State: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if r = menuStep(t, m, len(r.Prompt.Choices)); r.Call != menuZukan || r.Prompt != nil {
		t.Errorf("%+v", r)
	}
	// Left, the dungeons again (Shougo 2026-12-30).
	if r = menuStep(t, m, true); r.Prompt == nil || !strings.HasPrefix(r.Prompt.Title, "ダンジョン") {
		t.Errorf("after the book %+v", r)
	}
}
