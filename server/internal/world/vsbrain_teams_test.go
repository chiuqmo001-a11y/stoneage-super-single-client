package world

// 测试用的五套「满配」阵容（模拟与单元测试共用，只在测试代码里）：现有三个预置阵各加一份满配（同样的人物档案与战宠，
// 补上技能栏、备用宠、带精灵的饰品），另配两套（碧水护卫队、炎风突击队）。
// 约束（vsbrain_teams_test.go 的 TestVsFullTeamsValid 守着）：全部过 validateVsTeam（宠物、技能、装备都是真实可用的），
// 备用宠的主属性与主战宠不同，宠物技能栏里的技能都有打分规则（vsPetScore）。
//
// 装备（全部 itemset6 里真实存在、不是职业装、每人饰品两格不同种类；4.0 以内：psequip_v2.go 的 PK 军需官表里是 2.5 / 3.0 档的，
// 或表里没有、版本不明但名字与等级门槛是老装备的）：
//
//	光 2519 奇诺的手环（手环，Lv40，表里没有）、镜 2520 奇洛斯的戒指（戒指，Lv40，表里没有）、守 1468 威鲁护身符4（3.0 档，护身符）
//	彩虹 1269 阿鲁帖拉鸣子（2.5 档）、极光 10343 极光乐器4（3.0 档）
//	火 1273 / 水 1272 芙雷美雅、阿昆尼斯 Lv4 竖琴（3.0 档，乐器）
//
// 乐器、护身符、戒指、手环都占饰品格，所以每人最多一件乐器。Lv5 的守 / 光 / 镜、Lv5 金币、彩虹5（1469、1279、1280、1283……）是 6.0+ 档，不能用。

// 现有预置阵 + 脑子全开 + 满配的版本：按名字找预置阵，逐个成员补设定。
type vsOverlay struct {
	pet, spare           int
	petSk, spareSk       []int
	weapon, deco1, deco2 int
	elem                 [4]int
}

func vsApply(base vsTeamDef, name string, strength float64, ov []vsOverlay) vsTeamDef {
	t := base
	t.Name, t.Strength = name, strength
	t.Members = append([]vsMemberDef(nil), base.Members...)
	for i, o := range ov {
		m := &t.Members[i]
		if o.pet != 0 {
			m.Pet = o.pet
		}
		if o.spare != 0 {
			m.Spare = o.spare
		}
		if o.petSk != nil {
			m.PetSkills = o.petSk
		}
		if o.spareSk != nil {
			m.SpareSkills = o.spareSk
		}
		if o.weapon != 0 {
			m.Weapon = o.weapon
		}
		if o.deco1 != 0 {
			m.Deco1 = o.deco1
		}
		if o.deco2 != 0 {
			m.Deco2 = o.deco2
		}
		if o.elem != [4]int{} {
			m.Elem = o.elem
		}
	}
	t.Brain = vsBrainAll()
	return t
}

// vsFullTeams 是五套满配阵容（脑子全开；要别的脑子就改 Brain）。
func vsFullTeams() []vsTeamDef {
	poison, _ := vsPresetByName("毒雾游击队")
	axe, _ := vsPresetByName("重击战斧队")
	holy, _ := vsPresetByName("圣兽卫队")

	// 1 毒雾游击队·满配：异常流。主属性混合（地水 / 火风 / 风 …），彩虹与火炎精灵、光与守。
	t1 := vsApply(poison, "毒雾游击队·满配", 0.9, []vsOverlay{
		{pet: 307, petSk: []int{1, 2, 11, 150, 3}, spare: 309, spareSk: []int{1, 2, 40, 51, 120}, deco2: 1269},
		{pet: 308, petSk: []int{1, 2, 40, 51, 150}, spare: 1609, spareSk: []int{1, 2, 10, 61, 20}, deco2: 1273},
		{pet: 1581, petSk: []int{1, 2, 11, 51, 40, 3}, spare: 1599, spareSk: []int{1, 2, 40, 150}, deco1: 1468},
		{pet: 1585, petSk: []int{1, 2, 20, 150, 3}, spare: 1589, spareSk: []int{1, 2, 3, 10}, deco2: 2519},
		{pet: 1709, petSk: []int{1, 2, 150, 20, 3}, spare: 332, spareSk: []int{1, 2, 10, 3}},
	})
	// 2 重击战斧队·满配：物理爆发流。帖拉所伊朵带限定的 T 技能，火风系宠物，火炎精灵与镜。
	t2 := vsApply(axe, "重击战斧队·满配", 1.0, []vsOverlay{
		{pet: 353, petSk: []int{1, 2, 41, 52, 12, 152}, spare: 1599, spareSk: []int{1, 2, 11, 51}, deco1: 1269},
		{pet: 1645, petSk: []int{1, 2, 10, 50, 40, 3}, spare: 1589, spareSk: []int{1, 2, 11, 40}, deco1: 2520},
		{pet: 1660, petSk: []int{1, 2, 11, 51, 40}, spare: 330, spareSk: []int{1, 2, 10, 3}, deco1: 1273},
		{pet: 1605, petSk: []int{1, 2, 20, 150, 3}, spare: 1653, spareSk: []int{1, 2, 150, 3}, deco2: 2519},
		{pet: 1650, petSk: []int{1, 2, 20, 150, 10}, spare: 331, spareSk: []int{1, 2, 10, 3}},
	})
	// 3 圣兽卫队·满配：四圣兽与高阶宠，主属性各一，水的精灵与极光。
	t3 := vsApply(holy, "圣兽卫队·满配", 1.1, []vsOverlay{
		{pet: 1946, petSk: []int{1, 2, 542, 11, 40, 3}, spare: 1588, spareSk: []int{1, 2, 3, 10}, deco1: 1468},
		{pet: 1926, petSk: []int{1, 2, 541, 11, 50, 3}, spare: 1589, spareSk: []int{1, 2, 10, 40}, deco1: 2520},
		{pet: 1610, petSk: []int{1, 2, 11, 40, 51, 150, 3}, spare: 309, spareSk: []int{1, 2, 40, 51, 150}, deco2: 1272},
		{pet: 1845, petSk: []int{1, 2, 20, 150, 3, 10}, spare: 330, spareSk: []int{1, 2, 3, 10}, deco2: 2519},
		{pet: 2258, petSk: []int{1, 2, 20, 150, 3, 11, 51}, spare: 2474, spareSk: []int{1, 2, 150, 20, 3}, deco2: 18537},
	})
	// 4 碧水护卫队：全员水属性（人物水 10、宠物水系），水的精灵、光镜守齐全、极光；宠物走连击 / 破防 / 忠犬。
	t4 := vsTeamDef{Name: "碧水护卫队", Strength: 1.0, Members: []vsMemberDef{
		{Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 1599, PetSkills: []int{1, 2, 10, 3}, Spare: 1588, SpareSkills: []int{1, 2, 3, 10}, Deco2: 1272},
		{Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 11, 40}, Spare: 309, SpareSkills: []int{1, 2, 40, 51, 150}, Deco1: 1468},
		{Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 1589, PetSkills: []int{1, 2, 10, 51}, Spare: 1660, SpareSkills: []int{1, 2, 11, 40, 51}, Deco1: 2520},
		{Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 1609, PetSkills: []int{1, 2, 20, 150, 3}, Spare: 332, SpareSkills: []int{1, 2, 10, 3}, Deco2: 2519},
		{Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 1610, PetSkills: []int{1, 2, 20, 150, 10, 3, 51}, Spare: 1796, SpareSkills: []int{1, 2, 11, 40, 51, 150, 3}, Deco1: 2902, Deco2: 10343},
	}}
	t4.Brain = vsBrainAll()
	// 5 炎风突击队：全员火风属性，带落马术的宠物，彩虹 / 火炎精灵；宠物走背水 / 一击必杀 / 地球一周 / 落马。
	t5 := vsTeamDef{Name: "炎风突击队", Strength: 1.0, Members: []vsMemberDef{
		{Role: cloneRoleControl, Profile: "低敏控场·昏睡", Elem: [4]int{0, 0, 5, 5}, Pet: 1643, PetSkills: []int{1, 2, 210, 40, 51, 3}, Spare: 1599, SpareSkills: []int{1, 2, 10, 3}, Deco2: 1269},
		{Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 5, 5}, Pet: 1796, PetSkills: []int{1, 2, 11, 51, 40, 120, 150}, Spare: 1589, SpareSkills: []int{1, 2, 10, 40}, Deco1: 1273},
		{Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 5, 5}, Pet: 1660, PetSkills: []int{1, 2, 50, 11, 40}, Spare: 1653, SpareSkills: []int{1, 2, 11, 40}, Deco1: 2520},
		{Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 5, 5}, Pet: 1645, PetSkills: []int{1, 2, 150, 20, 3}, Spare: 1609, SpareSkills: []int{1, 2, 20, 150}, Deco2: 2519},
		{Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 5, 5}, Pet: 1797, PetSkills: []int{1, 2, 20, 150, 3, 10, 51}, Spare: 2474, SpareSkills: []int{1, 2, 20, 150, 3}, Deco1: 2902, Deco2: 10343},
	}}
	t5.Brain = vsBrainAll()
	return []vsTeamDef{t1, t2, t3, t4, t5}
}

// withBrain 是同一支队伍换一个脑子（装备、宠物、技能栏一模一样，只有出招的判断不同）。
func withBrain(t vsTeamDef, b vsBrain) vsTeamDef {
	t.Brain = b
	return t
}

// vsDropFlag 是全开的脑子关掉其中一项（i：0 宠物技能 1 主动换宠 2 守镜光 3 属性精灵 4 属性反转）。
func vsDropFlag(i int) vsBrain {
	b := vsBrainAll()
	switch i {
	case 0:
		b.PetSkill = false
	case 1:
		b.Swap = false
	case 2:
		b.Guard = false
	case 3:
		b.Element = false
	case 4:
		b.Reverse = false
	}
	return b
}

var vsFlagNames = []string{"宠物技能", "主动换宠", "守镜光", "属性精灵", "属性反转"}
