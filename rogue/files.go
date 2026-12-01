package rogue

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The files the Vim script asks for by name: the replays saved, and the
// state files (debugstate.go). They were the Vim script's (Shougo
// 2026-12-01: as little Vim script as can be).

// timeName is the name of a file saved without one: the date and time.
func timeName(now time.Time) string { return now.Format("20060102-150405") }

// saveReplay copies the replay file src into the directory dir as name
// (the date and time if empty; ".replay" may be left out), and returns
// its path.
func saveReplay(src, dir, name string, now time.Time) (string, error) {
	b, err := os.ReadFile(src)
	if errors.Is(err, os.ErrNotExist) {
		return "", errors.New("no replay: play a run first")
	}
	if err != nil {
		return "", err
	}
	if name == "" {
		name = timeName(now)
	}
	if !strings.HasSuffix(name, ".replay") {
		name += ".replay"
	}
	dst := filepath.Join(dir, name)
	if samePath(src, dst) {
		return "", fmt.Errorf("the replay is %s already: another name", dst)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		return "", fmt.Errorf("could not write %s: %w", dst, err)
	}
	return dst, nil
}

// statePath is the path of the state file name: a file, or a name in the
// directory dir (".txt" may be left out).
func statePath(dir, name string) string {
	if fi, err := os.Stat(name); err == nil && !fi.IsDir() {
		return name
	}
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil || strings.HasSuffix(name, ".txt") {
		return path
	}
	return path + ".txt"
}

// readState returns the text of the state file name (statePath).
func readState(dir, name string) (string, error) {
	path := statePath(dir, name)
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("no state file: %s", path)
	}
	return string(b), nil
}

// stateNames are the names of the state files of the directory dir, to
// complete.
func stateNames(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	names := []string{}
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".txt"))
	}
	slices.Sort(names)
	return names
}

// writeState writes text as the state file name (the date and time if
// empty) in the directory dir, and returns its path.
func writeState(dir, name, text string, now time.Time) (string, error) {
	if name == "" {
		name = timeName(now)
	}
	if !strings.HasSuffix(name, ".txt") {
		name += ".txt"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", fmt.Errorf("could not write %s: %w", path, err)
	}
	return path, nil
}
