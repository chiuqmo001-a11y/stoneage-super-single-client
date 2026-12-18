//go:build bountysim

package world

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// 方案用的强度系数 k：阵容 = 该纪元晋级终章阵容（eraDefs.BossEIDs，等级 BossLv，不封顶、不逃跑、魔法技换物理技），
// 血 ×k、攻 ×(1+0.4(k-1))、防 ×(1+0.2(k-1))（k<1 时同公式往下减，最低 0.3 倍）。k = 1 就是原数值。
func simGroupK(era int, k float64) simBoss {
	d := getEraDef(min(era, Era80))
	f := func(v float64) float64 { return max(0.3, v) }
	return simBoss{Name: fmt.Sprintf("%s终章阵容 k=%.2f", eraVer(min(era, Era80)), k), EIDs: d.BossEIDs, Lv: d.BossLv, NoMagic: true, NoEscape: true,
		HPMul: f(k), AtkMul: f(1 + 0.4*(k-1)), DefMul: f(1 + 0.2*(k-1))}
}

// 练满的 5 转 140 在各纪元能穿到的装备（估算）。
func simMaxedGearFor(era int) simGear {
	switch {
	case era <= Era25:
		return simGear1
	case era <= Era50:
		return simGear2
	case era <= Era80:
		return simGear3
	}
	return simGear4
}

// simMaxedAt 练满的 5 转 140，装备按纪元，宠物取该纪元宠物池里最强的 Lv140 上等宠。
func (w *World) simMaxedAt(era int, clones int) (simPlayer, string) {
	eid, pn := w.simBestPet(min(era, Era80), 140, true)
	return simPlayer{Name: "练满5转140", Era: era, Trans: 5, Level: 140, Points: 625, Weights: [4]int{30, 40, 10, 20}, Gear: simMaxedGearFor(era),
		PetEid: eid, PetLv: 140, PetHigh: true, RideLv: 140, Clones: clones}, pn
}

func simKs() []float64 {
	if s := os.Getenv("BSIM_KS"); s != "" {
		var out []float64
		for _, p := range strings.Split(s, ",") {
			if v, err := strconv.ParseFloat(strings.TrimSpace(p), 64); err == nil {
				out = append(out, v)
			}
		}
		return out
	}
	return []float64{0.3, 0.4, 0.5, 0.6, 0.7, 0.85, 1, 1.25, 1.5, 2, 2.5, 3, 4}
}

// TestBountySimTune：每个纪元，终章阵容 × 一串 k × 四支队伍（新晋级单人 / 满编、练满同纪元装备单人 / 满编）。
func TestBountySimTune(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 强度系数 k 扫描（每格 %d 场；格内为 胜率%%/平均回合）", n)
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
			teams = append(teams, tm{fmt.Sprintf("新晋级%s", map[int]string{0: "单人", 4: "满编"}[cl]), w.simBuildHero(t, pl)})
		}
		for _, cl := range []int{0, 4} {
			pl, _ := w.simMaxedAt(row.Era, cl)
			teams = append(teams, tm{fmt.Sprintf("练满%s", map[int]string{0: "单人", 4: "满编"}[cl]), w.simBuildHero(t, pl)})
		}
		o.line("## %s（练满装备：%s）", eraVer(row.Era), simMaxedGearFor(row.Era).Name)
		hdr := "| k |"
		for _, x := range teams {
			hdr += " " + x.name + " |"
		}
		o.line("%s", hdr)
		for _, k := range simKs() {
			b := simGroupK(row.Era, k)
			line := fmt.Sprintf("| %.2f |", k)
			for _, x := range teams {
				r := w.simRun(x.h, b, n)
				line += fmt.Sprintf(" %.0f%%/%.1f |", r.WinPct(), r.Turns/float64(max(1, r.Wins)))
			}
			o.line("%s", line)
		}
	}
	o.save("tune.txt")
}
