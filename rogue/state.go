package rogue

import "fmt"

// States are the states of a creature, the player or a monster, that
// pass with time: the turns left confused (moving and attacking in
// directions at random), slowed (the player: two turns an action; a
// monster: every other turn), fast (the player: two actions a turn; a
// fast monster has another Speed instead) and asleep (not woken by
// blows), and whether it is sealed (the player: its mouth, for the
// floor: no eating, drinking, reading, talking or orders; a monster:
// its abilities).
type States struct {
	Confused, Slowed, Hasted, Asleep int
	Sealed                           bool
	// Blind is the turns left blind (目つぶし): the player sees only the
	// tiles next to it; a monster walks at random and attacks no one.
	Blind int
	// Bound says that it is bound (かなしばり, the scroll of 救い): it
	// does nothing until a blow (any loss of HP) frees it (Shougo,
	// 2026-11-27, as in Shiren); an ally, also after boundTurns (the
	// turns left), or when another state comes on it.
	Bound int
	// Zowa is the turns left of 同士討ち (the scroll): about to attack the
	// player, a monster attacks the other way, and uses no ability.
	Zowa int
	// Unhurt is the turns left of 無敵 (無敵草): nothing takes HP away.
	Unhurt int
	// Rage is the turns left of 怒り (the staff): its blows do rageRate %.
	Rage int
	// Whiff is the turns left of 空振り (the staff, the trap): its blows
	// miss; its special attacks and shots, thrown things and staffs do
	// not.
	Whiff int
	// Webbed is the turns left in a web (糸, web.go): it can only walk.
	Webbed int
	// Unseen is the turns left the player is unseen (透明, a bolt of an
	// ally, Shougo 2026-12-21): the enemies do not find it (unseenBy).
	Unseen int
	// Invisible says that a monster is seen no more (the staff of 透明),
	// as one of 影, until 目薬草.
	Invisible bool
	// Revival says that it gets up again where it falls, with full HP, on
	// the floor (復活, the staff; Shougo 2026-12-21): left on leaving it.
	Revival bool
}

// The turns of the states.
const (
	confuseTurns = 10
	slowTurns    = 10
	sleepTurns   = 5
	blindTurns   = 10
	// boundTurns is how long かなしばり holds an ally (an enemy: until a
	// blow).
	boundTurns = 20
	// hasteTurns is how long the player stays fast (a monster, for
	// good).
	hasteTurns = 20
	// unhurtTurns is how long 無敵草 keeps from harm (Shiren 1 DS).
	unhurtTurns = 20
	// unseenTurns is how long the player stays unseen (透明).
	unseenTurns = 20
)

// stateTexts are what is said when a bolt brings a state: to the player,
// and of a monster (a format of its name).
var stateTexts = map[MagicEffect]struct{ player, monster string }{
	MagicConfuse: {phrase("混乱した！"), phrase("%sは混乱した！")},
	MagicSlow:    {phrase("体が重くなった……。"), phrase("%sは遅くなった。")},
	MagicSleep:   {phrase("眠ってしまった……。"), phrase("%sは眠ってしまった。")},
	MagicSeal:    {phrase("口が封じられた！"), phrase("%sは能力を封印された。")},
	MagicBlind:   {phrase("目が見えなくなった！"), phrase("%sは目が見えなくなった。")},
	MagicBind:    {phrase("かなしばりになった！"), phrase("%sはかなしばりになった！")},
	MagicUnhurt:  {phrase("無敵になった！"), phrase("%sは無敵になった！")},
	MagicWhiff:   {phrase("攻撃が当たらなくなった！"), phrase("%sは攻撃が当たらなくなった！")},
	// (Of the player, use.go and magic.go say their own.)
	MagicRage:      {monster: phrase("%sは怒り出した！")},
	MagicInvisible: {monster: phrase("%sの姿が消えた！")},
	MagicRevive:    {monster: phrase("%sは復活の力に包まれた！")},
}

// stillTexts are what is said of a bolt of a state one is in already: it
// stays as it is (take). (Claude's playtest, 2026-12-24: told as the first
// time, it looked prolonged.)
var stillTexts = map[MagicEffect]struct{ player, monster string }{
	MagicConfuse:   {phrase("すでに混乱している（長くはならない）。"), phrase("%sはすでに混乱している（長くはならない）。")},
	MagicSlow:      {phrase("すでに体が重い（長くはならない）。"), phrase("%sはすでに遅い（長くはならない）。")},
	MagicSleep:     {phrase("すでに眠っている（長くはならない）。"), phrase("%sはすでに眠っている（長くはならない）。")},
	MagicSeal:      {phrase("口はすでに封じられている。"), phrase("%sの能力はすでに封印されている。")},
	MagicBlind:     {phrase("すでに目が見えない（長くはならない）。"), phrase("%sはすでに目が見えない（長くはならない）。")},
	MagicBind:      {phrase("すでにかなしばりになっている（長くはならない）。"), phrase("%sはすでにかなしばりになっている（長くはならない）。")},
	MagicUnhurt:    {phrase("すでに無敵だ（長くはならない）。"), phrase("%sはすでに無敵だ（長くはならない）。")},
	MagicWhiff:     {phrase("すでに攻撃が当たらない（長くはならない）。"), phrase("%sはすでに攻撃が当たらない（長くはならない）。")},
	MagicRage:      {monster: phrase("%sはすでに怒っている（長くはならない）。")},
	MagicInvisible: {monster: phrase("%sの姿はすでに見えない。")},
	MagicRevive:    {monster: phrase("%sはすでに復活の力に包まれている。")},
}

// in says whether it is in the state of the bolt e already.
func (s *States) in(e MagicEffect) bool {
	switch e {
	case MagicConfuse:
		return s.Confused > 0
	case MagicSlow:
		return s.Slowed > 0
	case MagicSleep:
		return s.Asleep > 0
	case MagicSeal:
		return s.Sealed
	case MagicBlind:
		return s.Blind > 0
	case MagicBind:
		return s.Bound > 0
	case MagicUnhurt:
		return s.Unhurt > 0
	case MagicWhiff:
		return s.Whiff > 0
	case MagicRage:
		return s.Rage > 0
	case MagicInvisible:
		return s.Invisible
	case MagicRevive:
		return s.Revival
	}
	return false
}

// takeTold is take, and what to say of it: to the player, and of a
// monster (a format of its name). A state brought on itself is the more
// of the two (take), told as new.
func (s *States) takeTold(e MagicEffect, own bool) (player, monster string) {
	texts := stateTexts[e]
	if s.in(e) && (!own || e == MagicSeal) {
		texts = stillTexts[e]
	}
	s.take(e, own)
	return texts.player, texts.monster
}

// take brings the state of the bolt e, and says whether e is one of a
// state (the same for the player and a monster). own says that it brings
// it on itself (the player drinking a grass): the turns left are the
// more of the two; otherwise (a monster, a trap, a staff) a state it is
// in already stays as it is (Shougo 2026-12-01, as マカ).
func (s *States) take(e MagicEffect, own bool) bool {
	set := func(turns *int, n int) {
		if own {
			*turns = max(*turns, n)
		} else if *turns == 0 {
			*turns = n
		}
	}
	switch e {
	case MagicConfuse:
		set(&s.Confused, confuseTurns)
	case MagicSlow:
		set(&s.Slowed, slowTurns)
		s.Hasted = 0
	case MagicSleep:
		set(&s.Asleep, sleepTurns)
	case MagicSeal:
		s.Sealed = true
	case MagicBlind:
		set(&s.Blind, blindTurns)
	case MagicBind:
		// (An enemy is freed by a blow only; the count is for the
		// player and the allies.)
		set(&s.Bound, boundTurns)
	case MagicUnhurt:
		set(&s.Unhurt, unhurtTurns)
	case MagicRage:
		set(&s.Rage, rageTurns)
	case MagicWhiff:
		set(&s.Whiff, whiffTurns)
	case MagicInvisible:
		s.Invisible = true
	case MagicRevive:
		s.Revival = true
	default:
		return false
	}
	return true
}

// names returns the names of the states it is in, in a fixed order, the
// seal as sealed says (the player's is of its mouth), with the turns left
// (Shougo 2026-12-01), 混乱(7): not of the ones that last (封印, 透明),
// nor of かなしばり unless bound counts (the player, an ally: a monster
// is bound until a blow).
func (s States) names(sealed string, bound bool) []string {
	var ns []string
	for _, st := range []struct {
		turns int
		name  string
	}{
		{s.Confused, phrase("混乱")}, {s.Slowed, phrase("鈍足")}, {s.Hasted, phrase("倍速")},
		{s.Asleep, phrase("睡眠")}, {lasting(s.Sealed), sealed}, {s.Blind, phrase("目つぶし")}, {s.Bound, phrase("かなしばり")}, {s.Zowa, phrase("同士討ち")}, {s.Unhurt, phrase("無敵")},
		{s.Rage, phrase("怒り")}, {s.Whiff, phrase("空振り")}, {s.Webbed, phrase("糸")}, {lasting(s.Invisible), phrase("透明")}, {s.Unseen, phrase("透明")},
		{lasting(s.Revival), phrase("復活")},
	} {
		switch {
		case st.turns == 0:
		case st.turns < 0 || st.name == "かなしばり" && !bound:
			ns = append(ns, tr(st.name))
		default:
			ns = append(ns, fmt.Sprintf("%s(%d)", tr(st.name), st.turns))
		}
	}
	return ns
}

// lasting is a state that lasts for names: -1 on, 0 off.
func lasting(on bool) int {
	if on {
		return -1
	}
	return 0
}

// actions is how many of its n actions of the turn a monster in these
// states takes, the turn passing for them: none bound or asleep, and slowed only
// every other turn.
func (s *States) actions(n, turn int) int {
	if s.Unhurt > 0 {
		s.Unhurt--
	}
	if s.Rage > 0 {
		s.Rage--
	}
	if s.Whiff > 0 {
		s.Whiff--
	}
	if s.Bound > 0 {
		// (An ally's count is in alliesBound.)
		return 0
	}
	if s.Asleep > 0 {
		s.Asleep--
		return 0
	}
	if s.Slowed > 0 {
		s.Slowed--
		n = min(n, turn%2)
	}
	return n
}

// harm is the damage n it takes: none while unhurt (無敵).
func (s *States) harm(n int) int {
	if s.Unhurt > 0 {
		return 0
	}
	return n
}
