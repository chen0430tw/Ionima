"""加速模拟与验收指标。不接触真实存档，也不读取真实系统。"""
from __future__ import annotations

import math
from dataclasses import dataclass

from .being import Being
from .body import ACTIONS
from .senses import SimSenses

TICK = 600  # 模拟步长（秒）


@dataclass
class Trace:
    being: Being
    actions: list  # 每步的行动
    energy: list

    def profile(self, last_days: int = 10) -> dict[str, list[float]]:
        """最后若干天里，各钟点花在各行动上的时间比例。"""
        per_day = 86400 // TICK
        start = max(0, len(self.actions) - last_days * per_day)
        start -= start % per_day
        out = {a: [0.0] * 24 for a in ACTIONS}
        count = [0] * 24
        for i in range(start, len(self.actions)):
            h = (i * TICK // 3600) % 24
            out[self.actions[i]][h] += 1
            count[h] += 1
        return {a: [v / c if c else 0.0 for v, c in zip(out[a], count)] for a in ACTIONS}


def run(habitat: str, days: float = 30, seed: int = 1, env_seed: int = 1, learning: bool = True,
        policy=None) -> Trace:
    """policy 若给出，则取代心智做选择（对照实验用）。"""
    being = Being.birth("sim", seed, 0.0)
    being.mind.learning = learning
    if policy:
        being.mind.choose = policy
    senses = SimSenses(habitat, env_seed)
    actions, energy = [], []
    for i in range(int(days * 86400 / TICK)):
        start = i * TICK
        being.advance(start + TICK, senses.sense(start), hour=(start // 3600) % 24)
        actions.append(being.action)
        energy.append(being.body.energy)
        if not being.alive:
            break
    return Trace(being, actions, energy)


def rhythm(hours: list[float]) -> tuple[float, float]:
    """昼夜节律强度（0 = 全天均匀，1 = 全集中在一刻）与中心钟点。"""
    total = sum(hours)
    if total == 0:
        return 0.0, 0.0
    x = sum(v * math.cos(2 * math.pi * (h + 0.5) / 24) for h, v in enumerate(hours)) / total
    y = sum(v * math.sin(2 * math.pi * (h + 0.5) / 24) for h, v in enumerate(hours)) / total
    return math.hypot(x, y), (math.atan2(y, x) * 24 / (2 * math.pi)) % 24


def difference(a: dict, b: dict) -> float:
    """两个个体的作息差异：任一时刻行为不同的平均概率下界（0..1）。"""
    return sum(abs(a[k][h] - b[k][h]) for k in ACTIONS for h in range(24)) / 48
