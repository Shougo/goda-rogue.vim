package rogue

import (
	"math"
	"slices"
)

// Incense (お香, Shougo 2026-11-29, as in Shiren 5 and 6): a pot of
// incense burns what is put in it, which is gone with its room in the
// pot, and its scent works on every creature of the floor, the player,
// its allies and the monsters alike, for incenseTurns turns or until the
// player leaves the floor. Burning the same incense again does not make
// it last longer; another incense takes its place.

// incenseTurns is how long an incense lasts.
const incenseTurns = 150

// The incenses (items.txt 効果 of a pot).
const (
	// EffectIncenseGuard: every blow and every damage does half (rounded
	// up).
	EffectIncenseGuard Effect = "守りの香"
	// EffectIncenseAttack: every damage does twice as much.
	EffectIncenseAttack Effect = "攻めの香"
	// EffectIncenseFire: no fire and no explosion hurts anyone.
	EffectIncenseFire Effect = "耐炎耐爆の香"
	// EffectIncenseDodge: nothing thrown or shot hits anyone.
	EffectIncenseDodge Effect = "身かわしの香"
	// EffectIncenseWatch: nothing is stolen, nothing dropped, nothing
	// sucked in by a monster of synthesis, nothing stripped (Shougo
	// 2026-12-17).
	EffectIncenseWatch Effect = "目配りの香"
	// EffectIncenseEcho: every creature sends the bolts of staffs back
	// (山彦): the player's at a monster, a monster's at the player.
	EffectIncenseEcho Effect = "山彦の香"
	// EffectIncenseFog: no one sees farther than next to it (視界不良).
	EffectIncenseFog Effect = "視界不良の香"
	// EffectIncenseGravity: no one is warped, and no one floats (重力):
	// the bracelet of 浮遊 does nothing, the floating monsters keep off
	// the water.
	// (Not in 奈落 nor 果て: Shougo 2026-11-29, of little use there; for a
	// dungeon of traps.)
	EffectIncenseGravity Effect = "重力の香"
)

// incenses are the effects of the pots of incense.
var incenses = []Effect{EffectIncenseGuard, EffectIncenseAttack, EffectIncenseFire, EffectIncenseDodge, EffectIncenseWatch, EffectIncenseEcho, EffectIncenseFog, EffectIncenseGravity}

// incenseNames are the incenses as the status line shows them.
var incenseNames = map[Effect]string{
	EffectIncenseGuard:   "守りの香",
	EffectIncenseAttack:  "攻めの香",
	EffectIncenseFire:    "耐炎耐爆の香",
	EffectIncenseDodge:   "身かわしの香",
	EffectIncenseWatch:   "目配りの香",
	EffectIncenseEcho:    "山彦の香",
	EffectIncenseFog:     "視界不良の香",
	EffectIncenseGravity: "重力の香",
}

// isIncense says whether e is the effect of a pot of incense.
func isIncense(e Effect) bool {
	return slices.Contains(incenses, e)
}

// burnIncense is it put in the pot of incense pot: it burns, and the
// incense of the pot fills the floor.
func (g *Game) burnIncense(pot, it *Item) {
	pot.Charges--
	e := pot.Def.Effect
	g.sayf("%sは燃えて、%sが立ちこめた。", g.Name(it), incenseNames[e])
	g.identify(pot)
	if g.Incense == e && g.IncenseTurns > 0 {
		// (The same again lasts no longer: from the first.)
		return
	}
	g.Incense, g.IncenseTurns = e, incenseTurns
}

// scented says whether the incense e fills the floor.
func (g *Game) scented(e Effect) bool { return g.IncenseTurns > 0 && g.Incense == e }

// fogged says whether no one sees farther than next to it: under the
// incense of 視界不良, or on every floor of a dungeon of rules.txt 視界 隣.
func (g *Game) fogged() bool { return g.Dungeon.Rules.Fog || g.scented(EffectIncenseFog) }

// incensePasses is a turn of the incense.
func (g *Game) incensePasses() {
	if g.IncenseTurns > 0 {
		if g.IncenseTurns--; g.IncenseTurns == 0 {
			g.sayf("%sの香りが消えた。", incenseNames[g.Incense])
			g.Incense = ""
		}
	}
}

// scentedDamage is the damage n anyone takes under the incense: half
// with 守り (rounded up), twice with 攻め.
func (g *Game) scentedDamage(n int) int {
	switch {
	case n <= 0:
		return n
	case g.scented(EffectIncenseGuard):
		return int(math.Ceil(float64(n) / 2))
	case g.scented(EffectIncenseAttack):
		return 2 * n
	}
	return n
}

// harm is the damage n m takes: its states (無敵), and the incense.
func (g *Game) harm(m *Monster, n int) int { return g.scentedDamage(m.harm(n)) }

// fireHarm is the damage n of fire or an explosion m takes: none with
// 耐炎耐爆.
func (g *Game) fireHarm(m *Monster, n int) int {
	if g.scented(EffectIncenseFire) {
		return 0
	}
	return g.harm(m, n)
}

// unstealable says whether nothing can be stolen from the player now
// (目配り).
func (g *Game) unstealable() bool { return g.scented(EffectIncenseWatch) }

// floats says whether the player floats (the bracelet of 浮遊): not
// under 重力.
func (g *Game) floats() bool { return g.wears(EffectFloat) && !g.scented(EffectIncenseGravity) }

// grounded says, under 重力, that a warp fails, and says so.
func (g *Game) grounded() bool {
	if g.scented(EffectIncenseGravity) {
		g.say("重力の香りで、ワープしなかった。")
		return true
	}
	return false
}
