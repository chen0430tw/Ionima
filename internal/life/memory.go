package life

// known 是一格被当作"食物之地"所需的最低预期。
const known = 0.15

// Memory 是个体自己的经历，出生时为空，不遗传。
type Memory struct {
	place []float64 // 各处食物预期
	seen  []int     // 上次亲眼看见时的年龄；-1 表示从未
	phase []float64 // 内部时钟各刻的食物丰度预期
}

func newMemory(cells, day int) *Memory {
	m := &Memory{make([]float64, cells), make([]int, cells), make([]float64, day)}
	for i := range m.seen {
		m.seen[i] = -1
	}
	for i := range m.phase {
		m.phase[i] = 0.5 // 出生时对昼夜一无所知
	}
	return m
}

// update 先遗忘，再用所见改写预期。clock 是个体内部时钟，不是世界时间。
func (m *Memory) update(s Space, obs Observation, g Genome, age, clock int) {
	for i := range m.place {
		m.place[i] *= 1 - g[ForgetRate]
	}
	best, atFood := 0.0, false
	for _, c := range obs {
		if c.Food > 0 || m.place[s.index(c.X, c.Y)] > known {
			atFood = true
			best = max(best, c.Food)
		}
	}
	if atFood { // 只有身处食物之地，才能判断此刻是丰是歉
		m.phase[clock] += g[LearnRate] * (best - m.phase[clock])
	}
	for _, c := range obs {
		i := s.index(c.X, c.Y)
		rate := g[LearnRate]
		if c.Food < m.place[i] {
			rate *= m.phase[clock] // 在本就歉收的时刻看到空地，说明不了什么
		}
		m.place[i] += rate * (c.Food - m.place[i])
		m.seen[i] = age
	}
}

// alertness 是此刻睡觉的机会成本：预期丰度比全天平均高多少。
func (m *Memory) alertness(clock int) float64 {
	sum := 0.0
	for _, v := range m.phase {
		sum += v
	}
	return m.phase[clock] - sum/float64(len(m.phase))
}
