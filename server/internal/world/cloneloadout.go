package world

import (
	"sa/server/internal/data"
)

// 陪打档案（2026-11-30 用户定）：「当我选择boss战时，其他人应该带毒、睡等不同的精灵，而不是完全复刻我。其他人铠甲应该始终默认真灵力铠。」
// 「更细化陪打profile，比如高敏控场-毒雾 低敏控场-昏睡，或者高敏医生-守护 低敏医生-光，还有低敏攻击」。
//   - 分身完全不抄本体的装备（只有「照抄本人」/clone mirror on 一模一样）：每种档案有自己的加点和一整套装备。
//     铠所有档案统一真．灵力铠（1292：恩惠 Lv5 全体恢复 + 全属性魔抗 +20 + 魔法闪避；分身等级不够穿时照旧抄本体的铠）；
//     头盔所有档案统一 cloneHelmetItem；武器与饰品按档案，档案要的精灵就靠这几格带。
//   - 档案 = 定位 × 敏捷高低：同定位的第 1 个分身是高敏档案，第 2 个起是低敏档案；代码照 cloneProfiles 这张表办事（装备在 cloneLoadout，配点在 cloneAlign）。
//   - 精灵都走现有的「装备上的精灵」那条路出手（cloneai.go）。
//
// 头目战配置（/clone preset boss）下陪打一律 5 转、140 级、625 点（极品人满点）：不跟本体的等级、转数、总点数走；
// 刷怪配置（默认，/clone preset grind）回到等级、转数、总点数、装备都跟本体走，不用这张档案表的配点与装备（用户 2026-12-01 定）。
const (
	cloneMateLevel  = 140
	cloneMateTrans  = 5
	cloneMatePoints = 625
)

const cloneArmorItem = 1292

// cloneHelmetItem：所有档案统一的头盔：8078 合成兜 10 [地]（防 +14、敏 −4，净化精灵(石化) Lv1 只耗 3 气）。
// 选它的理由：道具表里等级最低（Lv0）、防御够用、不拖敏捷，且自带一个解石化的净化精灵（精灵王与守护会石化攻击）；
// 属性 [地] 与本体常见的地属性一致，不让分身被水 / 风系魔法额外克制。
const cloneHelmetItem = 8078

// cloneArmorDefault 为 false 时分身不换铠（只给模拟器做对照用，正式运行恒为 true）。
var cloneArmorDefault = true

type cloneLoadoutItem struct {
	slot, item int
}

// cloneProfile 是一种陪打档案：定位、敏捷高低、配点（体腕耐敏权重）、替换的装备（道具编号与带的精灵）、出手要点。
type cloneProfile struct {
	Name  string
	Role  string
	Fast  bool
	Alloc [4]int
	Items []cloneLoadoutItem
	Note  string
}

// cloneProfiles 里的道具都是道具表里真实存在的装备。核对过的真实效果：
//   - 异常精灵的成功率 = 成 + 等级差（最多 ±30）+ 运气 − 目标抗性 − 体力占比项（最多 80）；精灵王对毒 / 麻 / 眠 / 石 / 醉 / 乱抗性都是 50，小弟都是 0；
//     同一目标同时只能有一种异常（已有异常再放一律失败）；睡着的挨一下普通攻击就醒（毒扣血不会叫醒，但中毒的目标放不进睡眠）。
//   - 光 / 镜 / 守之精灵只挡「物理攻击」（battle.attackOnce），挡不了精灵王的攻击魔法（attackMagic 不看这三种），只对小弟与守护的普攻有用。
//   - 两种医生都有铠上的恩惠（全体恢复）；区别只在另带的东西与出手时机（cloneai.go：高敏抢先救人，低敏第一回合兜底、卡在群法之后拉血）。
var cloneProfiles = []cloneProfile{
	{Name: "高敏控场·毒雾", Role: cloneRoleControl, Fast: true, Alloc: [4]int{25, 15, 10, 50},
		Items: []cloneLoadoutItem{{data.SlotArm, 191}, {data.SlotDeco1, 2490}},
		Note:  "191 贝洛萨Lv5棍棒（毒雾的精灵 Lv5：毒 5 回合 成 25，敌方全体，14 气）；2490 山贼的羽饰（睡眠的精灵 Lv4）。开场全体上毒（王抗性 50 基本中不上，小弟约 45~55%）"},
	{Name: "低敏控场·昏睡", Role: cloneRoleControl, Fast: false, Alloc: [4]int{40, 10, 15, 35},
		Items: []cloneLoadoutItem{{data.SlotArm, 165}, {data.SlotDeco1, 2490}, {data.SlotDeco2, 2606}},
		Note:  "165 特洛西Lv4棍棒（睡眠的精灵 Lv4：眠 4 回合 成 30，不耗气）；2490 山贼的羽饰；2606 空想的竖琴（睡眠的精灵 Lv1）。对主将（其次危险的小弟）放昏睡，睡着的输出分身不打"},
	{Name: "高敏医生·守", Role: cloneRoleHealer, Fast: true, Alloc: [4]int{40, 12, 13, 35},
		Items: []cloneLoadoutItem{{data.SlotArm, 5072}, {data.SlotDeco1, 2159}, {data.SlotDeco2, 11704}},
		Note:  "2159 青藤护身符（复活守护精灵：复活 + 守，20 气）；11704 合成护身符（高等净化精灵 Lv2：全部异常，我方全体，21 气）；5072 合成爪 10 作武器。抢先复活（人、主号的宠物、其他宠物）、解控"},
	{Name: "低敏医生·光", Role: cloneRoleHealer, Fast: false, Alloc: [4]int{42, 12, 22, 24},
		Items: []cloneLoadoutItem{{data.SlotArm, 5072}, {data.SlotDeco1, 2902}, {data.SlotDeco2, 18537}},
		Note:  "2902 柯雅拉Lv4护身符（复活精灵 Lv4：回复 700，50 气）；18537 萨姆吉尔的首饰（复活光精灵）；第一回合先放一次全体恢复，卡在主将群法之后拉血"},
	{Name: "高敏攻击", Role: cloneRoleDPS, Fast: true, Alloc: [4]int{20, 32, 10, 38},
		Items: []cloneLoadoutItem{{data.SlotArm, 5072}},
		Note:  "5072 合成爪 10（攻 +29，石化的精灵 Lv5）；合击发起者"},
	{Name: "低敏攻击·重击", Role: cloneRoleDPS, Fast: false, Alloc: [4]int{15, 60, 10, 15},
		Items: []cloneLoadoutItem{{data.SlotArm, 14277}},
		Note:  "14277 合成斧头 20 [地]（攻 +136、防 −32、敏 −32）。高腕。低敏本身在伤害 / 会心公式里没有好处（敏捷越低会心率越低、闪避越差），「重击」只靠高腕和重武器"},
}

// cloneProfileFor：同定位的第 1 个分身是高敏档案，第 2 个起是低敏档案。
func cloneProfileFor(role string, ordinal int) *cloneProfile {
	for i := range cloneProfiles {
		if p := &cloneProfiles[i]; p.Role == role && p.Fast == (ordinal == 0) {
			return p
		}
	}
	return nil
}

// cloneLoadout 改分身 cl 的装备：不抄本体（「照抄本人」另走 cloneAlign 的 mirror 分支），整套按档案来：
// 铠一律真．灵力铠（等级不够穿时照旧抄本体的铠）、头盔一律 cloneHelmetItem、武器与饰品按档案。
func (w *World) cloneLoadout(cl *entity, inv *inventory) {
	level := cl.char.Level
	orig := *inv
	*inv = inventory{}
	put := func(slot, id int, fallbackOwner bool) {
		if def := w.game.Items[id]; def != nil && (level >= def.Level) && (id != cloneArmorItem || cloneArmorDefault) {
			inv[slot] = w.newItem(def)
		} else if fallbackOwner {
			inv[slot] = orig[slot]
		}
	}
	put(data.SlotBody, cloneArmorItem, true)
	put(data.SlotHead, cloneHelmetItem, false)
	owner := w.players[cl.cloneOwner]
	if p := cloneProfileFor(cl.cloneRole, cloneRoleOrdinal(owner, cl)); p != nil {
		for _, x := range p.Items {
			put(x.slot, x.item, false)
		}
	}
	// 玩家在复制建队里指定的武器、铠甲、饰品（用户 2026-12-02 定）：只能是玩家自己有的，不在了就留上面的默认；头盔不可选
	if cfg := w.cloneSlotCfgOf(owner, cl); cfg != nil {
		w.cloneApplyGear(owner, cl, inv, cfg)
	}
}
