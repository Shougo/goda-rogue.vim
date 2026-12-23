package rogue

import (
	"io/fs"
	"math/big"
	"strconv"
	"strings"
)

// strengths.txt (optional, Shougo 2026-12-06: the monsters of rank 2 of
// ゴーゴー果て stronger, with no copy of 果て's monsters.txt) changes the
// numbers of the monsters by rates:
//
//	対象	HP	攻撃	防御
//	ランク2	6/5	6/5	-
//	kuma2	3/2	-	-
//
// 対象 is a monster (ID) or ランクN (the monsters of the rank); HP, 攻撃
// and 防御 are rates as weights.txt's (N, N/M or a decimal; - for none),
// the numbers times them, rounded, 1 at least (0 stays 0). A monster
// named again takes the rates again.

// strengthsFile is the file of loadStrengths.
const strengthsFile = "strengths.txt"

// loadStrengths reads strengths.txt, if any, and changes the numbers of
// the monsters.
func (l *loader) loadStrengths(d *Dungeon) {
	if _, err := fs.Stat(l.fsys, strengthsFile); err != nil {
		return
	}
	for _, row := range l.table(strengthsFile, "対象", "HP", "攻撃", "防御") {
		var rs rates
		ok := true
		for i, col := range []string{"HP", "攻撃", "防御"} {
			v := row.cols[col]
			if v == "-" {
				continue
			}
			r, good := new(big.Rat).SetString(v)
			if !good || r.Sign() < 0 {
				l.errorf(row.file, row.n, "%s: want N, N/M, a decimal or -, not %q", col, v)
				ok = false
				continue
			}
			rs[i] = r
		}
		if !ok {
			continue
		}
		target := row.cols["対象"]
		rank, isRank := strings.CutPrefix(target, "ランク")
		n, err := strconv.Atoi(rank)
		isRank = isRank && err == nil
		found := false
		s := strengthRow{rates: rs}
		for _, m := range d.Monsters {
			if m.ID != target && !(isRank && m.Rank == n) {
				continue
			}
			found = true
			for i, v := range []*int{&m.HP, &m.Attack, &m.Defense} {
				if rs[i] != nil {
					*v = rateTimes(rs[i], *v)
				}
			}
			m.rates = m.rates.times(rs)
			s.name = m.Name
		}
		if !found {
			l.errorf(row.file, row.n, "対象: no monster %q", target)
			continue
		}
		if isRank {
			s.rank, s.name = n, ""
		}
		d.strengths = append(d.strengths, s)
	}
}

// rateTimes is n times rate, rounded half up, 1 at least where n was more
// than 0 and rate is (0 times anything stays 0).
func rateTimes(rate *big.Rat, n int) int {
	if n <= 0 {
		return n
	}
	r := new(big.Rat).Mul(rate, new(big.Rat).SetInt64(int64(n)))
	v := new(big.Int).Quo(new(big.Int).Add(new(big.Int).Mul(r.Num(), big.NewInt(2)), r.Denom()), new(big.Int).Mul(r.Denom(), big.NewInt(2)))
	if rate.Sign() > 0 {
		return max(int(v.Int64()), 1)
	}
	return 0
}
