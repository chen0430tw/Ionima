package experiment

import (
	"math"
	"math/rand/v2"
	"slices"

	"ionima/internal/life"
)

// 判据在查看结果之前固定：终态性状均值，双侧置换检验，Holm 校正。
const (
	permutations = 20000
	resamples    = 4000
	Alpha        = 0.05
)

// Contrast 比较两组运行中同一性状相对起点的变化。样本单位是一次运行，不是个体。
type Contrast struct {
	Trait      string  `json:"trait"`
	Start      float64 `json:"start"`
	ChangeA    float64 `json:"change_a"`
	ChangeB    float64 `json:"change_b"`
	SDA        float64 `json:"sd_a"` // 各次运行之间的标准差
	SDB        float64 `json:"sd_b"`
	Difference float64 `json:"difference"` // A − B
	Low        float64 `json:"ci95_low"`   // 自助法 95% 区间，未作多重校正
	High       float64 `json:"ci95_high"`
	P          float64 `json:"p"`
	Holm       float64 `json:"p_holm"`
}

// Drift 是选择组、中性组，以及中性组之间的自检。
type Drift struct {
	Seeds         int        `json:"seeds_per_group"`
	Extinct       [3]int     `json:"extinct"` // 选择、中性、中性自检；灭绝的运行没有终态性状
	Selection     []Contrast `json:"selected_vs_neutral"`
	FalsePositive []Contrast `json:"neutral_vs_neutral"`
	Reports       [3][]Report
}

// RunDrift 用互不重叠的种子运行三组。
func RunDrift(cfg life.Config, seeds int) (Drift, error) {
	d := Drift{Seeds: seeds}
	for i := range d.Reports {
		c := cfg
		c.Seed += uint64(i * seeds)
		c.Neutral = i > 0
		rs, err := Batch(c, seeds)
		d.Reports[i] = rs
		if err != nil {
			return d, err
		}
		for _, r := range rs {
			if r.Population.Final == 0 {
				d.Extinct[i]++
			}
		}
	}
	d.Selection = Compare(d.Reports[0], d.Reports[1])
	d.FalsePositive = Compare(d.Reports[2], d.Reports[1])
	return d, nil
}

// Compare 对每个性状比较两组运行，并对全部性状作 Holm 校正。
func Compare(a, b []Report) []Contrast {
	out := make([]Contrast, 0, life.NumTraits)
	for i, info := range life.TraitInfo {
		rng := rand.New(rand.NewPCG(20270101, uint64(i)))
		xs, ys := finals(a, info.Name), finals(b, info.Name)
		c := Contrast{Trait: info.Name, P: 1}
		if len(xs) > 1 && len(ys) > 1 {
			c.Start = a[0].Config.StartGenes[i]
			sa, sb := spread(slices.Clone(xs)), spread(slices.Clone(ys))
			c.ChangeA, c.SDA = sa.Mean-c.Start, sa.SD
			c.ChangeB, c.SDB = sb.Mean-c.Start, sb.SD
			c.Difference = sa.Mean - sb.Mean
			c.P = permute(xs, ys, rng)
			c.Low, c.High = bootstrap(xs, ys, rng)
		}
		out = append(out, c)
	}
	holm(out)
	return out
}

func finals(rs []Report, trait string) (out []float64) {
	for _, r := range rs {
		if s, ok := r.Traits[trait]; ok {
			out = append(out, s.Mean)
		}
	}
	return
}

func mean(vs []float64) float64 {
	sum := 0.0
	for _, v := range vs {
		sum += v
	}
	return sum / float64(len(vs))
}

// permute 是均值差的双侧置换检验。加一修正使 p 不会为 0。
func permute(a, b []float64, rng *rand.Rand) float64 {
	observed := math.Abs(mean(a) - mean(b))
	all := slices.Concat(a, b)
	hits := 1
	for range permutations {
		rng.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		if math.Abs(mean(all[:len(a)])-mean(all[len(a):])) >= observed-1e-12 {
			hits++
		}
	}
	return float64(hits) / (permutations + 1)
}

func bootstrap(a, b []float64, rng *rand.Rand) (low, high float64) {
	ds := make([]float64, resamples)
	for i := range ds {
		ds[i] = redraw(a, rng) - redraw(b, rng)
	}
	slices.Sort(ds)
	return ds[resamples*25/1000], ds[resamples*975/1000-1]
}

func holm(cs []Contrast) {
	order := make([]int, len(cs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		switch {
		case cs[i].P < cs[j].P:
			return -1
		case cs[i].P > cs[j].P:
			return 1
		}
		return 0
	})
	top := 0.0
	for rank, i := range order {
		top = max(top, min(1, cs[i].P*float64(len(cs)-rank)))
		cs[i].Holm = top
	}
}
