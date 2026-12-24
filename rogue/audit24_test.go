package rogue

import (
	"slices"
	"strings"
	"testing"
)

// What the audit of the whole code of 2026-12-24 found.

// TestDashConfusedInSnare: a dash of a confused player does not take it out
// of a snare.
func TestDashConfusedInSnare(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X + 2, r.Y + 1}
	g.Stuck, g.Confused = 5, 5
	from := g.Player
	if err := g.Do("dash", []string{"right"}); err != nil {
		t.Fatal(err)
	}
	if g.Player != from {
		t.Errorf("out of the snare: %q", g.Message)
	}
}

// TestSnareStaysBehind: warped or pulled out of a snare, the player is free;
// moved next to what holds it, it is not.
func TestSnareStaysBehind(t *testing.T) {
	g, r := trapGame(t)
	g.Stuck = 5
	g.shove(Point{r.X + 3, r.Y})
	if g.Stuck != 0 {
		t.Error("in the snare after a shove")
	}
	g.Stuck = 5
	g.warp()
	if g.Stuck != 0 {
		t.Error("in the snare after a warp")
	}
	g.Player = Point{r.X, r.Y}
	m := place(g, kind("nezumi1"), Point{r.X + 1, r.Y + 1})
	g.Stuck, g.heldBy = 5, m
	g.shove(Point{r.X + 1, r.Y})
	if g.Stuck != 5 {
		t.Error("let go of, next to what holds it")
	}
	g.shove(Point{r.X + 4, r.Y})
	if g.Stuck != 0 || g.heldBy != nil {
		t.Error("held from afar")
	}
	// Onto another snare: caught by it.
	trap(g, "torabasami", Point{r.X + 2, r.Y})
	g.Stuck = 1
	g.shove(Point{r.X + 2, r.Y})
	if g.Stuck <= 1 {
		t.Errorf("not caught: %d, %q", g.Stuck, g.Message)
	}
}

// TestSwapAllyOffLand: the player on the water does not change places with an
// ally that cannot stand there.
func TestSwapAllyOffLand(t *testing.T) {
	g, r := waterGame(t)
	wear(g, "mizugumo")
	water, land := Point{r.X + 3, r.Y + 1}, Point{r.X + 4, r.Y + 1}
	g.Player = water
	a := place(g, kind("nezumi1"), land)
	a.Ally = true
	if g.step(Directions["right"], false) || g.Player != water || a.Pos != land {
		t.Errorf("the ally at %v, the player at %v", a.Pos, g.Player)
	}
	g.Player = Point{r.X + 5, r.Y + 1}
	if !g.step(Directions["left"], false) || a.Pos != (Point{r.X + 5, r.Y + 1}) {
		t.Error("no change of places on land")
	}
}

// TestPulledIntoWater: a monster pulled onto the water that does not swim is
// washed away, as one blown there.
func TestPulledIntoWater(t *testing.T) {
	g, r := waterGame(t)
	m := place(g, kind("nezumi1"), Point{r.X + 5, r.Y + 1})
	g.magicOn(m, MagicPull, Directions["right"], nil)
	if g.Level.At(m.Pos) == TileWater {
		t.Errorf("in the water: %q", g.Message)
	}
}

// TestPulledIntoPit: pulled over a pit to the next floor, the player is not
// hit by the one that pulled, left behind.
func TestPulledIntoPit(t *testing.T) {
	for i := range 300 {
		g, r := trapGame(t)
		g.Seed = "pit" + itoa(i)
		g.HP, g.MaxHP = 5000, 5000
		g.Player = Point{r.X + 3, r.Y}
		m := place(g, kind("nezumi1"), Point{r.X, r.Y})
		m.Attack = 1000
		trap(g, "otoshiana", Point{r.X + 1, r.Y})
		if !g.pull(m, Ability{Values: []int{9, 100, 1}}) || g.Depth != 2 {
			t.Fatalf("not pulled: %dF %q", g.Depth, g.Message)
		}
		if g.HP < 4900 {
			t.Fatalf("hit from the floor above: %d HP, %q", g.HP, g.Message)
		}
	}
}

// TestSealedDoesNotExplode: sealed once about to explode, it does not.
func TestSealedDoesNotExplode(t *testing.T) {
	g, r := roomGame(t, 8, 3)
	g.HP, g.MaxHP = 100, 100
	m := place(g, kind("bakudan1"), Point{r.X + 1, r.Y})
	g.hurt(m, m.HP-1)
	g.magicOn(m, MagicSeal, Point{}, nil)
	g.act(m)
	if !slices.Contains(g.Monsters, m) || g.HP < 50 {
		t.Errorf("exploded: HP %d, %q", g.HP, g.Message)
	}
}

// TestWardsOfTrapAndRot: the bracelet of 睡眠よけ keeps from the trap of
// sleep, and that of 混乱よけ from what a rotten onigiri brings.
func TestWardsOfTrapAndRot(t *testing.T) {
	g, r := trapGame(t)
	wear(g, "suiminyoke")
	turn := g.Turn
	g.stepOn(trap(g, "suimin", Point{r.X, r.Y}))
	if g.Turn != turn || !strings.Contains(g.Message, "睡眠よけの腕輪") {
		t.Errorf("asleep %d turns: %q", g.Turn-turn, g.Message)
	}
	g, _ = trapGame(t)
	wear(g, "konranyoke")
	for range 30 {
		g.eatRotten(1)
		if g.Confused > 0 {
			t.Fatalf("confused: %q", g.Message)
		}
	}
}

// TestGrilledStaysForSale: an onigiri of a shop not paid for, grilled by a
// blast, is owed still.
func TestGrilledStaysForSale(t *testing.T) {
	g := shopGame(t, "yorozu")
	it := carry(g, "onigiri", 0)
	it.ForSale = true
	g.grillCarried()
	if !it.ForSale || g.debt() == 0 {
		t.Errorf("%s free", g.Name(it))
	}
}

// TestSwappedSanctuarySticks: a scroll of 聖域 put down in exchange for what
// lies there sticks, as one put down.
func TestSwappedSanctuarySticks(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	item(g, "yakusou", g.Player)
	it := carry(g, "seiiki", 0)
	if !g.swap(it) || !it.Stuck {
		t.Errorf("stuck %v, %q", it.Stuck, g.Message)
	}
}

// TestBlessedBlankStays: a blessed scroll of 白紙 written and read stays, as
// the scroll written, not blessed any more.
func TestBlessedBlankStays(t *testing.T) {
	g, _ := roomGame(t, 6, 3)
	it := carry(g, "hakushi", 0)
	it.Blessed = true
	g.askBlank(it)
	name := ""
	for _, d := range g.Dungeon.Items {
		if d.Effect == EffectLight {
			name = d.Name
		}
	}
	if err := g.Do("name", []string{name}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(g.Inventory, it) || it.Def.Name != name || it.Blessed {
		t.Errorf("carried %v: %q", g.Inventory, g.Message)
	}
	if g.askBlank(carry(g, "hakushi", 0)); g.Prompt == nil {
		t.Fatal("no prompt")
	}
	if err := g.Do("name", []string{name}); err != nil {
		t.Fatal(err)
	}
	if n := len(g.Inventory); n != 1 {
		t.Errorf("%d carried after one not blessed", n)
	}
}

// TestBlastBraceletSpares: the bracelet of 爆発 does not halve the HP of who takes
// no damage, and what a 混ぜ虫 merged falls when it is blown away.
func TestBlastBraceletSpares(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X + 1, r.Y + 1}
	b := wear(g, "bakuhatsu")
	def := *b.Def
	def.Strength = 100
	b.Def = &def
	m := place(g, kind("gou1"), Point{r.X + 2, r.Y + 1})
	fed := &Item{Def: g.Dungeon.Item("katana"), Glyph: "剣"}
	m.belly = []*Item{fed}
	g.Unhurt = 5
	if !g.blast() || g.HP != 100 {
		t.Errorf("HP %d with 無敵", g.HP)
	}
	// (What falls near is not burned by the blast that made it fall.)
	if !slices.Contains(g.Items, fed) {
		t.Errorf("what it merged is gone: %q", g.Message)
	}
}

// TestUnhurtLosesNoHP: 無敵 keeps the HP from the bolts that drain and
// halve it.
func TestUnhurtLosesNoHP(t *testing.T) {
	for _, e := range []MagicEffect{MagicDrain, MagicHalf, MagicQuarter} {
		g, r := trapGame(t)
		g.HP = 50
		m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y})
		m.HP, m.MaxHP, m.Unhurt = 20, 40, 5
		g.magicOn(m, e, Directions["right"], nil)
		if m.HP != 20 || g.HP != 50 {
			t.Errorf("%s: monster %d of 20, player %d of 50", e, m.HP, g.HP)
		}
		g.Unhurt = 5
		g.magicOnPlayer(e, Directions["left"], m)
		if m.HP != 20 || g.HP != 50 {
			t.Errorf("%s on the player: monster %d of 20, player %d of 50", e, m.HP, g.HP)
		}
	}
}

// TestMineLeavesHP: a mine leaves 1 HP at least, under 攻めの香 too (all the
// damage twice), and hurts no monster under 耐炎耐爆.
func TestMineLeavesHP(t *testing.T) {
	g, r := trapGame(t)
	burn := func(e Effect) { g.Incense, g.IncenseTurns = e, 100 }
	burn(EffectIncenseAttack)
	for _, id := range []string{"jirai", "oogatajirai"} {
		g.HP = 100
		g.stepOn(trap(g, id, Point{r.X, r.Y}))
		if g.HP < 1 {
			t.Errorf("%s: %d HP, over %q", id, g.HP, g.Over)
		}
	}
	burn(EffectIncenseFire)
	m := place(g, kind("nezumi4"), Point{r.X + 2, r.Y})
	hp := m.HP
	g.monsterSprings(m, trap(g, "jirai", m.Pos))
	if m.HP != hp {
		t.Errorf("a monster hurt by a mine under 耐炎耐爆: %d of %d", m.HP, hp)
	}
}

// TestThrownStaffKills: what the bolt of a thrown staff or of the player's
// seal kills is the player's (its EXP); what a monster's bolt kills is not.
func TestThrownStaffKills(t *testing.T) {
	g, r := trapGame(t)
	g.Player = Point{r.X + 1, r.Y}
	g.Facing = "left"
	m := place(g, kind("nezumi4"), Point{r.X, r.Y})
	m.HP = 1
	exp := g.EXP
	g.staffHits(carry(g, "fukitobashi", 0), m)
	if slices.Contains(g.Monsters, m) || g.EXP == exp {
		t.Errorf("EXP %d after %d: %q", g.EXP, exp, g.Message)
	}
	by := place(g, kind("nezumi1"), Point{r.X + 4, r.Y})
	m = place(g, kind("nezumi4"), Point{r.X + 3, r.Y})
	m.HP = 1
	exp, g.HP, by.HP = g.EXP, 50, 1
	g.magicOn(m, MagicDrain, Directions["left"], by)
	if slices.Contains(g.Monsters, m) || g.EXP != exp || g.HP != 50 {
		t.Errorf("a monster's drain: EXP %d after %d, HP %d", g.EXP, exp, g.HP)
	}
}

// TestKeepersPushPlayerAside: the player on the stairs, a shopkeeper coming
// there, steps aside onto a tile with no one on it.
func TestKeepersPushPlayerAside(t *testing.T) {
	g := shopGame(t, "yorozu")
	pickUpGoods(t, g)
	g.Player = g.Stairs
	for _, d := range around {
		if p := g.Player.Add(d); g.Level.At(p).Walkable() && g.MonsterAt(p) == nil {
			place(g, kind("nezumi1"), p)
		}
	}
	g.bigRoom()
	if m := g.MonsterAt(g.Player); m != nil {
		t.Errorf("the player on %s", m.Name)
	}
}

// TestGravityKeepsAll: under 重力の香 no one is warped: not a thief, nor a
// monster on a trap of warp, nor one that blinks.
func TestGravityKeepsAll(t *testing.T) {
	g, r := trapGame(t)
	g.Incense, g.IncenseTurns = EffectIncenseGravity, 100
	m := place(g, kind("nezumi4"), Point{r.X + 4, r.Y})
	g.monsterSprings(m, trap(g, "warp", m.Pos))
	if m.Pos != (Point{r.X + 4, r.Y}) {
		t.Error("a trap warped a monster")
	}
	thief := place(g, kind("touzoku1"), Point{r.X + 1, r.Y})
	g.Gold = 1000
	carry(g, "yakusou", 0)
	if !g.thieve(thief, Ability{Values: []int{100, stealGold, 0, 0}}) || thief.Pos != (Point{r.X + 1, r.Y}) || !thief.Fled {
		t.Errorf("the thief at %v: %q", thief.Pos, g.Message)
	}
}
