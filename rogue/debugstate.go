package rogue

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// State files (Shougo, 2026-11-27, as the dojo of Shiren 6): a scene of
// the debug mode written as text, to set up at once (debug state, or
// goda_rogue#load_state()) and to share. The current scene is written
// the same way (DumpState, goda_rogue#dump_state()). It does not depend
// on a seed: it stays good when the data of the dungeon change.
//
//	# a comment
//	ダンジョン	cave
//	階	12	(迷路 after it: a maze)
//	主人公	5,2	(壁の中 after it: in the rock)
//	レベル	10
//	HP	80/80
//	ちから	8/8
//	満腹度	100/100
//	お金	1000
//	識別	yakusou otogiri	(or すべて)
//	持ち物	doutanuki +3 印=会,錆 装備	(or なし)
//	道具	7,3 otogiri 呪い
//	敵	5,3 unagi2 眠り HP=20
//	罠	7,4 onigiriwana 見える
//	地形
//	##########
//	#....~~..#
//	#....>...++++
//	##########
//
// Coordinates are x,y on the floor, from 0. The terrain (地形, to the end
// or a blank line) is one character a tile: # rock, . the floor of a
// room, + a corridor, ~ water, > the stairs (a room's floor); the rooms
// are the rectangles around the floor and water that touch. With it, the
// floor is that, with only what the file lists; without it, the floor 階
// is made as usual (by the seed), and what the file lists is added.
//
// The attributes of an item: +N or -N (upgrade value), 印=会,錆 (seals), 枠+N
// (more slots), 装備, 祝福, 呪い, 識別 (its kind, upgrade and charges known),
// 回数=N or 容量=N (charges), 数=N (arrows), 金額=N (money), 中身=id;id (in a
// pot; the attributes of each after a /, as id/+3/印=会, and what is in a pot
// there in parentheses), 分かる分=N (the part known of an upgrade value not
// known), ひび=N (the cracks of a bracelet), 売り物, 貼りつき, ミミック=id (a
// mimic hidden as it). Of a monster: 眠り, 仲間, HP=N, 最大HP=N, 攻撃=N,
// 防御=N (other than its kind's), レベル=N and 経験=N (an ally's), 超過=N
// (its levels beyond rank 4), 深さ補正=N (the percent it was corrected by, as
// told), 盗品=id;id (what a thief stole), 腹=id;id (what a monster of
// synthesis holds), 飲み込み=N (how many it swallowed), 飲み込み攻撃=N (its
// attack risen by them), 化けた物=id (what a mimic looked like), 毒=N (the
// attack lost to poison), its states (below), 速さ=鈍足, 通常, 倍速 or
// 移動倍速 (other than its kind's, as look names them), 怒り (enraged), 逃げ
// (fled), 導火 (about to explode), ハウス (of the monster house), 店主 with
// 家=x,y and 戸=x,y (its place and its door), 敵対 (an angry shopkeeper). Of
// a trap: 見える, 敵用 (set by an ally: only the enemies set it off).
//
// The states, of a monster or of the player (the line 状態): 混乱=N, 鈍足=N,
// 倍速=N, 睡眠=N, 封印, 目つぶし=N, かなしばり=N, 同士討ち=N, 空振り=N, 糸=N
// (the turns left); of the player only: 攻撃ダウン=N, 防御ダウン=N,
// パワーアップ=N, 予防, 手ぶら, 千里眼, あかり, 停止, 不死身.
//
// Some marks are of what happened already, or is about to (statemarks.go). Of
// an item: 判明 (known to be blessed or plain), 未判明 (cursed, not known to
// be), 見破り (a mimic known for one), 後から, 効いた and 二つで効いた (a
// bracelet that had its effect on the floor), 振った数=N. Of a monster:
// 後から (it came after the floor began), 呼ばれた, 追手, 追跡, 復活済み,
// 祈られた, 落とし済み, 剥がれた, 呪われた, さび, 転倒, 待ち, 化け姿, 分身;
// 召喚=N, 物忘れ=N, 荒らし=N, 息待ち=N, 回復の端数=N, 組=N, 祈り=N,
// 振った無敵=N, 振ったレベル=N, 振った透明=N, 仕掛けた罠=N, 盗ませた=N; 命令=
// (an ally's order), 写し=a,d (what a double copied), 目的=x,y (where it
// heads), 捕まり=N with 捕まえ手=x,y (held, by the monster there). Of the
// player (状態): 目薬, 寝起き, 二歩目, 捕まり=N (with 捕まえ手, else in a
// snare), 腹の端数=N, 回復の端数=N, and an incense by its name (守りの香=N).
// The lines 経過 (the turns on the floor, and the winds on it) and 足跡 (the
// footprints).
//
// The shop: 店 its ID (shops.txt) and its area x,y,w,h, 泥棒 once the player
// stole from it, and つけ=N what the player owes for goods used; its
// shopkeepers are the monsters with 店主. The monster house: モンスターハウス
// x,y (a tile of its room), and 見つけた once the player entered it.
//
// 部屋 x,y,w,h ... are the rooms, where they are not the rectangles around
// the floor (a room in another).
//
// 作った壁 x,y is a wall made by a staff over the tile the terrain has
// there, which it leaves broken (水路: it was water). 擬態の階段 x,y id is
// a mimic that looks like the stairs.

// The terrain characters of a state file.
const (
	stateRock     = '#'
	stateRoom     = '.'
	stateCorridor = '+'
	stateWater    = '~'
	stateStairs   = '>'
)

// The words of a state file for a player in the rock (who took off the
// bracelet of 壁抜け there), for nothing carried, and for a floor that is a
// maze.
const (
	stateInRock  = "壁の中"
	stateNothing = "なし"
	// (After the floor, 階.)
	stateMaze = "迷路"
)

// debugState is the debug command that sets the scene of a state file.
const debugState = "state"

// stateLine is a line of a state file: its key and its fields.
type stateLine struct {
	n      int
	key    string
	fields []string
}

// parseState reads a state file: its lines, and its terrain.
func parseState(text string) (lines []stateLine, terrain []string) {
	in := false
	for i, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if in {
			if strings.TrimSpace(l) == "" {
				in = false
				continue
			}
			terrain = append(terrain, l)
			continue
		}
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if f[0] == "地形" {
			in = true
			continue
		}
		var fields []string
		for _, s := range f[1:] {
			fields = append(fields, strings.Fields(s)...)
		}
		lines = append(lines, stateLine{n: i + 1, key: f[0], fields: fields})
	}
	return lines, terrain
}

// StateDungeon returns the dungeon a state file names (ダンジョン), or "".
func StateDungeon(text string) string {
	lines, _ := parseState(text)
	for _, l := range lines {
		if l.key == "ダンジョン" && len(l.fields) > 0 {
			return l.fields[0]
		}
	}
	return ""
}

// loadState sets the scene of the state file text.
func (g *Game) loadState(text string) error {
	lines, terrain := parseState(text)
	floor, err := g.stateFloor(lines)
	if err != nil {
		return err
	}
	switch {
	case len(terrain) > 0:
		if floor == 0 {
			floor = max(g.Depth, 1)
		}
		l, stairs, err := stateTerrain(terrain)
		if err != nil {
			return err
		}
		if err := l.stateRooms(lines); err != nil {
			return err
		}
		g.Depth = floor
		g.newLevel(g.floorRNG(floor))
		l.Maze = slices.ContainsFunc(lines, func(l stateLine) bool {
			return l.key == "階" && slices.Contains(l.fields[1:], stateMaze)
		})
		g.Level, g.Stairs = l, stairs
		g.Seen = make([]bool, len(l.Tiles))
		g.Safe = make([]bool, len(l.Tiles))
		g.Player, g.footprints = Point{-1, -1}, nil
		// (Nor the good states of the game before it, which a new floor
		// leaves.)
		g.States, g.PowerUp = States{}, 0
		flags, counts := g.playerMarks()
		for _, f := range flags {
			*f.on = false
		}
		for _, c := range counts {
			*c.n = 0
		}
	case floor != 0:
		g.Depth = floor - 1
		g.descend()
	}
	var st stateLoad
	for _, l := range lines {
		read, ok := stateReaders[l.key]
		if !ok {
			return stateError(l, errors.New("unknown line"))
		}
		if err := read(g, l, &st); err != nil {
			return stateError(l, err)
		}
	}
	if g.Shop != nil {
		g.Shop.Keepers = nil
		for _, m := range g.Monsters {
			if m.Keeper {
				g.Shop.Keepers = append(g.Shop.Keepers, m)
			}
		}
	}
	if err := g.findHolders(); err != nil {
		return err
	}
	if !st.placed && !g.Level.At(g.Player).Open() {
		// (A terrain with no 主人公: on the first floor of a room.)
		p, ok := g.freeFloor(Point{g.Level.W / 2, g.Level.H / 2})
		if !ok {
			return fmt.Errorf("state: no floor for the player")
		}
		g.Player = p
	}
	g.sortInventory()
	// A scene anew: not the messages of the game before it ("1F に着いた。").
	g.Log = nil
	g.beginAction()
	g.look()
	g.sayf("%dF の状態を読み込んだ。", g.Depth)
	return nil
}

// stateError is the error err of the line l of a state file.
func stateError(l stateLine, err error) error {
	return &lineError{l.n, l.key, err}
}

// lineError is an error of a line of a state file or a course.
type lineError struct {
	n   int
	key string
	err error
}

func (e *lineError) Error() string { return fmt.Sprintf("state %d: %s: %v", e.n, e.key, e.err) }

func (e *lineError) Unwrap() error { return e.err }

// stateFloor reads the lines ダンジョン (which must be the dungeon's) and
// 階 of a state file, before the others: the floor (0 for none).
func (g *Game) stateFloor(lines []stateLine) (int, error) {
	floor := 0
	for _, l := range lines {
		switch l.key {
		case "ダンジョン":
			if len(l.fields) == 0 || l.fields[0] != g.Dungeon.ID {
				return 0, stateError(l, fmt.Errorf("this is the dungeon %q", g.Dungeon.ID))
			}
		case "階":
			n, err := stateInt(l, 0)
			if err != nil || n < 1 || n > g.Dungeon.Floors {
				return 0, stateError(l, fmt.Errorf("a floor of 1 to %d expected", g.Dungeon.Floors))
			}
			floor = n
		}
	}
	return floor, nil
}

// stateLoad is what reading the lines of a state file keeps: whether the
// player was placed, and whether the inventory was begun anew.
type stateLoad struct {
	placed, inventory bool
}

// stateReaders read the lines of a state file into the game, by key.
var stateReaders = map[string]func(g *Game, l stateLine, st *stateLoad) error{
	// (Read before: stateFloor.)
	"ダンジョン": skipStateLine,
	"階":     skipStateLine,
	"部屋":    skipStateLine,
	// (The lines of a problem: problem.go.)
	"問題": skipStateLine,
	"説明": skipStateLine,
	"目標": skipStateLine,
	"制限": skipStateLine,
	"状態": func(g *Game, l stateLine, _ *stateLoad) error {
		for _, a := range l.fields {
			if err := g.playerState(a); err != nil {
				return err
			}
		}
		return nil
	},
	"店":        (*Game).stateShop,
	"モンスターハウス": (*Game).stateHouse,
	"主人公":      (*Game).statePlayer,
	"レベル": func(g *Game, l stateLine, _ *stateLoad) error {
		n, err := stateInt(l, 0)
		if err != nil || n < 1 {
			return errors.New("a level expected")
		}
		g.PlayerLevel = n
		return nil
	},
	"経験値":   intField(func(g *Game) *int { return &g.EXP }),
	"HP":    ratioField(func(g *Game) (*int, *int) { return &g.HP, &g.MaxHP }),
	"ちから":   ratioField(func(g *Game) (*int, *int) { return &g.Strength, &g.MaxStrength }),
	"満腹度":   ratioField(func(g *Game) (*int, *int) { return &g.Fullness, &g.MaxFullness }),
	"お金":    intField(func(g *Game) *int { return &g.Gold }),
	"識別":    (*Game).stateIdentified,
	"持ち物":   (*Game).stateInventory,
	"道具":    (*Game).stateFloorItem,
	"敵":     (*Game).stateMonster,
	"罠":     (*Game).stateTrap,
	"隠し":    (*Game).stateHidden,
	"経過":    (*Game).stateTurns,
	"足跡":    (*Game).stateFootprints,
	"作った壁":  (*Game).stateMade,
	"擬態の階段": (*Game).stateDecoy,
}

// skipStateLine is a line read elsewhere.
func skipStateLine(*Game, stateLine, *stateLoad) error { return nil }

// stateShop reads 店: the shop and its area, x,y,w,h.
func (g *Game) stateShop(l stateLine, _ *stateLoad) error {
	if len(l.fields) < 2 || g.Dungeon.Shop(l.fields[0]) == nil {
		return errors.New("a shop and its area expected")
	}
	r, err := stateRoomArea(l.fields[1])
	if err != nil {
		return err
	}
	g.Shop = &Shop{Def: g.Dungeon.Shop(l.fields[0]), Room: g.Level.RoomAt(Point{r.X, r.Y}), Area: r,
		Robbed: slices.Contains(l.fields[2:], "泥棒")}
	for _, f := range l.fields[2:] {
		if s, ok := strings.CutPrefix(f, "つけ="); ok {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				return fmt.Errorf("つけ=N expected: %q", f)
			}
			g.Shop.Owed = n
		}
	}
	return nil
}

// stateHouse reads モンスターハウス: a point of its room, and 見つけた.
func (g *Game) stateHouse(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	if g.House = g.Level.RoomAt(p); g.House < 0 {
		return fmt.Errorf("%v is in no room", p)
	}
	g.houseFound, g.houseKind = slices.Contains(l.fields, "見つけた"), nil
	for _, a := range l.fields[1:] {
		if id, ok := strings.CutPrefix(a, "種類="); ok {
			i := slices.IndexFunc(g.Dungeon.Houses, func(h HouseDef) bool { return h.ID == id })
			if i < 0 {
				return fmt.Errorf("no special monster house %q", id)
			}
			g.houseKind = &g.Dungeon.Houses[i]
		}
	}
	return nil
}

// stateTurns reads 経過: the turns spent on the floor, and how many times
// the wind has blown on it.
func (g *Game) stateTurns(l stateLine, _ *stateLoad) error {
	n, err1 := stateInt(l, 0)
	wind, err2 := stateInt(l, 1)
	if err1 != nil || err2 != nil || n < 0 || wind < 0 {
		return errors.New("the turns on the floor and the winds expected")
	}
	g.FloorTurns, g.Wind = n, wind
	return nil
}

// stateFootprints reads 足跡: the tiles the player last stepped on, the
// oldest first.
func (g *Game) stateFootprints(l stateLine, _ *stateLoad) error {
	g.footprints = nil
	for i := range l.fields {
		p, err := statePoint(l, i)
		if err != nil {
			return err
		}
		g.footprints = append(g.footprints, p)
	}
	return nil
}

// statePlayer reads 主人公: where the player is.
func (g *Game) statePlayer(l stateLine, st *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	if !g.Level.At(p).Open() && !slices.Contains(l.fields[1:], stateInRock) {
		return fmt.Errorf("%v is no floor", p)
	}
	g.Player, st.placed = p, true
	return nil
}

// stateIdentified reads 識別: the items known (すべて: all of them).
func (g *Game) stateIdentified(l stateLine, _ *stateLoad) error {
	g.identified = map[string]bool{}
	for _, id := range l.fields {
		if id == "すべて" {
			for _, d := range g.Dungeon.Items {
				g.identified[d.ID] = true
			}
			continue
		}
		if g.Dungeon.Item(id) == nil {
			return fmt.Errorf("no item %q", id)
		}
		g.identified[id] = true
	}
	return nil
}

// stateInventory reads 持ち物: an item carried (the first one drops those
// of the game), or なし for none.
func (g *Game) stateInventory(l stateLine, st *stateLoad) error {
	if !st.inventory {
		g.Inventory, st.inventory = nil, true
	}
	if slices.Equal(l.fields, []string{stateNothing}) {
		return nil
	}
	it, err := g.stateItem(l.fields, Point{})
	if err != nil {
		return err
	}
	g.Inventory = append(g.Inventory, it)
	return nil
}

// stateFloorItem reads 道具: an item on the floor, x,y and the item.
func (g *Game) stateFloorItem(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	it, err := g.stateItem(l.fields[1:], p)
	if err != nil {
		return err
	}
	g.Items = append(g.Items, it)
	return nil
}

// stateMonster reads 敵: x,y, the monster, and its attributes.
func (g *Game) stateMonster(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	if len(l.fields) < 2 || g.Dungeon.Monster(l.fields[1]) == nil {
		return errors.New("a monster expected")
	}
	m := newMonster(g.Dungeon.Monster(l.fields[1]))
	m.Pos = p
	// (The max HP first: HP=N is of it, wherever they are written.)
	attrs := slices.Clone(l.fields[2:])
	slices.SortStableFunc(attrs, func(a, b string) int {
		return cmp.Compare(boolInt(!strings.HasPrefix(a, "最大HP=")), boolInt(!strings.HasPrefix(b, "最大HP=")))
	})
	for _, a := range attrs {
		if err := g.monsterAttr(m, a); err != nil {
			return err
		}
	}
	if m.Over > 0 {
		m.Name = overName(m.Def, m.Over)
	}
	g.Monsters = append(g.Monsters, m)
	return nil
}

// stateMade reads 作った壁: x,y a wall made by a staff over the floor of
// the terrain there, and 水路 if that was water.
func (g *Game) stateMade(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	t := g.Level.At(p)
	if t != TileRoom && t != TileCorridor {
		return fmt.Errorf("%v is no floor", p)
	}
	for _, a := range l.fields[1:] {
		if a != "水路" {
			return fmt.Errorf("unknown attribute %q", a)
		}
		if g.Level.Bridged == nil {
			g.Level.Bridged = map[Point]bool{}
		}
		g.Level.Bridged[p] = true
	}
	if g.Level.Made == nil {
		g.Level.Made = map[Point]Tile{}
	}
	g.Level.Made[p] = t
	g.Level.set(p, TileRock)
	return nil
}

// stateDecoy reads 擬態の階段: x,y and the mimic that looks like the
// stairs there.
func (g *Game) stateDecoy(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	if !g.Level.At(p).Walkable() {
		return fmt.Errorf("%v is no floor", p)
	}
	if len(l.fields) != 2 || g.Dungeon.Monster(l.fields[1]) == nil {
		return errors.New("a monster expected")
	}
	def := g.Dungeon.Monster(l.fields[1])
	if _, ok := mimicOf(def); !ok {
		return fmt.Errorf("%s is no mimic", def.ID)
	}
	g.Decoys = append(g.Decoys, Decoy{Pos: p, Def: def})
	return nil
}

// stateTrap reads 罠: x,y, the trap, and 見える; it takes the place of a
// trap there.
func (g *Game) stateTrap(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	if len(l.fields) < 2 || g.Dungeon.Trap(l.fields[1]) == nil {
		return errors.New("a trap expected")
	}
	t := &Trap{Def: g.Dungeon.Trap(l.fields[1]), Pos: p}
	for _, a := range l.fields[2:] {
		switch a {
		case "見える":
			t.Found = true
		case "敵用":
			t.ForEnemies = true
		default:
			return fmt.Errorf("unknown attribute %q", a)
		}
	}
	g.Traps = slices.DeleteFunc(g.Traps, func(x *Trap) bool { return x.Pos == p })
	g.layTrap(t)
	return nil
}

// stateHidden reads 隠し: x,y 柱|キラキラ壁 道具=id|罠=id|敵=id (hidden.go).
func (g *Game) stateHidden(l stateLine, _ *stateLoad) error {
	p, err := statePoint(l, 0)
	if err != nil {
		return err
	}
	if len(l.fields) != 3 || HiddenKind(l.fields[1]) != HiddenPillar && HiddenKind(l.fields[1]) != HiddenSparkle {
		return errors.New("x,y, 柱 or キラキラ壁, and what it hides expected")
	}
	h := &Hidden{Kind: HiddenKind(l.fields[1])}
	what, id, _ := strings.Cut(l.fields[2], "=")
	switch {
	case what == "道具":
		// (Plain but for its attributes: a problem's staff came out
		// cursed once the data changed the draws.)
		items, err := g.stateItems(id)
		if err != nil {
			return err
		}
		h.Item = items[0]
		h.Item.Pos = p
	case what == "罠" && g.Dungeon.Trap(id) != nil:
		h.Trap = g.Dungeon.Trap(id)
	case what == "敵" && g.Dungeon.Monster(id) != nil:
		h.Monster = g.Dungeon.Monster(id)
	default:
		return fmt.Errorf("道具=id, 罠=id or 敵=id expected, not %q", l.fields[2])
	}
	g.Level.set(p, TileRock)
	g.Level.hide(p, h.Kind)
	g.Level.Hidden[p] = h
	return nil
}

// stateInt is the field i of l as a number.
func stateInt(l stateLine, i int) (int, error) {
	if len(l.fields) <= i {
		return 0, fmt.Errorf("a number expected")
	}
	return strconv.Atoi(l.fields[i])
}

// intField reads a line of a number into the field of the game that
// field returns.
func intField(field func(*Game) *int) func(*Game, stateLine, *stateLoad) error {
	return func(g *Game, l stateLine, _ *stateLoad) error {
		n, err := stateInt(l, 0)
		if err == nil {
			*field(g) = n
		}
		return err
	}
}

// ratioField reads a line of "a/b" into the two fields of the game that
// fields returns (as HP and the max HP).
func ratioField(fields func(*Game) (*int, *int)) func(*Game, stateLine, *stateLoad) error {
	return func(g *Game, l stateLine, _ *stateLoad) error {
		a, b, err := stateRatio(l)
		if err == nil {
			x, y := fields(g)
			*x, *y = a, b
		}
		return err
	}
}

// stateRatio is the field "a/b" of l.
func stateRatio(l stateLine) (int, int, error) {
	if len(l.fields) == 0 {
		return 0, 0, fmt.Errorf("a/b expected")
	}
	as, bs, ok := strings.Cut(l.fields[0], "/")
	a, err1 := strconv.Atoi(as)
	b, err2 := strconv.Atoi(bs)
	if !ok || err1 != nil || err2 != nil || b < 1 {
		return 0, 0, fmt.Errorf("a/b expected: %q", l.fields[0])
	}
	return a, b, nil
}

// statePoint is the field i of l as x,y.
func statePoint(l stateLine, i int) (Point, error) {
	if len(l.fields) <= i {
		return Point{}, fmt.Errorf("x,y expected")
	}
	xs, ys, ok := strings.Cut(l.fields[i], ",")
	x, err1 := strconv.Atoi(xs)
	y, err2 := strconv.Atoi(ys)
	if !ok || err1 != nil || err2 != nil || x < 0 || y < 0 || x >= MapWidth || y >= MapHeight {
		return Point{}, fmt.Errorf("x,y on the floor expected: %q", l.fields[i])
	}
	return Point{x, y}, nil
}

// stateItems are the items of the text of an attribute (中身, 盗品): id;id,
// the attributes of each after a /. What is in a pot among them is between
// parentheses: hozon/中身=(katana/+3;yakusou);ken.
func (g *Game) stateItems(text string) ([]*Item, error) {
	var items []*Item
	for _, one := range splitOutside(text, ';') {
		it, err := g.stateItem(splitOutside(one, '/'), Point{})
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, nil
}

// splitOutside splits s at each sep outside parentheses, those around the
// whole of s aside.
func splitOutside(s string, sep rune) []string {
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		s = s[1 : len(s)-1]
	}
	depth := 0
	parts := []string{""}
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				parts = append(parts, "")
				continue
			}
		}
		parts[len(parts)-1] += string(r)
	}
	return parts
}

// stateItemsText is the items in an attribute, as stateItems reads them.
func stateItemsText(items []*Item) string {
	var texts []string
	for _, it := range items {
		attrs := stateItemAttrs(it)
		if len(it.Contents) > 0 {
			attrs = append(attrs, "中身=("+stateItemsText(it.Contents)+")")
		}
		texts = append(texts, strings.Join(attrs, "/"))
	}
	return strings.Join(texts, ";")
}

// stateItem is the item of the fields (its ID, then its attributes) at p.
func (g *Game) stateItem(fields []string, p Point) (*Item, error) {
	if len(fields) == 0 || g.Dungeon.Item(fields[0]) == nil {
		return nil, fmt.Errorf("an item expected")
	}
	def := g.Dungeon.Item(fields[0])
	it := g.newItemOf(g.rng, def, p)
	it.Cursed, it.Blessed, it.Upgrade, it.Mimic = false, false, 0, nil
	// (Nor a relic rolled: its seals and slots came back where the
	// state had none, with the floors of 2026-12-07.)
	it.Relic, it.RelicBonus, it.MoreSlots, it.Seals = 0, 0, 0, nil
	flags, counts := it.marks()
	// (A curse is known, unless 未判明 is written.)
	told := slices.Contains(fields, "呪い")
	for _, a := range fields[1:] {
		k, v, _ := strings.Cut(a, "=")
		num := func() (int, error) { return strconv.Atoi(v) }
		var err error
		switch {
		case strings.HasPrefix(a, "+") || strings.HasPrefix(a, "-"):
			it.Upgrade, err = strconv.Atoi(a)
		case strings.HasPrefix(a, "枠+"):
			it.MoreSlots, err = strconv.Atoi(strings.TrimPrefix(a, "枠+"))
		case k == "印":
			it.Seals = strings.Split(v, ",")
		case k == relicAttrs[RelicBlue] || k == relicAttrs[RelicGold]:
			it.Relic = RelicBlue
			if k == relicAttrs[RelicGold] {
				it.Relic = RelicGold
			}
			it.RelicBonus, err = num()
		case k == "装備":
			it.Equipped = true
		case k == "祝福":
			it.Blessed = true
		case k == "呪い":
			it.Cursed = true
		case k == "識別":
			// Its kind too (Muse's play of a course, 2026-12-06: the
			// grasses given as known came unidentified).
			it.Known = true
			g.identified[def.ID] = true
		case k == "回数" || k == "容量":
			it.Charges, err = num()
		case k == "分かる分":
			it.Sure, err = num()
		case k == "ひび":
			it.Cracks, err = num()
		case k == "数":
			it.Count, err = num()
		case k == "金額":
			it.Amount, err = num()
		case k == "売り物":
			it.ForSale = true
		case k == "貼りつき":
			it.Stuck = true
		case k == "判明" || k == "未判明":
			told = k == "判明"
		case k == "ミミック":
			if it.Mimic = g.Dungeon.Monster(v); it.Mimic == nil {
				err = fmt.Errorf("no monster %q", v)
			}
		case k == "中身":
			it.Contents, err = g.stateItems(v)
		default:
			var ok bool
			if ok, err = readMark(flags, counts, a); !ok {
				err = fmt.Errorf("unknown attribute %q", a)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a, err)
		}
	}
	if it.Blessed && it.Cursed {
		return nil, fmt.Errorf("blessed and cursed")
	}
	it.CurseTold = told
	if it.Unmasked {
		if it.Mimic == nil {
			return nil, fmt.Errorf("見破り: no ミミック")
		}
		it.Glyph = it.Mimic.Glyph
	}
	return it, nil
}

// stateTerrain makes the floor of the terrain of a state file, and finds
// its stairs.
func stateTerrain(rows []string) (*Level, Point, error) {
	l := &Level{W: MapWidth, H: MapHeight, Tiles: make([]Tile, MapWidth*MapHeight)}
	stairs := Point{-1, -1}
	if len(rows) > MapHeight {
		return nil, stairs, fmt.Errorf("state: the terrain has %d rows, %d at most", len(rows), MapHeight)
	}
	for y, row := range rows {
		if len(row) > MapWidth {
			return nil, stairs, fmt.Errorf("state: the row %d of the terrain is wider than %d", y, MapWidth)
		}
		for x, c := range []byte(row) {
			p := Point{x, y}
			switch c {
			case stateRock, ' ':
			case stateRoom:
				l.set(p, TileRoom)
			case stateCorridor:
				l.set(p, TileCorridor)
			case stateWater:
				l.set(p, TileWater)
			case stateStairs:
				l.set(p, TileRoom)
				stairs = p
			default:
				return nil, stairs, fmt.Errorf("state: %q in the terrain at %d,%d", c, x, y)
			}
		}
	}
	l.findRooms()
	if len(l.Rooms) == 0 {
		return nil, stairs, fmt.Errorf("state: the terrain has no room")
	}
	return l, stairs, nil
}

// findRooms makes the rooms of a floor read from a state file: the
// rectangles around the floor and water that touch. (Water that touches
// no floor is no room: that of 水路全体 is all around the rooms, and made
// the whole floor one.)
func (l *Level) findRooms() {
	seen := make([]bool, len(l.Tiles))
	for i, t := range l.Tiles {
		if !seen[i] && t == TileRoom {
			l.Rooms = append(l.Rooms, l.roomAround(i, seen))
		}
	}
}

// stateRooms reads 部屋: x,y,w,h of each room, where the rooms are not
// those of findRooms (a room in another).
func (l *Level) stateRooms(lines []stateLine) error {
	var rooms []Room
	for _, ln := range lines {
		if ln.key != "部屋" {
			continue
		}
		for _, f := range ln.fields {
			r, err := stateRoomArea(f)
			if err != nil {
				return stateError(ln, err)
			}
			rooms = append(rooms, r)
		}
	}
	if rooms != nil {
		l.Rooms = rooms
	}
	return nil
}

// stateRoomArea is the rectangle of the text x,y,w,h, on the floor.
func stateRoomArea(text string) (Room, error) {
	var r Room
	if _, err := fmt.Sscanf(text, "%d,%d,%d,%d", &r.X, &r.Y, &r.W, &r.H); err != nil ||
		r.X < 0 || r.Y < 0 || r.W < 1 || r.H < 1 || r.X+r.W > MapWidth || r.Y+r.H > MapHeight {
		return Room{}, fmt.Errorf("x,y,w,h on the floor expected: %q", text)
	}
	return r, nil
}

// roomsText are the rooms of l for the line 部屋, or "" where the terrain
// tells them (findRooms).
func (l *Level) roomsText() string {
	found := Level{W: l.W, H: l.H, Tiles: slices.Clone(l.Tiles)}
	for p, under := range l.Made {
		found.set(p, under)
	}
	found.findRooms()
	area := func(l *Level, p Point) Room {
		if i := l.RoomAt(p); i >= 0 {
			return l.Rooms[i]
		}
		return Room{}
	}
	same := true
	for i := range l.Tiles {
		p := Point{i % l.W, i / l.W}
		same = same && area(l, p) == area(&found, p)
	}
	if same {
		return ""
	}
	var s []string
	for _, r := range l.Rooms {
		if !r.Dummy {
			s = append(s, fmt.Sprintf("%d,%d,%d,%d", r.X, r.Y, r.W, r.H))
		}
	}
	return strings.Join(s, " ")
}

// roomAround is the rectangle around the floor and water that touch the
// tile i, which it marks seen.
func (l *Level) roomAround(i int, seen []bool) Room {
	r := Room{X: i % l.W, Y: i / l.W, W: 1, H: 1}
	x1, y1 := r.X, r.Y
	stack := []int{i}
	seen[i] = true
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		p := Point{j % l.W, j / l.W}
		r.X, r.Y, x1, y1 = min(r.X, p.X), min(r.Y, p.Y), max(x1, p.X), max(y1, p.Y)
		for _, d := range []Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			q := p.Add(d)
			if q.X < 0 || q.Y < 0 || q.X >= l.W || q.Y >= l.H {
				continue
			}
			k := q.Y*l.W + q.X
			if !seen[k] && (l.Tiles[k] == TileRoom || l.Tiles[k] == TileWater) {
				seen[k] = true
				stack = append(stack, k)
			}
		}
	}
	r.W, r.H = x1-r.X+1, y1-r.Y+1
	return r
}

// DumpState writes the scene as a state file: the terrain of the whole
// floor, seen or not, and all that is on it, its shop and monster house,
// the states of the player and of the monsters.
func (g *Game) DumpState() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# goda-rogue state: %s, %dF, turn %d\n", g.Dungeon.Name, g.Depth, g.Turn)
	maze := ""
	if g.Level.Maze {
		maze = " " + stateMaze
	}
	fmt.Fprintf(&b, "ダンジョン\t%s\n階\t%d%s\n", g.Dungeon.ID, g.Depth, maze)
	inRock := ""
	if !g.Level.At(g.Player).Open() {
		inRock = " " + stateInRock
	}
	fmt.Fprintf(&b, "主人公\t%d,%d%s\nレベル\t%d\n経験値\t%d\n", g.Player.X, g.Player.Y, inRock, g.PlayerLevel, g.EXP)
	fmt.Fprintf(&b, "HP\t%d/%d\nちから\t%d/%d\n満腹度\t%d/%d\nお金\t%d\n", g.HP, g.MaxHP, g.Strength, g.MaxStrength, g.Fullness, g.MaxFullness, g.Gold)
	if s := g.playerStates(); len(s) > 0 {
		fmt.Fprintf(&b, "状態\t%s\n", strings.Join(s, " "))
	}
	fmt.Fprintf(&b, "経過\t%d %d\n", g.FloorTurns, g.Wind)
	if len(g.footprints) > 0 {
		var s []string
		for _, p := range g.footprints {
			s = append(s, pointText(p))
		}
		fmt.Fprintf(&b, "足跡\t%s\n", strings.Join(s, " "))
	}
	if g.Shop != nil {
		a := g.Shop.Area
		robbed := ""
		if g.Shop.Robbed {
			robbed = " 泥棒"
		}
		if g.Shop.Owed > 0 {
			robbed += fmt.Sprintf(" つけ=%d", g.Shop.Owed)
		}
		fmt.Fprintf(&b, "店\t%s %d,%d,%d,%d%s\n", g.Shop.Def.ID, a.X, a.Y, a.W, a.H, robbed)
	}
	if g.House >= 0 {
		r := g.Level.Rooms[g.House]
		s := fmt.Sprintf("%d,%d", r.X, r.Y)
		if g.houseFound {
			s += " 見つけた"
		}
		if g.houseKind != nil {
			s += " 種類=" + g.houseKind.ID
		}
		fmt.Fprintf(&b, "モンスターハウス\t%s\n", s)
	}
	for _, it := range g.Inventory {
		fmt.Fprintf(&b, "持ち物\t%s\n", stateItemText(it))
	}
	if len(g.Inventory) == 0 {
		// (Without the line, those of the game stay: the first gear.)
		fmt.Fprintf(&b, "持ち物\t%s\n", stateNothing)
	}
	for _, it := range g.Items {
		fmt.Fprintf(&b, "道具\t%d,%d %s\n", it.Pos.X, it.Pos.Y, stateItemText(it))
	}
	for _, m := range g.Monsters {
		s := append([]string{fmt.Sprintf("%d,%d", m.Pos.X, m.Pos.Y), m.Def.ID, fmt.Sprintf("HP=%d", m.HP)}, g.monsterAttrs(m)...)
		fmt.Fprintf(&b, "敵\t%s\n", strings.Join(s, " "))
	}
	for _, t := range g.Traps {
		s := fmt.Sprintf("%d,%d %s", t.Pos.X, t.Pos.Y, t.Def.ID)
		if t.Found {
			s += " 見える"
		}
		if t.ForEnemies {
			s += " 敵用"
		}
		fmt.Fprintf(&b, "罠\t%s\n", s)
	}
	for _, d := range g.Decoys {
		fmt.Fprintf(&b, "擬態の階段\t%d,%d %s\n", d.Pos.X, d.Pos.Y, d.Def.ID)
	}
	byPlace := func(a, c Point) int { return (a.Y-c.Y)*g.Level.W + a.X - c.X }
	for _, p := range slices.SortedFunc(maps.Keys(g.Level.Made), byPlace) {
		water := ""
		if g.Level.Bridged[p] {
			water = " 水路"
		}
		fmt.Fprintf(&b, "作った壁\t%d,%d%s\n", p.X, p.Y, water)
	}
	hidden := slices.SortedFunc(maps.Keys(g.Level.Hidden), byPlace)
	for _, p := range hidden {
		h := g.Level.Hidden[p]
		what := ""
		switch {
		case g.Level.At(p) != TileRock:
			// (Gone: the scroll of 大部屋 made it floor.)
			continue
		case h.Item != nil:
			what = "道具=" + stateItemsText([]*Item{h.Item})
		case h.Trap != nil:
			what = "罠=" + h.Trap.ID
		case h.Monster != nil:
			what = "敵=" + h.Monster.ID
		default:
			continue
		}
		fmt.Fprintf(&b, "隠し\t%d,%d %s %s\n", p.X, p.Y, h.Kind, what)
	}
	// (After the items: one with 識別 makes its kind known, which a staff or
	// a pot whose charges alone are known does not.)
	var ids []string
	for _, d := range g.Dungeon.Items {
		if g.identified[d.ID] {
			ids = append(ids, d.ID)
		}
	}
	fmt.Fprintf(&b, "識別\t%s\n", strings.Join(ids, " "))
	if s := g.Level.roomsText(); s != "" {
		fmt.Fprintf(&b, "部屋\t%s\n", s)
	}
	b.WriteString("地形\n")
	for y := range g.Level.H {
		row := make([]byte, g.Level.W)
		for x := range g.Level.W {
			p := Point{x, y}
			t := g.Level.At(p)
			if under, ok := g.Level.Made[p]; ok {
				// (The line 作った壁 puts the wall on it.)
				t = under
			}
			switch t {
			case TileRoom:
				row[x] = stateRoom
			case TileCorridor:
				row[x] = stateCorridor
			case TileWater:
				row[x] = stateWater
			default:
				row[x] = stateRock
			}
			if p == g.Stairs {
				row[x] = stateStairs
			}
		}
		// (Whole rows: a blank line would end the terrain.)
		b.WriteString(string(row) + "\n")
	}
	return b.String()
}

// relicAttrs are the attributes of a relic in a state file: its kind, its
// bonus the value.
var relicAttrs = map[int]string{RelicBlue: "青神器", RelicGold: "金神器"}

// stateItemText is the item it in a state file: its ID and attributes.
func stateItemText(it *Item) string {
	s := stateItemAttrs(it)
	if len(it.Contents) > 0 {
		s = append(s, "中身="+stateItemsText(it.Contents))
	}
	return strings.Join(s, " ")
}

// stateItemAttrs are the ID and the attributes of it, but what is in it.
func stateItemAttrs(it *Item) []string {
	s := []string{it.Def.ID}
	if it.Upgrade != 0 {
		s = append(s, fmt.Sprintf("%+d", it.Upgrade))
	}
	if len(it.Seals) > 0 {
		s = append(s, "印="+strings.Join(it.Seals, ","))
	}
	if it.MoreSlots > 0 {
		s = append(s, fmt.Sprintf("枠+%d", it.MoreSlots))
	}
	if name, ok := relicAttrs[it.Relic]; ok {
		// (Shougo 2026-12-07: a relic was read back as none.)
		s = append(s, fmt.Sprintf("%s=%d", name, it.RelicBonus))
	}
	// (One of a kind always known is read as known; money tells nothing.)
	for _, f := range []struct {
		on   bool
		attr string
	}{{it.Equipped, "装備"}, {it.Blessed, "祝福"}, {it.Cursed, "呪い"}, {it.Known && !it.Def.Known && it.Def.Category != CategoryMoney, "識別"}, {it.ForSale, "売り物"}, {it.Stuck, "貼りつき"}} {
		if f.on {
			s = append(s, f.attr)
		}
	}
	if it.Sure != 0 && !it.Known {
		s = append(s, fmt.Sprintf("分かる分=%d", it.Sure))
	}
	if it.Cracks != 0 {
		s = append(s, fmt.Sprintf("ひび=%d", it.Cracks))
	}
	// (A staff or a pot with none left too: without it, it gets those of
	// a new one.)
	if it.Charges != 0 || it.Def.Category == CategoryStaff || it.Def.Category == CategoryPot {
		s = append(s, fmt.Sprintf("回数=%d", it.Charges))
	}
	if it.Count != 0 {
		s = append(s, fmt.Sprintf("数=%d", it.Count))
	}
	if it.Amount != 0 {
		s = append(s, fmt.Sprintf("金額=%d", it.Amount))
	}
	if it.Mimic != nil {
		s = append(s, "ミミック="+it.Mimic.ID)
	}
	switch {
	case it.Cursed && !it.CurseTold:
		s = append(s, "未判明")
	case !it.Cursed && it.CurseTold:
		s = append(s, "判明")
	}
	return append(s, marksText(it.marks())...)
}

// statesAttrs are the states s in a state file.
func statesAttrs(s States) []string {
	var a []string
	for _, f := range []struct {
		n    int
		name string
	}{{s.Confused, "混乱"}, {s.Slowed, "鈍足"}, {s.Hasted, "倍速"}, {s.Asleep, "睡眠"}, {s.Blind, "目つぶし"}, {s.Bound, "かなしばり"}, {s.Zowa, "同士討ち"}, {s.Whiff, "空振り"}, {s.Webbed, "糸"},
		{s.Unhurt, "無敵"}, {s.Rage, "怒り"}, {s.Unseen, "透明"}} {
		if f.n > 0 {
			a = append(a, fmt.Sprintf("%s=%d", f.name, f.n))
		}
	}
	if s.Sealed {
		a = append(a, "封印")
	}
	if s.Invisible {
		a = append(a, "透明")
	}
	if s.Revival {
		a = append(a, "復活")
	}
	return a
}

// stateAttr sets the state of the attribute a (k=v) on s; it says whether
// a is one.
func stateAttr(s *States, k, v string) (bool, error) {
	switch k {
	case "封印":
		s.Sealed = true
		return true, nil
	case "復活":
		s.Revival = true
		return true, nil
	case "透明":
		if v == "" {
			s.Invisible = true
			return true, nil
		}
	}
	turns := map[string]*int{"混乱": &s.Confused, "鈍足": &s.Slowed, "倍速": &s.Hasted, "睡眠": &s.Asleep,
		"目つぶし": &s.Blind, "かなしばり": &s.Bound, "同士討ち": &s.Zowa, "空振り": &s.Whiff, "糸": &s.Webbed,
		"無敵": &s.Unhurt, "怒り": &s.Rage, "透明": &s.Unseen}
	p, ok := turns[k]
	if !ok {
		return false, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return true, fmt.Errorf("%s=%q: turns expected", k, v)
	}
	*p = n
	return true, nil
}

// monsterAttrs are the attributes of m in a state file (not its place,
// kind and HP).
func (g *Game) monsterAttrs(m *Monster) []string {
	var a []string
	for _, f := range []struct {
		on   bool
		attr string
	}{{m.Dozing, "眠り"}, {m.Ally, "仲間"}, {m.Enraged, "怒り"}, {m.Fled, "逃げ"}, {m.Fused, "導火"}, {m.House, "ハウス"}} {
		if f.on {
			a = append(a, f.attr)
		}
	}
	for _, f := range []struct {
		n, kinds int
		attr     string
	}{{m.MaxHP, m.Def.HP, "最大HP"}, {m.Attack, m.Def.Attack, "攻撃"}, {m.Defense, m.Def.Defense, "防御"},
		{m.Level, 1, "レベル"}, {m.Gained, 0, "経験"}, {m.Over, 0, "超過"}, {m.Deep, 0, "深さ補正"},
		{m.swallowed, 0, "飲み込み"}, {m.risen, 0, "飲み込み攻撃"}, {m.poisoned, 0, "毒"}} {
		if f.n != f.kinds {
			a = append(a, fmt.Sprintf("%s=%d", f.attr, f.n))
		}
	}
	loot := []*Item{}
	if m.loot != nil {
		loot = append(loot, m.loot)
	}
	for _, f := range []struct {
		items []*Item
		attr  string
	}{{m.stolen, "盗品"}, {m.belly, "腹"}, {loot, "化けた物"}} {
		if len(f.items) > 0 {
			a = append(a, f.attr+"="+stateItemsText(f.items))
		}
	}
	if m.Speed != m.Def.Speed {
		a = append(a, "速さ="+speedNames[m.Speed])
	}
	if m.Keeper {
		a = append(a, "店主", fmt.Sprintf("家=%d,%d", m.home.X, m.home.Y), fmt.Sprintf("戸=%d,%d", m.door.X, m.door.Y))
		if m.Angry {
			a = append(a, "敵対")
		}
	}
	return append(append(a, statesAttrs(m.States)...), g.monsterMarks(m)...)
}

// monsterAttr sets the attribute a of a monster in a state file on m.
func (g *Game) monsterAttr(m *Monster, a string) error {
	k, v, valued := strings.Cut(a, "=")
	// (怒り alone is a monster enraged by its ability; 怒り=N the state of
	// the staff, of the states below.)
	if k == "怒り" && valued {
		_, err := stateAttr(&m.States, k, v)
		return err
	}
	point := func() (Point, error) {
		var p Point
		_, err := fmt.Sscanf(v, "%d,%d", &p.X, &p.Y)
		return p, err
	}
	// The numbers other than its kind's, each with the least it can be.
	numbers := map[string]struct {
		n     *int
		least int
	}{"攻撃": {&m.Attack, 0}, "防御": {&m.Defense, 0}, "レベル": {&m.Level, 1}, "経験": {&m.Gained, 0},
		"超過": {&m.Over, 0}, "深さ補正": {&m.Deep, 0},
		"飲み込み": {&m.swallowed, 0}, "飲み込み攻撃": {&m.risen, 0}, "毒": {&m.poisoned, 0}}
	if f, ok := numbers[k]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < f.least {
			return fmt.Errorf("%s=%q: %d or more expected", k, v, f.least)
		}
		*f.n = n
		return nil
	}
	var err error
	switch k {
	case "盗品":
		m.stolen, err = g.stateItems(v)
	case "腹":
		m.belly, err = g.stateItems(v)
	case "化けた物":
		var items []*Item
		if items, err = g.stateItems(v); err == nil {
			m.loot = items[0]
		}
	case "眠り":
		m.Dozing = true
	case "仲間":
		m.Ally = true
	case "怒り":
		m.Enraged = true
	case "逃げ":
		m.Fled = true
	case "導火":
		m.Fused = true
	case "ハウス":
		m.House = true
	case "店主":
		m.Keeper = true
	case "敵対":
		m.Angry = true
	case "家":
		m.home, err = point()
	case "戸":
		m.door, err = point()
	case "HP":
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 {
			return fmt.Errorf("HP=%q", v)
		}
		m.HP, m.MaxHP = n, max(m.MaxHP, n)
	case "最大HP":
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 {
			return fmt.Errorf("最大HP=%q", v)
		}
		m.HP, m.MaxHP = n, n
	case "速さ":
		found := false
		for s, name := range speedNames {
			if name == v {
				m.Speed, found = s, true
			}
		}
		if !found {
			return fmt.Errorf("速さ=%q", v)
		}
	default:
		ok, e := g.monsterMark(m, a)
		if !ok {
			ok, e = stateAttr(&m.States, k, v)
		}
		if !ok {
			return fmt.Errorf("unknown attribute %q", a)
		}
		err = e
	}
	if err != nil {
		return fmt.Errorf("%s: %w", a, err)
	}
	return nil
}

// playerStates are the states of the player in a state file (the line
// 状態).
func (g *Game) playerStates() []string {
	a := statesAttrs(g.States)
	for _, f := range []struct {
		n    int
		name string
	}{{g.AttackDown, "攻撃ダウン"}, {g.DefenseDown, "防御ダウン"}, {g.PowerUp, "パワーアップ"}} {
		if f.n > 0 {
			a = append(a, fmt.Sprintf("%s=%d", f.name, f.n))
		}
	}
	for _, f := range []struct {
		on   bool
		attr string
	}{{g.Prevent, "予防"}, {g.NoPickup, "手ぶら"}, {g.Seer, "千里眼"}, {g.Lit, "あかり"}, {g.Frozen, "停止"}, {g.Invincible, "不死身"}} {
		if f.on {
			a = append(a, f.attr)
		}
	}
	a = append(a, marksText(g.playerMarks())...)
	if g.heldBy != nil {
		a = append(a, g.heldMarks(g.Stuck, g.heldBy)...)
	} else if g.Stuck > 0 {
		a = append(a, fmt.Sprintf("捕まり=%d", g.Stuck))
	}
	if g.IncenseTurns > 0 {
		a = append(a, fmt.Sprintf("%s=%d", g.Incense, g.IncenseTurns))
	}
	return a
}

// playerState sets the state a (of the line 状態) on the player.
func (g *Game) playerState(a string) error {
	k, v, _ := strings.Cut(a, "=")
	turns := map[string]*int{"攻撃ダウン": &g.AttackDown, "防御ダウン": &g.DefenseDown, "パワーアップ": &g.PowerUp}
	flags := map[string]*bool{"予防": &g.Prevent, "手ぶら": &g.NoPickup, "千里眼": &g.Seer, "停止": &g.Frozen, "不死身": &g.Invincible}
	switch {
	case k == "あかり":
		g.light()
	case flags[k] != nil:
		*flags[k] = true
	case turns[k] != nil:
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return fmt.Errorf("%s=%q: turns expected", k, v)
		}
		*turns[k] = n
	case k == "捕まり":
		_, err := readMark(nil, []markCount{{k, &g.Stuck}}, a)
		return err
	case k == "捕まえ手":
		var err error
		g.heldBy, err = holderAt(v)
		return err
	case isIncense(Effect(k)):
		g.Incense = Effect(k)
		_, err := readMark(nil, []markCount{{k, &g.IncenseTurns}}, a)
		return err
	default:
		flags, counts := g.playerMarks()
		ok, err := readMark(flags, counts, a)
		if !ok {
			ok, err = stateAttr(&g.States, k, v)
		}
		if !ok {
			return fmt.Errorf("unknown state %q", a)
		}
		return err
	}
	return nil
}
