"""Plays a model trained by train.py on the runs of the seed rl and keeps their
replays, to watch one by one in Vim.

    python3 rl/play.py --rlenv ./rlenv --model runs/m1/model.zip --out runs/m1/play

--out gets replays/<seed>.replay for each run and runs.tsv: a line a run (its
number, seed, the floor reached, whether cleared or cut, how it ended, the
steps and turns, the steps on its last floor and the action it did most there,
the times it ate, healed, read, equipped and fetched in the run, the replay). In Vim: :call goda_rogue#replay('<the replay>').
The options of the model (--algo, --mask-obs, --stairs, --food, --scroll) must be those
it was trained with.
"""

import argparse
import collections
import csv
import os

import numpy as np
from sb3_contrib import MaskablePPO
from stable_baselines3 import PPO

from rogue_env import RogueVecEnv


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--rlenv", default="./rlenv")
    p.add_argument("--model", required=True)
    p.add_argument("--algo", choices=["ppo", "maskable"], default="maskable")
    p.add_argument("--mask-obs", action="store_true")
    p.add_argument("--dungeon", default="gogo")
    p.add_argument("--course", default="5f")
    p.add_argument("--visible", action="store_true")
    p.add_argument("--max-steps", type=int, default=3000)
    p.add_argument("--stairs", type=float, default=0)
    p.add_argument("--food", type=float, default=0)
    p.add_argument("--scroll", type=float, default=0)
    p.add_argument("--runs", type=int, default=100)
    p.add_argument("--envs", type=int, default=16)
    p.add_argument("--seed", default="rl")
    p.add_argument("--out", required=True)
    args = p.parse_args()
    masked = args.algo == "maskable"
    model = (MaskablePPO if masked else PPO).load(args.model, device="cpu")
    replays = os.path.abspath(os.path.join(args.out, "replays"))
    env = RogueVecEnv(
        args.rlenv, args.envs, mask_obs=args.mask_obs, seed=args.seed,
        course=args.course, dungeon=args.dungeon, visible=args.visible,
        max_steps=args.max_steps, replays=replays,
        reward={"floor": 1, "clear": 1, "death": -1, "stairs": args.stairs, "food": args.food, "scroll": args.scroll},
    )
    depth = env.stat_names.index("depth")
    order = list(env.seeds)  # the seeds as handed out: run 0, 1, ...
    floor = [collections.Counter() for _ in range(env.num_envs)]
    run_acts = [collections.Counter() for _ in range(env.num_envs)]
    on_floor = [0] * env.num_envs
    ends = {}
    obs = env.reset()
    while len(ends) < args.runs:
        kw = {"action_masks": env.action_masks()} if masked else {}
        actions, _ = model.predict(obs, deterministic=False, **kw)
        before = list(env.seeds)
        depths = obs["stats"][:, depth]
        for i, a in enumerate(actions):
            if depths[i] != on_floor[i]:
                floor[i], on_floor[i] = collections.Counter(), depths[i]
            floor[i][env.actions[a]] += 1
            run_acts[i][env.actions[a]] += 1
        obs, _, dones, infos = env.step(actions)
        for i, d in enumerate(dones):
            if not d:
                continue
            run = order.index(before[i])
            if run < args.runs:
                most = floor[i].most_common(1)
                ends[run] = (infos[i]["final"], sum(floor[i].values()), most[0] if most else ("-", 0), run_acts[i])
            elif os.path.exists(infos[i]["final"]["replay"]):
                os.remove(infos[i]["final"]["replay"])
            floor[i], on_floor[i] = collections.Counter(), 0
            run_acts[i] = collections.Counter()
            order.append(env.seeds[i])
    env.close()
    with open(os.path.join(args.out, "runs.tsv"), "w", newline="") as f:
        w = csv.writer(f, delimiter="\t", lineterminator="\n")
        w.writerow(["run", "seed", "deepest", "cleared", "cut", "over", "steps", "turns", "steps_on_last_floor", "most_there", "eats", "heals", "reads", "equips", "fetches", "replay"])
        for run in sorted(ends):
            e, n, (act, k), acts = ends[run]
            w.writerow([run, e["seed"], e["deepest"], int(e["cleared"]), int(e["truncated"]), e["over"], e["steps"], e["turns"], n, f"{act} {k}", acts["eat"], acts["heal"], acts["read"], acts["equip"], acts["fetch"], e["replay"]])
    by = collections.Counter("（踏破）" if e["cleared"] else "（打ち切り）" if e["truncated"] else e["over"] for e, *_ in ends.values())
    print(f"{len(ends)} runs, mean floor {np.mean([e['deepest'] for e, *_ in ends.values()]):.2f}: " + ", ".join(f"{k} {n}" for k, n in by.most_common()))
    print("runs.tsv and replays/ in", args.out)


if __name__ == "__main__":
    main()
