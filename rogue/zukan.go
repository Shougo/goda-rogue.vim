package rogue

import (
	"fmt"
	"slices"
	"strings"
)

// The book of the monsters (モンスター図鑑, Shougo 2026-12-30): all the
// families on a page, their pictures and what their ranks do, outside of a
// run. It is a buffer of text, so that it is scrolled and searched as any.
// The numbers are those of zukanDungeons, the first that has the family.

// zukanDungeons are whose monsters the book shows: the deep dungeon has all
// four ranks of a family on its floors, and 修羅 two more families.
var zukanDungeons = []string{"far", "shura"}

const (
	zukanGap     = 2
	zukanMinText = 40
)

// zukanPage is the book for a window width cells wide: its lines and their
// highlights.
func zukanPage(width int) (Screen, error) {
	s := Screen{Highlights: map[string][]Span{}}
	type family struct {
		glyph string
		g     *Game
		ranks []*MonsterDef
	}
	var families []*family
	for _, id := range zukanDungeons {
		d, err := loadDungeon(id)
		if err != nil {
			return Screen{}, fmt.Errorf("dungeon %q: %w", id, err)
		}
		g := newGame(d, "zukan")
		known := len(families)
		for _, def := range d.Monsters {
			i := slices.IndexFunc(families, func(f *family) bool { return f.glyph == def.Glyph })
			switch {
			case i < 0:
				families = append(families, &family{def.Glyph, g, []*MonsterDef{def}})
			case i >= known && !slices.ContainsFunc(families[i].ranks, func(o *MonsterDef) bool { return o.Rank == def.Rank }):
				families[i].ranks = append(families[i].ranks, def)
			}
		}
	}
	title := trf("モンスター図鑑（%d 系統）", len(families))
	s.Lines = append(s.Lines, title,
		tr("/ で名前や能力を検索、CTRL-^ で前のバッファに戻る。"),
		trf("数値と出る階は%sのもの（深さ補正は含まない）。", families[0].g.Dungeon.Name), "")
	addSpan(s.Highlights, hlTitle, Span{1, 1, len(title) + 1})
	for _, f := range families {
		s.zukanFamily(f.g, f.ranks, width)
	}
	return s, nil
}

// zukanFamily adds a family to the page: the pictures of its first and its
// last rank, and beside them (under them in a narrow window) its ranks.
func (s *Screen) zukanFamily(g *Game, ranks []*MonsterDef, width int) {
	names := make([]string, len(ranks))
	for i, def := range ranks {
		names[i] = def.Name
	}
	head := ranks[0].Glyph + "  " + strings.Join(names, "・")
	s.Lines = append(s.Lines, head)
	addSpan(s.Highlights, hlTitle, Span{len(s.Lines), 1, len(head) + 1})

	var pics []*Picture
	for _, def := range []*MonsterDef{ranks[0], ranks[len(ranks)-1]} {
		p := def.picture()
		if p != nil && (len(pics) == 0 || !slices.Equal(p.Lines, pics[0].Lines)) {
			pics = append(pics, p)
		}
	}
	// As many pictures as leave room for the text.
	beside := true
	for len(pics) > 1 && len(pics)*(pictureWidth+zukanGap)+zukanMinText > width {
		pics = pics[:len(pics)-1]
	}
	if len(pics)*(pictureWidth+zukanGap)+zukanMinText > width {
		beside = false
	}
	indent := 0
	if beside {
		indent = len(pics) * (pictureWidth + zukanGap)
	}

	first := len(s.Lines)
	for n, p := range pics {
		col := n * (pictureWidth + zukanGap)
		for y, l := range p.Lines {
			for first+y >= len(s.Lines) {
				s.Lines = append(s.Lines, "")
			}
			s.Lines[first+y] = padCells(s.Lines[first+y], col)
			off := len(s.Lines[first+y])
			s.Lines[first+y] += l
			for group, spans := range p.Highlights {
				for _, sp := range spans {
					if sp.Line == y+1 {
						addSpan(s.Highlights, group, Span{first + y + 1, off + sp.Col, off + sp.End})
					}
				}
			}
		}
	}
	at := first
	if !beside {
		at = len(s.Lines)
	}
	for _, def := range ranks {
		lines, name := g.zukanRank(def)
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
				s.Lines[at] = padCells(s.Lines[at], indent)
				if i == 0 && j == 0 {
					off := len(s.Lines[at])
					addSpan(s.Highlights, hlRank+fmt.Sprint(def.Rank), Span{at + 1, off + 1, off + len(name) + 1})
				}
				s.Lines[at] += w
				at++
			}
		}
	}
	s.Lines = append(s.Lines, "")
}

// zukanRank are the lines on def, and its name, which they start with: its
// numbers, the floors it comes on, and its abilities.
func (g *Game) zukanRank(def *MonsterDef) (lines []string, name string) {
	l := def.Name + trf("  ランク%d  %s  HP %d  攻撃 %d  防御 %d  経験値 %d", def.Rank, tr(speedNames[def.Speed]), def.HP, def.Attack, def.Defense, def.EXP)
	if f := g.Dungeon.floorsOf(def.ID); f != "" {
		// (The page says of the first dungeon that the floors are its.)
		if g.Dungeon.ID != zukanDungeons[0] {
			f = g.Dungeon.Name + " " + f
		}
		l += "  " + f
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

// floorsOf are the floors the monster id appears on, as "1〜9F 30〜40F".
func (d *Dungeon) floorsOf(id string) string {
	on := map[int]bool{}
	for _, r := range d.MonsterRows {
		if r.ID != id || r.Weight <= 0 {
			continue
		}
		for f := r.First; f <= min(r.Last, d.Floors); f++ {
			on[f] = true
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
