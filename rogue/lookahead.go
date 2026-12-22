package rogue

import (
	"math/rand/v2"
	"slices"
)

// Look-ahead (after AlphaDefect's search at the hard moments only): with
// an awake enemy in sight that the reckoning fears, the bot (with
// LookAhead) plays some turns on by its rules on copies of the game
// (Clone), the rest of the randomness drawn anew each time. Where some of
// the copies die, it tries each other thing it could do now (an item it
// knows for sure, a step, a turn waited, a blow) the same way, and does
// the one that lives on best, if clearly better than what the rules say.
//
// The rules reckon a fight as it stands: they do not see the boar charge
// from across the room, a second enemy come round the corner, or that the
// step back leads into a dead end. A player who plays the next turns
// through in the head does. The copies hold only what the player knows:
// not the enemies it does not see, the traps not found, nor the items it
// is not sure of (foresee).

const (
	// lookFear is the chance of dying reckoned, with two thirds of the HP
	// left, from which the bot looks ahead at all.
	lookFear = 0.05
	// lookTurns is how many turns a copy is played on.
	lookTurns = 20
	// lookGate is how many copies are played by the rules first: none
	// dying, the bot does as the rules say.
	lookGate = 4
	// lookTries is how many copies the better choices are tried on (each
	// on 1 first, the better half on 2, and so on: a power of 2), and
	// lookMore how many more the lookBest best of them and the rules.
	lookTries, lookMore, lookBest = 4, 8, 3
	// lookMargin is how much better a choice must score than the rules:
	// less is within the noise of the tries.
	lookMargin = 0.08
	// lookCalm is for how many turns the bot does not look again once it
	// does as the rules say, its HP and the enemies in sight about the
	// same.
	lookCalm = 3
	// lookAlive is the least score of a copy alive at the end: the rest,
	// up to 1, by the HP left. (Dead, less, more the later.)
	lookAlive = 0.7
)

// ruleAhead is the name of what the bot does by the look-ahead, for a
// reader, as botRules are of the rules.
const ruleAhead = "先を読む"

// aheadState is what the look-ahead keeps between the turns.
type aheadState struct {
	// calm is the turn till which it does not look again, with the HP
	// and the number of enemies in sight then.
	calm, hp, enemies int
	// pending is the choice taken, the bot having turned to its target
	// only (no turn of the game) at the turn turn.
	pending *botAnswer
	turn    int
	// cache holds the reckonings the bots of the copies share.
	cache *Bot
}

// choice is something the bot may do now (nil: what the rules say), with
// the scores of the copies it was tried on.
type choice struct {
	answer *botAnswer
	sum    float64
	tries  int
	failed bool
}

// mean is the mean score of c.
func (c *choice) mean() float64 {
	if c.failed || c.tries == 0 {
		return -1
	}
	return c.sum / float64(c.tries)
}

// lookAhead is Next with the look-ahead.
func (b *Bot) lookAhead(g *Game) (string, []string) {
	if p := b.ahead.pending; p != nil {
		// Turned to the target of its choice: on with it.
		b.ahead.pending = nil
		if g.Turn == b.ahead.turn && (p.item == nil || slices.Contains(g.Inventory, p.item)) && (p.target == nil || slices.Contains(g.Monsters, p.target)) {
			b.plan = nil
			if action, args := b.take(g, p); action != "" && action != "turn" {
				b.rule = ruleAhead
				return action, args
			}
		}
	}
	action, args := b.byRules(g)
	if action == "turn" || action == "stairs" || !b.feared(g) || b.lives(g) {
		return action, args
	}
	best := b.bestChoice(g)
	if best == nil {
		b.restLook(g)
		return action, args
	}
	plan := b.plan
	b.plan = nil
	a, as := b.take(g, best)
	if a == "" {
		b.plan = plan
		return action, args
	}
	if a == "turn" {
		b.ahead.pending, b.ahead.turn = best, g.Turn
	}
	b.rule = ruleAhead
	return a, as
}

// feared says whether an awake enemy in sight is to be feared (lookFear),
// and the bot has not just looked ahead and kept to the rules (lookCalm).
func (b *Bot) feared(g *Game) bool {
	ms := slices.DeleteFunc(slices.Clone(g.visibleEnemies()), func(m *Monster) bool { return m.Dozing })
	if len(ms) == 0 {
		return false
	}
	if s := &b.ahead; g.Turn < s.calm && g.HP >= s.hp-g.MaxHP/8 && len(ms) <= s.enemies {
		return false
	}
	return fightDeath(g, ms, max(g.HP*2/3, 1), 0) >= lookFear
}

// lives says whether the bot, playing on by its rules, lives in all of
// the first copies.
func (b *Bot) lives(g *Game) bool {
	for k := range lookGate {
		if s, _ := b.foresee(g, nil, uint64(k)); s < lookAlive {
			return false
		}
	}
	b.restLook(g)
	return true
}

// restLook has the bot not look again for lookCalm turns, its HP and the
// enemies in sight about the same.
func (b *Bot) restLook(g *Game) {
	awake := 0
	for _, m := range g.visibleEnemies() {
		if !m.Dozing {
			awake++
		}
	}
	b.ahead.calm, b.ahead.hp, b.ahead.enemies = g.Turn+lookCalm, g.HP, awake
}

// bestChoice is what lives on best, nil for what the rules say.
func (b *Bot) bestChoice(g *Game) *botAnswer {
	try := func(c *choice, n int) {
		for range n {
			s, ok := b.foresee(g, c.answer, uint64(lookGate+c.tries))
			if !ok {
				c.failed = true
				return
			}
			c.sum += s
			c.tries++
		}
	}
	rules := &choice{}
	try(rules, lookTries+lookMore)
	best, score := (*botAnswer)(nil), rules.mean()+lookMargin
	if score >= 1 {
		// (The best there is: alive with all its HP.)
		return nil
	}
	// The worse half of the choices dropped after each round.
	choices := b.choices(g)
	for n := 1; n <= lookTries; n *= 2 {
		for _, c := range choices {
			try(c, n-c.tries)
		}
		slices.SortStableFunc(choices, func(x, y *choice) int { return cmpFloat(y.mean(), x.mean()) })
		if n < lookTries {
			choices = choices[:min(len(choices), max((len(choices)+1)/2, lookBest))]
		}
	}
	for _, c := range choices[:min(len(choices), lookBest)] {
		try(c, lookMore)
		if s := c.mean(); s > score {
			best, score = c.answer, s
		}
	}
	return best
}

// choices are the things the bot may do now: the answers to the danger
// with the items it knows for sure, the steps, waiting, and the blows.
func (b *Bot) choices(g *Game) []*choice {
	var cs []*choice
	add := func(a botAnswer) { cs = append(cs, &choice{answer: &a}) }
	r := b.imagined(0)
	r.begin()
	near := r.adjacent(g)
	if ms := r.threats(g); len(ms) > 0 {
		for _, a := range r.answers(g, near, ms) {
			if !a.unsure && a.item != nil {
				add(a)
			}
		}
	}
	if g.Confused == 0 && g.Blind == 0 && g.Stuck == 0 {
		for _, name := range clockwise {
			d := Directions[name]
			p := g.Player.Add(d)
			if t := g.TrapAt(p); g.canStep(d) && g.Level.At(p).Walkable() && g.MonsterAt(p) == nil && (t == nil || !t.Found) {
				add(botAnswer{command: "move " + name})
			}
		}
	}
	add(botAnswer{command: "wait"})
	for _, m := range near {
		add(botAnswer{command: commandAttack, target: m})
	}
	return cs
}

// imagined is a bot that plays a copy on, its randomness from seed: by
// the ways of playing set on b, as analyze sets them.
func (b *Bot) imagined(seed uint64) *Bot {
	if b.ahead.cache == nil {
		b.ahead.cache = NewBot(b.Style, 0)
	}
	r := NewBot(b.Style, seed)
	r.rollout, r.ProbePots, r.SkipPots = true, b.ProbePots, b.SkipPots
	r.QuickDown, r.ReadAnywhere, r.DrinkAt, r.GoFor, r.TrapEscape, r.Lure = b.QuickDown, b.ReadAnywhere, b.DrinkAt, b.GoFor, b.TrapEscape, b.Lure
	r.ArrowHP = b.ArrowHP
	// (What these remember does not depend on the copy: shared, a third
	// of the time of the look-ahead saved.)
	c := b.ahead.cache
	r.risks, r.floorDangers, r.worst = c.risks, c.floorDangers, c.worst
	return r
}

// foresee plays the answer a (nil: what the rules say) on a copy of g,
// the randomness from k, then the rules for lookTurns turns, and scores
// how it went (lookAlive); false if a cannot be done.
func (b *Bot) foresee(g *Game, a *botAnswer, k uint64) (float64, bool) {
	c := g.Clone()
	pcg := rand.NewPCG(uint64(g.Turn)*7919+k, k)
	c.pcg, c.rng = pcg, rand.New(pcg)
	r := b.imagined(k)
	if a != nil {
		a = translateAnswer(g, c, a)
	}
	hideUnseen(g, c)
	do := func(action string, args []string) bool {
		return action != "" && c.Do(action, args) == nil
	}
	start, depth := c.Turn, c.Depth
	// (A turn to the target first, taking no turn.)
	for n := 0; a != nil; n++ {
		action, args := r.take(c, a)
		if n > 1 || !do(action, args) {
			return 0, false
		}
		for c.Prompt != nil && c.Over == "" && do(r.byRules(c)) {
		}
		if action != "turn" {
			break
		}
	}
	// Off the floor, it is out of the danger: the copy stops there, not
	// played on into the next floor, one the player does not know yet
	// (it died there at the HP it left with, and every answer scored
	// dead, 2026-12-14).
	// Nor on once no enemy it holds is awake: exploring and tidying up is
	// all that would be left, the slow part of the rules.
	for n := 0; c.Over == "" && c.Depth == depth && c.Turn-start < lookTurns && n < 4*lookTurns && awakeFoe(c); n++ {
		if !do(r.byRules(c)) {
			break
		}
	}
	if c.Over != "" && !c.Cleared {
		return (1 - lookAlive) * float64(c.Turn-start) / lookTurns, true
	}
	return lookAlive + (1-lookAlive)*float64(c.HP)/float64(max(c.MaxHP, 1)), true
}

// awakeFoe says whether an enemy is awake on the floor, in sight or not.
func awakeFoe(g *Game) bool {
	return slices.ContainsFunc(g.Monsters, func(m *Monster) bool { return m.hostile() && !m.Dozing })
}

// translateAnswer is a, an answer in g, in its copy c: the same items and
// monsters, by their places in the lists.
func translateAnswer(g, c *Game, a *botAnswer) *botAnswer {
	t := *a
	item := func(it *Item) *Item {
		if i := slices.Index(g.Inventory, it); i >= 0 {
			return c.Inventory[i]
		}
		return nil
	}
	if a.item != nil {
		t.item = item(a.item)
	}
	if a.fuel != nil {
		t.fuel = item(a.fuel)
	}
	if a.target != nil {
		if i := slices.Index(g.Monsters, a.target); i >= 0 {
			t.target = c.Monsters[i]
		}
	}
	return &t
}

// hideUnseen takes out of c, a copy of g, what the player does not know
// of: the enemies out of sight or invisible, and not striking it (struck:
// the messages tell of those), the traps not found, and the items it
// carries and is not sure of (the copies knew what they do: a grass of
// healing among them, the rules drinking it saved the player). (Shougo
// 2026-12-07: the copies acted with the monsters not seen, as they
// would.)
func hideUnseen(g, c *Game) {
	seen := g.visibleEnemies()
	hit := struck(g)
	i := 0
	c.Monsters = slices.DeleteFunc(c.Monsters, func(*Monster) bool {
		m := g.Monsters[i]
		i++
		return m.hostile() && !slices.Contains(seen, m) && !slices.Contains(hit, m)
	})
	c.Traps = slices.DeleteFunc(c.Traps, func(t *Trap) bool { return !t.Found })
	c.Inventory = slices.DeleteFunc(c.Inventory, func(it *Item) bool {
		if it.Equipped {
			return false
		}
		_, n := workOutKinds(c, it)
		return n > 1
	})
}
