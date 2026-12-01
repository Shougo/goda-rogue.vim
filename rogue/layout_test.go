package rogue

import (
	"math/rand/v2"
	"testing"
)

// TestLayouts: every kind of floor of rooms has its rooms (and dummies)
// joined, whatever the seed.
func TestLayouts(t *testing.T) {
	for name, k := range Layouts {
		for seed := range uint64(200) {
			l := generateGrid(rand.New(rand.NewPCG(seed, 1)), k)
			if len(l.Rooms) != k.Cols*k.Rows {
				t.Fatalf("%s: %d rooms", name, len(l.Rooms))
			}
			real := 0
			for _, r := range l.Rooms {
				if !r.Dummy {
					real++
				}
			}
			if real < k.Cols*k.Rows-k.Dummies {
				t.Fatalf("%s %d: %d rooms", name, seed, real)
			}
			// All of them reached from the first.
			start := Point{l.Rooms[0].X, l.Rooms[0].Y}
			seen := map[Point]bool{start: true}
			queue := []Point{start}
			for len(queue) > 0 {
				p := queue[0]
				queue = queue[1:]
				for _, d := range around {
					q := p.Add(d)
					if (d.X == 0 || d.Y == 0) && l.At(q).Walkable() && !seen[q] {
						seen[q] = true
						queue = append(queue, q)
					}
				}
			}
			for i, r := range l.Rooms {
				if !seen[Point{r.X, r.Y}] {
					t.Fatalf("%s %d: room %d not joined", name, seed, i)
				}
			}
		}
	}
}

// TestFloorTypes: floor_types.txt picks the kind of the floors (deep and
// far; the cave has none: 通常 only).
func TestFloorTypes(t *testing.T) {
	if c := cave(); len(c.LayoutRows) != 0 {
		t.Errorf("the cave has %d kinds of floors", len(c.LayoutRows))
	}
	d, err := LoadBuiltin("deep")
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[int]int{}
	for floor := 1; floor <= d.Floors; floor++ {
		for seed := range uint64(20) {
			k := d.layout(rand.New(rand.NewPCG(seed, uint64(floor))), floor)
			kinds[k.Cols*10+k.Rows]++
		}
	}
	if len(kinds) != len(Layouts) {
		t.Errorf("kinds %v", kinds)
	}
	if kinds[33] < kinds[32] {
		t.Errorf("通常 is not the most: %v", kinds)
	}
}
