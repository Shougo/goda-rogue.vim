package rogue

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestDeckScore: a deck answers the fights in a row its cards answer, the
// cheapest card first; a staff by its charges; an item not known is a
// bet on what it may be.
func TestDeckScore(t *testing.T) {
	// Half of the fights answered by an escape (both kinds), the other
	// half by sleep only.
	var runs []BotRun
	var fights []HandFight
	for i := range 100 {
		best := map[string]float64{"warp": 0, "lost": 0}
		if i%2 == 1 {
			best = map[string]float64{"sleep": 0}
		}
		fights = append(fights, HandFight{Risk: 0.5, Best: best})
	}
	runs = append(runs, BotRun{Hands: fights})
	p := NewDeckPool(runs)
	rng := rand.New(rand.NewPCG(1, 2))
	score := func(hand ...DeckCard) float64 { return p.Score(DeckHand{Cards: hand}, 4000, rng) }
	near := func(got, want float64) bool { return got > want-0.1 && got < want+0.1 }
	if s := score(); s != 0 {
		t.Errorf("empty: %v", s)
	}
	// One card of one use, good for half the fights: 1 fight by half
	// the draws, 0.5 on the mean.
	if s := score(DeckCard{Kinds: []string{"warp"}, Uses: 1}); !near(s, 0.5) {
		t.Errorf("one escape: %v, want 0.5", s)
	}
	// A staff of sleep of 3 charges and one escape: more.
	one := score(DeckCard{Kinds: []string{"warp"}, Uses: 1})
	both := score(DeckCard{Kinds: []string{"warp"}, Uses: 1}, DeckCard{Kinds: []string{"sleep"}, Uses: 3})
	if both <= one+0.5 {
		t.Errorf("escape and staff %v, escape alone %v", both, one)
	}
	// Two escapes of kinds answering the same fights: the second adds
	// less than a card for the others.
	twoEscapes := score(DeckCard{Kinds: []string{"warp"}, Uses: 1}, DeckCard{Kinds: []string{"lost"}, Uses: 1})
	escapeSleep := score(DeckCard{Kinds: []string{"warp"}, Uses: 1}, DeckCard{Kinds: []string{"sleep"}, Uses: 1})
	if twoEscapes >= escapeSleep {
		t.Errorf("two escapes %v, an escape and a sleep %v", twoEscapes, escapeSleep)
	}
	// Not known, it may be the escape or nothing: less than known.
	if unknown := score(DeckCard{Kinds: []string{"warp", "nothing"}, Uses: 1}); unknown >= one || unknown <= 0 {
		t.Errorf("unknown %v, known %v", unknown, one)
	}

	// The gear: 3 more defense would have answered the fights of sleep.
	for i := range fights {
		if i%2 == 1 {
			fights[i].Defense, fights[i].NeedDefense = 10, 3
		}
	}
	p = NewDeckPool([]BotRun{{Hands: fights}})
	hand := DeckHand{Cards: []DeckCard{{Kinds: []string{"warp"}, Uses: 1}}, Defense: 13, Gear: true}
	if s := p.Score(hand, 4000, rng); !near(s, 3) {
		// Half the fights cost nothing, the other half its one card:
		// 1/(1/2) fights to the first of those, twice: 3 on the mean.
		t.Errorf("with the gear %v, want 3", s)
	}
	hand.Defense = 12
	if s := p.Score(hand, 4000, rng); !near(s, 0.5) {
		t.Errorf("with too little gear %v, want 0.5", s)
	}
}

// TestJudgeReplay: the fights of a replay are those the careful bot
// reckons, each with the hand at its start; the one a run ended in is
// marked.
func TestJudgeReplay(t *testing.T) {
	for n := range 10 {
		p, path := recordedGame(t, t.TempDir(), fmt.Sprint("judge", n))
		b := NewBot(BotReckless, uint64(n))
		for range 20000 {
			if p.game.Over != "" {
				break
			}
			action, args := b.Next(p.game)
			if err := p.do(action, args); err != nil {
				t.Fatal(err)
			}
		}
		if p.game.Over == "" || p.game.Cleared || cause(p.game) != "monster" {
			continue
		}
		p.rec.Close()
		p.rec = nil
		rp, err := ReadReplay(path)
		if err != nil {
			t.Fatal(err)
		}
		fights, err := JudgeReplay(rp, cave())
		if err != nil {
			t.Fatal(err)
		}
		if len(fights) == 0 {
			// The careful bot may not reckon a death a fight: one turn
			// it saw a light risk, the next it was dead (a 大蜂 at 18F,
			// seed 0, from 2026-12-16). Another run then.
			t.Logf("%d: no fight in a run killed by a monster (%s)", n, p.game.Over)
			continue
		}
		for _, f := range fights {
			if f.Fight < f.Risk || f.Depth < 1 {
				t.Errorf("fight %+v", f)
			}
		}
		if !fights[len(fights)-1].Died {
			t.Logf("%d: the last fight not the death (%s)", n, p.game.Over)
		}
		return
	}
	t.Skip("no death by a monster in 10 runs")
}

// TestDeckValue: by the rates of a deck, a second card of a kind adds
// less than a first of another kind; a card for many is worth more where
// the fights are against many.
func TestDeckValue(t *testing.T) {
	r := &DeckRates{Many: 0.5, One: map[string]float64{"sleep": 0.6, "wipe": 0.3}, ManyRate: map[string]float64{"sleep": 0.1, "wipe": 0.7}}
	sleep, wipe := DeckCard{Kinds: []string{"sleep"}, Uses: 1}, DeckCard{Kinds: []string{"wipe"}, Uses: 1}
	two := r.deckValue([]DeckCard{sleep, sleep})
	mixed := r.deckValue([]DeckCard{sleep, wipe})
	if mixed <= two {
		t.Errorf("sleep and wipe %v, two sleep %v", mixed, two)
	}
	r.Many = 0.9
	if r.deckValue([]DeckCard{wipe}) <= r.deckValue([]DeckCard{sleep}) {
		t.Error("against many, wipe not worth more than sleep")
	}
	if r := deckRatesOf("cave"); r == nil || r.Many <= 0 || len(r.One) == 0 {
		t.Errorf("rates of the cave %+v", r)
	}
	// (forget has none of its own: those of far, its base; gogo its
	// own, 2026-12-11.)
	if deckRatesOf("forget") != deckRatesOf("far") {
		t.Error("forget has not those of its base")
	}
	if r := deckRatesOf("gogo"); r == nil || r == deckRatesOf("cave") {
		t.Error("gogo has not its own")
	}
}

// TestDeckRatesPool: the fights written with the rates read back the
// same, and score a hand as the pool did.
func TestDeckRatesPool(t *testing.T) {
	r := deckRatesOf("cave")
	if r == nil || r.Pool == nil || len(r.Pool.fights) == 0 {
		t.Fatal("no fights in the rates of the cave")
	}
	var buf bytes.Buffer
	if err := r.Write(&buf); err != nil {
		t.Fatal(err)
	}
	back, err := readDeckRates(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Pool.fights) != len(r.Pool.fights) {
		t.Fatalf("%d fights read back of %d", len(back.Pool.fights), len(r.Pool.fights))
	}
	hand := DeckHand{Cards: []DeckCard{{Kinds: []string{"mutekisou"}, Uses: 1}, {Kinds: []string{"yakusou"}, Uses: 1}}, Depth: 10, MaxHP: 50, Attack: 10, Defense: 8, Gear: true}
	a := r.Pool.Score(hand, 500, rand.New(rand.NewPCG(1, 1)))
	b := back.Pool.Score(hand, 500, rand.New(rand.NewPCG(1, 1)))
	if a != b || a <= 0 {
		t.Errorf("scores %v and %v", a, b)
	}
}

// TestDeckLosses: a staff waved costs the deck one use, thrown all of
// it; an answer with no item costs nothing.
func TestDeckLosses(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	for _, def := range g.Dungeon.Items {
		g.identified[def.ID] = true
	}
	staff := carry(g, "bashogae", 0)
	staff.Charges = 3
	b := NewBot(BotCareful, 1)
	answers := []botAnswer{{item: staff, command: commandWave}, {item: staff, command: commandThrow}, {command: "move"}}
	l := b.deckLosses(g, answers)
	wave, throw := l[lossKey{staff, commandWave}], l[lossKey{staff, commandThrow}]
	if l == nil || wave < 0 || throw <= wave || l[lossKey{nil, "move"}] != 0 {
		t.Errorf("losses: waved %v, thrown %v, %v", wave, throw, l)
	}
}

// TestDeckCardDraw: a card not known is drawn by how often each kind it
// may be comes (Weights), and shares by them.
func TestDeckCardDraw(t *testing.T) {
	c := DeckCard{Kinds: []string{"common", "rare"}, Uses: 1, Weights: []int{9, 1}}
	rng := rand.New(rand.NewPCG(1, 2))
	rare := 0
	for range 10000 {
		if c.draw(rng) == "rare" {
			rare++
		}
	}
	if rare < 800 || rare > 1200 {
		t.Errorf("rare drawn %d of 10000, want about 1000", rare)
	}
	if s := c.share(1); s != 0.1 {
		t.Errorf("share of rare %v", s)
	}
	// No weights: alike.
	if s := (DeckCard{Kinds: []string{"a", "b"}, Uses: 1}).share(0); s != 0.5 {
		t.Errorf("share without weights %v", s)
	}
}

// TestMeanOfWeighted: the mean over the kinds an item may be is by how
// often each comes on the floor.
func TestMeanOfWeighted(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	g.Depth = 5
	kinds := []*ItemDef{g.Dungeon.Item("hozon"), g.Dungeon.Item("kaifukutsubo")}
	m := meanOf(g, kinds, func(def *ItemDef) float64 {
		if def.Effect == EffectHealPot {
			return 1
		}
		return 0
	})
	if m != 0.25 {
		t.Errorf("mean %v, want 0.25 (保存 3, 回復 1)", m)
	}
}

// TestDeckCarryHP: with the HP carried, each fight costs what it lost, a
// known card of healing brings it back, and the turns between bring some
// back; without, every fight begins full.
func TestDeckCarryHP(t *testing.T) {
	// Fought through with 60 HP (50 and 10 more), losing 30.
	p := &DeckPool{answers: map[string]int{}, fights: []deckFight{{ok: map[string]bool{}, hp: 50, needHP: 10, lost: 30, through: 1000}}}
	rng := rand.New(rand.NewPCG(1, 2))
	hand := DeckHand{Depth: 1, MaxHP: 100, Gear: true}
	if s := p.Score(hand, 10, rng); s != deckCap {
		t.Errorf("full every fight: %v", s)
	}
	hand.HP = 100
	if s := p.Score(hand, 10, rng); s != 2 {
		t.Errorf("carried: %v, want 2 (100, 70, then 40)", s)
	}
	herb := DeckCard{Kinds: []string{"yakusou"}, Uses: 1, Heals: []int{50}}
	hand.Cards = []DeckCard{herb}
	if s := p.Score(hand, 10, rng); s != 4 {
		t.Errorf("with a grass of healing: %v, want 4 (40 + 50)", s)
	}
	// 10 turns between, 3 HP a turn: back to 70 each time.
	hand.Cards = nil
	p.fights[0].gap = 10
	hand.Regen = 3
	if s := p.Score(hand, 10, rng); s != deckCap {
		t.Errorf("with the HP back between: %v", s)
	}
}

// TestFightMany: a fight is against many with 2 enemies next to the
// player at once, or in a house; not with many coming from afar.
func TestFightMany(t *testing.T) {
	for _, c := range []struct {
		f    HandFight
		many bool
	}{
		{HandFight{Foes: 5, Close: 3, Near: 1}, false},
		{HandFight{Foes: 2, Close: 2, Near: 2}, true},
		{HandFight{Foes: 1, Near: 1, House: true}, true},
	} {
		if c.f.Many() != c.many {
			t.Errorf("%+v: many %v", c.f, c.f.Many())
		}
	}
}

// TestHandScoreWeakSide: a hand is scored by the weaker of its sides,
// against one and against many: a card for each beats two for one.
func TestHandScoreWeakSide(t *testing.T) {
	g, _ := roomGame(t, 3, 3)
	g.Depth = 1
	one := deckFight{ok: map[string]bool{"a": true}, depth: 1, through: 1000}
	many := deckFight{ok: map[string]bool{"b": true}, depth: 1, many: true, through: 1000}
	r := &DeckRates{Pool: &DeckPool{answers: map[string]int{}, fights: []deckFight{one, many}}}
	a := DeckCard{Kinds: []string{"a"}, Uses: 1}
	b := DeckCard{Kinds: []string{"b"}, Uses: 1}
	both, two := r.handScore(g, []DeckCard{a, b}), r.handScore(g, []DeckCard{a, a})
	if two != 0 || both <= two {
		t.Errorf("a and b %v, two of a %v", both, two)
	}
	// With fights of one side only, against all.
	r.Pool.fights = []deckFight{one}
	if s := r.handScore(g, []DeckCard{a, a}); s == 0 {
		t.Errorf("one side only: %v", s)
	}
}

// TestDeckLostIn: the HP a fight takes from a hand is by the hand's
// defense (the blows, K / (K + defense)), and fought through, by its
// attack; never under 0; without DefenseK, as the fight took it.
func TestDeckLostIn(t *testing.T) {
	f := deckFight{lost: 30, blowHP: 20, hits: 4, defense: 10, attack: 20}
	hand := DeckHand{Defense: 10, Attack: 20, DefenseK: 10}
	if l := hand.lostIn(f, false); l != 30 {
		t.Errorf("same gear: %v", l)
	}
	hand.Defense = 30 // 20 HP of blows: 20 * 20 / 40 = 10
	if l := hand.lostIn(f, false); l != 20 {
		t.Errorf("defense 30: %v, want 20", l)
	}
	hand.Defense = 0 // 20 * 20 / 10 = 40
	if l := hand.lostIn(f, false); l != 50 {
		t.Errorf("defense 0: %v, want 50", l)
	}
	hand.Defense, hand.Attack = 10, 40 // fought through: half the blows
	if l, l2 := hand.lostIn(f, true), hand.lostIn(f, false); l != 20 || l2 != 30 {
		t.Errorf("attack 40: fought %v, want 20; not %v, want 30", l, l2)
	}
	hand.DefenseK = 0
	if l := hand.lostIn(f, true); l != 30 {
		t.Errorf("no K: %v", l)
	}
	// Blows past the HP lost (healed in it): those lost at most.
	f.blowHP, f.lost = 50, 10
	hand.DefenseK, hand.Attack, hand.Defense = 10, 20, 1000
	if l := hand.lostIn(f, false); l < 0 || l > 1 {
		t.Errorf("all of the lost by blows, defense 1000: %v", l)
	}
}

// TestDeckCap: a hand answering every fight scores the cap it is given.
func TestDeckCap(t *testing.T) {
	p := &DeckPool{answers: map[string]int{}, fights: []deckFight{{ok: map[string]bool{}, hp: 10, needHP: 1}}}
	rng := rand.New(rand.NewPCG(1, 2))
	hand := DeckHand{Depth: 1, MaxHP: 100, Gear: true}
	if s := p.Score(hand, 5, rng); s != deckCap {
		t.Errorf("default: %v", s)
	}
	hand.Cap = 40
	if s := p.Score(hand, 5, rng); s != 40 {
		t.Errorf("cap 40: %v", s)
	}
}

// TestDeckThrough: a fight no card answers takes what the bot reckoned it
// would fought through, by the hand's defense and attack; the draw ends
// when the HP is gone.
func TestDeckThrough(t *testing.T) {
	f := deckFight{lost: 5, through: 40, defense: 10, attack: 20}
	hand := DeckHand{Defense: 10, Attack: 20, DefenseK: 10}
	if l := hand.throughIn(f); l != 40 {
		t.Errorf("same gear: %v", l)
	}
	hand.Defense, hand.Attack = 30, 40 // 40 * 20 / 40 * 20 / 40 = 10
	if l := hand.throughIn(f); l != 10 {
		t.Errorf("defense 30, attack 40: %v, want 10", l)
	}
	f.through = 0
	if l := hand.throughIn(f); l != hand.lostIn(f, true) {
		t.Errorf("no reckoning: %v", l)
	}
	// No card: 100 HP, 40 a fight, no gear answers: two fights lived
	// through; a card that answers: the HP spared.
	p := &DeckPool{answers: map[string]int{}, fights: []deckFight{{ok: map[string]bool{"a": true}, hp: 100, through: 40, depth: 1}}}
	rng := rand.New(rand.NewPCG(1, 2))
	h := DeckHand{Depth: 1, MaxHP: 100, HP: 100, Gear: true}
	if s := p.Score(h, 5, rng); s != 2 {
		t.Errorf("no card: %v, want 2", s)
	}
	h.Cards = []DeckCard{{Kinds: []string{"a"}, Uses: 3}}
	if s := p.Score(h, 5, rng); s != 5 {
		t.Errorf("3 cards: %v, want 5", s)
	}
}

// TestReplayRun: the run of a bot's replay, counted again by ReplayRun,
// has its floors as PlayBot counted them: arriving, the kills, the
// damage taken and the lowest HP on each.
func TestReplayRun(t *testing.T) {
	d := cave()
	// (A seed whose run gets past 1F.)
	var b *Bot
	var r BotRun
	for i := 0; i < 10 && r.Depth < 2; i++ {
		b = NewBot(BotReckless, 7)
		b.Replay = &strings.Builder{}
		var err error
		if r, err = PlayBot(d, fmt.Sprint("replayrun", i), b, 1500); err != nil {
			t.Fatal(err)
		}
	}
	rp, err := ParseReplay(strings.NewReader(b.Replay.String()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReplayRun(rp, d)
	if err != nil {
		t.Fatal(err)
	}
	if got.Depth != r.Depth || got.Turns != r.Turns || got.Kills != r.Kills || got.Damage != r.Damage || len(got.Floors) != len(r.Floors) {
		t.Fatalf("replayed %+v\nplayed %+v", got, r)
	}
	taken := 0
	for i, f := range got.Floors {
		p := r.Floors[i]
		if f.Depth != p.Depth || f.Turn != p.Turn || f.Level != p.Level || f.MaxHP != p.MaxHP || f.Kills != p.Kills || f.Taken != p.Taken || f.LowHP != p.LowHP {
			t.Errorf("floor %d: replayed %+v\nplayed %+v", i, f, p)
		}
		if f.LowHP > f.HP || f.LowHP < 0 && got.Over == "" {
			t.Errorf("floor %d: lowest HP %d, arriving %d", i, f.LowHP, f.HP)
		}
		taken += f.Taken
	}
	if taken != r.Damage || r.Damage == 0 || len(r.Floors) < 2 {
		t.Errorf("taken %d of %d, %d floors", taken, r.Damage, len(r.Floors))
	}
}
