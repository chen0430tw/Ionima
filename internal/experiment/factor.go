package experiment

import (
	"math/rand/v2"
	"slices"

	"ionima/internal/life"
)

// Factor 是一个对照：两种水平只差 Edit 所列的改动。除 revert 外都只改一项。
type Factor struct {
	Name   string
	Levels [2]Level
}

// Level 是因素的一个水平。
type Level struct {
	Label string
	Edit  func(*life.Config)
}

// Factors 是可用的单因素对照。第一水平是 evolve 的现行默认值。
var Factors = map[string]Factor{
	"maturity": {"成熟期", [2]Level{
		{"48", func(c *life.Config) { c.Maturity = 48 }},
		{"0", func(c *life.Config) { c.Maturity = 0 }},
	}},
	"habitat": {"食物区", [2]Level{
		{"4×4", func(c *life.Config) { resize(c, 4) }},
		{"3×3", func(c *life.Config) { resize(c, 3) }},
	}},
	// 即时：无损耗，且每轮清空，吃下的食物下一轮即可用。
	// 容量不变：清空后它不构成限制，调大反而成为额外的储能库。
	"gut": {"肠道", [2]Level{
		{"逐轮消化", func(*life.Config) {}},
		{"即时", instantGut},
	}},
	"fatigue": {"疲劳成本", [2]Level{
		{"有", func(*life.Config) {}},
		{"无", func(c *life.Config) { c.FatigueCost = 0 }},
	}},
	// 同时还原以上四项，使配置尽量接近最初的机体
	"revert": {"四项改动", [2]Level{
		{"保留", func(*life.Config) {}},
		{"全部还原", func(c *life.Config) {
			c.Maturity, c.FatigueCost = 0, 0
			resize(c, 3)
			instantGut(c)
		}},
	}},
}

func instantGut(c *life.Config) { c.DigestLoss, c.DigestRate = 0, c.GutCap }

// resize 改变每片食物区的边长，左上角与每格补给不变。
func resize(c *life.Config, side int) {
	c.Patches = slices.Clone(c.Patches)
	for i := range c.Patches {
		c.Patches[i].W, c.Patches[i].H = side, side
	}
}

// Arm 是因素某一水平下的选择组与中性组。
type Arm struct {
	Level      string      `json:"level"`
	Contrasts  []Contrast  `json:"selected_vs_neutral"`
	Extinct    [2]int      `json:"extinct"` // 选择组、中性组
	Population [2]float64  `json:"mean_final_population"`
	Births     [2]float64  `json:"mean_births"`
	Reports    [2][]Report `json:"reports"`
}

// Interaction 是一个性状的选择效应在两个水平之间的差。
type Interaction struct {
	Trait      string  `json:"trait"`
	Difference float64 `json:"difference"` // (选择−中性)@第二臂 − (选择−中性)@第一臂
	Low        float64 `json:"ci95_low"`   // 自助法，未作多重校正
	High       float64 `json:"ci95_high"`
}

// FactorStudy 只改变一个因素，检验它是否改变了选择。
type FactorStudy struct {
	Factor       string        `json:"factor"`
	Seeds        int           `json:"seeds_per_group"`
	Arms         [2]Arm        `json:"arms"`
	Interactions []Interaction `json:"interactions"`
}

// factorConfigs 依次为：第一臂选择、第一臂中性、第二臂选择、第二臂中性。种子互不重叠。
func factorConfigs(cfg life.Config, seeds int, f Factor) (out [4]life.Config) {
	for i := range out {
		c := cfg
		c.Seed += uint64(i * seeds)
		f.Levels[i/2].Edit(&c)
		c.Neutral = i%2 == 1
		out[i] = c
	}
	return
}

// RunFactor 运行四组并比较。
func RunFactor(cfg life.Config, seeds int, f Factor) (FactorStudy, error) {
	s := FactorStudy{Factor: f.Name, Seeds: seeds}
	for i, c := range factorConfigs(cfg, seeds, f) {
		rs, err := Batch(c, seeds)
		a, k := &s.Arms[i/2], i%2
		a.Level, a.Reports[k] = f.Levels[i/2].Label, rs
		if err != nil {
			return s, err
		}
		for _, r := range rs {
			if r.Population.Final == 0 {
				a.Extinct[k]++
			}
			a.Population[k] += float64(r.Population.Final) / float64(seeds)
			a.Births[k] += float64(r.Population.Born) / float64(seeds)
		}
	}
	for i := range s.Arms {
		s.Arms[i].Contrasts = Compare(s.Arms[i].Reports[0], s.Arms[i].Reports[1])
	}
	for i, info := range life.TraitInfo {
		var vs [4][]float64
		for k := range vs {
			vs[k] = finals(s.Arms[k/2].Reports[k%2], info.Name)
		}
		s.Interactions = append(s.Interactions, interact(info.Name, vs, rand.New(rand.NewPCG(20270102, uint64(i)))))
	}
	return s, nil
}

func interact(trait string, vs [4][]float64, rng *rand.Rand) Interaction {
	out := Interaction{Trait: trait}
	for _, v := range vs {
		if len(v) < 2 {
			return out
		}
	}
	out.Difference = (mean(vs[2]) - mean(vs[3])) - (mean(vs[0]) - mean(vs[1]))
	ds := make([]float64, resamples)
	for i := range ds {
		ds[i] = (redraw(vs[2], rng) - redraw(vs[3], rng)) - (redraw(vs[0], rng) - redraw(vs[1], rng))
	}
	slices.Sort(ds)
	out.Low, out.High = ds[resamples*25/1000], ds[resamples*975/1000-1]
	return out
}

// redraw 是一次有放回重抽样的均值。
func redraw(vs []float64, rng *rand.Rand) float64 {
	sum := 0.0
	for range vs {
		sum += vs[rng.IntN(len(vs))]
	}
	return sum / float64(len(vs))
}
