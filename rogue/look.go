package rogue

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// promptLook asks which of what the player sees to look at.
const promptLook = "look"

// hiddenNames are the names of what hides things in rock (hidden.go), as
// the player reads them.
var hiddenNames = map[HiddenKind]string{HiddenPillar: phrase("柱"), HiddenSparkle: phrase("キラキラ壁")}

// speedNames are the speeds as the player reads them.
var speedNames = map[Speed]string{SpeedSlow: phrase("鈍足"), SpeedNormal: phrase("通常"), SpeedDouble: phrase("倍速"), SpeedMoveDouble: phrase("移動倍速")}

// sight is something the player sees: a monster or an item.
type sight struct {
	pos     Point
	monster *Monster
	item    *Item
	trap    *Trap
	// stairs: the stairs (or what looks like them, a decoy).
	stairs bool
	// hidden: a pillar or a sparkling wall (hidden.go).
	hidden *Hidden
}

// inSight says whether the player sees (or senses) s now, not only
// remembers it: what lies on a tile seen stays among the sights.
func (g *Game) inSight(s sight) bool {
	return s.monster != nil || g.Visible(s.pos) || s.item != nil && g.sensesItem(s.pos)
}

// lookAround asks which of the monsters and items the player sees to look
// at, the nearest first, and shows the window of them (sights.go). It
// costs no turn.
func (g *Game) lookAround() {
	sights := g.seen()
	if len(sights) == 0 {
		g.say("見えるものはない。")
		return
	}
	g.ShowSights = true
	p := &Prompt{Title: phrase("見えるもの"), kind: promptLook}
	for _, s := range sights {
		name, group := g.sightName(s)
		p.Choices = append(p.Choices, name+"  "+g.whereIs(s.pos))
		// (Their glyphs colored as on the map.)
		p.Groups = append(p.Groups, group)
	}
	g.Prompt = p
	g.sights = sights
}

// shown says whether the map shows m to the player.
func (g *Game) shown(m *Monster) bool {
	return !g.hidden(m) && (m.Ally || g.Visible(m.Pos) || g.sensesMonster(m.Pos))
}

// covered says whether a monster shown stands on p, over what lies there
// (one not shown would give itself away by it).
func (g *Game) covered(p Point) bool {
	m := g.MonsterAt(p)
	return m != nil && g.shown(m)
}

// seen are what the player sees, the nearest first: the monsters, the
// items, the traps found, the pillars and sparkling walls, the stairs.
func (g *Game) seen() []sight {
	var sights []sight
	for _, m := range g.Monsters {
		if g.shown(m) {
			sights = append(sights, sight{pos: m.Pos, monster: m})
		}
	}
	for _, it := range g.Items {
		if g.IsSeen(it.Pos) && g.itemShown(it.Pos) && !g.covered(it.Pos) || g.sensesItem(it.Pos) {
			sights = append(sights, sight{pos: it.Pos, item: it})
		}
	}
	for _, t := range g.Traps {
		if t.Found && g.IsSeen(t.Pos) && !g.covered(t.Pos) {
			sights = append(sights, sight{pos: t.Pos, trap: t})
		}
	}
	// The pillars and the sparkling walls seen (Shougo 2026-12-06: what
	// they were did not show).
	// (In the order of the tiles: a map has none, and the choices must
	// stay the same for a replay.)
	var hidden []Point
	for p := range g.Level.Hidden {
		if g.Level.At(p) == TileRock && g.IsSeen(p) {
			hidden = append(hidden, p)
		}
	}
	slices.SortFunc(hidden, func(a, b Point) int { return cmp.Or(a.Y-b.Y, a.X-b.X) })
	for _, p := range hidden {
		sights = append(sights, sight{pos: p, hidden: g.Level.Hidden[p]})
	}
	// The stairs seen, where they show (Muse's play, Shougo 2026-12-05:
	// where they are from the player, to plan the way).
	stairs := []Point{g.Stairs}
	for _, d := range g.Decoys {
		stairs = append(stairs, d.Pos)
	}
	for _, p := range stairs {
		if p != g.Player && p.X >= 0 {
			if glyph, _ := g.glyph(p); glyph == glyphStairs {
				sights = append(sights, sight{pos: p, stairs: true})
			}
		}
	}
	slices.SortStableFunc(sights, func(a, b sight) int {
		return chebyshev(a.pos, g.Player) - chebyshev(b.pos, g.Player)
	})
	return sights
}

// sightName is the name of what the player sees, its glyph first, and
// the highlight group of the glyph.
func (g *Game) sightName(s sight) (name, group string) {
	switch {
	case s.monster != nil && g.onlySensed(s.monster):
		name = glyphSensed + " " + tr("何かの気配")
	case s.monster != nil:
		name, group = s.monster.Glyph+" "+s.monster.Name, monsterGroup(s.monster)
		if s.monster.Ally {
			// (Of the kind of an enemy often: Claude's playtest,
			// 2026-12-24.)
			name += trf("（仲間 Lv%d）", s.monster.Level)
		}
	case s.trap != nil:
		name, group = glyphTrap+" "+s.trap.Def.Name, hlTrap
	case s.stairs:
		name, group = glyphStairs+" "+tr("階段"), hlStairs
	case s.hidden != nil:
		glyph, hl := glyphPillar, hlPillar
		if s.hidden.Kind == HiddenSparkle {
			glyph, hl = glyphSparkle, hlSparkle
		}
		name, group = glyph+" "+tr(hiddenNames[s.hidden.Kind]), hl
	default:
		name = g.Label(s.item)
	}
	return name, group
}

// whereIs says where p is from the player: "右5 上2".
func (g *Game) whereIs(p Point) string {
	dx, dy := p.X-g.Player.X, p.Y-g.Player.Y
	s := ""
	switch {
	case dx > 0:
		s += trf("右%d", dx)
	case dx < 0:
		s += trf("左%d", -dx)
	}
	if dx != 0 && dy != 0 {
		s += " "
	}
	switch {
	case dy > 0:
		s += trf("下%d", dy)
	case dy < 0:
		s += trf("上%d", -dy)
	}
	return s
}

// lookAt tells about the sight n of the prompt.
func (g *Game) lookAt(n int) {
	s := g.sights[n]
	g.sights = nil
	if s.item != nil {
		// What the player knows of it, as of one under it (the goods
		// of a shop told nothing from afar).
		g.sayf("%sが落ちている。", g.describe(s.item))
		g.showInfo(s.item)
		return
	}
	if t := s.trap; t != nil && t.Def.Effect == TrapHunger {
		// (How much: two kinds of it, 10 and 50, looked the same.)
		g.sayf("%s：満腹度が %d 下がる。", t.Def.Name, t.Def.Strength)
		return
	} else if t != nil {
		g.sayf("%s：%s", t.Def.Name, trapTexts[t.Def.Effect])
		g.sayEnemyTrap(t)
		return
	}
	if s.stairs {
		g.say("階段がある。")
		return
	}
	if h := s.hidden; h != nil {
		g.sayf("%s：攻撃すると壊れて、中に隠れた道具か罠か魔物が出てくる（トンネルの杖や、掘る力のある武器でも壊れる）。", tr(hiddenNames[h.Kind]))
		return
	}
	m := s.monster
	if g.onlySensed(m) {
		g.say("何かの気配がする。")
		return
	}
	lines := g.monsterLines(m)
	if t := g.correctionText(m); t != "" && !m.Ally {
		// (On the line of the numbers: few messages show at once.)
		lines[0] += trf("（%s）", t)
	}
	for _, l := range lines {
		g.say(l)
	}
	if m.Ally {
		g.say("仲間のほうへ歩くと、場所を入れ替わる。")
		// The prompt hides the messages: its title tells the status.
		g.askOrder(m, lines[0])
	}
}

// monsterLines tell about m: a monster looked at, or one of the kinds of
// the floor looked up (bestiary.go).
func (g *Game) monsterLines(m *Monster) []string {
	msg := trf("%s：ランク%d  %s", m.Name, m.Rank, speedNames[m.Speed])
	switch {
	case m.Ally:
		msg += trf("  仲間 Lv%d  HP %d/%d  攻撃 %d  防御 %d  %s  命令：%s", m.Level, m.HP, m.MaxHP, m.Attack, m.Defense,
			expText(m.Gained, g.Dungeon.Growth[m.Def.Growth], m.Level), m.order())
	case m.Keeper && !m.Angry:
		msg += tr("  店主")
	case m.Angry, m.Enraged:
		msg += tr("  怒っている")
	case m.Dozing:
		msg += tr("  眠っている")
	}
	if !m.Ally {
		// (Its max HP: Shougo 2026-11-29.) One that came after the floor
		// began gives no EXP, and says so (Muse's play: the EXP came or
		// not, as it seemed).
		// (Its HP now too: what the player could count from the blows,
		// told. Shougo 2026-12-07.)
		if m.Spawned && m.Called {
			msg += trf("  HP %d/%d  攻撃 %d  防御 %d  経験値 0（呼ばれて湧いた）", m.HP, m.MaxHP, m.Attack, m.Defense)
		} else if m.Spawned && m.Early {
			msg += trf("  HP %d/%d  攻撃 %d  防御 %d  経験値 %d（後から湧いた、落とし物なし）", m.HP, m.MaxHP, m.Attack, m.Defense, m.EXP)
		} else if m.Spawned {
			msg += trf("  HP %d/%d  攻撃 %d  防御 %d  経験値 0（後から湧いた）", m.HP, m.MaxHP, m.Attack, m.Defense)
		} else {
			msg += trf("  HP %d/%d  攻撃 %d  防御 %d  経験値 %d", m.HP, m.MaxHP, m.Attack, m.Defense, m.EXP)
		}
	}
	if m.swallowed > 0 {
		msg += trf("（飲み込んだ %d 個 攻撃 +%d）", m.swallowed, m.risen)
	}
	if names := m.stateNames(); len(names) > 0 {
		msg += tr("  状態：") + strings.Join(names, " ")
	}
	if len(m.Def.Attrs) > 0 {
		msg += "  " + strings.Join(m.Def.Attrs, "  ")
	}
	lines := []string{msg}
	if !m.Ally {
		lines = append(lines, g.damageText(m))
	}
	if len(m.Def.Abilities) > 0 {
		var texts []string
		for _, a := range m.Def.Abilities {
			if t := allyText(a, m); m.Ally && t != "" {
				texts = append(texts, t)
				continue
			}
			texts = append(texts, g.abilityText(a))
		}
		text := strings.Join(texts, tr("。")) + tr("。")
		if m.Sealed {
			text = tr("（封印中）") + text
		}
		lines = append(lines, text)
	}
	if m.Def.Description != "" {
		lines = append(lines, m.Def.Description)
	}
	return lines
}

// stateNames are the names of the states m is in (States.names); held in a
// trap of トラばさみ, that, not asleep.
func (m *Monster) stateNames() []string {
	states := m.States
	var names []string
	if m.snared && m.Asleep > 0 {
		names, states.Asleep = append(names, trf("トラばさみ(%d)", m.Asleep)), 0
	}
	return append(names, states.names(phrase("封印"), m.Ally)...)
}

// abilityText tells what the ability a does, from its numbers.
func (g *Game) abilityText(a Ability) string {
	v := a.Values
	line := func(reach int) string {
		return trf("直線上%dマス以内から", reach)
	}
	switch a.Name {
	case AbilityAnger:
		return trf("HPが%d%%以下になると怒り、攻撃が%d%%になる", v[0], v[1])
	case AbilityCritical:
		return trf("攻撃の%d%%が痛恨の一撃（ダメージ%d%%）", v[0], v[1])
	case AbilityErratic:
		return trf("行動の%d%%はふらふら歩く", v[0])
	case AbilityCharge:
		return line(v[0]) + trf("突進してくる（ダメージ%d、吹き飛ばす）", v[1])
	case AbilityPull:
		from := line(v[0])
		if v[0] == 0 {
			from = tr("同じ部屋のどこからでも")
		}
		s := from + trf("%d%%で引き寄せる", v[1])
		if v[2] == 1 {
			s += tr("（そのあと殴る）")
		}
		return s
	case AbilityPoison:
		if v[2] > 0 {
			return trf("殴りが当たると%d%%で、ちからを%d、ちからの最大値を%d下げる", v[0], v[1], v[2])
		}
		return trf("殴りが当たると%d%%で、ちからを%d下げる", v[0], v[1])
	case AbilityForget:
		return trf("隣から%d%%で、殴る代わりに物忘れの呪文：識別した道具を%dつ忘れさせる（2つ目からは最初と同じ種類の道具）", v[0], v[1])
	case AbilityStrip:
		what := tr("武器か盾")
		if v[2] == 1 {
			what = tr("武器・盾・腕輪")
		}
		if v[1] == stripAll {
			return trf("隣から%d%%で、殴る代わりに%sを全部外す（呪われていても外れる。何も装備していなければ殴る）", v[0], what)
		}
		return trf("隣から%d%%で、殴る代わりに%sを%dつ外す（呪われていても外れる）", v[0], what, v[1])
	case AbilityLevelDrain:
		return trf("隣から%d%%で、殴る代わりにレベルを%d下げる（外れない）", v[0], v[1])
	case AbilityDrain:
		return trf("殴りが当たると%d%%で、防御に関係なくHPを%d吸い取る", v[0], v[1])
	case AbilityBreath, AbilityFrost, AbilityVenom:
		var from string
		switch {
		case v[0] == 0:
			from = tr("直線上から")
		case v[0] == 1:
			from = tr("同じ部屋のどこからでも")
		case v[0] >= breathFloor:
			from = tr("フロアのどこからでも")
		default:
			from = trf("%dマス以内から壁ごしにも", v[0])
		}
		switch a.Name {
		case AbilityFrost:
			return from + trf("%d%%で冷気を吐く（ダメージ%d、防御力は関係ない。当たると鈍足）", v[1], v[2])
		case AbilityVenom:
			return from + trf("%d%%で毒の息を吐く（ダメージ%d、防御力は関係ない。当たるとちから-%d）", v[1], v[2], v[3])
		}
		return from + trf("%d%%で炎を吐く（ダメージ%d、防御力は関係ない）", v[1], v[2])
	case AbilityShoot:
		s := trf("直線上%dマス以内から%sを撃つ", v[0], g.Dungeon.Item(a.Item).Name)
		if v[1] < 100 {
			s += trf("（%d%%）", v[1])
		}
		if v[3] == 1 {
			s += tr("（貫通）")
		}
		return s
	case AbilityMagic:
		es := make([]string, len(a.Effects))
		for i, e := range a.Effects {
			es[i] = string(e)
		}
		return line(v[0]) + trf("%d%%で杖を振る（%s）", v[1], strings.Join(es, tr("、")))
	case AbilitySplit:
		return trf("殴ると%d%%で分裂する", v[0])
	case AbilityRot:
		return rotText(v)
	case AbilityCurse:
		return curseText(v)
	case AbilityHunger:
		return hungerText(v)
	case AbilityWarp:
		return warpText(v)
	case AbilityHeal:
		return trf("%d%%で、見えている傷ついた仲間のHPを%d回復する", v[0], v[1])
	case AbilityCheer:
		if v[1] > 0 && v[2] > 0 {
			return trf("%d%%で、見えている仲間のランクを上げる（同じ相手は一度だけ。祈る者どうしは上げない）。仲間になると、主のために祈る：次のレベルまでの経験値の%d%%を、1フロアに%d回まで", v[0], v[1], v[2])
		}
		return trf("%d%%で、見えている仲間のランクを上げる（同じ相手は一度だけ。祈る者どうしは上げない）", v[0])
	case AbilitySummon:
		return trf("主人公が見えていると%d%%で、同じ階の起きている仲間を主人公の隣に呼び寄せる（%d回まで）", v[0], v[1])
	case AbilityCopy:
		return tr("攻撃と防御が主人公と同じになる。封印すると、どちらも1に戻る")
	case AbilityPack:
		return trf("%d匹の仲間と群れで現れる", v[0])
	case AbilityFlee:
		return tr("プレイヤーから逃げる。追い詰められると戦う。他のモンスターに狩られる（倒したモンスターはランクが上がる）")
	case AbilityTrap:
		return trf("%d%%で足元に罠を仕掛ける（1フロアに%dつまで）。倒すとそこに罠が残る", v[0], trapsHidden)
	case AbilityLong:
		return tr("まっすぐ2マス先まで攻撃が届く")
	case AbilityBlink:
		return trf("見えていると%d%%で目の前に現れる", v[0])
	case AbilityKnight:
		return trf("桂馬のように跳んで動く。桂馬の位置から舞い降りて%dのダメージ（防御は効かない）", v[0])
	case AbilityInvisible:
		return tr("姿が見えない。目薬草を飲むと、その階では見える")
	case AbilityWalls:
		return tr("壁の中を通り抜けて動き、壁の中からも、壁の角ごしにも攻撃してくる")
	case AbilitySense:
		return tr("どこにいても主人公の居場所を知っていて、まっすぐ向かってくる")
	case AbilityRevive:
		return trf("一度倒しても、最大HPの%d%%で起き上がる", v[0])
	case AbilityExplode:
		return trf("HPが%d%%以下になると、1ターンおいて爆発する。周りのHPを%d%%減らし、周りの道具を燃やす", v[0], v[1])
	case AbilityStill:
		return tr("その場から動かない")
	case AbilityWeb:
		return line(v[0]) + trf("%d%%で糸を飛ばす。当たると%dターン、移動しかできない", v[1], v[2])
	case AbilityHold:
		return holdText(v)
	case AbilityBurn:
		return tr("投げたものや矢は燃やされて効かない。殴るしかない")
	case AbilitySynthesis:
		// (What a monster only does, as in Shiren: Shougo 2026-12-06,
		// nothing told it.)
		s := trf("投げた道具を%d個まで飲み込んで合成し、倒すと落とす。1個飲むごとに攻撃が%d%%上がる。先に飲んだ武器か盾に、後で飲んだ草などの印も付く（異種合成）", v[0], synthAttackRate)
		if v[1] > 0 {
			s += trf("。隣にいると%d%%で、持っている武器か盾を吸い込む（装備中のものも）", v[1])
		}
		return s
	case AbilitySteal:
		if v[1] != stealItems {
			if v[0] < 100 {
				return trf("隣にいると%d%%でお金を盗み、ワープして逃げる（倒すと盗んだものを落とす）", v[0])
			}
			return tr("隣にいるとお金を盗み、ワープして逃げる（倒すと盗んだものを落とす）")
		}
		what := trf("道具を%d個", v[2])
		if v[3] == 1 {
			what = trf("装備中のものも含めて道具を%d個", v[2])
		}
		if v[0] < 100 {
			return trf("隣にいると%[1]d%%で%[2]sを盗み、ワープして逃げる（倒すと盗んだものを落とす）", v[0], what)
		}
		return trf("隣にいると%sを盗み、ワープして逃げる（倒すと盗んだものを落とす）", what)
	case AbilityThrow:
		where := line(v[0])
		if v[2] == 1 {
			where = trf("%dマス以内の見える所なら", v[0])
		}
		return where + trf("%d%%で、足元の道具を投げつけてくる（草はその効果が出る）。プレイヤーより先に、見える道具のところへ行く", v[1])
	case AbilityDodge:
		if v[0] < 100 {
			return trf("投げた道具や矢を%d%%でかわす", v[0])
		}
		return tr("投げた道具や矢をかわす")
	case AbilityNoMagic:
		return tr("杖の魔法弾も巻物も効かない")
	case AbilityReflect:
		what := [...]string{tr("杖の魔法弾"), tr("杖の魔法弾と矢"), tr("杖の魔法弾と、矢や投げた道具")}[v[1]]
		if v[0] < 100 {
			return trf("%[1]d%%で%[2]sをはね返す", v[0], what)
		}
		return trf("%sをはね返す", what)
	case AbilityRuin:
		what := [...]string{tr("杖の回数を0にする"), tr("草か巻物を1つなくす"), tr("壺を普通の壺に変える"), tr("杖の回数を0にするか、草か巻物をなくすか、壺を普通の壺に変える")}[v[1]]
		return trf("隣にいると%d%%で、持ち物の%s（盗みよけで防げる）", v[0], what)
	case AbilityAfflict:
		where := tr("隣にいると")
		switch {
		case v[1] == 1:
			where = tr("見えていると")
		case v[1] >= 2:
			where = trf("%dマス以内で見えていると", v[1])
		}
		if v[2] == afflictCrack {
			return trf("%s%d%%で、装備している腕輪にひびを1段階入れる（2つならどちらか。ひびが多すぎると壊れる。腕輪がないと失敗する）", where, v[0])
		}
		if v[2] == afflictMute {
			return trf("%s%d%%で、口を封じる（その階のあいだ）", where, v[0])
		}
		what := [...]string{tr("目つぶし（隣しか見えない）にする"), tr("眠らせる"), tr("混乱させる"), tr("攻撃力か防御力を下げる（30%、その階のあいだ）")}[v[2]]
		return trf("%s%d%%で、%dターン%s", where, v[0], v[3], what)
	case AbilityRust:
		what := [...]string{tr("装備している武器か盾を%dさびさせる"), tr("装備している武器と盾を%dさびさせる"), tr("装備している武器か盾を%dさびさせるか、印を1つ消す")}[v[2]]
		return trf("攻撃しない。隣にいると%d%%で、", v[0]) + trf(what, v[1]) + tr("（サビよけの印を先に消す。素の能力のサビよけには効かない）")
	case AbilityMimic:
		if v[0] == mimicDeep {
			return tr("道具や階段に化け、持ち物の中でも気づかれない（使うか、次のフロアで正体を現す。識別で見破れる）")
		}
		return tr("道具や店の品に化ける（拾おうとすると正体を現す。気配察知や目薬で見破れる）")
	}
	return string(a.Name)
}

// damageText tells the damage of a blow of the player at m and of one of
// m at the player, when they hit, and how many blows bring the HP to 0 so
// (Shougo 2026-12-07: a roguelike's players reckon it with tools of
// their own; better told here), with the chance to hit of each. Not the
// other chances: 会心, its abilities.
func (g *Game) damageText(m *Monster) string {
	dealt, taken := g.damageTexts(m)
	return dealt + "  " + taken
}

// damageTexts are the two halves of damageText: the damage dealt, and the
// damage taken.
func (g *Game) damageTexts(m *Monster) (dealt, taken string) {
	lo, hi := g.blowRange(m)
	tlo, thi := g.hitRange(m)
	dealt = trf("与えるダメージ %s（あと %d 発）  命中 %d%%",
		span(lo, hi), blowsFor(m.HP, lo, hi), g.playerHitRate(m))
	if hi == 0 {
		dealt = tr("与えるダメージ 0（効かない）")
	}
	taken = trf("受けるダメージ（通常攻撃）%s（HP が尽きるまで %d 発）  命中 %d%%",
		span(tlo, thi), blowsFor(g.HP, tlo, thi), g.hitRateOf(m))
	if thi == 0 {
		taken = tr("受けるダメージ（通常攻撃）0（効かない）")
	}
	if names := specialHarms(m); len(names) > 0 {
		taken += trf("  ほかに %s（予測に含まない）", strings.Join(names, "・"))
	}
	return dealt, taken
}

// playerHitRate is the chance (%) a blow of the player hits m, with the
// seal of 必中 that makes some of those that miss hit (blow).
func (g *Game) playerHitRate(m *Monster) int {
	rate := evaded(g.Dungeon.Rules.PlayerHitRate, m, m.asleep())
	return rate + int(math.Round(float64(100-rate)*g.sealShare(SealSure)))
}

// blowsFor is how many blows of lo to hi damage take hp HP, at their mean
// (hi over 0: blows of no damage never do).
func blowsFor(hp, lo, hi int) int {
	return max(int(math.Ceil(float64(hp)/(float64(lo+hi)/2))), 1)
}

// harmAbilities are the abilities that hurt the player otherwise than by
// a plain blow, which the damage told leaves out (Muse's play, Shougo
// 2026-12-07: the bolt of blowing away of a 魔術師 hit harder than its
// blows, as told).
var harmAbilities = []AbilityName{AbilityCritical, AbilityCharge, AbilityPull, AbilityShoot, AbilityMagic, AbilityExplode, AbilityThrow, AbilityDrain, AbilityBreath, AbilityFrost, AbilityVenom, AbilityKnight}

// specialHarms are the names of the abilities of m that hurt the player
// otherwise than by a plain blow (not sealed).
func specialHarms(m *Monster) []string {
	var names []string
	for _, n := range harmAbilities {
		if _, ok := m.ability(n); ok {
			names = append(names, string(n))
		}
	}
	return names
}

// span is lo〜hi, or one number.
func span(lo, hi int) string {
	if lo == hi {
		return fmt.Sprint(lo)
	}
	return fmt.Sprintf("%d〜%d", lo, hi)
}

// shotMost is the most damage a shot of m does the player that hits (0:
// it does not shoot). It stands apart from its blow: the shot hurts by
// half the attack and the arrow.
func (g *Game) shotMost(m *Monster) int {
	a, ok := m.ability(AbilityShoot)
	if !ok {
		return 0
	}
	shares := g.randomShares()
	r := g.Dungeon.Rules
	attack := float64(m.shotAttack(g.Dungeon.Item(a.Item))) * shares[len(shares)-1]
	return g.weakened(max(int(attack*float64(r.DefenseK)/float64(r.DefenseK+g.Defense())+0.5), 1))
}

// randomShares are the least and the most of the randomness of a damage
// (damage: +-1/8), or none with the rule 固定.
func (g *Game) randomShares() []float64 {
	if g.Dungeon.Rules.Fixed {
		return []float64{1, 1}
	}
	return []float64{0.875, 1.125}
}

// blowRange is the least and the most damage a blow of the player that
// hits deals m, as Game.blow reckons it (not 会心).
func (g *Game) blowRange(m *Monster) (int, int) {
	r := g.Dungeon.Rules
	var out []int
	for _, f := range g.randomShares() {
		n := max(int(float64(g.Attack())*f*float64(r.DefenseK)/float64(r.DefenseK+m.Defense)+0.5), 1)
		if b := g.bracelet(EffectHungry); b != nil {
			n = int(math.Round(float64(n) * float64(100+b.Def.Strength) / 100))
		}
		if g.PowerUp > 0 {
			n = n * powerUpRate / 100
		}
		if g.Rage > 0 {
			n = n * rageRate / 100
		}
		if s := g.slayShare(m); s > 0 {
			n = int(math.Round(float64(n) * (1 + s)))
		}
		if s := g.sealShare(SealDesperate); s > 0 && g.HP*3 <= g.MaxHP {
			n = int(math.Round(float64(n) * (1 + s)))
		}
		out = append(out, g.harm(m, g.weakening(n)))
	}
	return out[0], out[1]
}

// hitRange is the least and the most damage a blow of m that hits deals
// the player, as Game.hitPlayer reckons it (not 痛恨).
func (g *Game) hitRange(m *Monster) (int, int) {
	r := g.Dungeon.Rules
	var out []int
	for _, f := range g.randomShares() {
		n := max(int(float64(m.Attack)*f*float64(r.DefenseK)/float64(r.DefenseK+g.Defense())+0.5), 1)
		if m.Rage > 0 {
			n = n * rageRate / 100
		}
		n = g.weakened(n)
		if b := g.bracelet(EffectSmallStomach); b != nil && n > 0 {
			n = max(int(math.Round(float64(n)*float64(100-b.Def.Strength)/100)), 1)
		}
		out = append(out, n)
	}
	return out[0], out[1]
}
