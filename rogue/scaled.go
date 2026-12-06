package rogue

import (
	"errors"
	"io/fs"
	"math"
	"slices"
	"strconv"
)

// A scaled dungeon (header.txt 縮尺 N, Shougo 2026-12-06: the cave's 30
// floors in 10 for ゴーゴー洞窟) reads the tables of the dungeon it is
// based on (元) floor by floor of its own: its nth floor is the floors
// N(n-1)+1 to Nn of the other. A table of weights (頻度) gets, for each of
// its floors, a row of each of the other's of its weight times how many
// of those floors it is on (their weights added up); floors.txt, the row
// of the middle one (N(n-1)+(N+1)/2); guaranteed_items.txt, the floors
// its own fall in (none past its last). The monsters may come ahead (敵の先行 L): the floors of
// monster_table.txt L further (a half: half of each), the last of the
// other at most. The tables of its own directory are read as they are.
// The other's changes come in, and its hash with them.

// own says whether file is of the dungeon's own directory, not of the
// one it is based on.
func (l *loader) own(file string) bool {
	o, ok := l.fsys.(overlayFS)
	if !ok {
		return true
	}
	_, err := fs.Stat(o.top, file)
	return !errors.Is(err, fs.ErrNotExist)
}

// scaled returns the rows of file, a table of the dungeon it is based on
// with the columns head, on the floors of the scaled dungeon.
func (l *loader) scaled(file string, head []string, rows []row) []row {
	k, floors := l.scale, l.d.Floors
	last := k * floors
	span := func(r row) (int, int, bool) {
		a, err1 := strconv.Atoi(r.cols["開始"])
		b, err2 := strconv.Atoi(r.cols["終了"])
		return a, b, err1 == nil && err2 == nil
	}
	with := func(r row, n, weight int) row {
		c := map[string]string{}
		for key, v := range r.cols {
			c[key] = v
		}
		c["開始"], c["終了"] = strconv.Itoa(n), strconv.Itoa(n)
		if weight > 0 {
			c["頻度"] = strconv.Itoa(weight)
		}
		return row{r.file, r.n, c}
	}
	var out []row
	switch {
	case slices.Contains(head, "頻度"):
		// The windows of other floors of each floor: one, or two for a
		// half (each at its weight).
		leads := []int{0}
		if file == "monster_table.txt" {
			leads = []int{int(math.Floor(l.lead)), int(math.Ceil(l.lead))}
		}
		for n := 1; n <= floors; n++ {
			for _, r := range rows {
				a, b, ok := span(r)
				w, err := strconv.Atoi(r.cols["頻度"])
				if !ok || err != nil {
					out = append(out, r) // (Its mistake told as read.)
					continue
				}
				on := 0
				for _, lead := range leads {
					for f := k*(n-1) + 1 + lead; f <= k*n+lead; f++ {
						if g := min(f, last); a <= g && g <= b {
							on++
						}
					}
				}
				if on > 0 {
					out = append(out, with(r, n, w*on))
				}
			}
		}
	case file == "floors.txt":
		for n := 1; n <= floors; n++ {
			mid := k*(n-1) + (k+1)/2
			for _, r := range rows {
				if a, b, ok := span(r); ok && a <= mid && mid <= b {
					out = append(out, with(r, n, 0))
				}
			}
		}
		// (Floors joined again: one row a floor is as good.)
	default:
		for _, r := range rows {
			a, b, ok := span(r)
			if !ok {
				out = append(out, r)
				continue
			}
			// (Those of the floors past its last: none.)
			if (a+k-1)/k > floors {
				continue
			}
			c := with(r, 0, 0)
			c.cols["開始"], c.cols["終了"] = strconv.Itoa((a+k-1)/k), strconv.Itoa(min((b+k-1)/k, floors))
			out = append(out, c)
		}
	}
	return out
}
