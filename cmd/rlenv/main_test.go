package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

// The protocol: reset, then steps, each run answering; a run over starts
// the next seed.
func TestServe(t *testing.T) {
	var in strings.Builder
	in.WriteString(`{"cmd":"reset","n":2,"seed":"t","view":9,"max_steps":5}` + "\n")
	for range 6 {
		in.WriteString(`{"cmd":"step","actions":[9,9]}` + "\n")
	}
	in.WriteString(`{"cmd":"step","actions":[9]}` + "\n")
	var out bytes.Buffer
	if err := serve(strings.NewReader(in.String()), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 8 {
		t.Fatalf("%d answers", len(lines))
	}
	var reset struct {
		N        int           `json:"n"`
		View     int           `json:"view"`
		Actions  []string      `json:"actions"`
		Channels []string      `json:"channels"`
		Stats    []string      `json:"stats"`
		Obs      []observation `json:"obs"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &reset); err != nil {
		t.Fatal(err)
	}
	if reset.N != 2 || reset.View != 9 || len(reset.Obs) != 2 || len(reset.Actions) != len(rogue.RLActions) {
		t.Fatalf("reset: %s", lines[0])
	}
	if reset.Obs[0].Seed != rogue.RunSeed("t", 0) || reset.Obs[1].Seed != rogue.RunSeed("t", 1) {
		t.Errorf("seeds: %s, %s", reset.Obs[0].Seed, reset.Obs[1].Seed)
	}
	for _, o := range reset.Obs {
		grid, err := base64.StdEncoding.DecodeString(o.Grid)
		if err != nil || len(grid) != len(rogue.RLChannels)*81 || len(o.Stats) != len(rogue.RLStats) {
			t.Fatalf("obs: %d bytes, %d stats, %v", len(grid), len(o.Stats), err)
		}
	}
	for i, l := range lines[1:7] {
		var a struct {
			Results []result `json:"results"`
		}
		if err := json.Unmarshal([]byte(l), &a); err != nil {
			t.Fatalf("step %d: %v: %s", i, err, l)
		}
		for k, r := range a.Results {
			if (r.Final != nil) != (i == 4) || r.Truncated != (i == 4) {
				t.Errorf("step %d run %d: final %v, truncated %v", i, k, r.Final, r.Truncated)
			}
			if i == 4 && (r.Final.Obs == nil || r.Final.Obs.Seed != rogue.RunSeed("t", k)) {
				t.Errorf("run %d: the last observation %v", k, r.Final.Obs)
			}
			if i == 4 && r.Obs.Seed != rogue.RunSeed("t", 2+k) {
				t.Errorf("run %d after the cut: %s", k, r.Obs.Seed)
			}
		}
	}
	if !strings.Contains(lines[7], `"error"`) {
		t.Errorf("one action for two runs: %s", lines[7])
	}
}

// With replays, a run over is written there, its path in final; it reads
// as a replay.
func TestServeReplays(t *testing.T) {
	dir := t.TempDir()
	in := `{"cmd":"reset","n":1,"seed":"r","max_steps":3,"replays":` + strconv.Quote(dir) + "}\n" +
		strings.Repeat(`{"cmd":"step","actions":[9]}`+"\n", 3)
	var out bytes.Buffer
	if err := serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var a struct {
		Results []result `json:"results"`
	}
	if err := json.Unmarshal([]byte(lines[3]), &a); err != nil {
		t.Fatal(err)
	}
	f := a.Results[0].Final
	if f == nil || f.Replay != filepath.Join(dir, rogue.RunSeed("r", 0)+".replay") {
		t.Fatalf("final: %+v", f)
	}
	rp, err := rogue.ReadReplay(f.Replay)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Seed != rogue.RunSeed("r", 0) || len(rp.Actions) != 3 {
		t.Errorf("the replay: seed %s, %d actions", rp.Seed, len(rp.Actions))
	}
}
