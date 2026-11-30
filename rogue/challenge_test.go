package rogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// challenged returns a game in a room with the challenge of the rules
// spec.
func challenged(t *testing.T, spec string) *Game {
	t.Helper()
	g, _ := roomGame(t, 4, 3)
	c, err := NewChallenge("test", "テスト", spec)
	if err != nil {
		t.Fatal(err)
	}
	g.Challenge = c
	return g
}

func TestParseChallenge(t *testing.T) {
	rules, err := parseChallenge("合成なし 最大HP以下:100 使用禁止:草,巻物")
	if err != nil || len(rules) != 3 || rules[1].N != 100 || len(rules[2].Categories) != 2 {
		t.Fatalf("%+v, %v", rules, err)
	}
	for _, bad := range []string{"", "合成なし:1", "最大HP以下", "最大HP以上:0", "使用禁止:剣", "なにか"} {
		if _, err := parseChallenge(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	// The dungeons of the binary have the common ones.
	for _, id := range BuiltinDungeons() {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		if d.Challenge("nosynth") == nil {
			t.Errorf("%s: %d challenges", id, len(d.Challenges))
		}
	}
	// A dungeon's own, which are not of its hash.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "mine", "header.txt"), []byte("名前\tM\n階数\t30\n元\tcave\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "mine", "challenges.txt"), []byte("ID\t名前\t縛り\t説明\nx\tX\t復活なし\t-\n"), 0o644)
	d, err := Load("user/mine", dir)
	if err != nil || len(d.Challenges) != 1 || d.Challenge("x") == nil {
		t.Fatalf("own challenges: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "mine", "challenges.txt"), []byte("ID\t名前\t縛り\t説明\nx\tX\t何か\t-\n"), 0o644)
	if _, err := Load("user/mine", dir); err == nil || !strings.Contains(err.Error(), "challenges.txt") {
		t.Errorf("bad rules: %v", err)
	}
}

// TestChallengeForbid: 使用禁止 refuses the commands, no turn passing.
func TestChallengeForbid(t *testing.T) {
	g := challenged(t, "使用禁止:草,壺")
	grass := carry(g, "yakusou", 0)
	turn := g.Turn
	command(t, g, grass, commandDrink)
	if g.Turn != turn || !strings.Contains(g.Message, "縛り（テスト）で、それはできない。") || len(g.Inventory) != 1 {
		t.Errorf("turn %d, message %q", g.Turn, g.Message)
	}
	command(t, g, grass, commandThrow)
	if g.Turn != turn {
		t.Error("thrown")
	}
	// Nothing in a pot.
	p := pot(g, "hozon", 3)
	command(t, g, p, commandPutIn)
	if g.Turn != turn || len(p.Contents) != 0 {
		t.Errorf("put in: %d", len(p.Contents))
	}
	// Other items are free.
	command(t, g, carry(g, "katana", 0), commandEquip)
	if g.Turn == turn {
		t.Error("a weapon is refused")
	}
}

// TestChallengeSynthesis: 合成なし fails as the player synthesizes.
func TestChallengeSynthesis(t *testing.T) {
	g := challenged(t, "合成なし")
	p := pot(g, "gousei", 4)
	a, b := carry(g, "katana", 1), carry(g, "katana", 2)
	g.putIn(p, a)
	if g.Over != "" {
		t.Fatalf("over with one: %q", g.Over)
	}
	carry(g, "fukkatsu", 0)
	g.putIn(p, b)
	if g.Over != "縛りを破った（合成した）" || g.Cleared {
		t.Errorf("over %q", g.Over)
	}
}

// TestChallengeHP: 最大HP以下 fails as it goes over; 最大HP以上 fails the
// clear short of it; 復活なし revives not.
func TestChallengeHP(t *testing.T) {
	g := challenged(t, "最大HP以下:20")
	g.MaxHP = 21
	g.endTurn(false)
	if g.Over != "縛りを破った（最大HPが20を超えた）" {
		t.Errorf("at most: %q", g.Over)
	}

	g = challenged(t, "最大HP以上:200")
	g.MaxHP = 199
	g.end("30F を踏破した", true)
	if g.Cleared || g.Over != "縛りを破った（最大HPが200に届かなかった）" {
		t.Errorf("at least: %q, cleared %v", g.Over, g.Cleared)
	}
	g = challenged(t, "最大HP以上:200")
	g.MaxHP = 200
	g.end("30F を踏破した", true)
	if !g.Cleared {
		t.Errorf("at least, kept: %q", g.Over)
	}

	g = challenged(t, "復活なし")
	carry(g, "fukkatsu", 0)
	if !g.trapDamage(999, "x") || g.Over == "" {
		t.Errorf("revived: %q", g.Over)
	}
}

// TestChallengeKept: the replay and the record keep the challenge.
func TestChallengeKept(t *testing.T) {
	d := cave()
	g := NewGame(d, "kept")
	g.Challenge = d.Challenge("nosynth")
	path := filepath.Join(t.TempDir(), "r.replay")
	rec, err := NewRecorder(path, g)
	if err != nil {
		t.Fatal(err)
	}
	rec.Close()
	rp, err := ReadReplay(path)
	if err != nil || rp.Challenge == nil || rp.Challenge.ID != "nosynth" || rp.Challenge.Name != "合成なし" {
		t.Fatalf("replay: %+v, %v", rp.Challenge, err)
	}
	if g2, err := rp.NewReplayGame(d); err != nil || g2.Challenge.Spec != "合成なし" {
		t.Errorf("replayed: %v", err)
	}
	records := filepath.Join(t.TempDir(), "records.tsv")
	g.Over, g.Ended = "x", g.Started
	if err := appendRecord(records, recordOf(g)); err != nil {
		t.Fatal(err)
	}
	rs, err := readRecords(records)
	if err != nil || len(rs) != 1 || rs[0].Challenge != "合成なし" || !strings.Contains(rs[0].summary("洞窟"), "[縛り：合成なし]") {
		t.Errorf("records %+v, %v", rs, err)
	}
}

// TestChallengeNumber: a challenge may ask its number (?) as it is
// chosen; the user's challenges.txt is for every dungeon.
func TestChallengeNumber(t *testing.T) {
	d := cave()
	c := d.Challenge("lowhp")
	if c == nil || c.Ask != ChallengeMaxHPAtMost {
		t.Fatalf("lowhp %+v", c)
	}
	if _, err := c.WithNumber(0); err == nil {
		t.Error("no number taken")
	}
	w, err := c.WithNumber(80)
	if err != nil || w.Name != "最大HP 80 以下" || w.Spec != "最大HP以下:80" || w.Rules[0].N != 80 || w.Ask != "" || !strings.Contains(w.Description, "80") {
		t.Fatalf("%+v, %v", w, err)
	}
	if c.Rules[0].N != 0 || c.Name != "最大HP ? 以下" {
		t.Error("the challenge of the dungeon changed")
	}
	if _, err := NewChallenge("x", "X", "最大HP以下:?"); err == nil {
		t.Error("a replay asks a number")
	}
	if nosynth, _ := d.Challenge("nosynth").WithNumber(0); nosynth != d.Challenge("nosynth") {
		t.Error("one asking nothing")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "challenges.txt")
	if cs, err := UserChallenges(path); err != nil || cs != nil {
		t.Errorf("no file: %v %v", cs, err)
	}
	os.WriteFile(path, []byte("ID\t名前\t縛り\t説明\nhard\t合成も復活もなし\t合成なし 復活なし\t-\n"), 0o644)
	cs, err := UserChallenges(path)
	if err != nil || len(cs) != 1 || cs[0].ID != "user/hard" || len(cs[0].Rules) != 2 {
		t.Errorf("user challenges %v, %v", cs, err)
	}
	os.WriteFile(path, []byte("ID\t名前\t縛り\t説明\nhard\tX\t最大HP以下:? 最大HP以上:?\t-\n"), 0o644)
	if _, err := UserChallenges(path); err == nil {
		t.Error("two numbers asked")
	}
}
