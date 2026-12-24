package rogue

// allyFront steps the bot onto an ally next to it while enemies press it:
// they change places (walking into an ally does it), and the ally, not
// the player, stands next to those enemies (Shougo 2026-12-21: the bots
// use their allies better). In a corridor the ally behind sees none of
// them and cannot pass: in 仲間の洞窟 50F, of the turns the player was
// struck with an ally within two tiles, the ally fought too in 18%; in a
// room its straight step to them was taken. The allies are about three
// times the enemies of their floor. Only an ally of half its HP or more,
// more than allyFrontTurns of the blows of those enemies, following, not
// fighting already, on a tile the player can stand on (not a ghost in
// the rock), and with no enemy next to it; not confused, nor in a shop, nor under 仲間を失わない. Then the bot
// waits behind the ally while it fights, for allyFrontHold turns at most,
// unless another enemy comes near. Careful bot, 仲間の洞窟 50F, 400 runs: 72 cleared, 135
// with it before the answers to a danger (122 just before 戦う).
func (b *Bot) allyFront(g *Game) (string, []string) {
	if g.Confused > 0 || g.inShop(g.Player) || len(g.allies()) == 0 {
		return "", nil
	}
	if _, ok := g.rule(ChallengeKeepAllies); ok {
		// (Not to lose one: 仲間を失わない.)
		return "", nil
	}
	blows := 0
	for _, d := range around {
		if f := g.MonsterAt(g.Player.Add(d)); f != nil && f.hostile() && !f.Dozing && g.clearFrom(g.Player, d) {
			blows += foeAttacks(g, f, 1)
		}
	}
	if blows == 0 && !pressed(g) {
		// An ally put in front fights on: the bot waits behind it, not
		// to walk back into it.
		if g.Turn < b.fronted && !foesAwakeNear(g) {
			for _, d := range around {
				if a := g.MonsterAt(g.Player.Add(d)); a != nil && a.Ally && allyFighting(g, a) {
					return "wait", nil
				}
			}
		}
		return "", nil
	}
	for _, d := range around {
		a := g.MonsterAt(g.Player.Add(d))
		if a == nil || !a.Ally || a.still() || a.order() != OrderFollow || !g.clearFrom(g.Player, d) || !g.canStep(d) || allyFighting(g, a) {
			continue
		}
		if a.HP*2 < a.MaxHP || a.HP <= blows*allyFrontTurns {
			continue
		}
		if t := g.TrapAt(a.Pos); t != nil && t.Found || foeNext(g, a.Pos, a) {
			continue
		}
		b.fronted = g.Turn + allyFrontHold
		return "move", []string{directionName(d)}
	}
	return "", nil
}

// allyFrontTurns is for how many turns of the blows of the enemies next
// to the player the ally that takes its place has HP (allyFront).
const allyFrontTurns = 3

// allyFrontHold is for how many turns after putting an ally in front the
// bot waits behind it while it fights (allyFront).
const allyFrontHold = 20

// foeNext says whether an awake enemy stands next to p (other than but).
func foeNext(g *Game, p Point, but *Monster) bool {
	for _, d := range around {
		if f := g.MonsterAt(p.Add(d)); f != nil && f != but && f.hostile() && !f.Dozing {
			return true
		}
	}
	return false
}

// foesAwakeNear says whether an awake enemy two tiles from the player or
// nearer stands next to no ally (one coming round to the player).
func foesAwakeNear(g *Game) bool {
	for _, f := range g.Monsters {
		if f.hostile() && !f.Dozing && g.Visible(f.Pos) && chebyshev(f.Pos, g.Player) <= 2 && !allyNext(g, f) {
			return true
		}
	}
	return false
}

// allyNext says whether an ally stands next to f.
func allyNext(g *Game, f *Monster) bool {
	for _, d := range around {
		if a := g.MonsterAt(f.Pos.Add(d)); a != nil && a.Ally {
			return true
		}
	}
	return false
}
