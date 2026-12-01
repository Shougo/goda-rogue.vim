package rogue

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var fileTime = time.Date(2026, 12, 1, 14, 30, 5, 0, time.Local)

// TestSaveReplay: copied under a name, or the date and time; not over
// itself; none to save.
func TestSaveReplay(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "last.replay")
	if _, err := saveReplay(src, dir, "x", fileTime); err == nil || !strings.Contains(err.Error(), "no replay") {
		t.Errorf("none: %v", err)
	}
	os.WriteFile(src, []byte("run"), 0o644)
	saved := filepath.Join(dir, "saved")
	for name, want := range map[string]string{"e2e": "e2e.replay", "b.replay": "b.replay", "": "20261201-143005.replay"} {
		path, err := saveReplay(src, saved, name, fileTime)
		if err != nil || path != filepath.Join(saved, want) {
			t.Errorf("%q: %q %v", name, path, err)
		}
		if b, _ := os.ReadFile(path); string(b) != "run" {
			t.Errorf("%q: %q", name, b)
		}
	}
	if _, err := saveReplay(src, dir, "last", fileTime); err == nil {
		t.Error("over itself")
	}
}

// TestStateFiles: written, listed, and read by name (with or without
// .txt) or by path.
func TestStateFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "states")
	path, err := writeState(dir, "e2e", "階\t4\n", fileTime)
	if err != nil || path != filepath.Join(dir, "e2e.txt") {
		t.Fatalf("%q %v", path, err)
	}
	writeState(dir, "", "x", fileTime)
	if names := stateNames(dir); !slices.Equal(names, []string{"20261201-143005", "e2e"}) {
		t.Errorf("names %q", names)
	}
	for _, name := range []string{"e2e", "e2e.txt", path} {
		if text, err := readState(dir, name); err != nil || text != "階\t4\n" {
			t.Errorf("%q: %q %v", name, text, err)
		}
	}
	if _, err := readState(dir, "none"); err == nil || !strings.Contains(err.Error(), "none.txt") {
		t.Errorf("none: %v", err)
	}
}
