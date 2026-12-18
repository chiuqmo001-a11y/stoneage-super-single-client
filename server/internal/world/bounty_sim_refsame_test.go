//go:build bountysim

package world

import (
	"fmt"
	"testing"
)

// TestBountySimRefsSameEra：官方战斗 NPC 头目 × 「同纪元装备」的练满 5 转 140（单人 / 满编）与同纪元新晋级满编。
// 官方头目的纪元取 floorRequiredEra 的粗分类（2.5 / 3.0-4.0 / 5.0），装备档按 simMaxedGearFor。
func TestBountySimRefsSameEra(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 官方头目 × 同纪元装备的练满 5 转 140 / 新晋级满编（每组 %d 场；格内 胜率 / 回合 / 剩血）", n)
	eraOf := map[string]int{"2.5": Era25, "3.0-4.0": Era40, "5.0": Era50}
	heroes := map[int][3]*simHero{}
	for _, era := range []int{Era25, Era40, Era50} {
		s, _ := w.simMaxedAt(era, 0)
		f, _ := w.simMaxedAt(era, 4)
		e, _ := w.simEntryPlayer(era, 4)
		heroes[era] = [3]*simHero{w.simBuildHero(t, s), w.simBuildHero(t, f), w.simBuildHero(t, e)}
	}
	o.line("| 纪元 | 头目 | 练满单人 | 练满满编 | 新晋级满编 |")
	for _, rb := range simRefBosses() {
		era, ok := eraOf[rb.Era]
		if !ok || rb.Boss.NPCFloor == 0 || !simShouldRun(rb.Boss.Name) {
			continue
		}
		row := fmt.Sprintf("| %s | %s |", rb.Era, rb.Boss.Name)
		for _, h := range heroes[era] {
			r := w.simRun(h, rb.Boss, n)
			row += fmt.Sprintf(" %.0f%%/%.1f/%.0f%% |", r.WinPct(), r.Turns/float64(max(1, r.Wins)), r.HPLeft/float64(max(1, r.Wins))*100)
			if r.Timeouts > 0 {
				row += fmt.Sprintf("(超时%d)", r.Timeouts)
			}
		}
		o.line("%s", row)
	}
	o.save("refs_same_era.txt")
}
