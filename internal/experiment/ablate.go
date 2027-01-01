package experiment

import "ionima/internal/life"

// Ablation 是削弱一个器官后的群体结果。同一组种子，配置只差一处。
type Ablation struct {
	Name       string
	Preset     string
	Runs       int
	Completed  int     // 活到终点（或种群延续）的运行数
	Recovered  int     // 食物迁移后恢复摄食的运行数
	Reserve    float64 // 平均体内能量
	NightSleep float64 // 睡眠落在食物不生长时段的比例
	Awake      float64 // 清醒时间占比
	Activity   float64 // 每个存活轮的活动消耗
	Births     float64 // 平均每次运行的出生数
}

var ablations = []struct {
	name, preset string
	edit         func(*life.Config)
}{
	{"完整机体", "shift", func(*life.Config) {}},
	{"机体膜：视野 2→1", "shift", func(c *life.Config) { c.SenseRadius = 1 }},
	{"机体膜：视野 2→0", "shift", func(c *life.Config) { c.SenseRadius = 0 }},
	{"肠道：消化率 60→15", "shift", func(c *life.Config) { c.DigestRate = 15 }},
	{"肠道：容量 160→40", "shift", func(c *life.Config) { c.GutCap = 40 }},
	{"生物钟：周期 24→17", "shift", func(c *life.Config) { c.ClockPeriod = 17 }},
	{"觉醒中枢：恢复减半", "shift", func(c *life.Config) { c.SleepRecovery /= 2 }},
	{"离子流：传导延迟 0→4", "shift", func(c *life.Config) { c.SignalDelay = 4 }},
	{"记忆：关闭", "shift", func(c *life.Config) { c.Memory = false }},
	{"完整机体", "evolve", func(*life.Config) {}},
	{"性腺：成熟期 48→192", "evolve", func(c *life.Config) { c.Maturity = 192 }},
}

// Ablate 逐个削弱器官，观察哪些生命指标改变。
func Ablate(seed uint64, seeds int) ([]Ablation, error) {
	var out []Ablation
	for _, v := range ablations {
		c := Presets[v.preset]()
		c.Seed = seed
		v.edit(&c)
		rs, err := Batch(c, seeds)
		if err != nil {
			return out, err
		}
		a := Ablation{Name: v.name, Preset: v.preset, Runs: seeds}
		var activity int64
		lived, slept, night := 0, 0, 0
		for _, r := range rs {
			if r.Termination == "completed" {
				a.Completed++
			}
			for _, x := range r.Recovery {
				if x.Recovered {
					a.Recovered++
				}
			}
			a.Reserve += r.MeanReserve / float64(seeds)
			a.Births += float64(r.Population.Born) / float64(seeds)
			activity += r.Energy.Activity
			for _, l := range r.Lineage {
				lived += l.Age
			}
			slept += r.Slept
			night += r.SleptAtNight
		}
		a.NightSleep = ratio(float64(night), slept)
		a.Awake = 1 - ratio(float64(slept), lived)
		a.Activity = ratio(float64(activity), lived)
		out = append(out, a)
	}
	return out, nil
}
