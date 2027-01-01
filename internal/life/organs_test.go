package life

import (
	"testing"
)

// 肠道：食物先存后化，能量守恒；储备已满时留在肠道而不溢出。
func TestGutDigestsOverTime(t *testing.T) {
	for _, c := range []struct{ content, room, absorbed, waste int64 }{
		{100, 1000, 54, 6},
		{10, 1000, 9, 1},
		{0, 1000, 0, 0},
		{100, 0, 0, 0},
		{100, 9, 9, 1},
	} {
		g := Gut{Content: c.content, Capacity: 160, Rate: 60, Loss: 10}
		a, w := g.digest(c.room)
		if a != c.absorbed || w != c.waste || a > c.room || a+w > c.content || a+w > g.Rate {
			t.Errorf("%+v 得到 %d、%d", c, a, w)
		}
	}
	if a, w := (Gut{Content: 50, Rate: 60, Loss: 100}).digest(100); a != 0 || w != 50 {
		t.Errorf("全损耗肠道得到 %d、%d", a, w)
	}
}

// 生物钟不看世界：周期不符时相位逐日漂移。
func TestClockRunsFree(t *testing.T) {
	c := Clock{Period: 17}
	for range 24 {
		c.tick()
	}
	if c.Phase != 7 {
		t.Fatalf("相位 %d", c.Phase)
	}
}

func TestArousalTwoProcess(t *testing.T) {
	g := DefaultGenome()
	a := Arousal{Fatigue: 0.4, Recovery: 0.125}
	if a.sleepiness(g, 0) != 0 {
		t.Error("未到阈值却困了")
	}
	if a.sleepiness(g, -0.3) == 0 {
		t.Error("预期歉收时阈值应降低")
	}
	a.Asleep = true
	if a.sleepiness(g, 0) == 0 {
		t.Error("入睡后不应立即醒来")
	}
}

func TestGonadRipens(t *testing.T) {
	g := Gonad{Maturity: 2}
	for i, want := range []bool{false, false, true, true} {
		if g.ripe() != want {
			t.Fatalf("第 %d 轮成熟状态错误", i)
		}
		g.update(false)
	}
	if g.update(true); g.ripe() {
		t.Error("分娩后应重新成熟")
	}
}

// 信号在生效时刻之前不可见；反复读取不改变它，也不产生能量。
func TestSignalTimingAndReuse(t *testing.T) {
	var f fluxes
	f.emit(SiteGut, SiteMind, 0.7, 3)
	for now := range 3 {
		if f.read(SiteGut, SiteMind, now) != 0 {
			t.Fatalf("信号在第 %d 轮提前生效", now)
		}
		f.settle(now)
	}
	for range 5 {
		if f.read(SiteGut, SiteMind, 3) != 0.7 {
			t.Fatal("反复读取改变了信号")
		}
	}
	f.settle(3)
	if f.read(SiteGut, SiteMind, 9) != 0.7 || len(f.inflight) != 0 {
		t.Fatal("信号没有并入现值")
	}
	if f.energy != [NumSites][NumSites]int64{} {
		t.Fatal("信号产生了能量")
	}
}

// 能量不能从信号器官流出，也不能透支。
func TestIllegalTransfersPanic(t *testing.T) {
	for name, f := range map[string]func(*Organism){
		"信号器官": func(o *Organism) { o.transfer(SiteClock, SiteReserve, 1) },
		"透支":   func(o *Organism) { o.transfer(SiteReserve, SiteMotor, o.Reserve+1) },
		"绕过肠道": func(o *Organism) { o.transfer(SiteWorld, SiteReserve, 1) },
		"负数":   func(o *Organism) { o.transfer(SiteReserve, SiteMotor, -1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s：非法转移被接受", name)
				}
			}()
			c := DefaultConfig()
			f(newOrganism(&c, 1, 0, 0, 100, DefaultGenome()))
		}()
	}
}

// 机体膜限制动作与摄入，睡眠时关闭。
func TestMembraneLimits(t *testing.T) {
	m := Membrane{Radius: 2, Bite: 80}
	if m.permits(Intent{Move, 2, 0}) || m.permits(Intent{Move, 1, 1}) || m.permits(Intent{Action: NumActions}) || !m.permits(Intent{Move, 0, -1}) {
		t.Error("动作限制错误")
	}
	if m.appetite(Gut{Content: 150, Capacity: 160}) != 10 || m.appetite(Gut{Capacity: 160}) != 80 {
		t.Error("摄入限制错误")
	}
	m.Closed = true
	if m.appetite(Gut{Capacity: 160}) != 0 || len(m.observe(Space{9, 9}, make([]int64, 81), 4, 4)) != 1 {
		t.Error("睡眠时膜没有关闭")
	}
}

// 争食双方食量不同时，份额仍不超过各自食量与资源总量。
func TestUnequalAppetites(t *testing.T) {
	c := DefaultConfig()
	c.Patches, c.Population = nil, 2
	w := mustNew(t, c)
	cell := w.space.index(3, 3)
	w.Food[cell] = 100
	w.Organisms[0].Gut.Content = 150 // 只容得下 10
	w.share(cell, w.Organisms)
	if a, b := w.Organisms[0].now.Intake, w.Organisms[1].now.Intake; a != 10 || b != 80 || w.Food[cell] != 10 {
		t.Fatalf("分配 %d、%d，剩余 %d", a, b, w.Food[cell])
	}
}

// 谱系与种群一致：亲子互指，死亡只记一次，死者不再活动。
func TestLineageMatchesPopulation(t *testing.T) {
	w := mustNew(t, crowded())
	if _, err := w.Run(); err != nil {
		t.Fatal(err)
	}
	if len(w.Lineage.Records) != len(w.Organisms) {
		t.Fatal("谱系与个体数不符")
	}
	for _, o := range w.Organisms {
		r := w.Lineage.Get(o.ID)
		if r.ID != o.ID || (r.Died != 0) != o.Dead || o.Dead && o.Age != r.Died-r.Born {
			t.Fatalf("个体 %d 的谱系记录错误：%+v，年龄 %d", o.ID, r, o.Age)
		}
		for _, k := range r.Children {
			if c := w.Lineage.Get(k); c.Parent != o.ID || c.Generation != r.Generation+1 || c.Born < r.Born {
				t.Fatalf("亲子记录错误：%+v", c)
			}
		}
	}
}

// 疲劳成本：默认倍率下随疲劳增至两倍，倍率为 0 时与疲劳无关。
func TestFatigueSurcharge(t *testing.T) {
	for _, c := range []struct {
		fatigue, cost float64
		want          int64
	}{{0, 1, 0}, {0.5, 1, 5}, {1, 1, 10}, {1, 0, 0}, {0.5, 2, 10}} {
		if got := (Arousal{Fatigue: c.fatigue, Cost: c.cost}).surcharge(10); got != c.want {
			t.Errorf("%+v 得到 %d", c, got)
		}
	}
	c := DefaultConfig()
	if c.FatigueCost != 1 || newOrganism(&c, 1, 0, 0, 1, DefaultGenome()).Arousal.Cost != 1 {
		t.Error("默认倍率应为 1")
	}
}
