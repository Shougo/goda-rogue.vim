package rogue

import (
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
