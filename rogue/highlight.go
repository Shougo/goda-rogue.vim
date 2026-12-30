package rogue

import "fmt"

// The colors of the highlight groups (render.go), by the background of the
// editor: the Vim script runs the commands highlightCommands returns, at
// the first run and when the colors change (a :colorscheme, a new
// 'background'). Ranks are colors, and an ally is its rank's color,
// underlined. Each group links to <group>Default, which takes the colors,
// so that the user's own highlight of the group stays. (They were the Vim
// script's: Shougo 2026-12-01.)

// hlColor is a color of a terminal (cterm, of 256) and of the GUI.
type hlColor struct{ cterm, gui string }

// hlPalette is the colors for a background.
type hlPalette struct {
	wall, floor, safe, unseen, stairs, trap, water, pillar, sparkle hlColor
	// walls are the walls of the deeper floors, by wallKind.name.
	walls map[string]hlColor
	// facing and facingFar are backgrounds: the tile the player faces,
	// and the axis past the reach of a throw.
	facing, facingFar hlColor
	// lamp and lampDim are backgrounds: what is seen in the dark, and
	// around it.
	lamp, lampDim hlColor
	// hurt and crit are backgrounds: the flashes of a blow taken, and of
	// a critical one dealt, from the brightest.
	hurt, crit [flashSteps]hlColor
	// lethal is the background of an enemy that could kill the player in
	// its next turn.
	lethal hlColor
	// The HP bar: backgrounds.
	hp, hpLow, hpEmpty hlColor
	// relicBlue and relicGold are backgrounds: a relic on the floor.
	relicBlue, relicGold hlColor
	// The traces of what flies and burns (effects.go).
	arrow, magic, fire, flame, cold, venom hlColor
	ranks                                  [4]hlColor
	// asleep are the colors of the ranks for an enemy asleep: dimmer.
	asleep [4]hlColor
	// glow are backgrounds: the bodies of the pictures by element
	// (glow.go), from the bottom of the picture to its top.
	glow map[string][3]hlColor
	// gloss are the dots of light on them.
	gloss map[string]hlColor
	// motes are those around them as they move (pictureanim.go), from the
	// first to the last of its colors.
	motes map[string][moteColors]hlColor
}

// palettes are the colors for a dark and a light background.
var palettes = map[string]hlPalette{
	"dark": {
		wall: hlColor{"73", "#5fafaf"}, floor: hlColor{"240", "#585858"},
		safe: hlColor{"180", "#d7af87"}, unseen: hlColor{"61", "#5f5faf"}, stairs: hlColor{"220", "#ffd700"},
		trap: hlColor{"208", "#ff8700"}, water: hlColor{"33", "#0087ff"},
		pillar: hlColor{"37", "#00afaf"}, sparkle: hlColor{"226", "#ffff00"},
		walls: map[string]hlColor{
			"Moss":  {"107", "#6e9655"},
			"Earth": {"137", "#aa825a"},
			"Ice":   {"153", "#a5c8e1"},
			"Brick": {"131", "#af7369"},
			"Lava":  {"166", "#cd5f32"},
			"Tomb":  {"103", "#8c82a5"},
			"Iron":  {"247", "#969ea8"},
			"Abyss": {"97", "#7d62aa"},
			"Gold":  {"179", "#c3a550"},
		},
		facing: hlColor{"238", "#444444"}, facingFar: hlColor{"235", "#262626"},
		lamp: hlColor{"236", "#40351f"}, lampDim: hlColor{"235", "#2d281e"},
		hurt:   [flashSteps]hlColor{{"124", "#a61e1e"}, {"88", "#7a1c22"}, {"52", "#4e1d26"}, {"235", "#301f2a"}},
		crit:   [flashSteps]hlColor{{"136", "#b0821e"}, {"94", "#7c5c22"}, {"58", "#504128"}, {"235", "#322e2b"}},
		lethal: hlColor{"52", "#5f0000"},
		hp:     hlColor{"34", "#00af00"}, hpLow: hlColor{"160", "#d70000"},
		hpEmpty:   hlColor{"238", "#444444"},
		relicBlue: hlColor{"24", "#005f87"}, relicGold: hlColor{"94", "#875f00"},
		arrow: hlColor{"252", "#d0d0d0"}, magic: hlColor{"123", "#87ffff"},
		fire: hlColor{"202", "#ff5f00"}, flame: hlColor{"220", "#ffd700"},
		cold: hlColor{"153", "#afd7ff"}, venom: hlColor{"135", "#af5fff"},
		ranks: [4]hlColor{{"77", "#5fd75f"}, {"69", "#5f87ff"},
			{"170", "#d75fd7"}, {"203", "#ff5f5f"}},
		asleep: [4]hlColor{{"28", "#008700"}, {"25", "#005faf"},
			{"90", "#870087"}, {"124", "#af0000"}},
		glow: map[string][3]hlColor{
			"Fire":   {{"52", "#3b1f1f"}, {"52", "#4b201a"}, {"88", "#661e0f"}},
			"Cold":   {{"17", "#1f3049"}, {"17", "#1e395f"}, {"24", "#1e4374"}},
			"Venom":  {{"53", "#2e2440"}, {"53", "#41275c"}, {"54", "#562b78"}},
			"Water":  {{"236", "#1a333b"}, {"23", "#163f43"}, {"23", "#124b4a"}},
			"Plant":  {{"236", "#27341f"}, {"22", "#253f1d"}, {"22", "#284b1d"}},
			"Undead": {{"236", "#2b2a38"}, {"237", "#39364b"}, {"239", "#443f5a"}},
			"Metal":  {{"235", "#2c3038"}, {"237", "#353942"}, {"239", "#3f434b"}},
			"Plain":  {{"235", "#242937"}, {"236", "#2a3040"}, {"237", "#30374a"}},
		},
		gloss: map[string]hlColor{
			"Fire":   {"130", "#af5a3c"},
			"Cold":   {"67", "#4a7ec0"},
			"Venom":  {"97", "#9a5fc4"},
			"Water":  {"66", "#3a8f8c"},
			"Plant":  {"65", "#5a8f45"},
			"Undead": {"103", "#8078a0"},
			"Metal":  {"244", "#7c8390"},
			"Plain":  {"242", "#616c8a"},
		},
		motes: map[string][moteColors]hlColor{
			"Fire":   {{"221", "#ffd24a"}, {"208", "#ff8a2a"}, {"130", "#a83a26"}},
			"Cold":   {{"195", "#e8fbff"}, {"74", "#6fb7d8"}, {"67", "#4a7ea0"}},
			"Venom":  {{"114", "#7ee08a"}, {"71", "#58b868"}, {"65", "#3c7a4a"}},
			"Water":  {{"117", "#8fd0ff"}, {"74", "#5a9ed8"}, {"67", "#3a78b8"}},
			"Plant":  {{"149", "#b0e07a"}, {"107", "#86b85a"}, {"65", "#5a8045"}},
			"Undead": {{"183", "#c9b8f0"}, {"103", "#8f7fc0"}, {"60", "#5e5488"}},
			"Metal":  {{"231", "#ffffff"}, {"250", "#b8c0cc"}, {"243", "#747c88"}},
		},
	},
	"light": {
		wall: hlColor{"30", "#008787"}, floor: hlColor{"250", "#bcbcbc"},
		safe: hlColor{"130", "#af5f00"}, unseen: hlColor{"146", "#afafd7"}, stairs: hlColor{"136", "#af8700"},
		trap: hlColor{"166", "#d75f00"}, water: hlColor{"25", "#005faf"},
		pillar: hlColor{"23", "#005f5f"}, sparkle: hlColor{"136", "#af8700"},
		walls: map[string]hlColor{
			"Moss":  {"64", "#5c7f3c"},
			"Earth": {"94", "#80603a"},
			"Ice":   {"67", "#4f86ad"},
			"Brick": {"131", "#9c4f45"},
			"Lava":  {"130", "#b5451f"},
			"Tomb":  {"60", "#6a6088"},
			"Iron":  {"243", "#6f7780"},
			"Abyss": {"54", "#5a3d86"},
			"Gold":  {"136", "#9a7a1c"},
		},
		facing: hlColor{"253", "#dadada"}, facingFar: hlColor{"255", "#eeeeee"},
		lamp: hlColor{"229", "#ffecb8"}, lampDim: hlColor{"230", "#fff7e0"},
		hurt:   [flashSteps]hlColor{{"210", "#ff8787"}, {"217", "#ffafaf"}, {"224", "#ffd7d7"}, {"255", "#fbeaea"}},
		crit:   [flashSteps]hlColor{{"221", "#ffd24d"}, {"222", "#ffe08a"}, {"229", "#ffedb8"}, {"230", "#fff7e0"}},
		lethal: hlColor{"217", "#ffafaf"},
		hp:     hlColor{"71", "#5faf5f"}, hpLow: hlColor{"160", "#d70000"},
		hpEmpty:   hlColor{"252", "#d0d0d0"},
		relicBlue: hlColor{"153", "#afd7ff"}, relicGold: hlColor{"222", "#ffd787"},
		arrow: hlColor{"240", "#585858"}, magic: hlColor{"31", "#0087af"},
		fire: hlColor{"202", "#ff5f00"}, flame: hlColor{"172", "#d78700"},
		cold: hlColor{"32", "#0087d7"}, venom: hlColor{"92", "#8700d7"},
		ranks: [4]hlColor{{"28", "#008700"}, {"25", "#005faf"},
			{"90", "#870087"}, {"160", "#d70000"}},
		asleep: [4]hlColor{{"114", "#87d787"}, {"111", "#87afff"},
			{"176", "#d787d7"}, {"210", "#ff8787"}},
		glow: map[string][3]hlColor{
			"Fire":   {{"224", "#fbe6df"}, {"224", "#f8d3c6"}, {"217", "#f5bda9"}},
			"Cold":   {{"195", "#e2eefb"}, {"153", "#cbe0f8"}, {"153", "#b0d1f5"}},
			"Venom":  {{"225", "#f0e4f7"}, {"225", "#e4cef1"}, {"183", "#d6b6ea"}},
			"Water":  {{"195", "#dcf1f0"}, {"195", "#c2e6e4"}, {"152", "#a5d9d6"}},
			"Plant":  {{"194", "#e6f1dc"}, {"194", "#d3e7c2"}, {"151", "#bddba5"}},
			"Undead": {{"255", "#ebeaf0"}, {"254", "#dcdae5"}, {"252", "#cbc8d8"}},
			"Metal":  {{"255", "#eceef0"}, {"254", "#dcdfe3"}, {"252", "#c9ced4"}},
			"Plain":  {{"255", "#f2f2f2"}, {"255", "#ebebeb"}, {"254", "#e2e2e2"}},
		},
		gloss: map[string]hlColor{
			"Fire":   {"231", "#ffffff"},
			"Cold":   {"231", "#ffffff"},
			"Venom":  {"231", "#ffffff"},
			"Water":  {"231", "#ffffff"},
			"Plant":  {"231", "#ffffff"},
			"Undead": {"231", "#ffffff"},
			"Metal":  {"231", "#ffffff"},
			"Plain":  {"231", "#ffffff"},
		},
		motes: map[string][moteColors]hlColor{
			"Fire":   {{"166", "#d75f00"}, {"160", "#d03a10"}, {"173", "#d8906a"}},
			"Cold":   {{"25", "#005faf"}, {"31", "#2a86b8"}, {"110", "#7ab0d0"}},
			"Venom":  {{"28", "#1f7a30"}, {"65", "#4a8f58"}, {"108", "#86b890"}},
			"Water":  {{"25", "#005faf"}, {"32", "#2a7fcf"}, {"110", "#7aaad8"}},
			"Plant":  {{"64", "#4a7a1a"}, {"65", "#5a8f45"}, {"108", "#90b880"}},
			"Undead": {{"60", "#5e4a90"}, {"97", "#8068b0"}, {"146", "#aaa0c8"}},
			"Metal":  {{"238", "#444a54"}, {"243", "#747c88"}, {"248", "#a4acb8"}},
		},
	},
}

// highlightCommands returns the Ex commands that define the highlight
// groups for the background ("light", or else dark).
func highlightCommands(background string) []string {
	c, ok := palettes[background]
	if !ok {
		c = palettes["dark"]
	}
	var cmds []string
	// define sets group by group+"Default", of color as kind ("fg" or
	// "bg") with the attribute attr.
	define := func(group string, color hlColor, attr, kind string) {
		a := ""
		if attr != "" {
			a = fmt.Sprintf(" term=%s cterm=%s gui=%s", attr, attr, attr)
		}
		cmds = append(cmds,
			"highlight clear "+group+"Default",
			fmt.Sprintf("highlight %sDefault cterm%s=%s gui%s=%s%s", group, kind, color.cterm, kind, color.gui, a),
			fmt.Sprintf("highlight default link %s %sDefault", group, group))
	}
	for _, g := range []struct {
		group string
		color hlColor
		attr  string
	}{
		{hlWall, c.wall, ""}, {hlFloor, c.floor, ""}, {hlSafe, c.safe, ""}, {hlUnseen, c.unseen, ""},
		{hlStairs, c.stairs, "bold"}, {hlTrap, c.trap, "bold"}, {hlWater, c.water, ""},
		{hlPillar, c.pillar, "bold"}, {hlSparkle, c.sparkle, "bold"},
		{hlFxArrow, c.arrow, ""}, {hlFxMagic, c.magic, ""}, {hlFxFire, c.fire, ""},
		{hlFxFlame, c.flame, ""}, {hlFxCold, c.cold, ""}, {hlFxVenom, c.venom, ""},
	} {
		define(g.group, g.color, g.attr, "fg")
	}
	for _, k := range wallKinds[1:] {
		define(hlWall+k.name, c.walls[k.name], "", "fg")
	}
	for _, e := range elements {
		for i, color := range c.glow[e] {
			define(hlGlow+e+fmt.Sprint(i+1), color, "", "bg")
		}
		define(hlGlow+e+"Gloss", c.gloss[e], "", "fg")
		if of, ok := c.motes[e]; ok {
			for i, color := range of {
				define(hlGlow+e+"Mote"+fmt.Sprint(i+1), color, "", "fg")
			}
		}
	}
	define(hlFacing, c.facing, "", "bg")
	define(hlFacingFar, c.facingFar, "", "bg")
	define(hlLamp, c.lamp, "", "bg")
	define(hlLampDim, c.lampDim, "", "bg")
	for i := range flashSteps {
		define(hlHurt+fmt.Sprint(i+1), c.hurt[i], "", "bg")
		define(hlCrit+fmt.Sprint(i+1), c.crit[i], "", "bg")
	}
	define(hlLethal, c.lethal, "", "bg")
	cmds = append(cmds,
		"highlight default link "+hlOldMessage+" Comment",
		"highlight default link "+hlTitle+" Title",
		"highlight default link "+hlHungry+" WarningMsg",
		"highlight default link "+hlBare+" WarningMsg",
		"highlight default link "+hlLethalText+" ErrorMsg")
	define(hlHP, c.hp, "", "bg")
	define(hlHPLow, c.hpLow, "", "bg")
	define(hlHPEmpty, c.hpEmpty, "", "bg")
	define(hlRelicBlue, c.relicBlue, "bold", "bg")
	define(hlRelicGold, c.relicGold, "bold", "bg")
	cmds = append(cmds, "highlight default "+hlPlayer+" term=bold cterm=bold gui=bold")
	for i, rc := range c.ranks {
		n := fmt.Sprint(i + 1)
		define(hlRank+n, rc, "", "fg")
		define(hlRank+n+hlAsleep, c.asleep[i], "", "fg")
		define(hlRank+n+hlState, rc, "undercurl", "fg")
		define(hlAlly+n, rc, "underline", "fg")
		define(hlKeeper+n, rc, "reverse", "fg")
	}
	// An enemy beyond rank 4: the color of rank 4, reversed and bold.
	define(hlOver, c.ranks[3], "reverse,bold", "fg")
	// A shopkeeper angry: the red of rank 4 behind it, bold.
	define(hlKeeperAngry, c.ranks[3], "bold", "bg")
	return append(cmds, blockCommands()...)
}
