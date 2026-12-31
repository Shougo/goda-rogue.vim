package rogue

import (
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The difficulty of the built-in dungeons and their courses, as stars in
// the menus (Shougo 2026-12-23), by how often the careful bot clears them
// (clearrates.tsv). Not data of the dungeons: in their files, a new
// measure would change their floors (Dungeon.Hash).

//go:embed clearrates.tsv
var clearRatesTSV string

// clearRate is how often the careful bot cleared a course.
type clearRate struct{ cleared, runs int }

// clearRates are the rates by dungeon ID and course ID ("" for a dungeon
// played without a course).
var clearRates = sync.OnceValues(func() (map[[2]string]clearRate, error) {
	return parseClearRates(clearRatesTSV)
})

// parseClearRates reads the text of clearrates.tsv: the dungeon, the
// course (- for none), the runs cleared and the runs.
func parseClearRates(text string) (map[[2]string]clearRate, error) {
	rates := map[[2]string]clearRate{}
	n := 0
	for line := range strings.Lines(text) {
		n++
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			return nil, fmt.Errorf("clearrates.tsv:%d: want 4 columns, not %d", n, len(f))
		}
		cleared, err1 := strconv.Atoi(f[2])
		runs, err2 := strconv.Atoi(f[3])
		if err1 != nil || err2 != nil || cleared < 0 || runs < 1 || cleared > runs {
			return nil, fmt.Errorf("clearrates.tsv:%d: bad rate %q of %q", n, f[2], f[3])
		}
		key := [2]string{f[0], strings.TrimPrefix(f[1], "-")}
		if _, ok := rates[key]; ok {
			return nil, fmt.Errorf("clearrates.tsv:%d: %s %s twice", n, f[0], f[1])
		}
		rates[key] = clearRate{cleared, runs}
	}
	return rates, nil
}

// The stars go from 1 to maxStars by halves, in even steps of the rate of
// clears (Shougo 2026-12-23): easyRate, in percent, is one star, as the
// easiest dungeon is tuned to, and hardRate maxStars, as the hardest.
const (
	maxStars = 5
	easyRate = 80
	hardRate = 5
)

// stars is the difficulty of r in half stars, from 2 to 2*maxStars.
func (r clearRate) stars() int {
	rate := 100 * float64(r.cleared) / float64(r.runs)
	const steps = 2 * (maxStars - 1)
	n := math.Round((easyRate - rate) * steps / (easyRate - hardRate))
	return 2 + int(min(max(n, 0), steps))
}

// difficulty is the half stars of the course of the dungeon id ("" without
// courses) by the bot's clears, from 2 to 2*maxStars; 0 when not known (a
// user's dungeon).
func difficulty(id, course string) int {
	rates, err := clearRates()
	if err != nil {
		return 0
	}
	r, ok := rates[[2]string{id, course}]
	if !ok {
		return 0
	}
	return r.stars()
}

// difficultyKey is the line of a header.txt or of a course by which the
// author of a user's dungeon gives it its stars (Shougo 2026-12-23: the bot
// does not measure it here).
const difficultyKey = "難しさ"

// tuningKey is the line of what is left to tune (Dungeon.Tuning).
const tuningKey = "調整中"

// parseStars reads the stars an author gives, 1 to maxStars by halves
// ("3.5"), as half stars.
func parseStars(s string) (int, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || !(f >= 1 && f <= maxStars) || f*2 != math.Trunc(f*2) {
		return 0, fmt.Errorf("want stars from 1 to %d, a half at most (3.5), not %q", maxStars, s)
	}
	return int(f * 2), nil
}

// withoutNotes is the text of a header.txt or of a course without its lines
// 難しさ, 調整中 and コースなし, for the hashes: its author may give a dungeon
// its stars once it is played, call it balanced, or add courses to it, with
// the same floors and the replays as good.
func withoutNotes(text string) string {
	notes := []string{difficultyKey, tuningKey, noCourseKey}
	if !slices.ContainsFunc(notes, func(k string) bool { return strings.Contains(text, k) }) {
		return text
	}
	var b strings.Builder
	for line := range strings.Lines(text) {
		key, _, _ := strings.Cut(line, "\t")
		if !slices.Contains(notes, strings.TrimSpace(key)) {
			b.WriteString(line)
		}
	}
	return b.String()
}

// courseStars is the half stars of the course c of d (nil for d
// itself): by the bot's clears, else as its author says, of the course or
// of the whole dungeon; 0 when not known.
func (d *Dungeon) courseStars(c *Course) int {
	id, own := "", 0
	if c != nil {
		id, own = c.ID, c.Stars
	}
	if n := difficulty(d.ID, id); n > 0 {
		return n
	}
	if own > 0 {
		return own
	}
	return d.Stars
}

// difficulties are the least and the most half stars of the ways to play d
// (Plays); 0 when not known.
func (d *Dungeon) difficulties() (least, most int) {
	for _, c := range d.Plays() {
		n := d.courseStars(c)
		if n == 0 {
			continue
		}
		if least == 0 || n < least {
			least = n
		}
		most = max(most, n)
	}
	return least, most
}

// starText is n half stars of maxStars: "★★½☆☆"; "" for 0. (½ is as wide
// as ★ in Vim, whatever 'ambiwidth' is, and in most fonts; the half star
// of Unicode, U+2BEA, is neither.)
func starText(n int) string {
	if n == 0 {
		return ""
	}
	return strings.Repeat("★", n/2) + strings.Repeat("½", n%2) + strings.Repeat("☆", maxStars-(n+1)/2)
}

// StarsOf is the difficulty of a course the careful bot cleared so many
// times of runs: as a line 難しさ has it (3.5), and as the menus show it.
func StarsOf(cleared, runs int) (float64, string) {
	n := clearRate{cleared, runs}.stars()
	return float64(n) / 2, starText(n)
}

// starSpan is the half stars from least to most: "★☆☆☆☆〜★★★☆☆".
func starSpan(least, most int) string {
	if least == most {
		return starText(least)
	}
	return starText(least) + "〜" + starText(most)
}

// withStars returns the labels of a menu each followed by its stars, the
// stars in a column; a label without stars as it is.
func withStars(labels, stars []string) []string {
	width := 0
	for i, l := range labels {
		if stars[i] != "" {
			width = max(width, cells(l))
		}
	}
	list := make([]string, len(labels))
	for i, l := range labels {
		if stars[i] != "" {
			l += strings.Repeat(" ", width-cells(l)+2) + stars[i]
		}
		list[i] = l
	}
	return list
}
