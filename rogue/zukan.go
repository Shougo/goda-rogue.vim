package rogue

import (
	"fmt"
	"slices"
	"strings"
)

// The book of the monsters (モンスター図鑑, Shougo 2026-12-30): all the
// families on a page, their pictures and what their ranks do. It is a
// buffer of text, so that it is scrolled and searched as any.
//
// Opened in a run, it is of its dungeon: the numbers as its monsters have
// them on this floor, corrected (corrections.go), and the floors they come
// on. From the menus it has the numbers of monsters.txt, and no floors.

// zukanDungeons are whose monsters the book of the menus shows, neither
// with a strengths.txt: the deep dungeon has every family but the two that
// only 修羅 has.
var zukanDungeons = []string{"far", "shura"}

// zukanMinText is the least cells for the text beside the pictures.
const zukanMinText = 40

// zukanBook is a page of the book: its lines, where its pictures are, and
// the highlights beside them, by line, for the pictures to move
// (pictureanim.go).
type zukanBook struct {
	Screen
	pictures []zukanPictures
	beside   map[int][]groupSpan
}

// zukanEntry is a family of the book: g is a game of its dungeon.
type zukanEntry struct {
	g     *Game
	ranks []*MonsterDef
}

// zukanPage is the book of the run g, or of the menus (nil), for a window
// width cells wide: its lines and their highlights.
func zukanPage(g *Game, width int) (*zukanBook, error) {
	var families []*zukanEntry
	var notes []string
	if g != nil {
		families = g.zukanFamilies()
		notes = append(notes, trf("%s %dF での数値（補正を含む）と、出る階。出る階のないものは、ふつうは出ない。", g.Dungeon.Name, g.Depth))
		if t := g.Dungeon.corrections(); len(t) > 0 {
			notes = append(notes, strings.Join(t, "  "))
		}
	} else {
		for _, id := range zukanDungeons {
			d, err := loadDungeon(id)
			if err != nil {
				return nil, fmt.Errorf("dungeon %q: %w", id, err)
			}
			for _, f := range newGame(d, "zukan").zukanFamilies() {
				if !slices.ContainsFunc(families, func(o *zukanEntry) bool { return o.ranks[0].Glyph == f.ranks[0].Glyph }) {
					families = append(families, f)
				}
			}
		}
		notes = append(notes, tr("数値は補正のないもの。冒険中に開くと、そのダンジョンでの数値と出る階が分かる。"))
	}
	s := &zukanBook{Screen: Screen{Highlights: map[string][]Span{}}}
	title := trf("モンスター図鑑（%d 系統）", len(families))
	addSpan(s.Highlights, hlTitle, Span{1, 1, len(title) + 1})
	s.Lines = append(s.Lines, title)
	for _, l := range append([]string{tr("/ で名前や能力を検索、ESC か q で前の画面に戻る。")}, notes...) {
		// (Room for two closing marks: wrapCells.)
		s.Lines = append(s.Lines, wrapCells(l, max(width-4, zukanMinText/2))...)
	}
	s.Lines = append(s.Lines, "")
	for _, f := range families {
		s.addFamily(f.g, f.ranks, g != nil, width)
	}
	s.beside = s.byLine()
	for _, pics := range s.pictures {
		for i, r := range s.rows(pics, -1) {
			line := pics.first + i
			s.Lines[line-1] = r.text
			for _, sp := range r.spans {
				if !slices.Contains(s.beside[line], sp) {
					addSpan(s.Highlights, sp.group, sp.Span)
				}
			}
		}
	}
	return s, nil
}

// zukanFamilies are the families of the dungeon of g, their ranks in order,
// with those beyond the last rank that come on its floors.
func (g *Game) zukanFamilies() []*zukanEntry {
	d := g.Dungeon
	defs := slices.Clone(d.Monsters)
	for _, def := range d.overKinds {
		if d.floorsOf(def.ID) != "" {
			defs = append(defs, def)
		}
	}
	var families []*zukanEntry
	for _, def := range defs {
		i := slices.IndexFunc(families, func(f *zukanEntry) bool { return f.ranks[0].Glyph == def.Glyph })
		if i < 0 {
			families = append(families, &zukanEntry{g, []*MonsterDef{def}})
		} else {
			families[i].ranks = append(families[i].ranks, def)
		}
	}
	return families
}

// addFamily adds a family to the page: the pictures of its first and its
// last rank, and beside them (under them in a narrow window) its ranks, as
// they are in the run of g with inRun.
func (s *zukanBook) addFamily(g *Game, ranks []*MonsterDef, inRun bool, width int) {
	names := make([]string, len(ranks))
	for i, def := range ranks {
		names[i] = def.Name
	}
	head := ranks[0].Glyph + "  " + strings.Join(names, "・")
	s.Lines = append(s.Lines, head)
	line := len(s.Lines)
	addSpan(s.Highlights, hlTitle, Span{line, 1, len(head) + 1})
	// Its element, which the colors of its body do not tell.
	tags, groups := elementTags(ranks)
	for i, tag := range tags {
		at := s.Lines[line-1] + "  "
		s.Lines[line-1] = at + tag
		addSpan(s.Highlights, groups[i], Span{line, len(at) + 1, len(at+tag) + 1})
	}

	pics := zukanPictures{first: line + 1, keys: zukanKeys(ranks, width)}
	first, indent := line, 0
	beside := true
	if len(pics.keys) > 0 {
		if beside = pics.box()+zukanMinText <= width; beside {
			indent = pics.box()
		}
		s.pictures = append(s.pictures, pics)
		for len(s.Lines) < first+pics.height() {
			s.Lines = append(s.Lines, "")
		}
	}
	last := len(s.Lines)
	at := first
	if !beside {
		at = len(s.Lines)
	}
	for _, def := range ranks {
		lines, name := g.zukanRank(def, inRun)
		for i, l := range lines {
			wrap := wrapCells
			if i == 0 {
				wrap = wrapFields
			}
			// (Room for two closing marks: wrapCells.)
			for j, w := range wrap(l, max(width-indent-4, zukanMinText/2)) {
				for at >= len(s.Lines) {
					s.Lines = append(s.Lines, "")
				}
				blank := " "
				if at < last {
					blank = pictureBlank
				}
				s.Lines[at] = strings.Repeat(blank, indent)
				if i == 0 && j == 0 {
					off := len(s.Lines[at])
					hl := hlRank + fmt.Sprint(def.Rank)
					if def.Over > 0 {
						hl = hlOver
					}
					addSpan(s.Highlights, hl, Span{at + 1, off + 1, off + len(name) + 1})
				}
				s.Lines[at] += w
				at++
			}
		}
	}
	s.Lines = append(s.Lines, "")
}

// zukanKeys are the pictures of a family in a book width cells wide: of its
// first rank and of its last, the largest that leave room for the text beside
// them, or the first alone.
func zukanKeys(ranks []*MonsterDef, width int) []pictureKey {
	sizes := ranks[0].pictureKeys()
	if len(sizes) == 0 {
		return nil
	}
	// (With no room beside any, the text is under it.)
	size := slices.IndexFunc(sizes, func(k pictureKey) bool { return k.box()+zukanMinText <= width })
	if size < 0 {
		size = max(slices.IndexFunc(sizes, func(k pictureKey) bool { return k.box() <= width }), 0)
	}
	pics := []pictureKey{sizes[size]}
	last := ranks[len(ranks)-1].pictureKeys()[size]
	if last.name != pics[0].name && 2*last.box()+zukanMinText <= width {
		pics = append(pics, last)
	}
	return pics
}

// zukanRank are the lines on def, and its name, which they start with: its
// numbers and its abilities; with inRun, the numbers as it comes on this
// floor, and the floors it comes on.
func (g *Game) zukanRank(def *MonsterDef, inRun bool) (lines []string, name string) {
	m, floors := newMonster(def), ""
	if inRun {
		m, floors = g.deepen(m), g.Dungeon.floorsOf(def.ID)
	}
	l := def.Name + trf("  ランク%d  %s  HP %d  攻撃 %d  防御 %d  経験値 %d", def.Rank, tr(speedNames[def.Speed]), m.MaxHP, m.Attack, m.Defense, def.EXP)
	if floors != "" {
		l += "  " + floors
	}
	if len(def.Attrs) > 0 {
		l += "  " + strings.Join(def.Attrs, "  ")
	}
	lines = []string{l}
	var texts []string
	for _, a := range def.Abilities {
		texts = append(texts, g.abilityText(a)+tr("。"))
	}
	if len(texts) > 0 {
		lines = append(lines, "  "+strings.Join(texts, ""))
	}
	if def.Description != "" {
		lines = append(lines, "  "+def.Description)
	}
	return lines, def.Name
}

// floorsOf are the floors the monster id comes on by itself, by the
// monster table or in a set of enemies, as "1〜9F 30〜40F".
func (d *Dungeon) floorsOf(id string) string {
	first := 1
	if d.course != nil {
		first = d.course.Start
	}
	sets, setFloor := d.enemySets()
	on := map[int]bool{}
	for f := first; f <= d.Floors; f++ {
		t := d.monsterFloor(f)
		on[f] = slices.ContainsFunc(d.MonsterRows, func(r FloorRow) bool {
			return r.ID == id && r.Weight > 0 && r.First <= t && t <= r.Last
		})
		if on[f] || sets == nil {
			continue
		}
		if _, most := sets.setCountOn(setFloor(f)); most > 0 {
			on[f] = slices.ContainsFunc(sets.setsOn(setFloor(f)), func(s EnemySet) bool {
				return s.Weight > 0 && slices.Contains(s.IDs, id)
			})
		}
	}
	var spans []string
	for f := 1; f <= d.Floors; f++ {
		if !on[f] {
			continue
		}
		last := f
		for on[last+1] {
			last++
		}
		if last > f {
			spans = append(spans, fmt.Sprintf("%d〜%dF", f, last))
		} else {
			spans = append(spans, fmt.Sprintf("%dF", f))
		}
		f = last
	}
	return strings.Join(spans, " ")
}

// padCells is s with spaces up to the column n.
func padCells(s string, n int) string {
	return s + strings.Repeat(" ", max(n-cells(s), 0))
}

// wrapFields cuts s in lines of n cells at most, between its fields, two
// spaces apart; the lines after the first are indented.
func wrapFields(s string, n int) []string {
	var lines []string
	line := ""
	for i, f := range strings.Split(s, "  ") {
		if i > 0 && cells(line)+2+cells(f) > n {
			lines = append(lines, line)
			line = ""
		}
		if i > 0 {
			line += "  "
		}
		line += f
	}
	return append(lines, line)
}

// wrapCells cuts s in lines of n cells at most; one goes a character over
// rather than begin with a closing mark.
func wrapCells(s string, n int) []string {
	var lines []string
	line, w := "", 0
	for _, r := range s {
		c := cells(string(r))
		if w+c > n && !strings.ContainsRune("、。）」", r) {
			lines = append(lines, strings.TrimRight(line, " "))
			line, w = "", 0
			if r == ' ' {
				continue
			}
		}
		line += string(r)
		w += c
	}
	return append(lines, line)
}
