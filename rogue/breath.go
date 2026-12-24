package rogue

// breathFloor is the reach of a breath from anywhere on the floor.
const breathFloor = 99

// breathe is m breathing fire on the player (AbilityBreath), if it can
// and its chance says so; it says whether it did. The player is never
// next to it (it bites then).
func (g *Game) breathe(m *Monster, a Ability) bool {
	return g.breatheAt(m, a, AbilityBreath)
}

// breatheAt is m breathing the breath kind (AbilityBreath, AbilityFrost
// or AbilityVenom) on the player, as breathe.
func (g *Game) breatheAt(m *Monster, a Ability, kind AbilityName) bool {
	if m.breathWait > 0 {
		m.breathWait--
		return false
	}
	dist := chebyshev(m.Pos, g.Player)
	if dist < 2 {
		return false
	}
	room := g.Level.RoomAt(m.Pos)
	sameRoom := room >= 0 && room == g.Level.RoomAt(g.Player)
	_, _, onLine := g.lineTo(m.Pos, g.Player, maxReach)
	switch reach := a.Values[0]; {
	case reach == 0:
		if !onLine || !g.sees(m.Pos, g.Player) {
			return false
		}
	case reach == 1:
		if !sameRoom {
			return false
		}
	case reach < breathFloor:
		if dist > reach {
			return false
		}
	}
	if g.rng.IntN(100) >= a.Values[1] {
		return false
	}
	m.breathWait = dist / 2
	if sameRoom && onLine {
		m.breathWait = 0
	}
	g.showTrace(breathFx[kind], m, m.Pos, g.Player)
	switch kind {
	case AbilityFrost:
		g.sayf("%sは冷気を吐いた！", g.seenName(m))
		g.sayFrom(m)
		if !g.playerHurt(a.Values[2], m) {
			g.afflict(MagicSlow)
		}
	case AbilityVenom:
		g.sayf("%sは毒の息を吐いた！", g.seenName(m))
		g.sayFrom(m)
		if !g.playerHurt(a.Values[2], m) && !g.poisonWarded() {
			g.say("毒が回った。")
			g.loseStrength(a.Values[3])
		}
	default:
		g.sayf("%sは炎を吐いた！", g.seenName(m))
		g.sayFrom(m)
		g.burnPlayer(a.Values[2], m)
	}
	return true
}

// sayFrom says which way the breath of m came from, when the player sees
// no farther than next to it (Shougo 2026-12-24: hit three times out of the
// dark, it had nothing to act on), or m is behind the walls.
func (g *Game) sayFrom(m *Monster) {
	if !g.sees(g.Player, m.Pos) {
		g.sayf("%sから飛んできた。", g.side(m.Pos))
	}
}

// side says on which of the eight sides of the player p is, the nearest:
// "右上".
func (g *Game) side(p Point) string {
	v := p.Sub(g.Player)
	x, y := max(v.X, -v.X), max(v.Y, -v.Y)
	flat, steep := x > 2*y, y > 2*x
	switch {
	case flat && v.X > 0:
		return tr("右")
	case flat:
		return tr("左")
	case steep && v.Y > 0:
		return tr("下")
	case steep:
		return tr("上")
	case v.X > 0 && v.Y > 0:
		return tr("右下")
	case v.X > 0:
		return tr("右上")
	case v.Y > 0:
		return tr("左下")
	}
	return tr("左上")
}
