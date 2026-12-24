package rogue

import (
	"strings"
	"testing"
)

// TestWhiff: 空振り makes the blows miss for 15 turns (Shougo 2026-12-01):
// a monster's on the player (from the staff), the player's (from the
// trap); a thrown thing still hits.
func TestWhiff(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 9999, 9999
	g.Facing = "right"
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MonsterHitRate, r.PlayerHitRate, r.PlayerThrowRate = 100, 100, 100 })
	g.Player = Point{r.X, r.Y + 1}
	m := place(g, kind("kuma2"), Point{r.X + 1, r.Y + 1})

	g.magicOn(m, MagicWhiff, Directions["right"], nil)
	if m.Whiff != whiffTurns {
		t.Fatalf("whiff %d", m.Whiff)
	}
	for range 5 {
		g.hitPlayer(m)
		if !strings.Contains(g.Log[len(g.Log)-1], "空振りした") {
			t.Fatalf("message %q", g.Log[len(g.Log)-1])
		}
	}
	if g.HP != 9999 {
		t.Errorf("HP %d", g.HP)
	}
	for range whiffTurns {
		m.States.actions(1, 0)
	}
	if m.Whiff != 0 {
		t.Errorf("whiff %d after its turns", m.Whiff)
	}

	// The trap, on the player.
	g.spring(&Trap{Def: g.Dungeon.Trap("karaburiwana"), Pos: g.Player}, true)
	if g.Whiff != 15 || !strings.Contains(strings.Join(g.States.names("口封じ", true), " "), "空振り") {
		t.Fatalf("player whiff %d", g.Whiff)
	}
	hp := m.HP
	g.blow(m, 1, true)
	if m.HP != hp {
		t.Errorf("a blow whiffing hurt: %d of %d", m.HP, hp)
	}
	command(t, g, carry(g, "kiya", 0), commandThrow)
	if m.HP == hp {
		t.Errorf("a thrown arrow whiffing missed: %q", g.Message)
	}
}
