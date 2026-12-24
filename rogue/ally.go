package rogue

import (
	"fmt"
	"slices"
)

// Order is what the player told an ally to do.
type Order string

// The orders of an ally. It follows until told otherwise.
const (
	// OrderFollow: stay with the player, and fight the enemies that come
	// next to the ally or near the player (allyJoinReach).
	OrderFollow Order = "ついてきて"
	// OrderFree: go where it likes, and fight the enemies it sees.
	OrderFree Order = "自由に"
	// OrderWait: stay where it is, and fight the enemies next to it.
	OrderWait Order = "待って"
)

// orders are the orders, as the prompt lists them, then 別れる (part).
var orders = []Order{OrderFollow, OrderFree, OrderWait}

// orderTexts say what an ally does told each (Claude's playtest,
// 2026-12-24: only the help did).
var orderTexts = map[Order]string{
	OrderFollow: phrase("そばについて来て、近くの敵と戦う"),
	OrderFree:   phrase("歩き回って、見つけた敵と戦う"),
	OrderWait:   phrase("その場を動かず、隣に来た敵と戦う"),
}

// partChoice is the choice of the prompt of orders that parts with the
// ally: it leaves the dungeon (Shougo 2026-12-01).
const partChoice = "別れる"

// promptOrder asks what to tell an ally.
const promptOrder = "order"

// order returns what m was told (OrderFollow at first).
func (m *Monster) order() Order {
	if m.Order == "" {
		return OrderFollow
	}
	return m.Order
}

// allies returns the allies on the floor.
func (g *Game) allies() []*Monster {
	var as []*Monster
	for _, m := range g.Monsters {
		if m.Ally {
			as = append(as, m)
		}
	}
	return as
}

// askOrder asks what to tell the ally m (the one it follows now is
// marked), under the title status (its status, as looking tells it),
// unless the player's mouth is sealed.
func (g *Game) askOrder(m *Monster, status string) {
	if m.splitOff {
		g.sayf("%sは言うことを聞かない。", m.Name)
		return
	}
	if g.Sealed {
		g.say("口が封じられていて命令できない。")
		return
	}
	p := &Prompt{Title: status, kind: promptOrder}
	for _, o := range orders {
		c := string(o)
		if o == m.order() {
			c = trf("%s [今]", c)
		}
		p.Choices = append(p.Choices, trf("%s：%s", tr(c), tr(orderTexts[o])))
	}
	if len(g.orderable()) > 1 {
		p.Choices = append(p.Choices, tr("全員に命令する"))
	}
	p.Choices = append(p.Choices, trf("%s：%s", tr(partChoice), tr("ダンジョンから去る（戻ってこない）")))
	g.Prompt = p
	g.ordered = m
}

// orderable are the allies on the floor that take orders.
func (g *Game) orderable() []*Monster {
	return slices.DeleteFunc(g.allies(), func(m *Monster) bool { return m.splitOff })
}

// promptOrderAll asks what to tell all the allies.
const promptOrderAll = "order all"

// askOrderAll asks what to tell all the allies of the floor, in sight or
// not (Claude's playtest, 2026-12-24: nine keys to tell three of them, and
// no way to call back one out of sight; Shougo), unless the player's
// mouth is sealed.
func (g *Game) askOrderAll() {
	if !g.mayOrder() {
		return
	}
	p := &Prompt{Title: phrase("仲間の全員に、何と伝える？"), kind: promptOrderAll}
	for _, o := range orders {
		p.Choices = append(p.Choices, trf("%s：%s", tr(string(o)), tr(orderTexts[o])))
	}
	g.Prompt = p
}

// mayOrder says whether there is an ally to give orders to, and the
// player can; it tells why not.
func (g *Game) mayOrder() bool {
	switch {
	case len(g.orderable()) == 0:
		g.say("命令できる仲間がいない。")
		return false
	case g.Sealed:
		g.say("口が封じられていて命令できない。")
		return false
	}
	return true
}

// orderAll tells all the allies of the floor the order o, at no turn.
func (g *Game) orderAll(o Order) {
	if !g.mayOrder() {
		return
	}
	for _, m := range g.orderable() {
		m.Order, m.hasTarget = o, false
	}
	g.sayf("仲間の全員に「%s」と伝えた。", string(o))
}

// doOrder is the action "order": it asks what to tell all the allies, or
// tells them the order given.
func (g *Game) doOrder(_ string, args []string) error {
	if len(args) > 0 && !slices.Contains(orders, Order(args[0])) {
		return fmt.Errorf("unknown order %q", args[0])
	}
	g.beginAction()
	if len(args) > 0 {
		g.orderAll(Order(args[0]))
	} else {
		g.askOrderAll()
	}
	return nil
}

// giveOrder tells the ally of the prompt p the order n, at no turn; or
// asks what to tell all of them; or parts with it (the last choice), which
// takes a turn, and says whether a turn passed.
func (g *Game) giveOrder(p *Prompt, n int) bool {
	m := g.ordered
	g.ordered = nil
	if m == nil || !m.Ally || !slices.Contains(g.Monsters, m) {
		return false
	}
	switch {
	case n == len(p.Choices)-1:
		return g.part(m)
	case n == len(orders):
		g.askOrderAll()
		return false
	}
	m.Order, m.hasTarget = orders[n], false
	g.sayf("%sに「%s」と伝えた。", m.Name, string(orders[n]))
	return false
}

// part parts with the ally m: it leaves the dungeon, with what it
// carries. 仲間を失わない refuses the last one.
func (g *Game) part(m *Monster) bool {
	if _, ok := g.rule(ChallengeKeepAllies); ok && len(g.allies()) <= 1 {
		g.sayf("縛り（%s）で、最後の仲間とは別れられない。", g.Challenge.Name)
		return false
	}
	g.event("part %s", m.Def.ID)
	g.remove(m)
	g.sayf("%sと別れた。", m.Name)
	return true
}

// recruit sends a bolt that makes the monster it hits an ally: not a
// shopkeeper or a guard, and not past the dungeon's limit of allies.
func (g *Game) recruit() {
	m := g.bolt()
	if m == nil || g.reflects(m, reflectStaffs) {
		return
	}
	g.recruitMonster(m)
}

// recruitMonster makes m an ally, if it can be (the staff of 仲間, waved
// or thrown).
func (g *Game) recruitMonster(m *Monster) {
	switch {
	case m.Ally:
		g.sayf("%sはもう仲間だ。", m.Name)
	case m.Keeper || m.Def.Kind != "":
		g.sayf("%sには効かなかった。", m.Name)
	case len(g.allies()) >= g.Dungeon.Rules.MaxAllies:
		g.say("これ以上仲間を連れて行けない。")
	default:
		m.Ally, m.Order = true, OrderFollow
		m.poses()
		m.Dozing, m.Hunter, m.Angry, m.House, m.hasTarget, m.tracking = false, false, false, false, false, false
		m.Asleep, m.Confused, m.Set = 0, 0, 0
		g.sayf("%sが仲間になった！", m.Name)
	}
}

// alongReach is how many steps from the player an ally out of its room
// comes along at most (Shougo 2026-12-24: most of those left behind were
// awake and a few steps off, in a corridor).
const alongReach = 3

// comesAlong says whether the ally m goes to the next floor with the
// player, by the stairs or a pit: with it (withPlayer), or alongReach
// steps from it by the way it walks (not one behind a wall, but for one
// that goes through rock).
func (g *Game) comesAlong(m *Monster) bool {
	if g.withPlayer(m) {
		return true
	}
	if m.goesThroughRock() {
		return chebyshev(m.Pos, g.Player) <= alongReach
	}
	i, ok := g.index(m.Pos)
	if !ok {
		return false
	}
	steps := g.distances(g.Player, m.swims())[i]
	return steps >= 0 && steps <= alongReach
}

// withPlayer says whether the ally m is next to the player, in its room,
// or at an entrance of its room (on its way in: to the eye, it is there).
func (g *Game) withPlayer(m *Monster) bool {
	if chebyshev(m.Pos, g.Player) <= 1 {
		return true
	}
	room := g.Level.RoomAt(g.Player)
	if room < 0 {
		return false
	}
	if g.Level.RoomAt(m.Pos) == room {
		return true
	}
	for _, d := range around {
		if g.Level.RoomAt(m.Pos.Add(d)) == room && g.clearFrom(m.Pos, d) {
			return true
		}
	}
	return false
}

// alliesBound counts the turns of the allies bound (かなしばり): free
// after boundTurns.
func (g *Game) alliesBound() {
	for _, a := range g.Monsters {
		if a.Ally && a.Bound > 0 {
			a.Bound--
		}
	}
}

// alliesRegen is a turn passing for the allies: they restore HP as the
// player does, 1 HP every so many turns (rules.txt 回復ターン), but every
// turn, fighting or not (they do not get hungry).
func (g *Game) alliesRegen() {
	for _, a := range g.Monsters {
		if !a.Ally || a.HP >= a.MaxHP {
			continue
		}
		if a.regen++; a.regen >= g.Dungeon.Rules.RegenTurns {
			a.regen = 0
			a.HP++
		}
	}
}
