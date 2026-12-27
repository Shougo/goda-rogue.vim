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
	// facing and facingFar are backgrounds: the tile the player faces,
	// and the axis past the reach of a throw.
	facing, facingFar hlColor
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
}

// palettes are the colors for a dark and a light background.
var palettes = map[string]hlPalette{
	"dark": {
		wall: hlColor{"73", "#5fafaf"}, floor: hlColor{"240", "#585858"},
		safe: hlColor{"180", "#d7af87"}, unseen: hlColor{"61", "#5f5faf"}, stairs: hlColor{"220", "#ffd700"},
		trap: hlColor{"208", "#ff8700"}, water: hlColor{"33", "#0087ff"},
		pillar: hlColor{"37", "#00afaf"}, sparkle: hlColor{"226", "#ffff00"},
		facing: hlColor{"238", "#444444"}, facingFar: hlColor{"235", "#262626"},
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
	},
	"light": {
		wall: hlColor{"30", "#008787"}, floor: hlColor{"250", "#bcbcbc"},
		safe: hlColor{"130", "#af5f00"}, unseen: hlColor{"146", "#afafd7"}, stairs: hlColor{"136", "#af8700"},
		trap: hlColor{"166", "#d75f00"}, water: hlColor{"25", "#005faf"},
		pillar: hlColor{"23", "#005f5f"}, sparkle: hlColor{"136", "#af8700"},
		facing: hlColor{"253", "#dadada"}, facingFar: hlColor{"255", "#eeeeee"},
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
	define(hlFacing, c.facing, "", "bg")
	define(hlFacingFar, c.facingFar, "", "bg")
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
	return cmds
}
