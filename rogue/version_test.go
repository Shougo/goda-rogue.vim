package rogue

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestVersionDocs: README.md and the help tell the last release.
func TestVersionDocs(t *testing.T) {
	for file, re := range map[string]string{
		"../README.md":          `Status: version (\d+\.\d+\.\d+)`,
		"../doc/goda_rogue.txt": `This is version (\d+\.\d+\.\d+)`,
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(re).FindSubmatch(data)
		if m == nil {
			t.Errorf("%s: no %q", file, re)
		} else if string(m[1]) != lastRelease {
			t.Errorf("%s tells version %s, lastRelease is %s", file, m[1], lastRelease)
		}
	}
}

// TestVersionTag: lastRelease is not behind the last tag (v0.3.0 was tagged
// with 0.2.0 here, and its replays said so; issue 10). It needs the tags of
// the repository: skipped without them.
func TestVersionTag(t *testing.T) {
	out, err := exec.Command("git", "describe", "--tags", "--abbrev=0", "--match", "v[0-9]*").Output()
	if err != nil {
		t.Skip("no tags here:", err)
	}
	tag := strings.TrimSpace(string(out))
	if versionLess(t, lastRelease, strings.TrimPrefix(tag, "v")) {
		t.Errorf("lastRelease %s is behind the last tag, %s: raise it in version.go, README.md and doc/goda_rogue.txt", lastRelease, tag)
	}
}

// versionLess says whether the version a comes before b.
func versionLess(t *testing.T, a, b string) bool {
	t.Helper()
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	if len(as) != 3 || len(bs) != 3 {
		t.Fatalf("versions %q and %q: want three numbers", a, b)
	}
	for i := range as {
		x, err := strconv.Atoi(as[i])
		if err != nil {
			t.Fatal(err)
		}
		y, err := strconv.Atoi(bs[i])
		if err != nil {
			t.Fatal(err)
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// TestVersionOf: the version from what go build writes in the binary.
func TestVersionOf(t *testing.T) {
	for module, want := range map[string]string{
		"v0.4.0":                               "0.4.0",
		"v0.4.0+dirty":                         "0.4.0+",
		"v0.4.0-rc1":                           "0.4.0-rc1",
		"v0.3.1-0.20261222071053-da2ef6cd93c1": "0.3.0+",
		"v0.3.1-0.20261222071053-da2ef6cd93c1+dirty": "0.3.0+",
		"v0.4.0-rc1.0.20261222071053-da2ef6cd93c1":   "0.4.0-rc1+",
		"v0.0.0-20261222071053-da2ef6cd93c1":         lastRelease,
		"(devel)":                                    lastRelease,
		"":                                           lastRelease,
	} {
		if got := versionOf(module); got != want {
			t.Errorf("versionOf(%q) = %q, want %q", module, got, want)
		}
	}
}
