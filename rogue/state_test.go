package rogue

import (
	"slices"
	"testing"
)

// TestStates: the bolts of states bring the same states to the player
// and to a monster, named in a fixed order.
func TestStates(t *testing.T) {
	var s States
	s.Hasted = 3
	for _, e := range []MagicEffect{MagicSeal, MagicSleep, MagicSlow, MagicConfuse} {
		if !s.take(e, false) {
			t.Errorf("%s is no state", e)
		}
	}
	if s.take(MagicWarp, false) {
		t.Error("ワープ is a state")
	}
	// (Slowing ends the haste.)
	if got, want := s.names("封印", false), []string{"混乱(10)", "鈍足(10)", "睡眠(5)", "封印"}; !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
	// Asleep, no action; then slowed, every other turn.
	for range sleepTurns {
		if n := s.actions(2, 1); n != 0 {
			t.Fatalf("%d actions asleep", n)
		}
	}
	if a, b := s.actions(2, 1), s.actions(2, 2); a != 1 || b != 0 {
		t.Errorf("slowed: %d and %d actions, want 1 and 0", a, b)
	}
}

// TestStateStacking: a state it is in stays as it is when another one
// brings it (a monster, a trap, a staff); brought on itself (a grass),
// the turns left are the more of the two.
func TestStateStacking(t *testing.T) {
	var s States
	s.take(MagicConfuse, false)
	s.Confused = 3
	s.take(MagicConfuse, false)
	if s.Confused != 3 {
		t.Errorf("brought again: %d, want 3", s.Confused)
	}
	s.take(MagicConfuse, true)
	if s.Confused != confuseTurns {
		t.Errorf("its own: %d, want %d", s.Confused, confuseTurns)
	}
	s.Confused = confuseTurns + 5
	s.take(MagicConfuse, true)
	if s.Confused != confuseTurns+5 {
		t.Errorf("its own, longer left: %d", s.Confused)
	}

	// The player: a monster's bolt keeps it; the grass it drinks lengthens it.
	g, _ := roomGame(t, 6, 6)
	g.Whiff = 4
	g.magicOnPlayer(MagicWhiff, Point{1, 0}, &Monster{Def: kind("nezumi4")})
	if g.Whiff != 4 {
		t.Errorf("a monster's bolt: %d, want 4", g.Whiff)
	}
	g.magicOnPlayer(MagicWhiff, Point{1, 0}, nil)
	if g.Whiff != whiffTurns {
		t.Errorf("a grass: %d, want %d", g.Whiff, whiffTurns)
	}
}

// TestStatesPassWithFloor: the bad states of the player pass as it goes
// down; the good ones last.
func TestStatesPassWithFloor(t *testing.T) {
	g, _ := roomGame(t, 6, 6)
	g.Confused, g.Slowed, g.Blind, g.Bound, g.Whiff = 5, 5, 5, 5, 5
	g.AttackDown, g.DefenseDown = 5, 5
	g.Hasted, g.Unhurt, g.Rage, g.PowerUp = 5, 5, 5, 5
	g.descend()
	if g.Confused+g.Slowed+g.Blind+g.Bound+g.Whiff+g.AttackDown+g.DefenseDown != 0 {
		t.Errorf("bad states left: %q", g.States.names("口封じ", true))
	}
	if g.Hasted == 0 || g.Unhurt == 0 || g.Rage == 0 || g.PowerUp == 0 {
		t.Errorf("good states gone: %q, power up %d", g.States.names("口封じ", true), g.PowerUp)
	}
}
