package life

import (
	"math"
	"math/rand/v2"
)

// Mind 是行动选择器官。它的私有状态是无聊、惯性与记忆。
type Mind struct {
	Memory  *Memory // nil 表示无记忆对照
	Boredom float64
	Last    Action
	Heading [2]int // 无记忆探索时的朝向
}

// feeling 是心智经离子流得知的体内状况，此外它对身体一无所知。
type feeling struct {
	hunger, fullness, sleepiness, ripeness float64
	phase                                  int
}

// stance 是决策的其余输入：几何、自身位置与年龄、性状。不含食物分布、他人状态或未来事件。
type stance struct {
	space  Space
	x, y   int
	age    int
	period int
	genes  Genome
}

const (
	hungerWeight = 3.2
	restScore    = 0.08
	discount     = 0.93 // 远处食物每一步的折扣
)

// propose 选出得分最高的意图：需要的紧迫度 × 经验中该行动的价值。
func (m *Mind) propose(s stance, f feeling, obs Observation, rng *rand.Rand) Intent {
	best, top := Intent{Action: Rest}, restScore
	consider := func(in Intent, score float64) {
		if score <= 0 {
			return
		}
		// 移动不算持续活动：否则邻格的食物总比脚下的更诱人，个体会走到饿死
		if in.Action == m.Last && in.Action != Move {
			score *= s.genes[Persistence]
		}
		if score += rng.NormFloat64() * 0.004; score > top {
			best, top = in, score
		}
	}

	consider(Intent{Action: Sleep}, 1.2*f.sleepiness)
	consider(Intent{Action: Eat}, hungerWeight*f.hunger*obs[0].Food*(1-f.fullness))
	if x, y, value := m.target(s, f.phase, obs); value > 0 {
		dx, dy := s.space.toward(s.x, s.y, x, y)
		consider(Intent{Move, dx, dy}, hungerWeight*f.hunger*value*(1-f.fullness))
	}
	if dx, dy := m.explore(s, rng); dx != 0 || dy != 0 {
		consider(Intent{Move, dx, dy}, 0.5*s.genes[Curiosity]*m.Boredom+1.2*f.hunger*f.hunger)
	}
	if f.ripeness >= 1 && 1-f.hunger >= s.genes[BirthAt] {
		consider(Intent{Action: Reproduce}, 1)
	}
	return best
}

// target 找出折扣后最有价值的食物位置（不含脚下）。
func (m *Mind) target(s stance, phase int, obs Observation) (x, y int, value float64) {
	try := func(cx, cy int, food float64) {
		d := s.space.distance(s.x, s.y, cx, cy)
		if v := food * math.Pow(discount, float64(d)); d > 0 && v > value+1e-9 {
			x, y, value = cx, cy, v
		}
	}
	for _, c := range obs[1:] {
		try(c.X, c.Y, c.Food)
	}
	if m.Memory == nil {
		return
	}
	for i, food := range m.Memory.place {
		if food > known && m.Memory.seen[i] != s.age { // 看得见的以亲眼所见为准
			cx, cy := s.space.at(i)
			arrive := (phase + s.space.distance(s.x, s.y, cx, cy)) % s.period
			try(cx, cy, food*m.Memory.phase[arrive])
		}
	}
	return
}

// explore 给出一步探索：有记忆者去最久没看过的地方，无记忆者带惯性地游走。
func (m *Mind) explore(s stance, rng *rand.Rand) (int, int) {
	if m.Memory == nil {
		if m.Heading == [2]int{} || rng.Float64() < 0.1 {
			m.Heading = steps[rng.IntN(len(steps))]
		}
		return m.Heading[0], m.Heading[1]
	}
	bx, by, top := s.x, s.y, 0.0
	for i, seen := range m.Memory.seen {
		x, y := s.space.at(i)
		stale := float64(2 * s.period)
		if seen >= 0 {
			stale = min(stale, float64(s.age-seen))
		}
		if v := stale/float64(3+s.space.distance(s.x, s.y, x, y)) + rng.Float64()*1e-3; v > top {
			bx, by, top = x, y, v
		}
	}
	return s.space.toward(s.x, s.y, bx, by)
}

func (m *Mind) update(done Action) {
	switch done {
	case Sleep:
	case Move:
		m.Boredom -= 0.15
	default:
		m.Boredom += 0.06
	}
	m.Boredom = min(1, max(0, m.Boredom))
	m.Last = done
}
