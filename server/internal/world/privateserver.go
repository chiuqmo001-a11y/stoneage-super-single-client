package world

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 私服单机养成扩展系统（入口：新手礼包、点券存取、原地遇敌、2009 大厅 NPC 的对话与窗口回传、GM 指令）：
// 1. 新角色出生自动发放新手礼包（新手猛毒枪 + 新手滋润铠（免气滋润 Lv3）+ 2 万石币 + 10 点券 + 同色老虎坐骑 + 随机五色人龙）。
// 2. 战斗胜利的石币与 1% 点券彩蛋走 pseconomy_v2.go；原地遇敌（/eo）是服务端原地恶魔宝石模式（校验 ProbMax > 0 + 战后安全冷却窗口）。
// 3. 养成 NPC 都在渔村 24H 便利商店（2009）室内大厅；兑换、精华、骑乘证等规则以 pseconomy_v2.go / psequip_v2.go 为准。
//    所有宠物成长与档次严格遵循原版 EnemyRank + CHAR_PetLevelUp + petTransAns/petReborn 规则！
//    所有 select 菜单严格使用 "1\n标题\n..."，每行 <= 17 全角字且每页 <= 6 项，绝不错位！

const (
	psSeqBasicMain = 9200 // 初级军需官
	psSeqMidMain   = 9210 // 中级点券商城
	psSeqExMain    = 9220 // 高级点券商城（表 A）
	psSeqTrainMain = 9230 // 宠物培育大师

	// 原地遇敌战后安全间隔（留出时间给玩家吃肉/关EO/换宠/回村）
	stayBattleCooldown = 2500 * time.Millisecond
)

type psItemOffer struct {
	ItemID int
	Label  string // 严格 <= 17 全角字，防止换行错位
	Price  int
}

type psSkillOffer struct {
	SkillID int
	Label   string
	Price   int // 石币
}

const psHallFloor = 2009 // 玛丽娜丝24H便利商店（40×60 宽敞室内商业大厅，渔村 73,103 门进）

// initPrivateServerNPCs 将所有贩卖与养成 NPC 整齐安置在「玛丽娜丝的便利商店(2009)」室内大厅，
// 保持渔村户外(2000)清爽整洁（不放任何摊位；拍卖行是左上角菜单的随身窗口）。
func (w *World) initPrivateServerNPCs() {
	w.registerStarterItemDefs()
	w.registerEncounterOnlyItems()
	w.registerPSShopItems() // 1 小时 3 倍智慧果、点券宠物蛋（psshopitems.go）
	w.registerPerfectItem() // 极品人卡（psperfect.go）
	type def = psHallNPCDef
	// 大厅摆位（2026-11-27 重排，同类站一排、间距 3 格、面前一格都能站；进门在 (10,25)~(10,26)，y=25~27 是中间的走道不放人）：
	//   北翼 y=14 面南：宠物类（培育大师、玛蕾菲雅精华专柜、精华回收所）
	//   中排 y=24 面南：军需 / 商城（初级军需官、中级点券商城、高级点券商城、合成素材行商）
	//   中排 y=28 面北：版本 / 挑战 / 家族（版本纪元导师、试炼之塔守卫、家族庄园总管；精炼装备铁匠 5.0 起才出现，见 psNPCMinEra）
	//   南廊 y=33、38：分版本任务行商（psQuestMerchants，位置不动）
	list := psHallNPCs()
	for i := range list {
		if list[i].floor == 0 {
			list[i].floor = psHallFloor
		}
	}
	// PK 相关（家族踢馆除外）统一放在渔村医院(2005)南半边：PK 专用军需官（含日常/PK高级补血补气）、PK 竞技裁判与模拟 PK 玩家
	list = append(list, def{psPKFloor, 5, 20, 3, 16182, "PK专用军需官", "PSPKShop"})
	// 悬赏官（psbounty.go）：渔村户外卖羽毛的巫女附近、石墙西侧的沙地上（68,64），面向村子
	list = append(list, def{bountyOfficerFloor, bountyOfficerX, bountyOfficerY, bountyOfficerDir, bountyOfficerSpr, "悬赏官", "PSBounty"})
	// 南翼分版本任务行商专廊（1.82-2.0 → 8.0 七位整齐排列在室内 2009）
	for _, qm := range psQuestMerchants {
		list = append(list, def{psHallFloor, qm.X, qm.Y, 0, qm.Sprite, qm.Name, qm.FnName})
	}
	id := npcIDBase + 900000
	for _, d := range list {
		if w.game.Floors[d.floor] == nil {
			continue
		}
		id++
		n := &data.NPC{
			Name:     d.name,
			Floor:    d.floor,
			X:        d.x,
			Y:        d.y,
			Dir:      d.dir,
			Sprite:   d.sprite,
			Function: d.fn,
		}
		e := &entity{
			id:     id,
			kind:   "npc",
			name:   d.name,
			sprite: d.sprite,
			floor:  d.floor,
			x:      d.x,
			y:      d.y,
			dir:    d.dir,
			npc:    n,
		}
		w.addToFloor(e)
	}
	w.initAuction()
	w.initSimPKArena()
	w.initSimWildPlayers() // 渔村收购行已删（2026-11-27 用户定）；偶遇玩家照旧
}

// psHallNPCDef 一位单机 NPC 的摆位。
type psHallNPCDef struct {
	floor, x, y, dir, sprite int
	name, fn                 string
}

// psHallNPCs 24H 大厅（2009）的单机养成 NPC（任务行商另见 psQuestMerchants）。floor 0 = 大厅。
func psHallNPCs() []psHallNPCDef {
	return []psHallNPCDef{
		// 北翼 y=14（面南，面前 y=15）：宠物类
		{0, 14, 14, 4, 16170, "宠物培育大师", "PSPetTrain"},
		{0, 17, 14, 4, 16092, "玛蕾菲雅精华专柜", "PSMMShop"},
		{0, 20, 14, 4, 16046, "精华回收所", "PSPetEco"}, // 原「宠物经济中心」：悬赏搬去渔村羽毛店旁的悬赏官后只剩回收所一项
		// 中排 y=24（面南，面前 y=25）：军需 / 商城
		{0, 14, 24, 4, 16301, "初级军需官", "PSBasicShop"},
		{0, 17, 24, 4, 16090, "中级点券商城", "PSMidShop"},
		{0, 20, 24, 4, 16091, "高级点券商城", "PSExchange"},
		{0, 23, 24, 4, 16095, "合成素材行商", "PSMatShop"},
		// 中排 y=28（面北，面前 y=27）：版本 / 挑战 / 家族；铁匠 5.0 起才出现
		{0, 14, 28, 0, 16742, "版本纪元导师", "PSHub"},
		{0, 17, 28, 0, 16203, "试炼之塔守卫", "PSTower"},
		{0, 20, 28, 0, 16610, "家族庄园总管", "PSGuild"},
		{0, 23, 28, 0, 16017, "精炼装备铁匠", "PSBlacksmith"},
	}
}

// psNPCMinEra 单机自加 NPC 要推进到哪个纪元才看得到、说得上话（npcRequiredEra 会查这张表）。
// 精炼装备铁匠算 5.0 以后的功能（2026-11-27 用户定）：4.0 及之前大厅里看不到它，功能本身不删。
var psNPCMinEra = map[string]int{
	"PSBlacksmith":  Era50,
	"PSQuestShop56": Era50, // 5.0/6.0、7.0、8.0 的任务行商：整个 NPC 都是 5.0 以后的项目，4.0 及之前看不到（2026-11-27 用户定）
	"PSQuestShop70": Era70,
	"PSQuestShop80": Era80,
}

// createAuthenticPet 按原版规则创建一只 Lv.1 宠物（保留真实 EnemyRank，若 high==true 则在原版 ±2 范围内偏向 +1..+2 极品档）。
func (w *World) createAuthenticPet(enemyID int, ownerID int64, high bool) *Pet {
	en := w.game.Battle.Enemies[enemyID]
	if en == nil {
		return nil
	}
	temp := w.game.Battle.Temps[en.TempNo]
	if temp == nil {
		return nil
	}
	s := battle.EnemySpec{Enemy: en, Temp: temp, Level: 1}
	pet := petFromFighter(battle.NewEnemy(s, battle.EnemySlot(0), w.game.Battle.Skills, w.rnd), ownerID)
	if high {
		// 仅在原版允许的 +0..+2 优质范围内重随 Alloc，不破坏原版 Rank 规则
		var alloc [4]int
		for i := 0; i < 4; i++ {
			alloc[i] = max(1, temp.Base[i]+w.rnd.IntN(3)) // +0..+2
		}
		pet.Alloc = alloc
		work := alloc
		for i := 0; i < 10; i++ {
			work[w.rnd.IntN(4)]++
		}
		pet.Vital, pet.Str, pet.Tgh, pet.Dex = temp.InitNum*work[0], temp.InitNum*work[1], temp.InitNum*work[2], temp.InitNum*work[3]
		pet.Born = &[4]int{pet.Vital, pet.Str, pet.Tgh, pet.Dex}
		pet.Rank = data.EnemyRank(temp)
		pet.HP = w.petMaxHP(pet)
	}
	pet.addVariableAI(battle.MaxVariableAI)
	return pet
}

// ---------------- 新角色出生自动礼包 ----------------

// grantBornStarterKit 新角色首次进入世界时自动发放：角色色系匹配的官方 Lv.1 老虎 + 随机五色人龙 + 新手猛毒枪 + 新手滋润铠（免气滋润 Lv3）+ 2万石币 + 10点券（天生可骑匹配虎与雷龙）。
func (w *World) grantBornStarterKit(e *entity) {
	if !w.PrivateServer {
		return
	}
	if e.pets.LearnRide < RidePetLevel {
		e.pets.LearnRide = RidePetLevel
	}
	key := fmt.Sprintf("ps_born_kit:%d", e.char.ID)
	if val, err := w.db.GetKV(context.Background(), key); err == nil && val == "1" {
		return
	}
	_ = w.db.PutKV(context.Background(), key, "1")
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_era_open:%d", e.char.ID), "1") // 新角色本来就是 3.0-4.0，没有要补发的晋级奖励（era.go migrateMergedEra）

	// 基础石币 + 启动点券
	e.char.Gold = min(e.char.Gold+20000, maxGold(e.char.Trans))
	w.addVouchers(e, bornKitVouchers)

	// 新手 Lv.4 开荒两件套（带猛毒精灵的 Lv.4 枪 + 免气恩惠精灵 Lv.4 护甲，不塞肉与废羽毛）
	spear, armor := w.makeStarterLv4Equip()
	if spear != nil {
		w.addItem(e.inv, spear)
	}
	if armor != nil {
		w.addItem(e.inv, armor)
	}

	tigerLabel := "贝鲁卡"
	dragonLabel := "利则诺顿"
	if w.game.Battle != nil {
		// 1. 按角色色系精确匹配官方原版 Lv.1 老虎并自动骑乘 + 从五色 1 代人龙中随机配发 1 只出战宠
		tigerEID, tName, dragonEID, dName := w.starterMatchingTigerAndRenlong(e.char.Sprite)
		tigerLabel, dragonLabel = tName, dName
		if tiger := w.createAuthenticPet(tigerEID, e.char.ID, false); tiger != nil {
			if slot := w.addPet(e, tiger); slot >= 0 && w.mountSprite(e, tiger.Sprite) != 0 {
				e.pets.Ride = slot
			}
		}
		if dragon := w.createAuthenticPet(dragonEID, e.char.ID, false); dragon != nil {
			if slot := w.addPet(e, dragon); slot >= 0 {
				e.pets.Battle = slot
			}
		}
	}
	e.char.Items = e.inv.String()
	e.char.Pets = e.pets.String()
	w.saveProgress(e)
	w.sysMsg(e, fmt.Sprintf("【新手大礼包已自动发放】获得无等级限制「新手猛毒枪 + 新手滋润铠(免气滋润3)」、2万石币、%d点券，已自动骑乘专属坐骑「%s」+随机五色人龙「%s」（全套商铺 NPC 位于渔村 24H 便利商店 2009 内）！", bornKitVouchers, tigerLabel, dragonLabel), colorYellow)
}

// ---------------- 点券存取 & 战斗产出 ----------------

func (w *World) getVouchers(e *entity) int {
	if e.vouchersLoaded {
		return e.vouchers
	}
	val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_voucher:%d", e.char.ID))
	if err == nil && val != "" {
		e.vouchers, _ = strconv.Atoi(val)
	}
	e.vouchersLoaded = true
	return e.vouchers
}

func (w *World) addVouchers(e *entity, delta int) int {
	cur := w.getVouchers(e) + delta
	if cur < 0 {
		cur = 0
	}
	e.vouchers = cur
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_voucher:%d", e.char.ID), strconv.Itoa(cur))
	return cur
}

// awardBattleVouchers 委托给三轨经济引擎：战斗胜利自动掉落石币 + 1% 野外彩蛋点券（灵石照原版由灵兽掉落）。
func (w *World) awardBattleVouchers(e *entity, ft *fight) {
	w.awardBattleEconomy(e, ft)
}

// ---------------- 真正的服务端原地遇敌（恶魔宝石模式） ----------------

func (w *World) tickStayEncount() {
	if w.game.Battle == nil {
		return
	}
	now := w.now()
	for _, e := range w.players {
		if !e.stay || e.fight != nil || e.watch != nil || e.trade != nil || e.stall != nil || e.buying != nil || e.isFollower() {
			continue
		}
		// 视觉战斗演出尚未结束前暂停触发下一场遇敌（防止客户端动画未完服务端抢先开新战导致人物卡「战斗中」状态）
		if !e.stayHoldUntil.IsZero() && now.Before(e.stayHoldUntil) {
			continue
		}
		// 战后留出安全冷却窗口（优先尊重 ASSA 设置的遇敌延迟 stayDelay，方便玩家控制刷怪节奏）
		cd := stayBattleCooldown
		if e.stayDelay > 0 {
			cd = e.stayDelay
		}
		if !e.lastBattleEnd.IsZero() && now.Sub(e.lastBattleEnd) < cd {
			continue
		}
		maxHP, _ := w.maxHPMP(e)
		if !e.staySafeOff && e.char.HP > 0 && maxHP > 0 && e.char.HP*5 < maxHP {
			w.setStay(e, false)
			w.sysMsg(e, "【原地遇敌】耐久力低于 20%，已自动停止原地遇敌。", colorRed)
			continue
		}
		a := w.game.Battle.AreaAt(e.floor, e.x, e.y)
		if a == nil || a.ProbMax <= 0 {
			e.stay = false
			continue
		}
		if w.Rules.EncounterRate <= 0 {
			continue
		}
		w.startBattle(e, a)
	}
}

// stayStopCheck 是原地遇敌的「够数就停」（/eo stopitem）：战斗收场、战利品进了背包之后看一眼，那种道具够数了就马上关原地遇敌并告诉客户端。
// 为什么放在服务端：行动脚本在战斗中不跑，原地遇敌两场之间只隔一两秒，脚本要过好几场才轮到数背包（用户 2026-11-29 实测：
// 灵石满了还多打三场才回村）。按道具件数认，不看空位，所以刚掉进背包、还没处理的肉不会让它提前停。停一次就失效，要再用得重新设。
func (w *World) stayStopCheck(e *entity) {
	if e.stayStopCount <= 0 || !e.stay || e.isClone {
		return
	}
	n := 0
	for i := data.EquipSlots; i < data.ItemSlots; i++ {
		if it := e.inv[i]; it != nil && sameItemName(w.itemName(it), e.stayStopItem) {
			n += it.count()
		}
	}
	if n < e.stayStopCount {
		return
	}
	w.sysMsg(e, fmt.Sprintf("【原地遇敌】「%s」已经有 %d 个，停止原地遇敌。", e.stayStopItem, n), colorYellow)
	e.stayStopItem, e.stayStopCount = "", 0
	w.setStay(e, false)
}

// setStay 开关原地遇敌并送 proto.StayEncount 给客户端（ASSA 的 EO 开关看它，不再比对聊天句子）。
// 只用在 /eo 指令与耐久力过低自动停止：走路、传送客户端自己会关；战败关掉不通知，免得脚本马上又开（防残血连环暴毙）。
func (w *World) setStay(e *entity, on bool) {
	e.stay = on
	if e.client != nil && !e.isClone {
		e.client.Send(&proto.StayEncount{On: on})
	}
}

// handleStayCmd 处理所有玩家可用的 /eo、/qwarp 与 /clone 快捷指令。
func (w *World) handleStayCmd(e *entity, text string) bool {
	if w.handleCloneAndWarpCmd(e, text) || w.handleRideInfoCmd(e, text) || w.handlePokedexWinCmd(e, text) {
		return true
	}
	f := strings.Fields(strings.TrimSpace(text))
	if len(f) == 0 || (f[0] != "/eo" && f[0] != "/stay") {
		return false
	}
	// /eo safe 0|1：外挂的「危险时停止遇敌」开关（2026-11-29 用户要能取消自动停遇敌）。关掉（0）之后，
	// 耐久力低于 20%（tickStayEncount）与战败（fight.go）都不再自动关原地遇敌；不改变原地遇敌现在是开是关，也不回话。
	if len(f) >= 3 && strings.ToLower(f[1]) == "safe" {
		e.staySafeOff = f[2] == "0" || strings.ToLower(f[2]) == "off"
		return true
	}
	// /eo stopitem <道具名> <件数> | /eo stopitem off：背包里这种道具够数了，战斗一收场就关原地遇敌（stayStopCheck）。
	// 不改变原地遇敌现在是开是关，也不回话。
	if len(f) >= 3 && strings.ToLower(f[1]) == "stopitem" {
		e.stayStopItem, e.stayStopCount = "", 0
		if nameArgs, n := splitNameCount(f[2:]); n > 0 { // 名字里有空格的（「风的锁 [风]」）被拆成几段，接回来
			e.stayStopItem, e.stayStopCount = strings.Join(nameArgs, " "), n
		}
		return true
	}
	// 支持 /eo delay <ms> 实时同步 ASSA 快速战斗「遇敌延迟」
	if len(f) >= 3 && strings.ToLower(f[1]) == "delay" {
		if ms, err := strconv.Atoi(f[2]); err == nil && ms >= 200 && ms <= 9900 {
			e.stayDelay = time.Duration(ms) * time.Millisecond
		}
		return true
	}
	next := !e.stay
	if len(f) >= 2 {
		switch strings.ToLower(f[1]) {
		case "on", "1", "start", "开":
			next = true
			if len(f) >= 3 {
				if ms, err := strconv.Atoi(f[2]); err == nil && ms >= 200 && ms <= 9900 {
					e.stayDelay = time.Duration(ms) * time.Millisecond
				}
			}
		case "off", "0", "stop", "关":
			next = false
		}
	}
	if next {
		a := (*data.EncountArea)(nil)
		if w.game.Battle != nil {
			a = w.game.Battle.AreaAt(e.floor, e.x, e.y)
		}
		if a == nil || a.ProbMax <= 0 {
			w.setStay(e, false)
			w.sysMsg(e, "【原地遇敌】当前位置不是遇敌区域（村内安全区无法遇敌，请先到村外或洞窟内再开启）。", colorRed)
			return true
		}
		w.setStay(e, true)
		w.sysMsg(e, "【原地遇敌】恶魔宝石模式已开启！站在原地即可自动遇敌（移动或传送自动停止）。", colorYellow)
	} else {
		w.setStay(e, false)
		if e.fight != nil {
			w.sysMsg(e, "【原地遇敌】已关闭，本场战斗结束后将自动停止。", colorYellow)
		} else {
			w.sysMsg(e, "【原地遇敌】已关闭。", colorYellow)
		}
	}
	return true
}

// ---------------- 工具：严格对齐的 select 菜单构造 ----------------

func psSelectMenu(title string, options []string) string {
	var sb strings.Builder
	sb.WriteString("1\n")
	sb.WriteString(title)
	for _, opt := range options {
		sb.WriteString("\n")
		sb.WriteString(opt)
	}
	return sb.String()
}

// ---------------- NPC 对话入口 ----------------

func (w *World) psTalk(p, n *entity) bool {
	if w.tryTalkQuestMerchant(p, n) {
		return true
	}
	switch n.npc.Function {
	case "PSBasicShop":
		// 常规宠技不在这里卖（统一在渔村宠物店 2003 的饲育员学，petskillshop.go）
		w.openBasicMain(p, n)
		return true

	case "PSMMShop":
		w.openEssenceMMShop(p, n)
		return true

	case "PSPetEco":
		// 精华回收所（寄售、牧场、悬赏 2026-11-27 都拆掉了，直接开回收所；窗口是随身窗口，/ps_petbox 同一个入口）
		w.openPetEcoHub(p)
		return true

	case "PSBounty":
		w.bountyTalk(p, n)
		return true

	case "PSTower":
		w.openHubTower(p, n)
		return true

	case "PSMatShop":
		w.openMatShopMain(p, n)
		return true

	case "PSPKShop":
		w.openPKShopMain(p, n)
		return true

	case "PSMidShop":
		w.openMidMain(p, n)
		return true

	case "PSExchange":
		w.openTableAExchangeMain(p, n)
		return true

	case "PSPetTrain":
		// 宠物培育大师：原版道具店样式的清单，一行一只宠物栏里的宠物（pswin2_pet.go）；宠物图鉴在 ESC 菜单与 /pokedex
		w.openPetTrainMain(p, n)
		return true

	case "PSHub":
		w.openEraHub(p, n)
		return true

	case "PSGuild":
		w.openGuildHub(p, n)
		return true

	case "PSBlacksmith":
		w.openBlacksmithHub(p, n)
		return true

	case "PSPKDuelist":
		w.psPKDuelistTalk(p, n)
		return true

	case "PSPKRef":
		w.psPKRefTalk(p, n)
		return true

	case "PSWildPlayer":
		w.psWildTalk(p, n)
		return true
	}
	return false
}

// ---------------- NPC 窗口回传 ----------------

func (w *World) psWindowReply(p, n *entity, seq, button int, rawData string) bool {
	if button == BtnCancel {
		return true
	}
	// 所有单机 NPC 的窗口（点券商城、培育大师、回收所、专柜、PK 场、试炼塔、铁匠、悬赏官、纪元导师、庄园总管、拍卖行……）
	// 都是原版道具店样式的清单（psshopwin.go 与 pswin2_*.go / pswin3_*.go 登记），回传都在 psShopTableReply
	return w.psShopTableReply(p, n, seq, button, rawData)
}

// psResetCharStats 四维洗点重置（100 点券 + 1 万石币手续费），归入点券商城：先预览再确认。
func (w *World) psResetCharStats(p *entity) {
	w.psOffer(p, func([]int) psDealPlan { return w.planResetCharStats(p) })
}

func (w *World) planResetCharStats(p *entity) psDealPlan {
	cost := psCost{Voucher: 100}
	if msg := w.psPayProblem(p, cost, "四维洗点"); msg != "" {
		return psDealFail(w, p, msg)
	}
	total := p.char.Vital + p.char.Str + p.char.Tgh + p.char.Dex
	return psDealPlan{Deal: &psDeal{Key: "resetstats", Title: "【四维洗点重置】", Ask: "确定要洗点吗？", Pay: cost,
		Get:   []string{fmt.Sprintf("体腕耐敏归零，返还%d点潜能点", total), "血、气回满"},
		Notes: []string{fmt.Sprintf("现在：体%d 腕%d 耐%d 敏%d", p.char.Vital, p.char.Str, p.char.Tgh, p.char.Dex)},
		Exec: func() {
			p.char.Vital, p.char.Str, p.char.Tgh, p.char.Dex = 0, 0, 0, 0
			p.char.Points += total
			maxHP, maxMP := w.maxHPMP(p)
			p.char.HP, p.char.MP = maxHP, maxMP
			fee := w.psPay(p, cost)
			w.sysMsg(p, fmt.Sprintf("洗点成功！返还 %d 点潜能点（消耗 %d 券 + %d 石币，剩余 %d 点券）。", total, cost.Voucher, fee, w.getVouchers(p)), colorYellow)
		}}}
}

// ---------------- 内部购买辅助函数 ----------------

// psBuyItemGold 用石币买清单第 idx 项（PK 专用军需官）。
func (w *World) psBuyItemGold(p *entity, list []psItemOffer, idx int) {
	if idx < 1 || idx > len(list) {
		return
	}
	entry := list[idx-1]
	def := w.game.Items[entry.ItemID]
	if def == nil {
		w.sysMsg(p, "该商品暂不可用。", colorRed)
		return
	}
	cost := psCost{Gold: entry.Price}
	if !w.psCheckPay(p, cost, "购买"+def.Name) {
		return
	}
	if w.addItem(p.inv, w.newItem(def)) < 0 {
		w.sysMsg(p, "道具栏已满！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("花费 %d 石币购得 %s。", entry.Price, def.Name), colorYellow)
}

// ---------------- 实时 GM 规则与私服指令 ----------------

func (w *World) gmPrivateCommand(e *entity, f []string, reply func(string, ...any)) (handled bool, ok bool) {
	switch f[0] {
	case "/rules":
		reply("当前规则：经验=%.2gx | 掉率=%.2gx | 遇敌=%.2gx | 移速=%.2gx | 战速=%.2gx | 共享经验=%v | 敌人防御=%v | 穿墙=%v | 点券=%d",
			w.Rules.ExpRate, w.Rules.DropRate, w.Rules.EncounterRate, w.Rules.WalkSpeed, w.Rules.BattleSpeed,
			w.Rules.ShareExp, w.Rules.EnemyGuardRate, e.noclip, w.getVouchers(e))
		return true, true

	case "/setrule":
		if len(f) < 3 {
			reply("用法：/setrule <expRate|dropRate|encounterRate|walkSpeed|battleSpeed|shareExp|enemyGuardRate|petDeathLoss> <数值>")
			return true, true
		}
		key, val := strings.ToLower(f[1]), f[2]
		fv, err := strconv.ParseFloat(val, 64)
		switch key {
		case "exprate", "exp":
			if err != nil || fv < 0 || fv > 1000 {
				reply("expRate 需在 0..1000")
				return true, true
			}
			w.Rules.ExpRate = fv
		case "droprate", "drop":
			if err != nil || fv < 0 || fv > 1000 {
				reply("dropRate 需在 0..1000")
				return true, true
			}
			w.Rules.DropRate = fv
		case "encounterrate", "enc", "encounter":
			if err != nil || fv < 0 || fv > 20 {
				reply("encounterRate 需在 0..20（0 表示全图不遇敌）")
				return true, true
			}
			w.Rules.EncounterRate = fv
		case "walkspeed", "walk":
			if err != nil || fv < 0.25 || fv > 4 {
				reply("walkSpeed 需在 0.25..4")
				return true, true
			}
			w.Rules.WalkSpeed = fv
			fl := w.game.Floors[e.floor]
			e.client.Send(&proto.EnterFloor{
				Floor: e.floor, Name: fl.Name, Palette: fl.Palette,
				Width: fl.W, Height: fl.H,
				X: e.x, Y: e.y, Dir: e.dir, Step: w.clientStepMs(), MapVer: w.floorVer(e.floor),
			})
		case "battlespeed", "bspeed":
			if err != nil || fv < 0.25 || fv > 16 {
				reply("battleSpeed 需在 0.25..16")
				return true, true
			}
			w.Rules.BattleSpeed = fv
		case "enemyguardrate", "guard":
			if err != nil || fv < 0 || fv > 1 {
				reply("enemyGuardRate 需在 0..1")
				return true, true
			}
			w.Rules.EnemyGuardRate = fv
		case "petdeathloss":
			if err != nil || fv < 0 || fv > 10 {
				reply("petDeathLoss 需在 0..10")
				return true, true
			}
			w.Rules.PetDeathLoss = fv
		case "shareexp":
			w.Rules.ShareExp = val == "1" || strings.EqualFold(val, "true") || val == "on"
		default:
			reply("未知规则项：%s", f[1])
			return true, true
		}
		reply("已实时更新规则 %s = %s（立即生效）", f[1], val)
		return true, true

	case "/voucher":
		delta := 5000
		if len(f) >= 2 {
			n, err := strconv.Atoi(f[1])
			if err != nil {
				reply("用法：/voucher [增减数量]")
				return true, true
			}
			delta = n
		}
		cur := w.addVouchers(e, delta)
		reply("点券已调整 %+d，当前共有 %d 点券", delta, cur)
		return true, true

	case "/noclip":
		e.noclip = !e.noclip
		reply("穿墙模式：%v", map[bool]string{true: "开启", false: "关闭"}[e.noclip])
		return true, true

	case "/eo", "/stay":
		w.handleStayCmd(e, strings.Join(f, " "))
		return true, true

	case "/mapinfo":
		w.handleMapInfoCmd(e)
		return true, true

	case "/era":
		w.handleEraCmd(e)
		return true, true

	case "/pokedex":
		w.handlePokedexCmd(e)
		return true, true

	case "/setera":
		if len(f) < 2 {
			reply("用法：/setera <纪元编号>（开放内容封顶在 3.0-4.0，所有人都是 3.0-4.0，设更高的也只会停在封顶）")
			return true, true
		}
		n, err := strconv.Atoi(f[1])
		if err != nil || n < Era25 || n > EraCleared {
			reply("纪元编号须在 1..8 之间")
			return true, true
		}
		w.setEra(e, n)
		n = w.getEra(e)
		w.sendStatus(e)
		reply("当前版本纪元：%s（精炼上限+%d，试炼塔上限%d层）", eraShortLabel(n), eraRefineCap(n), eraTowerCap(n))
		return true, true

	case "/saverules":
		if err := w.saveRulesToDisk(); err != nil {
			reply("保存规则失败：%v", err)
			return true, true
		}
		reply("已将当前 GM 规则持久化到 data/rules_override.json（下次重启自动沿用）！")
		return true, true

	case "/rulepreset":
		if len(f) < 2 {
			reply("用法：/rulepreset <classic|normal|fast>")
			return true, true
		}
		switch strings.ToLower(f[1]) {
		case "classic", "1x", "复古":
			w.Rules.ExpRate, w.Rules.DropRate, w.Rules.EncounterRate, w.Rules.WalkSpeed, w.Rules.BattleSpeed = 1, 1, 1, 1, 1
			reply("已切换【原版复古 1x】规则 preset！")
		case "normal", "3x", "单机":
			w.Rules.ExpRate, w.Rules.DropRate, w.Rules.EncounterRate, w.Rules.WalkSpeed, w.Rules.BattleSpeed = 3, 2, 1, 1.5, 3
			reply("已切换【舒适单机 3x】规则 preset！")
		case "fast", "20x", "爽玩":
			w.Rules.ExpRate, w.Rules.DropRate, w.Rules.EncounterRate, w.Rules.WalkSpeed, w.Rules.BattleSpeed = 20, 10, 2, 2.5, 8
			reply("已切换【爽玩私服 20x】规则 preset！")
		default:
			reply("未知预设，可选：classic(1x) / normal(3x) / fast(20x)")
			return true, true
		}
		if fl := w.game.Floors[e.floor]; fl != nil {
			e.client.Send(&proto.EnterFloor{
				Floor: e.floor, Name: fl.Name, Palette: fl.Palette,
				Width: fl.W, Height: fl.H,
				X: e.x, Y: e.y, Dir: e.dir, Step: w.clientStepMs(), MapVer: w.floorVer(e.floor),
				Bgm: fl.DefaultBGM,
			})
		}
		// 同步发一次当前规则以便 ASSA 滑块立即刷新
		reply("当前规则：经验=%.2gx | 掉率=%.2gx | 遇敌=%.2gx | 移速=%.2gx | 战速=%.2gx | 共享经验=%v | 敌人防御=%v | 穿墙=%v | 点券=%d",
			w.Rules.ExpRate, w.Rules.DropRate, w.Rules.EncounterRate, w.Rules.WalkSpeed, w.Rules.BattleSpeed,
			w.Rules.ShareExp, w.Rules.EnemyGuardRate, e.noclip, w.getVouchers(e))
		return true, true
	}
	return false, false
}
