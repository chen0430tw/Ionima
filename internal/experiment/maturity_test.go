package experiment

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

// 四组之间除种子、中性标记与成熟期外，配置必须完全相同。
func TestMaturityIsTheOnlyFactor(t *testing.T) {
	base := Presets["evolve"]()
	seen := map[uint64]bool{}
	for i, c := range maturityConfigs(base, 10, [2]int{48, 0}) {
		if c.Maturity != []int{48, 48, 0, 0}[i] || c.Neutral != (i%2 == 1) || seen[c.Seed] {
			t.Fatalf("第 %d 组设置错误", i)
		}
		seen[c.Seed] = true
		c.Seed, c.Maturity, c.Neutral = base.Seed, base.Maturity, base.Neutral
		if !reflect.DeepEqual(c, base) {
			t.Fatalf("第 %d 组改动了其他参数", i)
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
