package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestSprites: every family has a picture in color, and another at rank 4,
// in both sizes; each is of a family there is, whole, and every key it uses
// has a color. Half blocks take two rows a line.
func TestSprites(t *testing.T) {
	families := map[string]bool{}
	for _, id := range []string{"cave", "far", "shura"} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range d.Monsters {
			families[m.Glyph] = true
			keys := m.pictureKeys()
			if len(keys) != len(spriteSizes) {
				t.Fatalf("%s: %d pictures", m.Name, len(keys))
			}
			for _, k := range keys {
				if own := strings.Contains(k.name, " 4 "); own != (m.Rank == 4) {
					t.Errorf("%s (rank %d): %s", m.Name, m.Rank, k.name)
				}
			}
		}
	}
	for name, p := range sprites() {
		glyph, _, _ := strings.Cut(name, " ")
		if !families[glyph] {
			t.Errorf("%s: no such family", name)
		}
		width := 32
		if strings.HasSuffix(name, spriteSizes[1]) {
			width = 24
		}
		if len(p.rows) != width {
			t.Errorf("%s: %d rows", name, len(p.rows))
		}
		body := false
		for _, row := range p.rows {
			if len(row) != width {
				t.Errorf("%s: a row of %d", name, len(row))
			}
			for _, r := range row {
				body = body || r >= '1' && r <= '7'
				if r != '.' && p.colors[r] == "" {
					t.Errorf("%s: no color %q", name, r)
				}
			}
		}
		if !body {
			t.Errorf("%s: no body, whose colors tell the rank", name)
		}
	}
	if len(families)*2*len(spriteSizes) != len(sprites()) {
		t.Errorf("%d pictures of %d families", len(sprites()), len(families))
	}
}

// TestSpriteRanks: the body has other colors at each rank, and nothing else
// has.
func TestSpriteRanks(t *testing.T) {
	var seen [][]string
	for rank := range 3 {
		k := pictureKey{"狼 large", "Plain", hlRank + string(rune('1'+rank))}
		rows, _ := k.sprite()
		flat := slices.Concat(rows...)
		for _, was := range seen {
			n := 0
			for i, r := range strings.Join(sprites()[k.name].rows, "") {
				if body := r >= '1' && r <= '7'; !body && was[i] != flat[i] {
					t.Fatalf("rank %d: another color of %q", rank+1, r)
				} else if body && was[i] != flat[i] {
					n++
				}
			}
			if n < 200 {
				t.Errorf("rank %d: %d pixels of another color", rank+1, n)
			}
		}
		seen = append(seen, flat)
	}
}

// maxGroups is the most highlight groups that Vim and Neovim have
// (MAX_HL_ID), and spareGroups those left to the others.
const maxGroups, spareGroups = 20000, 6000

// TestSpriteSteps: each step of every picture is as large, in cells and
// bytes, as the still one, keeps nearly all its pixels, and moves; its
// highlights lie on it, and all their groups are as many as an editor has
// room for.
func TestSpriteSteps(t *testing.T) {
	groups := map[string]bool{}
	seen := map[pictureKey]bool{}
	for _, id := range []string{"cave", "far", "shura"} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, def := range d.Monsters {
			for _, k := range def.pictureKeys() {
				if seen[k] {
					continue
				}
				seen[k] = true
				testSpriteSteps(t, k, groups)
			}
		}
	}
	t.Logf("%d groups of %d pictures", len(groups), len(seen))
	if len(groups) > maxGroups-spareGroups {
		t.Errorf("%d groups", len(groups))
	}
}

func testSpriteSteps(t *testing.T, k pictureKey, groups map[string]bool) {
	filled := func(rows []pictureRow) int {
		n := 0
		for _, r := range rows {
			for _, sp := range r.spans {
				n += sp.End - sp.Col
			}
		}
		return n
	}
	still := pictureStep(k, -1)
	_, height := k.size()
	moved := false
	for step := -1; step < pictureSteps; step++ {
		rows := pictureStep(k, step)
		if len(rows) != height {
			t.Fatalf("%s: %d lines", k.name, len(rows))
		}
		for y, r := range rows {
			if cells(r.text) != k.box() || len(r.text) != k.box()*len(pictureBlank) {
				t.Fatalf("%s: line %d at %d of %d cells, %d bytes", k.name, y+1, step, cells(r.text), len(r.text))
			}
			for _, sp := range r.spans {
				if sp.Line != y+1 || sp.Col < 1 || sp.End <= sp.Col || sp.End > len(r.text)+1 || !titleGroup.MatchString(sp.group) {
					t.Fatalf("%s: %+v at %d", k.name, sp, step)
				}
				groups[sp.group] = true
			}
			moved = moved || !slices.Equal(r.spans, still[y].spans)
		}
		if n, all := filled(rows), filled(still); n*10 < all*8 {
			t.Errorf("%s: %d of %d at %d", k.name, n, all, step)
		}
	}
	if !moved {
		t.Errorf("%s does not move", k.name)
	}
}

// TestSpriteMotes: the motes of an element are around the picture, never
// on it; none has none.
func TestSpriteMotes(t *testing.T) {
	count := func(element string) int {
		n := 0
		for step := range pictureSteps {
			c := make([][]string, 32)
			for y := range c {
				c[y] = make([]string, 36)
				for x := 8; x < 28; x++ {
					c[y][x] = "123456"
				}
			}
			spriteMotes(c, element, step)
			for _, row := range c {
				for x, color := range row {
					switch {
					case x >= 8 && x < 28:
						if color != "123456" {
							t.Fatalf("%s: a mote on the picture", element)
						}
					case color != "":
						n++
					}
				}
			}
		}
		return n
	}
	for _, e := range elements {
		if n := count(e); (n > 0) != (e != "Plain") {
			t.Errorf("%s: %d motes", e, n)
		}
	}
}

// TestZukanElement: a family is told with its element, one with none is not;
// a wide book shows both its pictures, a narrower one that of its first rank.
func TestZukanElement(t *testing.T) {
	b, err := zukanPage(nil, 120)
	if err != nil {
		t.Fatal(err)
	}
	for glyph, want := range map[string]string{"龍": "  [炎]", "蟹": "  [水]", "鼠": ""} {
		i := slices.IndexFunc(b.Lines, func(l string) bool { return strings.HasPrefix(l, glyph+"  ") && strings.Contains(l, "・") })
		_, tags, ok := strings.Cut(b.Lines[i], "  [")
		if ok {
			tags = "  [" + tags
		}
		if tags != want {
			t.Errorf("%s: %q, want %q", glyph, tags, want)
		}
	}
	for width, want := range map[int]int{112: 2, 111: 1, 76: 1, 75: 1} {
		b, err := zukanPage(nil, width)
		if err != nil {
			t.Fatal(err)
		}
		size := 32
		if width < 76 {
			size = 24
		}
		if p := b.pictures[0]; len(p.keys) != want || p.height() != size/2 {
			t.Errorf("width %d: %d pictures, %d high", width, len(p.keys), p.height())
		}
	}
}
