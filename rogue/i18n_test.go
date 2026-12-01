package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestLanguage: with Language en, a message of the catalog is said in
// English, a format with its arguments; one without a translation stays
// Japanese.
func TestLanguage(t *testing.T) {
	saved := Language
	t.Cleanup(func() { Language = saved })
	catalogs.Store("test", map[string]string{"空振りした。": "You swung at the air.", "%sを倒した。": "Defeated %s."})
	Language = "test"
	g, _ := roomGame(t, 4, 3)
	g.Monsters = nil
	g.Do("attack", nil)
	g.sayf("%sを倒した。", "鼠")
	g.say("知らない。")
	if log := strings.Join(g.Log, "|"); !strings.Contains(log, "You swung at the air.|Defeated 鼠.|知らない。") {
		t.Errorf("log %q", log)
	}
	if c := catalog("en"); c["空振りした。"] == "" {
		t.Errorf("en: %d", len(c))
	}
	Language = ""
	if tr("空振りした。") != "空振りした。" {
		t.Error("Japanese")
	}
}

// TestTranslatedArgs: sayf translates its words too (a phrase), not a
// name; the end of a run is said translated, and kept Japanese.
func TestTranslatedArgs(t *testing.T) {
	saved := Language
	t.Cleanup(func() { Language = saved })
	catalogs.Store("test2", map[string]string{
		"ここから敵が強くなっている（%s +%d%%）。": "Enemies are stronger from here (%s +%d%%).",
		"攻撃":       "attack",
		"%sに倒された":  "Defeated by %s",
		"%s。":      "%s.",
		"%sは混乱した！": "%s is confused!",
	})
	Language = "test2"
	g, _ := roomGame(t, 4, 3)
	g.sayf("ここから敵が強くなっている（%s +%d%%）。", phrase("攻撃"), 10)
	g.sayf(stateTexts[MagicConfuse].monster, "鼠")
	g.Invincible = false
	g.end(false, "%sに倒された", "鼠")
	log := strings.Join(g.Log, "|")
	for _, want := range []string{"Enemies are stronger from here (attack +10%).", "鼠 is confused!", "Defeated by 鼠."} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in %q", want, log)
		}
	}
	if g.Over != "鼠に倒された" {
		t.Errorf("over %q", g.Over)
	}
}

// TestInfoTranslated: the description of an item is translated, its
// table texts and its lines, with the name as it is.
func TestInfoTranslated(t *testing.T) {
	saved := Language
	t.Cleanup(func() { Language = saved })
	catalogs.Store("test3", map[string]string{
		"読むと、": "Read: ",
		"%sを封印する（敵は特技が、自分は口が封じられる）。": "seals %s.",
		"読むと、部屋の敵（通路では隣の敵）":          "the enemies of the room",
		"印 %d/%d": "Seals %d/%d",
	})
	Language = "test3"
	g, _ := roomGame(t, 4, 3)
	if got := effectText(g.Dungeon.Item("tekifuuin")); got != "seals the enemies of the room." {
		t.Errorf("effect %q", got)
	}
	it := &Item{Def: g.Dungeon.Item("katana")}
	g.identified[it.Def.ID] = true
	if lines := strings.Join(g.info(it), "|"); !strings.Contains(lines, "Seals 0/") {
		t.Errorf("info %q", lines)
	}
}

// TestScreenTranslated: the screen shows a prompt translated, its texts
// kept as they are for the answer; the status line and why the run is
// over are translated too.
func TestScreenTranslated(t *testing.T) {
	saved := Language
	t.Cleanup(func() { Language = saved })
	catalogs.Store("test4", map[string]string{
		"持ち物": "Items", "装備する": "Equip", "置く": "Drop",
		"%sに倒された": "defeated by %s",
		"攻撃 %d  防御 %d  %s  ちから %d/%d  持ち物 %d/%d  ターン %d（この階 %d）  歩数 %d  時間 %s  向き %s  シード %s": "Atk %d  Def %d  %s  Str %d/%d  Items %d/%d  Turn %d (%d)  Steps %d  Time %s  Facing %s  Seed %s",
	})
	Language = "test4"
	g, _ := roomGame(t, 4, 3)
	g.Prompt = &Prompt{Title: phrase("持ち物"), Choices: []string{commandEquip, commandDrop}}
	s := g.Render(Size{80, 24})
	if s.Prompt.Title != "Items" || !slices.Equal(s.Prompt.Choices, []string{"Equip", "Drop"}) {
		t.Errorf("prompt %+v", s.Prompt)
	}
	if g.Prompt.Choices[0] != commandEquip {
		t.Errorf("the prompt changed: %q", g.Prompt.Choices)
	}
	if !strings.HasPrefix(g.Status(), "Atk ") {
		t.Errorf("status %q", g.Status())
	}
	g.Invincible = false
	g.end(false, "%sに倒された", "鼠")
	if g.Over != "鼠に倒された" || g.OverText() != "defeated by 鼠" {
		t.Errorf("over %q %q", g.Over, g.OverText())
	}
}
