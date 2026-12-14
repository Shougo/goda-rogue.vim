package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// playPositions plays each position of the directory dir (analyze
// -positions) on by a bot of newBot, reseeded n ways (seeds "1" to n),
// jobs at once, and prints a line a try and the share of the tries that
// left the floor alive.
func playPositions(w io.Writer, dir string, n, jobs int, newBot func(int) *rogue.Bot) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.replay"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	type try struct {
		file, seed string
		r          rogue.PositionResult
		err        error
	}
	tries := make([]try, 0, len(files)*n)
	for _, f := range files {
		for k := 1; k <= n; k++ {
			tries = append(tries, try{file: f, seed: strconv.Itoa(k)})
		}
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for range max(jobs, 1) {
		wg.Go(func() {
			for i := range next {
				t := &tries[i]
				text, err := os.ReadFile(t.file)
				if err != nil {
					t.err = err
					continue
				}
				t.r, t.err = rogue.PlayPosition(string(text), t.seed, newBot(i))
			}
		})
	}
	for i := range tries {
		next <- i
	}
	close(next)
	wg.Wait()
	left := 0
	for _, t := range tries {
		if t.err != nil {
			return fmt.Errorf("%s seed %s: %w", t.file, t.seed, t.err)
		}
		flag := 0
		if t.r.Left {
			flag = 1
			left++
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%s\n", filepath.Base(t.file), t.seed, flag, t.r.Turns, t.r.Over)
	}
	fmt.Fprintf(w, "left the floor alive: %d of %d (%d positions x %d seeds)\n", left, len(tries), len(files), n)
	return nil
}
