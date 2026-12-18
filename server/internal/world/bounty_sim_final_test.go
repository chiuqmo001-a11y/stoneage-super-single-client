//go:build bountysim

package world

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// simRoundK 把二分出来的 k 取整成好记的数（<3 取 0.05 的倍数，3~6 取 0.1，6 以上取 0.25）。
func simRoundK(k float64) float64 {
	switch {
	case k < 3:
		return math.Round(k*20) / 20
	case k < 6:
		return math.Round(k*10) / 10
	}
	return math.Round(k*4) / 4
}

// TestBountySimFinal：每纪元三档强度（甲 练满单人约 75%、乙 练满单人约 5%、丙 练满满编约 50%），
// 取整后的 k 再用五支队伍各打 N 场，并列出每只敌人的数值。结果写 final.txt。
func TestBountySimFinal(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 方案三档 × 参照队伍（每格 %d 场）：格内 胜率%% / 平均回合 / 胜场剩血%%", n)
	for _, row := range simEntryTable {
		if !simShouldRun(eraVer(row.Era)) {
			continue
		}
		type tm struct {
			name string
			h    *simHero
		}
		plS, _ := w.simEntryPlayer(row.Era, 0)
		plF, pn := w.simEntryPlayer(row.Era, 4)
		entryS, entryF := w.simBuildHero(t, plS), w.simBuildHero(t, plF)
		mS, _ := w.simMaxedAt(row.Era, 0)
		mF, mpn := w.simMaxedAt(row.Era, 4)
		maxS, maxF := w.simBuildHero(t, mS), w.simBuildHero(t, mF)
		noG := mF
		noG.Gear = simGearNone
		maxNoGear := w.simBuildHero(t, noG)
		teams := []tm{{"新晋级单人", entryS}, {"新晋级满编", entryF}, {"练满单人", maxS}, {"练满满编", maxF}, {"练满满编·无装备", maxNoGear}}
		k1 := simRoundK(w.simFindK(maxS, row.Era, 0.75, n))
		k2 := simRoundK(w.simFindK(maxS, row.Era, 0.05, n))
		k3 := simRoundK(w.simFindK(maxF, row.Era, 0.50, n))
		o.line("## %s｜新晋级 %d转Lv%d %s 宠%s｜练满 5转Lv140 %s 宠%s｜甲 k=%.2f  乙 k=%.2f  丙 k=%.2f", eraVer(row.Era), row.Trans, row.Level, row.Gear.Name, pn, simMaxedGearFor(row.Era).Name, mpn, k1, k2, k3)
		hdr := "| 档 | k |"
		for _, x := range teams {
			hdr += " " + x.name + " |"
		}
		o.line("%s", hdr)
		for _, tier := range []struct {
			name string
			k    float64
		}{{"甲", k1}, {"乙", k2}, {"丙", k3}} {
			b := simOptionBase(row.Era, tier.k)
			line := fmt.Sprintf("| %s | %.2f |", tier.name, tier.k)
			for _, x := range teams {
				r := w.simRun(x.h, b, n)
				line += fmt.Sprintf(" %.0f%%/%.1f/%.0f%% |", r.WinPct(), r.Turns/float64(max(1, r.Wins)), r.HPLeft/float64(max(1, r.Wins))*100)
			}
			o.line("%s", line)
			var names []string
			w.Do(func() {
				for _, f := range w.simBossFighters(b) {
					names = append(names, fmt.Sprintf("%s(Lv%d 血%d 攻%d 防%d 敏%d)", f.Name, f.Level, f.MaxHP, f.Atk, f.Def, f.Quick))
				}
			})
			o.line("      敌方：%s", strings.Join(names, "；"))
		}
	}
	o.save("final.txt")
}

// TestBountySimCurrentMaxed：现用讨伐 × 练满的 5 转 140（装备按纪元）与新晋级，现用阵容照原样（敌人会逃跑）与「不逃跑」各打一遍。
func TestBountySimCurrentMaxed(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 现用讨伐 × 参照队伍（含不逃跑对照；每格 %d 场；格内 胜率%% / 平均回合 / 剩血%%）", n)
	for _, row := range simEntryTable {
		if !simShouldRun(eraVer(row.Era)) {
			continue
		}
		fl := simEraFloors(row.Era)
		type tm struct {
			name string
			h    *simHero
		}
		var teams []tm
		for _, cl := range []int{0, 4} {
			pl, _ := w.simEntryPlayer(row.Era, cl)
			teams = append(teams, tm{"新晋级" + map[int]string{0: "单人", 4: "满编"}[cl], w.simBuildHero(t, pl)})
		}
		for _, cl := range []int{0, 4} {
			pl, _ := w.simMaxedAt(row.Era, cl)
			teams = append(teams, tm{"练满" + map[int]string{0: "单人", 4: "满编"}[cl], w.simBuildHero(t, pl)})
		}
		o.line("## %s（每日层%d 每周层%d；练满装备 %s）", eraVer(row.Era), fl[0], fl[1], simMaxedGearFor(row.Era).Name)
		hdr := "| 头目 |"
		for _, x := range teams {
			hdr += " " + x.name + " |"
		}
		o.line("%s", hdr)
		for _, c := range []struct {
			name string
			b    simBoss
		}{
			{fmt.Sprintf("每日 层%d", fl[0]), simBoss{Floor: fl[0]}},
			{fmt.Sprintf("每日 层%d 不逃跑", fl[0]), simBoss{Floor: fl[0], NoEscape: true}},
			{fmt.Sprintf("每周 层%d", fl[1]), simBoss{Floor: fl[1]}},
			{fmt.Sprintf("每周 层%d 不逃跑", fl[1]), simBoss{Floor: fl[1], NoEscape: true}},
		} {
			line := fmt.Sprintf("| %s |", c.name)
			for _, x := range teams {
				r := w.simRun(x.h, c.b, n)
				line += fmt.Sprintf(" %.0f%%/%.1f/%.0f%% |", r.WinPct(), r.Turns/float64(max(1, r.Wins)), r.HPLeft/float64(max(1, r.Wins))*100)
			}
			o.line("%s", line)
		}
	}
	o.save("current_maxed.txt")
}
