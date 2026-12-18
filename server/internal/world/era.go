package world

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 单机私服版本纪元推进体系（2.5 → 3.0-4.0 → 5.0 → 6.0 → 7.0 → 8.0 → 8.0通关特典）：
//   1. 严格循序渐进：开局 2.5《精灵王传说》。3.0 与 4.0 合并成一个纪元（用户 2026-11-27 定）：完成 2.5 精灵王任务
//      （eraDef.GoalEv）就具备晋级资格，要到渔村 24H 大厅找「版本纪元导师」对话才晋级（不自动晋级），3.0、4.0 的地图、NPC、
//      道具、宠物、商城、任务一起开放。神秘老人只是普通 3.0 任务，不再是纪元门槛。
//      3.0-4.0 以后照旧在版本纪元导师处打本项目自加的终章 Boss，逐代推进至 8.0《失落的世界》——每一代都是找导师晋级。
//   2. 宠物图鉴收集（2.5起）：捕捉/获得任意宠物自动点亮，按种数温和永久反哺人物与战宠血/攻/防/敏（最高 +15%）。
//   3. 版本渐进式装备精炼：2.5最高+3、3.0最高+5、4.0最高+7、5.0最高+8、6.0最高+9、7.0+最高+10（词条洗练已取消）。
//   4. 5.0 宠物融合（Fusion）：主宠+副宠基因融合，培育高潜力二代宠并遗传副宠招牌技能。
//   5. 7.0 三大职业专精徽章（白狼勇士/追猎者/暗灵法师）。
//   6. 8.0 通关专属特典：仅额外开放青龙/白虎/朱雀/玄武四圣兽专属骑乘证（绝不做全宠骑乘）。
//   （8.0 通用打书已取消：宠物限定技改由宠物培育大师用宠物精华学。）

const (
	Era25 = 1 // 2.5 精灵王传说（初始开放）
	// Era30 只剩「3.0 内容」的门槛用途（例：MinEra: Era30 的商品、floorRequiredEra 的伊甸楼层）：3.0 与 4.0 已合并成 Era40，
	// 玩家的纪元不会再停在 2（getEra / setEra 把 2 当 3，旧档上线时 migrateMergedEra 写回），所以「>= Era30」等于「已过 2.5」。
	Era30      = 2
	Era40      = 3 // 3.0-4.0 合并纪元：伊甸新大陆 + 九大家族
	Era50      = 4 // 5.0 宠物进化史（开放宠物融合）
	Era60      = 5 // 6.0 海贼王的遗迹
	Era70      = 6 // 7.0 石头就业所（开放职业专精 + 精炼+10）
	Era80      = 7 // 8.0 失落的世界
	EraCleared = 8 // 8.0 通关特典（额外开放青龙/白虎/朱雀/玄武四圣兽骑乘）

	// rideSacredEra：青龙、朱雀、玄武这三只的专属骑乘证从哪个纪元起开放（mountSprite / rideInfo 的额外位元只管这三只）。
	// 2026-12-01 曾跟着四圣兽「放到现在」一起放到 3.0-4.0；用户 2026-12-02 定「四圣兽都留着，但骑资质只有白虎」，
	// 这三只的证回到 8.0 通关（在封顶之后 = 拿不到、也骑不了；宠物本身照常留着）。白虎的证走原版位元 12，仍在 3.0-4.0（pseconomy_v2.go）。
	rideSacredEra = EraCleared

	// 四圣兽（除白虎已占 Bit 12）额外专属骑乘证书位元
	rideBitQinglong = 28 // 青龙·凯恩 (101180)
	rideBitZhuque   = 29 // 朱雀·菲奇亚 (101616)
	rideBitXuanwu   = 30 // 玄武·美拉 (101760)
	rideBitBaihu    = 12 // 白虎·佩露夏 (100872，沿用原版官方 Bit 12 骑乘精灵)

	spriteQinglong = 101180
	spriteZhuque   = 101616
	spriteXuanwu   = 101760

	// 纪元/图鉴/精炼/融合/打书/职业/庄园 NPC 窗口序列号
	psSeqEraMain    = 9270
	psSeqEraFusion2 = 9273
	psSeqEraJob     = 9275

	psSeqGuildMain  = 9280
	psSeqManorList  = 9281
	psSeqRefinePick = 9282
	psSeqBlacksmith = 9288
)

// ---------------- 开放封顶（用户 2026-12-01 定：3.0、4.0 完全开放，5.0 及以后的内容完全屏蔽，所有信息只到 4.0） ----------------
//
// 做法：所有角色的纪元都被夹在 [eraFloor, eraCap] 里（getEra / setEra），也就是一上线就是 3.0-4.0（Era40），永远升不到 5.0；
// 凡是要 Era50 以上才开放的东西（商品、NPC、地图、骑乘、宠物……）一律「不出现」，不是灰着锁住：
// 货架上的行用 psShopRow.hide（psshopwin.go），NPC 用 npcLockedFor，地图用 floorRequiredEra / eraBlocked，其余各系统各自过滤。
// 判断统一用 eraBeyondCap(minEra)：这件东西要的纪元超过封顶，就是看不到、进不去、拿不到。
// 5.0 以后的功能代码和资料都留着（走不到而已）；以后要重新开放，把 eraCap 放开、eraFloor 降回 Era25，再把导师请回来即可。
// 玩家身上已经有的 5.0 以后的宠物、道具、骑乘证不动，保留能用。
// 这两个变量只有单元测试会改（era_cap_test.go 的 legacyEraRules），运行中不变。
var (
	eraCap   = Era40 // 开放内容的封顶纪元
	eraFloor = Era40 // 所有角色至少是这个纪元（旧档停在 2.5 的直接当 3.0-4.0）
)

// eraBeyondCap：要 minEra 才开放的内容超过了封顶，对玩家完全不可见。
func eraBeyondCap(minEra int) bool { return minEra > eraCap }

// clampEra 把纪元夹进 [eraFloor, eraCap]。
func clampEra(era int) int { return max(eraFloor, min(eraCap, normEra(era))) }

// eraGateText 门禁提示里「要什么才能开」的那半句：超过封顶的内容不提任何后续版本，只说还没有开放。
func eraGateText(minEra int) string {
	if eraBeyondCap(minEra) {
		return "尚未开放"
	}
	return "需推进至 " + eraVer(minEra) + " 版本后开放"
}

// eraUnlockText 同 eraGateText，封顶以内的写「后解锁」（合成素材行商、PK 军需官的老措辞）。
func eraUnlockText(minEra int) string {
	if eraBeyondCap(minEra) {
		return "尚未开放"
	}
	return "需推进至 " + eraVer(minEra) + " 版本后解锁"
}

type eraDef struct {
	Era        int
	Ver        string
	Title      string
	Summary    string
	NeedLv     int
	NeedTrans  int
	BossName   string
	BossLv     int
	BossEIDs   []int
	RefineCap  int
	TowerCap   int
	RewardV    int
	RewardS    int
	UnlockNote string
	// GoalEv：原版这一代的标志性终章任务完成旗标（ENDEV）。设了就以「完成这个任务」当晋级资格（不打本项目自加的终章 Boss），
	// 但要到版本纪元导师那里对话才晋级（eraGoalAdvance）；没设的（3.0-4.0 以后）照旧在导师处打 Boss。
	GoalEv   int
	GoalName string
}

var eraDefs = []eraDef{
	{
		Era: Era25, Ver: "2.5", Title: "精灵王传说",
		Summary: "经典2.5起步：虎/雷基础骑乘、暴龙骑乘证(左迪洛斯/巴朵兰恩)、玛蕾菲雅1级转宠、精炼+3、试炼塔1~5层",
		NeedLv:  65, NeedTrans: 0,
		BossName: "2.5终章·黑暗精灵王", BossLv: 82,
		BossEIDs: []int{1690, 1686, 1687, 1688, 1689},
		// 3.0、4.0 合并后，晋级奖励是原本 2.5→3.0（40）与 3.0→4.0（60）两次点券的合计（点券压缩 10 倍后）
		RefineCap: 3, TowerCap: 5, RewardV: eraMergedRewardV, RewardS: 3,
		GoalEv: 72, GoalName: "精灵王任务(打败黑暗精灵王、穿过虚空之界)",
		UnlockNote: "3.0-4.0《伊甸新大陆·九大家族》一起开放：伊甸大陆与地城、水城、火城、风城的地图和任务，3.0/4.0 任务行商与商城货品，九大家族骑乘证(帖拉所伊朵需五转)、精炼+7、试炼塔6~15层、庄园踢馆！",
	},
	{
		Era: Era40, Ver: "3.0-4.0", Title: "伊甸·九大家族",
		Summary: "开放伊甸大陆(地城/水城/火城/风城)与3.0、4.0全部任务、九大家族骑乘证(帖拉所伊朵需五转)、艾迪希洛/鲁比兑换、精炼+7、试炼塔至15层",
		NeedLv:  90, NeedTrans: 1,
		BossName: "4.0终章·九大家族总教头", BossLv: 108,
		BossEIDs:  []int{1882, 1404, 1406, 1407, 353},
		RefineCap: 7, TowerCap: 15, RewardV: 80, RewardS: 5,
		UnlockNote: "解锁 5.0《宠物进化史》：开放【宠物融合(Fusion)】、精炼+8、试炼塔16~20层、5.0庄园踢馆！",
	},
	{
		Era: Era50, Ver: "5.0", Title: "宠物进化史",
		Summary: "开放5.0宠物融合(主副宠合成+遗传技)、艾迪希洛/双头狼、精炼+8、试炼塔至20层",
		NeedLv:  100, NeedTrans: 1,
		BossName: "5.0终章·机豹双头狼军团", BossLv: 118,
		BossEIDs:  []int{1946, 1947, 2455, 2456, 1975},
		RefineCap: 8, TowerCap: 20, RewardV: 100, RewardS: 6,
		UnlockNote: "解锁 6.0《海贼王的遗迹》：海贼深海秘宝、精炼+9、试炼塔21~23层、6.0庄园踢馆！",
	},
	{
		Era: Era60, Ver: "6.0", Title: "海贼王的遗迹",
		Summary: "开放海贼王遗迹、高阶魔兽宠装、精炼+9、试炼塔至23层",
		NeedLv:  110, NeedTrans: 2,
		BossName: "6.0终章·海贼王幽灵舰队", BossLv: 125,
		BossEIDs:  []int{2049, 2138, 1979, 1980, 2057},
		RefineCap: 9, TowerCap: 23, RewardV: 120, RewardS: 8,
		UnlockNote: "解锁 7.0《石头就业所》：三大职业专精徽章、精炼+10、试炼塔24~25层、7.0庄园踢馆！",
	},
	{
		Era: Era70, Ver: "7.0", Title: "石头就业所",
		Summary: "开放三大职业专精(白狼/追猎/暗灵)、装备精炼+10、试炼塔至25层",
		NeedLv:  120, NeedTrans: 3,
		BossName: "7.0终章·三大职业宗师试炼", BossLv: 132,
		BossEIDs:  []int{2449, 2451, 2452, 2453, 2454},
		RefineCap: 10, TowerCap: 25, RewardV: 160, RewardS: 10,
		UnlockNote: "解锁 8.0《失落的世界》：斑尼迪克、罗多克雷、史卡鲁骑乘证，8.0失落神兽与试炼塔26~30层、8.0庄园踢馆！",
	},
	{
		Era: Era80, Ver: "8.0", Title: "失落的世界",
		Summary: "开放失落大陆终极神兽、斑尼迪克/罗多克雷/史卡鲁骑乘证、试炼塔30层、8.0终极庄园战",
		NeedLv:  130, NeedTrans: 4,
		BossName: "8.0终章·创世四圣兽最终试炼", BossLv: 140,
		BossEIDs:  []int{1845, 1610, 2258, 2474, 2516},
		RefineCap: 10, TowerCap: 30, RewardV: 300, RewardS: 15,
		UnlockNote: "恭喜通关 8.0《失落的世界》！专属特典解锁：【青龙、白虎、朱雀、玄武】四圣兽骑乘证正式开放！",
	},
}

// eraMergedRewardV：完成精灵王后晋级 3.0-4.0 的点券 = 原本 2.5→3.0 的 40 + 3.0→4.0 的 60（2026-11-27 点券压缩 10 倍：原 400+600=1000，现 100）。
// 旧档停在 3.0 的已经领过 40，上线升到 3.0-4.0 时补 eraLegacy30Topup = 60 的差额（migrateMergedEra）。
const (
	eraMergedRewardV = 100
	eraLegacy30Topup = 60
	eraMentorWhere   = "渔村 24H 大厅（玛丽娜丝的便利商店，渔村 73,103 进门）的「版本纪元导师」(14,28)"
)

// eraVer：纪元的版本号（"2.5"、"3.0-4.0"、"5.0"…），给「需推进至 X 版本」这类门禁提示用；商品自己的 [3.0] / [4.0] 标签照官方不变。
func eraVer(era int) string { return getEraDef(era).Ver }

// normEra：3.0 已并进 3.0-4.0，纪元 2 一律当 3。
func normEra(era int) int {
	if era == Era30 {
		return Era40
	}
	return era
}

// nextEra：晋级后的纪元。2.5 直接跳到 3.0-4.0（Era40），其余逐代 +1。
func nextEra(era int) int {
	if era < Era40 {
		return Era40
	}
	return min(EraCleared, era+1)
}

func getEraDef(era int) *eraDef {
	era = normEra(era)
	for i := range eraDefs {
		if eraDefs[i].Era == era {
			return &eraDefs[i]
		}
	}
	return &eraDefs[len(eraDefs)-1]
}

func eraShortLabel(era int) string {
	switch era {
	case Era25:
		return "2.5 精灵王传说"
	case Era30, Era40:
		return "3.0-4.0 伊甸·九大家族"
	case Era50:
		return "5.0 宠物进化史"
	case Era60:
		return "6.0 海贼王遗迹"
	case Era70:
		return "7.0 石头就业所"
	case Era80:
		return "8.0 失落的世界"
	default:
		return "8.0 通关·圣兽传说"
	}
}

func eraRefineCap(era int) int {
	if era >= Era70 {
		return 10
	}
	return getEraDef(era).RefineCap
}

func eraTowerCap(era int) int {
	if era >= Era80 {
		return towerMaxFloor
	}
	return getEraDef(era).TowerCap
}

func (w *World) getEra(e *entity) int {
	if e == nil || e.isClone {
		return Era25
	}
	if e.eraCache > 0 {
		return clampEra(e.eraCache)
	}
	val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_era:%d", e.char.ID))
	if err == nil && val != "" {
		if n, err := strconv.Atoi(val); err == nil && n >= Era25 && n <= EraCleared {
			n = normEra(n) // 旧档停在 3.0 的当 3.0-4.0（上线时 migrateMergedEra 会写回并补点券）
			e.eraCache = n // 缓存的是存档里的值；读出来时才夹进封顶（旧档里存着 5.0 以上的，封顶放开前一律当 4.0，存档不动）
			return clampEra(n)
		}
	}
	e.eraCache = Era25
	return clampEra(Era25)
}

// eraStored 存档里的纪元，不夹封顶（旧档里存着 5.0 以上的，封顶放开前 getEra 一律只给 4.0）。
// 玩家已经拿到手的东西（点券蛋、四圣兽骑乘证）按它判断能不能用：不没收，但商店里也不再卖。
func (w *World) eraStored(e *entity) int {
	cur := w.getEra(e)
	if e == nil || e.isClone {
		return cur
	}
	return max(cur, e.eraCache)
}

func (w *World) setEra(e *entity, era int) {
	era = clampEra(max(Era25, min(EraCleared, era)))
	e.eraCache = era
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_era:%d", e.char.ID), strconv.Itoa(era))
	w.sendEraSyncBanner(e)
}

// floorRequiredEra 判断各版本地图进入所需纪元（与客户端 quickwarp.ts 同步）。3.0 与 4.0 已合并成一个纪元（Era40），
// 这里仍分开回 Era30 / Era40 只为标出原版版本（门禁效果相同：都要过了 2.5）。伊甸大陆按「3.0 任务有没有用到」划分：
//   - 2.5：经典南北岛/吉鲁/沙姆/四大洞窟/漆黑/50年前英雄岛(500)/波拉(5501..5582，金飞的前半段也在这里)
//   - 3.0：伊甸野外 700..703/705/707/708、伊甸园 7000..7027、地城 7100..7136、水城 7200..7217、
//     沙漠洞穴 60001..60008、水龙洞窟外层 60009、幻影之界 60011..60034、地下通道 60040..60045、盐矿 60100、地下水路 60201..60213
//     （金飞、动物园、神秘老人、盐矿、水怪、水城爱情、地城料理用到的楼层）
//   - 4.0：亚伊欧/弗烈顿城区 704/706、火城与蒙达村 7300..7359、风城与凯菈村 7400..7463、火山洞窟 60300..60344、
//     地精灵/水精灵洞窟、监牢、魔军仓库、斯洛克洞窟，以及地城的英嘉 7133（原版 3.0 当期没开放）
//   - 5.0：泪之海 817/8000..8099/瑞尔亚斯之都 7500..7538 与无息之境 7600、萨伊洛山洞与库沙达洞窟（拯救布洛多多）、水龙洞窟内层（海贼王的秘宝）
//   - 6.0+：失落高难通道 60085、流冰回廊 78..99；7.0：职业公会与试练洞窟 8216..8221；8.0：魔法牌场地 17003/17005、魔域 61000..61999
func floorRequiredEra(floor int) int {
	in := func(a, b int) bool { return floor >= a && floor <= b }
	switch {
	case floor == 17003 || floor == 17005: // 8.0 魔法牌场地（8.0 资料接在伊甸园 7002 上）
		return Era80
	case in(61000, 61999): // 魔域（8.5「魔域大冒险」，没有任何传送点通向它）
		return Era80
	case floor == 60085 || in(78, 99) || // 6.0+ 失落高难通道 Lv160+、流冰回廊（78-99，没有传送点通向它，只出得去 7600）
		floor == 8100 || floor == 8101: // 沉船（6.0 海贼王遗迹）：图上只出沙列克、史比特、罗特克拉三种 6.0 的怪（用户 2026-12-01：4.0 以上的拿掉）；要放在 8100..8999 那段前面
		return Era60
	case in(8216, 8221): // 7.0 三个职业公会与试练洞窟（从 100 / 200 / 400 的传送点进，职业由版本纪元导师选，不经过任何 3.0-4.0 任务；要放在 8100..8999 那段前面）
		return Era70
	case in(8030, 8038): // 弗烈顿庄园（4.0 九大庄园之一，门在伊甸大陆东方 705）：编号落在 8000..8099 里，以前被当成 5.0，3.0-4.0 的人走到门口进不去（用户 2026-11-28 定：本来就是 4.0 的）
		return Era40
	case floor == 817 || in(8000, 8099) || in(7500, 7538) || floor == 7600 || // 5.0 泪之海海底、瑞尔亚斯之都、无息之境（通往瑞尔亚斯庄园 7530，只有从 8112 走进去）
		// 萨伊洛山洞 60063..60069、库沙达洞窟 60072..60077 不在这里：洞里只出官方 3.0 的可可恩、布兰恩、迪布恩、克洛恩、克达达、贝洛贝，
		// 入口（705、708）没有条件，照 3.0 的地图开放抓宠（用户 2026-12-01 定）；第四层往下要 5.0「拯救布洛多多」的任务条件，任务 NPC 仍藏着
		floor == 60010 || floor == 60035 || floor == 60036 || floor == 60078 || floor == 60079: // 水龙洞窟内层（海贼王的秘宝）
		return Era50
	case in(60049, 60056) || in(8100, 8999) || // 库塔伊地雷龙 / 帕拉火洞金暴 / 魔法之城
		floor == 704 || floor == 706 || in(7300, 7359) || in(7400, 7463) || in(60300, 60344) || // 火城、风城、两个外村、火山洞窟
		in(60101, 60103) || in(60215, 60216) || in(60080, 60089) || // 地精灵洞窟、水精灵洞窟、监牢、魔军仓库
		in(60057, 60062) || in(60070, 60071) || // 斯洛克洞窟（入口在 704）
		floor == 7133: // 地城英嘉（席思打赢后去的地方，原版 3.0 当期没开放）
		return Era40
	case in(700, 709) || in(7000, 7599) || in(60000, 60999): // 3.0 伊甸新大陆其余部分
		return Era30
	}
	return Era25
}

// eraLocked 是单机版本门禁：floor 要的纪元比 e 现在的高（只在单机版，分身不挡、跟着本体走）。
func (w *World) eraLocked(e *entity, floor int) (need int, locked bool) {
	if !w.PrivateServer || e == nil || e.isClone {
		return 0, false
	}
	need = floorRequiredEra(floor)
	return need, w.getEra(e) < need
}

// eraAdvanceHint 是门禁提示的后半句：怎么晋级。2.5 是完成精灵王任务（eraDef.GoalEv）再找版本纪元导师，
// 3.0-4.0 以后是到版本纪元导师处打终章 Boss。
func (w *World) eraAdvanceHint(e *entity) string {
	if def := getEraDef(w.getEra(e)); def.GoalEv > 0 {
		if w.eraGoalReady(e) {
			return "你已完成「" + def.GoalName + "」，请先到" + eraMentorWhere + "对话开启新纪元后再前往！"
		}
		return "请先完成本代终章任务「" + def.GoalName + "」，再到" + eraMentorWhere + "对话开启新纪元后再前往！"
	}
	return "请先击败当前版本终章 Boss 晋级后再前往！"
}

// eraBlocked：被门禁挡住就送「【版本门禁】<what>属于 X 内容，<怎么晋级>」并回 true。传送、踩传送点、羽毛、快捷传送、搭飞龙都用它。
func (w *World) eraBlocked(e *entity, floor int, what string) bool {
	need, locked := w.eraLocked(e, floor)
	if locked {
		if eraBeyondCap(need) { // 封顶以后的地方：不提任何后续版本
			w.sysMsg(e, fmt.Sprintf("【未开放】%s还没有开放。", what), colorRed)
		} else {
			w.sysMsg(e, fmt.Sprintf("【版本门禁】%s属于 %s 内容，%s", what, eraShortLabel(need), w.eraAdvanceHint(e)), colorRed)
		}
	}
	return locked
}

// ---------------- 宠物图鉴系统（2.5起开放，捕捉/获得自动点亮，温和永久反哺全队） ----------------

func (w *World) loadPokedex(e *entity) map[int]string {
	if e == nil || e.isClone {
		return nil
	}
	if e.pokedexCache != nil {
		return e.pokedexCache
	}
	m := map[int]string{}
	if val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_pokedex:%d", e.char.ID)); err == nil && val != "" {
		_ = json.Unmarshal([]byte(val), &m)
	}
	// 自动补录身上现有宠物，兼容已有存档
	dirty := false
	if e.pets != nil {
		for _, pt := range e.pets.Pets {
			if pt != nil && pt.TempNo > 0 {
				if _, ok := m[pt.TempNo]; !ok {
					m[pt.TempNo] = pt.Name
					dirty = true
				}
			}
		}
	}
	e.pokedexCache = m
	if dirty {
		w.savePokedex(e)
	}
	return m
}

func (w *World) savePokedex(e *entity) {
	if e == nil || e.isClone || e.pokedexCache == nil {
		return
	}
	b, _ := json.Marshal(e.pokedexCache)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_pokedex:%d", e.char.ID), string(b))
}

// pokedexBonusPct 返回图鉴永久全队属性反哺百分比（血/攻/防/敏）：5→2%, 15→4%, 30→6%, 50→9%, 80→12%, 120→15%。
func (w *World) pokedexBonusPct(e *entity) int {
	if !w.PrivateServer || e == nil || e.isClone {
		return 0
	}
	n := dexCount(w.loadPokedex(e))
	switch {
	case n >= 120:
		return 15
	case n >= 80:
		return 12
	case n >= 50:
		return 9
	case n >= 30:
		return 6
	case n >= 15:
		return 4
	case n >= 5:
		return 2
	default:
		return 0
	}
}

func pokedexNextTier(n int) (need, pct int) {
	tiers := [][2]int{{5, 2}, {15, 4}, {30, 6}, {50, 9}, {80, 12}, {120, 15}}
	for _, t := range tiers {
		if n < t[0] {
			return t[0], t[1]
		}
	}
	return 120, 15
}

// recordPokedex 新宠物入包时自动点亮图鉴；若跨档位则实时刷新角色属性！
func (w *World) recordPokedex(e *entity, p *Pet) {
	if !w.PrivateServer || e == nil || e.isClone || p == nil || p.TempNo <= 0 {
		return
	}
	m := w.loadPokedex(e)
	if _, exists := m[p.TempNo]; exists {
		return
	}
	oldPct, oldN := w.pokedexBonusPct(e), dexCount(m)
	m[p.TempNo] = p.Name
	w.savePokedex(e)
	newPct := w.pokedexBonusPct(e)
	n := dexCount(m)
	if n == oldN { // 同一行的另一个编号（并成一行的复制模板）：记下来，但不算新种类
		return
	}
	if newPct > oldPct {
		w.sendStatus(e)
		w.sysMsg(e, fmt.Sprintf("【宠物图鉴突破】新收录「%s」（累计 %d 种），全队血/攻/防/敏永久加成提升至 +%d%%！", p.Name, n, newPct), colorYellow)
	} else {
		need, nextPct := pokedexNextTier(n)
		w.sysMsg(e, fmt.Sprintf("【宠物图鉴点亮】新收录「%s」（已收录 %d 种，距下一档 +%d%% 还差 %d 种）", p.Name, n, nextPct, max(0, need-n)), colorYellow)
	}
}

func (w *World) handlePokedexCmd(e *entity) {
	m := w.loadPokedex(e)
	n := dexCount(m)
	pct := w.pokedexBonusPct(e)
	need, nextPct := pokedexNextTier(n)
	names := make([]string, 0, n)
	for _, name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	preview := "暂无"
	if len(names) > 0 {
		if len(names) > 12 {
			preview = strings.Join(names[:12], "、") + fmt.Sprintf(" 等%d种", len(names))
		} else {
			preview = strings.Join(names, "、")
		}
	}
	w.sysMsg(e, fmt.Sprintf("【宠物图鉴】已点亮 %d 种｜当前全队永久属性 +%d%%（下一档：%d种→+%d%%）｜已收录：%s", n, pct, need, nextPct, preview), colorYellow)
}

func (w *World) handleEraCmd(e *entity) {
	era := w.getEra(e)
	def := getEraDef(era)
	if eraBeyondCap(nextEra(era)) { // 已经是开放的最高版本：只报当前，不提后面的
		w.sysMsg(e, fmt.Sprintf("【版本纪元】当前：%s｜%s", eraShortLabel(era), def.Summary), colorYellow)
		return
	}
	job := w.getJobSpec(e)
	jobTxt := "未选(7.0解锁)"
	if era >= Era70 {
		jobTxt = jobSpecLabel(job)
	}
	if era >= EraCleared {
		w.sysMsg(e, fmt.Sprintf("【版本纪元】当前：%s（已全版本通关！）｜精炼上限+%d｜试炼塔开放至30层｜职业：%s｜四圣兽专属骑乘已解锁！",
			eraShortLabel(era), eraRefineCap(era), jobTxt), colorYellow)
		return
	}
	if def.GoalEv > 0 {
		state := "尚未完成"
		if w.eraGoalReady(e) {
			state = "已完成，可以晋级"
		}
		w.sysMsg(e, fmt.Sprintf("【版本纪元】当前：%s｜%s｜晋级 %s 条件：完成本代终章「%s」（%s），再到%s对话开启新纪元！",
			eraShortLabel(era), def.Summary, eraShortLabel(nextEra(era)), def.GoalName, state, eraMentorWhere), colorYellow)
		return
	}
	w.sysMsg(e, fmt.Sprintf("【版本纪元】当前：%s｜%s｜晋级下一版本条件：人物≥%d转%d级 并前往渔村「版本纪元导师」击败【%s】(Lv%d)！",
		eraShortLabel(era), def.Summary, def.NeedTrans, def.NeedLv, def.BossName, def.BossLv), colorYellow)
}

// ---------------- 7.0 三大职业专精徽章 ----------------

func (w *World) getJobSpec(e *entity) string {
	if !w.PrivateServer || e == nil || e.isClone {
		return ""
	}
	if e.jobLoaded {
		return e.jobSpec
	}
	val, _ := w.db.GetKV(context.Background(), fmt.Sprintf("ps_job:%d", e.char.ID))
	e.jobSpec = val
	e.jobLoaded = true
	return val
}

func (w *World) setJobSpec(e *entity, job string) {
	e.jobSpec = job
	e.jobLoaded = true
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_job:%d", e.char.ID), job)
}

func jobSpecLabel(job string) string {
	switch job {
	case "wolf":
		return "白狼勇士(攻+8%,会心+5)"
	case "hunter":
		return "追猎者(敏+8%,回避+5)"
	case "mage":
		return "暗灵法师(血防+8%,气+50)"
	default:
		return "未选择"
	}
}

// ---------------- 5.0 宠物融合蛋与喂养孵化（Fusion Egg） ----------------

type fusionEggState struct {
	Active         bool   `json:"active"`
	EnemyID        int    `json:"enemyId"`
	TempNo         int    `json:"tempNo"`
	MainName       string `json:"mainName"`
	SubName        string `json:"subName"`
	Alloc          [4]int `json:"alloc"`
	BlendedAttr    [4]int `json:"attr,omitempty"` // 双亲 70/30 混合属性，决定孵化 5.0 融合宠属性系
	Rank           int    `json:"rank"`
	MainSkill      int    `json:"mainSkill,omitempty"` // 主宠遗传招牌技
	InheritedSkill int    `json:"skill"`               // 客宠遗传招牌技
	InheritedName  string `json:"skillName"`
	FeedCount      int    `json:"feeds"`     // 当前已喂营养剂次数
	FeedMax        int    `json:"feedMax"`   // 孵化所需喂养次数（单机 10 次，对应原版 40 次节奏）
	FeedBonus      [4]int `json:"feedBonus"` // 营养剂偏重培养累积（体/腕/耐/敏）
	LastFeedUnix   int64  `json:"lastFeed"`  // 上次喂养时间戳（单机 15 秒冷却）
}

// isFusionEligibleParent 校验宠物是否具备 5.0 融合亲本资格（禁止融合宠二次融合、禁止 MM 参与融合）。
func isFusionEligibleParent(pt *Pet) (bool, string) {
	if pt == nil {
		return false, "目标宠物不存在。"
	}
	if pt.IsFusion || strings.HasPrefix(pt.FreeName, "融合·") || (pt.TempNo >= 1000 && pt.TempNo <= 1033) {
		return false, fmt.Sprintf("「%s」本身已是融合宠，原版 5.0 规则禁止融合宠再次作为亲本融合！", pt.displayName())
	}
	if pt.TempNo == transPetRebel || pt.TempNo == transPetRebl2 {
		return false, "玛蕾菲雅（MM）仅用于宠物转生，不能作为融合亲本！"
	}
	return true, ""
}

// pickFusionFormTemp 按双亲属性倾向 + 成长/营养剂养成偏向，映射到 5.0 原版融合专属形态表（enemybase1.txt 1000..1033 / 1047 / 1048）。
func pickFusionFormTemp(blendedAttr [4]int, alloc [4]int, feedBonus [4]int) int {
	// 1. 判定主导属性：0=地 1=水 2=火 3=风
	elem := 0
	for i := 1; i < 4; i++ {
		if blendedAttr[i] > blendedAttr[elem] {
			elem = i
		}
	}
	// 2. 判定主导能力偏向（四维综合 + 营养剂权重）
	score := [4]int{
		alloc[0] + feedBonus[0]*2, // 0: 体力
		alloc[1] + feedBonus[1]*2, // 1: 腕力
		alloc[2] + feedBonus[2]*2, // 2: 耐力
		alloc[3] + feedBonus[3]*2, // 3: 敏捷
	}
	bestStat := 0
	for i := 1; i < 4; i++ {
		if score[i] > score[bestStat] {
			bestStat = i
		}
	}
	// 稀有单属性高阶融合特化形态：纯水高攻肥龙「洛奇斯德(1047)」、纯风高敏高攻「缪那(1048)」
	if elem == 1 && blendedAttr[1] >= 80 && bestStat == 1 && score[0] >= score[2] {
		return 1047
	}
	if elem == 3 && blendedAttr[3] >= 80 && bestStat == 3 && score[1] >= 30 {
		return 1048
	}
	// 八大经典 5.0 融合专属形态系（每系对应地/水/火/风四色真实动画模板）
	switch bestStat {
	case 3: // 极速高敏系：休宝/飞翼（雅特拉斯/伊利亚德/米尼奈巴/德拉斯）
		return [4]int{1021, 1022, 1023, 1024}[elem]
	case 1: // 高攻战龙系：肥龙/强攻（奥普萨斯/利普多尔/邦克普斯/拉佛洛斯）
		if score[0] >= score[3]+4 {
			// 高血高攻重装巨熊系（邦欧里/加雷/加古特/邦西普）
			return [4]int{1026, 1027, 1028, 1029}[elem]
		}
		return [4]int{1009, 1010, 1011, 1012}[elem]
	case 2: // 铁壁防御系：西修/哈尔修/弗利修/巴利 或 血防重甲系（法兹蒙特/雷格特/洛克尔/米恩斯特）
		if score[0] >= score[2] {
			return [4]int{1001, 1002, 1003, 1004}[elem]
		}
		return [4]int{1017, 1018, 1019, 1020}[elem]
	default: // 高体均衡/血盾系：高血重装（迪亚古斯/马鲁古斯/尔洛普/卡克普）或全能系（伊亚欧莱/拉格多鲁/西顿克尔/克罗那斯）
		if score[1] >= score[2]+2 && score[3] >= 22 {
			return [4]int{1030, 1031, 1032, 1033}[elem]
		}
		return [4]int{1013, 1014, 1015, 1016}[elem]
	}
}

func (w *World) loadFusionEgg(e *entity) fusionEggState {
	var st fusionEggState
	if e == nil || e.isClone {
		return st
	}
	if val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_fegg:%d", e.char.ID)); err == nil && val != "" {
		_ = json.Unmarshal([]byte(val), &st)
	}
	return st
}

// psFusionEssence 5.0 融合产蛋要的精华（另收石币手续费 精华×500）
const psFusionEssence = 160

// planEraFusion 5.0 融合产蛋：主宠（出战宠）与客宠都会消失，换一颗要喂 10 次营养剂才孵化的融合蛋。
func (w *World) planEraFusion(p, n *entity, bs int, mainPet *Pet, subSlot int, subPet *Pet) psDealPlan {
	if w.getEra(p) < Era50 {
		return psDealFail(w, p, "【5.0 宠物融合】需推进至 5.0《宠物进化史》解锁！")
	}
	if egg := w.loadFusionEgg(p); egg.Active {
		return psDealPlan{Fail: func() { w.openFusionEggMenu(p, n, egg) }}
	}
	if p.pets.Battle != bs || p.pets.Pets[bs] != mainPet || p.pets.Pets[subSlot] != subPet || subSlot == p.pets.Ride || subPet.Away || subPet.Guard {
		return psDealFail(w, p, "【5.0 宠物融合】宠物栏变了，请重新选择客宠。")
	}
	if ok, reason := isFusionEligibleParent(mainPet); !ok {
		return psDealFail(w, p, "【5.0 宠物融合】"+reason)
	}
	if ok, reason := isFusionEligibleParent(subPet); !ok {
		return psDealFail(w, p, "【5.0 宠物融合】"+reason)
	}
	cost := psCost{Essence: psFusionEssence}
	if msg := w.psPayProblem(p, cost, "5.0 宠物融合产蛋"); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "fusion", Title: "【5.0宠物融合】产融合蛋", Ask: "确定要融合这两只宠物吗？", Pets: []int{bs, subSlot}, PetVerb: "融合", Pay: cost,
		Get:   []string{"融合蛋×1（喂10次营养剂后孵化）"},
		Notes: []string{"两只都会消失，孵出的形态与成长随机"},
		Exec:  func() { w.execEraFusion(p, n, bs, mainPet, subSlot, subPet) },
	}}
}

// execEraFusion 融合产蛋的成交部分（双亲、费用、蛋同一次写入）。
func (w *World) execEraFusion(p, n *entity, bs int, mainPet *Pet, subSlot int, subPet *Pet) {
	const fusEssence = psFusionEssence
	fusGold := psFeeGold(0, fusEssence)
	eco := w.loadPetEco(p)
	temp := w.game.Battle.Temps[mainPet.TempNo]
	if temp == nil {
		return
	}
	// 计算融合蛋遗传潜力：70% 主宠 + 30% 客宠，并按双亲属性 70/30 混合决定后续 5.0 专属形态属性
	var newAlloc [4]int
	var blendedAttr [4]int
	for k := 0; k < 4; k++ {
		blended := (mainPet.Alloc[k]*7 + subPet.Alloc[k]*3 + 5) / 10
		capVal := temp.Base[k] + 5
		newAlloc[k] = min(capVal, max(temp.Base[k], blended)+w.rnd.IntN(2))
		blendedAttr[k] = (mainPet.Attr[k]*7 + subPet.Attr[k]*3 + 5) / 10
	}
	// 按 5.0 官方融合规则：提取主宠与客宠首个非普攻/防御的招牌技能，供孵化后继承
	pickSigSkill := func(pt *Pet, exclude int) (int, string) {
		limit := max(1, min(len(pt.Skills), pt.Slot))
		for _, sid := range pt.Skills[:limit] {
			if sid <= 0 || sid == exclude {
				continue
			}
			sk := w.game.Battle.Skills[sid]
			if sk == nil || sk.Func == "PETSKILL_Attack" || sk.Func == "PETSKILL_NormalAttack" || sk.Func == "PETSKILL_Guard" {
				continue
			}
			return sid, sk.Name
		}
		return -1, ""
	}
	mainSkill, _ := pickSigSkill(mainPet, -1)
	inheritedSkill, inheritedName := pickSigSkill(subPet, mainSkill)
	mainName, subName := mainPet.Name, subPet.Name
	eggSum := newAlloc[0] + newAlloc[1] + newAlloc[2] + newAlloc[3]
	eggRank := 5
	for i, lo := range []int{130, 100, 95, 85, 80, 0} {
		if eggSum >= lo {
			eggRank = i
			break
		}
	}
	egg := fusionEggState{
		Active:         true,
		EnemyID:        mainPet.EnemyID,
		TempNo:         mainPet.TempNo,
		MainName:       mainName,
		SubName:        subName,
		Alloc:          newAlloc,
		BlendedAttr:    blendedAttr,
		Rank:           eggRank,
		MainSkill:      mainSkill,
		InheritedSkill: inheritedSkill,
		InheritedName:  inheritedName,
		FeedCount:      0,
		FeedMax:        10,
	}
	// 先构造完整事务快照并原子落库，确认成功后再修改内存并回包（杜绝双亲与蛋/费用部分提交！）
	nextEco := eco
	nextEco.GeneEssence -= fusEssence
	nextPets := *p.pets
	nextPets.Pets[bs] = nil
	nextPets.Battle = -1
	nextPets.Standby &^= 1 << bs
	nextPets.Pets[subSlot] = nil
	nextPets.Standby &^= 1 << subSlot
	nextChar := p.char
	nextChar.Gold -= fusGold
	nextChar.Pets = nextPets.String()
	nextChar.Items = p.inv.String()
	ecoBytes, _ := json.Marshal(nextEco)
	eggBytes, _ := json.Marshal(egg)
	kvs := map[string]string{
		fmt.Sprintf("ps_peteco:%d", p.char.ID): string(ecoBytes),
		fmt.Sprintf("ps_fegg:%d", p.char.ID):   string(eggBytes),
	}
	if err := w.db.SaveProgressAndKV(context.Background(), nextChar, kvs); err != nil {
		w.sysMsg(p, "【5.0 宠物融合】存档写入失败，双亲与费用均已原样保留，请稍后重试。", colorRed)
		return
	}
	*p.pets = nextPets
	p.char = nextChar
	p.setEssenceCache(nextEco.GeneEssence)
	w.itemsChanged(p)
	w.petsChanged(p)
	w.sendStatus(p)
	extra := ""
	if inheritedName != "" {
		extra = fmt.Sprintf("（携遗传技【%s】）", inheritedName)
	}
	w.sysMsg(p, fmt.Sprintf("【5.0 融合蛋诞生】「%s」与「%s」成功融合产出一颗融合蛋%s！请定期喂养 10 次营养剂（每 15 秒 1 次，可定向培养体/攻/防/敏）后孵化！",
		mainName, subName, extra), colorYellow)
	w.openFusionEggMenu(p, n, egg)
}

func (w *World) handleFusionEggAction(p, n *entity, idx int) {
	egg := w.loadFusionEgg(p)
	if !egg.Active {
		w.sysMsg(p, "【融合蛋】当前没有正在培育的融合蛋。", colorYellow)
		return
	}
	switch idx {
	case 1, 2, 3, 4:
		if egg.FeedCount >= egg.FeedMax {
			w.sysMsg(p, "【融合蛋】已喂满 10/10 次，可直接点击「孵化融合蛋」！", colorYellow)
			w.openFusionEggMenu(p, n, egg)
			return
		}
		const feedCooldown = 15
		const feedCost = 5000
		now := time.Now().Unix()
		if egg.LastFeedUnix > 0 && now-egg.LastFeedUnix < feedCooldown {
			rem := feedCooldown - (now - egg.LastFeedUnix)
			w.sysMsg(p, fmt.Sprintf("【融合蛋】蛋宝宝正在吸收营养，请 %d 秒后再喂养！", rem), colorYellow)
			return
		}
		if p.char.Gold < feedCost {
			w.sysMsg(p, fmt.Sprintf("石币不足！喂养营养剂需要 %d 石币。", feedCost), colorRed)
			return
		}
		statNames := []string{"体力", "腕力", "耐力", "敏捷"}
		statIdx := idx - 1
		nextEgg := egg
		nextEgg.FeedCount++
		nextEgg.FeedBonus[statIdx]++
		nextEgg.LastFeedUnix = now
		nextChar := p.char
		nextChar.Gold -= feedCost
		eggBytes, _ := json.Marshal(nextEgg)
		if err := w.db.SaveProgressAndKV(context.Background(), nextChar, map[string]string{
			fmt.Sprintf("ps_fegg:%d", p.char.ID): string(eggBytes),
		}); err != nil {
			w.sysMsg(p, "【融合蛋】喂养存档写入失败，费用未扣除，请稍后重试。", colorRed)
			return
		}
		p.char = nextChar
		egg = nextEgg
		w.sendStatus(p)
		w.sysMsg(p, fmt.Sprintf("【融合蛋喂养 %d/%d】喂下【%s营养剂】，蛋壳微微颤动！（体+%d 攻+%d 防+%d 敏+%d）",
			egg.FeedCount, egg.FeedMax, statNames[statIdx], egg.FeedBonus[0], egg.FeedBonus[1], egg.FeedBonus[2], egg.FeedBonus[3]), colorYellow)
		if egg.FeedCount < egg.FeedMax {
			return
		}
		w.sysMsg(p, "【融合蛋成熟】已喂满 10 次营养剂，蛋壳出现裂纹，快点「孵化融合蛋」迎接 5.0 专属融合宠！", colorYellow)
		w.openFusionEggMenu(p, n, egg)

	case 5:
		if egg.FeedCount < egg.FeedMax {
			w.sysMsg(p, fmt.Sprintf("【融合蛋】尚未成熟（当前喂养 %d/%d 次），请继续喂养营养剂！", egg.FeedCount, egg.FeedMax), colorRed)
			return
		}
		freeSlot := -1
		for i := 0; i < len(p.pets.Pets); i++ {
			if p.pets.Pets[i] == nil {
				freeSlot = i
				break
			}
		}
		if freeSlot < 0 {
			w.sysMsg(p, "【融合蛋】宠物栏已满，请先腾出 1 个空位再孵化！", colorRed)
			return
		}
		// 按 5.0 原版融合专属形态表（enemybase1.txt 1000..1033 / 1047 / 1048）选定真实融合新形态！
		blendedAttr := egg.BlendedAttr
		if blendedAttr == [4]int{} {
			if src := w.game.Battle.Temps[egg.TempNo]; src != nil {
				blendedAttr = src.Attr
			} else {
				blendedAttr = [4]int{50, 50, 0, 0}
			}
		}
		formTempNo := pickFusionFormTemp(blendedAttr, egg.Alloc, egg.FeedBonus)
		temp := w.game.Battle.Temps[formTempNo]
		if temp == nil {
			temp = w.game.Battle.Temps[egg.TempNo]
		}
		if temp == nil {
			w.sysMsg(p, "【融合蛋】融合蛋模板异常，无法孵化。", colorRed)
			return
		}
		// 汇总双亲遗传 + 营养剂倾向，以 5.0 融合专属形态模板 Base 为绝对锚点封顶（彻底杜绝滚雪球）
		var finalAlloc [4]int
		const fusionMaxSum = 140
		for k := 0; k < 4; k++ {
			baseBlend := (temp.Base[k] + egg.Alloc[k] + 1) / 2
			bonus := (egg.FeedBonus[k] + 1) / 2
			capVal := temp.Base[k] + 6
			finalAlloc[k] = min(capVal, max(temp.Base[k]-2, baseBlend+bonus))
		}
		if fSum := finalAlloc[0] + finalAlloc[1] + finalAlloc[2] + finalAlloc[3]; fSum > fusionMaxSum {
			for excess := fSum - fusionMaxSum; excess > 0; excess-- {
				best := 0
				for k := 1; k < 4; k++ {
					if finalAlloc[k] > finalAlloc[best] {
						best = k
					}
				}
				finalAlloc[best]--
			}
		}
		fSum := finalAlloc[0] + finalAlloc[1] + finalAlloc[2] + finalAlloc[3]
		fRank := 5
		for i, lo := range []int{130, 100, 95, 85, 80, 0} {
			if fSum >= lo {
				fRank = i
				break
			}
		}
		work := finalAlloc
		for i := 0; i < 10; i++ {
			work[w.rnd.IntN(4)]++
		}
		initNum := max(1, temp.InitNum)
		vit, str, tgh, dex := initNum*work[0], initNum*work[1], initNum*work[2], initNum*work[3]
		skills := [7]int{-1, -1, -1, -1, -1, -1, -1}
		for i := 0; i < len(skills) && i < len(temp.Skills); i++ {
			skills[i] = temp.Skills[i]
		}
		if skills[0] < 0 {
			skills[0] = 1 // 普攻
		}
		slotCap := max(4, min(7, temp.Slot))
		addInherited := func(sid int) {
			if sid <= 0 || slices.Contains(skills[:slotCap], sid) {
				return
			}
			for k := 0; k < slotCap; k++ {
				if skills[k] < 0 {
					skills[k] = sid
					return
				}
			}
		}
		addInherited(egg.MainSkill)
		addInherited(egg.InheritedSkill)
		pet := &Pet{
			TempNo:   temp.TempNo,
			EnemyID:  egg.EnemyID,
			Name:     temp.Name,
			Owner:    p.char.ID,
			Sprite:   temp.Image,
			Level:    1,
			GetLevel: 1,
			Vital:    vit,
			Str:      str,
			Tgh:      tgh,
			Dex:      dex,
			Alloc:    finalAlloc,
			Rank:     fRank,
			Attr:     temp.Attr,
			Resist:   temp.Status,
			Skills:   skills,
			Slot:     slotCap,
			ModAI:    max(50, temp.ModAI),
			Rare:     temp.Rare,
			Critical: temp.Critical,
			Counter:  temp.Counter,
			Born:     &[4]int{vit, str, tgh, dex},
			IsFusion: true,
		}
		pet.HP = w.petMaxHP(pet)

		// 原子提交：清空融合蛋 KV + 写入含新融合宠的角色进度，失败绝不丢蛋！
		nextPets := *p.pets
		nextPets.Pets[freeSlot] = pet
		if nextPets.Battle < 0 {
			nextPets.Battle = freeSlot
		}
		nextChar := p.char
		nextChar.Pets = nextPets.String()
		emptyEggBytes, _ := json.Marshal(fusionEggState{})
		if err := w.db.SaveProgressAndKV(context.Background(), nextChar, map[string]string{
			fmt.Sprintf("ps_fegg:%d", p.char.ID): string(emptyEggBytes),
		}); err != nil {
			w.sysMsg(p, "【融合蛋】孵化存档写入失败，成熟的融合蛋已完整保留，请稍后重试！", colorRed)
			return
		}
		*p.pets = nextPets
		p.char = nextChar
		w.recordPokedex(p, pet)
		w.petsChanged(p)
		extra := ""
		if egg.InheritedName != "" {
			extra = fmt.Sprintf("，遗传招牌技【%s】", egg.InheritedName)
		}
		w.sysMsg(p, fmt.Sprintf("【5.0 融合蛋孵化成功】历经 10 次营养剂培育，全新 5.0 融合专属形态「%s」（%d格技）破壳而出%s！",
			pet.Name, pet.Slot, extra), colorYellow)
	}
}

// ---------------- 8.0 通关特典：四圣兽专属骑乘证（骑乘证 V2 表 pseconomy_v2.go，统一交 1转140 对应本体，0精华0点券） ----------------

func (w *World) openSacredFourRides(p, n *entity) {
	w.openRideCertV2Menu(p, n)
}

// ---------------- 版本渐进式装备精炼（2.5:+3 → 3.0:+5 → 4.0:+7 → 5.0:+8 → 6.0:+9 → 7.0+:+10） ----------------

func refineBonusForItem(def *data.ItemDef, lv int) (atk, defv, quick, hp int) {
	if def == nil || lv <= 0 {
		return
	}
	switch data.EquipSlot(def.Type) {
	case data.SlotArm: // 武器
		return lv * 3, 0, lv, 0
	case data.SlotHead, data.SlotBody: // 头盔/防具
		return 0, lv * 3, 0, lv * 15
	default: // 饰品/腰带/手环等
		return lv, lv, lv, lv * 20
	}
}

func affixBonus(affix string) (atk, defv, quick, crit, avoid int) {
	switch affix {
	case "会心":
		return 0, 0, 0, 6, 0
	case "疾风":
		return 0, 0, 8, 0, 5
	case "刚毅":
		return 0, 10, 0, 0, 4
	case "猛击":
		return 10, 0, 0, 4, 0
	}
	return
}

// openRefinePicker 装备精炼（精炼装备铁匠里进来）：「你的装备」清单（2026-11-28 原版道具店样式，第二批）——身上穿着的装备每件一行，
// 名称「武器名 +3」，单位 / 价钱写下一次精炼要付的（石币，+4 起加点券，点券另收石币手续费，与成交时扣的一样），说明区写成功率与上限；
// 已达当前版本上限的灰字写「已达上限」。点一件 → 确认窗「确定要精炼……吗？是 / 否」→ 成交（原来中间那一层只有一行的「精炼 +N」窗口并进了确认窗）。
func (w *World) openRefinePicker(p, n *entity) {
	capLv := eraRefineCap(w.getEra(p))
	var rows []psShopRow
	for slot := 0; slot < data.EquipSlots; slot++ {
		it := p.inv[slot]
		if it == nil {
			continue
		}
		def := w.game.Items[it.ID]
		if def == nil {
			continue
		}
		r := psShopRow{name: fmt.Sprintf("%s +%d", def.Name, it.Refine), act: psActDeal}
		lines := []string{fmt.Sprintf("现在 +%d，当前版本上限 +%d", it.Refine, capLv)}
		if it.Affix != "" {
			lines[0] += "　词条：" + it.Affix
		}
		if it.Refine >= capLv {
			r.sealed, r.state, r.blank = true, "已达上限", true
			lines = append(lines, "已达当前版本精炼上限，请推进到更高版本。")
		} else {
			rc := refineCost(it.Refine)
			r.pay = &rc
			lines = append(lines, fmt.Sprintf("精炼 +%d → +%d：成功率 %d%%", it.Refine, it.Refine+1, refineRate(it.Refine)), "失败不碎装、不掉级，但费用不退")
			if rc.Voucher > 0 {
				lines = append(lines, psFeeLine(rc.Voucher, 0))
			}
		}
		r.info = strings.Join(lines, "\n")
		rows = append(rows, r)
		if len(rows) >= 6 {
			break
		}
	}
	msg := fmt.Sprintf("身上穿着的装备，当前上限 +%d。\n点一件，再确认。", capLv)
	if len(rows) == 0 {
		msg = "身上没有穿装备：请先穿上要精炼的\n武器 / 防具 / 饰品。"
	}
	w.psPlainSend(p, n, psSeqRefinePick, "你的装备", msg, rows, nil)
}

// handleRefinePick 「你的装备」清单的回传：idx 是清单第几行，点一件就出确认窗。
func (w *World) handleRefinePick(p, n *entity, idx int) {
	var eqSlots []int
	for slot := 0; slot < data.EquipSlots; slot++ {
		if it := p.inv[slot]; it != nil && w.game.Items[it.ID] != nil {
			eqSlots = append(eqSlots, slot)
			if len(eqSlots) >= 6 {
				break
			}
		}
	}
	if idx < 1 || idx > len(eqSlots) {
		return
	}
	slot := eqSlots[idx-1]
	p.refineSlot = slot
	it := p.inv[slot]
	if it == nil {
		return
	}
	w.psOffer(p, func([]int) psDealPlan { return w.planRefine(p, slot, it) })
}

// refineRate 精炼成功率：+1~+3 100%，+4~+6 80%，+7~+8 65%，+9~+10 50%（cur 是现在的精炼值），失败绝不碎装不掉级。
func refineRate(cur int) int {
	switch {
	case cur >= 8:
		return 50
	case cur >= 6:
		return 65
	case cur >= 3:
		return 80
	}
	return 100
}

// refineCost 精炼一次的价钱：石币 (cur+1)×5000，+4 起另收点券 (cur-2)×35（点券另收石币手续费，红线 4）。
func refineCost(cur int) psCost {
	c := psCost{Gold: (cur + 1) * 5000}
	if cur >= 3 {
		c.Voucher = (cur - 2) * 35
	}
	return c
}

func (w *World) planRefine(p *entity, slot int, it *Item) psDealPlan {
	if p.inv[slot] != it {
		return psDealFail(w, p, "【装备精炼】装备换过了，请重新选择。")
	}
	def := w.game.Items[it.ID]
	if def == nil {
		return psDealPlan{Fail: func() {}}
	}
	era := w.getEra(p)
	capLv := eraRefineCap(era)
	if it.Refine >= capLv {
		return psDealPlan{Fail: func() {
			w.sysMsg(p, fmt.Sprintf("【装备精炼】「%s」已达当前版本（%s）精炼上限 +%d！请推进到更高版本解锁更高上限。", def.Name, eraShortLabel(era), capLv), colorYellow)
		}}
	}
	cost := refineCost(it.Refine)
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("精炼至 +%d ", it.Refine+1)); msg != "" {
		return psDealFail(w, p, msg)
	}
	rate := refineRate(it.Refine)
	cur := it.Refine
	d := &psDeal{Key: "refine", Title: fmt.Sprintf("【装备精炼】%s +%d→+%d", def.Name, cur, cur+1), Ask: fmt.Sprintf("确定要精炼「%s」+%d→+%d吗？", def.Name, cur, cur+1), Pay: cost,
		Get: []string{fmt.Sprintf("成功率%d%%：成功升到+%d", rate, cur+1)},
		Exec: func() {
			feeNote := ""
			if fee := w.psPay(p, cost); fee > 0 {
				feeNote = fmt.Sprintf("（含 %d 石币手续费）", fee)
			}
			if w.rnd.IntN(100) < rate {
				it.Refine++
				w.itemsChanged(p)
				w.sendStatus(p)
				w.saveProgress(p)
				atk, df, qk, hp := refineBonusForItem(def, it.Refine)
				w.sysMsg(p, fmt.Sprintf("【装备精炼成功】「%s」升至 +%d（累计加成 攻+%d 防+%d 敏+%d 血+%d）！%s", def.Name, it.Refine, atk, df, qk, hp, feeNote), colorYellow)
			} else {
				w.itemsChanged(p)
				w.saveProgress(p)
				w.sysMsg(p, fmt.Sprintf("【装备精炼】本次冲 +%d 差了一点火花（装备完好无损未掉级），请再接再厉！%s", it.Refine+1, feeNote), colorRed)
			}
		}}
	if rate < 100 {
		d.Get = append(d.Get, "失败不碎装、不掉级，但费用不退")
	}
	return psDealPlan{Deal: d}
}

// ---------------- 版本纪元终章 Boss 推进战 ----------------

func (w *World) startEraBossChallenge(e *entity) { w.startEraBossChallengeAt(e, nil) }

// startEraBossChallengeAt n 是版本纪元导师；晋级条件没达到时写在聊天栏（导师窗口里这一行已经灰掉写了条件，点不到这里；2026-11-28 起不再开条件信息窗）。
func (w *World) startEraBossChallengeAt(e, n *entity) {
	era := w.getEra(e)
	if eraBeyondCap(nextEra(era)) { // 封顶了，没有可晋级的下一代
		return
	}
	if era >= EraCleared {
		w.sysMsg(e, "【版本纪元】你已通关全部 2.5 → 8.0 纪元主线！可随时前往解锁四圣兽专属骑乘或挑战30层试炼塔。", colorYellow)
		return
	}
	if e.fight != nil || e.watch != nil {
		w.sysMsg(e, "已在战斗中！", colorRed)
		return
	}
	if e.isFollower() {
		w.sysMsg(e, "请由队长发起版本终章挑战。", colorRed)
		return
	}
	def := getEraDef(era)
	if def.GoalEv > 0 { // 2.5：照原版以终章任务（精灵王）为晋级资格，没有 Boss 战；在导师这里对话才晋级
		if w.eraGoalAdvance(e) {
			return
		}
		w.sysMsg(e, fmt.Sprintf("【版本纪元】要开启 %s，还差：完成「%s」。完成后再来找我对话，就能晋级。", eraShortLabel(nextEra(era)), def.GoalName), colorRed)
		return
	}
	if e.char.Trans < def.NeedTrans || (e.char.Trans == def.NeedTrans && e.char.Level < def.NeedLv) {
		w.sysMsg(e, fmt.Sprintf("【版本纪元】挑战【%s】需要人物达到 %d转 %d级（当前 %d转 %d级），请先历练提升！",
			def.BossName, def.NeedTrans, def.NeedLv, e.char.Trans, e.char.Level), colorRed)
		return
	}
	var enemies []*battle.Fighter
	for i, eid := range def.BossEIDs {
		en := w.game.Battle.Enemies[eid]
		if en == nil {
			continue
		}
		tmp := w.game.Battle.Temps[en.TempNo]
		if tmp == nil {
			continue
		}
		spec := battle.EnemySpec{Enemy: en, Temp: tmp, Level: def.BossLv, DropRate: w.Rules.DropRate}
		f := battle.NewEnemy(spec, battle.EnemySlot(i), w.game.Battle.Skills, w.rnd)
		if f.Seed != nil {
			f.Seed.Capture = false
		}
		// 平衡原版超标团本模板（如黑暗精灵王 InitNum=500/全屏必杀魔法、海贼王 InitNum=160、四圣兽高防高攻），
		// 使 2.5→8.0 每一代终章 Boss 既具压迫感与策略性，又契合对应版本单机 5 人队的真实战力曲线
		hpCap := 1000 + era*260
		atkCap := 120 + era*28
		defCap := 80 + era*18
		qkCap := 80 + era*20
		if i > 0 { // 护卫略低于主 Boss
			hpCap = hpCap * 70 / 100
			atkCap = atkCap * 82 / 100
			defCap = defCap * 85 / 100
			qkCap = qkCap * 90 / 100
		}
		if f.MaxHP > hpCap {
			f.MaxHP = hpCap
			f.HP = hpCap
		}
		if f.Atk > atkCap {
			f.Atk = atkCap
		}
		if f.Def > defCap {
			f.Def = defCap
		}
		if f.Quick > qkCap {
			f.Quick = qkCap
		}
		// 替换团本必杀全屏魔法技能（避免低抗魔单机角色首回合被秒），改用经典高伤物理/控制技
		fallback := []int{40, 11, 51, 80, 150}
		for k, sk := range f.Skills {
			if sk != nil && strings.Contains(sk.Func, "Magic") {
				f.Skills[k] = w.game.Battle.Skills[fallback[k%len(fallback)]]
			}
		}
		enemies = append(enemies, f)
	}
	if len(enemies) == 0 {
		return
	}
	w.sysMsg(e, fmt.Sprintf("【版本终章战】开始挑战 %s（Lv.%d，共 %d 只强敌）！推荐使用 ESC 5人分身战术队迎战！", def.BossName, def.BossLv, len(enemies)), colorYellow)
	w.startBattleWith(e, enemies, nil, func(result string, members []*entity) {
		if result != "win" {
			w.sysMsg(e, fmt.Sprintf("【版本终章战】未能击败 %s，请升级装备精炼、培养转生宠或调整5人分身阵容后再战！", def.BossName), colorRed)
			return
		}
		w.setEra(e, nextEra(era))
		totV := w.addVouchers(e, def.RewardV)
		w.saveProgress(e)
		w.sysMsg(e, fmt.Sprintf("【纪元晋级成功】击败 %s！获得 +%d 点券（共%d）！", def.BossName, def.RewardV, totV), colorYellow)
		w.sysMsg(e, "【新版本开启】"+def.UnlockNote, colorYellow)
	})
}

// ---------------- NPC 菜单路由：版本纪元导师（PSHub） & 庄园图鉴铁匠（PSGuild） ----------------

// openBlacksmithHub 精炼装备铁匠（5.0 起才出现）：两行，点一行进下一层——版本装备精炼（你的装备）、宠物装备工坊（8.0 前灰字写「版本未到」）。
func (w *World) openBlacksmithHub(p, n *entity) {
	era := w.getEra(p)
	capLv := eraRefineCap(era)
	rows := []psShopRow{
		{name: "版本装备精炼", act: psActEnter, unitTxt: "石币", priceTxt: psComma(refineCost(0).Gold) + "起",
			info: fmt.Sprintf("把身上穿的装备精炼，当前版本上限 +%d\n成功率随精炼值下降；失败不碎装、不掉级\n+4 起另收点券，点券另收石币手续费", capLv)},
		// 宠物装备是 8.0 的内容：8.0 前这一行照样列出，灰掉、写「版本未到」、按不了（openHubPetEquip 还会再查一次纪元）
		{name: "宠物装备工坊", act: psActEnter, unitTxt: "点券", priceTxt: psComma(petEquipWorkshopCostV),
			info: "点券买宠物装备，每件另收石币手续费\n要推进到 8.0 版本才开放"},
	}
	if era < Era80 {
		rows[1].sealed, rows[1].state = true, psStateVer
	}
	w.psPlainSend(p, n, psSeqBlacksmith, "精炼装备铁匠", getEraDef(era).Ver+"：精炼装备，或买宠物装备。\n点一项进去。", rows, nil)
}

// eraGoalReady：这一代以终章任务晋级（eraDef.GoalEv，现在只有 2.5 的精灵王任务），而且已经完成、还没晋级。
func (w *World) eraGoalReady(e *entity) bool {
	if !w.PrivateServer || e == nil || e.isClone || e.kind != "player" {
		return false
	}
	era := w.getEra(e)
	def := getEraDef(era)
	return era < EraCleared && def.GoalEv > 0 && e.eventDone(def.GoalEv)
}

// eraGoalAdvance：在版本纪元导师处对话时呼叫（startEraBossChallenge）。具备资格就晋级下一代（2.5 → 3.0-4.0），
// 发本代的晋级点券与横幅；奖励只发一次（晋级后这一代的 GoalEv 不再适用）。转生会清掉部分 ENDEV，但纪元存在 KV 里，晋级后不会倒退。
func (w *World) eraGoalAdvance(e *entity) bool {
	if !w.eraGoalReady(e) {
		return false
	}
	era := w.getEra(e)
	def := getEraDef(era)
	to := nextEra(era)
	w.setEra(e, to)
	totV := w.addVouchers(e, def.RewardV)
	w.saveProgress(e)
	w.sendStatus(e) // 状态卡的点券跟着变
	w.sendQuests(e) // 任务总览的锁、阶段指引跟着纪元变
	w.sysMsg(e, fmt.Sprintf("【纪元晋级】你完成了「%s」，版本纪元导师为你开启 %s！获得 +%d 点券（共%d）。", def.GoalName, eraShortLabel(to), def.RewardV, totV), colorYellow)
	w.sysMsg(e, "【新版本开启】"+def.UnlockNote, colorYellow)
	return true
}

// notifyEraReady：具备晋级资格但还没找导师时，每次上线（或刚完成终章任务时）提示一次去哪里晋级。sendQuests 呼叫。
func (w *World) notifyEraReady(e *entity) {
	if e == nil || e.eraReadyTold || !w.eraGoalReady(e) {
		return
	}
	e.eraReadyTold = true
	era := w.getEra(e)
	w.sysMsg(e, fmt.Sprintf("【纪元晋级资格】你已完成「%s」！请到%s对话，开启 %s 新纪元。", getEraDef(era).GoalName, eraMentorWhere, eraShortLabel(nextEra(era))), colorYellow)
}

// migrateMergedEra：上线时把旧档的纪元升到「3.0-4.0」（用户 2026-12-01 定：3.0、4.0 对所有人完全开放，不用找导师、不用做任务），并补发还没领过的晋级奖励，只发一次：
//   - 旧档停在 2.5（没存过、或存的是 1）：补发完整的晋级奖励 eraMergedRewardV（原来要完成精灵王、找导师晋级时才发的那一次点券）；
//   - 旧档停在 3.0（ps_era=2，合并前）：补发 eraLegacy30Topup 的差额（那时已领过 40）；
//   - 旧档已经晋级到 3.0-4.0 以上：早领过了，什么都不补；
//   - 新角色：出生时（grantBornStarterKit）就记下「已处理」，什么都不补（本来就是 3.0-4.0，没有「丢掉」什么）。
//
// 做完在 KV ps_era_open:<角色> 记一笔，以后上线不再处理（所以奖励只会发一次）。纪元本身写回 ps_era（存着 5.0 以上的旧档不动：getEra 读出来夹在封顶里，封顶放开就还在）。
func (w *World) migrateMergedEra(e *entity) {
	if !w.PrivateServer || e == nil || e.isClone || e.kind != "player" {
		return
	}
	ctx := context.Background()
	flagKey := fmt.Sprintf("ps_era_open:%d", e.char.ID)
	if v, err := w.db.GetKV(ctx, flagKey); err == nil && v == "1" {
		return
	}
	// 点券压缩（÷10，migrateVouchersX10）还没做完就先不处理：补发的数额是压缩之后的单位，加在没压缩的余额上会被压缩吃掉九成；
	// 压缩失败（写库出错）下次上线会重试，这里也跟着下次再来，什么都不写（所以旧档的纪元与「已处理」标记都留着没动）。
	if v, err := w.db.GetKV(ctx, fmt.Sprintf("ps_voucher_x10:%d", e.char.ID)); err != nil || strings.TrimSpace(v) != "1" {
		return
	}
	key := fmt.Sprintf("ps_era:%d", e.char.ID)
	val, _ := w.db.GetKV(ctx, key)
	stored, _ := strconv.Atoi(strings.TrimSpace(val)) // 没存过 = 0
	reward := 0
	switch {
	case stored >= Era40:
	case stored == Era30:
		reward = eraLegacy30Topup
	default:
		reward = eraMergedRewardV
	}
	if stored < Era40 {
		_ = w.db.PutKV(ctx, key, strconv.Itoa(Era40))
	}
	e.eraCache = max(stored, Era40)
	_ = w.db.PutKV(ctx, flagKey, "1")
	if reward == 0 {
		return
	}
	totV := w.addVouchers(e, reward)
	w.sendStatus(e)
	w.sysMsg(e, fmt.Sprintf("【纪元开放】%s 已对所有人开放，你的纪元已升为 %s，补发晋级奖励 +%d 点券（共%d）。", eraShortLabel(Era40), eraShortLabel(Era40), reward, totV), colorYellow)
}
