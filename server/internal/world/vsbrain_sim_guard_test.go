//go:build bountysim

package world

// 守镜光 / 属性反转「带不带、胜率差多少」的对照测试（2026-12-02 用户质疑后）：
//   - 不用镜像：固定被测队伍 A，三种设定（不放 / 保守放法 / 会反应的放法）；对手 X 脑子全开（聪明对手），四种打法各一支；
//   - 每格 BSIM_NG 场（默认 400，两边对调各一半），每场双方重新构造；格内：A 的得分率（平局算半）、平均回合、A 平均每场放守镜光 / 反转的次数；
//   - 属性反转：A 是全员火属性（对水属性的对手吃亏），对手分「水系统一并带属性精灵」与「属性混杂」；
//   - 两边都带守镜光且都会反应：看战斗有没有被拖成长回合（平均回合、打满 60 回合上限的比例）。
// 运行：go test -tags bountysim -run 'TestVsBrainGuard|TestVsBrainRev|TestVsBrainMutual' -v -timeout 7200s ./internal/world

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"sa/server/internal/battle"
)

type vsCntStat struct {
	vsDuelStat
	Guards, Revs int // A 放的守镜光 / 属性反转次数合计
	// 对手实际打在 A 身上的样子（每回合结算后读公开记忆里「上回合」的受击汇总累加）
	Hits, Known, Dmg, Coop, Multi, MaxDmg, Turns2 int
}

// vsDuelCnt：a 站 aSide 边、b 站另一边，打 n 场，统计 a 的战绩（vsDuelStat 的 WinA 是 a 赢）与 a 放守镜光 / 属性反转的次数。
func (w *World) vsDuelCnt(host *entity, a, b vsTeamDef, n, aSide int) vsCntStat {
	var st vsCntStat
	w.Do(func() {
		w.Rules.EnemyGuardRate = 0.5
		for i := 0; i < n; i++ {
			t0, t1 := a, b
			if aSide == 1 {
				t0, t1 = b, a
			}
			room, err := w.vsBothStart(host, t0, t1)
			if err != nil {
				panic(err)
			}
			turns := 0
			for turns < 60 && len(room.members) > 0 && !room.ended {
				for _, m := range room.members {
					if m.fight == nil || m.fight.slot/battle.SideOffset != aSide {
						continue
					}
					if c := m.fight.cmd; c != nil && c.Kind == battle.Magic && c.Magic != nil {
						switch c.Magic.Func {
						case "MAGIC_MagicDef":
							st.Guards++
						case "MAGIC_AttReverse":
							st.Revs++
						}
					}
				}
				w.resolveTurn(room)
				turns++
				mem := room.memory()
				for sl := aSide * battle.SideOffset; sl < (aSide+1)*battle.SideOffset; sl++ {
					r := mem.rec[0][sl]
					st.Hits += r.hits
					st.Known += r.known
					st.Dmg += r.dmg
					st.Coop += r.coop
					st.Multi += r.multi
					st.MaxDmg = max(st.MaxDmg, r.maxDmg)
				}
				st.Turns2++
			}
			winner, _ := w.vsBothRun(room, 0)
			st.N++
			switch {
			case winner == aSide:
				st.WinA++
				st.Turns += turns
			case winner == 1-aSide:
				st.WinB++
				st.Turns += turns
			default:
				st.Draw++
			}
		}
	})
	return st
}

// vsBoth400：两个位置各 n/2 场合并。
func (w *World) vsBoth400(host *entity, a, b vsTeamDef, n int) vsCntStat {
	s0 := w.vsDuelCnt(host, a, b, n/2, 0)
	s1 := w.vsDuelCnt(host, a, b, n/2, 1)
	s0.add(s1.vsDuelStat)
	s0.Guards += s1.Guards
	s0.Revs += s1.Revs
	s0.Hits += s1.Hits
	s0.Known += s1.Known
	s0.Dmg += s1.Dmg
	s0.Coop += s1.Coop
	s0.Multi += s1.Multi
	s0.MaxDmg = max(s0.MaxDmg, s1.MaxDmg)
	s0.Turns2 += s1.Turns2
	return s0
}

func (s vsCntStat) cell(casts int) string {
	return fmt.Sprintf("%.1f%%（±%.1f）/ %.1f 回合 / 放 %.1f 次", s.score()*100, s.ci(), s.avgTurns(), float64(casts)/float64(max(1, s.N)))
}

func TestVsBrainGuardMatrix(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vsguardm")
	n := vsEnvInt("BSIM_NG", 400)
	o := &simOutput{t: t}
	o.line("# 守镜光：被测队伍 A（三种设定）对 聪明对手 X（脑子全开、四种打法），每格 %d 场（两个位置各 %d）；格内：A 的得分率（平局算半）（±95%% 区间）/ 平均回合 / A 每场平均放守镜光次数", n, n/2)
	o.line("")
	hdr, sep := "| A | 对手 X |", "|---|---|"
	for _, s := range vsGuardSettings() {
		hdr += " " + s.Name + " |"
		sep += "---|"
	}
	o.line("%s 会反应 − 不放 |", hdr)
	o.line("%s---|", sep)
	for _, detour := range []bool{true, false} {
		if !detour {
			o.line("")
			o.line("同样的对阵，但对手 X **不会绕开**光 / 镜的目标（Detour 关；其余全开）：")
			o.line("")
			o.line("%s 会反应 − 不放 |", hdr)
			o.line("%s---|", sep)
		}
		for _, a := range []vsTeamDef{vsGuardTeamTank(), vsGuardTeamDPS()} {
			for _, x := range vsStyleTeams() {
				x.Brain.Detour = detour
				row := "| " + a.Name + " | " + x.Name + " |"
				var sc []float64
				for _, s := range vsGuardSettings() {
					st := w.vsBoth400(host, withBrain(a, s.Brain), x, n)
					row += " " + st.cell(st.Guards) + " |"
					sc = append(sc, st.score()*100)
				}
				o.line("%s %+.1f 个点 |", row, sc[2]-sc[0])
			}
		}
	}
	o.line("")
	o.line("对手 X 实际的打法（打在 A·偏肉双奶 身上、A 不放守镜光时，公开记录里的统计）：")
	o.line("")
	o.line("| 对手 X | 每回合打 A 几下 | 每下平均伤害（已知的） | 合击的占比 | 多段连打的占比 | 单下最大伤害 |")
	o.line("|---|---|---|---|---|---|")
	for _, x := range vsStyleTeams() {
		st := w.vsBoth400(host, withBrain(vsGuardTeamTank(), vsGuardSettings()[0].Brain), x, n)
		o.line("| %s | %.1f | %.0f | %.0f%% | %.0f%% | %d |", x.Name, float64(st.Hits)/float64(max(1, st.Turns2)), float64(st.Dmg)/float64(max(1, st.Known)), float64(st.Coop)*100/float64(max(1, st.Hits)), float64(st.Multi)*100/float64(max(1, st.Hits)), st.MaxDmg)
	}
	o.save("vsbrain_guard_matrix.txt")
}

func vsEnvFloat(name string, def float64) float64 {
	if s := os.Getenv(name); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v
		}
	}
	return def
}

func TestVsBrainRevMatrix(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vsrevm")
	n := vsEnvInt("BSIM_NG", 400)
	o := &simOutput{t: t}
	o.line("# 属性反转：被测队伍 A（全员火属性，带彩虹与极光；三种设定）对 聪明对手 X（脑子全开），每格 %d 场；格内：A 的得分率 / 平均回合 / A 每场平均翻转次数", n)
	o.line("")
	hdr, sep := "| A | 对手 X |", "|---|---|"
	for _, s := range vsGuardSettings() {
		hdr += " " + s.Name + " |"
		sep += "---|"
	}
	o.line("%s 会反应 − 不放 |", hdr)
	o.line("%s---|", sep)
	a := vsRevTeam()
	a.Strength = 1.0
	mixed := vsStyleTeams()[0]
	mixed.Brain.Style = 0
	water := vsWaterTeam()
	water.Strength = vsEnvFloat("BSIM_WATER", 1.0)
	for _, x := range []vsTeamDef{water, mixed} {
		row := "| " + a.Name + " | " + x.Name + " |"
		var sc []float64
		for _, s := range vsGuardSettings() {
			st := w.vsBoth400(host, withBrain(a, s.Brain), x, n)
			row += " " + st.cell(st.Revs) + " |"
			sc = append(sc, st.score()*100)
		}
		o.line("%s %+.1f 个点 |", row, sc[2]-sc[0])
	}
	o.save("vsbrain_rev_matrix.txt")
}

func TestVsBrainMutual(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vsmutual")
	n := vsEnvInt("BSIM_NG", 400)
	o := &simOutput{t: t}
	o.line("# 两边都带守镜光：双方都用同一种设定对打（偏肉双奶 对 偏输出单奶、偏肉对偏肉），看战斗有没有被拖长；每格 %d 场、回合上限 60", n)
	o.line("")
	o.line("| 对阵 | 设定（双方一样） | 平均回合（分出胜负的） | 打满 60 回合没分出胜负 | 每场双方合计放守镜光 |")
	o.line("|---|---|---|---|---|")
	tank, dps := vsGuardTeamTank(), vsGuardTeamDPS()
	for _, p := range []struct{ a, b vsTeamDef }{{tank, dps}, {tank, tank}} {
		for _, s := range vsGuardSettings() {
			var st vsDuelStat
			var casts int
			for side := 0; side < 2; side++ {
				a, b := withBrain(p.a, s.Brain), withBrain(p.b, s.Brain)
				r := w.vsDuelCnt(host, a, b, n/2, side)
				// 再数对面放的：把 a、b 对调位置各打一遍太费，这里只数 a 放的，乘 2 近似双方合计（两队设定一样、装备相近）
				st.add(r.vsDuelStat)
				casts += r.Guards + r.Revs
			}
			o.line("| %s 对 %s | %s | %.1f | %.1f%%（%d / %d） | %.1f |", p.a.Name, p.b.Name, s.Name, st.avgTurns(), float64(st.Draw)*100/float64(max(1, st.N)), st.Draw, st.N, 2*float64(casts)/float64(max(1, st.N)))
		}
	}
	o.save("vsbrain_mutual.txt")
}
