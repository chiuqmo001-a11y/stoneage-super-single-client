package world

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"
)

// 单机 1.82–4.0 九大庄园系统（psmanor.go）：
//   - 9 座经典庄园（尼斯 4 座 + 伊甸 5 座），每座各自拥有独一无二的专属光环（拿住就有、丢了就没、不用花钱升级）；
//   - 同时占领全部 9 座庄园触发「九大庄园大满贯」：9 条专属光环全部翻倍（丢掉任意 1 座立刻取消翻倍）；
//   - 每周一 00:00 按当前占领庄园数自动记账进待领金库：每座 200 点券 + 200 宠物精华（占满 9 座 = 1800 点券 + 1800 宠物精华），不发石币、不设过期；
//   - 统一赛制：踢馆与防守均为 3 场渐进式 5v5（先锋 → 精锐 → 族长王牌），共享 2 次机会；第 1 场先锋赛可选亲自带队或派 5 名最强模拟族人代打并实时观战；
//   - 严格对称的自然周（周一 00:00 切周）保护期与每周上限：
//       * 玩家每周最多自由踢馆 3 座不同庄园；敌对模拟家族每周最多向玩家已过保护期的庄园随机发 3 封战书（同一座庄园每周最多 1 次攻/防）；
//       * 踢馆赢了 / 守馆赢了：控制当周剩余 + 下整周（SafeUntilWeek = curWeek + 2，直到下下周一才可能再受挑战）；
//       * 踢馆输了（用完 2 次机会）：本周锁定至下周一（AttackLockUntilWeek = curWeek + 1）；
//       * 守馆输了（用完 2 次机会）或当周截止未应战：庄园易主给挑战的模拟家族，对方同样控制当周剩余 + 下整周（SafeUntilWeek = curWeek + 2）；
//       * 离线绝对安全：整周未登录绝不生成新战书，绝不无故丢城。

const (
	psSeqManorDefend = 9285 // 本周防守战书清单
	psSeqManorNisi   = 9286 // 尼斯四大庄园清单
	psSeqManorEden   = 9294 // 伊甸五大庄园清单
	psSeqManorPrep   = 9295 // 庄园战前备战页

	manorCount           = 9
	manorNisiCount       = 4
	manorStateVersion    = 2
	manorWeeklyAttackCap = 3
	manorWeeklySiegeCap  = 3
	manorRoundsPerMatch  = 3
	manorChancesPerMatch = 2
	manorWeeklyVouchers  = 200
	manorWeeklyEssence   = 200
)

type manorDef struct {
	ID         int
	Name       string
	ShortName  string
	Region     string // "nisi" | "eden"
	Floor      int
	AuraDesc   string // 单座光环简述
	DoubleDesc string // 全占 9 座翻倍简述
	StyleName  string // 守军流派名称
	StyleBrief string // 守军特色说明（备战情报用）
	Strengths  [3]float64
}

var classicManors = [manorCount]manorDef{
	{
		ID: 0, Name: "萨姆吉尔庄园", ShortName: "萨村", Region: "nisi", Floor: 1040,
		AuraDesc: "攻击 +6%", DoubleDesc: "攻击 +12%",
		StyleName: "火系合击阵", StyleBrief: "先锋红虎/红暴/火年 → 精锐红暴/机暴/鲁比 → 王牌双机暴/火年兽重击合击",
		Strengths: [3]float64{0.90, 0.95, 1.00},
	},
	{
		ID: 1, Name: "玛丽娜丝庄园", ShortName: "渔村", Region: "nisi", Floor: 2030,
		AuraDesc: "拍卖行 -10%", DoubleDesc: "拍卖行 -20%",
		StyleName: "毒雾控场阵", StyleBrief: "先锋蓝暴/水年/辛普洛斯 → 精锐水年/机暴控场 → 王牌白虎/机暴/水年毒雾拉扯",
		Strengths: [3]float64{0.91, 0.96, 1.00},
	},
	{
		ID: 2, Name: "加加庄园", ShortName: "加加", Region: "nisi", Floor: 3030,
		AuraDesc: "生命 +6%", DoubleDesc: "生命 +12%",
		StyleName: "铁桶消耗阵", StyleBrief: "先锋嘎吱拉/地年/机暴 → 精锐双机暴/地年守御 → 王牌地年兽/玄武/机暴铁壁双奶",
		Strengths: [3]float64{0.92, 0.96, 1.00},
	},
	{
		ID: 3, Name: "卡鲁它那庄园", ShortName: "卡村", Region: "nisi", Floor: 4030,
		AuraDesc: "打怪经验 +15%", DoubleDesc: "打怪经验 +30%",
		StyleName: "敏攻突击阵", StyleBrief: "先锋金飞/风年/斑尼迪克 → 精锐风年/斑尼迪克突击 → 王牌朵拉比斯/风年兽高敏集火",
		Strengths: [3]float64{0.93, 0.97, 1.00},
	},
	{
		ID: 4, Name: "塔耳塔庄园", ShortName: "塔耳塔", Region: "eden", Floor: 6030,
		AuraDesc: "防御 +6%", DoubleDesc: "防御 +12%",
		StyleName: "大地石化阵", StyleBrief: "先锋嘎吱拉/地年/机暴 → 精锐双机暴/地精灵 → 王牌地年兽/玄武/机暴大地堡垒",
		Strengths: [3]float64{0.94, 0.97, 1.00},
	},
	{
		ID: 5, Name: "尼克斯庄园", ShortName: "尼克斯", Region: "eden", Floor: 7030,
		AuraDesc: "抓宠率 +10%", DoubleDesc: "抓宠率 +20%",
		StyleName: "碧水护卫阵", StyleBrief: "先锋蓝暴/辛普洛斯/水年 → 精锐水年/水精灵 → 王牌白虎/机暴/水年极光守御",
		Strengths: [3]float64{0.95, 0.98, 1.00},
	},
	{
		ID: 6, Name: "弗烈顿庄园", ShortName: "弗烈顿", Region: "eden", Floor: 8030,
		AuraDesc: "会心 +5", DoubleDesc: "会心 +10",
		StyleName: "炎火战斧阵", StyleBrief: "先锋红暴/鲁比/火年 → 精锐鲁比/火年重击斧 → 王牌朱雀/机暴/火年兽爆裂阵",
		Strengths: [3]float64{0.96, 0.98, 1.00},
	},
	{
		ID: 7, Name: "亚伊欧庄园", ShortName: "亚伊欧", Region: "eden", Floor: 9030,
		AuraDesc: "敏捷 +6%/回避 +4", DoubleDesc: "敏捷 +12%/回避 +8",
		StyleName: "疾风狂袭阵", StyleBrief: "先锋金飞/斑尼迪克/风年 → 精锐斑尼迪克/风精灵 → 王牌青龙/机豹/风年兽极速狂袭",
		Strengths: [3]float64{0.97, 0.99, 1.00},
	},
	{
		ID: 8, Name: "伊甸园庄园", ShortName: "伊甸园", Region: "eden", Floor: 5030,
		AuraDesc: "战斗点券 +25%", DoubleDesc: "战斗点券 +50%",
		StyleName: "四圣兽冠军阵", StyleBrief: "先锋四系年兽卫队 → 精锐机暴/机豹/鲁比核心 → 王牌四圣兽/机暴/机豹冠军全智能阵",
		Strengths: [3]float64{0.98, 0.99, 1.00},
	},
}

// 12 支预设模拟敌对家族（用于初始占领、下战书踢馆、夺城易主与活世界轮换）。
var manorRivalClans = []string{
	"赤焰狂龙盟",
	"碧海沧澜阁",
	"翠林铁壁团",
	"金风疾影社",
	"黑岩守护会",
	"深渊潮汐营",
	"烈阳战斧门",
	"苍穹追风殿",
	"圣兽荣耀堂",
	"尼斯远征军",
	"暴龙驯兽团",
	"伊甸先锋营",
}

type psManorSlot struct {
	Owned               bool   `json:"owned,omitempty"`
	OwnerClan           string `json:"ownerClan,omitempty"`
	SafeUntilWeek       int    `json:"safeWeek,omitempty"` // curWeek < SafeUntilWeek 表示当周+下整周保护期（敌我对称）
	AttackLockUntilWeek int    `json:"lockWeek,omitempty"` // curWeek < AttackLockUntilWeek 表示踢馆失败本周锁定
	SiegeWeek           int    `json:"siegeWeek,omitempty"`
	SiegeClan           string `json:"siegeClan,omitempty"`
	ProgKind            string `json:"progKind,omitempty"`  // "" | "attack" | "defend"
	ProgWeek            int    `json:"progWeek,omitempty"`  // 进度所属自然周（跨周清零）
	ProgRound           int    `json:"progRound,omitempty"` // 本轮已赢场次 0..2
	ProgFails           int    `json:"progFails,omitempty"` // 本轮已输次数 0..1（满 2 次判负）
	ProgClan            string `json:"progClan,omitempty"`  // 本轮锁定的对手家族名
}

func (s *psManorSlot) clearProgress() {
	s.ProgKind = ""
	s.ProgWeek = 0
	s.ProgRound = 0
	s.ProgFails = 0
	s.ProgClan = ""
}

// setOwner 统一更新庄园归属与保护期，同时清零战书、锁定与当轮进度。
func (s *psManorSlot) setOwner(owned bool, rival string, safeUntilWeek int) {
	s.clearProgress()
	s.Owned = owned
	s.OwnerClan = rival
	s.SafeUntilWeek = safeUntilWeek
	s.AttackLockUntilWeek = 0
	s.SiegeWeek = 0
	s.SiegeClan = ""
}

type psManorState struct {
	Version          int                     `json:"ver,omitempty"`
	Manors           [manorCount]psManorSlot `json:"manors"`
	LastActiveWeek   int                     `json:"lastActiveWeek,omitempty"`
	LastTaxWeek      int                     `json:"lastTaxWeek,omitempty"`
	PendingVouchers  int                     `json:"pendingV,omitempty"`
	PendingEssence   int                     `json:"pendingE,omitempty"`
	AttacksWeek      int                     `json:"attacksWeek,omitempty"`
	Attacked         [manorCount]bool        `json:"attacked,omitempty"`
	SiegesRolledWeek int                     `json:"siegesRolledWeek,omitempty"`
	SiegesCount      int                     `json:"siegesCount,omitempty"`
	DefenseWins      int                     `json:"defWins,omitempty"`

	// 旧版 4 庄园存档兼容字段（仅用于反序列化一次性无损迁移，新版写回时自动清空 OwnedEra）
	OwnedEra [4]int `json:"owned,omitempty"`
	Rep      int    `json:"rep,omitempty"`
}

func (st psManorState) ownedCount() int {
	n := 0
	for i := 0; i < manorCount; i++ {
		if st.Manors[i].Owned {
			n++
		}
	}
	return n
}

func (st psManorState) attacksUsed(curWeek int) int {
	if st.AttacksWeek != curWeek {
		return 0
	}
	n := 0
	for i := 0; i < manorCount; i++ {
		if st.Attacked[i] {
			n++
		}
	}
	return n
}

func (st psManorState) activeSiegeIDs(curWeek int) []int {
	var out []int
	for i := 0; i < manorCount; i++ {
		if st.Manors[i].Owned && st.Manors[i].SiegeWeek == curWeek {
			out = append(out, i)
		}
	}
	return out
}

// manorWeekID 把任意时间换算成「自然周编号」（本地时区周一 00:00:00 切周，DST 安全）。
func manorWeekID(t time.Time) int {
	loc := t.Location()
	anchor := time.Date(2024, 1, 1, 0, 0, 0, 0, loc) // 2024-01-01 为周一
	dayStart := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	wd := (int(dayStart.Weekday()) + 6) % 7 // Mon=0 .. Sun=6
	monday := dayStart.AddDate(0, 0, -wd)
	days := int(math.Round(monday.Sub(anchor).Hours() / 24.0))
	return days/7 + 1
}

func manorDefaultClan(id int) string {
	return manorRivalClans[id%len(manorRivalClans)]
}

func pickRivalClanExcluding(exclude map[string]bool) string {
	var cands []string
	for _, name := range manorRivalClans {
		if !exclude[name] {
			cands = append(cands, name)
		}
	}
	if len(cands) == 0 {
		return manorRivalClans[rand.IntN(len(manorRivalClans))]
	}
	return cands[rand.IntN(len(cands))]
}

// normalizeManorState 确保旧版 4 庄园存档无损迁移到新版 9 庄园结构，并补齐所有未占庄园的模拟家族名。
func normalizeManorState(st *psManorState, curWeek int) bool {
	changed := false
	if st.Version < manorStateVersion {
		st.Version = manorStateVersion
		for i := 0; i < 4; i++ {
			if st.OwnedEra[i] > 0 && !st.Manors[i].Owned {
				st.Manors[i].Owned = true
				st.Manors[i].OwnerClan = ""
				if st.Manors[i].SafeUntilWeek < curWeek+2 {
					st.Manors[i].SafeUntilWeek = curWeek + 2
				}
			}
		}
		st.OwnedEra = [4]int{}
		if st.LastActiveWeek == 0 {
			st.LastActiveWeek = curWeek
		}
		if st.LastTaxWeek == 0 {
			st.LastTaxWeek = curWeek
		}
		changed = true
	}
	for i := 0; i < manorCount; i++ {
		if !st.Manors[i].Owned && st.Manors[i].OwnerClan == "" {
			st.Manors[i].OwnerClan = manorDefaultClan(i)
			changed = true
		}
		if st.Manors[i].Owned {
			st.Manors[i].OwnerClan = ""
		}
	}
	return changed
}

func (w *World) loadManorState(e *entity) psManorState {
	var st psManorState
	if e == nil {
		return st
	}
	owner := e
	if e.isClone {
		owner = w.players[e.cloneOwner]
		if owner == nil {
			return st
		}
	}
	if owner.manorLoaded {
		return owner.manorCache
	}
	if val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_manor:%d", owner.char.ID)); err == nil && val != "" {
		_ = json.Unmarshal([]byte(val), &st)
	}
	curWeek := manorWeekID(w.now())
	migrated := normalizeManorState(&st, curWeek)
	owner.manorCache = st
	owner.manorLoaded = true
	if migrated && !owner.isClone {
		w.saveManorState(owner, st)
	}
	return st
}

func (w *World) saveManorState(e *entity, st psManorState) {
	if e == nil || e.isClone {
		return
	}
	st.Version = manorStateVersion
	st.OwnedEra = [4]int{}
	e.manorCache = st
	e.manorLoaded = true
	b, _ := json.Marshal(st)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_manor:%d", e.char.ID), string(b))
}

func (w *World) manorAnyOwnedCount(e *entity) int {
	return w.loadManorState(e).ownedCount()
}

// manorIDByMapManorID 把地图踢馆登记人的 manorid（1..9）换算成 classicManors 下标（0..8）。
// 地图上 1..4 对应尼斯四庄园（0..3），5 是伊甸园（5030→8），6..9 对应塔耳塔/尼克斯/弗烈顿/亚伊欧（6030..9030→4..7）。
func manorIDByMapManorID(manorid int) int {
	switch manorid {
	case 1, 2, 3, 4:
		return manorid - 1
	case 5:
		return 8
	case 6:
		return 4
	case 7:
		return 5
	case 8:
		return 6
	case 9:
		return 7
	}
	return -1
}

// manorOwnsMapIndex 检查单机九大庄园下玩家是否已占领原版 MANOR=idx（0..8，对应 manorid 1..9）所示的庄园。
func (w *World) manorOwnsMapIndex(p *entity, idx int) bool {
	if !w.PrivateServer || p == nil {
		return false
	}
	mid := manorIDByMapManorID(idx + 1)
	if mid < 0 {
		return false
	}
	return w.loadManorState(p).Manors[mid].Owned
}

// manorOwnsHomeFloor 检查单机九大庄园下玩家是否已占领族长家楼层 floor（如 1041、2031…9031）对应的庄园。
func (w *World) manorOwnsHomeFloor(p *entity, floor int) bool {
	if !w.PrivateServer || p == nil {
		return false
	}
	st := w.loadManorState(p)
	for i, m := range classicManors {
		if m.Floor+1 == floor && st.Manors[i].Owned {
			return true
		}
	}
	return false
}

// syncManorWeek 按当前自然周推进庄园周期（幂等、离线绝对安全）：
//  1. 跨周时，结算上周已下达但未应战的防守战书（庄园易主给挑战家族，对方控制当周+下整周）；
//  2. 跨周时，清空上周未打完的 3 场进度与本周踢馆计数；
//  3. 周一 00:00 按当前已占庄园数自动记账周税（每座 200 点券 + 200 宠物精华，不发石币）；
//  4. 玩家在线活跃于本周时，为已过保护期的已占庄园随机发放至多 3 封本周防守战书（每周每座最多 1 封，整周未登录绝不发战书）。
func (w *World) syncManorWeek(e *entity, notify bool) psManorState {
	if !w.PrivateServer || e == nil || e.isClone {
		return psManorState{}
	}
	curWeek := manorWeekID(w.now())
	st := w.loadManorState(e)
	changed := normalizeManorState(&st, curWeek)

	if st.LastActiveWeek == 0 {
		st.LastActiveWeek = curWeek
		st.LastTaxWeek = curWeek
		changed = true
	}

	var lostNames []string
	taxAddedV, taxAddedE, taxOwned := 0, 0, 0

	if curWeek > st.LastActiveWeek {
		// 1. 结算过往活跃周已发出但未应战/未守住的战书
		for i := 0; i < manorCount; i++ {
			m := &st.Manors[i]
			if m.Owned && m.SiegeWeek > 0 && m.SiegeWeek < curWeek {
				rival := m.SiegeClan
				if rival == "" {
					rival = manorDefaultClan(i)
				}
				// 对手在战书周剩余时间 + 完整下周控制该庄园，玩家需等到 SiegeWeek+2 周一才可再踢馆
				m.setOwner(false, rival, m.SiegeWeek+2)
				lostNames = append(lostNames, fmt.Sprintf("%s（被【%s】接管）", classicManors[i].Name, rival))
				changed = true
			}
		}

		// 2. 清空过期进度
		for i := 0; i < manorCount; i++ {
			m := &st.Manors[i]
			if m.ProgWeek > 0 && m.ProgWeek < curWeek {
				m.clearProgress()
				changed = true
			}
		}

		// 3. 周一税收记账（每座 200 点券 + 200 精华；跨多周离线只结算本周一次，不白嫖也不丢失）
		if curWeek > st.LastTaxWeek {
			owned := st.ownedCount()
			if owned > 0 {
				taxOwned = owned
				taxAddedV = owned * manorWeeklyVouchers
				taxAddedE = owned * manorWeeklyEssence
				st.PendingVouchers += taxAddedV
				st.PendingEssence += taxAddedE
			}
			st.LastTaxWeek = curWeek
			changed = true
		}

		// 4. 重置本周踢馆计数
		st.AttacksWeek = curWeek
		st.Attacked = [manorCount]bool{}
		st.SiegesCount = 0

		// 5. 活世界轮换：未占领且已过保护期的庄园小概率更换模拟家族名，体现群雄并起
		used := map[string]bool{}
		for i := 0; i < manorCount; i++ {
			if !st.Manors[i].Owned && st.Manors[i].OwnerClan != "" {
				used[st.Manors[i].OwnerClan] = true
			}
		}
		for i := 0; i < manorCount; i++ {
			m := &st.Manors[i]
			if !m.Owned && curWeek >= m.SafeUntilWeek && rand.IntN(4) == 0 {
				nextClan := pickRivalClanExcluding(used)
				used[nextClan] = true
				m.OwnerClan = nextClan
			}
		}

		st.LastActiveWeek = curWeek
		changed = true
	}

	// 确保本周踢馆计数对应 curWeek
	if st.AttacksWeek != curWeek {
		st.AttacksWeek = curWeek
		st.Attacked = [manorCount]bool{}
		changed = true
	}

	// 6. 仅在玩家本周活跃时，为已过保护期的庄园随机生成至多 3 封本周防守战书（每周每座最多 1 次）
	var newSiegeNames []string
	if st.SiegesRolledWeek < curWeek {
		st.SiegesRolledWeek = curWeek
		st.SiegesCount = 0
		var eligible []int
		for i := 0; i < manorCount; i++ {
			m := &st.Manors[i]
			if m.Owned && curWeek >= m.SafeUntilWeek && m.SiegeWeek < curWeek {
				eligible = append(eligible, i)
			}
		}
		if len(eligible) > 0 {
			rand.Shuffle(len(eligible), func(i, j int) { eligible[i], eligible[j] = eligible[j], eligible[i] })
			pickN := min(manorWeeklySiegeCap, len(eligible))
			usedClans := map[string]bool{}
			for k := 0; k < pickN; k++ {
				id := eligible[k]
				rival := pickRivalClanExcluding(usedClans)
				usedClans[rival] = true
				st.Manors[id].SiegeWeek = curWeek
				st.Manors[id].SiegeClan = rival
				st.SiegesCount++
				newSiegeNames = append(newSiegeNames, fmt.Sprintf("%s（【%s】）", classicManors[id].Name, rival))
			}
		}
		changed = true
	}

	if changed {
		w.saveManorState(e, st)
	}
	if notify {
		if len(lostNames) > 0 {
			w.sysMsg(e, fmt.Sprintf("【庄园易主】上周未及时应战，以下庄园已易主：%s（对手控制至下整周结束，下下周一可重新踢馆）。", strings.Join(lostNames, "、")), colorRed)
		}
		if taxAddedV > 0 || taxAddedE > 0 {
			w.sysMsg(e, fmt.Sprintf("【周一庄园税收】%d 座庄园周税已入账：+%d 点券、+%d 宠物精华（待领累计 %d 券 / %d 精华，前往 24H 大厅家族庄园总管随时领取）。",
				taxOwned, taxAddedV, taxAddedE, st.PendingVouchers, st.PendingEssence), colorYellow)
		}
		if len(newSiegeNames) > 0 {
			w.sysMsg(e, fmt.Sprintf("【本周庄园战书】敌对模拟家族向以下庄园发来战书：%s！请于本周日 24:00 前前往家族庄园总管迎战守关。", strings.Join(newSiegeNames, "、")), colorYellow)
		}
		if len(lostNames) > 0 {
			w.sendOverviewSync(e)
		}
	}
	return st
}

// ---------------- 九大庄园专属光环（全占 9 座翻倍） ----------------

type manorBonuses struct {
	AtkPct     int
	DefPct     int
	QuickPct   int
	HPPct      int
	Crit       int
	Avoid      int
	ExpPct     int
	VoucherPct int
	MarketDisc int // 拍卖行额外折扣百分比（如 10 = 9 折，20 = 8 折）
	CapturePct int
}

func (w *World) getManorBonuses(e *entity) manorBonuses {
	var b manorBonuses
	if !w.PrivateServer || e == nil {
		return b
	}
	st := w.loadManorState(e)
	mult := 1
	if st.ownedCount() == manorCount {
		mult = 2
	}
	if st.Manors[0].Owned { // 萨姆吉尔庄园
		b.AtkPct += 6 * mult
	}
	if st.Manors[1].Owned { // 玛丽娜丝庄园
		b.MarketDisc += 10 * mult
	}
	if st.Manors[2].Owned { // 加加庄园
		b.HPPct += 6 * mult
	}
	if st.Manors[3].Owned { // 卡鲁它那庄园
		b.ExpPct += 15 * mult
	}
	if st.Manors[4].Owned { // 塔耳塔庄园
		b.DefPct += 6 * mult
	}
	if st.Manors[5].Owned { // 尼克斯庄园
		b.CapturePct += 10 * mult
	}
	if st.Manors[6].Owned { // 弗烈顿庄园
		b.Crit += 5 * mult
	}
	if st.Manors[7].Owned { // 亚伊欧庄园
		b.QuickPct += 6 * mult
		b.Avoid += 4 * mult
	}
	if st.Manors[8].Owned { // 伊甸园庄园
		b.VoucherPct += 25 * mult
	}
	return b
}

// ---------------- 周一税收一键领取 ----------------

func (w *World) claimManorTax(p *entity) {
	st := w.syncManorWeek(p, false)
	if st.PendingVouchers <= 0 && st.PendingEssence <= 0 {
		owned := st.ownedCount()
		if owned == 0 {
			w.sysMsg(p, "【周一庄园税收】你尚未占领庄园且暂无待领税收。每占 1 座庄园，每周一自动发放 200 点券 + 200 宠物精华。", colorYellow)
		} else {
			w.sysMsg(p, fmt.Sprintf("【周一庄园税收】暂无待领税收。当前占领 %d/9 座庄园，下周一 00:00 将自动入账 %d 点券 + %d 宠物精华。",
				owned, owned*manorWeeklyVouchers, owned*manorWeeklyEssence), colorYellow)
		}
		return
	}
	vGain := st.PendingVouchers
	eGain := st.PendingEssence
	st.PendingVouchers = 0
	st.PendingEssence = 0
	w.saveManorState(p, st)

	totV := w.addVouchers(p, vGain)
	eco := w.loadPetEco(p)
	eco.GeneEssence += eGain
	w.savePetEco(p, eco)
	w.sendOverviewSync(p)

	w.sysMsg(p, fmt.Sprintf("【周一庄园税收】已领取 +%d 点券（共 %d）、+%d 宠物精华（共 %d）！",
		vGain, totV, eGain, eco.GeneEssence), colorYellow)
}

// printManorAuraSummary 在聊天栏打印九大庄园占领状况、专属光环与大满贯翻倍状态。
func (w *World) printManorAuraSummary(p *entity) {
	st := w.syncManorWeek(p, false)
	owned := st.ownedCount()
	grandSlam := owned == manorCount
	var parts []string
	for _, m := range classicManors {
		slot := st.Manors[m.ID]
		if slot.Owned {
			eff := m.AuraDesc
			if grandSlam {
				eff = m.DoubleDesc
			}
			parts = append(parts, fmt.Sprintf("%s[已占:%s]", m.ShortName, eff))
		} else {
			parts = append(parts, fmt.Sprintf("%s[未占·%s]", m.ShortName, slot.OwnerClan))
		}
	}
	b := w.getManorBonuses(p)
	tb := w.manorTitleBonus(p, b)
	tag := fmt.Sprintf("已占 %d/9", owned)
	if grandSlam {
		tag = "🏆九大庄园全占(全光环×2)"
	}
	w.sysMsg(p, fmt.Sprintf("【庄园光环总览｜%s】%s｜实际生效(含PK称号，战斗项各封顶+%d)：攻+%d%% 防+%d%% 敏+%d%% 血+%d%% 会心+%d 回避+%d｜经验+%d%% 抓宠+%d%% 点券+%d%% 拍卖行-%d%%",
		tag, strings.Join(parts, "；"), ManorTitleCap, tb.atk, tb.def, tb.quick, tb.hp, tb.crit, tb.avoid, b.ExpPct, b.CapturePct, b.VoucherPct, min(35, b.MarketDisc)), colorYellow)
}

// maybeTriggerManorSiege 世界定时轮询时给在线玩家同步自然周切换（跨周一自动发税与生成至多 3 封战书；离线绝不触发）。
func (w *World) maybeTriggerManorSiege() {
	for _, p := range w.players {
		if p == nil || p.isClone || p.fight != nil || p.watch != nil {
			continue
		}
		w.syncManorWeek(p, true)
	}
}
