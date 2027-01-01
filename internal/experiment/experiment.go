// Package experiment 在模拟层之外定义实验配置、运行与报告。
package experiment

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"

	"ionima/internal/life"
)

// Presets 是 CLAUDE.md 第 5 节的三个阶段。
var Presets = map[string]func() life.Config{
	"single": life.DefaultConfig,
	"shift": func() life.Config {
		c := life.DefaultConfig()
		c.Ticks = 1440
		c.Shifts = []life.Shift{{Tick: 721, Patches: []life.Patch{{X: 8, Y: 8, W: 3, H: 3, Rate: 15}}}}
		return c
	},
	"evolve": func() life.Config {
		c := life.DefaultConfig()
		c.Ticks, c.Width, c.Height = 4800, 24, 24
		c.Patches = []life.Patch{
			{X: 2, Y: 2, W: 4, H: 4, Rate: 15}, {X: 17, Y: 3, W: 4, H: 4, Rate: 15},
			{X: 10, Y: 11, W: 4, H: 4, Rate: 15}, {X: 3, Y: 18, W: 4, H: 4, Rate: 15},
			{X: 18, Y: 18, W: 4, H: 4, Rate: 15},
		}
		c.Population, c.StartX, c.StartY = 8, -1, -1
		c.Reproduction, c.Mutation, c.Senescence = true, 0.05, 60
		// 腐败率 15% 时夜间断粮，最初的机体在约 2500 轮内全部灭绝；4% 时种群可延续
		c.DecayPercent = 4
		return c
	},
}

// Recovery 记录一次食物迁移之后的恢复情况。
type Recovery struct {
	ShiftTick int  `json:"shift_tick"`
	Alive     bool `json:"alive_at_shift"`
	Recovered bool `json:"recovered"`
	Ticks     int  `json:"ticks,omitempty"` // 迁移后到首次摄食的轮数；未恢复时无意义
}

// Spread 是一个性状在群体中的分布。
type Spread struct {
	Mean, SD, Min, Max float64
}

// Life 是谱系记录加上该个体的能量账。
type Life struct {
	life.Record
	Age     int          `json:"age"`
	Energy  int64        `json:"energy"`
	Account life.Account `json:"account"`
}

// Report 是一次运行的完整记录，失败与灭绝同样保留。
type Report struct {
	CodeVersion string      `json:"code_version"`
	GoVersion   string      `json:"go_version"`
	Config      life.Config `json:"config"`
	Ticks       int         `json:"ticks"`
	Termination string      `json:"termination"`
	Error       string      `json:"error,omitempty"`

	Population struct {
		Final, Peak, Born, Died int
		MaxGeneration           int
		Founders                int // 仍有后代存活的初始个体数
	} `json:"population"`
	Deaths       map[string]int     `json:"deaths"`
	MeanLifespan float64            `json:"mean_lifespan_of_dead"`
	EatTries     int                `json:"eat_tries"`
	EatSuccess   float64            `json:"eat_success_rate"`
	Refused      int                `json:"refused_actions"`
	Energy       life.Account       `json:"energy"`
	Fluxes       map[string]int64   `json:"energy_fluxes"` // 各通路的累计能量通量
	World        life.WorldAccount  `json:"world"`
	FoodLeft     int64              `json:"food_left"`
	Slept        int                `json:"slept"`
	SleptAtNight int                `json:"slept_at_night"` // 食物不生长时段内的睡眠轮数
	MeanReserve  float64            `json:"mean_reserve"`   // 每轮每个存活个体的平均储备
	Activity     map[string]float64 `json:"activity_share"`
	Traits       map[string]Spread  `json:"final_traits"`
	Recovery     []Recovery         `json:"recovery,omitempty"`
	Lineage      []Life             `json:"lineage"`

	PopulationByDay []int `json:"population_by_day"`
}

// Run 执行一次实验。账目错误也会写进报告，而不是丢弃该样本。
func Run(cfg life.Config) (Report, *life.World, error) {
	r := Report{CodeVersion: life.Version(), GoVersion: runtime.Version(), Config: cfg, Deaths: map[string]int{}}
	w, err := life.New(cfg)
	if err != nil {
		return r, nil, err
	}
	r.Termination, err = w.Run()
	if err != nil {
		r.Error = err.Error()
	}
	r.summarize(w)
	return r, w, err
}

func (r *Report) summarize(w *life.World) {
	r.Ticks, r.Refused, r.World = w.Tick, w.Refused, w.Account
	hits, lifespan, acted := 0, 0, 0
	var counts [life.NumActions]int
	r.Fluxes = map[string]int64{}
	founders := map[int]bool{}
	for _, o := range w.Organisms {
		rec := w.Lineage.Get(o.ID)
		r.Lineage = append(r.Lineage, Life{rec, o.Age, o.Energy(), o.Life})
		r.Energy.Add(o.Life)
		r.EatTries += o.EatTries
		hits += o.EatHits
		for a, n := range o.Counts {
			counts[a] += n
			acted += n
		}
		for from := range life.NumSites {
			for to := range life.NumSites {
				if n := o.Fluxed(from, to); n > 0 {
					r.Fluxes[from.String()+"→"+to.String()] += n
				}
			}
		}
		if rec.Parent != 0 {
			r.Population.Born++
		}
		r.Population.MaxGeneration = max(r.Population.MaxGeneration, rec.Generation)
		if !o.Alive() {
			r.Population.Died++
			r.Deaths[rec.Cause]++
			lifespan += o.Age
		} else {
			founders[w.Lineage.Founder(o.ID)] = true
		}
	}
	r.Population.Founders = len(founders)
	r.EatSuccess = ratio(float64(hits), r.EatTries)
	r.MeanLifespan = ratio(float64(lifespan), r.Population.Died)
	r.Activity = map[string]float64{}
	for a, n := range counts {
		r.Activity[life.Action(a).String()] = ratio(float64(n), acted)
	}

	var reserve, alive int64
	for _, st := range w.History {
		reserve += st.Reserve
		alive += int64(st.Alive)
		r.Slept += st.Asleep
		if h := (st.Tick - 1) % r.Config.DayLength; h < r.Config.GrowFrom || h >= r.Config.GrowTo {
			r.SleptAtNight += st.Asleep
		}
		r.Population.Peak = max(r.Population.Peak, st.Alive)
		if st.Tick%r.Config.DayLength == 0 {
			r.PopulationByDay = append(r.PopulationByDay, st.Alive)
		}
	}
	r.MeanReserve = ratio(float64(reserve), int(alive))
	for _, f := range w.Food {
		r.FoodLeft += f
	}
	living := w.Living()
	r.Population.Final = len(living)
	r.Traits = map[string]Spread{}
	for i, info := range life.TraitInfo {
		var vs []float64
		for _, o := range living {
			vs = append(vs, o.Genome[i])
		}
		if len(vs) > 0 {
			r.Traits[info.Name] = spread(vs)
		}
	}
	for _, s := range r.Config.Shifts {
		r.Recovery = append(r.Recovery, recovery(w, s.Tick))
	}
}

// recovery 依据群体摄入判断：迁移时旧食物已清空，此后的摄入必来自新分布。
func recovery(w *life.World, tick int) Recovery {
	out := Recovery{ShiftTick: tick}
	for _, st := range w.History {
		if st.Tick == tick-1 {
			out.Alive = st.Alive > 0
		}
		if st.Tick >= tick && st.Eaten > 0 {
			out.Recovered, out.Ticks = true, st.Tick-tick
			break
		}
	}
	return out
}

func ratio(x float64, n int) float64 {
	if n == 0 {
		return 0
	}
	return x / float64(n)
}

func spread(vs []float64) Spread {
	sort.Float64s(vs)
	s := Spread{Min: vs[0], Max: vs[len(vs)-1]}
	for _, v := range vs {
		s.Mean += v / float64(len(vs))
	}
	for _, v := range vs {
		s.SD += (v - s.Mean) * (v - s.Mean) / float64(len(vs))
	}
	s.SD = math.Sqrt(s.SD)
	return s
}

// Batch 用连续种子重复同一配置。各世界互不相干，并行不影响结果与顺序。
func Batch(cfg life.Config, seeds int) ([]Report, error) {
	out := make([]Report, seeds)
	errs := make([]error, seeds)
	slots := make(chan struct{}, max(1, runtime.NumCPU()/2))
	var wg sync.WaitGroup
	for i := range seeds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			c := cfg
			c.Seed += uint64(i)
			out[i], _, errs[i] = Run(c)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return out, fmt.Errorf("种子 %d：%w", cfg.Seed+uint64(i), err)
		}
	}
	return out, nil
}
