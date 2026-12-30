package rogue

import (
	"strings"
	"testing"
)

// TestWallKinds: the walls change every five floors, all with the line
// toward the floor whole, and each with a color.
func TestWallKinds(t *testing.T) {
	g := mapGame(t)
	g.look()
	r := g.Level.Rooms[g.Level.RoomAt(g.Player)]
	above := Point{r.X + r.W/2, r.Y - 1}
	seen := map[string]bool{}
	for depth := 1; depth <= 5*len(wallKinds); depth++ {
		g.Depth = depth
		group := hlWall + wallKinds[(depth-1)/5].name
		if s := g.Render(Size{80, 24}); len(s.Highlights[group]) == 0 {
			t.Errorf("%dF: no %s", depth, group)
		}
		text := g.wallText(above)
		seen[text] = true
		// The line is the lowest row of dots.
		for _, c := range text {
			if c&0xc0 != 0xc0 || c < 0x2800 || c > 0x28ff {
				t.Errorf("%dF: a gap in the wall %q", depth, text)
			}
		}
		for _, background := range []string{"dark", "light"} {
			if name := wallKinds[(depth-1)/5].name; name != "" && palettes[background].walls[name].gui == "" {
				t.Errorf("%s: no color for %s", background, name)
			}
		}
	}
	if len(seen) < 6 {
		t.Errorf("%d looks", len(seen))
	}
	g.Depth = 5*len(wallKinds) + 1
	if g.walls().name != "" {
		t.Error("not the first again")
	}
	if text := g.wallText(above); strings.Trim(text, "⣀") != "" {
		t.Errorf("stone %q", text)
	}
}
