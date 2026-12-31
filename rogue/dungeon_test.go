package rogue

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBuiltinDungeons(t *testing.T) {
	ids := BuiltinDungeons()
	if !slices.Contains(ids, DefaultDungeon) {
		t.Fatalf("builtins %v", ids)
	}
	for _, id := range ids {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if d.Name == "" || d.Floors < 1 || len(d.Monsters) == 0 || d.Hash == "" {
			t.Errorf("%s: %+v", id, d)
		}
	}
}

// A dungeon with a base has the files of the base it lacks, and its own
// over them; the user's dungeons (user/) are read from their directory,
// over a base of the binary or of the user.
func TestBaseDungeon(t *testing.T) {
	dir := t.TempDir()
	write := func(id, header string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id, "header.txt"), []byte(header), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("long", "名前\t別の洞窟\n階数\t30\n元\tcave\n")
	write("longer", "名前\tもっと別の洞窟\n階数\t30\n元\tuser/long\n")
	d, err := Load("user/long", dir)
	if err != nil {
		t.Fatal(err)
	}
	base, err := LoadBuiltin(DefaultDungeon)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "user/long" || d.Name != "別の洞窟" || d.Floors != 30 || d.Base != "cave" {
		t.Errorf("header: %q %q, %d floors, base %q", d.ID, d.Name, d.Floors, d.Base)
	}
	if len(d.Monsters) != len(base.Monsters) || len(d.Items) != len(base.Items) {
		t.Errorf("%d monsters and %d items, the base has %d and %d",
			len(d.Monsters), len(d.Items), len(base.Monsters), len(base.Items))
	}
	if d.Hash == base.Hash {
		t.Error("the same hash as the base")
	}
	if d, err := Load("user/longer", dir); err != nil || d.Name != "もっと別の洞窟" || len(d.Monsters) != len(base.Monsters) {
		t.Errorf("a base of the user: %v", err)
	}
	// The bots weigh the cards on it as on the built-in one under it.
	for _, id := range []string{"user/long", "user/longer"} {
		if d, err := Load(id, dir); err != nil || d.DeckRates() == nil || d.DeckRates() != base.DeckRates() {
			t.Errorf("%s has not the rates of the deck of the cave: %v", id, err)
		}
	}
	if d, err := LoadDir(filepath.Join(dir, "longer")); err != nil || d.ID != "user/longer" || d.Name != "もっと別の洞窟" {
		t.Errorf("by its directory: %v", err)
	}
	if ids := UserDungeons(dir); !slices.Equal(ids, []string{"user/long", "user/longer"}) {
		t.Errorf("user dungeons %q", ids)
	}

	// A base that leads back, one that is not there, a user's dungeon
	// without the user's directory, a path out of it.
	write("a", "名前\tA\n階数\t1\n元\tuser/b\n")
	write("b", "名前\tB\n階数\t1\n元\tuser/a\n")
	write("c", "名前\tC\n階数\t1\n元\tnone\n")
	for _, c := range []struct{ id, dir string }{
		{"user/a", dir}, {"user/c", dir}, {"user/long", ""}, {"user/../long", dir}, {"user/none", dir},
	} {
		if _, err := Load(c.id, c.dir); err == nil {
			t.Errorf("%s (%q) loaded", c.id, c.dir)
		}
	}
}

// Monsters of rank 3 and above come by themselves only in dungeons of 50
// floors or more, a scaled one by the floors of its base (in the others,
// by a rank-up).
func TestDeepRanks(t *testing.T) {
	deep := false
	for _, id := range BuiltinDungeons() {
		d, err := LoadBuiltin(id)
		if err != nil {
			t.Fatal(err)
		}
		top := 0
		for _, r := range d.MonsterRows {
			top = max(top, d.Monster(r.ID).Rank)
		}
		floors := d.Floors * d.Scale
		if floors < 50 && top > 2 {
			t.Errorf("%s (%d floors): rank %d in its table", id, floors, top)
		}
		if floors >= 50 && top > 2 {
			deep = true
		}
	}
	if !deep {
		t.Error("no dungeon of 50 floors with rank 3 or above")
	}
}

// copyFS returns the files of the built-in dungeon, to change in tests.
func copyFS(t *testing.T) fstest.MapFS {
	t.Helper()
	sub, err := fs.Sub(builtinFS, "dungeons/"+DefaultDungeon)
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{}
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			// (Its courses.)
			continue
		}
		b, err := fs.ReadFile(sub, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		m[e.Name()] = &fstest.MapFile{Data: b}
	}
	return m
}

func TestDungeonErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(fstest.MapFS)
		want   string
	}{
		{"unknown key", func(m fstest.MapFS) {
			m["rules.txt"].Data = append(m["rules.txt"].Data, "速さ\t3\n"...)
		}, `rules.txt:`},
		{"half-width glyph", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\tx\tばつ\n"...)
		}, `items.txt:`},
		{"house of no table", func(m fstest.MapFS) {
			m["houses.txt"] = &fstest.MapFile{Data: []byte("ID\t名前\t開始\t終了\t頻度\t敵表\nx\tXハウス\t1\t30\t1\tなし\n")}
		}, `houses.txt:`},
		{"house table short of floors", func(m fstest.MapFS) {
			m["monster_tables.txt"] = &fstest.MapFile{Data: []byte("表\t開始\t終了\tID\t頻度\n鼠\t1\t10\tnezumi1\t1\n")}
			m["houses.txt"] = &fstest.MapFile{Data: []byte("ID\t名前\t開始\t終了\t頻度\t敵表\nx\t鼠ハウス\t1\t30\t1\t鼠\n")}
		}, `houses.txt:`},
		{"unknown monster", func(m fstest.MapFS) {
			m["monster_table.txt"].Data = append(m["monster_table.txt"].Data, "1\t3\tnobody\t1\n"...)
		}, `monster_table.txt:`},
		{"floor out of range", func(m fstest.MapFS) {
			m["floors.txt"].Data = append(m["floors.txt"].Data, "1\t31\t5-8\t6-10\t床\t0\t0\t通常\t0\t0\t0\t0\t0\t0\n"...)
		}, `floors 1-31 out of 1-30`},
		{"no monster on a floor", func(m fstest.MapFS) {
			m["header.txt"].Data = []byte("名前\tx\n階数\t31\n")
		}, `no monster on 31F`},
		{"levels out of order", func(m fstest.MapFS) {
			m["growth.txt"].Data = append(m["growth.txt"].Data, "普通\t40\t999999\t1\t1\t1\n"...)
		}, `level 40, want 31`},
		{"bad speed", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t光速\t-\t-\t-\t-\t-\t-\n"...)
		}, `速度: want`},
		{"unknown ability", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\t飛行:1\t-\t-\t-\n"...)
		}, `能力: unknown ability "飛行"`},
		{"numbers of an ability", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\t怒り:33\t-\t-\t-\n"...)
		}, `能力: 怒り: want 2 numbers`},
		{"ability out of range", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\tふらふら:0\t-\t-\t-\n"...)
		}, `能力: ふらふら: chance % wants 1 to 100, not "0"`},
		{"ability twice", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\tふらふら:5 ふらふら:6\t-\t-\t-\n"...)
		}, `能力: the ability ふらふら twice`},
		{"drop of no item", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\t-\t-\tnoitem:5\t-\n"...)
		}, `落とし物: no item "noitem"`},
		{"drop rate", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\t-\t-\tお金:0\t-\n"...)
		}, `落とし物: want -, なし, or what:percent`},
		{"asleep above 100", func(m fstest.MapFS) {
			m["monsters.txt"].Data = append(m["monsters.txt"].Data, "x1\t鼠\tx\t1\t1\t1\t1\t1\t通常\t-\t-\t-\t101\t-\t-\n"...)
		}, `眠り: 101 above 100`},
		{"unknown effect", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t腕\tx\t腕輪\t0\t飛行\t0\t-\t-\t0\t0\n"...)
		}, `効果: 腕輪 has no effect "飛行"`},
		{"effect of a grass", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t草\tx\t草\t0\t保存\t0\t-\t-\t0\t0\n"...)
		}, `効果: 草 has no effect "保存"`},
		{"charges of a grass", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t草\tx\t草\t0\t-\t0\t3\t-\t0\t0\n"...)
		}, `回数: only staffs, arrows, pots and food`},
		{"bad charges", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t杖\tx\t杖\t0\t-\t0\t5-2\t-\t0\t0\n"...)
		}, `回数: want min-max`},
		{"staff without charges", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t杖\tx\t杖\t0\t-\t0\t-\t-\t0\t0\n"...)
		}, `回数: 杖 needs some`},
		{"too few fake names", func(m fstest.MapFS) {
			m["fake_names.txt"].Data = []byte("種類\t名前\n草\t赤い草\n")
		}, `too few names: 1 for the 21 items of 草`},
		{"fake name of an item", func(m fstest.MapFS) {
			m["fake_names.txt"].Data = append(m["fake_names.txt"].Data, "草\t薬草\n"...)
		}, `"薬草" is the name of an item`},
		{"fake name of money", func(m fstest.MapFS) {
			m["fake_names.txt"].Data = append(m["fake_names.txt"].Data, "お金\t小判\n"...)
		}, `money is never unidentified`},
		{"bad brightness", func(m fstest.MapFS) {
			m["floors.txt"].Data = append(m["floors.txt"].Data, "1\t1\t5-8\t6-10\t床\t0\t0\t真っ暗\t0\t0\t0\t0\t0\t0\n"...)
		}, `明るさ: want 通常, 明るい or 暗い`},
		{"unknown trap effect", func(m fstest.MapFS) {
			m["traps.txt"].Data = append(m["traps.txt"].Data, "x\tx\t爆弾\t1\t-\t-\n"...)
		}, `効果: unknown "爆弾"`},
		{"no trap on a floor", func(m fstest.MapFS) {
			m["trap_table.txt"].Data = []byte("開始\t終了\tID\t頻度\n2\t30\tjirai\t1\n")
		}, `no trap on 1F`},
		{"unknown kind in a table", func(m fstest.MapFS) {
			m["category_tables.txt"].Data = append(m["category_tables.txt"].Data, "床\t1\t30\t宝石\t1\n"...)
		}, `種類: no kind "宝石"`},
		{"a pot of 変化 making pots", func(m fstest.MapFS) {
			m["category_tables.txt"].Data = append(m["category_tables.txt"].Data, "変化\t1\t30\t壺\t1\n"...)
		}, `種類: no pot of 変化`},
		{"items of an unknown table", func(m fstest.MapFS) {
			m["item_tables.txt"].Data = append(m["item_tables.txt"].Data, "秘宝\t1\t30\tkatana\t1\n"...)
		}, `表: no table "秘宝"`},
		{"a kind without items", func(m fstest.MapFS) {
			m["category_tables.txt"].Data = append(m["category_tables.txt"].Data, "草\t1\t30\t巻物\t1\n"...)
		}, `shops.txt: kusa: the item table "草" has no item of 巻物 on 2F`},
		{"an item never given", func(m fstest.MapFS) {
			m["item_tables.txt"].Data = append(m["item_tables.txt"].Data, "草\t1\t30\tkatana\t1\n"...)
		}, `never gives katana on 2F (no weight for 武器)`},
		{"money in a shop", func(m fstest.MapFS) {
			m["category_tables.txt"].Data = append(m["category_tables.txt"].Data, "草\t1\t30\tお金\t1\n"...)
			m["item_tables.txt"].Data = append(m["item_tables.txt"].Data, "草\t1\t30\tokane\t1\n"...)
		}, `the item table "草" of a shop has money`},
		{"a shop table not on its floors", func(m fstest.MapFS) {
			m["item_tables.txt"].Data = []byte(strings.ReplaceAll(string(m["item_tables.txt"].Data), "腕輪\t1\t30\t", "腕輪\t1\t10\t"))
			m["item_tables.txt"].Data = []byte(strings.ReplaceAll(string(m["item_tables.txt"].Data), "腕輪\t15\t30\t", "腕輪\t15\t20\t"))
			m["item_tables.txt"].Data = []byte(strings.ReplaceAll(string(m["item_tables.txt"].Data), "腕輪\t1\t14\t", "腕輪\t1\t10\t"))
		}, `shops.txt: ude: the item table "腕輪" has no item of 腕輪 on 11F`},
		{"unknown floor table", func(m fstest.MapFS) {
			m["floors.txt"].Data = []byte(strings.ReplaceAll(string(m["floors.txt"].Data), "\t床\t", "\t地下\t"))
		}, `道具表: no item table "地下"`},
		{"unknown shop table", func(m fstest.MapFS) {
			m["shops.txt"].Data = []byte(strings.ReplaceAll(string(m["shops.txt"].Data), "\tよろず\t", "\tなんでも\t"))
		}, `品表: no item table "なんでも"`},
		{"unknown guaranteed item", func(m fstest.MapFS) {
			m["guaranteed_items.txt"].Data = append(m["guaranteed_items.txt"].Data, "1\t3\tnothing\n"...)
		}, `ID: no item "nothing"`},
		{"bad debug rule", func(m fstest.MapFS) {
			m["rules.txt"].Data = append(m["rules.txt"].Data, "デバッグ\tはい\n"...)
		}, `デバッグ: want 可 or 不可`},
		{"shooting no arrow", func(m fstest.MapFS) {
			m["monsters.txt"].Data = []byte(strings.ReplaceAll(string(m["monsters.txt"].Data), "射撃:10:100:kiya:0", "射撃:10:100:bokutou:0"))
		}, `能力: 射撃: no arrow "bokutou"`},
		{"a drop of no kind", func(m fstest.MapFS) {
			m["monsters.txt"].Data = []byte(strings.ReplaceAll(string(m["monsters.txt"].Data), "\t矢:3\t", "\t剣:3\t"))
		}, `落とし物: no item "剣"`},
		{"hit rate above 100", func(m fstest.MapFS) {
			m["rules.txt"].Data = []byte(strings.ReplaceAll(string(m["rules.txt"].Data), "仲間の命中\t88", "仲間の命中\t101"))
		}, `仲間の命中: 101 above 100`},
		{"bad found trap rule", func(m fstest.MapFS) {
			m["rules.txt"].Data = append(m["rules.txt"].Data, "見つけた罠\t危険\n"...)
		}, `見つけた罠: want 安全 or 発動`},
		{"too many special floors", func(m fstest.MapFS) {
			m["floors.txt"].Data = append(m["floors.txt"].Data, "1\t1\t5-8\t6-10\t床\t0\t0\t通常\t60\t50\t0\t0\t0\t0\n"...)
		}, `大部屋 and 迷路: 110% together`},
		{"unknown seal", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t剣\tx\t武器\t1\t-\t0\t-\t炎\t2\t0\n"...)
		}, `印: no seal "炎"`},
		{"slots of a grass", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t草\tx\t草\t1\t-\t0\t-\t会\t2\t0\n"...)
		}, `印数: only weapons and shields`},
		{"money as a material", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t金\tx\tお金\t0\t-\t0\t-\t会\t0\t0\n"...)
		}, `印: money is no material`},
		{"a seal twice for weapons", func(m fstest.MapFS) {
			m["seals.txt"].Data = append(m["seals.txt"].Data, "会\t会心の印\t会心\t5\t3\t武器\t-\n"...)
		}, `the seal "会" again`},
		{"a weapon seal on a shield", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t盾\tx\t盾\t1\t-\t0\t-\t会\t2\t0\n"...)
		}, `印: the seal "会" goes on a 武器, not a 盾`},
		{"a seal on neither", func(m fstest.MapFS) {
			m["seals.txt"].Data = append(m["seals.txt"].Data, "炎\t炎の印\t攻撃\t1\t1\t草\t-\n"...)
		}, `付く先: want 武器 or 盾`},
		{"unknown seal effect", func(m fstest.MapFS) {
			m["seals.txt"].Data = append(m["seals.txt"].Data, "炎\t炎の印\t炎\t1\t1\t武器\t-\n"...)
		}, `効果: unknown "炎"`},
		{"seal of two characters", func(m fstest.MapFS) {
			m["seals.txt"].Data = append(m["seals.txt"].Data, "炎炎\t炎の印\t攻撃\t1\t1\t武器\t-\n"...)
		}, `印: want one character`},
		{"cracking grass", func(m fstest.MapFS) {
			m["items.txt"].Data = append(m["items.txt"].Data, "x\t草\tx\t草\t0\t-\t5\t-\t-\t0\t0\n"...)
		}, `ひび: only bracelets`},
		{"bad upgrades", func(m fstest.MapFS) {
			m["rules.txt"].Data = append(m["rules.txt"].Data, "修正値\t0:14 x:1\n"...)
		}, `修正値: want value:weight`},
		{"weights of no table", func(m fstest.MapFS) {
			m["weights.txt"] = &fstest.MapFile{Data: []byte("表\t対象\t倍率\nなし\t巻物\t2\n")}
		}, `表: no item table "なし"`},
		{"weights of nothing", func(m fstest.MapFS) {
			m["weights.txt"] = &fstest.MapFile{Data: []byte("表\t対象\t倍率\n敵\tnobody\t2\n")}
		}, `対象: "nobody" is not in 敵`},
		{"bad rate", func(m fstest.MapFS) {
			m["weights.txt"] = &fstest.MapFile{Data: []byte("表\t対象\t倍率\n床\t巻物\t-1\n")}
		}, `倍率: want`},
		{"bad EXP rate", func(m fstest.MapFS) {
			m["rules.txt"].Data = append(m["rules.txt"].Data, "経験値の倍率\t1/0\n"...)
		}, `経験値の倍率: want N or N/M`},
		{"scale with no base", func(m fstest.MapFS) {
			m["header.txt"].Data = append(m["header.txt"].Data, "縮尺\t3\n"...)
		}, `縮尺: only a dungeon of a 元`},
		{"lead with no scale", func(m fstest.MapFS) {
			m["header.txt"].Data = append(m["header.txt"].Data, "敵の先行\t2\n"...)
		}, `敵の先行: want a number`},
		{"missing file", func(m fstest.MapFS) {
			delete(m, "growth.txt")
		}, `growth.txt`},
	} {
		m := copyFS(t)
		tc.change(m)
		_, err := LoadDungeon(m, "x")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
			continue
		}
		if _, ok := errors.AsType[*DungeonError](err); !ok {
			t.Errorf("%s: %T", tc.name, err)
		}
	}
}

func TestDungeonErrorLine(t *testing.T) {
	m := copyFS(t)
	lines := strings.Count(string(m["items.txt"].Data), "\n")
	m["items.txt"].Data = append(m["items.txt"].Data, "x\tx\tばつ\n"...)
	_, err := LoadDungeon(m, "x")
	var de *DungeonError
	if !errors.As(err, &de) || de.File != "items.txt" || de.Line != lines+1 {
		t.Errorf("%v, want items.txt:%d", err, lines+1)
	}
}

// TestDefinitionChangesFloors: the same seed with another definition makes
// other floors.
func TestDefinitionChangesFloors(t *testing.T) {
	m := copyFS(t)
	a, err := LoadDungeon(m, "x")
	if err != nil {
		t.Fatal(err)
	}
	m["header.txt"].Data = append(m["header.txt"].Data, "# a comment\n"...)
	b, err := LoadDungeon(m, "x")
	if err != nil {
		t.Fatal(err)
	}
	if a.Hash == b.Hash {
		t.Fatal("the same hash")
	}
	if slices.Equal(NewGame(a, "s").Level.Tiles, NewGame(b, "s").Level.Tiles) {
		t.Error("the same floors")
	}
}

// TestLingering: floors.txt may have its own 湧きターン and 最大モンスター
// 数; without them, those of rules.txt.
func TestLingering(t *testing.T) {
	c := *cave()
	d := &c
	turns, most := d.lingering(1)
	if turns != d.Rules.SpawnTurns || most != d.Rules.MaxMonsters {
		t.Errorf("rules: %d, %d", turns, most)
	}
	d.FloorRows = slices.Clone(d.FloorRows)
	d.FloorRows[0].SpawnTurns, d.FloorRows[0].MaxMonsters = 7, 30
	if turns, most := d.lingering(d.FloorRows[0].First); turns != 7 || most != 30 {
		t.Errorf("floors: %d, %d", turns, most)
	}
}

// TestWeights: weights.txt changes the weights of a kind, an item, a
// monster and a rank by a rate; rules.txt 修正値 the upgrade values.
func TestWeights(t *testing.T) {
	m := copyFS(t)
	m["weights.txt"] = &fstest.MapFile{Data: []byte("表\t対象\t倍率\n床\t巻物\t2\n床\tonigiri\t1/3\n敵\tnezumi1\t0.5\n敵\tランク2\t3\n")}
	m["rules.txt"].Data = append(m["rules.txt"].Data, "修正値\t-1:0 0:1 3:1\n"...)
	d, err := LoadDungeon(m, "x")
	if err != nil {
		t.Fatal(err)
	}
	cv := cave()
	weight := func(d *Dungeon, f func(*Dungeon) []int) []int { return f(d) }
	cats := func(d *Dungeon) []int {
		var ws []int
		for _, r := range d.ItemTable("床").Categories {
			if r.Category == CategoryScroll {
				ws = append(ws, r.Weight)
			}
		}
		return ws
	}
	got, base := weight(d, cats), weight(cv, cats)
	for i := range base {
		if got[i] != base[i]*2 {
			t.Errorf("巻物: %v, base %v", got, base)
			break
		}
	}
	for i, r := range d.ItemTable("床").Items {
		if b := cv.ItemTable("床").Items[i]; r.ID == "onigiri" && r.Weight != max((b.Weight+1)/3, 1) {
			t.Errorf("onigiri: %d, base %d", r.Weight, b.Weight)
		}
	}
	for i, r := range d.MonsterRows {
		b, def := cv.MonsterRows[i], d.Monster(r.ID)
		switch {
		case r.ID == "nezumi1" && r.Weight != max((b.Weight+1)/2, 1):
			t.Errorf("nezumi1: %d, base %d", r.Weight, b.Weight)
		case def.Rank == 2 && r.Weight != b.Weight*3:
			t.Errorf("%s: %d, base %d", r.ID, r.Weight, b.Weight)
		}
	}
	if want := []upgradeWeight{{0, 1}, {3, 1}, {-1, 0}}; !slices.Equal(d.Rules.Upgrades, want) {
		t.Errorf("upgrades %v", d.Rules.Upgrades)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 100 {
		if u := rollUpgrade(rng, d.Rules.Upgrades); u != 0 && u != 3 {
			t.Fatalf("upgrade %d", u)
		}
	}
}
