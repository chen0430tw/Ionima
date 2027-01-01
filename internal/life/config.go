// Package life 是离子流电子生命的封闭模拟层。
//
// 它只操作内存中的虚拟世界：不读墙上时钟、主机状态、文件或网络。
// 能量一律是整数，因此每一份能量都能精确核对来源与去向。
package life

import "fmt"

// Patch 是一片会周期性长出食物的矩形区域。
type Patch struct {
	X, Y, W, H int
	Rate       int64 // 生长期内每格每轮补给的能量
}

// Shift 在指定轮次整体替换食物分布，旧食物全部消失。
type Shift struct {
	Tick    int
	Patches []Patch
}

// Config 完整决定一次实验；相同 Config 必得相同结果。
type Config struct {
	Seed  uint64
	Ticks int

	Width, Height int
	DayLength     int // 一个昼夜的轮数
	GrowFrom      int // 一日中食物开始生长的时刻
	GrowTo        int // 停止生长的时刻（不含）
	CellCap       int64
	DecayPercent  int64 // 非生长期每轮腐败的百分比，向上取整
	Patches       []Patch
	Shifts        []Shift

	Population int
	StartX     int // 初始个体的位置；负数表示随机散布
	StartY     int
	StartGenes Genome

	InitialEnergy int64
	EnergyCap     int64
	Basal         int64 // 清醒时每轮基础代谢
	BasalAsleep   int64
	MoveCost      int64
	EatCost       int64
	Bite          int64 // 每轮最多摄入量
	SenseRadius   int   // 机体膜的感知半径
	Senescence    int   // 每活过这么多轮，基础代谢加 1；0 表示不衰老

	// 器官参数；削弱实验即改动它们
	GutCap        int64
	DigestRate    int64   // 每轮最多消化量
	DigestLoss    int64   // 消化损耗的百分比
	ClockPeriod   int     // 生物钟的固有周期
	SleepRecovery float64 // 每轮睡眠消除的疲劳
	FatigueCost   float64 // 疲劳附加成本的倍率：1 表示精疲力竭时活动贵一倍，0 表示疲劳不影响成本
	SignalDelay   int     // 器官间信号的传导轮数
	Maturity      int     // 性腺成熟所需轮数

	Memory       bool // 关闭后个体只凭当前感知行动
	Reproduction bool
	BirthCost    int64   // 分娩损耗，与转给子代的能量分开记账
	Mutation     float64 // 相对于性状取值范围的标准差

	// Neutral 是漂移对照：基因组照常遗传与变异，但行为一律由 StartGenes 决定
	Neutral bool

	Trace bool `json:"-"` // 保存逐轮个体记录，不影响模拟
}

// DefaultConfig 是阶段一的基准：单个个体，一片固定食物。
func DefaultConfig() Config {
	return Config{
		Seed: 1, Ticks: 720,
		Width: 12, Height: 12, DayLength: 24, GrowFrom: 0, GrowTo: 12, // 从黎明开始
		CellCap: 120, DecayPercent: 15,
		Patches:    []Patch{{X: 2, Y: 2, W: 3, H: 3, Rate: 15}},
		Population: 1, StartX: 3, StartY: 3, StartGenes: DefaultGenome(),
		InitialEnergy: 700, EnergyCap: 1000,
		Basal: 10, BasalAsleep: 5, MoveCost: 5, EatCost: 4, Bite: 80,
		SenseRadius: 2, Senescence: 240, BirthCost: 40, Memory: true,
		GutCap: 160, DigestRate: 60, DigestLoss: 10, ClockPeriod: 24, SleepRecovery: 0.125, FatigueCost: 1, Maturity: 48,
	}
}

// Validate 拒绝无意义的配置，而不是默默修正它。
func (c Config) Validate() error {
	switch {
	case c.Width < 1 || c.Height < 1:
		return fmt.Errorf("世界尺寸无效：%d×%d", c.Width, c.Height)
	case c.DayLength < 1 || c.Ticks < 0 || c.Population < 0:
		return fmt.Errorf("轮数、昼夜长度或种群规模无效")
	case c.EnergyCap < 1 || c.InitialEnergy < 1 || c.InitialEnergy > c.EnergyCap:
		return fmt.Errorf("初始能量 %d 必须在 1..%d 之间", c.InitialEnergy, c.EnergyCap)
	case c.Basal < 0 || c.BasalAsleep < 0 || c.MoveCost < 0 || c.EatCost < 0 || c.BirthCost < 0:
		return fmt.Errorf("代谢成本不能为负")
	case c.Bite < 1 || c.CellCap < 0 || c.DecayPercent < 0 || c.DecayPercent > 100:
		return fmt.Errorf("食物参数无效")
	case c.SenseRadius < 0 || 2*c.SenseRadius+1 > min(c.Width, c.Height):
		return fmt.Errorf("感知半径 %d 超出世界尺度", c.SenseRadius)
	case c.Mutation < 0 || c.Senescence < 0:
		return fmt.Errorf("变异幅度或衰老参数不能为负")
	case c.GutCap < 1 || c.DigestRate < 0 || c.DigestLoss < 0 || c.DigestLoss > 100:
		return fmt.Errorf("肠道参数无效")
	case c.ClockPeriod < 1 || c.SignalDelay < 0 || c.Maturity < 0 || !(c.SleepRecovery >= 0) || !(c.FatigueCost >= 0 && c.FatigueCost <= 100):
		return fmt.Errorf("生物钟、信号、性腺或睡眠参数无效")
	case c.StartX >= c.Width || c.StartY >= c.Height:
		return fmt.Errorf("初始位置超出世界")
	}
	all := append([]Patch(nil), c.Patches...)
	for _, s := range c.Shifts {
		all = append(all, s.Patches...)
	}
	for _, p := range all {
		if p.X < 0 || p.Y < 0 || p.W < 1 || p.H < 1 || p.X+p.W > c.Width || p.Y+p.H > c.Height || p.Rate < 0 {
			return fmt.Errorf("食物区域 %+v 超出世界", p)
		}
	}
	for i, info := range TraitInfo {
		if v := c.StartGenes[i]; !(v >= info.Min && v <= info.Max) {
			return fmt.Errorf("性状 %s = %v 超出 [%v, %v]", info.Name, v, info.Min, info.Max)
		}
	}
	return nil
}
