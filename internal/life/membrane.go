package life

// Membrane 是个体与世界的唯一界面：限制可见信息、资源交换和可执行的动作。
type Membrane struct {
	Radius int   // 睁眼时的感知半径
	Bite   int64 // 每轮最多通过的能量
	Closed bool  // 睡眠时关闭：只感到脚下，也不能进食
}

// Sight 是透过机体膜看见的一格。
type Sight struct {
	X, Y int
	Food float64 // 相对于一口的量，0..1
}

// Observation 是个体本轮得到的全部外界信息。第一项总是脚下。
type Observation []Sight

// observe 让固定快照通过机体膜。
func (m Membrane) observe(s Space, snapshot []int64, x, y int) Observation {
	look := func(x, y int) Sight {
		x, y = s.wrap(x, y)
		return Sight{x, y, min(1, float64(snapshot[s.index(x, y)])/float64(m.Bite))}
	}
	obs := Observation{look(x, y)}
	if m.Closed {
		return obs
	}
	for dy := -m.Radius; dy <= m.Radius; dy++ {
		for dx := -m.Radius; dx <= m.Radius; dx++ {
			if dx != 0 || dy != 0 {
				obs = append(obs, look(x+dx, y+dy))
			}
		}
	}
	return obs
}

// permits 判断一个意图是否在机体能力之内。
func (m Membrane) permits(in Intent) bool {
	if in.Action == Move {
		return abs(in.DX)+abs(in.DY) == 1 // 一轮只能挪动一格
	}
	return in.Action < NumActions && in.DX == 0 && in.DY == 0
}

// appetite 是本轮最多能吃进的量，受口径与肠道余量共同限制。
func (m Membrane) appetite(g Gut) int64 {
	if m.Closed {
		return 0
	}
	return min(m.Bite, g.Capacity-g.Content)
}
