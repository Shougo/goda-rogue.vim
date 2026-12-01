package rogue

import (
	"path/filepath"
	"testing"
)

// TestDataDirOf: the directory set, Neovim's, XDG, Windows, the home.
func TestDataDirOf(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		set, nvim string
		env       map[string]string
		windows   bool
		want      string
	}{
		{"/d", "/n", nil, false, "/d"},
		{"", "/n", map[string]string{"XDG_DATA_HOME": "/x"}, false, filepath.Join("/n", "goda-rogue")},
		{"", "", map[string]string{"XDG_DATA_HOME": "/x"}, false, filepath.Join("/x", "vim", "goda-rogue")},
		{"", "", map[string]string{"LOCALAPPDATA": "/l", "HOME": "/h"}, true, filepath.Join("/l", "vim", "goda-rogue")},
		{"", "", map[string]string{"LOCALAPPDATA": "/l", "HOME": "/h"}, false, filepath.Join("/h", ".local", "share", "vim", "goda-rogue")},
	} {
		if got := dataDirOf(c.set, c.nvim, env(c.env), c.windows); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// TestSetup: the paths follow the data directory; none without one.
func TestSetup(t *testing.T) {
	saved, savedUser, savedLang := dataDir, userDungeonDir, Language
	t.Cleanup(func() { dataDir, userDungeonDir, Language = saved, savedUser, savedLang })
	dataDir = ""
	if lastReplayPath() != "" || orPath("", stateDir()) != "" {
		t.Error("paths without a data directory")
	}
	Setup{DataDir: "/d", Language: "en"}.apply()
	if lastReplayPath() != filepath.Join("/d", "last.replay") || botReplayPath() != filepath.Join("/d", "replays", "bot.replay") ||
		userDungeonDir != filepath.Join("/d", "dungeons") || Language != "en" || dataPaths()["memo"] != filepath.Join("/d", "memo.txt") {
		t.Errorf("%q %q %q", lastReplayPath(), userDungeonDir, Language)
	}
	if orPath("x", stateDir()) != "x" {
		t.Error("orPath")
	}
}
