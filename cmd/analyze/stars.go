package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// loadDungeon loads the dungeon of -dungeon: a built-in one by its ID, or a
// user's by its directory (Shougo 2026-12-23: the author of a dungeon
// measures it too).
func loadDungeon(name string) (*rogue.Dungeon, error) {
	if slices.Contains(rogue.BuiltinDungeons(), name) {
		return rogue.LoadBuiltin(name)
	}
	if _, err := os.Stat(filepath.Join(name, "header.txt")); err != nil {
		return nil, fmt.Errorf("-dungeon %s: neither a built-in dungeon (%s) nor the directory of one, with a header.txt",
			name, strings.Join(rogue.BuiltinDungeons(), ", "))
	}
	return rogue.LoadDir(name)
}

// printStars prints how often the careful bot clears the courses of d, or
// the course only if not "", over n runs of each of the seeds: the first
// four columns as those of rogue/clearrates.tsv, then the percent, and the
// stars as a line 難しさ has them and as the menus show them.
func printStars(w io.Writer, d *rogue.Dungeon, only string, seeds []string, n, actions, jobs int, setup func(*rogue.Bot)) error {
	courses := d.Courses
	switch {
	case only != "":
		courses = []*rogue.Course{d.Course(only)}
	case len(courses) == 0:
		courses = []*rogue.Course{nil}
	}
	if n < 1 {
		return fmt.Errorf("-runs %d: want 1 or more", n)
	}
	fmt.Fprintln(w, "#dungeon\tcourse\tcleared\truns\tpercent\t難しさ")
	for _, c := range courses {
		id, played := "-", d
		if c != nil {
			id, played = c.ID, d.WithCourse(c)
		}
		cleared, all := 0, 0
		for _, seed := range seeds {
			rs, err := play(played, rogue.BotCareful, seed, n, actions, jobs, setup)
			if err != nil {
				return err
			}
			all += len(rs)
			cleared += runs(rs).count(func(r rogue.BotRun) bool { return r.Cleared })
		}
		value, text := rogue.StarsOf(cleared, all)
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%.1f\t%g\t%s\n", d.ID, id, cleared, all, 100*float64(cleared)/float64(all), value, text)
	}
	return nil
}
