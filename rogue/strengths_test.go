package rogue

import "testing"

// TestStrengths: strengths.txt changes the numbers of the monsters by
// rates, by rank or by ID (ゴーゴー果て: HP and attack 1.5 times at rank 2, 1.75
// times at rank 3 and 4, 1.2 times on its course 10F; ゴーゴー果て・極 its own, which keeps rank 2 as
// 果て's).
func TestStrengths(t *testing.T) {
	far, _ := LoadBuiltin("far")
	d, err := LoadBuiltin("gogofar")
	if err != nil {
		t.Fatal(err)
	}
	c := d.Course("10f")
	if c == nil {
		t.Fatal("no course 10f")
	}
	for name, v := range map[string]struct {
		d *Dungeon
		// deep is the rate of rank 3 and 4, in hundredths.
		deep int
	}{"20F": {d, 175}, "10F": {d.WithCourse(c), 120}} {
		for _, m := range v.d.Monsters {
			f := far.Monster(m.ID)
			want := [3]int{f.HP, f.Attack, f.Defense}
			if m.Rank >= 2 {
				rate := 150
				if m.Rank >= 3 {
					rate = v.deep
				}
				want[0], want[1] = (f.HP*rate+50)/100, (f.Attack*rate+50)/100
			}
			if got := [3]int{m.HP, m.Attack, m.Defense}; got != want {
				t.Errorf("%s: %s: %v, want %v", name, m.ID, got, want)
			}
		}
	}
	if far.Monster("kuma2").HP == d.Monster("kuma2").HP {
		t.Error("果て changed too")
	}
	d5, _ := LoadBuiltin("gogofar5")
	if f := far.Monster("kuma2"); d5.Monster("kuma2").HP != f.HP {
		t.Errorf("ゴーゴー果て・極: kuma2 HP %d of %d", d5.Monster("kuma2").HP, f.HP)
	}
}
