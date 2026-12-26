package rogue

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TextEnv is a run played from its screen as text: a language model (Claude,
// through the API) reads what a player sees and answers with the actions of
// the game (Shougo 2026-12-14: let Claude play, to see how it plays). It
// sees what the Vim screen shows with the windows of the items, the sights
// and the messages open, and the mini-map with its coordinates; it acts by
// the actions of the game (Game.Do), and by travel, a walk to a tile it
// has seen made of single moves (the replay has the moves). The run is
// recorded as a replay, to watch it in Vim.
type TextEnv struct {
	Dungeon *Dungeon
	Game    *Game
	// Steps are the actions done (a move of a travel each).
	Steps int

	deepest int
	// logSeen is how many messages of the run (Game.logged) were shown.
	logSeen int
	replay  strings.Builder
	// rested counts the turns waited on the floor restDepth (the memo
	// line of Observe).
	rested, restDepth int
}

// TextAction is an action of TextEnv.Act: one of the game (Game.Do) or
// "travel" with "stairs" or "x,y" (of the mini-map).
type TextAction struct {
	Action string   `json:"action"`
	Args   []string `json:"args,omitempty"`
}

// TextResult is what TextEnv.Act did: the actions done of those asked,
// and why it stopped before the rest ("" for none).
type TextResult struct {
	Done    int    `json:"done"`
	Stopped string `json:"stopped,omitempty"`
}

// textTravelMax is the most steps of a travel.
const textTravelMax = 80

// textTravelDetour is how many steps longer a travel may be to keep off
// the items on its way.
const textTravelDetour = 6

// NewTextEnv starts the run of seed in d.
func NewTextEnv(d *Dungeon, seed string) *TextEnv {
	e := &TextEnv{Dungeon: d, Game: NewGame(d, seed)}
	g := e.Game
	g.ShowItems, g.ShowSights, g.ShowMessages = true, true, true
	e.deepest = g.Depth
	writeReplayHeader(&e.replay, g, nil)
	writeEvents(&e.replay, g.publicEvents(g.takeEvents()))
	return e
}

// ResumeTextEnv goes on with the run of the replay text (as WriteReplay
// wrote it, of a run not over): it replays it, and records the actions
// after it in the same replay (Shougo 2026-12-14: a run cut by the cost
// limit can be played on).
func ResumeTextEnv(text string) (*TextEnv, error) {
	rp, err := ParseReplay(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	d, err := LoadBuiltin(rp.Dungeon)
	if err != nil {
		return nil, err
	}
	g, err := rp.Play(d, len(rp.Actions))
	if err != nil {
		return nil, err
	}
	if g.Over != "" {
		return nil, fmt.Errorf("the run is over: %s", g.Over)
	}
	g.takeEvents()
	g.ShowItems, g.ShowSights, g.ShowMessages = true, true, true
	e := &TextEnv{Dungeon: g.Dungeon, Game: g, Steps: len(rp.Actions), deepest: g.Depth}
	// (The last messages, to see where the run is.)
	e.logSeen = max(g.logged-5, 0)
	e.replay.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		e.replay.WriteString("\n")
	}
	return e, nil
}

// Danger is how many enemies stand next to the player (that can hit it:
// no corner between), and in how many turns their blows at their most
// bring its HP to 0 (abilities and speed aside); 0 with none next to it,
// or when their blows do no damage (無敵).
func (e *TextEnv) Danger() (next, fallIn int) {
	g := e.Game
	most := 0
	for _, d := range Directions {
		m := g.MonsterAt(g.Player.Add(d))
		if m == nil || !m.hostile() || g.hidden(m) || !g.clearFrom(g.Player, d) {
			continue
		}
		next++
		_, hi := g.hitRange(m)
		most += hi
	}
	if next == 0 || most == 0 {
		return next, 0
	}
	return next, max((g.HP+most-1)/most, 1)
}

// Deepest is the deepest floor of the run.
func (e *TextEnv) Deepest() int { return e.deepest }

// WriteReplay writes the replay of the run so far.
func (e *TextEnv) WriteReplay(w io.Writer) error {
	_, err := io.WriteString(w, e.replay.String())
	return err
}

// do does an action of the game, and keeps it in the replay.
func (e *TextEnv) do(action string, args []string) error {
	g := e.Game
	records := g.Records(action)
	turn := g.Turn
	if err := g.Do(action, args); err != nil {
		return err
	}
	if g.Depth != e.restDepth {
		e.rested, e.restDepth = 0, g.Depth
	}
	if action == "wait" {
		e.rested += g.Turn - turn
	}
	events := g.takeEvents()
	if records {
		// (The play time: a tenth of a second a step.)
		writeAction(&e.replay, time.Duration(e.Steps)*100*time.Millisecond, action, args, g.publicEvents(events))
	}
	e.Steps++
	e.deepest = max(e.deepest, g.Depth)
	return nil
}

// Reseed draws the randomness of the run anew from seed (Game.Reseed),
// and writes it in the replay.
func (e *TextEnv) Reseed(seed string) {
	e.Game.Reseed(seed)
	writeAction(&e.replay, time.Duration(e.Steps)*100*time.Millisecond, replayReseed, []string{seed}, nil)
}

// Act does the actions in turn, and stops before the rest when something
// the player should see happens: an enemy comes in sight, the HP goes
// down, the floor changes, the run is over, or an action fails; and
// after an action that took a turn with an enemy next to the player.
func (e *TextEnv) Act(actions []TextAction) TextResult {
	g := e.Game
	var r TextResult
	for i, a := range actions {
		if g.Over != "" {
			r.Stopped = "the run is over"
			break
		}
		seen, hp, depth := g.visibleEnemies(), g.HP, g.Depth
		turn, at, said := g.Turn, g.Player, g.logged
		var err error
		if a.Action == "travel" {
			err = e.travel(a.Args)
		} else if (a.Action == "attack" || a.Action == "shoot") && len(a.Args) > 0 {
			// (The direction was dropped without a word, and the blow
			// went where the player faced.)
			err = errors.New("no direction taken: turn first")
		} else {
			err = e.do(a.Action, atKeys(a.Action, a.Args))
		}
		if err != nil {
			r.Stopped = fmt.Sprintf("action %d (%s): %v", i, a.Action, err)
			break
		}
		r.Done++
		if (a.Action == "move" || a.Action == "dash") && g.Turn == turn && g.Player == at && g.logged == said {
			// (Into a wall: no turn, no message; the model did not see
			// it, and walked into it again and again.)
			r.Stopped = fmt.Sprintf("action %d (%s %s) did nothing: no step that way", i, a.Action, strings.Join(a.Args, " "))
			break
		}
		if i == len(actions)-1 {
			break
		}
		if why := e.interrupted(seen, hp, depth); why != "" {
			r.Stopped = why
			break
		}
		if next, _ := e.Danger(); next > 0 && g.Turn != turn {
			// (A turn at a time with an enemy next to the player: the
			// model planned six waits at 4 HP beside one.)
			r.Stopped = "an enemy is next to you: a turn at a time"
			break
		}
	}
	return r
}

// interrupted says what happened that should stop the actions planned
// since the enemies seen, the HP and the floor were those.
func (e *TextEnv) interrupted(seen []*Monster, hp, depth int) string {
	g := e.Game
	switch {
	case g.Over != "":
		return "the run is over"
	case g.Depth != depth:
		return "a new floor"
	case g.HP < hp:
		return "HP went down"
	case newEnemy(g, seen):
		return "an enemy came in sight"
	}
	return ""
}

// travel walks to the tile of args ("stairs", or "x,y" of the mini-map)
// by the tiles seen, a move at a time, around the monsters (and the traps
// found, where the rules have them go off); it stops when an enemy comes
// in sight or next to the player, the HP goes down, an item is picked up,
// or a prompt opens.
func (e *TextEnv) travel(args []string) error {
	g := e.Game
	if len(args) != 1 {
		return fmt.Errorf("travel: a target expected (stairs or x,y)")
	}
	to, err := e.travelTarget(args[0])
	if err != nil {
		return err
	}
	if to == g.Player {
		return fmt.Errorf("travel: already there")
	}
	for range textTravelMax {
		// Around the items, unless that is a long way about (an item in a
		// corridor sent it around the whole floor).
		around, straight := e.walkDistances(to, true), e.walkDistances(to, false)
		here, _ := g.index(g.Player)
		if around[here] > straight[here]+textTravelDetour {
			around = straight
		}
		d := e.stepTo(around)
		if d == (Point{}) {
			d = e.stepTo(straight)
		}
		if d == (Point{}) {
			if g.Player == to {
				return nil
			}
			return fmt.Errorf("travel: no known way to %d,%d", to.X, to.Y)
		}
		seen, hp, depth, items, from := g.visibleEnemies(), g.HP, g.Depth, len(g.Inventory), g.Player
		if err := e.do("move", []string{directionName(d)}); err != nil {
			return err
		}
		switch {
		case g.Player == to, g.Player == from:
			return nil
		case e.interrupted(seen, hp, depth) != "", len(g.Inventory) != items, g.Prompt != nil, rlEnemyNext(g):
			return nil
		}
	}
	return nil
}

// travelTarget is the tile of a target of travel.
func (e *TextEnv) travelTarget(s string) (Point, error) {
	g := e.Game
	if s == "stairs" {
		for y := range g.Level.H {
			for x := range g.Level.W {
				p := Point{x, y}
				if g.stairsAt(p) && g.IsSeen(p) {
					return p, nil
				}
			}
		}
		return Point{}, fmt.Errorf("travel: no stairs seen")
	}
	xs, ys, ok := strings.Cut(s, ",")
	x, err1 := strconv.Atoi(strings.TrimSpace(xs))
	y, err2 := strconv.Atoi(strings.TrimSpace(ys))
	if !ok || err1 != nil || err2 != nil {
		return Point{}, fmt.Errorf("travel: %q is not stairs nor x,y", s)
	}
	p := Point{x, y}
	if _, in := g.index(p); !in || !g.IsSeen(p) || !g.Level.At(p).Walkable() {
		return Point{}, fmt.Errorf("travel: %d,%d is not a floor tile seen", x, y)
	}
	return p, nil
}

// walkDistances are the steps from every tile to to, by the walkable
// tiles the player has seen, but the traps found (where they go off:
// 見つけた罠 of rules.txt), and with aside the items seen (walking onto
// one picks it up; to and the player's tile may be either); -1 where it
// cannot be reached.
func (e *TextEnv) walkDistances(to Point, aside bool) []int {
	g := e.Game
	l := g.Level
	dist := make([]int, len(l.Tiles))
	for i := range dist {
		dist[i] = -1
	}
	open := func(p Point) bool {
		_, in := g.index(p)
		if !in || !g.IsSeen(p) || !l.At(p).Walkable() {
			return false
		}
		if p == to || p == g.Player {
			return true
		}
		if _, item := g.ItemAt(p); item && aside && g.itemShown(p) {
			return false
		}
		// (One found does not go off by itself: a corridor with one in it was
		// no way to travel, and the floor beyond it out of reach.)
		return g.Dungeon.Rules.FoundTrapsSafe || g.foundTrapAt(p) == nil
	}
	start, _ := g.index(to)
	dist[start] = 0
	queue := []Point{to}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		i, _ := g.index(p)
		for _, name := range clockwise {
			d := Directions[name]
			q := p.Add(d)
			j, in := g.index(q)
			if !in || dist[j] >= 0 || !open(q) || !g.clearFrom(q, Point{-d.X, -d.Y}) {
				continue
			}
			dist[j] = dist[i] + 1
			queue = append(queue, q)
		}
	}
	return dist
}

// stepTo is the step of the player that goes down dist, onto a tile with
// no monster; none when there is no such step.
func (e *TextEnv) stepTo(dist []int) Point {
	g := e.Game
	i, _ := g.index(g.Player)
	if dist[i] <= 0 {
		return Point{}
	}
	// (An ally in the way last, or a shopkeeper that goes by: stepping
	// onto it changes places with it.)
	for _, ally := range []bool{false, true} {
		for _, name := range clockwise {
			d := Directions[name]
			to := g.Player.Add(d)
			j, in := g.index(to)
			if !in || dist[j] < 0 || dist[j] >= dist[i] || !g.canStep(d) && !ally {
				continue
			}
			m := g.MonsterAt(to)
			if m != nil && !ally && g.hidden(m) {
				// (No word of one the player does not see: it walks into
				// it. "No known way" told where a 影 stood.)
				return d
			}
			if m == nil && !ally || m != nil && ally && g.clearFrom(g.Player, d) &&
				(m.Ally || m.Keeper && !m.Angry && g.keeperGoesBy(m)) {
				return d
			}
		}
	}
	return Point{}
}

// Observe is what the player sees, as text: the top line and the status
// lines of the screen, the messages since the last observation, the
// mini-map of the floor with its coordinates, the items carried, what is
// in sight with its coordinates (and, apart, what was seen before on the
// floor), the places to travel to, and the prompt
// of the game with its choices numbered.
func (e *TextEnv) Observe() string {
	g := e.Game
	s := g.Render(Size{Width: 100, Height: 30})
	var b strings.Builder
	b.WriteString("== status\n")
	b.WriteString(s.Lines[0] + "\n")
	under := len(s.Lines) - s.Under
	for _, l := range s.Lines[under : under+s.Under-messageLines] {
		b.WriteString(l + "\n")
	}
	fmt.Fprintf(&b, "you are at (%d,%d) on the mini-map\n", g.Player.X, g.Player.Y)
	b.WriteString(e.memo() + "\n")
	if next, fall := e.Danger(); next > 0 {
		fmt.Fprintf(&b, "DANGER: %d enemies next to you; ", next)
		if fall > 0 {
			fmt.Fprintf(&b, "if all of them hit at their most, your HP is 0 in %d turns\n", fall)
		} else {
			// (無敵: "0 in 0 turns" told the contrary; Muse's play,
			// 2026-12-26.)
			b.WriteString("their blows do you no damage now (their abilities may still work)\n")
		}
	}
	if g.Over != "" {
		fmt.Fprintf(&b, "== the run is over: %s\n", g.Over)
	}
	b.WriteString("== messages since your last look\n")
	// (By the count of all the messages: the log keeps the last 1000, and
	// past them no message was news.)
	news := g.Log[max(len(g.Log)-(g.logged-e.logSeen), 0):]
	if len(news) > 30 {
		news = news[len(news)-30:]
	}
	if len(news) == 0 {
		b.WriteString("(none)\n")
	}
	for _, m := range news {
		b.WriteString(m + "\n")
	}
	e.logSeen = g.logged
	b.WriteString("== mini-map of the floor seen (x across, y down; @ you, o monster, * item, > stairs, ^ trap found, ~ water, . floor; walls and unknown are blank)\n")
	e.miniMap(&b)
	if s.Items != nil {
		fmt.Fprintf(&b, "== %s\n", s.Items.Title)
		for _, l := range s.Items.Lines {
			b.WriteString(l + "\n")
		}
	}
	e.sights(&b)
	b.WriteString("== places to travel to (steps by the tiles seen)\n")
	e.places(&b)
	if p := s.Prompt; p != nil {
		fmt.Fprintf(&b, "== prompt: %s", p.Title)
		switch {
		case p.Input:
			fmt.Fprintf(&b, " (answer with the action name and the text as its argument; default %q)", p.Default)
		case p.Multi:
			b.WriteString(" (choose takes several indexes: \"0,2\")")
		}
		b.WriteString("\n")
		for i, c := range p.Choices {
			fmt.Fprintf(&b, "%d: %s\n", i, c)
		}
		if p.Cancel != "" {
			fmt.Fprintf(&b, "(none: %s)\n", p.Cancel)
		}
	}
	return b.String()
}

// sights writes what is in sight, and apart from it what the player only
// remembers of the floor: in one list, the goods of a shop left long ago
// read as in sight (Muse's play, 2026-12-26).
func (e *TextEnv) sights(b *strings.Builder) {
	g := e.Game
	var now, before []string
	for _, st := range g.seen() {
		name, _ := g.sightName(st)
		parts := []string{name}
		if m := st.monster; m != nil && !g.onlySensed(m) {
			parts = append(parts, g.monsterGlance(m))
		}
		parts = append(parts, g.whereIs(st.pos), fmt.Sprintf("(%d,%d)", st.pos.X, st.pos.Y))
		line := strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "  ")
		if g.inSight(st) {
			now = append(now, line)
		} else {
			before = append(before, line)
		}
	}
	if len(now) == 0 {
		now = []string{"(nothing)"}
	}
	b.WriteString("== in sight now, nearest first (右3 上2 = 3 tiles right, 2 up; (x,y) on the mini-map)\n")
	b.WriteString(strings.Join(now, "\n") + "\n")
	if len(before) > 0 {
		b.WriteString("== seen before on this floor, not in sight now\n")
		b.WriteString(strings.Join(before, "\n") + "\n")
	}
}

// miniMap writes the floor seen, a character a tile, with rulers of the
// coordinates.
func (e *TextEnv) miniMap(b *strings.Builder) {
	g := e.Game
	x0, y0, x1, y1 := g.Level.W, g.Level.H, -1, -1
	for y := range g.Level.H {
		for x := range g.Level.W {
			if c, _ := g.miniGlyph(Point{x, y}); c != miniUnknown {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
		}
	}
	if x1 < 0 {
		b.WriteString("(nothing)\n")
		return
	}
	tens, ones := []byte("    "), []byte("    ")
	for x := x0; x <= x1; x++ {
		t := byte(' ')
		if x%10 == 0 || x == x0 {
			t = byte('0' + x/10%10)
		}
		tens = append(tens, t)
		ones = append(ones, byte('0'+x%10))
	}
	b.Write(tens)
	b.WriteString("\n")
	b.Write(ones)
	b.WriteString("\n")
	for y := y0; y <= y1; y++ {
		line := fmt.Appendf(nil, "%3d ", y)
		for x := x0; x <= x1; x++ {
			c, _ := g.miniGlyph(Point{x, y})
			line = append(line, c)
		}
		b.WriteString(strings.TrimRight(string(line), " ") + "\n")
	}
}

// places writes where travel goes: the stairs seen, and the nearest edges
// of what is seen (a floor tile next to tiles not seen).
func (e *TextEnv) places(b *strings.Builder) {
	g := e.Game
	l := g.Level
	dist := e.walkDistances(g.Player, false)
	n := 0
	for y := range l.H {
		for x := range l.W {
			p := Point{x, y}
			if g.stairsAt(p) && g.IsSeen(p) {
				i, _ := g.index(p)
				fmt.Fprintf(b, "stairs (%d,%d)  %s\n", x, y, steps(dist[i]))
				n++
			}
		}
	}
	type edge struct {
		p    Point
		dist int
	}
	var edges []edge
	for y := range l.H {
		for x := range l.W {
			p := Point{x, y}
			i, _ := g.index(p)
			if dist[i] <= 0 || !l.At(p).Walkable() || !g.IsSeen(p) {
				continue
			}
			for _, d := range Directions {
				q := p.Add(d)
				if _, in := g.index(q); in && !g.IsSeen(q) {
					edges = append(edges, edge{p, dist[i]})
					break
				}
			}
		}
	}
	slices.SortFunc(edges, func(a, b edge) int { return a.dist - b.dist })
	var kept []Point
	for _, ed := range edges {
		if len(kept) == 6 {
			break
		}
		if slices.ContainsFunc(kept, func(k Point) bool { return chebyshev(k, ed.p) <= 2 }) {
			continue
		}
		kept = append(kept, ed.p)
		fmt.Fprintf(b, "unexplored edge (%d,%d)  %s  %s\n", ed.p.X, ed.p.Y, g.whereIs(ed.p), steps(ed.dist))
		n++
	}
	if n == 0 {
		b.WriteString("(none)\n")
	}
}

func steps(d int) string {
	if d < 0 {
		return "no known way"
	}
	return fmt.Sprintf("%d steps", d)
}

// memo is the line of Observe that keeps count for the player over many
// turns (Shougo 2026-12-14: Haiku rested 450 turns on a floor and
// starved on the next, its notes saying "eat when low"): the turns on
// the floor and those rested, the turns to the next wind, and about how
// many turns the fullness lasts.
func (e *TextEnv) memo() string {
	g := e.Game
	r := g.Dungeon.Rules
	rested := e.rested
	if g.Depth != e.restDepth {
		rested = 0
	}
	s := fmt.Sprintf("memo: %d turns on this floor, %d of them resting (wait)", g.FloorTurns, rested)
	if g.Wind < len(r.WindTurns) {
		s += fmt.Sprintf("; the next wind (風) in %d turns", max(r.WindTurns[g.Wind]-g.FloorTurns, 0))
	}
	return s + fmt.Sprintf("; the fullness (満腹) runs out in about %d turns", g.fullnessTurns())
}

// fullnessTurns is about how many turns the fullness lasts, at the
// hunger of a turn now (seals, bracelets), the food carried aside.
func (g *Game) fullnessTurns() int {
	per := 100 * g.sealHunger()
	if g.wears(EffectRegen) || g.wears(EffectHungry) {
		per += 100
	}
	if per <= 0 {
		return 1 << 20
	}
	left := float64(100*g.Dungeon.Rules.HungerTurns*g.Fullness - g.hunger)
	return max(int(left/per), 0)
}
