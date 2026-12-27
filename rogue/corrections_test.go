package rogue

import (
	"math/big"
	"slices"
	"strings"
	"testing"
)

// TestRatesText: the rates alike are told together, and those of 1 not.
func TestRatesText(t *testing.T) {
	r := func(a, b int64) *big.Rat { return big.NewRat(a, b) }
	for want, v := range map[string]rates{
		"":                   {nil, r(1, 1), nil},
		"HP・攻撃 1.8倍":         {r(9, 5), r(9, 5), nil},
		"HP 0.825倍 攻撃・防御 2倍": {r(33, 40), r(2, 1), r(2, 1)},
	} {
		if got := v.text(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestCorrections: what the dungeons tell of the corrections of their
// monsters.
func TestCorrections(t *testing.T) {
	for id, want := range map[string][]string{
		"forget":   {"敵の強さ：ランク2〜4 HP・攻撃 2倍", "深さ補正：26F から 5 階ごとに 敵の攻撃 +5% ずつ"},
		"gogo":     {"敵の強さ：ランク2〜4 HP・攻撃 1.2倍"},
		"kurayami": {"敵の強さ：すべて HP 0.825倍 攻撃 1.05倍"},
		"gogofar5": {"敵の強さ：ランク3 HP・攻撃 1.3倍", "敵の強さ：ランク4 HP・攻撃 1.5倍"},
		"gogofar": {"敵の強さ：ランク2 HP・攻撃 1.5倍", "10F： 敵の強さ：ランク3〜4 HP・攻撃 1.2倍",
			"20F： 敵の強さ：ランク3〜4 HP・攻撃 1.75倍"},
		"shura": {"深さ補正：26F から 5 階ごとに 敵の攻撃 +5% ずつ"},
	} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.allCorrections(); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

// TestCorrectionText: looking at a monster tells the rates of the dungeon,
// its levels beyond its rank and the depth, those it has.
func TestCorrectionText(t *testing.T) {
	g, r := roomGame(t, 10, 4)
	see := func(dungeon, id string, depth int, want string) {
		t.Helper()
		d, err := LoadBuiltin(dungeon)
		if err != nil {
			t.Fatal(err)
		}
		g.Dungeon, g.Depth = d, depth
		m := g.deepen(place(g, d.tableMonster(id), Point{r.X + 3, r.Y}))
		if got := g.correctionText(m); got != want {
			t.Errorf("%s %s: %q, want %q", dungeon, id, got, want)
		}
		g.sights, g.Message = []sight{{pos: m.Pos, monster: m}}, ""
		g.lookAt(0)
		if !strings.Contains(g.Message, want) {
			t.Errorf("%q does not tell %q", g.Message, want)
		}
	}
	see("cave", "nezumi1", 1, "")
	see("forget", "ryu4", 28, "強さの倍率 HP・攻撃 2倍  深さ補正 攻撃 +5%")
	see("shura", "ryu4+1", 95, "ランク超過 攻撃 1.3倍 防御 1.2倍  深さ補正 攻撃 +70%")
	see("shura", "utsushi4", 95, "")
}
