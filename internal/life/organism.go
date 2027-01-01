package life

import "math/rand/v2"

// Action 是个体可提出的意图种类。
type Action uint8

const (
	Rest Action = iota
	Sleep
	Move
	Eat
	Reproduce
	NumActions
)

func (a Action) String() string {
	return [NumActions]string{"rest", "sleep", "move", "eat", "reproduce"}[a]
}

// Intent 只是提议，由世界裁决。
type Intent struct {
	Action Action
	DX, DY int
}

// Organism 是一个有边界、历史和有限储备的个体。亲缘与生死时刻由 Lineage 持有。
type Organism struct {
	ID, Age int
	Dead    bool
	X, Y    int
	Reserve int64
	Genome  Genome // 遗传给子代的性状
	Express Genome // 实际决定行为的性状；中性对照中恒为起始值

	Membrane Membrane
	Gut      Gut
	Clock    Clock
	Arousal  Arousal
	Gonad    *Gonad // nil 表示不育
	Mind     Mind

	Life              Account // 一生的账
	EatTries, EatHits int
	Counts            [NumActions]int

	now   Account // 本轮的账
	flux  fluxes
	delay int // 信号传导所需轮数
}

func newOrganism(c *Config, id, x, y int, energy int64, g Genome) *Organism {
	o := &Organism{
		ID: id, X: x, Y: y, Reserve: energy, Genome: g, Express: g,
		Membrane: Membrane{Radius: c.SenseRadius, Bite: c.Bite},
		Gut:      Gut{Capacity: c.GutCap, Rate: c.DigestRate, Loss: c.DigestLoss},
		Clock:    Clock{Period: c.ClockPeriod},
		Arousal:  Arousal{Fatigue: 0.2, Recovery: c.SleepRecovery, Cost: c.FatigueCost},
		Mind:     Mind{Boredom: 0.3},
		delay:    c.SignalDelay,
	}
	if c.Neutral {
		o.Express = c.StartGenes
	}
	if c.Reproduction {
		o.Gonad = &Gonad{Maturity: c.Maturity}
	}
	if c.Memory {
		o.Mind.Memory = newMemory(c.Width*c.Height, c.ClockPeriod)
	}
	return o
}

// Alive 报告个体是否存活。
func (o *Organism) Alive() bool { return !o.Dead }

// Energy 是体内全部能量：肠道加储备。
func (o *Organism) Energy() int64 { return o.Gut.Content + o.Reserve }

// Fluxed 返回一条通路上一生累计的能量通量。
func (o *Organism) Fluxed(from, to Site) int64 { return o.flux.energy[from][to] }

// transfer 是改变能量库的唯一途径：先扣来源，再入去向，并记入对应账目。
func (o *Organism) transfer(from, to Site, n int64) {
	if n < 0 {
		panic("life: 能量转移不能为负")
	}
	switch from {
	case SiteWorld:
	case SiteGut:
		o.Gut.Content -= n
	case SiteReserve:
		o.Reserve -= n
	default:
		panic("life: 该处不储存能量：" + from.String())
	}
	if o.Gut.Content < 0 || o.Reserve < 0 {
		panic("life: 转出的能量多于所有")
	}
	switch {
	case from == SiteWorld && to == SiteGut:
		o.Gut.Content += n
		o.now.Intake += n
	case from == SiteGut && to == SiteReserve:
		o.Reserve += n // 内部转移，总量不变
	case from != SiteWorld && to == SiteWorld && o.Dead:
		o.now.Residue += n
	case from == SiteGut && to == SiteWorld:
		o.now.Waste += n
	case from == SiteReserve && to == SiteMetabolism:
		o.now.Metabolism += n
	case from == SiteReserve && to == SiteMotor:
		o.now.Activity += n
	case from == SiteReserve && to == SiteGonad:
		o.now.BirthLoss += n
	case from == SiteReserve && to == SiteChild:
		o.now.ToChildren += n
	default:
		panic("life: 不存在的通路 " + from.String() + "→" + to.String())
	}
	o.flux.energy[from][to] += n
}

// regulate 是一轮的内部调节：消化、更新记忆、器官间传递信号。
func (o *Organism) regulate(c *Config, obs Observation) {
	absorbed, waste := o.Gut.digest(c.EnergyCap - o.Reserve)
	o.transfer(SiteGut, SiteReserve, absorbed)
	o.transfer(SiteGut, SiteWorld, waste)

	emit := func(from, to Site, v float64) { o.flux.emit(from, to, v, o.Age+o.delay) }
	emit(SiteReserve, SiteMind, max(0, 1-float64(o.Energy())/float64(c.EnergyCap)))
	emit(SiteGut, SiteMind, float64(o.Gut.Content)/float64(o.Gut.Capacity))
	emit(SiteClock, SiteMind, float64(o.Clock.Phase)) // 强度即相位
	if o.Gonad != nil && o.Gonad.ripe() {
		emit(SiteGonad, SiteMind, 1)
	} else {
		emit(SiteGonad, SiteMind, 0)
	}

	if m := o.Mind.Memory; m != nil {
		phase := o.phase()
		m.update(Space{c.Width, c.Height}, obs, o.Express, o.Age, phase)
		emit(SiteMind, SiteArousal, m.alertness(phase))
	}
	alertness := o.flux.read(SiteMind, SiteArousal, o.Age)
	emit(SiteArousal, SiteMind, o.Arousal.sleepiness(o.Express, alertness))
}

// phase 是心智所知的时刻，来自生物钟的信号而非世界时间。
func (o *Organism) phase() int { return int(o.flux.read(SiteClock, SiteMind, o.Age)) }

// propose 把已送达心智的信号与局部观察交给它决定。
func (o *Organism) propose(s Space, obs Observation, rng *rand.Rand) Intent {
	f := feeling{
		hunger:     o.flux.read(SiteReserve, SiteMind, o.Age),
		fullness:   o.flux.read(SiteGut, SiteMind, o.Age),
		sleepiness: o.flux.read(SiteArousal, SiteMind, o.Age),
		ripeness:   o.flux.read(SiteGonad, SiteMind, o.Age),
		phase:      o.phase(),
	}
	return o.Mind.propose(stance{s, o.X, o.Y, o.Age, o.Clock.Period, o.Express}, f, obs, rng)
}

// feel 依据实际发生的行动更新各器官。
func (o *Organism) feel(done Action) {
	o.Arousal.update(done)
	o.Mind.update(done)
	o.Clock.tick()
	if o.Gonad != nil {
		o.Gonad.update(done == Reproduce)
	}
	o.Membrane.Closed = o.Arousal.Asleep
	o.flux.settle(o.Age)
	o.Counts[done]++
}
