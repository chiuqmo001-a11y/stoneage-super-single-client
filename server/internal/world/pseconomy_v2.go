package world

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"sa/server/internal/data"
)

// pseconomy_v2.go 实现已定稿的「三轨隔离经济 + 表A 15项兑换 + 表B 宠物精华 + 1转140骑乘铁律 + 声望双向互换(10%税) + 分版本任务行商 + 5连智慧果大礼包 + 精选深层羽毛」。

const (
	// 窗口序列号（9360..9395）
	psSeqFameEx       = 9360 // 声望 ↔ 点券双向互换（扣10%税）
	psSeqEssenceSkill = 9366 // 表B：官方宠物限定高阶/T技能学习
	psSeqEssenceMM    = 9367 // 表B：玛蕾菲雅精华专柜
	psSeqQuestShop    = 9371 // 道具第1类：分版本任务行商（声望）
	psSeqRideCertV2   = 9372 // 骑乘证统一大厅（交1转140本体，0精华0点券）
	psSeqSkillSlot    = 9376 // 宠技满栏时由玩家显式选择要覆盖的目标格位（不扩栏、不静默覆盖）
	// 9362（选四色年兽）、9370（点券智慧果）、9373（常规宠技大全）、9375（魔兽殿堂）是 2026-11-27 删掉的选单，别再用
)

// qwarpAllowedFloor 严格校验 /qwarp 与 ESC 快捷传送 5 大类白名单：
//  1. 村庄城镇（四大主城 + 全部小村 + 伊甸四城/外村 + 4.0 新庄园（门口在 700/702/704/708） + 5.0 瑞尔亚斯之都 + 7.0 三个职业公会 + PK）
//  2. 分级练级点（少而精：2.5 经典路线 + 50 年前波拉岛水雷 + 3.0 水龙洞窟 + 4.0 库塔伊洞窟 B1/B3 + 5.0 泪之海深处）
//  3. 特殊区域（仅限洞窟/迷宫门口 1F，含 5.0 萨伊洛山洞、库沙达洞窟、史东尔洞窟、沙己夫洞窟；严禁直接空降漆黑20F、四洞顶层、天空之岛五界、五兄弟B6）
//  4. 知名可抓1级宠物专线（含2.5琉璃13F绿人龙与漆黑18F蓝雷，按用户拍板直接放行）
//  5. 玛蕾菲雅恢复记忆的 14 个地点（2026-11-26 用户定，直接加进快捷传送）
func qwarpAllowedFloor(fl int) bool {
	switch fl {
	// 1. 村庄与城镇（2.5 四大主城+11小村+24H商业大厅2009+PK；3.0 伊甸主城/四城/外村）
	case 1000, 1100, 1200, 1300, 1400, 2000, 2005, 2009, 3000, 3100, 3200, 3300, 3400, 4000, 5000, 5100, 6000,
		7000, 7100, 7200, 7300, 7350, 7400, 7402, 7500, 8216, 8217, 8218:
		return true
	// 2. 分级练级点（2026-11-26 用户定：少而精，和 quickwarp.ts「分级练级」同步；2026-11-28 用户要求往后补到 5.0）：
	//    萨伊那斯 100、柯奥小洞 11001、阿布洞 10001/10006、奇努伊海主人 31401、吉鲁白象/大象 300、采石场 31901、
	//    琉璃 13F 21013（在第 4 类）、50 年前波拉岛 500（雷龙、水雷）、水龙洞窟 60009。
	//    另外留着大地图野外抓宠共用楼层（200/400/702/704/705/817）与任务脚本会 /qwarp 去的 10201、30301、31302、5501。
	//    伊甸地下通道 2F(60041) 要动物园任务、塔耳塔盐矿(60100) 要 90 级加采盐许可证，不能用传送跳过；
	//    原来的 703/708 伊甸野外、30305/30501/30701 吉鲁洞、4.0 以后的 60050/60085/60300 练级点已拿掉；
	//    2026-11-28 用户要求加回 4.0 的库塔伊洞窟练级点：只放 B1(60049, Lv126-130) 与 B3(60051, Lv136-140)，二楼 60050 仍不放；
	//    60049/60051/60054/60338 属于 4.0 以后的地图，有纪元门禁（floorRequiredEra）挡着；817 是 5.0 的泪之海（也加了一个练级点）。
	case 100, 200, 300, 400, 500, 702, 704, 705, 817,
		5501, 10001, 10006, 10201, 11001, 30301, 31302, 31401, 31901,
		60009, 60049, 60051, 60054, 60338:
		return true
	// 3. 特殊区域（仅迷宫门口/1F；波拉山顶 5509 是 9 层迷宫终点，只送到 5501 门口）；
	//    4.0：斯洛克洞窟 60057（从 704 进）、帕拉火洞窟 60053（从 707 进），也只放一楼；
	//    5.0：萨伊洛山洞 60063、库沙达洞窟 60072（拯救布洛多多）、史东尔洞窟 8001、沙己夫洞窟 8010，都只放一楼，纪元门槛是 floorRequiredEra 的 5.0
	case 41, 7302, 8001, 8010, 8257, 11201, 20701, 21001, 21201, 30001, 31701, 32001, 60053, 60057, 60063, 60072, 60317:
		return true
	// 4. 名宠直达专线独有楼层（野外实测 Lv.1 可抓；饲养丛林 7025 原版要走水怪线才进得去，不放行）
	case 5507, 10601, 11003, 21013, 21206, 31204, 31806, 32018, 60052:
		return true
	// 5. 玛蕾菲雅恢复记忆（精灵王任务中段，npc/pettalk/ptalk01.arg）：带 MM 到这几层放下说话提高等级上限，
	//    和 quickwarp.ts「玛蕾菲雅恢复记忆」同步；其余地点（村庄、碧青 B1 21201、采石场 31901）上面已放行
	case 40, 5542, 20105, 20301, 30703, 31201:
		return true
	}
	return false
}

// qwarpGuardLandings 是「只放行这一个落点」的楼层：不进 qwarpAllowedFloor（那一层其他地方不开放），
// /qwarp 只认落点附近（切比雪夫距离 ≤ qwarpGuardRadius）。深红洞窟的守人站在巴那姆洞窟地下2楼，快捷传送送到他面前。
//
// 2026-11-28：700（伊甸园区）、708（塔耳塔城区）是 400×400 的大野外，只为「伊甸庄园」「塔耳塔庄园」两个落点才用到，不整层放行，
// 只认庄园门口那一格附近（702、704 本来就整层放行）。
var qwarpGuardLandings = map[int][2]int{
	30502: {44, 41},
	700:   {345, 130},
	708:   {183, 137},
}

const qwarpGuardRadius = 2

// qwarpAllowedTarget 是 /qwarp 的完整放行判断：整层放行的楼层，或守人面前的专用落点。
func qwarpAllowedTarget(fl, x, y int) bool {
	if qwarpAllowedFloor(fl) {
		return true
	}
	if c, ok := qwarpGuardLandings[fl]; ok {
		return abs(x-c[0]) <= qwarpGuardRadius && abs(y-c[1]) <= qwarpGuardRadius
	}
	return false
}

// qwarpCaveGate 是洞里第一层的进入资格，数值抄自洞口守人的 FREE 条件（gamedata/npc/genout/wpm_*）：
//
//	玄黄  wpm_100_278_325   LV>69&ENDEV=4
//	琉璃  wpm_200_358_671   LV>64&ENDEV=4
//	碧青  wpm_200_73_696    LV>64&ENDEV=4
//	深红  wpm_30502_45_41   LV>64&ENDEV=4
//	漆黑  wpm_300_108_225   LV>79&ENDEV=39&ENDEV=40&ENDEV=42&ENDEV=46
//
// 守人另有「不准组队」，/qwarp 不查（行动脚本续跑时队伍里可能带着分身，用户 2026-11-28 定）。
type qwarpCaveGate struct {
	Name     string
	MinLevel int
	Events   []int // 要做完的事件（ENDEV）
	MMPass   bool  // 宠物栏带着玛蕾菲雅也放行（「玛蕾菲雅恢复记忆」Lv45 要在碧青 B1 放下她说话）
}

var qwarpCaveGates = map[int]qwarpCaveGate{
	11201: {Name: "玄黄洞窟", MinLevel: 70, Events: []int{4}},
	21001: {Name: "琉璃洞窟", MinLevel: 65, Events: []int{4}},
	21201: {Name: "碧青洞窟", MinLevel: 65, Events: []int{4}, MMPass: true},
	30001: {Name: "深红洞窟", MinLevel: 65, Events: []int{4}},
	32001: {Name: "漆黑洞窟", MinLevel: 80, Events: []int{39, 40, 42, 46}},
}

// qwarpCaveGateMsg 是 /qwarp 落到洞里这几层时的资格检查：合格回空串，不合格回要对玩家说的话。
func (w *World) qwarpCaveGateMsg(e *entity, fl int) string {
	g, ok := qwarpCaveGates[fl]
	if !ok {
		return ""
	}
	if g.MMPass && transFindPet(e, isMarefia) >= 0 {
		return ""
	}
	okLv := e.char.Level >= g.MinLevel
	okEv := true
	for _, ev := range g.Events {
		if !e.eventDone(ev) {
			okEv = false
		}
	}
	if okLv && okEv {
		return ""
	}
	need := fmt.Sprintf("%d 级以上", g.MinLevel)
	if len(g.Events) == 1 {
		need += "、做完成人礼"
	} else {
		need += "、做完琉璃、深红、玄黄、碧青四个洞窟任务"
	}
	tail := ""
	if g.MMPass {
		tail = "，或带着玛蕾菲雅"
	}
	return fmt.Sprintf("【快捷传送】%s要%s%s才能进，请先到洞口找守人。", g.Name, need, tail)
}

// petAllocText 把宠物四维成长档写成玩家看得懂的「体 38 腕 38 耐 38 敏 36」（不在系统消息里露出 Alloc=[…]）。
func petAllocText(a [4]int) string {
	return fmt.Sprintf("体 %d 腕 %d 耐 %d 敏 %d", a[0], a[1], a[2], a[3])
}

// psFeeGold 统一石币手续费铁律：凡消耗点券或精华的兑换/服务，均附加 点券×100 + 精华×500 石币。
func psFeeGold(vouchers, essence int) int {
	return max(0, vouchers)*100 + max(0, essence)*500
}

// ---------------- 1. 战斗胜利产出重构（石币自动产出 + 1% 野外彩蛋点券） ----------------

func (w *World) awardBattleEconomy(e *entity, ft *fight) {
	if ft == nil || ft.b == nil {
		return
	}
	sumLv, cnt := 0, 0
	for _, f := range ft.b.F {
		if f != nil && !f.Player && !f.Pet && f.HP <= 0 && !f.Captured {
			sumLv += max(1, f.Level)
			cnt++
		}
	}
	if cnt == 0 {
		return
	}
	avgLv := sumLv / cnt
	rate := w.Rules.DropRate
	if rate <= 0 {
		rate = 1
	}
	// 石币主产出：温和成长（敌人均级 × 击杀数 × 4 × 轻度人数系数），避免前期石币溢出
	groupBonus := 1.0 + float64(max(0, cnt-1))*0.05
	goldGain := max(10, int(float64(avgLv*cnt*4)*groupBonus*rate))
	capGold := maxGold(e.char.Trans)
	if e.char.Gold < capGold {
		add := min(goldGain, capGold-e.char.Gold)
		if add > 0 {
			e.char.Gold += add
			w.itemsChanged(e) // 石币静默入账：战后不再提示（2026-11-27 用户定，战后只提示点券与道具）
		}
	}

	// 1% 野外彩蛋点券（70% 1~10 / 25% 11~40 / 5% 41~100 心跳暴击！；2026-11-27 点券压缩 10 倍，机率不变）
	if w.rnd.IntN(100) == 0 {
		roll := w.rnd.IntN(100)
		vGain, tier := battleEggVouchers(roll, w.rnd.IntN)
		vGain = manorBonusVouchers(vGain, w.getManorBonuses(e).VoucherPct)
		total := w.addVouchers(e, vGain)
		// channel "reward"：客户端用 ESC「战斗奖励」开关决定显不显示（关着就不显示）
		w.rewardMsg(e, fmt.Sprintf("【%s！】野外战斗触发 1%% 惊喜掉落：点券 +%d（当前共有 %d 点券）！", tier, vGain, total), colorYellow)
	}
}

// ---------------- 2. 声望 ↔ 点券双向互换（扣 10% 摩擦税） ----------------

func (w *World) handleFameVoucherExchange(p *entity, idx int) {
	if idx < 1 || idx > 4 {
		return
	}
	w.psOffer(p, func([]int) psDealPlan { return w.planFameVoucherExchange(p, idx) })
}

// planFameVoucherExchange 声望 ↔ 点券（扣 10% 税）：预览与成交都照这一份。
func (w *World) planFameVoucherExchange(p *entity, idx int) psDealPlan {
	switch idx {
	case 1, 2:
		costFame, gainV := 1000, 9 // 点券压缩 10 倍：1000 声望 → 9 点券（原 90）
		if idx == 2 {
			costFame, gainV = 5000, 45
		}
		if dispFame := p.char.Fame / 100; dispFame < costFame {
			return psDealFail(w, p, fmt.Sprintf("个人声望不足！需要 %d 声望（当前 %d）。", costFame, dispFame))
		}
		return psDealPlan{Deal: &psDeal{Key: "fame2voucher", Title: "【声望换点券】（扣10%税）", Ask: fmt.Sprintf("确定要用 %s 声望换 %d 点券吗？", psComma(costFame), gainV), Pay: psCost{Fame: costFame}, GetV: gainV,
			Undo: "可再换回声望，但要再扣10%税", Exec: func() {
				w.earnFame(p, -costFame*100)
				remV := w.addVouchers(p, gainV)
				w.saveProgress(p)
				w.sysMsg(p, fmt.Sprintf("【声望兑点券】消耗 %d 声望（扣10%%税），实得 +%d 点券（剩余声望 %d、点券 %d）。", costFame, gainV, p.char.Fame/100, remV), colorYellow)
			}}}
	default:
		costV, gainFame := 10, 900 // 点券压缩 10 倍：10 点券 → 900 声望（原 100 点券）
		if idx == 4 {
			costV, gainFame = 50, 4500
		}
		if v := w.getVouchers(p); v < costV {
			return psDealFail(w, p, fmt.Sprintf("点券不足！需要 %d 点券（当前 %d）。", costV, v))
		}
		// 这里花的点券不另收石币手续费（照现行规则，NoFee）
		return psDealPlan{Deal: &psDeal{Key: "voucher2fame", Title: "【点券换声望】（扣10%税）", Ask: fmt.Sprintf("确定要用 %d 点券换 %s 声望吗？", costV, psComma(gainFame)), Pay: psCost{Voucher: costV}, NoFee: true, GetFame: gainFame,
			Undo: "可再换回点券，但要再扣10%税", Exec: func() {
				remV := w.addVouchers(p, -costV)
				w.earnFame(p, gainFame*100)
				w.saveProgress(p)
				w.sysMsg(p, fmt.Sprintf("【点券兑声望】消耗 %d 点券（扣10%%税），实得 +%d 声望（当前声望 %d、剩余点券 %d）。", costV, gainFame, p.char.Fame/100, remV), colorYellow)
			}}}
	}
}

// ---------------- 3. 表 A：官方稀缺兑换宠（纯官方随机、删麒麟、统一手续费；年兽、四圣兽、魔兽只卖蛋，见 psshopitems.go） ----------------

type tableADirectPet struct {
	MinEra int
	Ver    string
	EID    int
	Name   string
	CostV  int
}

// 高级点券商城：原版无 1 级野抓的经典骑宠/任务宠（200~400 券 + 石币手续费，按 2.5→4.0、便宜→贵排序）
var tableAUtilityPets = []tableADirectPet{
	{Era25, "2.5", 333, "斯天多斯", 200},
	{Era25, "2.5", 310, "金格萨贝鲁", 250},
	{Era25, "2.5", 481, "布鲁顿", 250},
	{Era25, "2.5", 56, "邦浦洛斯", 250},
	{Era40, "4.0", 1611, "萨格鲁", 250}, // 火城黑虎任务的宠，属于 4.0
	{Era40, "4.0", 325, "卡卡金宝", 300}, // 九大庄园骑宠，属于 4.0
	{Era40, "4.0", 341, "朵拉比斯", 400}, // 九大庄园骑宠，纯风 10 + 6.03–6.14
}

// 高级点券商城：暴龙、机械、人龙、稀宠（选单文字与成交都读这一张表，石币手续费自动加；严格按属性/骑乘/特技/1转成长梯度定价）
var tableADinoMech = []tableADirectPet{
	{Era25, "2.5", 354, "布伊德", 300},  // 无特技不可骑、成长同金虎
	{Era25, "2.5", 351, "左迪洛斯", 500}, // 可骑乘证（纯水偏肉，略低巴朵兰恩）
	{Era25, "2.5", 352, "巴朵兰恩", 600}, // 可骑乘证（纯火高攻）
	{Era25, "2.5", 353, "帖拉所伊朵", 1000}, // 5转可骑 + 独占 T 技核心
	{Era40, "4.0", 1947, "蒙奇", 1000},   // 唯一沉默功能宠
	{Era40, "3.0", 1804, "吉比", 1200},   // 落马术功能宠 + 7 技能格
	{Era40, "4.0", 1926, "鲁比", 1300},   // 火8风2 + 狂暴攻击
	{Era40, "3.0", 1646, "阿米朵", 1600},  // 1转极品 6.45–6.59 + 1900 血（直选）
	{Era40, "3.0", 1647, "邦司凉朵", 1800}, // 总点 116，纯水 10 直选
	{Era40, "3.0", 1588, "邦诺斯娜", 2000}, // 总点 117，火8风2 高腕直选
	{Era40, "3.0", 1973, "朵巴奈特", 2200}, // 火4风6 + 狂暴攻击，1转极品 6.39–6.54
	{Era40, "4.0", 1946, "艾迪希洛", 2500}, // 地5水5 + 7格高成长极速，1转极品 6.58–6.72
}

// tableA2DRecipe 3.0 五色 2D 人龙觉醒：交 2 只同色 1 代人龙 + 1 只 Lv79 玛蕾菲雅（红线 9：二代人龙觉醒献祭 MM）。
type tableA2DRecipe struct {
	SrcTemp int    // 1 代人龙模板（严格只限初代五色：绿91/蓝92/红94/黄95/灰93，粉/黑/水人龙不做 2D）
	SrcName string // 1 代人龙名
	EID     int    // 2D 人龙敌人编号
	Name    string // 2D 人龙名
}

var tableA2DRecipes = []tableA2DRecipe{
	{91, "利则诺顿", 2689, "2D利则诺顿"},
	{92, "扬奇洛斯", 2690, "2D扬奇洛斯"},
	{94, "邦奇诺", 2691, "2D邦奇诺"},
	{95, "布鲁顿", 2692, "2D布鲁顿"},
	{93, "邦浦洛斯", 2693, "2D邦浦洛斯"},
}

// 2D 人龙觉醒的条件（一处定义，选单与成交共用）
const (
	tableA2DCostV     = 1000
	tableA2DMainTrans = 1    // 主祭人龙：1 转
	tableA2DMainGrow  = 5.20 // 主祭人龙：成长率（petgrade.go，三围每级成长）
	tableA2DSubGrow   = 4.60 // 副祭人龙：成长率（0 转 / 1 转都行）
	tableA2DDragonLv  = 120  // 两只人龙都要 Lv120+
	tableA2DMMLv      = 79   // 献祭的玛蕾菲雅：Lv79
	tableA2DMMGrow    = 4.60 // 献祭的玛蕾菲雅：成长率
)

func (w *World) handleTableAUtility(p, n *entity, button, idx int) {
	if idx < 1 || idx > len(tableAUtilityPets) {
		return
	}
	it := tableAUtilityPets[idx-1]
	if w.getEra(p) < it.MinEra {
		w.sysMsg(p, fmt.Sprintf("【版本门禁】%s %s！", it.Name, eraGateText(it.MinEra)), colorRed)
		return
	}
	w.psDirectVoucherPet(p, it.EID, it.Name, it.CostV, 0, 0)
}

func (w *World) handleTableADinoMech(p *entity, idx int) {
	if idx < 1 || idx > len(tableADinoMech) {
		return
	}
	it := tableADinoMech[idx-1]
	if w.getEra(p) < it.MinEra {
		w.sysMsg(p, fmt.Sprintf("【版本门禁】%s %s！", it.Name, eraGateText(it.MinEra)), colorRed)
		return
	}
	w.psDirectVoucherPet(p, it.EID, it.Name, it.CostV, 0, 0)
}

// psDirectVoucherPet 表 A 纯点券(+统一石币手续费)官方纯随机兑换宠（严禁 high=true 暗改保底）：先预览再确认。
func (w *World) psDirectVoucherPet(p *entity, rewardEID int, rewardName string, costV, reqTrans, reqLv int) {
	w.psOffer(p, func([]int) psDealPlan {
		return w.planDirectVoucherPet(p, rewardEID, rewardName, costV, reqTrans, reqLv)
	})
}

func (w *World) planDirectVoucherPet(p *entity, rewardEID int, rewardName string, costV, reqTrans, reqLv int) psDealPlan {
	if reqTrans > 0 && (p.char.Trans < reqTrans || p.char.Level < reqLv) {
		return psDealFail(w, p, fmt.Sprintf("兑换【%s】需要人物达到 %d转 Lv.%d 以上（当前 %d转 Lv.%d）！",
			rewardName, reqTrans, reqLv, p.char.Trans, p.char.Level))
	}
	cost := psCost{Voucher: costV, Pets: 1}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("兑换【%s】", rewardName)); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "tableA_pet", Title: fmt.Sprintf("【点券兑换】%s", rewardName), Ask: fmt.Sprintf("确定要买「%s」吗？", rewardName), Pay: cost,
		Get: []string{fmt.Sprintf("【%s】×1（成长随机）", rewardName)},
		Exec: func() {
			pet := w.createAuthenticPet(rewardEID, p.char.ID, false) // 严格纯官方随机！
			if pet == nil {
				w.sysMsg(p, "兑换宠物模板暂不可用。", colorRed)
				return
			}
			slot := w.addPet(p, pet)
			fee := w.psPay(p, cost)
			w.recordPokedex(p, pet)
			w.petsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【官方兑换成功】消耗 %d 点券 + %d 石币手续费，获得【%s】（纯官方随机，第 %d 格，余 %d 券）！",
				costV, fee, rewardName, slot+1, w.getVouchers(p)), colorYellow)
		}}}
}

// psExchange2DDragonV2 表 A：3.0 五色 2D 人龙觉醒（红线 9：二代人龙觉醒献祭 MM）。
// 交出 2 只同色 1 代人龙（都 Lv120+；1 只 1转 总成长≥5.20，另 1 只 0转/1转 ≥4.60）+ 1 只 Lv79 玛蕾菲雅（总成长≥4.60）
// + 1000 点券 + 10 万石币手续费，换 1 只纯官方随机的 2D 人龙。三只祭品都不能在出战、骑乘、送信中或当家族守护兽；
// 符合的有好几只就让玩家挑（主祭 → 副祭 → MM），再预览确认。
func (w *World) psExchange2DDragonV2(p *entity, rc tableA2DRecipe) {
	w.psOffer(p, func(picks []int) psDealPlan { return w.plan2DDragon(p, rc, picks) })
}

func (w *World) plan2DDragon(p *entity, rc tableA2DRecipe, picks []int) psDealPlan {
	cost := psCost{Voucher: tableA2DCostV}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("觉醒【%s】", rc.Name)); msg != "" {
		return psDealFail(w, p, msg)
	}
	isMain := func(pt *Pet) bool {
		return pt.TempNo == rc.SrcTemp && pt.Trans >= tableA2DMainTrans && pt.Level >= tableA2DDragonLv && w.petRateAtLeast(pt, tableA2DMainGrow)
	}
	isSub := func(pt *Pet) bool {
		return pt.TempNo == rc.SrcTemp && pt.Level >= tableA2DDragonLv && w.petRateAtLeast(pt, tableA2DSubGrow)
	}
	isMM := func(pt *Pet) bool {
		return isMarefia(pt) && pt.Level >= tableA2DMMLv && w.petRateAtLeast(pt, tableA2DMMGrow)
	}
	// 先看三种祭品各有没有（只看能交的；出战、骑乘中的另外提醒）
	mainC, mainB := psSacrificeCands(p, isMain)
	subC, subB := psSacrificeCands(p, isSub)
	mmC, mmB := psSacrificeCands(p, isMM)
	var miss []string
	if len(mainC) == 0 {
		miss = append(miss, fmt.Sprintf("1只%d转Lv%d+成长率≥%.2f的%s", tableA2DMainTrans, tableA2DDragonLv, tableA2DMainGrow, rc.SrcName))
	}
	if len(subC) == 0 || len(subC) == 1 && len(mainC) == 1 && mainC[0] == subC[0] {
		miss = append(miss, fmt.Sprintf("另1只Lv%d+成长率≥%.2f的%s", tableA2DDragonLv, tableA2DSubGrow, rc.SrcName))
	}
	if len(mmC) == 0 {
		miss = append(miss, fmt.Sprintf("1只Lv%d玛蕾菲雅(成长率≥%.2f)", tableA2DMMLv, tableA2DMMGrow))
	}
	if len(miss) > 0 {
		msg := fmt.Sprintf("【二代人龙觉醒条件不足】觉醒【%s】尚缺：%s（都要带在身上，不能出战、骑乘、送信中或当家族守护兽）。", rc.Name, strings.Join(miss, "；"))
		if len(mainB)+len(subB)+len(mmB) > 0 {
			msg += "符合条件的宠物里有正在出战 / 骑乘的，出战宠和骑宠不能交出，请先换下来。"
		}
		return psDealFail(w, p, msg)
	}
	mainSlot, pick, fail := w.psChooseSacrifice(p, picks, 0, mainC, mainB, fmt.Sprintf("选主祭%s(1转Lv120+)", rc.SrcName), "")
	if pick != nil {
		pick.Ok, pick.Need = isMain, fmt.Sprintf("%d 转 Lv%d 以上、成长率 %.2f 以上的%s", tableA2DMainTrans, tableA2DDragonLv, tableA2DMainGrow, rc.SrcName)
	}
	if fail != nil || pick != nil {
		return psDealPlan{Pick: pick, Fail: fail}
	}
	subC, subB = psSacrificeCands(p, isSub, mainSlot)
	subSlot, pick, fail := w.psChooseSacrifice(p, picks, 1, subC, subB, fmt.Sprintf("选副祭%s(Lv120+)", rc.SrcName),
		fmt.Sprintf("【二代人龙觉醒条件不足】还要另 1 只 Lv%d+ 成长率≥%.2f 的%s。", tableA2DDragonLv, tableA2DSubGrow, rc.SrcName))
	if pick != nil {
		pick.Ok, pick.Need = isSub, fmt.Sprintf("Lv%d 以上、成长率 %.2f 以上的%s", tableA2DDragonLv, tableA2DSubGrow, rc.SrcName)
	}
	if fail != nil || pick != nil {
		return psDealPlan{Pick: pick, Fail: fail}
	}
	mmSlot, pick, fail := w.psChooseSacrifice(p, picks, 2, mmC, mmB, "选献祭的玛蕾菲雅(Lv79)", "")
	if pick != nil {
		pick.Ok, pick.Need = isMM, fmt.Sprintf("Lv%d、成长率 %.2f 以上的玛蕾菲雅", tableA2DMMLv, tableA2DMMGrow)
	}
	if fail != nil || pick != nil {
		return psDealPlan{Pick: pick, Fail: fail}
	}
	sacs := []int{mainSlot, subSlot, mmSlot}
	return psDealPlan{Deal: &psDeal{Key: "awaken2d", Title: fmt.Sprintf("【2D人龙觉醒】%s", rc.Name), Ask: fmt.Sprintf("确定要觉醒「%s」吗？", rc.Name), Pets: sacs, Pay: cost,
		Get: []string{fmt.Sprintf("【%s】×1（成长随机）", rc.Name)},
		Exec: func() {
			reward := w.createAuthenticPet(rc.EID, p.char.ID, false) // 纯官方随机
			if reward == nil {
				w.sysMsg(p, "二代人龙模板暂不可用。", colorRed)
				return
			}
			for _, sl := range sacs {
				w.psTakePet(p, sl)
			}
			slot := w.addPet(p, reward)
			fee := w.psPay(p, cost)
			w.recordPokedex(p, reward)
			w.petsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【3.0 二代人龙觉醒！】献祭两只 %s + Lv%d 玛蕾菲雅 + %d 券 + %d 石币，觉醒【%s】（纯官方随机，第 %d 格，余 %d 券）！",
				rc.SrcName, tableA2DMMLv, tableA2DCostV, fee, rc.Name, slot+1, w.getVouchers(p)), colorYellow)
		}}}
}

// 帖伊诺斯觉醒的价钱（一处定义，预览与成交共用）
const (
	mechDragonCostV = 1500
	mechDragonCostE = 200
	mechDragonEID   = 2546 // 纯官方随机 T:203
)

// psExchangeMechDragon 表 A 第 7 项：7.0 机械人龙·帖伊诺斯（1只 1转 Lv.140 的 2D人龙 + 1500点券 + 200精华 + 25万石币手续费）。
func (w *World) psExchangeMechDragon(p *entity) {
	w.psOffer(p, func(picks []int) psDealPlan { return w.planMechDragon(p, picks) })
}

func (w *World) planMechDragon(p *entity, picks []int) psDealPlan {
	if w.getEra(p) < Era70 {
		return psDealFail(w, p, "【版本门禁】「帖伊诺斯」"+eraGateText(Era70)+"！")
	}
	cost := psCost{Voucher: mechDragonCostV, Essence: mechDragonCostE}
	if msg := w.psPayProblem(p, cost, "觉醒机械人龙·帖伊诺斯"); msg != "" {
		return psDealFail(w, p, msg)
	}
	isDragon := func(pt *Pet) bool { return pt.TempNo >= 1282 && pt.TempNo <= 1286 && pt.Trans >= 1 && pt.Level >= 140 }
	cands, busy := psSacrificeCands(p, isDragon)
	slot, pick, fail := w.psChooseSacrifice(p, picks, 0, cands, busy, "选要献祭的2D人龙(1转140)",
		"觉醒【机械人龙·帖伊诺斯】需要身上有 1 只【1转 Lv.140 满级】的五色 2D 人龙（不能出战、骑乘、送信中或当家族守护兽）！")
	if pick != nil {
		pick.Ok, pick.Need = isDragon, "1 转 Lv140 的五色 2D 人龙"
	}
	if fail != nil || pick != nil {
		return psDealPlan{Pick: pick, Fail: fail}
	}
	return psDealPlan{Deal: &psDeal{Key: "awakenMech", Title: "【帖伊诺斯觉醒】机械人龙", Ask: "确定要觉醒「帖伊诺斯」吗？", Pets: []int{slot}, Pay: cost,
		Get: []string{"【帖伊诺斯】×1（成长随机）"},
		Exec: func() {
			reward := w.createAuthenticPet(mechDragonEID, p.char.ID, false)
			if reward == nil {
				return
			}
			sac, _ := w.psTakePet(p, slot)
			at := w.addPet(p, reward)
			fee := w.psPay(p, cost)
			w.recordPokedex(p, reward)
			w.petsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【7.0 机械人龙觉醒！】献祭 1转140「%s」+ %d券 + %d精华 + %d石币，诞生【帖伊诺斯】（第 %d 格，余 %d 券/%d 精）！",
				sac.displayName(), cost.Voucher, cost.Essence, fee, at+1, w.getVouchers(p), w.getEssence(p)), colorYellow)
		}}}
}

// ---------------- 4. 表 B：宠物精华体系（Lv120+ 严格同转阶回收 / 分级回炉 / 限定T技能 / MM专柜） ----------------

// petRarityTier 返回宠物的稀缺档位（1..5）、回收基数、回炉精华费。
func (w *World) petRarityTier(tempNo int) (tier, baseRecycle, rerollCost int) {
	switch tempNo {
	// T5：四圣兽 + 机械人龙·帖伊诺斯
	case 777, 918, 933, 1140, 203:
		return 5, 220, 400
	// T4：六大年兽、四大魔兽(+无魔兽)、机豹、大GP鲁比、五色2D人龙
	case 901, 902, 903, 904, 1056, 1057, 1058, 1059, 165, 166, 167, 168,
		1212, 1213, 1214, 1215, 1312, 1313, 1314, 1315, 1382, 1383, 1384, 1385,
		985, 986, 1047, 1048, 1060,
		968, 965, 1282, 1283, 1284, 1285, 1286:
		return 4, 140, 240
	// T3：任务限定 / 融合宠（蓝暴、机暴、四守护兽、金暴、史卡鲁、人狼、融合三头蛇等）
	case 302, 304, 693, 694, 695, 696, 812, 1110, 981, 982, 983, 984, 995:
		return 3, 90, 120
	// T2：稀有可抓/经典骑宠（金虎、黄雷、金飞、1代五色人龙、粉黑水人龙、伊甸3虎、红暴、双头狼、白狼、水雷等）
	case 194, 254, 274, 91, 92, 93, 94, 95, 754, 755, 756, 776, 778, 779, 303, 145, 146, 150, 1095:
		return 2, 55, 60
	default:
		if exchangeOnlyPetTemps[tempNo] {
			return 4, 140, 240
		}
		if tmp := w.game.Battle.Temps[tempNo]; tmp != nil {
			tot := tmp.Base[0] + tmp.Base[1] + tmp.Base[2] + tmp.Base[3]
			if tot >= 115 {
				return 3, 90, 120
			}
			if tot >= 102 {
				return 2, 55, 60
			}
		}
		return 1, 30, 30
	}
}

// petSameTransGrowMul 回收精华的品相倍率与档位名。
// 档位用全游戏同一套六档评级（petgrade.go：垃圾 / 次品 / 普通 / 上等 / 极品 / 超极品，成长率对「这种宠物、这个转数」的五条线）；
// 倍率照旧（1.80 / 1.40 / 1.10 / 0.90 / 0.70），超极品与极品同倍率（原来的「极品档」= 极品或超极品）。
func (w *World) petSameTransGrowMul(pt *Pet) (float64, string) {
	g, ok := w.petGrade(pt)
	if !ok {
		return 1.0, "普通"
	}
	grade := petGradeName(g)
	return petRecycleGradeMul[grade], grade
}

// petRecycleGradeMul 六档品相各自的回收倍率。
var petRecycleGradeMul = map[string]float64{"超极品": 1.80, "极品": 1.80, "上等": 1.40, "普通": 1.10, "次品": 0.90, "垃圾": 0.70}

// psRecycleMaxGetLevel 回收精华只收自己养上来的宠：捕获（取得）时等级要低于这个数。
// 2.5 地图上能直接抓到 Lv120/140 的野宠（英雄岛后传 1512–1514），抓来就分解等于白拿精华。
const psRecycleMaxGetLevel = 100

// petRecycleWildCaught 是不是野外直接抓到的高等级宠（取得时已 Lv100 以上，不是自己养上来的）。
func petRecycleWildCaught(pt *Pet) bool {
	return pt != nil && pt.GetLevel >= psRecycleMaxGetLevel
}

// calcPetRecycleEssence 计算 Lv120+ 宠物回收精华（未满120级、MM、野外直接抓到的高等级宠返回 0）。
func (w *World) calcPetRecycleEssence(pt *Pet) (essence int, tier int, grade string) {
	if pt == nil || pt.Level < 120 || pt.TempNo == transPetRebel || pt.TempNo == transPetRebl2 || petRecycleWildCaught(pt) {
		return 0, 0, ""
	}
	tier, base, _ := w.petRarityTier(pt.TempNo)
	growMul, grade := w.petSameTransGrowMul(pt)
	transMul := 1.0
	if pt.Trans >= 1 {
		if pt.Level >= 130 {
			transMul = 1.85
		} else {
			transMul = 1.60
		}
	} else if pt.Level >= 130 {
		transMul = 1.15
	}
	essence = max(10, int(float64(base)*growMul*transMul+0.5))
	return essence, tier, grade
}

// planRerollPetAt 表 B 宠物回炉：回炉宠物栏第 slot 格的 pt（培育大师的选宠表格里选的，任何一只都行，
// 出战、骑乘中的也行，回炉后状态不变）。不论 0转/1转，一律回到 0转 Lv.1 按该宠物原模板纯随机（绝不保底），按稀缺度收精华+石币手续费，先预览再确认。价格（petRarityTier）、随机规则（模板 ±2 纯随机、不保底）、玛蕾菲雅不能回炉都不变。
func (w *World) planRerollPetAt(p *entity, slot int, pt *Pet) psDealPlan {
	if slot < 0 || slot >= len(p.pets.Pets) || pt == nil || p.pets.Pets[slot] != pt {
		return psDealFail(w, p, "宠物栏变了，请重新选择要回炉的宠物。")
	}
	if isMarefia(pt) {
		return psDealFail(w, p, "玛蕾菲雅不可回炉重塑！")
	}
	tmp := w.game.Battle.Temps[pt.TempNo]
	if tmp == nil {
		return psDealPlan{Fail: func() {}}
	}
	tier, _, costE := w.petRarityTier(pt.TempNo)
	cost := psCost{Essence: costE}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("回炉 T%d 级宠物「%s」", tier, pt.displayName())); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "reroll", Title: fmt.Sprintf("【宠物回炉】T%d稀缺", tier), Ask: fmt.Sprintf("确定要回炉「%s」吗？", pt.displayName()), Pets: []int{slot}, PetVerb: "回炉", Pay: cost,
		Get:   []string{"变回0转Lv1，成长重新随机"},
		Notes: []string{"资质照模板±2随机，不保底，可能变差"},
		Exec: func() {
			// 纯官方 -2..+2 随机重抽，清零转生回到 0转 Lv.1（无保底！）
			var alloc [4]int
			for i := 0; i < 4; i++ {
				alloc[i] = max(1, tmp.Base[i]+w.rnd.IntN(5)-2)
			}
			pt.Alloc = alloc
			work := alloc
			for i := 0; i < 10; i++ {
				work[w.rnd.IntN(4)]++
			}
			pt.Vital, pt.Str, pt.Tgh, pt.Dex = tmp.InitNum*work[0], tmp.InitNum*work[1], tmp.InitNum*work[2], tmp.InitNum*work[3]
			pt.Born = &[4]int{pt.Vital, pt.Str, pt.Tgh, pt.Dex}
			pt.Level, pt.GetLevel, pt.Exp, pt.Trans, pt.GradeMark, pt.Lv1 = 1, 1, 0, 0, 0, nil
			pt.Rank = data.EnemyRank(tmp)
			pt.HP = w.petMaxHP(pt)
			fee := w.psPay(p, cost)
			w.petsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【宠物回炉完成】消耗 %d 精华 + %d 石币，「%s」已重置为 0转 Lv.1 纯随机新底子（余 %d 精）！",
				costE, fee, pt.displayName(), w.getEssence(p)), colorYellow)
		}}}
}

// 表 B 限定高阶/T技能（严格按宠物/种族限定；普通村技如背水2/一击必杀/三段/忠犬/不防守1全归石币村店！）
type essenceSkillOffer struct {
	SkillID      int
	Label        string
	CostE        int
	AllowedTemps []int
	SpeciesDesc  string
}

// 价钱（用户 2026-11-30 定：原来 100～180 精华太贵）：限定技一律 50 精华（psSpecialSkillCost）。
const psSpecialSkillCost = 50

var psEssenceSpecialSkills = []essenceSkillOffer{
	{41, "T一击必杀改(帖拉所伊朵)", psSpecialSkillCost, []int{304}, "仅限帖拉所伊朵"},
	{52, "T背水之战其3(帖拉所伊朵)", psSpecialSkillCost, []int{304}, "仅限帖拉所伊朵"},
	{152, "T不防守战法3(帖拉所伊朵)", psSpecialSkillCost, []int{304}, "仅限帖拉所伊朵"},
	{12, "T四段攻击(帖拉所伊朵)", psSpecialSkillCost, []int{304}, "仅限帖拉所伊朵"},
	{13, "T五段攻击(帖拉所伊朵)", psSpecialSkillCost, []int{304}, "仅限帖拉所伊朵"},
	{151, "T不防守战法2(帖拉所伊朵)", psSpecialSkillCost, []int{304}, "仅限帖拉所伊朵"},
	// 以下三项的对象照官方（用户 2026-11-28 提供的考据）：
	// 落马术：火鸡系七只（火鸡、克克洛斯、霍尔克、奇宝、格里兰、摩里、瑞里西尔）与吉比；塔斯夫是天生自带、不在可学名单。
	// 狂暴攻击：鲁比，以及来吉卡 / 商城的朵巴奈特（模板 979；野外抓的 811 不能学）。
	// 嗜血技：只有卡恩格登、卡恩米兹、卡恩法尔、卡恩修比（萨德、怀沃夫、巴肯的官方专属技不是它）。
	{210, "落马术(火鸡系/吉比)", psSpecialSkillCost, []int{291, 591, 680, 292, 558, 590, 592, 669, 293, 593, 294, 594, 807, 808, 625, 809, 910, 977}, "仅限火鸡系与吉比"},
	{541, "狂暴攻击(鲁比/朵巴奈特)", psSpecialSkillCost, []int{965, 979}, "仅限鲁比与商城的朵巴奈特"},
	{503, "嗜血技(卡恩系)", psSpecialSkillCost, []int{624, 957, 98, 958, 1136, 959, 960}, "仅限卡恩格登/卡恩米兹/卡恩法尔/卡恩修比"},
}

// psTrainCommonIDs 培育大师教的普通技能（用户 2026-11-30 定：「加入所有非特殊技能的学习，收石币就好，可以给所有宠物学习」，
// 范围他选的是「原版村店卖的 31 个」）：原版各村宠物技能店（npc 参数 pet_skill，共 26 家）卖过的全部技能，加上渔村饲育员单机补卖的那批
// （psPetShopExtraSkills），一共 31 个，照技能编号排。渔村饲育员照旧卖，两边价钱一样。
var psTrainCommonIDs = []int{0, 1, 2, 3, 10, 11, 20, 30, 31, 40, 50, 51, 60, 61, 80, 90, 100, 110, 120, 130, 150, 200, 201, 506, 540, 542, 543, 619, 620, 621, 626}

// psTrainCommonSkills 普通技能的价目（石币）：渔村饲育员补卖的照它的价（psPetShopExtraSkills），其余照技能表的原价（原版店 = 原价 × 各店倍率，这里取 1 倍）。
// 「修复」原版表价就是 0，照原版不收钱。
func (w *World) psTrainCommonSkills() []psSkillOffer {
	out := make([]psSkillOffer, 0, len(psTrainCommonIDs))
	for _, id := range psTrainCommonIDs {
		s := w.game.Battle.Skills[id]
		if s == nil {
			continue
		}
		price := s.Price
		for _, ex := range psPetShopExtraSkills {
			if ex.SkillID == id {
				price = ex.Price
			}
		}
		out = append(out, psSkillOffer{SkillID: id, Label: s.Name, Price: price})
	}
	return out
}

// 常规宠技大全已删（2026-11-27 用户定：常规宠技统一在渔村宠物店 2003 的饲育员学，缺的技能补进那位 NPC 的清单，见 petskillshop.go psPetShopExtraSkills）。

// psEssenceSkillOffer 限定 T 技价目表里的那一项。
func psEssenceSkillOffer(sid int) (essenceSkillOffer, bool) {
	for _, of := range psEssenceSpecialSkills {
		if of.SkillID == sid {
			return of, true
		}
	}
	return essenceSkillOffer{}, false
}

// pendingSkillLearn 宠技满栏时等玩家选要覆盖哪一格；Cost 是这次学习要付的（精华技收精华 + 手续费，村技收石币）。
type pendingSkillLearn struct {
	PetSlot int
	SkillID int
	Cost    psCost
	Label   string
}

func (w *World) openSkillOverwritePicker(p, n *entity, pt *Pet, pend pendingSkillLearn) {
	w.openSkillSlotList(p, n, pt, pend)
}

// handleSkillOverwritePick 技能栏满时选好要换掉哪一格：先预览（换掉什么、学到什么、花多少）再确认。
// 预览按「取消」回到这份格位选单，所以 pendingSk 等成交了才清掉。
func (w *World) handleSkillOverwritePick(p *entity, idx int) {
	pend := p.pendingSk
	if pend == nil {
		return
	}
	if pend.PetSlot < 0 || pend.PetSlot >= len(p.pets.Pets) || p.pets.Pets[pend.PetSlot] == nil {
		p.pendingSk = nil
		w.sysMsg(p, "目标宠物状态已变更，请重新操作。", colorRed)
		return
	}
	pt := p.pets.Pets[pend.PetSlot]
	limit := max(1, min(len(pt.Skills), pt.Slot))
	if idx < 1 || idx > limit {
		return
	}
	pd := *pend
	w.psOffer(p, func([]int) psDealPlan { return w.planLearnSkill(p, pd, pt, idx-1, true) })
}

// planLearnSkill 宠物学技能（精华限定技或石币村技）：slot 是要放的格位，overwrite 表示换掉那一格原有的技能。
func (w *World) planLearnSkill(p *entity, pend pendingSkillLearn, pt *Pet, slot int, overwrite bool) psDealPlan {
	if pend.PetSlot < 0 || pend.PetSlot >= len(p.pets.Pets) || p.pets.Pets[pend.PetSlot] != pt {
		return psDealFail(w, p, "目标宠物状态已变更，请重新操作。")
	}
	limit := max(1, min(len(pt.Skills), pt.Slot))
	if slot < 0 || slot >= limit {
		return psDealFail(w, p, "目标宠物状态已变更，请重新操作。")
	}
	if slices.Contains(pt.Skills[:limit], pend.SkillID) {
		return psDealFail(w, p, fmt.Sprintf("「%s」已经学会此技能了！", pt.displayName()))
	}
	if of, ok := psEssenceSkillOffer(pend.SkillID); ok && pend.Cost.Essence > 0 && !slices.Contains(of.AllowedTemps, pt.TempNo) {
		// 限定 T 技成交前再核对一次物种（预览与确定都走这里），不该学的宠物学不了
		return psDealFail(w, p, fmt.Sprintf("【宠物限定限制】「%s」不可学习此技能（%s）！", pt.displayName(), of.SpeciesDesc))
	}
	if msg := w.psPayProblem(p, pend.Cost, fmt.Sprintf("学习【%s】", pend.Label)); msg != "" {
		return psDealFail(w, p, msg)
	}
	oldName := "空位"
	if sid := pt.Skills[slot]; sid >= 0 {
		if old := w.game.Battle.Skills[sid]; old != nil {
			oldName = old.Name
		}
	}
	d := &psDeal{Key: "learnskill", Title: fmt.Sprintf("【学技能】%s", pend.Label), Ask: fmt.Sprintf("确定要让「%s」学【%s】吗？", pt.displayName(), pend.Label), Pay: pend.Cost,
		Notes: []string{fmt.Sprintf("学的宠物：#%d %s%s", pend.PetSlot+1, psPetBrief(pt), psPetTag(p, pend.PetSlot))}}
	if overwrite {
		d.Key = "learnskill_replace"
		d.Ask = fmt.Sprintf("确定要让「%s」用【%s】换掉第 %d 格的「%s」吗？", pt.displayName(), pend.Label, slot+1, oldName)
		d.Get = []string{fmt.Sprintf("第%d格「%s」换成【%s】", slot+1, oldName, pend.Label)}
		d.Notes = append(d.Notes, "被换掉的技能要再学得再花钱")
	} else {
		d.Get = []string{fmt.Sprintf("学会【%s】（第%d格）", pend.Label, slot+1)}
	}
	d.Exec = func() {
		if sk := p.pendingSk; sk != nil && sk.PetSlot == pend.PetSlot && sk.SkillID == pend.SkillID {
			p.pendingSk = nil
		}
		pt.Skills[slot] = pend.SkillID
		fee := w.psPay(p, pend.Cost)
		w.petsChanged(p)
		switch {
		case pend.Cost.Essence > 0 && overwrite:
			w.sysMsg(p, fmt.Sprintf("【限定特技习得】消耗 %d 精华 + %d 石币，「%s」以【%s】替换了第 %d 格的「%s」（余 %d 精）！",
				pend.Cost.Essence, fee, pt.displayName(), pend.Label, slot+1, oldName, w.getEssence(p)), colorYellow)
		case pend.Cost.Essence > 0:
			w.sysMsg(p, fmt.Sprintf("【限定特技习得】消耗 %d 精华 + %d 石币，「%s」学会【%s】（第 %d 格，余 %d 精）！",
				pend.Cost.Essence, fee, pt.displayName(), pend.Label, slot+1, w.getEssence(p)), colorYellow)
		case overwrite:
			w.sysMsg(p, fmt.Sprintf("花费 %d 石币，「%s」以【%s】替换了第 %d 格的「%s」！",
				pend.Cost.Gold, pt.displayName(), pend.Label, slot+1, oldName), colorYellow)
		default:
			w.sysMsg(p, fmt.Sprintf("花费 %d 石币，「%s」学会常规技【%s】（第 %d 格）！", pend.Cost.Gold, pt.displayName(), pend.Label, slot+1), colorYellow)
		}
	}
	return psDealPlan{Deal: d}
}

// psLearnOrPickSlot 已经查过能学（宠物对、没学过、付得起）：有空格就预览学在第一个空格，满了先选要换掉哪一格。
func (w *World) psLearnOrPickSlot(p, n *entity, pt *Pet, pend pendingSkillLearn) {
	limit := max(1, min(len(pt.Skills), pt.Slot))
	slot := -1
	for i := 0; i < limit; i++ {
		if pt.Skills[i] < 0 {
			slot = i
			break
		}
	}
	if slot < 0 {
		w.openSkillOverwritePicker(p, n, pt, pend)
		return
	}
	w.psOffer(p, func([]int) psDealPlan { return w.planLearnSkill(p, pend, pt, slot, false) })
}

// psEssenceMMOffer 玛蕾菲雅精华专柜的一项（选单文字与成交都读这张表）。
type psEssenceMMOffer struct {
	Name  string // 选单上的短名
	Desc  string // 成交讯息里的全名
	CostE int
	Lv    int
	Alloc [4]int
}

// 表 B MM 精华专柜（已移除非原版虚拟四灵石补给包）
// 2026-11-29 用户定：原来叫「全满石毕业」的那只其实是合计 150（38/38/37/37），不是真满石——改名「普通玛蕾菲雅」、卖 150 精华；
// 另加一只四项各 50（合计 200）的真满石，叫「满石玛蕾菲雅」、卖 200 精华。评级里 1 转的线是照四项各 50 排的。
// 2026-11-30 用户定降价：四只单项的（他叫「残缺的」）各 50 精华，普通的 100 精华，满石的照旧 200 精华。
var psEssenceMMOffers = []psEssenceMMOffer{
	{"Lv1零石玛蕾菲雅", "Lv.1 零石头玛蕾菲雅", 40, 1, [4]int{25, 25, 25, 25}},
	{"Lv79体满单项玛蕾菲雅", "Lv.79 体满单项玛蕾菲雅(单40)", 50, 79, [4]int{40, 25, 25, 25}},
	{"Lv79攻满单项玛蕾菲雅", "Lv.79 攻满单项玛蕾菲雅(单40)", 50, 79, [4]int{25, 40, 25, 25}},
	{"Lv79防满单项玛蕾菲雅", "Lv.79 防满单项玛蕾菲雅(单40)", 50, 79, [4]int{25, 25, 40, 25}},
	{"Lv79敏满单项玛蕾菲雅", "Lv.79 敏满单项玛蕾菲雅(单40)", 50, 79, [4]int{25, 25, 25, 40}},
	{"Lv79普通玛蕾菲雅", "Lv.79 普通玛蕾菲雅(合计150)", 100, 79, [4]int{38, 38, 37, 37}},
	{"Lv79满石玛蕾菲雅", "Lv.79 满石玛蕾菲雅(四项各50)", 200, 79, [4]int{50, 50, 50, 50}},
}

func (w *World) openEssenceMMShop(p, n *entity) {
	w.openEssenceMMList(p, n)
}

func (w *World) handleEssenceMMShop(p *entity, idx int) {
	if idx < 1 || idx > len(psEssenceMMOffers) {
		return
	}
	of := psEssenceMMOffers[idx-1]
	w.psOffer(p, func([]int) psDealPlan { return w.planEssenceMM(p, of) })
}

func (w *World) planEssenceMM(p *entity, of psEssenceMMOffer) psDealPlan {
	cost := psCost{Essence: of.CostE, Pets: 1}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("兑换「%s」", of.Desc)); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "essenceMM", Title: "【玛蕾菲雅精华专柜】" + of.Name, Ask: fmt.Sprintf("确定要兑换「%s」吗？", of.Name), Pay: cost,
		GetPets: []psDealGetPet{{Sprite: w.enemySprite(psEssenceMMEnemy), Name: of.Name, Info: "资质固定：" + petAllocText(of.Alloc)}},
		Exec: func() {
			mm := w.createAuthenticPet(psEssenceMMEnemy, p.char.ID, false)
			if mm == nil {
				return
			}
			mm.Alloc = of.Alloc
			if tmp := w.game.Battle.Temps[mm.TempNo]; tmp != nil {
				mm.Vital, mm.Str, mm.Tgh, mm.Dex = tmp.InitNum*of.Alloc[0], tmp.InitNum*of.Alloc[1], tmp.InitNum*of.Alloc[2], tmp.InitNum*of.Alloc[3]
				mm.Born = &[4]int{mm.Vital, mm.Str, mm.Tgh, mm.Dex}
				for mm.Level < of.Lv {
					mm.Level++
					w.petLevelUp(mm)
				}
				mm.HP = w.petMaxHP(mm)
			}
			slot := w.addPet(p, mm)
			fee := w.psPay(p, cost)
			w.petsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【精华兑换】消耗 %d 精华 + %d 石币，获得【%s】（%s，第 %d 格，余 %d 精）！",
				of.CostE, fee, of.Desc, petAllocText(mm.Alloc), slot+1, w.getEssence(p)), colorYellow)
		}}}
}

// ---------------- 5. 骑乘证终极铁律：全员交出 1 只对应宠物的【1转 Lv.140 本体】（成长无要求，0精华0点券） ----------------

type psRideCertV2Def struct {
	Bit       int
	MinEra    int
	ReqTempNo int    // 要交的本体的宠物模板号（不是 enemy 编号）
	Name      string // 正式名字（选单、提示、交易单都只用它，不写俗称）
	Label     string // 选单的一行，由 Ver + Name 组出来（init），别手填
	ReqTrans  int    // 人物至少要几转才能学（原版帖拉所伊朵要五转）
	Ver       string // 版本标签：[2.5]、[4.0]、[8.0通]……
}

// psAllRideCertsV2 骑乘证清单：按版本从早到晚排（同版本照位元）。要补骑宠就照格式加一行 {位元, 纪元, 模板号, 正式名字, "", 人物转数, 版本}，
// 位元要用原版 lua 骑乘表（gamedata/ride/familyridefunction.lua 的 petlist / Pointpetlist）里那只宠物本来的位元，mountSprite 才查得到合成图。
// 4.0 九大家族的七种（位元 1–7）照 2026-11-27 考据报告（reports/考据_4.0家族骑宠_2026-11-27.md）补上。
var psAllRideCertsV2 = []psRideCertV2Def{
	// 左迪洛斯、巴朵兰恩原版 2.0～2.5 就能骑；帖拉所伊朵原版 4.0 才能骑，而且人物要五转
	{8, Era25, 302, "左迪洛斯", "", 0, "2.5"},
	{9, Era25, 303, "巴朵兰恩", "", 0, "2.5"},
	{0, Era40, 304, "帖拉所伊朵", "", 5, "4.0"},
	{1, Era40, 264, "玛恩摩洛斯", "", 0, "4.0"},
	{2, Era40, 274, "朵拉比斯", "", 0, "4.0"},
	{3, Era40, 71, "拉奇鲁哥", "", 0, "4.0"},
	{4, Era40, 92, "扬奇洛斯", "", 0, "4.0"},
	{5, Era40, 81, "卡达鲁卡斯", "", 0, "4.0"},
	{6, Era40, 234, "卡卡金宝", "", 0, "4.0"},
	{7, Era40, 144, "格尔格", "", 0, "4.0"},
	// 斑尼迪克、罗多克雷、史卡鲁：用户 2026-11-28 定，骑乘资格都挪到 8.0（官方华义原版 8.0 才有罗多克雷、史卡鲁）
	// 斑尼迪克、白虎的骑乘证（用户 2026-12-01 定：这几只宠物「放到现在」，证也跟着放到 3.0-4.0；原来排在 8.0 / 8.0 通关）
	{13, Era40, 812, "斑尼迪克", "", 0, "4.0"},
	{rideBitBaihu, Era40, 777, "佩露夏", "", 0, "4.0"},
	{11, Era80, 1095, "罗多克雷", "", 0, "8.0"},
	{10, Era80, 1110, "史卡鲁", "", 0, "8.0"},
	// 青龙、朱雀、玄武：用户 2026-12-02 定「四圣兽都留着，但骑资质只有白虎」，这三张证回到 8.0 通关（封顶之后，货架与骑宠资质窗口都不列）
	{rideBitQinglong, rideSacredEra, 918, "凯恩", "", 0, "8.0通"},
	{rideBitZhuque, rideSacredEra, 933, "菲奇亚", "", 0, "8.0通"},
	{rideBitXuanwu, rideSacredEra, 1140, "美拉", "", 0, "8.0通"},
}

func init() {
	for i := range psAllRideCertsV2 {
		r := &psAllRideCertsV2[i]
		r.Label = fmt.Sprintf("[%s]%s证(1转140)", r.Ver, r.Name)
	}
}

func (w *World) handleRideCertV2(p, n *entity, button, idx int) {
	if idx < 1 || idx > len(psAllRideCertsV2) {
		return
	}
	r := psAllRideCertsV2[idx-1]
	if w.getEra(p) < r.MinEra {
		w.sysMsg(p, fmt.Sprintf("【版本门禁】「%s」骑乘证%s！", r.Name, eraGateText(r.MinEra)), colorRed)
		return
	}
	if p.pets.Licence[0]&(1<<r.Bit) != 0 {
		w.sysMsg(p, fmt.Sprintf("你已经掌握【%s】的骑乘资格了！", r.Name), colorYellow)
		return
	}
	if p.char.Trans < r.ReqTrans {
		w.sysMsg(p, fmt.Sprintf("【%s】骑乘资格需要人物 %d 转以上（当前 %d 转）！", r.Name, r.ReqTrans, p.char.Trans), colorRed)
		return
	}
	w.psOffer(p, func(picks []int) psDealPlan { return w.planRideCert(p, r, picks) })
}

// rideCertNotes 骑乘证预览的说明：人物转数条件（选单那一行可能写不下）与「不收钱」。
func rideCertNotes(r psRideCertV2Def) []string {
	notes := []string{}
	if r.ReqTrans > 0 {
		notes = append(notes, fmt.Sprintf("条件：人物 %d 转以上（已符合）", r.ReqTrans))
	}
	return append(notes, "不收点券、精华、石币")
}

// planRideCert 骑乘证：交 1 只对应模板的 1转 Lv.140 本体（成长无要求，0 点券 0 精华，红线 3）。
// 出战、骑乘、送信中、家族守护兽都不能交；符合的有好几只就让玩家挑。
func (w *World) planRideCert(p *entity, r psRideCertV2Def, picks []int) psDealPlan {
	if w.getEra(p) < r.MinEra {
		return psDealFail(w, p, fmt.Sprintf("【版本门禁】「%s」骑乘证%s！", r.Name, eraGateText(r.MinEra)))
	}
	if p.pets.Licence[0]&(1<<r.Bit) != 0 {
		msg := fmt.Sprintf("你已经掌握【%s】的骑乘资格了！", r.Name)
		return psDealPlan{Msg: msg, Fail: func() { w.sysMsg(p, msg, colorYellow) }}
	}
	if p.char.Trans < r.ReqTrans {
		return psDealFail(w, p, fmt.Sprintf("【%s】骑乘资格需要人物 %d 转以上（当前 %d 转）！", r.Name, r.ReqTrans, p.char.Trans))
	}
	isBody := func(pt *Pet) bool { return pt.TempNo == r.ReqTempNo && pt.Trans >= 1 && pt.Level >= 140 }
	cands, busy := psSacrificeCands(p, isBody)
	slot, pick, fail := w.psChooseSacrifice(p, picks, 0, cands, busy, fmt.Sprintf("交哪只%s(1转140)", r.Name),
		fmt.Sprintf("解锁【%s】骑乘资格，需交出 1 只【1转 Lv.140 满级】的 %s（成长无要求，不能出战、骑乘、送信中或当家族守护兽，0点券0精华）！", r.Name, r.Name))
	if pick != nil {
		pick.Ok, pick.Need = isBody, fmt.Sprintf("1 转 Lv140 的%s", r.Name)
	}
	if fail != nil || pick != nil {
		return psDealPlan{Pick: pick, Fail: fail}
	}
	return psDealPlan{Deal: &psDeal{Key: "ridecert", Title: fmt.Sprintf("【骑乘证】%s", r.Name), Ask: fmt.Sprintf("确定要换「%s骑乘证」吗？", r.Name), Pets: []int{slot},
		Get:   []string{fmt.Sprintf("【%s】永久骑乘资格", r.Name)},
		Notes: rideCertNotes(r),
		Exec: func() {
			sac, why := w.psTakePet(p, slot)
			if sac == nil {
				w.sysMsg(p, why, colorRed)
				return
			}
			p.pets.Licence[0] |= 1 << r.Bit
			w.petsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【骑乘资格解锁！】交出 1转140「%s」，永久掌握【%s】骑乘资格（0精华 0点券）！", sac.displayName(), r.Name), colorYellow)
		}}}
}

// ---------------- 6. 道具第 1 类：6 位分版本任务道具行商（声望购买 + 终极主线禁卖红线 + 大礼包） ----------------

// psMareNecklaceItem 玛蕾菲雅喜欢的项链（任务里愿藏的祖母给的那条，ITEM_petFollow，参数 80）。
const psMareNecklaceItem = 19624

type psQuestPackOffer struct {
	Label    string
	CostFame int
	Items    []int // 1 件或多件（多件自动打包为 1 格大礼包，拆包时校验背包空位！）
}

type psQuestMerchantDef struct {
	FnName string
	Name   string
	MinEra int
	Ver    string
	X, Y   int
	Sprite int
	Offers []psQuestPackOffer
}

// 严格遵守终极主线红线：严禁上架玛蕾菲雅灵石、精灵王戒指、魔界之门碎片等核心终极任务品！
var psQuestMerchants = []psQuestMerchantDef{
	{
		FnName: "PSQuestShop182", Name: "1.82-2.0任务行商", MinEra: Era25, Ver: "1.82-2.0", X: 12, Y: 33, Sprite: 16010,
		Offers: []psQuestPackOffer{
			// 不可思议的贝壳：萨姆吉尔线（黑乌力）要它，但原版弥生任务在记录点渔村 / 加加时会把贝壳交掉；用户 2026-11-26 决定在 24H 大厅免费领
			{"不可思议的贝壳(萨姆吉尔) 免费", 0, []int{2414}},
			// 遇敌石（encounteritems.go）：只用来遇到英雄岛后传的 Lv120 宠物，交任务不算（名字不含「圣石」，脚本不会当成真的圣石）；
			// 2026-11-28 用户定：免费，排在贝壳后面
			{"岳之遇敌石(奥卡洛斯) 免费", 0, []int{29920}},
			{"涛之遇敌石(布林帖斯) 免费", 0, []int{29921}},
			{"岚之遇敌石(加美) 免费", 0, []int{29922}},
			{"仙尼亚的花(吉鲁/支线) 10声望", 10, []int{2415}},
			{"海底通路通行证 10声望", 10, []int{2422}},
			{"采矿工作许可证(石龟洞) 10声望", 10, []int{18566}},
			{"四色勾玉大礼包 20声望", 20, []int{2528, 2529, 2530, 2531}},
			{"1.82经典任务石三件礼包 20声望", 20, []int{1437, 1438, 1441}},
			// 2.0 四圣石任务的三支部队通行证（原来错放在 4.0 档）
			{"泰坦部队通行证(四圣石) 15声望", 15, []int{18553}},
			{"米兰达部队通行证(四圣石) 15声望", 15, []int{18554}},
		},
	},
	{
		FnName: "PSQuestShop25", Name: "2.5任务行商", MinEra: Era25, Ver: "2.5", X: 15, Y: 33, Sprite: 16722,
		Offers: []psQuestPackOffer{
			// 玛蕾菲雅喜欢的项链（19624，资料里叫「项链」）：愿藏的祖母给玛蕾菲雅时一起给的，丢了就拿不回来；
			// 2026-11-28 用户定：2.5 任务行商免费领。拿到的就是任务里给的那一条（不加「任务专用」标记，能照常对玛蕾菲雅溜宠，petfollow.go）
			{"玛蕾菲雅喜欢的项链(精灵王) 免费", 0, []int{psMareNecklaceItem}},
			{"豪华船生鱼片(巴朵兰恩料理) 10声望", 10, []int{12808}},
			{"巴朵兰恩料理三件礼包 25声望", 25, []int{12808, 12807, 12596}},
			{"基础支线料理五件礼包 20声望", 20, []int{12581, 12630, 12646, 12799, 12928}},
			{"柯奥蔬菜支线四件礼包 15声望", 15, []int{12093, 12097, 12105, 12109}},
			// 仪之兜是成人礼的奖励，不卖；采石场钥匙是 2.5 黄金羚羊任务用的（原来错放在 5.0/6.0 档）
			// 原来这包还带 20218，那是 4.0 讦谯龙任务的「柯奥海底隧道通行指南」（艾蜜掉的、带着才在海底 2 楼遇到下一站的艾蜜），
			// 买了能跳过前两站；全仓库没有别的任务或脚本用它，应是误填，2026-11-27 拿掉，包名也改回只有奇努伊通行证
			{"奇努伊的通行证 15声望", 15, []int{2550}},
			{"采石场的钥匙(黄金羚羊) 15声望", 15, []int{2549}},
		},
	},
	{
		// 园长通行证、金飞机票会跳过任务步骤（机票还和快捷传送重复），下架；只留托运行李和推荐函。
		// 打工少年的推荐函(19696) 是金飞任务开头的门票（霍特雷敦助手 eden81_5w 放行、霍特雷敦 eden81_2 换捕捉飞龙证明书），
		// 原版没有 NPC 发，用户 2026-11-26 决定恢复在这里卖；后面抓飞龙、金刚阵、PC团老大照样要自己做
		FnName: "PSQuestShop30", Name: "3.0任务行商", MinEra: Era30, Ver: "3.0", X: 18, Y: 33, Sprite: 16425,
		Offers: []psQuestPackOffer{
			// 圣兽之鳞：水城爱情故事 A/B 要用，原本只在合成素材行商 4.0 档卖、3.0 只能靠千分之四掉落；用户 2026-11-27 决定 3.0 直接在这里卖
			{"圣兽之鳞(水城爱情故事) 5声望", 5, []int{13085}},
			{"伊甸托运行李三件礼包 20声望", 20, []int{1537, 1538, 1539}},
			{"打工少年的推荐函(金飞任务) 10声望", 10, []int{19696}},
		},
	},
	{
		FnName: "PSQuestShop40", Name: "4.0任务行商", MinEra: Era40, Ver: "4.0", X: 21, Y: 33, Sprite: 16186,
		Offers: []psQuestPackOffer{
			{"吉宝山通行证 15声望", 15, []int{1720}},
			{"药师信物A~D四件大礼包 30声望", 30, []int{1497, 1592, 1593, 1594}},
		},
	},
	{
		FnName: "PSQuestShop56", Name: "5.0/6.0任务行商", MinEra: Era50, Ver: "5.0/6.0", X: 14, Y: 38, Sprite: 16041,
		Offers: []psQuestPackOffer{
			{"珊瑚三色采集礼包 20声望", 20, []int{1724, 1725, 1726}},
			{"珍珠采集物资 10声望", 10, []int{20241}},
			{"修好的钥匙(海贼支线) 20声望", 20, []int{1838}},
			{"圣火火把 15声望", 15, []int{20173}},
		},
	},
	{
		FnName: "PSQuestShop70", Name: "7.0任务行商", MinEra: Era70, Ver: "7.0", X: 18, Y: 38, Sprite: 16093,
		Offers: []psQuestPackOffer{
			{"指引地图与兽皮卷礼包 15声望", 15, []int{2785, 19759}},
			{"稀少龙骨与化石礼包 25声望", 25, []int{13076, 11829}},
			{"通过证明石五件大礼包 35声望", 35, []int{1484, 1485, 1486, 1487, 1488}},
		},
	},
	{
		FnName: "PSQuestShop80", Name: "8.0任务行商", MinEra: Era80, Ver: "8.0", X: 22, Y: 38, Sprite: 16036,
		Offers: []psQuestPackOffer{
			{"失落支线探索钥匙包 25声望", 25, []int{1852, 18561}},
			{"龙骨粉末与宝箱物资包 30声望", 30, []int{1586, 1622, 1852}},
		},
	},
}

// psQuestPetOffer 任务行商清单末尾的宠物行：免费领一只 1 级宠物（敌人编号），每个角色每种只能领一只。
type psQuestPetOffer struct {
	Name  string
	EID   int
	Quest string // 哪个任务要用
}

// psQuestPets 各任务行商另外送的宠物（按行商的 FnName）。
// 四村长老宠（用户 2026-11-30 定：未来任务要用的宠物，免费放在对应的 24H 任务行商）：第 6 转要交一只转生过 2 次的长老宠
// （transElderPets），第 6 转的前置是 8.0 的雷尔任务，所以放 8.0 任务行商。
// 1 级的官方只在建号时按出生村送一只（原版 CHAR_createNewChar：敌人编号 = 出生村 + 1，资料里叫「初期拥有的……」），本游戏建号不送。
var psQuestPets = map[string][]psQuestPetOffer{
	"PSQuestShop80": {
		{"乌力乌力", 1, "第六转（要转生过 2 次）"},
		{"凯比", 2, "第六转（要转生过 2 次）"},
		{"克克尔", 3, "第六转（要转生过 2 次）"},
		{"威伯", 4, "第六转（要转生过 2 次）"},
	},
}

// questShopPetTaken 这个角色领过任务行商的这只宠物没有（单机 KV ps_qpet:<角色>:<敌人编号>）。
func (w *World) questShopPetTaken(p *entity, eid int) bool {
	v, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_qpet:%d:%d", p.char.ID, eid))
	return err == nil && v == "1"
}

// questShopPet 任务行商里领一只 1 级宠物：免费，每个角色每种一只；照官方规则生成（不偏极品）。
func (w *World) questShopPet(p *entity, m psQuestMerchantDef, of psQuestPetOffer) {
	switch {
	case w.game.Battle == nil:
		w.sysMsg(p, "这只宠物暂时领不了。", colorRed)
		return
	case w.questShopPetTaken(p, of.EID):
		w.sysMsg(p, fmt.Sprintf("【%s】「%s」你已经领过了，每个角色只能领一只。", m.Name, of.Name), colorRed)
		return
	case p.pets.free() < 0:
		w.sysMsg(p, "宠物栏满了，请先空出 1 格！", colorRed)
		return
	}
	pet := w.createAuthenticPet(of.EID, p.char.ID, false)
	if pet == nil || w.addPet(p, pet) < 0 {
		w.sysMsg(p, "这只宠物暂时领不了。", colorRed)
		return
	}
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_qpet:%d:%d", p.char.ID, of.EID), "1")
	w.recordPokedex(p, pet)
	w.petsChanged(p)
	w.sysMsg(p, fmt.Sprintf("【%s】领到 1 级的「%s」，在宠物栏里。", m.Name, of.Name), colorYellow)
}

func (w *World) tryTalkQuestMerchant(p, n *entity) bool {
	for mi, m := range psQuestMerchants {
		if n.npc.Function != m.FnName {
			continue
		}
		if w.getEra(p) < m.MinEra {
			w.sysMsg(p, fmt.Sprintf("【%s】我现在还卖不了你东西。", m.Name), colorRed)
			return true
		}
		p.boxPage = mi
		rows := make([]psShopRow, 0, len(m.Offers))
		for _, of := range m.Offers {
			r := psShopRow{name: psBareName(of.Label), fame: of.CostFame}
			lines := []string{w.psVerLine(p, m.MinEra)}
			if len(of.Items) > 1 {
				r.itemID = packGiftShellID
				lines = append(lines, fmt.Sprintf("内含 %d 件，双击拆开，要留够空位。", len(of.Items)))
			} else if len(of.Items) == 1 {
				r.itemID = of.Items[0]
				if def := w.game.Items[r.itemID]; def != nil {
					lines = append(lines, psSquash(def.Memo))
				}
				if r.itemID == psMareNecklaceItem {
					lines = []string{lines[0], "对宠物使用，让它跟着你走。"}
				}
				// 括号里写的是用这件道具的任务名（遇敌石括号里写的是别的，说明里已经有了）
				if note := psNoteOf(of.Label); note != "" && !isEncounterOnlyItem(r.itemID) {
					lines = append(lines, "任务："+note)
				}
			}
			r.info = psInfo(lines...)
			rows = append(rows, r)
		}
		for _, pt := range psQuestPets[m.FnName] { // 宠物行排在道具后面
			r := psShopRow{name: pt.Name, max: 1}
			take := "1 级宠物，免费，每个角色只能领一只。"
			if w.questShopPetTaken(p, pt.EID) {
				r.sealed, take = true, "你已经领过了。"
			}
			r.info = psInfo(w.psVerLine(p, m.MinEra), take, "任务："+pt.Quest)
			rows = append(rows, r)
		}
		w.psShopTableSend(p, n, psSeqQuestShop, m.Name, fmt.Sprintf("身上 %d 声望", p.char.Fame/100), "任务要用的道具，用声望换。选一样，按「确定」。", rows)
		return true
	}
	return false
}

func (w *World) handleQuestShopReply(p *entity, idx int) {
	mi := p.boxPage
	if mi < 0 || mi >= len(psQuestMerchants) {
		return
	}
	m := psQuestMerchants[mi]
	if w.getEra(p) < m.MinEra {
		w.sysMsg(p, fmt.Sprintf("【%s】现在还卖不了你东西。", m.Name), colorRed)
		return
	}
	if pets := psQuestPets[m.FnName]; idx > len(m.Offers) && idx <= len(m.Offers)+len(pets) {
		w.questShopPet(p, m, pets[idx-len(m.Offers)-1])
		return
	}
	if idx < 1 || idx > len(m.Offers) {
		return
	}
	of := m.Offers[idx-1]
	cost := psCost{Fame: of.CostFame, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", psRowName(of.Label))) {
		return
	}
	// 单件直接给（标为 QUEST_NOSALE），多件自动封装为 1 格大礼包（拆包时严格校验空位）
	var it *Item
	if len(of.Items) == 1 {
		def := w.game.Items[of.Items[0]]
		if def == nil {
			w.sysMsg(p, "该任务道具暂不可用。", colorRed)
			return
		}
		it = w.newItem(def)
		if def.ID != psMareNecklaceItem { // 项链：和任务里给的一模一样，不加「任务专用」标记
			it.Arg = "QUEST_NOSALE"
			it.Memo = "任务专用(不可卖店)"
			if isEncounterOnlyItem(def.ID) {
				it.Memo = "" // 用道具表里"只能用来遇敌"的说明（对应哪只宠物）
			}
		}
	} else {
		it = w.makePackItem(of.Label, of.Items, true)
		if it == nil {
			w.sysMsg(p, "该礼包模板暂不可用。", colorRed)
			return
		}
	}
	if w.addItem(p.inv, it) < 0 {
		w.sysMsg(p, "道具栏已满，请先留出 1 个空位！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("【%s】消耗 %d 声望，购得「%s」（剩余声望 %d；多件礼包请留足空位后双击拆开）！",
		m.Name, of.CostFame, of.Label, p.char.Fame/100), colorYellow)
}

// ---------------- 7. 道具第 2 类：智慧之果 5 颗装大礼包（声望）、忠诚药（声望） & 精选深层羽毛 ----------------

type psFruitPackOffer struct {
	Label  string
	ItemID int
	Count  int
	Fame   int // 声望价（显示值）
}

// 智慧果（2026-11-27 用户定）：改由初级军需官用声望卖，只留四档，每档一包 5 个、每个 1 小时；中级点券商城不再卖。
// 四档都用另登记的自加道具（psFruitDefs，psshopitems.go）：原版的 1 小时道具（20577、20579、24144）名字叫「智慧之果1」「智慧之果2」，
// 看不出倍数（5 倍与 1.5 倍还同名）、又不能改名；3 倍原版只有 6 小时的（24148），本来就是照它登记的 1 小时版本。
var psFruitPacks = []psFruitPackOffer{
	{"1.5倍智慧果×5礼包(1h) 100声望", psFruit15x1h, 5, 100},
	{"2倍智慧果×5礼包(1h) 200声望", psFruit2x1h, 5, 200},
	{"3倍智慧果×5礼包(1h) 300声望", psFruit3x1h, 5, 300},
	{"5倍智慧果×5礼包(1h) 500声望", psFruit5x1h, 5, 500},
}

func (w *World) fruitPackRows(p *entity) []psShopRow {
	rows := make([]psShopRow, 0, len(psFruitPacks))
	for _, f := range psFruitPacks {
		rows = append(rows, psShopRow{name: psBareName(f.Label), itemID: packGiftShellID, fame: f.Fame,
			info: psInfo(w.psVerLine(p, Era25), fmt.Sprintf("内含 %d 颗，每颗 1 小时。", f.Count))})
	}
	return rows
}

func (w *World) handleFruitPackBuy(p *entity, idx int) {
	if idx < 1 || idx > len(psFruitPacks) {
		return
	}
	of := psFruitPacks[idx-1]
	cost := psCost{Fame: of.Fame, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买【%s】", psRowName(of.Label))) {
		return
	}
	ids := make([]int, of.Count)
	for i := range ids {
		ids[i] = of.ItemID
	}
	pack := w.makePackItem(of.Label, ids, false)
	if pack == nil {
		w.sysMsg(p, "该智慧果大礼包暂不可用。", colorRed)
		return
	}
	if w.addItem(p.inv, pack) < 0 {
		w.sysMsg(p, "道具栏已满，请先留出 1 个空位存放大礼包！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %d 声望购得【%s】（剩余声望 %d），留足 4 格空位后双击拆包！", of.Fame, psRowName(of.Label), p.char.Fame/100), colorYellow)
}

// 忠诚药（2026-11-27 用户定，取代培育大师的「全宠恢复忠诚」）：卖原版现成的两种道具，双击对宠物用（ITEM_useRecovery「忠」）。
type psLoyaltyOffer struct {
	ItemID int
	Fame   int
}

var psLoyaltyOffers = []psLoyaltyOffer{
	{20176, 50}, // 忠诚之心：忠诚 +50（原版资料「忠50」）
	{1625, 10},  // 叛逆之心：忠诚 −20（原版资料「忠-20」）
}

func (w *World) loyaltyRows(p *entity) []psShopRow {
	rows := make([]psShopRow, 0, len(psLoyaltyOffers))
	for _, of := range psLoyaltyOffers {
		r := psShopRow{itemID: of.ItemID, fame: of.Fame}
		if def := w.game.Items[of.ItemID]; def != nil {
			r.name = def.Name
			r.info = psInfo(w.psVerLine(p, Era25), psSquash(def.Memo))
		}
		rows = append(rows, r)
	}
	return rows
}

func (w *World) handleLoyaltyBuy(p *entity, idx int) {
	if idx < 1 || idx > len(psLoyaltyOffers) {
		return
	}
	of := psLoyaltyOffers[idx-1]
	def := w.game.Items[of.ItemID]
	if def == nil {
		w.sysMsg(p, "该道具暂不可用。", colorRed)
		return
	}
	cost := psCost{Fame: of.Fame, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", def.Name)) {
		return
	}
	if w.addItem(p.inv, w.newItem(def)) < 0 {
		w.sysMsg(p, "道具栏已满，请先留出 1 个空位！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %d 声望购得「%s」（剩余声望 %d），双击后选宠物使用。", of.Fame, def.Name, p.char.Fame/100), colorYellow)
}

// 钻石矿（道具 20236，说明写「钻石的原石」，做魔法钻戒抓斑尼迪克 / 嘎吱拉用；2026-11-28 用户定价；窗口里用道具本来的名字，和背包里看到的对得上）：初级军需官每颗收 200 声望加 100 万石币，
// 不另收手续费；3.0-4.0 纪元以后才出现（漆黑洞窟 19、20 层的遇敌是另一个来源，见 encount.txt）。
const (
	psDiamondOreItem = 20236
	psDiamondOreFame = 200
	psDiamondOreGold = 1000000
)

// diamondOreShown：晋级 3.0-4.0 纪元后初级军需官才卖钻石的原石。
func (w *World) diamondOreShown(p *entity) bool { return w.getEra(p) >= Era40 }

// diamondOreRows 钻石矿清单（只有一行）：3.0-4.0 之前照样摆出来，灰掉（说明区版本行写「未达到」），买不了。
func (w *World) diamondOreRows(p *entity) []psShopRow {
	def := w.game.Items[psDiamondOreItem]
	if def == nil {
		return nil
	}
	r := psShopRow{name: def.Name, itemID: psDiamondOreItem, fame: psDiamondOreFame, price: psDiamondOreGold,
		info: psInfo(w.psVerLine(p, Era40), psSquash(def.Memo)+"。做魔法钻戒要用。")}
	r.sealed = !w.diamondOreShown(p)
	return []psShopRow{r}
}

func (w *World) handleDiamondOreBuy(p *entity, idx int) {
	def := w.game.Items[psDiamondOreItem]
	if idx != 1 || def == nil {
		return
	}
	if !w.diamondOreShown(p) {
		w.sysMsg(p, fmt.Sprintf("【版本门禁】「%s」要晋级 3.0-4.0 纪元后才卖。", def.Name), colorRed)
		return
	}
	cost := psCost{Fame: psDiamondOreFame, Gold: psDiamondOreGold, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", def.Name)) {
		return
	}
	if w.addItem(p.inv, w.newItem(def)) < 0 {
		w.sysMsg(p, "道具栏已满，请先留出 1 个空位！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %d 声望、%s 石币购得「%s」（剩余声望 %d）。", psDiamondOreFame, psComma(psDiamondOreGold), def.Name, p.char.Fame/100), colorYellow)
}

// 经验之壶（expjar.go，2026-11-29 用户定：从 1.82-2.0 任务行商搬到初级军需官卖）：100 声望，不收石币；一个人只能有一件
// （道具栏或寄放处里已有就不卖）；个数窗最多选 1；说明用道具本身的说明。
const psExpPotFame = 100

func (w *World) expPotRows(p *entity) []psShopRow {
	def := w.game.Items[expPotItemID]
	if def == nil {
		return nil
	}
	return []psShopRow{{name: def.Name, itemID: expPotItemID, fame: psExpPotFame, max: 1,
		info: psInfo(w.psVerLine(p, Era25), psSquash(def.Memo))}}
}

func (w *World) handleExpPotBuy(p *entity, idx int) {
	def := w.game.Items[expPotItemID]
	if idx != 1 || def == nil {
		return
	}
	if w.hasExpPot(p) {
		w.sysMsg(p, fmt.Sprintf("「%s」一个人只能有一件，你的道具栏或寄放处里已经有了，不能再卖你。", def.Name), colorRed)
		return
	}
	cost := psCost{Fame: psExpPotFame, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", def.Name)) {
		return
	}
	if w.addItem(p.inv, w.newExpPotItem()) < 0 { // 存量记在 Uses，说明随存量变
		w.sysMsg(p, "道具栏已满，请先留出 1 个空位！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %d 声望购得「%s」（剩余声望 %d）。人物满级后多出的经验会存进去。", psExpPotFame, def.Name, p.char.Fame/100), colorYellow)
}

// 抓宠用的棍棒（用户 2026-11-30 定）：官方道具「贝诺美斯Lv4棍棒」（攻 +27，猛毒的精灵 Lv4：单体中毒、不耗气），
// 初级军需官照官方标价卖石币。抓不是 1 级的宠物（漆黑的守护兽等）要先把血压下去：强武器加骑宠一下就打死，
// 带耗气的毒雾又很快没气；换上这把，普攻弱、放毒不耗气。任务脚本抓宠前会检查身上有没有，没有就来这里买。
const psCapStickItem = 161

func (w *World) capStickRows(p *entity) []psShopRow {
	def := w.game.Items[psCapStickItem]
	if def == nil {
		return nil
	}
	return []psShopRow{{name: def.Name, itemID: psCapStickItem, price: def.Cost,
		info: psInfo(w.psVerLine(p, Era25), psSquash(def.Memo)+"。放毒不耗气，抓宠压血用。")}}
}

func (w *World) handleCapStickBuy(p *entity, idx int) {
	def := w.game.Items[psCapStickItem]
	if idx != 1 || def == nil {
		return
	}
	cost := psCost{Gold: def.Cost, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", def.Name)) {
		return
	}
	if w.addItem(p.inv, w.newItem(def)) < 0 {
		w.sysMsg(p, "道具栏已满，请先留出 1 个空位！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %s 石币购得「%s」。", psComma(def.Cost), def.Name), colorYellow)
}

// 精选深层羽毛（仅限高频重复前往且 ESC 无法直达点；必须亲脚走通到达 1 次后解锁购买）
type psDeepFeatherDef struct {
	Label  string
	Floor  int
	X, Y   int
	MinEra int
	Price  int
}

// 漆黑那一根（用户 2026-11-30 定）：原来送 18 楼 (25,25)，落在四面封死的一块地上出不来；改成直接送到地下 20 楼
// 精灵王面前（32021 的 (31,30)，精灵王在 (31,28)，面前隔一格；不经过 20 楼头目和殿门口的守门人，用户原话「羽毛直接到精灵王面前」），
// 50 万石币；要先自己跑到过精灵王殿一次（deepFeatherVisited）。任务脚本不用它（用户同日定：外挂照旧走进去，要用羽毛自己买）。
const (
	sikkokuKingFloor = 32021
	sikkokuKingX     = 31
	sikkokuKingY     = 30
	sikkokuOldFloor  = 32018 // 旧「漆黑18F羽毛」的目的地：手上还留着的旧羽毛用的时候改送新落点
)

var psDeepFeathers = []psDeepFeatherDef{
	{"漆黑20F羽毛 50万石", sikkokuKingFloor, sikkokuKingX, sikkokuKingY, Era25, 500000},
	{"英雄岛水雷羽 1.5万", 500, 215, 320, Era30, 15000},
	{"天空之岛羽毛 2.5万", 30691, 40, 40, Era25, 25000},
	{"伊甸深层羽毛 2万石", 700, 120, 120, Era30, 20000},
	{"失落迷宫羽毛 3万石", 60085, 30, 30, Era80, 30000},
}

// 精选深层羽毛按版本从早到晚排（2026-11-27 用户定，同版本维持原顺序）。
func init() {
	slices.SortStableFunc(psDeepFeathers, func(a, b psDeepFeatherDef) int { return a.MinEra - b.MinEra })
}

func (w *World) recordVisitedFloor(e *entity, floor int) {
	if e == nil || e.char.ID == 0 || floor <= 0 {
		return
	}
	// 只记录深层羽毛涉及的关键楼层，避免每次切图写库
	interesting := false
	for _, f := range psDeepFeathers {
		if f.Floor == floor || (f.Floor == 500 && floor >= 500 && floor <= 502) {
			interesting = true
			floor = f.Floor
			break
		}
	}
	if !interesting {
		return
	}
	visited := w.loadVisitedFloors(e)
	if visited[floor] {
		return
	}
	visited[floor] = true
	b, _ := json.Marshal(visited)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_visited:%d", e.char.ID), string(b))
}

func (w *World) loadVisitedFloors(e *entity) map[int]bool {
	out := map[int]bool{}
	if e == nil || e.char.ID == 0 {
		return out
	}
	if raw, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_visited:%d", e.char.ID)); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

// deepFeatherVisited 这根羽毛的目的地去过没有。漆黑那一根：精灵王殿只有打赢 20 楼头目才进得去；
// 人物转生过、或做过宠物转生（事件 71 进行中或已完成：petTransmigrate 转完记的是进行中）的一定到过精灵王面前，旧存档没有这一层的记录也算去过。
func deepFeatherVisited(p *entity, f psDeepFeatherDef, visited map[int]bool) bool {
	if visited[f.Floor] {
		return true
	}
	return f.Floor == sikkokuKingFloor && (p.char.Trans > 0 || p.eventNow(71) || p.eventDone(71))
}

func (w *World) deepFeatherRows(p *entity) []psShopRow {
	visited := w.loadVisitedFloors(p)
	rows := make([]psShopRow, 0, len(psDeepFeathers))
	for _, f := range psDeepFeathers {
		r := psShopRow{name: psBareName(f.Label), itemID: 13062, price: f.Price, hide: eraBeyondCap(f.MinEra)}
		use := "双击直接传到那一层，只能用一次。"
		ver := w.psVerLine(p, f.MinEra)
		switch {
		case w.getEra(p) < f.MinEra:
			r.sealed = true
			r.info = psInfo(ver, use)
		case !deepFeatherVisited(p, f, visited):
			r.sealed = true
			need := "要先亲自走到那一层一次，才能买。"
			if f.Floor == sikkokuKingFloor {
				need = "要先自己打赢 20 楼的帖拉所伊朵一次，才能买。"
			}
			r.info = psInfo(ver, need, use)
		default:
			r.info = psInfo(ver, use)
		}
		rows = append(rows, r)
	}
	return rows
}

// basicShopSecs 初级军需官的清单：智慧果礼包、忠诚药、精选深层羽毛、钻石矿、经验之壶、抓宠棍棒，六类各占一页（不再有单独的分类那一层）。
func (w *World) basicShopSecs(p, n *entity) []psShopSec {
	return []psShopSec{
		{title: n.name + "：智慧果礼包", msg: "每包 5 颗，每颗 1 小时。", rows: w.fruitPackRows(p), buy: func(w *World, p *entity, i int) { w.handleFruitPackBuy(p, i) }},
		{title: n.name + "：忠诚药", msg: "忠诚之心加忠诚，叛逆之心减忠诚。", rows: w.loyaltyRows(p), buy: func(w *World, p *entity, i int) { w.handleLoyaltyBuy(p, i) }},
		{title: n.name + "：精选深层羽毛", msg: "只送去过的地方。", rows: w.deepFeatherRows(p), buy: func(w *World, p *entity, i int) { w.handleDeepFeatherBuy(p, i) }},
		{title: n.name + "：钻石矿", msg: "做魔法钻戒要用的原石。", rows: w.diamondOreRows(p), buy: func(w *World, p *entity, i int) { w.handleDiamondOreBuy(p, i) }},
		{title: n.name + "：经验之壶", msg: "满级后多出的经验存进壶里，一人一件。", rows: w.expPotRows(p), buy: func(w *World, p *entity, i int) { w.handleExpPotBuy(p, i) }},
		{title: n.name + "：抓宠棍棒", msg: "放毒不耗气，抓宠压血用。", rows: w.capStickRows(p), buy: func(w *World, p *entity, i int) { w.handleCapStickBuy(p, i) }},
	}
}

// openBasicMain 初级军需官：进门直接是原版道具店样式的清单，各类货用翻页分开。
func (w *World) openBasicMain(p, n *entity) {
	w.psPlainMulti(p, n, psSeqBasicMain, n.name, w.basicShopSecs(p, n))
}

func (w *World) handleDeepFeatherBuy(p *entity, idx int) {
	if idx < 1 || idx > len(psDeepFeathers) {
		return
	}
	f := psDeepFeathers[idx-1]
	if w.getEra(p) < f.MinEra {
		w.sysMsg(p, "【版本门禁】该羽毛"+eraGateText(f.MinEra)+"！", colorRed)
		return
	}
	visited := w.loadVisitedFloors(p)
	if !deepFeatherVisited(p, f, visited) {
		w.sysMsg(p, fmt.Sprintf("【尚未探索】你必须先亲脚走通到达过「%s」一次，才会解锁此深层羽毛的购买资格！", f.Label), colorRed)
		return
	}
	cost := psCost{Gold: f.Price, Items: 1}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", psRowName(f.Label))) {
		return
	}
	baseDef := w.game.Items[13062]
	if baseDef == nil {
		baseDef = w.game.Items[1345]
	}
	if baseDef == nil {
		w.sysMsg(p, "羽毛模板暂不可用。", colorRed)
		return
	}
	it := w.newItem(baseDef)
	it.Name = strings.Split(f.Label, " ")[0]
	it.Arg = fmt.Sprintf("DEEPWARP:%d,%d,%d,%s", f.Floor, f.X, f.Y, it.Name)
	it.Memo = "双击直达已探索深层点(单次)"
	if w.addItem(p.inv, it) < 0 {
		w.sysMsg(p, "道具栏已满！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %d 石币购得【%s】，双击即可直达！", f.Price, it.Name), colorYellow)
}

// ---------------- 8. 通用大礼包生成 & 严格校验空位拆包 + 深层羽毛触发 ----------------

func (w *World) makePackItem(label string, itemIDs []int, questNoSale bool) *Item {
	// 统一使用精美大礼包礼盒外观（Image=24309），避免与单件物品/智慧果图标混淆
	shell := w.game.Items[packGiftShellID]
	if shell == nil {
		shell = w.game.Items[20577]
	}
	if shell == nil && len(itemIDs) > 0 {
		shell = w.game.Items[itemIDs[0]]
	}
	if shell == nil {
		return nil
	}
	parts := make([]string, len(itemIDs))
	for i, id := range itemIDs {
		parts[i] = strconv.Itoa(id)
	}
	tag := ""
	if questNoSale {
		tag = "|Q"
	}
	it := w.newItem(shell)
	it.Name = strings.Split(label, " ")[0]
	it.Arg = "PACK:" + strings.Join(parts, ",") + tag
	it.Memo = fmt.Sprintf("内含%d件道具·双击拆包", len(itemIDs))
	return it
}

// tryUseCustomPackOrFeather 拦截大礼包拆包（严格校验背包空位）与精选深层羽毛传送。
func (w *World) tryUseCustomPackOrFeather(e *entity, slot int) bool {
	it := e.inv[slot]
	if it == nil {
		return false
	}
	if strings.HasPrefix(it.Arg, "PACK:") {
		payload := strings.TrimPrefix(it.Arg, "PACK:")
		questNoSale := false
		if strings.HasSuffix(payload, "|Q") {
			questNoSale = true
			payload = strings.TrimSuffix(payload, "|Q")
		}
		rawIDs := strings.Split(payload, ",")
		var defs []*data.ItemDef
		for _, s := range rawIDs {
			id := data.Atoi(strings.TrimSpace(s))
			if d := w.game.Items[id]; d != nil {
				defs = append(defs, d)
			}
		}
		if len(defs) == 0 {
			return false
		}
		// 严格校验背包剩余空位：礼包本身占 1 格，拆包后会先腾出这 1 格，故需额外空位 >= len(defs)-1
		emptySlots := 0
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if e.inv[i] == nil {
				emptySlots++
			}
		}
		if emptySlots+1 < len(defs) {
			w.sysMsg(e, fmt.Sprintf("【道具栏空间不足】「%s」拆开后需要 %d 格空位，当前道具栏仅有 %d 格可用（含礼包格），请先清理背包后再打开！",
				it.Name, len(defs), emptySlots+1), colorRed)
			return true
		}
		packName := it.Name
		w.useUp(e, slot)
		for _, d := range defs {
			ni := w.newItem(d)
			if questNoSale {
				ni.Arg = "QUEST_NOSALE"
				ni.Memo = "任务专用(不可卖店)"
			}
			// 放进空格（不强行堆叠以便每颗果子/每件任务品清晰可见）
			for i := data.EquipSlots; i < data.ItemSlots; i++ {
				if e.inv[i] == nil {
					e.inv[i] = ni
					break
				}
			}
		}
		w.itemsChanged(e)
		w.sysMsg(e, fmt.Sprintf("【拆包成功】打开「%s」，获得全部 %d 件道具！", packName, len(defs)), colorYellow)
		return true
	}

	if strings.HasPrefix(it.Arg, "DEEPWARP:") {
		parts := strings.SplitN(strings.TrimPrefix(it.Arg, "DEEPWARP:"), ",", 4)
		if len(parts) < 3 {
			return false
		}
		floor, x, y := data.Atoi(parts[0]), data.Atoi(parts[1]), data.Atoi(parts[2])
		label := "目标地点"
		if len(parts) == 4 && parts[3] != "" {
			label = parts[3]
		}
		if floor == sikkokuOldFloor { // 旧的漆黑 18F 羽毛：原落点四面封死，改送新落点
			floor, x, y, label = sikkokuKingFloor, sikkokuKingX, sikkokuKingY, "漆黑20F"
		}
		fo := w.game.Floors[floor]
		if fo == nil {
			w.sysMsg(e, "目标深层地图暂未开放。", colorRed)
			return true
		}
		if w.eraBlocked(e, floor, label) {
			return true
		}
		wx, wy, ok := w.nearestWalkable(fo, x, y)
		if !ok {
			w.sysMsg(e, "目标地点暂不可达。", colorRed)
			return true
		}
		w.useUp(e, slot)
		w.itemsChanged(e)
		w.placeOnFloor(e, floor, wx, wy, e.dir)
		w.sysMsg(e, fmt.Sprintf("【深层羽毛】已直达 %s (%d,%d)！", label, wx, wy), colorYellow)
		return true
	}
	return false
}
