package rogue

import (
	"fmt"
	"sort"
	"strings"
)

// Comparing a replay with a bot: at every decision of the player, what
// would the bot have done there? Where both do a thing of the same kind
// (a step, whatever its direction; a blow) nothing is said; where they
// differ (the player threw a grass and the bot would have fought, the
// player went down and the bot would have explored on) the decision is
// listed, with the state it was taken in. It shows where the bot plays
// another way than a player, to make it play better.

// Difference is a decision of the player where the bot would have done
// a thing of another kind.
type Difference struct {
	// Depth, Turn, HP and MaxHP are the state before the decision;
	// Enemies how many enemies the player saw, Adjacent how many were
	// next to it, Carried how many items it carried.
	Depth, Turn, HP, MaxHP     int
	Enemies, Adjacent, Carried int
	// Player and Bot are what each did or would do: its kind (move,
	// attack, a command of an item) and, of an item, which.
	Player, Bot decision
	// Rule is the rule of the bot that chose (botRules).
	Rule string
	// Times is how many decisions in a row were alike (the same floor,
	// kinds and rule), from Turn to Last.
	Times, Last int
	// Trap is the trap found that the player stepped on, if it did.
	Trap string
}

// decision is a thing done: its kind, and what with.
type decision struct {
	Kind, With string
}

func (d decision) String() string {
	if d.With == "" {
		return tr(d.Kind)
	}
	return trf("%sを%s", d.With, d.Kind)
}

// actionKinds are the kinds of the actions that are not commands of
// items.
var actionKinds = map[string]string{
	"move": phrase("移動"), "dash": phrase("移動"), "rush": phrase("移動"), "attack": phrase("攻撃"), "shoot": phrase("矢を撃つ"), "stairs": phrase("階段を降りる"),
	"wait": phrase("足踏み"), "pickup": phrase("拾う"), "turn": phrase("向きを変える"),
}

// Comparison is a replay compared with a bot (CompareBot).
type Comparison struct {
	// Diffs are the decisions where the bot would have done a thing of
	// another kind; Decisions how many decisions there were.
	Diffs     []Difference
	Decisions int
	// Chores are what the bot would have done first, by a chore
	// (choreRules), how often: left out of the comparison.
	Chores map[string]int
	// Traps are the decisions where the player stepped on a trap it had
	// found, whatever the bot would have done.
	Traps []Difference
}

// choreRules are the rules of the bot that do what nothing presses
// (equipping, identifying, tidying, pots): the bot keeps choosing them
// (the careful bot of 2026-12-02 would have equipped arrows at 3302 of
// the 6015 decisions of the player of issue #6, who never did), and
// hid what it would have done otherwise. The comparison asks the bot
// without them, and counts them apart.
var choreRules = map[string]bool{
	"強化する": true, "装備する": true, "合成する": true, "壺を使う": true, "壺を試す": true,
	"投げるお金を拾う": true, "お金を財布に入れる": true, "識別する": true, "店で値段を見る": true, "あかりを使う": true,
	"壺にしまう": true, "保存の壺に食料を入れる": true, "保存の壺から出す": true,
	"不要品を置く": true, "入れ替える": true,
}

// CompareBot plays the replay rp in the dungeon d, and compares each
// decision of the player with what a bot of style would have done there.
// A decision is an action that takes a turn, with the answers to the
// prompts it opens; those that take none (looking, turning, a prompt
// cancelled) are not compared.
func CompareBot(rp *Replay, d *Dungeon, style BotStyle) (*Comparison, error) {
	g, err := rp.NewReplayGame(d)
	if err != nil {
		return nil, err
	}
	c := &Comparison{Chores: map[string]int{}}
	b := NewBot(style, 0)
	var chore decision
	var choreRule string
	b.Skip = func(rule, action string) bool {
		if !choreRules[rule] {
			return false
		}
		if choreRule == "" {
			chore, choreRule = botDecision(g, b, action), rule
		}
		return true
	}
	for i := 0; i < len(rp.Actions) && g.Over == ""; {
		if rp.Actions[i].Action == replaySuspend || g.Prompt != nil {
			// (A prompt left open by the floor: not a decision.)
			if err := g.replayAction(rp.Actions[i]); err != nil {
				return nil, err
			}
			i++
			continue
		}
		df := newDifference(g)
		// (Where the enemies stand before the decision: they move.)
		var enemies []Point
		for _, m := range g.visibleEnemies() {
			enemies = append(enemies, m.Pos)
		}
		// What the bot would do, before the player does its thing.
		choreRule = ""
		action, args := b.Next(g)
		df.Bot, df.Rule = botDecision(g, b, action), b.rule
		df.Bot = sideOf(df.Bot, enemies, g.Player, botStepTo(g, action, args))
		b.plan = nil

		turn, depth, from := g.Turn, g.Depth, g.Player
		first := rp.Actions[i]
		to := botStepTo(g, first.Action, first.Args)
		trap := trapAhead(g, first)
		if df.Player, i, err = playerDecision(g, rp.Actions, i); err != nil {
			return nil, err
		}
		if g.Turn == turn && g.Depth == depth {
			// No turn passed: looking, turning, a prompt cancelled.
			continue
		}
		// (The chore is named without the enemies' side: so is the
		// player's step it is compared with.)
		plain := df.Player
		df.Player = sideOf(df.Player, enemies, from, to)
		c.Decisions++
		if choreRule != "" {
			if same(plain, chore) {
				// The chore the bot would have done first: the same.
				continue
			}
			c.Chores[trf("%s［%s］", chore.String(), choreRule)]++
		}
		if trap != nil && (g.Depth != depth || g.Player == trap.Pos) {
			df.Trap = trap.Def.Name
			c.Traps = append(c.Traps, df)
		}
		if !same(df.Player, df.Bot) {
			c.Diffs = addDifference(c.Diffs, df)
		}
	}
	return c, nil
}

// same says whether the decisions a and b are of the same kind: the
// same action, with the same item if both name one.
func same(a, b decision) bool {
	return a.Kind == b.Kind && (a.With == b.With || a.With == "" || b.With == "")
}

// botStepTo is where the action (of the bot, or the first of the
// player's decision) takes the player first: a step its way, else where
// it stands.
func botStepTo(g *Game, action string, args []string) Point {
	if (action == "move" || action == "dash" || action == "rush") && len(args) == 1 {
		if d, ok := Directions[args[0]]; ok {
			if r, exit, ok := g.rushExit(d); ok && action == "rush" {
				d, _ = g.exitStep(r, exit)
			}
			return g.Player.Add(d)
		}
	}
	return g.Player
}

// sideOf names a step dc from from to to, with enemies in sight there, by
// whether it nears the nearest of them (近づく), leaves it (離れる) or
// neither (横に動く): with an enemy in sight, a step its way and one
// away are not the same decision.
func sideOf(dc decision, enemies []Point, from, to Point) decision {
	if dc.Kind != actionKinds["move"] || len(enemies) == 0 || to == from {
		return dc
	}
	near := func(p Point) int {
		n := -1
		for _, e := range enemies {
			if d := chebyshev(e, p); n < 0 || d < n {
				n = d
			}
		}
		return n
	}
	switch a, b := near(from), near(to); {
	case b < a:
		dc.Kind = phrase("近づく")
	case b > a:
		dc.Kind = phrase("離れる")
	default:
		dc.Kind = phrase("横に動く")
	}
	return dc
}

// trapAhead is the trap the player has found that the action a would
// step on: the tile a step goes to, or under the player (踏む).
func trapAhead(g *Game, a ReplayAction) *Trap {
	switch {
	case (a.Action == "move" || a.Action == "dash") && len(a.Args) == 1:
		if d, ok := Directions[a.Args[0]]; ok {
			return g.foundTrapAt(g.Player.Add(d))
		}
	case a.Action == "foot":
		return g.foundTrapAt(g.Player)
	}
	return nil
}

// whiff says whether a blow where the player faces strikes nothing: no
// monster there and a floor (not a wall to break). It is a turn waited,
// as a player swings at an enemy two tiles away for it to come
// (issue #6: 33 times).
func whiff(g *Game) bool {
	p := g.Player.Add(Directions[g.Facing])
	return g.MonsterAt(p) == nil && g.Level.At(p).Walkable()
}

// newDifference is the state of g before a decision, for a difference.
func newDifference(g *Game) Difference {
	df := Difference{Depth: g.Depth, Turn: g.Turn, HP: g.HP, MaxHP: g.MaxHP,
		Enemies: len(g.visibleEnemies()), Carried: len(g.Inventory), Times: 1, Last: g.Turn}
	for _, m := range g.visibleEnemies() {
		if chebyshev(m.Pos, g.Player) <= 1 {
			df.Adjacent++
		}
	}
	return df
}

// playerDecision replays the action i of actions and the answers to the
// prompts it opened, until a turn passes or the prompts are over: what
// the player did (the action, or the command chosen, with its item). It
// returns the index of the next action.
func playerDecision(g *Game, actions []ReplayAction, i int) (decision, int, error) {
	turn, depth := g.Turn, g.Depth
	a := actions[i]
	dc := decision{Kind: actionKinds[a.Action]}
	if dc.Kind == "" {
		dc.Kind = a.Action
	}
	if a.Action == "attack" && whiff(g) {
		dc.Kind = actionKinds["wait"]
	}
	for {
		label, item := chosen(g, a)
		putIn := g.Prompt != nil && g.Prompt.kind == promptPutIn
		if err := g.replayAction(a); err != nil {
			return dc, i, err
		}
		i++
		switch {
		case item != "" && putIn:
			// What is put in the pot (as botDecision names it).
			dc.With = trf("%sに%s", dc.With, item)
		case item != "":
			dc.With = item
		case label != "":
			dc.Kind = label
		}
		if g.Prompt == nil || g.Over != "" || i >= len(actions) || g.Turn != turn || g.Depth != depth {
			return dc, i, nil
		}
		a = actions[i]
	}
}

// chosen returns, for the action a answering the prompt of g, the label
// chosen, and the name of the item chosen in the inventory.
func chosen(g *Game, a ReplayAction) (label, item string) {
	p := g.Prompt
	if p == nil || a.Action != "choose" || len(a.Args) != 1 || p.scroll != nil {
		// (What a scroll is read on is not told: reading it is the
		// decision.)
		return "", ""
	}
	var c int
	if _, err := fmt.Sscan(a.Args[0], &c); err != nil || c < 0 || c >= len(p.Choices) {
		return "", ""
	}
	switch {
	case p.Choices[c] == commandDescend && (p.kind == promptStairs || p.kind == promptFootStairs):
		// Going down is the same decision however it is asked for.
		return actionKinds["stairs"], ""
	case p.kind == promptPutIn && c < len(p.items) && p.items[c] == footIndex:
		// The item under the player, put in the pot.
		if it := g.foot(); it != nil {
			item = g.Name(it)
		}
	case (p.kind == promptInventory || p.kind == promptPutIn) && c < len(p.items) && p.items[c] >= 0 && p.items[c] < len(g.Inventory):
		item = g.Name(g.Inventory[p.items[c]])
	}
	return p.Choices[c], item
}

// addDifference adds df to diffs: to the last one, the same a few turns
// before on the floor, as one more time.
func addDifference(diffs []Difference, df Difference) []Difference {
	if k := len(diffs); k > 0 && diffs[k-1].Depth == df.Depth && diffs[k-1].Player == df.Player &&
		diffs[k-1].Bot == df.Bot && diffs[k-1].Rule == df.Rule && df.Turn-diffs[k-1].Last <= 2 {
		diffs[k-1].Times++
		diffs[k-1].Last = df.Turn
		return diffs
	}
	return append(diffs, df)
}

// botDecision returns what the bot decided with action: the action, or
// the command of its plan, with its item.
func botDecision(g *Game, b *Bot, action string) decision {
	switch action {
	case "inventory":
		if len(b.plan) == 2 && b.plan[0].item != nil {
			return decision{Kind: b.plan[1].label, With: g.Name(b.plan[0].item)}
		}
		// A pot to put an item in (putIn, a pot tried: probePot): both.
		if len(b.plan) == 3 && b.plan[0].item != nil && b.plan[2].item != nil {
			return decision{Kind: b.plan[1].label, With: trf("%sに%s", g.Name(b.plan[0].item), g.Name(b.plan[2].item))}
		}
		// What is in a pot of keeping, taken out or used (takeOutOf):
		// the pot and the command, as the player's.
		if len(b.plan) == 4 && b.plan[0].item != nil && b.plan[2].item != nil {
			return decision{Kind: b.plan[3].label, With: g.Name(b.plan[0].item)}
		}
	case "foot":
		if len(b.plan) == 1 {
			with := tr("足元の物")
			if it := g.foot(); it != nil {
				with = trf("足元の%s", g.Name(it))
			}
			return decision{Kind: b.plan[0].label, With: with}
		}
	}
	if action == "attack" && whiff(g) {
		action = "wait"
	}
	if k := actionKinds[action]; k != "" {
		return decision{Kind: k}
	}
	return decision{Kind: action}
}

// compareLines returns the report of the comparison c of a replay: how
// many differences, which kinds how often, each one, the chores of the
// bot left out, and the traps the player stepped on.
func compareLines(rp *Replay, name string, style BotStyle, c *Comparison) []string {
	total := 0
	kinds := map[string]int{}
	for _, d := range c.Diffs {
		total += d.Times
		kinds[trf("%s → %s［%s］", d.Player.Kind, d.Bot.Kind, d.Rule)] += d.Times
	}
	lines := []string{
		trf("リプレイと Bot（%s）の比較  %s  シード %s", style.String(), name, rp.Seed),
		trf("判断 %d 回のうち、Bot なら違う種類の行動をした場面 %d 回（%d 件）。移動の向きの違いは数えない。", c.Decisions, total, len(c.Diffs)),
		tr("敵が見えている時の移動は、一番近い敵に近づく・離れる・横に動くで分ける。何もない所への空振りは足踏みと数える。"),
		"",
		tr("■ 内訳（プレイヤーの行動 → Bot の行動［Bot のルール］）"),
	}
	lines = append(lines, countLines(kinds)...)
	lines = append(lines, "", tr("■ 一覧（階、ターン、HP、見えている敵（うち隣）、持ち物）"))
	for _, d := range c.Diffs {
		lines = append(lines, differenceLine(d, true))
	}
	lines = append(lines, "", tr("■ Bot の家事（装備・識別・壺など。比較から外し、Bot がまずそれを選んだ回数だけ数える）"))
	lines = append(lines, countLines(c.Chores)...)
	lines = append(lines, "", tr("■ プレイヤーが見つけた罠を踏んだ手"))
	for _, d := range c.Traps {
		lines = append(lines, differenceLine(d, false)+trf("  罠: %s", d.Trap))
	}
	return lines
}

// countLines are the lines of counts, the most first.
func countLines(counts map[string]int) []string {
	var ks []string
	for k := range counts {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if counts[ks[i]] != counts[ks[j]] {
			return counts[ks[i]] > counts[ks[j]]
		}
		return ks[i] < ks[j]
	})
	var lines []string
	for _, k := range ks {
		lines = append(lines, fmt.Sprintf("%6d  %s", counts[k], k))
	}
	return lines
}

// differenceLine is the line of the decision d; with times, the turns it
// lasted.
func differenceLine(d Difference, times bool) string {
	at := fmt.Sprintf("T%d", d.Turn)
	if times && d.Times > 1 {
		at = fmt.Sprintf("T%d-%d ×%d", d.Turn, d.Last, d.Times)
	}
	return strings.TrimRight(trf("%2dF  %-16s HP %3d/%-3d  敵 %d(%d)  持 %2d  プレイヤー: %s  /  Bot: %s［%s］",
		d.Depth, at, d.HP, d.MaxHP, d.Enemies, d.Adjacent, d.Carried, d.Player.String(), d.Bot.String(), d.Rule), " ")
}

// CompareReport reads the replay file path, and returns the report of
// its comparison with a bot of style.
func CompareReport(path string, style BotStyle) ([]string, error) {
	rp, err := ReadReplay(path)
	if err != nil {
		return nil, err
	}
	d, err := loadDungeon(rp.Dungeon)
	if err != nil {
		return nil, fmt.Errorf("dungeon %q: %w", rp.Dungeon, err)
	}
	c, err := CompareBot(rp, d, style)
	if err != nil {
		return nil, err
	}
	return compareLines(rp, d.Name, style, c), nil
}
