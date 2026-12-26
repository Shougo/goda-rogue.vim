// Command analyze measures the balance of a dungeon: bots play many runs
// of it, and it prints how they went: clears, where and why they fell,
// the HP on arriving on each floor, the items found and used.
//
//	go run ./cmd/analyze -dungeon cave -runs 200
//
// The runs are reproducible: run i of a bot has a seed made from the prefix
// and i (rogue.RunSeed; the same floors for every bot) and the bot's randomness
// from i. The seed of a run is in the -tsv output.
package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/Shougo/goda-rogue.vim/cmd/internal/against"
	"github.com/Shougo/goda-rogue.vim/rogue"
)

func main() {
	dungeon := flag.String("dungeon", "cave", "the dungeon: the ID of a built-in one, or the directory of a user's")
	course := flag.String("course", "", "a course of the dungeon to play, by its ID (rogue/course.go)")
	before := flag.String("against", "", "play the runs also of this, and print the clears and the deaths of both beside each other, and whether they differ by more than the draw (against.go), instead of the summary: "+against.Usage)
	stars := flag.Bool("stars", false, "print, tab-separated, how often the careful bot clears each course of the dungeon (or -course), and the stars that makes (難しさ), instead of the summary")
	runs := flag.Int("runs", 100, "the runs of each bot")
	bots := flag.String("bots", "careful,reckless", "the bots, by style, separated by commas")
	seed := flag.String("seed", "analyze", "the prefix of the seeds of the runs; several separated by commas play -runs runs of each")
	actions := flag.Int("actions", 50000, "the most actions of a run")
	jobs := flag.Int("j", runtime.NumCPU(), "the runs played at once")
	tsv := flag.Bool("tsv", false, "print one line a run, tab-separated, instead of the summary")
	look := flag.Bool("look", true, "the bots look ahead at the moments to be feared (Bot.LookAhead; -look=false to measure without, several times faster)")
	trace := flag.Int("trace", -1, "a run: print each choice of the first of the bots in run N (of -seed), instead of the summary")
	deckUse := flag.Bool("deckuse", false, "the bots answer a danger with the item that costs the score of the deck least (Bot.DeckUse), not the cheapest by price")
	deckTrade := flag.Bool("decktrade", false, "the bots trade cards for cards on the floor by the value of the deck (Bot.DeckTrade), not by their prices")
	rates := flag.String("rates", "", "with -hands, write the rates of the deck of the runs (rogue.DeckRates) to the file: rogue/deckrates/<dungeon>.tsv for the bots to use")
	ground := flag.Bool("ground", false, "with -hands, print how the scores of the hands on arriving on a floor tell the deaths on it (by the rates of the deck of the dungeon, written from other runs), instead")
	hands := flag.Bool("hands", false, "print, for each item a bot may use in a fight, the fights with a danger it would have answered had the bot held it known, and the deaths it would have saved (Bot.Hands), instead of the summary")
	blows := flag.Bool("blows", false, "print, for each floor, the player on arriving and the blows to kill its monsters and to be killed by them, instead of the summary")
	floors := flag.String("floors", "", "a replay file: print its run by floor, on arriving (the measures of -curve, the deck scored) and on the floor (turns, damage taken, lowest HP, kills), each with its rank among the runs of the careful bot (-runs, -seed) arriving there, instead of playing")
	judge := flag.String("judge", "", "a replay file: print the fights with a danger of its run, as the careful bot reckons them, with the score of the hand at their start against those of the bots' runs on the dungeon (-runs, -seed), instead of playing")
	compare := flag.String("compare", "", "a replay file: print where the first of the bots would have done another kind of thing than its player, instead of playing")
	gear := flag.String("gear", "", "the upgrade of the weapon and the shield worn, at least, by floor: floor:upgrade pairs separated by commas, in between by a straight line from 0 at 1F (Bot.GearAt); \"25:3,50:8,99:20\" is what a player merges (2026-11-29)")
	wear := flag.String("wear", "", "the bots wear a bracelet of this kind (ID), known, from the first floor (Bot.Wear)")
	unknown := flag.Bool("unknown", false, "the bots wear a bracelet of 未知力 from the first floor and do not identify (Bot.Unknown)")
	onPositions := flag.String("onpositions", "", "a directory of positions (-positions): play each on by the first of the bots, reseeded -reseeds ways (seeds 1, 2, ...: as rl/llmplay.py --positions), till it leaves the floor, dies or 300 turns pass; print a line a try, tab-separated (position, seed, left, turns, how it ended), and the share left, instead of playing")
	reseeds := flag.Int("reseeds", 3, "with -onpositions, the ways each position is reseeded")
	flag.StringVar(&positions, "positions", "", "a directory: write there, as <seed>.replay, the replay of each run killed by a monster or a trap up to the moment it was lost (the first danger the bot answered on the floor of its death, within 100 turns, else 20 turns before the end), for Claude to play on (rl/llmplay.py --positions)")
	flag.StringVar(&replays, "replays", "", "a directory: write the replay of each run there, as <seed>.replay (of the last of the bots, when more), to read with cmd/runsummary or watch in Vim")
	curve := flag.Bool("curve", false, "print, tab-separated, by floor, the runs on arriving on it: the level, the strength, the gear, the deck, the food; the quartiles of the runs that cleared and the median of all, and the deaths by band of 5 floors, instead of the summary")
	synth := flag.Bool("synth", false, "print how the runs merged: the merges, the pots of synthesis and the weapons and shields carried at death, and by band of 5 floors, the pots carried and the weapons and shields with seals left, instead of the summary")
	synthKnown := flag.Bool("synthknown", false, "the bots know the pots of synthesis from the start (Bot.SynthKnown)")
	sealWorth := flag.Float64("sealworth", 0, "the bots count a weapon or a shield so much stronger by seal (Bot.SealWorth)")
	probePots := flag.Bool("probepots", true, "the bots keep the empty pots of a kind not known, to try them, and use those tried (Bot.ProbePots; -probepots=false: as before 2026-12-11)")
	dropTried := flag.Bool("droptried", false, "the bots have no use for a pot known but of synthesis, incense or healing, even holding something (Bot.DropTried)")
	noArrowFuel := flag.Bool("noarrowfuel", false, "the bots try no pot with an arrow (Bot.NoArrowFuel)")
	noMaterials := flag.Bool("nomaterials", true, "the bots keep no material to merge without a pot of synthesis (Bot.NoMaterials; -nomaterials=false: as before 2026-12-14)")
	storeMore := flag.Bool("storemore", false, "the bots also keep in pots the materials and the known cards that answer no fight (Bot.StoreMore)")
	moneyBack := flag.Bool("moneyback", false, "the money the bots try a pot with goes back to the purse (Bot.MoneyBack)")
	skipPots := flag.String("skippots", "", "the effects of the pots tried the bots do not use, separated by commas: 鑑定, 強化, 解呪, 眠りの壺, 煙 (Bot.SkipPots)")
	quickDown := flag.Int("quickdown", 75, "the careful bot goes down once it sees the stairs from the floors that deep, in percent of the course; 0: never (Bot.QuickDown)")
	readAnywhere := flag.Bool("readanywhere", false, "the bots read an unknown scroll anywhere with no enemy in sight, not on the stairs only (Bot.ReadAnywhere)")
	drinkAt := flag.Int("drinkat", 70, "the bots drink an unknown grass at this percent of HP or more; 0: at full HP (Bot.DrinkAt)")
	goFor := flag.Bool("gofor", true, "the careful bot walks to the only enemy in sight it would beat (Bot.GoFor)")
	trapEscape := flag.Bool("trapescape", true, "the bots step on a trap of warp or a pit found to get away from a danger (Bot.TrapEscape)")
	arrowHP := flag.Int("arrowhp", 0, "how the bots weigh their HP shooting: 0 as before, 1 worth by the HP they have, 2 also with many arrows, 3 as 2 and a few shots at the strong with many, 4 only an enemy that could kill them in a turn next to them, 5 as 4 and the few shots of 3, 6 any awake enemy with any count (Bot.ArrowHP)")
	lure := flag.Bool("lure", true, "the bots wearing a bracelet of the trapper lure enemies onto traps (Bot.Lure)")
	fillSuckers := flag.Bool("fillsuckers", true, "the bots fill a monster of synthesis that sucks the gear in with arrows or junk (Bot.FillSuckers)")
	shootSappers := flag.Bool("shootsappers", true, "the bots shoot an enemy that lowers the strength or two levels whenever they can (Bot.ShootSappers)")
	avoidSleepers := flag.Bool("avoidsleepers", true, "the bots walk round the tiles next to an enemy asleep if the way is not much longer (Bot.AvoidSleepers)")
	checkSleepers := flag.Bool("checksleepers", true, "the bots check a tile next to an enemy asleep for a trap before stepping on it (Bot.CheckBySleepers)")
	audit := flag.Bool("audit", false, "print the audit of the design (audit.go): by floor left, the turns stayed and what the second half of the stay grew; by bracelet, the turns worn and the runs that cleared or died wearing it; the hand at death, instead of the summary")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile of the runs to the file, to see where the time goes (go tool pprof)")
	flag.Parse()
	if *before != "" {
		// (What prints or writes something else than the summary.)
		for _, name := range []string{"stars", "tsv", "trace", "rates", "ground", "hands", "blows", "floors", "judge", "compare", "onpositions", "positions", "replays", "curve", "synth", "audit"} {
			if f := flag.Lookup(name); f.Value.String() != f.DefValue {
				fmt.Fprintf(os.Stderr, "analyze: -against does not go with -%s\n", name)
				os.Exit(2)
			}
		}
		if *runs < 2 {
			fmt.Fprintln(os.Stderr, "analyze: -against wants -runs 2 or more")
			os.Exit(2)
		}
	}
	gearAt, err := parseGear(*gear)
	if err != nil {
		fmt.Fprintln(os.Stderr, "analyze:", err)
		os.Exit(2)
	}
	// Make the directories to write in first, not after the runs played.
	for _, dir := range []string{replays, positions} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
	}
	if *floors != "" {
		if err := floorsReplay(os.Stdout, *floors, *seed, *runs, *jobs); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		return
	}
	if *judge != "" {
		if err := judgeReplay(os.Stdout, *judge, *seed, *runs, *jobs); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		return
	}
	if *compare != "" {
		style, ok := rogue.BotStyles[strings.Split(*bots, ",")[0]]
		if !ok {
			fmt.Fprintf(os.Stderr, "analyze: unknown bot %q\n", *bots)
			os.Exit(2)
		}
		lines, err := rogue.CompareReport(*compare, style)
		if err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		fmt.Println(strings.Join(lines, "\n"))
		return
	}

	if os.Getenv("GOGC") == "" {
		// The runs take little memory: collecting it four times as rarely
		// saves a tenth of the time.
		debug.SetGCPercent(400)
	}
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		defer f.Close()
		if err := pprof.StartCPUProfile(f); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		defer pprof.StopCPUProfile()
	}
	d, err := rogue.LoadNamed(*dungeon)
	if err != nil {
		fmt.Fprintln(os.Stderr, "analyze:", err)
		os.Exit(1)
	}
	whole := d
	if *course != "" {
		if d, err = d.PlayCourse(*course); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(2)
		}
	}
	var old *rogue.Dungeon
	if *before != "" {
		if old, err = against.Load(*dungeon, *course, *before); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		if old.Hash == d.Hash {
			fmt.Println("the same data: every run would be the same")
			return
		}
	}
	// The bots as the flags set them up, for the runs and for -trace (the
	// run traced is the one played).
	setup := func(b *rogue.Bot) {
		b.LookAhead, b.GearAt, b.Unknown, b.Hands, b.DeckTrade, b.DeckUse = *look, gearAt, *unknown, *hands, *deckTrade, *deckUse
		b.SkipPots = nil
		for e := range strings.SplitSeq(*skipPots, ",") {
			if e != "" {
				b.SkipPots = append(b.SkipPots, rogue.Effect(e))
			}
		}
		b.SynthKnown, b.SealWorth, b.ProbePots, b.DropTried, b.NoArrowFuel = *synthKnown, *sealWorth, *probePots, *dropTried, *noArrowFuel
		b.QuickDown = *quickDown
		b.NoMaterials, b.StoreMore, b.MoneyBack = *noMaterials, *storeMore, *moneyBack
		b.ReadAnywhere, b.DrinkAt, b.GoFor = *readAnywhere, *drinkAt, *goFor
		b.TrapEscape, b.Lure = *trapEscape, *lure
		b.CheckBySleepers, b.ShootSappers, b.FillSuckers = *checkSleepers, *shootSappers, *fillSuckers
		b.AvoidSleepers = *avoidSleepers
		b.ArrowHP = *arrowHP
		b.Wear = *wear
	}
	if *stars {
		if err := printStars(os.Stdout, whole, *course, strings.Split(*seed, ","), *runs, *actions, *jobs, setup); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		return
	}
	if *onPositions != "" {
		name, _, _ := strings.Cut(*bots, ",")
		s, ok := rogue.BotStyles[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "analyze: no bot %q\n", name)
			os.Exit(2)
		}
		if err := playPositions(os.Stdout, *onPositions, *reseeds, *jobs, func(i int) *rogue.Bot {
			b := rogue.NewBot(s, uint64(i))
			setup(b)
			return b
		}); err != nil {
			fmt.Fprintln(os.Stderr, "analyze:", err)
			os.Exit(1)
		}
		return
	}
	if *trace >= 0 {
		name, _, _ := strings.Cut(*bots, ",")
		s, ok := rogue.BotStyles[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "analyze: no bot %q\n", name)
			os.Exit(2)
		}
		b := rogue.NewBot(s, uint64(*trace))
		setup(b)
		fmt.Println(rogue.TraceBot(d, rogue.RunSeed(*seed, *trace), b, *actions, func(l string) { fmt.Println(l) }))
		return
	}
	var styles []rogue.BotStyle
	for name := range strings.SplitSeq(*bots, ",") {
		s, ok := rogue.BotStyles[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "analyze: no bot %q\n", name)
			os.Exit(2)
		}
		styles = append(styles, s)
	}
	if *tsv {
		fmt.Println("bot\tseed\tdepth\tcause\tover\tturns\tlevel\tkills\tdamage\tunfair\tfight_risk\trisk")
	}
	for _, s := range styles {
		playAll := func(d *rogue.Dungeon) (rs []rogue.BotRun) {
			for prefix := range strings.SplitSeq(*seed, ",") {
				more, err := play(d, s, prefix, *runs, *actions, *jobs, setup)
				if err != nil {
					fmt.Fprintln(os.Stderr, "analyze:", err)
					os.Exit(1)
				}
				rs = append(rs, more...)
			}
			return rs
		}
		if old != nil {
			compareRuns(os.Stdout, *before, old, d, s, playAll(old), playAll(d))
			continue
		}
		rs := playAll(d)
		if *audit {
			auditHands = *hands
			printAudit(os.Stdout, d, s, rs)
			continue
		}
		if *synth {
			printSynth(os.Stdout, d, rs)
			if !*curve {
				continue
			}
		}
		if *curve {
			printCurve(os.Stdout, d, rs)
			continue
		}
		if *blows {
			printBlows(os.Stdout, d, s, rs)
			continue
		}
		if *hands && *ground {
			printGround(os.Stdout, d, rs)
			continue
		}
		if *hands {
			printHands(os.Stdout, d, s, rs)
			if *rates != "" {
				f, err := os.Create(*rates)
				if err == nil {
					err = rogue.NewDeckRates(rs).Write(f)
					if cerr := f.Close(); err == nil {
						err = cerr
					}
				}
				if err != nil {
					fmt.Fprintln(os.Stderr, "analyze:", err)
					os.Exit(1)
				}
			}
			continue
		}
		if *tsv {
			for _, r := range rs {
				fmt.Printf("%v\t%s\t%d\t%s\t%s\t%d\t%d\t%d\t%d\t%v\t%.2f\t%.2f\n",
					s, r.Seed, r.Depth, r.Cause, r.Over, r.Turns, r.Level, r.Kills, r.Damage, r.Unfair, r.FightRisk, r.Risk)
			}
			continue
		}
		summarize(os.Stdout, d, s, rs)
	}
}

// replays is the directory -replays: the replays of the runs go there;
// positions the directory -positions: the replays of the runs lost, up
// to the moment they were (BotRun.Position).
var replays, positions string

// play plays n runs of d by bots of style s, set up by setup, jobs at
// once.
func play(d *rogue.Dungeon, s rogue.BotStyle, seed string, n, actions, jobs int, setup func(*rogue.Bot)) ([]rogue.BotRun, error) {
	rs := make([]rogue.BotRun, n)
	errs := make([]error, n)
	next := make(chan int)
	var wg sync.WaitGroup
	for range max(jobs, 1) {
		wg.Go(func() {
			for i := range next {
				b := rogue.NewBot(s, uint64(i))
				setup(b)
				if replays != "" || positions != "" {
					b.Replay = &strings.Builder{}
				}
				rs[i], errs[i] = rogue.PlayBot(d, rogue.RunSeed(seed, i), b, actions)
				if replays != "" && errs[i] == nil {
					errs[i] = os.WriteFile(filepath.Join(replays, rogue.RunSeed(seed, i)+".replay"), []byte(b.Replay.String()), 0o644)
				}
				if positions != "" && errs[i] == nil && rs[i].Position > 0 {
					errs[i] = os.WriteFile(filepath.Join(positions, rogue.RunSeed(seed, i)+".replay"), []byte(b.Replay.String()[:rs[i].Position]), 0o644)
				}
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return rs, nil
}

// parseGear returns the upgrade by floor of spec, pairs floor:upgrade
// separated by commas, the floors rising: in between by a straight line,
// from 0 at 1F, and as the last pair after it. Nil for "".
func parseGear(spec string) (func(int) int, error) {
	if spec == "" {
		return nil, nil
	}
	floors, ups := []int{1}, []int{0}
	for pair := range strings.SplitSeq(spec, ",") {
		var f, up int
		if _, err := fmt.Sscanf(pair, "%d:%d", &f, &up); err != nil || f <= floors[len(floors)-1] {
			return nil, fmt.Errorf("-gear: %q: want floor:upgrade, the floors rising from 2", pair)
		}
		floors, ups = append(floors, f), append(ups, up)
	}
	return func(depth int) int {
		for i := 1; i < len(floors); i++ {
			if depth <= floors[i] {
				a, b := floors[i-1], floors[i]
				return int(math.Round(float64(ups[i-1]) + float64(ups[i]-ups[i-1])*float64(depth-a)/float64(b-a)))
			}
		}
		return ups[len(ups)-1]
	}, nil
}

// summarize prints the summary of the runs rs of the bot s.
func summarize(w io.Writer, d *rogue.Dungeon, s rogue.BotStyle, rs []rogue.BotRun) {
	fmt.Fprintf(w, "== %s, bot %v, %d runs\n", d.Name, s, len(rs))
	summarizeTotals(w, d, rs)
	summarizeCauses(w, rs)
	summarizeFloors(w, d, rs)
	summarizeParts(w, d, rs)
	summarizeItems(w, rs)
	summarizeEnds(w, rs)
	fmt.Fprintln(w)
}

// runs are the runs of a bot, to count over.
type runs []rogue.BotRun

// pct is k of the runs, and its percent of them.
func (rs runs) pct(k int) string {
	return fmt.Sprintf("%d (%.0f%%)", k, 100*float64(k)/float64(max(len(rs), 1)))
}

// count is how many of the runs f says yes of.
func (rs runs) count(f func(rogue.BotRun) bool) int {
	k := 0
	for _, r := range rs {
		if f(r) {
			k++
		}
	}
	return k
}

// mean is the mean of f over the runs.
func (rs runs) mean(f func(rogue.BotRun) int) float64 {
	t := 0
	for _, r := range rs {
		t += f(r)
	}
	return float64(t) / float64(max(len(rs), 1))
}

// summarizeTotals prints how many runs cleared the dungeon, the floors
// reached, and the means of the level, turns, kills and damage.
func summarizeTotals(w io.Writer, d *rogue.Dungeon, all []rogue.BotRun) {
	rs, n := runs(all), len(all)
	fmt.Fprintf(w, "cleared       %s\n", rs.pct(rs.count(func(r rogue.BotRun) bool { return r.Cleared })))
	depths := make([]int, n)
	for i, r := range rs {
		depths[i] = r.Depth
	}
	slices.Sort(depths)
	if n > 0 {
		fmt.Fprintf(w, "floor reached mean %.1f, median %d, max %d (of %d)\n",
			rs.mean(func(r rogue.BotRun) int { return r.Depth }), depths[n/2], depths[n-1], d.Floors)
	}
	fmt.Fprintf(w, "level         mean %.1f;  turns mean %.0f;  kills mean %.1f;  damage taken mean %.0f\n",
		rs.mean(func(r rogue.BotRun) int { return r.Level }), rs.mean(func(r rogue.BotRun) int { return r.Turns }),
		rs.mean(func(r rogue.BotRun) int { return r.Kills }), rs.mean(func(r rogue.BotRun) int { return r.Damage }))
}

// summarizeCauses prints how the runs ended, the unfair deaths, and the
// monsters that killed the bot most.
func summarizeCauses(w io.Writer, all []rogue.BotRun) {
	rs := runs(all)
	fmt.Fprintln(w, "ended by")
	for _, c := range []string{"cleared", "monster", "trap", "hunger", "wind", "challenge", "unfinished"} {
		if k := rs.count(func(r rogue.BotRun) bool { return r.Cause == c }); k > 0 {
			fmt.Fprintf(w, "  %-10s %s\n", c, rs.pct(k))
		}
	}
	fmt.Fprintf(w, "unfair deaths %s (from full HP in one action, or within 10 turns of arriving)\n",
		rs.pct(rs.count(func(r rogue.BotRun) bool { return r.Unfair })))

	killers := map[string]int{}
	for _, r := range rs {
		if r.Cause == "monster" {
			killers[strings.TrimSuffix(r.Over, "に倒された")]++
		}
	}
	fmt.Fprintln(w, "killed by (top 8)")
	for _, k := range top(killers, 8) {
		fmt.Fprintf(w, "  %-10s %d\n", k, killers[k])
	}
}

// summarizeFloors prints, by floor, how many runs reached it, fell on it,
// the HP on arriving, the turns spent on it and the answers picked up and
// used there.
func summarizeFloors(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	n := len(rs)
	fmt.Fprintln(w, "floor  reached  fell  HP on arriving (mean %)  turns on it (mean)  answers picked up / used (mean)")
	for f := 1; f <= d.Floors; f++ {
		reached, fell, hp, turns, left, picked, used := 0, 0, 0.0, 0, 0, 0, 0
		for _, r := range rs {
			for i, fl := range r.Floors {
				if fl.Depth != f {
					continue
				}
				reached++
				picked += answers(fl.Picked)
				used += answers(fl.Used)
				hp += 100 * float64(fl.HP) / float64(max(fl.MaxHP, 1))
				if i+1 < len(r.Floors) {
					turns += r.Floors[i+1].Turn - fl.Turn
					left++
				}
			}
			if !r.Cleared && r.Depth == f {
				fell++
			}
		}
		if reached == 0 {
			break
		}
		t := "-"
		if left > 0 {
			t = fmt.Sprintf("%.0f", float64(turns)/float64(left))
		}
		fmt.Fprintf(w, "%4d   %6d  %4d  %5.0f  %-4s  %5s  %5.2f / %4.2f\n", f, reached, fell, hp/float64(reached),
			strings.Repeat("#", fell*40/max(n, 1)), t,
			float64(picked)/float64(reached), float64(used)/float64(reached))
	}
}

// summarizeItems prints the mean items of each category a run picked up
// and used.
func summarizeItems(w io.Writer, all []rogue.BotRun) {
	rs := runs(all)
	fmt.Fprintln(w, "items a run (picked up / used)")
	for _, c := range rogue.Categories() {
		p := rs.mean(func(r rogue.BotRun) int { return r.Picked[c] })
		u := rs.mean(func(r rogue.BotRun) int { return r.Used[c] })
		if p > 0 || u > 0 {
			fmt.Fprintf(w, "  %-6s %5.1f / %4.1f\n", c, p, u)
		}
	}
}

// parts are how many parts of the dungeon summarizeParts splits it into.
const parts = 3

// summarizeParts prints the chance of dying in each part of the dungeon,
// for a run that reached the part: the deep floors should be at least as
// deadly as the first ones, or the difficulty sits in the wrong place.
func summarizeParts(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	fmt.Fprintln(w, "deaths by part of the dungeon (fell / reached its first floor)")
	for i := range parts {
		from, to := d.Floors*i/parts+1, d.Floors*(i+1)/parts
		reached, fell := 0, 0
		for _, r := range rs {
			if r.Depth < from && !r.Cleared {
				continue
			}
			reached++
			if !r.Cleared && r.Depth <= to {
				fell++
			}
		}
		fmt.Fprintf(w, "  %2d-%2dF  %3d / %3d  %5.1f%%\n", from, to, fell, reached,
			100*float64(fell)/float64(max(reached, 1)))
	}
}

// answerCategories are the categories of the items that answer a danger
// (the answers counted per floor).
var answerCategories = []rogue.Category{rogue.CategoryGrass, rogue.CategoryScroll, rogue.CategoryStaff}

// answers returns the count of answers in counts.
func answers(counts map[rogue.Category]int) int {
	n := 0
	for _, c := range answerCategories {
		n += counts[c]
	}
	return n
}

// lastFloors are the floors before a death whose items used are shown.
const lastFloors = 3

// summarizeEnds prints how the runs ended, as the items go: the items
// left at a clear and at a death, the chance of dying the bot reckoned at
// its last choice before a death by a monster, and the items used on the
// floors before a death.
func summarizeEnds(w io.Writer, rs []rogue.BotRun) {
	var cleared, died runs
	for _, r := range rs {
		switch r.Cause {
		case "cleared":
			cleared = append(cleared, r)
		case "monster", "trap", "hunger", "wind":
			died = append(died, r)
		}
	}
	summarizeLeft(w, cleared, died)
	summarizeRisks(w, died)
	summarizeLastUsed(w, died)
}

// summarizeLeft prints the items left at a clear and at a death, and the
// heals left and used.
func summarizeLeft(w io.Writer, cleared, died runs) {
	fmt.Fprintf(w, "items left at the end (mean; %d cleared / %d died)\n", len(cleared), len(died))
	for _, c := range rogue.Categories() {
		a := cleared.mean(func(r rogue.BotRun) int { return r.Left[c] })
		b := died.mean(func(r rogue.BotRun) int { return r.Left[c] })
		if a > 0 || b > 0 {
			fmt.Fprintf(w, "  %-6s %4.1f / %4.1f\n", c, a, b)
		}
	}

	fmt.Fprintf(w, "  %-6s %4.1f / %4.1f  (healing grasses and room in pots of healing)\n", "heals",
		cleared.mean(func(r rogue.BotRun) int { return r.HealsLeft }), died.mean(func(r rogue.BotRun) int { return r.HealsLeft }))
	fmt.Fprintf(w, "heals used (mean): %.1f / %.1f\n",
		cleared.mean(func(r rogue.BotRun) int { return r.Heals }), died.mean(func(r rogue.BotRun) int { return r.Heals }))
}

// summarizeRisks prints the deaths by monsters by the chance of dying
// the bot reckoned at the last choice: a risk taken, or a surprise.
func summarizeRisks(w io.Writer, died runs) {
	var monster runs
	for _, r := range died {
		if r.Cause == "monster" {
			monster = append(monster, r)
		}
	}
	fmt.Fprintf(w, "deaths by monsters (%d), by the chance of dying the bot reckoned: at the start of the last fight / at the last choice\n", len(monster))
	for _, b := range []struct {
		name string
		in   func(float64) bool
	}{
		{"no enemy next (surprise)", func(p float64) bool { return p == 0 }},
		{"below 5%", func(p float64) bool { return p > 0 && p < 0.05 }},
		{"5-20%", func(p float64) bool { return p >= 0.05 && p < 0.20 }},
		{"20-50%", func(p float64) bool { return p >= 0.20 && p < 0.50 }},
		{"50% or more", func(p float64) bool { return p >= 0.50 }},
	} {
		start := monster.count(func(r rogue.BotRun) bool { return b.in(r.FightRisk) })
		last := monster.count(func(r rogue.BotRun) bool { return b.in(r.Risk) })
		fmt.Fprintf(w, "  %-26s %3d / %3d\n", b.name, start, last)
	}
}

// summarizeLastUsed prints the items used on the last floors before a
// death, and the deaths with none used.
func summarizeLastUsed(w io.Writer, died runs) {
	fmt.Fprintf(w, "items used on the last %d floors before a death (mean)\n", lastFloors)
	for _, c := range rogue.Categories() {
		u := died.mean(func(r rogue.BotRun) int {
			n := 0
			for _, f := range lastFloorsOf(r) {
				n += f.Used[c]
			}
			return n
		})
		if u > 0 {
			fmt.Fprintf(w, "  %-6s %4.1f\n", c, u)
		}
	}
	none := died.count(func(r rogue.BotRun) bool {
		n := 0
		for _, f := range lastFloorsOf(r) {
			n += answers(f.Used)
		}
		return n == 0
	})
	fmt.Fprintf(w, "  deaths with no answer used on them: %d of %d\n", none, len(died))
}

// lastFloorsOf are the last lastFloors floors of the run r.
func lastFloorsOf(r rogue.BotRun) []rogue.BotFloor {
	return r.Floors[max(len(r.Floors)-lastFloors, 0):]
}

// top returns the n keys of m with the largest counts.
func top(m map[string]int, n int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys[:min(n, len(keys))]
}

// printBlows prints, for each floor, the player of the runs rs on
// arriving there (the mean level, max HP, attack and defense) and, by the
// mean damage and the hit rates, against the monsters of the floor
// weighted by how often they appear: the player's blows to kill one
// (kill), the turns of one's attacks to kill the player from its max HP
// (die), the share of the max HP one costs (kill / die, a percent), and
// the worst kind by that share. It leaves out the special abilities
// (breath, critical blows, rage...): only the blows.
func printBlows(w io.Writer, d *rogue.Dungeon, s rogue.BotStyle, rs []rogue.BotRun) {
	r := d.Rules
	fmt.Fprintf(w, "bot %v\n", s)
	fmt.Fprintln(w, "floor\treached\tlevel\tmaxhp\tatk\tdef\tkill\tdie\tcost%\tworst\tworst_cost%")
	for f := 1; f <= d.Floors; f++ {
		var n, level, maxHP, atk, def float64
		for _, run := range rs {
			for _, fl := range run.Floors {
				if fl.Depth == f {
					n++
					level += float64(fl.Level)
					maxHP += float64(fl.MaxHP)
					atk += float64(fl.Attack)
					def += float64(fl.Defense)
					break
				}
			}
		}
		if n == 0 {
			continue
		}
		level, maxHP, atk, def = level/n, maxHP/n, atk/n, def/n
		defs, weights := d.FloorMonsters(f)
		var sum, kill, die, cost, worstCost float64
		worst := "-"
		for i, m := range defs {
			k := math.Ceil(float64(m.HP)/rogue.MeanDamage(int(atk+0.5), m.Defense, r.DefenseK)) / (float64(r.PlayerHitRate) / 100)
			dd := math.Ceil(maxHP/rogue.MeanDamage(m.Attack, int(def+0.5), r.DefenseK)) / (float64(r.MonsterHitRate) / 100 * m.Attacks())
			if m.Attack == 0 {
				dd = math.Inf(1)
			}
			c := k / dd * 100
			wt := float64(weights[i])
			sum += wt
			kill += wt * k
			if !math.IsInf(dd, 1) {
				die += wt * dd
			}
			cost += wt * c
			if c > worstCost {
				worstCost, worst = c, m.Name
			}
		}
		fmt.Fprintf(w, "%d\t%.0f\t%.1f\t%.0f\t%.1f\t%.1f\t%.1f\t%.1f\t%.1f\t%s\t%.1f\n",
			f, n, level, maxHP, atk, def, kill/sum, die/sum, cost/sum, worst, worstCost)
	}
}

// printHands prints, for each item a bot may use in a fight, of the
// fights with a danger of the runs rs: those it would have answered (left
// a chance of dying below what the bot accepts) had the bot held it
// known, the deaths it would have saved so, how much it lowered the
// chance of dying (a mean over the fights), and how often the bot held it (known or not) at the
// fights it died in. The items that answer the most deaths first.
func printHands(w io.Writer, d *rogue.Dungeon, s rogue.BotStyle, rs []rogue.BotRun) {
	type row struct {
		def                 *rogue.ItemDef
		enough, saved, held int
		lowered             float64
	}
	rows := map[string]*row{}
	var fights, deaths int
	for _, r := range rs {
		for _, f := range r.Hands {
			fights++
			if f.Died {
				deaths++
			}
			for id, best := range f.Best {
				x := rows[id]
				if x == nil {
					x = &row{def: d.Item(id)}
					rows[id] = x
				}
				x.lowered += max(f.Fight-best, 0)
				ok := best < f.Risk
				if ok {
					x.enough++
				}
				if f.Died {
					if ok {
						x.saved++
					}
					if f.Held[id] {
						x.held++
					}
				}
			}
		}
	}
	list := make([]*row, 0, len(rows))
	for _, x := range rows {
		if x.def != nil {
			list = append(list, x)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.saved != b.saved {
			return a.saved > b.saved
		}
		if a.enough != b.enough {
			return a.enough > b.enough
		}
		return a.def.ID < b.def.ID
	})
	fmt.Fprintf(w, "== %s, bot %s, %d runs: %d fights with a danger, %d of them deaths\n", d.Name, s, len(rs), fights, deaths)
	fmt.Fprintln(w, "item\tcategory\tanswered (of fights)\tsaved (of deaths)\tlowered (mean)\theld at deaths")
	pct := func(n, of int) string {
		if of == 0 {
			return "-"
		}
		return fmt.Sprintf("%d (%.0f%%)", n, 100*float64(n)/float64(of))
	}
	for _, x := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%.2f\t%s\n", x.def.Name, x.def.Category, pct(x.enough, fights), pct(x.saved, deaths), x.lowered/float64(max(fights, 1)), pct(x.held, deaths))
	}
	printDecks(w, d, rs)
	printBigHouses(w, d, rs)
	printWeaker(w, rs)
	printLeft(w, rs)
	printSwaps(w, rs)
	printProbes(w, rs)
	printFoes(w, rs)
}

// printDecks prints how the score of the deck carried on arriving on a
// floor (rogue.DeckPool, of the fights of rs) goes with what came of the
// floor: by bands of 10 floors, the mean score on the floors the bot died
// on and on those it went on from, of the items only and with the HP and
// the gear; and the share it died on by the score with them (below 1
// fight answered in a row, 1 to 3, 3 or more). Before them, what more
// HP, attack or defense would have answered of the fights.
func printDecks(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	printNeeds(w, rs)
	defer printJudgements(w, d, rs)
	defer printDeckSpread(w, rs)
	pool := rogue.NewDeckPool(rs)
	rng := rand.New(rand.NewPCG(1, 2))
	type band struct {
		died, lived int
		// The sums of the scores, of the items only and with the gear.
		diedSum, livedSum [2]float64
		by                [3][2]int // by score with the gear: floors, died
	}
	bands := map[int]*band{}
	most := 0
	for _, r := range rs {
		for _, f := range r.Floors {
			hand := rogue.DeckHand{Cards: f.Hand, Depth: f.Depth, MaxHP: f.MaxHP, Attack: f.Attack, Defense: f.Defense, HP: f.HP, Regen: f.Regen}
			items := pool.Score(hand, 300, rng)
			hand.Gear = true
			s := pool.Score(hand, 300, rng)
			k := (f.Depth - 1) / 10
			most = max(most, k)
			b := bands[k]
			if b == nil {
				b = &band{}
				bands[k] = b
			}
			died := !r.Cleared && r.Cause == "monster" && r.Depth == f.Depth
			j := 0
			switch {
			case s >= 3:
				j = 2
			case s >= 1:
				j = 1
			}
			b.by[j][0]++
			if died {
				b.died++
				b.diedSum[0] += items
				b.diedSum[1] += s
				b.by[j][1]++
			} else {
				b.lived++
				b.livedSum[0] += items
				b.livedSum[1] += s
			}
		}
	}
	rate := func(c [2]int) string {
		if c[0] == 0 {
			return "-"
		}
		return fmt.Sprintf("%.1f%% of %d", 100*float64(c[1])/float64(c[0]), c[0])
	}
	mean := func(sum float64, n int) string {
		if n == 0 {
			return "-"
		}
		return fmt.Sprintf("%.2f", sum/float64(n))
	}
	fmt.Fprintln(w, "\nfloors\titems: died on it\twent on\twith HP, gear: died on it\twent on\tdied (with), score <1\t1-3\t3+")
	for k := 0; k <= most; k++ {
		b := bands[k]
		if b == nil {
			continue
		}
		fmt.Fprintf(w, "%d-%dF\t%s (%d)\t%s (%d)\t%s\t%s\t%s\t%s\t%s\n", 10*k+1, 10*k+10,
			mean(b.diedSum[0], b.died), b.died, mean(b.livedSum[0], b.lived), b.lived,
			mean(b.diedSum[1], b.died), mean(b.livedSum[1], b.lived), rate(b.by[0]), rate(b.by[1]), rate(b.by[2]))
	}
}

// printNeeds prints, of the fights with a danger of rs and of the deaths
// in them, the share that so much more HP, attack or defense would have
// answered, fighting on (as cards: what the HP and the gear are worth).
func printNeeds(w io.Writer, rs []rogue.BotRun) {
	steps := []int{1, 2, 3, 5, 10, 20, 50}
	var fights, deaths int
	type count struct{ fights, deaths int }
	need := map[string][]count{"HP": make([]count, len(steps)), "attack": make([]count, len(steps)), "defense": make([]count, len(steps))}
	for _, r := range rs {
		for _, f := range r.Hands {
			fights++
			if f.Died {
				deaths++
			}
			for name, n := range map[string]int{"HP": f.NeedHP, "attack": f.NeedAttack, "defense": f.NeedDefense} {
				for i, s := range steps {
					if n > 0 && n <= s {
						need[name][i].fights++
						if f.Died {
							need[name][i].deaths++
						}
					}
				}
			}
		}
	}
	fmt.Fprint(w, "\nanswered by more (fights / deaths)")
	for _, s := range steps {
		fmt.Fprintf(w, "\t+%d", s)
	}
	fmt.Fprintln(w)
	for _, name := range []string{"HP", "attack", "defense"} {
		fmt.Fprint(w, name)
		for _, c := range need[name] {
			fmt.Fprintf(w, "\t%.0f%% / %.0f%%", 100*float64(c.fights)/float64(max(fights, 1)), 100*float64(c.deaths)/float64(max(deaths, 1)))
		}
		fmt.Fprintln(w)
	}
}

// printJudgements prints the fights of rs scored at their first moment
// (the hand and the HP then, rogue.FightHand): by bands of 10 floors, of
// the fights the bot died in and of those it lived through, how many were
// against many enemies (HandFight.Many), and the mean scores against all,
// against one or two and against many (Shougo 2026-12-07: a deck needs
// both kinds of cards); and the deaths of the highest scores, the hand
// that should have won (a high score and a death is a bad judgement), to
// look at in their runs.
func printJudgements(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	pool := rogue.NewDeckPool(rs)
	rng := rand.New(rand.NewPCG(3, 4))
	type death struct {
		seed  string
		f     rogue.HandFight
		score float64
	}
	var deaths []death
	// By band, died (0) or lived (1): fights, against many, and the sums
	// of the scores against all, one, many.
	type sums struct {
		fights, many int
		score        [3]float64
	}
	bands := map[int]*[2]sums{}
	most := 0
	for _, r := range rs {
		for _, f := range r.Hands {
			hand := rogue.FightHand(f)
			var sc [3]float64
			for i, against := range []int{rogue.AgainstAll, rogue.AgainstOne, rogue.AgainstMany} {
				hand.Against = against
				sc[i] = pool.Score(hand, 300, rng)
			}
			k := (f.Depth - 1) / 10
			most = max(most, k)
			b := bands[k]
			if b == nil {
				b = &[2]sums{}
				bands[k] = b
			}
			j := 1
			if f.Died {
				j = 0
				deaths = append(deaths, death{r.Seed, f, sc[0]})
			}
			b[j].fights++
			if f.Many() {
				b[j].many++
			}
			for i := range sc {
				b[j].score[i] += sc[i]
			}
		}
	}
	fmt.Fprintln(w, "\nfights by the score at their start\tdied in: fights, against many\tscore all / one / many\tlived through: fights, against many\tscore all / one / many")
	for k := 0; k <= most; k++ {
		b := bands[k]
		if b == nil {
			continue
		}
		fmt.Fprintf(w, "%d-%dF", 10*k+1, 10*k+10)
		for _, x := range b {
			n := float64(max(x.fights, 1))
			fmt.Fprintf(w, "\t%d, %.0f%%\t%.2f / %.2f / %.2f", x.fights, 100*float64(x.many)/n, x.score[0]/n, x.score[1]/n, x.score[2]/n)
		}
		fmt.Fprintln(w)
	}
	slices.SortFunc(deaths, func(a, b death) int { return cmp.Compare(b.score, a.score) })
	fmt.Fprintln(w, "\ndeaths of the highest scores\tseed\tfloor\tHP\tchance of dying\tagainst\thand")
	for _, x := range deaths[:min(len(deaths), 10)] {
		against := fmt.Sprintf("%d", x.f.Foes)
		if x.f.House {
			against += " (house)"
		}
		fmt.Fprintf(w, "%.2f\t%s\t%dF\t%d/%d\t%.2f\t%s\t%s\n", x.score, x.seed, x.f.Depth, x.f.HP, x.f.MaxHP, x.f.Fight, against, handNames(d, x.f.Cards))
	}
}

// handNames names the cards of a hand: an item not identified as 未識別.
func handNames(d *rogue.Dungeon, cards []rogue.DeckCard) string {
	var names []string
	for _, c := range cards {
		switch {
		case len(c.Kinds) != 1:
			names = append(names, "未識別")
		case d.Item(c.Kinds[0]) != nil:
			name := d.Item(c.Kinds[0]).Name
			if c.Uses > 1 {
				name += fmt.Sprintf("[%d]", c.Uses)
			}
			names = append(names, name)
		}
	}
	return strings.Join(names, " ")
}

// judgeReplay prints the fights with a danger of the run of the replay
// at path (rogue.JudgeReplay), each with the score of the hand at its
// start, and how it ranks among the fights of n runs of the careful bot
// on the dungeon near its floor: a high one in a fight the run ended in
// is a bad judgement (Shougo 2026-12-07).
func judgeReplay(w io.Writer, path, seed string, n, jobs int) error {
	rp, err := rogue.ReadReplay(path)
	if err != nil {
		return err
	}
	base, d, err := rogue.ReplayDungeons(rp)
	if err != nil {
		return err
	}
	fights, err := rogue.JudgeReplay(rp, base)
	if err != nil {
		return err
	}
	rs, err := play(d, rogue.BotCareful, seed, n, 50000, jobs, func(b *rogue.Bot) { b.Hands = true })
	if err != nil {
		return err
	}
	pool := rogue.NewDeckPool(rs)
	rng := rand.New(rand.NewPCG(5, 6))
	// The scores of the bots' fights, by floor.
	bots := map[int][]float64{}
	for _, r := range rs {
		for _, f := range r.Hands {
			bots[f.Depth] = append(bots[f.Depth], pool.Score(rogue.FightHand(f), 200, rng))
		}
	}
	fmt.Fprintf(w, "== %s, %d fights with a danger (the careful bot's reckoning), against %d runs of the careful bot\n", d.Name, len(fights), n)
	fmt.Fprintln(w, "floor\tlast turn\tHP\tchance of dying\tscore\tabove the bots'\tdied\thand")
	for _, f := range fights {
		s := pool.Score(rogue.FightHand(f), 300, rng)
		var near []float64
		for depth := f.Depth - 2; depth <= f.Depth+2; depth++ {
			near = append(near, bots[depth]...)
		}
		below := 0
		for _, x := range near {
			if x < s {
				below++
			}
		}
		rank := "-"
		if len(near) > 0 {
			rank = fmt.Sprintf("%.0f%%", 100*float64(below)/float64(len(near)))
		}
		died := ""
		if f.Died {
			died = "died"
		}
		fmt.Fprintf(w, "%dF\t%d\t%d/%d\t%.2f\t%.2f\t%s\t%s\t%s\n", f.Depth, f.Turn(), f.HP, f.MaxHP, f.Fight, s, rank, died, handNames(d, f.Cards))
	}
	return nil
}

// printBigHouses prints, of the runs rs, the floors of one big room that
// is a monster house (BotFloor.BigHouse) and the deaths on them, by
// whether the bot carried a scroll for the whole room on arriving (全滅,
// sleep, confusion: known, or one of the kinds of one not identified) and
// by what it did there (leaveBigHouse: read one, walked round the monsters
// asleep): what answer A did (Shougo 2026-12-07).
func printBigHouses(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	roomCard := func(c rogue.DeckCard) (known, maybe bool) {
		for _, id := range c.Kinds {
			def := d.Item(id)
			if def == nil || def.Category != rogue.CategoryScroll {
				continue
			}
			switch def.Effect {
			case rogue.EffectWipe, rogue.Effect(rogue.MagicSleep), rogue.Effect(rogue.MagicConfuse):
				if len(c.Kinds) == 1 {
					return true, true
				}
				maybe = true
			}
		}
		return false, maybe
	}
	type count struct{ floors, died int }
	var byCard [3]count // known, maybe (not identified), none
	var byDid [4]count  // read, detour only, both, neither
	for _, r := range rs {
		for _, f := range r.Floors {
			if !f.BigHouse {
				continue
			}
			died := !r.Cleared && r.Cause == "monster" && r.Depth == f.Depth
			c := 2
			for _, card := range f.Hand {
				known, maybe := roomCard(card)
				if known {
					c = 0
					break
				}
				if maybe {
					c = 1
				}
			}
			did := 3
			switch {
			case f.RoomReads > 0 && f.Detours > 0:
				did = 2
			case f.RoomReads > 0:
				did = 0
			case f.Detours > 0:
				did = 1
			}
			for _, x := range []*count{&byCard[c], &byDid[did]} {
				x.floors++
				if died {
					x.died++
				}
			}
		}
	}
	rate := func(c count) string {
		if c.floors == 0 {
			return "-"
		}
		return fmt.Sprintf("%d of %d (%.0f%%)", c.died, c.floors, 100*float64(c.died)/float64(c.floors))
	}
	fmt.Fprintln(w, "\nbig monster houses: died on them\tby a scroll for the whole room: known\tnot identified\tnone\tby what it did: read one\twalked round only\tboth\tneither")
	fmt.Fprintf(w, "floors\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", rate(byCard[0]), rate(byCard[1]), rate(byCard[2]), rate(byDid[0]), rate(byDid[1]), rate(byDid[2]), rate(byDid[3]))
}

// printWeaker prints, by bands of 10 floors, the mean score of the deck
// carried on arriving (with the HP and the gear), and with 1 and 3 less
// strength (BotFloor.Weaker): what a monster lowering the strength takes
// away (Shougo 2026-12-07).
func printWeaker(w io.Writer, rs []rogue.BotRun) {
	pool := rogue.NewDeckPool(rs)
	type band struct {
		floors   int
		strength float64
		score    [3]float64
	}
	bands := map[int]*band{}
	most := 0
	for _, r := range rs {
		for _, f := range r.Floors {
			k := (f.Depth - 1) / 10
			most = max(most, k)
			b := bands[k]
			if b == nil {
				b = &band{}
				bands[k] = b
			}
			b.floors++
			b.strength += float64(f.Strength)
			for i, attack := range []int{f.Attack, f.Weaker[0], f.Weaker[1]} {
				hand := rogue.DeckHand{Cards: f.Hand, Depth: f.Depth, MaxHP: f.MaxHP, Attack: attack, Defense: f.Defense, Gear: true, HP: f.HP, Regen: f.Regen}
				// (The same draws for the three.)
				b.score[i] += pool.Score(hand, 300, rand.New(rand.NewPCG(uint64(f.Depth), 9)))
			}
		}
	}
	fmt.Fprintln(w, "\nfloors\tstrength (mean)\tscore on arriving\twith 1 less strength\twith 3 less")
	for k := 0; k <= most; k++ {
		b := bands[k]
		if b == nil {
			continue
		}
		n := float64(b.floors)
		fmt.Fprintf(w, "%d-%dF\t%.1f\t%.2f\t%.2f (%+.2f)\t%.2f (%+.2f)\n", 10*k+1, 10*k+10, b.strength/n, b.score[0]/n,
			b.score[1]/n, (b.score[1]-b.score[0])/n, b.score[2]/n, (b.score[2]-b.score[0])/n)
	}
}

// printLeft prints, by bands of 5 floors, the trades of an item carried
// for one on the floor per floor, and the items the bot saw and left on
// leaving a floor per floor, by category, with its inventory full or not,
// and its fullness then (Shougo 2026-12-07: does it take the items on
// the first floors, the food enough?).
func printLeft(w io.Writer, rs []rogue.BotRun) {
	cats := []rogue.Category{rogue.CategoryWeapon, rogue.CategoryShield, rogue.CategoryBracelet, rogue.CategoryGrass, rogue.CategoryScroll, rogue.CategoryStaff, rogue.CategoryPot, rogue.CategoryFood, rogue.CategoryArrow}
	type band struct {
		floors, full, trades, fullness int
		left                           map[rogue.Category][2]int // not full, full
	}
	bands := map[int]*band{}
	most := 0
	for _, r := range rs {
		for _, f := range r.Floors {
			if f.Left == nil {
				continue
			}
			k := (f.Depth - 1) / 5
			most = max(most, k)
			b := bands[k]
			if b == nil {
				b = &band{left: map[rogue.Category][2]int{}}
				bands[k] = b
			}
			b.floors++
			b.trades += f.Trades
			b.fullness += f.Fullness
			j := 0
			if f.LeftFull {
				b.full++
				j = 1
			}
			for c, n := range f.Left {
				x := b.left[c]
				x[j] += n
				b.left[c] = x
			}
		}
	}
	fmt.Fprint(w, "\nfloors\tleft full\ttrades\tfullness")
	for _, c := range cats {
		fmt.Fprintf(w, "\t%s", c)
	}
	fmt.Fprintln(w, "\t(items seen and left per floor: room left / full)")
	for k := 0; k <= most; k++ {
		b := bands[k]
		if b == nil {
			continue
		}
		n := float64(b.floors)
		fmt.Fprintf(w, "%d-%dF\t%.0f%%\t%.2f\t%.0f", 5*k+1, 5*k+5, 100*float64(b.full)/n, float64(b.trades)/n, float64(b.fullness)/n)
		for _, c := range cats {
			x := b.left[c]
			fmt.Fprintf(w, "\t%.2f / %.2f", float64(x[0])/n, float64(x[1])/n)
		}
		fmt.Fprintln(w)
	}
}

// printSwaps prints what the bots gave for what in the trades (rogue.Trade;
// Shougo 2026-12-07: what do they swap?): by category, then the kinds
// most traded, by bands of 10 floors.
func printSwaps(w io.Writer, rs []rogue.BotRun) {
	type key struct{ gave, took string }
	cats, kinds := map[int]map[key]int{}, map[int]map[key]int{}
	n := map[int]int{}
	// foodGiven counts the trades of food by the food carried (0: all).
	var foodGiven [10][6]int
	var fullSum [10]int
	// herbForScroll counts the grasses of healing given for a scroll not
	// known (Shougo 2026-12-07: the deck's score took them for more);
	// back the trades that took back what the one before on the floor
	// gave, giving what it took (Shougo 2026-12-08: DeckTrade swapped
	// two items back and forth).
	var herbForScroll, back [10]int
	for _, r := range rs {
		for _, f := range r.Floors {
			k := (f.Depth - 1) / 10
			if cats[k] == nil {
				cats[k], kinds[k] = map[key]int{}, map[key]int{}
			}
			for i, t := range f.Swaps {
				if i > 0 && f.Swaps[i-1].Gave == t.Took && f.Swaps[i-1].Took == t.Gave {
					back[k]++
				}
				if t.GaveCat == rogue.CategoryGrass && t.Gave == "薬草" && t.TookCat == rogue.CategoryScroll && strings.HasSuffix(t.Took, "?") {
					herbForScroll[k]++
				}
				if t.GaveCat == rogue.CategoryFood {
					foodGiven[k][min(t.Food, 5)]++
					foodGiven[k][0]++
					fullSum[k] += t.Fullness
				}
				n[k]++
				kinds[k][key{t.Gave, t.Took}]++
				cats[k][key{string(t.GaveCat), string(t.TookCat)}]++
			}
		}
	}
	fmt.Fprintln(w, "\nswaps (gave → took), by 10 floors: the most of each, by category and by kind, and the food given")
	for k := 0; k < 10; k++ {
		if n[k] == 0 {
			continue
		}
		fmt.Fprintf(w, "  %d-%dF: %d swaps\n", k*10+1, k*10+10, n[k])
		for _, m := range []map[key]int{cats[k], kinds[k]} {
			ks := make([]key, 0, len(m))
			for x := range m {
				ks = append(ks, x)
			}
			sort.Slice(ks, func(i, j int) bool {
				if m[ks[i]] != m[ks[j]] {
					return m[ks[i]] > m[ks[j]]
				}
				return ks[i].gave+ks[i].took < ks[j].gave+ks[j].took
			})
			fmt.Fprint(w, "   ")
			for i, x := range ks {
				if i == 12 {
					break
				}
				fmt.Fprintf(w, " %s→%s %d", x.gave, x.took, m[x])
			}
			fmt.Fprintln(w)
		}
		fmt.Fprint(w, "    food given, by the food carried:")
		for f := 1; f <= 5; f++ {
			label := fmt.Sprint(f)
			if f == 5 {
				label = "5+"
			}
			fmt.Fprintf(w, " %s: %d", label, foodGiven[k][f])
		}
		fmt.Fprintf(w, "; fullness then, mean %.0f%%\n", float64(fullSum[k])/float64(max(foodGiven[k][0], 1)))
		fmt.Fprintf(w, "    薬草 given for a scroll not known: %d; taken back: %d\n", herbForScroll[k], back[k])
	}
}

// printProbes prints the pots the bots tried (rogue.PotProbe), by how
// they chose what went in: how many a run, and the kinds of pot tried
// and of what went in, the most of each.
func printProbes(w io.Writer, rs []rogue.BotRun) {
	type tally struct {
		n          int
		pots, fuel map[string]int
		// The sums of the chance of healing the bot saw, of the pots of
		// healing and of the others, and how many of the first.
		heal, other float64
		heals       int
	}
	by := map[string]*tally{}
	var hows []string
	for _, r := range rs {
		for _, f := range r.Floors {
			for _, p := range f.Probes {
				t := by[p.How]
				if t == nil {
					t = &tally{pots: map[string]int{}, fuel: map[string]int{}}
					by[p.How] = t
					hows = append(hows, p.How)
				}
				t.n++
				if strings.Contains(p.Pot, "回復") {
					t.heal += p.Heal
					t.heals++
				} else {
					t.other += p.Heal
				}
				t.pots[p.Pot]++
				t.fuel[p.Fuel]++
			}
		}
	}
	sort.Slice(hows, func(i, j int) bool { return by[hows[i]].n > by[hows[j]].n })
	fmt.Fprintf(w, "\npots tried, by what went in (%d runs)\n", len(rs))
	top := func(m map[string]int, n int) string {
		ks := make([]string, 0, len(m))
		for k := range m {
			ks = append(ks, k)
		}
		sort.Slice(ks, func(i, j int) bool {
			if m[ks[i]] != m[ks[j]] {
				return m[ks[i]] > m[ks[j]]
			}
			return ks[i] < ks[j]
		})
		s := ""
		for i, k := range ks {
			if i == 6 {
				break
			}
			s += fmt.Sprintf(" %s %d%%", k, m[k]*100/n)
		}
		return s
	}
	for _, h := range hows {
		t := by[h]
		fmt.Fprintf(w, "  %s: %d (%.2f a run); the chance of healing seen, mean: of healing %.0f%%, others %.0f%%\n    pots:%s\n    in:%s\n", h, t.n, float64(t.n)/float64(len(rs)),
			100*t.heal/float64(max(t.heals, 1)), 100*t.other/float64(max(t.n-t.heals, 1)), top(t.pots, t.n), top(t.fuel, t.n))
	}
}

// printFoes prints the fights with a danger, and the share died in, by
// how many enemies they were against at most at a moment: all those
// reckoned with (Foes: coming from as far as 5 tiles, and from afar),
// within 2 tiles (Close), next to the player (Near); and by a house
// (Shougo 2026-12-08: where to cut "against many").
func printFoes(w io.Writer, rs []rogue.BotRun) {
	type row struct{ n, died int }
	counts := map[string]*[7]row{"foes": {}, "close": {}, "near": {}}
	var house, other row
	all := 0
	for _, r := range rs {
		for _, f := range r.Hands {
			died := f.Died
			all++
			for k, c := range map[string]int{"foes": f.Foes, "close": f.Close, "near": f.Near} {
				x := &counts[k][min(c, 6)]
				x.n++
				if died {
					x.died++
				}
			}
			h := &other
			if f.House {
				h = &house
			}
			h.n++
			if died {
				h.died++
			}
		}
	}
	fmt.Fprintf(w, "\nfights with a danger by the enemies at a moment, at most: fights (share), died in\n")
	fmt.Fprintf(w, "enemies")
	for c := range 7 {
		label := fmt.Sprint(c)
		if c == 6 {
			label = "6+"
		}
		fmt.Fprintf(w, "\t%s", label)
	}
	fmt.Fprintln(w)
	for _, k := range []string{"foes", "close", "near"} {
		fmt.Fprint(w, k)
		for _, x := range counts[k] {
			fmt.Fprintf(w, "\t%d (%.0f%%) %.1f%%", x.n, 100*float64(x.n)/float64(max(all, 1)), 100*float64(x.died)/float64(max(x.n, 1)))
		}
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "house\t%d, died in %.1f%%; not %d, %.1f%%\n", house.n, 100*float64(house.died)/float64(max(house.n, 1)), other.n, 100*float64(other.died)/float64(max(other.n, 1)))
}

// deckCap is how many fights in a row analyze counts a hand's score to
// (analyze -deckcap; DeckHand.Cap: the bots count 10).
var deckCap = flag.Int("deckcap", 50, "the most fights in a row the score of a hand counts, in what analyze prints (the bots count 10)")

// printDeckSpread prints the scores of the hands on arriving on the
// floors, with the HP and the gear (Shougo 2026-12-08: do they stop at
// the cap, and does a better shield score more?): by 10 floors, the mean
// to 10 fights and to deckcap, and the share at either; and by the
// upgrade value of the shield worn, the mean to deckcap, with the HP of a
// fight by the hand's defense and attack (DeckHand.DefenseK) and without.
func printDeckSpread(w io.Writer, rs []rogue.BotRun) {
	pool := rogue.NewDeckPool(rs)
	rng := rand.New(rand.NewPCG(3, 4))
	type band struct {
		n            int
		ten, big     float64
		atTen, atBig int
		shield       [4]struct {
			n             int
			with, without float64
		}
	}
	bands := map[int]*band{}
	most := 0
	group := func(up int) int {
		switch {
		case up <= 0:
			return 0
		case up <= 3:
			return 1
		case up <= 6:
			return 2
		}
		return 3
	}
	for _, r := range rs {
		for _, f := range r.Floors {
			hand := rogue.DeckHand{Cards: f.Hand, Depth: f.Depth, MaxHP: f.MaxHP, Attack: f.Attack, Defense: f.Defense, Gear: true, HP: f.HP, Regen: f.Regen, DefenseK: f.DefenseK, Cap: 10}
			ten := pool.Score(hand, 100, rng)
			hand.Cap = *deckCap
			big := pool.Score(hand, 100, rng)
			hand.DefenseK = 0
			without := pool.Score(hand, 100, rng)
			k := (f.Depth - 1) / 10
			most = max(most, k)
			b := bands[k]
			if b == nil {
				b = &band{}
				bands[k] = b
			}
			b.n++
			b.ten += ten
			b.big += big
			if ten >= 9.99 {
				b.atTen++
			}
			if big >= float64(*deckCap)-0.01 {
				b.atBig++
			}
			s := &b.shield[group(f.Shield)]
			s.n++
			s.with += big
			s.without += without
		}
	}
	fmt.Fprintf(w, "\nhands on arriving, with the HP and the gear: the mean score to 10 fights and to %d, the share of hands at 10 and at %d; by the shield's upgrade value (none or <=0, 1-3, 4-6, 7+), the mean to %d with the HP of a fight by the hand's defense and attack / as the fight took it, and how many\n", *deckCap, *deckCap, *deckCap)
	for k := 0; k <= most; k++ {
		b := bands[k]
		if b == nil || b.n == 0 {
			continue
		}
		fmt.Fprintf(w, "%d-%dF\t%.2f / %.2f\t%.0f%% / %.0f%%", 10*k+1, 10*k+10, b.ten/float64(b.n), b.big/float64(b.n), 100*float64(b.atTen)/float64(b.n), 100*float64(b.atBig)/float64(b.n))
		for _, s := range b.shield {
			if s.n == 0 {
				fmt.Fprint(w, "\t-")
				continue
			}
			fmt.Fprintf(w, "\t%.2f / %.2f (%d)", s.with/float64(s.n), s.without/float64(s.n), s.n)
		}
		fmt.Fprintln(w)
	}
}

// printGround prints how the scores of the hands on arriving on a floor
// tell the deaths on it (Shougo 2026-12-08: the ground of a4, before the
// score is used to judge a human's run or DeckTrade): scored on the rates
// of the deck of the dungeon (deckrates/, written from the runs of other
// seeds), to 10 fights (as the bots) and to -deckcap; by 10 floors, the
// mean score of the floors died on and of the others, the chance that a
// floor lived through scores more than one died on (AUC: 0.5 tells
// nothing, 1 all), and the share of deaths by the band of the score.
func printGround(w io.Writer, d *rogue.Dungeon, rs []rogue.BotRun) {
	rates := d.DeckRates()
	if rates == nil {
		fmt.Fprintf(w, "%s has no rates of the deck\n", d.ID)
		return
	}
	rng := rand.New(rand.NewPCG(7, 8))
	type floor struct {
		depth     int
		ten, big  float64
		died, mon bool
		// cards, defense, hp: simpler measures, to weigh the score
		// against: the uses of the cards, the defense, the HP a share
		// of the max.
		cards, defense, hp float64
	}
	var fs []floor
	for _, r := range rs {
		for i, f := range r.Floors {
			hand := rogue.DeckHand{Cards: f.Hand, Depth: f.Depth, MaxHP: f.MaxHP, Attack: f.Attack, Defense: f.Defense, Gear: true, HP: f.HP, Regen: f.Regen, DefenseK: f.DefenseK, Cap: 10}
			ten := rates.Pool.Score(hand, 100, rng)
			hand.Cap = *deckCap
			big := rates.Pool.Score(hand, 100, rng)
			died := i == len(r.Floors)-1 && !r.Cleared
			uses := 0
			for _, c := range f.Hand {
				uses += c.Uses
			}
			fs = append(fs, floor{f.Depth, ten, big, died, died && r.Cause == "monster", float64(uses), float64(f.Defense), float64(f.HP) / float64(max(f.MaxHP, 1))})
		}
	}
	auc := func(fs []floor, score func(floor) float64, dead func(floor) bool) float64 {
		var pairs, wins float64
		for _, a := range fs {
			if !dead(a) {
				continue
			}
			for _, b := range fs {
				if dead(b) {
					continue
				}
				pairs++
				switch sa, sb := score(a), score(b); {
				case sb > sa:
					wins++
				case sb == sa:
					wins += 0.5
				}
			}
		}
		if pairs == 0 {
			return math.NaN()
		}
		return wins / pairs
	}
	ten := func(f floor) float64 { return f.ten }
	big := func(f floor) float64 { return f.big }
	died := func(f floor) bool { return f.died }
	mon := func(f floor) bool { return f.mon }
	most := 0
	for _, f := range fs {
		most = max(most, (f.depth-1)/10)
	}
	fmt.Fprintf(w, "%s, %d runs: the hands on arriving on a floor, scored on the rates of the deck of %s\n", d.Name, len(rs), d.ID)
	fmt.Fprintf(w, "floors\tfloors\tdied on\tby monsters\tscore to %d of the died / of the others\tAUC to 10 / to %d\tAUC of the deaths by monsters, to %d\tAUC of the uses of the cards / the defense / the HP\n", *deckCap, *deckCap, *deckCap)
	bands := []float64{0, 1, 2, 4, 8, 16}
	for k := -1; k <= most; k++ {
		in := fs
		name := "all"
		if k >= 0 {
			in = slices.DeleteFunc(slices.Clone(fs), func(f floor) bool { return (f.depth-1)/10 != k })
			name = fmt.Sprintf("%d-%dF", 10*k+1, 10*k+10)
		}
		if len(in) == 0 {
			continue
		}
		var n, nd, nm int
		var sd, so float64
		for _, f := range in {
			n++
			if f.died {
				nd++
				sd += f.big
			} else {
				so += f.big
			}
			if f.mon {
				nm++
			}
		}
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%.2f / %.2f\t%.2f / %.2f\t%.2f\t%.2f / %.2f / %.2f\n", name, n, nd, nm, sd/float64(max(nd, 1)), so/float64(max(n-nd, 1)),
			auc(in, ten, died), auc(in, big, died), auc(in, big, mon),
			auc(in, func(f floor) float64 { return f.cards }, died), auc(in, func(f floor) float64 { return f.defense }, died), auc(in, func(f floor) float64 { return f.hp }, died))
		var cells []string
		for i, lo := range bands {
			hi := math.Inf(1)
			if i+1 < len(bands) {
				hi = bands[i+1]
			}
			var bn, bd int
			for _, f := range in {
				if f.big >= lo && f.big < hi {
					bn++
					if f.died {
						bd++
					}
				}
			}
			if bn == 0 {
				cells = append(cells, fmt.Sprintf("%g-: -", lo))
				continue
			}
			cells = append(cells, fmt.Sprintf("%g-: %.1f%% of %d", lo, 100*float64(bd)/float64(bn), bn))
		}
		fmt.Fprintf(w, "\tdied on, by the score to %d: %s\n", *deckCap, strings.Join(cells, ", "))
	}
}
