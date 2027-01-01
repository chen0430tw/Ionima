"""存续：一个目录只住一个生命。原子写入，独占运行。"""
from __future__ import annotations

import json
import os
import time
import uuid
from pathlib import Path

from .being import Being


class Home:
    def __init__(self, path: Path):
        self.path = Path(path)
        self.state = self.path / "being.json"
        self.inbox = self.path / "inbox"
        self._lock = None

    def exists(self) -> bool:
        return self.state.exists()

    def load(self) -> Being:
        # 损坏时直接报错：绝不悄悄用一个新生命顶替旧的
        return Being.from_dict(json.loads(self.state.read_text(encoding="utf-8")))

    def save(self, being: Being) -> None:
        self.path.mkdir(parents=True, exist_ok=True)
        tmp = self.state.with_suffix(".tmp")
        with open(tmp, "w", encoding="utf-8") as f:
            json.dump(being.to_dict(), f, ensure_ascii=False)
            f.flush()
            os.fsync(f.fileno())
        for attempt in range(5):
            try:
                os.replace(tmp, self.state)
                return
            except PermissionError:  # Windows 上杀毒软件或读者可能短暂占用
                if attempt == 4:
                    raise
                time.sleep(0.1)

    def bury(self, being: Being) -> Path:
        """把死者移入墓地，为新生命腾出位置。"""
        yard = self.path / "graveyard"
        yard.mkdir(exist_ok=True)
        grave = yard / f"{int(being.died)}-{being.seed}.json"
        os.replace(self.state, grave)
        return grave

    # ---- 独占锁：进程退出或崩溃时由系统自动释放 ----

    def acquire(self) -> bool:
        self.path.mkdir(parents=True, exist_ok=True)
        f = open(self.path / "lock", "a+b")
        try:
            f.seek(0)
            if os.name == "nt":
                import msvcrt

                msvcrt.locking(f.fileno(), msvcrt.LK_NBLCK, 1)
            else:
                import fcntl

                fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            f.close()
            return False
        self._lock = f
        return True

    def release(self) -> None:
        if self._lock:
            self._lock.close()
            self._lock = None

    # ---- 信箱：其他命令通过它与正在运行的生命交流 ----

    def post(self, kind: str) -> None:
        self.inbox.mkdir(parents=True, exist_ok=True)
        (self.inbox / f"{time.time_ns()}-{uuid.uuid4().hex[:6]}.{kind}").touch()

    def collect(self) -> list[str]:
        if not self.inbox.exists():
            return []
        kinds = []
        for f in sorted(self.inbox.iterdir()):
            kinds.append(f.suffix[1:])
            f.unlink()
        return kinds
