"""Picks runs from the answers of classify.py to watch by eye: a few of each
category, at random (the same each time for the same --seed), with the reason
the model gave and the Vim command that plays the replay.

    python3 rl/pick.py --answers classified.jsonl --replays runs/replays --per 2

--replays is the directory of the replays: <seed>.replay in it, or
<set>/<seed>.replay for the answers that have a set.
"""

import argparse
import collections
import json
import os
import random


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--answers", required=True, help="the --out of classify.py")
    p.add_argument("--replays", default=".", help="the directory of the replays")
    p.add_argument("--per", type=int, default=2, help="runs of each category")
    p.add_argument("--category", help="only this category")
    p.add_argument("--seed", type=int, default=1)
    args = p.parse_args()

    by = collections.defaultdict(list)
    with open(args.answers, encoding="utf-8") as f:
        for line in f:
            a = json.loads(line)
            c = a.get("category", "error")
            if not args.category or c == args.category:
                by[c].append(a)
    rng = random.Random(args.seed)
    for c in sorted(by):
        runs = sorted(by[c], key=lambda a: a["key"])
        print(f"== {c} ({len(runs)})")
        for a in rng.sample(runs, min(args.per, len(runs))):
            parts = [args.replays] + ([a["set"]] if a.get("set") else []) + [a["seed"] + ".replay"]
            path = os.path.abspath(os.path.join(*parts))
            print(f"{a['key']}  {a['depth']}F, {a['turns']} turns, {a['over']}  factors: {', '.join(a.get('factors', []))}")
            print(f"  {a.get('reason', a.get('error', ''))}")
            print(f"  :call goda_rogue#replay('{path}')")
        print()


if __name__ == "__main__":
    main()
