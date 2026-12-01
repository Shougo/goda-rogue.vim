package main

import (
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// TestNoStale: every message of the English catalog is one the code says
// (a message changed in Japanese leaves its translation behind).
func TestNoStale(t *testing.T) {
	keys, err := AllKeys(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	have, err := catalog(filepath.Join("..", "..", "rogue", "lang", "en.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for k := range have {
		if !slices.Contains(keys, k) {
			t.Errorf("stale: %q", k)
		}
	}
}

// TestKeys: the messages of the Go code: a literal said, a format, a
// constant said, a phrase of a table, the reason of the end of a run, and
// what the local say of a function says; the texts of the description of
// an item (info.go).
func TestKeys(t *testing.T) {
	keys, err := Keys(filepath.Join("..", "..", "rogue"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"空振りした。", "%sを飲んだ。", "店主「いらっしゃいませ。」", "ラッキー！",
		"%sは混乱した！", "%sに倒された", "お腹が減ってきた。", "%sには魔法が効かない！", "%sは%sを踏んだ！",
		"攻撃力 +%d。", "%sを混乱させる。", "飲むと、", "印 %d/%d",
		"装備する", "武器", "ついてきて", "持ち物", "%s [足元]", "混乱", "鈍足", "冒険の結果", "%sに倒された"} {
		if !slices.Contains(keys, k) {
			t.Errorf("no %q", k)
		}
	}
}

// TestVimKeys: the texts of the Vim script are found.
func TestVimKeys(t *testing.T) {
	keys, err := VimKeys(filepath.Join("..", "..", "autoload", "goda_rogue.vim"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(keys, "冒険を中断した。") || len(keys) < 7 {
		t.Errorf("%q", keys)
	}
}

// TestDataKeys: the descriptions of the data are found, of a dungeon, a
// challenge and a problem (the monsters of the built-in dungeons have
// none yet).
func TestDataKeys(t *testing.T) {
	keys, err := DataKeys(filepath.Join("..", "..", "rogue"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"30階を目指す、持ち込みなしの素潜りダンジョン。",
		"復活の草で生き返らない。",
		"子熊にはかなわない。草を一本使って、階段にたどり着こう。",
	} {
		if !slices.Contains(keys, k) {
			t.Errorf("no %q", k)
		}
	}
}

// verb is a verb of a format: %s, %d, %+d, %[2]s (not %%).
var verb = regexp.MustCompile(`%(?:\[(\d+)\])?[-+# 0]*\d*(?:\.\d+)?([a-zA-Z%])`)

// verbs returns the kinds of the verbs of the format s by the argument
// they take (from 1), as fmt reads them.
func verbs(s string) map[int]string {
	vs := map[int]string{}
	n := 0
	for _, m := range verb.FindAllStringSubmatch(s, -1) {
		if m[2] == "%" {
			continue
		}
		if m[1] != "" {
			n, _ = strconv.Atoi(m[1])
		} else {
			n++
		}
		vs[n] = m[2]
	}
	return vs
}

// TestVerbs: every translation takes the arguments of its Japanese, of
// the same kinds (in any order).
func TestVerbs(t *testing.T) {
	have, err := catalog(filepath.Join("..", "..", "rogue", "lang", "en.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for ja, en := range have {
		if a, b := verbs(ja), verbs(en); !maps.Equal(a, b) {
			t.Errorf("%q: %v\n%q: %v", ja, a, en, b)
		}
	}
}
