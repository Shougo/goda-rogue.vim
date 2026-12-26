// Package against loads a dungeon as it was before an edit, for the flag
// -against of cmd/floors and cmd/analyze.
package against

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// builtinDir is the directory of the built-in dungeons in the repository.
const builtinDir = "rogue/dungeons"

// Usage tells what the flag takes, after what the command does with it.
const Usage = "a dungeon, as -dungeon, or a git revision (HEAD: before the edits not committed) of the files of -dungeon"

// Load loads what -against names for the dungeon of -dungeon, as the course
// plays it if not "": another dungeon, or the same at a git revision, with
// the files of the dungeons it is based on at that revision too, where they
// are in the same repository. Only the data are of the revision: the game
// and the bots are those of now.
func Load(dungeon, course, name string) (*rogue.Dungeon, error) {
	d, err := load(dungeon, name)
	if err == nil && course != "" {
		d, err = d.PlayCourse(course)
	}
	if err != nil {
		return nil, fmt.Errorf("-against %s: %w", name, err)
	}
	return d, nil
}

// load is Load without a course.
func load(dungeon, against string) (*rogue.Dungeon, error) {
	builtin := rogue.BuiltinDungeons()
	if _, err := os.Stat(filepath.Join(against, "header.txt")); err == nil || slices.Contains(builtin, against) {
		return rogue.LoadNamed(against)
	}
	if slices.Contains(builtin, dungeon) {
		// (go run builds in the files of the repository it is run in.)
		files, err := filesAt(".", against, builtinDir)
		if err != nil {
			return nil, err
		}
		return rogue.LoadFrom(files, nil, dungeon)
	}
	dir, err := filepath.Abs(dungeon)
	if err != nil {
		return nil, err
	}
	// The user's dungeons beside it, which it may be based on, come along,
	// unless the repository is the dungeon's own.
	name := filepath.Base(dir)
	prefix, err := git(dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	p := strings.TrimSuffix(strings.TrimSpace(string(prefix)), "/")
	if p == "" {
		files, err := filesAt(dir, against, "")
		if err != nil {
			return nil, err
		}
		return rogue.LoadFrom(nil, under{name, files, os.DirFS(filepath.Dir(dir))}, rogue.UserPrefix+name)
	}
	up := ""
	if i := strings.LastIndex(p, "/"); i >= 0 {
		up = p[:i]
	}
	files, err := filesAt(dir, against, up)
	if err != nil {
		return nil, err
	}
	return rogue.LoadFrom(nil, files, rogue.UserPrefix+p[strings.LastIndex(p, "/")+1:])
}

// under is the directory name with the files of files, beside those of
// beside.
type under struct {
	name          string
	files, beside fs.FS
}

func (u under) Open(name string) (fs.File, error) {
	if name == u.name {
		return u.files.Open(".")
	}
	if rest, ok := strings.CutPrefix(name, u.name+"/"); ok {
		return u.files.Open(rest)
	}
	return u.beside.Open(name)
}

// filesAt returns the files of the directory path (from the top of the git
// repository that dir is in, "" for the top) at the revision rev.
func filesAt(dir, rev, path string) (fs.FS, error) {
	// (Not an option of git, nor a path in the revision.)
	if strings.HasPrefix(rev, "-") || strings.Contains(rev, ":") {
		return nil, fmt.Errorf("neither a dungeon nor a git revision")
	}
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	b, err := git(strings.TrimSpace(string(top)), "archive", "--format=zip", rev+":"+path)
	if err != nil {
		return nil, fmt.Errorf("neither a dungeon nor a git revision with its files: %w", err)
	}
	return zip.NewReader(bytes.NewReader(b), int64(len(b)))
}

// git runs git in dir and returns what it prints.
func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if s := strings.TrimSpace(stderr.String()); s != "" {
			return nil, errors.New(s)
		}
		return nil, err
	}
	return out, nil
}
