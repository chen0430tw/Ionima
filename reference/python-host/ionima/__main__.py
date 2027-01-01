"""命令行入口：python -m ionima <命令>"""
from __future__ import annotations

import argparse
import os
import secrets
import sys
import time
from datetime import datetime
from pathlib import Path

from .being import Being
from .body import ACTIONS
from .senses import HABITATS, HostSenses, default_home
from .store import Home

NEED_ZH = {"hunger": "饥饿", "fatigue": "疲劳", "stress": "压力", "boredom": "无聊", "loneliness": "孤独"}
ACTION_ZH = {"forage": "觅食", "sleep": "睡眠", "explore": "探索", "call": "呼唤", "rest": "静息"}
SAVE_EVERY_S = 60


def bar(x: float, width: int = 24) -> str:
    n = round(x * width)
    return "█" * n + "░" * (width - n)


def render(b: Being) -> str:
    out = [f"{b.name}   {b.age_days:.2f} 天   " + ("活着" if b.alive else f"已死去（{b.cause}）"), ""]
    out.append(f"  能量  {bar(b.body.energy)} {b.body.energy:4.0%}")
    out += [f"  {NEED_ZH[k]}  {bar(v)} {v:4.0%}" for k, v in b.body.needs().items() if k != "hunger"]
    if b.alive:
        out += ["", f"  正在：{ACTION_ZH[b.action]}"]
    out.append(f"  依恋 {b.mind.attachment:.2f}   警觉 {b.mind.wariness:.2f}")
    out += ["", "  最近的记忆"]
    out += [f"    {datetime.fromtimestamp(t):%m-%d %H:%M}  {text}" for t, _, text in b.memories[-6:]]
    return "\n".join(out)


def need_being(home: Home) -> Being:
    if not home.exists():
        sys.exit("这里还没有生命。先运行：python -m ionima birth <名字>")
    return home.load()


def cmd_birth(home: Home, args) -> None:
    if not home.acquire():
        sys.exit("它正在运行。")
    if home.exists():
        old = home.load()
        if old.alive:
            sys.exit(f"{old.name} 还活着，一个栖息地只能住一个生命。")
        print(f"{old.name} 已安葬于 {home.bury(old)}")
    being = Being.birth(args.name, secrets.randbits(32), time.time())
    home.save(being)
    print(f"{being.name} 出生了。运行 python -m ionima live 让它活起来。")


def cmd_live(home: Home, args) -> None:
    if not home.acquire():
        sys.exit("它已经在另一个窗口里活着。")
    being = need_being(home)
    if not being.alive:
        sys.exit(render(being))
    senses = HostSenses(home.path)
    if sys.stdout.isatty():
        os.system("")  # 让旧版 Windows 控制台启用 ANSI
    time.sleep(1)  # 等 CPU 基线
    saved, stopping = 0.0, False
    try:
        while being.alive and not stopping:
            now = time.time()
            being.advance(now, senses.sense(now))
            for kind in home.collect():
                if kind == "stop":
                    stopping = True
                elif kind in ("feed", "touch") and being.alive:
                    being.care(kind, now)
            if now - saved >= SAVE_EVERY_S or not being.alive:
                home.save(being)
                saved = now
            if sys.stdout.isatty():
                print("\x1b[2J\x1b[H" + render(being) + "\n\n  Ctrl+C 让它休眠", flush=True)
            if being.alive and not stopping:
                time.sleep(args.interval)
    except KeyboardInterrupt:
        pass
    finally:
        home.save(being)
        home.release()
    print(f"\n{being.name} " + ("进入休眠。" if being.alive else f"死去了：{being.cause}。"))


def cmd_status(home: Home, args) -> None:
    print(render(need_being(home)))


def cmd_care(home: Home, args) -> None:
    being = need_being(home)
    if not being.alive:
        sys.exit(f"{being.name} 已经死去。")
    if args.cmd == "stop":
        if home.acquire():
            sys.exit(f"{being.name} 本来就在休眠。")
    home.post(args.cmd)
    print("已送达；它若在休眠，醒来时会收到。" if args.cmd != "stop" else "已请它休眠。")


def cmd_memories(home: Home, args) -> None:
    for t, w, text in need_being(home).memories:
        print(f"{datetime.fromtimestamp(t):%Y-%m-%d %H:%M}  [{w:.1f}] {text}")


def cmd_sim(home: Home, args) -> None:
    from .sim import rhythm, run

    t = run(args.habitat, args.days, args.seed)
    b = t.being
    print(f"栖息地 {args.habitat}：" + (f"存活 {b.age_days:.0f} 天" if b.alive else f"第 {b.age_days:.1f} 天死于{b.cause}"))
    print(f"能量 最低 {min(t.energy):.0%} 平均 {sum(t.energy) / len(t.energy):.0%}   "
          f"依恋 {b.mind.attachment:.2f}   警觉 {b.mind.wariness:.2f}")
    print("最后 10 天的作息（每格 1 小时，0 点起）")
    for a, hours in t.profile().items():
        strength, centre = rhythm(hours)
        cells = "".join(" ░▒▓█"[min(4, round(v * 4))] for v in hours)
        print(f"  {ACTION_ZH[a]} |{cells}| 每天 {sum(hours):4.1f} 时  节律 {strength:.2f}  中心 {centre:4.1f} 点")


def main() -> None:
    for s in (sys.stdout, sys.stderr):
        s.reconfigure(encoding="utf-8")
    ap = argparse.ArgumentParser(prog="ionima", description="栖居在这台电脑里的电子生命体")
    ap.add_argument("--home", type=Path, default=default_home(), help="栖息目录")
    sub = ap.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("birth", help="诞生一个新生命")
    p.add_argument("name")
    p.set_defaults(fn=cmd_birth)
    p = sub.add_parser("live", help="让它活着（前台运行）")
    p.add_argument("--interval", type=float, default=10, help="心跳间隔秒数")
    p.set_defaults(fn=cmd_live)
    sub.add_parser("status", help="看看它").set_defaults(fn=cmd_status)
    sub.add_parser("memories", help="读它的记忆").set_defaults(fn=cmd_memories)
    for name, text in (("feed", "喂它"), ("touch", "碰碰它"), ("stop", "请它休眠")):
        sub.add_parser(name, help=text).set_defaults(fn=cmd_care)
    p = sub.add_parser("sim", help="加速模拟，不影响真实个体")
    p.add_argument("habitat", choices=HABITATS)
    p.add_argument("--days", type=float, default=30)
    p.add_argument("--seed", type=int, default=1)
    p.set_defaults(fn=cmd_sim)
    args = ap.parse_args()
    args.fn(Home(args.home), args)


if __name__ == "__main__":
    main()
