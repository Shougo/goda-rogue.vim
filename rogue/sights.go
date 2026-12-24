package rogue

import (
	"slices"
	"strings"
)

// The window of what the player sees (Shougo 2026-12-07): what look lists,
// shown all the time (the action sights, or look), each with what matters
// at a glance: an enemy's HP and the damage either way, where each is.
// Watching a bot, or with one playing the run, each item tells what the
// bot makes of it: to see why it walked past one.

// sightList is the window of what the player sees, the nearest first;
// with b, what the bot makes of each item.
func (g *Game) sightList(b *Bot) *ItemList {
	l := &ItemList{Title: tr("見えるもの")}
	if b != nil && b.rule != "" {
		l.Lines = append(l.Lines, trf("Bot：%s", b.rule))
	}
	for _, s := range g.seen() {
		name, _ := g.sightName(s)
		parts := []string{name}
		if m := s.monster; m != nil && !g.onlySensed(m) {
			parts = append(parts, g.monsterGlance(m))
		}
		parts = append(parts, g.whereIs(s.pos))
		if b != nil && s.item != nil {
			parts = append(parts, "Bot："+b.itemView(g, s.item))
		}
		l.Lines = append(l.Lines, strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "  "))
	}
	if len(l.Lines) == 0 || b != nil && len(l.Lines) == 1 {
		l.Lines = append(l.Lines, tr("見えるものはない"))
	}
	return l
}

// monsterGlance is what matters of m at a glance: its HP, and for an
// enemy, the damage of a blow either way with the blows to 0 HP, and
// whether it sleeps.
func (g *Game) monsterGlance(m *Monster) string {
	if m.Ally {
		// (That it is one, and its level: sightName.)
		return trf("HP %d/%d", m.HP, m.MaxHP)
	}
	if m.Keeper && !m.Angry {
		return tr("店主")
	}
	lo, hi := g.blowRange(m)
	tlo, thi := g.hitRange(m)
	s := trf("HP %d/%d  与 %s  受 %s", m.HP, m.MaxHP, blowsText(m.HP, lo, hi), blowsText(g.HP, tlo, thi))
	harms := len(specialHarms(m))
	if a, ok := m.ability(AbilityDrain); ok {
		// (Its number: 40 HP of 69 at a blow, told as 特殊 only.)
		s += trf("＋吸収 %d", a.Values[1])
		harms--
	}
	if n := g.criticalMost(m, thi); n > 0 {
		// (Claude's playtest, 2026-12-24: 62 of a 剣聖 told as 20〜26
		// ended the run.)
		s += trf("＋痛恨 %d", n)
		harms--
	}
	// (An archer hits harder from afar than told, a bird from a knight's
	// move whatever the defense: Claude's playtest, 2026-12-24.)
	if n := g.shotMost(m); n > 0 {
		s += trf("＋射撃 %d", n)
		harms--
	}
	if a, ok := m.ability(AbilityKnight); ok {
		s += trf("＋舞い降り %d", g.weakened(a.Values[0]))
		harms--
	}
	if harms > 0 {
		// (Of the plain blows: more by its abilities.)
		s += tr("＋特殊")
	}
	// (Its other states: whether to wave a staff at it again.)
	awake := *m
	if m.Dozing || m.Asleep > 0 && !m.snared {
		s += "  " + tr("眠っている")
		awake.Asleep = 0
	}
	if names := awake.stateNames(); len(names) > 0 {
		s += "  " + strings.Join(names, " ")
	}
	return s
}

// blowsText is the damage of blows of lo to hi, with how many of them
// take hp HP: none, of no damage (Claude's playtest, 2026-12-24: "0（1発）"
// while the player was 無敵).
func blowsText(hp, lo, hi int) string {
	if hi == 0 {
		return "0"
	}
	return trf("%s（%d発）", span(lo, hi), blowsFor(hp, lo, hi))
}

// itemView says what the bot makes of the item it on the floor: that it
// goes for it, or why not.
func (b *Bot) itemView(g *Game, it *Item) string {
	full := len(g.Inventory) >= g.Dungeon.Rules.Capacity
	switch {
	case it.ForSale:
		return tr("店の品")
	case it.Stuck:
		return tr("床にはりついている")
	case g.NoPickup:
		return tr("拾えない")
	case it.Pos == g.Player:
		return tr("足元")
	case it.Def.Category == CategoryMoney:
		return tr("拾う")
	case useless(g, it):
		return tr("いらない（使い道がないか、同じ使い道の物を持っている）")
	case keepersSpot(g, it.Pos):
		return tr("店主の場所")
	case !full:
		return tr("拾う")
	case b.gaveUpOn == g.Level && b.gaveUp[it] && it.Def.Category != CategoryFood:
		return tr("持ち物がいっぱい：入れ替えをあきらめた")
	}
	low := b.workOutLeast(g, it)
	if low == nil {
		return trf("持ち物がいっぱい：入れ替えるほどの値打ちがない（%.0f）", b.worth(g, it, true))
	}
	return trf("持ち物がいっぱい：%sと入れ替える（%.0f と %.0f）", g.Name(low), b.worth(g, it, true), b.worth(g, low, false))
}
