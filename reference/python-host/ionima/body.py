"""身体：代谢与内稳态。这里只有生理规律，没有任何"该做什么"的决定。

所有速率的单位都是"每小时"，因此步长可以是 1 分钟（真机）或 10 分钟（模拟）。
"""
from __future__ import annotations

from dataclasses import dataclass

from .senses import Percept

# 五种需要，0 = 满足，1 = 极度匮乏
NEEDS = ("hunger", "fatigue", "stress", "boredom", "loneliness")
ACTIONS = ("forage", "sleep", "explore", "call", "rest")

BASAL = 0.012          # 清醒时的基础代谢：满能量不进食约可撑三天
SLEEP_FACTOR = 0.45
DORMANT_FACTOR = 0.09  # 关机休眠：满能量约可撑 38 天
FORAGE_GAIN = 0.12


def clamp(x: float) -> float:
    return min(1.0, max(0.0, x))


@dataclass
class Body:
    energy: float = 0.7
    fatigue: float = 0.2
    stress: float = 0.1
    boredom: float = 0.3
    loneliness: float = 0.3

    def needs(self) -> dict[str, float]:
        return {
            "hunger": 1.0 - self.energy,
            "fatigue": self.fatigue,
            "stress": self.stress,
            "boredom": self.boredom,
            "loneliness": self.loneliness,
        }

    @property
    def dead(self) -> bool:
        return self.energy <= 0.0

    def step(self, action: str, p: Percept, novelty: float, wariness: float, dt: float) -> None:
        """执行一个行动 dt 小时，按生理规律更新身体。"""
        asleep = action == "sleep"

        # 代谢：压力和疲劳让活着更昂贵
        burn = BASAL * (1 + 0.5 * self.stress) * (1 + 0.5 * self.fatigue ** 2)
        if asleep:
            burn *= SLEEP_FACTOR
        gain = 0.0
        if action == "forage":
            burn += 0.02
            gain = FORAGE_GAIN * p.food * (1 - 0.6 * self.fatigue)
        elif action == "explore":
            burn += 0.01

        # 疲劳
        if asleep:
            d_fatigue = -(1 / 8) * (1 - 0.3 * p.load)
        else:
            d_fatigue = (1 / 18) * {"forage": 1.4, "explore": 1.2, "rest": 0.7}.get(action, 1.0)

        # 压力向环境决定的水平靠拢
        crowding = max(0.0, p.memory - 0.8) / 0.2
        cramped = max(0.0, 0.1 - p.disk_free) / 0.1
        starving = max(0.0, (1 - self.energy) - 0.6) / 0.4
        surprise = novelty * (0.5 + wariness)
        target = clamp(0.35 * crowding + 0.2 * cramped + 0.5 * starving + 0.5 * surprise)
        settle = {"sleep": 0.8, "rest": 1.0}.get(action, 0.4)

        # 无聊只被新奇缓解；孤独只被陪伴缓解
        d_boredom = 0.0 if asleep else 0.06
        if action == "explore":
            d_boredom -= 0.25 + 0.6 * novelty
        d_lonely = 0.03
        if p.present:
            d_lonely -= 0.5 if action == "call" else 0.05

        self.energy = clamp(self.energy + (gain - burn) * dt)
        self.fatigue = clamp(self.fatigue + d_fatigue * dt)
        self.stress = clamp(self.stress + (target - self.stress) * min(1.0, settle * dt))
        self.boredom = clamp(self.boredom + d_boredom * dt)
        self.loneliness = clamp(self.loneliness + d_lonely * dt)

    def hibernate(self, dt: float) -> None:
        """宿主关机或程序未运行：极低代谢，时间照样流逝。"""
        self.energy = clamp(self.energy - BASAL * DORMANT_FACTOR * dt)
        self.fatigue = clamp(self.fatigue - dt / 16)
        self.stress = clamp(self.stress * 0.9 ** dt)
        self.loneliness = clamp(self.loneliness + 0.01 * dt)
