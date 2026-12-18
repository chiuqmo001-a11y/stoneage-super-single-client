package world

import "sa/server/internal/battle"

// 守镜光 / 属性反转对照测试用的队伍（vsbrain_sim_guard_test.go 用，也在这里做单元测试的夹具）：
//   - 被测队伍 A：vsGuardTeamTank（偏肉、双奶）、vsGuardTeamDPS（偏输出、单奶），都带守 / 镜 / 光的装备；vsRevTeam 带彩虹与极光、全员火属性；
//   - 对手 X：合击流 / 重击流 / 多段流 / 混合流各一支（vsStyleTeams），不带守镜光；属性统一（水）带属性精灵的 vsWaterTeam 与属性混杂的 vsStyleTeams[0]。
//     X 的脑子一律全开（Smart），重击流 / 多段流 / 混合流靠 Brain.Style 脚本让「少数几下大伤害 / 多段」真的出现；
//   - 全部过 validateVsTeam（宠物、技能、装备都 4.0 以内，装备版本核对见 TestVsGearEra）。
// 装备：守 1468（3.0 档护身符）、镜 2520（奇洛斯的戒指）、光 2519（奇诺的手环）、彩虹 1269、极光乐器4 10343、水 Lv4 竖琴 1272。

// vsGuardAStrength 是被测队伍 A 的强度系数：调到对四种打法的 X 胜率都不贴着 0% / 100%，差别才看得出来。
const vsGuardAStrength = 0.9

func vsMk(role, profile string, pet int, petSk []int, spare int, spareSk []int, elem [4]int, weapon, d1, d2 int) vsMemberDef {
	return vsMemberDef{Role: role, Profile: profile, Pet: pet, PetSkills: petSk, Spare: spare, SpareSkills: spareSk, Elem: elem, Weapon: weapon, Deco1: d1, Deco2: d2}
}

// vsGuardTeamTank：偏肉有双奶（控场 + 两输出 + 两奶妈），全队带守镜光。
func vsGuardTeamTank() vsTeamDef {
	z := [4]int{}
	return vsTeamDef{Name: "A·偏肉双奶", Strength: vsGuardAStrength, Members: []vsMemberDef{
		vsMk(cloneRoleControl, "高敏控场·毒雾", 1599, []int{1, 2, 10, 3}, 1588, []int{1, 2, 3, 10}, z, 0, 0, 1468),
		vsMk(cloneRoleDPS, "高敏攻击", 1653, []int{1, 2, 11, 40}, 309, []int{1, 2, 40, 51, 150}, z, 0, 2520, 2519),
		vsMk(cloneRoleDPS, "低敏攻击·重击", 1589, []int{1, 2, 10, 51}, 1660, []int{1, 2, 11, 40, 51}, z, 0, 1468, 0),
		vsMk(cloneRoleHealer, "高敏医生·守", 1609, []int{1, 2, 20, 150, 3}, 332, []int{1, 2, 10, 3}, z, 0, 0, 2519),
		vsMk(cloneRoleHealer, "低敏医生·光", 1610, []int{1, 2, 20, 150, 10, 3, 51}, 1796, []int{1, 2, 11, 40, 51, 150, 3}, z, 0, 2902, 2520),
	}}
}

// vsGuardTeamDPS：偏输出单奶（控场 + 三输出 + 一奶妈），全队带守镜光。
func vsGuardTeamDPS() vsTeamDef {
	z := [4]int{}
	return vsTeamDef{Name: "A·偏输出单奶", Strength: vsGuardAStrength, Members: []vsMemberDef{
		vsMk(cloneRoleControl, "高敏控场·毒雾", 1599, []int{1, 2, 10, 3}, 1588, []int{1, 2, 3, 10}, z, 0, 0, 1468),
		vsMk(cloneRoleDPS, "高敏攻击", 1581, []int{1, 2, 11, 51, 40, 3}, 1599, []int{1, 2, 40, 150}, z, 0, 2520, 2519),
		vsMk(cloneRoleDPS, "低敏攻击·重击", 1660, []int{1, 2, 11, 51, 40}, 330, []int{1, 2, 10, 3}, z, 0, 1468, 0),
		vsMk(cloneRoleDPS, "低敏攻击·重击", 1645, []int{1, 2, 10, 50, 40, 3}, 1589, []int{1, 2, 11, 40}, z, 0, 2520, 0),
		vsMk(cloneRoleHealer, "高敏医生·守", 1609, []int{1, 2, 20, 150, 3}, 332, []int{1, 2, 10, 3}, z, 0, 0, 0), // 单奶妈不带光：头目战配置的单奶妈第一回合老逻辑会把带的光镜守放到 0 号位（打到对面去，白占一回合），那是零值行为，这里不让它干扰对照
	}}
}

// vsRevTeam：全员火属性（人物火 10、宠物火系），带彩虹与极光（都放在输出人物身上：控场与奶妈的行动在优先级里排在前面，很少轮到放精灵）；对水属性的对手吃亏，翻转属性才有得赚。
func vsRevTeam() vsTeamDef {
	f := [4]int{0, 0, 10, 0}
	return vsTeamDef{Name: "A·火系反转", Strength: vsGuardAStrength, Members: []vsMemberDef{
		vsMk(cloneRoleControl, "高敏控场·毒雾", 1660, []int{1, 2, 10, 3}, 1589, []int{1, 2, 3, 10}, f, 0, 0, 0),
		vsMk(cloneRoleDPS, "高敏攻击", 1588, []int{1, 2, 10, 3}, 1599, []int{1, 2, 11, 40}, f, 0, 10343, 0),
		vsMk(cloneRoleDPS, "低敏攻击·重击", 309, []int{1, 2, 10, 51, 40}, 1653, []int{1, 2, 11, 40}, f, 0, 1269, 0),
		vsMk(cloneRoleHealer, "高敏医生·守", 1605, []int{1, 2, 20, 150, 3}, 1609, []int{1, 2, 10}, f, 0, 0, 0),
		vsMk(cloneRoleHealer, "低敏医生·光", 1796, []int{1, 2, 20, 150, 3, 10, 51}, 1610, []int{1, 2, 20, 150, 3, 10, 51}, f, 0, 2902, 0),
	}}
}

// vsStyleTeams 是对手 X 的四种打法：0 合击流、1 重击流、2 多段流、3 混合流。三输出 + 控场 + 奶妈；脑子全开，打法靠 Style 脚本。
func vsStyleTeams() []vsTeamDef {
	z := [4]int{}
	mk := func(name string, style int, ms ...vsMemberDef) vsTeamDef {
		b := vsBrainAll()
		b.Style = style
		return vsTeamDef{Name: name, Strength: 1.0, Brain: b, Members: ms}
	}
	return []vsTeamDef{
		mk("X·合击流", 0,
			vsMk(cloneRoleDPS, "高敏攻击", 1660, []int{1, 2}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1645, []int{1, 2}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1581, []int{1, 2}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleControl, "高敏控场·毒雾", 1610, []int{1, 2}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleHealer, "高敏医生·守", 1845, []int{1, 2}, -1, nil, z, 0, 0, 0)),
		mk("X·重击流", 1,
			vsMk(cloneRoleDPS, "高敏攻击", 353, []int{1, 2, 41, 52}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1645, []int{1, 2, 40, 51}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1660, []int{1, 2, 40, 51}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleControl, "高敏控场·毒雾", 1610, []int{1, 2, 40, 51}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleHealer, "高敏医生·守", 1845, []int{1, 2, 20}, -1, nil, z, 0, 0, 0)),
		mk("X·多段流", 2,
			vsMk(cloneRoleDPS, "高敏攻击", 1926, []int{1, 2, 541, 11}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1973, []int{1, 2, 541, 10}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 353, []int{1, 2, 13, 12}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleControl, "高敏控场·毒雾", 1610, []int{1, 2, 11, 10}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleHealer, "高敏医生·守", 1845, []int{1, 2, 20}, -1, nil, z, 0, 0, 0)),
		mk("X·混合流", 3,
			vsMk(cloneRoleDPS, "高敏攻击", 353, []int{1, 2, 41, 52, 13}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1926, []int{1, 2, 541, 50}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleDPS, "低敏攻击·重击", 1660, []int{1, 2, 40, 11}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleControl, "高敏控场·毒雾", 1610, []int{1, 2, 40, 11}, -1, nil, z, 0, 0, 0),
			vsMk(cloneRoleHealer, "高敏医生·守", 1845, []int{1, 2, 20}, -1, nil, z, 0, 0, 0)),
	}
}

// vsWaterTeam：全员水属性（人物水 10、宠物水系）、带水的精灵 Lv4（Element 开着）：属性统一并带属性精灵的对手。
func vsWaterTeam() vsTeamDef {
	w := [4]int{0, 10, 0, 0}
	b := vsBrainAll()
	return vsTeamDef{Name: "X·水系统一", Strength: 1.0, Brain: b, Members: []vsMemberDef{
		vsMk(cloneRoleControl, "高敏控场·毒雾", 1599, []int{1, 2, 10, 3}, -1, nil, w, 0, 0, 1272),
		vsMk(cloneRoleDPS, "高敏攻击", 1653, []int{1, 2, 11, 40}, -1, nil, w, 0, 0, 0),
		vsMk(cloneRoleDPS, "低敏攻击·重击", 1589, []int{1, 2, 10, 51}, -1, nil, w, 0, 0, 0),
		vsMk(cloneRoleHealer, "高敏医生·守", 1609, []int{1, 2, 20, 150, 3}, -1, nil, w, 0, 0, 0),
		vsMk(cloneRoleHealer, "低敏医生·光", 1610, []int{1, 2, 20, 150, 10, 3, 51}, -1, nil, w, 0, 0, 0),
	}}
}

// vsGuardSettings 是被测队伍 A 的三种守镜光 / 反转设定：不放（Guard、Reverse、Smart 都关）、保守放法（Guard、Reverse 开、Smart 关）、会反应的放法（全开）。
func vsGuardSettings() []struct {
	Name  string
	Brain vsBrain
} {
	base := vsBrain{PetSkill: true, Swap: true, Element: true}
	cons := base
	cons.Guard, cons.Reverse = true, true
	smart := cons
	smart.Smart = true
	for i, b := range []*vsBrain{&base, &cons, &smart} { // 绕开光 / 镜是进攻方的反应，三种设定都有，差别只在放不放、怎么放
		_ = i
		b.Detour = true
	}
	return []struct {
		Name  string
		Brain vsBrain
	}{{"不放", base}, {"保守放法", cons}, {"会反应的放法", smart}}
}

var _ = battle.SideOffset
