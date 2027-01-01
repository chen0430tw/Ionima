package life

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

// World 持有虚拟时间、空间与资源，并裁决冲突。
type World struct {
	Tick      int
	Food      []int64
	Organisms []*Organism // 按 ID 升序，含死者
	Lineage   Lineage
	Account   WorldAccount
	Refused   int // 因能量不足被拒绝的行动数
	History   []TickStats
	Trace     []TraceRow

	cfg     Config
	space   Space
	patches []Patch
}

// TickStats 是一轮的群体指标。
type TickStats struct {
	Tick, Alive, Births, Deaths int
	Asleep                      int
	Eaten, Food, Reserve        int64
}

// TraceRow 是一个个体在一轮结束时的记录。
type TraceRow struct {
	Tick, ID, X, Y int
	Action         string
	Energy, Intake int64
	Died           bool
}

// New 建立世界与初始种群。
func New(cfg Config) (*World, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	w := &World{cfg: cfg, space: Space{cfg.Width, cfg.Height}, patches: cfg.Patches}
	w.Food = make([]int64, w.space.cells())
	rng := w.rng(0, 0)
	for range cfg.Population {
		x, y := cfg.StartX, cfg.StartY
		if x < 0 || y < 0 {
			x, y = rng.IntN(cfg.Width), rng.IntN(cfg.Height)
		}
		o := w.spawn(0, x, y, cfg.InitialEnergy, cfg.StartGenes)
		if o.Gonad != nil {
			o.Gonad.Progress = o.Gonad.Maturity // 初始个体已成年
		}
	}
	return w, nil
}

// rng 为每个（个体，轮次）派生独立随机流，结果与处理顺序无关。
func (w *World) rng(id, tick int) *rand.Rand {
	return rand.New(rand.NewPCG(w.cfg.Seed, uint64(id)<<32|uint64(uint32(tick))))
}

func (w *World) spawn(parent, x, y int, energy int64, g Genome) *Organism {
	o := newOrganism(&w.cfg, w.Lineage.birth(parent, w.Tick), x, y, energy, g)
	w.Organisms = append(w.Organisms, o)
	return o
}

// Living 返回存活个体，按 ID 升序。
func (w *World) Living() []*Organism {
	var out []*Organism
	for _, o := range w.Organisms {
		if o.Alive() {
			out = append(out, o)
		}
	}
	return out
}

// Step 推进一轮：环境 → 感知 → 调节 → 提议 → 结算 → 反馈。
func (w *World) Step() error {
	w.Tick++
	living := w.Living()

	// 1. 环境更新，固定快照
	w.environment()
	snapshot := slices.Clone(w.Food)

	// 2-4. 感知、内部调节、行动提议：不修改共享资源
	intents := make([]Intent, len(living))
	before := make([]int64, len(living))
	for i, o := range living {
		before[i] = o.Energy()
		o.now = Account{}
		obs := o.Membrane.observe(w.space, snapshot, o.X, o.Y)
		o.regulate(&w.cfg, obs)
		intents[i] = o.propose(w.space, obs, w.rng(o.ID, w.Tick))
	}

	// 5. 统一结算
	st := TickStats{Tick: w.Tick, Eaten: -w.Account.Eaten}
	st.Births = w.settle(living, intents)
	st.Eaten += w.Account.Eaten

	// 6. 反馈与记录；新生儿不在 living 中，下一轮才行动
	for i, o := range living {
		if o.Arousal.Asleep {
			st.Asleep++
		}
		if o.Energy() == 0 || o.now.Unmet > 0 {
			w.die(o)
			st.Deaths++
		}
		o.Age++
		if got := o.Energy() - before[i]; got != o.now.Net() {
			return fmt.Errorf("第 %d 轮个体 %d 账目不平：能量变化 %d，账面 %d", w.Tick, o.ID, got, o.now.Net())
		}
		o.Life.Add(o.now)
		if w.cfg.Trace {
			w.Trace = append(w.Trace, TraceRow{w.Tick, o.ID, o.X, o.Y, o.Mind.Last.String(), o.Energy(), o.now.Intake, !o.Alive()})
		}
	}
	for _, f := range w.Food {
		st.Food += f
	}
	for _, o := range w.Living() {
		st.Alive++
		st.Reserve += o.Energy()
	}
	w.History = append(w.History, st)
	return w.audit(st)
}

// audit 核对世界一侧：食物只因补给、残余、腐败和摄入而变，且摄入与个体账相符。
func (w *World) audit(st TickStats) error {
	a := w.Account
	if want := a.Supplied + a.Returned - a.Decayed - a.Eaten; want != st.Food {
		return fmt.Errorf("第 %d 轮食物账不平：实有 %d，账面 %d", w.Tick, st.Food, want)
	}
	var intake, residue int64
	for _, o := range w.Organisms {
		intake += o.Life.Intake
		residue += o.Life.Residue
	}
	if intake != a.Eaten || residue != a.Returned {
		return fmt.Errorf("第 %d 轮个体与世界账目不符：摄入 %d/%d，残余 %d/%d", w.Tick, intake, a.Eaten, residue, a.Returned)
	}
	return nil
}

func (w *World) environment() {
	for _, s := range w.cfg.Shifts {
		if s.Tick == w.Tick {
			w.patches = s.Patches
			for i, f := range w.Food {
				w.Account.Decayed += f
				w.Food[i] = 0
			}
		}
	}
	hour := (w.Tick - 1) % w.cfg.DayLength
	if hour < w.cfg.GrowFrom || hour >= w.cfg.GrowTo {
		for i, f := range w.Food {
			lost := (f*w.cfg.DecayPercent + 99) / 100
			w.Food[i] -= lost
			w.Account.Decayed += lost
		}
		return
	}
	for _, p := range w.patches {
		for y := p.Y; y < p.Y+p.H; y++ {
			for x := p.X; x < p.X+p.W; x++ {
				w.Account.Supplied += w.put(w.space.index(x, y), p.Rate)
			}
		}
	}
}

// put 向一格放入食物，返回实际放得下的量。
func (w *World) put(i int, amount int64) int64 {
	n := min(amount, w.cfg.CellCap-w.Food[i])
	w.Food[i] += n
	return n
}

// basal 是本轮应付的基础代谢，其中 aging 是衰老附加的部分。
func (w *World) basal(o *Organism) (total, aging int64) {
	total = w.cfg.Basal
	if o.Arousal.Asleep {
		total = w.cfg.BasalAsleep
	}
	if w.cfg.Senescence > 0 {
		aging = int64(o.Age / w.cfg.Senescence)
	}
	return total + aging, aging
}

// cost 是行动的实际成本，含疲劳附加。
func (w *World) cost(o *Organism, a Action) int64 {
	var base int64
	switch a {
	case Move:
		base = w.cfg.MoveCost
	case Eat:
		base = w.cfg.EatCost
	case Reproduce:
		return w.cfg.BirthCost
	}
	return base + o.Arousal.surcharge(base)
}

func (w *World) settle(living []*Organism, intents []Intent) (births int) {
	eaters := map[int][]*Organism{}
	for i, o := range living {
		in := intents[i]

		// 基础代谢优先；付不起的部分记录在案
		due, _ := w.basal(o)
		paid := min(due, o.Reserve)
		o.transfer(SiteReserve, SiteMetabolism, paid)
		o.now.Unmet = due - paid

		// 膜外的动作或付不起的行动一律拒绝
		cost := w.cost(o, in.Action)
		gift := int64(o.Express[BirthShare] * float64(o.Reserve-cost))
		if !o.Membrane.permits(in) || cost > o.Reserve || in.Action == Reproduce && (o.Gonad == nil || !o.Gonad.ripe() || gift < 1) {
			w.Refused++
			in, cost = Intent{Action: Rest}, 0
		}

		switch in.Action {
		case Move:
			o.transfer(SiteReserve, SiteMotor, cost)
			o.X, o.Y = w.space.wrap(o.X+in.DX, o.Y+in.DY)
		case Eat:
			o.transfer(SiteReserve, SiteMotor, cost)
			o.EatTries++
			c := w.space.index(o.X, o.Y)
			eaters[c] = append(eaters[c], o)
		case Reproduce:
			o.transfer(SiteReserve, SiteGonad, cost)
			o.transfer(SiteReserve, SiteChild, gift)
			rng := w.rng(len(w.Lineage.Records)+1, -1)
			step := steps[rng.IntN(len(steps))]
			x, y := w.space.wrap(o.X+step[0], o.Y+step[1])
			w.spawn(o.ID, x, y, gift, o.Genome.Mutate(rng, w.cfg.Mutation))
			births++
		}
		o.feel(in.Action)
	}
	for c := range w.Food { // 按格序裁决，不依赖 map 遍历顺序
		if es := eaters[c]; es != nil {
			w.share(c, es)
		}
	}
	return births
}

// share 裁决同一格的争食：反复均分给仍吃得下的个体，除不尽的余数按轮次轮换，不偏袒低 ID。
func (w *World) share(cell int, eaters []*Organism) {
	n := len(eaters)
	got, want := make([]int64, n), make([]int64, n)
	for i, o := range eaters {
		want[i] = o.Membrane.appetite(o.Gut)
	}
	for left := w.Food[cell]; left > 0; {
		var open []int
		for k := range n {
			if i := (k + w.Tick) % n; got[i] < want[i] {
				open = append(open, i)
			}
		}
		if len(open) == 0 {
			break
		}
		each := max(1, left/int64(len(open)))
		for _, i := range open {
			g := min(each, want[i]-got[i], left)
			got[i] += g
			left -= g
		}
	}
	for i, o := range eaters {
		if got[i] > 0 {
			o.EatHits++
			w.Food[cell] -= got[i]
			w.Account.Eaten += got[i]
			o.transfer(SiteWorld, SiteGut, got[i])
		}
	}
}

func (w *World) die(o *Organism) {
	o.Dead = true
	cause := "starvation"
	if _, aging := w.basal(o); aging > 0 && aging >= w.cfg.Basal {
		cause = "old_age" // 衰老附加的代谢已不低于本底代谢
	}
	w.Lineage.death(o.ID, w.Tick, cause)
	if left := o.Energy(); left > 0 {
		o.transfer(SiteGut, SiteWorld, o.Gut.Content)
		o.transfer(SiteReserve, SiteWorld, o.Reserve)
		w.Account.Returned += left
		w.Account.Decayed += left - w.put(w.space.index(o.X, o.Y), left)
	}
}

// Run 推进到预定轮数或灭绝，返回终止原因。
func (w *World) Run() (string, error) {
	for w.Tick < w.cfg.Ticks && len(w.Living()) > 0 {
		if err := w.Step(); err != nil {
			return "error", err
		}
	}
	if len(w.Living()) == 0 {
		return "extinct", nil
	}
	return "completed", nil
}
