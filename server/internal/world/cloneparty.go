package world

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 单机自建分身战术队（复制自己建立队伍）+ 全玩家快捷传送 + 外挂挂机闭环接口：
//   - /clone add|full|sync|clear|info
//   - /clone role <1..4|all> <dps|healer|control>        设定分身战术定位（输出合击 / 奶妈辅助 / 控场精灵）
//   - /clone preset <grind|boss>                         一键战术阵容预设；同时切配置：boss = 头目战配置（5 转 140 级、整套档案装备、头目打法），grind = 刷怪配置（默认，等级装备跟本体、不补气、35% 才补血）。队伍解散复位成刷怪
//     （抓宠定位与抓宠阵 2026-11-27 用户定取消；旧的 catch 用法回「抓宠定位已取消」）
//   - /clone focus <on|off>                              开关全队输出分身集火本体目标
//   - /clone pet <1..4> <0..4|auto>                      从本体宠物栏指派指定宠物给该分身出战（头目战配置下改记进存档，见 clonecustom.go）
//   - /clone gear <copy|plain>                           刷怪配置的队友装备：copy 抄本体（默认）/ plain 普通套（用户 2026-12-02 批准，cloneplain.go；按角色存，头目战配置与照抄本人时不生效）
//   - /clone reset                                       头目战配置的「重置」：清掉四个位置的定制与存档，回到默认档案（用户 2026-12-02 定，clonecustom.go）
//   - /clone mirror [on|off]                             开关「照抄本人」：分身的形象、名字、四项能力、战宠、骑宠都和本体一样（默认关；不带参数就切换）
//   - /qwarp <floor> <x> <y>                             全玩家分类快捷传送（全队同步）
//   - /ps_nurseheal                                      渔村护士快捷满血满气恢复（供 ASSA 自动回村补给闭环使用）
//   - /petrecycle <slot>                                 放生指定格位未满 120 级的宠物、返 100 石币；120 级以上的只能去精华回收所回收（外挂已不再用它分解：只剩算档页「放生(+100石)」钮，且该钮只出现在未满 120 级的宠物上）
//   - 另有 /ps_bank、/ps_auction（拍卖行）、/ps_pk、/storage、/fameex、/pokedex 等单机指令也在 handleCloneAndWarpCmd 分派

const cloneIDBase = 900_000_000

// visualReturnDwell 是画面战斗打完回到地图后、原地遇敌开下一场之前至少停留的时间
const visualReturnDwell = 1500 * time.Millisecond

const (
	cloneRoleDPS     = "dps"
	cloneRoleHealer  = "healer"
	cloneRoleControl = "control"
)

// cloneCatchCancelled 是旧的抓宠定位 / 抓宠阵用法的提示（用户 2026-11-27 定：不需要抓宠阵，定位只留输出、奶妈、控场）。
const cloneCatchCancelled = "【分身战术】抓宠定位与抓宠阵已取消：分身只有输出、奶妈、控场三种定位。要活捉宠物请先 /clone clear 收回分身再抓（分身会把它打死）。"

// isCloneCatchArg：是不是旧的抓宠定位 / 抓宠阵写法。
func isCloneCatchArg(s string) bool {
	switch strings.ToLower(s) {
	case "catch", "cap", "抓", "抓宠", "待机":
		return true
	}
	return false
}

func cloneRoleLabel(r string) string {
	switch r {
	case cloneRoleHealer:
		return "奶妈"
	case cloneRoleControl:
		return "控场"
	default:
		return "输出"
	}
}

func normalizeCloneRole(s string) (string, bool) {
	switch strings.ToLower(s) {
	case "dps", "atk", "attack", "输出", "合击":
		return cloneRoleDPS, true
	case "healer", "heal", "奶", "奶妈", "辅助":
		return cloneRoleHealer, true
	case "control", "ctrl", "cc", "控", "控场", "精灵":
		return cloneRoleControl, true
	}
	return "", false
}

// handleCloneAndWarpCmd 处理所有玩家可用的 /clone、/qwarp、/ps_nurseheal、/petrecycle 指令。
func (w *World) handleCloneAndWarpCmd(e *entity, text string) bool {
	f := strings.Fields(strings.TrimSpace(text))
	if len(f) == 0 {
		return false
	}
	switch f[0] {
	case "/mapinfo":
		w.handleMapInfoCmd(e)
		return true

	case "/era":
		w.handleEraCmd(e)
		return true

	case "/ps_overview":
		w.sendOverviewSync(e)
		return true

	case "/ps_info":
		w.handleStatusInfoChat(e)
		return true

	case "/clan":
		w.handleClanCmd(e)
		return true

	case "/trash":
		// /trash <格位>：把背包那一格的道具整叠销毁，不落地（外挂的自动丢肉、自动清包用，ground.go trashItem）
		if len(f) >= 2 {
			if slot, err := strconv.Atoi(f[1]); err == nil {
				w.trashItem(e, slot)
			}
		}
		return true

	case "/petstore":
		// /petstore <宠物栏第几格>：把那只宠物放进寄放栏（行动脚本用，同 ESC 随身寄放的宠物寄放，psstorage.go）
		w.handlePetStoreCmd(e, f[1:])
		return true

	case "/petfetch":
		// /petfetch <寄放序号>：从寄放栏领回那一只（行动脚本用，同 ESC 随身寄放的领回宠物，psstorage.go）
		w.handlePetFetchCmd(e, f[1:])
		return true

	case "/petpool":
		// /petpool [名字关键字]：把寄放栏里的宠物列给客户端（PetPool，行动脚本读，psstorage.go）
		w.handlePetPoolCmd(e, f[1:])
		return true

	case "/itemstore":
		// /itemstore <道具名>：背包里同名的道具全放进寄放（行动脚本用，同 ESC 随身寄放的道具寄放）
		w.handleItemStoreCmd(e, f[1:])
		return true

	case "/poolinfo":
		// /poolinfo [暗号]：随身寄放存了多少（一行系统讯息，行动脚本用，psstorage.go）
		w.handlePoolInfoCmd(e, f[1:])
		return true

	case "/itemfetch":
		// /itemfetch <道具名> [件数]：从寄放取回同名的道具（行动脚本用，同 ESC 随身寄放的道具取回）
		w.handleItemFetchCmd(e, f[1:])
		return true

	case "/eo_hold":
		// 客户端进入非快速战斗画面时通知服务端暂缓触发下一场原地遇敌（最长保护 10 分钟防止断线卡死）
		e.visualHold = true
		e.stayHoldUntil = w.now().Add(10 * time.Minute)
		return true

	case "/eo_resume":
		// 客户端视觉战斗动画播完回到地图：解除暂缓并从此刻起计算战后冷却，同步刷新本人与全队/分身头顶标记，彻底杜绝「人物卡战斗中」
		e.visualHold = false
		// 回到地图后至少停 1.5 秒再开下一场（看得到战果窗口与地图，不会一回地图就又被拉进战斗）；之后再照遇敌延迟
		e.stayHoldUntil = w.now().Add(visualReturnDwell)
		e.lastBattleEnd = w.now()
		w.broadcastMark(e)
		if e.party != nil {
			for _, m := range e.party.slots {
				if m != nil && m != e {
					w.broadcastMark(m)
				}
			}
		}
		return true

	case "/pokedex":
		w.handlePokedexCmd(e)
		return true

	case "/pokedex_sync":
		w.handlePokedexListCmd(e)
		return true

	// /ps_event（尼斯事件使者的限时世界 Boss）已按用户要求随事件使者一起删除，不再接受这个指令

	case "/ps_petbox", "/petbox":
		w.openPetEcoHub(e)
		return true

	case "/ps_bank":
		w.handleBankCmd(e, f[1:])
		return true

	case "/ps_auction":
		// 拍卖行：不带参数 = 打开清单（左上角菜单的「拍卖」送的就是这条），refresh = 换批新货（每天 3 次免费，之后每次收石币）
		if !w.PrivateServer {
			return true
		}
		if e.fight != nil || e.watch != nil {
			w.sysMsg(e, "【拍卖行】战斗中不能使用。", colorRed)
			return true
		}
		if len(f) >= 2 && strings.EqualFold(f[1], "refresh") {
			if ok, note := w.psMarketRefreshCharge(e); ok { // psevents.go
				cnt := w.refreshAuction(0)
				w.sysMsg(e, fmt.Sprintf("【拍卖行】已换了一批货，共 %d 位卖家%s。", cnt, note), colorYellow)
			}
		} else {
			w.openAuction(e)
		}
		return true

	case "/ps_pk":
		if len(f) >= 2 && strings.EqualFold(f[1], "refresh") {
			want := 0
			if len(f) >= 3 {
				want, _ = strconv.Atoi(f[2])
			}
			cnt := w.refreshSimPKArena(want)
			w.sysMsg(e, fmt.Sprintf("【PK竞技场】已重新刷新 %d 名模拟 PK 玩家（渔村医院 %d，含 1v1 与 5v5 战队）！", cnt, psPKFloor), colorYellow)
		} else {
			w.sysMsg(e, fmt.Sprintf("【PK竞技场】当前渔村医院（%d）有 %d 名模拟 PK 玩家在线等待切磋！输入 /ps_pk refresh 可重刷 5~20 人。", psPKFloor, len(w.simPK.entities)), colorYellow)
		}
		return true

	case "/dexwarp": // 宠物百科里那只宠物的「传送」按钮（dexspot.go）
		w.handleDexWarp(e, f)
		return true

	case "/qwarp":
		if e.fight != nil || e.watch != nil {
			w.sysMsg(e, "【快捷传送】战斗中无法传送！", colorRed)
			return true
		}
		if e.isFollower() {
			w.sysMsg(e, "【快捷传送】队员无法单独传送，请先脱离队伍或由队长操作。", colorRed)
			return true
		}
		if len(f) < 4 {
			w.sysMsg(e, "用法：/qwarp <楼层> <X> <Y>", colorYellow)
			return true
		}
		fl, err1 := strconv.Atoi(f[1])
		tx, err2 := strconv.Atoi(f[2])
		ty, err3 := strconv.Atoi(f[3])
		if err1 != nil || err2 != nil || err3 != nil {
			w.sysMsg(e, "【快捷传送】坐标格式不正确。", colorRed)
			return true
		}
		fo := w.game.Floors[fl]
		if fo == nil {
			w.sysMsg(e, fmt.Sprintf("【快捷传送】目标楼层 %d 不存在。", fl), colorRed)
			return true
		}
		if !qwarpAllowedTarget(fl, tx, ty) {
			w.sysMsg(e, fmt.Sprintf("【快捷传送】%s 属于迷宫深层或非直达区，无法直接 /qwarp 空降！请从洞窟门口徒步探索，或走通 1 次后使用渔村【精选深层羽毛】。", fo.Name), colorRed)
			return true
		}
		if w.eraBlocked(e, fl, fo.Name+" ") {
			return true
		}
		if msg := w.qwarpCaveGateMsg(e, fl); msg != "" { // 四洞与漆黑：和洞口守人一样的资格，不让快捷传送绕过守人
			w.sysMsg(e, msg, colorRed)
			return true
		}
		if fl == 7025 {
			hasTicket := false
			for _, it := range e.inv[data.EquipSlots:] {
				if it != nil && it.ID == 20646 {
					hasTicket = true
					break
				}
			}
			if !hasTicket {
				w.sysMsg(e, "【快捷传送】进入伊甸动物园（7025）需要背包持有【参观券(20646)】！请先走正规伊甸任务获取参观券。", colorRed)
				return true
			}
		}
		wx, wy, ok := w.nearestWalkable(fo, tx, ty)
		if !ok {
			w.sysMsg(e, fmt.Sprintf("【快捷传送】%s (%d,%d) 附近没有可站立的位置。", fo.Name, tx, ty), colorRed)
			return true
		}
		w.placeOnFloor(e, fl, wx, wy, e.dir)
		w.sysMsg(e, fmt.Sprintf("【快捷传送】已抵达 %s (%d,%d)。", fo.Name, wx, wy), colorYellow)
		return true

	case "/ps_nurseheal":
		if e.fight != nil || e.watch != nil {
			w.sysMsg(e, "【渔村护士】战斗中无法治疗！", colorRed)
			return true
		}
		if e.floor != 2000 && e.floor != psHallFloor {
			w.sysMsg(e, "【渔村护士】请先回到玛丽娜丝渔村（2000）或商业大厅（2009）再进行治疗。", colorRed)
			return true
		}
		w.fullHealPartyWithClones(e) // 顺带补满所有分身
		w.saveProgress(e)
		w.sysMsg(e, "【渔村护士】人物、全宠与分身体力气力已完全恢复！", colorYellow)
		return true

	case "/fameex", "/fame_exchange":
		if e.fight != nil || e.watch != nil || e.trade != nil || e.stall != nil {
			w.sysMsg(e, "【声望↔点券】当前状态无法打开兑换窗口。", colorRed)
			return true
		}
		w.openFameVoucherExchange(e, nil)
		return true

	case "/storage", "/bank_ui":
		if e.fight != nil || e.watch != nil || e.trade != nil || e.stall != nil {
			w.sysMsg(e, "【随身寄放/银行】当前状态无法打开。", colorRed)
			return true
		}
		w.openPortableStorageMain(e)
		return true

	case "/petrecycle":
		if e.fight != nil || e.watch != nil {
			w.sysMsg(e, "【宠物回收】战斗中无法回收宠物。", colorRed)
			return true
		}
		if len(f) < 2 {
			w.sysMsg(e, "用法：/petrecycle <格位0..4>", colorYellow)
			return true
		}
		slot, err := strconv.Atoi(f[1])
		if err != nil || slot < 0 || slot >= PetSlots || e.pets.Pets[slot] == nil {
			w.sysMsg(e, "【宠物回收】该格位没有宠物。", colorRed)
			return true
		}
		if slot == e.pets.Battle || slot == e.pets.Ride {
			w.sysMsg(e, "【宠物回收】出战中或骑乘中的宠物不可自动回收。", colorRed)
			return true
		}
		pt := e.pets.Pets[slot]
		if pt.Away || pt.Guard {
			w.sysMsg(e, "【宠物回收】该宠物当前状态不可回收。", colorRed)
			return true
		}
		oldName := pt.displayName()
		lv := pt.Level
		// 用户 2026-11-27：回收宠物换精华一律去 NPC（24H 大厅的精华回收所），聊天指令与外挂都不再分解。
		// 这条指令只剩「未满 120 级的放生、返 100 石币」（外挂算档页的放生钮在用）。
		if lv >= 120 {
			w.sysMsg(e, "【宠物回收】120 级以上的宠物请到 24H 大厅的精华回收所回收。", colorYellow)
			return true
		}
		if _, why := w.psTakePet(e, slot); why != "" {
			w.sysMsg(e, "【宠物回收】"+why, colorRed)
			return true
		}
		const releaseTip = 100
		e.char.Gold = min(maxGold(e.char.Trans), e.char.Gold+releaseTip)
		w.itemsChanged(e)
		w.petsChanged(e)
		w.sysMsg(e, fmt.Sprintf("【宠物放生】%s（Lv.%d 未满120级）已放生，获得 %d 石币。", oldName, lv, releaseTip), colorYellow)
		return true

	case "/clone":
		sub := "add"
		if len(f) >= 2 {
			sub = strings.ToLower(f[1])
		}
		switch sub {
		case "add", "+1", "1":
			w.cloneAdd(e, 1)
		case "full", "5", "max":
			w.cloneAdd(e, partyMax-1)
		case "sync", "refresh":
			w.cloneSync(e)
		case "clear", "off", "dismiss", "0":
			n := w.clearClones(e)
			if n > 0 {
				w.sysMsg(e, fmt.Sprintf("【分身队伍】已解散并收回 %d 名分身队友。", n), colorYellow)
			} else {
				w.sysMsg(e, "【分身队伍】当前队伍中没有分身队友。", colorYellow)
			}
		case "role":
			if len(f) < 4 {
				w.sysMsg(e, "用法：/clone role <1..4|all> <dps|healer|control|catch>", colorYellow)
				return true
			}
			w.cloneSetRole(e, f[2], f[3])
		case "preset":
			if len(f) < 3 {
				w.sysMsg(e, "用法：/clone preset <grind|boss|catch>", colorYellow)
				return true
			}
			w.cloneApplyPreset(e, f[2])
		case "save":
			slot := 1
			if len(f) >= 3 {
				slot, _ = strconv.Atoi(f[2])
			}
			w.cloneProfileSave(e, slot)
		case "load":
			slot := 1
			if len(f) >= 3 {
				slot, _ = strconv.Atoi(f[2])
			}
			w.cloneProfileLoad(e, slot)
		case "focus":
			if len(f) >= 3 {
				v := strings.ToLower(f[2])
				e.cloneFocus = v == "on" || v == "1" || v == "true" || v == "开"
			} else {
				e.cloneFocus = !e.cloneFocus
			}
			state := "开启（输出分身集火本体目标）"
			if !e.cloneFocus {
				state = "关闭（分身自由分散攻击）"
			}
			w.sysMsg(e, "【分身战术】集火模式："+state, colorYellow)
			w.sendCloneStatusMsg(e)
		case "mirror":
			w.cloneSetMirror(e, f[2:])
		case "pet":
			if len(f) < 4 {
				w.sysMsg(e, "用法：/clone pet <分身号1..4> <本体宠物格位0..4|auto>", colorYellow)
				return true
			}
			w.cloneSetPet(e, f[2], f[3])
		case "gear":
			w.cloneSetGear(e, f[2:])
		case "reset":
			w.cloneConfigure(e, 0, "reset", "")
		case "info", "status":
			w.sendCloneInfoMsg(e)
		default:
			w.sysMsg(e, "【分身队伍】用法：/clone add|full|sync|clear|role|preset|focus|mirror|pet|gear|reset|info", colorYellow)
		}
		return true
	}
	return false
}

// nearestWalkable 在 (x, y) 半径 12 格内找最近的可走格，若超出地图则先夹到地图内。
func (w *World) nearestWalkable(f *data.Floor, x, y int) (int, int, bool) {
	if f == nil || f.W <= 0 || f.H <= 0 {
		return 0, 0, false
	}
	x = max(0, min(f.W-1, x))
	y = max(0, min(f.H-1, y))
	if w.game.Tiles.Walkable(f, x, y) {
		return x, y, true
	}
	for r := 1; r <= 12; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if abs(dx) != r && abs(dy) != r {
					continue
				}
				if w.game.Tiles.Walkable(f, x+dx, y+dy) {
					return x + dx, y + dy, true
				}
			}
		}
	}
	return x, y, false
}

// ---------------- 陪打队友：各不相同的人物、名字、配点、战宠与骑宠（用户定，2026-11-27） ----------------
//
// 以前的分身是把本体整个复制（同形象、同宠、同骑宠）。现在每个陪打队友召唤时抽一份独立档案 cloneMate（只在内存，不写库）：
//   - 人物形象：PlayerSprites（可选的 12 种人物 × 4 色）里抽，队内与本体的人物种类互不重复（12 种够 5 人用）；
//   - 名字：模拟玩家的名字池（模拟族人 simClanNamePool + PK 对手 simPKNames），队内不重复，头上加 [定位]；
//   - 能力点（刷怪配置，默认）：等级、转数 = 本体，总点数 = 本体的体腕耐敏 + 未分配点数，按配点风格分（输出 4 种风格、奶妈 / 控场各 2 种，再按个性微调，队内互不相同）；头目战配置改成 5 转 140 级 625 点、档案配点（cloneAlign）；
//   - 骑宠：只从这个人物形象合法能骑的两种里挑（同色系老虎，或它对应的那一种雷龙），用 Ride.Sprite / mountSprite 验证骑得上；
//     等级 = 本体骑宠等级，本体没骑就不骑；
//   - 战宠：本体当前纪元的宠物池（cloneMatePetPools）里抽，队内与本体的出战宠尽量不同种；等级 = 本体出战宠等级（没有就取本体等级）；
//   - 装备、咒术：刷怪配置照抄本体（奶妈、控场要靠装备上的精灵放咒术）；头目战配置装备按档案（cloneloadout.go），咒术熟练度仍同本体。
//   - 宠物栏：0 格自己的战宠、1 格骑宠、2 格 /clone pet 指派的、3 格备用战宠；出战宠被打飞后人物换备用宠（cloneai.go cloneSpareSlot）。
// 宠物照官方规则生成（createAuthenticPet，high=false），升级逐级走 petLevelUp 并记下每一级的数值：
// 之后本体换宠 / 升降级，队友的宠物按记录对齐到目标等级，不会重抽成长。
// 每场战斗开始前（joinRoom）与战后自动对齐一次；/clone sync 是手动对齐。

// cloneMate 是一个陪打队友的固定档案：一次召唤到解散前都不变。
type cloneMate struct {
	sprite int    // 人物原形象（100000 + 20×人物 + 5×颜色）
	face   int    // 头像（与形象同人物同颜色）
	name   string // 独立名字（不含定位）
	trait  int    // 个性 0..3：同队互不相同，决定配点风格与微调
	trans  int    // 名字颜色用的转数 + 1（randDispTrans，抽一次就固定）；只管显示，能力照本体
	pet    *cloneGrowPet
	ride   *cloneGrowPet
	// spare 是备用战宠（宠物栏 3 格）：出战宠被打飞（Fighter.Flown，复活不了）后，人物下个能行动的回合换上它。
	// 抽一次就固定，不每场重抽；等级与出战宠一样。物种同 pet 从本体纪元的池里抽
	spare *cloneGrowPet
	// spares 是这一次对齐后，宠物栏里能当备用的格位（先 0 格自己的战宠、再 3 格备用宠；出战的那一格战斗里按「出过场」排除）。
	// 照抄本人的宠物栏是本体的复制品，没有备用宠，这里是空的（cloneai.go 的 cloneSpareSlot）
	spares []int
}

// cloneGrowPet 是队友的一只宠物与它逐级的成长记录（hist[i] 是 Lv.i+1 的体腕耐敏）。
type cloneGrowPet struct {
	eid  int
	pet  *Pet
	hist [][4]int
}

// cloneMatePetPools 是陪打队友战宠的纪元池（只取本体当前纪元那一格，绝不跨纪元）。
// 都是可当宠物（PetFlag）、有普攻（合击）的种类，取自专案里已按纪元标好的几个池：
// 出生礼包（starterMatchingTigerAndRenlong）、模拟族人（simClanPetForEra）、PK 对手（pkEraPool）、拍卖行宠物、庄园宠物池；
// 不收不能当宠物的头目版本（例：七逃狼 2449、左迪洛斯 1406）。四圣兽只在 8.0。
var cloneMatePetPools = map[int][]int{
	// 2.5：五色人龙、四色老虎、雷龙、石龟、左迪洛斯 / 巴朵兰恩
	Era25: {54, 55, 56, 57, 481, 307, 308, 309, 310, 330, 333, 38, 351, 352},
	// 3.0-4.0：伊甸野外宠（尼加斯 / 呼鲁鲁 / 拉奇斯斯 / 塔斯夫）、杨格斯、玛斯贝卡、蒙奇、四色年兽、机暴、金暴、左迪洛斯 / 巴朵兰恩
	Era40: {1581, 1585, 1709, 1643, 1660, 1612, 1947, 1794, 1795, 1796, 1797, 353, 1645, 351, 352},
	// 5.0：机豹、蒙奇、格林巴肯、赫拉克勒斯、翟贝里恩、杨格斯、邦诺斯娜、机暴、金暴（双头狼 2026-11-28 起官方 7.0，挪到 7.0 的池）
	Era50: {1946, 1947, 1975, 1979, 1980, 1660, 1588, 353, 1645},
	// 6.0：史卡鲁、特雷克洛、史卡皮诺、格林巴肯、蒙奇、赫拉克勒斯、翟贝里恩、洛奇斯德、缪那、雷帝斯洛
	Era60: {2138, 2141, 2245, 1975, 1947, 1979, 1980, 2057, 2058, 2080},
	// 7.0：史卡鲁、特雷克洛、史卡皮诺、贝里莱欧、怀沃夫、雷帝斯洛、机豹、金暴、机暴、查洛毕尔、双头狼
	Era70: {2138, 2141, 2245, 2400, 2565, 2080, 1946, 1645, 353, 2074, 2455, 2456},
	// 8.0：怀沃夫、布里萨尔、代蒙特斯、摩门斯、萨德迪比、四圣兽、机豹
	Era80: {2565, 2558, 2747, 2801, 2455, 1845, 1610, 2258, 2474, 1946},
}

// cloneMatePetPool：本体纪元对应的那一格池（3.0 并进 3.0-4.0；8.0 通关仍用 8.0 的池）。
func cloneMatePetPool(era int) []int {
	era = normEra(max(Era25, min(Era80, era)))
	for e := era; e >= Era25; e-- {
		if p := cloneMatePetPools[e]; len(p) > 0 {
			return p
		}
	}
	return cloneMatePetPools[Era25]
}

// 骑宠候选：四色老虎（贝鲁卡 / 贝鲁伊卡 / 格鲁西斯 / 金格萨贝鲁）与五种雷龙（布洛多斯 / 布林帖斯 / 布拉奇多斯 / 斯天多斯 / 邦恩多斯）。
// 每个人物形象只骑得上其中同色的一只老虎与对应的一种雷龙（Ride 表决定），选的时候一律用 Ride.Sprite 验证。
var (
	cloneMateTigers  = []int{307, 308, 309, 310}
	cloneMateDragons = []int{330, 331, 332, 333, 483}
)

// cloneAllocStyle 是配点风格：体腕耐敏的百分比权重。
type cloneAllocStyle struct {
	name string
	w    [4]int
}

var (
	cloneDPSStyles     = []cloneAllocStyle{{"偏攻", [4]int{20, 45, 10, 25}}, {"偏敏", [4]int{20, 32, 10, 38}}, {"偏体", [4]int{38, 35, 12, 15}}, {"均衡", [4]int{28, 34, 13, 25}}}
	cloneHealerStyles  = []cloneAllocStyle{{"血敏", [4]int{40, 12, 13, 35}}, {"血防", [4]int{42, 12, 22, 24}}}
	cloneControlStyles = []cloneAllocStyle{{"敏控", [4]int{25, 15, 10, 50}}, {"血敏控", [4]int{33, 12, 12, 43}}}
)

// cloneStyleFor：这个定位、这个个性的配点权重（同定位按个性挑风格，再把 trait 点权重从耐挪到体，保证同队互不相同）。
func cloneStyleFor(role string, trait int) cloneAllocStyle {
	var list []cloneAllocStyle
	switch role {
	case cloneRoleHealer:
		list = cloneHealerStyles
	case cloneRoleControl:
		list = cloneControlStyles
	default:
		list = cloneDPSStyles
	}
	t := max(0, trait) % 4
	s := list[t%len(list)]
	s.w[0] += t
	s.w[2] -= t
	return s
}

// cloneAllocate 把 total 点按权重分成体腕耐敏（最大余数法，总和正好是 total）。
func cloneAllocate(total int, w [4]int) [4]int {
	var out [4]int
	if total <= 0 {
		return out
	}
	sum := w[0] + w[1] + w[2] + w[3]
	if sum <= 0 {
		w, sum = [4]int{1, 1, 1, 1}, 4
	}
	used := 0
	var rem [4]int
	for i := range w {
		out[i] = total * w[i] / sum
		rem[i] = total * w[i] % sum
		used += out[i]
	}
	for used < total {
		best := 0
		for i := 1; i < 4; i++ {
			if rem[i] > rem[best] {
				best = i
			}
		}
		out[best]++
		rem[best] = -1
		used++
	}
	return out
}

// cloneMateDisplayName 是头上显示的名字：独立名字 + [定位]。
func cloneMateDisplayName(mt *cloneMate, role string) string {
	return fmt.Sprintf("%s[%s]", mt.name, cloneRoleLabel(role))
}

// cloneName 是分身 cl 现在该显示的名字：照抄本人时和本体一模一样，否则是独立名字 + [定位]。
func cloneName(owner, cl *entity) string {
	if owner != nil && owner.cloneMirror {
		return owner.char.Name
	}
	return cloneMateDisplayName(cl.cloneMate, cl.cloneRole)
}

// copyPet 复制一只宠物（JSON 来回一趟，深拷贝：Mag、Items 都是新的）。复制品只活在分身身上，不写库、不进任何人的宠物栏。
// 寄放、飞走、守护兽这些状态不带过去。
func copyPet(src *Pet) *Pet {
	if src == nil {
		return nil
	}
	b, err := json.Marshal(src)
	if err != nil {
		return nil
	}
	cp := &Pet{}
	if json.Unmarshal(b, cp) != nil {
		return nil
	}
	cp.Away, cp.MailItem, cp.Guard = false, nil, false
	return cp
}

// cloneRideEra 是判断分身骑不骑得上某只宠物时用的纪元：分身自己没有纪元，照抄本人时借本体的
// （四圣兽骑乘要 8.0 通关，本体骑着，照抄的分身也得骑着）。用存档里的纪元（eraStored，不夹封顶）：封顶前就拿到四圣兽骑乘证的人，证书照旧能用。
func (w *World) cloneRideEra(e *entity) int {
	if e != nil && e.isClone {
		if o := w.players[e.cloneOwner]; o != nil && o.cloneMirror {
			return w.eraStored(o)
		}
	}
	return w.eraStored(e)
}

// newCloneGrowPet 照官方规则造一只 Lv.1 的宠物（high=false）并记下 Lv.1 的数值。
func (w *World) newCloneGrowPet(eid int, owner int64) *cloneGrowPet {
	if w.game.Battle == nil {
		return nil
	}
	p := w.createAuthenticPet(eid, owner, false)
	if p == nil {
		return nil
	}
	p.Level, p.Exp = 1, 0
	return &cloneGrowPet{eid: eid, pet: p, hist: [][4]int{{p.Vital, p.Str, p.Tgh, p.Dex}}}
}

// growTo 把队友的宠物对齐到 lv 级：没到过的等级逐级 petLevelUp（官方 CHAR_PetLevelUp）并记下来，到过的等级直接用记录（成长不重抽）。
func (w *World) growTo(g *cloneGrowPet, lv int) {
	if g == nil || g.pet == nil {
		return
	}
	p := g.pet
	lv = max(1, min(petMaxLevel(p), lv))
	if len(g.hist) < lv {
		last := g.hist[len(g.hist)-1]
		p.Vital, p.Str, p.Tgh, p.Dex = last[0], last[1], last[2], last[3]
		for len(g.hist) < lv {
			w.petLevelUp(p)
			g.hist = append(g.hist, [4]int{p.Vital, p.Str, p.Tgh, p.Dex})
		}
	}
	s := g.hist[lv-1]
	p.Vital, p.Str, p.Tgh, p.Dex = s[0], s[1], s[2], s[3]
	p.Level, p.Exp = lv, 0
	p.VariableAI = battle.MaxVariableAI
	p.HP = w.petMaxHP(p)
}

// cloneMatesOf：owner 队里现有的陪打队友档案（不含 skip）。
func cloneMatesOf(owner, skip *entity) []*cloneMate {
	var out []*cloneMate
	if owner == nil || owner.party == nil {
		return out
	}
	for _, m := range owner.party.slots {
		if m != nil && m != skip && m.isClone && m.cloneOwner == owner.id && m.cloneMate != nil {
			out = append(out, m.cloneMate)
		}
	}
	return out
}

// rollCloneMate 为 owner 的新队友 cl 抽一份档案：人物种类、名字、个性、战宠种类都避开本体与队里其他队友。
func (w *World) rollCloneMate(owner, cl *entity) *cloneMate {
	others := cloneMatesOf(owner, cl)
	mt := &cloneMate{trans: randDispTrans()}

	// 人物与骑宠成套选：人物种类（12 种）避开本体与队友；骑宠是这个形象合法能骑的同色老虎或对应的雷龙（Ride.Sprite 验证），
	// 也避开本体与队友已骑的种类。优先老虎；四色老虎都有人骑了才用雷龙，雷龙全队最多 1 只（雷龙几乎没敏捷，骑着出手太慢会拖散合击）。
	usedBody := map[int]bool{}
	if b := owner.char.Sprite - 100000; b >= 0 && b < 240 {
		usedBody[b/20] = true
	}
	usedRide := map[int]bool{} // 骑宠模板
	if or := owner.pets.Ride; or >= 0 && owner.pets.Pets[or] != nil {
		usedRide[owner.pets.Pets[or].TempNo] = true
	}
	dragonUsed := false
	for _, o := range others {
		usedBody[(o.sprite-100000)/20] = true
		if o.ride != nil {
			usedRide[o.ride.pet.TempNo] = true
			dragonUsed = dragonUsed || slices.Contains(cloneMateDragons, o.ride.eid)
		}
	}
	var bodies []int
	for k := 0; k < 12; k++ {
		if !usedBody[k] {
			bodies = append(bodies, k)
		}
	}
	if len(bodies) == 0 { // 池子不够时才允许重复
		for k := 0; k < 12; k++ {
			bodies = append(bodies, k)
		}
	}
	type look struct{ body, color, ride int }
	var tigerLooks, dragonLooks, anyLooks []look
	for _, k := range bodies {
		for c := 0; c < 4; c++ {
			sp := 100000 + 20*k + 5*c
			for _, eid := range cloneMateTigers {
				if w.cloneMateCanRide(sp, eid) {
					anyLooks = append(anyLooks, look{k, c, eid})
					if !usedRide[w.game.Battle.Enemies[eid].TempNo] {
						tigerLooks = append(tigerLooks, look{k, c, eid})
					}
				}
			}
			for _, eid := range cloneMateDragons {
				if !dragonUsed && w.cloneMateCanRide(sp, eid) && !usedRide[w.game.Battle.Enemies[eid].TempNo] {
					dragonLooks = append(dragonLooks, look{k, c, eid})
				}
			}
		}
	}
	looks := tigerLooks
	if len(looks) == 0 {
		looks = dragonLooks
	}
	if len(looks) == 0 {
		looks = anyLooks
	}
	lk := look{bodies[w.rnd.IntN(len(bodies))], w.rnd.IntN(4), 0}
	if len(looks) > 0 {
		lk = looks[w.rnd.IntN(len(looks))]
	}
	mt.sprite = 100000 + 20*lk.body + 5*lk.color
	mt.face = data.FaceNumber(lk.body, lk.color, w.rnd.IntN(5), w.rnd.IntN(5))
	if lk.ride > 0 {
		mt.ride = w.newCloneGrowPet(lk.ride, int64(cl.id))
	}

	// 名字：模拟玩家的名字池，避开本体与队友
	usedName := map[string]bool{owner.name: true, owner.char.Name: true}
	for _, o := range others {
		usedName[o.name] = true
	}
	var names []string
	for _, pool := range [][]string{simClanNamePool, simPKNames} {
		for _, n := range pool {
			if !usedName[n] {
				usedName[n] = true // 两个池有重名（石器老炮）时只收一次
				names = append(names, n)
			}
		}
	}
	if len(names) > 0 {
		mt.name = names[w.rnd.IntN(len(names))]
	} else {
		mt.name = fmt.Sprintf("队友%d", cl.id%1000)
	}

	// 个性：同队互不相同（决定配点风格）
	usedTrait := map[int]bool{}
	for _, o := range others {
		usedTrait[o.trait] = true
	}
	var traits []int
	for t := 0; t < 4; t++ {
		if !usedTrait[t] {
			traits = append(traits, t)
		}
	}
	if len(traits) == 0 {
		traits = []int{0, 1, 2, 3}
	}
	mt.trait = traits[w.rnd.IntN(len(traits))]

	// 战宠与备用战宠：本体纪元的池，避开本体出战宠与队友已用的种类（备用宠也避开自己的战宠与别的队友的备用宠）
	pool := cloneMatePetPool(w.getEra(owner))
	usedTemp := map[int]bool{}
	if ob := owner.pets.Battle; ob >= 0 && owner.pets.Pets[ob] != nil {
		usedTemp[owner.pets.Pets[ob].TempNo] = true
	}
	for _, o := range others {
		if o.pet != nil {
			usedTemp[o.pet.pet.TempNo] = true
		}
		if o.spare != nil {
			usedTemp[o.spare.pet.TempNo] = true
		}
	}
	drawPet := func() *cloneGrowPet {
		var cands []int
		for _, eid := range pool {
			if en := w.game.Battle.Enemies[eid]; en != nil && !usedTemp[en.TempNo] {
				cands = append(cands, eid)
			}
		}
		if len(cands) == 0 {
			cands = pool
		}
		for len(cands) > 0 {
			i := w.rnd.IntN(len(cands))
			if g := w.newCloneGrowPet(cands[i], int64(cl.id)); g != nil {
				usedTemp[g.pet.TempNo] = true
				return g
			}
			cands = append(cands[:i:i], cands[i+1:]...)
		}
		return nil
	}
	mt.pet = drawPet()
	mt.spare = drawPet()

	return mt
}

// cloneMateCanRide：人物原形象 sprite 不用骑乘证就骑得上敌人 eid 这种宠物（FamilyRideFunction 的老虎色系 / 雷龙配对）。
func (w *World) cloneMateCanRide(sprite, eid int) bool {
	if w.game.Ride == nil || w.game.Battle == nil {
		return false
	}
	en := w.game.Battle.Enemies[eid]
	if en == nil || en.PetFlag == 0 {
		return false
	}
	tp := w.game.Battle.Temps[en.TempNo]
	return tp != nil && w.game.Ride.Sprite(sprite, sprite, tp.Image, 0) != 0
}

// cloneAlign 让陪打队友 cl 对齐本体 owner 的现况（等级、总点数、装备、咒术、宠物等级），并回满血气。
// 战斗中不动（等战后或下一场开打前再对齐）。回传等级、形象、名字有没有变（要不要刷新头上与队伍窗口）。
// 没有档案的分身（庄园助战的模拟族人）不在这里处理。
// 照抄本人（owner.cloneMirror）时：形象、脸、名字、四项能力、战宠、骑宠、骑宠证书都照本体现在的样子，不看陪打队友的档案
// （档案原样留着，关掉照抄就回来，不重抽）；/clone pet 的指派在照抄时不生效（指派的格位记着，关掉照抄后继续用）。
func (w *World) cloneAlign(owner, cl *entity) bool {
	if owner == nil || cl == nil || cl.cloneMate == nil || cl.fight != nil {
		return false
	}
	mt := cl.cloneMate
	mirror := owner.cloneMirror
	oldLv, oldName, oldSprite := cl.level, cl.name, cl.sprite
	if cl.cloneRole == "" {
		cl.cloneRole = cloneRoleDPS
	}
	c := owner.char
	c.ID = int64(cl.id)
	c.Name = cloneName(owner, cl)
	c.Pig = 0 // 本体的乌力化不跟到队友身上
	boss := owner.cloneBossMode
	cfg := w.cloneSlotCfgOf(owner, cl) // 头目战配置才有、照抄本人时没有（2026-12-02 用户定：定制只对头目战配置生效）
	if !mirror {
		c.Sprite, c.Face = mt.sprite, mt.face
		var total int
		var style cloneAllocStyle
		if boss {
			// 头目战配置：陪打一律是 5 转 140 级、总共 625 点（用户 2026-11-30 定），不跟本体的等级、转数、点数走
			c.Level, c.Trans = cloneMateLevel, cloneMateTrans
			total = cloneMatePoints
			style = cloneStyleFor(cl.cloneRole, mt.trait)
			if cl.cloneRole == cloneRoleHealer {
				style = cloneHealerStyleFor(owner, cl, mt.trait) // 第 1 个奶妈血敏（快奶），第 2 个血防（慢奶）
			}
			if pf := cloneProfileFor(cl.cloneRole, cloneRoleOrdinal(owner, cl)); pf != nil { // 陪打档案：定位 × 敏捷高低的配点（cloneloadout.go）
				style.w = pf.Alloc
				t := max(0, mt.trait) % 4 // 同档案的两个分身靠个性错开一两点，免得配点一模一样
				style.w[0] += t
				style.w[2] -= t
			}
			if cfg != nil && cfg.Stat != "" { // 玩家指定的加点方案（2026-12-02 用户定，clonecustom.go）
				if wt, ok := cloneStatProfiles[cfg.Stat]; ok {
					style.w = wt
				}
			}
		} else {
			// 刷怪配置（默认，2026-12-01 用户定）：回到 5 转 140 档案上线之前的做法——等级、转数跟本体走（c 本来就是本体的副本），
			// 总点数 = 本体四项加没分配的点，配点只按定位与个性的风格分，不套档案的 Alloc
			total = owner.char.Vital + owner.char.Str + owner.char.Tgh + owner.char.Dex + max(0, owner.char.Points)
			style = cloneStyleFor(cl.cloneRole, mt.trait)
			if cl.cloneRole == cloneRoleHealer {
				style = cloneHealerStyleFor(owner, cl, mt.trait)
			}
		}
		pts := cloneAllocate(total, style.w)
		c.Vital, c.Str, c.Tgh, c.Dex, c.Points = pts[0], pts[1], pts[2], pts[3], 0
		if cfg != nil && cfg.Elem != "" { // 玩家指定的四属性；不指定就是本体的（c 本来就是本体的副本）
			if ep, ok := cloneElemProfiles[cfg.Elem]; ok {
				c.Earth, c.Water, c.Fire, c.Wind = ep[0], ep[1], ep[2], ep[3]
			}
		}
	} // 照抄：形象、脸、体腕耐敏、没分配的点都留着本体的（c 本来就是本体的副本）
	cl.char = c
	cl.name = c.Name
	cl.metamo = nil
	switch {
	case mirror:
		cl.dispTrans = 0 // 照抄本人：名字颜色也照本体的转数
	case boss:
		cl.dispTrans = cloneMateTrans + 1 // 头目战配置：名字颜色 / 显示的转数也是 5 转（写法是转数 + 1）
	default:
		cl.dispTrans = mt.trans // 刷怪配置：名字颜色随机（抽一次就固定）
	}

	// 装备照抄本体（只抄身上穿的，背包不抄）；咒术熟练度、家族同本体
	inv := parseInventory(owner.inv.String())
	for i := data.EquipSlots; i < len(inv); i++ {
		inv[i] = nil
	}
	if !mirror && boss {
		w.cloneLoadout(cl, inv) // 头目战配置：分身不抄本体的装备，按陪打档案（定位 × 敏捷高低）自己带一整套（cloneloadout.go）
	} else if !mirror && w.clonePlainOn(owner) {
		w.clonePlainLoadout(owner, cl, inv) // 刷怪配置的「普通套」（用户 2026-12-02 批准，cloneplain.go）：不抄本体，按本体等级带三档商店货
	} // 其余（刷怪配置默认的抄本体、照抄本人）：抄本体身上穿的
	cl.inv = inv
	cl.char.Items = inv.String()
	cl.magic = parseMagic(magicString(owner.magic))
	cl.fm = owner.fm

	bag := &petBag{Battle: -1, Ride: -1, LearnRide: RidePetLevel}
	cl.pets = bag
	mt.spares = nil
	if mirror {
		// 宠物：本体出战的那只、骑着的那只各复制一份，放在和本体相同的格位；本体没有就没有。复制品不是本体宠物栏里的东西
		bag.Licence = owner.pets.Licence
		if owner.pets.LearnRide > 0 {
			bag.LearnRide = owner.pets.LearnRide
		}
		mirrorPet := func(slot int) *Pet { // 本体第 slot 格宠物的复制品：满血、满忠诚，主人是分身
			cp := copyPet(owner.pets.Pets[slot])
			if cp != nil {
				cp.Owner, cp.VariableAI = cl.char.ID, battle.MaxVariableAI
				cp.HP = w.petMaxHP(cp)
			}
			return cp
		}
		if ob := owner.pets.Battle; ob >= 0 && ob < PetSlots && owner.pets.Pets[ob] != nil {
			if cp := mirrorPet(ob); cp != nil {
				bag.Pets[ob], bag.Battle = cp, ob
			}
		}
		if or := owner.pets.Ride; or >= 0 && or < PetSlots && owner.pets.Pets[or] != nil && bag.Pets[or] == nil {
			if cp := mirrorPet(or); cp != nil {
				bag.Pets[or] = cp
				if w.mountSprite(cl, cp.Sprite) != 0 { // 本体骑得上，照抄的也骑得上；真骑不上就不骑
					bag.Ride = or
				}
			}
		}
	} else {
		// 宠物：0 格自己的战宠、1 格自己的骑宠、2 格玩家用 /clone pet 指派的本体宠物（复制）、3 格备用战宠。
		// 出战的是 2 格指派宠时，0 格自己的战宠照常养到同等级放着当备用；出战宠被打飞后换谁见 cloneai.go（cloneSpareSlot）
		if boss && owner.pets != nil {
			// 头目战配置继承本体的骑乘证与骑乘等级上限，让全队都能骑玩家已解锁的专属/证书坐骑（如白虎、金暴、机暴等）
			bag.Licence = owner.pets.Licence
			if owner.pets.LearnRide > 0 {
				bag.LearnRide = owner.pets.LearnRide
			}
		}
		outLv := owner.char.Level // 出战宠的等级：备用宠养到同样的等级
		if ob := owner.pets.Battle; ob >= 0 && owner.pets.Pets[ob] != nil {
			outLv = owner.pets.Pets[ob].Level
		}
		baseLv := outLv                 // 本体出战宠（没有就是本体）的等级：普通套没有本体骑宠可照时，骑宠用它
		var cpOut, cpSpare, cpRide *Pet // 头目战配置里玩家指定的出战宠、备用宠、坐骑（本体宠物栏或随身寄放里的复制品；东西不在了就是 nil，退回默认，clonecustom.go）
		if cfg != nil {
			if p := w.cloneFindPet(owner, cfg.Pet); p != nil {
				cpOut = w.cloneNewPetCopy(cl, p)
			}
			if p := w.cloneFindPet(owner, cfg.Spare); p != nil {
				cpSpare = w.cloneNewPetCopy(cl, p)
			}
			if p := w.cloneFindPet(owner, cfg.Ride); p != nil && w.cloneRideUsable(owner, p) {
				cpRide = w.cloneNewPetCopy(cl, p)
			}
		}
		if cpOut != nil {
			bag.Pets[2], bag.Battle = cpOut, 2
			outLv = cpOut.Level
		} else if src := cl.clonePetSrc; src >= 0 {
			if src < PetSlots && owner.pets.Pets[src] != nil {
				cp := parsePets(owner.pets.String()).Pets[src]
				cp.Owner = cl.char.ID
				cp.VariableAI = battle.MaxVariableAI
				cp.HP = w.petMaxHP(cp)
				bag.Pets[2], bag.Battle = cp, 2
				outLv = cp.Level
			} else {
				cl.clonePetSrc = -1
			}
		}
		if mt.pet != nil {
			w.growTo(mt.pet, outLv)
			mt.pet.pet.Owner = cl.char.ID
			bag.Pets[0] = mt.pet.pet
			if bag.Battle < 0 {
				bag.Battle = 0
			}
		}
		if cpSpare != nil {
			bag.Pets[3] = cpSpare
		} else if mt.spare != nil {
			w.growTo(mt.spare, outLv)
			mt.spare.pet.Owner = cl.char.ID
			bag.Pets[3] = mt.spare.pet
		}
		if cpRide != nil {
			bag.Pets[1] = cpRide
			w.cloneAdaptSpriteForRide(cl, cpRide.Sprite)
			if w.mountSprite(cl, cpRide.Sprite) != 0 {
				bag.Ride = 1
			}
		} else {
			rideLv := 0 // 骑宠等级：本体骑着就用本体骑宠的；刷怪配置的普通套一律给骑宠，本体没骑就用本体出战宠的等级（cloneplain.go）
			if or := owner.pets.Ride; or >= 0 && owner.pets.Pets[or] != nil {
				rideLv = owner.pets.Pets[or].Level
			} else if !boss && w.clonePlainOn(owner) {
				rideLv = baseLv
			}
			if rideLv > 0 && mt.ride != nil {
				w.growTo(mt.ride, rideLv)
				mt.ride.pet.Owner = cl.char.ID
				bag.Pets[1] = mt.ride.pet
				if w.mountSprite(cl, mt.ride.pet.Sprite) != 0 { // 现有的骑乘判定：骑不上就不骑
					bag.Ride = 1
				}
			}
		}
		spareOrder := []int{0, 3}
		if cpSpare != nil {
			spareOrder = []int{3, 0}
		}
		for _, s := range spareOrder {
			if bag.Pets[s] != nil {
				mt.spares = append(mt.spares, s)
			}
		}
	}
	cl.char.Pets = bag.String()
	cl.char.HP, cl.char.MP = w.maxHPMP(cl)
	cl.level = cl.char.Level
	w.updateSprite(cl)
	return oldLv != cl.level || oldName != cl.name || oldSprite != cl.sprite
}

// alignCloneMates 让 owner 的所有陪打队友对齐（不在战斗中的才动），有变化的刷新队伍窗口与头上显示。
func (w *World) alignCloneMates(owner *entity) int {
	if owner == nil || !owner.isLeader() {
		return 0
	}
	n := 0
	for i := 1; i < partyMax; i++ {
		m := owner.party.slots[i]
		if m == nil || !m.isClone || m.cloneOwner != owner.id || m.cloneMate == nil || m.fight != nil {
			continue
		}
		if w.cloneAlign(owner, m) {
			w.refreshCloneAppearance(m)
		}
		w.partyUpdate(m)
		n++
	}
	return n
}

// cloneAdd 为玩家复制 count 个分身并加入队伍（最多满编 5 人）。
func (w *World) cloneAdd(e *entity, count int) {
	if e.fight != nil || e.watch != nil || e.trade != nil || e.stall != nil || e.buying != nil {
		w.sysMsg(e, "【分身队伍】战斗或交易中无法创建分身！", colorRed)
		return
	}
	if e.isFollower() {
		w.sysMsg(e, "【分身队伍】你目前是队员，请先离队后再复制自己建队。", colorRed)
		return
	}
	if noPartyFloor(e.floor) {
		w.sysMsg(e, "【分身队伍】当前地图禁止组队，请先换地图再创建分身。", colorRed)
		return
	}
	// 首次建队默认开启集火、从刷怪配置开始
	if e.party == nil {
		e.cloneFocus = true
		e.resetCloneConfig()
	}
	fo := w.game.Floors[e.floor]
	// 按队长反方向依次排开分身初始站位，避免全部重叠在队长脚下导致视觉像没建队
	backDir := (e.dir + 4) & 7
	added := 0
	for i := 0; i < count; i++ {
		if e.party != nil && e.party.free() < 0 {
			break
		}
		w.cloneSeq++
		cid := cloneIDBase + w.cloneSeq
		slotNo := 1
		if e.party != nil {
			if s := e.party.free(); s > 0 {
				slotNo = s
			}
		}
		// 无论建立几个分身陪打（1~4 名），默认一律为输出合击定位（可随时在 ESC→复制建队手动改奶妈/控场）
		defRole := cloneRoleDPS
		if e.cloneBossMode && slotNo >= 1 && slotNo <= 4 { // 头目战配置里这个位置记住的定位
			if r := w.cloneCfgOf(e).Slots[slotNo-1].Role; r != "" {
				defRole = r
			}
		}
		cx, cy := e.x, e.y
		if fo != nil {
			tx, ty := e.x+MOVE[backDir][0]*slotNo, e.y+MOVE[backDir][1]*slotNo
			if fo.In(tx, ty) && w.game.Tiles.Walkable(fo, tx, ty) {
				cx, cy = tx, ty
			} else if wx, wy, ok := w.nearestWalkable(fo, e.x+MOVE[backDir][0], e.y+MOVE[backDir][1]); ok {
				cx, cy = wx, wy
			}
		}
		cl := &entity{
			id:          cid,
			kind:        "player",
			floor:       e.floor,
			x:           cx,
			y:           cy,
			dir:         e.dir,
			client:      nopClient{},
			visible:     map[int]bool{},
			fs:          fsParty,
			isClone:     true,
			cloneOwner:  e.id,
			cloneRole:   defRole,
			clonePetSrc: -1,
		}
		cl.cloneMate = w.rollCloneMate(e, cl)
		w.cloneAlign(e, cl)
		w.addToFloor(cl)
		w.announce(cl)
		w.joinPartyMain(cl, e)
		// 加进队伍后再按存档对齐一次：加人前分身还不在队伍槽里，头目战配置的逐位定制（cloneSlotIndex）与按定位排序的装备、配点都还找不到位置
		if w.cloneAlign(e, cl) {
			w.refreshCloneAppearance(cl)
		}
		w.partyUpdate(cl)
		added++
	}
	total := 1
	if e.party != nil {
		total = 0
		for _, m := range e.party.slots {
			if m != nil {
				total++
			}
		}
	}
	if added == 0 {
		w.sysMsg(e, fmt.Sprintf("【分身队伍】队伍已满（当前 %d/5 人）。", total), colorYellow)
	} else {
		if e.cloneMirror {
			w.sysMsg(e, fmt.Sprintf("【分身队伍】%d 名分身加入队伍（当前 %d/5 人）！照抄本人开着：人物、战宠、骑宠都和你一样；可在 ESC→复制建队 切换输出/奶妈/控场。", added, total), colorYellow)
		} else {
			w.sysMsg(e, fmt.Sprintf("【分身队伍】%d 名陪打队友加入队伍（当前 %d/5 人）！等级与总能力点和你相同，形象、战宠、骑宠各不相同；可在 ESC→复制建队 切换输出/奶妈/控场与配宠。", added, total), colorYellow)
		}
	}
	w.sendCloneStatusMsg(e)
}

func (w *World) cloneSetRole(e *entity, target, roleArg string) {
	if e.fight != nil {
		w.sysMsg(e, "【分身战术】战斗中不能切换队友定位，请等本场结束后再调。", colorRed)
		return
	}
	if !e.isLeader() {
		w.sysMsg(e, "【分身战术】当前没有分身队伍，请先复制建队。", colorRed)
		return
	}
	if isCloneCatchArg(roleArg) {
		w.sysMsg(e, cloneCatchCancelled, colorRed)
		return
	}
	role, ok := normalizeCloneRole(roleArg)
	if !ok {
		w.sysMsg(e, "【分身战术】未知定位，可选：dps(输出) / healer(奶妈) / control(控场)", colorRed)
		return
	}
	changed := 0
	for i := 1; i < partyMax; i++ {
		if target != "all" && target != strconv.Itoa(i) {
			continue
		}
		m := e.party.slots[i]
		if m != nil && m.isClone && m.cloneOwner == e.id {
			m.cloneRole = role
			if e.cloneBossMode { // 头目战配置：定位也记进存档（clonecustom.go）；刷怪配置的定位不存
				if cfg, ok := w.cloneCfgLoad(e); ok {
					cfg.Slots[i-1].Role = role
					w.cloneCfgSave(e)
				}
			}
			w.renameCloneForRole(e, m)
			changed++
		}
	}
	if changed == 0 {
		w.sysMsg(e, "【分身战术】未找到对应编号的分身。", colorRed)
		return
	}
	w.sysMsg(e, fmt.Sprintf("【分身战术】已将 %s 号分身定位切换为【%s】。", target, cloneRoleLabel(role)), colorYellow)
	w.sendCloneStatusMsg(e)
}

func (w *World) cloneApplyPreset(e *entity, preset string) {
	if !e.isLeader() {
		w.sysMsg(e, "【分身战术】请先创建分身队伍后再切换阵容预设。", colorRed)
		return
	}
	var roles [4]string
	var desc string
	var bossMode bool
	switch strings.ToLower(preset) {
	case "grind", "刷怪", "标准":
		roles = cloneGrindRoles
		e.cloneFocus = true
		desc = "刷怪配置（3输出合击 + 1奶妈 + 集火开；队友和你同等级、抄你的装备，奶妈有人 35% 以下才补血，不补气）"
	case "boss", "高难":
		roles = cloneBossRoles
		for i, sc := range w.cloneCfgOf(e).Slots { // 玩家记住的定位优先于预设的阵容（2026-12-02 用户定：头目战配置要记住）
			if sc.Role != "" {
				roles[i] = sc.Role
			}
		}
		e.cloneFocus = true
		bossMode = true
		desc = "头目战配置（2输出 + 1控场精灵 + 1奶妈 + 集火开；队友一律 5 转 140 级、整套档案装备，奶妈抬血线与补气照头目战）"
	default:
		if isCloneCatchArg(preset) {
			w.sysMsg(e, cloneCatchCancelled, colorRed)
			return
		}
		w.sysMsg(e, "【分身战术】预设可选：grind(标准刷怪) / boss(高难Boss)", colorRed)
		return
	}
	e.cloneBossMode = bossMode // 看玩家选的预设，不看这场战斗是谁开的（cloneai.go）；队伍解散时复位成刷怪（resetCloneConfig）
	for i := 1; i < partyMax; i++ {
		if m := e.party.slots[i]; m != nil && m.isClone && m.cloneOwner == e.id {
			m.cloneRole = roles[i-1]
			w.renameCloneForRole(e, m)
		}
	}
	// 配置变了，现有的分身马上按新配置重新对齐（等级、点数、装备、名字颜色）；战斗中的等这场打完再换
	w.alignCloneMates(e)
	w.sysMsg(e, "【分身战术】已套用阵容预设："+desc, colorYellow)
	for i := 1; i < partyMax; i++ {
		if m := e.party.slots[i]; m != nil && m.isClone && m.cloneOwner == e.id && m.fight != nil {
			w.sysMsg(e, "【分身战术】战斗中的分身等这场打完再换。", colorYellow)
			break
		}
	}
	w.sendCloneStatusMsg(e)
}

// resetCloneConfig 把分身战术配置复位成刷怪配置（头目战配置只在分身队存在期间有效，队伍解散就回到默认；新建的队伍从刷怪开始）。
// 和集火、照抄一样只记在内存里，不落库。
func (e *entity) resetCloneConfig() { e.cloneBossMode = false }

// cloneSetMirror 处理 /clone mirror [on|off]：开关「照抄本人」，不带参数就切换。
// 切换后现有的分身马上按新模式重新对齐（战斗中的等战后 / 下一场开打前对齐）；关掉就回到原来的陪打队友（档案一直留着，不重抽）。
func (w *World) cloneSetMirror(e *entity, args []string) {
	if len(args) >= 1 {
		switch strings.ToLower(args[0]) {
		case "on", "1", "true", "开":
			e.cloneMirror = true
		case "off", "0", "false", "关":
			e.cloneMirror = false
		default:
			w.sysMsg(e, "用法：/clone mirror [on|off]（不带参数就切换）", colorYellow)
			return
		}
	} else {
		e.cloneMirror = !e.cloneMirror
	}
	state := "关闭（分身是各不相同的陪打队友）"
	if e.cloneMirror {
		state = "开启（分身的人物、战宠、骑宠都和你一样）"
	}
	w.sysMsg(e, "【分身战术】照抄本人："+state, colorYellow)
	w.alignCloneMates(e)
	if e.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := e.party.slots[i]; m != nil && m.isClone && m.cloneOwner == e.id && m.fight != nil {
				w.sysMsg(e, "【分身战术】战斗中的分身等这场打完再换。", colorYellow)
				break
			}
		}
	}
	w.sendCloneStatusMsg(e)
}

func (w *World) cloneSetPet(e *entity, slotArg, petArg string) {
	if e.fight != nil {
		w.sysMsg(e, "【分身配宠】战斗中无法更换分身出战宠。", colorRed)
		return
	}
	if !e.isLeader() {
		w.sysMsg(e, "【分身配宠】当前没有分身队伍。", colorRed)
		return
	}
	if e.cloneMirror {
		w.sysMsg(e, "【分身配宠】照抄本人开着：分身的战宠与骑宠都和你现在的一样，指派不生效。要指派请先 /clone mirror off。", colorYellow)
		return
	}
	idx, err := strconv.Atoi(slotArg)
	if err != nil || idx < 1 || idx >= partyMax {
		w.sysMsg(e, "【分身配宠】分身编号需为 1..4。", colorRed)
		return
	}
	m := e.party.slots[idx]
	if m == nil || !m.isClone || m.cloneOwner != e.id {
		w.sysMsg(e, fmt.Sprintf("【分身配宠】%d 号位没有分身。", idx), colorRed)
		return
	}
	if e.cloneBossMode { // 头目战配置：指派记进存档（和面板上选宠物同一回事），不再另挂格位（clonecustom.go）
		value := "auto"
		if !strings.EqualFold(petArg, "auto") && petArg != "-1" {
			pslot, err := strconv.Atoi(petArg)
			if err != nil || pslot < 0 || pslot >= PetSlots || e.pets.Pets[pslot] == nil {
				w.sysMsg(e, "【分身配宠】本体该宠物格位为空。", colorRed)
				return
			}
			value = fmt.Sprintf("b:%d", pslot)
		}
		w.cloneConfigure(e, idx, "pet", value)
		return
	}
	if strings.EqualFold(petArg, "auto") || petArg == "-1" {
		m.clonePetSrc = -1
		w.cloneAlign(e, m)
		w.partyUpdate(m)
		w.sysMsg(e, fmt.Sprintf("【分身配宠】%d 号队友已换回自己的战宠。", idx), colorYellow)
		w.sendCloneStatusMsg(e)
		return
	}
	pslot, err := strconv.Atoi(petArg)
	if err != nil || pslot < 0 || pslot >= PetSlots || e.pets.Pets[pslot] == nil {
		w.sysMsg(e, "【分身配宠】本体该宠物格位为空。", colorRed)
		return
	}
	m.clonePetSrc = pslot
	w.cloneAlign(e, m)
	w.partyUpdate(m)
	w.sysMsg(e, fmt.Sprintf("【分身配宠】%d 号分身出战宠已设为本体第 %d 格「%s」！", idx, pslot+1, e.pets.Pets[pslot].displayName()), colorYellow)
	w.sendCloneStatusMsg(e)
}

// sendCloneStatusMsg 把复制建队面板要的名册送给客户端（定位、装备、宠物与可选清单，clonecustom.go）。
// 不再往聊天栏打一行状态摘要（用户 2026-12-02：面板每次刷新多一行是噪音）；玩家要看文字摘要自己打 /clone info（sendCloneInfoMsg）。
func (w *World) sendCloneStatusMsg(e *entity) {
	w.sendCloneRoster(e)
}

// sendCloneInfoMsg 是 /clone info 要的那一行聊天栏摘要（外加名册）。
func (w *World) sendCloneInfoMsg(e *entity) {
	focusStr := "关"
	if e.cloneFocus {
		focusStr = "开"
	}
	var parts []string
	if e.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := e.party.slots[i]; m != nil && m.isClone && m.cloneOwner == e.id {
				petName := "无"
				if m.pets.Battle >= 0 && m.pets.Pets[m.pets.Battle] != nil {
					petName = m.pets.Pets[m.pets.Battle].displayName()
				}
				parts = append(parts, fmt.Sprintf("%d:%s:%d:%s", i, m.cloneRole, m.clonePetSrc, petName))
			}
		}
	}
	mirrorStr := "关"
	if e.cloneMirror {
		mirrorStr = "开"
	}
	modeStr := "刷怪"
	if e.cloneBossMode {
		modeStr = "头目"
	}
	w.sysMsg(e, fmt.Sprintf("【分身配置】配置=%s 集火=%s 照抄=%s | %s", modeStr, focusStr, mirrorStr, strings.Join(parts, " ; ")), colorYellow)
	w.sendCloneRoster(e)
}

// renameCloneForRole 换定位后改头上的名字（独立名字 + [定位]）；不在战斗中的立刻按新定位重新配点（奶妈、控场要配适合的点）。
func (w *World) renameCloneForRole(owner, m *entity) {
	if m.cloneMate != nil {
		m.name = cloneName(owner, m)
		m.char.Name = m.name
		w.cloneAlign(owner, m)
	}
	w.partyUpdate(m)
	w.refreshCloneAppearance(m)
}

// cloneAutoAllocatePoints 按本体当前四维比例自动把分身升级获得的点数分配到体/腕/耐/敏。
// 只剩庄园助战的模拟族人（没有 cloneMate 档案）还走这里；陪打队友改由 cloneAlign 按自己的配点风格对齐本体。
func (w *World) cloneAutoAllocatePoints(cl *entity) {
	if cl == nil || cl.char.Points <= 0 {
		return
	}
	w0, w1, w2, w3 := cl.char.Vital, cl.char.Str, cl.char.Tgh, cl.char.Dex
	if owner := w.players[cl.cloneOwner]; owner != nil {
		w0, w1, w2, w3 = owner.char.Vital, owner.char.Str, owner.char.Tgh, owner.char.Dex
	}
	if w0+w1+w2+w3 <= 0 {
		w0, w1, w2, w3 = 1, 2, 0, 1 // 兜底攻敏比例
	}
	weights := [4]int{w0, w1, w2, w3}
	wSum := float64(w0 + w1 + w2 + w3)
	for cl.char.Points > 0 {
		cur := [4]int{cl.char.Vital, cl.char.Str, cl.char.Tgh, cl.char.Dex}
		cSum := float64(cur[0]+cur[1]+cur[2]+cur[3]) + 1.0
		best := 0
		bestDeficit := -1e9
		for i := 0; i < 4; i++ {
			if weights[i] <= 0 {
				continue
			}
			target := float64(weights[i]) / wSum * cSum
			deficit := target - float64(cur[i])
			if deficit > bestDeficit {
				bestDeficit = deficit
				best = i
			}
		}
		*[]*int{&cl.char.Vital, &cl.char.Str, &cl.char.Tgh, &cl.char.Dex}[best]++
		cl.char.Points--
	}
}

// cloneSync 手动让队伍中的所有陪打队友对齐本体（等级、总能力点、装备、宠物等级）并补满状态（保留各自的档案、定位与自定义配宠）。
func (w *World) cloneSync(e *entity) {
	if e.fight != nil {
		w.sysMsg(e, "【分身队伍】战斗中无法同步分身。", colorRed)
		return
	}
	if !e.isLeader() {
		w.sysMsg(e, "【分身队伍】当前没有分身队伍。", colorYellow)
		return
	}
	n := w.alignCloneMates(e)
	if n == 0 {
		w.sysMsg(e, "【分身队伍】队伍中没有你的分身。", colorYellow)
		return
	}
	w.sysMsg(e, fmt.Sprintf("【分身队伍】%d 名队友已对齐你的最新等级、总能力点、装备与宠物等级，状态已全满（每场战斗开打前也会自动对齐）！", n), colorYellow)
	w.sendCloneStatusMsg(e)
}

// clearClones 清除 e 拥有的所有分身队友并从地图移除，返回清除数量。
func (w *World) clearClones(e *entity) int {
	if e == nil {
		return 0
	}
	e.resetCloneConfig() // 分身队解散：配置复位成刷怪
	if e.party == nil {
		return 0
	}
	var clones []*entity
	for _, m := range e.party.slots {
		if m != nil && m.isClone && m.cloneOwner == e.id {
			clones = append(clones, m)
		}
	}
	for _, cl := range clones {
		if cl.fight != nil {
			w.abandonBattle(cl)
		}
		w.leaveParty(cl, false)
		w.removeFromFloor(cl)
	}
	if len(clones) > 0 {
		w.sendCloneStatusMsg(e)
	}
	return len(clones)
}

// refreshCloneAppearance 让附近能看到分身 m 的玩家立即刷新其头顶新名字与形象。
func (w *World) refreshCloneAppearance(m *entity) {
	info := m.info()
	for _, o := range w.floors[m.floor] {
		if o != m && o.client != nil && o.visible[m.id] {
			o.client.Send(&proto.ObjDisappear{IDs: []int{m.id}})
			o.client.Send(&proto.ObjAppear{Objs: []proto.ObjInfo{info}})
		}
	}
}

// sendOverviewSync 推送「状态总览」同步讯息（proto.StatusSync，不进聊天栏）：ASSA 状态卡、快捷传送的纪元锁、家族银行的携带上限都看它。
// 倍率是 0.1 的整数倍（×10 送整数，协议没有小数型别）。
func (w *World) sendOverviewSync(e *entity) {
	if e == nil || e.isClone || e.client == nil {
		return
	}
	e.client.Send(w.overviewSync(e))
}

func (w *World) overviewSync(e *entity) *proto.StatusSync {
	era := w.getEra(e)
	eraDef := getEraDef(era)
	mb := w.getManorBonuses(e)
	effExp := w.Rules.ExpRate * (1.0 + float64(mb.ExpPct)/100.0)
	fruitPct := 0
	fruitMin := 0
	if e.addExp.power > 0 && e.addExp.secs > 0 {
		fruitPct = e.addExp.power
		fruitMin = (e.addExp.secs + 59) / 60
		effExp = effExp * (1.0 + float64(fruitPct)/100.0)
	}
	x10 := func(v float64) int { return int(math.Round(v * 10)) }
	return &proto.StatusSync{
		Gold: e.char.Gold, MaxGold: maxGold(e.char.Trans), Fame: e.char.Fame / 100, Vouchers: w.getVouchers(e), Essence: w.getEssence(e),
		ExpX10: x10(w.Rules.ExpRate), EffExpX10: x10(effExp), DropX10: x10(w.Rules.DropRate), EncX10: x10(w.Rules.EncounterRate),
		WalkX10: x10(w.Rules.WalkSpeed), BspeedX10: x10(w.Rules.BattleSpeed),
		Era: era, EraName: eraDef.Ver + " " + eraDef.Title, Manors: w.manorAnyOwnedCount(e), Clan: len(w.loadClanState(e).Members),
		Dex: dexCount(w.loadPokedex(e)), DexPct: w.pokedexBonusPct(e), FruitPct: fruitPct, FruitMin: fruitMin,
	} // 虚拟灵石囊已删，不再送灵石
}

// handleStatusInfoChat 在聊天栏直接打印简洁实用的角色状态（石币、声望、点券、实时经验/掉率/移速/战速倍率与当前版本；不显示多余虚拟灵石与未建族时的模拟族人）。
func (w *World) handleStatusInfoChat(e *entity) {
	if e == nil || e.isClone {
		return
	}
	era := w.getEra(e)
	eraDef := getEraDef(era)
	mb := w.getManorBonuses(e)
	effExp := w.Rules.ExpRate * (1.0 + float64(mb.ExpPct)/100.0)
	fruitNote := ""
	if e.addExp.power > 0 && e.addExp.secs > 0 {
		fruitMin := (e.addExp.secs + 59) / 60
		effExp = effExp * (1.0 + float64(e.addExp.power)/100.0)
		fruitNote = fmt.Sprintf(" 含果+%d%%/%dm", e.addExp.power, fruitMin)
	}
	famNote := ""
	if e.char.Family != "" {
		famNote = fmt.Sprintf(" | 家族 %s", e.char.Family)
	}
	w.sysMsg(e, fmt.Sprintf("【状态信息】%s Lv.%d(%d转) | 石币 %d/%d | 声望 %d | 宠物精华 %d | 点券 %d | 版本 %s%s",
		e.name, e.char.Level, e.char.Trans, e.char.Gold, maxGold(e.char.Trans), e.char.Fame/100, w.getEssence(e), w.getVouchers(e), eraDef.Ver, famNote), colorYellow)
	w.sysMsg(e, fmt.Sprintf("【当前倍率】经验 %.1fx(综合%.1fx%s) | 战利品掉率 %.1fx | 遇敌 %.1fx | 移速 %.1fx | 战速 %.1fx",
		w.Rules.ExpRate, effExp, fruitNote, w.Rules.DropRate, w.Rules.EncounterRate, w.Rules.WalkSpeed, w.Rules.BattleSpeed), colorAqua)
}

// syncCloneFocusTarget 当本体提交攻击目标且开启集火时，把所有 dps 分身（及战宠）的攻击目标对齐到本体同一目标。
// 本体站在哪一边就看哪一边：0 边的目标在 10..19，决斗里站 1 边的本体目标在 0..9（以前只认 0 边，1 边的陪打队友从不跟本体集火）。
func (w *World) syncCloneFocusTarget(room *battleRoom, owner *entity, ownerCmd battle.Command) {
	if room == nil || owner == nil || owner.isClone || !owner.cloneFocus || owner.fight == nil {
		return
	}
	side := owner.fight.slot / battle.SideOffset
	lo := (1 - side) * battle.SideOffset // 对面的位置范围 lo..lo+9
	if ownerCmd.Kind != battle.Attack || ownerCmd.Target < lo || ownerCmd.Target >= lo+battle.SideOffset {
		return
	}
	tgt := ownerCmd.Target
	if f := room.b.F[tgt]; f == nil || !f.Alive() {
		return
	}
	room.focusSet(side, tgt) // 记住主号这次打的目标：他之后几回合不攻击（放精灵、吃药、防御）时，输出分身继续打它（cloneai.go）
	for _, m := range room.members {
		if !m.isClone || m.cloneOwner != owner.id || m.fight == nil || m.cloneRole != cloneRoleDPS {
			continue
		}
		if w.squadManualFor(room, m) {
			continue // 手动指挥的队友打谁由玩家定，不被本体的目标改掉（用户 2026-12-02 定）
		}
		if m.fight.cmd != nil && m.fight.cmd.Kind == battle.Attack {
			m.fight.cmd.Target = tgt
		}
		if m.fight.petCmd != nil && m.fight.petCmd.Kind == battle.Attack {
			m.fight.petCmd.Target = tgt
		}
	}
}

func pickBestAttackSkill(pf *battle.Fighter, preferCoop bool) *data.Skill {
	var bestSkill *data.Skill
	bestScore := -1
	for _, sk := range pf.Skills {
		if sk == nil || (sk.Field != 0 && sk.Field != 1) {
			continue
		}
		score := -1
		switch sk.Func {
		case "PETSKILL_NormalAttack":
			if preferCoop {
				score = 80 // 合击模式下优先普攻以参与全队合击
			} else {
				score = 20
			}
		case "PETSKILL_ContinuationAttack":
			score = 50
		case "PETSKILL_EarthRound", "PETSKILL_PowerBalance":
			score = 40
		case "PETSKILL_NoGuard", "PETSKILL_NormalGuard", "PETSKILL_Guardian":
			// 不防守战法/防御/忠犬属于非主动攻击技，严禁当攻击技选出导致原地发呆断合击
			continue
		default:
			if sk.Target == 1 || sk.Target == 3 || sk.Target == 6 {
				score = 10
			}
		}
		if score > bestScore {
			bestScore = score
			bestSkill = sk
		}
	}
	return bestSkill
}

// onlyClonesInParty：e 是队长，队里除了自己全是它自己的陪打分身（没有真人队友）。
func (w *World) onlyClonesInParty(e *entity) bool {
	if e == nil || e.party == nil || e.party.leader() != e {
		return false
	}
	hasClone := false
	for _, m := range e.party.slots {
		if m == nil || m == e {
			continue
		}
		if !m.isClone || m.cloneOwner != e.id {
			return false
		}
		hasClone = true
	}
	return hasClone
}
