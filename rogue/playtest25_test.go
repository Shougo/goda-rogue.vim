package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The faults that Claude's playtests of bundle 24qa found (2026-12-24).

// withAbility is the kind id with the ability a alone.
func withAbility(id string, a Ability) *MonsterDef {
	d := *kind(id)
	d.Abilities = []Ability{a}
	return &d
}

// TestStoneMisses: a stone that misses the player is not told as an arrow.
func TestStoneMisses(t *testing.T) {
	g, r := roomGame(t, 5, 3)
	rules := *g.Dungeon
	rules.Rules.MonsterThrowRate = 0
	g.Dungeon = &rules
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	def := *g.Dungeon.Item("yakusou")
	def.Name = "石"
	g.arrowAtPlayer(arrow{from: m, def: &def, attack: 1})
	if !strings.Contains(g.Message, "石は当たらなかった。") {
		t.Errorf("%q", g.Message)
	}
}

// TestSnaredNotAsleep: an enemy held in a トラばさみ is told so, not asleep,
// in the list and looked at; put to sleep after it, asleep.
func TestSnaredNotAsleep(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	g.monsterSprings(m, &Trap{Def: &TrapDef{Name: "トラばさみ", Effect: TrapSnare, Strength: 3}, Pos: m.Pos})
	for _, got := range []string{g.monsterGlance(m), strings.Join(g.monsterLines(m), " ")} {
		if !strings.Contains(got, "トラばさみ(3)") || strings.Contains(got, "眠") {
			t.Errorf("held: %q", got)
		}
	}
	for range 3 {
		g.monstersAct()
	}
	m.take(MagicSleep, false)
	if got := g.monsterGlance(m); strings.Contains(got, "トラばさみ") || !strings.Contains(got, "眠っている") {
		t.Errorf("asleep: %q", got)
	}
}

// TestGlanceShot: the list tells the most of a shot and the damage of a
// swoop, in place of 特殊; the most is never passed.
func TestGlanceShot(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.HP, g.MaxHP = 10000, 10000
	m := place(g, withAbility("nezumi1", Ability{Name: AbilityKnight, Values: []int{40}}), Point{r.X + 3, r.Y})
	if got := g.monsterGlance(m); !strings.Contains(got, "＋舞い降り 40") || strings.Contains(got, "特殊") {
		t.Errorf("a bird: %q", got)
	}
	arrows := slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool { return d.Category == CategoryArrow })
	shoot := Ability{Name: AbilityShoot, Values: []int{5, 100, 0, 0}, Item: g.Dungeon.Items[arrows].ID}
	m.Def = withAbility("nezumi1", shoot)
	most := g.shotMost(m)
	if got := g.monsterGlance(m); most <= 0 || !strings.Contains(got, fmt.Sprintf("＋射撃 %d", most)) || strings.Contains(got, "特殊") {
		t.Errorf("an archer: %q", got)
	}
	seen := 0
	for range 500 {
		hp := g.HP
		g.shootAt(m, shoot)
		seen = max(seen, hp-g.HP)
	}
	if seen != most {
		t.Errorf("the most told %d, seen %d", most, seen)
	}
}

// TestPitTellsHow: walking onto a pit found tells how to fall into it.
func TestPitTellsHow(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	rules := *g.Dungeon
	rules.Rules.FoundTrapsSafe = true
	g.Dungeon = &rules
	pit := &Trap{Def: &TrapDef{Name: "落とし穴", Effect: TrapPit}, Pos: g.Player, Found: true}
	if g.stepOn(pit); !strings.Contains(g.Message, "落とし穴がある") || !strings.Contains(g.Message, commandStep) {
		t.Errorf("%q", g.Message)
	}
}

// TestSecondWindWarns: the second wind says that the next ends the run.
func TestSecondWindWarns(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	g.Monsters = nil
	g.Wind = 1
	g.FloorTurns = g.Dungeon.Rules.WindTurns[1] - 1
	if wait(t, g, 1); g.Wind != 2 || !strings.Contains(g.Message, "冒険が終わる") {
		t.Errorf("wind %d: %q", g.Wind, g.Message)
	}
}

// TestSanctuaryRead: read, a scroll of 聖域 tells that it works put down.
func TestSanctuaryRead(t *testing.T) {
	g, _ := roomGame(t, 5, 3)
	i := slices.IndexFunc(g.Dungeon.Items, func(d *ItemDef) bool { return d.Effect == EffectSanctuary })
	it := carry(g, g.Dungeon.Items[i].ID, 0)
	if command(t, g, it, "読む"); !strings.Contains(g.Message, "床に置くと効く") {
		t.Errorf("%q", g.Message)
	}
}

// TestBargainShows: a bracelet of 値切り is known once the player wearing
// it sees the goods of a shop, not before, nor worn by it.
func TestBargainShows(t *testing.T) {
	d := cave()
	i := slices.IndexFunc(d.Items, func(d *ItemDef) bool { return d.Effect == EffectBargain })
	id := d.Items[i].ID
	// (With another of its price not known: the price does not tell it.)
	j := slices.IndexFunc(d.Items, func(o *ItemDef) bool {
		return o.ID != id && o.Category == CategoryBracelet && o.Price == d.Items[i].Price
	})
	g, r := priceShop(t, id, d.Items[j].ID)
	b := carry(g, id, 0)
	b.Equipped = true
	if g.endTurn(false); g.identified[id] {
		t.Error("known with nothing for sale")
	}
	g.Items = []*Item{{Def: d.Item("yakusou"), Pos: Point{r.X + 2, r.Y + 1}, ForSale: true}}
	if g.endTurn(false); !g.identified[id] || b.used {
		t.Errorf("known %v, used %v: %q", g.identified[id], b.used, g.Message)
	}
}

// TestShopWallsPlain: no wall of a shop sparkles (Shougo 2026-12-24), while
// those of other rooms on its floor do.
func TestShopWallsPlain(t *testing.T) {
	d, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	shops, others := 0, 0
	for seed := range 60 {
		g := NewGame(d, fmt.Sprint("walls", seed))
		for range 15 {
			g.descend()
			if g.Shop == nil {
				continue
			}
			shops++
			for p, h := range g.Level.Hidden {
				if h.Kind != HiddenSparkle {
					continue
				}
				others++
				if slices.ContainsFunc(around, func(d Point) bool { return g.Shop.Area.Contains(p.Add(d)) }) {
					t.Errorf("seed %d %dF: a sparkling wall of the shop at %v", seed, g.Depth, p)
				}
			}
		}
	}
	if shops == 0 || others == 0 {
		t.Errorf("%d shops, %d sparkling walls on their floors", shops, others)
	}
	t.Logf("%d shops, %d sparkling walls elsewhere", shops, others)
}

// TestSealedCannotSell: with the mouth sealed, an item put down in a shop is
// not sold (nor asked about), and can be taken back.
func TestSealedCannotSell(t *testing.T) {
	g, _ := priceShop(t)
	it := carry(g, "yakusou", 0)
	g.Sealed = true
	if command(t, g, it, commandDrop); g.Prompt != nil || it.ForSale || !strings.Contains(g.Message, "売れない") {
		t.Errorf("sealed: %+v, %q", g.Prompt, g.Message)
	}
	g.Do("pickup", nil)
	g.Sealed = false
	if command(t, g, it, commandDrop); g.Prompt == nil || g.Prompt.kind != promptSell {
		t.Errorf("unsealed: %q", g.Message)
	}
}
