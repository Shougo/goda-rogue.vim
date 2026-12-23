package rogue

import (
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
)

// lastRelease is the version of the last release, for a binary built
// without the tags of the repository (a shallow clone). TestVersionTag
// fails when a tag newer than it is there.
const lastRelease = "0.4.0"

// Version returns the version of goda-rogue.vim: shown in the menu of the
// dungeons, and kept in the replays (which version played a run). It is
// the tag the binary was built at ("0.3.0"), or the last tag before with a
// "+" ("0.3.0+"), as go build writes it in the binary; the replays keep
// the revision too.
var Version = sync.OnceValue(func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return lastRelease
	}
	return versionOf(info.Main.Version)
})

// pseudoVersion matches the version go build gives to a commit without a
// tag: after v0.3.0, v0.3.1-0.20261222071053-da2ef6cd93c1; after
// v0.4.0-rc1, v0.4.0-rc1.0.20261222071053-da2ef6cd93c1; without a tag
// before it, v0.0.0-20261222071053-da2ef6cd93c1.
var pseudoVersion = regexp.MustCompile(`^(\d+\.\d+\.)(\d+)-(?:(?:(.+)\.)?0\.)?\d{14}-[0-9a-f]{12}$`)

// versionOf returns the version of the game from the version of its module
// in the binary: "(devel)" or "" when go build knew none.
func versionOf(module string) string {
	v, ok := strings.CutPrefix(module, "v")
	if !ok {
		return lastRelease
	}
	v, _, dirty := strings.Cut(v, "+") // +dirty: files changed since
	m := pseudoVersion.FindStringSubmatch(v)
	switch {
	case m == nil && dirty:
		return v + "+"
	case m == nil:
		return v
	case m[3] != "":
		return m[1] + m[2] + "-" + m[3] + "+"
	}
	patch, err := strconv.Atoi(m[2])
	if err != nil || patch == 0 { // no tag before the commit
		return lastRelease
	}
	return m[1] + strconv.Itoa(patch-1) + "+"
}
