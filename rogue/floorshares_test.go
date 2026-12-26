package rogue

import (
	"io/fs"
	"math"
	"math/rand/v2"
	"testing"
	"testing/fstest"
)

// TestFloorItems: the shares of the items of a floor are those of the items
// picked for it, and add up to 1 on every floor.
func TestFloorItems(t *testing.T) {
	d, err := LoadBuiltin("cave")
	if err != nil {
		t.Fatal(err)
	}
	for f := 1; f <= d.Floors; f++ {
		sum := 0.0
		for _, s := range d.FloorItems(f) {
			sum += s.Share
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Errorf("%dF: the shares add up to %v", f, sum)
		}
	}
	const n = 200000
	rng := rand.New(rand.NewPCG(1, 2))
	got := map[string]int{}
	table := d.ItemTable(d.counts(9).ItemTable)
	for range n {
		got[table.pick(rng, d, 9).ID]++
	}
	items := d.FloorItems(9)
	for _, s := range items {
		// (Six standard deviations.)
		if p := float64(got[s.Def.ID]) / n; math.Abs(p-s.Share) > 6*math.Sqrt(s.Share/n) {
			t.Errorf("%s: %.4f picked, a share of %.4f", s.Def.ID, p, s.Share)
		}
	}
	if len(items) != len(got) {
		t.Errorf("%d kinds with a share, %d picked", len(items), len(got))
	}
	if d.FloorItems(0) != nil || d.FloorItems(d.Floors+1) != nil {
		t.Error("items on a floor that is not there")
	}
}

// TestFloorSharesOfCourse: of a course, the monsters are those of the
// floors 敵の階 says, no items lie with 床の道具 0, the sets are those of
// 組, and there are no floors but its own.
func TestFloorSharesOfCourse(t *testing.T) {
	d, err := LoadCourse("gogofar", "10f")
	if err != nil {
		t.Fatal(err)
	}
	for f := 1; f <= d.Floors; f++ {
		got, _ := d.FloorMonsters(f)
		want, _ := d.FloorKinds(2 * f)
		if len(got) == 0 || len(got) != len(want) || got[0] != want[0] {
			t.Errorf("%dF: %d kinds, want the %d of %dF", f, len(got), len(want), 2*f)
		}
	}
	if defs, _ := d.FloorMonsters(d.Floors + 1); defs != nil {
		t.Error("monsters past the last floor")
	}
	if d, err = LoadCourse("far", "yarikuri"); err != nil {
		t.Fatal(err)
	}
	if items := d.FloorItems(5); items != nil {
		t.Errorf("%d items on the floors of a course without", len(items))
	}
	if sets, least, most := d.FloorSets(16); len(sets) == 0 || least != 1 || most != 1 {
		t.Errorf("16F: %d sets, %d-%d", len(sets), least, most)
	}
	if sets, _, most := d.FloorSets(1); sets != nil || most != 0 {
		t.Errorf("1F: sets %v, %d", sets, most)
	}
}

// TestLoadFrom: a dungeon with the built-in ones of other files, those it is
// based on too.
func TestLoadFrom(t *testing.T) {
	now, err := LoadBuiltin("far")
	if err != nil {
		t.Fatal(err)
	}
	same, err := LoadFrom(nil, nil, "far")
	if err != nil || same.Hash != now.Hash {
		t.Fatalf("the binary's: %v", err)
	}
	files := fstest.MapFS{}
	err = fs.WalkDir(builtinFS, "dungeons", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := builtinFS.ReadFile(p)
		files[p[len("dungeons/"):]] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	rules := files["cave/rules.txt"]
	rules.Data = append(rules.Data, "満腹度\t123\n"...)
	old, err := LoadFrom(files, nil, "far")
	if err != nil {
		t.Fatal(err)
	}
	if old.Rules.Fullness != 123 || old.Hash == now.Hash {
		t.Errorf("fullness %d: not of the files given", old.Rules.Fullness)
	}
}
