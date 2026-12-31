package rogue

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// testCourse is a course of the cave from 11F to 20F.
const testCourse = `# a course
コース	中層
説明	11F から 20F まで。
階	11
突破	20
レベル	10
HP	60/60
識別	yakusou
持ち物	yakusou
持ち物	ookiionigiri
`

// TestCourse: a course starts on its floor with the player as it says,
// and is cleared on its last floor; its floors are its own.
func TestCourse(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "mid", testCourse)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "中層" || c.Start != 11 || c.End != 20 || c.Floors() != "11〜20F" {
		t.Fatalf("%+v", c)
	}
	dc := d.WithCourse(c)
	if dc.Floors != 20 || dc.Hash == d.Hash || dc.Name != d.Name+"・中層" || d.Floors != 30 {
		t.Fatalf("floors %d, hash %s (%s), name %q", dc.Floors, dc.Hash, d.Hash, dc.Name)
	}
	g := NewGame(dc, "course")
	if g.Depth != 11 || g.PlayerLevel != 10 || g.HP != 60 || g.MaxHP != 60 || len(g.Inventory) != 2 {
		t.Fatalf("%dF, level %d, HP %d/%d, %d items", g.Depth, g.PlayerLevel, g.HP, g.MaxHP, len(g.Inventory))
	}
	if g.EXP != g.levelEXP(10) || g.EXP == 0 {
		t.Errorf("EXP %d at level 10", g.EXP)
	}
	if !g.identified["yakusou"] || g.identified["otogiri"] {
		t.Error("the items known not as the course says")
	}
	// The last floor: the stairs clear it.
	g.Depth = 20
	g.Player = g.Stairs
	if err := g.Do("stairs", nil); err != nil {
		t.Fatal(err)
	}
	if !g.Cleared || !strings.Contains(g.Over, "20F") {
		t.Errorf("cleared %v: %q", g.Cleared, g.Over)
	}
	// From 1F, the 30F of a dungeon of more: 3 lines.
	short, err := ParseCourse(d, "short", "コース\t10F まで\n突破\t10\n")
	if err != nil || short.Start != 1 || short.End != 10 || short.Floors() != "10F" {
		t.Errorf("%+v, %v", short, err)
	}
	if g := NewGame(d.WithCourse(short), "short"); g.Depth != 1 || g.Dungeon.Floors != 10 {
		t.Errorf("%dF of %d", g.Depth, g.Dungeon.Floors)
	}
}

// TestCourseErrors: what a course may not say.
func TestCourseErrors(t *testing.T) {
	d := cave()
	for _, tc := range []struct{ name, text, want string }{
		{"no name", "階\t3\n", "コース"},
		{"a terrain", "コース\tx\n地形\n#.#\n", "地形"},
		{"a line of a scene", "コース\tx\n敵\t1,1 nezumi1\n", "not a line of a course"},
		{"a floor out", "コース\tx\n階\t31\n", "a floor of 1 to 30"},
		{"the end before the start", "コース\tx\n階\t10\n突破\t5\n", "before"},
		{"an unknown item", "コース\tx\n持ち物\tnothing\n", "持ち物"},
	} {
		if _, err := ParseCourse(d, "x", tc.text); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// TestCourseLoaded: the courses of a dungeon are its courses/*.txt, by
// name, and a wrong one is an error of the dungeon.
func TestCourseLoaded(t *testing.T) {
	m := copyFS(t)
	m["courses/b.txt"] = &fstest.MapFile{Data: []byte("コース\tB\n突破\t5\n")}
	m["courses/a.txt"] = &fstest.MapFile{Data: []byte(testCourse)}
	d, err := LoadDungeon(m, "cave")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Courses) != 2 || d.Courses[0].ID != "a" || d.Course("b").End != 5 || d.Course("c") != nil {
		t.Fatalf("%+v", d.Courses)
	}
	// Not in the hash of the dungeon: its runs stay.
	if d.Hash != cave().Hash {
		t.Errorf("hash %s, not %s", d.Hash, cave().Hash)
	}
	m["courses/c.txt"] = &fstest.MapFile{Data: []byte("階\t3\n")}
	if _, err := LoadDungeon(m, "cave"); err == nil || !strings.Contains(err.Error(), "courses/c.txt") {
		t.Errorf("a wrong course: %v", err)
	}
}

// TestCourseKept: the replay keeps the course as written, and replays the
// run with it; the record has its name.
func TestCourseKept(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "mid", testCourse)
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d.WithCourse(c), "kept")
	path := filepath.Join(t.TempDir(), "r.replay")
	rec, err := NewRecorder(path, g)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"wait", "wait"} {
		if err := g.Do(a, nil); err != nil {
			t.Fatal(err)
		}
		if err := rec.Action(g.PlayTime(), a, nil, g.takeEvents()); err != nil {
			t.Fatal(err)
		}
	}
	rec.Close()
	rp, err := ReadReplay(path)
	if err != nil || rp.CourseID != "mid" || rp.CourseText != testCourse {
		t.Fatalf("replay: %q, %v", rp.CourseID, err)
	}
	g2, err := rp.Play(d, len(rp.Actions))
	if err != nil || g2.Depth != 11 || g2.Turn != g.Turn || g2.Dungeon.Floors != 20 {
		t.Fatalf("replayed: %v", err)
	}
	records := filepath.Join(t.TempDir(), "records.tsv")
	g.Over, g.Ended = "x", g.Started
	if err := appendRecord(records, recordOf(g)); err != nil {
		t.Fatal(err)
	}
	rs, err := readRecords(records)
	if err != nil || len(rs) != 1 || rs[0].Course != "中層" {
		t.Fatalf("records %+v, %v", rs, err)
	}
	lines := strings.Join(recordLines(rs, map[string]string{"cave": "洞窟"}), "\n")
	if !strings.Contains(lines, "洞窟・中層 11F") {
		t.Errorf("%s", lines)
	}
}

// TestMenuCourses: a dungeon with courses is played on one of them
// (Shougo 2026-12-06): with one, 冒険に出る starts it, and a challenge is
// asked on it; with more, the course is asked first. One with none
// starts as it is.
func TestMenuCourses(t *testing.T) {
	m := &menu{opts: MenuOptions{Options: map[string]any{}}}
	plain := new(Dungeon)
	*plain = *cave()
	plain.Courses, plain.NoCourse = nil, ""
	m.dungeonMenu(menuDungeon{"cave", plain, nil})
	if r, err := m.answer(0, "", true); err != nil || r.Call != menuStart || r.Options["course"] != nil {
		t.Errorf("without courses: %+v, %v", r, err)
	}
	d := *plain
	c, err := ParseCourse(&d, "mid", testCourse)
	if err != nil {
		t.Fatal(err)
	}
	d.Courses = []*Course{c}
	e := menuDungeon{"cave", &d, nil}
	want := []string{"冒険に出る", "縛りを選んで冒険に出る", "シードを指定する", "説明を見る", "Bot の冒険を見る", "戻る"}
	if r := m.dungeonMenu(e); !slices.Equal(r.Prompt.Choices, want) {
		t.Fatalf("%q", r.Prompt.Choices)
	}
	// One course: the run on it.
	if r, err := m.answer(0, "", true); err != nil || r.Call != menuStart || r.Options["course"] != "mid" || r.Options["dungeon"] != "cave" {
		t.Errorf("%+v, %v", r, err)
	}
	// A challenge on it, none first; cancelled, back to the dungeon.
	m.dungeonMenu(e)
	r, err := m.answer(1, "", true)
	if err != nil || r.Prompt == nil || r.Prompt.Choices[0] != "縛りなし" || len(r.Prompt.Choices) != len(d.Challenges)+2 ||
		!strings.Contains(r.Prompt.Title, "中層") {
		t.Fatalf("%+v, %v", r.Prompt, err)
	}
	j := slices.IndexFunc(d.Challenges, func(c *Challenge) bool { return c.Ask == "" })
	r, err = m.answer(j+1, "", true)
	if err != nil || r.Call != menuStart || r.Options["course"] != "mid" || r.Options["challenge"] != d.Challenges[j].ID {
		t.Errorf("%+v, %v", r, err)
	}
	m.dungeonMenu(e)
	m.answer(1, "", true)
	if r, _ = m.answer(-1, "", false); r.Prompt == nil || !slices.Equal(r.Prompt.Choices, want) {
		t.Errorf("%+v", r.Prompt)
	}
	// One that asks a number: the number, and then the run.
	k := slices.IndexFunc(d.Challenges, func(c *Challenge) bool { return c.Ask != "" })
	m.dungeonMenu(e)
	m.answer(1, "", true)
	if r, _ = m.answer(k+1, "", true); r.Prompt == nil || !r.Prompt.Input {
		t.Fatalf("%+v", r)
	}
	r, err = m.answer(0, "3", true)
	if err != nil || r.Call != menuStart || r.Options["course"] != "mid" || r.Options["challenge_number"] != 3 {
		t.Errorf("%+v, %v", r, err)
	}

	// Two courses: which, first.
	c2, err := ParseCourse(&d, "low", strings.Replace(testCourse, "中層", "下層", 1))
	if err != nil {
		t.Fatal(err)
	}
	d.Courses = []*Course{c, c2}
	m.dungeonMenu(e)
	r, err = m.answer(0, "", true)
	if err != nil || len(r.Prompt.Choices) != 3 || !strings.Contains(r.Prompt.Choices[0], "中層（11〜20F）") || r.Prompt.Choices[2] != "戻る" {
		t.Fatalf("%+v, %v", r.Prompt, err)
	}
	if r, err = m.answer(1, "", true); err != nil || r.Call != menuStart || r.Options["course"] != "low" || r.Options["challenge"] != nil {
		t.Errorf("%+v, %v", r, err)
	}
	// With a challenge: the course, then the challenge; cancelled, back
	// to the courses.
	m.dungeonMenu(e)
	m.answer(1, "", true)
	if r, _ = m.answer(0, "", true); r.Prompt == nil || r.Prompt.Choices[0] != "縛りなし" {
		t.Fatalf("%+v", r.Prompt)
	}
	if r, _ = m.answer(-1, "", false); r.Prompt == nil || !strings.Contains(r.Prompt.Title, "コース") {
		t.Errorf("%+v", r.Prompt)
	}
}

// TestNoCourse: a dungeon of コースなし is played on its courses, or as it is
// (Shougo 2026-12-31: the cave to 10F, and its 30 floors as they were), with
// the same floors as before the line and the courses were there.
func TestNoCourse(t *testing.T) {
	fsys := copyFS(t)
	hash := func(header string) string {
		t.Helper()
		fsys["header.txt"] = &fstest.MapFile{Data: []byte("名前\t洞窟\n階数\t30\n" + header)}
		d, err := LoadDungeon(fsys, "x")
		if err != nil {
			t.Fatal(err)
		}
		return d.Hash
	}
	before := hash("")
	fsys["courses/a.txt"] = &fstest.MapFile{Data: []byte("コース\tA\n突破\t10\n")}
	if got := hash("コースなし\t30階すべて。\n"); got != before {
		t.Errorf("the hash %s, %s before", got, before)
	}

	m := &menu{opts: MenuOptions{Options: map[string]any{}}}
	e := menuDungeonOf(t, "cave")
	m.dungeonMenu(e)
	r := menuStep(t, m, 1)
	if c := r.Prompt.Choices; len(c) != 3 || !strings.HasPrefix(c[0], "10F（10F）  ★") || !strings.HasPrefix(c[1], "30F（30F）  ★") ||
		!strings.HasSuffix(c[1], "：30階すべて。") {
		t.Fatalf("%q", c)
	}
	if r = menuStep(t, m, 2); r.Call != menuStart || r.Options["dungeon"] != "cave" || r.Options["course"] != nil {
		t.Errorf("without a course: %+v", r)
	}
	m.dungeonMenu(e)
	menuStep(t, m, 1)
	if r = menuStep(t, m, 1); r.Call != menuStart || r.Options["course"] != "10f" {
		t.Errorf("the course: %+v", r)
	}
	// Its last floor clears it.
	d, err := e.d.PlayCourse("10f")
	if err != nil || d.Floors != 10 {
		t.Errorf("%d floors, %v", d.Floors, err)
	}
	// A seed of the 30 floors, shared: no course is asked.
	m.seed, m.shared, m.course = "s", true, nil
	m.dungeonMenu(e)
	if r = menuStep(t, m, 1); r.Call != menuStart || r.Options["course"] != nil {
		t.Errorf("a shared seed: %+v", r)
	}
}

// TestCourseSupply: 支給 最初 gives items as the run starts, 支給 毎階 on
// each floor, the items from the floor before gone; the same for the same
// seed, whatever was done; known and not cursed as it says.
func TestCourseSupply(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "s", "コース\tやりくり\n階\t3\n持ち物\tyakusou\n支給\t最初\t床\t4\t識別 呪いなし\n支給\t毎階\t床\t3\n")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d.WithCourse(c), "supply")
	// (Money of the table goes to the gold, arrows join their kind: 8
	// items at most, the floors changing with the data.)
	if n := len(g.Inventory); n > 8 || n < 6 {
		t.Fatalf("%d items on the first floor", n)
	}
	known := 0
	for _, it := range g.Inventory {
		if !g.unknown(it) {
			known++
		}
	}
	// (The 3 of 毎階 and the 薬草 may be unknown; those of 識別 are
	// known, but money went to the gold.)
	if len(g.Inventory)-known > 4 {
		t.Errorf("%d known of %d", known, len(g.Inventory))
	}
	again := NewGame(d.WithCourse(c), "supply")
	for i, it := range g.Inventory {
		if again.Inventory[i].Def != it.Def || again.Inventory[i].Upgrade != it.Upgrade {
			t.Fatalf("item %d: %s, then %s", i, it.Def.ID, again.Inventory[i].Def.ID)
		}
	}
	first := slices.Clone(g.Inventory)
	g.Player = g.Stairs
	if err := g.Do("stairs", nil); err != nil {
		t.Fatal(err)
	}
	// (Money of the table goes to the gold.)
	if g.Depth != 4 || len(g.Inventory) == 0 || len(g.Inventory) > 3 {
		t.Fatalf("%dF, %d items", g.Depth, len(g.Inventory))
	}
	for _, it := range g.Inventory {
		if slices.Contains(first, it) {
			t.Errorf("%s from the floor before", it.Def.ID)
		}
	}
	// Not cursed, by many draws.
	nc, err := ParseCourse(d, "nc", "コース\tx\n支給\t最初\t床\t20\t呪いなし\n")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		for _, it := range NewGame(d.WithCourse(nc), fmt.Sprint(i)).Inventory {
			if it.Cursed {
				t.Fatalf("%s cursed", it.Def.ID)
			}
		}
	}
	for _, bad := range []string{"支給\t最後\t床\t3", "支給\t最初\tなし\t3", "支給\t最初\t床\t0", "支給\t最初\t床\t3\t祝福", "支給\t最初\t草\t1\t種類=武器"} {
		if _, err := ParseCourse(d, "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}

// TestCourseFloorItems: 床の道具 sets the items lying on a floor; none
// with 0, nor guaranteed ones (but those of a monster house or a shop).
func TestCourseFloorItems(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "f", "コース\tx\n床の道具\t0\n")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 30 {
		g := NewGame(d.WithCourse(c), fmt.Sprint(i))
		for _, it := range g.Items {
			if g.House >= 0 && g.House == g.Level.RoomAt(it.Pos) || g.inShop(it.Pos) {
				continue
			}
			t.Fatalf("seed %d: %s on the floor", i, it.Def.ID)
		}
	}
	c, err = ParseCourse(d, "f", "コース\tx\n床の道具\t20-20\n")
	if err != nil {
		t.Fatal(err)
	}
	if g := NewGame(d.WithCourse(c), "many"); len(g.Items) < 20 {
		t.Errorf("%d items", len(g.Items))
	}
	for _, bad := range []string{"床の道具\t-1", "床の道具\t3-2", "床の道具\tx", "床の道具\t1\t2"} {
		if _, err := ParseCourse(d, "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}

// TestCourseSupplyEquip: 支給 装備 wears a weapon, a shield and up to two
// bracelets drawn, one of each, known.
func TestCourseSupplyEquip(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "e", "コース\tx\n支給\t最初\t床\t20\t装備\n")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		g := NewGame(d.WithCourse(c), fmt.Sprint(i))
		worn := map[Category]int{}
		has := map[Category]bool{}
		for _, it := range g.Inventory {
			has[it.Def.Category] = true
			if it.Equipped {
				worn[it.Def.Category]++
				if it.Def.Category != CategoryBracelet && !it.Known {
					t.Errorf("%s worn, not known", it.Def.ID)
				}
			}
		}
		for _, cat := range []Category{CategoryWeapon, CategoryShield} {
			if has[cat] && worn[cat] != 1 {
				t.Errorf("seed %d: %d %s worn", i, worn[cat], cat)
			}
		}
		if worn[CategoryBracelet] > maxBracelets {
			t.Errorf("seed %d: %d bracelets", i, worn[CategoryBracelet])
		}
	}
}

// TestAllKnown: with rules.txt 道具の識別 済み, every kind is known from
// the start, and every item made, its upgrade value and curse too.
func TestAllKnown(t *testing.T) {
	d := *cave()
	d.Rules.AllKnown = true
	g := NewGame(&d, "known")
	for _, def := range d.Items {
		if !g.identified[def.ID] {
			t.Fatalf("%s not identified", def.ID)
		}
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		it := g.newItem(rng, Point{})
		if g.unknown(it) {
			t.Fatalf("%s unknown", it.Def.ID)
		}
	}
}

// TestBuiltinCourses: the courses of 奈落 load, from the floors they say;
// 深層から starts with the HP of its level and its gear worn; やりくり
// gives a weapon or a shield worn and nothing lies on its floors; 物忘れ,
// based on 奈落, has none of them.
func TestBuiltinCourses(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		id         string
		start, end int
	}{{"from31", 31, 50}, {"to30", 1, 30}, {"yarikuri", 1, 30}} {
		if c := d.Course(w.id); c == nil || c.Start != w.start || c.End != w.end {
			t.Fatalf("%s: %+v", w.id, c)
		}
	}
	g := NewGame(d.WithCourse(d.Course("from31")), "b")
	if g.Depth != 31 || g.PlayerLevel != 16 || g.MaxHP < 100 || g.HP != g.MaxHP {
		t.Errorf("%dF, level %d, HP %d/%d", g.Depth, g.PlayerLevel, g.HP, g.MaxHP)
	}
	if g.equipped(CategoryWeapon) == nil || g.equipped(CategoryShield) == nil {
		t.Error("not armed")
	}
	for _, id := range []string{"ookiionigiri", "otogiri", "yakusou"} {
		if !g.identified[id] {
			t.Errorf("%s not identified", id)
		}
	}
	// やりくり: a weapon and a shield worn and known, on each floor (Muse's
	// play: two shields, one left unworn).
	for i := range 10 {
		g = NewGame(d.WithCourse(d.Course("yarikuri")), fmt.Sprint(i))
		for _, c := range []Category{CategoryWeapon, CategoryShield} {
			if it := g.equipped(c); it == nil || g.unknown(it) {
				t.Errorf("seed %d: %s %v", i, c, it)
			}
		}
		if slices.ContainsFunc(g.Inventory, g.unknown) {
			t.Errorf("seed %d: an item not known", i)
		}
	}
	for _, it := range g.Items {
		if !g.inShop(it.Pos) && (g.House < 0 || g.House != g.Level.RoomAt(it.Pos)) {
			t.Errorf("%s on the floor", it.Def.ID)
		}
	}
	f, err := LoadBuiltin("forget")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Courses) != 0 {
		t.Errorf("物忘れ: %d courses", len(f.Courses))
	}
}

// TestBotUsesUp: on the stairs of a course whose items are gone on the
// floor below, the bot uses what raises what stays: it eats (full too),
// drinks a known grass of HP (hurt or not) and one that does no harm,
// puts the rest in a known pot of 換金 (not drinking a grass of
// confusion); then it goes down,
// and the money in the pot goes to the purse. On a dungeon that keeps
// them, it goes down.
func TestBotUsesUp(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "y", "コース\tx\n支給\t毎階\t床\t1\n")
	if err != nil {
		t.Fatal(err)
	}
	g, _ := roomGame(t, 6, 3)
	g.Dungeon = d.WithCourse(c)
	g.Stairs = g.Player
	item := func(id string) *Item {
		g.identified[id] = true
		def := d.Item(id)
		return &Item{Def: def, Glyph: def.Glyph, Charges: 3}
	}
	onigiri, yakusou, gedoku, kankin, katana := item("onigiri"), item("yakusou"), item("gedoku"), item("kankin"), item("katana")
	g.Inventory = []*Item{onigiri, yakusou, gedoku, kankin, katana}
	b := NewBot(BotCareful, 0)
	uses := func(it *Item, command string) bool {
		a, _ := b.toStairs(g)
		return a == "inventory" && len(b.plan) >= 2 && b.plan[0].item == it && b.plan[1].label == command
	}
	// Full: the stomach grows.
	if !uses(onigiri, commandEat) {
		t.Errorf("full: %+v", b.plan)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == onigiri })
	if !uses(yakusou, commandDrink) {
		t.Errorf("at full HP: %+v", b.plan)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == yakusou })
	// The grass of 解毒: it fills a little.
	if !uses(gedoku, commandDrink) {
		t.Errorf("a grass: %+v", b.plan)
	}
	g.Inventory = slices.DeleteFunc(g.Inventory, func(it *Item) bool { return it == gedoku })
	// Not one that confuses.
	g.Inventory = append(g.Inventory, item("konran"))
	if !uses(kankin, commandPutIn) {
		t.Errorf("cash: %+v", b.plan)
	}
	g.putIn(kankin, g.Inventory[len(g.Inventory)-1])
	g.putIn(kankin, katana)
	g.putIn(kankin, item("bokutou"))
	if a, args := b.toStairs(g); a != "stairs" {
		t.Errorf("pot full: %s %v", a, args)
	}
	gold := g.Gold
	cash := 0
	for _, it := range kankin.Contents {
		cash += it.Amount
	}
	if err := g.Do("stairs", nil); err != nil {
		t.Fatal(err)
	}
	// (And what the new floor gives.)
	if cash == 0 || g.Gold < gold+cash {
		t.Errorf("gold %d, then %d (%d in the pot)", gold, g.Gold, cash)
	}
	g.Stairs = g.Player
	g.Fullness = 1
	g.Inventory = []*Item{item("onigiri")}
	g.Dungeon = d
	if a, args := b.toStairs(g); a != "stairs" {
		t.Errorf("no course: %s %v", a, args)
	}
}

// TestFullnessGrows: food eaten full makes the stomach bigger by its 回数
// (an onigiri 3, not a rotten one), and a grass drunk fills 5 (Shougo
// 2026-12-06, as in Shiren).
func TestFullnessGrows(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	d := g.Dungeon
	eat := func(id string) {
		def := d.Item(id)
		it := &Item{Def: def, Glyph: def.Glyph}
		g.Inventory = append(g.Inventory, it)
		g.useItem(it)
	}
	max := g.MaxFullness
	g.Fullness = max
	eat("onigiri")
	if g.MaxFullness != max+3 || g.Fullness != g.MaxFullness {
		t.Errorf("onigiri full: %d/%d", g.Fullness, g.MaxFullness)
	}
	g.Fullness = 10
	eat("onigiri")
	if g.MaxFullness != max+3 {
		t.Errorf("onigiri hungry: %d", g.MaxFullness)
	}
	g.Fullness = g.MaxFullness
	eat("kusatta")
	if g.MaxFullness != max+3 {
		t.Errorf("rotten: %d", g.MaxFullness)
	}
	g.Fullness = 20
	eat("gedoku")
	if g.Fullness != 25 {
		t.Errorf("grass: %d", g.Fullness)
	}
}

// TestGiantOnigiri: the giant onigiri fills the stomach, and eaten full
// makes it 5 bigger; rarer than the big one, less so in shops.
func TestGiantOnigiri(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	d := g.Dungeon
	def := d.Item("kyodaionigiri")
	g.MaxFullness, g.Fullness = 150, 1
	it := &Item{Def: def, Glyph: def.Glyph}
	g.Inventory = append(g.Inventory, it)
	g.useItem(it)
	if g.Fullness != 150 || g.MaxFullness != 150 {
		t.Errorf("hungry: %d/%d", g.Fullness, g.MaxFullness)
	}
	it = &Item{Def: def, Glyph: def.Glyph}
	g.Inventory = append(g.Inventory, it)
	g.useItem(it)
	if g.Fullness != 155 || g.MaxFullness != 155 {
		t.Errorf("full: %d/%d", g.Fullness, g.MaxFullness)
	}
	weight := func(table, id string) int {
		for _, r := range d.ItemTable(table).Items {
			if r.ID == id {
				return r.Weight
			}
		}
		return 0
	}
	for _, table := range []string{"床", "よろず"} {
		giant, big := weight(table, "kyodaionigiri"), weight(table, "ookiionigiri")
		if giant == 0 || giant*2 > big {
			t.Errorf("%s: giant %d, big %d", table, giant, big)
		}
	}
	if weight("よろず", "kyodaionigiri")*weight("床", "ookiionigiri") <= weight("床", "kyodaionigiri")*weight("よろず", "ookiionigiri") {
		t.Error("not more in shops")
	}
}

// TestGogo: ゴーゴー洞窟 is the cave in 10 floors, every item known and
// none cursed; its courses go to 5F and 10F, with a weapon and a shield
// worn and a pot of 合成.
func TestGogo(t *testing.T) {
	d, err := LoadBuiltin("gogo")
	if err != nil {
		t.Fatal(err)
	}
	if d.Floors != 10 || !d.Rules.AllKnown || d.Rules.CurseGear != 0 || d.Rules.CurseItem != 0 {
		t.Fatalf("%d floors, rules %+v", d.Floors, d.Rules)
	}
	for _, w := range []struct {
		id  string
		end int
	}{{"5f", 5}, {"10f", 10}} {
		c := d.Course(w.id)
		if c == nil || c.End != w.end {
			t.Fatalf("%s: %+v", w.id, c)
		}
		for i := range 5 {
			g := NewGame(d.WithCourse(c), fmt.Sprint(i))
			if g.equipped(CategoryWeapon) == nil || g.equipped(CategoryShield) == nil ||
				!slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def.ID == "gousei" }) {
				t.Errorf("%s seed %d: %v", w.id, i, g.Inventory)
			}
			for _, it := range append(g.Inventory, g.Items...) {
				if g.unknown(it) || it.Cursed {
					t.Errorf("%s seed %d: %s unknown or cursed", w.id, i, it.Def.ID)
				}
			}
		}
	}
}

// TestCourseMonsterFloors: 敵の階 gives a floor of a course the monsters
// of a deeper floor of its dungeon (its last at most).
func TestCourseMonsterFloors(t *testing.T) {
	d := cave()
	c, err := ParseCourse(d, "m", "コース\tx\n突破\t10\n敵の階\t4\n")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGame(d.WithCourse(c), "m")
	for _, w := range [][2]int{{1, 4}, {5, 20}, {8, 30}, {10, 30}} {
		g.Depth = w[0]
		if f := g.monsterFloor(); f != w[1] {
			t.Errorf("%dF: the monsters of %dF", w[0], f)
		}
	}
	g.Dungeon = d
	if g.monsterFloor() != 10 {
		t.Errorf("no course: %d", g.monsterFloor())
	}
	for _, bad := range []string{"敵の階\t0", "敵の階\tx"} {
		if _, err := ParseCourse(d, "x", "コース\tx\n"+bad+"\n"); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}

// TestScaled: ゴーゴー洞窟 (縮尺 3, 敵の先行 6.5) reads the cave's
// tables 3 floors a floor: its floors as the cave's 3n-1, its items of
// the cave's 3n-2 to 3n, its monsters of the cave's 3n+4 to 3n+7 (30 at
// most); none of its own.
func TestScaled(t *testing.T) {
	cv := cave()
	d, err := LoadBuiltin("gogo")
	if err != nil {
		t.Fatal(err)
	}
	kinds := func(d *Dungeon, floors ...int) map[string]bool {
		m := map[string]bool{}
		for _, f := range floors {
			defs, _ := d.FloorKinds(f)
			for _, def := range defs {
				m[def.ID] = true
			}
		}
		return m
	}
	items := func(d *Dungeon, floors ...int) map[string]bool {
		m := map[string]bool{}
		for _, f := range floors {
			for _, r := range d.ItemTable("床").Items {
				if on(f, r.First, r.Last) {
					m[r.ID] = true
				}
			}
		}
		return m
	}
	for n := 1; n <= d.Floors; n++ {
		var fs []int
		for f := 3*n + 4; f <= 3*n+7; f++ {
			fs = append(fs, min(f, cv.Floors))
		}
		if got, want := kinds(d, n), kinds(cv, fs...); !maps.Equal(got, want) {
			t.Errorf("%dF: monsters %v, want %v", n, got, want)
		}
		if got, want := items(d, n), items(cv, 3*n-2, 3*n-1, 3*n); !maps.Equal(got, want) {
			t.Errorf("%dF: items %v, want %v", n, got, want)
		}
		if got, want := d.counts(n), cv.counts(3*n-1); got.MinMonster != want.MinMonster || got.MaxItem != want.MaxItem || got.House != want.House {
			t.Errorf("%dF: %+v, want %+v", n, got, want)
		}
	}
}

// TestEXPRate: ゴーゴー洞窟 (経験値の倍率 1/2) levels for half the cave's
// EXP.
func TestEXPRate(t *testing.T) {
	cv := cave()
	d, err := LoadBuiltin("gogo")
	if err != nil {
		t.Fatal(err)
	}
	for i, g := range d.Growth["普通"] {
		if want := max((cv.Growth["普通"][i].EXP+1)/2, 1); g.EXP != want || g.HP != cv.Growth["普通"][i].HP {
			t.Errorf("level %d: %+v, want EXP %d", g.Level, g, want)
		}
	}
}

// TestGogoFar: ゴーゴー果て is 果て's first 60 floors in 20, every item
// known and none cursed; its courses go to 10F and 20F, with a weapon
// and a shield worn and a pot of 合成; the monsters of its last floor
// are 果て's of 58F-60F.
func TestGogoFar(t *testing.T) {
	far, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	d, err := LoadBuiltin("gogofar")
	if err != nil {
		t.Fatal(err)
	}
	if d.Floors != 20 || !d.Rules.AllKnown || d.Rules.CurseGear != 0 {
		t.Fatalf("%d floors, rules %+v", d.Floors, d.Rules)
	}
	want := map[string]bool{}
	for f := 58; f <= 60; f++ {
		defs, _ := far.FloorKinds(f)
		for _, def := range defs {
			// (Not the monsters of 腕輪劣化: 果て only, weights.txt.)
			if !strings.HasPrefix(def.ID, "kudaki") {
				want[def.ID] = true
			}
		}
	}
	got := map[string]bool{}
	defs, _ := d.FloorKinds(20)
	for _, def := range defs {
		got[def.ID] = true
	}
	if !maps.Equal(got, want) {
		t.Errorf("20F: %v, want %v", got, want)
	}
	for _, id := range []string{"10f", "20f"} {
		c := d.Course(id)
		if c == nil {
			t.Fatalf("no course %s", id)
		}
		g := NewGame(d.WithCourse(c), "f")
		if g.equipped(CategoryWeapon) == nil || g.equipped(CategoryShield) == nil ||
			!slices.ContainsFunc(g.Inventory, func(it *Item) bool { return it.Def.ID == "gousei" }) {
			t.Errorf("%s: %v", id, g.Inventory)
		}
	}
}

// TestGogoFarGear: ゴーゴー果て makes more gear upgraded and none down
// (修正値), the scrolls of upgrade twice and the pots of 合成 three times
// as likely as in 果て (weights.txt).
func TestGogoFarGear(t *testing.T) {
	far, _ := LoadBuiltin("far")
	d, err := LoadBuiltin("gogofar")
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(d.Rules.Upgrades, func(u upgradeWeight) bool { return u.value < 0 && u.weight > 0 }) {
		t.Errorf("upgrades %v", d.Rules.Upgrades)
	}
	// (Of 10F: of 果て's 28F-30F.)
	weight := func(d *Dungeon, id string, floor int) int {
		for _, r := range d.ItemTable("床").Items {
			if r.ID == id && on(floor, r.First, r.Last) {
				return r.Weight
			}
		}
		return 0
	}
	for id, rate := range map[string]int{"ten": 2, "chi": 2, "gousei": 3} {
		// (果て's rows, read 3 floors a floor: the sum of 3.)
		if got, base := weight(d, id, 10), weight(far, id, 29); got != base*3*rate {
			t.Errorf("%s: %d, 果て %d", id, got, base)
		}
	}
}

// TestGogoNoIdentifying: the GoGo dungeons, whose items are known, have
// no scrolls nor pots of identifying, nor bracelets of 未知 (Shougo
// 2026-12-06), which their bases have.
func TestGogoNoIdentifying(t *testing.T) {
	for _, id := range []string{"cave", "far", "gogo", "gogofar"} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		gogo := strings.HasPrefix(id, "gogo")
		for _, table := range []string{"床", "よろず", "変化", "腕輪"} {
			tb := d.ItemTable(table)
			if tb == nil {
				continue
			}
			for _, r := range tb.Items {
				if (r.ID == "shikibetsu" || r.ID == "shikibetsutsubo" || r.ID == "michi") && r.Weight > 0 == gogo {
					t.Errorf("%s %s: %s %d", id, table, r.ID, r.Weight)
				}
			}
		}
		// Nor the one sure to be on the first floors (Shougo
		// 2026-12-06).
		if g := slices.ContainsFunc(d.Guaranteed, func(r FloorRow) bool { return r.ID == "shikibetsu" }); g == gogo {
			t.Errorf("%s: guaranteed %v", id, d.Guaranteed)
		}
		if !gogo && !d.Rules.AllKnown {
			found := false
			for _, r := range d.ItemTable("床").Items {
				found = found || r.ID == "shikibetsu"
			}
			if !found {
				t.Errorf("%s: no scroll of identifying", id)
			}
		}
	}
}

// TestGogoFar5: ゴーゴー果て・極 is 果て's 99 floors in 20, with ゴーゴー
// 果て's rules (元 gogofar), and a course of 20F (Shougo 2026-12-06).
func TestGogoFar5(t *testing.T) {
	d, err := LoadBuiltin("gogofar5")
	if err != nil {
		t.Fatal(err)
	}
	gf, _ := LoadBuiltin("gogofar")
	if d.Floors != 20 || d.Scale != 5 || !d.Rules.AllKnown || d.Tuning != "" || len(d.Courses) != 1 {
		t.Errorf("floors %d, scale %d, known %v, tuning %q, courses %d", d.Floors, d.Scale, d.Rules.AllKnown, d.Tuning, len(d.Courses))
	}
	// (Its own strengths: weaker than ゴーゴー果て's, Shougo 2026-12-06.)
	if d.Monster("kuma2").HP >= gf.Monster("kuma2").HP {
		t.Error("ゴーゴー果て's strengths")
	}
}

// TestCourseTables: a course with tables of its own (表) plays with them,
// the dungeon's name and ID kept: the 50F of 果て has monsters of rank 4
// on 45F, 果て itself none; its floors are those of the tables at most.
func TestCourseTables(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	rank4 := func(d *Dungeon, floor int) bool {
		for _, r := range d.MonsterRows {
			if r.First <= floor && floor <= r.Last && strings.HasSuffix(r.ID, "4") {
				return true
			}
		}
		return false
	}
	c := d.Course("50f")
	if c == nil || c.tables == nil {
		t.Fatalf("50f: %+v", c)
	}
	dc := d.WithCourse(c)
	if dc.ID != "far" || dc.Name != "果ての洞窟・50F" || dc.Floors != 50 || dc.Hash == d.Hash || len(dc.Courses) != len(d.Courses) {
		t.Errorf("%s %s %dF %s", dc.ID, dc.Name, dc.Floors, dc.Hash)
	}
	if !rank4(dc, 45) || rank4(d, 45) {
		t.Errorf("rank 4 on 45F: 50F %v, 99F %v", rank4(dc, 45), rank4(d, 45))
	}
	if d.Course("99f").tables != nil {
		t.Error("99F with tables")
	}
	// Of two directories, the files of the first are over those of the next:
	// やりくり has strengths of its own, and the monsters of the 50F.
	y := d.WithCourse(d.Course("yarikuri"))
	if !rank4(y, 45) {
		t.Error("yarikuri: not the tables of the 50F")
	}
	if own, theirs := y.Monster("nezumi1").HP, dc.Monster("nezumi1").HP; own <= theirs {
		t.Errorf("nezumi1: HP %d in yarikuri, %d in the 50F", own, theirs)
	}
	// Past its tables' floors, or no such directory: refused.
	for _, text := range []string{"コース\tx\n表\t50f\t60\n", "コース\tx\n表\tnone\t50\n", "コース\tx\n表\t50f\t50\n突破\t60\n"} {
		if _, err := ParseCourse(d, "x", text); err == nil {
			t.Errorf("%q: no error", text)
		}
	}
}
