package rogue

import (
	"math"
	"slices"
)

// Speed is how often a creature acts.
type Speed int

const (
	// SpeedSlow acts every other turn.
	SpeedSlow Speed = iota
	// SpeedNormal acts once a turn.
	SpeedNormal
	// SpeedDouble acts twice a turn.
	SpeedDouble
	// SpeedMoveDouble acts twice a turn, but attacks once at most: it
	// moves fast and hits as a normal one.
	SpeedMoveDouble
)

// actions returns how many times a creature of speed s acts in turn.
func (s Speed) actions(turn int) int {
	switch s {
	case SpeedSlow:
		return turn % 2
	case SpeedDouble, SpeedMoveDouble:
		return 2
	}
	return 1
}

// attacks returns how many times a creature of speed s can attack in
// turn, standing next to its foe.
func (s Speed) attacks(turn int) int {
	if s == SpeedMoveDouble {
		return 1
	}
	return s.actions(turn)
}

// fast says whether s moves twice a turn.
func (s Speed) fast() bool { return s == SpeedDouble || s == SpeedMoveDouble }

// Monster is a creature on the floor: an enemy, or an ally of the player
// (the same creature on the other side).
type Monster struct {
	// Def is its kind.
	Def   *MonsterDef
	Pos   Point
	Glyph string
	Name  string
	// Rank is 1 to 4, shown as its color.
	Rank int
	// Over is how many times it ranked up beyond rank 4 (over.go).
	Over int
	// Deep is the correction by depth of its max HP and attack, a percent
	// (deep.go).
	Deep int
	Ally bool
	// Order is what the player told it, an ally ("": OrderFollow).
	Order   Order
	HP      int
	MaxHP   int
	Attack  int
	Defense int
	Speed   Speed
	// Dozing monsters do nothing until the player enters or leaves their
	// room, or they are attacked.
	Dozing bool
	// Spawned monsters came after the floor began: they give no rewards,
	// so that lingering to fight them is not worth it.
	Spawned bool
	// Early says that one Spawned came while the player may still be on
	// its first round of the floor (rules.txt 湧きの経験値): it gives its
	// EXP, though it drops nothing (Shougo 2026-12-31: to fight those met
	// on the way is not lingering).
	Early bool
	// Called says that it was spawned while the player wore a bracelet
	// of 魔物呼び: it drops items as any other, but gives no EXP either
	// (Shougo 2026-12-13).
	Called bool
	// House says whether it was put in a monster house.
	House bool
	// Set is the set of enemies of the floor it came with (enemyset.go), 0
	// for none.
	Set int
	// Keeper says whether it is a shopkeeper, Angry whether it fights the
	// player (a thief); home is its place in the shop, door the door it
	// guards.
	Keeper, Angry bool
	home, door    Point
	// Hunters always know where the player is (the strong monster of the
	// second wind).
	Hunter bool
	// tracking says whether it follows the player's footprints, having
	// lost sight of the player (footprints.go).
	tracking bool
	// Enraged says whether its anger (AbilityAnger) raised its attack.
	Enraged bool
	// Revived says whether it got up once (AbilityRevive); Fused that it
	// will explode at its next action (AbilityExplode), after one it
	// loses (waits).
	Revived, Fused bool
	// struckOn is the turn it last attacked the player plus 1 (hitPlayer,
	// playerHurt; 0 for never): the message tells the player so, seen or
	// not.
	struckOn int
	// Prayed says whether a prayer ranked it up (AbilityCheer): once a
	// monster (Shougo 2026-12-07).
	Prayed bool
	// prayedOn is the floor an ally prayed for the player on, and prayers
	// how many times there (AbilityCheer).
	prayedOn, prayers int
	// copied is what a double (AbilityCopy) last copied.
	copied stats
	// summons is how many times it called another (AbilitySummon).
	summons int
	// unhurts, levelUps and unseens count the bolts of 無敵, レベル+1 and
	// 透明 an ally waved at a friend on a floor (allyHelp).
	unhurts, levelUps, unseens floorCount
	// trapsSet counts the traps one of 罠 set on a floor (setTrap;
	// allySetTrap of an ally).
	trapsSet floorCount
	// steals counts what an ally of 盗み made enemies drop on a floor
	// (allySteal).
	steals floorCount
	// posing says whether an ally of 擬態 is not found out by the enemies
	// yet on the floor (it attacked no one: allyPoses).
	posing bool
	// splitOff says whether an ally came of another of 分裂 splitting: it
	// splits no more, takes no orders and goes where it likes (allySplit).
	splitOff bool
	// robbed, stripped and hexed say what was done to an enemy, once
	// each: made to drop what it had (an ally's allySteal, or the staff
	// of 転び: robDrop), stripped (allyStrip), its HP halved by a curse
	// (allyHex).
	robbed, stripped, hexed bool
	// rusted says that an ally of サビ rusted it (allyBlowTraits); lost
	// and muted are the turns left it lost the player (物忘れ) and has its
	// abilities off (荒らし).
	rusted      bool
	lost, muted int
	// tripped says that it lost its next action, tripped (転び, trip).
	tripped bool
	// snared says that it is held in a trap of トラばさみ (Asleep: the turns
	// left), not asleep.
	snared bool
	// regen counts the turns toward the next HP of an ally (alliesRegen).
	regen int
	// breathWait is the actions it waits before it breathes again
	// (AbilityBreath).
	breathWait int
	// States are its states that pass with time (state.go).
	States
	// EXP is what defeating it gives. An ally has Gained EXP, and its
	// Level from them.
	EXP    int
	Gained int
	Level  int

	// Where it is heading: where it last saw its target, or a tile it
	// wanders to.
	target    Point
	hasTarget bool
	// loot is the item a mimic looked like, which it may drop; waits
	// says whether it waits its next action out (after its first
	// strike).
	loot  *Item
	waits bool
	// Fled says whether it is a thief that stole, keeping away; stolen
	// is what it took.
	Fled   bool
	stolen []*Item
	// belly is what a monster of synthesis holds, merged; swallowed is
	// how many items it took in (synth.go).
	belly     []*Item
	swallowed int
	// risen is what its attack rose by the items swallowed
	// (synthAttackRate).
	risen int
	// poisoned is the attack it lost to poison (its rise aside), which a
	// grass of 解毒 gives back.
	poisoned int
	// holder is the monster that holds it (AbilityHold), for heldFor more
	// of its actions (Game.held).
	holder  *Monster
	heldFor int
}

func newMonster(def *MonsterDef) *Monster {
	if def.base != nil {
		m := newMonster(def.base)
		m.Name, m.Attack, m.Defense, m.Over = def.Name, def.Attack, def.Defense, def.Over
		return m
	}
	return &Monster{
		Def: def, Glyph: def.Glyph, Name: def.Name, Rank: def.Rank, Speed: def.Speed,
		HP: def.HP, MaxHP: def.HP, Attack: def.Attack, Defense: def.Defense,
		EXP: def.EXP, Level: 1,
	}
}

// called is what the messages call m: its name, an ally's told apart from
// the enemies of its kind (Claude's playtests, 2026-12-24: "盗人は盗人に3の
// ダメージ" said not which was which).
func (m *Monster) called() string {
	if m.Ally {
		return trf("仲間の%s", m.Name)
	}
	return m.Name
}

// around are the eight directions, in a fixed order (no map iteration:
// the same seed and actions must give the same run).
var around = []Point{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

// aroundOffsets are the directions of around as offsets of an index on a
// level w tiles wide.
func aroundOffsets(w int) [8]int {
	var o [8]int
	for k, d := range around {
		o[k] = d.Y*w + d.X
	}
	return o
}

// clearFrom says whether nothing is in the way from p by d: a diagonal is
// not around a corner of rock. The rule is the same for every creature.
func (g *Game) clearFrom(p, d Point) bool {
	l := g.Level
	if d.X != 0 && d.Y != 0 {
		return l.At(p.Add(Point{d.X, 0})).Open() && l.At(p.Add(Point{0, d.Y})).Open()
	}
	return true
}

// passable says whether m can stand on p by its tile: a floor, or water
// for one that swims. (distances leads there by such tiles, but to the
// tile it leads to, whatever it is.)
func (g *Game) passable(m *Monster, p Point) bool {
	t := g.Level.At(p)
	// (Under 重力, a floating one keeps off the water.)
	return t.Walkable() || t == TileWater && m.swims() && !(g.scented(EffectIncenseGravity) && !m.aquatic())
}

// bears says whether m can stand on p, the player's tile it takes: the
// player may be over water or in the rock, by a bracelet.
func (g *Game) bears(m *Monster, p Point) bool {
	return g.passable(m, p) || g.Level.At(p) == TileRock && m.goesThroughRock()
}

// aquatic says whether m is of the water (水棲).
func (m *Monster) aquatic() bool { return slices.Contains(m.Def.Attrs, AttrAquatic) }

// swims says whether m goes over water: an aquatic or a floating one.
func (m *Monster) swims() bool {
	return slices.ContainsFunc(m.Def.Attrs, func(a string) bool { return a == AttrAquatic || a == AttrFloating })
}

// occupied says whether a creature (the player included) stands on p.
func (g *Game) occupied(p Point) bool {
	return p == g.Player || g.MonsterAt(p) != nil
}

// sees says whether something on a sees what is on b: in the same room
// (walls and doorways included, not the corners of its wall ring: Room.Faces),
// or next to it.
func (g *Game) sees(a, b Point) bool {
	if chebyshev(a, b) <= 1 {
		return true
	}
	if g.fogged() {
		// (視界不良: next to it only.)
		return false
	}
	l := g.Level
	if i := l.RoomAt(a); i >= 0 && l.Rooms[i].Faces(b) {
		return true
	}
	i := l.RoomAt(b)
	return i >= 0 && l.Rooms[i].Faces(a)
}

// monstersAct lets every monster act, as many times as its speed allows.
func (g *Game) monstersAct() {
	g.sayWoken(g.wakeSets()...)
	// A copy: monsters may die while others act.
	for _, m := range slices.Clone(g.Monsters) {
		if m.waits {
			m.waits = false
			continue
		}
		for range m.States.actions(m.Speed.actions(g.Turn), g.Turn) {
			if g.Over != "" || !slices.Contains(g.Monsters, m) {
				break
			}
			from := m.Pos
			attacked := g.act(m)
			if t := g.TrapAt(m.Pos); t != nil && m.Pos != from && g.enemySetsOff(m, t) && slices.Contains(g.Monsters, m) {
				g.monsterWalksOn(m, t)
			}
			if attacked && m.Speed == SpeedMoveDouble {
				break
			}
		}
		// (Out of the トラばさみ: a sleep to come is a sleep.)
		m.snared = m.snared && m.Asleep > 0
	}
}

// act is one action of m: attack a foe next to it, or step toward where it
// is heading. It says whether m attacked.
func (g *Game) act(m *Monster) bool {
	// (The turns an ally of 物忘れ or 荒らし left it: allyBlowTraits.)
	m.lost, m.muted = max(m.lost-1, 0), max(m.muted-1, 0)
	if acted, hit := g.actState(m); acted {
		return hit
	}
	if g.unseenBy(m) {
		return g.actUnseen(m)
	}
	if g.holdDrain(m); g.Over != "" {
		return true
	}
	if acted, hit := g.actPlan(m); acted {
		return hit
	}
	if g.attackNext(m) || g.reachAbility(m) {
		return true
	}
	g.head(m)
	return false
}

// actState is the action of m in a state that decides it: a calm
// shopkeeper, a monster about to explode, dozing, held, in a web,
// confused, blind, an ally, ぞわぞわ, the player on a sanctuary, or a step
// at random. It says whether m acted so, and whether it attacked.
func (g *Game) actState(m *Monster) (acted, hit bool) {
	switch {
	case m.Keeper && !m.Angry:
		g.actKeeper(m)
		return true, false
	case m.Fused && g.explodes(m):
		g.explode(m)
		return true, true
	case m.tripped:
		// (Tripped by the staff of 転び: it gets up.)
		m.tripped = false
		return true, false
	case m.Dozing:
		g.stir(m)
		return true, false
	case g.held(m):
		if m.Ally {
			g.holdDrain(m)
		}
		return true, g.actHeld(m)
	case m.Webbed > 0:
		g.actWebbed(m)
		return true, false
	case m.Confused > 0:
		return true, g.actConfused(m)
	case m.Blind > 0:
		g.actBlind(m)
		return true, false
	case m.Ally:
		return true, g.actAlly(m)
	case m.Zowa > 0:
		return true, g.actZowa(m)
	case g.sanctuary(g.Player):
		return true, g.actSanctuary(m)
	}
	return g.erratic(m), false
}

// actPlan is the action of m by its abilities, before it fights: flee,
// help another, summon one, set a trap, hunt in a pack, or go for an item to throw.
// It says whether m acted so, and whether it attacked.
func (g *Game) actPlan(m *Monster) (acted, hit bool) {
	if m.Fled && g.flee(m) {
		return true, false
	}
	if _, ok := m.ability(AbilityFlee); ok && g.sees(m.Pos, g.Player) && g.flee(m) {
		return true, false
	}
	if g.support(m) || g.summon(m) {
		return true, false
	}
	if a, ok := m.ability(AbilityTrap); ok && chebyshev(m.Pos, g.Player) > 1 && m.trapsSet.on(g.Depth) < trapsHidden && g.rng.IntN(100) < a.Values[0] && g.setTrap(m) {
		m.trapsSet.add(g.Depth)
		return true, false
	}
	if acted, hit := g.hunt(m); acted {
		return true, hit
	}
	if p, ok := g.itemToThrow(m); ok {
		// An urchin goes for the items it sees before the player.
		m.target, m.hasTarget = p, true
		if g.stepToward(m, p) {
			return true, false
		}
	}
	return false, false
}

// attackNext attacks the player next to m first (or does what m does
// instead of a blow), then an ally next to it that it sees (not one
// made unseen). It says whether m attacked.
func (g *Game) attackNext(m *Monster) bool {
	for _, d := range around {
		if m.Pos.Add(d) == g.Player && m.strikes(g, d) {
			// (Where it saw the player last, to follow its footprints
			// from.)
			m.target, m.hasTarget, m.tracking = g.Player, true, true
			if !g.insteadOfBlow(m) {
				g.hitPlayer(m)
			}
			return true
		}
	}
	return g.attackAlly(m)
}

// attackAlly attacks an ally next to m that it sees (not one made
// unseen). It says whether m attacked.
func (g *Game) attackAlly(m *Monster) bool {
	for _, d := range around {
		// (An unseen ally (透明) it does not find: Shougo 2026-12-21.)
		// (Nor one of 擬態 yet to be found out, nor one in rock unless it
		// goes through rock itself: Shougo 2026-12-21.)
		if f := g.MonsterAt(m.Pos.Add(d)); f != nil && f.Ally && !f.Invisible && !f.posing && m.strikes(g, d) && g.strikesAt(m, f) {
			g.hitMonster(m, f)
			return true
		}
	}
	return false
}

// insteadOfBlow is what m next to the player does instead of a blow, by
// its abilities, tried in this order: steal, rot, suck in, curse, make
// forget, make hungry, warp, ruin, bring a state, rust. It says whether m
// did one.
func (g *Game) insteadOfBlow(m *Monster) bool {
	if a, ok := m.ability(AbilitySteal); ok && g.thieve(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityRot); ok && g.spoil(m, a) {
		return true
	}
	if g.suck(m) {
		return true
	}
	if a, ok := m.ability(AbilityCurse); ok && g.curser(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityForget); ok && g.forgetBy(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityStrip); ok && g.stripBy(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityHunger); ok && g.starve(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityWarp); ok && g.warpBy(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityRuin); ok && g.ruin(m, a) {
		return true
	}
	if a, ok := m.ability(AbilityAfflict); ok && g.afflictBy(m, a) {
		return true
	}
	// (A rusting one never attacks.)
	a, ok := m.ability(AbilityRust)
	return ok && g.rustBy(m, a)
}

// head steps m toward where it is heading: the player it knows of, the
// player's footprints when it lost sight of the player, or a tile of a
// random room it wanders to.
func (g *Game) head(m *Monster) {
	if _, sense := m.ability(AbilitySense); m.Hunter || sense || g.sees(m.Pos, g.Player) || g.wears(EffectCall) {
		m.target, m.hasTarget = g.Player, true
		m.tracking = true
	} else if p, ok := g.followFootprints(m); ok {
		m.target, m.hasTarget = p, true
	} else if f := g.setLead(m); f != nil && (chebyshev(m.Pos, f.Pos) > 2 || f.tracking) {
		// Keep to its set.
		m.target, m.hasTarget = f.Pos, true
	} else if !m.hasTarget || m.Pos == m.target {
		// Wander: head to a tile of a random room.
		m.target, m.hasTarget = g.wanderTarget(), true
	}
	if m.target == g.Player && g.alignStep(m) {
		return
	}
	if !g.stepToward(m, m.target) && !g.sees(m.Pos, g.Player) {
		// Stuck: go somewhere else next time.
		m.hasTarget = false
	}
}

// actAlly is one action of an ally: heal (AbilityHeal), step into rock
// next to an enemy (ふらふら: allyIntoWall), attack an enemy next to it (or
// do what it does instead of a blow), pray, use an ability on an enemy
// from afar (allyReach) or a bolt that helps on a friend (allyHelp), then
// as it was told: follow the player (and go to an enemy near it:
// allyJoinReach), go where it likes, or wait. It says whether the ally
// attacked; one that did is found out (擬態: posing).
func (g *Game) actAlly(m *Monster) bool {
	attacked := g.allyActs(m)
	if attacked {
		// (Found out by the enemies: 擬態.)
		m.posing = false
	}
	return attacked
}

// allyActs is the action of actAlly; it says whether the ally attacked.
func (g *Game) allyActs(m *Monster) bool {
	g.holdDrain(m)
	if g.allyHeal(m) {
		return false
	}
	if g.allyIntoWall(m) {
		return false
	}
	if g.allyStrike(m) {
		return true
	}
	if g.pray(m) {
		return false
	}
	if g.allyReach(m) {
		return true
	}
	if g.allyHelp(m) || g.allySetTrap(m) {
		return false
	}
	switch m.order() {
	case OrderWait:
	case OrderFree:
		// Where it likes: to an enemy it sees, else wandering.
		if f := g.allyTarget(m); f != nil {
			m.target, m.hasTarget = f.Pos, true
		} else if !m.hasTarget || m.Pos == m.target {
			m.target, m.hasTarget = g.wanderTarget(), true
		}
		if !g.allyStep(m, m.target) {
			m.hasTarget = false
		}
	default:
		if g.dodgeLines(m) {
			return false
		}
		// An enemy near the player: to it, to fight at its side.
		if f := g.allyTarget(m); f != nil && chebyshev(f.Pos, g.Player) <= allyJoinReach && g.allyStep(m, f.Pos) {
			return false
		}
		// One at the mouth of the room with another behind it that
		// cannot pass: out of its way.
		if g.makeWay(m) {
			return false
		}
		if chebyshev(m.Pos, g.Player) > 1 && !g.allyStep(m, g.Player) {
			g.overtake(m)
		}
	}
	return false
}

// allyStrike is the ally m attacking an enemy next to it (or doing what it
// does instead of a blow); it says whether it did. An enemy in rock is
// reached by any ally that goes through rock (strikesAt), past a corner
// too, and by no other.
func (g *Game) allyStrike(m *Monster) bool {
	for _, d := range around {
		if f := g.MonsterAt(m.Pos.Add(d)); f != nil && f.hostile() && g.strikesAt(m, f) && (g.clearFrom(m.Pos, d) || g.inRock(f)) {
			if !g.allyInstead(m, f) && !g.allyDrainLevel(m, f) {
				g.hitMonster(m, f)
			}
			return true
		}
	}
	return false
}

// allyJoinReach is how near the player an enemy an ally that follows
// sees is for it to go to it, and not only wait for it to come (Shougo
// 2026-12-21, stronger allies: they were about three times the enemies
// of their floor but made 9% of the kills; careful bot, 仲間の洞窟 15F,
// 400 runs: 158 cleared, reach 1 172, 2 181, 3 174, 5 171).
const allyJoinReach = 2

// dodgeLines steps the ally m that follows off the lines of the enemies
// that charge, pull or shoot from afar (as the bots keep off them,
// Shougo 2026-12-01), to a tile next to it off them and near the player;
// it says whether it stepped.
func (g *Game) dodgeLines(m *Monster) bool {
	var enemies []*Monster
	for _, f := range g.Monsters {
		if f.hostile() && !f.Dozing && chebyshev(f.Pos, m.Pos) > 1 {
			enemies = append(enemies, f)
		}
	}
	lines := linesOf(g, enemies)
	if !lines[m.Pos] || m.still() {
		return false
	}
	for _, d := range around {
		p := m.Pos.Add(d)
		if lines[p] || chebyshev(p, g.Player) > 2 || !g.passable(m, p) || g.occupied(p) || !g.clearFrom(m.Pos, d) {
			continue
		}
		m.Pos = p
		return true
	}
	return false
}

// allyTarget returns the enemy the free ally m goes for: the nearest awake
// one it sees (it lets sleeping ones sleep), not one in rock out of its
// reach.
func (g *Game) allyTarget(m *Monster) *Monster {
	var best *Monster
	for _, f := range g.Monsters {
		if !f.hostile() || f.Dozing || !g.sees(m.Pos, f.Pos) || !g.strikesAt(m, f) {
			continue
		}
		if best == nil || chebyshev(f.Pos, m.Pos) < chebyshev(best.Pos, m.Pos) {
			best = f
		}
	}
	return best
}

// wanderTarget returns a random tile of a random room.
func (g *Game) wanderTarget() Point {
	var rooms []Room
	for _, r := range g.Level.Rooms {
		if !r.Dummy {
			rooms = append(rooms, r)
		}
	}
	r := rooms[g.rng.IntN(len(rooms))]
	return Point{r.X + g.rng.IntN(r.W), r.Y + g.rng.IntN(r.H)}
}

// castReach is how far m reaches the player along its lines from afar:
// staffs (AbilityMagic), arrows (AbilityShoot), throwing (AbilityThrow),
// a breath that wants a line (its reach 0); the most of them, if any.
func castReach(m *Monster) (int, bool) {
	reach, ok := 0, false
	for _, name := range []AbilityName{AbilityMagic, AbilityShoot, AbilityThrow} {
		if a, has := m.ability(name); has {
			reach, ok = max(reach, a.Values[0]), true
		}
	}
	for _, name := range []AbilityName{AbilityBreath, AbilityFrost, AbilityVenom} {
		if a, has := m.ability(name); has && a.Values[0] == 0 {
			reach, ok = max(reach, maxReach), true
		}
	}
	return reach, ok
}

// alignStep is m, a monster that reaches the player along its lines
// (castReach: staffs, arrows, a breath) and sees it off them, stepping
// onto one of them within its reach, to wave, shoot or breathe next turn
// (Shougo 2026-12-06: it only came nearer): the step nearest the player,
// not next to it. It says whether it moved.
func (g *Game) alignStep(m *Monster) bool {
	reach, ok := castReach(m)
	if !ok || m.still() || !g.sees(m.Pos, g.Player) {
		return false
	}
	if _, _, ok := g.lineTo(m.Pos, g.Player, reach); ok {
		return false
	}
	dist := g.distances(g.Player, m.swims())
	best, bestDist := Point{}, -1
	for _, d := range around {
		p := m.Pos.Add(d)
		i, ok := g.index(p)
		if !ok || dist[i] < 0 || g.occupied(p) || !g.clearFrom(m.Pos, d) || !g.passable(m, p) {
			continue
		}
		if _, _, ok := g.lineTo(p, g.Player, reach); !ok || !g.sees(p, g.Player) {
			continue
		}
		if bestDist < 0 || dist[i] < bestDist {
			best, bestDist = p, dist[i]
		}
	}
	if bestDist < 0 {
		return false
	}
	m.Pos = best
	return true
}

// stepToward moves m one step along a shortest way to to, around other
// creatures; it says whether it moved. Of the steps as short, it takes
// the one nearest to as the crow flies (Shougo 2026-12-06: the first of
// them went aside, and looked astray).
func (g *Game) stepToward(m *Monster, to Point) bool {
	if m.still() {
		return false
	}
	if g.knightStep(m, to) || g.throughWalls(m, to) {
		return true
	}
	p, ok := g.stepFor(m, to)
	if ok {
		m.Pos = p
	}
	return ok
}

// stepFor is the step of stepToward without the knight's moves and the
// steps through walls: where m goes on a shortest way to to, around other
// creatures, if anywhere (the bots ask it, to lure a monster onto a trap).
func (g *Game) stepFor(m *Monster, to Point) (Point, bool) {
	dist := g.distances(to, m.swims())
	best, bestDist := Point{}, -1
	here, ok := g.index(m.Pos)
	if !ok || dist[here] < 0 {
		return Point{}, false
	}
	for _, d := range around {
		p := m.Pos.Add(d)
		i, ok := g.index(p)
		if !ok || dist[i] < 0 || dist[i] >= dist[here] || g.occupied(p) || !g.clearFrom(m.Pos, d) || !g.passable(m, p) {
			continue
		}
		if bestDist < 0 || dist[i] < bestDist || dist[i] == bestDist && crow(p, to) < crow(best, to) {
			best, bestDist = p, dist[i]
		}
	}
	return best, bestDist >= 0
}

// crow is the square of the distance from a to b as the crow flies.
func crow(a, b Point) int {
	v := b.Sub(a)
	return v.X*v.X + v.Y*v.Y
}

// distances returns the number of steps from every tile to to (-1 where it
// cannot be reached), by the walkable tiles (and the water, for one that
// swims), diagonals around corners left out; creatures are not obstacles. The tiles alone decide it, so it is
// kept while they stay the same (the monsters going for the player, or
// wandering to the same tile, ask again and again): not to be changed by
// the caller.
func (g *Game) distances(to Point, swim bool) []int {
	c := &g.distCache
	if c.level != g.Level || c.version != g.Level.version || len(c.dist) >= maxDistances {
		*c = distCache{level: g.Level, version: g.Level.version, dist: map[distKey][]int{}}
	}
	k := distKey{to, swim}
	if dist, ok := c.dist[k]; ok {
		return dist
	}
	dist := g.workOutDistances(to, swim)
	c.dist[k] = dist
	return dist
}

// distKey is what distances are kept by: where they lead, and whether
// over water.
type distKey struct {
	to   Point
	swim bool
}

// distCache keeps the distances on a level, as its tiles are, by where
// they lead.
type distCache struct {
	level   *Level
	version int
	dist    map[distKey][]int
}

// maxDistances is how many distances distCache keeps at most (each is as
// big as the level): past it, it starts again.
const maxDistances = 64

// workOutDistances is distances, worked out.
func (g *Game) workOutDistances(to Point, swim bool) []int {
	l := g.Level
	dist := make([]int, len(l.Tiles))
	for i := range dist {
		dist[i] = -1
	}
	start, ok := g.index(to)
	if !ok {
		return dist
	}
	dist[start] = 0
	// The tiles reached, by index, in the order they are reached: the
	// queue of the search, kept for the next search (it is asked at every
	// step of the player).
	queue := append(g.distQueue[:0], start)
	steps, offsets := l.steps(), aroundOffsets(l.W)
	for n := 0; n < len(queue); n++ {
		pi := queue[n]
		m := steps[pi]
		for k := range around {
			if m&(1<<k) == 0 {
				continue
			}
			qi := pi + offsets[k]
			if dist[qi] >= 0 {
				continue
			}
			if t := l.Tiles[qi]; !(t.Walkable() || swim && t == TileWater) {
				continue
			}
			dist[qi] = dist[pi] + 1
			queue = append(queue, qi)
		}
	}
	g.distQueue = queue
	return dist
}

// hitRateOf is the chance (%) a blow of m hits the player, less with a
// shield of 見切り.
func (g *Game) hitRateOf(m *Monster) int {
	return int(math.Round(float64(g.Dungeon.Rules.monsterHitRate(m)) * (1 - g.sealShare(SealDodge))))
}

// hitPlayer is an attack of m on the player.
func (g *Game) hitPlayer(m *Monster) {
	r := g.Dungeon.Rules
	name := g.seenName(m)
	// (Hit or missed, the message tells the player.)
	m.struckOn = g.Turn + 1
	if a, ok := m.ability(AbilityLevelDrain); ok && g.rng.IntN(100) < a.Values[0] {
		// Its special attack, instead of the blow: it never misses.
		g.sayf("%sは経験を吸い取った！", name)
		g.levelDown(a.Values[1])
		return
	}
	if !hits(g.rng, g.hitRateOf(m)) {
		if g.sealShare(SealDodge) > 0 {
			g.useSeal(SealDodge)
		}
		g.sayf("%sの攻撃は外れた。", name)
		return
	}
	if a, ok := m.ability(AbilityDrain); ok && g.rng.IntN(100) < a.Values[0] {
		if g.drainPlayer(m, name, a.Values[1]); g.Over == "" {
			g.holdBy(m)
		}
		return
	}
	if m.Whiff > 0 {
		g.sayf("%sの攻撃は空振りした。", name)
		return
	}
	base := damage(g.rng, m.Attack, g.Defense(), r)
	if m.Rage > 0 {
		base = base * rageRate / 100
	}
	n := g.cushioned(g.weakened(g.criticalOn(m, base)))
	g.HP -= n
	g.flashHurt(n)
	g.blows++
	g.blowHP += min(n, n+g.HP)
	g.sayf("%sの攻撃。%dのダメージ。", name, n)
	g.event("hurt %d %s", n, m.Def.ID)
	if g.HP <= 0 {
		g.HP = 0
		g.slain(m)
		return
	}
	g.holdBy(m)
	if a, ok := m.ability(AbilityPoison); ok && g.rng.IntN(100) < a.Values[0] && !g.poisonWarded() {
		g.say("毒が回った。")
		g.loseStrength(a.Values[1])
		g.loseMaxStrength(a.Values[2])
	}
	if back := g.counter(n); back > 0 {
		g.say("反撃した！")
		g.hurt(m, back)
	}
}

// drainPlayer is a blow of m (named name) that drains n HP of the player
// (AbilityDrain), defense aside, and heals m as much as it took.
func (g *Game) drainPlayer(m *Monster, name string, n int) {
	n = min(g.weakened(n), g.HP)
	g.HP -= n
	g.flashHurt(n)
	m.HP = min(m.HP+n, m.MaxHP)
	g.sayf("%sにHPを%d吸い取られた。", name, n)
	g.event("hurt %d %s", n, m.Def.ID)
	if g.HP <= 0 {
		g.HP = 0
		g.slain(m)
	}
}

// hitMonster is an attack of a monster on another (an ally and an enemy).
func (g *Game) hitMonster(a, m *Monster) {
	asleep := m.asleep()
	m.Dozing = false
	shown := g.sees(g.Player, a.Pos) || g.sees(g.Player, m.Pos)
	r := g.Dungeon.Rules
	if !hits(g.rng, evaded(r.monsterHitRate(a), m, asleep)) {
		if shown {
			g.sayf("%sの攻撃は外れた。", a.called())
		}
		return
	}
	if d, ok := a.ability(AbilityDrain); ok && g.rng.IntN(100) < d.Values[0] {
		g.drainMonster(a, m, d.Values[1])
		return
	}
	if a.Whiff > 0 {
		if shown {
			g.sayf("%sの攻撃は空振りした。", a.called())
		}
		return
	}
	base := damage(g.rng, a.Attack, m.Defense, r)
	if a.Rage > 0 {
		// (Angry, as on the player: an ally made angry by a staff hits
		// harder too.)
		base = base * rageRate / 100
	}
	base = base * g.packRate(a, m) / 100
	n, _ := g.critical(a, base, shown)
	n = g.harm(m, n)
	m.lose(n)
	if shown {
		g.sayf("%sは%sに%dのダメージ。", a.called(), m.called(), n)
	}
	if m.HP > 0 {
		g.wounded(m)
		g.holdMonster(a, m)
		if a.Ally {
			g.allyBlow(a, m)
			g.allyBlowTraits(a, m)
		} else if m.Ally {
			g.allySplit(m)
		}
	}
	if m.Ally && !a.Ally && n > 0 {
		g.allyBurn(m, a, n)
	}
	if m.HP <= 0 {
		g.kill(m, a, false, shown)
	}
}

// drainMonster is a taking n HP of the monster m, defense aside, and
// healed as much as it took.
func (g *Game) drainMonster(a, m *Monster, n int) {
	shown := g.sees(g.Player, a.Pos) || g.sees(g.Player, m.Pos)
	n = min(g.harm(m, n), max(m.HP, 0))
	m.lose(n)
	a.HP = min(a.HP+n, a.MaxHP)
	if shown {
		g.sayf("%sは%sのHPを%d吸い取った。", a.called(), m.called(), n)
	}
	g.stands(m, a, false, shown)
}

// barren says whether the enemy m gives no EXP for having come late.
func (m *Monster) barren() bool {
	return m.Spawned && !m.Early
}

// kill is the monster m defeated: by the player (byPlayer), by the
// monster by, or by nothing (by nil: a bump after a blow of no one). It
// leaves the floor and says so (by a monster, only if shown); the EXP of
// an enemy goes to the player and the allies when the player or an ally
// defeats it; what a thief stole falls; a monster of the floors that
// defeats another ranks up. Every death of a monster comes here.
func (g *Game) kill(m, by *Monster, byPlayer, shown bool) {
	if g.revival(m) || g.revive(m) {
		return
	}
	g.leaves(m, leftDead)
	g.remove(m)
	// (Not an ally: its trap would be the player's to step on,
	// 2026-12-21.)
	if _, ok := m.ability(AbilityTrap); ok && !m.Ally {
		g.setTrap(m)
	}
	if byPlayer {
		g.sayf("%sを倒した。", m.called())
		if m.barren() && !m.Keeper && m.EXP > 0 {
			// (Claude's playtests, 2026-12-24: 110 HP fought down for
			// nothing, without a word.)
			// (Once a floor in full: half of the enemies defeated came
			// later, 250 times the same line.)
			first := g.noEXPDepth != g.Depth
			g.noEXPDepth = g.Depth
			if !first {
				g.say("経験値なし。")
			} else if m.Called || len(m.stolen) > 0 || len(m.belly) > 0 {
				g.say("後から湧いた敵なので、経験値はない。")
			} else {
				g.say("後から湧いた敵なので、経験値も落とし物もない。")
			}
		}
	} else if shown {
		g.sayf("%sは倒れた。", m.called())
	}
	if !m.Ally && (byPlayer || by != nil && by.Ally) {
		g.defeated(m)
	}
	if m.Ally {
		g.lostAlly(m, "縛りを破った（%sが倒れた）")
	}
	g.dropStolen(m)
	g.dropBelly(m)
	if by != nil && !byPlayer && !m.splitOff {
		g.rankUpBy(by, shown)
	}
}

// defeated is an enemy defeated by the player or an ally: its EXP goes,
// whole, to the player and to every ally. Spawned monsters give nothing,
// but those called by 魔物呼び drop items.
func (g *Game) defeated(m *Monster) {
	g.Kills++
	g.event("kill %s", m.Def.ID)
	// A thief drops what it stole instead (even one spawned).
	stole := len(m.stolen) > 0
	g.dropStolen(m)
	if m.Called && !stole {
		g.dropFrom(m)
	}
	if m.barren() || m.EXP == 0 {
		return
	}
	if !m.Spawned && !stole && !m.robbed {
		g.dropFrom(m)
	}
	g.experience(m)
}

// experience is the EXP of the enemy m, defeated or gone down a shared pit:
// whole, to the player and to every ally.
func (g *Game) experience(m *Monster) {
	g.EXP += g.happy(m.EXP)
	g.levelUps()
	for _, a := range g.Monsters {
		if !a.Ally {
			continue
		}
		g.allyGains(a, m.EXP)
	}
}

// allyGains gives the ally a exp EXP, and the levels they bring.
func (g *Game) allyGains(a *Monster, exp int) {
	a.Gained += exp
	growth := g.Dungeon.Growth[a.Def.Growth]
	for a.Level-1 < len(growth) && a.Gained >= growth[a.Level-1].EXP {
		a.grow(growth[a.Level-1])
		g.sayf("%sはレベル%dに上がった。", a.called(), a.Level)
	}
}

// grow raises the ally a a level, to gr of its growth table.
func (a *Monster) grow(gr GrowthRow) {
	a.Level++
	a.MaxHP += gr.HP
	a.HP += gr.HP
	a.Attack += gr.Attack
	a.Defense += gr.Defense
}

// canRankUp says whether rankUp makes m stronger: its family has a rank
// above, or it is of the last one and goes beyond it.
func (g *Game) canRankUp(m *Monster) bool {
	return m.Rank >= maxRank || g.Dungeon.nextRank(m.Def) != nil
}

// rankUp makes m the kind of its family one rank above, if there is one,
// its HP in proportion; one of the last rank goes beyond it (overRank). Its EXP stays what it was worth.
func (g *Game) rankUp(m *Monster) {
	next := g.Dungeon.nextRank(m.Def)
	if next == nil {
		g.overRank(m)
		return
	}
	m.Def, m.Name, m.Rank, m.Speed, m.Enraged = next, next.Name, next.Rank, next.Speed, false
	m.HP = max(m.HP*next.HP/m.MaxHP, 1)
	m.MaxHP, m.Attack, m.Defense, m.Deep, m.risen = next.HP, next.Attack, next.Defense, 0, 0
	m.poisoned = 0
	m.rise()
	g.deepen(m)
}

// wakeShare is the chance, a percent, that a monster asleep wakes as the
// player enters or leaves its room, and on its turn next to the player
// (Shougo, 2026-11-24), unless its kind says (MonsterDef.WakeEnter,
// WakeNear). An attack always wakes it.
const wakeShare = 50

// wake is the player entering or leaving the room i: each monster asleep
// there wakes by wakeShare (those of a monster house as their house
// says: house.go). It returns those woken, for sayWoken.
func (g *Game) wake(i int) []*Monster {
	if i < 0 {
		return nil
	}
	var woken []*Monster
	r := g.Level.Rooms[i]
	quiet := g.wears(EffectStealth)
	for _, m := range g.Monsters {
		if !r.Contains(m.Pos) || !m.Dozing {
			continue
		}
		if quiet && !m.House {
			// It would have woken it maybe.
			g.use(EffectStealth)
		}
		if m.House || !quiet && g.rng.IntN(100) < m.Def.WakeEnter {
			m.Dozing = false
			woken = append(woken, m)
		}
	}
	return append(woken, g.wakeSets()...)
}

// sayWoken tells which of ms, monsters that dozed until now, the player
// sees awake: their color alone was easy to miss (told by a player,
// Shougo 2026-12-31). Several at once, only how many (a monster house).
func (g *Game) sayWoken(ms ...*Monster) {
	var first *Monster
	n := 0
	for _, m := range ms {
		if !m.hostile() || !g.Visible(m.Pos) || g.hidden(m) {
			continue
		}
		if n++; n == 1 {
			first = m
		}
	}
	switch {
	case n == 1:
		g.sayf("%sが目を覚ました！", first.called())
	case n > 1:
		g.sayf("敵が%d体、目を覚ました！", n)
	}
}

func (g *Game) remove(m *Monster) {
	g.Monsters = slices.DeleteFunc(g.Monsters, func(x *Monster) bool { return x == m })
	if m.Keeper && g.Shop != nil {
		g.Shop.Keepers = slices.DeleteFunc(g.Shop.Keepers, func(x *Monster) bool { return x == m })
		if len(g.Shop.Keepers) == 0 {
			g.closeShop()
		}
	}
}

// leakChance is the chance (%) a turn that a bracelet of drops (垂れ流し)
// lets an item of the player fall at its feet (Shougo: 10%, one item;
// 5% from 2026-12-13, for the bracelet to be of use).
const leakChance = 5

// leak is the player, wearing a bracelet of drops, letting an item fall
// at its feet now and then: one carried, not equipped nor for sale.
func (g *Game) leak() {
	if !g.wears(EffectDrops) || g.scented(EffectIncenseWatch) || g.rng.IntN(100) >= leakChance {
		return
	}
	var its []*Item
	for _, it := range g.Inventory {
		if !it.Equipped && !it.ForSale {
			its = append(its, it)
		}
	}
	if len(its) == 0 {
		return
	}
	it := its[g.rng.IntN(len(its))]
	g.Inventory = slices.DeleteFunc(g.Inventory, func(x *Item) bool { return x == it })
	g.use(EffectDrops)
	g.sayf("%sを落としてしまった。", g.Name(it))
	g.land(it, g.Player)
}

// leakGold is the player, wearing a bracelet of gold drops (金垂れ流し),
// letting some of its money fall at its feet now and then (leakChance),
// as a pile: at random between the strength of the bracelet in % of the
// money and the most of a pile on the floor (goldPile; Shougo
// 2026-12-16), no more than the money. Walked on, it goes back to the
// purse; picked up, it is carried, to throw.
func (g *Game) leakGold() {
	b := g.bracelet(EffectGoldLeak)
	if b == nil || g.Gold == 0 || g.scented(EffectIncenseWatch) || g.rng.IntN(100) >= leakChance {
		return
	}
	_, most := goldPile(g.Depth)
	least := min(max(g.Gold*b.Def.Strength/100, 1), most)
	it := g.money(min(between(g.rng, least, most), g.Gold))
	if it == nil {
		return
	}
	g.Gold -= it.Amount
	g.use(EffectGoldLeak)
	g.sayf("%dG を落としてしまった。", it.Amount)
	g.land(it, g.Player)
}

// dropRate is the chance (%) of a drop, rate by the monster or the rule,
// with the bracelet worn: more with one of drops (垂れ流し).
func (g *Game) dropRate(rate int) int {
	if b := g.bracelet(EffectDrops); b != nil && rate > 0 {
		g.use(EffectDrops)
		return min(rate*(100+b.Def.Strength)/100, 100)
	}
	return rate
}

// dropFrom is m, killed by the player, dropping an item by chance where
// it fell: as its kind says (monsters.txt 落とし物), or by the dungeon's
// rule (an item of the floor's item table).
func (g *Game) dropFrom(m *Monster) {
	d := g.Dungeon
	what, rate := DropItem, d.Rules.DropRate
	if m.Def.Drop != nil {
		what, rate = m.Def.Drop.What, m.Def.Drop.Rate
	}
	rate = g.dropRate(rate)
	if what == DropNone || rate == 0 || g.rng.IntN(100) >= rate {
		return
	}
	if it := m.loot; it != nil {
		// A mimic: the item it looked like (the shop's, in the shop).
		it.ForSale = it.ForSale && g.inShop(m.Pos)
		g.land(it, m.Pos)
		return
	}
	g.dropAt(what, m.Pos)
}

// dropAt makes an item of what a monster drops (an item of the floor's
// table, money, a category or an item of its own) fall on p.
func (g *Game) dropAt(what string, p Point) {
	d := g.Dungeon
	var def *ItemDef
	switch what {
	case DropItem:
		def = d.ItemTable(d.counts(g.Depth).ItemTable).pick(g.rng, d, g.Depth)
	case DropMoney:
		for _, it := range d.Items {
			if it.Category == CategoryMoney {
				def = it
				break
			}
		}
	default:
		if c := Category(what); slices.Contains(categories, c) {
			def = d.ItemTable(d.counts(g.Depth).ItemTable).pickOf(g.rng, d, g.Depth, c)
		} else {
			def = d.Item(what)
		}
	}
	if def == nil {
		return
	}
	it := g.newItemOf(g.rng, def, p)
	g.land(it, p)
	if it.Relic > 0 && g.Visible(p) {
		g.say("何かが光った！")
	}
}

// levelUps raises the player's level as far as its EXP goes.
func (g *Game) levelUps() {
	growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]
	for g.PlayerLevel-1 < len(growth) && g.EXP >= growth[g.PlayerLevel-1].EXP {
		gr := growth[g.PlayerLevel-1]
		g.PlayerLevel++
		g.MaxHP += gr.HP
		g.HP += gr.HP
		g.event("level %d", g.PlayerLevel)
		g.sayf("主はレベル%dに上がった。", g.PlayerLevel)
	}
}

// levelUp raises the player one level (しあわせ草): its EXP becomes the
// least of the next level; at the top, nothing.
func (g *Game) levelUp() {
	growth := g.Dungeon.Growth[g.Dungeon.Rules.Growth]
	if g.PlayerLevel-1 >= len(growth) {
		g.say("何も起こらなかった。")
		return
	}
	g.EXP = max(g.EXP, growth[g.PlayerLevel-1].EXP)
	g.levelUps()
}

// strikes says whether m can hit the one next to it the way d: not
// around a corner of rock, nor from the rock; one that goes through rock
// (AbilityWalls) from anywhere (Shougo 2026-12-04).
func (m *Monster) strikes(g *Game, d Point) bool {
	if _, ok := m.ability(AbilityWalls); ok {
		return true
	}
	return g.clearFrom(m.Pos, d) && g.Level.At(m.Pos).Open()
}
