package rogue

import (
	"slices"
	"strings"
	"testing"
)

// abilityKind returns a kind of nezumi1 with the abilities spec instead of
// its own.
func abilityKind(t *testing.T, spec string) *MonsterDef {
	t.Helper()
	as, err := parseAbilities(spec)
	if err != nil {
		t.Fatal(err)
	}
	def := *kind("nezumi1")
	def.Abilities = as
	return &def
}

// allyAndFoe returns a game with an ally of the abilities spec and an
// enemy of the kind foe (nezumi1 if nil) on its line, dist tiles away,
// both too hard to fall.
func allyAndFoe(t *testing.T, spec string, foe *MonsterDef, dist int) (*Game, *Monster, *Monster) {
	t.Helper()
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, spec), Point{r.X + 1, r.Y + 2})
	a.Ally = true
	a.HP, a.MaxHP = 9999, 9999
	if foe == nil {
		foe = kind("nezumi1")
	}
	e := place(g, foe, Point{r.X + 1 + dist, r.Y + 2})
	e.HP, e.MaxHP = 9999, 9999
	return g, a, e
}

// TestAllyAbilities: an ally turns its abilities on an awake enemy from
// afar (Shougo 2026-12-21), each as an enemy turns it on the player.
func TestAllyAbilities(t *testing.T) {
	for _, c := range []struct {
		spec string
		dist int
		ok   func(g *Game, a, e *Monster) bool
	}{
		{"射撃:10:100:kiya:0", 4, func(g *Game, a, e *Monster) bool { return e.HP < 9999 }},
		{"炎:0:100:20", 4, func(g *Game, a, e *Monster) bool { return e.HP < 9999 }},
		{"冷気:0:100:5", 4, func(g *Game, a, e *Monster) bool { return e.HP < 9999 && e.Slowed > 0 }},
		{"毒息:0:100:5:3", 4, func(g *Game, a, e *Monster) bool { return e.HP < 9999 && e.Attack < e.Def.Attack }},
		{"突進:5:10", 4, func(g *Game, a, e *Monster) bool { return e.HP < 9999 }},
		{"引き寄せ:5:100:0", 4, func(g *Game, a, e *Monster) bool { return chebyshev(a.Pos, e.Pos) == 1 }},
		{"長柄", 2, func(g *Game, a, e *Monster) bool { return e.HP < 9999 }},
		{"瞬間移動:100", 4, func(g *Game, a, e *Monster) bool { return chebyshev(a.Pos, e.Pos) == 1 }},
		{"魔法:10:100:混乱", 4, func(g *Game, a, e *Monster) bool { return e.Confused > 0 }},
		{"状態:100:1:1:10", 4, func(g *Game, a, e *Monster) bool { return e.Asleep > 0 }},
	} {
		g, a, e := allyAndFoe(t, c.spec, nil, c.dist)
		a.Order = OrderWait
		if c.spec == "瞬間移動:100" {
			a.Order = OrderFollow
		}
		for range 20 {
			if c.ok(g, a, e) || !slices.Contains(g.Monsters, e) {
				break
			}
			g.act(a)
		}
		if !c.ok(g, a, e) {
			t.Errorf("%s: the ally at %v did nothing to the enemy at %v (HP %d)", c.spec, a.Pos, e.Pos, e.HP)
		}
	}

	// 桂馬: a knight's move away.
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, "桂馬:7"), Point{r.X + 1, r.Y + 1})
	a.Ally, a.Order = true, OrderWait
	e := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 2})
	e.HP, e.MaxHP = 9999, 9999
	g.act(a)
	if e.HP != 9999-7 {
		t.Errorf("桂馬: enemy HP %d, want %d", e.HP, 9999-7)
	}
}

// TestAllyAbilitiesSpare: an ally does not turn an ability on a sleeping
// enemy, through a friend in the way, or where it would do nothing (a
// bolt that would help the enemy, an arrow on one that burns it).
func TestAllyAbilitiesSpare(t *testing.T) {
	// Asleep.
	g, a, e := allyAndFoe(t, "射撃:10:100:kiya:0", nil, 4)
	a.Order = OrderWait
	e.Dozing = true
	for range 10 {
		g.act(a)
	}
	if e.HP != 9999 || !e.Dozing {
		t.Errorf("the ally shot a sleeping enemy: HP %d", e.HP)
	}

	// The player in the way.
	g, a, e = allyAndFoe(t, "射撃:10:100:kiya:1", nil, 4)
	a.Order = OrderWait
	g.Player = a.Pos.Add(Point{2, 0})
	hp := g.HP
	for range 10 {
		g.act(a)
	}
	if g.HP != hp || e.HP != 9999 {
		t.Errorf("the ally shot through the player: player HP %d -> %d, enemy %d", hp, g.HP, e.HP)
	}

	// The player behind the enemy, on the line of a piercing arrow.
	g, a, e = allyAndFoe(t, "射撃:10:100:kiya:1", nil, 3)
	a.Order = OrderWait
	g.Player = e.Pos.Add(Point{2, 0})
	for range 10 {
		g.act(a)
	}
	if g.HP != hp {
		t.Errorf("a piercing arrow of the ally hit the player behind the enemy")
	}

	// Only bolts that help: none waved.
	g, a, e = allyAndFoe(t, "魔法:10:100:倍速,回復", nil, 4)
	a.Order = OrderWait
	for range 10 {
		g.act(a)
	}
	if e.Speed != e.Def.Speed {
		t.Errorf("the ally hastened the enemy: %v", e.Speed)
	}

	// Fire burns arrows.
	burn := *kind("nezumi1")
	burn.Abilities = append(slices.Clone(burn.Abilities), Ability{Name: AbilityBurn})
	g, a, e = allyAndFoe(t, "射撃:10:100:kiya:0", &burn, 4)
	a.Order = OrderWait
	n := len(g.Log)
	for range 10 {
		g.act(a)
	}
	if len(g.Log) != n || e.HP != 9999 {
		t.Errorf("the ally shot at an enemy that burns arrows: %q", g.Log[n:])
	}
}

// TestAllyNextTo: next to an enemy, an ally warps it away or brings its
// state instead of a blow, and its poison lowers the attack of the enemy
// it hits; one that heals heals the player.
func TestAllyNextTo(t *testing.T) {
	g, a, e := allyAndFoe(t, "ワープ:100:0", nil, 1)
	g.act(a)
	if chebyshev(a.Pos, e.Pos) <= 1 && e.HP == 9999 {
		t.Errorf("the ally did not warp the enemy away (at %v)", e.Pos)
	}

	g, a, e = allyAndFoe(t, "状態:100:0:2:10", nil, 1)
	g.act(a)
	if e.Confused != 10 {
		t.Errorf("the ally did not confuse the enemy next to it: %d", e.Confused)
	}

	g, a, e = allyAndFoe(t, "毒:100:2", kind("oni2"), 1)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.AllyHitRate = 100 })
	g.act(a)
	if e.Attack != e.Def.Attack-2 {
		t.Errorf("poisoned enemy attack %d, want %d", e.Attack, e.Def.Attack-2)
	}

	g, a, e = allyAndFoe(t, "レベル:100:1", kind("oni2"), 1)
	g.act(a)
	if e.Def.ID != "oni1" {
		t.Errorf("the ally drained the enemy to %s, want oni1", e.Def.ID)
	}

	g, a, _ = allyAndFoe(t, "回復:100:10", nil, 4)
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return !m.Ally })
	g.HP = g.MaxHP - 20
	g.act(a)
	if g.HP != g.MaxHP-10 {
		t.Errorf("player HP %d, want %d", g.HP, g.MaxHP-10)
	}
}

// TestAllyHelpBolts: an ally waves the bolts that help (倍速, 回復) not at
// an enemy but now and then at a friend in its room (Shougo 2026-12-21):
// faster in a fight, healed when hurt.
func TestAllyHelpBolts(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, "魔法:10:100:倍速"), Point{r.X + 3, r.Y})
	a.Ally, a.Order = true, OrderWait
	e := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 3})
	e.HP, e.MaxHP = 9999, 9999
	for range 100 {
		if g.Hasted > 0 {
			break
		}
		g.act(a)
	}
	if g.Hasted == 0 || e.Speed != e.Def.Speed {
		t.Errorf("player hasted %d, enemy speed %v: want the player hasted only", g.Hasted, e.Speed)
	}

	// No fight: no haste; hurt: healed.
	g, r = roomGame(t, 8, 4)
	a = place(g, abilityKind(t, "魔法:10:100:倍速,回復"), Point{r.X + 3, r.Y})
	a.Ally, a.Order = true, OrderWait
	other := place(g, kind("nezumi1"), Point{r.X + 3, r.Y + 3})
	other.Ally, other.Order = true, OrderWait
	other.MaxHP = 9999
	for range 100 {
		g.act(a)
	}
	if g.Hasted > 0 || other.Speed != other.Def.Speed {
		t.Errorf("hasted out of a fight: player %d, ally %v", g.Hasted, other.Speed)
	}
	if other.HP == other.Def.HP {
		t.Errorf("the hurt ally was never healed")
	}
}

// TestAllyUnhurtPerFloor: an ally makes a friend unhurt in a fight, but
// only unhurtsPerFloor times a floor.
func TestAllyUnhurtPerFloor(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, "魔法:10:100:無敵"), Point{r.X + 3, r.Y})
	a.Ally, a.Order = true, OrderWait
	e := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 3})
	e.HP, e.MaxHP = 9999, 9999
	times := 0
	for range 300 {
		before := g.Unhurt
		g.act(a)
		if g.Unhurt > before {
			times++
		}
		g.Unhurt = 0
	}
	if times != unhurtsPerFloor {
		t.Errorf("unhurt %d times on a floor, want %d", times, unhurtsPerFloor)
	}
}

// TestAllyLevelUpBolt: an ally waves レベル+1 at a friend in its room, who
// gains a third of the EXP to its next level, once a floor.
func TestAllyLevelUpBolt(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, "魔法:10:100:レベル+1"), Point{r.X + 3, r.Y})
	a.Ally, a.Order = true, OrderWait
	want := g.prayerEXP(levelUpShare)
	for range 300 {
		g.act(a)
	}
	if g.EXP != want {
		t.Errorf("player EXP %d, want %d (once)", g.EXP, want)
	}
	g.Depth++
	for range 300 {
		g.act(a)
	}
	if g.EXP <= want {
		t.Errorf("no レベル+1 on the next floor: EXP %d", g.EXP)
	}

	// Another ally, the player off its lines.
	g, r = roomGame(t, 8, 4)
	a = place(g, abilityKind(t, "魔法:10:100:レベル+1"), Point{r.X + 3, r.Y + 2})
	a.Ally, a.Order = true, OrderWait
	other := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 2})
	other.Ally, other.Order = true, OrderWait
	for range 300 {
		g.act(a)
	}
	growth := g.Dungeon.Growth[other.Def.Growth]
	if w := growth[0].EXP * levelUpShare / 100; other.Gained != max(w, 1) || g.EXP != 0 {
		t.Errorf("ally gained %d (want %d), player %d", other.Gained, max(w, 1), g.EXP)
	}
}

// TestAllyInvisibleBolt: an ally waves 透明 at another ally in a fight,
// not in a shop.
func TestAllyInvisibleBolt(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, "魔法:10:100:透明"), Point{r.X + 3, r.Y + 2})
	a.Ally, a.Order = true, OrderWait
	other := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 2})
	other.Ally, other.Order = true, OrderWait
	for range 100 {
		g.act(a)
	}
	if other.Invisible {
		t.Error("made unseen out of a fight")
	}
	e := place(g, kind("nezumi1"), Point{r.X + 7, r.Y + 3})
	e.HP, e.MaxHP = 9999, 9999
	g.Shop = &Shop{Area: Room{X: other.Pos.X, Y: other.Pos.Y, W: 1, H: 1}}
	for range 100 {
		g.act(a)
	}
	if other.Invisible {
		t.Error("made unseen in a shop")
	}
	g.Shop = nil
	for range 100 {
		g.act(a)
	}
	if !other.Invisible || e.Invisible {
		t.Errorf("in a fight: ally unseen %v, enemy unseen %v", other.Invisible, e.Invisible)
	}
}

// TestEnemySparesUnseenAlly: an enemy does not attack an ally made unseen
// (透明) next to it.
func TestEnemySparesUnseenAlly(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 2})
	a.Ally, a.Order, a.Invisible = true, OrderWait, true
	a.HP, a.MaxHP = 9999, 9999
	e := place(g, kind("nezumi1"), Point{r.X + 6, r.Y + 2})
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MonsterHitRate = 100 })
	if g.attackNext(e) || a.HP != 9999 {
		t.Errorf("the enemy attacked the unseen ally: HP %d", a.HP)
	}
	a.Invisible = false
	if !g.attackNext(e) {
		t.Error("the enemy did not attack the ally it sees")
	}
}

// TestPlayerUnseen: an ally makes the player unseen (透明) in a fight; the
// enemies then do not attack it, fight the allies they see instead, and a
// shopkeeper does not talk with it.
func TestPlayerUnseen(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, abilityKind(t, "魔法:10:100:透明"), Point{r.X + 3, r.Y})
	a.Ally, a.Order = true, OrderWait
	a.HP, a.MaxHP = 9999, 9999
	e := place(g, kind("nezumi1"), Point{r.X + 7, r.Y + 3})
	e.HP, e.MaxHP = 9999, 9999
	for range 100 {
		if g.Unseen > 0 {
			break
		}
		g.act(a)
	}
	if g.Unseen != unseenTurns {
		t.Fatalf("player unseen %d, want %d", g.Unseen, unseenTurns)
	}

	// Next to the player and the ally: it hits the ally only.
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.MonsterHitRate = 100 })
	e.Pos = Point{r.X + 1, r.Y}
	a.Pos = Point{r.X + 2, r.Y}
	hp := g.HP
	for range 5 {
		g.act(e)
	}
	if g.HP != hp || a.HP == 9999 {
		t.Errorf("unseen: player HP %d -> %d, ally %d: want the ally hit only", hp, g.HP, a.HP)
	}
	// Seen again, it hits the player.
	g.Unseen = 0
	g.Monsters = slices.DeleteFunc(g.Monsters, func(m *Monster) bool { return m == a })
	g.act(e)
	if g.HP == hp {
		t.Error("seen, the enemy did not hit the player")
	}

	// A shopkeeper does not talk with an unseen player.
	g.Unseen = 5
	g.talkTo(e)
	if g.Prompt != nil || !strings.Contains(g.Message, "店主と話せない") {
		t.Errorf("talked unseen: %q", g.Message)
	}
}

// TestUnseenStateAttr: a state file keeps the player's turns unseen
// (透明=N) apart from a monster's lasting 透明.
func TestUnseenStateAttr(t *testing.T) {
	var s States
	s.Unseen, s.Invisible = 7, true
	var back States
	for _, a := range statesAttrs(s) {
		k, v, _ := strings.Cut(a, "=")
		if ok, err := stateAttr(&back, k, v); !ok || err != nil {
			t.Fatalf("%s: %v %v", a, ok, err)
		}
	}
	if back != s {
		t.Errorf("read back %+v, want %+v", back, s)
	}
}

// TestAllyRage: an ally made angry (the staff of 怒り) hits an enemy
// harder.
func TestAllyRage(t *testing.T) {
	g, a, e := allyAndFoe(t, "-", kind("oni2"), 1)
	g.Dungeon = withRules(g.Dungeon, func(r *Rules) { r.AllyHitRate = 100 })
	a.Attack = 20
	total := func() int {
		sum := 0
		for range 200 {
			e.HP = 9999
			g.hitMonster(a, e)
			sum += 9999 - e.HP
		}
		return sum
	}
	calm := total()
	a.Rage = 1000
	if angry := total(); angry*100 < calm*130 {
		t.Errorf("angry damage %d vs calm %d: want about %d%%", angry, calm, rageRate)
	}
}

// TestAllyHappyGrass: しあわせ草 thrown at an ally raises its level, not
// its rank; at an enemy, its rank.
func TestAllyHappyGrass(t *testing.T) {
	g, r := roomGame(t, 8, 4)
	a := place(g, kind("oni1"), Point{r.X + 3, r.Y})
	a.Ally = true
	hp := a.MaxHP
	g.magicOn(a, MagicLevelUp, Point{1, 0}, nil)
	if a.Def.ID != "oni1" || a.Level != 2 || a.MaxHP <= hp {
		t.Errorf("ally %s level %d max HP %d: want oni1 at level 2", a.Def.ID, a.Level, a.MaxHP)
	}
	e := place(g, kind("oni1"), Point{r.X + 5, r.Y})
	g.magicOn(e, MagicLevelUp, Point{1, 0}, nil)
	if e.Def.ID != "oni2" {
		t.Errorf("enemy %s, want oni2", e.Def.ID)
	}
}
