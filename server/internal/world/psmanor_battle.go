package world

import (
	"fmt"
	"math"
	"strings"

	"sa/server/internal/battle"
)

// psmanor_battle.go：九大庄园 3 场渐进式 5v5 攻防、2 次机会结算，以及第 1 场先锋赛「派 5 名最强模拟族人代打并实时观战」。

const clanWatchMaxTurns = 60

var manorRoundNames = [manorRoundsPerMatch]string{"先锋战", "精锐战", "族长王牌战"}

type manorEval struct {
	Mode        string // "attack" | "defend" | "owned_safe" | "owned_idle" | "locked_attack" | "locked_rival" | "weekly_cap"
	CanFight    bool
	IsDefense   bool
	CanDelegate bool // 仅第 1 场先锋赛可选派 5 名最强模拟族人代打并观战
	Reason      string
	RivalClan   string
	Round       int // 0..2（当前要打第 Round+1 场）
	Fails       int // 0..1（已消耗机会）
}

func manorEvalStatus(st psManorState, manorID, curWeek int) manorEval {
	if manorID < 0 || manorID >= manorCount {
		return manorEval{Reason: "庄园编号无效"}
	}
	slot := st.Manors[manorID]
	if slot.Owned {
		if slot.SiegeWeek == curWeek {
			rival := slot.SiegeClan
			if rival == "" {
				rival = manorDefaultClan(manorID)
			}
			round, fails := 0, 0
			if slot.ProgKind == "defend" && slot.ProgWeek == curWeek {
				round, fails = slot.ProgRound, slot.ProgFails
				if slot.ProgClan != "" {
					rival = slot.ProgClan
				}
			}
			return manorEval{
				Mode:        "defend",
				CanFight:    true,
				IsDefense:   true,
				CanDelegate: round == 0,
				RivalClan:   rival,
				Round:       round,
				Fails:       fails,
			}
		}
		if curWeek < slot.SafeUntilWeek {
			return manorEval{
				Mode:   "owned_safe",
				Reason: "已占领，处于保护期内（当周与下整周免战）",
			}
		}
		return manorEval{
			Mode:   "owned_idle",
			Reason: "已占领，本周暂无敌对家族下战书",
		}
	}

	rival := slot.OwnerClan
	if rival == "" {
		rival = manorDefaultClan(manorID)
	}
	if curWeek < slot.SafeUntilWeek {
		return manorEval{
			Mode:      "locked_rival",
			RivalClan: rival,
			Reason:    fmt.Sprintf("由【%s】控制中（保护期至下下周一解锁）", rival),
		}
	}
	if curWeek < slot.AttackLockUntilWeek {
		return manorEval{
			Mode:      "locked_attack",
			RivalClan: rival,
			Reason:    "本周踢馆已失败，下周一 00:00 解锁",
		}
	}
	if slot.ProgKind == "attack" && slot.ProgWeek == curWeek {
		if slot.ProgClan != "" {
			rival = slot.ProgClan
		}
		return manorEval{
			Mode:        "attack",
			CanFight:    true,
			IsDefense:   false,
			CanDelegate: slot.ProgRound == 0,
			RivalClan:   rival,
			Round:       slot.ProgRound,
			Fails:       slot.ProgFails,
		}
	}
	alreadyCounted := st.AttacksWeek == curWeek && st.Attacked[manorID]
	if !alreadyCounted && st.attacksUsed(curWeek) >= manorWeeklyAttackCap {
		return manorEval{
			Mode:      "weekly_cap",
			RivalClan: rival,
			Reason:    fmt.Sprintf("本周踢馆次数已用完（%d/%d 座），下周一重置", manorWeeklyAttackCap, manorWeeklyAttackCap),
		}
	}
	return manorEval{
		Mode:        "attack",
		CanFight:    true,
		IsDefense:   false,
		CanDelegate: true,
		RivalClan:   rival,
		Round:       0,
		Fails:       0,
	}
}

// ---------------- 九大庄园 × 3 场 5v5 真人式阵容（全 ≤4.0 合法宠与装备） ----------------

func manorRoundBrain(round int) vsBrain {
	switch round {
	case 0:
		return vsBrain{PetSkill: true, Swap: true, Guard: true, Element: true, Detour: true}
	case 1:
		return vsBrain{PetSkill: true, Swap: true, Guard: true, Element: true, Reverse: true, Detour: true}
	default:
		return vsBrainAll()
	}
}

type manorRoundSpec struct {
	petGrade int
	gearTier int
	refine   int
}

// manorTuning 为九大庄园 × 三轮的独立装备/宠评级/精炼配档（严格遵守 4.0 合法装备与精炼 0..7，严守 1 转 140 宠普通/上等/极品分档）。
var manorTuning = [manorCount][manorRoundsPerMatch]manorRoundSpec{
	// 0 萨姆吉尔庄园
	{{vsGradeUpper, vsGearMax, 6}, {vsGradeUpper, vsGearMax, 4}, {vsGradeTop, vsGearElite, 7}},
	// 1 玛丽娜丝庄园
	{{vsGradeNormal, vsGearElite, 6}, {vsGradeUpper, vsGearElite, 4}, {vsGradeNormal, vsGearElite, 3}},
	// 2 加加庄园
	{{vsGradeTop, vsGearMax, 7}, {vsGradeUpper, vsGearMax, 6}, {vsGradeTop, vsGearMax, 7}},
	// 3 卡鲁它那庄园
	{{vsGradeTop, vsGearMax, 6}, {vsGradeUpper, vsGearElite, 5}, {vsGradeUpper, vsGearElite, 3}},
	// 4 塔耳塔庄园
	{{vsGradeTop, vsGearMax, 7}, {vsGradeTop, vsGearMax, 6}, {vsGradeTop, vsGearMax, 4}},
	// 5 尼克斯庄园
	{{vsGradeNormal, vsGearElite, 6}, {vsGradeUpper, vsGearElite, 3}, {vsGradeTop, vsGearElite, 3}},
	// 6 弗烈顿庄园
	{{vsGradeTop, vsGearElite, 7}, {vsGradeTop, vsGearElite, 7}, {vsGradeTop, vsGearElite, 6}},
	// 7 亚伊欧庄园
	{{vsGradeUpper, vsGearElite, 5}, {vsGradeNormal, vsGearAdv, 2}, {vsGradeUpper, vsGearElite, 2}},
	// 8 伊甸园庄园
	{{vsGradeUpper, vsGearElite, 6}, {vsGradeUpper, vsGearMax, 4}, {vsGradeTop, vsGearMax, 6}},
}

// manorVsTeam 按庄园下标（0..8）与场次（0 先锋 / 1 精锐 / 2 族长王牌）现场生成 5v5 阵容。
// 每座庄园的三轮分别对应不同波次（不同人物名号、职业编组、出战宠/备用宠/骑宠与精灵战术），
// 全部宠物、技能、装备均严格遵守 Era40 上限（由 TestManorAll27TeamsValid 逐一通过 validateVsTeam 守护）。
func manorVsTeam(manorID, round int, clanName string) vsTeamDef {
	if manorID < 0 || manorID >= manorCount {
		manorID = 0
	}
	if round < 0 || round >= manorRoundsPerMatch {
		round = 0
	}
	def := classicManors[manorID]
	if clanName == "" {
		clanName = manorDefaultClan(manorID)
	}
	strength := def.Strengths[round]
	brain := manorRoundBrain(round)
	spec := manorTuning[manorID][round]

	var members []vsMemberDef
	switch manorID {
	case 0: // 萨姆吉尔庄园：火系合击阵
		switch round {
		case 0: // 先锋战：红虎/红暴火系双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·赤影", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 10, 0}, Pet: 309, PetSkills: []int{1, 2, 11, 40}, Spare: 57, Ride: 309, Deco2: 1273},
				{Name: "先锋·烈牙", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 10, 0}, Pet: 352, PetSkills: []int{1, 2, 11, 40}, Spare: 309, Ride: 352},
				{Name: "先锋·炎爪", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 57, Ride: 352},
				{Name: "先锋·红盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 8, 2}, Pet: 330, PetSkills: []int{1, 2, 20, 150}, Spare: 352, Ride: 330},
				{Name: "先锋·炙医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 8, 2}, Pet: 352, PetSkills: []int{1, 2, 20, 150}, Spare: 330, Ride: 352, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：红暴 + 火年兽 + 机暴精锐双奶
			members = []vsMemberDef{
				{Name: "精锐·赤雾", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 352, Ride: 352, Deco2: 1273},
				{Name: "精锐·暴龙骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 10, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1796, Ride: 352},
				{Name: "精锐·炎斧", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 1926, PetSkills: []int{1, 2, 11, 50, 40}, Spare: 352, Ride: 352},
				{Name: "精锐·红盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 8, 2}, Pet: 352, PetSkills: []int{1, 2, 20, 150}, Spare: 330, Ride: 352},
				{Name: "精锐·炎光", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 8, 2}, Pet: 1796, PetSkills: []int{1, 2, 20, 150}, Spare: 352, Ride: 352, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：双机暴 + 火年兽 + 鲁比爆发王牌阵
			members = []vsMemberDef{
				{Name: "族长·赤焰霸主", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1796, Ride: 353, Deco1: 1269},
				{Name: "副族长·火魂", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 353, Ride: 352, Deco2: 1273},
				{Name: "长老·烈阳", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 10, 0}, Pet: 1926, PetSkills: []int{1, 2, 11, 50, 40}, Spare: 1796, Ride: 352},
				{Name: "亲卫·炎护", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 10, 0}, Pet: 353, PetSkills: []int{1, 2, 20, 150, 41}, Spare: 1796, Ride: 352},
				{Name: "圣医·炙心", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 20, 150}, Spare: 1926, Ride: 352, Deco1: 2902, Deco2: 10343},
			}
		}

	case 1: // 玛丽娜丝庄园：毒雾控场阵
		switch round {
		case 0: // 先锋战：蓝暴 + 水雷 + 水年兽双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·海雾", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 351, PetSkills: []int{1, 2, 11, 40}, Spare: 331, Ride: 351, Deco2: 1272},
				{Name: "先锋·碧牙", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 55, Ride: 351},
				{Name: "先锋·浪刃", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 11, 40}, Spare: 351, Ride: 351},
				{Name: "先锋·潮护", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 333, PetSkills: []int{1, 2, 20, 150}, Spare: 331, Ride: 351},
				{Name: "先锋·渔医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 351, PetSkills: []int{1, 2, 20, 150}, Spare: 333, Ride: 351, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：蓝暴 + 水年兽 + 机暴精锐双奶（1控2攻2奶）
			members = []vsMemberDef{
				{Name: "精锐·毒潮", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 351, Ride: 351, Deco2: 1272},
				{Name: "精锐·蓝暴骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1795, Ride: 351},
				{Name: "精锐·怒浪", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 40, 51}, Spare: 351, Ride: 351},
				{Name: "精锐·碧盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 20, 150}, Spare: 351, Ride: 351},
				{Name: "精锐·水镜", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 351, PetSkills: []int{1, 2, 20, 150}, Spare: 1653, Ride: 351, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：白虎 + 水年兽 + 机暴 + 辛普洛斯沧澜王牌
			members = []vsMemberDef{
				{Name: "族长·沧澜领主", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 1610, PetSkills: []int{1, 2, 11, 40, 51, 150}, Spare: 1795, Ride: 1610, Deco2: 1272},
				{Name: "副族长·迷雾", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1653, Ride: 351, Deco1: 1269},
				{Name: "长老·怒涛", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1795, Ride: 351},
				{Name: "亲卫·冰障", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 20, 150}, Spare: 351, Ride: 351},
				{Name: "圣医·海灵", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 20, 150}, Spare: 1795, Ride: 351, Deco1: 2902, Deco2: 10343},
			}
		}

	case 2: // 加加庄园：铁桶消耗阵
		switch round {
		case 0: // 先锋战：绿人龙/嘎吱拉/地年兽铁壁双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·岩毒", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{10, 0, 0, 0}, Pet: 1629, PetSkills: []int{1, 2, 11, 40}, Spare: 54, Ride: 307, Deco2: 1271},
				{Name: "先锋·翠牙", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 54, Ride: 353},
				{Name: "先锋·厚甲", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1629, Ride: 353},
				{Name: "先锋·龟守", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 39, Ride: 330},
				{Name: "先锋·岩医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 353, Ride: 353, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：地年兽 + 嘎吱拉 + 机暴双奶精锐
			members = []vsMemberDef{
				{Name: "精锐·石壁", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1629, Ride: 353, Deco2: 1271},
				{Name: "精锐·绿龙骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1794, Ride: 353},
				{Name: "精锐·重锤", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1629, Ride: 353},
				{Name: "精锐·龟守", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 39, Ride: 330},
				{Name: "精锐·岩光", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 1629, Ride: 330, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：双机暴 + 地年兽 + 玄武铁壁王牌
			members = []vsMemberDef{
				{Name: "族长·磐石统帅", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1794, Ride: 353, Deco1: 1269},
				{Name: "副族长·地缚", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1629, Ride: 353, Deco2: 1271},
				{Name: "长老·森霸", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 353, Ride: 307},
				{Name: "亲卫·铁壁", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{10, 0, 0, 0}, Pet: 2474, PetSkills: []int{1, 2, 20, 150}, Spare: 353, Ride: 330},
				{Name: "圣医·翠壁", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 2474, Ride: 353, Deco1: 2902, Deco2: 10343},
			}
		}

	case 3: // 卡鲁它那庄园：敏攻突击阵
		switch round {
		case 0: // 先锋战：金虎 + 朵拉比斯 + 风年兽双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·疾影", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 0, 10}, Pet: 341, PetSkills: []int{1, 2, 11, 40}, Spare: 310, Ride: 341, Deco2: 1274},
				{Name: "先锋·金爪", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 310, Ride: 341},
				{Name: "先锋·风刃", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 10, 40}, Spare: 481, Ride: 310},
				{Name: "先锋·雷医", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{2, 0, 0, 8}, Pet: 332, PetSkills: []int{1, 2, 20, 150}, Spare: 341, Ride: 332},
				{Name: "先锋·风医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{2, 0, 0, 8}, Pet: 310, PetSkills: []int{1, 2, 20, 150}, Spare: 332, Ride: 341, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：风年兽 + 斑尼迪克 + 金飞精锐双奶
			members = []vsMemberDef{
				{Name: "精锐·疾毒", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 0, 10}, Pet: 341, PetSkills: []int{1, 2, 11, 40}, Spare: 1797, Ride: 341, Deco2: 1274},
				{Name: "精锐·金虎骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 10, 50, 40}, Spare: 1797, Ride: 341},
				{Name: "精锐·黄龙骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 341, Ride: 341},
				{Name: "精锐·风守", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{2, 0, 0, 8}, Pet: 332, PetSkills: []int{1, 2, 20, 150}, Spare: 1645, Ride: 332},
				{Name: "精锐·疾光", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{2, 0, 0, 8}, Pet: 1797, PetSkills: []int{1, 2, 20, 150}, Spare: 332, Ride: 341, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：朵拉比斯 + 风年兽 + 斑尼迪克极速王牌（原测 40.0% 正中红心）
			members = []vsMemberDef{
				{Name: "族长·金风猎手", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 341, Ride: 341, Deco1: 1269},
				{Name: "副族长·飓风", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{2, 0, 0, 8}, Pet: 341, PetSkills: []int{1, 2, 11, 40}, Spare: 1797, Ride: 341, Deco2: 1274},
				{Name: "长老·银狼", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 10, 50, 40}, Spare: 310, Ride: 310},
				{Name: "亲卫·翼盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{2, 0, 0, 8}, Pet: 1797, PetSkills: []int{1, 2, 20, 150}, Spare: 332, Ride: 332},
				{Name: "圣医·晴岚", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{2, 0, 0, 8}, Pet: 332, PetSkills: []int{1, 2, 20, 150}, Spare: 1645, Ride: 341, Deco1: 2902, Deco2: 10343},
			}
		}

	case 4: // 塔耳塔庄园：大地石化阵
		switch round {
		case 0: // 先锋战：嘎吱拉 + 地年兽 + 机暴双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·地裂", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{10, 0, 0, 0}, Pet: 1629, PetSkills: []int{1, 2, 11, 40}, Spare: 50, Ride: 307, Deco2: 1271},
				{Name: "先锋·岩牙", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1629, Ride: 353},
				{Name: "先锋·崩岩", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1794, Ride: 353},
				{Name: "先锋·岩守", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 50, Ride: 330},
				{Name: "先锋·岩医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 353, Ride: 353, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：双机暴 + 地年兽 + 嘎吱拉精锐双奶
			members = []vsMemberDef{
				{Name: "精锐·石化", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1629, Ride: 353, Deco2: 1271},
				{Name: "精锐·地年骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1794, Ride: 353},
				{Name: "精锐·巨颚", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1629, Ride: 353, Deco1: 1269},
				{Name: "精锐·地盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 39, Ride: 330},
				{Name: "精锐·厚土", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 20, 150}, Spare: 1629, Ride: 330, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：地年兽 + 玄武 + 机暴大地堡垒
			members = []vsMemberDef{
				{Name: "族长·黑岩圣皇", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1794, Ride: 353, Deco1: 1269},
				{Name: "副族长·地灵", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1629, Ride: 353, Deco2: 1271},
				{Name: "长老·裂谷", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 50, Ride: 307},
				{Name: "亲卫·玄盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{10, 0, 0, 0}, Pet: 2474, PetSkills: []int{1, 2, 20, 150}, Spare: 1794, Ride: 330},
				{Name: "圣医·大地母", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{10, 0, 0, 0}, Pet: 1629, PetSkills: []int{1, 2, 20, 150}, Spare: 2474, Ride: 330, Deco1: 2902, Deco2: 10343},
			}
		}

	case 5: // 尼克斯庄园：碧水护卫阵
		switch round {
		case 0: // 先锋战：蓝暴 + 辛普洛斯 + 水年兽双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·深流", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 351, PetSkills: []int{1, 2, 11, 40}, Spare: 331, Ride: 351, Deco2: 1272},
				{Name: "先锋·碧鳍", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 11, 40}, Spare: 351, Ride: 351},
				{Name: "先锋·冷浪", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 40, 51}, Spare: 1653, Ride: 351},
				{Name: "先锋·潮盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 333, PetSkills: []int{1, 2, 20, 150}, Spare: 331, Ride: 333},
				{Name: "先锋·潮医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 351, PetSkills: []int{1, 2, 20, 150}, Spare: 333, Ride: 351, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：辛普洛斯 + 水年兽精锐双奶
			members = []vsMemberDef{
				{Name: "精锐·极光", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 11, 40}, Spare: 351, Ride: 351, Deco2: 1272},
				{Name: "精锐·水年骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1653, Ride: 351},
				{Name: "精锐·海啸", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 351, PetSkills: []int{1, 2, 40, 51}, Spare: 1795, Ride: 351, Deco1: 1269},
				{Name: "精锐·水镜", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 20, 150}, Spare: 333, Ride: 333},
				{Name: "精锐·深蓝", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 20, 150}, Spare: 351, Ride: 351, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：白虎 + 水年兽 + 机暴极光护卫（调轻副将坐骑避免过硬）
			members = []vsMemberDef{
				{Name: "族长·潮汐帝君", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 10, 0, 0}, Pet: 1610, PetSkills: []int{1, 2, 11, 40, 51, 150}, Spare: 1795, Ride: 1610, Deco2: 1272},
				{Name: "副族长·雪虎", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1653, Ride: 351, Deco1: 1269},
				{Name: "长老·海暴", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 10, 0, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1795, Ride: 351},
				{Name: "亲卫·碧鳞", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 20, 150}, Spare: 351, Ride: 333},
				{Name: "圣医·澄海", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 10, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 20, 150}, Spare: 351, Ride: 331, Deco1: 2902, Deco2: 10343},
			}
		}

	case 6: // 弗烈顿庄园：炎火战斧阵
		switch round {
		case 0: // 先锋战：红暴 + 鲁比 + 火年兽双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·炽焰", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 10, 0}, Pet: 352, PetSkills: []int{1, 2, 11, 40}, Spare: 309, Ride: 352, Deco2: 1273},
				{Name: "先锋·火狼", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 10, 0}, Pet: 1926, PetSkills: []int{1, 2, 11, 40}, Spare: 352, Ride: 352},
				{Name: "先锋·熔岩", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 40, 51}, Spare: 1926, Ride: 352},
				{Name: "先锋·炎盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 20, 150}, Spare: 352, Ride: 352},
				{Name: "先锋·炎医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 20, 150}, Spare: 352, Ride: 352, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：鲁比 + 火年兽重击双奶
			members = []vsMemberDef{
				{Name: "精锐·火狐", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 10, 0}, Pet: 352, PetSkills: []int{1, 2, 11, 40}, Spare: 1796, Ride: 352, Deco2: 1273},
				{Name: "精锐·鲁比骑", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 1926, PetSkills: []int{1, 2, 11, 50, 40}, Spare: 352, Ride: 352, Deco1: 1269},
				{Name: "精锐·火年斧", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 1926, Ride: 352},
				{Name: "精锐·赤盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 10, 0}, Pet: 352, PetSkills: []int{1, 2, 20, 150}, Spare: 330, Ride: 352},
				{Name: "精锐·焰光", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 20, 150}, Spare: 352, Ride: 352, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：朱雀 + 机暴 + 火年兽 + 鲁比爆裂阵
			members = []vsMemberDef{
				{Name: "族长·烈阳战神", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1796, Ride: 353, Deco1: 1269},
				{Name: "副族长·焚天", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 1926, Ride: 352, Deco2: 1273},
				{Name: "长老·血斧", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{0, 0, 10, 0}, Pet: 1926, PetSkills: []int{1, 2, 11, 50, 40}, Spare: 353, Ride: 352},
				{Name: "亲卫·赤羽", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 10, 0}, Pet: 2258, PetSkills: []int{1, 2, 20, 150, 11}, Spare: 1796, Ride: 352},
				{Name: "圣医·火莲", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 20, 150}, Spare: 2258, Ride: 352, Deco1: 2902, Deco2: 10343},
			}
		}

	case 7: // 亚伊欧庄园：疾风狂袭阵
		switch round {
		case 0: // 先锋战：金飞 + 斑尼迪克 + 风年兽双奶先锋
			members = []vsMemberDef{
				{Name: "先锋·飞羽", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 0, 10}, Pet: 341, PetSkills: []int{1, 2, 11, 40}, Spare: 310, Ride: 341, Deco2: 1274},
				{Name: "先锋·风狼", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 10, 40}, Spare: 341, Ride: 341},
				{Name: "先锋·掠影", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 40}, Spare: 1645, Ride: 310},
				{Name: "先锋·岚盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 0, 10}, Pet: 332, PetSkills: []int{1, 2, 20, 150}, Spare: 341, Ride: 332},
				{Name: "先锋·岚医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 0, 10}, Pet: 341, PetSkills: []int{1, 2, 20, 150}, Spare: 332, Ride: 341, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：斑尼迪克 + 风年兽 + 朵拉比斯精锐双奶
			members = []vsMemberDef{
				{Name: "精锐·苍穹", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 0, 10}, Pet: 341, PetSkills: []int{1, 2, 11, 40}, Spare: 1797, Ride: 341, Deco2: 1274},
				{Name: "精锐·疾狼", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 10, 50, 40}, Spare: 1797, Ride: 341, Deco1: 1269},
				{Name: "精锐·风年骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 341, Ride: 341},
				{Name: "精锐·风盾", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 20, 150}, Spare: 332, Ride: 332},
				{Name: "精锐·彩虹", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 20, 150}, Spare: 1645, Ride: 341, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：青龙 + 机豹 + 风年兽极速王牌
			members = []vsMemberDef{
				{Name: "族长·追风尊者", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1946, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1797, Ride: 341, Deco1: 1269},
				{Name: "副族长·裂风", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 51, 40}, Spare: 1645, Ride: 341, Deco2: 1274},
				{Name: "长老·影豹", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 0, 10}, Pet: 1645, PetSkills: []int{1, 2, 10, 50, 40}, Spare: 1946, Ride: 310},
				{Name: "亲卫·青鳞", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 0, 0, 10}, Pet: 1845, PetSkills: []int{1, 2, 20, 150, 10}, Spare: 1797, Ride: 332},
				{Name: "圣医·云翼", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 20, 150}, Spare: 341, Ride: 332, Deco1: 2902, Deco2: 10343},
			}
		}

	default: // 8 伊甸园庄园：四圣兽冠军阵
		switch round {
		case 0: // 先锋战：四系年兽双奶近卫队
			members = []vsMemberDef{
				{Name: "先锋·风年卫", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 0, 10}, Pet: 1797, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 341, Ride: 341, Deco2: 1274},
				{Name: "先锋·火年卫", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 10, 0}, Pet: 1796, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 352, Ride: 352},
				{Name: "先锋·地年卫", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{10, 0, 0, 0}, Pet: 1794, PetSkills: []int{1, 2, 40, 51}, Spare: 1629, Ride: 307},
				{Name: "先锋·水年卫", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 10, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 20, 150}, Spare: 351, Ride: 351},
				{Name: "先锋·圣城医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{5, 5, 0, 0}, Pet: 1653, PetSkills: []int{1, 2, 20, 150}, Spare: 1794, Ride: 333, Deco1: 2902, Deco2: 1269},
			}
		case 1: // 精锐战：机暴 + 机豹 + 鲁比 + 斑尼迪克机械精锐阵
			members = []vsMemberDef{
				{Name: "精锐·机豹使", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 0, 5, 5}, Pet: 1946, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1645, Ride: 1610, Deco2: 1269},
				{Name: "精锐·钢牙", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 5, 5}, Pet: 1645, PetSkills: []int{1, 2, 10, 50, 40}, Spare: 1946, Ride: 341},
				{Name: "精锐·机暴王", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{5, 0, 5, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1926, Ride: 353, Deco1: 1273},
				{Name: "精锐·红莲使", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 5, 5, 0}, Pet: 1926, PetSkills: []int{1, 2, 20, 150}, Spare: 1795, Ride: 352},
				{Name: "精锐·圣盾医", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{5, 5, 0, 0}, Pet: 1795, PetSkills: []int{1, 2, 20, 150}, Spare: 353, Ride: 351, Deco1: 2902, Deco2: 10343},
			}
		default: // 族长王牌战：四圣兽（白虎/青龙/朱雀/玄武）+ 机暴/机豹冠军全智能阵
			members = []vsMemberDef{
				{Name: "族长·圣兽霸皇", Role: cloneRoleControl, Profile: "高敏控场·毒雾", Elem: [4]int{0, 5, 0, 5}, Pet: 1610, PetSkills: []int{1, 2, 11, 40, 51, 150}, Spare: 353, Ride: 1610, Deco2: 1269},
				{Name: "副族长·白虎骑", Role: cloneRoleDPS, Profile: "高敏攻击", Elem: [4]int{0, 0, 5, 5}, Pet: 1946, PetSkills: []int{1, 2, 11, 40, 51}, Spare: 1645, Ride: 1610},
				{Name: "长老·铁血暴", Role: cloneRoleDPS, Profile: "低敏攻击·重击", Elem: [4]int{5, 0, 5, 0}, Pet: 353, PetSkills: []int{1, 2, 41, 52, 12}, Spare: 1926, Ride: 353, Deco1: 1273},
				{Name: "亲卫·青龙使", Role: cloneRoleHealer, Profile: "高敏医生·守", Elem: [4]int{0, 5, 0, 5}, Pet: 1845, PetSkills: []int{1, 2, 20, 150, 10}, Spare: 2474, Ride: 351},
				{Name: "圣医·朱雀使", Role: cloneRoleHealer, Profile: "低敏医生·光", Elem: [4]int{5, 5, 0, 0}, Pet: 2258, PetSkills: []int{1, 2, 20, 150, 11}, Spare: 2474, Ride: 352, Deco1: 2902, Deco2: 10343},
			}
		}
	}

	return vsTeamDef{
		Name:      fmt.Sprintf("%s·%s(%s)", clanName, def.ShortName, manorRoundNames[round]),
		Strength:  strength,
		CanEscape: false,
		Brain:     brain,
		PetTrans:  1,
		PetGrade:  spec.petGrade,
		GearTier:  spec.gearTier,
		Refine:    spec.refine,
		Members:   members,
	}
}

// prepareManorBattle 统一执行庄园开战前校验（亲自出战与族人代打观战共用）。
func (w *World) prepareManorBattle(e *entity, manorID int, delegate bool) (psManorState, manorEval, int, bool) {
	if e == nil || e.isClone {
		return psManorState{}, manorEval{}, 0, false
	}
	if e.fight != nil || e.watch != nil {
		w.sysMsg(e, "已在战斗或观战中！", colorRed)
		return psManorState{}, manorEval{}, 0, false
	}
	if e.isFollower() {
		msg := "请由队长发起庄园家族战。"
		if delegate {
			msg = "请由队长操作家族出战。"
		}
		w.sysMsg(e, msg, colorRed)
		return psManorState{}, manorEval{}, 0, false
	}
	curWeek := manorWeekID(w.now())
	st := w.syncManorWeek(e, false)
	ev := manorEvalStatus(st, manorID, curWeek)
	if !ev.CanFight {
		w.sysMsg(e, "【九大庄园】"+ev.Reason, colorRed)
		return st, ev, curWeek, false
	}
	if delegate && !ev.CanDelegate {
		w.sysMsg(e, "【九大庄园】仅第 1 场先锋战可派模拟族人代打，第 2、3 场需族长亲自挂帅出战！", colorRed)
		return st, ev, curWeek, false
	}
	return st, ev, curWeek, true
}

// lockManorRoundProgress 开战前锁定本周进度与踢馆名额（中途断线 abort 不消耗机会，但同一庄园不重复计名额）。
func (w *World) lockManorRoundProgress(e *entity, st *psManorState, manorID, curWeek int, ev manorEval) {
	slot := &st.Manors[manorID]
	if !ev.IsDefense {
		st.AttacksWeek = curWeek
		st.Attacked[manorID] = true
		slot.ProgKind = "attack"
	} else {
		slot.ProgKind = "defend"
	}
	slot.ProgWeek = curWeek
	slot.ProgRound = ev.Round
	slot.ProgFails = ev.Fails
	slot.ProgClan = ev.RivalClan
	w.saveManorState(e, *st)
}

// ---------------- 亲自带队出战（5v5） ----------------

func (w *World) startManorPersonalBattle(e *entity, manorID int) bool {
	st, ev, curWeek, ok := w.prepareManorBattle(e, manorID, false)
	if !ok {
		return false
	}

	team := manorVsTeam(manorID, ev.Round, ev.RivalClan)
	w.lockManorRoundProgress(e, &st, manorID, curWeek, ev)

	isDefense := ev.IsDefense
	round := ev.Round
	rivalClan := ev.RivalClan
	mDef := classicManors[manorID]
	actLabel := "庄园踢馆"
	if isDefense {
		actLabel = "庄园守关"
	}

	ok = w.startBattleVsTeam(e, team, func(result string, _ []*entity) {
		if w.players[e.id] != e {
			return
		}
		if result == "abort" {
			w.sysMsg(e, fmt.Sprintf("【%s】%s 第 %d/3 场意外中断，本次不消耗机会，可重新开战。", actLabel, mDef.Name, round+1), colorYellow)
			return
		}
		w.settleManorRound(e, manorID, isDefense, result == "win", nil)
	})
	if !ok {
		w.sysMsg(e, "【九大庄园】开战失败，请检查队伍状态后再试。", colorRed)
		return false
	}
	w.sysMsg(e, fmt.Sprintf("【%s｜第 %d/3 场·%s】迎战【%s】%s（强度 %.2f，本轮剩余机会 %d/%d）！",
		actLabel, round+1, manorRoundNames[round], rivalClan, mDef.StyleName, team.Strength, manorChancesPerMatch-ev.Fails, manorChancesPerMatch), colorYellow)
	return true
}

// ---------------- 第 1 场先锋赛：派 5 名最强模拟族人代打并实时观战 ----------------

func (w *World) buildClanWatchTeam(owner *entity) (vsTeamDef, []int64, []string) {
	picks := w.pickClanReinforcements(owner, vsMaxMembers)
	var ids []int64
	var names []string
	lvSum := 0
	for _, sm := range picks {
		ids = append(ids, sm.ID)
		names = append(names, fmt.Sprintf("%s(Lv%d)", sm.Name, sm.Level))
		lvSum += sm.Level
	}
	avgLv := max(60, owner.char.Level)
	if len(picks) > 0 {
		avgLv = lvSum / len(picks)
	}
	strength := 0.65 + float64(avgLv)/float64(MaxLevel)*0.33
	strength = math.Round(max(0.65, min(0.98, strength))*100) / 100

	members := make([]vsMemberDef, 0, vsMaxMembers)
	for i, sm := range picks {
		petID := sm.PetID
		if w.vsCheckPet(petID) != nil {
			petID, _ = simClanPetForEra(Era40, i)
		}
		spareID, _ := simClanPetForEra(Era40, i+3)
		if w.vsCheckPet(spareID) != nil {
			spareID = -1
		}
		role := sm.Role
		if role != cloneRoleDPS && role != cloneRoleHealer && role != cloneRoleControl {
			role = vsDefaultRoles[i%vsMaxMembers]
		}
		members = append(members, vsMemberDef{
			Name:  sm.Name,
			Role:  role,
			Pet:   petID,
			Spare: spareID,
		})
	}
	// 无人数门槛：若当前模拟族人不足 5 人，自动由家族义勇军补齐 5 人阵
	for len(members) < vsMaxMembers {
		i := len(members)
		petID, _ := simClanPetForEra(Era40, i+1)
		members = append(members, vsMemberDef{
			Name:  fmt.Sprintf("家族义勇%d号", i+1),
			Role:  vsDefaultRoles[i],
			Pet:   petID,
			Spare: -1,
		})
	}
	petTrans, petGrade, gearTier := 0, vsGradeNormal, vsGearEra25
	if avgLv >= 135 {
		petTrans, petGrade, gearTier = 1, vsGradeUpper, vsGearElite
	} else if avgLv >= 115 {
		petTrans, petGrade, gearTier = 1, vsGradeNormal, vsGearAdv
	}
	return vsTeamDef{
		Name:      "家族先锋战队",
		Strength:  strength,
		CanEscape: false,
		Brain:     vsBrain{PetSkill: true, Swap: true, Guard: true, Detour: true},
		PetTrans:  petTrans,
		PetGrade:  petGrade,
		GearTier:  gearTier,
		Members:   members,
	}, ids, names
}

// startManorClanWatchBattle 派出 5 名最强模拟族人代打第 1 场先锋赛（5v5），并让玩家立即进入实时观战。
// 点击「离开观战」会立刻快进结算剩余回合，绝不卡死。
func (w *World) startManorClanWatchBattle(e *entity, manorID int) bool {
	st, ev, curWeek, ok := w.prepareManorBattle(e, manorID, true)
	if !ok {
		return false
	}

	clanTeam, clanIDs, clanNames := w.buildClanWatchTeam(e)
	foeTeam := manorVsTeam(manorID, 0, ev.RivalClan)
	if err := w.validateVsTeam(&clanTeam); err != nil {
		w.log.Error("模拟族人先锋队校验失败", "err", err)
		w.sysMsg(e, "【九大庄园】族人先锋队编组失败，请尝试亲自出战。", colorRed)
		return false
	}
	if err := w.validateVsTeam(&foeTeam); err != nil {
		w.log.Error("庄园先锋守军校验失败", "err", err)
		w.sysMsg(e, "【九大庄园】守军编组失败。", colorRed)
		return false
	}

	side0, err := w.buildVsTeam(e, &clanTeam)
	if err != nil {
		w.log.Error("构建模拟族人先锋队失败", "err", err)
		return false
	}
	side1, err := w.buildVsTeam(e, &foeTeam)
	if err != nil {
		w.log.Error("构建庄园先锋守军失败", "err", err)
		return false
	}

	w.lockManorRoundProgress(e, &st, manorID, curWeek, ev)

	isDefense := ev.IsDefense
	mDef := classicManors[manorID]
	rivalClan := ev.RivalClan

	bt := battle.New(w.rnd)
	w.battleSeq++
	room := &battleRoom{
		b:         bt,
		started:   w.now(),
		no:        w.battleSeq,
		vsTeam:    true,
		vsBoth:    true,
		clanWatch: true,
		noEscape:  true,
		onEnd: func(result string, _ []*entity) {
			if w.players[e.id] != e {
				return
			}
			if result == "abort" {
				w.sysMsg(e, fmt.Sprintf("【族人先锋战】%s 先锋战中断，未消耗机会。", mDef.Name), colorYellow)
				return
			}
			w.settleManorRound(e, manorID, isDefense, result == "win", clanIDs)
		},
	}
	room.vsBrain = [2]vsBrain{clanTeam.Brain, foeTeam.Brain}
	for i, f := range side0 {
		w.joinRoom(room, f, i)
	}
	for i, f := range side1 {
		w.joinRoom(room, f, battle.SideOffset+i)
	}
	bt.CanCapture = func(*battle.Fighter, *battle.Fighter) bool { return false }
	bt.NoAbduct = true
	bt.GoldFull = func(*battle.Fighter) bool { return true }
	bt.AttMagics, bt.Magics = w.game.Battle.AttMagics, w.game.Battle.Magics
	room.field = w.battleField(e)

	// 让玩家进入实时观战画面
	w.startWatch(e, room)
	namesText := "家族义勇军"
	if len(clanNames) > 0 {
		namesText = strings.Join(clanNames, "、")
	}
	w.sysMsg(e, fmt.Sprintf("【族人代打·先锋战观战】已派出 %s 迎战【%s】%s（点右下角「离开观战」可立即快进结算）！",
		namesText, rivalClan, mDef.Name), colorYellow)

	// 触发第 1 回合 AI 指令与平滑自动推进
	w.submitCloneCommands(room, 0)
	return true
}

// fastForwardClanWatch 观战玩家主动离开观战时，立刻同步快进结算剩余回合，返回准确胜负。
func (w *World) fastForwardClanWatch(room *battleRoom) {
	if room == nil || room.ended {
		return
	}
	if room.timer != nil {
		room.timer.Stop()
	}
	room.fastForwarding = true
	defer func() { room.fastForwarding = false }()

	for !room.ended && len(room.members) > 0 && room.turn < clanWatchMaxTurns {
		w.resolveTurn(room)
	}
	if !room.ended {
		w.finishClanWatchRoom(room)
	}
}

// finishClanWatchRoom 达到 60 回合上限仍未分胜负时，按存活人物数 → 存活总血量比例裁定胜负（同分判守方胜）。
func (w *World) finishClanWatchRoom(room *battleRoom) {
	if room == nil || room.ended {
		return
	}
	b := room.b
	var aliveHumans [2]int
	var hpRatioSum [2]float64
	for i := 0; i < battle.Slots; i++ {
		f := b.F[i]
		if f == nil || !f.Alive() {
			continue
		}
		side := i / battle.SideOffset
		if f.Player {
			aliveHumans[side]++
		}
		hpRatioSum[side] += float64(f.HP) / float64(max(1, f.MaxHP))
	}
	win := 1
	if aliveHumans[0] > aliveHumans[1] || (aliveHumans[0] == aliveHumans[1] && hpRatioSum[0] > hpRatioSum[1]) {
		win = 0
	}
	w.endBattle(room, win)
}

// ---------------- 统一 3 场 2 次机会战后结算 ----------------

func (w *World) settleManorRound(e *entity, manorID int, isDefense, won bool, clanIDs []int64) {
	if e == nil || manorID < 0 || manorID >= manorCount {
		return
	}
	curWeek := manorWeekID(w.now())
	st := w.loadManorState(e)
	slot := &st.Manors[manorID]
	mDef := classicManors[manorID]

	clanNote := ""
	if len(clanIDs) > 0 {
		clanNote = w.rewardClanReinforcements(e, clanIDs, won)
	}
	rival := slot.ProgClan
	if rival == "" {
		if isDefense {
			rival = slot.SiegeClan
		} else {
			rival = slot.OwnerClan
		}
	}
	if rival == "" {
		rival = manorDefaultClan(manorID)
	}

	actLabel := "庄园踢馆"
	if isDefense {
		actLabel = "庄园守关"
	}

	if won {
		slot.ProgRound++
		if slot.ProgRound < manorRoundsPerMatch {
			w.saveManorState(e, st)
			w.sysMsg(e, fmt.Sprintf("【%s捷报】击败【%s】第 %d/3 场（%s）！可先回城补给或调整队伍，再继续挑战第 %d/3 场·%s（剩余机会 %d/%d）。%s",
				actLabel, rival, slot.ProgRound, manorRoundNames[slot.ProgRound-1],
				slot.ProgRound+1, manorRoundNames[slot.ProgRound], manorChancesPerMatch-slot.ProgFails, manorChancesPerMatch, clanNote), colorYellow)
			return
		}

		// 三场全胜！控制当周剩余 + 下整周，下下周一后才可能受挑战
		slot.setOwner(true, "", curWeek+2)
		if isDefense {
			st.DefenseWins++
		}
		w.saveManorState(e, st)
		w.syncSimClanMembers(e, true)
		w.sendOverviewSync(e)

		owned := st.ownedCount()
		var msg string
		if isDefense {
			msg = fmt.Sprintf("【庄园守关大捷】三战全胜击退【%s】，成功保住【%s】！本座庄园已进入免战保护（当周与下整周不再受战书）。%s",
				rival, mDef.Name, clanNote)
		} else {
			msg = fmt.Sprintf("【庄园占领大捷】三战全胜攻下【%s】（专属光环：%s），保护期覆盖当周与下整周！当前已占 %d/9 座庄园。%s",
				mDef.Name, mDef.AuraDesc, owned, clanNote)
		}
		if owned == manorCount {
			msg += "｜🏆 达成【九大庄园大满贯】，全部 9 条庄园专属光环即刻翻倍生效！"
		}
		w.sysMsg(e, msg, colorYellow)
		return
	}

	// 本场惜败
	slot.ProgFails++
	if slot.ProgFails < manorChancesPerMatch {
		w.saveManorState(e, st)
		w.sysMsg(e, fmt.Sprintf("【%s惜败】%s 第 %d/3 场（%s）未能取胜！本轮还剩最后 1 次机会，可补给或调整配装后原地重试第 %d 场。%s",
			actLabel, mDef.Name, slot.ProgRound+1, manorRoundNames[slot.ProgRound], slot.ProgRound+1, clanNote), colorRed)
		return
	}

	// 第 2 次失败：整轮判负！
	wasGrandSlam := st.ownedCount() == manorCount
	slot.clearProgress()
	if !isDefense {
		slot.AttackLockUntilWeek = curWeek + 1 // 本周锁定，下周一解锁
		w.saveManorState(e, st)
		w.sysMsg(e, fmt.Sprintf("【庄园踢馆失败】在 %s 用完 2 次机会，挑战进度已清空；本座庄园本周锁定，下周一 00:00 后可再次踢馆。%s",
			mDef.Name, clanNote), colorRed)
		return
	}

	// 守关失败：易主给挑战家族，对方控制当周剩余 + 下整周
	slot.setOwner(false, rival, curWeek+2)
	w.saveManorState(e, st)
	w.sendOverviewSync(e)

	extra := ""
	if wasGrandSlam {
		extra = "（九大庄园大满贯翻倍效果已暂时失效）"
	}
	w.sysMsg(e, fmt.Sprintf("【庄园守关失利】%s 已易主给【%s】！对方将控制当周剩余时间与下整周，需等到下下周一 00:00 后方可反攻夺回。%s%s",
		mDef.Name, rival, extra, clanNote), colorRed)
}
