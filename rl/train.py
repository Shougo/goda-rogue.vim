"""Trains a learner on goda-rogue (cmd/rlenv) and measures it as it goes.

    go build -o rlenv ./cmd/rlenv
    python3 rl/train.py --rlenv ./rlenv --algo maskable --steps 1000000 --out runs/m1

--algo ppo plays all the actions; maskable (MaskablePPO) only those of the
mask; --mask-obs shows the mask to the learner among the stats (the knowledge
without the restriction). The learner trains on the seeds of the prefix train
and is measured every --eval-every steps on the runs 0 to --eval-runs-1 of the
prefix rl, those of `rlenv -baseline` (random 1.07 floors, careful 4.49 on
ゴーゴー洞窟 5F): eval.csv, one line a measure; train.csv the runs of the
training, as they end. The model is saved at each measure: --resume goes on
from it after a stop.
"""

import argparse
import csv
import os
import time

import numpy as np
import torch
from torch import nn
from sb3_contrib import MaskablePPO
from stable_baselines3 import PPO
from stable_baselines3.common.callbacks import BaseCallback
from stable_baselines3.common.torch_layers import BaseFeaturesExtractor

from rogue_env import RogueVecEnv


class RogueFeatures(BaseFeaturesExtractor):
    """A small CNN over the grid, a layer over the stats, side by side."""

    def __init__(self, space, features=256):
        super().__init__(space, features)
        c, v, _ = space["grid"].shape
        self.cnn = nn.Sequential(
            # (Small, for CPUs: 21 by 21 to 11 by 11 to 6 by 6.)
            nn.Conv2d(c, 32, 3, stride=2, padding=1),
            nn.ReLU(),
            nn.Conv2d(32, 64, 3, stride=2, padding=1),
            nn.ReLU(),
            nn.Flatten(),
        )
        with torch.no_grad():
            n = self.cnn(torch.zeros(1, c, v, v)).shape[1]
        s = space["stats"].shape[0]
        self.stats = nn.Sequential(nn.Linear(s, 64), nn.ReLU())
        self.out = nn.Sequential(nn.Linear(n + 64, features), nn.ReLU())

    def forward(self, obs):
        # (The stats in their own units: HP in the tens, steps to the stairs
        # in the tens; squashed so that none rules.)
        s = torch.sign(obs["stats"]) * torch.log1p(obs["stats"].abs())
        return self.out(torch.cat([self.cnn(obs["grid"]), self.stats(s)], dim=1))


def reward(args):
    """The reward of rlenv: the spec's, with the shaping --stairs, --food
    and --scroll."""
    return {"floor": 1, "clear": 1, "death": -1, "stairs": args.stairs, "food": args.food, "scroll": args.scroll}


def evaluate(model, args, masked):
    """Plays the runs 0 to args.eval_runs-1 of the seed rl; returns their
    ends, in the order of the seeds."""
    env = RogueVecEnv(
        args.rlenv, args.eval_envs, mask_obs=args.mask_obs, seed="rl",
        course=args.course, dungeon=args.dungeon, visible=args.visible,
        max_steps=args.max_steps, reward=reward(args),
    )
    order = list(env.seeds)  # the seeds as handed out: run 0, 1, ...
    ends = {}
    obs = env.reset()
    while len(ends) < args.eval_runs:
        kw = {"action_masks": env.action_masks()} if masked else {}
        actions, _ = model.predict(obs, deterministic=False, **kw)
        before = list(env.seeds)
        obs, _, dones, infos = env.step(actions)
        for i, d in enumerate(dones):
            if d:
                seed = before[i]
                if order.index(seed) < args.eval_runs:
                    ends[seed] = infos[i]["final"]
                order.append(env.seeds[i])
    env.close()
    return [ends[s] for s in order[: args.eval_runs]]


def summary(ends):
    n = len(ends)
    return {
        "mean_depth": sum(e["deepest"] for e in ends) / n,
        "cleared": sum(e["cleared"] for e in ends),
        "died": sum(not e["cleared"] and not e["truncated"] for e in ends),
        "cut": sum(e["truncated"] for e in ends),
        "mean_steps": sum(e["steps"] for e in ends) / n,
    }


class Measure(BaseCallback):
    """Logs the training runs as they end, measures every args.eval_every."""

    def __init__(self, args, masked, done=0):
        """done: the steps already learned (a run resumed); the CSV files
        go on then."""
        super().__init__()
        self.args, self.masked = args, masked
        # (Resumed, the next measure after the steps learned.)
        self.next = (done // args.eval_every + 1) * args.eval_every if done else 0
        self.start = time.time()
        os.makedirs(args.out, exist_ok=True)
        mode = "a" if done else "w"
        self.train = open(os.path.join(args.out, "train.csv"), mode, newline="")
        self.tw = csv.writer(self.train, lineterminator="\n")
        self.eval = open(os.path.join(args.out, "eval.csv"), mode, newline="")
        self.ew = csv.writer(self.eval, lineterminator="\n")
        if not done:
            self.tw.writerow(["timesteps", "seed", "deepest", "cleared", "truncated", "steps", "over"])
            self.ew.writerow(["timesteps", "seconds", "mean_depth", "cleared", "died", "cut", "mean_steps", "depths", "causes"])

    def _on_step(self):
        for info in self.locals["infos"]:
            f = info.get("final")
            if f:
                self.tw.writerow([self.num_timesteps, f["seed"], f["deepest"], int(f["cleared"]), int(f["truncated"]), f["steps"], f["over"]])
        if self.num_timesteps >= self.next:
            self.measure()
            self.next += self.args.eval_every
        return True

    def measure(self):
        ends = evaluate(self.model, self.args, self.masked)
        s = summary(ends)
        depths = np.bincount([e["deepest"] for e in ends], minlength=6)[1:]
        causes = {}
        for e in ends:
            if not e["cleared"]:
                k = "（打ち切り）" if e["truncated"] else e["over"]
                causes[k] = causes.get(k, 0) + 1
        top = sorted(causes.items(), key=lambda kv: -kv[1])[:4]
        self.ew.writerow([
            self.num_timesteps, round(time.time() - self.start), f"{s['mean_depth']:.2f}",
            s["cleared"], s["died"], s["cut"], f"{s['mean_steps']:.0f}",
            " ".join(f"{f + 1}F:{n}" for f, n in enumerate(depths)),
            ", ".join(f"{k}:{n}" for k, n in top),
        ])
        self.eval.flush()
        self.train.flush()
        # (The model so far, for --resume after a stop.)
        self.model.save(os.path.join(self.args.out, "model"))
        print(f"{self.num_timesteps}\t{time.time() - self.start:.0f}s\tdepth {s['mean_depth']:.2f}\tcleared {s['cleared']}\tcut {s['cut']}", flush=True)

    def _on_training_end(self):
        self.measure()
        self.train.close()
        self.eval.close()


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--rlenv", default="./rlenv")
    p.add_argument("--algo", choices=["ppo", "maskable"], default="maskable")
    p.add_argument("--mask-obs", action="store_true")
    p.add_argument("--dungeon", default="gogo")
    p.add_argument("--course", default="5f")
    p.add_argument("--visible", action="store_true")
    p.add_argument("--max-steps", type=int, default=3000)
    p.add_argument("--food", type=float, default=0, help="the reward of a food picked up, for the first 3 of a run (rlenv's reward food)")
    p.add_argument("--scroll", type=float, default=0, help="the reward of a scroll for the room picked up, for the first 3 of a run (rlenv's reward scroll)")
    p.add_argument("--stairs", type=float, default=0, help="the weight of the shaping by the way to the stairs (rlenv's reward stairs)")
    p.add_argument("--steps", type=int, default=1_000_000)
    p.add_argument("--envs", type=int, default=16)
    p.add_argument("--n-steps", type=int, default=256)
    p.add_argument("--eval-every", type=int, default=100_000)
    p.add_argument("--eval-runs", type=int, default=100)
    p.add_argument("--eval-envs", type=int, default=16)
    p.add_argument("--seed", type=int, default=1)
    p.add_argument("--out", required=True)
    p.add_argument("--resume", action="store_true", help="go on from the model of --out (saved at each measure) to --steps in all; the training runs start again from the first seed")
    args = p.parse_args()
    torch.set_num_threads(max(os.cpu_count() - 1, 1))
    env = RogueVecEnv(
        args.rlenv, args.envs, mask_obs=args.mask_obs, seed="train",
        course=args.course, dungeon=args.dungeon, visible=args.visible,
        max_steps=args.max_steps, reward=reward(args),
    )
    masked = args.algo == "maskable"
    cls = MaskablePPO if masked else PPO
    saved = os.path.join(args.out, "model.zip")
    if args.resume and os.path.exists(saved):
        model = cls.load(saved, env=env, device="cpu")
        done = model.num_timesteps
        print(f"resumed at {done} steps", flush=True)
    else:
        model = cls(
            "MultiInputPolicy", env, n_steps=args.n_steps, batch_size=512, n_epochs=4,
            learning_rate=3e-4, gamma=0.995, gae_lambda=0.95, ent_coef=0.01,
            policy_kwargs={"features_extractor_class": RogueFeatures, "normalize_images": False},
            seed=args.seed, verbose=0, device="cpu",
        )
        done = 0
    model.learn(max(args.steps - done, 0), callback=Measure(args, masked, done), reset_num_timesteps=done == 0)
    model.save(os.path.join(args.out, "model"))
    env.close()


if __name__ == "__main__":
    main()
