package rogue

import "testing"

// TestFloorKinds: the kinds of a floor are those of its rows, each once,
// with their weights added up; 蜥 comes with the dragons, not on 1F.
func TestFloorKinds(t *testing.T) {
	d, err := LoadBuiltin("deep")
	if err != nil {
		t.Fatal(err)
	}
	for f := 1; f <= d.Floors; f++ {
		defs, weights := d.FloorKinds(f)
		want := map[string]int{}
		for _, r := range d.MonsterRows {
			if r.First <= f && f <= r.Last && r.Weight > 0 {
				want[r.ID] += r.Weight
			}
		}
		if len(defs) != len(want) {
			t.Fatalf("%dF: %d kinds, want %d", f, len(defs), len(want))
		}
		for i, m := range defs {
			if weights[i] != want[m.ID] {
				t.Errorf("%dF %s: weight %d, want %d", f, m.ID, weights[i], want[m.ID])
			}
			if m.Glyph == "蜥" && f < 9 {
				t.Errorf("%dF: %s", f, m.ID)
			}
		}
	}
}
