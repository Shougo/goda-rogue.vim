// Command runsummary sums up replays of goda-rogue as JSON lines, one
// for each: the run, how it ended, and a text of the facts of its end
// for a language model to read the cause by (rl/classify.py).
//
//	runsummary [-over] replay-or-directory...
//
// A directory stands for its *.replay files. With -over, only the runs
// that ended (not those cut short by the learner's step limit).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

func main() {
	over := flag.Bool("over", false, "only the runs that ended")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: runsummary [-over] replay-or-directory...")
		os.Exit(2)
	}
	var files []string
	for _, arg := range flag.Args() {
		if st, err := os.Stat(arg); err == nil && st.IsDir() {
			found, _ := filepath.Glob(filepath.Join(arg, "*.replay"))
			slices.Sort(found)
			files = append(files, found...)
		} else {
			files = append(files, arg)
		}
	}
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	failed := false
	for _, f := range files {
		s, err := rogue.SummarizeReplay(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
			continue
		}
		if *over && s.Over == "" {
			continue
		}
		if err := out.Encode(s); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if failed {
		os.Exit(1)
	}
}
