"""Reads why the runs of a learner ended, with a Claude model: each summary of
cmd/runsummary (the facts of a run, from its replay) goes to the Claude API,
which answers a fixed category and the reason, as JSON. It prints the count of
each category, and, where the summaries carry a label (sorted by hand before),
how often the model agrees with it (Shougo 2026-12-10: measure the agreement on
runs sorted by hand first, more runs only once it is good).

    go run ./cmd/runsummary -over runs/m1/play/replays > runs/m1/summaries.jsonl
    python3 rl/classify.py --summaries runs/m1/summaries.jsonl --limit 10 --dry-run

--dry-run only counts the tokens (free) and tells the cost to expect. Without
it the summaries go one by one, --workers at once (done in minutes), or with
--batch to the Message Batches API (half the price, but it may wait in the API
for an hour or more: Shougo 2026-12-10, 400 runs waited 25 minutes undone; the
credit is enough to pay the full price). --out gets a JSON line a run: the summary's fields, the model's answer and its tokens.
Sign in first: `ant auth login`, or set ANTHROPIC_API_KEY.

The labels: a summary may have "label", one of CATEGORIES (the hand sorting of
rl-stage1 段階 3c-3f for the starved: shop when unpaid shop items are held at
the end, else wander after 600 turns on the last floor, else hungry).
"""

import argparse
import collections
import concurrent.futures
import json
import shutil
import sys
import time

import anthropic

CATEGORIES = {
    "starve_shop": "starved while stuck in a shop: holding unpaid shop items, "
    "it could not leave",
    "starve_wander": "starved after 600 turns or more on the last floor "
    "without reaching the stairs (not stuck in a shop)",
    "starve_hungry": "starved, having arrived on the last floor already "
    "hungry; not on it for 600 turns",
    "monster_starving": "killed by a monster while starving (fullness 0, HP draining)",
    "monster_house": "killed by a monster, in or at a monster house (its many enemies)",
    "monster_surrounded": "killed by a monster with two or more enemies on the player at "
    "once, not in a monster house",
    "monster_strong": "killed by one enemy clearly stronger than the player: it would lose "
    "even at full HP",
    "monster_low_hp": "killed by a monster after going on (walking, fighting) with low HP "
    "where resting, healing or keeping away would have saved it",
    "monster_other": "killed by a monster, none of the monster_ categories above",
    "wind": "blown away by the wind (stayed too long on a floor)",
    "trap": "killed by a trap",
    "other": "none of the above",
}

FACTORS = [
    "low_fullness",
    "no_food_picked",
    "unpaid_items",
    "long_on_floor",
    "monster_house",
    "many_enemies",
    "strong_enemy",
    "low_hp",
    "hunger_trap",
    "other_trap",
    "healing_unused",
    "no_gear",
    "low_level",
    "special_attack",
]

# The players, as the model is told of them.
PLAYERS = {
    "rl": "The player is a reinforcement learning agent; its only actions are "
    "the 8 moves, attack, wait, stairs, pick up, put back (an unpaid shop "
    "item), eat (food), heal (drink the healing grass with the least "
    "healing), read (a scroll that works on the enemies of the room), equip "
    "(the strongest weapon or shield carried) and fetch (a step toward the "
    "nearest item it wants); runs before 2026-12-10 lack equip and fetch, and "
    "some read. It cannot throw, swing a staff or pay in a shop.",
    "bot": "The player is a hand-written bot that plays carefully: it uses all "
    "the actions of the game (equipping, throwing, scrolls, staffs, pots, "
    "paying in a shop, resting, fleeing) by its rules.",
}


def system(player):
    """The system prompt for the runs of the player (PLAYERS)."""
    return (
        "You read how a run of a roguelike ended. " + PLAYERS[player] + " A summary "
        "gives the facts of the run from its replay: the floors, the last floor "
        "turn by turn and the last messages (in Japanese). Answer with the "
        "category of the end and why, from those facts only.\n\nCategories (for "
        "a starved run or one killed by a monster, the first that fits):\n"
        + "\n".join(f"- {k}: {v}" for k, v in CATEGORIES.items())
        + "\n\nFactors: the conditions that led to the end, any of "
        + ", ".join(FACTORS)
        + " (healing_unused: grass that restores HP (薬草, 上薬草) held and not "
        "used; not 元気草, which only cures bad states, nor a 回復の杖, which "
        "heals the one it hits: neither gives the player HP; no_gear: no weapon "
        "or shield equipped; low_level: level, HP or attack low for the floor; "
        "special_attack: the enemy's magic, poison, theft or the like)"
        + ".\nreason: two or three sentences in Japanese: what the player did on "
        "the last floor and why it ended so, naming the facts (turns, fullness, "
        "the walk to the stairs, enemies, items)."
    )


SCHEMA = {
    "type": "object",
    "properties": {
        "reason": {"type": "string"},
        "category": {"type": "string", "enum": list(CATEGORIES)},
        "factors": {"type": "array", "items": {"type": "string", "enum": FACTORS}},
    },
    "required": ["reason", "category", "factors"],
    "additionalProperties": False,
}

# Dollars per million tokens, input and output (the Batches API halves them).
PRICES = {
    "claude-opus-5-6": (4.0, 20.0),
    "claude-sonnet-5-6": (2.0, 10.0),
    "claude-opus-5-5": (4.0, 20.0),
    "claude-sonnet-5-5": (2.0, 10.0),
    "claude-haiku-5-5": (0.10, 0.50),
}

# Output tokens to expect a run (the answer and the thinking), for --dry-run.
OUTPUT_GUESS = 800


def params(args, s):
    return {
        "model": args.model,
        "max_tokens": args.max_tokens,
        "system": system(args.player),
        "messages": [{"role": "user", "content": s["text"]}],
        "output_config": {"effort": args.effort, "format": {"type": "json_schema", "schema": SCHEMA}},
    }


def cost(model, batch, tokens_in, tokens_out):
    p_in, p_out = PRICES.get(model, (float("nan"), float("nan")))
    c = (tokens_in * p_in + tokens_out * p_out) / 1e6
    return c / 2 if batch else c


def answer(message):
    """The model's answer in a message, or an error."""
    if message.stop_reason == "refusal":
        return {"error": "refusal"}
    if message.stop_reason != "end_turn":
        # (Cut off: max_tokens, or schema_enforcement_failed, an answer that
        # never fit SCHEMA, from the 5.6 models on.)
        return {"error": message.stop_reason}
    text = next((b.text for b in message.content if b.type == "text"), "")
    try:
        a = json.loads(text)
    except json.JSONDecodeError:
        return {"error": "not json", "text": text}
    a["tokens_in"] = message.usage.input_tokens
    a["tokens_out"] = message.usage.output_tokens
    return a


def dry_run(client, args, runs):
    n = min(len(runs), 20)
    tokens = 0
    for s in runs[:n]:
        p = params(args, s)
        tokens += client.messages.count_tokens(
            model=p["model"], system=p["system"], messages=p["messages"],
            output_config={"format": p["output_config"]["format"]}).input_tokens
    per_in = tokens / n
    total_in = per_in * len(runs)
    total_out = OUTPUT_GUESS * len(runs)
    print(f"{len(runs)} runs, {per_in:.0f} input tokens a run (of {n} counted), "
          f"output guessed at {OUTPUT_GUESS} a run")
    for model in PRICES:
        print(f"  {model}: ${cost(model, True, total_in, total_out):.3f} batch, "
              f"${cost(model, False, total_in, total_out):.3f} one by one")


def progress(start, done, total, note=""):
    """Writes over one line of stderr how far the runs are: done of
    total, the time gone and, once some are done, the time left."""
    gone = time.monotonic() - start
    left = f", about {fmt(gone / done * (total - done))} left" if 0 < done < total else ""
    pct = 100 * done // total if total else 100
    bar = "#" * (pct // 5) + "." * (20 - pct // 5)
    line = f"  [{bar}] {done}/{total} ({pct}%) {fmt(gone)} gone{left}{note}"
    # (A line wider than the screen wraps, and \r no longer writes over it.)
    line = line[:shutil.get_terminal_size().columns - 1]
    print(f"\r{line}\033[K", end="", file=sys.stderr, flush=True)


def fmt(seconds):
    m, s = divmod(int(seconds), 60)
    return f"{m}m{s:02d}s" if m else f"{s}s"


def run_sync(client, args, runs):
    """Sends the runs one by one, --workers at once."""
    def one(s):
        try:
            return s["key"], answer(client.messages.create(**params(args, s)))
        except anthropic.APIError as e:
            return s["key"], {"error": f"{type(e).__name__}: {e}"}

    out, errors, start, last = {}, 0, time.monotonic(), ""
    # (Counted as they end, not in their order, and the clock goes on while
    # none ends: Shougo 2026-12-22, a bar at rest told nothing.)
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as pool:
        waiting = {pool.submit(one, s) for s in runs}
        while waiting:
            note = f", {min(args.workers, len(waiting))} at work"
            if errors:
                note += f", errors {errors}"
            progress(start, len(out), len(runs), note + last)
            ended, waiting = concurrent.futures.wait(
                waiting, timeout=1, return_when=concurrent.futures.FIRST_COMPLETED)
            for f in ended:
                key, a = f.result()
                out[key] = a
                errors += "error" in a
                last = f", last: {a.get('category') or 'error'}"
    progress(start, len(out), len(runs), f", errors {errors}" if errors else "")
    print(file=sys.stderr)
    return {s["key"]: out[s["key"]] for s in runs}


def run_batch(client, args, runs):
    if args.batch_id:
        batch_id = args.batch_id
    else:
        batch = client.messages.batches.create(requests=[
            {"custom_id": f"r{i}", "params": params(args, s)} for i, s in enumerate(runs)])
        batch_id = batch.id
        print(f"batch {batch_id} sent ({len(runs)} runs). The API works on it by itself: Ctrl-C "
              f"is safe, and --batch-id {batch_id} with the same other options takes the "
              f"results later. Most batches end within the hour.", file=sys.stderr)
    start = time.monotonic()
    while True:
        batch = client.messages.batches.retrieve(batch_id)
        c = batch.request_counts
        done = c.succeeded + c.errored + c.canceled + c.expired
        progress(start, done, len(runs), f", {batch.processing_status}")
        if batch.processing_status == "ended":
            break
        time.sleep(15)
    print(file=sys.stderr)
    out = {}
    for r in client.messages.batches.results(batch_id):
        key = runs[int(r.custom_id[1:])]["key"]
        if r.result.type == "succeeded":
            out[key] = answer(r.result.message)
        else:
            out[key] = {"error": r.result.type}
    return out


def table(title, counter):
    print(f"\n{title}")
    for k, n in counter.most_common():
        print(f"  {k:16} {n}")


def agreement(rows):
    # A label monster is the kind of the end only (by its message), not a
    # category: it checks that the answer is a monster_ one, and no more.
    kinds = [r for r in rows if r.get("label") == "monster" and "category" in r]
    if kinds:
        same = sum(r["category"].startswith("monster_") for r in kinds)
        print(f"\nKilled by a monster (the label tells the kind only): {same}/{len(kinds)} answered monster_")
    labeled = [r for r in rows if r.get("label") in CATEGORIES and "category" in r]
    if not labeled:
        return
    same = sum(r["label"] == r["category"] for r in labeled)
    print(f"\nAgreement with the labels: {same}/{len(labeled)} ({100 * same / len(labeled):.0f}%)")
    labels = sorted({r["label"] for r in labeled} | {r["category"] for r in labeled})
    print("  label \\ model  " + " ".join(f"{c[:13]:>13}" for c in labels))
    for lab in labels:
        n = collections.Counter(r["category"] for r in labeled if r["label"] == lab)
        if sum(n.values()):
            print(f"  {lab:15} " + " ".join(f"{n[c]:13}" for c in labels))
    for r in labeled:
        if r["label"] != r["category"]:
            print(f"  differs: {r['key']} label {r['label']}, model {r['category']}: {r['reason']}")


def kind(over):
    """The kind of the end of a run, by its message."""
    if over == "飢え死にした":
        return "starved"
    if over.endswith("に倒された"):
        return "monster"
    if "風" in over:
        return "wind"
    return "other"


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--summaries", required=True, help="JSON lines of cmd/runsummary")
    p.add_argument("--out", default="classified.jsonl")
    # (Opus 5.6 at low effort, Shougo 2026-12-24. The counts up to
    # 2026-12-21 are of Opus 5.5; Sonnet 5.6 was the default from 12-22.)
    p.add_argument("--model", default="claude-opus-5-6")
    p.add_argument("--effort", default="low", choices=["low", "medium", "high", "xhigh", "max"])
    p.add_argument("--max-tokens", type=int, default=8000)
    p.add_argument("--limit", type=int, help="only the first N runs (10 to try)")
    p.add_argument("--player", choices=list(PLAYERS), default="rl",
                   help="who played the runs: the learner (rl), or the careful bot (bot; analyze -replays)")
    p.add_argument("--kind", choices=["starved", "monster", "wind"],
                   help="only the runs that starved, were killed by a monster, or blown away")
    p.add_argument("--starved", action="store_true", help="the same as --kind starved")
    p.add_argument("--labeled", action="store_true", help="only the runs with a label")
    p.add_argument("--set", help="only the runs of this set (the field set)")
    p.add_argument("--dry-run", action="store_true", help="count the tokens and tell the cost only")
    p.add_argument("--batch", action="store_true", help="by the Message Batches API: half the price, may wait an hour or more")
    p.add_argument("--sync", action="store_true", help="one by one, --workers at once (the default; kept for the commands before)")
    p.add_argument("--workers", type=int, default=8, help="the runs sent at once, not with --batch")
    p.add_argument("--batch-id", help="the results of a batch sent before")
    args = p.parse_args()
    if args.starved:
        args.kind = "starved"

    runs = []
    with open(args.summaries, encoding="utf-8") as f:
        for line in f:
            s = json.loads(line)
            s["key"] = f"{s['set']}/{s['seed']}" if s.get("set") else s["seed"]
            if args.kind and kind(s["over"]) != args.kind:
                continue
            if args.labeled and not s.get("label"):
                continue
            if args.set and s.get("set") != args.set:
                continue
            runs.append(s)
    runs = runs[: args.limit]
    if not runs:
        sys.exit("no runs")

    # (Many sent at once may meet the rate limit: the SDK waits and tries again.)
    client = anthropic.Anthropic(max_retries=8)
    if args.dry_run:
        dry_run(client, args, runs)
        return
    batch = args.batch or args.batch_id is not None
    answers = run_batch(client, args, runs) if batch else run_sync(client, args, runs)

    rows = []
    tokens_in = tokens_out = 0
    with open(args.out, "w", encoding="utf-8") as f:
        for s in runs:
            a = answers.get(s["key"], {"error": "no answer"})
            tokens_in += a.get("tokens_in", 0)
            tokens_out += a.get("tokens_out", 0)
            row = {k: v for k, v in s.items() if k != "text"} | a | {"model": args.model}
            rows.append(row)
            f.write(json.dumps(row, ensure_ascii=False) + "\n")

    table("Categories", collections.Counter(r.get("category", "error: " + r.get("error", "")) for r in rows))
    table("Factors", collections.Counter(x for r in rows for x in r.get("factors", [])))
    agreement(rows)
    print(f"\n{len(rows)} runs, {tokens_in} input and {tokens_out} output tokens: "
          f"${cost(args.model, batch, tokens_in, tokens_out):.3f} ({args.model}"
          f"{', batch' if batch else ''}). Answers in {args.out}.")


if __name__ == "__main__":
    main()
