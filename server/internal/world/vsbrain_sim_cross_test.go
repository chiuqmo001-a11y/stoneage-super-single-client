//go:build bountysim

package world

import (
	"fmt"
	"testing"
)

// TestVsBrainCross 是测试三的补充：镜像对打里两边的属性、宠物一模一样，属性精灵 / 属性反转 / 守镜光 的好处天然被抵消（战场属性对双方同样得益）。
// 这里换成属性不对称的对阵：A 队（新脑子，全开 / 关掉一项）打 B 队（现有脑子），两个位置各 N 场，报 A 的得分率。
// 同一个对阵里「全开」与「关掉某项」的差，就是这一项在这个对阵里的贡献。
func TestVsBrainCross(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vscross")
	n := vsEnvInt("BSIM_NC", 300)
	all := vsFullTeams()
	pairs := []struct{ a, b int }{{3, 4}, {4, 3}, {3, 1}, {1, 3}, {2, 3}, {0, 3}} // 队序号：0 毒雾 1 重击 2 圣兽 3 碧水 4 炎风
	o := &simOutput{t: t}
	o.line("# 属性不对称的对阵：A 队（新脑子）打 B 队（现有脑子），每个位置 %d 场、共 %d 场；格内：A 的得分率（平局算半）（±95%% 区间）", n, 2*n)
	o.line("")
	hdr, sep := "| A（新脑子）对 B（现有脑子） | 全开 | 关掉全部（= 现有脑子） |", "|---|---|---|"
	for _, f := range vsFlagNames {
		hdr += " 关掉" + f + " |"
		sep += "---|"
	}
	o.line("%s", hdr)
	o.line("%s", sep)
	for _, p := range pairs {
		a, b := all[p.a], withBrain(all[p.b], vsBrain{})
		row := fmt.Sprintf("| %s 对 %s |", a.Name, b.Name)
		tot, _, _ := w.vsBothSides(host, withBrain(a, vsBrainAll()), b, n)
		row += fmt.Sprintf(" %.1f%%（±%.1f）|", tot.score()*100, tot.ci())
		tot, _, _ = w.vsBothSides(host, withBrain(a, vsBrain{}), b, n)
		row += fmt.Sprintf(" %.1f%%（±%.1f）|", tot.score()*100, tot.ci())
		for i := range vsFlagNames {
			tot, _, _ = w.vsBothSides(host, withBrain(a, vsDropFlag(i)), b, n)
			row += fmt.Sprintf(" %.1f%%（±%.1f）|", tot.score()*100, tot.ci())
		}
		o.line("%s", row)
	}
	o.save("vsbrain_cross.txt")
}
