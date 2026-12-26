"""Has a Claude model play goda-rogue through the API (Shougo 2026-12-14: to
see how it plays, and maybe what the bots miss). Each run is served by the
command llmenv (cmd/llmenv: the screen as text, the actions of the game); each
turn of the model is one request: the rules (the help file's sections, cached),
its own notes, the last turns, and what it sees now. It answers, as JSON, its
notes for the next turn and the actions to do (several
when nothing is going on: llmenv stops them when an enemy comes, the HP goes
down or the floor changes).

    python3 rl/llmplay.py --dungeon cave --runs 2 --out runs/llm/try1
    python3 rl/llmplay.py --runs 1 --dry-run     # the tokens of a turn, free

Run i of --seed plays the floors of run i of `go run ./cmd/analyze -seed`
with the same prefix, to compare with the bots. --out gets, for each run,
<n>.jsonl (every turn: what it saw, what it answered, the tokens, the cost),
<n>.replay (goda_rogue#replay() plays it in Vim) and a line in
summary.jsonl (the deepest floor, how it ended, the turns, the cost).

A run cut by a limit (not over) goes on with --resume (the same --out,
--first and --runs): from its replay, with its notes and last turns.

While they play, a line for each run tells its floor, HP, turn, requests and
cost, renewed every second; -v prints every turn instead.

The costs are bounded: --max-calls and --max-cost end a run, --budget all of
them. Sign in first: `ant auth login`, or set ANTHROPIC_API_KEY.
"""

import argparse
import concurrent.futures
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time

import anthropic

ROOT = pathlib.Path(__file__).resolve().parent.parent

# Dollars per million tokens: input, output, cache read, cache write (5 min).
PRICES = {
    "claude-opus-5-6": (4.0, 20.0, 0.20, 5.0),
    "claude-sonnet-5-6": (2.0, 10.0, 0.10, 2.5),
    "claude-opus-5-5": (4.0, 20.0, 0.20, 5.0),
    "claude-sonnet-5-5": (2.0, 10.0, 0.10, 2.5),
    "claude-haiku-5-5": (0.10, 0.50, 0.01, 0.125),
}

# The models that take the server-side fallback on a refusal.
FALLBACK_MODELS = {"claude-opus-5-6", "claude-sonnet-5-6", "claude-opus-5-5", "claude-sonnet-5-5"}

# The notes a position starts with (--positions), and the turns it is
# played at most (as rogue.positionPlayTurns).
POSITION_NOTES = ("This run starts at a dangerous moment of a run lost by another player. "
                  "Goal now: survive and leave this floor alive (its stairs, or any way down).")
POSITION_TURNS = 300

# The sections of doc/goda_rogue.txt the model reads (the rules and the
# actions).
DOC_SECTIONS = ["playing", "introduction", "actions", "prompts", "mini-map"]

# The actions of the game that make no sense here (they show windows the
# observation already has, or leave the run).
NOT_HERE = {"suspend", "debug", "redraw", "log", "map", "items", "messages", "sights", "bot", "human"}

SCHEMA = {
    "type": "object",
    "properties": {
        "notes": {"type": "string"},
        "actions": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "action": {"type": "string"},
                    "args": {"type": "array", "items": {"type": "string"}},
                },
                "required": ["action", "args"],
                "additionalProperties": False,
            },
        },
    },
    "required": ["notes", "actions"],
    "additionalProperties": False,
}

HARNESS = """You are playing goda-rogue, a roguelike in the spirit of Shiren the \
Wanderer, through a text interface. Your goal: go as deep as you can, and clear \
the dungeon (go down the stairs of its last floor). The game's text is Japanese.

Each turn you get:
- your notes from the last turn (keep there what you want to remember: the \
plan, what unknown items turned out to be, dangers met, ...);
- the last turns: what you did and what happened;
- what you see now: the status lines, the new messages, a mini-map of the floor \
seen with x/y coordinates, the items carried, what is in sight with where it \
is, what you saw before on the floor and do not see now, the places you can \
travel to, and the prompt of the game if one is open.

Answer with JSON: "notes" (your notes for the next turn, under 800 \
characters; they replace the old ones), and "actions", done in order: each {"action": name, "args": [strings]}.

The actions are those of the game (the help below, section ACTIONS): move, \
dash, attack, shoot, turn, wait, stairs, pickup, foot, inventory, choose, \
cancel, back, look, catalog, monsters, name. Not here: """ + ", ".join(sorted(NOT_HERE)) + """ \
(the observation already shows the items, the sights and the messages).
One more action, travel, walks to a tile by the tiles you have seen, around \
the traps found and the items seen, a move at a time: args ["stairs"] or \
["x,y"] (a floor tile of the mini-map, e.g. an unexplored edge from the list). \
It stops when an enemy comes in sight or next to you, the HP goes down, an \
item is picked up, or a prompt opens.

Several actions in one answer save time: a travel then stairs, or a menu \
sequence (inventory, choose the item, choose the command). The game stops the \
rest of them when something happens (an enemy comes in sight, the HP goes \
down, the floor changes), and you see it in the next turn. When enemies are \
near, act one turn at a time. Prompts: the choices are numbered from 0; \
inventory opens the list of the items carried (the order of the list "持ち物"), \
choosing one opens what to do with it. An answer to a prompt must be choose, \
cancel or back (name for a text prompt): any other action closes it.

Attacking: walking into an enemy does not attack; face it (turn with no \
args faces an adjacent enemy, or else the nearest one a shot would reach; or \
turn [direction]) and attack. With several enemies next to you, turn with no \
args goes on to the next of them each time: to keep hitting the same one, \
attack again without turning, or give the direction. The sights \
list gives each enemy's HP, the damage you deal (与) and take (受) with the \
blows to defeat it (発), and 眠っている when it sleeps.

When enemies are next to you, the game takes one turn of your actions at a \
time, and the line DANGER tells how many are next to you and in how many \
turns their blows could bring your HP to 0 (or that they do no damage now); 危険！ on the top line warns \
that an enemy in sight could fell you in its next turn. Then think about \
escaping, healing or an item before trading blows.

Do not linger on a floor: the wind ends the run (see the help). Eat before \
the fullness (満腹) runs out. Rest (wait) to heal when no enemy is around. \
The memo line of the status keeps count for you: the turns on the floor and \
those rested, the turns to the next wind, and about how many turns your \
fullness lasts (the food you carry aside): weigh resting against them.

"""

# Advice of an experienced player, given unless --no-tips (Shougo
# 2026-12-14: the first runs hoarded unknown items and used them only
# when dying; they fought a monster house with the stairs in sight).
TIPS = """Advice from an experienced player:
- Identify by use, early and when it is safe: with no enemy in sight and \
HP not low, drink unknown grasses and read unknown scrolls you picked up \
(most are useful or harmless; you learn the kind for every later one). Do \
not keep them for an emergency: an unknown item in a crisis is a gamble \
(a warp, blindness, confusion). Keep a few known escapes and heals instead.
- Unknown pots: put a junk item in one to learn what it does.
- Try unknown bracelets when a way to lift a curse is at hand. Take off a \
bracelet known to be bad (for example 痛恨: enemies hit you harder).
- Keep room in the inventory: drop junk (spare weaker gear, known useless \
items), so that food and good finds fit.
- Heal before it is too late: drink a known healing grass at about a third \
of the max HP when enemies are on you, not at the last HP.
- Do not fight a crowd. In a monster house, or against several enemies, \
walk to the stairs if they are seen and go down, or use a room-wide scroll \
or a staff; fight in a corridor, one enemy at a time.
- Do not fight what the sights list says you lose to (its blows to defeat \
you are fewer than yours to defeat it): avoid it, or use an item.
- Eat when the fullness is low, but not long before: food is limited.

"""


def doc_text():
    """The sections DOC_SECTIONS of the help file, in its order."""
    lines = (ROOT / "doc" / "goda_rogue.txt").read_text(encoding="utf-8").splitlines()
    out, keep = [], False
    for line in lines:
        m = re.match(r"^[A-Z][A-Z -]+\s+\*goda-rogue-([a-z-]+)\*\s*$", line)
        if m:
            keep = m.group(1) in DOC_SECTIONS
        elif line.startswith("====="):
            continue
        if keep:
            out.append(line)
    return "\n".join(out)


def system_prompt(tips=True):
    return HARNESS + (TIPS if tips else "") + "The help of the game follows.\n\n" + doc_text()


class Env:
    """A run served by llmenv."""

    def __init__(self, binary):
        self.p = subprocess.Popen([binary], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                  text=True, encoding="utf-8", cwd=ROOT)

    def ask(self, req):
        self.p.stdin.write(json.dumps(req, ensure_ascii=False) + "\n")
        self.p.stdin.flush()
        line = self.p.stdout.readline()
        if not line:
            raise RuntimeError("llmenv ended")
        return json.loads(line)

    def close(self):
        self.p.stdin.close()
        self.p.wait()


class Budget:
    """The dollars spent by all the runs, against --budget."""

    def __init__(self, limit):
        self.limit, self.spent, self.lock = limit, 0.0, threading.Lock()

    def add(self, c):
        with self.lock:
            self.spent += c

    def left(self):
        with self.lock:
            return self.limit - self.spent


class Live:
    """The runs being played, a line each on stderr, written over every
    second (Shougo 2026-12-22: without -v nothing showed till a run ended,
    20 minutes and more). Off with -v, which tells every turn; not on a
    terminal, one line a minute."""

    def __init__(self, args, budget):
        self.args, self.budget, self.total = args, budget, 0
        self.on, self.tty = not args.verbose, sys.stderr.isatty()
        self.runs, self.done, self.drawn = {}, 0, 0
        self.start, self.lock, self.stop = time.monotonic(), threading.Lock(), threading.Event()
        self.thread = threading.Thread(target=self.loop, daemon=True)

    def __enter__(self):
        if self.on:
            self.thread.start()
        return self

    def __exit__(self, *_):
        self.stop.set()
        if self.on:
            self.thread.join()
        with self.lock:
            self.clear()

    def loop(self):
        while not self.stop.wait(1 if self.tty else 60):
            with self.lock:
                self.draw()

    def update(self, i, state, calls, spent):
        with self.lock:
            self.runs[i] = (state, calls, spent)

    def ended(self, i, line):
        """The run i is over: its line stays on stdout, above the others."""
        with self.lock:
            self.runs.pop(i, None)
            self.done += 1
            self.clear()
            print(line, flush=True)

    def head(self):
        m, s = divmod(int(time.monotonic() - self.start), 60)
        return (f"{self.done}/{self.total} runs done, {len(self.runs)} at work, {m}m{s:02d}s gone, "
                f"${self.budget.spent:.2f} of ${self.budget.limit:.2f}")

    def line(self, i):
        state, calls, spent = self.runs[i]
        return (f"run {i}: {state['depth']}F of {state.get('floors', '?')}  HP {state['hp']}/{state['max_hp']}  "
                f"turn {state['turn']}  request {calls}/{self.args.max_calls}  ${spent:.2f} of ${self.args.max_cost:.2f}")

    def clear(self):
        if self.drawn:
            print(f"\033[{self.drawn}A\r\033[J", end="", file=sys.stderr, flush=True)
            self.drawn = 0

    def draw(self):
        if not self.tty:
            print("; ".join([self.head()] + [self.line(i) for i in self.runs]), file=sys.stderr, flush=True)
            return
        # (Cut to the screen: a line that wraps could not be written over.)
        size = shutil.get_terminal_size()
        lines = [self.head()] + ["  " + self.line(i) for i in self.runs]
        lines = [x[:size.columns - 1] for x in lines[:max(1, size.lines - 1)]]
        self.clear()
        print("\n".join(lines), file=sys.stderr, flush=True)
        self.drawn = len(lines)


def cost(model, usage):
    p_in, p_out, p_read, p_write = PRICES.get(model, (float("nan"),) * 4)
    read = usage.cache_read_input_tokens or 0
    write = usage.cache_creation_input_tokens or 0
    return (usage.input_tokens * p_in + usage.output_tokens * p_out + read * p_read + write * p_write) / 1e6


def turn_text(notes, history, obs):
    parts = ["== your notes\n" + (notes or "(none)")]
    if history:
        parts.append("== the last turns (oldest first)\n" + "\n".join(history))
    parts.append(obs)
    return "\n\n".join(parts)


def history_line(n, answer, result):
    acts = " ".join(a["action"] + ("(" + ",".join(a["args"]) + ")" if a["args"] else "") for a in answer["actions"])
    s = f"turn {n}: {acts or '(nothing)'}"
    st = result.get("state")
    if st:
        s += f" -> {st['depth']}F HP {st['hp']}/{st['max_hp']}"
    done = result.get("done", 0)
    if done < len(answer["actions"]) or result.get("stopped"):
        s += f" [done {done}/{len(answer['actions'])}"
        if result.get("stopped"):
            s += f"; stopped: {result['stopped']}"
        s += "]"
    return s


def danger(state, obs):
    """Whether the player is in danger: enemies next to it that could
    bring its HP to 0 in 3 turns, two or more of them, half its HP gone with
    one there, or the game's warning (危険！)."""
    if "危険！" in obs.split("\n", 2)[1]:
        return True
    if not state.get("next"):
        return False
    return state.get("fall_in", 99) <= 3 or state["next"] >= 2 or state["hp"] * 2 < state["max_hp"]


def request(client, args, system, text, effort):
    params = {
        "model": args.model,
        "max_tokens": args.max_tokens,
        "system": [{"type": "text", "text": system, "cache_control": {"type": "ephemeral"}}],
        "messages": [{"role": "user", "content": text}],
        "output_config": {"effort": effort, "format": {"type": "json_schema", "schema": SCHEMA}},
    }
    if args.model in FALLBACK_MODELS:
        return client.beta.messages.create(**params, betas=["server-side-fallback-2026-07-01"], fallbacks="default")
    return client.messages.create(**params)


class Refused(ValueError):
    """The model declined the request (stop_reason refusal)."""


def parse(message):
    if message.stop_reason == "refusal":
        d = getattr(message, "stop_details", None)
        raise Refused(f"refused ({d.category}: {d.explanation})" if d else "refused")
    if message.stop_reason != "end_turn":
        # (Cut off: max_tokens, or schema_enforcement_failed, an answer that
        # never fit SCHEMA, from the 5.6 models on. What JSON there is may be
        # half an answer.)
        raise ValueError(f"the answer was cut off ({message.stop_reason})")
    text = "".join(b.text for b in message.content if b.type == "text")
    answer = json.loads(text)
    for a in answer["actions"]:
        if a["action"] in NOT_HERE:
            raise ValueError(f"action {a['action']} is not here")
    answer["actions"] = answer["actions"][:12]
    return answer


def play(client, args, system, binary, budget, live, i, position=None):
    """Plays the run i, or the position (file, seed) under the name i;
    returns its summary."""
    out = pathlib.Path(args.out)
    env = Env(binary)
    replay = out / f"{i}.replay"
    notes, history, before_calls, before_cost = "", [], 0, 0.0
    if position:
        # (A moment the careful bot lost its run at, other dice: analyze
        # -positions. Shougo 2026-12-14, 案5.)
        notes = POSITION_NOTES
        a = env.ask({"cmd": "resume", "path": str(pathlib.Path(position[0]).resolve()), "reseed": position[1]})
        log = open(out / f"{i}.jsonl", "w", encoding="utf-8")
    elif args.resume:
        # (Shougo 2026-12-14: a run cut by a limit goes on where it was,
        # with the notes and the last turns of its log.)
        for line in open(out / f"{i}.jsonl", encoding="utf-8"):
            r = json.loads(line)
            before_calls += 1 if "usage" in r else 0
            before_cost += r.get("cost", 0)
            if "answer" in r:
                notes = r["answer"]["notes"]
                history.append(history_line(before_calls, r["answer"], r.get("result") or {}))
        a = env.ask({"cmd": "resume", "path": str(replay.resolve())})
        log = open(out / f"{i}.jsonl", "a", encoding="utf-8")
    else:
        a = env.ask({"cmd": "reset", "dungeon": args.dungeon, "course": args.course, "seed": args.seed, "index": i})
        log = open(out / f"{i}.jsonl", "w", encoding="utf-8")
    if a.get("error"):
        raise RuntimeError(a["error"])
    obs, state = a["obs"], a["state"]
    start_depth, start_turn = state["depth"], state["turn"]
    calls, spent, tokens_in, tokens_out = 0, 0.0, 0, 0
    still, last_turn, refusals = 0, -1, 0
    end, started = "", time.time()
    while True:
        live.update(i, state, calls, spent)
        if state.get("over"):
            end = "over"
            break
        if position and state["depth"] != start_depth:
            end = "left"
            break
        if position and state["turn"] - start_turn >= POSITION_TURNS:
            end = "position_turns"
            break
        if calls >= args.max_calls:
            end = "max_calls"
            break
        if spent >= args.max_cost:
            end = "max_cost"
            break
        if budget.left() <= 0:
            end = "budget"
            break
        if still >= args.max_still:
            end = "stuck"
            break
        # (Shougo 2026-12-14: a field asking the model why it acts was
        # refused as reasoning_extraction; the answer holds no such field.)
        if refusals >= 3:
            end = "refused"
            break
        text = turn_text(notes, history[-args.history:], obs)
        record = {"call": before_calls + calls, "state": state, "obs": obs}
        try:
            effort = args.danger_effort if danger(state, obs) else args.effort
            record["effort"] = effort
            message = request(client, args, system, text, effort)
        except anthropic.APIError as e:
            record["error"] = f"{type(e).__name__}: {e}"
            log.write(json.dumps(record, ensure_ascii=False) + "\n")
            end = "api_error"
            break
        calls += 1
        c = cost(args.model, message.usage)
        spent += c
        budget.add(c)
        tokens_in += message.usage.input_tokens + (message.usage.cache_read_input_tokens or 0) + (message.usage.cache_creation_input_tokens or 0)
        tokens_out += message.usage.output_tokens
        record["stop_reason"] = message.stop_reason
        if getattr(message, "stop_details", None):
            record["stop_details"] = message.stop_details.model_dump()
        record["usage"] = message.usage.model_dump()
        record["cost"] = c
        try:
            answer = parse(message)
        except (ValueError, KeyError, json.JSONDecodeError) as e:
            refusals = refusals + 1 if isinstance(e, Refused) else 0
            if args.verbose:
                print(f"[{i}] answer not usable: {e}", file=sys.stderr)
            record["bad_answer"] = str(e)
            log.write(json.dumps(record, ensure_ascii=False) + "\n")
            history.append(f"turn {before_calls + calls}: (your answer was not usable: {e})")
            still += 1
            continue
        refusals = 0
        record["answer"] = answer
        notes = answer["notes"][:1200]
        result = env.ask({"cmd": "act", "actions": answer["actions"]})
        record["result"] = {k: result.get(k) for k in ("done", "stopped", "error")}
        log.write(json.dumps(record, ensure_ascii=False) + "\n")
        log.flush()
        if result.get("error"):
            history.append(f"turn {before_calls + calls}: error {result['error']}")
            still += 1
            continue
        history.append(history_line(before_calls + calls, answer, result))
        obs, state = result["obs"], result["state"]
        # (Prompts and looks take no turn: stuck only when the turn and
        # the screen stay the same.)
        step_key = (state["turn"], obs)
        still = still + 1 if step_key == last_turn else 0
        last_turn = step_key
        if args.verbose:
            print(f"[{i}] {state['depth']}F HP {state['hp']}/{state['max_hp']} T{state['turn']} ${spent:.2f}: " + history_line(before_calls + calls, answer, result)[:160], file=sys.stderr)
    env.ask({"cmd": "replay", "path": str(replay.resolve())})
    env.close()
    log.close()
    summary = {
        "index": i, "seed": state.get("seed"), "dungeon": args.dungeon, "course": args.course,
        "model": args.model, "effort": args.effort, "tips": not args.no_tips, "deepest": state.get("deepest"),
        "floors": state.get("floors"), "cleared": bool(state.get("cleared")), "over": state.get("over", ""),
        "end": end, "turns": state.get("turn"), "level": state.get("level"), "calls": calls,
        "tokens_in": tokens_in, "tokens_out": tokens_out, "cost": round(spent, 4),
        "resumed": args.resume, "calls_total": before_calls + calls, "cost_total": round(before_cost + spent, 4),
        "minutes": round((time.time() - started) / 60, 1), "replay": str(replay),
    }
    if position:
        summary.update(position=os.path.basename(position[0]), reseed=position[1],
                       left=bool(state.get("cleared")) or (state["depth"] != start_depth and not state.get("over")),
                       position_turns=state["turn"] - start_turn)
    return summary


def build(tmp):
    binary = os.path.join(tmp, "llmenv")
    print("building llmenv (the first time takes a while) ...", file=sys.stderr, flush=True)
    subprocess.run(["go", "build", "-o", binary, "./cmd/llmenv"], cwd=ROOT, check=True)
    return binary


def dry_run(client, args, system, binary):
    env = Env(binary)
    a = env.ask({"cmd": "reset", "dungeon": args.dungeon, "course": args.course, "seed": args.seed, "index": args.first})
    env.close()
    text = turn_text("", [], a["obs"])
    print(text)
    n = client.messages.count_tokens(
        model=args.model, system=[{"type": "text", "text": system}],
        messages=[{"role": "user", "content": text}]).input_tokens
    sys_n = client.messages.count_tokens(
        model=args.model, system=[{"type": "text", "text": system}],
        messages=[{"role": "user", "content": "."}]).input_tokens
    print(f"\ntokens of a turn: {n} (of them the cached rules: about {sys_n})")
    out_guess = {"low": 400, "medium": 1200, "high": 3000}.get(args.effort, 1500)
    for model, (p_in, p_out, p_read, _) in PRICES.items():
        per = ((n - sys_n) * p_in + sys_n * p_read + out_guess * p_out) / 1e6
        print(f"  {model}: about ${per:.4f} a turn ({out_guess} output tokens guessed), ${per * 1000:.2f} per 1000 turns")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--dungeon", default="cave")
    ap.add_argument("--course", default="")
    ap.add_argument("--seed", default="llm", help="the prefix of the seeds (as analyze -seed)")
    ap.add_argument("--first", type=int, default=0, help="the index of the first run")
    ap.add_argument("--runs", type=int, default=1)
    ap.add_argument("--workers", type=int, default=4, help="runs played at once")
    # (Opus 5.6 at low effort, Shougo 2026-12-24, by public benchmarks, not
    # measured here; Sonnet was the default from 2026-12-14. rl/README.md.)
    ap.add_argument("--model", default="claude-opus-5-6")
    ap.add_argument("--effort", default="low", choices=["low", "medium", "high", "xhigh", "max"])
    # (Medium, not high: Haiku on 59 positions where the careful bot died
    # left the floor 46 times at medium, 48 at high, 31 at low; the
    # bigger models gain less from effort. Shougo 2026-12-15.)
    ap.add_argument("--danger-effort", default="medium", choices=["low", "medium", "high", "xhigh", "max"],
                    help="the effort when the player is in danger (enemies next to it that could fell it soon)")
    ap.add_argument("--max-tokens", type=int, default=16000)
    ap.add_argument("--max-calls", type=int, default=600, help="the most requests of a run")
    ap.add_argument("--max-cost", type=float, default=5.0, help="the most dollars of a run")
    ap.add_argument("--budget", type=float, default=15.0, help="the most dollars of all the runs")
    ap.add_argument("--max-still", type=int, default=15, help="requests in a row with no turn passing that end a run")
    ap.add_argument("--history", type=int, default=12, help="the last turns shown to the model")
    ap.add_argument("--out", default="runs/llm/play")
    ap.add_argument("--no-tips", action="store_true", help="leave out the advice of an experienced player (TIPS)")
    ap.add_argument("--resume", action="store_true",
                    help="go on with the runs --first.. of --out where they stopped (a limit, not death): "
                    "their replays, notes and last turns; the limits count this session")
    ap.add_argument("--positions", help="a directory of positions (go run ./cmd/analyze -positions DIR): play each "
                    "on, reseeded --reseeds ways, till the floor is left, the run is over or 300 turns pass; "
                    "compare with analyze -onpositions DIR")
    ap.add_argument("--reseeds", type=int, default=3, help="with --positions, the ways each is reseeded (seeds 1, 2, ...)")
    ap.add_argument("--limit", type=int, default=0, help="with --positions, the first this many positions only (0: all)")
    ap.add_argument("--dry-run", action="store_true", help="print the first turn's text and its tokens; nothing is played")
    ap.add_argument("-v", "--verbose", action="store_true",
                    help="print every turn (without it: a line for each run at work, renewed)")
    args = ap.parse_args()

    client = anthropic.Anthropic(max_retries=8)
    system = system_prompt(not args.no_tips)
    with tempfile.TemporaryDirectory() as tmp:
        binary = build(tmp)
        if args.dry_run:
            dry_run(client, args, system, binary)
            return
        out = pathlib.Path(args.out)
        out.mkdir(parents=True, exist_ok=True)
        budget = Budget(args.budget)
        summaries = []
        with open(out / "summary.jsonl", "a", encoding="utf-8") as sf, \
                Live(args, budget) as live, \
                concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as pool:
            if args.positions:
                files = sorted(pathlib.Path(args.positions).glob("*.replay"))
                if args.limit:
                    files = files[:args.limit]
                futures = {pool.submit(play, client, args, system, binary, budget, live, f"{p.stem}-{k}", (str(p), str(k))):
                           f"{p.stem}-{k}" for p in files for k in range(1, args.reseeds + 1)}
            else:
                futures = {pool.submit(play, client, args, system, binary, budget, live, i): i
                           for i in range(args.first, args.first + args.runs)}
            live.total = len(futures)
            for f in concurrent.futures.as_completed(futures):
                i = futures[f]
                try:
                    s = f.result()
                except Exception as e:  # a run that breaks does not stop the others
                    s = {"index": i, "end": "error", "error": f"{type(e).__name__}: {e}"}
                summaries.append(s)
                sf.write(json.dumps(s, ensure_ascii=False) + "\n")
                sf.flush()
                # How far along (Shougo 2026-12-14: 180 tries of positions
                # went on for an hour with no count): done of all, the
                # positions left alive so far, the dollars spent.
                left = f", left {sum(x.get('left', False) for x in summaries)}" if args.positions else ""
                live.ended(i, f"[{len(summaries)}/{len(futures)}{left}, ${budget.spent:.2f}] "
                           f"run {i}: {s.get('deepest')}F {s.get('end')} {s.get('over', '')} "
                           f"(turns {s.get('turns')}, calls {s.get('calls')}, ${s.get('cost', 0):.2f})")
    done = [s for s in summaries if "deepest" in s]
    if args.positions:
        left = sum(s.get("left", False) for s in done)
        print(f"left the floor alive: {left} of {len(done)}, spent ${budget.spent:.2f}")
        print(f"compare: go run ./cmd/analyze -bots careful -dungeon {args.dungeon} "
              f"{'-course ' + args.course + ' ' if args.course else ''}-onpositions {args.positions} -reseeds {args.reseeds}")
        return
    if done:
        mean = sum(s["deepest"] for s in done) / len(done)
        print(f"{len(done)} runs: mean deepest {mean:.1f}F, cleared {sum(s['cleared'] for s in done)}, "
              f"spent ${budget.spent:.2f}")
    print(f"compare: go run ./cmd/analyze -dungeon {args.dungeon} "
          f"{'-course ' + args.course + ' ' if args.course else ''}-seed {args.seed} -runs {args.first + args.runs}")


if __name__ == "__main__":
    main()
