// Command ionima 运行封闭虚拟世界中的电子生命实验。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"

	"ionima/internal/experiment"
	"ionima/internal/life"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "错误：", err)
		os.Exit(1)
	}
}

func run() error {
	exp := flag.String("exp", "single", "实验：single（单个体）| shift（食物迁移）| evolve（竞争、繁殖与变异）| drift（选择与中性漂移对照）| maturity、habitat、gut、fatigue（只改一项的漂移对照）| revert（四项同时还原）| ablate（逐个削弱器官）")
	seed := flag.Uint64("seed", 1, "起始随机种子")
	seeds := flag.Int("seeds", 1, "连续种子数")
	ticks := flag.Int("ticks", 0, "总轮数；0 表示用实验默认值")
	memory := flag.Bool("memory", true, "个体是否有记忆")
	mutation := flag.Float64("mutation", -1, "变异幅度；负数表示用实验默认值")
	out := flag.String("out", "", "把完整 JSON 报告写入该文件")
	flag.Parse()

	if *exp == "ablate" {
		if *ticks != 0 || !*memory || *mutation >= 0 {
			return fmt.Errorf("ablate 的配置是固定的，只接受 -seed、-seeds 与 -out")
		}
		as, err := experiment.Ablate(*seed, *seeds)
		if err := save(*out, as, err); err != nil {
			return err
		}
		fmt.Printf("器官削弱  每组 %d 次，起始种子 %d，代码 %s\n", *seeds, *seed, life.Version())
		for _, a := range as {
			fmt.Printf("%-6s 存活 %3d/%d  恢复 %3d  能量 %4.0f  夜眠 %.2f  清醒 %.2f  活动 %.2f/轮  出生 %5.1f  %s\n",
				a.Preset, a.Completed, a.Runs, a.Recovered, a.Reserve, a.NightSleep, a.Awake, a.Activity, a.Births, a.Name)
		}
		return nil
	}

	name := *exp
	factor, isFactor := experiment.Factors[name]
	if name == "drift" || isFactor {
		name = "evolve"
	}
	preset, ok := experiment.Presets[name]
	if !ok {
		return fmt.Errorf("未知实验 %q", *exp)
	}
	if *seeds < 1 {
		return fmt.Errorf("seeds 必须至少为 1")
	}
	cfg := preset()
	cfg.Seed, cfg.Memory = *seed, *memory
	if *ticks > 0 {
		cfg.Ticks = *ticks
	}
	if *mutation >= 0 {
		cfg.Mutation = *mutation
	}

	if isFactor {
		s, err := experiment.RunFactor(cfg, *seeds, factor)
		if err := save(*out, s, err); err != nil {
			return err
		}
		printFactor(s)
		return nil
	}
	if *exp == "drift" {
		d, err := experiment.RunDrift(cfg, *seeds)
		if err := save(*out, d, err); err != nil {
			return err
		}
		printDrift(d)
		return nil
	}
	reports, err := experiment.Batch(cfg, *seeds)
	if err := save(*out, reports, err); err != nil {
		return err
	}
	print(*exp, reports)
	return nil
}

// save 在运行出错时也先保存已有样本，再返回该错误。
func save(path string, v any, runErr error) error {
	if path != "" {
		b, err := json.MarshalIndent(v, "", " ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			return err
		}
	}
	return runErr
}

func printDrift(d experiment.Drift) {
	c := d.Reports[0][0].Config
	fmt.Printf("漂移对照  每组 %d 次运行，起始种子 %d，%d 轮，代码 %s\n", d.Seeds, c.Seed, c.Ticks, d.Reports[0][0].CodeVersion)
	fmt.Printf("灭绝：选择组 %d，中性组 %d，中性自检组 %d\n", d.Extinct[0], d.Extinct[1], d.Extinct[2])
	showContrasts("选择组 对 中性组（* 表示校正后显著）", "selected", d.Selection)
	showContrasts("自检：中性组 对 中性组（应当都不显著）", "neutral2", d.FalsePositive)
}

func printFactor(s experiment.FactorStudy) {
	c := s.Arms[0].Reports[0][0].Config
	fmt.Printf("%s对照  每组 %d 次运行，起始种子 %d，%d 轮，代码 %s\n", s.Factor, s.Seeds, c.Seed, c.Ticks, life.Version())
	for _, a := range s.Arms {
		showContrasts(fmt.Sprintf("%s %s：选择组 对 中性组（* 表示校正后显著）", s.Factor, a.Level), "selected", a.Contrasts)
		fmt.Printf("  灭绝 %d / %d，终态种群 %.1f / %.1f，出生 %.0f / %.0f（选择 / 中性）\n",
			a.Extinct[0], a.Extinct[1], a.Population[0], a.Population[1], a.Births[0], a.Births[1])
	}
	fmt.Printf("\n选择效应之差：%s %s 减 %s\n", s.Factor, s.Arms[1].Level, s.Arms[0].Level)
	for _, x := range s.Interactions {
		fmt.Printf("  %-12s %+9.4f  [%+.4f,%+.4f]\n", x.Trait, x.Difference, x.Low, x.High)
	}
}

func showContrasts(title, a string, cs []experiment.Contrast) {
	fmt.Printf("\n%s\n  %-12s %7s %9s %9s %9s  %-18s %7s %7s  %s\n", title, "trait", "start", a, "neutral", "diff", "95% CI", "p", "p_holm", "SD 比")
	for _, v := range cs {
		mark := ""
		if v.Holm < experiment.Alpha {
			mark = "  *"
		}
		fmt.Printf("  %-12s %7.3f %+9.4f %+9.4f %+9.4f  [%+.4f,%+.4f] %7.4f %7.4f  %.2f%s\n",
			v.Trait, v.Start, v.ChangeA, v.ChangeB, v.Difference, v.Low, v.High, v.P, v.Holm, v.SDA/v.SDB, mark)
	}
}

func print(exp string, rs []experiment.Report) {
	fmt.Printf("实验 %s  记忆 %v  代码 %s\n", exp, rs[0].Config.Memory, rs[0].CodeVersion)
	for _, r := range rs {
		p := r.Population
		fmt.Printf("种子 %-4d %-9s %4d 轮  存活 %d（峰值 %d，出生 %d，死亡 %v，最多 %d 代）  平均储备 %.0f  摄食成功 %.0f%%\n",
			r.Config.Seed, r.Termination, r.Ticks, p.Final, p.Peak, p.Born, r.Deaths, p.MaxGeneration, r.MeanReserve, 100*r.EatSuccess)
		for _, v := range r.Recovery {
			switch {
			case !v.Alive:
				fmt.Printf("    第 %d 轮迁移：此前已死亡\n", v.ShiftTick)
			case v.Recovered:
				fmt.Printf("    第 %d 轮迁移：%d 轮后恢复摄食\n", v.ShiftTick, v.Ticks)
			default:
				fmt.Printf("    第 %d 轮迁移：未恢复\n", v.ShiftTick)
			}
		}
	}
	if len(rs) == 1 {
		r := rs[0]
		e := r.Energy
		fmt.Printf("\n能量：摄入 %d = 代谢 %d + 活动 %d + 分娩损耗 %d + 消化损耗 %d + 残余 %d + 体内净变化\n",
			e.Intake, e.Metabolism, e.Activity, e.BirthLoss, e.Waste, e.Residue)
		fmt.Printf("世界：补给 %d，腐败 %d，被吃 %d，剩余 %d\n", r.World.Supplied, r.World.Decayed, r.World.Eaten, r.FoodLeft)
		fmt.Print("活动：")
		for a := range life.NumActions {
			fmt.Printf("%s %.0f%%  ", a, 100*r.Activity[a.String()])
		}
		fmt.Println()
	}
	if rs[0].Config.Reproduction {
		fmt.Println("\n各种子终态性状均值（起点 → 各次运行）")
		for i, info := range life.TraitInfo {
			var ms []float64
			for _, r := range rs {
				if s, ok := r.Traits[info.Name]; ok {
					ms = append(ms, s.Mean)
				}
			}
			slices.Sort(ms)
			fmt.Printf("  %-12s %.3f → %.3f\n", info.Name, rs[0].Config.StartGenes[i], ms)
		}
	}
}
