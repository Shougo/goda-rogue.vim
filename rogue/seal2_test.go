package rogue

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// withSealStrength returns a copy of d with the seal glyph on c born at
// the strength n (its seals copied, the others' left alone).
func withSealStrength(d *Dungeon, glyph string, c Category, n int) *Dungeon {
	cd := *d
	cd.Seals = nil
	for _, s := range d.Seals {
		if s.Glyph == glyph && (s.For == "" || s.For == c) {
			cs := *s
			cs.Strength = n
			s = &cs
		}
		cd.Seals = append(cd.Seals, s)
	}
	// (Its indexes, of its own seals.)
	cd.index()
	return &cd
}

// gearGame returns a game with the weapon or shield id equipped, every
// blow of the player hitting, and its innate seal at 100%.
func gearGame(t *testing.T, id string) (*Game, Room, *Item) {
	t.Helper()
	g, r := roomGame(t, 6, 5)
	g.Player = Point{r.X + 2, r.Y + 2}
	g.Facing = "right"
	it := carry(g, id, 0)
	it.Equipped = true
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.PlayerHitRate = 100 })
	g.Dungeon = withSealStrength(g.Dungeon, it.Def.Seal, it.Def.Category, 100)
	return g, r, it
}

// TestSealBlowState: a weapon of 睡眠 puts the monster it hits ahead to
// sleep.
func TestSealBlowState(t *testing.T) {
	g, _, _ := gearGame(t, "nemuriken")
	m := place(g, kind("nezumi4"), g.Player.Add(Point{1, 0}))
	m.HP, m.MaxHP = 9999, 9999
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if m.Asleep == 0 {
		t.Errorf("not asleep after a blow: %q", g.Message)
	}
}

// TestSealDouble: 連撃 strikes the one ahead a second time.
func TestSealDouble(t *testing.T) {
	g, _, _ := gearGame(t, "nitou")
	m := place(g, kind("nezumi4"), g.Player.Add(Point{1, 0}))
	m.HP, m.MaxHP, m.Asleep = 9999, 9999, 99
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g.Message, "連続攻撃！") || strings.Count(g.Message, m.Name+"に") != 2 {
		t.Errorf("one blow only: %q", g.Message)
	}
}

// TestSealDig: つるはし digs the rock ahead, not the edge of the floor;
// a dig lowers its upgrade by the chance of 掘る, and with no attack
// left it digs no more.
func TestSealDig(t *testing.T) {
	g, r, it := gearGame(t, "tsuruhashi")
	// (gearGame made it 100%: as the data says, born with it.)
	g.Dungeon = withSealStrength(g.Dungeon, "掘", CategoryWeapon, 5)
	g.Player, g.Facing = Point{r.X, r.Y}, "up"
	p := Point{r.X, r.Y - 1}
	if g.Level.At(p) != TileRock || p.Y <= 0 {
		t.Skipf("no rock to dig at %v", p)
	}
	if share := g.sealShare(SealDig); math.Abs(share-0.05) > 1e-9 {
		t.Errorf("wear %v, want 5%% born with it", share)
	}
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if g.Level.At(p) != TileCorridor {
		t.Errorf("tile %v not dug: %q", g.Level.At(p), g.Message)
	}
	// Worn down: of 1000 digs, about 50 lower it.
	it.Upgrade = 0
	for range 1000 {
		g.wearDigging(it)
	}
	if n := -it.Upgrade; n < 25 || n > 80 {
		t.Errorf("lowered %d times of 1000", n)
	}
	// A pillar breaks to any blow: it wears nothing.
	g.Level.set(p, TileRock)
	if g.Level.Hidden == nil {
		g.Level.Hidden = map[Point]*Hidden{}
	}
	g.Dungeon = withSealStrength(g.Dungeon, "掘", CategoryWeapon, 100)
	it.Upgrade = 0
	g.Level.Hidden[p] = &Hidden{Kind: HiddenPillar}
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if g.Level.At(p) == TileRock || it.Upgrade != 0 {
		t.Errorf("pillar: tile %v, upgrade %d: %q", g.Level.At(p), it.Upgrade, g.Message)
	}
	// No attack left: no dig.
	it.Upgrade = -100
	g.Level.set(p, TileRock)
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if g.Level.At(p) != TileRock || !strings.Contains(g.Message, "壁を掘れない") {
		t.Errorf("dug with attack %d: %q", it.Strength(), g.Message)
	}
}

// TestSealGrow: 成長 raises the weapon going down, up to +20.
func TestSealGrow(t *testing.T) {
	g, _, it := gearGame(t, "seichouken")
	g.grow()
	if it.Upgrade != 1 {
		t.Errorf("upgrade %d, want 1", it.Upgrade)
	}
	it.Upgrade = growCap
	g.grow()
	if it.Upgrade != growCap {
		t.Errorf("upgrade %d past %d", it.Upgrade, growCap)
	}
}

// TestSealWards: the wards of shields keep sleep and a curse off.
func TestSealWards(t *testing.T) {
	g, _, _ := gearGame(t, "nemurazu")
	g.afflict(MagicSleep)
	if g.Asleep > 0 {
		t.Error("asleep with 睡眠よけ")
	}
	g, _, _ = gearGame(t, "harai")
	other := carry(g, "katana", 0)
	if g.curse(other) || other.Cursed {
		t.Error("cursed with 呪いよけ")
	}
}

// TestSealFine: 絶好調 takes less damage with the HP full only.
func TestSealFine(t *testing.T) {
	g, _, _ := gearGame(t, "zekkouchou")
	g.Dungeon = withSealStrength(g.Dungeon, "絶", CategoryShield, 50)
	g.HP = g.MaxHP
	if n := g.weakened(10); n != 5 {
		t.Errorf("full HP: %d, want 5", n)
	}
	g.HP = g.MaxHP - 1
	if n := g.weakened(10); n != 10 {
		t.Errorf("not full: %d, want 10", n)
	}
}

// TestSealArmor: 重装 takes less damage and makes hungry faster, as a
// seal half as much; no less damage with the fullness at 0.
func TestSealArmor(t *testing.T) {
	g, _, shield := gearGame(t, "juusou")
	g.Dungeon = withSealStrength(g.Dungeon, "重", CategoryShield, 20)
	g.Fullness = 50
	if n := g.weakened(100); n != 80 {
		t.Errorf("worn: %d, want 80", n)
	}
	if h := g.sealHunger(); h != 1.5 {
		t.Errorf("hunger %v, want 1.5", h)
	}
	g.Fullness = 0
	if n := g.weakened(100); n != 100 {
		t.Errorf("starving: %d, want 100", n)
	}
	g.Fullness = 50
	wood := carry(g, "kitate", 0)
	if !g.merge(wood, shield, false) || !slices.Equal(wood.Seals, []string{"重"}) {
		t.Fatalf("seals %v, want 重", wood.Seals)
	}
	shield.Equipped, wood.Equipped = false, true
	if n := g.weakened(100); n != 90 {
		t.Errorf("as a seal: %d, want 90", n)
	}
	if h := g.sealHunger(); h != 1.25 {
		t.Errorf("hunger as a seal %v, want 1.25", h)
	}
}

// TestSealNoSeal: an ability of 印の強さ 0 is not passed on by a
// synthesis; 掘る is (Shougo 2026-12-07).
func TestSealNoSeal(t *testing.T) {
	g, _, _ := gearGame(t, "nemuriken")
	base, heavy := carry(g, "kitate", 0), carry(g, "juusou", 0)
	d := *g.Dungeon
	d.Seals = slices.Clone(d.Seals)
	for i, s := range d.Seals {
		if s.Glyph == "重" {
			cs := *s
			cs.AsSeal = 0
			d.Seals[i] = &cs
		}
	}
	d.index()
	g.Dungeon = &d
	// Shown in other brackets than one passed on.
	if l, p := g.sealsLabel(heavy), g.sealsLabel(&Item{Def: g.Dungeon.Item("tsuruhashi")}); l != "〔重〕" || p != "[掘]" {
		t.Errorf("labels %q, %q", l, p)
	}
	if !g.merge(base, heavy, false) {
		t.Fatal("not merged")
	}
	if len(base.Seals) != 0 {
		t.Errorf("seals %v, want none", base.Seals)
	}
	sword, pick := carry(g, "katana", 0), carry(g, "tsuruhashi", 0)
	if !g.merge(sword, pick, false) {
		t.Fatal("not merged")
	}
	if !slices.Equal(sword.Seals, []string{"掘"}) {
		t.Errorf("seals %v, want 掘", sword.Seals)
	}
}

// TestSealSlay: 竜殺し does more to a ドラゴン than to another.
func TestSealSlay(t *testing.T) {
	g, _, _ := gearGame(t, "ryuugoroshi")
	m := place(g, kind("ryu1"), g.Player.Add(Point{1, 0}))
	o := place(g, kind("nezumi1"), g.Player.Add(Point{0, 1}))
	if s := g.slayShare(m); s != 1 {
		t.Errorf("share on 竜 %v, want 1 (the test's 100%%)", s)
	}
	if s := g.slayShare(o); s != 0 {
		t.Errorf("share on 鼠 %v, want 0", s)
	}
}

// TestSealReach: 長槍 strikes the enemy two tiles ahead, not past one
// next to the player.
func TestSealReach(t *testing.T) {
	g, _, _ := gearGame(t, "nagayari")
	m := place(g, kind("nezumi4"), g.Player.Add(Point{2, 0}))
	m.HP, m.MaxHP, m.Asleep = 9999, 9999, 99
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if m.HP == 9999 {
		t.Errorf("not struck two tiles ahead: %q", g.Message)
	}
	g.Dungeon = withSealStrength(g.Dungeon, "槍", CategoryWeapon, 0)
	hp := m.HP
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if m.HP != hp {
		t.Error("struck two tiles ahead without the seal")
	}
}

// TestBreath: 若龍 breathes fire along its line, not next to the player,
// and 龍鱗 halves it.
func TestBreath(t *testing.T) {
	g, _, _ := gearGame(t, "ryuurin")
	g.Dungeon = withSealStrength(g.Dungeon, "鱗", CategoryShield, 50)
	m := place(g, kind("ryuu1"), g.Player.Add(Point{3, 0}))
	a, _ := m.ability(AbilityBreath)
	a.Values = []int{0, 100, 20}
	g.HP, g.MaxHP = 100, 100
	if !g.breathe(m, a) {
		t.Fatalf("no breath on its line: %q", g.Message)
	}
	if g.HP != 90 {
		t.Errorf("HP %d, want 90 (20 halved)", g.HP)
	}
	m.Pos = g.Player.Add(Point{1, 0})
	if g.breathe(m, a) {
		t.Error("a breath next to the player")
	}
	m.Pos = g.Player.Add(Point{3, 1})
	if g.breathe(m, a) {
		t.Error("a breath off its line")
	}
}

// TestSealNoSealing: 封印よけ keeps the mouth open, against the trap of
// 封印 too.
func TestSealNoSealing(t *testing.T) {
	g, _, _ := gearGame(t, "fuuinyoke")
	g.afflict(MagicSeal)
	if g.Sealed {
		t.Error("the mouth sealed with 封印よけ")
	}
	g, _, _ = gearGame(t, "katana")
	tr := &Trap{Def: g.Dungeon.Trap("fuuinwana"), Pos: g.Player}
	g.Traps = append(g.Traps, tr)
	g.spring(tr, true)
	if !g.Sealed {
		t.Errorf("the trap of 封印 did nothing: %q", g.Message)
	}
}

// TestAfflictMute: a monster of 状態 W 4 seals the mouth of the player,
// unless 封印よけ wards it off.
func TestAfflictMute(t *testing.T) {
	a := Ability{Name: AbilityAfflict, Values: []int{100, 0, afflictMute, 1}}
	g, _, _ := gearGame(t, "katana")
	m := place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	if !g.afflictBy(m, a) || !g.Sealed {
		t.Errorf("not sealed: %q", g.Message)
	}
	g, _, _ = gearGame(t, "fuuinyoke")
	m = place(g, kind("nezumi1"), g.Player.Add(Point{1, 0}))
	if g.afflictBy(m, a); g.Sealed {
		t.Error("sealed with 封印よけ")
	}
}

// TestPoisonBlow: a blow of 蛇 that hits poisons (the strength down), not
// with 毒よけ.
func TestPoisonBlow(t *testing.T) {
	for _, guard := range []bool{false, true} {
		id := "katana"
		if guard {
			id = "dokuyoke"
		}
		g, _, _ := gearGame(t, id)
		g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MonsterHitRate = 100 })
		m := place(g, kind("hebi4"), g.Player.Add(Point{1, 0}))
		g.HP, g.MaxHP, g.Strength = 999, 999, 8
		poisoned := false
		for range 40 {
			g.hitPlayer(m)
			if g.Strength < 8 {
				poisoned = true
				break
			}
		}
		if poisoned == guard {
			t.Errorf("guard %v: strength %d", guard, g.Strength)
		}
	}
}

// TestRelic: a relic is stronger than its kind, shows it in its name and
// costs more; a blue one has a slot more, a gold one seals in more slots,
// and room for more.
func TestRelic(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.Relic = 1 })
	var blue, gold *Item
	upgraded := 0
	for range 400 {
		it := g.newItemOf(g.rng, g.Dungeon.Item("katana"), g.Player)
		b := relicBonuses[it.Relic]
		if it.RelicBonus < b[0] || it.RelicBonus > b[1] {
			t.Errorf("relic %d of bonus %d", it.Relic, it.RelicBonus)
		}
		if it.Upgrade != 0 {
			// (A curse turns it below 0.)
			upgraded++
		}
		switch it.Relic {
		case RelicBlue:
			blue = it
		case RelicGold:
			gold = it
		}
	}
	// Four in five have an upgrade value (relicUpgrades), one in four of
	// the others.
	if upgraded < 280 || upgraded > 360 {
		t.Errorf("%d of 400 with an upgrade value", upgraded)
	}
	if blue == nil || gold == nil {
		t.Fatal("no relics")
	}
	if blue.Strength() != blue.Def.Strength+blue.RelicBonus+blue.Upgrade {
		t.Errorf("strength %d", blue.Strength())
	}
	if n := blue.slots() - blue.Def.Slots; n != 1 || len(blue.Seals) > 0 {
		t.Errorf("blue slots %d more, seals %v", n, blue.Seals)
	}
	// Its seals take no room from the slots of its kind: two or three are
	// empty more (Shougo 2026-12-06, one more from 2026-12-28).
	if free := gold.slots() - len(gold.Seals) - gold.Def.Slots; len(gold.Seals) == 0 || free < 2 || free > 3 {
		t.Errorf("gold slots %d (of the kind %d), seals %v", gold.slots(), gold.Def.Slots, gold.Seals)
	}
	// (The upgrade changes the price too.)
	blue.Cursed, blue.Blessed, blue.Upgrade = false, false, 0
	if price(blue) != 2*blue.Def.Price || !strings.Contains(g.Label(blue), "（青神器）") {
		t.Errorf("price %d, label %q", price(blue), g.Label(blue))
	}
}

// TestRelicHighlight: a relic on the floor has a background on the map
// and on the mini-map, blue or gold; another item none (Shougo
// 2026-12-09).
func TestRelicHighlight(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Player = Point{r.X, r.Y}
	plain := item(g, "katana", Point{r.X + 1, r.Y})
	blue := item(g, "katana", Point{r.X + 2, r.Y})
	gold := item(g, "katana", Point{r.X + 3, r.Y})
	plain.Relic, blue.Relic, gold.Relic = 0, RelicBlue, RelicGold
	g.look()
	for _, c := range []struct {
		it   *Item
		want string
	}{{plain, ""}, {blue, hlRelicBlue}, {gold, hlRelicGold}} {
		if glyph, hl := g.glyph(c.it.Pos); glyph != c.it.Glyph || hl != c.want {
			t.Errorf("relic %d: %s %q", c.it.Relic, glyph, hl)
		}
		if _, hl := g.miniGlyph(c.it.Pos); hl != c.want {
			t.Errorf("relic %d on the mini-map: %q", c.it.Relic, hl)
		}
	}
}

// TestNewPots: the pots of 2026-11-28 change what is put in.
func TestNewPots(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	put := func(potID string, it *Item) {
		t.Helper()
		pot := carry(g, potID, 0)
		pot.Charges = 3
		g.putIn(pot, it)
	}
	a := carry(g, "katana", 0)
	a.Cursed, a.Blessed = false, false
	put("shukufukutsubo", a)
	if !a.Blessed {
		t.Error("not blessed")
	}
	b := carry(g, "katana", 0)
	b.Cursed, b.Blessed = false, false
	put("noroitsubo", b)
	if !b.Cursed {
		t.Error("not cursed")
	}
	put("kaijutsubo", b)
	if b.Cursed {
		t.Error("still cursed")
	}
	slots := b.slots()
	put("innotsubo", b)
	if b.slots() != slots+1 {
		t.Errorf("slots %d, want %d", b.slots(), slots+1)
	}
	br := carry(g, "kehai", 0)
	br.Cracks = 2
	put("shuuritsubo", br)
	if br.Cracks != 0 {
		t.Errorf("cracks %d", br.Cracks)
	}
}

// TestSleepPot: a pot of 眠り broken puts the monsters of its room to
// sleep, not the player; a pot of 煙 blinds them, not the player.
func TestSleepPot(t *testing.T) {
	g, _ := roomGame(t, 8, 5)
	m := place(g, kind("nezumi1"), g.Player.Add(Point{3, 0}))
	pot := carry(g, "nemuritsubo", 0)
	g.smash(pot, g.Player.Add(Point{1, 0}))
	if m.Asleep == 0 || g.Asleep > 0 {
		t.Errorf("monster asleep %d, player %d: %q", m.Asleep, g.Asleep, g.Message)
	}
	m.Asleep = 0
	g.smash(carry(g, "kemuritsubo", 0), g.Player.Add(Point{1, 0}))
	if m.Blind == 0 || g.Blind > 0 {
		t.Errorf("monster blind %d, player %d: %q", m.Blind, g.Blind, g.Message)
	}
}

// TestAntidote: drunk, the strength comes back; thrown, a monster of
// poison falls at once.
func TestAntidote(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	g.Strength = g.MaxStrength - 3
	it := carry(g, "gedoku", 0)
	it.Cursed = false
	g.useItem(it)
	if g.Strength != g.MaxStrength {
		t.Errorf("strength %d of %d", g.Strength, g.MaxStrength)
	}
	m := place(g, kind("hebi4"), g.Player.Add(Point{1, 0}))
	a := carry(g, "gedoku", 0)
	a.Cursed = false
	g.hitBy(a, m)
	if m.HP > 0 || slices.Contains(g.Monsters, m) {
		t.Errorf("snake alive: %q", g.Message)
	}
}

// TestRefreshForget: 元気草 cures the bad states; 物忘れ草 makes a kind
// known unknown again.
func TestRefreshForget(t *testing.T) {
	g, _ := roomGame(t, 6, 5)
	g.Confused, g.Slowed = 5, 5
	it := carry(g, "genki", 0)
	it.Cursed = false
	g.useItem(it)
	if g.Confused > 0 || g.Slowed > 0 {
		t.Errorf("confused %d, slowed %d", g.Confused, g.Slowed)
	}
	known := 0
	for id := range g.identified {
		if g.fakeNames[id] != "" {
			known++
		}
	}
	if known == 0 {
		g.identified["dokusou"] = true
		known = 1
	}
	f := carry(g, "monowasure", 0)
	f.Cursed = false
	g.useItem(f)
	after := 0
	for id := range g.identified {
		if g.fakeNames[id] != "" {
			after++
		}
	}
	// (Using 物忘れ草 identifies it, then forgets another.)
	if after > known {
		t.Errorf("known %d, after %d: %q", known, after, g.Message)
	}
}

// TestNewStaffs: the staffs of 2026-11-28.
func TestNewStaffs(t *testing.T) {
	g, r := roomGame(t, 9, 5)
	g.Player, g.Facing = Point{r.X, r.Y + 2}, "right"
	m := place(g, kind("nezumi4"), Point{r.X + 5, r.Y + 2})
	m.HP, m.MaxHP = 200, 200
	g.magicOn(m, MagicPull, Directions[g.Facing], nil)
	if m.Pos != g.Player.Add(Point{1, 0}) {
		t.Errorf("pulled to %v", m.Pos)
	}
	g.HP, g.MaxHP = 10, 100
	g.magicOn(m, MagicDrain, Directions[g.Facing], nil)
	if m.HP != 150 || g.HP != 10+drainHP {
		t.Errorf("drain: monster %d, player %d", m.HP, g.HP)
	}
	g.magicOn(m, MagicRage, Directions[g.Facing], nil)
	if m.Rage != rageTurns {
		t.Errorf("rage %d", m.Rage)
	}
	// 飛びつき: up to the monster.
	m.Pos = Point{r.X + 6, r.Y + 2}
	g.leapTo()
	if want := (Point{r.X + 5, r.Y + 2}); g.Player != want {
		t.Errorf("leapt to %v", g.Player)
	}
	// 壁作り, and a blow breaks it.
	g.Monsters = nil
	g.Facing = "left"
	ahead := g.Player.Add(Point{-1, 0})
	g.makeWall()
	if g.Level.At(ahead) != TileRock {
		t.Fatalf("no wall: %q", g.Message)
	}
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if g.Level.At(ahead) == TileRock {
		t.Errorf("the wall stands: %q", g.Message)
	}
	g.Stairs = Point{r.X + 1, r.Y}
	g.guide()
	if !g.IsSeen(g.Stairs) {
		t.Error("stairs unseen")
	}
}

// TestBotReach: with 長槍, the bot strikes an enemy coming two tiles away
// on a line, rather than waiting for it.
func TestBotReach(t *testing.T) {
	g, _, _ := gearGame(t, "nagayari")
	place(g, kind("nezumi1"), g.Player.Add(Point{0, 2}))
	b := NewBot(BotCareful, 1)
	if action, args := b.await(g); action != "turn" || len(args) != 1 || args[0] != "down" {
		t.Fatalf("%s %v, want turn down", action, args)
	}
	g.Facing = "down"
	if action, _ := b.await(g); action != "attack" {
		t.Errorf("%s, want attack", action)
	}
}

// TestWallOnWater: a staff of 壁作り makes a wall on water too, and the
// wall broken leaves a floor there: a way to an island.
func TestWallOnWater(t *testing.T) {
	g, r := roomGame(t, 6, 3)
	g.Monsters = nil
	g.Player = Point{r.X + 1, r.Y + 1}
	ahead := Point{r.X + 2, r.Y + 1}
	g.Level.set(ahead, TileWater)
	g.Facing = "right"
	g.makeWall()
	if g.Level.At(ahead) != TileRock {
		t.Fatalf("no wall: %q", g.Message)
	}
	if err := g.Do("attack", nil); err != nil {
		t.Fatal(err)
	}
	if g.Level.At(ahead) != TileRoom {
		t.Errorf("left %v", g.Level.At(ahead))
	}
}
