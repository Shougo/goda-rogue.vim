package rogue

import (
	"fmt"
	"testing"

	"go.ymotongpoo.com/pbt"
)

// A run played by any sequence of the player's actions, from any floor,
// keeps the player on the floor (inside the map, never on rock) and its HP
// between 0 and its maximum (Shougo 2026-12-16: a first property-based test, with pbt;
// the library is before 1.0, so it stays in the tests).
func TestPBTPlayerStaysInBounds(t *testing.T) {
	dungeons := map[string]*Dungeon{}
	floors := map[string][]int{}
	for _, id := range []string{"cave", "far", "gogo"} {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		dungeons[id] = d
		for n := range d.Floors {
			floors[id] = append(floors[id], n+1)
		}
	}
	ids := []string{"cave", "far", "gogo"}

	pbt.Check(t, func(pt *pbt.T) {
		id := pbt.SampledFrom(ids).Draw(pt, "dungeon")
		seed := fmt.Sprint(pbt.IntRange(0, 1_000_000).Draw(pt, "seed"))
		d := dungeons[id]
		g := NewGame(d, seed)
		g.DebugMode = true
		// The run starts on a floor of the dungeon, half of them with the
		// player invincible (Shougo 2026-12-16: random actions die on the
		// first floors, and never reach the deep ones).
		// (SampledFrom draws the floors evenly; IntRange keeps to the
		// first ones.)
		floor := pbt.SampledFrom(floors[id]).Draw(pt, "floor")
		pt.Measure("start floor", float64(floor))
		if floor > 1 {
			if err := g.Do("debug", []string{debugFloor, fmt.Sprint(floor)}); err != nil {
				pt.Fatal(err)
			}
		}
		if pbt.Bool().Draw(pt, "invincible") {
			if err := g.Do("debug", []string{debugInvincible}); err != nil {
				pt.Fatal(err)
			}
		}
		g.takeEvents()
		if err := playerInvariant(g); err != nil {
			pt.Fatalf("at the start: %v", err)
		}

		act := func(action string, args ...string) pbt.Command {
			c := pbt.Command{
				Name: action,
				Run: func(pbt.Env) any {
					err := g.Do(action, args)
					g.takeEvents()
					return err
				},
				Post: func(_ pbt.Env, got any) error {
					if got != nil {
						return fmt.Errorf("%s: %v", action, got)
					}
					return playerInvariant(g)
				},
			}
			for _, a := range args {
				c.Args = append(c.Args, a)
			}
			return c
		}
		dir := pbt.SampledFrom(clockwise)
		step := pbt.Map(dir, func(d string) pbt.Command { return act("move", d) })
		dash := pbt.Map(dir, func(d string) pbt.Command { return act("dash", d) })
		rush := pbt.Map(dir, func(d string) pbt.Command { return act("rush", d) })
		// A step on the way to the stairs (down them, on them), so that
		// the runs go further than where they start.
		toStairs := pbt.Command{
			Name: "to_stairs",
			Run: func(pbt.Env) any {
				action, args := stairsWard(g)
				err := g.Do(action, args)
				g.takeEvents()
				return err
			},
			Post: func(_ pbt.Env, got any) error {
				if got != nil {
					return fmt.Errorf("to_stairs: %v", got)
				}
				return playerInvariant(g)
			},
		}
		commands := func() pbt.CommandGen {
			return pbt.Frequency(
				pbt.W(12, pbt.Just(toStairs)),
				pbt.W(8, step),
				pbt.W(1, dash),
				pbt.W(1, rush),
				pbt.W(4, pbt.Just(act("attack"))),
				pbt.W(1, pbt.Just(act("wait"))),
				pbt.W(1, pbt.Just(act("stairs"))),
				pbt.W(1, pbt.Just(act("pickup"))),
			)
		}
		prog := pbt.Commands(func() {}, commands, pbt.Length(1, 1000)).Draw(pt, "actions")
		prog.RunSequential(pt)
		pt.Classify(g.Over != "", "run over")
		pt.Classify(g.Invincible, "invincible")
		pt.Measure("actions", float64(prog.Len()))
		pt.Measure("floor", float64(g.Depth))
	})
}

// stairsWard returns the action toward the stairs of g: down them on
// them, else a step on the shortest way, else waiting.
func stairsWard(g *Game) (string, []string) {
	if g.Player == g.Stairs {
		return "stairs", nil
	}
	dist := g.distances(g.Stairs, false)
	here := dist[g.Player.Y*g.Level.W+g.Player.X]
	for i, d := range around {
		q := g.Player.Add(d)
		if q.X < 0 || q.Y < 0 || q.X >= g.Level.W || q.Y >= g.Level.H {
			continue
		}
		if n := dist[q.Y*g.Level.W+q.X]; n >= 0 && (here < 0 || n < here) {
			return "move", []string{clockwise[i]}
		}
	}
	return "wait", nil
}

// playerInvariant tells what is wrong with the player of g: outside the
// map, on rock, or with HP below 0 or above its maximum.
func playerInvariant(g *Game) error {
	p, l := g.Player, g.Level
	switch {
	case p.X < 0 || p.Y < 0 || p.X >= l.W || p.Y >= l.H:
		return fmt.Errorf("player at %v, outside the map %dx%d (floor %d)", p, l.W, l.H, g.Depth)
	case l.At(p) == TileRock:
		return fmt.Errorf("player at %v on rock (floor %d)", p, g.Depth)
	case g.HP < 0:
		return fmt.Errorf("HP %d below 0 (floor %d, over %q)", g.HP, g.Depth, g.Over)
	case g.HP > g.MaxHP:
		return fmt.Errorf("HP %d above the maximum %d (floor %d)", g.HP, g.MaxHP, g.Depth)
	}
	return nil
}
