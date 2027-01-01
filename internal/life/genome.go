package life

import "math/rand/v2"

// Trait 是一个可遗传性状的下标。
type Trait int

const (
	SleepOnset  Trait = iota // 疲劳越过它才困
	Vigilance                // 习得的食物节律对入睡阈值的影响
	Curiosity                // 无聊驱动探索的强度
	LearnRate                // 经验改写预期的速度
	ForgetRate               // 每轮旧经验回归未知的比例
	Persistence              // 继续当前活动的倾向
	BirthAt                  // 储备达到上限的这一比例才繁殖
	BirthShare               // 转给子代的储备比例
	NumTraits
)

// TraitInfo 给出性状名称与取值范围。
var TraitInfo = [NumTraits]struct {
	Name     string
	Min, Max float64
}{
	{"sleep_onset", 0.2, 0.9},
	{"vigilance", 0, 1.5},
	{"curiosity", 0, 2},
	{"learn_rate", 0.01, 0.9},
	{"forget_rate", 0, 0.1},
	{"persistence", 1, 3},
	{"birth_at", 0.5, 1},
	{"birth_share", 0.2, 0.6},
}

// Genome 是值类型：赋值即完整复制，亲子之间不共享内存。
type Genome [NumTraits]float64

// DefaultGenome 的睡眠与昼夜参数沿用 Python 原型。
func DefaultGenome() Genome {
	return Genome{0.55, 1.0, 1.0, 0.4, 0.005, 1.6, 0.85, 0.4}
}

// Mutate 返回变异后的副本；sigma 为 0 表示精确继承。
func (g Genome) Mutate(rng *rand.Rand, sigma float64) Genome {
	if sigma == 0 {
		return g
	}
	for i, info := range TraitInfo {
		v := g[i] + rng.NormFloat64()*sigma*(info.Max-info.Min)
		g[i] = min(info.Max, max(info.Min, v))
	}
	return g
}
