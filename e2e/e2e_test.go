// Package e2e runs the game in a real Vim and Neovim: the scenario
// testdata/test.vim (and screen.vim), with the binary of the repository.
package e2e

import (
	"path/filepath"
	"testing"

	"github.com/Shougo/goda.vim/sdk/e2etest"
)

// setup builds the binary, and returns the environment of the scenario.
func setup(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	bin := e2etest.Build(t, "goda-rogue", "..")
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return append(e2etest.Environ(),
		"GODA_VIM_DIR="+e2etest.ModuleDir(t, "github.com/Shougo/goda.vim"),
		"GODA_ROGUE_DIR="+root,
		"GODA_ROGUE_BINARY="+bin,
		"GODA_ROGUE_RESULT="+filepath.Join(dir, "result"),
	)
}

func run(t *testing.T, env []string, name string, args ...string) {
	t.Helper()
	e2etest.Run(t, env, "GODA_ROGUE_RESULT", name, args...)
}

func script(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVim(t *testing.T) {
	vim := e2etest.Editor(t, "GODA_VIM", "vim")
	env := setup(t)
	run(t, env, vim, "-N", "-u", "NONE", "-i", "NONE", "-n", "-es", "-S", script(t, "test.vim"))
}

// TestVimScreen: the screen of Vim follows a bot watched with no key typed
// (Vim does not redraw by itself after what a channel calls).
func TestVimScreen(t *testing.T) {
	vim := e2etest.Editor(t, "GODA_VIM", "vim")
	env := setup(t)
	run(t, env, vim, "-N", "-u", "NONE", "-i", "NONE", "-n", "-es", "-S", script(t, "screen.vim"))
}

func TestNeovim(t *testing.T) {
	nvim := e2etest.Editor(t, "GODA_NVIM", "nvim")
	env := setup(t)
	run(t, env, nvim, "--headless", "--clean", "-n", "-S", script(t, "test.vim"))
}

// TestMappings: no key of the examples of README.md and of the help waits
// for a longer global mapping of the user's (<nowait>).
func TestMappings(t *testing.T) {
	for _, e := range []struct {
		env, name string
		args      []string
	}{
		{"GODA_VIM", "vim", []string{"-N", "-u", "NONE", "-i", "NONE", "-n", "-es"}},
		{"GODA_NVIM", "nvim", []string{"--headless", "--clean", "-n"}},
	} {
		t.Run(e.name, func(t *testing.T) {
			editor := e2etest.Editor(t, e.env, e.name)
			run(t, setup(t), editor, append(e.args, "-S", script(t, "mappings.vim"))...)
		})
	}
}
