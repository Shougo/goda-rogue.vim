package rogue

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestHidden: pillars and sparkling walls hide an item, a trap or a
// monster, which a blow lets out; the floors stay joined.
func TestHidden(t *testing.T) {
	for seed := range uint64(100) {
		rng := rand.New(rand.NewPCG(seed, 2))
		l := Generate(rng)
		l.raisePillars(rng, 100)
		l.sparkle(rng, 3)
		// Every floor tile reached from any other (orthogonally).
		var start Point
		for i, tt := range l.Tiles {
			if tt.Walkable() {
				start = Point{i % l.W, i / l.W}
				break
			}
		}
		seen := map[Point]bool{start: true}
		queue := []Point{start}
		for len(queue) > 0 {
			p := queue[0]
			queue = queue[1:]
			for _, d := range []Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if q := p.Add(d); l.At(q).Walkable() && !seen[q] {
					seen[q] = true
					queue = append(queue, q)
				}
			}
		}
		for i, tt := range l.Tiles {
			if p := (Point{i % l.W, i / l.W}); tt.Walkable() && !seen[p] {
				t.Fatalf("seed %d: %v cut off", seed, p)
			}
		}
	}

	// A blow at a pillar: what it hid comes out.
	g, r := roomGame(t, 8, 5)
	g.Monsters = nil
	g.Player, g.Facing = Point{r.X + 1, r.Y + 1}, "right"
	p := Point{r.X + 2, r.Y + 1}
	g.Level.set(p, TileRock)
	g.Level.hide(p, HiddenPillar)
	g.Level.Hidden[p].Monster = kind("nezumi1")
	if glyph, _, _ := g.hiddenGlyph(p); glyph != glyphPillar {
		t.Errorf("glyph %q", glyph)
	}
	g.Do("attack", nil)
	if g.Level.At(p) != TileRoom || g.MonsterAt(p) == nil || !strings.Contains(strings.Join(g.Log, " "), "柱が崩れた。") {
		t.Errorf("tile %v, monster %v, %q", g.Level.At(p), g.MonsterAt(p), g.Log)
	}
	// An item, sensed; and kept in a state file.
	g, r = roomGame(t, 8, 5)
	q := Point{r.X - 1, r.Y + 1}
	g.Level.hide(q, HiddenSparkle)
	g.Level.Hidden[q].Item = g.newItemOf(g.rng, g.Dungeon.Item("yakusou"), q)
	g.Seer = true
	if glyph, _, _ := g.hiddenGlyph(q); glyph != g.Level.Hidden[q].Item.Glyph {
		t.Errorf("sensed glyph %q", glyph)
	}
	text := g.DumpState()
	if !strings.Contains(text, "隠し\t"+fmt.Sprintf("%d,%d キラキラ壁 道具=yakusou", q.X, q.Y)) {
		t.Fatalf("state %q", text)
	}
	h, _ := roomGame(t, 8, 5)
	h.DebugMode = true
	if err := h.loadState(text); err != nil {
		t.Fatal(err)
	}
	if x := h.Level.Hidden[q]; x == nil || x.Item == nil || x.Item.Def.ID != "yakusou" {
		t.Errorf("loaded %+v", x)
	}
}

// TestFloodAll: 水路全体 turns the rock no floor touches to water: the
// rooms and corridors keep their walls, and stay joined.
func TestFloodAll(t *testing.T) {
	for seed := range uint64(50) {
		l := Generate(rand.New(rand.NewPCG(seed, 3)))
		walkable := 0
		for _, tt := range l.Tiles {
			if tt.Walkable() {
				walkable++
			}
		}
		l.floodAll()
		water, after := 0, 0
		for i, tt := range l.Tiles {
			p := Point{i % l.W, i / l.W}
			switch tt {
			case TileWater:
				water++
				for _, d := range Directions {
					if l.At(p.Add(d)).Walkable() {
						t.Fatalf("seed %d: water at %v next to the floor", seed, p)
					}
				}
				if p.X == 0 || p.Y == 0 || p.X == l.W-1 || p.Y == l.H-1 {
					t.Fatalf("seed %d: water on the edge %v", seed, p)
				}
			case TileRoom, TileCorridor:
				after++
			}
		}
		if water == 0 || after != walkable {
			t.Fatalf("seed %d: %d water, %d floor of %d", seed, water, after, walkable)
		}
	}
	// The rules of what they hide.
	d := cave()
	if d.Rules.HiddenItems != 50 || d.Rules.HiddenTraps != 20 {
		t.Errorf("hidden %d %d", d.Rules.HiddenItems, d.Rules.HiddenTraps)
	}
}
