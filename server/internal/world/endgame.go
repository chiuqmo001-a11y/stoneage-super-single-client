package world

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 单机私服中后期深度养成体系（方向 3）+ 地图遇敌百科与规则持久化（方向 4）：
//   （原来的 1. 玛蕾菲雅虚拟灵石囊 / 喂石已删：MM 按原版走灵石项链，见 itemuse.go useOtherEditBase、pet.go marefiaLevelUpLoss）
//   2. 单机五人试炼爬塔（1~15 层为 2.5/4.0 纯怪物军团，锚定黑暗精灵王；每 5 层首通发 500/1000/1500 点券 + 上等起随机宠，不送石币）
//   3. 经典单机生涯里程碑（6 大成就进度检测 + 防重复领奖，终极赠玄武·美拉！）
//   4. 宠物装备工坊（动态检索真实宠物 7 格装备，按部位供点券兑换）
//   5. /mapinfo（当前楼层遇敌表与可抓 1 级宠精确坐标百科）+ /saverules（GM 调参持久化重启生效）

const (
	// 9260 / 9261 是已删的试炼导师主选单与 MM 喂石选单，别再用
	psSeqHubTower = 9262
	psSeqHubMile  = 9263
	psSeqHubPetEq = 9264

	towerMaxFloor = 30
)

func (w *World) getTowerBest(e *entity) int {
	val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_tower:%d", e.char.ID))
	if err != nil || val == "" {
		return 0
	}
	n, _ := strconv.Atoi(val)
	return max(0, n)
}

func (w *World) setTowerBest(e *entity, floor int) {
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_tower:%d", e.char.ID), strconv.Itoa(floor))
}

// ---------------- 2. 单机五人试炼爬塔（1~15 层为 2.5/4.0 纯怪物军团，锚定黑暗精灵王；16~30 层留待 5.0+） ----------------

type towerPetPoolEntry struct {
	EID  int
	Name string
}

type towerReward struct {
	vouchers int // 1~15 层：仅 5/10/15 层直接发放 500/1000/1500 点券，不送石币；16~30 层沿用旧基数
	petID    int
	petName  string
	petPool  []towerPetPoolEntry // 每 5 层（5/10/15）首通随机宠物池（严格筛至上等～超极品）
}

// 试炼之塔 5 / 10 / 15 层首通宠物池（全 ≤4.0 合法宠物，官方名称，绝无魔兽与 5.0+ 宠；全部保底上等～超极品）
// 5 层基础 8 只 + 动态追加「当前人物形象对应可骑老虎 1 只 + 对应可骑雷龙 1 只」= 共 10 只随机。
var (
	towerPetPool5Base = []towerPetPoolEntry{
		{352, "巴朵兰恩"},
		{351, "左迪洛斯"},
		{353, "帖拉所伊朵"},
		{54, "利则诺顿"},
		{55, "扬奇洛斯"},
		{56, "邦浦洛斯"},
		{57, "邦奇诺"},
		{481, "布鲁顿"},
	}
	towerPetPool10 = []towerPetPoolEntry{
		{1794, "葛雷基欧"},
		{1795, "葛雷洛比"},
		{1796, "葛雷吉鲁"},
		{1797, "葛雷马恩"},
		{1946, "艾迪希洛"},
		{1926, "鲁比"},
		{1947, "蒙奇"},
	}
	towerPetPool15 = []towerPetPoolEntry{
		{1610, "佩露夏"},
		{1845, "凯恩"},
		{2258, "菲奇亚"},
		{2474, "美拉"},
		{1645, "斑尼迪克"},
		{1973, "朵巴奈特"},
	}
)

// towerMatchRideEntry 从候选中挑出与人物形象 sprite 合法匹配的可骑宠（未匹配时回退最后一项）。
func (w *World) towerMatchRideEntry(sprite int, cands []int) towerPetPoolEntry {
	eid := cands[len(cands)-1]
	if w != nil && w.game != nil && w.game.Battle != nil && sprite > 0 {
		for _, id := range cands {
			if w.cloneMateCanRide(sprite, id) {
				eid = id
				break
			}
		}
	}
	name := ""
	if w != nil && w.game != nil && w.game.Battle != nil {
		if en := w.game.Battle.Enemies[eid]; en != nil {
			if tp := w.game.Battle.Temps[en.TempNo]; tp != nil {
				name = tp.Name
			}
		}
	}
	return towerPetPoolEntry{EID: eid, Name: name}
}

// towerRewardPoolFor 返回第 fl 层对玩家 e 的首通随机宠物池（5 层动态拼入本人物对应的骑虎与骑雷龙）。
func (w *World) towerRewardPoolFor(e *entity, fl int) []towerPetPoolEntry {
	switch fl {
	case 5:
		pool := make([]towerPetPoolEntry, 0, len(towerPetPool5Base)+2)
		pool = append(pool, towerPetPool5Base...)
		spr := 0
		if e != nil {
			spr = e.char.Sprite
		}
		pool = append(pool, w.towerMatchRideEntry(spr, cloneMateTigers))
		pool = append(pool, w.towerMatchRideEntry(spr, cloneMateDragons))
		return pool
	case 10:
		return towerPetPool10
	case 15:
		return towerPetPool15
	default:
		return nil
	}
}

// newTowerRewardPet 生成试炼塔首通奖励宠：仍走纯官方随机创建，但严格筛至「上等～超极品」（grade >= gradeUpper）。
func (w *World) newTowerRewardPet(eid int, ownerID int64) (*Pet, int) {
	var best *Pet
	bestGrade := -1
	for i := 0; i < 200; i++ {
		pt := w.createAuthenticPet(eid, ownerID, false)
		if pt == nil {
			return nil, 0
		}
		g, ok := w.petPotentialGrade(pt)
		if ok && g >= gradeUpper {
			return pt, g
		}
		if best == nil || (ok && g > bestGrade) {
			best, bestGrade = pt, g
		}
	}
	return best, max(0, bestGrade)
}

// 黑暗精灵王本尊（楼 30619 / event69_13.arg，9 只满编）实测基准总四围：
// 10 层 = 100% 黑暗精灵王，15 层 = 150% 黑暗精灵王。
const (
	towerDSKAnchorHP  = 27129.0
	towerDSKAnchorAtk = 4591.0
	towerDSKAnchorDef = 4593.0
)

type towerFloorDef struct {
	title     string
	lv        int
	eids      []int
	hpAnchor  float64 // 相对原版黑暗精灵王本尊总血量（27129）的倍率；10F=1.00，15F=1.50
	atkAnchor float64 // 相对原版黑暗精灵王本尊总攻/防（4591/4593）的倍率
	agiMul    float64 // 敏捷温和倍率
	keepMagic bool    // 保留精灵/守护/精灵王的真实魔法技（7F 起逐步引入，10F 对标 100% 黑暗精灵王，15F 对标 150%）
}

// towerFloors15 定义 1~15 层纯怪物军团（2.5 开放 1~5 层，4.0 开放 6~15 层）：
// 每层 6~9 只怪兽，绝不逃跑、不可捕捉、配齐真实技能；第 1 只站正中主将位。
// 锚点：10F 实战强度对齐原版黑暗精灵王（100%，顶配4.0双奶 ~45%），15F 严格对齐黑暗精灵王 150%（顶配4.0双奶 ~12%–15%），
// 血量、攻防、实测胜率 1F→15F 严格单调递增、零倒挂。
var towerFloors15 = [15]towerFloorDef{
	// 1~5 层（2.5 阶段：纯物理/经典怪兽，面向 2.5 成长→2.5 毕业五人队）
	{title: "第1层·尼斯猛虎阵", lv: 50, eids: []int{310, 309, 307, 308, 307, 308}, hpAnchor: 0.14, atkAnchor: 0.34, agiMul: 0.86},
	{title: "第2层·奇喀喀岩龟阵", lv: 60, eids: []int{50, 39, 39, 307, 308, 54}, hpAnchor: 0.22, atkAnchor: 0.46, agiMul: 0.89},
	{title: "第3层·疾风飞龙阵", lv: 70, eids: []int{341, 309, 310, 307, 308, 55, 57}, hpAnchor: 0.30, atkAnchor: 0.58, agiMul: 0.92},
	{title: "第4层·漆黑雷龙阵", lv: 80, eids: []int{333, 330, 331, 332, 55, 57, 54}, hpAnchor: 0.39, atkAnchor: 0.71, agiMul: 0.95},
	{title: "Boss·五兄弟人龙王阵", lv: 92, eids: []int{57, 55, 54, 481, 56, 352, 351, 333}, hpAnchor: 0.49, atkAnchor: 0.85, agiMul: 1.00},
	// 6~10 层（4.0 前半：平滑攀升至 10F = 100% 黑暗精灵王难度）
	{title: "第6层·暴龙先锋营", lv: 98, eids: []int{1404, 1407, 1406, 352, 351, 330, 333, 331}, hpAnchor: 0.59, atkAnchor: 0.90, agiMul: 1.02},
	{title: "第7层·地水双灵阵", lv: 104, eids: []int{1686, 1687, 1677, 1678, 1794, 1795, 1404, 351}, hpAnchor: 0.69, atkAnchor: 0.94, agiMul: 1.04, keepMagic: true},
	{title: "第8层·炎风双灵阵", lv: 110, eids: []int{1688, 1689, 1686, 1679, 1680, 1796, 1797, 1404, 1645}, hpAnchor: 0.79, atkAnchor: 0.98, agiMul: 1.07, keepMagic: true},
	{title: "第9层·暗灵前哨阵", lv: 116, eids: []int{1690, 1688, 1687, 1678, 1679, 1677, 1680, 352, 351}, hpAnchor: 0.89, atkAnchor: 1.02, agiMul: 1.09, keepMagic: true},
	{title: "Boss·黑暗精灵先锋阵", lv: 122, eids: []int{1690, 1688, 1687, 1689, 1686, 1678, 1679, 1677, 1680}, hpAnchor: 1.00, atkAnchor: 1.06, agiMul: 1.12, keepMagic: true},
	// 11~15 层（4.0 冲顶收官：110% → 150% 黑暗精灵王；15F 黑暗精灵王+守护+四圣兽终极团本）
	{title: "第11层·暗灵年兽前锋", lv: 124, eids: []int{1690, 1688, 1687, 1689, 1686, 1794, 1678, 1677, 1680}, hpAnchor: 1.10, atkAnchor: 1.14, agiMul: 1.15, keepMagic: true},
	{title: "第12层·暗灵双年兽阵", lv: 126, eids: []int{1690, 1688, 1687, 1689, 1686, 1794, 1795, 1677, 1680}, hpAnchor: 1.20, atkAnchor: 1.22, agiMul: 1.18, keepMagic: true},
	{title: "第13层·暗灵四兽阵", lv: 128, eids: []int{1690, 1688, 1687, 1689, 1686, 1794, 1795, 1796, 1797}, hpAnchor: 1.30, atkAnchor: 1.31, agiMul: 1.20, keepMagic: true},
	{title: "第14层·暗灵圣殿守卫", lv: 130, eids: []int{1690, 1688, 1687, 1677, 1680, 1610, 1845, 1645, 1973}, hpAnchor: 1.40, atkAnchor: 1.40, agiMul: 1.23, keepMagic: true},
	{title: "终极Boss·黑暗圣兽巅峰阵", lv: 132, eids: []int{1690, 1688, 1687, 1677, 1680, 1610, 1845, 2258, 2474}, hpAnchor: 1.50, atkAnchor: 1.50, agiMul: 1.26, keepMagic: true},
}

// towerFloorLevel 试炼塔第 fl 层的怪物等级：1~15 层取 towerFloors15，16~30 层沿用 35+fl×5（封顶 140）。
func towerFloorLevel(fl int) int {
	if fl >= 1 && fl <= len(towerFloors15) {
		return towerFloors15[fl-1].lv
	}
	return min(140, 35+fl*5)
}

func towerPoolNames(pool []towerPetPoolEntry) string {
	names := make([]string, len(pool))
	for i, p := range pool {
		names[i] = p.Name
	}
	return strings.Join(names, "/")
}

func towerStageInfo(fl int) (title string, lv int, enemyIDs []int, rw towerReward) {
	if fl >= 1 && fl <= len(towerFloors15) {
		def := towerFloors15[fl-1]
		switch fl {
		case 5:
			rw = towerReward{vouchers: 500, petPool: towerPetPool5Base}
		case 10:
			rw = towerReward{vouchers: 1000, petPool: towerPetPool10}
		case 15:
			rw = towerReward{vouchers: 1500, petPool: towerPetPool15}
		}
		return def.title, def.lv, def.eids, rw
	}
	// 16~30 层属于 5.0+ 预留区间，暂不动
	lv = towerFloorLevel(fl)
	rw = towerReward{vouchers: 40 + fl*15}
	switch fl {
	case 20:
		return "Boss·艾迪希洛联军", lv, []int{1946, 1947, 1610, 353, 352}, towerReward{vouchers: 1200, petID: 1946, petName: "艾迪希洛"}
	case 25:
		return "Boss·四圣兽守护阵", lv, []int{1845, 2258, 2474, 1610, 353}, towerReward{vouchers: 2000, petID: 1845, petName: "凯恩"}
	case 30:
		return "终极Boss·圣兽巅峰", lv, []int{1845, 2258, 2474, 1610, 1946}, towerReward{vouchers: 5000, petID: 2258, petName: "菲奇亚"}
	}
	switch {
	case fl < 20:
		return fmt.Sprintf("第%d层·帖拉所伊朵阵", fl), lv, []int{353, 352, 351, 310, 55}, rw
	case fl < 25:
		return fmt.Sprintf("第%d层·圣兽前哨", fl), lv, []int{1946, 1947, 1645, 353, 352}, rw
	default:
		return fmt.Sprintf("第%d层·巅峰试炼", fl), lv, []int{1610, 1845, 1946, 353, 352}, rw
	}
}

var towerFallbackSkills = []int{40, 11, 51, 80, 150}

// newTowerEnemy 生成单只试炼塔守卫怪（不可捕捉；按需替换魔法技为常规物理战技）。
func (w *World) newTowerEnemy(eid, lv, idx int, stripMagic bool) *battle.Fighter {
	en := w.game.Battle.Enemies[eid]
	if en == nil {
		return nil
	}
	tmp := w.game.Battle.Temps[en.TempNo]
	if tmp == nil {
		return nil
	}
	spec := battle.EnemySpec{Enemy: en, Temp: tmp, Level: lv, DropRate: w.Rules.DropRate}
	f := battle.NewEnemy(spec, battle.EnemySlot(idx), w.game.Battle.Skills, w.rnd)
	if f.Seed != nil {
		f.Seed.Capture = false
	}
	if stripMagic {
		for k, sk := range f.Skills {
			if sk != nil && strings.Contains(sk.Func, "Magic") {
				f.Skills[k] = w.game.Battle.Skills[towerFallbackSkills[k%len(towerFallbackSkills)]]
			}
		}
	}
	return f
}

// buildTowerFighters 生成试炼塔第 fl 层的守关怪物军团。
// 1~15 层按原版黑暗精灵王本尊（27129 HP / 4591 攻 / 4593 防）为 100% 锚点，精确缩放至各层目标倍率（15 层 = 150%），
// 全部怪兽不可捕捉、绝不逃跑、配齐真实战斗技能（7~15 层保留守护/精灵/精灵王魔法）。
func (w *World) buildTowerFighters(fl int) []*battle.Fighter {
	_, lv, eids, _ := towerStageInfo(fl)
	var enemies []*battle.Fighter
	if fl >= 1 && fl <= len(towerFloors15) {
		def := towerFloors15[fl-1]
		var sumHP, sumAtk, sumDef float64
		for i, eid := range def.eids {
			f := w.newTowerEnemy(eid, def.lv, i, !def.keepMagic)
			if f == nil {
				continue
			}
			if bountyStdFill(f, w.game.Battle.Skills) {
				f.Tactics = bountyStdTactics
			} else {
				f.Tactics = bountySkillTactics(bountyEscRe.ReplaceAllString(f.Tactics, "es:0"), f.Skills[:])
			}
			sumHP += float64(max(1, f.MaxHP))
			sumAtk += float64(max(1, f.Atk))
			sumDef += float64(max(1, f.Def))
			enemies = append(enemies, f)
		}
		if len(enemies) > 0 && sumHP > 0 && sumAtk > 0 && sumDef > 0 {
			kHP := (towerDSKAnchorHP * def.hpAnchor) / sumHP
			kAtk := (towerDSKAnchorAtk * def.atkAnchor) / sumAtk
			kDef := (towerDSKAnchorDef * def.atkAnchor) / sumDef
			for _, f := range enemies {
				f.MaxHP = max(100, int(float64(f.MaxHP)*kHP))
				f.HP = f.MaxHP
				f.Atk = max(40, int(float64(f.Atk)*kAtk))
				f.Def = max(30, int(float64(f.Def)*kDef))
				f.Quick = max(20, int(float64(f.Quick)*def.agiMul))
			}
		}
		return enemies
	}
	// 16~30 层保留旧逻辑（5.0+ 阶段再规划）
	for i, eid := range eids {
		f := w.newTowerEnemy(eid, lv, i, fl >= 20)
		if f == nil {
			continue
		}
		if fl >= 20 {
			f.MaxHP = min(f.MaxHP, 1200+fl*70)
			f.HP = f.MaxHP
			f.Atk = min(f.Atk, 160+fl*6)
			f.Def = min(f.Def, 110+fl*4)
		}
		enemies = append(enemies, f)
	}
	return enemies
}

// 试炼之塔守卫的窗口（openHubTower / handleHubTower / planTowerFloor）见 pswin2_pk.go。

// towerStartError 开战前统一检查（预览窗口与实际开战共用，避免两处校验漂移）。
func (w *World) towerStartError(e *entity, fl int) string {
	if e.fight != nil || e.watch != nil {
		return "【试炼塔】已在战斗中！"
	}
	if e.isFollower() {
		return "【试炼塔】请由队长发起挑战。"
	}
	_, _, _, rw := towerStageInfo(fl)
	if fl > w.getTowerBest(e) && (rw.petID > 0 || len(rw.petPool) > 0) && e.pets.free() < 0 {
		return "【试炼塔】本层首通赠送宠物奖励，请先空出 1 个宠物栏位置再来挑战！"
	}
	return ""
}

func (w *World) startTowerFloor(e *entity, fl int) {
	if msg := w.towerStartError(e, fl); msg != "" {
		w.sysMsg(e, msg, colorRed)
		return
	}
	title, lv, _, rw := towerStageInfo(fl)
	enemies := w.buildTowerFighters(fl)
	if len(enemies) == 0 {
		return
	}
	w.sysMsg(e, fmt.Sprintf("【试炼塔】开始挑战 %s（Lv.%d，共 %d 只守卫）！", title, lv, len(enemies)), colorYellow)
	w.startBattleWith(e, enemies, nil, func(result string, members []*entity) {
		if result != "win" {
			w.sysMsg(e, fmt.Sprintf("【试炼塔】挑战 %s 未能通过，可调整 ESC→复制建队 阵容（高难Boss阵）或强化后再战！", title), colorRed)
			return
		}
		prevBest := w.getTowerBest(e)
		firstClear := fl > prevBest
		if firstClear {
			w.setTowerBest(e, fl)
		}
		// 1~15 层规则：不送石币；仅每 5 层（5/10/15）首通发放点券（500/1000/1500）+ 对应宠物池随机 1 只。
		if fl >= 1 && fl <= len(towerFloors15) {
			if !firstClear {
				w.saveProgress(e)
				w.sysMsg(e, fmt.Sprintf("【试炼塔】重刷 %s 胜利！（试炼塔仅 5/10/15 层首通给奖，不送石币）", title), colorYellow)
				return
			}
			vGain := rw.vouchers
			var parts []string
			if vGain > 0 {
				totV := w.addVouchers(e, vGain)
				parts = append(parts, fmt.Sprintf("+%d 点券（共%d）", vGain, totV))
			}
			if pool := w.towerRewardPoolFor(e, fl); len(pool) > 0 {
				pick := pool[w.rnd.IntN(len(pool))]
				if pt, g := w.newTowerRewardPet(pick.EID, e.char.ID); pt != nil {
					if slot := w.addPet(e, pt); slot >= 0 {
						w.recordPokedex(e, pt)
						w.petsChanged(e)
						parts = append(parts, fmt.Sprintf("第%d层奖池抽中【%s】(%s品质)", fl, pick.Name, petGradeName(g)))
					} else {
						parts = append(parts, fmt.Sprintf("（宠物栏已满，未能领取 %s）", pick.Name))
					}
				}
			}
			w.saveProgress(e)
			if len(parts) > 0 {
				w.sysMsg(e, fmt.Sprintf("【试炼塔首通大奖】%s 胜利！获得 %s！", title, strings.Join(parts, "、")), colorYellow)
			} else {
				w.sysMsg(e, fmt.Sprintf("【试炼塔通关】%s 胜利！已解锁第 %d 层（每 5 层首通发放宠物+点券大奖）。", title, min(eraTowerCap(w.getEra(e)), fl+1)), colorYellow)
			}
			return
		}
		// 16~30 层旧逻辑
		vGain := towerFirstClearVoucher(rw.vouchers)
		if !firstClear {
			vGain = 0
		}
		totV := w.getVouchers(e)
		if vGain > 0 {
			totV = w.addVouchers(e, vGain)
		}
		msg := fmt.Sprintf("【试炼塔通关】%s 胜利！获得 +%d 点券（共%d）", title, vGain, totV)
		if firstClear && rw.petID > 0 {
			if pt := w.createAuthenticPet(rw.petID, e.char.ID, false); pt != nil {
				if slot := w.addPet(e, pt); slot >= 0 {
					w.petsChanged(e)
					msg += fmt.Sprintf("，首通获赠【%s】(纯官方随机)！", rw.petName)
				}
			}
		}
		w.saveProgress(e)
		w.sysMsg(e, msg, colorYellow)
	})
}

// ---------------- 3. 经典单机生涯里程碑 ----------------

type psMilestone struct {
	id       string
	label    string
	check    func(*World, *entity) bool
	vouchers int
	petID    int
	giveEq   bool
}

var psMilestones = []psMilestone{
	{"lv30", "初出茅庐(人物Lv30)", func(w *World, e *entity) bool { return e.char.Level >= 30 || e.char.Trans > 0 }, 30, 0, false},
	{"pet80", "猛兽驯师(宠Lv80/1转)", func(w *World, e *entity) bool {
		for _, pt := range e.pets.Pets {
			if pt != nil && (pt.Level >= 80 || pt.Trans > 0) {
				return true
			}
		}
		return false
	}, 50, 0, false},
	{"team5", "五开成军(5人队/塔5层)", func(w *World, e *entity) bool {
		if w.getTowerBest(e) >= 5 {
			return true
		}
		if e.party != nil {
			n := 0
			for _, m := range e.party.slots {
				if m != nil {
					n++
				}
			}
			return n >= 5
		}
		return false
	}, 60, 0, false}, // 宠物装备是 8.0 内容，「五开成军」不再送装备
	{"trans1", "转生之路(人物1转+)", func(w *World, e *entity) bool { return e.char.Trans >= 1 }, 100, 0, false},
	{"godpet", "神兽之主(暴龙/圣兽)", func(w *World, e *entity) bool {
		for _, pt := range e.pets.Pets {
			if pt == nil {
				continue
			}
			for _, k := range []string{"巴朵兰恩", "左迪洛斯", "帖拉所伊朵", "佩露夏", "凯恩", "菲奇亚", "美拉", "斑尼迪克", "艾迪希洛"} {
				if strings.Contains(pt.Name, k) {
					return true
				}
			}
		}
		return false
	}, 150, 0, false},
	{"peak", "石器巅峰(8.0且5转/塔20)", func(w *World, e *entity) bool {
		return w.getEra(e) >= Era80 && (e.char.Trans >= 5 || w.getTowerBest(e) >= 20)
	}, 300, 2474, false},
}

// milestoneMinEra 这个里程碑要到哪个纪元才有（「石器巅峰」要 8.0）；超过封顶的整行不出现。
func milestoneMinEra(id string) int {
	if id == "peak" {
		return Era80
	}
	return Era25
}

func (w *World) milestoneClaimed(e *entity, id string) bool {
	v, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_ms:%d:%s", e.char.ID, id))
	return err == nil && v == "1"
}

func (w *World) handleHubMilestone(p *entity, idx int) {
	if idx < 1 || idx > len(psMilestones) {
		return
	}
	m := psMilestones[idx-1]
	if w.milestoneClaimed(p, m.id) {
		w.sysMsg(p, fmt.Sprintf("【里程碑】「%s」已经领取过了！", m.label), colorYellow)
		return
	}
	if !m.check(w, p) {
		w.sysMsg(p, fmt.Sprintf("【里程碑】尚未达成「%s」条件，继续冒险吧！", m.label), colorRed)
		return
	}
	if m.petID > 0 && p.pets.free() < 0 {
		w.sysMsg(p, "【里程碑】该奖励含终极神兽，请先空出 1 个宠物栏位置再领取！", colorRed)
		return
	}
	if m.giveEq {
		hasSpace := false
		for i := data.EquipSlots; i < len(p.inv); i++ {
			if p.inv[i] == nil {
				hasSpace = true
				break
			}
		}
		if !hasSpace {
			w.sysMsg(p, "【里程碑】该奖励含宠物装备，请先空出至少 1 个背包格位再领取！", colorRed)
			return
		}
	}
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_ms:%d:%s", p.char.ID, m.id), "1")
	totV := w.addVouchers(p, m.vouchers)
	msg := fmt.Sprintf("【里程碑达成】领取「%s」奖励：+%d 点券（共%d）", m.label, m.vouchers, totV)
	if m.giveEq {
		if eqName := w.grantBestPetEquip(p, 1); eqName != "" {
			msg += fmt.Sprintf("、宠物装备【%s】", eqName)
		}
	}
	if m.petID > 0 {
		if pt := w.createAuthenticPet(m.petID, p.char.ID, false); pt != nil {
			w.addPet(p, pt)
			w.petsChanged(p)
			msg += fmt.Sprintf("、终极神兽【%s】(纯官方随机)", pt.Name)
		}
	}
	w.saveProgress(p)
	w.sysMsg(p, msg+"！", colorYellow)
}

// ---------------- 4. 宠物装备工坊 ----------------

func petEquipScore(d *data.ItemDef) int {
	avg := func(r [2]int) int { return (r[0] + r[1]) / 2 }
	return avg(d.Mods[data.ModAtk]) + avg(d.Mods[data.ModDef]) + avg(d.Mods[data.ModQuick]) + avg(d.Mods[data.ModHP])/4
}

// collectPetEquips 每个宠物装备栏位挑一件「分数 ≤ 120 里最高」的（同分取编号小的），按栏位排好，最多 6 件。
// 道具表是 map，遍历顺序每次不同，所以要先过滤再比，结果才稳定：选单列的和买到的一定是同一件。
func (w *World) collectPetEquips() []*data.ItemDef {
	if w.petEquipsCached {
		return w.petEquipsCache
	}
	bySlot := map[int]*data.ItemDef{}
	for _, d := range w.game.Items {
		if d == nil || d.Name == "" {
			continue
		}
		ps := data.PetEquipSlot(d.Type)
		if ps < 0 {
			continue
		}
		score := petEquipScore(d)
		if score <= 0 || score > 120 {
			continue
		}
		if cur := bySlot[ps]; cur == nil || score > petEquipScore(cur) || (score == petEquipScore(cur) && d.ID < cur.ID) {
			bySlot[ps] = d
		}
	}
	var out []*data.ItemDef
	for slot := 0; slot < data.PetItemSlots; slot++ {
		if d := bySlot[slot]; d != nil && len(out) < 6 {
			out = append(out, d)
		}
	}
	w.petEquipsCache = out
	w.petEquipsCached = true
	return out
}

func (w *World) grantBestPetEquip(e *entity, pick int) string {
	// 宠物装备系统属于官方 8.0 内容：未达 Era80（含当前 eraCap=Era40）一律不发放宠物装备
	if e == nil || w.getEra(e) < Era80 {
		return ""
	}
	list := w.collectPetEquips()
	if len(list) == 0 {
		return ""
	}
	d := list[pick%len(list)]
	if w.addItem(e.inv, w.newItem(d)) >= 0 {
		w.itemsChanged(e)
		return d.Name
	}
	return ""
}

// petEquipWorkshopLocked 8.0 前不开宠物装备工坊，回 true 表示已提示玩家。
func (w *World) petEquipWorkshopLocked(p *entity) bool {
	if w.getEra(p) >= Era80 {
		return false
	}
	w.sysMsg(p, "【版本门禁】宠物装备工坊"+eraGateText(Era80)+"！", colorRed)
	return true
}

// openHubPetEquip 宠物装备工坊（精炼装备铁匠里进来，8.0 才开放）：名称｜点券｜价钱，选一件先出确认窗。
func (w *World) openHubPetEquip(p, n *entity) {
	if w.petEquipWorkshopLocked(p) {
		return
	}
	list := w.collectPetEquips()
	if len(list) == 0 {
		w.sysMsg(p, "当前数据未包含宠物装备。", colorRed)
		return
	}
	rows := make([]psShopRow, 0, len(list))
	for _, d := range list {
		rows = append(rows, psShopRow{name: d.Name, itemID: d.ID, price: petEquipWorkshopCostV, cur: "券", act: psActDeal,
			info: psInfo(w.psVerLine(p, Era80), psSquash(d.Memo))})
	}
	w.psPlainSend(p, n, psSeqHubPetEq, "宠物装备工坊", "点券买宠物装备，另收石币手续费。\n点一件，再确认。", rows, nil)
}

// petEquipWorkshopCostV 宠物装备工坊每件的点券价（另收石币手续费，红线 4）。
const petEquipWorkshopCostV = 200

func (w *World) handleHubPetEquip(p *entity, idx int) {
	if w.petEquipWorkshopLocked(p) {
		return
	}
	list := w.collectPetEquips()
	if idx < 1 || idx > len(list) {
		return
	}
	d := list[idx-1]
	w.psOffer(p, func([]int) psDealPlan { return w.planHubPetEquip(p, d) })
}

func (w *World) planHubPetEquip(p *entity, d *data.ItemDef) psDealPlan {
	cost := psCost{Voucher: petEquipWorkshopCostV, Items: 1}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("购买宠物装备【%s】", d.Name)); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "peteq", Title: "【宠物装备工坊】" + d.Name, Ask: fmt.Sprintf("确定要买宠物装备「%s」吗？", d.Name), Pay: cost,
		Get: []string{fmt.Sprintf("宠物装备【%s】×1", d.Name)},
		Exec: func() {
			if w.addItem(p.inv, w.newItem(d)) < 0 {
				w.sysMsg(p, "道具栏已满！", colorRed)
				return
			}
			fee := w.psPay(p, cost)
			w.sysMsg(p, fmt.Sprintf("购得宠物装备【%s】（消耗 %d 点券 + %d 石币手续费，可在宠物窗口装备给爱宠，剩余 %d 点券）！", d.Name, cost.Voucher, fee, w.getVouchers(p)), colorYellow)
		}}}
}

// ---------------- 方向 4：/mapinfo 当前图遇敌与 1 级宠坐标百科 ----------------

func (w *World) handleMapInfoCmd(e *entity) {
	if w.game.Battle == nil {
		return
	}
	fo := w.game.Floors[e.floor]
	fname := fmt.Sprintf("楼层 %d", e.floor)
	if fo != nil && fo.Name != "" {
		fname = fo.Name
	}
	type mobInfo struct {
		name    string
		minLv   int
		maxLv   int
		capture bool
		hasLv1  bool
		lv1Pos  string
	}
	mobs := map[string]*mobInfo{}
	areaCnt := 0
	for i := range w.game.Battle.Areas {
		a := &w.game.Battle.Areas[i]
		if a.Floor != e.floor || a.ProbMax <= 0 {
			continue
		}
		areaCnt++
		cx, cy := (a.X1+a.X2)/2, (a.Y1+a.Y2)/2
		for _, gid := range a.Groups {
			g := w.game.Battle.Groups[gid]
			if g == nil {
				continue
			}
			for _, eid := range g.Enemies {
				en := w.game.Battle.Enemies[eid]
				if en == nil {
					continue
				}
				tmp := w.game.Battle.Temps[en.TempNo]
				if tmp == nil {
					continue
				}
				mi := mobs[tmp.Name]
				if mi == nil {
					mi = &mobInfo{name: tmp.Name, minLv: en.LvMin, maxLv: en.LvMax}
					mobs[tmp.Name] = mi
				}
				if en.LvMin < mi.minLv {
					mi.minLv = en.LvMin
				}
				if en.LvMax > mi.maxLv {
					mi.maxLv = en.LvMax
				}
				if en.PetFlag != 0 {
					mi.capture = true
					if en.LvMin <= 1 {
						mi.hasLv1 = true
						if mi.lv1Pos == "" {
							mi.lv1Pos = fmt.Sprintf("(%d,%d)", cx, cy)
						}
					}
				}
			}
		}
	}
	if areaCnt == 0 || len(mobs) == 0 {
		w.sysMsg(e, fmt.Sprintf("【地图百科】%s（楼层 %d）为安全区，无野外遇敌。", fname, e.floor), colorYellow)
		return
	}
	list := make([]*mobInfo, 0, len(mobs))
	for _, mi := range mobs {
		list = append(list, mi)
	}
	slices.SortFunc(list, func(a, b *mobInfo) int {
		if a.hasLv1 != b.hasLv1 {
			if a.hasLv1 {
				return -1
			}
			return 1
		}
		if a.maxLv != b.maxLv {
			return a.maxLv - b.maxLv
		}
		return strings.Compare(a.name, b.name)
	})
	var lv1List []string
	var normList []string
	for _, mi := range list {
		if mi.hasLv1 {
			lv1List = append(lv1List, fmt.Sprintf("%s@%s", mi.name, mi.lv1Pos))
		}
		tag := ""
		if mi.capture {
			tag = "(可抓)"
		}
		normList = append(normList, fmt.Sprintf("%s[Lv%d-%d]%s", mi.name, mi.minLv, mi.maxLv, tag))
	}
	if len(lv1List) > 8 {
		lv1List = append(lv1List[:8], fmt.Sprintf("等%d种", len(lv1List)))
	}
	if len(normList) > 10 {
		normList = append(normList[:10], fmt.Sprintf("等%d种", len(normList)))
	}
	w.sysMsg(e, fmt.Sprintf("【地图百科】%s（楼层%d，%d个遇敌区）怪物：%s", fname, e.floor, areaCnt, strings.Join(normList, "、")), colorYellow)
	if len(lv1List) > 0 {
		w.sysMsg(e, fmt.Sprintf("【1级宠出没】%s", strings.Join(lv1List, "、")), colorYellow)
	} else {
		w.sysMsg(e, "【1级宠出没】本楼层未发现野生 1 级宠出没点。", colorWhite)
	}
}

// ---------------- 方向 4：GM 规则持久化（data/rules_override.json） ----------------

type SavedRules struct {
	ExpRate        float64 `json:"expRate"`
	DropRate       float64 `json:"dropRate"`
	EncounterRate  float64 `json:"encounterRate"`
	WalkSpeed      float64 `json:"walkSpeed"`
	BattleSpeed    float64 `json:"battleSpeed"`
	ShareExp       bool    `json:"shareExp"`
	EnemyGuardRate float64 `json:"enemyGuardRate"`
	PetDeathLoss   float64 `json:"petDeathLoss"`
}

// RulesOverridePath 是 /saverules 存的覆盖档；cmd/saserver 开机时改成 config.yaml 所在目录下的 data/rules_override.json。
var RulesOverridePath = "data/rules_override.json"

// LoadSavedRules 若存在已持久化的 GM 规则文件，将其叠加到启动规则上。
func LoadSavedRules(r *Rules) bool {
	b, err := os.ReadFile(RulesOverridePath)
	if err != nil {
		return false
	}
	var s SavedRules
	if err := json.Unmarshal(b, &s); err != nil {
		return false
	}
	if s.ExpRate >= 0 {
		r.ExpRate = s.ExpRate
	}
	if s.DropRate >= 0 {
		r.DropRate = s.DropRate
	}
	if s.EncounterRate >= 0 {
		r.EncounterRate = s.EncounterRate
	}
	if s.WalkSpeed > 0 {
		r.WalkSpeed = s.WalkSpeed
	}
	if s.BattleSpeed > 0 {
		r.BattleSpeed = s.BattleSpeed
	}
	r.ShareExp = s.ShareExp
	if s.EnemyGuardRate >= 0 {
		r.EnemyGuardRate = s.EnemyGuardRate
	}
	if s.PetDeathLoss >= 0 {
		r.PetDeathLoss = s.PetDeathLoss
	}
	return true
}

func (w *World) saveRulesToDisk() error {
	s := SavedRules{
		ExpRate:        w.Rules.ExpRate,
		DropRate:       w.Rules.DropRate,
		EncounterRate:  w.Rules.EncounterRate,
		WalkSpeed:      w.Rules.WalkSpeed,
		BattleSpeed:    w.Rules.BattleSpeed,
		ShareExp:       w.Rules.ShareExp,
		EnemyGuardRate: w.Rules.EnemyGuardRate,
		PetDeathLoss:   w.Rules.PetDeathLoss,
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(RulesOverridePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(RulesOverridePath, b, 0o644)
}
