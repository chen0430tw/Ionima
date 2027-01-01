package life

// Site 是离子流的起点或终点。
type Site uint8

const (
	SiteWorld      Site = iota // 机体膜之外
	SiteGut                    // 肠道，能量库
	SiteReserve                // 能量储备，能量库
	SiteMetabolism             // 基础代谢，能量在此耗散
	SiteMotor                  // 活动消耗，能量在此耗散
	SiteGonad                  // 性腺；流入的能量是分娩损耗
	SiteChild                  // 子代
	SiteClock                  // 生物钟
	SiteArousal                // 觉醒中枢
	SiteMind                   // 心智
	NumSites
)

func (s Site) String() string {
	return [NumSites]string{"world", "gut", "reserve", "metabolism", "motor", "gonad", "child", "clock", "arousal", "mind"}[s]
}

// IonFlux 是一次有方向的内部交换，必居其一：
//   - 能量转移：Energy > 0，只结算一次；
//   - 信号：Energy 为 0，只有 Strength，可被反复读取，不带能量。
type IonFlux struct {
	From, To Site
	Energy   int64
	Strength float64
	At       int // 生效时刻，以个体年龄计
}

// fluxes 是一个个体的离子流系统：在途信号、各通路的现值与能量通量。
type fluxes struct {
	inflight []IonFlux
	level    [NumSites][NumSites]float64
	energy   [NumSites][NumSites]int64 // 一生累计
}

// emit 发出信号，在 at 时刻生效。
func (f *fluxes) emit(from, to Site, strength float64, at int) {
	f.inflight = append(f.inflight, IonFlux{From: from, To: to, Strength: strength, At: at})
}

// read 读取一条通路上已生效的最新信号。读取不改变任何状态。
func (f *fluxes) read(from, to Site, now int) float64 {
	v := f.level[from][to]
	for _, s := range f.inflight { // 按发出顺序，后来者覆盖
		if s.From == from && s.To == to && s.At <= now {
			v = s.Strength
		}
	}
	return v
}

// settle 把已生效的信号并入现值，只留下在途者。
func (f *fluxes) settle(now int) {
	rest := f.inflight[:0]
	for _, s := range f.inflight {
		if s.At <= now {
			f.level[s.From][s.To] = s.Strength
		} else {
			rest = append(rest, s)
		}
	}
	f.inflight = rest
}

// Account 是个体一轮或一生的能量账，核对的是肠道与储备之和。
type Account struct {
	Intake     int64 `json:"intake"`
	Metabolism int64 `json:"metabolism"`
	Activity   int64 `json:"activity"`
	ToChildren int64 `json:"to_children"`
	BirthLoss  int64 `json:"birth_loss"`
	Waste      int64 `json:"waste"`   // 消化损耗，不可再食用
	Residue    int64 `json:"residue"` // 死亡时归还给世界的部分
	Unmet      int64 `json:"unmet"`   // 付不起的基础代谢；不是能量流，只作记录
}

// Net 是账目所预言的能量变化。
func (a Account) Net() int64 {
	return a.Intake - a.Metabolism - a.Activity - a.ToChildren - a.BirthLoss - a.Waste - a.Residue
}

// Add 累加另一笔账。
func (a *Account) Add(b Account) {
	a.Intake += b.Intake
	a.Metabolism += b.Metabolism
	a.Activity += b.Activity
	a.ToChildren += b.ToChildren
	a.BirthLoss += b.BirthLoss
	a.Waste += b.Waste
	a.Residue += b.Residue
	a.Unmet += b.Unmet
}

// WorldAccount 是世界一侧的食物账。
type WorldAccount struct {
	Supplied int64 `json:"supplied"`
	Decayed  int64 `json:"decayed"`
	Eaten    int64 `json:"eaten"`
	Returned int64 `json:"returned"` // 死亡残余
}
