# Learners of the RL bot

Learners for goda-rogue over `cmd/rlenv` (its comment tells the protocol):
Stable-Baselines3 in Python, the runs in one rlenv process side by side.
They are a player to measure the dungeons with, free of the rules of the
bots.

```sh
pip install -r rl/requirements.txt
go build -o rlenv ./cmd/rlenv
python3 rl/train.py --rlenv ./rlenv --algo maskable --steps 1000000 --out runs/maskable
```

- `rogue_env.py`: the runs of rlenv as a `VecEnv` of SB3 (the grid scaled
  into 0..1, the stats, the mask of the actions as `action_masks`).
- `train.py`: PPO (`--algo ppo`, all the actions) or MaskablePPO
  (`--algo maskable`, those of the mask; `--mask-obs` shows the mask to
  PPO among the stats). It trains on the seeds of the prefix `train` and
  measures every `--eval-every` steps on the runs 0 to 99 of the prefix `rl`,
  those of `go run ./cmd/rlenv -baseline random,masked,careful`:
  `eval.csv` and `train.csv` in `--out`.

- `play.py`: plays a model trained by `train.py` on the runs of the seed
  `rl` and keeps their replays (`--out`: `replays/<seed>.replay` and
  `runs.tsv`, a line a run: how it ended, the steps on its last floor and
  the action it did most there). Watch one in Vim with
  `:call goda_rogue#replay('<the replay>')`.

- `classify.py`: reads why the runs ended with a Claude model. `go run
  ./cmd/runsummary -over <replays>` sums up each replay (the floors, the
  last floor turn by turn, the last messages) as a JSON line; classify.py
  sends them to the Claude API (`--workers` at once, or the Message
  Batches API with `--batch`) and
  prints the count of each category and, for the summaries with a label,
  how often the model agrees. Try `--limit 10 --dry-run` first: it counts
  the tokens (free) and tells the cost. Sign in with `ant auth login`, or
  set `ANTHROPIC_API_KEY`.
- `pick.py`: picks a few runs of each category from the answers of
  classify.py, at random, to watch by eye: the reason the model gave and the
  Vim command that plays the replay.

- `llmplay.py`: has a Claude model play over `cmd/llmenv` (the screen as
  text; its comment tells the protocol). Each request carries the rules
  (sections of doc/goda_rogue.txt, cached), the model's own notes, its last
  turns and what it sees; it answers its notes and the actions (several at
  once; llmenv stops them when an enemy comes, the HP goes down or the
  floor changes). `--model` is Opus 5.6 by default, at `--effort low`
  (`--danger-effort medium` in danger): public benchmarks put it well above
  Sonnet 5.6 at low effort, at a higher cost a task. Not measured on this
  game: on gogo 10F (seeds llm 0-2, 2026-12-14) Sonnet 5.5 played about as
  well as Opus 5.5 (cleared 1 of 3, 9.3F on the mean; Opus 2 of 3, 7.3F) at
  about 60% of the cost; `--model claude-sonnet-5-6` is the cheaper way.
  `--dry-run` prints the first turn and its tokens and the cost per 1000
  turns for each model (free). The costs stop at
  `--max-calls` / `--max-cost` per run and `--budget` for all. `--out` gets
  `<n>.jsonl` (each turn: what it saw and answered, tokens, cost),
  `<n>.replay` and `summary.jsonl` (deepest floor, how it ended). Run i of
  `--seed` is run i of `go run ./cmd/analyze -seed`, to compare with the
  careful bot. The prompt has advice of an experienced player (`TIPS`;
  `--no-tips` leaves it out), and `--resume` goes on with runs cut by a
  limit. While they play, each run has a line on the screen (floor, HP,
  turn, requests, cost; `-v` prints every turn instead);
  `go run ./cmd/runsummary <n>.replay` and classify.py read how it died. The status has a memo line (the turns on the floor and
  those rested, to the next wind, and those the fullness lasts): Haiku
  rested 450 turns on 2F of gogo and starved on 3F, its notes saying "eat
  when low".
- Positions (Shougo 2026-12-14, 案5): `go run ./cmd/analyze -dungeon far
  -course 50f -seed rl -runs 400 -positions pos/` writes, for each run the
  careful bot lost, its replay up to the moment it was lost (the first
  danger it answered on that floor, within 100 turns of the end, else 20
  turns before it). `llmplay.py --dungeon far --course 50f --positions pos/
  --reseeds 3` plays each on over 3 other dice (`--limit N`: the first N),
  till the floor is left, the run is over or 300 turns pass, and prints
  how many left the floor alive; `go run ./cmd/analyze -dungeon far -course
  50f -onpositions pos/ -reseeds 3` has the bot play the same tries.

  ```sh
  python3 rl/llmplay.py --runs 1 --dry-run
  python3 rl/llmplay.py --dungeon cave --runs 3 --workers 3 --out runs/llm/try1 -v
  ```

The attack of rlenv faces the enemy next to the player, if one is: a player
turns first, and a step toward an enemy is no attack.
