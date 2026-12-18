//go:build bountysim

package world

// 对手脑子的两组对照测试与一把尺子（2026-12-02）：
//
//	测试一 TestVsBrainDuel    脑子对脑子：每套阵容自己打自己，一边新脑子全开，另一边「纯普攻」或「现有脑子」，每格 N1 场（默认 200），再两边对调各 N1 场
//	测试三 TestVsBrainAblate  逐条开关：新脑子全开 对 全开但关掉其中一项（五项各一组），镜像对打，每格 N3 场（默认 300）、两边对调各 N3 场
//	尺子   TestVsBrainRuler   参照队伍 simMaxedAt(Era40, 4)（陪打：刷怪配置 / 头目战配置）打黑暗精灵王各 300 场；再打五套阵容（新脑子全开）强度 0.65 / 0.85 / 1.0 / 1.12 各 100 场
//
// 运行：go test -tags bountysim -run TestVsBrainDuel -v -timeout 7200s ./internal/world（环境变量 BSIM_N1 / BSIM_N3 / BSIM_NR、BSIM_OUT 结果档目录、BSIM_TEAMS 只跑这几套（逗号分隔的 1..5））

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func vsEnvInt(name string, def int) int {
	if s := os.Getenv(name); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// vsSimTeams 是要跑的阵容（BSIM_TEAMS 可以只选几套，序号 1..5）。
func vsSimTeams() []vsTeamDef {
	all := vsFullTeams()
	s := os.Getenv("BSIM_TEAMS")
	if s == "" {
		return all
	}
	var out []vsTeamDef
	for _, p := range strings.Split(s, ",") {
		if i, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && i >= 1 && i <= len(all) {
			out = append(out, all[i-1])
		}
	}
	return out
}

type vsDuelStat struct {
	N, WinA, WinB, Draw int
	Turns               int // 分出胜负的场次的回合数合计
}

func (s *vsDuelStat) add(o vsDuelStat) {
	s.N += o.N
	s.WinA += o.WinA
	s.WinB += o.WinB
	s.Draw += o.Draw
	s.Turns += o.Turns
}

// score 是 A 的得分率（平局算一半）。
func (s vsDuelStat) score() float64 {
	return (float64(s.WinA) + 0.5*float64(s.Draw)) / float64(max(1, s.N))
}

// winPct 是 A 的胜率（不含平局）。
func (s vsDuelStat) winPct() float64 { return float64(s.WinA) * 100 / float64(max(1, s.N)) }

func (s vsDuelStat) avgTurns() float64 { return float64(s.Turns) / float64(max(1, s.N-s.Draw)) }

// ci 是得分率的 95% 置信区间半宽（百分点）。
func (s vsDuelStat) ci() float64 {
	p := s.score()
	return 1.96 * math.Sqrt(p*(1-p)/float64(max(1, s.N))) * 100
}

// vsDuel 打 n 场：a 在 0 边、b 在 1 边（电脑对电脑）。回合上限 60，到了算平局。
func (w *World) vsDuel(host *entity, a, b vsTeamDef, n int) vsDuelStat {
	var st vsDuelStat
	w.Do(func() {
		w.Rules.EnemyGuardRate = 0.5
		for i := 0; i < n; i++ {
			room, err := w.vsBothStart(host, a, b)
			if err != nil {
				panic(err)
			}
			winner, turns := w.vsBothRun(room, 60)
			st.N++
			switch winner {
			case 0:
				st.WinA++
				st.Turns += turns
			case 1:
				st.WinB++
				st.Turns += turns
			default:
				st.Draw++
			}
		}
	})
	return st
}

// vsBothSides：a 在 0 边打 b，再对调（b 在 0 边打 a），把两次合起来，换算成 a 的战绩。
func (w *World) vsBothSides(host *entity, a, b vsTeamDef, n int) (total, first, second vsDuelStat) {
	first = w.vsDuel(host, a, b, n)
	r := w.vsDuel(host, b, a, n)
	second = vsDuelStat{N: r.N, WinA: r.WinB, WinB: r.WinA, Draw: r.Draw, Turns: r.Turns}
	total = first
	total.add(second)
	return
}

func vsCell(s vsDuelStat) string {
	return fmt.Sprintf("%.1f%%（±%.1f）/ %.1f", s.score()*100, s.ci(), s.avgTurns())
}

// TestVsBrainDuel 是测试一：脑子对脑子。
func TestVsBrainDuel(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vsduel")
	n := vsEnvInt("BSIM_N1", 200)
	o := &simOutput{t: t}
	o.line("# 测试一：新脑子（五项全开）对 纯普攻 / 现有脑子（每格每个位置 %d 场，两边对调共 %d 场；格内：新脑子得分率（平局算半）（±95%% 区间）/ 平均回合）", n, 2*n)
	o.line("")
	o.line("| 阵容 | 对纯普攻 | 其中：新脑子在 0 边 / 1 边 | 对现有脑子 | 其中：新脑子在 0 边 / 1 边 | 平局（对纯普攻 / 对现有） |")
	o.line("|---|---|---|---|---|---|")
	for _, tm := range vsSimTeams() {
		all := withBrain(tm, vsBrainAll())
		tp, p1, p2 := w.vsBothSides(host, all, withBrain(tm, vsBrain{Plain: true}), n)
		tz, z1, z2 := w.vsBothSides(host, all, withBrain(tm, vsBrain{}), n)
		o.line("| %s | %s | %.0f%% / %.0f%% | %s | %.0f%% / %.0f%% | %d / %d |", tm.Name, vsCell(tp), p1.score()*100, p2.score()*100, vsCell(tz), z1.score()*100, z2.score()*100, tp.Draw, tz.Draw)
	}
	o.save("vsbrain_duel.txt")
}

// TestVsBrainAblate 是测试三：全开 对 全开但关掉其中一项，同一套阵容镜像对打。
func TestVsBrainAblate(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vsablate")
	n := vsEnvInt("BSIM_N3", 300)
	o := &simOutput{t: t}
	o.line("# 测试三：全开 对 关掉一项（同一套阵容镜像对打；每格每个位置 %d 场，共 %d 场；格内：全开一方的得分率（平局算半）（±95%% 区间）。50%% = 这一项没有贡献；高出多少 = 关掉它输了多少）", n, 2*n)
	o.line("")
	hdr := "| 阵容 |"
	sep := "|---|"
	for _, f := range vsFlagNames {
		hdr += " 关掉" + f + " |"
		sep += "---|"
	}
	o.line("%s", hdr)
	o.line("%s", sep)
	sums := make([]float64, 5)
	for _, tm := range vsSimTeams() {
		row := "| " + tm.Name + " |"
		all := withBrain(tm, vsBrainAll())
		for i := range vsFlagNames {
			tot, _, _ := w.vsBothSides(host, all, withBrain(tm, vsDropFlag(i)), n)
			row += fmt.Sprintf(" %.1f%%（±%.1f）|", tot.score()*100, tot.ci())
			sums[i] += tot.score() * 100
		}
		o.line("%s", row)
	}
	row := "| 平均 |"
	for i := range vsFlagNames {
		row += fmt.Sprintf(" %.1f%% |", sums[i]/float64(len(vsSimTeams())))
	}
	o.line("%s", row)
	o.save("vsbrain_ablate.txt")
}

// TestVsBrainRuler 是尺子：参照队伍打黑暗精灵王，与五套阵容（新脑子全开）的强度并排。
// 新测法（vsbrain_sim_ref_test.go）：每种陪打配置独立构造 10 支参照队伍，每场开战前还原魔抗经验，每格报 10 支的均值与标准差。
func TestVsBrainRuler(t *testing.T) {
	w := simSetup(t)
	nBoss := vsEnvInt("BSIM_NB", 300) / simRefTeams
	nr := vsEnvInt("BSIM_NR", 100) / simRefTeams
	o := &simOutput{t: t}
	rs, pn := w.simBuildRefSet(t, simRefTeams)
	king := simBoss{Name: "黑暗精灵王(Lv120)", NPCFloor: 30619, NPCName: "黑暗精灵王"}
	o.line("# 尺子：参照队伍 simMaxedAt(Era40, 4)（练满 5 转 140、625 点、战宠 %s Lv140、骑 Lv140 老虎 + 4 名陪打；本体与宠物只会普攻，所以这是下限）", pn)
	o.line("")
	o.line("每种陪打配置独立构造 %d 支参照队伍，每场开战前还原魔抗经验；格内：%d 支的胜率均值（±标准差，含每支只打几场的抽样波动）。", simRefTeams, simRefTeams)
	o.line("")
	kg := w.simKingMulti(rs.grind, king, nBoss)
	kb := w.simKingMulti(rs.boss, king, nBoss)
	o.line("参照队伍打黑暗精灵王（每种配置 %d 支 × %d 场 = %d 场）：陪打＝刷怪配置 **%s**（%.1f 回合）；陪打＝头目战配置 **%s**（%.1f 回合）", simRefTeams, nBoss, simRefTeams*nBoss, kg, kg.Turns, kb, kb.Turns)
	o.line("")
	o.line("参照队伍打五套阵容（新脑子全开，每格 %d 支 × %d 场 = %d 场）：", simRefTeams, nr, simRefTeams*nr)
	o.line("")
	o.line("| 阵容 | 强度 | 参照（刷怪陪打）胜率 / 回合 / 剩血 | 参照（头目战陪打）胜率 / 回合 / 剩血 |")
	o.line("|---|---|---|---|")
	for _, tm := range vsSimTeams() {
		for _, k := range []float64{0.65, 0.85, 1.0, 1.12} {
			team := withBrain(tm, vsBrainAll())
			team.Strength = k
			rg := w.simVsMulti(rs.grind, team, nr)
			rb := w.simVsMulti(rs.boss, team, nr)
			o.line("| %s | %.2f | %s / %.1f / %.0f%% | %s / %.1f / %.0f%% |", tm.Name, k, rg, rg.Turns, rg.HP, rb, rb.Turns, rb.HP)
		}
	}
	o.save("vsbrain_ruler.txt")
}
