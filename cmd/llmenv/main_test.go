package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// jsonString returns s as a JSON string (a path of Windows has
// backslashes).
func jsonString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// calmStart is the index of a run of the seed llm whose first turns pass
// with no enemy next to the player: an act goes a turn at a time beside one.
// (Looked for, as the floors change with the files of the dungeon.)
func calmStart(t *testing.T) int {
	t.Helper()
	d, err := rogue.LoadCourse("gogo", "5f")
	if err != nil {
		t.Fatal(err)
	}
	wait := rogue.TextAction{Action: "wait"}
	for i := range 100 {
		if r := rogue.NewTextEnv(d, rogue.RunSeed("llm", i)).Act([]rogue.TextAction{wait, wait, wait}); r.Done == 3 {
			return i
		}
	}
	t.Fatal("no start without an enemy next to the player")
	return 0
}

// A reset, an act and a replay over the pipe: the observation, the state
// and the replay file.
func TestServe(t *testing.T) {
	start := calmStart(t)
	path := filepath.Join(t.TempDir(), "run.replay")
	in := strings.Join([]string{
		`{"cmd":"act","actions":[{"action":"wait"}]}`,
		`{"cmd":"reset","dungeon":"gogo","course":"5f","seed":"llm","index":` + strconv.Itoa(start) + `}`,
		`{"cmd":"act","actions":[{"action":"wait"},{"action":"inventory"},{"action":"cancel"}]}`,
		`{"cmd":"act","actions":[{"action":"fly"}]}`,
		`{"cmd":"replay","path":` + jsonString(t, path) + `}`,
	}, "\n") + "\n"
	var out strings.Builder
	if err := serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var as []answer
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var a answer
		if err := json.Unmarshal(sc.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		as = append(as, a)
	}
	if len(as) != 5 {
		t.Fatalf("%d answers", len(as))
	}
	if as[0].Error == "" {
		t.Error("an act before a reset")
	}
	if s := as[1].State; s == nil || s.Seed != rogue.RunSeed("llm", start) || s.Depth != 1 || s.Floors != 5 || !strings.Contains(as[1].Obs, "== mini-map") {
		t.Errorf("reset: %+v", as[1])
	}
	if as[2].Done != 3 || as[2].State.Turn != 1 {
		t.Errorf("act: done %d, stopped %q, state %+v", as[2].Done, as[2].Stopped, as[2].State)
	}
	if as[3].Done != 0 || !strings.Contains(as[3].Stopped, "fly") {
		t.Errorf("an unknown action: %+v", as[3].TextResult)
	}
	if as[4].Error != "" {
		t.Errorf("replay: %s", as[4].Error)
	}
}

// A run written by replay goes on by resume, where it was.
func TestServeResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.replay")
	in := strings.Join([]string{
		`{"cmd":"reset","dungeon":"gogo","course":"5f","seed":"llm","index":5}`,
		`{"cmd":"act","actions":[{"action":"wait"},{"action":"wait"}]}`,
		`{"cmd":"replay","path":` + jsonString(t, path) + `}`,
		`{"cmd":"resume","path":` + jsonString(t, path) + `}`,
		`{"cmd":"resume","path":` + jsonString(t, path+".none") + `}`,
		`{"cmd":"resume","path":` + jsonString(t, path) + `,"reseed":"2"}`,
		`{"cmd":"act","actions":[{"action":"wait"}]}`,
		`{"cmd":"replay","path":` + jsonString(t, path+".2") + `}`,
	}, "\n") + "\n"
	var out strings.Builder
	if err := serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var as []answer
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var a answer
		if err := json.Unmarshal([]byte(line), &a); err != nil {
			t.Fatal(err)
		}
		as = append(as, a)
	}
	if s := as[3].State; as[3].Error != "" || s == nil || s.Turn != as[1].State.Turn || s.Seed != rogue.RunSeed("llm", 5) {
		t.Errorf("resume: %+v", as[3])
	}
	if as[4].Error == "" {
		t.Error("resume of no file")
	}
	// Reseeded: it goes on, and its replay says so.
	if as[5].Error != "" || as[6].Error != "" || as[7].Error != "" {
		t.Fatalf("reseeded: %+v %+v %+v", as[5], as[6], as[7])
	}
	text, err := os.ReadFile(path + ".2")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "\treseed\t2\n") {
		t.Error("no reseed in the replay")
	}
}
