package rogue

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// What the numbers of the monsters are corrected by, told to the player
// (Shougo 2026-12-23: the numbers of a kind are not the same in every
// dungeon, which is fine as long as it shows somewhere): the rates of the
// dungeon (strengths.txt), the depth (deep.go) and the levels beyond the
// last rank (over.go). Looking at a monster tells its own, and the
// description of the dungeon in the menus those of all.

// rates are what the HP, the attack and the defense are multiplied by; nil
// for 1.
type rates [3]*big.Rat

// rateNames are what the rates are of.
var rateNames = [3]string{phrase("HP"), phrase("攻撃"), phrase("防御")}

// times is r times o.
func (r rates) times(o rates) rates {
	for i, n := range o {
		if n == nil {
			continue
		}
		if r[i] == nil {
			r[i] = big.NewRat(1, 1)
		}
		r[i] = new(big.Rat).Mul(r[i], n)
	}
	return r
}

// text tells the rates that are not 1, those alike together: "HP・攻撃
// 1.8倍"; "" when all are 1.
func (r rates) text() string {
	var texts []string
	var told [3]bool
	for i := range r {
		if told[i] || r[i] == nil || r[i].Cmp(big.NewRat(1, 1)) == 0 {
			continue
		}
		var names []string
		for j := i; j < len(r); j++ {
			if r[j] != nil && r[j].Cmp(r[i]) == 0 {
				told[j] = true
				names = append(names, tr(rateNames[j]))
			}
		}
		f, _ := r[i].Float64()
		texts = append(texts, trf("%s %s倍", strings.Join(names, tr("・")), rateNumber(f)))
	}
	return strings.Join(texts, " ")
}

// rateNumber is f to three decimals at most: 1.8, 0.825.
func rateNumber(f float64) string {
	return strconv.FormatFloat(math.Round(f*1000)/1000, 'f', -1, 64)
}

// correctionText tells what the numbers of m are corrected by, "" for
// nothing. The attack and the defense of a double are the player's
// (copycat.go).
func (g *Game) correctionText(m *Monster) string {
	r := m.Def.rates
	var texts []string
	if m.copies() {
		r[1], r[2] = nil, nil
	}
	if t := r.text(); t != "" {
		texts = append(texts, trf("強さの倍率 %s", t))
	}
	if m.Over > 0 && !m.copies() {
		pow := func(pct int) *big.Rat {
			n := big.NewRat(1, 1)
			for range m.Over {
				n.Mul(n, big.NewRat(int64(pct), 100))
			}
			return n
		}
		over := rates{nil, pow(g.Dungeon.Rules.OverAttack), pow(g.Dungeon.Rules.OverDefense)}
		if t := over.text(); t != "" {
			texts = append(texts, trf("ランク超過 %s", t))
		}
	}
	if m.Deep > 0 {
		if g.Dungeon.Rules.DeepAttackOnly {
			texts = append(texts, trf("深さ補正 攻撃 +%d%%", m.Deep))
		} else {
			texts = append(texts, trf("深さ補正 HP・攻撃 +%d%%", m.Deep))
		}
	}
	if len(texts) == 0 {
		return ""
	}
	return strings.Join(texts, "  ")
}

// strengthRow is a row of strengths.txt: the monsters of a rank, or the one
// named name (rank 0), and what their numbers are multiplied by.
type strengthRow struct {
	rank  int
	name  string
	rates rates
}

// corrections tell what the monsters of d are corrected by, a line each;
// none when they are as monsters.txt says.
func (d *Dungeon) corrections() []string {
	var lines []string
	for i := 0; i < len(d.strengths); {
		s := d.strengths[i]
		t := s.rates.text()
		// (The ranks in a row of the same rates together.)
		j := i + 1
		for s.rank > 0 && j < len(d.strengths) && d.strengths[j].rank == s.rank+j-i && d.strengths[j].rates.text() == t {
			j++
		}
		last := d.strengths[j-1].rank
		i = j
		switch {
		case t == "":
		case s.rank == 0:
			lines = append(lines, trf("敵の強さ：%s %s", s.name, t))
		case s.rank == 1 && last == maxRank:
			lines = append(lines, trf("敵の強さ：すべて %s", t))
		case s.rank == last:
			lines = append(lines, trf("敵の強さ：ランク%d %s", s.rank, t))
		default:
			lines = append(lines, trf("敵の強さ：ランク%d〜%d %s", s.rank, last, t))
		}
	}
	if r := d.Rules; r.DeepRate > 0 && r.DeepFrom <= d.Floors {
		what := phrase("HP・攻撃")
		if r.DeepAttackOnly {
			what = phrase("攻撃")
		}
		lines = append(lines, trf("深さ補正：%dF から %d 階ごとに 敵の%s +%d%% ずつ", r.DeepFrom, max(r.DeepEvery, 1), tr(what), r.DeepRate))
	}
	return lines
}

// allCorrections are the corrections of d, each once: those of some of its
// courses only with the names of the courses.
func (d *Dungeon) allCorrections() []string {
	plays := d.Plays()
	var lines []string
	courses := map[string][]string{}
	for _, c := range plays {
		dc := d
		if c != nil {
			dc = d.WithCourse(c)
		}
		name, _, _ := d.playTexts(c)
		for _, l := range dc.corrections() {
			if courses[l] == nil {
				lines = append(lines, l)
			}
			courses[l] = append(courses[l], name)
		}
	}
	for i, l := range lines {
		if len(courses[l]) < len(plays) {
			lines[i] = strings.Join(courses[l], tr("・")) + "： " + l
		}
	}
	return lines
}
