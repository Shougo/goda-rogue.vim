package rogue

import "testing"

// doubleGame is a game of 修羅の洞窟 with a double of the kind id in the
// player's room.
func doubleGame(t *testing.T, id string) (*Game, *Monster) {
	t.Helper()
	g, r := roomGame(t, 10, 4)
	d, err := LoadBuiltin("shura")
	if err != nil {
		t.Fatal(err)
	}
	g.Dungeon = d
	g.HP, g.MaxHP = 1000, 1000
	m := place(g, d.Monster(id), Point{r.X + 6, r.Y})
	g.copyPlayer()
	return g, m
}

// wantStats checks the attack and the defense of m.
func wantStats(t *testing.T, m *Monster, attack, defense int, when string) {
	t.Helper()
	if m.Attack != attack || m.Defense != defense {
		t.Errorf("%s: attack %d, defense %d; want %d, %d", when, m.Attack, m.Defense, attack, defense)
	}
}

// TestCopy: a double has the attack and the defense of the player, as they
// change, and its own, 1 and 1, once sealed.
func TestCopy(t *testing.T) {
	g, m := doubleGame(t, "utsushi1")
	wantStats(t, m, g.Attack(), g.Defense(), "at first")
	was := g.Attack()
	g.asIfAttack, g.asIfDefense = 20, 30
	g.endTurn(false)
	if g.Attack() <= was {
		t.Fatal("the player is no stronger")
	}
	wantStats(t, m, g.Attack(), g.Defense(), "the player stronger")
	m.Attack /= 2
	half := m.Attack
	g.copyPlayer()
	g.copyPlayer()
	wantStats(t, m, half, g.Defense(), "weakened")
	m.Sealed = true
	g.endTurn(false)
	wantStats(t, m, 1, 1, "sealed")
}

// TestCopyRank: the ranks of the doubles, and the levels beyond, have more
// HP and EXP, and no more attack nor defense; the depth adds nothing.
func TestCopyRank(t *testing.T) {
	g, m := doubleGame(t, "utsushi1")
	g.Depth = 95
	for range 3 {
		hp, exp := m.MaxHP, m.Def.EXP
		g.rankUp(m)
		if m.MaxHP <= hp || m.Def.EXP <= exp {
			t.Errorf("%s: max HP %d, EXP %d; were %d, %d", m.Name, m.MaxHP, m.Def.EXP, hp, exp)
		}
		wantStats(t, m, g.Attack(), g.Defense(), m.Name)
	}
	g.rankUp(m)
	wantStats(t, m, g.Attack(), g.Defense(), "beyond the last rank")
	g.rankDown(m)
	g.copyPlayer()
	wantStats(t, m, g.Attack(), g.Defense(), "a rank down")
}

// TestCopySealForeseen: the bots foresee that a seal makes a double weak.
func TestCopySealForeseen(t *testing.T) {
	g, m := doubleGame(t, "utsushi3")
	wantStats(t, affected(g, g.Monsters, m, MagicSeal)[0], 1, 1, "sealed")
	wantStats(t, affected(g, g.Monsters, m, MagicLevel1)[0], g.Attack(), g.Defense(), "a rank down")
}
