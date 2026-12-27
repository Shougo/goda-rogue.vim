package rogue

import (
	"slices"
	"strings"
	"testing"
)

// TestHighlightCommands: every group the screen uses is defined, by the
// background; a group links to its Default, which has the colors.
func TestHighlightCommands(t *testing.T) {
	dark := highlightCommands("dark")
	for _, want := range []string{
		"highlight GodaRogueWallDefault ctermfg=73 guifg=#5fafaf",
		"highlight default link GodaRogueWall GodaRogueWallDefault",
		"highlight GodaRogueStairsDefault ctermfg=220 guifg=#ffd700 term=bold cterm=bold gui=bold",
		"highlight GodaRogueHPDefault ctermbg=34 guibg=#00af00",
		"highlight GodaRogueAlly2Default ctermfg=69 guifg=#5f87ff term=underline cterm=underline gui=underline",
		"highlight GodaRogueRankOverDefault ctermfg=203 guifg=#ff5f5f term=reverse,bold cterm=reverse,bold gui=reverse,bold",
		"highlight GodaRogueRelicGoldDefault ctermbg=94 guibg=#875f00 term=bold cterm=bold gui=bold",
		"highlight default link GodaRogueTitle Title",
		"highlight default GodaRoguePlayer term=bold cterm=bold gui=bold",
	} {
		if !slices.Contains(dark, want) {
			t.Errorf("no %q", want)
		}
	}
	all := strings.Join(dark, "\n")
	for _, g := range []string{hlPlayer, hlWall, hlFloor, hlWater, hlPillar, hlSparkle, hlSafe, hlUnseen, hlStairs, hlTrap,
		hlRank + "4", hlOver, hlAlly + "1", hlKeeper + "3", hlKeeperAngry, hlFacing, hlFacingFar, hlOldMessage, hlHP, hlHPLow,
		hlHPEmpty, hlHungry, hlBare, hlTitle, hlRelicBlue, hlRelicGold, hlLethal, hlLethalText,
		hlFxArrow, hlFxMagic, hlFxFire, hlFxFlame, hlFxCold, hlFxVenom} {
		if !strings.Contains(all, " "+g+" ") {
			t.Errorf("%s not defined", g)
		}
	}
	if light := highlightCommands("light"); !slices.Contains(light, "highlight GodaRogueWallDefault ctermfg=30 guifg=#008787") {
		t.Errorf("light %q", light[:3])
	}
	if !slices.Equal(highlightCommands(""), dark) {
		t.Error("default background")
	}
}
