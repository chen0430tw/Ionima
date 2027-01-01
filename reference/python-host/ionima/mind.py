"""心智：由需要产生驱力，由经验估计"此时此刻做什么最能缓解我"。

没有作息表，也没有 if hungry then eat。每个行动的得分是
    Σ 需要的紧迫度 × 经验中该行动在这个钟点对该需要的缓解速率
缓解速率从先天本能出发，随亲身经历改写，所以个性来自生活史。
"""
from __future__ import annotations

import math
import random
from dataclasses import dataclass, field

from .body import ACTIONS, FORAGE_GAIN, NEEDS
from .senses import Percept

WEIGHTS = {"hunger": 1.6, "fatigue": 1.0, "stress": 0.6, "boredom": 0.35, "loneliness": 0.35}

# 先天本能：每小时对各需要的预期改变（负数 = 缓解）
INSTINCT = {
    "forage": {"hunger": -0.07, "fatigue": 0.07, "boredom": 0.06, "loneliness": 0.02},
    "sleep": {"hunger": 0.009, "fatigue": -0.12, "stress": -0.05, "loneliness": 0.02},
    "explore": {"hunger": 0.03, "fatigue": 0.06, "boredom": -0.25, "loneliness": 0.02},
    "call": {"hunger": 0.02, "fatigue": 0.05, "boredom": 0.06, "loneliness": -0.20},
    "rest": {"hunger": 0.02, "fatigue": 0.03, "stress": -0.10, "boredom": 0.06, "loneliness": 0.02},
}

LEARN_RATE = 0.5      # 每小时经验的学习率
PERSISTENCE = 1.6     # 正在做的事更有吸引力，避免来回抖动
# 睡眠双过程：疲劳越过入睡阈值才困，降到清醒阈值以下才醒；习得的昼夜预期会移动阈值
SLEEP_ONSET = 0.55
SLEEP_WAKE = 0.10
VIGILANCE = 1.0
NOISE = 0.004


def _fresh_effects() -> dict:
    return {a: [[INSTINCT[a].get(n, 0.0) for n in NEEDS] for _ in range(24)] for a in ACTIONS}


@dataclass
class Mind:
    effects: dict = field(default_factory=_fresh_effects)
    # 对栖息地的预期：每个钟点的 [负载, 主人在场]
    habit: list = field(default_factory=lambda: [[0.3, 0.3] for _ in range(24)])
    attachment: float = 0.5  # 呼唤得到回应则增长，落空则消退
    wariness: float = 0.2    # 长期压力留下的警觉
    learning: bool = True    # 仅供对照实验关闭

    def novelty(self, p: Percept, hour: int) -> float:
        load, present = self.habit[hour]
        return min(1.0, 0.6 * abs(p.load - load) + 0.4 * abs(float(p.present) - present))

    def alertness(self, hour: int) -> float:
        """此刻睡觉的机会成本：预期食物比全天平均多出多少（-1..1）。完全来自习得的预期。"""
        food = [(1 - load) ** 2 for load, _ in self.habit]
        return food[hour] - sum(food) / 24

    def scores(self, needs: dict[str, float], hour: int, asleep: bool = False) -> dict[str, float]:
        weight = dict(WEIGHTS)
        weight["loneliness"] *= 0.4 + 1.2 * self.attachment
        weight["stress"] *= 0.8 + self.wariness
        weight["boredom"] *= 1.2 - self.wariness
        s = {
            a: -sum(weight[n] * 2 * needs[n] * self.effects[a][hour][i] for i, n in enumerate(NEEDS))
            for a in ACTIONS
        }
        threshold = (SLEEP_WAKE if asleep else SLEEP_ONSET) + VIGILANCE * self.alertness(hour)
        if needs["fatigue"] < min(0.95, max(0.05, threshold)):
            s["sleep"] = min(s["sleep"], 0.0) - 0.05  # 不困
        return s

    def choose(self, needs: dict[str, float], hour: int, current: str, rng: random.Random) -> str:
        s = self.scores(needs, hour, current == "sleep")
        if s[current] > 0:
            s[current] *= PERSISTENCE
        return max(ACTIONS, key=lambda a: s[a] + rng.gauss(0, NOISE))

    def learn(self, action: str, before: dict, after: dict, p: Percept, hour: int, dt: float) -> None:
        if not self.learning or dt <= 0:
            return
        rate = 1 - math.exp(-LEARN_RATE * dt)
        for h, share in ((hour, 1.0), ((hour - 1) % 24, 0.25), ((hour + 1) % 24, 0.25)):
            row = self.effects[action][h]
            for i, n in enumerate(NEEDS):
                # 需要已触底时看不出行动的效果；触顶则恰恰说明它没有用，要学
                if after[n] > 0.02:
                    row[i] += rate * share * ((after[n] - before[n]) / dt - row[i])

        if action == "explore":
            # 探索时顺便看清此刻有多少食物，不必亲口去试
            row = self.effects["forage"][hour]
            seen = 0.04 - FORAGE_GAIN * p.food * (1 - 0.6 * after["fatigue"])
            row[0] += rate * (seen - row[0])
        if action == "call":
            self.attachment += 0.05 * dt * (float(p.present) - self.attachment)

        slow = 1 - math.exp(-0.15 * dt)
        self.habit[hour][0] += slow * (p.load - self.habit[hour][0])
        self.habit[hour][1] += slow * (float(p.present) - self.habit[hour][1])
        self.wariness += (1 - math.exp(-dt / 120)) * (after["stress"] - self.wariness)
