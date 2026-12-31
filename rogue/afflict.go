package rogue

import (
	"math"
	"slices"
)

// The monsters of states (phase C, Shougo 2026-11-25): 梟 blinds, 霧 puts
// to sleep, 眼 confuses, 仙 weakens (its attack or its defense, at
// random). Ranks 1 and 2 next to the player, 3 and 4 from anywhere in
// sight. The bracelets of 睡眠よけ and 混乱よけ ward sleep and confusion
// off, from any source.

// What a monster of states (AbilityAfflict) brings.
const (
	afflictBlind   = 0
	afflictSleep   = 1
	afflictConfuse = 2
	afflictWeaken  = 3
	// afflictMute seals the mouth of the player for the floor (口封じ;
	// the turns are not used).
	afflictMute = 4
	// afflictCrack cracks a bracelet the player wears (腕輪劣化, Shougo
	// 2026-12-13; the turns are not used): crackBy.
	afflictCrack = 5
)

// weakShare is the share of the damage the player deals less when
// weakened (attack down), or takes more (defense down). (Its turns are
// the monster's, of its ability.)
const weakShare = 0.3

// wards says whether the player is kept from the state e, and says so: by
// the ward of 予防, a bracelet or the shield.
func (g *Game) wards(e MagicEffect) bool {
	switch {
	case g.prevents(e):
		return true
	case e == MagicSleep && g.wears(EffectNoSleep):
		g.use(EffectNoSleep)
		g.say("睡眠よけの腕輪が眠気を払った。")
		return true
	case e == MagicConfuse && g.wears(EffectNoConfuse):
		g.use(EffectNoConfuse)
		g.say("混乱よけの腕輪が守った。")
		return true
	case e == MagicBlind && g.wears(EffectNoBlind):
		g.use(EffectNoBlind)
		g.say("目つぶしよけの腕輪が守った。")
		return true
	case e == MagicSeal && g.wears(EffectNoSeal):
		g.use(EffectNoSeal)
		g.say("口封じよけの腕輪が守った。")
		return true
	case e == MagicSleep && g.sealChance(SealNoSleep), e == MagicConfuse && g.sealChance(SealNoConfuse),
		e == MagicBlind && g.sealChance(SealNoBlind), e == MagicSeal && g.sealChance(SealNoSealing):
		g.say("盾が守った。")
		return true
	}
	return false
}

// afflict brings the state e to the player, unless a bracelet wards it
// off; not its own doing (States.take).
func (g *Game) afflict(e MagicEffect) { g.afflictAs(e, false) }

// afflictAs is afflict, own saying whether the player brings it on
// itself (a grass it drinks, an onigiri it eats).
func (g *Game) afflictAs(e MagicEffect, own bool) {
	if e == MagicSleep && !own && g.slept {
		if g.trapSleep {
			g.say(stillTexts[e].player)
			return
		}
		g.wakeUp()
		g.say("続けては眠らなかった。")
		return
	}
	if g.wards(e) {
		return
	}
	was := g.in(e)
	told, _ := g.States.takeTold(e, own)
	g.say(told)
	if fx, ok := stateTraps[e]; ok && !was {
		g.suffersState(fx)
		if e == MagicSleep {
			// (Before what happens as it sleeps.)
			g.crumble()
		}
	}
	g.wardHint()
}

// stateTraps are the traps that bring the state too: it is shown as theirs.
var stateTraps = map[MagicEffect]TrapEffect{MagicSleep: TrapSleep, MagicSeal: TrapSeal, MagicWhiff: TrapWhiff}

// wardHintChance is the chance (%) that a bracelet of warding (よけ) worn
// and not known is identified when the player falls into a state one of
// them wards off: it was not that one (wardHint).
const wardHintChance = 10

// wardEffects are the effects of the bracelets of warding (よけ).
var wardEffects = []Effect{EffectNoSleep, EffectNoConfuse, EffectNoBlind, EffectNoSeal, EffectNoWeak,
	EffectNoCurse, EffectNoTheft, EffectNoRust, EffectNoStarve}

// wardHint is the player fallen into a state a bracelet of warding wards
// off (sleep, confusion, blindness, a sealed mouth, weakness): each such
// bracelet worn and not known is identified by wardHintChance (Shougo
// 2026-12-04: they tell what they are only by their effect, which some
// seldom have).
func (g *Game) wardHint() {
	for _, b := range g.bracelets() {
		if slices.Contains(wardEffects, b.Def.Effect) && !g.identified[b.Def.ID] && g.rng.IntN(100) < wardHintChance {
			g.identify(b)
		}
	}
}

// weakened is the damage n the player takes, more with its defense down;
// none while unhurt (無敵).
func (g *Game) weakened(n int) int {
	if g.Unhurt > 0 {
		return 0
	}
	if g.DefenseDown > 0 {
		n = int(math.Ceil(float64(n) * (1 + weakShare)))
	}
	if s := g.sealShare(SealFine); s > 0 && n > 0 && g.HP >= g.MaxHP {
		// 絶好調: full HP takes less (not under 1).
		n = max(int(math.Round(float64(n)*(1-s))), 1)
	}
	if s := g.armored(); s > 0 && n > 0 {
		// 重装 (not under 1).
		n = max(int(math.Round(float64(n)*(1-s))), 1)
	}
	return g.scentedDamage(n)
}

// cushioned is the damage n of a blow of a monster on the player, less
// with a bracelet of 胃縮小 (Shougo: blows only; never under 1).
func (g *Game) cushioned(n int) int {
	if b := g.bracelet(EffectSmallStomach); b != nil && n > 0 {
		g.use(EffectSmallStomach)
		n = max(int(math.Round(float64(n)*float64(100-b.Def.Strength)/100)), 1)
	}
	return n
}

// weakening is the damage n the player deals, less with its attack down.
func (g *Game) weakening(n int) int {
	if g.AttackDown > 0 && n > 0 {
		return max(int(math.Round(float64(n)*(1-weakShare))), 1)
	}
	return n
}

// afflictReaches says whether m, of the ability a (AbilityAfflict),
// reaches the player now: next to it, or by its sight (Values[1]): 1
// anywhere it sees the player, 2 or more (Shougo 2026-12-12: rank 3,
// short of rank 4's whole room) within that many tiles it sees.
func (g *Game) afflictReaches(m *Monster, a Ability) bool {
	d := chebyshev(m.Pos, g.Player)
	if d == 1 {
		return true
	}
	s := a.Values[1]
	if s == 0 || s >= 2 && d > s {
		return false
	}
	return g.sees(m.Pos, g.Player)
}

// afflictBy is m bringing its state to the player, by its ability a
// (AbilityAfflict): next to it instead of a blow, or (with sight) from
// anywhere it sees the player, by its chance. It says whether it did.
func (g *Game) afflictBy(m *Monster, a Ability) bool {
	if !g.afflictReaches(m, a) || g.rng.IntN(100) >= a.Values[0] {
		return false
	}
	turns := a.Values[3]
	g.event("afflicted %s", m.Def.ID)
	switch a.Values[2] {
	case afflictCrack:
		g.crackBy(m)
	case afflictMute:
		g.sayf("%sは口をふさいできた！", m.called())
		g.afflict(MagicSeal)
	case afflictBlind:
		g.sayf("%sは目をくらませてきた！", m.called())
		before := g.Blind
		g.afflict(MagicBlind)
		if before == 0 && g.Blind > 0 {
			// (Its own turns; a state it is in stays: States.take.)
			g.Blind = turns
		}
	case afflictSleep:
		g.sayf("%sは眠りの霧を吹きかけた！", m.called())
		before := g.Asleep
		g.afflict(MagicSleep)
		if before == 0 && g.Asleep > 0 {
			g.Asleep = turns
		}
	case afflictConfuse:
		g.sayf("%sはにらみつけた！", m.called())
		before := g.Confused
		g.afflict(MagicConfuse)
		if before == 0 && g.Confused > 0 {
			g.Confused = turns
		}
	case afflictWeaken:
		g.sayf("%sは力を吸い取ろうとした！", m.called())
		if g.Prevent {
			g.say("予防の力で防いだ。")
			return true
		}
		if g.wears(EffectNoWeak) {
			g.use(EffectNoWeak)
			g.say("弱りよけの腕輪が守った。")
			return true
		}
		if g.sealChance(SealNoWeak) {
			g.say("盾が守った。")
			return true
		}
		defer g.wardHint()
		// (A message each: the English of 攻撃力 is a word of a label.)
		w, more, fell := &g.AttackDown, phrase("攻撃力がさらに下がり続ける……。"), phrase("攻撃力が下がった！")
		if g.rng.IntN(2) == 0 {
			w, more, fell = &g.DefenseDown, phrase("防御力がさらに下がり続ける……。"), phrase("防御力が下がった！")
		}
		if *w > 0 {
			*w += turns
			g.say(more)
		} else {
			*w = turns
			g.say(fell)
		}
	}
	return true
}

// actBlind is a blind monster's action: a step at random, no blow.
func (g *Game) actBlind(m *Monster) {
	m.Blind--
	d := around[g.rng.IntN(len(around))]
	p := m.Pos.Add(d)
	if g.clearFrom(m.Pos, d) && g.Level.At(p).Walkable() && !g.occupied(p) {
		m.Pos = p
	}
}
