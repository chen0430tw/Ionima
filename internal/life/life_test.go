package life

import (
	"math"
	"reflect"
	"testing"
)

func mustNew(t *testing.T, c Config) *World {
	t.Helper()
	w, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func mustStep(t *testing.T, w *World, n int) {
	t.Helper()
	for range n {
		if err := w.Step(); err != nil {
			t.Fatal(err)
		}
	}
}

// 静息：能量 3、代谢 1，第 3 轮归零死亡，第 4 轮无行动。
func TestQuiescence(t *testing.T) {
	c := DefaultConfig()
	c.Patches = nil
	c.InitialEnergy, c.EnergyCap = 3, 3
	c.Basal, c.BasalAsleep, c.MoveCost, c.EatCost = 1, 1, 0, 0
	c.Trace = true
	w := mustNew(t, c)
	o := w.Organisms[0]
	for tick, want := range []int64{2, 1, 0} {
		mustStep(t, w, 1)
		if o.Energy() != want {
			t.Fatalf("第 %d 轮能量 %d，应为 %d", tick+1, o.Energy(), want)
		}
		if dead := !o.Alive(); dead != (want == 0) {
			t.Fatalf("第 %d 轮死亡状态 %v", tick+1, dead)
		}
	}
	if w.Lineage.Get(1).Died != 3 || w.Lineage.Get(1).Cause != "starvation" || o.Life.Unmet != 0 {
		t.Fatalf("死亡记录错误：%+v", o)
	}
	mustStep(t, w, 1)
	if len(w.Trace) != 3 || o.Age != 3 || o.Life.Metabolism != 3 {
		t.Fatalf("第 4 轮死者仍在活动：%d 条记录，年龄 %d", len(w.Trace), o.Age)
	}
}

// 竞争：总摄入恰等于资源的减少量，且不偏袒低 ID。
func TestCompetition(t *testing.T) {
	for _, food := range []int64{0, 1, 51, 100, 5000} {
		c := DefaultConfig()
		c.Patches, c.Population, c.CellCap, c.InitialEnergy = nil, 2, 5000, 300
		w := mustNew(t, c)
		cell := w.space.index(3, 3)
		w.Food[cell], w.Account.Supplied = food, food
		got := [2]int64{}
		for tick := 1; tick <= 2; tick++ {
			w.Tick = tick
			w.Organisms[0].Gut.Content, w.Organisms[1].Gut.Content = 0, 0
			w.Food[cell] = food
			before := [2]int64{w.Organisms[0].Energy(), w.Organisms[1].Energy()}
			w.share(cell, w.Organisms)
			a, b := w.Organisms[0].Energy()-before[0], w.Organisms[1].Energy()-before[1]
			if a+b != food-w.Food[cell] || a+b > food || a > c.Bite || b > c.Bite {
				t.Fatalf("食物 %d：摄入 %d+%d，资源减少 %d", food, a, b, food-w.Food[cell])
			}
			got[0] += a
			got[1] += b
		}
		if got[0] != got[1] {
			t.Errorf("食物 %d：两轮后分配不公 %v", food, got)
		}
	}
}

// 竞争：完整流程中两个饥饿个体同吃一格。
func TestCompetitionThroughStep(t *testing.T) {
	c := DefaultConfig()
	c.Patches, c.Population, c.InitialEnergy, c.DecayPercent = nil, 2, 300, 0
	w := mustNew(t, c)
	w.Food[w.space.index(3, 3)], w.Account.Supplied = 60, 60
	mustStep(t, w, 1)
	if w.Account.Eaten != 60 || w.Organisms[0].Life.Intake+w.Organisms[1].Life.Intake != 60 {
		t.Fatalf("争食结果错误：%+v", w.Account)
	}
}

// 遗传：无变异时精确继承，新 ID、独立记忆，修改子代不影响亲代。
func TestInheritance(t *testing.T) {
	c := DefaultConfig()
	c.Reproduction, c.InitialEnergy = true, 1000
	c.StartGenes[Curiosity] = 1.2345
	w := mustNew(t, c)
	p := w.Organisms[0]
	p.Mind.Memory.place[7] = 0.9
	for range 50 {
		mustStep(t, w, 1)
		if len(w.Organisms) > 1 {
			break
		}
	}
	if len(w.Organisms) < 2 {
		t.Fatal("没有发生繁殖")
	}
	k := w.Organisms[1]
	if k.ID == p.ID || w.Lineage.Get(k.ID).Parent != p.ID || w.Lineage.Get(k.ID).Generation != 1 || w.Lineage.Founder(k.ID) != p.ID {
		t.Fatalf("谱系错误：%+v", k)
	}
	if k.Genome != p.Genome {
		t.Fatalf("未变异却不同：%v %v", k.Genome, p.Genome)
	}
	if p.Life.ToChildren != k.Energy() || p.Life.BirthLoss != c.BirthCost {
		t.Fatalf("亲代支出 %d，子代得到 %d", p.Life.ToChildren, k.Energy())
	}
	if k.Age != 0 || k.Mind.Memory.place[7] != 0 || k.Mind.Memory.seen[w.space.index(p.X, p.Y)] != -1 {
		t.Fatal("新生儿不应已行动或带有亲代记忆")
	}
	genome, place := p.Genome, p.Mind.Memory.place[7]
	k.Genome[Curiosity], k.Mind.Memory.place[7] = 0, 0.1
	if p.Genome != genome || p.Mind.Memory.place[7] != place {
		t.Fatal("修改子代影响了亲代")
	}
}

func TestMutationStaysInRange(t *testing.T) {
	w := mustNew(t, DefaultConfig())
	g, changed := DefaultGenome(), false
	for i := range 2000 {
		next := g.Mutate(w.rng(i, 0), 0.3)
		changed = changed || next != g
		g = next
		for j, info := range TraitInfo {
			if g[j] < info.Min || g[j] > info.Max || math.IsNaN(g[j]) {
				t.Fatalf("%s 越界：%v", info.Name, g[j])
			}
		}
	}
	if !changed {
		t.Fatal("变异没有发生")
	}
}

func crowded() Config {
	c := DefaultConfig()
	c.Ticks, c.Population, c.DecayPercent = 800, 4, 4
	c.Patches = []Patch{{X: 1, Y: 1, W: 4, H: 4, Rate: 20}, {X: 7, Y: 7, W: 4, H: 4, Rate: 20}}
	c.Reproduction, c.Mutation, c.Senescence, c.Trace = true, 0.05, 60, true
	return c
}

// 复现：同配置同种子逐轮一致；换种子则不同。同时每轮账目都经过核对。
func TestReproducible(t *testing.T) {
	c := crowded()
	a, b := mustNew(t, c), mustNew(t, c)
	endA, errA := a.Run()
	endB, errB := b.Run()
	if errA != nil || errB != nil || endA != endB {
		t.Fatal(errA, errB, endA, endB)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("相同种子产生了不同的历史")
	}
	births, deaths := 0, 0
	for _, st := range a.History {
		births += st.Births
		deaths += st.Deaths
	}
	if births == 0 || deaths == 0 {
		t.Fatalf("样本没有覆盖出生（%d）与死亡（%d）", births, deaths)
	}
	c.Seed++
	d := mustNew(t, c)
	if _, err := d.Run(); err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(a.Trace, d.Trace) {
		t.Fatal("种子没有起作用")
	}
}

// 全局守恒：初始储备 + 补给 = 剩余食物 + 剩余储备 + 全部耗散。
func TestEnergyConservation(t *testing.T) {
	c := crowded()
	w := mustNew(t, c)
	if _, err := w.Run(); err != nil {
		t.Fatal(err)
	}
	in := int64(c.Population)*c.InitialEnergy + w.Account.Supplied
	out := w.Account.Decayed
	for _, f := range w.Food {
		out += f
	}
	for _, o := range w.Organisms {
		out += o.Energy() + o.Life.Metabolism + o.Life.Activity + o.Life.BirthLoss + o.Life.Waste
		if !o.Alive() && o.Energy() != 0 {
			t.Fatalf("死者 %d 仍有储备", o.ID)
		}
	}
	if in != out {
		t.Fatalf("能量不守恒：进 %d，出 %d", in, out)
	}
}

// 付不起的行动被拒绝，未满足的代谢被记录，而不是让能量变负。
func TestUnmetMetabolismIsRecorded(t *testing.T) {
	c := DefaultConfig()
	c.Patches, c.InitialEnergy, c.Basal = nil, 7, 10
	w := mustNew(t, c)
	mustStep(t, w, 1)
	o := w.Organisms[0]
	if o.Alive() || o.Energy() != 0 || o.Life.Metabolism != 7 || o.Life.Unmet != 3 {
		t.Fatalf("记录错误：%+v", o.Life)
	}
}

// 机体膜：半径之外的食物既看不见，也不影响决策。
func TestMembraneHidesDistantFood(t *testing.T) {
	c := DefaultConfig()
	c.Patches = nil
	near, far := mustNew(t, c), mustNew(t, c)
	far.Food[far.space.index(9, 9)], far.Account.Supplied = 120, 120
	mustStep(t, near, 1)
	mustStep(t, far, 1)
	a, b := near.Organisms[0], far.Organisms[0]
	if !reflect.DeepEqual(a, b) {
		t.Fatal("个体感知到了膜外的世界")
	}
}

func TestInvalidConfigIsRejected(t *testing.T) {
	for name, edit := range map[string]func(*Config){
		"尺寸":  func(c *Config) { c.Width = 0 },
		"能量":  func(c *Config) { c.InitialEnergy = c.EnergyCap + 1 },
		"食物区": func(c *Config) { c.Patches = []Patch{{X: 11, Y: 0, W: 3, H: 1}} },
		"性状":  func(c *Config) { c.StartGenes[Curiosity] = math.NaN() },
	} {
		c := DefaultConfig()
		edit(&c)
		if _, err := New(c); err == nil {
			t.Errorf("%s 无效的配置被接受", name)
		}
	}
}
