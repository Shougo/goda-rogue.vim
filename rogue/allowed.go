package rogue

import "slices"

// Where an item is, for what may be done with it (allowed).
type itemPlace int

const (
	placeCarried itemPlace = iota
	placeFoot
	placePot
)

// mimicSafe are the commands that leave a mimic hidden, by where it is:
// reading about it; on the floor, picking it up and swapping (they test
// it themselves, pickUp and swap).
var mimicSafe = map[itemPlace][]string{
	placeCarried: {commandInfo, commandName},
	placeFoot:    {commandInfo, commandName, commandPickUp, commandSwap},
	placePot:     {commandInfo, commandName},
}

// allowed checks, before the command c is done with it (at where; in the
// pot pot, for inPot), what may stop it: a mimic shows itself, a sealed
// mouth cannot eat, drink nor read, a cursed item does not come off, a
// player in a web only walks. (Not the shop: goods used before paying are
// owed, owe.) It says whether to go on, and if not, whether the turn
// passes. Every command on an item comes here first.
func (g *Game) allowed(it, pot *Item, where itemPlace, c string) (ok, turn bool) {
	if g.webBlocks(c) {
		return false, false
	}
	if it.Mimic != nil && !slices.Contains(mimicSafe[where], c) {
		// Whatever is done with a mimic, it shows itself.
		g.unmask(it, true)
		return false, true
	}
	if g.mouthBlocks(c) || g.curseBlocks(it, c) || g.challengeBlocks(it, pot, c) {
		return false, false
	}
	return true, false
}
