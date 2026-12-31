package rogue

import "slices"

// A spider's web (蜘, Shougo 2026-12-21): shot from afar along a line, it
// leaves the one it takes able to walk and nothing else for its turns
// (States.Webbed): the player neither strikes, shoots nor uses an item, a
// monster neither strikes nor uses an ability. (A web that held the
// player where it stood, free to fight, was no threat, Shougo.)

// webAt is m shooting its web (AbilityWeb) along its line to the player,
// which it sees, by its chance. The web takes the first creature on the
// way: the player, or an ally in front of it. Not with another enemy in
// the way, nor at one in a web already.
func (g *Game) webAt(m *Monster, a Ability) bool {
	d, _, ok := g.lineTo(m.Pos, g.Player, a.Values[0])
	if !ok || !g.sees(m.Pos, g.Player) {
		return false
	}
	var first *Monster
	for p := m.Pos.Add(d); p != g.Player && first == nil; p = p.Add(d) {
		first = g.MonsterAt(p)
	}
	if first == nil && g.Webbed > 0 || first != nil && (!first.Ally || first.Webbed > 0) || g.rng.IntN(100) >= a.Values[1] {
		return false
	}
	g.sayf("%sは糸を飛ばした！", m.called())
	switch {
	case g.scented(EffectIncenseDodge):
		g.say("糸は当たらなかった。")
	case first != nil:
		g.web(first, a.Values[2])
	default:
		g.event("webbed %s", m.Def.ID)
		g.webPlayer(a.Values[2])
	}
	return true
}

// webPlayer is a web (of a spider, or a trap) taking the player for so
// many turns, unless the ward of 予防 keeps it off; one it is in already
// stays as it is (as States.take).
func (g *Game) webPlayer(turns int) {
	switch {
	case g.Prevent:
		g.say("予防の力で防いだ。")
	case g.Webbed == 0:
		g.Webbed = turns
		g.suffersState(TrapWeb)
		g.say("糸に絡まった！移動しかできない！")
	}
}

// web is a web taking the monster f, for so many of its actions.
func (g *Game) web(f *Monster, turns int) {
	f.Webbed = turns
	if g.sees(g.Player, f.Pos) {
		g.sayf("%sは糸に絡まった！", f.called())
	}
}

// webFree are the commands on an item the player in a web may do: what
// takes no turn, and picking up what it stands on, as walking does.
var webFree = []string{commandInfo, commandName, commandLook, commandPickUp, commandPurse}

// webBlocks says, and says so to the player, whether a web stops the
// player: from a blow or a shot, or from the command c on an item.
func (g *Game) webBlocks(c string) bool {
	if g.Webbed == 0 || slices.Contains(webFree, c) {
		return false
	}
	g.say("糸に絡まっていて、移動しかできない。")
	return true
}

// actWebbed is an action of m in a web: a step, as it would take, and no
// blow nor ability.
func (g *Game) actWebbed(m *Monster) {
	m.Webbed--
	switch {
	case m.still():
	case m.Ally:
		if m.order() != OrderWait && chebyshev(m.Pos, g.Player) > 1 {
			g.allyStep(m, g.Player)
		}
	case m.Fled:
		g.flee(m)
	case chebyshev(m.Pos, g.Player) > 1 && !g.unseenBy(m):
		g.head(m)
	}
}

// allyWeb is the ally m shooting its web at an enemy on its line that it
// sees, not in one already.
func (g *Game) allyWeb(m *Monster, a Ability, foes []*Monster) bool {
	for _, f := range foes {
		if f.Keeper || f.Webbed > 0 || !g.sees(m.Pos, f.Pos) {
			continue
		}
		if _, ok := g.allyLine(m, f, a.Values[0]); !ok {
			continue
		}
		if g.rng.IntN(100) >= a.Values[1] {
			return false
		}
		g.allySay(m, f, "%sは糸を飛ばした！", m.called())
		g.web(f, a.Values[2])
		return true
	}
	return false
}
