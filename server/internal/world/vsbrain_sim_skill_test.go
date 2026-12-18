//go:build bountysim

package world

import (
	"fmt"
	"testing"
)

// vsStripSkills 是同一支队伍把技能 ids 从所有宠物（战宠、备用宠）的技能栏里拿掉。
func vsStripSkills(t vsTeamDef, ids ...int) vsTeamDef {
	t.Members = append([]vsMemberDef(nil), t.Members...)
	cut := func(in []int) []int {
		var out []int
		for _, s := range in {
			keep := true
			for _, id := range ids {
				keep = keep && s != id
			}
			if keep {
				out = append(out, s)
			}
		}
		return out
	}
	for i := range t.Members {
		t.Members[i].PetSkills = cut(t.Members[i].PetSkills)
		t.Members[i].SpareSkills = cut(t.Members[i].SpareSkills)
	}
	return t
}

// TestVsBrainSkillAblate 是调分用的：新脑子全开，对同一支队伍把某个技能从所有宠物的技能栏里拿掉，看这个技能有没有贡献（>50% = 有）。
func TestVsBrainSkillAblate(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vsskill")
	n := vsEnvInt("BSIM_NS", 100)
	o := &simOutput{t: t}
	o.line("# 技能逐个拿掉（每格每个位置 %d 场；格内：有这个技能的一方得分率）", n)
	skills := []struct {
		name string
		ids  []int
	}{{"破除防御", []int{3}}, {"连击/三段/T四五段", []int{10, 11, 12, 13}}, {"忠犬", []int{20}}, {"一击必杀", []int{40, 41}}, {"背水", []int{50, 51, 52}},
		{"地球一周", []int{120}}, {"不防守战法", []int{150, 151, 152}}, {"落马术", []int{210}}, {"狂暴", []int{541}}, {"疾速", []int{542}}, {"猛毒", []int{61}}}
	hdr, sep := "| 技能 |", "|---|"
	for _, tm := range vsSimTeams() {
		hdr += " " + tm.Name + " |"
		sep += "---|"
	}
	o.line("%s 平均 |", hdr)
	o.line("%s---|", sep)
	for _, sk := range skills {
		row, sum, cnt := "| "+sk.name+" |", 0.0, 0
		for _, tm := range vsSimTeams() {
			all := withBrain(tm, vsBrainAll())
			tot, _, _ := w.vsBothSides(host, all, vsStripSkills(all, sk.ids...), n)
			row += fmt.Sprintf(" %.0f%% |", tot.score()*100)
			sum += tot.score() * 100
			cnt++
		}
		o.line("%s %.1f%% |", row, sum/float64(max(1, cnt)))
	}
	o.save("vsbrain_skill_ablate.txt")
}
