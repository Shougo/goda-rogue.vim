package rogue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestLook(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	if err := g.Do("look", nil); err != nil {
		t.Fatal(err)
	}
	if g.Prompt != nil || g.Message != "見えるものはない。" {
		t.Fatalf("prompt %+v, message %q", g.Prompt, g.Message)
	}

	far := place(g, kind("hebi1"), Point{r.X + 4, r.Y + 2})
	far.Dozing = true
	near := place(g, kind("ookami2"), Point{r.X + 1, r.Y})
	item(g, "yakusou", Point{r.X + 2, r.Y + 1})
	if err := g.Do("look", nil); err != nil {
		t.Fatal(err)
	}
	p := g.Prompt
	want := []string{
		near.Glyph + " " + near.Name + "  右1",
		"草 薬草  右2 下1",
		far.Glyph + " " + far.Name + "  右4 下2",
	}
	if p == nil || p.Title != "見えるもの" || strings.Join(p.Choices, "|") != strings.Join(want, "|") {
		t.Fatalf("prompt %+v", p)
	}
	// Their glyphs colored as on the map (Shougo 2026-12-06).
	if g := p.Groups; !slices.Equal(g, []string{hlRank + "2", "", hlRank + "1" + hlAsleep}) {
		t.Errorf("groups %q", g)
	}
	if err := g.Do("choose", []string{"2"}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(g.Message, far.Name+"：ランク1  ") || !strings.Contains(g.Message, "眠っている") || g.Turn != 0 {
		t.Errorf("message %q, turn %d", g.Message, g.Turn)
	}
	if err := g.Do("look", nil); err != nil {
		t.Fatal(err)
	}
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g.Message, "倍速") {
		t.Errorf("message %q", g.Message)
	}
}

// TestLookAbilities: looking at a monster tells what its abilities do,
// from their numbers, its states, and what the dungeon's maker says of
// it.
func TestLookAbilities(t *testing.T) {
	look := func(g *Game) string {
		t.Helper()
		if err := g.Do("look", nil); err != nil {
			t.Fatal(err)
		}
		if err := g.Do("choose", []string{"0"}); err != nil {
			t.Fatal(err)
		}
		return g.Message
	}
	g, r := roomGame(t, 6, 3)
	place(g, kind("shashu3"), Point{r.X + 2, r.Y})
	if msg := look(g); !strings.Contains(msg, "直線上10マス以内から鉄の矢を撃つ（貫通）。") {
		t.Errorf("message %q", msg)
	}

	g, r = roomGame(t, 6, 3)
	def := *kind("mahou2")
	def.Description = "杖を持った魔物。"
	m := place(g, &def, Point{r.X + 2, r.Y})
	m.Sealed, m.Confused = true, 3
	msg := look(g)
	for _, want := range []string{"  状態：混乱(3) 封印", "（封印中）直線上10マス以内から50%で杖を振る（混乱、鈍足、レベル-1）。", "杖を持った魔物。"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q, want %q", msg, want)
		}
	}

	// Each ability has its own text, not its bare name.
	for _, d := range cave().Monsters {
		for _, a := range d.Abilities {
			if text := g.abilityText(a); text == string(a.Name) {
				t.Errorf("%s: no text for %s", d.ID, a.Name)
			}
		}
	}
}

// TestLookFromDoorway: standing in a doorway, the player sees the whole
// room, as it sees the monsters there (a bot saw an archer in a room it
// had not seen, and walked to the doorway and away again).
func TestLookFromDoorway(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	door := Point{r.X - 1, r.Y + 1}
	g.Level.set(door, TileCorridor)
	g.Player = door
	clear(g.Seen)
	g.look()
	if far := (Point{r.X + r.W - 1, r.Y + r.H - 1}); !g.IsSeen(far) {
		t.Errorf("%v not seen from the doorway %v", far, door)
	}
}

// TestNoSightFromCorner: a corridor passing a corner of the wall ring of
// a room is no doorway: no step into the room, and the room and those in
// it are not seen from there (a bot saw an enemy from one, could not
// reach it, and walked away and back).
func TestNoSightFromCorner(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	corner := Point{r.X - 1, r.Y + r.H}
	g.Level.set(corner, TileCorridor)
	g.Player = corner
	m := place(g, kind("nezumi1"), Point{r.X + 2, r.Y + 1})
	clear(g.Seen)
	g.look()
	if g.Level.EnteredRoom(corner) >= 0 || g.Visible(m.Pos) || g.IsSeen(Point{r.X + r.W - 1, r.Y}) {
		t.Errorf("from the corner %v: room %d, enemy seen %v, room seen %v", corner,
			g.Level.EnteredRoom(corner), g.Visible(m.Pos), g.IsSeen(Point{r.X + r.W - 1, r.Y}))
	}
}

// TestLookStairsSpawned: the stairs seen are in what the player sees, and
// a monster that came after the floor began says it gives no EXP (Muse's
// play, Shougo 2026-12-05).
func TestLookStairsSpawned(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.look()
	g.Stairs = Point{r.X + 3, r.Y + 2}
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y})
	m.Spawned = true
	if err := g.Do("look", nil); err != nil {
		t.Fatal(err)
	}
	if p := g.Prompt; p == nil || !slices.Contains(p.Choices, "段 階段  右3 下2") {
		t.Fatalf("prompt %+v", p)
	}
	if err := g.Do("choose", []string{"0"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g.Message, "経験値 0（後から湧いた）") {
		t.Errorf("message %q", g.Message)
	}
}

// TestBlindMap: blind, the floor seen stays on the map, but what lies on
// it shows only next to the player, and a room is not seen whole
// (Shougo 2026-12-05, after Muse's play).
func TestBlindMap(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	near := item(g, "yakusou", Point{r.X + 1, r.Y})
	far := item(g, "otogiri", Point{r.X + 4, r.Y + 2})
	g.look()
	g.Blind = 10
	if glyph, _ := g.glyph(far.Pos); glyph == far.Glyph {
		t.Errorf("blind, %v shows %s", far.Pos, glyph)
	}
	if glyph, _ := g.glyph(near.Pos); glyph != near.Glyph {
		t.Errorf("blind, next to it %v shows %s", near.Pos, glyph)
	}
	if glyph, _ := g.glyph(far.Pos); glyph != glyphFloor {
		t.Errorf("blind, the floor %v shows %s", far.Pos, glyph)
	}
	clear(g.Seen)
	g.look()
	if g.IsSeen(Point{r.X + 4, r.Y + 2}) {
		t.Error("blind, the room seen whole")
	}
}

// TestLookHidden: a pillar seen is in the list of what is seen, and
// looking at it tells what it is (Shougo 2026-12-06).
func TestLookHidden(t *testing.T) {
	g, r := roomGame(t, 7, 5)
	p := Point{r.X + 3, r.Y + 2}
	g.Level.set(p, TileRock)
	g.Level.hide(p, HiddenPillar)
	g.look()
	if err := g.Do("look", nil); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(g.Prompt.Choices, func(c string) bool { return strings.HasPrefix(c, "柱 柱") })
	if i < 0 || g.Prompt.Groups[i] != hlPillar {
		t.Fatalf("%q", g.Prompt.Choices)
	}
	g.Do("choose", []string{fmt.Sprint(i)})
	if !strings.Contains(g.Message, "柱：攻撃すると壊れて") {
		t.Errorf("%q", g.Message)
	}
}
