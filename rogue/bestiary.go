package rogue

// showBestiary shows the names of the monsters that appear on this floor
// (monster_table.txt; any answer closes it), in the order of the table:
// what a player would look up in a guide (Shougo 2026-11-29, as
// siren_helper shows; the names only). It costs no turn.
func (g *Game) showBestiary() {
	var names []string
	seen := map[string]bool{}
	f := g.monsterFloor()
	for _, r := range g.Dungeon.MonsterRows {
		if f < r.First || f > r.Last || r.Weight <= 0 || seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if def := g.Dungeon.Monster(r.ID); def != nil {
			names = append(names, def.Name)
		}
	}
	if len(names) == 0 {
		g.say("この階に出るモンスターはいない。")
		return
	}
	g.Prompt = &Prompt{Title: trf("この階に出るモンスター（%dF）", g.Depth), Choices: names, kind: promptInfo, unrecorded: true}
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
