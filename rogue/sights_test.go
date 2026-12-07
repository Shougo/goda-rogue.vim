package rogue

import (
	"strings"
	"testing"
)

// TestSights: the window of what the player sees comes with look and with
// the action sights (no turn, not recorded); an enemy has its HP and the
// damage either way, each where it is.
func TestSights(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	m := place(g, kind("nezumi1"), Point{r.X + 3, r.Y})
	m.HP = 2
	g.Items = append(g.Items, &Item{Def: g.Dungeon.Item("yakusou"), Glyph: "草", Pos: Point{r.X + 5, r.Y + 2}})
	g.Player = Point{r.X, r.Y}
	if s := g.Render(Size{80, 24}); s.Sights != nil {
		t.Fatal("the window without asking")
	}
	turn := g.Turn
	if err := g.Do("sights", nil); err != nil || g.Turn != turn || recorded("sights") {
		t.Fatalf("%v, turn %d to %d", err, turn, g.Turn)
	}
	s := g.Render(Size{80, 24})
	if s.Sights == nil || len(s.Sights.Lines) != 2 {
		t.Fatalf("window %+v", s.Sights)
	}
	lo, hi := g.blowRange(m)
	if want := "鼠  HP 2/"; !strings.Contains(s.Sights.Lines[0], want) || !strings.Contains(s.Sights.Lines[0], "与 "+span(lo, hi)+"（1発）") || !strings.HasSuffix(s.Sights.Lines[0], "右3") {
		t.Errorf("enemy %q", s.Sights.Lines[0])
	}
	if !strings.Contains(s.Sights.Lines[1], "薬草") || strings.Contains(s.Sights.Lines[1], "Bot") {
		t.Errorf("item %q", s.Sights.Lines[1])
	}
	g.Do("sights", nil)
	if g.Render(Size{80, 24}).Sights != nil {
		t.Error("the window stays")
	}
	// Looking shows it.
	g.Do("look", nil)
	if !g.ShowSights || g.Prompt == nil {
		t.Errorf("look: window %v, prompt %+v", g.ShowSights, g.Prompt)
	}
}

// TestSightsBot: with a bot, the window tells the rule it last acted by
// and what it makes of each item: picked up, not wanted, or with a full
// inventory, not worth a trade or traded for.
func TestSightsBot(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.Player = Point{r.X, r.Y}
	herb := &Item{Def: g.Dungeon.Item("yakusou"), Glyph: "草", Pos: Point{r.X + 3, r.Y}}
	g.Items = append(g.Items, herb)
	b := NewBot(BotCareful, 1)
	b.rule = "道具を拾う"
	l := g.sightList(b)
	if l.Lines[0] != "Bot：道具を拾う" || !strings.HasSuffix(l.Lines[1], "Bot：拾う") {
		t.Errorf("room left: %q", l.Lines)
	}
	full(g)
	if v := b.itemView(g, herb); !strings.HasPrefix(v, "持ち物がいっぱい：") {
		t.Errorf("full: %q", v)
	}
	// Another grass of the kind it is full of: not worth a trade.
	*herb = Item{Def: g.Dungeon.Item("konran"), Glyph: "草", Pos: herb.Pos}
	if v := b.itemView(g, herb); !strings.HasPrefix(v, "持ち物がいっぱい：入れ替えるほどの値打ちがない") && !strings.HasPrefix(v, "いらない") {
		t.Errorf("one more grass of confusion: %q", v)
	}
	herb.ForSale = true
	if v := b.itemView(g, herb); v != "店の品" {
		t.Errorf("goods: %q", v)
	}
}
