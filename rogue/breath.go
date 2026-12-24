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
// or AbilityVenom) on the player, as breathe. One that goes along a line
// takes the first creature on it, an ally or another enemy, as an arrow
// does (Shougo 2026-12-24: it went through them); those that fly over the
// walls go over the creatures too.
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
	if a.Values[0] == 0 {
		if f := g.firstOnLine(m.Pos, g.Player); f != nil {
			g.breatheOn(m, f, a, kind)
			return true
		}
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

// firstOnLine is the first monster between a and b, on one of the lines of
// a, or nil.
func (g *Game) firstOnLine(a, b Point) *Monster {
	v := b.Sub(a)
	d := Point{sign(v.X), sign(v.Y)}
	for p := a.Add(d); p != b; p = p.Add(d) {
		if f := g.MonsterAt(p); f != nil {
			return f
		}
	}
	return nil
}

// breatheOn is the breath kind of the enemy m taking the monster f, in its
// way to the player: the same damage, f slow by the cold, its attack down by
// the venom. One it kills is its own, as by its arrow (arrowAt).
func (g *Game) breatheOn(m, f *Monster, a Ability, kind AbilityName) {
	g.showTrace(breathFx[kind], m, m.Pos, f.Pos)
	shown := g.sees(g.Player, m.Pos) || g.sees(g.Player, f.Pos)
	say := func(format string, args ...any) {
		if shown {
			g.sayf(format, args...)
		}
	}
	n := a.Values[2]
	switch kind {
	case AbilityFrost:
		say("%sは冷気を吐いた！", g.seenName(m))
		n = g.harm(f, n)
	case AbilityVenom:
		say("%sは毒の息を吐いた！", g.seenName(m))
		n = g.harm(f, n)
	default:
		say("%sは炎を吐いた！", g.seenName(m))
		n = g.fireHarm(f, n)
	}
	f.HP -= n
	f.Dozing = false
	// (A blow frees it of かなしばり.)
	f.Bound = 0
	say("手前の%sに当たった。%dのダメージ。", g.seenName(f), n)
	if f.HP <= 0 {
		g.kill(f, m, false, shown)
		return
	}
	g.wounded(f)
	if n == 0 {
		return
	}
	switch kind {
	case AbilityFrost:
		g.allyState(f, MagicSlow, 0)
	case AbilityVenom:
		g.weakenAttack(f, a.Values[3])
	}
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
