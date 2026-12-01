package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestBotChallenges: a bot keeps the challenge of its run: it never
// tries what the challenge refuses, synthesizes nothing under 合成なし,
// and leaves no ally behind under 仲間を失わない.
func TestBotChallenges(t *testing.T) {
	d := cave()
	for _, spec := range []string{"使用禁止:草,巻物,杖,壺", "合成なし", "仲間を失わない"} {
		refused, over := 0, map[string]int{}
		for i := range 4 {
			g := NewGame(d, fmt.Sprintf("challenge%d", i))
			c, err := NewChallenge("t", spec, spec)
			if err != nil {
				t.Fatal(err)
			}
			if err := g.takeChallenge(c); err != nil {
				t.Fatal(err)
			}
			b := NewBot(BotCareful, uint64(i))
			b.upgradeGear(g)
			for n := 0; n < 2000 && g.Over == ""; n++ {
				action, args := b.Next(g)
				if err := g.Do(action, args); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(g.Message, "それはできない。") {
					if refused == 0 {
						t.Logf("refused: rule %s, %s %v", b.rule, action, args)
					}
					refused++
				}
			}
			// (A pit takes the player from the ally: no fault of the
			// bot's.)
			pit := slices.ContainsFunc(g.Log, func(m string) bool { return strings.Contains(m, "落とし穴に落ちた") })
			if pit && strings.Contains(g.Over, "置いていった") {
				g.Over += "（落とし穴）"
			}
			over[fmt.Sprintf("%s %dF", g.Over, g.Depth)]++
		}
		if refused > 0 {
			t.Errorf("%s: refused %d times", spec, refused)
		}
		lost := 0
		for o, n := range over {
			if strings.Contains(o, "合成した") || strings.Contains(o, "置いていった") && !strings.Contains(o, "（落とし穴）") {
				t.Errorf("%s: %q", spec, o)
			}
			if strings.Contains(o, "倒れた") {
				lost += n
			}
		}
		// (The 鼠 keeps alive most of the time: the bots guard it.)
		if lost > 1 {
			t.Errorf("%s: the ally lost %d times of 4", spec, lost)
		}
		t.Logf("%s: %v", spec, over)
	}
}
