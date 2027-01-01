package experiment

import (
	"math/rand/v2"
	"slices"

	"ionima/internal/life"
)

// Arm 是某一成熟期下的选择组与中性组。
type Arm struct {
	Maturity   int         `json:"maturity"`
	Contrasts  []Contrast  `json:"selected_vs_neutral"`
	Extinct    [2]int      `json:"extinct"` // 选择组、中性组
	Population [2]float64  `json:"mean_final_population"`
	Births     [2]float64  `json:"mean_births"`
	Reports    [2][]Report `json:"reports"`
}

// Interaction 是一个性状的选择效应在两种成熟期之间的差。
type Interaction struct {
	Trait      string  `json:"trait"`
	Difference float64 `json:"difference"` // (选择−中性)@第二臂 − (选择−中性)@第一臂
	Low        float64 `json:"ci95_low"`   // 自助法，未作多重校正
	High       float64 `json:"ci95_high"`
}

// MaturityStudy 只改变成熟期，检验它是否改变了选择。
type MaturityStudy struct {
	Seeds        int           `json:"seeds_per_group"`
	Arms         [2]Arm        `json:"arms"`
	Interactions []Interaction `json:"interactions"`
}

// maturityConfigs 依次为：第一臂选择、第一臂中性、第二臂选择、第二臂中性。种子互不重叠。
func maturityConfigs(cfg life.Config, seeds int, maturities [2]int) (out [4]life.Config) {
	for i := range out {
		c := cfg
		c.Seed += uint64(i * seeds)
		c.Maturity = maturities[i/2]
		c.Neutral = i%2 == 1
		out[i] = c
	}
	return
}

// RunMaturity 运行四组并比较。
func RunMaturity(cfg life.Config, seeds int, maturities [2]int) (MaturityStudy, error) {
	s := MaturityStudy{Seeds: seeds}
	for i, c := range maturityConfigs(cfg, seeds, maturities) {
		rs, err := Batch(c, seeds)
		a, k := &s.Arms[i/2], i%2
		a.Maturity, a.Reports[k] = c.Maturity, rs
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
