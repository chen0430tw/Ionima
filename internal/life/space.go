package life

// steps 是四个移动方向，顺序固定以保证可复现。
var steps = [...][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}

// Space 是环面几何：左右、上下边缘相连。它不含任何资源信息。
type Space struct{ W, H int }

func (s Space) cells() int         { return s.W * s.H }
func (s Space) index(x, y int) int { return y*s.W + x }
func (s Space) at(i int) (x, y int) {
	return i % s.W, i / s.W
}

func (s Space) wrap(x, y int) (int, int) {
	return (x%s.W + s.W) % s.W, (y%s.H + s.H) % s.H
}

// delta 是环上的最短有向位移。
func delta(from, to, size int) int {
	d := ((to-from)%size + size) % size
	if d > size/2 {
		d -= size
	}
	return d
}

func abs(x int) int { return max(x, -x) }

func (s Space) distance(ax, ay, bx, by int) int {
	return abs(delta(ax, bx, s.W)) + abs(delta(ay, by, s.H))
}

// toward 给出通往目标的一步。
func (s Space) toward(ax, ay, bx, by int) (int, int) {
	dx, dy := delta(ax, bx, s.W), delta(ay, by, s.H)
	switch {
	case dx == 0 && dy == 0:
		return 0, 0
	case abs(dx) >= abs(dy):
		return dx / abs(dx), 0
	default:
		return 0, dy / abs(dy)
	}
}
