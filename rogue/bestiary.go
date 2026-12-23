package rogue

import "slices"

// promptBestiary asks which of the monsters of the floor to look up.
const promptBestiary = "bestiary"

// showBestiary shows the monsters that appear on this floor
// (monster_table.txt), in the order of the table: what a player would
// look up in a guide (Shougo 2026-11-29, as siren_helper shows). One
// chosen is told as looking at it tells, as it comes on this floor (the
// correction of the depth too), with the damage either way (Shougo
// 2026-12-07: the names only, before). It costs no turn.
func (g *Game) showBestiary() {
	var kinds []*MonsterDef
	seen := map[string]bool{}
	f := g.monsterFloor()
	for _, r := range g.Dungeon.MonsterRows {
		if f < r.First || f > r.Last || r.Weight <= 0 || seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if def := g.Dungeon.Monster(r.ID); def != nil {
			kinds = append(kinds, def)
		}
	}
	if len(kinds) == 0 {
		g.say("この階に出るモンスターはいない。")
		return
	}
	p := &Prompt{Title: trf("この階に出るモンスター（%dF）", g.Depth), kind: promptBestiary, unrecorded: true}
	for _, def := range kinds {
		p.Choices = append(p.Choices, def.Glyph+" "+def.Name+"  "+trf("ランク%d", def.Rank))
		// (Their glyphs colored by rank, as on the map.)
		hl := hlRank + string(rune('0'+def.Rank))
		if def.Over > 0 {
			hl = hlOver
		}
		p.Groups = append(p.Groups, hl)
	}
	g.Prompt = p
	g.kinds = kinds
}

// lookUp tells about the kind n of the bestiary prompt: one as it comes
// on this floor.
func (g *Game) lookUp(n int) {
	def := g.kinds[n]
	g.kinds = nil
	m := g.deepen(newMonster(def))
	// In a window as the list was (any answer closes it): not in the
	// messages, as the list is not in the replay.
	lines := g.monsterLines(m)
	// (The damage in two lines: in one, the end was cut.)
	dealt, taken := g.damageTexts(m)
	lines = slices.Replace(lines, 1, 2, dealt, taken)
	if t := g.correctionText(m); t != "" {
		lines = slices.Insert(lines, 1, t)
	}
	g.Prompt = &Prompt{Title: trf("この階に出るモンスター（%dF）", g.Depth), Choices: lines, Picture: def.picture(), kind: promptInfo, unrecorded: true}
}

// FloorKinds are the kinds of monsters that appear on the floor f
// (monster_table.txt), in the order of the table, with how often each
// appears (its weights added up), for cmd/floors and cmd/analyze.
func (d *Dungeon) FloorKinds(f int) ([]*MonsterDef, []int) {
	var defs []*MonsterDef
	var weights []int
	at := map[string]int{}
	for _, r := range d.MonsterRows {
		if f < r.First || f > r.Last || r.Weight <= 0 {
			continue
		}
		if i, ok := at[r.ID]; ok {
			weights[i] += r.Weight
			continue
		}
		if m := d.Monster(r.ID); m != nil {
			at[r.ID] = len(defs)
			defs = append(defs, m)
			weights = append(weights, r.Weight)
		}
	}
	return defs, weights
}

// Attacks is how many times a turn the monster attacks at most.
func (m *MonsterDef) Attacks() float64 {
	switch m.Speed {
	case SpeedSlow:
		return 0.5
	case SpeedDouble:
		return 2
	}
	return 1
}
