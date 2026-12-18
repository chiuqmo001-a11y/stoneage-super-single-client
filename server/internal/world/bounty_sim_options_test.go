//go:build bountysim

package world

import (
	"fmt"
	"math"
	"testing"
)

// simOptionBase 各纪元、系数 k 的讨伐头目：直接走正式代码 psbounty.go 的 bountyFightersK（阵容见 bountyFightLineup：
// 2.5 用试炼之塔 10 层的暴龙雷龙军团，3.0-4.0 到 8.0 用各自的晋级终章阵容，8.0 通关借用 8.0 的；不封顶、不逃跑、魔法技换物理技）。
func simOptionBase(era int, k float64) simBoss {
	return simBoss{ProdEra: era, ProdK: k, Name: fmt.Sprintf("%s讨伐 k=%.2f", eraVer(min(era, Era80)), k)}
}

// simFindK 二分找一个 k，使该队伍打 simOptionBase(era,k) 的胜率最接近 target（胜率随 k 增大而降低）。
func (w *World) simFindK(h *simHero, era int, target float64, n int) float64 {
	lo, hi := math.Log(0.3), math.Log(14)
	for i := 0; i < 11; i++ {
		mid := (lo + hi) / 2
		r := w.simRun(h, simOptionBase(era, math.Exp(mid)), n)
		if r.WinPct()/100 > target {
			lo = mid
		} else {
			hi = mid
		}
	}
	return math.Exp((lo + hi) / 2)
}

// TestBountySimOptions：各纪元找出三档强度的 k，并把四支队伍在这三档的胜率列全。
//
//	A 档「认真打」    ：练满（同纪元装备）单人胜率约 75%；
//	B 档「必须满编」  ：练满单人胜率约 5%、满编约 90% 以上；
//	C 档「满编也只剩一半」：练满满编胜率约 50%。
func TestBountySimOptions(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 三档强度（每格 %d 场）：格内 胜率%% / 平均回合 / 胜场剩血%%", n)
	for _, row := range simEntryTable {
		if !simShouldRun(eraVer(row.Era)) {
			continue
		}
		type tm struct {
			name string
			h    *simHero
		}
		var teams []tm
		for _, cl := range []int{0, 4} {
			pl, _ := w.simEntryPlayer(row.Era, cl)
			teams = append(teams, tm{"新晋级" + map[int]string{0: "单人", 4: "满编"}[cl], w.simBuildHero(t, pl)})
		}
		var maxS, maxF *simHero
		for _, cl := range []int{0, 4} {
			pl, pn := w.simMaxedAt(row.Era, cl)
			h := w.simBuildHero(t, pl)
			teams = append(teams, tm{"练满" + map[int]string{0: "单人", 4: "满编"}[cl], h})
			if cl == 0 {
				maxS = h
			} else {
				maxF = h
			}
			_ = pn
		}
		kA := w.simFindK(maxS, row.Era, 0.75, n)
		kB := w.simFindK(maxS, row.Era, 0.05, n)
		kC := w.simFindK(maxF, row.Era, 0.50, n)
		o.line("## %s（练满装备 %s）  A档 k=%.2f  B档 k=%.2f  C档 k=%.2f", eraVer(row.Era), simMaxedGearFor(row.Era).Name, kA, kB, kC)
		hdr := "| 档 | 敌方首只（等级/血/攻/防） |"
		for _, x := range teams {
			hdr += " " + x.name + " |"
		}
		o.line("%s", hdr)
		for _, tier := range []struct {
			name string
			k    float64
		}{{"A", kA}, {"B", kB}, {"C", kC}} {
			b := simOptionBase(row.Era, tier.k)
			var first string
			w.Do(func() {
				fs := w.simBossFighters(b)
				if len(fs) > 0 {
					first = fmt.Sprintf("%s Lv%d/%d/%d/%d", fs[0].Name, fs[0].Level, fs[0].MaxHP, fs[0].Atk, fs[0].Def)
				}
			})
			line := fmt.Sprintf("| %s k=%.2f | %s |", tier.name, tier.k, first)
			for _, x := range teams {
				r := w.simRun(x.h, b, n)
				line += fmt.Sprintf(" %.0f%%/%.1f/%.0f%% |", r.WinPct(), r.Turns/float64(max(1, r.Wins)), r.HPLeft/float64(max(1, r.Wins))*100)
			}
			o.line("%s", line)
		}
	}
	o.save("options.txt")
}
