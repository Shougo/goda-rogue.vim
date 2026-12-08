"""goda-rogue runs (cmd/rlenv, over its pipe) as a VecEnv of Stable-Baselines3.

The runs go side by side in one rlenv process, which starts the next seed in a
run over; this passes on what SB3 expects of it: the last observation of a run
(terminal_observation), whether it was cut (TimeLimit.truncated), its return
and length (episode), and the end of the run as rlenv told it (final).
"""

import base64
import json
import subprocess

import gymnasium as gym
import numpy as np
from stable_baselines3.common.vec_env import VecEnv

# How the bytes of each channel of the grid are scaled into 0..1.
SCALES = {"enemy": 5.0, "enemy_hp": 100.0}


class RogueVecEnv(VecEnv):
    """n runs of rlenv.

    exe: the rlenv command; config: the fields of its reset (dungeon, course,
    seed, view, visible, max_steps, reward); mask_obs: add the mask of the
    actions to the stats (to give a learner without masking the same
    knowledge).
    """

    def __init__(self, exe, n, mask_obs=False, **config):
        self.proc = subprocess.Popen(
            [exe], stdin=subprocess.PIPE, stdout=subprocess.PIPE, bufsize=1 << 20
        )
        self.mask_obs = mask_obs
        self.render_mode = None
        r = self._call(dict(config, cmd="reset", n=n))
        self.actions, self.channels, self.stat_names = r["actions"], r["channels"], r["stats"]
        self.view = r["view"]
        self.scale = np.array(
            [SCALES.get(c, 1.0) for c in self.channels], dtype=np.float32
        ).reshape(-1, 1, 1)
        stats = len(self.stat_names) + (len(self.actions) if mask_obs else 0)
        space = gym.spaces.Dict(
            {
                "grid": gym.spaces.Box(0, 1, (len(self.channels), self.view, self.view), np.float32),
                "stats": gym.spaces.Box(-np.inf, np.inf, (stats,), np.float32),
            }
        )
        super().__init__(n, space, gym.spaces.Discrete(len(self.actions)))
        self._set(r["obs"])
        self._returns = np.zeros(n)
        self._lengths = np.zeros(n, dtype=np.int64)
        self._actions = None

    def _call(self, req):
        self.proc.stdin.write(json.dumps(req).encode() + b"\n")
        self.proc.stdin.flush()
        a = json.loads(self.proc.stdout.readline())
        if "error" in a:
            raise RuntimeError("rlenv: " + a["error"])
        return a

    def _one(self, o):
        grid = np.frombuffer(base64.b64decode(o["grid"]), dtype=np.uint8)
        grid = grid.reshape(len(self.channels), self.view, self.view) / self.scale
        mask = np.array([(o["mask"] >> a) & 1 for a in range(len(self.actions))], dtype=bool)
        stats = np.asarray(o["stats"], dtype=np.float32)
        if self.mask_obs:
            stats = np.concatenate([stats, mask.astype(np.float32)])
        return grid.astype(np.float32), stats, mask

    def _set(self, obs):
        one = [self._one(o) for o in obs]
        self.grid = np.stack([g for g, _, _ in one])
        self.stats = np.stack([s for _, s, _ in one])
        self.masks = np.stack([m for _, _, m in one])
        self.seeds = [o["seed"] for o in obs]

    def _obs(self):
        return {"grid": self.grid.copy(), "stats": self.stats.copy()}

    def reset(self):
        return self._obs()

    def step_async(self, actions):
        self._actions = [int(a) for a in actions]

    def step_wait(self):
        res = self._call({"cmd": "step", "actions": self._actions})["results"]
        rewards = np.array([x["reward"] for x in res], dtype=np.float32)
        dones = np.array([bool(x["final"]) if "final" in x else False for x in res])
        self._returns += rewards
        self._lengths += 1
        infos = []
        for i, x in enumerate(res):
            info = {"parts": x["parts"]}
            f = x.get("final")
            if f:
                g, s, _ = self._one(f["obs"])
                info["terminal_observation"] = {"grid": g, "stats": s}
                info["TimeLimit.truncated"] = f["truncated"]
                info["episode"] = {"r": float(self._returns[i]), "l": int(self._lengths[i])}
                info["final"] = {k: v for k, v in f.items() if k != "obs"}
                self._returns[i], self._lengths[i] = 0, 0
            infos.append(info)
        self._set([x["obs"] for x in res])
        return self._obs(), rewards, dones, infos

    def action_masks(self):
        return self.masks.copy()

    def close(self):
        if self.proc.poll() is None:
            self.proc.stdin.close()
            self.proc.wait()

    # What VecEnv asks for besides; the runs are all alike.
    def get_attr(self, name, indices=None):
        return [getattr(self, name)] * len(self._indices(indices))

    def set_attr(self, name, value, indices=None):
        setattr(self, name, value)

    def env_method(self, method, *args, indices=None, **kwargs):
        if method == "action_masks":
            m = self.action_masks()
            return [m[i] for i in self._indices(indices)]
        raise NotImplementedError(method)

    def env_is_wrapped(self, wrapper_class, indices=None):
        return [False] * len(self._indices(indices))

    def _indices(self, indices):
        if indices is None:
            return range(self.num_envs)
        if isinstance(indices, int):
            return [indices]
        return indices
