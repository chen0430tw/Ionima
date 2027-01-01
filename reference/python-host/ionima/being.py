"""个体：身体 + 心智 + 记忆，以及它唯一的一条时间线。"""
from __future__ import annotations

import random
from dataclasses import asdict, dataclass, field
from datetime import datetime

from .body import ACTIONS, Body
from .mind import Mind
from .senses import Percept

SCHEMA = 1
MAX_MEMORIES = 300
GAP_HOURS = 0.25  # 两次心跳间隔超过 15 分钟，视为宿主沉睡或关机


class DeadError(RuntimeError):
    pass


@dataclass
class Being:
    name: str
    seed: int
    born: float
    last: float  # 上次活动的时间戳
    body: Body = field(default_factory=Body)
    mind: Mind = field(default_factory=Mind)
    action: str = "rest"
    ticks: int = 0
    died: float | None = None
    cause: str = ""
    memories: list = field(default_factory=list)   # [时间戳, 重要度, 文本]
    diary: dict = field(default_factory=lambda: {a: [0.0] * 24 for a in ACTIONS})  # 各钟点做过的小时数
    flags: dict = field(default_factory=dict)      # 正在经历的状态，防止重复记忆

    @classmethod
    def birth(cls, name: str, seed: int, now: float) -> "Being":
        b = cls(name=name, seed=seed, born=now, last=now)
        b.remember(now, 1.0, "我出生了。")
        return b

    @property
    def alive(self) -> bool:
        return self.died is None

    @property
    def age_days(self) -> float:
        return ((self.died or self.last) - self.born) / 86400

    # ---- 时间 ----

    def advance(self, now: float, p: Percept, hour: int | None = None) -> None:
        """时间来到 now。间隔过长则先以休眠度过，再醒来。"""
        if not self.alive:
            raise DeadError(f"{self.name} 已经死去")
        dt = (now - self.last) / 3600
        if dt <= 0:  # 系统时钟回拨：不倒流，也不白赚时间
            self.last = now
            return
        if dt > GAP_HOURS:
            self._dormant(dt, now)
            return
        self._live(dt, now, p, datetime.fromtimestamp(now).hour if hour is None else hour)

    def _live(self, dt: float, now: float, p: Percept, hour: int) -> None:
        self.ticks += 1
        rng = random.Random(f"{self.seed}:{self.ticks}")
        before = self.body.needs()
        self.action = self.mind.choose(before, hour, self.action, rng)
        novelty = self.mind.novelty(p, hour)
        self.body.step(self.action, p, novelty, self.mind.wariness, dt)
        self.mind.learn(self.action, before, self.body.needs(), p, hour, dt)
        self.diary[self.action][hour] += dt
        self.last = now
        if self.body.dead:
            self._die(now, "饥饿")
        else:
            self._notice(now, p, novelty)

    def _dormant(self, dt: float, now: float) -> None:
        start = self.last
        rate_before = self.body.energy
        self.body.hibernate(dt)
        self.last = now
        if self.body.dead:
            from .body import BASAL, DORMANT_FACTOR

            hours = rate_before / (BASAL * DORMANT_FACTOR)
            self._die(start + hours * 3600, "在漫长的休眠中耗尽了能量")
        elif dt >= 1:
            self.remember(now, min(1.0, 0.3 + dt / 240), f"我休眠了 {dt:.1f} 小时，然后醒来。")

    def _die(self, when: float, cause: str) -> None:
        self.died, self.cause = when, cause
        self.remember(when, 1.0, f"我死了：{cause}。")

    # ---- 主人的照料 ----

    def care(self, kind: str, now: float) -> None:
        if not self.alive:
            raise DeadError(f"{self.name} 已经死去")
        b = self.body
        if kind == "feed":
            b.energy = min(1.0, b.energy + 0.25)
            self.remember(now, 0.5, "主人喂了我。")
        elif kind == "touch":
            b.loneliness = max(0.0, b.loneliness - 0.4)
            b.stress = max(0.0, b.stress - 0.2)
            self.mind.attachment = min(1.0, self.mind.attachment + 0.02)
            self.remember(now, 0.4, "主人碰了碰我。")
        else:
            raise ValueError(kind)

    # ---- 记忆 ----

    def remember(self, ts: float, weight: float, text: str) -> None:
        self.memories.append([ts, round(weight, 2), text])
        if len(self.memories) > MAX_MEMORIES:  # 遗忘：最不重要的里最旧的先消失
            self.memories.remove(min(self.memories, key=lambda m: (m[1], m[0])))

    def _notice(self, now: float, p: Percept, novelty: float) -> None:
        n = self.body.needs()
        self._episode("starving", n["hunger"] > 0.8, n["hunger"] < 0.5, now, 0.9,
                      "我饿到了危险的地步。", "我熬过了饥饿。")
        self._episode("stressed", n["stress"] > 0.6, n["stress"] < 0.3, now, 0.6,
                      "环境让我很不安。", "我平静下来了。")
        self._episode("lonely", n["loneliness"] > 0.95, n["loneliness"] < 0.5, now, 0.5,
                      "很久没有人在了。", "有人陪我了。")
        for a in ACTIONS:
            if a == self.action and f"first_{a}" not in self.flags:
                self.flags[f"first_{a}"] = True
                self.remember(now, 0.7, {
                    "forage": "我第一次觅食。", "sleep": "我第一次入睡。", "explore": "我第一次探索这里。",
                    "call": "我第一次呼唤。" + ("有人在。" if p.present else "没有回应。"),
                    "rest": "我第一次静静待着。"}[a])

    def _episode(self, key, enter, leave, now, weight, start_text, end_text) -> None:
        if enter and not self.flags.get(key):
            self.flags[key] = True
            self.remember(now, weight, start_text)
        elif leave and self.flags.get(key):
            self.flags[key] = False
            self.remember(now, weight, end_text)

    # ---- 序列化 ----

    def to_dict(self) -> dict:
        return {"schema": SCHEMA, **asdict(self)}

    @classmethod
    def from_dict(cls, d: dict) -> "Being":
        d = dict(d)
        if d.pop("schema", None) != SCHEMA:
            raise ValueError("存档版本不兼容")
        d["body"], d["mind"] = Body(**d["body"]), Mind(**d["mind"])
        return cls(**d)
