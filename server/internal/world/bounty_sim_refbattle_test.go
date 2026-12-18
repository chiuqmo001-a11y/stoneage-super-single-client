//go:build bountysim

package world

import (
	"fmt"
	"testing"
)

// ---------------- 参照头目（官方战斗 NPC 与各纪元晋级终章）----------------

type simRefBoss struct {
	Era  string
	Boss simBoss
}

func simRefBosses() []simRefBoss {
	var out []simRefBoss
	npc := func(era, name string, floor int, npcName string) {
		out = append(out, simRefBoss{era, simBoss{Name: name, NPCFloor: floor, NPCName: npcName}})
	}
	npc("2.5", "里昂蛙王(Lv90)", 30605, "里昂蛙王")
	npc("2.5", "PC团老大(Lv100)", 5582, "PC团老大")
	npc("2.5", "龙王的守卫(Lv120)", 5510, "龙王的守卫")
	npc("2.5", "帖拉所伊朵(20楼)", 32020, "帖拉所伊朵")
	npc("2.5", "蛇王守护(Lv120×3)", 9355, "蛇王守护")
	npc("2.5", "黑暗精灵王(Lv120)", 30619, "黑暗精灵王")
	npc("3.0-4.0", "席思(Lv70-80×10)", 7135, "席思")
	npc("3.0-4.0", "布鲁斯壮(Lv100)", 7454, "布鲁斯壮")
	npc("3.0-4.0", "柯比罗尔(Lv100×10)", 7024, "柯比罗尔")
	npc("3.0-4.0", "黑暗使者×10(Lv140)", 8514, "地精灵")
	npc("3.0-4.0", "雷尔(Lv200)", 8519, "雷尔")
	npc("5.0", "骷髅宝箱·海贼王(Lv120)", 60035, "骷髅宝箱")
	npc("5.0", "洛克侨(Lv140)", 8006, "洛克侨")
	npc("5.0", "杰夫(Lv140)", 8029, "杰夫")
	for _, d := range eraDefs {
		out = append(out, simRefBoss{eraVer(d.Era), simBoss{Name: fmt.Sprintf("晋级终章·%s(Lv%d)", d.BossName, d.BossLv), EIDs: d.BossEIDs, Lv: d.BossLv, EraCap: d.Era, NoMagic: true}})
	}
	return out
}

// TestBountySimRefs：各参照头目 × 练满的 5 转 140（五种配置）。
func TestBountySimRefs(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 参照头目 × 练满5转140（每组 %d 场）", n)
	type tm struct {
		name string
		g    simGear
		cl   int
	}
	teams := []tm{{"装备4满编", simGear4, 4}, {"装备4单人", simGear4, 0}, {"装备2满编", simGear2, 4}, {"装备2单人", simGear2, 0}, {"无装备单人", simGearNone, 0}}
	var heroes []*simHero
	for _, x := range teams {
		pl, _ := w.simMaxedPlayer(x.g, x.cl)
		heroes = append(heroes, w.simBuildHero(t, pl))
	}
	hdr := "| 纪元 | 头目 |"
	for _, x := range teams {
		hdr += " " + x.name + " |"
	}
	o.line("%s", hdr)
	for _, rb := range simRefBosses() {
		if !simShouldRun(rb.Boss.Name) {
			continue
		}
		row := fmt.Sprintf("| %s | %s |", rb.Era, rb.Boss.Name)
		for _, h := range heroes {
			r := w.simRun(h, rb.Boss, n)
			row += fmt.Sprintf(" %.0f%%/%.1f回合/%.0f%%血 |", r.WinPct(), r.Turns/float64(max(1, r.Wins)), r.HPLeft/float64(max(1, r.Wins))*100)
			if r.Timeouts > 0 {
				row += fmt.Sprintf("(超时%d)", r.Timeouts)
			}
		}
		o.line("%s", row)
	}
	o.save("refs.txt")
}
