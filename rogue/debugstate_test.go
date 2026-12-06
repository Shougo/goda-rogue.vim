package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stateText is the text of the state file name of testdata/states.
func stateText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "states", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestLoadState: a state file sets the floor, the player, its items, the
// monsters and the traps.
func TestLoadState(t *testing.T) {
	g := NewGame(cave(), "state")
	g.DebugMode = true
	if err := g.Do("debug", []string{"state", stateText(t, "water.txt")}); err != nil {
		t.Fatal(err)
	}
	if g.Depth != 12 || g.Player != (Point{2, 2}) || g.Stairs != (Point{10, 3}) {
		t.Fatalf("depth %d, player %v, stairs %v", g.Depth, g.Player, g.Stairs)
	}
	if g.Level.At(Point{5, 2}) != TileWater || g.Level.At(Point{12, 3}) != TileCorridor || len(g.Level.Rooms) != 1 {
		t.Errorf("terrain: rooms %v", g.Level.Rooms)
	}
	if g.PlayerLevel != 5 || g.HP != 40 || g.MaxHP != 50 || g.Strength != 9 || g.Fullness != 80 || g.Gold != 300 {
		t.Errorf("player: level %d, HP %d/%d, strength %d, fullness %d, gold %d", g.PlayerLevel, g.HP, g.MaxHP, g.Strength, g.Fullness, g.Gold)
	}
	sword := g.equipped(CategoryWeapon)
	if sword == nil || sword.Upgrade != 3 || strings.Join(sword.Seals, ",") != "会,錆" || len(g.Inventory) != 2 {
		t.Fatalf("inventory %v", g.Inventory)
	}
	if len(g.Items) != 1 || !g.Items[0].Cursed || len(g.Monsters) != 1 || !g.Monsters[0].Dozing || g.Monsters[0].HP != 5 {
		t.Errorf("items %v, monsters %v", g.Items, g.Monsters)
	}
	if len(g.Traps) != 1 || !g.Traps[0].Found || !g.identified["otogiri"] || g.identified["shikibetsu"] {
		t.Errorf("traps %v", g.Traps)
	}
	if !g.Debugged {
		t.Error("not marked")
	}
	// Only its message, not those of the game before it (1F に着いた).
	if g.Message != "12F の状態を読み込んだ。" || len(g.Log) != 1 {
		t.Errorf("message %q, log %q", g.Message, g.Log)
	}
}

// TestDumpState: a scene written and read again is the same.
func TestDumpState(t *testing.T) {
	g := NewGame(cave(), "dump")
	g.DebugMode = true
	for range 40 {
		g.Do("move", []string{"right"})
	}
	text := g.DumpState()
	h := NewGame(cave(), "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatal(err)
	}
	if again := h.DumpState(); strings.SplitN(again, "\n", 2)[1] != strings.SplitN(text, "\n", 2)[1] {
		t.Errorf("dumped again:\n%s\nfirst:\n%s", again, text)
	}
}

// TestDumpStateStates: the states of the player and of a monster that a
// staff or a grass brings (無敵, 怒り, 透明) are kept in a state file; a
// monster enraged by its ability (怒り alone) apart from the state of the
// staff (怒り=N).
func TestDumpStateStates(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.DebugMode = true
	g.Unhurt, g.Rage = 5, 3
	m := place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 1})
	m.Unhurt, m.Rage, m.Invisible, m.Enraged = 4, 6, true, true
	text := g.DumpState()
	for _, want := range []string{"無敵=5", "怒り=3", "無敵=4", "怒り=6", "透明", "怒り "} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	h := NewGame(cave(), "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatal(err)
	}
	if h.Unhurt != 5 || h.Rage != 3 {
		t.Errorf("player: 無敵 %d, 怒り %d", h.Unhurt, h.Rage)
	}
	if hm := h.MonsterAt(m.Pos); hm == nil || hm.Unhurt != 4 || hm.Rage != 6 || !hm.Invisible || !hm.Enraged {
		t.Errorf("monster %+v", hm)
	}
	if again := h.DumpState(); strings.SplitN(again, "\n", 2)[1] != strings.SplitN(text, "\n", 2)[1] {
		t.Errorf("dumped again:\n%s\nfirst:\n%s", again, text)
	}
}

// TestStateErrors: a wrong state file says where.
func TestStateErrors(t *testing.T) {
	g := NewGame(cave(), "state")
	g.DebugMode = true
	for _, text := range []string{"ダンジョン\tdeep", "階\t999", "持ち物\tnothing", "敵\t1,1 nothing", "主人公\t0,0\n地形\n###\n#.#\n###", "地形\n#X#", "持ち物\tyakusou 祝福 呪い", "店\tnothing 1,1,2,2", "状態\t空腹", "敵\t1,1 nezumi1 速さ=光速", "敵\t1,1 nezumi1 混乱=x"} {
		if err := g.Do("debug", []string{"state", text}); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

// TestReplayState: a replay keeps the text of a state file (tabs and
// line breaks quoted), and replays it.
func TestReplayState(t *testing.T) {
	for _, s := range []string{"plain", "a\tb\nc", `"quoted`} {
		if got, err := unquoteArg(quoteArg(s)); err != nil || got != s {
			t.Errorf("%q -> %q (%v)", s, got, err)
		}
	}
	if quoteArg("plain") != "plain" {
		t.Error("plain quoted")
	}
	// Written and read again, then replayed.
	g := NewGame(cave(), "replay")
	g.DebugMode = true
	path := filepath.Join(t.TempDir(), "state.replay")
	rec, err := NewRecorder(path, g)
	if err != nil {
		t.Fatal(err)
	}
	text := stateText(t, "water.txt")
	if err := g.Do("debug", []string{"state", text}); err != nil {
		t.Fatal(err)
	}
	if err := rec.Action(0, "debug", []string{"state", text}, g.takeEvents()); err != nil {
		t.Fatal(err)
	}
	rec.Close()
	rp, err := ReadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.Actions) != 1 || rp.Actions[0].Args[1] != text {
		t.Fatalf("actions %+v", rp.Actions)
	}
	h, err := rp.Play(cave(), len(rp.Actions))
	if err != nil {
		t.Fatal(err)
	}
	if h.Depth != 12 || h.Player != (Point{2, 2}) {
		t.Errorf("replayed: depth %d, player %v", h.Depth, h.Player)
	}
}

// TestDumpShopState: the shop, its shopkeepers, the monster house and the
// states of the player and the monsters are written and read again.
func TestDumpShopState(t *testing.T) {
	g := shopGame(t, "yorozu")
	g.DebugMode = true
	m := g.spawnNear(g.Dungeon.Monster("nezumi1"))
	m.Confused, m.Bound, m.Enraged, m.Speed = 5, 3, true, SpeedDouble
	g.Shop.Keepers[0].Angry = true
	g.Shop.Robbed = true
	g.Confused, g.PowerUp, g.Prevent, g.Frozen = 4, 20, true, true
	text := g.DumpState()
	for _, want := range []string{"店\tyorozu ", " 泥棒\n", "店主 家=", "敵対", "混乱=5", "かなしばり=3", "怒り", "速さ=倍速", "状態\t混乱=4 パワーアップ=20 予防 停止"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	h := NewGame(cave(), "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatal(err)
	}
	if h.Shop == nil || len(h.Shop.Keepers) != len(g.Shop.Keepers) || !h.inShop(h.Shop.Keepers[0].home) || !h.Shop.Robbed {
		t.Fatalf("shop %+v", h.Shop)
	}
	if again := h.DumpState(); strings.SplitN(again, "\n", 2)[1] != strings.SplitN(text, "\n", 2)[1] {
		t.Errorf("dumped again:\n%s\nfirst:\n%s", again, text)
	}
}

// TestStateRelic: a relic is written and read again, its bonus too
// (Shougo 2026-12-07).
func TestStateRelic(t *testing.T) {
	g := NewGame(cave(), "relic")
	g.DebugMode = true
	it := putAtFoot(g, "katana")
	it.Relic, it.RelicBonus, it.MoreSlots, it.Seals = RelicGold, 7, 2, []string{"会"}
	text := g.DumpState()
	if !strings.Contains(text, "katana 印=会 枠+2 金神器=7") {
		t.Fatalf("%s", text)
	}
	h := NewGame(cave(), "other")
	h.DebugMode = true
	if err := h.Do("debug", []string{"state", text}); err != nil {
		t.Fatal(err)
	}
	if got, ok := h.ItemAt(g.Player); !ok || got.Relic != RelicGold || got.RelicBonus != 7 || got.MoreSlots != 2 {
		t.Errorf("%+v", got)
	}
}
