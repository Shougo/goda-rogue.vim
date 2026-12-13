package rogue

import "slices"

// The items as a hand of cards (Shougo 2026-12-07): picking items up and
// letting them go is building a deck, and an item is worth carrying as
// it would have won the fights. With Bot.Hands, each time the bot answers
// a danger, it weighs every item of the dungeon it may use in a fight as
// if it held one, known: the least chance of dying its answers leave.
// analyze -hands sums them by item: the fights each would have answered
// (below the chance of dying the bot accepts), and the deaths it would
// have saved. It only measures: the bot plays the same.

// HandFight is a fight with a danger the bot answered: its moments on
// consecutive turns of a floor.
type HandFight struct {
	// Depth is the floor, Start the turn of its first moment.
	Depth, Start int
	// Fight is the chance of dying fighting on at its first moment, Risk
	// the chance the bot accepts.
	Fight, Risk float64
	// Died says the run ended in it, killed.
	Died bool
	// Best is, by item ID, the least chance of dying the answers of the
	// item left at a moment of the fight, had the bot held it known; only
	// the items that left less than fighting on.
	Best map[string]float64
	// Held are the IDs of the items the bot held at its first moment
	// (known or not).
	Held map[string]bool
	// HP, MaxHP, Attack and Defense are the player's at its first moment;
	// NeedHP, NeedAttack and NeedDefense how much more of each would have
	// answered it at a moment of it, fighting on (the least; 0 for none
	// up to needCap): what the HP and the gear are worth, as cards.
	HP, MaxHP, Attack, Defense int
	// Cards are the hand at its first moment (deck.go).
	Cards []DeckCard
	// Foes are the most enemies it was against at a moment; House says
	// one was of a monster house. Many: multiFoes or more next to the
	// player (Near), or a house (Shougo 2026-12-07: the cards for one
	// enemy and for many are two kinds a deck needs both of).
	Foes  int
	House bool
	// Near and Close are the most enemies next to the player, and within
	// 2 tiles of it, at a moment (Shougo 2026-12-08: what makes a fight
	// one against many? Foes holds those coming from afar too).
	Near, Close                     int
	NeedHP, NeedAttack, NeedDefense int
	// Lost is the HP lost in it: its HP at the first moment less the
	// least at a moment (Shougo 2026-12-07, A: the HP carried from fight
	// to fight); Gap the turns since the last moment of the fight before
	// on the floor, or since arriving on it (the HP comes back in them).
	Lost, Gap int
	// Hits are the blows of the monsters that hit the player in it (in
	// the same turns as Lost), and BlowHP the HP they took, on the
	// Defense of the fight (Shougo 2026-12-08: a hand of more defense
	// loses less, DeckHand.lostIn); DefenseK the rules' (rules.txt 防御K).
	Hits, BlowHP, DefenseK int
	// Through is the HP the bot reckoned at its first moment the player
	// would lose fighting it through on its gear, with no item (fightLoss;
	// Shougo 2026-12-08: a fight no card of a hand answers takes it).
	Through float64
	// Regen is the HP coming back a turn then (Game.regenRate).
	Regen float64
	// last is the turn of its last moment; blows and blowHP the game's
	// (Game.blows) at its first.
	last, blows, blowHP int
}

// handCategories are the categories of the items a bot uses against a
// danger (Bot.itemAnswers).
var handCategories = []Category{CategoryGrass, CategoryScroll, CategoryStaff, CategoryFood}

// weighHands records, with Bot.Hands, the moment of a danger (fight, the
// chance of dying fighting on) in the fights of the run, and what each
// item would have left.
func (b *Bot) weighHands(g *Game, near, ms []*Monster, fight float64) {
	if !b.Hands || b.rollout {
		return
	}
	n := len(b.hands)
	if n == 0 || b.hands[n-1].Depth != g.Depth || g.Turn > b.hands[n-1].last+1 {
		held := map[string]bool{}
		for _, it := range g.Inventory {
			if !it.ForSale {
				held[it.Def.ID] = true
			}
		}
		since := b.arrived
		if n > 0 && b.hands[n-1].Depth == g.Depth {
			since = max(since, b.hands[n-1].last)
		}
		b.hands = append(b.hands, HandFight{Depth: g.Depth, Start: g.Turn, Fight: fight, Risk: b.risk(), Best: map[string]float64{}, Held: held,
			HP: g.HP, MaxHP: g.MaxHP, Attack: g.Attack(), Defense: g.Defense(), Cards: b.handCards(g), Gap: max(g.Turn-since, 0), Regen: g.regenRate(),
			DefenseK: g.Dungeon.Rules.DefenseK, blows: g.blows, blowHP: g.blowHP, Through: fightLoss(g, ms)})
		n++
	}
	f := &b.hands[n-1]
	f.last = g.Turn
	f.note(g)
	f.Foes = max(f.Foes, len(ms))
	f.Near = max(f.Near, len(near))
	close := 0
	for _, m := range ms {
		if chebyshev(m.Pos, g.Player) <= 2 {
			close++
		}
	}
	f.Close = max(f.Close, close)
	f.House = f.House || slices.ContainsFunc(ms, func(m *Monster) bool { return m.House })
	least := func(was, now int) int {
		if now > 0 && (was == 0 || now < was) {
			return now
		}
		return was
	}
	risk := b.risk()
	f.NeedHP = least(f.NeedHP, needed(func(n int) bool { return fightDeath(g, ms, g.HP+n, 0) < risk }))
	f.NeedAttack = least(f.NeedAttack, needed(func(n int) bool {
		return asIf(&g.asIfAttack, n, func() float64 { return fightDeath(g, ms, g.HP, 0) }) < risk
	}))
	f.NeedDefense = least(f.NeedDefense, needed(func(n int) bool {
		return asIf(&g.asIfDefense, n, func() float64 { return fightDeath(g, ms, g.HP, 0) }) < risk
	}))
	for _, def := range g.Dungeon.Items {
		if !slices.Contains(handCategories, def.Category) {
			continue
		}
		// Only where it helps: it leaves less than fighting on.
		chance, ok := b.handChance(g, near, ms, def)
		if !ok || chance >= fight-minLower {
			continue
		}
		if best, seen := f.Best[def.ID]; !seen || chance < best {
			f.Best[def.ID] = chance
		}
	}
}

// noteLost notes, with Bot.Hands, the HP of the player in the turns
// after the last moment of the last fight of the floor (lostTurns): the
// HP it lost goes on falling after the danger is reckoned over (the
// blows of the turns it fights on).
func (b *Bot) noteLost(g *Game) {
	n := len(b.hands)
	if !b.Hands || n == 0 {
		return
	}
	f := &b.hands[n-1]
	if f.Depth == g.Depth && g.Turn <= f.last+lostTurns {
		f.note(g)
	}
}

// note notes in f the HP lost so far, and the blows that hit.
func (f *HandFight) note(g *Game) {
	f.Lost = max(f.Lost, f.HP-g.HP)
	f.Hits, f.BlowHP = g.blows-f.blows, g.blowHP-f.blowHP
}

// lostTurns is for how many turns after the last moment of a fight the
// HP lost is counted in it (noteLost).
const lostTurns = 20

// handChance is the least chance of dying the answers of an item of def,
// held and known, leave; false for none.
func (b *Bot) handChance(g *Game, near, ms []*Monster, def *ItemDef) (float64, bool) {
	it := &Item{Def: def, Known: true, Charges: max(def.Charges[1], 1)}
	// Known: a grass may be thrown too (itemAnswers asks it).
	known := g.identified[def.ID]
	g.identified[def.ID] = true
	answers := b.itemAnswers(g, near, ms, it, []*ItemDef{def})
	if !known {
		delete(g.identified, def.ID)
	}
	if len(answers) == 0 {
		return 0, false
	}
	best := answers[0].chance
	for _, a := range answers[1:] {
		best = min(best, a.chance)
	}
	return best, true
}

// needCap is the most of HP, attack or defense counted as needed.
const needCap = 200

// needed is the least n up to needCap that enough says is enough (the
// more, the better: a search by halves); 0 for none.
func needed(enough func(n int) bool) int {
	if !enough(needCap) {
		return 0
	}
	lo, hi := 0, needCap
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if enough(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// Turn is the turn of the last moment of f.
func (f HandFight) Turn() int { return f.last }

// multiFoes is how many enemies next to the player at once make a fight
// one against many (Shougo 2026-12-08: of 3 enemies or more coming, 79%
// of the fights of the cave, the share died in hardly differed, 5.1% to
// 4.3%; of 2 or more next to it, 35%, 12.1% to 1.1%).
const multiFoes = 2

// Many says whether f was a fight against many: multiFoes enemies or
// more next to the player, or of a monster house.
func (f HandFight) Many() bool { return f.House || f.Near >= multiFoes }
