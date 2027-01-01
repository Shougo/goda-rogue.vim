package rogue

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A course (コース, Shougo 2026-12-06) is a way to play a dungeon: from a
// floor (階, 1 by default) to one (突破, its last by default), the player
// as the lines of a state file say (debugstate.go: its level, HP,
// strength, fullness, money, the items known, the items carried and its
// states). The 30F of a dungeon of 50, or its 31F to 50F with the gear of
// a player of 31F, as the 地底の館 of Shiren 5. A course is a file of the
// directory courses of its dungeon (not of the dungeon it is based on):
//
//	コース	深層の入口
//	説明	31F から。
//	突破	50
//	階	31
//	レベル	25
//	持ち物	doutanuki +10 装備
//
// Its floors are not those of the dungeon with the same seed: the course
// is in the hash of its runs (WithCourse). A run's course is in its
// replay, as written, and its record.
//
// Its items may be fixed (持ち物) or drawn (支給, Shougo 2026-12-06: both,
// for a dungeon as the やりくり上手 of Shiren 6), from an item table of
// the dungeon (item_tables.txt) on the floor:
//
//	支給	最初	やりくり	12	識別 呪いなし
//	支給	毎階	やりくり	12	識別 呪いなし
//
// 最初 gives them as the run starts; 毎階 on each floor, where the items
// carried from the floor before are gone, but money (carried, or in a pot) to
// the purse (on the first, it gives them over what the player starts with).
// 識別: their kinds and numbers known; 呪いなし: none cursed; 装備: a weapon,
// a shield or a bracelet worn where none of its kind is (for a start with
// gear drawn); 強ければ装備: a weapon or a shield worn, with 識別 and
// 呪いなし, also in place of a weaker one (Shougo 2026-12-24: the bag of
// やりくり often had a stronger one than what was worn); 種類=武器: only the
// items of that category of the table. What does not fit in the inventory is
// not given; money adds to the gold.
//
// Items may be left out of what it gives (支給なし), and traps of its
// floors (罠なし), wherever they would be: those of a monster house, of a
// pillar, of a monster (Shougo 2026-12-24: nothing in やりくり that needs
// another floor to be of use, no trap that takes the items of the floor):
//
//	支給なし	seichouken gousei
//	罠なし	otoshiana fuuinwana
//
// So may enemies of its monster tables, those of monster houses too (敵なし;
// Shougo 2026-12-24: with nothing lying on the floors of やりくり, an item
// there was always a 化け子). One named by a 組 comes still:
//
//	敵なし	bake1 bake2
//
// The items lying on a floor may be fewer (床の道具, Shougo 2026-12-06),
// a number or min-max as 道具の数 of floors.txt; 0 for none:
//
//	床の道具	0
//
// Its floors may have the monsters of deeper ones of the dungeon (敵の階,
// Shougo 2026-12-06: a short course with the dungeon's monsters to its
// end), by how many floors of the dungeon a floor of the course is (nF has
// those of the dungeon's floor n times it, its last at most; a course that
// starts at 3F counts from 3, not from 1). The kinds of special monster
// houses go with them:
//
//	敵の階	2
//
// The items of an island are no more than it; with 0, there are no
// guaranteed items either (guaranteed_items.txt); those of a monster
// house, a shop or hidden ones are as they are.

// Course is a course of a dungeon.
type Course struct {
	// ID is the name of its file, without .txt.
	ID, Name, Description string
	// Stars is the difficulty its author gives it, in half stars (難しさ;
	// 0 for none: its dungeon's), as Dungeon.Stars.
	Stars int
	// Start is its first floor, End its last.
	Start, End int
	// Text is the file as written (the replay keeps it).
	Text  string
	lines []stateLine
	// Supplies are its 支給.
	Supplies []Supply
	// NoSupply are the IDs of the items its Supplies never give
	// (支給なし), NoTraps those of the traps its floors never have
	// (罠なし), NoMonsters those of the monsters left out of its monster
	// tables (敵なし).
	NoSupply, NoTraps, NoMonsters []string
	// Goods are weights added to those of items in its shops (店の品).
	Goods []FloorRow
	// MonsterFloors is how many floors of the dungeon's monster tables
	// a floor of the course is (敵の階, 1 without it): nF has the
	// monsters of the dungeon's floor n times it, wherever it starts.
	MonsterFloors int
	// dungeonFloors are the floors of its dungeon (monsterFloor).
	dungeonFloors int
	// tables is the dungeon of its own tables (表), nil for the
	// dungeon's: courseTables.
	tables *Dungeon
	// FloorItems is set by 床の道具: the items of a floor are from
	// MinFloorItem to MaxFloorItem, not as floors.txt says.
	FloorItems                 bool
	MinFloorItem, MaxFloorItem int
	// Allies are the companions the run starts with (仲間:
	// courseally.go).
	Allies []CourseAlly
	// enemySets are its sets of enemies (組, 組の数: enemyset.go).
	enemySets
}

// Supply is a line 支給 of a course: N items of an item table, on its
// first floor (Each false) or each floor.
type Supply struct {
	Each               bool
	Table              string
	N                  int
	Identify, NoCurses bool
	// Equip: a weapon, a shield or a bracelet is worn, where nothing
	// of its kind is (装備, Shougo 2026-12-06).
	Equip bool
	// Stronger: as Equip for a weapon or a shield, but in place of a
	// weaker one too (強ければ装備). Only of items known and not cursed:
	// what is worn tells nothing the player does not know.
	Stronger bool
	// Category, if set, is the only category drawn of the table (種類=,
	// Muse's play, 2026-12-06: two shields of 武具 left one unworn).
	Category Category
}

// parseSupply reads a line 支給 of a course of d.
func parseSupply(d *Dungeon, l stateLine) (Supply, error) {
	var s Supply
	if len(l.fields) < 3 {
		return s, errors.New("最初 or 毎階, an item table and a number expected")
	}
	switch l.fields[0] {
	case "最初":
	case "毎階":
		s.Each = true
	default:
		return s, fmt.Errorf("最初 or 毎階, not %q", l.fields[0])
	}
	s.Table = l.fields[1]
	if d.ItemTable(s.Table) == nil {
		return s, fmt.Errorf("no item table %q", s.Table)
	}
	n, err := strconv.Atoi(l.fields[2])
	if err != nil || n < 1 {
		return s, fmt.Errorf("a number expected, not %q", l.fields[2])
	}
	s.N = n
	for _, a := range l.fields[3:] {
		switch {
		case a == "識別":
			s.Identify = true
		case a == "呪いなし":
			s.NoCurses = true
		case a == "装備":
			s.Equip = true
		case a == "強ければ装備":
			s.Stronger = true
		case strings.HasPrefix(a, "種類="):
			c := Category(strings.TrimPrefix(a, "種類="))
			if !slices.ContainsFunc(d.ItemTable(s.Table).Categories, func(r CategoryRow) bool { return r.Category == c }) {
				return s, fmt.Errorf("no %q in the item table %q", c, s.Table)
			}
			s.Category = c
		default:
			return s, fmt.Errorf("識別, 呪いなし, 装備, 強ければ装備 or 種類=, not %q", a)
		}
	}
	if s.Stronger && !(s.Identify && s.NoCurses) {
		return s, errors.New("強ければ装備 needs 識別 and 呪いなし")
	}
	return s, nil
}

// supply gives the items of the supplies of g's course on its floor
// (each: those of 毎階, else of 最初), drawn by a random source of the
// floor of their own: the same, whatever the player did before.
func (g *Game) supply(each bool) {
	c := g.Dungeon.course
	if c == nil {
		return
	}
	stream := math.MaxUint64 - 4 - 2*uint64(g.Depth)
	if each {
		stream--
	}
	rng := rand.New(rand.NewPCG(seedHash(g.Dungeon, g.Seed), stream))
	for _, s := range c.Supplies {
		if s.Each != each {
			continue
		}
		t := g.Dungeon.ItemTable(s.Table).without(g.Dungeon, c.NoSupply)
		for range s.N {
			var def *ItemDef
			if s.Category != "" {
				def = t.pickOf(rng, g.Dungeon, g.Depth, s.Category)
			} else {
				def = t.pick(rng, g.Dungeon, g.Depth)
			}
			if def == nil {
				continue
			}
			it := g.newItemOf(rng, def, Point{})
			if s.NoCurses {
				it.Cursed = false
			}
			if s.Identify {
				g.identified[def.ID] = true
				it.Known = true
			}
			switch {
			case def.Category == CategoryMoney:
				g.Gold += it.Amount
			case len(g.Inventory) < g.Dungeon.Rules.Capacity:
				g.Inventory = append(g.Inventory, it)
				if s.Stronger {
					g.takeOffWeaker(it)
				}
				if s.Equip || s.Stronger && it.Def.Category != CategoryBracelet {
					g.wearSupplied(it)
				}
				g.joinArrows()
			}
		}
	}
	g.sortInventory()
}

// takeOffWeaker takes off the weapon or the shield worn if it, given
// (支給 強ければ装備), gives more attack or defense, its abilities
// counted (gives); not a cursed one.
func (g *Game) takeOffWeaker(it *Item) {
	if c := it.Def.Category; c != CategoryWeapon && c != CategoryShield {
		return
	}
	if worn := g.equipped(it.Def.Category); worn != nil && !worn.Cursed && g.gives(it) > g.gives(worn) {
		worn.Equipped = false
	}
}

// wearSupplied wears it, an item given (支給 装備), if it is a weapon, a
// shield or a bracelet and nothing of its kind is worn (two bracelets at
// most); its upgrade value known then, as equip.
func (g *Game) wearSupplied(it *Item) {
	switch it.Def.Category {
	case CategoryBracelet:
		if len(g.bracelets()) >= maxBracelets {
			return
		}
	case CategoryWeapon, CategoryShield:
		if g.equipped(it.Def.Category) != nil {
			return
		}
		it.Known = true
	default:
		return
	}
	it.Equipped, it.CurseTold = true, true
	if it.Def.Category == CategoryBracelet {
		g.showsWorn()
	}
}

// losesItems says whether the items carried are gone on the floor below:
// a course of 支給 毎階, not on its last floor.
func (g *Game) losesItems() bool {
	c := g.Dungeon.course
	return c != nil && g.Depth < c.End && slices.ContainsFunc(c.Supplies, func(s Supply) bool { return s.Each })
}

// resupply is the run of a course with 毎階 arriving on a floor (descend):
// the items carried from the floor before are gone, and those of the
// floor given. It returns the money given.
func (g *Game) resupply() int {
	c := g.Dungeon.course
	if c == nil || !slices.ContainsFunc(c.Supplies, func(s Supply) bool { return s.Each }) {
		return 0
	}
	if g.Depth > c.Start {
		// The money carried, in a pot too, goes to the purse: the
		// money stays (Shougo 2026-12-06).
		for _, it := range g.Inventory {
			for _, x := range append([]*Item{it}, it.Contents...) {
				if x.Def.Category == CategoryMoney {
					g.Gold += x.Amount
				}
			}
		}
		g.Inventory = nil
		// (With the bracelet of 胃拡張 gone.)
		g.Fullness = min(g.Fullness, g.fullnessCap())
	}
	gold := g.Gold
	g.supply(true)
	return g.Gold - gold
}

// tellSupply tells what resupply did, gold the money given with the
// items (Claude's playtest, 2026-12-24: nothing told that the items
// carried were gone, nor that those left would go).
func (g *Game) tellSupply(gold int) {
	c := g.Dungeon.course
	if c == nil || !slices.ContainsFunc(c.Supplies, func(s Supply) bool { return s.Each }) {
		return
	}
	if g.Depth > c.Start {
		g.say("持ち物が、この階の支給品に入れ替わった。")
	}
	if gold > 0 {
		g.sayf("支給：%dG。", gold)
	}
	if g.Depth == c.Start && g.losesItems() {
		g.say("残した持ち物は、次の階に着くと消える（お金は残る）。")
	}
}

// courseDir is the directory of the courses of a dungeon.
const courseDir = "courses"

// coursePlayerKeys are the lines of a state file a course may have, but its
// own (コース, 説明, 難しさ, 突破, 階, 支給, 支給なし, 罠なし, 敵なし, 仲間,
// 組, 組の数): of the player, read as a state file reads them (stateReaders).
var coursePlayerKeys = []string{"レベル", "経験値", "HP", "ちから", "満腹度", "お金", "識別", "持ち物", "状態"}

// ParseCourse reads the course id of the dungeon d, its file text.
func ParseCourse(d *Dungeon, id, text string) (*Course, error) {
	lines, terrain := parseState(text)
	if len(terrain) > 0 {
		return nil, errors.New("a course has no 地形")
	}
	// Its own tables (表): the course is read, and played, with them.
	var tables *Dungeon
	for _, l := range lines {
		if l.key != "表" {
			continue
		}
		// (Its floors: those of the tables, the course to them at most.)
		last := len(l.fields) - 1
		floors, err := stateInt(l, max(last, 0))
		if last < 1 || tables != nil || err != nil || floors < 1 || floors > d.Floors {
			return nil, stateError(l, fmt.Errorf("one 表, directories of courses/ and their floors (1 to %d), expected", d.Floors))
		}
		if tables, err = d.courseTables(l.fields[:last], floors); err != nil {
			return nil, stateError(l, err)
		}
		d = tables
	}
	c := &Course{ID: id, Text: text, Start: 1, End: d.Floors, lines: lines, MonsterFloors: 1, dungeonFloors: d.Floors}
	end := 0
	for _, l := range lines {
		switch l.key {
		case "コース":
			c.Name = strings.Join(l.fields, " ")
		case "説明":
			c.Description = strings.Join(l.fields, " ")
		case difficultyKey:
			n, err := parseStars(strings.Join(l.fields, " "))
			if err != nil {
				return nil, stateError(l, err)
			}
			c.Stars = n
		case "突破", "階":
			n, err := stateInt(l, 0)
			if err != nil || n < 1 || n > d.Floors {
				return nil, stateError(l, fmt.Errorf("a floor of 1 to %d expected", d.Floors))
			}
			if l.key == "階" {
				c.Start = n
			} else {
				end = n
			}
		case "敵の階":
			n, err := stateInt(l, 0)
			if err != nil || n < 1 {
				return nil, stateError(l, errors.New("a number of 1 or more expected"))
			}
			c.MonsterFloors = n
		case "床の道具":
			lo, hi, err := parseSpan(l)
			if err != nil {
				return nil, stateError(l, err)
			}
			c.FloorItems, c.MinFloorItem, c.MaxFloorItem = true, lo, hi
		case "表":
		case "支給":
			sp, err := parseSupply(d, l)
			if err != nil {
				return nil, stateError(l, err)
			}
			c.Supplies = append(c.Supplies, sp)
		case "店の品":
			n, err := stateInt(l, 0)
			if err != nil || n < 1 || len(l.fields) < 2 {
				return nil, stateError(l, errors.New("a weight of 1 or more and IDs expected"))
			}
			for _, id := range l.fields[1:] {
				if !slices.ContainsFunc(d.Shops, func(s *ShopDef) bool {
					return slices.ContainsFunc(d.ItemTable(s.Table).Items, func(r FloorRow) bool { return r.ID == id })
				}) {
					return nil, stateError(l, fmt.Errorf("no shop sells %q", id))
				}
				c.Goods = append(c.Goods, FloorRow{First: 1, Last: d.Floors, ID: id, Weight: n})
			}
		case "支給なし", "罠なし", "敵なし":
			if len(l.fields) == 0 {
				return nil, stateError(l, errors.New("IDs expected"))
			}
			switch l.key {
			case "支給なし":
				c.NoSupply = append(c.NoSupply, l.fields...)
			case "罠なし":
				c.NoTraps = append(c.NoTraps, l.fields...)
			case "敵なし":
				c.NoMonsters = append(c.NoMonsters, l.fields...)
			}
		case "組", "組の数":
			if err := c.parseSets(d, l); err != nil {
				return nil, stateError(l, err)
			}
		case "仲間":
			a, err := parseCourseAlly(d, l)
			if err != nil {
				return nil, stateError(l, err)
			}
			if len(c.Allies) >= d.Rules.MaxAllies {
				return nil, stateError(l, fmt.Errorf("%d allies at most (仲間の上限 of rules.txt)", d.Rules.MaxAllies))
			}
			c.Allies = append(c.Allies, a)
		default:
			if !slices.Contains(coursePlayerKeys, l.key) {
				return nil, stateError(l, errors.New("not a line of a course"))
			}
		}
	}
	if c.Name == "" {
		return nil, errors.New("no コース (its name)")
	}
	if end > 0 {
		c.End = end
	}
	if c.End < c.Start {
		return nil, fmt.Errorf("突破 %d before 階 %d", c.End, c.Start)
	}
	if err := c.checkSets(c.Start, c.End); err != nil {
		return nil, err
	}
	c.tables = tables
	for _, l := range lines {
		if err := c.checkLeftOut(d, l); err != nil {
			return nil, stateError(l, err)
		}
	}
	// The lines of the player, tried on a game of the course.
	if err := newGame(d.WithCourse(c), "course").startCourse(c); err != nil {
		return nil, err
	}
	return c, nil
}

// checkLeftOut checks a line 支給なし, 罠なし or 敵なし of c, a course of d
// with all its lines read: what it leaves out was there, and something is
// left.
func (c *Course) checkLeftOut(d *Dungeon, l stateLine) error {
	switch l.key {
	case "支給なし":
		for _, id := range l.fields {
			if !slices.ContainsFunc(c.Supplies, func(s Supply) bool {
				return slices.ContainsFunc(d.ItemTable(s.Table).Items, func(r FloorRow) bool { return r.ID == id })
			}) {
				return fmt.Errorf("%q is in no table of its 支給", id)
			}
		}
		for _, s := range c.Supplies {
			t := d.ItemTable(s.Table).without(d, c.NoSupply)
			for f := c.Start; f <= c.End; f++ {
				if cs := t.categories(f); len(cs) == 0 || s.Category != "" && !slices.Contains(cs, s.Category) {
					return fmt.Errorf("nothing left to give of %q on %dF", s.Table, f)
				}
			}
		}
	case "罠なし":
		for _, id := range l.fields {
			if !slices.ContainsFunc(d.TrapRows, func(r FloorRow) bool { return r.ID == id }) {
				return fmt.Errorf("%q is not in trap_table.txt", id)
			}
		}
		left := withoutRows(d.TrapRows, c.NoTraps)
		for f := c.Start; f <= c.End; f++ {
			if anyOn(d.TrapRows, f) && !anyOn(left, f) {
				return fmt.Errorf("no trap left on %dF", f)
			}
		}
	case "敵なし":
		for _, id := range l.fields {
			if !slices.ContainsFunc(d.MonsterRows, func(r FloorRow) bool { return r.ID == id }) {
				return fmt.Errorf("%q is not in monster_table.txt", id)
			}
		}
		left := withoutRows(d.MonsterRows, c.NoMonsters)
		for f := c.Start; f <= c.End; f++ {
			if !anyOn(left, min(f*c.MonsterFloors, c.dungeonFloors)) {
				return fmt.Errorf("no monster left on %dF", f)
			}
		}
	}
	return nil
}

// noCourseKey is the line of a header.txt by which a dungeon with courses is
// played without one too (Dungeon.NoCourse; Shougo 2026-12-31: a course of
// the first floors of the cave, its 30 floors as they were).
const noCourseKey = "コースなし"

// Plays are the ways to play d: its courses, and then nil for d itself, if
// it has none or is played without one too.
func (d *Dungeon) Plays() []*Course {
	if len(d.Courses) == 0 || d.NoCourse != "" {
		return append(slices.Clip(d.Courses), nil)
	}
	return d.Courses
}

// playTexts are the name, the floors and the description of the way c to
// play d (Plays), as the menus show them.
func (d *Dungeon) playTexts(c *Course) (name, floors, description string) {
	if c == nil {
		floors = fmt.Sprintf("%dF", d.Floors)
		return floors, floors, d.NoCourse
	}
	return c.Name, c.Floors(), c.Description
}

// Floors is the floors of c, as the menu shows them: "31〜50F", or "30F"
// from 1F.
func (c *Course) Floors() string {
	if c.Start == 1 {
		return fmt.Sprintf("%dF", c.End)
	}
	return fmt.Sprintf("%d〜%dF", c.Start, c.End)
}

// courseTables returns the dungeon d over the given floors with the
// files of its directories courses/<dir> over its own, those of the first
// dir over those of the next (Shougo 2026-12-08: a course with tables of
// its own, as the 50 floors of 果て with those 奈落 had): read once, then
// kept.
func (d *Dungeon) courseTables(dirs []string, floors int) (*Dungeon, error) {
	key := fmt.Sprintf("%s\x00%d", strings.Join(dirs, "\x00"), floors)
	if d.tables != nil {
		if t, ok := d.tables.Load(key); ok {
			return t.(*Dungeon), nil
		}
	}
	fsys, own := d.fsys, d.own
	for _, dir := range slices.Backward(dirs) {
		p := path.Join(courseDir, dir)
		if !fs.ValidPath(p) || strings.Contains(dir, "/") || d.own == nil {
			return nil, fmt.Errorf("no directory %s", p)
		}
		if st, err := fs.Stat(d.own, p); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("no directory %s", p)
		}
		sub, err := fs.Sub(d.own, p)
		if err != nil {
			return nil, err
		}
		fsys, own = overlayFS{sub, fsys, d.ID}, sub
	}
	l := &loader{fsys: fsys, d: &Dungeon{ID: d.ID, Growth: map[string][]GrowthRow{}, fsys: fsys, own: own, tables: &sync.Map{}}, floorsOver: floors}
	l.load()
	if len(l.errs) > 0 {
		return nil, fmt.Errorf("%s: %w", path.Join(courseDir, strings.Join(dirs, "+")), errors.Join(l.errs...))
	}
	if d.tables != nil {
		d.tables.Store(key, l.d)
	}
	return l.d, nil
}

// loadCourses reads the courses of the dungeon: courses/*.txt of its own
// directory, by name.
func (l *loader) loadCourses() {
	// (Not those of the dungeon it is based on: its floors differ.)
	own := l.d.own
	names, err := fs.Glob(own, courseDir+"/*.txt")
	if err != nil {
		l.errorf(courseDir, 0, "%v", err)
		return
	}
	slices.Sort(names)
	for _, name := range names {
		b, err := fs.ReadFile(own, name)
		if err != nil {
			l.errorf(name, 0, "%v", err)
			continue
		}
		id := strings.TrimSuffix(path.Base(name), ".txt")
		c, err := ParseCourse(l.d, id, string(b))
		if at := (*lineError)(nil); errors.As(err, &at) {
			// (As the other files: courses/a.txt:2.)
			l.errorf(name, at.n, "%s: %v", at.key, at.err)
			continue
		}
		if err != nil {
			l.errorf(name, 0, "%v", err)
			continue
		}
		l.d.Courses = append(l.d.Courses, c)
	}
}

// Course returns the course id of d, or nil.
func (d *Dungeon) Course(id string) *Course {
	for _, c := range d.Courses {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// PlayCourse is d as its course of the ID plays it.
func (d *Dungeon) PlayCourse(id string) (*Dungeon, error) {
	c := d.Course(id)
	if c == nil {
		return nil, fmt.Errorf("the dungeon %s has no course %q", d.ID, id)
	}
	return d.WithCourse(c), nil
}

// WithCourse is d as the course c plays it (NewGame starts its runs so): its
// name with c's ("奈落・30F まで"), its last floor c's, its hash with c's
// text but its stars (other floors than the dungeon's for the same seed: a
// course is another game).
func (d *Dungeon) WithCourse(c *Course) *Dungeon {
	dc := *d
	hash := d.Hash
	if c.tables != nil {
		// (Its own tables: all but what names the dungeon.)
		dc = *c.tables
		dc.ID, dc.Name, dc.Description, dc.Tuning, dc.Base = d.ID, d.Name, d.Description, d.Tuning, d.Base
		dc.Courses, dc.Challenges = d.Courses, d.Challenges
		hash = c.tables.Hash
	}
	dc.Name = d.Name + "・" + c.Name
	dc.Floors = c.End
	sum := sha256.Sum256([]byte(hash + "\x00" + withoutNotes(c.Text)))
	dc.Hash = fmt.Sprintf("%x", sum[:4])
	dc.course = c
	if len(c.NoTraps) > 0 {
		dc.TrapRows = withoutRows(dc.TrapRows, c.NoTraps)
	}
	if len(c.NoMonsters) > 0 {
		dc.MonsterRows = withoutRows(dc.MonsterRows, c.NoMonsters)
		// (A kind of house with none left does not come: specialHouse.)
		tables := make(map[string][]FloorRow, len(dc.MonsterTables))
		for name, rows := range dc.MonsterTables {
			tables[name] = withoutRows(rows, c.NoMonsters)
		}
		dc.MonsterTables = tables
	}
	return &dc
}

// startCourse begins the run g of its dungeon's course c (NewGame): the
// player as its lines say, the floor before its first.
func (g *Game) startCourse(c *Course) error {
	g.Depth = c.Start - 1
	var st stateLoad
	for _, l := range c.lines {
		if !slices.Contains(coursePlayerKeys, l.key) {
			continue
		}
		if err := stateReaders[l.key](g, l, &st); err != nil {
			return stateError(l, err)
		}
	}
	g.Depth = c.Start
	g.supply(false)
	g.Depth = c.Start - 1
	// A level with no EXP: the least of the level (with none, the next
	// levels never came); with no HP, the HP the levels gave, all of it.
	has := func(key string) bool {
		return slices.ContainsFunc(c.lines, func(l stateLine) bool { return l.key == key })
	}
	if has("レベル") && !has("経験値") {
		g.EXP = g.levelEXP(g.PlayerLevel)
	}
	if has("レベル") && !has("HP") {
		g.MaxHP += g.levelHP(g.PlayerLevel)
		g.HP = g.MaxHP
	}
	g.sortInventory()
	return nil
}

// levelEXP is the least EXP of the level n of the player.
func (g *Game) levelEXP(n int) int {
	growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]
	if n < 2 || n-2 >= len(growth) {
		return 0
	}
	return growth[n-2].EXP
}

// levelHP is the HP the player gains from level 1 to the level n.
func (g *Game) levelHP(n int) int {
	hp := 0
	for i, gr := range g.Dungeon.Growth[g.Dungeon.Rules.Growth] {
		if i+2 > n {
			break
		}
		hp += gr.HP
	}
	return hp
}

// courseName is the name of the course of g's dungeon, "" for none.
func courseName(g *Game) string {
	if c := g.Dungeon.course; c != nil {
		return c.Name
	}
	return ""
}

// quoteCourse is the course c as the replay keeps it: its ID, and its
// text quoted.
func quoteCourse(c *Course) string { return cell(c.ID) + "\t" + strconv.Quote(c.Text) }

// parseSpan reads the line l as a number or min-max (床の道具), as a
// column of floors.txt.
func parseSpan(l stateLine) (int, int, error) {
	if len(l.fields) != 1 {
		return 0, 0, errors.New("a number or min-max expected")
	}
	lo, hi, ok := strings.Cut(l.fields[0], "-")
	if !ok {
		hi = lo
	}
	a, err1 := strconv.Atoi(lo)
	b, err2 := strconv.Atoi(hi)
	if err1 != nil || err2 != nil || a < 0 || b < a {
		return 0, 0, fmt.Errorf("a number or min-max expected, not %q", l.fields[0])
	}
	return a, b, nil
}

// floorItems is how many items lie on the new floor, and how many an
// island holds at most: as its course says, or floors.txt.
func (g *Game) floorItems(rng *rand.Rand, c FloorCounts) (int, int) {
	if co := g.Dungeon.course; co != nil && co.FloorItems {
		return between(rng, co.MinFloorItem, co.MaxFloorItem), min(islandItems, co.MaxFloorItem)
	}
	return between(rng, c.MinItem, c.MaxItem), islandItems
}

// monsterFloor is the floor whose monsters the floor of g has (the
// monster tables): its own, or deeper for a course of 敵の階, the last of
// the dungeon at most.
func (g *Game) monsterFloor() int { return g.Dungeon.monsterFloor(g.Depth) }

// monsterFloor is Game.monsterFloor for the floor depth.
func (d *Dungeon) monsterFloor(depth int) int {
	c := d.course
	if c == nil || c.MonsterFloors <= 1 {
		return depth
	}
	return min(depth*c.MonsterFloors, c.dungeonFloors)
}
