package world

import (
	"fmt"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 宠物在战斗里的世界层部分：捕获前的检查与捕获后变成宠物、宠物逃走、战斗结束时的经验与忠诚度。

// captureNeeds 是 battle_event.c 的 NeedEnemy（_CAPTURE_FREES，含 _WOLF_TAKE_AXE）：
// 这些敌人模板（CHAR_PETID）要身上同时带着表里的每一种道具才抓得到，抓到后那些道具全部收走。
var captureNeeds = map[int][]int{
	524: {2456}, 961: {20219}, 953: {20223}, 962: {20222}, 777: {20253}, 796: {20247}, 812: {20259},
	1105: {1690, 1691, 1692}, 8: {1810}, 145: {2236}, 146: {2236},
}

// exchangeOnlyPetTemps 是「兑换/活动限定宠」：白虎、四马年兽、青龙、朱雀、玄武、麒麟、机暴、机人龙、
// 羊/猴/鸡/狗/猪年兽、3.0 五色 2D 人龙、扑满乌力、MM、机豹、鲁比、玩家版雷尔/艾斯卓恩等，
// 严禁在任何野外或常规战斗中直接捕捉（仅能通过对应版本兑换/任务获得）。
var exchangeOnlyPetTemps = map[int]bool{
	304: true, 401: true, 725: true, 777: true,
	901: true, 902: true, 903: true, 904: true,
	918: true, 933: true, 965: true, 968: true,
	1056: true, 1057: true, 1058: true, 1059: true,
	1140: true, 1145: true, 1211: true, 203: true,
	165: true, 166: true, 167: true, 168: true,
	1212: true, 1213: true, 1214: true, 1215: true,
	1282: true, 1283: true, 1284: true, 1285: true, 1286: true,
	1312: true, 1313: true, 1314: true, 1315: true,
	1382: true, 1383: true, 1384: true, 1385: true,
	1451: true, 1452: true,
	// 高级点券商城「魔兽之蛋」开得出的五只（enemy 1979/1980/2057/2058/2080 = 赫拉克勒斯/翟贝里恩/洛奇斯德/缪那/雷帝斯洛）
	985: true, 986: true, 1047: true, 1048: true, 1060: true,
	// 2026-12-01 进高级点券商城的：布伊德、吉比、蒙奇、四条卡恩蛇
	311: true, 910: true, 969: true, 957: true, 958: true, 959: true, 960: true,
}

// questCaptureFloors 是「任务战斗限定捕捉宠」：只能在指定任务地图中捕捉，其他场合一律禁止捕捉。
// 如 2.5 四大守护兽（T:693~696）仅限漆黑洞窟转生楼层（32004/32006/32008/32012）；
// 金暴·斑尼迪克（T:812）仅限 3.0 帕拉火之眼（60054，且需携带 captureNeeds 道具 20259）；
// 讦谯龙任务的艾蜜 / 雷诛 / 讦谯龙（T:961 / 953 / 962）见下表，各自还要带着 captureNeeds 的道具。
var questCaptureFloors = map[int][]int{
	693: {32004, 32006, 32008, 32012},
	694: {32004, 32006, 32008, 32012},
	695: {32004, 32006, 32008, 32012},
	696: {32004, 32006, 32008, 32012},
	812: {60054},
	// 4.0 讦谯龙任务（eden3/gan）三只可抓的人宠：艾蜜 961 只在玛丽娜丝的庄园、雷诛 953 只在五兄弟山寨地下 4 楼、讦谯龙 962 只在吉鲁岛小象区
	961: {2030},
	953: {31704},
	962: {300},
}

func isPurgedPrivatePetTemp(tid int) bool {
	if tid > 1460 {
		return true
	}
	if (tid >= 161 && tid <= 164) || (tid >= 204 && tid <= 208) || tid == 600 || tid == 934 || tid == 1308 {
		return true
	}
	return false
}

// petRequiredEra 返回宠物模板所属的最低版本纪元，防止低纪元绕过门禁捕获后续版本物种。
func petRequiredEra(tid int) int {
	switch {
	case tid == 145 || tid == 146: // 7.0 双头狼（萨德迪比、萨德斯凯）：官方 7.0，另要带任务道具 2236 才遇得到、抓得到（captureNeeds）
		return Era70
	case tid >= 1000 && tid <= 1150: // 5.0 融合与泪之海系（罗多克雷/史卡鲁/融合形态等）
		return Era50
	case tid == 812 || (tid >= 981 && tid <= 984): // 4.0 金暴/四色狼人系
		return Era40
	case tid >= 750 && tid <= 999: // 3.0 伊甸新大陆物种（含粉/黑/水人龙、风虎、动物园宠等）
		return Era30
	}
	return Era25
}

// canCapture 是 BATTLE_CaptureItemCheck 加上 PET_createPetFromCharaIndex 的宠物栏空位检查、
// 兑换宠禁捕门禁、物种版本门禁、任务限定地图捕捉检查与私服魔改宠屏蔽。
func (w *World) canCapture(e *entity, d *battle.Fighter) bool {
	if d.Seed == nil || e.pets.free() < 0 {
		return false
	}
	tid := d.Seed.TempNo
	if isPurgedPrivatePetTemp(tid) || exchangeOnlyPetTemps[tid] {
		return false
	}
	if w.PrivateServer && !e.isClone {
		if need := petRequiredEra(tid); w.getEra(e) < need {
			return false
		}
	}
	if floors, ok := questCaptureFloors[tid]; ok {
		allowed := false
		for _, fl := range floors {
			if e.floor == fl {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	for _, id := range captureNeeds[tid] {
		found := false
		for _, it := range e.inv {
			found = found || it != nil && it.ID == id
		}
		if !found {
			return false
		}
	}
	return true
}

// afterTurn 处理一回合里影响宠物栏的事：
// 捕获成功（BATTLE_Capture）：敌人变成宠物放进宠物栏，忠诚度最多 CHAR_DEFAULTMAXAI（转生角色 90，captureLoyalty），收走必要道具（BATTLE_CaptureItemDelAll）；
// 宠物逃走（BATTLE_LostEscape）：改为休息，主人魅力 −1；
// 换宠物（BATTLE_PetIn / PetOut）：收回的宠物按离开战斗结算（settleRecalled），叫出的宠物成为出战的宠物（CHAR_DEFAULTPET）。
func (w *World) afterTurn(e *entity, ev []battle.Event) {
	ft := e.fight
	pets, items := false, false
	for _, x := range ev {
		switch {
		case x.Kind == battle.PetIn && x.Actor == ft.slot:
			for i, pf := range ft.b.Recalled { // 收回的宠物（组队时别人的也在这里，按位置认自己的）
				if pf.Slot == ft.slot+5 {
					w.settleRecalled(e, ft, pf)
					ft.b.Recalled = append(ft.b.Recalled[:i:i], ft.b.Recalled[i+1:]...)
					break
				}
			}
			ft.pet, e.pets.Battle = -1, -1
			pets = true
		case x.Kind == battle.PetOut && x.Actor == ft.slot:
			ft.pet, e.pets.Battle = ft.swapTo, ft.swapTo
			if ft.swapTo >= 0 && ft.swapTo < PetSlots {
				ft.petUsed[ft.swapTo] = true
			}
			pets = true
		case x.Kind == battle.Capture && x.OK && x.Actor == ft.slot:
			t := ft.b.F[x.Target]
			p := petFromFighter(t, e.char.ID)
			w.captureLoyalty(e, p) // 忠诚度最多 CHAR_DEFAULTMAXAI 60，转生角色 90
			if w.addPet(e, p) < 0 {
				continue
			}
			pets = true
			for _, id := range captureNeeds[t.Seed.TempNo] {
				for i, it := range e.inv {
					if it != nil && it.ID == id {
						e.inv[i], items = nil, true
					}
				}
			}
		case x.Kind == battle.Vary && x.Actor == ft.slot && x.Consume:
			// 战斗中的变身（ITEM_metamo / MAGIC_Metamo）：对自己是变回来，对出战的宠物是变成它 x.Damage 秒
			if x.Target == ft.slot || ft.pet < 0 || e.pets.Pets[ft.pet] == nil {
				e.metamo = nil
			} else {
				e.metamo = &metamoState{sprite: e.pets.Pets[ft.pet].Sprite, until: w.now().Add(time.Duration(x.Damage) * time.Second), body: e.inv[data.SlotBody]}
			}
		case x.Kind == battle.Flee && x.Actor == ft.slot+5:
			// 怯战 / 旅程伙伴 / 狂狮怒吼：宠物被赶回主人身边（BATTLE_PetDefaultExit，CHAR_DEFAULTPET = -1）
			e.pets.Battle = -1
			pets = true
		case x.Kind == battle.Steal && x.OK && x.Result == battle.StealMoneyResult && x.Actor == ft.slot+5:
			// 捐献得手（BATTLE_StealMoney）：石币已在 wireStealMoney 加好；宠物回到主人身边待命（CHAR_DEFAULTPET = -1），要再叫出来
			e.pets.Battle = -1
			pets = true
			if !e.isClone {
				w.sysMsg(e, fmt.Sprintf("%s要到了 %d 石币。", ft.b.F[x.Actor].Name, x.Damage), colorYellow)
			}
		case x.Kind == battle.Steal && x.OK && x.Result != battle.StealMoneyResult && x.Target == ft.slot && !ft.room.vsTeam: // 对手队伍不发生偷窃
			if w.stolen(e, string(x.Result)) {
				items = true
			}
		case x.Kind == battle.Leave && x.Actor == ft.slot+5:
			e.pets.Battle = -1
			if !ft.room.noPenalty() { // 宠物自己离场的魅力惩罚：决斗、对手队伍没有
				e.char.Charm = max(0, min(100, e.char.Charm+battle.CHFixPetEscape))
			}
			pets = true
		case x.Fly > 0:
			// 忠犬替挡时实际被击飞的是 Guardian 槽位，而非原目标主人槽位
			hit := x.Target
			if x.Guardian >= 0 {
				hit = x.Guardian
			}
			if hit == ft.slot+5 {
				// 宠物被击飞（BATTLE_UltimateExtra）：离开战斗、收回（CHAR_DEFAULTPET = -1），P_vs_E 扣忠诚度 AI_FIX_PETULTIMATE（主人 10 级以下减半）
				if pf := ft.b.F[ft.slot+5]; pf != nil {
					pf.Escaped = true
				}
				if ft.pet >= 0 && ft.pet < PetSlots {
					ft.petFlown[ft.pet] = true
				}
				e.pets.Battle = -1
				if !ft.room.noPenalty() && ft.pet >= 0 && e.pets.Pets[ft.pet] != nil {
					e.pets.Pets[ft.pet].addVariableAI(battle.AIFixPetUltimate / deadDiv(e))
				}
				pets = true
			} else if hit == ft.slot {
				// 自己被击飞：宠物一起退场（BATTLE_PetDefaultExit），P_vs_E 扣魅力 CH_FIX_PLAYEULTIMATE 与出战宠物的忠诚度 AI_FIX_PLAYERULTIMATE；
				// 离开战斗与传回记录点在 resolveTurn → flownHome
				if pf := ft.b.F[ft.slot+5]; pf != nil {
					pf.Escaped = true
				}
				if !ft.room.noPenalty() {
					e.char.Charm = max(0, min(100, e.char.Charm+battle.CHFixPlayerUltimate/deadDiv(e)))
					if ft.pet >= 0 && e.pets.Pets[ft.pet] != nil {
						e.pets.Pets[ft.pet].addVariableAI(battle.AIFixPlayerUltimate / deadDiv(e))
					}
				}
				pets = true
			}
		}
	}
	if items {
		w.itemsChanged(e)
	}
	if pets {
		w.petsChanged(e)
	}
}

// deadDiv 是 BATTLE_NormalDeadExtra / UltimateExtra 的 levelflg：主人 10 级以下惩罚减半。
func deadDiv(e *entity) int {
	if e.char.Level <= 10 {
		return 2
	}
	return 1
}

// settlePet 在战斗结束时把出战宠物的状态写回宠物栏（任何结果都要做）：
// HP（倒下的回到 1，BATTLE_Exit）、这场累计的忠诚度变动（打主人的宠物、打倒敌人）、
// 倒下的惩罚（BATTLE_NormalDeadExtra：宠物倒下 AI_FIX_PETDEAD、主人倒下 AI_FIX_PLAYERDEAD，主人 10 级以下减半）。
func (w *World) settlePet(e *entity, ft *fight) {
	pf := ft.b.F[ft.slot+5]
	if ft.pet < 0 || pf == nil {
		return
	}
	p := e.pets.Pets[ft.pet]
	if p == nil {
		return
	}
	div := 1
	if e.char.Level <= 10 {
		div = 2
	}
	// BATTLE_AddExp：每打倒一只，敌人等级比宠物高时 +AI_FIX_PETGOLDWIN，否则 +AI_FIX_PETWIN
	for _, f := range petKills(ft) {
		if f.Level > pf.Level {
			pf.AIDelta += battle.AIFixPetGoldWin
		} else {
			pf.AIDelta += battle.AIFixPetWin
		}
	}
	p.addVariableAI(pf.AIDelta)
	if pf.HP <= 0 && !pf.Escaped && !ft.room.noPenalty() { // 倒下的惩罚只有 P_vs_E（对手队伍照对打：没有）
		p.addVariableAI(battle.AIFixPetDead / div)
		w.petDeathLoss(e, p)
	}
	if pf.HP <= 0 && !pf.Escaped && !ft.room.vsTeam { // Pet_Check_Die：玛蕾菲雅倒下扣成长与忠诚（原版不看是不是 PvP，决斗照扣；对手队伍没有奖励，也不扣）
		w.marefiaDeathLoss(p)
	}
	if ft.b.F[ft.slot].HP <= 0 && !ft.room.noPenalty() && !ft.b.F[ft.slot].Flown {
		p.addVariableAI(battle.AIFixPlayerDead / div)
	}
	p.HP = max(1, pf.HP)
}

// settleRecalled 是收回宠物时的 BATTLE_Exit：HP 写回（倒下的回到 1）、累计的忠诚度变动与倒下的惩罚；
// 打倒敌人的经验与忠诚度要到战斗结束时还在场才拿得到（BATTLE_AddExp），收回的宠物打倒的敌人不再算给这个位置；
// 经验共享时改算在主人名下（经验还是大家一起拿，忠诚度不给新叫出来的那只）。
func (w *World) settleRecalled(e *entity, ft *fight, pf *battle.Fighter) {
	for _, f := range ft.b.F {
		if f != nil && f.Enemy() && f.KilledBySlot(pf.Slot) {
			if f.KilledBy == pf.Slot {
				f.KilledBy = -1
			}
			f.CoopKillers &^= 1 << uint(pf.Slot)
			if w.Rules.ShareExp {
				f.KilledBy = ft.slot
			}
		}
	}

	if ft.pet < 0 || e.pets.Pets[ft.pet] == nil {
		return
	}
	p := e.pets.Pets[ft.pet]
	p.addVariableAI(pf.AIDelta)
	if pf.HP <= 0 && !pf.Escaped {
		div := 1
		if e.char.Level <= 10 {
			div = 2
		}
		if !ft.room.noPenalty() { // 收回的宠物是倒下的：忠诚、成长的惩罚（决斗、对手队伍没有）
			p.addVariableAI(battle.AIFixPetDead / div)
			w.petDeathLoss(e, p)
		}
		if !ft.room.vsTeam {
			w.marefiaDeathLoss(p) // Pet_Check_Die（决斗照原版扣，对手队伍不扣）
		}
	}
	p.HP = max(1, pf.HP)
}

// petDeathLoss 是额外新功能（rules.petDeathLoss）：宠物在对敌人的战斗里倒下时扣掉成长。
// 扣的量按 petLevelUp 的平均值算：每项基本状态扣 (成长率 + 2.5) × 档次倍率中间值 × petDeathLoss，不低于 1；原版只扣忠诚度，不扣成长。
func (w *World) petDeathLoss(e *entity, p *Pet) {
	n := w.Rules.PetDeathLoss
	if n <= 0 {
		return
	}
	rank := p.Rank
	if rank < 0 || rank > 5 {
		rank = 0
	}
	f := float64(rankRand[rank][0]+rankRand[rank][1]) / 2 * 0.01
	lose := func(v *int, grow int) { *v = max(1, *v-int((float64(grow)+2.5)*f*n)) }
	lose(&p.Vital, p.Alloc[0])
	lose(&p.Str, p.Alloc[1])
	lose(&p.Tgh, p.Alloc[2])
	lose(&p.Dex, p.Alloc[3])
	w.sysMsg(e, fmt.Sprintf("%s倒下了，成长减少了。", p.displayName()), colorYellow)
}

// petKills 是宠物打倒的敌人（BATTLE_AddExp 的 pBidList 是宠物时）。
func petKills(ft *fight) []*battle.Fighter {
	pf := ft.b.F[ft.slot+5]
	if ft.pet < 0 || pf == nil {
		return nil
	}
	var out []*battle.Fighter
	for _, f := range ft.b.F {
		if f != nil && f.Enemy() && f.HP <= 0 && f.KilledBySlot(pf.Slot) {
			out = append(out, f)
		}
	}
	return out
}

// petKillExp 是 BATTLE_AddExp 里宠物的那一份：打倒的敌人的经验按宠物与敌人的等级差折算。
func (w *World) petKillExp(ft *fight) int {
	exp := 0
	for _, f := range petKills(ft) {
		exp += battle.KillExp(f.Exp, ft.b.F[ft.slot+5].Level, f.Level)
	}
	return exp
}

// petResult：战斗结束时出战宠物拿经验、升级，回传结果窗口的一行（宠物倒下时拿不到）。
func (w *World) petResult(e *entity, ft *fight, exp int) []proto.PetResult {
	pf := ft.b.F[ft.slot+5]
	if ft.pet < 0 || pf == nil || !pf.Alive() || e.pets.Pets[ft.pet] == nil {
		return []proto.PetResult{}
	}
	p := e.pets.Pets[ft.pet]
	ups := w.petGainExp(e, p, exp) // 饲育声望已在 petGainExp 里按级加过，不再另加
	return []proto.PetResult{{Slot: ft.pet, Name: p.displayName(), Exp: exp, LevelUp: ups, Level: p.Level}}
}

// stolen 是偷窃得手（BATTLE_Steal）：偷钱扣 RAND(8,12)%，偷道具是随机一件没装备的道具（直接消失，偷的人拿不到）；
// 没钱 / 没道具时什么也没偷到。回传道具栏有没有变。
func (w *World) stolen(e *entity, what string) bool {
	if what == "gold" {
		if e.char.Gold <= 0 {
			return false
		}
		lose := e.char.Gold * (8 + w.rnd.IntN(5)) / 100
		e.char.Gold -= lose
		w.sysMsg(e, e.char.Name+"被偷了一些东西。", colorWhite)
		w.sendInventory(e)
		return false
	}
	var bag []int
	for i := data.EquipSlots; i < data.ItemSlots; i++ {
		if e.inv[i] != nil && !isExpPotItem(e.inv[i]) { // 经验之壶偷不走
			bag = append(bag, i)
		}
	}
	if len(bag) == 0 {
		return false
	}
	e.inv[bag[w.rnd.IntN(len(bag))]] = nil
	w.sysMsg(e, e.char.Name+"被偷了一些东西。", colorWhite)
	return true
}
