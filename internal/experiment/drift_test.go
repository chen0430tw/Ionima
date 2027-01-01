package experiment

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"ionima/internal/life"
)

// 中性组的性状必须真的不影响任何事：变异幅度再大，种群历史也逐轮相同。
func TestNeutralTraitsHaveNoEffect(t *testing.T) {
	run := func(neutral bool, sigma float64) *life.World {
		c := Presets["evolve"]()
		c.Seed, c.Ticks, c.Neutral, c.Mutation, c.Trace = 3001, 1500, neutral, sigma, true
		_, w, err := Run(c)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	still, wild := run(true, 0), run(true, 0.3)
	if !reflect.DeepEqual(still.Trace, wild.Trace) || !reflect.DeepEqual(still.History, wild.History) {
		t.Fatal("中性性状影响了种群历史")
	}
	last := wild.Organisms[len(wild.Organisms)-1]
	if wild.Lineage.Get(last.ID).Parent == 0 || last.Genome == still.Organisms[0].Genome {
		t.Fatal("中性组的基因组没有变异")
	}
	if reflect.DeepEqual(run(false, 0.3).Trace, wild.Trace) {
		t.Fatal("选择组的性状同样没有影响，对照失去意义")
	}
}

func TestPermutationAndHolm(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	sample := func(mu float64) []float64 {
		vs := make([]float64, 40)
		for i := range vs {
			vs[i] = mu + rng.NormFloat64()
		}
		return vs
	}
	if p := permute(sample(0), sample(2), rng); p > 0.001 {
		t.Errorf("明显差异未被发现：p=%v", p)
	}
	cs := []Contrast{{P: 0.01}, {P: 0.04}, {P: 0.03}}
	holm(cs)
	for i, want := range []float64{0.03, 0.06, 0.06} {
		if math.Abs(cs[i].Holm-want) > 1e-12 {
			t.Errorf("Holm[%d]=%v，应为 %v", i, cs[i].Holm, want)
		}
	}
}
