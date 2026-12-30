package rogue

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The menu リプレイの続きを遊ぶ (Shougo 2026-12-31: to play on from where
// another player was, without goda_rogue#continue()): which replay, of
// those saved or by its path, then from which turn.

// The reasons a replay cannot be played on from, beside those of a run that
// cannot be resumed (LastRun.Reason).
var (
	reasonNoFile  = phrase("ファイルがない")
	reasonLastRun = phrase("最後の冒険のリプレイは、先に保存する")
	reasonNoTurn  = phrase("続けられるターンがない")
)

// savedReplay is a replay in the directory of the replays.
type savedReplay struct {
	path    string
	name    string
	dungeon string
	started time.Time
	saved   time.Time
	broken  bool
}

// savedReplays are the replays saved in the directory dir, the newest file
// first; not that of the last run of a bot, nor those kept by themselves
// (in directories under it). One that cannot be read is listed too.
func savedReplays(dir string) []savedReplay {
	paths, _ := filepath.Glob(filepath.Join(dir, "*.replay"))
	var list []savedReplay
	names := map[string]string{}
	for _, path := range paths {
		fi, err := os.Stat(path)
		if err != nil || fi.IsDir() || filepath.Base(path) == botReplayFile {
			continue
		}
		r := savedReplay{path: path, name: strings.TrimSuffix(filepath.Base(path), ".replay"), saved: fi.ModTime()}
		rp, err := ReadReplay(path)
		if err != nil {
			r.broken = true
			list = append(list, r)
			continue
		}
		r.started = rp.Started
		if _, ok := names[rp.Dungeon]; !ok {
			names[rp.Dungeon] = rp.Dungeon
			if d, err := loadDungeon(rp.Dungeon); err == nil {
				names[rp.Dungeon] = d.Name
			}
		}
		r.dungeon = names[rp.Dungeon]
		list = append(list, r)
	}
	slices.SortStableFunc(list, func(a, b savedReplay) int {
		return cmp.Or(b.saved.Compare(a.saved), cmp.Compare(a.name, b.name))
	})
	return list
}

// label is the replay in the menu.
func (r savedReplay) label() string {
	if r.broken {
		return fmt.Sprintf(tr("%s（読み込めない）"), r.name)
	}
	return trf("%s（%s  %s）", r.name, r.dungeon, r.started.Local().Format("2006-01-02 15:04"))
}

// replays asks which replay to play on from.
func (m *menu) replays() MenuReply {
	list := savedReplays(filepath.Join(m.opts.DataDir, "replays"))
	var choices []string
	for _, r := range list {
		choices = append(choices, r.label())
	}
	choices = append(choices, tr("ファイルのパスを入力する"), tr("戻る"))
	return m.ask(tr("リプレイの続きを遊ぶ"), choices, func(i int) (MenuReply, error) {
		switch {
		case i == len(list):
			return m.askReplayPath(), nil
		case i >= 0 && i < len(list):
			return m.playOn(list[i].path), nil
		}
		return m.dungeons()
	})
}

// askReplayPath asks for the path of the replay; none goes back.
func (m *menu) askReplayPath() MenuReply {
	m.answer = func(_ int, text string, ok bool) (MenuReply, error) {
		if !ok || text == "" {
			return m.replays(), nil
		}
		return m.playOn(text), nil
	}
	return MenuReply{Prompt: &Prompt{Title: tr("リプレイのファイルのパス"), Input: true, File: true}}
}

// playOn plays on from the replay path: it is replayed first, to tell why
// it cannot be before the run there is is left, and until which turn it
// can.
func (m *menu) playOn(path string) MenuReply {
	if samePath(path, m.opts.Replay) {
		return m.noPlayOn(reasonLastRun, "")
	}
	last := lastRun(path)
	turns := last.Turn
	switch last.State {
	case "none":
		return m.noPlayOn(reasonNoFile, path)
	case "broken":
		return m.noPlayOn(last.Reason, last.Error)
	case "over":
		// (Before the turn it ended in.)
		if turns--; turns < 1 {
			return m.noPlayOn(reasonNoTurn, "")
		}
	}
	if turns < 1 {
		return m.continueFrom(path, 0)
	}
	return m.askTurn(path, last, turns, "")
}

// noPlayOn says why the replay cannot be played on from (detail, for a bug
// report, goes in the messages), then asks which again.
func (m *menu) noPlayOn(reason, detail string) MenuReply {
	r := m.ask(trf("このリプレイの続きは遊べない（%s）", tr(reason)), []string{tr("戻る")},
		func(int) (MenuReply, error) { return m.replays(), nil })
	r.Message = detail
	return r
}

// askTurn asks for the turn to play on from the replay path (its run being
// last), from 1 to turns, the last one that can be: an empty text. Another
// text is asked for again (typed), to be corrected.
func (m *menu) askTurn(path string, last LastRun, turns int, typed string) MenuReply {
	m.answer = func(_ int, text string, ok bool) (MenuReply, error) {
		if !ok {
			return m.replays(), nil
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return m.continueFrom(path, turns), nil
		}
		// (0 is not the start but the end for Continue.)
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > turns {
			return m.askTurn(path, last, turns, text), nil
		}
		return m.continueFrom(path, n), nil
	}
	return MenuReply{Prompt: &Prompt{
		Title: trf("%s %dF：続きのターン数（1〜%d、空なら最後から）", last.Name, last.Depth, turns),
		Input: true, Default: typed,
	}}
}

// continueFrom plays on from the replay path at the turn turn (0: its end).
func (m *menu) continueFrom(path string, turn int) MenuReply {
	return MenuReply{Call: menuContinue, Options: map[string]any{"from": path, "turn": turn}}
}
