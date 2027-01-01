package life

// 本文件只收有独立状态、节律或生理作用的器官。
// 器官之间不互相读写，一律经由离子流。

// Gut 暂存食物并逐轮消化。没有它，吃下即可用，也就没有饱足。
type Gut struct {
	Content  int64
	Capacity int64
	Rate     int64 // 每轮最多消化量
	Loss     int64 // 消化损耗的百分比
}

// digest 给出本轮送往储备与排出的量。储备装不下时食物留在肠道，不会凭空溢出。
func (g Gut) digest(room int64) (absorbed, waste int64) {
	n := min(g.Rate, g.Content)
	waste = n * g.Loss / 100
	if absorbed = n - waste; absorbed > room {
		absorbed = room
		waste = 0
		if g.Loss < 100 {
			waste = absorbed * g.Loss / (100 - g.Loss)
		}
	}
	return absorbed, waste
}

// Clock 是自主振荡的生物钟。它不读世界时间，周期与昼夜不符就会失步。
type Clock struct {
	Phase, Period int
}

func (c *Clock) tick() { c.Phase = (c.Phase + 1) % c.Period }

// Arousal 是觉醒中枢：累积疲劳，并决定何时困、何时醒。
type Arousal struct {
	Fatigue  float64
	Asleep   bool
	Recovery float64 // 每轮睡眠消除的疲劳
	Cost     float64 // 疲劳附加成本的倍率
}

const wakeThreshold = 0.10

// sleepiness 是睡眠双过程：疲劳越过阈值才困，阈值随习得的昼夜预期移动。
func (a Arousal) sleepiness(g Genome, alertness float64) float64 {
	threshold := g[SleepOnset]
	if a.Asleep {
		threshold = wakeThreshold
	}
	if a.Fatigue < min(0.95, max(0.05, threshold+g[Vigilance]*alertness)) {
		return 0
	}
	return a.Fatigue
}

// surcharge 是疲劳给活动附加的成本：倍率为 1 时，精疲力竭则活动贵一倍。
func (a Arousal) surcharge(cost int64) int64 {
	return int64(float64(cost) * a.Fatigue * a.Cost)
}

func (a *Arousal) update(done Action) {
	switch done {
	case Sleep:
		a.Fatigue -= a.Recovery
	case Move:
		a.Fatigue += 1.3 / 18
	case Rest:
		a.Fatigue += 0.7 / 18
	default:
		a.Fatigue += 1.0 / 18
	}
	a.Fatigue = min(1, max(0, a.Fatigue))
	a.Asleep = done == Sleep
}

// Gonad 自出生或上次分娩起逐轮成熟，成熟前不能繁殖。
type Gonad struct {
	Progress int
	Maturity int // 成熟所需轮数
}

func (g Gonad) ripe() bool { return g.Progress >= g.Maturity }

func (g *Gonad) update(gaveBirth bool) {
	if gaveBirth {
		g.Progress = 0
	} else if !g.ripe() {
		g.Progress++
	}
}
