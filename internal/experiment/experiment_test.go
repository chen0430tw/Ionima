package experiment

import (
	"reflect"
	"testing"

	"ionima/internal/life"
)

const seeds = 20

func batch(t *testing.T, c life.Config, n int) []Report {
	t.Helper()
	c.Seed = 3001 // 从未用于开发或调参的种子
	rs, err := Batch(c, n)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func TestSingleSurvives(t *testing.T) {
	for _, r := range batch(t, Presets["single"](), seeds) {
		if r.Termination != "completed" {
			t.Errorf("种子 %d：%s 于第 %d 轮", r.Config.Seed, r.Termination, r.Ticks)
		}
	}
}

// 调节：食物迁移后，有记忆组恢复摄食的比例应高于无记忆组。未恢复单独计数。
func TestRegulationAfterShift(t *testing.T) {
	count := func(memory bool) (alive, recovered, ticks int) {
		c := Presets["shift"]()
		c.Memory = memory
		for _, r := range batch(t, c, seeds) {
			v := r.Recovery[0]
			if v.Alive {
				alive++
			}
			if v.Recovered {
				recovered++
				ticks += v.Ticks
			}
		}
		return
	}
	a1, r1, t1 := count(true)
	a0, r0, t0 := count(false)
	t.Logf("有记忆：迁移时存活 %d/%d，恢复 %d，平均 %.1f 轮", a1, seeds, r1, ratio(float64(t1), r1))
	t.Logf("无记忆：迁移时存活 %d/%d，恢复 %d，平均 %.1f 轮", a0, seeds, r0, ratio(float64(t0), r0))
	if r1 <= r0 {
		t.Errorf("记忆没有带来优势：%d 对 %d", r1, r0)
	}
}

// nightSleep 是睡眠落在食物不生长时段的比例；该时段占全天一半。
func nightSleep(t *testing.T, vigilance float64) float64 {
	night, all := 0, 0
	for s := range uint64(seeds) {
		c := Presets["single"]()
		c.Seed, c.Trace = 3001+s, true
		c.StartGenes[life.Vigilance] = vigilance
		_, w, err := Run(c)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range w.Trace {
			if h := (row.Tick - 1) % c.DayLength; row.Action == "sleep" && row.Tick > 240 {
				all++
				if h < c.GrowFrom || h >= c.GrowTo {
					night++
				}
			}
		}
	}
	return ratio(float64(night), all)
}

// 睡眠节律来自习得的食物预期：削弱该机制，节律应随之减弱。
func TestSleepFollowsLearnedRhythm(t *testing.T) {
	with, without := nightSleep(t, 1), nightSleep(t, 0)
	t.Logf("夜间睡眠占比：有昼夜预期 %.2f，关闭 %.2f", with, without)
	if with < without+0.1 {
		t.Errorf("昼夜预期没有塑造睡眠")
	}
}

func TestBatchMatchesSequentialRuns(t *testing.T) {
	c := Presets["evolve"]()
	c.Ticks = 600
	for i, r := range batch(t, c, 4) {
		one := c
		one.Seed = 3001 + uint64(i)
		want, _, err := Run(one)
		if err != nil || !reflect.DeepEqual(r, want) {
			t.Fatalf("并行运行改变了种子 %d 的结果（%v）", one.Seed, err)
		}
	}
}
