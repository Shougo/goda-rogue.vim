package rogue

import (
	"slices"
	"strings"
	"testing"
)

func TestInfo(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	sword := carry(g, "bokutou", 2)
	sword.Seals = []string{"会"}
	turn := g.Turn
	command(t, g, sword, commandInfo)
	want := []string{
		"木刀+2【会】（武器）",
		"攻撃力 5（基本 3、修正値 +2）",
		"印 1/5",
		"攻撃力は武器 39 種のうち 37 番目に高い。",
		"印の枠が多い（5。ふつうは 3）：合成の土台に向く。",
		"投げて当てると、攻撃力を矢の攻撃力として敵を傷つけ、なくなる。",
		"【会】会心の印：12% の確率で会心の一撃（2 倍のダメージ）。",
	}
	if g.Prompt == nil || !slices.Equal(g.Prompt.Choices, want) || g.Turn != turn {
		t.Fatalf("prompt %+v, turn %d", g.Prompt, g.Turn)
	}
	if err := g.Do("choose", []string{"0"}); err != nil || g.Prompt != nil {
		t.Errorf("choose: %v, %+v", err, g.Prompt)
	}

	// Born with an ability: not a seal, and what it would be as one.
	kaishin := carry(g, "kaishin", 0)
	if lines := g.info(kaishin); lines[0] != "鋭刃の剣[会]（武器）" || !slices.Contains(lines, "[会]素の能力：25% の確率で会心の一撃（2 倍のダメージ）。") ||
		!slices.Contains(lines, "　別の武器に合成すると【会】：12% の確率で会心の一撃（2 倍のダメージ）。") || !slices.Contains(lines, "印 0/3") {
		t.Errorf("born with 会: %q", lines)
	}

	// An upgrade value not known yet.
	sword.Known = false
	if got := g.info(sword)[1]; got != "攻撃力 3+?（修正値は装備するか識別すると分かる）" {
		t.Errorf("unknown upgrade: %q", got)
	}

	for _, c := range []struct {
		id   string
		want string
	}{
		{"yakusou", "飲むと、HP が 50 回復する。HP が満タンなら最大 HP が上がる。"},
		{"akari", "読むと、フロア全体が明るくなり、地形と道具と敵が見える。"},
		{"onigiri", "食べると、満腹度が 50 回復する。満腹のときに食べると、最大満腹度が 3 上がる。"},
		{"kyodaionigiri", "食べると、満腹度が最大まで回復する。満腹のときに食べると、最大満腹度が 5 上がる。"},
	} {
		it := carry(g, c.id, 0)
		if got := g.info(it); len(got) != 2 || got[1] != c.want {
			t.Errorf("%s: %q", c.id, got)
		}
	}

	// An unidentified kind tells nothing.
	g.identified["yakusou"] = false
	grass := carry(g, "yakusou", 0)
	if got := g.info(grass); len(got) != 2 || got[1] != "正体はまだ分からない。使うか識別すると分かる。" {
		t.Errorf("unidentified: %q", got)
	}
}

// TestMixedSynthesisTold: a material says how it is merged (by a monster
// of synthesis), and the monster and the pot of synthesis say what they
// merge (Shougo 2026-12-06: nothing told mixed synthesis).
func TestMixedSynthesisTold(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	grass := carry(g, "chikarakusa", 0)
	if text := strings.Join(g.info(grass), "\n"); !strings.Contains(text, "武器に異種合成すると【力】") || !strings.Contains(text, "合成する敵に武器を飲ませてから") {
		t.Errorf("material: %s", text)
	}
	if !strings.Contains(effectText(g.Dungeon.Item("gousei")), "異種合成は合成する敵だけ") {
		t.Error("the pot of synthesis")
	}
}

// TestKindInfo: a weapon or a shield tells its strength among its kinds
// and its slots, one with no ability too (Shougo 2026-12-06: 万能の盾).
func TestKindInfo(t *testing.T) {
	g, _ := roomGame(t, 4, 3)
	for id, want := range map[string]string{
		"bannou":    "印の枠が多い（7。ふつうは 3）：合成の土台に向く。",
		"tetsutate": "素の能力はなく、印の枠はふつう（3）。",
		"ootate":    "印の枠が少ない（2。ふつうは 3）。",
	} {
		lines := g.info(carry(g, id, 0))
		if !slices.Contains(lines, want) || !strings.Contains(strings.Join(lines, "\n"), "防御力は盾") {
			t.Errorf("%s: %q", id, lines)
		}
	}
	if lines := g.info(carry(g, "mikiri", 0)); slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "ふつう") }) {
		t.Errorf("one with an ability and the usual slots: %q", lines)
	}
}

// TestStaffOfHealText: the staff of 回復 tells its magic, not the bracelet
// of 回復's regeneration (Shougo 2026-12-06); the staffs of their own
// texts keep them.
func TestStaffOfHealText(t *testing.T) {
	d := cave()
	for id, want := range map[string]string{
		"kaifukuzue":  "HP を 100 回復する",
		"kaifuku":     "HP の回復が 2 倍速く",
		"fukitobashi": "10 マス吹き飛ばす",
		"hikiyosezue": "目の前まで",
	} {
		if got := effectText(d.Item(id)); !strings.Contains(got, want) {
			t.Errorf("%s: %q", id, got)
		}
	}
}
