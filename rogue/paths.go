package rogue

import (
	"os"
	"path/filepath"
	"runtime"
)

// The files of the player: the replay of the last run, the replays kept
// and saved, the records, the state files, the memos and the user's
// dungeons, in a data directory. The Vim script tells what only it knows
// (setup: g:goda_rogue#data_dir, Neovim's stdpath('data')); the paths are
// made here (Shougo 2026-12-01: as little Vim script as can be).

// dataDir is the data directory; empty until the Vim script tells it (in
// tests, say): then there are no default paths.
var dataDir string

// Setup is what the Vim script tells before each request.
type Setup struct {
	// DataDir is g:goda_rogue#data_dir, expanded; empty if not set.
	DataDir string `json:"data_dir"`
	// NvimData is stdpath('data') of Neovim; empty in Vim.
	NvimData string `json:"nvim_data"`
	// Language is g:goda_rogue#language (i18n.go).
	Language string `json:"language"`
	// NoBraille and NoEffects are the options braille and effects, off
	// (goda_rogue#set_option()): no braille at all, for a font without it;
	// no traces of what flies and burns.
	NoBraille bool `json:"no_braille"`
	NoEffects bool `json:"no_effects"`
	// NoBlocks is set where ▀ is not one cell wide ('ambiwidth'): the
	// pictures of them are drawn of spaces (blocks.go).
	NoBlocks bool `json:"no_blocks"`
}

// apply sets the data directory, the user's dungeons and the language.
func (s Setup) apply() {
	dataDir = dataDirOf(s.DataDir, s.NvimData, os.Getenv, runtime.GOOS == "windows")
	userDungeonDir = filepath.Join(dataDir, "dungeons")
	Language = s.Language
	noBraille, noEffects, noBlocks = s.NoBraille, s.NoEffects, s.NoBlocks
}

// dataDirOf is the data directory: the one set, or goda-rogue in the data
// directory of the editor: Neovim's stdpath('data'), else (Vim)
// $XDG_DATA_HOME/vim, %LOCALAPPDATA%/vim on Windows, or
// ~/.local/share/vim.
func dataDirOf(set, nvimData string, getenv func(string) string, windows bool) string {
	if set != "" {
		return set
	}
	base := nvimData
	switch {
	case base != "":
	case getenv("XDG_DATA_HOME") != "":
		base = filepath.Join(getenv("XDG_DATA_HOME"), "vim")
	case windows && getenv("LOCALAPPDATA") != "":
		base = filepath.Join(getenv("LOCALAPPDATA"), "vim")
	default:
		home := getenv("HOME")
		if home == "" {
			home, _ = os.UserHomeDir()
		}
		base = filepath.Join(home, ".local", "share", "vim")
	}
	return filepath.Join(base, "goda-rogue")
}

// dataPath is the file name in the data directory ("" without one).
func dataPath(name ...string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(append([]string{dataDir}, name...)...)
}

// botReplayFile is the name of the replay of the last run of a bot, in the
// directory of the replays.
const botReplayFile = "bot.replay"

// The paths of the data directory.
func lastReplayPath() string { return dataPath("last.replay") }
func replayDir() string      { return dataPath("replays") }
func botReplayPath() string  { return dataPath("replays", botReplayFile) }
func stateDir() string       { return dataPath("states") }

// orPath is path, or def if it is empty.
func orPath(path, def string) string {
	if path == "" {
		return def
	}
	return path
}

// dataPaths are the paths the Vim script shows or opens (paths).
func dataPaths() map[string]string {
	return map[string]string{
		"data_dir":    dataDir,
		"last_replay": lastReplayPath(),
		"bot_replay":  botReplayPath(),
		"memo":        dataPath("memo.txt"),
		"run_memo":    dataPath("run_memo.txt"),
	}
}
