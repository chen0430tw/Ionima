import json
import random
import subprocess
import sys

import pytest

from ionima.being import Being, DeadError
from ionima.body import ACTIONS
from ionima.senses import Percept, SimSenses
from ionima.sim import difference, rhythm, run
from ionima.store import Home

SEEDS = range(101, 109)  # 调参只用过 1-6
LIVABLE = ("office", "render", "server", "gamer")
QUIET = Percept(load=0.1, memory=0.5, disk_free=0.5, present=False)


@pytest.fixture(scope="module")
def lives():
    return {h: [run(h, 30, s, s) for s in SEEDS] for h in LIVABLE}


# ---- 30 天验收 ----

@pytest.mark.parametrize("habitat", LIVABLE)
def test_survives_30_days(lives, habitat):
    for t in lives[habitat]:
        assert t.being.alive
        assert min(t.energy) > 0.2


def test_dies_where_life_is_impossible():
    for s in SEEDS:
        assert not run("furnace", 30, s, s).being.alive


def test_sleep_rhythm_comes_from_the_habitat(lives):
    for h in ("office", "render", "gamer"):
        for t in lives[h]:
            assert rhythm(t.profile()["sleep"])[0] > 0.2, h
    for t in lives["server"]:  # 没有昼夜差异的环境不该长出节律
        assert rhythm(t.profile()["sleep"])[0] < 0.15


def test_same_genome_diverges_by_environment(lives):
    """差异必须来自环境，而不是随机噪声：异境差异要明显大于同境差异。"""
    for i, s in enumerate(SEEDS):
        office = lives["office"][i].profile()
        across = difference(office, lives["render"][i].profile())
        within = difference(office, run("office", 30, s, s + 1000).profile())
        assert across > 1.5 * within


def test_attachment_depends_on_company(lives):
    for a, b in zip(lives["office"], lives["server"]):
        assert a.being.mind.attachment > b.being.mind.attachment + 0.2


def test_controls_do_worse(lives):
    def mean_energy(ts):
        return sum(sum(t.energy) / len(t.energy) for t in ts) / len(ts)

    rng = random.Random(0)
    chance = [run("render", 30, s, s, policy=lambda *a: rng.choice(ACTIONS)) for s in SEEDS]
    assert mean_energy(chance) < mean_energy(lives["render"]) - 0.1
    naive = [run("render", 30, s, s, learning=False) for s in SEEDS]
    assert mean_energy(naive) < mean_energy(lives["render"])


# ---- 连续性与死亡 ----

def test_restart_is_the_same_individual(tmp_path):
    """中途存盘再读回，之后的一生必须与从未中断完全一致。"""
    def live(b, lo, hi, senses):
        for i in range(lo, hi):
            b.advance((i + 1) * 600, senses.sense(i * 600), hour=(i // 6) % 24)

    whole, s1 = Being.birth("x", 7, 0.0), SimSenses("office", 7)
    live(whole, 0, 1000, s1)
    half, s2 = Being.birth("x", 7, 0.0), SimSenses("office", 7)
    live(half, 0, 500, s2)
    Home(tmp_path).save(half)
    half = Home(tmp_path).load()
    live(half, 500, 1000, s2)
    assert half.to_dict() == whole.to_dict()


def test_step_size_does_not_change_fate():
    def final(tick):
        b = Being.birth("x", 7, 0.0)
        for i in range(int(5 * 86400 / tick)):
            b.advance((i + 1) * tick, QUIET, hour=int(i * tick // 3600) % 24)
        return b
    for tick in (10, 60, 600):
        b = final(tick)
        assert b.alive and b.body.energy > 0.5
        slept = sum(b.diary["sleep"]) / 5
        assert 5 < slept < 12


def test_offline_time_counts():
    b = Being.birth("x", 1, 0.0)
    e = b.body.energy
    b.advance(5 * 86400, QUIET)
    assert b.alive and b.body.energy < e - 0.1
    b.advance(200 * 86400, QUIET)
    assert not b.alive and b.died < 200 * 86400  # 死于休眠途中，而不是被发现时
    with pytest.raises(DeadError):
        b.advance(201 * 86400, QUIET)
    with pytest.raises(DeadError):
        b.care("feed", 201 * 86400)


def test_clock_going_backwards_is_harmless():
    b = Being.birth("x", 1, 1000.0)
    before = b.body.needs()
    b.advance(10.0, QUIET)
    assert b.body.needs() == before


def test_corrupt_state_is_never_replaced(tmp_path):
    (tmp_path / "being.json").write_text("{broken", encoding="utf-8")
    with pytest.raises(json.JSONDecodeError):
        Home(tmp_path).load()
    r = subprocess.run([sys.executable, "-m", "ionima", "--home", str(tmp_path), "birth", "x"], capture_output=True)
    assert r.returncode != 0
    assert (tmp_path / "being.json").read_text(encoding="utf-8") == "{broken"


def test_one_process_per_life(tmp_path):
    a, b = Home(tmp_path), Home(tmp_path)
    assert a.acquire() and not b.acquire()
    a.release()
    assert b.acquire()
    b.release()
