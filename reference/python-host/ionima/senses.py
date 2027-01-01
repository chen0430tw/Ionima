"""感官：把宿主机翻译成生命体能感受的环境。只读，不看文件内容、窗口标题或按键。"""
from __future__ import annotations

import ctypes
import os
import random
import sys
from dataclasses import dataclass
from pathlib import Path

PRESENT_WITHIN_S = 300  # 5 分钟内有键鼠活动，视为主人在场


@dataclass
class Percept:
    load: float       # CPU 占用 0..1
    memory: float     # 内存占用 0..1
    disk_free: float  # 栖息磁盘的空闲比例 0..1
    present: bool     # 主人是否在场

    @property
    def food(self) -> float:
        """它吃的是宿主用不掉的算力：越闲食物越多，繁忙时几乎没有。"""
        return (1.0 - self.load) ** 2


def user_idle_seconds() -> float | None:
    """距上次键鼠输入的秒数；不支持的平台返回 None。"""
    if sys.platform != "win32":
        return None

    class LASTINPUTINFO(ctypes.Structure):
        _fields_ = [("cbSize", ctypes.c_uint), ("dwTime", ctypes.c_uint)]

    info = LASTINPUTINFO(cbSize=ctypes.sizeof(LASTINPUTINFO))
    if not ctypes.windll.user32.GetLastInputInfo(ctypes.byref(info)):
        return None
    # 两者都是 32 位毫秒计数，按 2^32 取模以跨过约 49.7 天的回绕
    now = ctypes.windll.kernel32.GetTickCount() & 0xFFFFFFFF
    return ((now - info.dwTime) & 0xFFFFFFFF) / 1000.0


class HostSenses:
    """真实宿主机。"""

    def __init__(self, home: Path):
        import psutil

        self._ps = psutil
        self._home = str(home)
        psutil.cpu_percent(None)  # 第一次调用只建立基线

    def sense(self, ts: float) -> Percept:
        disk = self._ps.disk_usage(self._home)
        idle = user_idle_seconds()
        return Percept(
            load=self._ps.cpu_percent(None) / 100.0,
            memory=self._ps.virtual_memory().percent / 100.0,
            disk_free=disk.free / disk.total,
            present=idle is not None and idle < PRESENT_WITHIN_S,
        )


def _span(hour: int, start: int, end: int) -> bool:
    return start <= hour < end if start <= end else hour >= start or hour < end


# 模拟栖息地：(忙碌时段, 忙时负载, 闲时负载, 主人在场时段, 内存, 磁盘空闲)
HABITATS = {
    "office": ((9, 18), 0.65, 0.08, (9, 18), 0.60, 0.40),   # 白天办公，夜里空闲
    "render": ((21, 8), 0.75, 0.10, (12, 20), 0.70, 0.30),  # 夜里渲染，白天空闲
    "server": ((0, 0), 0.15, 0.15, (0, 0), 0.50, 0.50),     # 平静但无人陪伴
    "gamer": ((18, 24), 0.80, 0.12, (17, 24), 0.75, 0.15),  # 傍晚打游戏；未参与调参，专用于验收
    "furnace": ((0, 24), 0.95, 0.95, (9, 18), 0.95, 0.03),  # 永远满载，应当活不下去
}


class SimSenses:
    """加速模拟用的假环境，与真实系统完全隔离。"""

    def __init__(self, habitat: str, seed: int):
        self.spec = HABITATS[habitat]
        self.rng = random.Random(f"{habitat}:{seed}")

    def sense(self, ts: float) -> Percept:
        busy, high, low, home, mem, disk = self.spec
        hour = int(ts // 3600) % 24  # 模拟时钟从 0 点起算，不受时区影响
        r = self.rng
        load = (high if _span(hour, *busy) else low) + r.gauss(0, 0.08)
        present = _span(hour, *home) and r.random() < 0.8
        return Percept(
            load=min(1.0, max(0.0, load)),
            memory=min(1.0, max(0.0, mem + r.gauss(0, 0.04))),
            disk_free=disk,
            present=present,
        )


def default_home() -> Path:
    env = os.environ.get("IONIMA_HOME")
    return Path(env) if env else Path(__file__).resolve().parent.parent / "life"
