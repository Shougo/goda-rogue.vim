package rogue

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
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

// Course is a course of a dungeon.
type Course struct {
	// ID is the name of its file, without .txt.
	ID, Name, Description string
	// Start is its first floor, End its last.
	Start, End int
	// Text is the file as written (the replay keeps it).
	Text  string
	lines []stateLine
}

// courseDir is the directory of the courses of a dungeon.
const courseDir = "courses"

// coursePlayerKeys are the lines of a state file a course may have, but
// its own (コース, 説明, 突破, 階): of the player, read as a state file
// reads them (stateReaders).
var coursePlayerKeys = []string{"レベル", "経験値", "HP", "ちから", "満腹度", "お金", "識別", "持ち物", "状態"}

// ParseCourse reads the course id of the dungeon d, its file text.
func ParseCourse(d *Dungeon, id, text string) (*Course, error) {
	lines, terrain := parseState(text)
	if len(terrain) > 0 {
		return nil, errors.New("a course has no 地形")
	}
	c := &Course{ID: id, Text: text, Start: 1, End: d.Floors, lines: lines}
	end := 0
	for _, l := range lines {
		switch l.key {
		case "コース":
			c.Name = strings.Join(l.fields, " ")
		case "説明":
			c.Description = strings.Join(l.fields, " ")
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
	// The lines of the player, tried on a game of the course.
	if err := newGame(d.WithCourse(c), "course").startCourse(c); err != nil {
		return nil, err
	}
	return c, nil
}

// Floors is the floors of c, as the menu shows them: "31〜50F", or "30F"
// from 1F.
func (c *Course) Floors() string {
	if c.Start == 1 {
		return fmt.Sprintf("%dF", c.End)
	}
	return fmt.Sprintf("%d〜%dF", c.Start, c.End)
}

// loadCourses reads the courses of the dungeon: courses/*.txt of its own
// directory, by name.
func (l *loader) loadCourses() {
	own := l.fsys
	if o, ok := own.(overlayFS); ok {
		// (Not those of the dungeon it is based on: its floors differ.)
		own = o.top
	}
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

// WithCourse is d as the course c plays it (NewGame starts its runs so):
// its name with c's ("奈落・30F まで"), its last floor c's, its hash with
// c's text (other floors than the dungeon's for the same seed: a course is
// another game).
func (d *Dungeon) WithCourse(c *Course) *Dungeon {
	dc := *d
	dc.Name = d.Name + "・" + c.Name
	dc.Floors = c.End
	sum := sha256.Sum256([]byte(d.Hash + "\x00" + c.Text))
	dc.Hash = fmt.Sprintf("%x", sum[:4])
	dc.course = c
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
	// A level with no EXP: the least of the level (with none, the next
	// levels never came).
	if slices.ContainsFunc(c.lines, func(l stateLine) bool { return l.key == "レベル" }) &&
		!slices.ContainsFunc(c.lines, func(l stateLine) bool { return l.key == "経験値" }) {
		g.EXP = g.levelEXP(g.PlayerLevel)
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
