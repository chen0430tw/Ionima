package experiment

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"ionima/internal/life"
)

// 四组之间除种子、中性标记与所研究的因素外，配置必须完全相同；第一水平就是现行默认值。
func TestOnlyOneFactorChanges(t *testing.T) {
	restore := map[string]func(c, base *life.Config){
		"maturity": func(c, base *life.Config) { c.Maturity = base.Maturity },
		"gut": func(c, base *life.Config) {
			c.DigestLoss, c.DigestRate = base.DigestLoss, base.DigestRate
		},
		"habitat": func(c, base *life.Config) {
			c.Patches = slices.Clone(c.Patches)
			for i := range c.Patches {
				c.Patches[i].W, c.Patches[i].H = base.Patches[i].W, base.Patches[i].H
			}
		},
	}
	restore["fatigue"] = func(c, base *life.Config) { c.FatigueCost = base.FatigueCost }
	restore["revert"] = func(c, base *life.Config) {
		for _, name := range []string{"maturity", "habitat", "gut", "fatigue"} {
			restore[name](c, base)
		}
	}
	for name, f := range Factors {
		base := Presets["evolve"]()
		seen := map[uint64]bool{}
		for i, c := range factorConfigs(base, 10, f) {
			if c.Neutral != (i%2 == 1) || seen[c.Seed] {
				t.Fatalf("%s 第 %d 组设置错误", name, i)
			}
			seen[c.Seed] = true
			c.Seed, c.Neutral = base.Seed, base.Neutral
			if same := reflect.DeepEqual(c, base); same != (i < 2) {
				t.Fatalf("%s 第 %d 组与默认值相同：%v", name, i, same)
			}
			restore[name](&c, &base)
			if !reflect.DeepEqual(c, base) {
				t.Fatalf("%s 第 %d 组改动了其他参数", name, i)
			}
		}
		if !reflect.DeepEqual(base, Presets["evolve"]()) {
			t.Fatalf("%s 改动了原配置", name)
		}
	}
}

func TestInteraction(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	sample := func(mu float64) []float64 {
		vs := make([]float64, 100)
		for i := range vs {
			vs[i] = mu + rng.NormFloat64()
		}
		return vs
	}
	// 两臂效应同为 −2：没有交互
	if x := interact("x", [4][]float64{sample(0), sample(2), sample(3), sample(5)}, rng); x.Low > 0 || x.High < 0 {
		t.Errorf("无交互却被判为有：%+v", x)
	}
	// 第二臂效应为 −2，第一臂为 0
	if x := interact("x", [4][]float64{sample(0), sample(0), sample(0), sample(2)}, rng); x.High >= 0 {
		t.Errorf("漏掉了交互：%+v", x)
	}
}

// 即时肠道确实等同于"吃下即可用"：没有损耗，且除非储备已满，只留有当轮刚吃下的食物。
func TestInstantGut(t *testing.T) {
	c := Presets["evolve"]()
	c.Seed, c.Ticks = 3001, 1500
	Factors["gut"].Levels[1].Edit(&c)
	w, err := life.New(c)
	if err != nil {
		t.Fatal(err)
	}
	ate := 0
	for range c.Ticks {
		before := map[int]int64{}
		for _, o := range w.Living() {
			before[o.ID] = o.Life.Intake
		}
		if err := w.Step(); err != nil {
			t.Fatal(err)
		}
		for _, o := range w.Living() {
			fresh := o.Life.Intake - before[o.ID]
			if fresh > 0 {
				ate++
			}
			// 结算在消化之后扣除代谢与活动，故"已满"留出这一轮的开销
			if o.Gut.Content > fresh && o.Reserve < c.EnergyCap-c.BirthCost && o.Mind.Last != life.Reproduce {
				t.Fatalf("第 %d 轮个体 %d 有 %d 未消化，储备仅 %d", w.Tick, o.ID, o.Gut.Content-fresh, o.Reserve)
			}
			if o.Life.Waste != 0 {
				t.Fatal("仍有消化损耗")
			}
		}
	}
	if ate == 0 {
		t.Fatal("没有进食，测试无效")
	}
}
