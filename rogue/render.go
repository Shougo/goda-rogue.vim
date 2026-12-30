package rogue

import (
	"fmt"
	"slices"
	"strings"
)

// The glyphs of the map. All of them are full-width (East Asian Width F or
// W, never ambiguous), so a tile is two cells, and three bytes in UTF-8. (A
// wall shows as two braille characters: wallText.)
const (
	glyphPlayer  = "主"
	glyphWall    = "＃"
	glyphFloor   = "．"
	glyphUnknown = "　"
	glyphStairs  = "段"
	glyphWater   = "～"
	glyphPillar  = "柱"
	glyphSparkle = "＊"
	// glyphSensed is a monster the player only senses (onlySensed).
	glyphSensed = "？"
	glyphBytes  = 3
)

// The highlight groups (their colors: highlight.go).
const (
	hlPlayer = "GodaRoguePlayer"
	hlWall   = "GodaRogueWall"
	hlFloor  = "GodaRogueFloor"
	hlWater  = "GodaRogueWater"
	// hlPillar and hlSparkle are the pillars and the sparkling walls
	// (hidden.go).
	hlPillar  = "GodaRoguePillar"
	hlSparkle = "GodaRogueSparkle"
	// hlSafe is the floor known to have no trap.
	hlSafe = "GodaRogueFloorSafe"
	// hlUnseen is the floor known by the layout only (Rules.Layout): what
	// lies on it does not show.
	hlUnseen = "GodaRogueFloorUnseen"
	hlStairs = "GodaRogueStairs"
	hlRank   = "GodaRogueRank"
	// hlOver is an enemy beyond rank 4 (over.go): the color of rank 4,
	// reversed and bold.
	hlOver = "GodaRogueRankOver"
	hlAlly = "GodaRogueAlly"
	// hlKeeper is a shopkeeper (not angry): the color of its rank,
	// reversed.
	hlKeeper = "GodaRogueKeeper"
	// hlKeeperAngry is a shopkeeper angry: red behind it (Shougo
	// 2026-12-04).
	hlKeeperAngry = "GodaRogueKeeperAngry"
	// hlFacing is the tile the player faces (and attacks), over its own
	// highlight.
	hlFacing = "GodaRogueFacing"
	// hlFacingFar is the axis past throwRange: where a throw or an
	// arrow does not reach (Shougo 2026-11-29, as Shiren 6 shows it).
	hlFacingFar = "GodaRogueFacingFar"
	// hlOldMessage is a message of an action before the last one.
	hlOldMessage = "GodaRogueOldMessage"
	// The HP bar of the top line: its filled part (hlHPLow when HP is
	// low), and the rest.
	hlHP      = "GodaRogueHP"
	hlHPLow   = "GodaRogueHPLow"
	hlHPEmpty = "GodaRogueHPEmpty"
	// hlLamp is what the player sees on a dark floor or in the fog, a
	// background under all else, and hlLampDim the tiles around it (lamp).
	hlLamp    = "GodaRogueLamp"
	hlLampDim = "GodaRogueLampDim"
	// hlHurt and hlCrit, with 1 (the brightest) to 4, are the flashes of
	// a blow the player takes and of its critical blow, backgrounds over
	// all else (flash.go).
	hlHurt = "GodaRogueHurt"
	hlCrit = "GodaRogueCrit"
	// hlLethal is an enemy that could kill the player in its next turn
	// (lethal.go): a background over its glyph; hlLethalText, 危険！ on
	// the top line.
	hlLethal     = "GodaRogueLethal"
	hlLethalText = "GodaRogueLethalText"
	// hlHungry is the fullness of the top line at hungryShare or less.
	hlHungry = "GodaRogueHungry"
	// hlBare is the attack or the defense of the status line with no
	// weapon or no shield equipped.
	hlBare = "GodaRogueBare"
	// hlTitle is the title of the result screen.
	hlTitle = "GodaRogueTitle"
	// hlRelicBlue and hlRelicGold are a relic on the floor (relic.go): a
	// background, blue or gold, to find it (Shougo 2026-12-09). Its name
	// tells it a relic before it is identified, so they tell nothing more.
	hlRelicBlue = "GodaRogueRelicBlue"
	hlRelicGold = "GodaRogueRelicGold"
)

// Size is the size of the window in cells.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Span is a highlighted part of a line: its line and its byte columns
// [Col, End), from 1.
type Span struct {
	Line int `json:"line"`
	Col  int `json:"col"`
	End  int `json:"end"`
}

// Screen is what the Vim script shows: the lines of the buffer, the parts
// of them to highlight by group, and where the cursor goes (the player).
// With the mini-map shown, Minimap is it; with the items shown, Items.
type Screen struct {
	Lines      []string          `json:"lines"`
	Highlights map[string][]Span `json:"highlights"`
	Cursor     [2]int            `json:"cursor"`
	Minimap    *Minimap          `json:"minimap,omitempty"`
	Items      *ItemList         `json:"items,omitempty"`
	// With the last messages shown, Messages (the title, and the lines).
	Messages *ItemList `json:"messages,omitempty"`
	// With what the player sees shown, Sights (sights.go).
	Sights *ItemList `json:"sights,omitempty"`
	// PictureEnd is the last line of the picture beside the result (0 for
	// none): the window of a prompt goes under it, if there is room.
	PictureEnd int `json:"picture_end,omitempty"`
	// PictureMoves says that this picture has steps (resultanim.go).
	PictureMoves bool `json:"picture_moves,omitempty"`
	// Log is all the messages, for the "log" action.
	Log []string `json:"log,omitempty"`
	// Serial numbers the screens of what is watched or driven (clock.go),
	// so that the Vim script draws none older than one drawn.
	Serial int `json:"serial,omitempty"`
	// Frames are shown before the screen, one after the other: the
	// traces of the action (effects.go).
	Frames []Frame `json:"frames,omitempty"`
	// Prompt is a choice to ask the player for.
	Prompt *Prompt `json:"prompt,omitempty"`
	// Next is what the Vim script does after this screen, the run over:
	// "retry" starts a new run in Dungeon (with Seed, if it is given:
	// the same floors), "dungeons" asks which dungeon.
	// "floor" plays the floor lost again (retry.go), Bot by whom:
	// "careful" (a bot), "human".
	Next    string `json:"next,omitempty"`
	Dungeon string `json:"dungeon,omitempty"`
	Course  string `json:"course,omitempty"`
	Seed    string `json:"seed,omitempty"`
	// Challenge is the challenge of the new run, ChallengeNumber the
	// number it asks for (0 for none), and Problem the problem to start
	// instead.
	Challenge       string `json:"challenge,omitempty"`
	ChallengeNumber int    `json:"challenge_number,omitempty"`
	Problem         string `json:"problem,omitempty"`
	Bot             string `json:"bot,omitempty"`
	// Notice is a note for the Vim script to echo (not an error).
	Notice string `json:"notice,omitempty"`
	// Under is how many lines are under the map: the status line, folded
	// to the width, and the messages.
	Under int `json:"under"`
	// Alert says that an enemy came into sight during the action: the
	// Vim script drops the keys typed ahead and stops for a moment (a
	// held key of 足踏み would walk the player into it, as Asuka's
	// players were spared by a tool).
	Alert bool `json:"alert,omitempty"`
}

// Minimap is the floor, reduced: in braille, or one half-width ASCII
// character a tile (braille.go).
// Only the part the player has seen is in it, so that it covers as little
// of the map as it can.
type Minimap struct {
	Lines      []string          `json:"lines"`
	Highlights map[string][]Span `json:"highlights"`
}

// ItemList is the items carried, as the inventory lists them (the item and
// the found trap under the player last), to keep them in sight.
type ItemList struct {
	// Title is how many items are carried, of how many.
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

// messageLines is how many of the last messages are shown.
const messageLines = 3

// hpBarWidth is the width of the HP bar, in cells.
const hpBarWidth = 10

// Render returns the screen for a window of size: the top line, the part
// of the floor around the player that fits, then the status line and the
// messages. At the end of a run, the result comes under the top line, and
// the floor as it was at the end under it, to see what happened.
func (g *Game) Render(size Size) Screen { return g.render(size, resultStill) }

// render is Render with the picture beside the result at the step
// (resultanim.go).
func (g *Game) render(size Size, step int) Screen {
	s := Screen{Highlights: map[string][]Span{}}
	s.Lines = append(s.Lines, g.topLine(s.Highlights))
	if g.Over != "" {
		g.result(&s, size.Width, step)
		s.PictureMoves = s.PictureEnd > 0 && g.moves()
	}
	// (Folded where the map keeps foldRows rows at least.)
	status := foldStatus(g.statusItems(), size.Width, size.Height-len(s.Lines)-messageLines-foldRows)
	g.renderMap(&s, max(size.Width/2, 1), max(size.Height-len(s.Lines)-len(status)-messageLines, 1))
	s.Lines = append(s.Lines, status...)
	g.markBare(&s, len(s.Lines)-len(status))
	s.Under = len(status) + messageLines
	g.messages(&s)
	if g.ShowMap {
		s.Minimap = g.minimap()
	}
	if g.ShowItems {
		s.Items = g.itemList()
	}
	if g.ShowMessages {
		s.Messages = g.messageList()
	}
	if g.ShowSights {
		s.Sights = g.sightList(nil)
	}
	s.Prompt = g.Prompt.shown()
	return s
}

// renderMap adds to s the part of the floor around the player that fits
// in viewW x viewH tiles.
func (g *Game) renderMap(s *Screen, viewW, viewH int) {
	l := g.Level
	x0, w := window(g.Player.X, l.W, viewW)
	y0, h := window(g.Player.Y, l.H, viewH)
	top := len(s.Lines)
	// The bytes of each tile in its line (one in braille has more than
	// the others).
	spans := make([]Span, w*h)
	for row := range h {
		var b strings.Builder
		lnum := top + row + 1
		var last *Span
		lastGroup := ""
		for col := range w {
			p := Point{x0 + col, y0 + row}
			glyph, group := g.glyph(p)
			if t, ok := g.overlay[p]; ok {
				glyph, group = t.text, t.group
			} else if glyph == glyphWall {
				group = hlWall + g.walls().name
				if !noBraille {
					glyph = g.wallText(p)
				}
			}
			start := b.Len() + 1
			b.WriteString(glyph)
			spans[row*w+col] = Span{lnum, start, start + len(glyph)}
			if m := g.MonsterAt(p); m != nil && group == monsterGroup(m) && g.lethal(m) {
				s.Highlights[hlLethal] = append(s.Highlights[hlLethal], Span{lnum, start, start + len(glyph)})
			}
			if p == g.Player {
				s.Cursor = [2]int{lnum, start}
			}
			if group == "" {
				last = nil
				continue
			}
			// Join a span to the one before it of the same group.
			if last != nil && lastGroup == group && last.End == start {
				last.End = start + len(glyph)
				continue
			}
			s.Highlights[group] = append(s.Highlights[group], Span{lnum, start, start + len(glyph)})
			of := s.Highlights[group]
			last, lastGroup = &of[len(of)-1], group
		}
		s.Lines = append(s.Lines, b.String())
	}
	in := func(p Point) bool { return p.X >= x0 && p.X < x0+w && p.Y >= y0 && p.Y < y0+h }
	span := func(p Point) Span { return spans[(p.Y-y0)*w+p.X-x0] }
	for y := -2; y <= 2; y++ {
		for x := -2; x <= 2; x++ {
			p := g.Player.Add(Point{x, y})
			if group := g.lamp(p); group != "" && in(p) {
				s.Highlights[group] = append(s.Highlights[group], span(p))
			}
		}
	}
	if g.stage != nil {
		g.drawFlash(s, spans, w, Point{x0, y0})
	}
	d := Directions[g.Facing]
	if f := g.Player.Add(d); in(f) {
		s.Highlights[hlFacing] = []Span{span(f)}
	}
	if !g.Axis {
		return
	}
	// The axis: on in the facing direction, over creatures, to the first
	// wall or the first tile not seen; past throwRange, in another
	// color.
	f := g.Player.Add(d)
	for p, i := f, 1; g.Level.At(p).Open() && g.Knows(p); p, i = p.Add(d), i+1 {
		switch {
		case p == f || !in(p):
		case i <= throwRange:
			s.Highlights[hlFacing] = append(s.Highlights[hlFacing], span(p))
		default:
			s.Highlights[hlFacingFar] = append(s.Highlights[hlFacingFar], span(p))
		}
	}
}

// lamp is the group of the light on p where the player sees no farther than
// next to it, on a dark floor or in the fog, or "" for none (Shougo
// 2026-12-30: how far one sees did not show). The tiles next to those it
// reaches are dim: enemies there do not show.
func (g *Game) lamp(p Point) string {
	if !g.Dark && !g.fogged() || g.Blind > 0 || !g.Knows(p) || !g.Level.At(p).Open() {
		return ""
	}
	if g.Visible(p) {
		return hlLamp
	}
	for _, d := range Directions {
		// (Not behind a wall.)
		if q := p.Add(d); chebyshev(q, g.Player) == 1 && g.Level.At(q).Open() {
			return hlLampDim
		}
	}
	return ""
}

// result adds to s the result of the run: how it ended, the player, and
// what it carried (in two columns, if width cells hold them).
func (g *Game) result(s *Screen, width, step int) {
	if g.Problem != nil {
		g.problemResult(s)
		return
	}
	title := tr("冒険の結果")
	if g.Cleared {
		title = tr("踏破！")
	}
	s.Lines = append(s.Lines, "")
	s.Highlights[hlTitle] = []Span{{len(s.Lines) + 1, 3, 3 + len(title)}}
	s.Lines = append(s.Lines,
		"  "+title,
		"",
		trf("  結果      %s", g.OverText()),
		trf("  到達      %dF", g.Depth),
		trf("  レベル    Lv%d", g.PlayerLevel),
		trf("  倒した敵  %d", g.Kills),
		trf("  ターン    %d", g.Turn),
		trf("  歩数      %d", g.Steps),
		trf("  時間      %s", playTime(g.PlayTime())),
		trf("  シード    %s", g.Seed),
		trf("  所持金    %dG", g.Gold),
		"",
	)
	g.addPicture(s, len(s.Lines)-pictureHeight, width, step)
	s.Lines = append(s.Lines,
		trf("  持ち物 %d/%d", len(g.Inventory), g.Dungeon.Rules.Capacity),
	)
	items := g.revealed()
	if len(items) == 0 {
		items = []string{tr("何も持っていない")}
	}
	s.Lines = append(s.Lines, columns(items, width-4, "    ")...)
	s.Lines = append(s.Lines,
		"",
		"  "+g.Summary(),
		trf("  共有用のシード  %s", g.SharedSeed()),
		"",
		tr("  新しい冒険は goda_rogue#start() で。"),
		tr("  リプレイの保存は goda_rogue#save_replay() で。"),
		"",
	)
}

// problemResult adds to s the result of a problem: solved or not, in how
// many turns, and how to try it again.
func (g *Game) problemResult(s *Screen) {
	title := tr("問題の結果")
	if g.Cleared {
		title = tr("正解！")
	}
	turns := trf("  ターン    %d", g.Turn)
	if g.Problem.Limit > 0 {
		turns += trf("（制限 %d）", g.Problem.Limit)
	}
	s.Lines = append(s.Lines, "")
	s.Highlights[hlTitle] = []Span{{len(s.Lines) + 1, 3, 3 + len(title)}}
	s.Lines = append(s.Lines,
		"  "+title,
		"",
		trf("  問題      %s（%s）", g.Problem.Title, g.Problem.ID()),
		trf("  結果      %s", g.OverText()),
		turns,
		trf("  時間      %s", playTime(g.PlayTime())),
		"",
		"  "+g.Summary(),
		"",
		tr("  やり直しは goda_rogue#retry() で。"),
		tr("  ほかの問題や冒険は goda_rogue#start() で。"),
		"",
	)
}

// Summary is the result of the run in a line, to share: the dungeon, the
// floor and how it ended, the play time, the turns and the seed.
func (g *Game) Summary() string {
	if p := g.Problem; p != nil {
		return trf("問題「%s」（%s） %s  %s  %dターン", p.Title, p.ID(), g.OverText(), playTime(g.PlayTime()), g.Turn)
	}
	return runTags(g.Debugged, g.Continued, g.Botted, challengeName(g.Challenge)) + trf("%s %dF %s  %s  %dターン  シード %s",
		g.Dungeon.Name, g.Depth, g.OverText(), playTime(g.PlayTime()), g.Turn, g.Seed)
}

// runTags are the marks of a run that is not all the player's own: in
// the debug mode, going on from another run, played by a bot in part.
func runTags(debugged, continued, botted bool, challenge string) string {
	s := ""
	if challenge != "" {
		s += trf("[縛り：%s] ", challenge)
	}
	if debugged {
		s += tr("[デバッグ] ")
	}
	if continued {
		s += tr("[続き] ")
	}
	if botted {
		s += "[Bot] "
	}
	return s
}

// messages adds the last messages to s: always messageLines lines, those
// of the actions before the last one dimmed.
func (g *Game) messages(s *Screen) {
	first := max(len(g.Log)-messageLines, 0)
	for i := range messageLines {
		n := first + i
		if n >= len(g.Log) {
			s.Lines = append(s.Lines, "")
			continue
		}
		msg := g.Log[n]
		s.Lines = append(s.Lines, msg)
		if n < g.actionStart && msg != "" {
			s.Highlights[hlOldMessage] = append(s.Highlights[hlOldMessage], Span{len(s.Lines), 1, len(msg) + 1})
		}
	}
}

// shownMessages is how many of the last messages the window of the
// messages shows.
const shownMessages = 10

// messageList is the window of the last messages, the last one at the
// bottom (those under the map too).
func (g *Game) messageList() *ItemList {
	l := &ItemList{Title: tr("メッセージ")}
	for _, m := range g.Log[max(len(g.Log)-shownMessages, 0):] {
		if m != "" {
			l.Lines = append(l.Lines, m)
		}
	}
	if len(l.Lines) == 0 {
		l.Lines = []string{tr("メッセージはない")}
	}
	return l
}

// topLine returns the top line: what matters all the time (the floor, the
// level, HP with its bar). The bar is spaces with a background, so that it
// needs no characters of ambiguous width; its spans go to hl.
func (g *Game) topLine(hl map[string][]Span) string {
	head := fmt.Sprintf("%dF  Lv%d  HP %3d/%3d ", g.Depth, g.PlayerLevel, g.HP, g.MaxHP)
	filled := 0
	if g.HP > 0 {
		filled = max((g.HP*hpBarWidth+g.MaxHP-1)/g.MaxHP, 1)
	}
	lethal := g.lethalInSight()
	group := hlHP
	if g.HP*4 <= g.MaxHP || lethal {
		group = hlHPLow
	}
	col := len(head) + 1
	if filled > 0 {
		hl[group] = append(hl[group], Span{1, col, col + filled})
	}
	if filled < hpBarWidth {
		hl[hlHPEmpty] = append(hl[hlHPEmpty], Span{1, col + filled, col + hpBarWidth})
	}
	line := head + strings.Repeat(" ", hpBarWidth) + "  "
	if lethal {
		warn := tr("危険！")
		hl[hlLethalText] = append(hl[hlLethalText], Span{1, len(line) + 1, len(line) + len(warn) + 1})
		line += warn + "  "
	}
	full := trf("満腹 %s", g.fullnessLabel())
	if g.Fullness*100 <= g.Dungeon.Rules.Fullness*hungryShare {
		if g.Fullness == 0 {
			full += tr("（空腹！）")
		}
		hl[hlHungry] = append(hl[hlHungry], Span{1, len(line) + 1, len(line) + len(full) + 1})
	}
	return line + full + fmt.Sprintf("  %dG", g.Gold)
}

// markBare highlights in s the attack or the defense of the status line
// (its lines from the index first) with no weapon or no shield equipped
// (hlBare).
func (g *Game) markBare(s *Screen, first int) {
	for _, bare := range []struct {
		c    Category
		text string
	}{{CategoryWeapon, trf("攻撃 %d", g.Attack()) + tr("（武器なし）")}, {CategoryShield, trf("防御 %d", g.Defense()) + tr("（盾なし）")}} {
		if g.equipped(bare.c) != nil {
			continue
		}
		for i := first; i < len(s.Lines); i++ {
			if col := strings.Index(s.Lines[i], bare.text); col >= 0 {
				s.Highlights[hlBare] = append(s.Highlights[hlBare], Span{i + 1, col + 1, col + len(bare.text) + 1})
				break
			}
		}
	}
}

// hungryShare is the fullness (a percent of the rule) from which the top
// line shows it as a warning.
const hungryShare = 10

// The characters of the mini-map. Walls are left out: the floors show the
// shapes of the rooms and corridors.
const (
	miniPlayer  = '@'
	miniFloor   = '.'
	miniWater   = '~'
	miniUnknown = ' '
	miniStairs  = '>'
	miniItem    = '*'
	miniMonster = 'o'
)

// asciiMap returns the mini-map with a character a tile (mapASCII).
func (g *Game) asciiMap() *Minimap {
	x0, y0, x1, y1 := g.seenBounds()
	m := &Minimap{Highlights: map[string][]Span{}}
	for y := y0; y <= y1; y++ {
		line := make([]byte, x1-x0+1)
		lnum := y - y0 + 1
		for x := x0; x <= x1; x++ {
			c, group := g.miniGlyph(Point{x, y})
			line[x-x0] = c
			if group == "" {
				continue
			}
			col := x - x0 + 1
			addSpan(m.Highlights, group, Span{lnum, col, col + 1})
		}
		m.Lines = append(m.Lines, string(line))
	}
	return m
}

// seenBounds returns the smallest rectangle around the floor the player
// knows (walls left out, as on the mini-map), and what a bracelet
// shows.
func (g *Game) seenBounds() (x0, y0, x1, y1 int) {
	x0, y0, x1, y1 = g.Player.X, g.Player.Y, g.Player.X, g.Player.Y
	for i, seen := range g.Seen {
		if !seen && !g.Dungeon.Rules.Layout || !g.Level.Tiles[i].Open() {
			continue
		}
		x, y := i%g.Level.W, i/g.Level.W
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	// What a bracelet shows, too.
	var sensed []Point
	for _, m := range g.Monsters {
		sensed = append(sensed, m.Pos)
	}
	for _, it := range g.Items {
		sensed = append(sensed, it.Pos)
	}
	for _, p := range sensed {
		if g.senses(p) {
			x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
		}
	}
	return x0, y0, x1, y1
}

func (g *Game) miniGlyph(p Point) (byte, string) {
	if p == g.Player {
		return miniPlayer, hlPlayer
	}
	if !g.IsSeen(p) && !g.senses(p) {
		switch t := g.Level.At(p); {
		case !g.Knows(p):
		case t == TileWater:
			return miniWater, hlWater
		case t.Walkable():
			return miniFloor, hlUnseen
		}
		return miniUnknown, ""
	}
	if m := g.MonsterAt(p); m != nil && g.shown(m) {
		if g.onlySensed(m) {
			// (Not even its rank.)
			return miniMonster, ""
		}
		group, _ := rankGroup(m)
		return miniMonster, group
	}
	if it, ok := g.ItemAt(p); ok && g.itemShown(p) {
		return miniItem, relicGroup(it)
	}
	if g.stairsAt(p) {
		return miniStairs, hlStairs
	}
	if g.foundTrapAt(p) != nil {
		return miniTrap, hlTrap
	}
	if g.Level.At(p) == TileWater {
		return miniWater, hlWater
	}
	if g.Level.At(p).Walkable() {
		if g.IsSafe(p) {
			return miniFloor, hlSafe
		}
		return miniFloor, hlFloor
	}
	return miniUnknown, ""
}

// window returns the first of n tiles of size total to show around pos:
// centered on it, and kept in the floor.
func window(pos, total, n int) (start, length int) {
	if n >= total {
		return 0, total
	}
	start = min(max(pos-n/2, 0), total-n)
	return start, n
}

// glyph returns what p shows, and its highlight group ("" for none).
func (g *Game) glyph(p Point) (string, string) {
	if p == g.Player {
		return glyphPlayer, hlPlayer
	}
	if !g.IsSeen(p) && !g.senses(p) {
		// The terrain only, if known: not the stairs, nor a pillar or a
		// sparkling wall for what it is.
		switch t := g.Level.At(p); {
		case !g.Knows(p):
			return glyphUnknown, ""
		case t == TileWater:
			return glyphWater, hlWater
		case t.Walkable():
			return glyphFloor, hlUnseen
		}
		return glyphWall, hlWall
	}
	if m := g.MonsterAt(p); m != nil && g.shown(m) {
		if g.onlySensed(m) {
			return glyphSensed, ""
		}
		return m.Glyph, monsterGroup(m)
	}
	if it, ok := g.ItemAt(p); ok && g.itemShown(p) {
		return it.Glyph, relicGroup(it)
	}
	if g.stairsAt(p) {
		return glyphStairs, hlStairs
	}
	if g.foundTrapAt(p) != nil {
		return glyphTrap, hlTrap
	}
	if g.Level.At(p) == TileWater {
		return glyphWater, hlWater
	}
	if glyph, hl, ok := g.hiddenGlyph(p); ok {
		return glyph, hl
	}
	if g.Level.At(p).Walkable() {
		if g.IsSafe(p) {
			return glyphFloor, hlSafe
		}
		return glyphFloor, hlFloor
	}
	return glyphWall, hlWall
}

// relicGroup is the highlight group of the glyph of it on the floor: the
// background of a relic, or none.
func relicGroup(it *Item) string {
	switch it.Relic {
	case RelicBlue:
		return hlRelicBlue
	case RelicGold:
		return hlRelicGold
	}
	return ""
}

// monsterGroup is the highlight group of the glyph of m: by its rank, an
// ally's, a shopkeeper's; an enemy asleep dim, one in another state
// undercurled (Shougo 2026-12-06: they did not show).
func monsterGroup(m *Monster) string {
	rank, plain := rankGroup(m)
	switch {
	case !plain:
	case m.Dozing || m.Asleep > 0:
		return rank + hlAsleep
	case len(m.States.names("", true)) > 0:
		return rank + hlState
	}
	return rank
}

// rankGroup is monsterGroup without the states of m, as the mini-map shows
// it; plain says that it is an enemy by its rank only.
func rankGroup(m *Monster) (group string, plain bool) {
	rank := string(rune('0' + m.Rank))
	switch {
	case m.Ally:
		return hlAlly + rank, false
	case m.Keeper && !m.Angry:
		return hlKeeper + rank, false
	case m.Keeper:
		return hlKeeperAngry, false
	case m.Over > 0:
		return hlOver, false
	}
	return hlRank + rank, true
}

// The suffixes of the groups of the ranks for an enemy asleep and one in
// another state (monsterGroup).
const (
	hlAsleep = "Asleep"
	hlState  = "State"
)

// itemShown says whether an item on p, a tile seen, shows: blind, only
// next to the player. The floor is remembered, what lies on it not
// (Shougo 2026-12-05: blind, the whole map stayed in sight, and nothing
// seemed hidden; Muse's play).
func (g *Game) itemShown(p Point) bool {
	return g.Blind == 0 || chebyshev(p, g.Player) <= 1
}

// senses says whether a bracelet shows what is at p on a tile the player
// has not seen: a monster, or an item.
func (g *Game) senses(p Point) bool {
	if g.Blind > 0 {
		return false
	}
	if m := g.MonsterAt(p); g.sensesMonster(p) && m != nil && !g.hidden(m) {
		return true
	}
	return g.sensesItem(p)
}

// sensesItem says whether a bracelet shows the item at p, if any, on a
// tile the player has not seen (a monster sensed there tells nothing of
// what lies under it).
func (g *Game) sensesItem(p Point) bool {
	if g.Blind > 0 || !g.wears(EffectSenseItem) {
		return false
	}
	_, ok := g.ItemAt(p)
	return ok
}

// revealed returns the entries of the items the player carried, all of
// them identified, their upgrade values and charges known: to look back
// on the run.
func (g *Game) revealed() []string {
	all := *g
	all.identified = map[string]bool{}
	for _, it := range g.Dungeon.Items {
		all.identified[it.ID] = true
	}
	var entries []string
	for _, it := range g.Inventory {
		c := *it
		c.Known = true
		if c.Mimic != nil {
			c.Unmasked, c.Glyph = true, c.Mimic.Glyph
		}
		entries = append(entries, all.Entry(&c))
	}
	return entries
}

// columns lays out entries in two columns (down the first, then the
// second) if width cells hold them, else in one; each line begins with
// indent.
func columns(entries []string, width int, indent string) []string {
	widest := 0
	for _, e := range entries {
		widest = max(widest, cells(e))
	}
	const gap = 2
	if len(entries) < 2 || 2*widest+gap > width {
		lines := make([]string, len(entries))
		for i, e := range entries {
			lines[i] = indent + e
		}
		return lines
	}
	rows := (len(entries) + 1) / 2
	lines := make([]string, rows)
	for i := range rows {
		line := indent + entries[i]
		if j := i + rows; j < len(entries) {
			line += strings.Repeat(" ", widest+gap-cells(entries[i])) + entries[j]
		}
		lines[i] = line
	}
	return lines
}

// statusFolds is how many lines the status line takes at most, and
// foldRows how many rows of the map it leaves at least.
const (
	statusFolds = 3
	foldRows    = 5
)

// foldStatus folds the status line, its items, to lines of width cells at
// most, at the spaces between its items: at 120 columns, its end (the
// seed) was cut (Muse's play). Past statusFolds lines, or past room lines,
// the items that may go (statusItem.drop) go, the highest first: its end
// was cut there, with the states (Muse's play again, 2026-12-05). An item
// wider than width stays whole, and what does not fit still is left out.
func foldStatus(items []statusItem, width, room int) []string {
	most := max(min(statusFolds, room), 1)
	for {
		lines := foldItems(items, width)
		if len(lines) <= most {
			return lines
		}
		i := -1
		for j, it := range items {
			if it.drop > 0 && (i < 0 || it.drop > items[i].drop) {
				i = j
			}
		}
		if i < 0 {
			return lines[:most]
		}
		items = slices.Delete(slices.Clone(items), i, i+1)
	}
}

// foldItems folds the items to lines of width cells at most (with no
// width, one line).
func foldItems(items []statusItem, width int) []string {
	var lines []string
	line := ""
	for i, it := range items {
		switch {
		case i == 0:
			line = it.text
		case width <= 0 || cells(line)+2+cells(it.text) <= width:
			line += "  " + it.text
		default:
			lines = append(lines, line)
			line = it.text
		}
	}
	return append(lines, line)
}

// cells is the width of s on the screen: two cells for a character
// outside ASCII (the game's text is Japanese), one for ASCII, braille,
// pictureBlank and the half blocks (blocks.go).
func cells(s string) int {
	n := 0
	for _, r := range s {
		if r < 0x80 || r >= 0x2800 && r < 0x2900 || r == '▀' || r == '▄' || string(r) == pictureBlank {
			n++
		} else {
			n += 2
		}
	}
	return n
}
