package world

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 悬赏官（2026-11-27 用户定稿，取代原来宠物经济中心里每天 3 单的「驯兽师悬赏榜」）。
//
// NPC「悬赏官」站在渔村（玛丽娜丝，2000）卖羽毛的巫女右下方、石墙西侧的沙地上（68,64），面向村子（储存点）一侧，任何纪元都在；每天一单、每周一单，各有「交宠」与「讨伐」两种：
//   - 每日：按自然日（服务器本地日期）换，一天交宠、一天讨伐轮流；每周：按自然周（周一起算）换，一周交宠、一周讨伐轮流。
//   - 内容由日期（周数）加纪元算出来（确定性：同一天 / 同一周内固定，重启不变；没有全局随机数、不存内存），已完成的记录存 KV。
//   - 交宠：指定一种「当前纪元已开放、野外抓得到 1 级」的宠物；每日交 Lv120 以上、上等以上（上等、极品或超极品）；每周交 1 转 Lv140、极品档；
//     必须是 1 级捕获（GetLevel == 1）练上来的（经验之壶升的也算）；出战、骑乘中的不在候选；先预览再确认，交出后宠物消失。
//   - 讨伐：在悬赏官这里接受后直接开战（带现有队伍，含陪打队友），敌人是讨伐自己的 5 只阵容（bountyLineups：一个系、头目站中间两边对称、带真实技能；等级与整队强度沿用试炼之塔 10 层 / 各纪元晋级终章，8.0 通关借 8.0 的），
//     不套晋级战的封顶，血 ×k、攻 ×(1+0.4(k-1))、防 ×(1+0.2(k-1))，头目不逃跑；每日是「丙档」、每周是和黑暗精灵王同级的「戊档」，k 值见 bountyFightK；
//     打赢才算（记在开战那一期，过期了也能领），打输可以再挑战、不扣东西。
//   - 奖励：点券 / 精华 / 声望三选一，不给石币；每日 500、每周 3000（交宠、讨伐一样；点券压缩 10 倍的公式不套用）。
//   - 每 10 分钟在公共频道对每位在线真人喊一次：还没完成的那几单是什么、奖励多少、去哪找；两单都完成就不喊。
//
// 档位的判定见 petgrade.go（和外挂算档卡同一套口径）。

const (
	psSeqBountyMain    = 9340 // 悬赏官主表：今日、本周各一行
	psSeqBountyReward  = 9341 // 今日悬赏：三选一领奖
	psSeqBountyRewardW = 9342 // 本周悬赏：三选一领奖

	bountyKindPet   = 1 // 交宠
	bountyKindFight = 2 // 讨伐

	// 奖励（用户定的最终值；点券、精华、声望都是这个数，不给石币）
	bountyDailyReward = 500
	// 每周原来是 1500；用户 2026-12-01 定交宠、讨伐都给 3000，讨伐同时加难（见 bountyFightK）
	bountyWeeklyReward = 3000

	// 交宠条件
	bountyDailyMinLv   = 120 // 每日：Lv120 以上、上等以上（转生次数不限）
	bountyWeeklyMinLv  = 140 // 每周：1 转 Lv140、极品档
	bountyWeeklyTrans  = 1
	bountyPetGetLevel  = 1 // 必须是 1 级捕获的
	bountyOfficerWhere = "渔村羽毛店旁的石墙边"

	// 悬赏官的位置（2026-11-27 用户定，同日改过一次）：渔村户外（2000）卖羽毛的巫女（67,62）附近、石墙与陶罐旁。
	// 第一版站在石墙围起来的小空地里（72,64），玩家走不进去、站墙外又超出对话距离，点了没反应；现在站到墙西侧玩家走得到的沙地（68,64），
	// 朝向 3（0,-1，画面右上）面向村子里的储存点（67,58）一侧，他面前的 (68,63) 是玩家走得到的格子。对话距离 3 格（world.go Talk）。
	// 形象 16016：留大胡子、挺着大肚子、站着不拿东西的胖男人（原来的 16054 拿菜刀，用户不要）。备选 16039（梳髻的光膀子胖子）、16019（圆脸胖子）；
	// 160xx 是按地图图号显示的静态图（client field.ts frameOf：编号 < 100000 不是动画），画面朝向固定，上面的朝向 3 只影响服务端的面对面判定。
	bountyOfficerFloor = 2000
	bountyOfficerX     = 68
	bountyOfficerY     = 64
	bountyOfficerDir   = 3
	bountyOfficerSpr   = 16016
)

// bountyShoutEvery 公共频道喊话的间隔（测试时可以临时改短，正式是 10 分钟）。
var bountyShoutEvery = 10 * time.Minute

// bountyFightK 讨伐强度系数（2026-11-28 用户定：每日 = 丙档，每周比丙更难；2026-12-01 每周奖励提到 3000，强度再加到「戊档」；以后调强度只改这张表）：纪元 → {每日 k, 每周 k}。
// 档位按「练满的 5 转 140、装备按纪元、带齐 4 名陪打队友」的胜率来定：
//   - 每日（丙）：约五成胜率（k 取自 reports/调查_悬赏讨伐强度_2026-11-28.md 第 5.2 节丙档）；
//   - 每周（戊）：和原版黑暗精灵王（楼 30619）同级。2026-12-01 用模拟器（bounty_sim_test.go，每格 60 场，只会普攻集火的自动打法）对过：
//     3.0-4.0 的 k=7.0，练满满编穿同纪元装备 2%、穿 8.0 毕业装 13%；黑暗精灵王本尊是 2% / 12%。真人会补血、换宠、带转生宠，实际高得多。
//     原来的丁档（3.0-4.0 k=5.95，约两成，见 reports/marathon_tools/logs/impl_bty2_1128.md）各纪元一律乘 7.0/5.95；
//     只有 3.0-4.0 这一格用模拟对过，其余纪元是照比例推的。
//
// 敌人数值 = 阵容原数值：血 ×k、攻 ×(1+0.4(k-1))、防 ×(1+0.2(k-1))（见 bountyFightersK）。
var bountyFightK = map[int][2]float64{
	Era25:      {11.5, 15.1},
	Era40:      {5.2, 7.0},
	Era50:      {7.75, 9.7},
	Era60:      {5.0, 6.35},
	Era70:      {6.5, 7.95},
	Era80:      {3.7, 5.0},
	EraCleared: {4.1, 5.35},
}

// bountyLineups 讨伐自己的阵容（用户 2026-11-30 定：原来直接借试炼之塔 / 晋级终章的五只，阵营很乱、敌人只会普攻。
// 现在：阵营规整——同一个系，头目站正中间、两边对称；敌人用资料里带齐技能的头目版，照它们真实的技能出招）。
// 顺序就是出场顺序：第 1 只站正中间，第 2、3 只在它两边，第 4、5 只在最外面两边（battle.EnemySlot 与客户端站位表 PLACE）。
//   - 2.5：暴龙军团——中间帖拉所伊朵（黑色帖拉所伊朵 1404：T背水之战之其３、T不防守战法3、T五段攻击、双重突击、催眠 / 混乱攻击、破除防御），
//     两边巴朵兰恩、左迪洛斯，最外面两只奥卡洛斯（都是平常的宠物版 352 / 351 / 350，配标准技能，见 bountyStdSkills）。
//     名字带 T 的技能是帖拉所伊朵专有的，别的暴龙学不了，所以不用资料里带 T 技能的「黑色左迪洛斯 / 黑色巴朵兰恩」。
//   - 3.0-4.0：中间神圣斑尼迪克，两边巴朵兰恩、左迪洛斯（宠物版 + 标准技能），最外面两只帖拉所伊朵（1404）。
//   - 5.0：中间艾迪希洛，两边两种双头狼，最外面两只蒙奇。
//   - 6.0：中间海贼王，两边史卡鲁、史卡特，最外面罗多克雷、罗特克拉（泪之海一系）。
//   - 7.0：中间七逃狼，四只魔兽分列两边（和晋级终章同一批，本来就规整）。
//   - 8.0（通关后借用）：中间魔兽帖尼布，四圣兽分列两边。
//
// 等级沿用原来的（2.5 = 试炼之塔 10 层的等级，其余 = 晋级终章的等级）；强度也沿用原来的，见 bountyFightersK。
var bountyLineups = map[int]struct {
	Title string
	EIDs  []int
}{
	Era25: {"暴龙军团", []int{1404, 352, 351, 350, 350}},
	Era40: {"九大家族总教头", []int{1882, 352, 351, 1404, 1404}},
	Era50: {"机豹双头狼军团", []int{1946, 2455, 2456, 1947, 1947}},
	Era60: {"海贼王幽灵舰队", []int{2049, 2138, 2137, 2119, 2120}},
	Era70: {"三大职业宗师试炼", []int{2449, 2451, 2452, 2453, 2454}},
	Era80: {"创世四圣兽最终试炼", []int{2516, 1845, 2258, 1610, 2474}},
}

// bountyStrengthRef 是定强度用的旧阵容（2.5 = 原版 Lv85 暴龙雷龙五只参考阵，其余 = 晋级终章的五只）：bountyFightK 的系数当初是照它们调出来的，
// 换了阵容以后整队的血、攻、防合计仍然对齐它们（bountyFightersK），所以难度基本不变，且与试炼之塔升级解耦。
func bountyStrengthRef(era int) (lv int, eids []int) {
	era = normEra(max(Era25, min(EraCleared, era)))
	if era <= Era25 {
		return 85, []int{352, 351, 330, 333, 352}
	}
	d := getEraDef(min(era, Era80))
	return d.BossLv, d.BossEIDs
}

// bountyFightLineup 讨伐在这个纪元用的阵容（bountyLineups；8.0 通关借用 8.0 的）与等级。
func bountyFightLineup(era int) (title string, lv int, eids []int) {
	era = normEra(max(Era25, min(EraCleared, era)))
	lv, _ = bountyStrengthRef(era)
	l := bountyLineups[min(era, Era80)]
	return l.Title, lv, l.EIDs
}

// bountyKFor 这个纪元每日 / 每周的 k（表里没有的纪元取最高一档纪元的值）。
func bountyKFor(era int, weekly bool) float64 {
	era = normEra(max(Era25, min(EraCleared, era)))
	ks, ok := bountyFightK[era]
	if !ok {
		ks = bountyFightK[EraCleared]
	}
	if weekly {
		return ks[1]
	}
	return ks[0]
}

// ---------------- 记录（存在 ps_peteco 里，和交出宠物同一次原子写入） ----------------

// psBountyRec 悬赏的完成记录。Done = 已领奖；Won = 讨伐已击败、等着领奖（只有讨伐用）。日用日期字串、周用周序号记。
type psBountyRec struct {
	DayDone  string `json:"dd,omitempty"`
	DayWon   string `json:"dw,omitempty"`
	WeekDone int    `json:"wd,omitempty"`
	WeekWon  int    `json:"ww,omitempty"`
}

func (r *psBountyRec) done(weekly bool, day time.Time) bool {
	if weekly {
		return r.WeekDone == bountyWeekIdx(day)
	}
	return r.DayDone == bountyDateKey(day)
}

func (r *psBountyRec) won(weekly bool, day time.Time) bool {
	if weekly {
		return r.WeekWon == bountyWeekIdx(day)
	}
	return r.DayWon == bountyDateKey(day)
}

// setDone 记下这一期已领奖，并清掉这一期（或已经领过的那一期）的「已击败」记号，避免之后被当成往期没领的奖再领一次。
// 领的是往期的奖时（跨零点打赢、过期才来领），不去覆盖更新的一期的完成记录。
func (r *psBountyRec) setDone(weekly bool, day time.Time) {
	if weekly {
		idx := bountyWeekIdx(day)
		if r.WeekWon == idx || r.WeekWon == r.WeekDone {
			r.WeekWon = 0
		}
		r.WeekDone = max(r.WeekDone, idx)
		return
	}
	key := bountyDateKey(day)
	if r.DayWon == key || r.DayWon == r.DayDone {
		r.DayWon = ""
	}
	if key > r.DayDone {
		r.DayDone = key
	}
}

// stale 往期（不是现在这一期）已击败、还没领奖的讨伐：回传那一期的参考日期（拿去算「完成」的是它，不是今天）。
// 讨伐是在开战那一期记赢的，过了零点（或周日零点）才打赢也记在开战那一期，所以那一期的奖过期了仍然领得到。
func (r *psBountyRec) stale(weekly bool, day time.Time) (time.Time, bool) {
	if weekly {
		if r.WeekWon != 0 && r.WeekWon != r.WeekDone && r.WeekWon != bountyWeekIdx(day) {
			// 周序号 = (日序号 + 3) / 7，取那一周的周一（日序号 = 周序号 × 7 − 3）
			return time.Date(1970, 1, 1+r.WeekWon*7-3, 0, 0, 0, 0, day.Location()), true
		}
		return day, false
	}
	if r.DayWon != "" && r.DayWon != r.DayDone && r.DayWon != bountyDateKey(day) {
		if t, err := time.ParseInLocation("2006-01-02", r.DayWon, day.Location()); err == nil {
			return t, true
		}
	}
	return day, false
}

func (r *psBountyRec) setWon(weekly bool, day time.Time) {
	if weekly {
		r.WeekWon = bountyWeekIdx(day)
	} else {
		r.DayWon = bountyDateKey(day)
	}
}

// ---------------- 日期 ----------------

// bountyDayIdx 自然日序号（本地日期的 年-月-日 算成「1970-01-01 起第几天」）。
func bountyDayIdx(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// bountyWeekIdx 自然周序号（周一为一周的开始）。1970-01-01 是周四，所以序号 +3 再除 7。
func bountyWeekIdx(t time.Time) int { return (bountyDayIdx(t) + 3) / 7 }

// bountyWeekday 周一 = 0 … 周日 = 6。
func bountyWeekday(t time.Time) int { return (bountyDayIdx(t) + 3) % 7 }

func bountyDateKey(t time.Time) string { return t.Format("2006-01-02") }

// ---------------- 订单 ----------------

// bountyOrder 一张悬赏单（由日期、纪元算出来，不存）。
type bountyOrder struct {
	Weekly  bool
	Kind    int
	Era     int
	Reward  int
	Species int // 交宠：宠物模板编号（TempNo）
	MinLv   int
	Trans   int  // 交宠要求的转生次数，-1 = 不限
	Stale   bool // 往期已击败、还没领的讨伐单（跨零点打赢、过期后才来领）；Kind 一定是讨伐
}

func (o bountyOrder) label() string {
	switch {
	case o.Stale && o.Weekly:
		return "往周"
	case o.Stale:
		return "往日"
	case o.Weekly:
		return "本周"
	}
	return "今日"
}

func (o bountyOrder) kindName() string {
	if o.Kind == bountyKindFight {
		return "讨伐"
	}
	return "交宠"
}

// bountyShuffled 用文字当种子把池子洗牌（确定性：同样的种子永远同一个顺序）。
func bountyShuffled(pool []int, seed string) []int {
	out := slices.Clone(pool)
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	s := h.Sum64()
	r := rand.New(rand.NewPCG(s, s^0x9e3779b97f4a7c15))
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// bountyOrderFor 算出这一天（周）、这个纪元的悬赏单。pool 是这个纪元的交宠物种池（已排序）。
//   - 种类：每日按自然日序号奇偶、每周按自然周序号奇偶，交宠与讨伐轮流；
//   - 每日交宠的物种：这一周的池子洗一次牌（种子 = 纪元 + 周序号），周一到周日各取一格，池子够大时一周内不重复；
//   - 每周交宠的物种：以池子大小为一轮洗牌（种子 = 纪元 + 第几轮），一轮之内每周都不一样。
func bountyOrderFor(day time.Time, era int, weekly bool, pool []int) bountyOrder {
	era = normEra(max(Era25, min(EraCleared, era)))
	o := bountyOrder{Weekly: weekly, Era: era, Reward: bountyDailyReward, Trans: -1, MinLv: bountyDailyMinLv}
	parity := bountyDayIdx(day) % 2
	if weekly {
		parity = bountyWeekIdx(day) % 2
		o.Reward, o.MinLv, o.Trans = bountyWeeklyReward, bountyWeeklyMinLv, bountyWeeklyTrans
	}
	o.Kind = bountyKindPet
	if parity == 1 || len(pool) == 0 {
		o.Kind = bountyKindFight
	}
	if o.Kind == bountyKindFight {
		return o
	}
	wk := bountyWeekIdx(day)
	if weekly {
		order := bountyShuffled(pool, fmt.Sprintf("bounty-w|%d|%d", era, wk/len(pool)))
		o.Species = order[wk%len(pool)]
	} else {
		order := bountyShuffled(pool, fmt.Sprintf("bounty-d|%d|%d", era, wk))
		o.Species = order[bountyWeekday(day)%len(order)]
	}
	return o
}

// bountyOrder 玩家当前纪元、这一刻的悬赏单。
func (w *World) bountyOrder(p *entity, day time.Time, weekly bool) bountyOrder {
	era := w.getEra(p)
	return bountyOrderFor(day, era, weekly, w.bountyPetPool(era))
}

// bountyClaimTarget 今日 / 本周这一行能办的是哪一单、算哪一期：往期打赢了还没领的讨伐优先（先领掉再接这一期的），
// 否则就是现在这一期的单。回传的 cday 是那一期的参考日期，查「已击败 / 已完成」、记完成都用它。
func (w *World) bountyClaimTarget(p *entity, day time.Time, weekly bool) (bountyOrder, time.Time) {
	o := w.bountyOrder(p, day, weekly)
	if t, ok := w.loadPetEco(p).Bty.stale(weekly, day); ok {
		o.Kind, o.Stale = bountyKindFight, true
		// 往期那一单是讨伐，奖励照讨伐的算（这一期要是交宠，每周的数额不一样）
		o.Reward = bountyDailyReward
		if weekly {
			o.Reward = bountyWeeklyReward
		}
		return o, t
	}
	return o, day
}

// bountyWildOK 这种宠物能不能算「野外抓得到」：不是兑换限定、任务限定（要特定楼层 / 要带道具才能抓）、
// 私服屏蔽的，而且等级上限够得着 Lv140（有的宠物 LimitLevel 比较低）。
func (w *World) bountyWildOK(tid int) bool {
	if isPurgedPrivatePetTemp(tid) || exchangeOnlyPetTemps[tid] {
		return false
	}
	if _, ok := questCaptureFloors[tid]; ok {
		return false
	}
	if _, ok := captureNeeds[tid]; ok {
		return false
	}
	tmp := w.game.Battle.Temps[tid]
	if tmp == nil || tmp.Name == "" {
		return false
	}
	return tmp.LimitLevel == 0 || tmp.LimitLevel >= bountyWeeklyMinLv
}

// bountyPetPool 这个纪元的交宠物种池（TempNo，由小到大）：遇敌区里 1 级就能抓（PetFlag != 0、LvMin ≤ 1）、
// 抓得到它的楼层（floorRequiredEra）与物种本身（petRequiredEra）都已经开放、而且 bountyWildOK 的宠物。
func (w *World) bountyPetPool(era int) []int {
	era = normEra(max(Era25, min(EraCleared, era)))
	if pool, ok := w.bountyPools[era]; ok {
		return pool
	}
	if w.bountyPools == nil {
		w.bountyPools = map[int][]int{}
	}
	bd := w.game.Battle
	if bd == nil {
		return nil
	}
	first := map[int]int{} // 物种 → 最早开放的纪元
	for i := range bd.Areas {
		a := &bd.Areas[i]
		// 饲养丛林（7025，全宠 1 级的图，玩家进不去）和资料里根本没有的楼层不算「抓得到」：
		// 以前把它们算进去，池子里混进了哪里都抓不到的宠物（官方 7.0 的四只巴肯、6.0 的蝎子与狮子系等），用户 2026-12-01 查出来
		if a.ProbMax <= 0 || a.Floor == psBreedingJungleFloor || w.game.Floors[a.Floor] == nil {
			continue
		}
		floorEra := normEra(floorRequiredEra(a.Floor))
		for _, gid := range a.Groups {
			g := bd.Groups[gid]
			if g == nil {
				continue
			}
			for _, eid := range g.Enemies {
				en := bd.Enemies[eid]
				if en == nil || en.PetFlag == 0 || en.LvMin > 1 || !w.bountyWildOK(en.TempNo) {
					continue
				}
				e := max(floorEra, normEra(petRequiredEra(en.TempNo)))
				if cur, ok := first[en.TempNo]; !ok || e < cur {
					first[en.TempNo] = e
				}
			}
		}
	}
	pool := []int{}
	for tid, e := range first {
		if e <= era {
			pool = append(pool, tid)
		}
	}
	slices.Sort(pool)
	w.bountyPools[era] = pool
	return pool
}

// bountyPetName 物种的正式名字。
func (w *World) bountyPetName(tid int) string {
	if tmp := w.game.Battle.Temps[tid]; tmp != nil && tmp.Name != "" {
		return tmp.Name
	}
	return fmt.Sprintf("宠物#%d", tid)
}

// bountyPetOK 这只宠物合不合这张交宠单：同物种、等级够、转生次数对、1 级捕获；品相每日要上等以上、每周要极品档。
func (w *World) bountyPetOK(o bountyOrder, pt *Pet) bool {
	if pt == nil || pt.TempNo != o.Species || pt.Level < o.MinLv || pt.GetLevel != bountyPetGetLevel {
		return false
	}
	if o.Trans >= 0 && pt.Trans != o.Trans {
		return false
	}
	if o.Weekly {
		return w.petIsTopGrade(pt)
	}
	return w.petIsUpperGrade(pt)
}

// bountyPetNeed 交宠条件的一句话。
func bountyPetNeed(o bountyOrder) string {
	grade := "上等以上"
	if o.Weekly {
		grade = "极品以上"
	}
	if o.Trans >= 0 {
		return fmt.Sprintf("%d转Lv%d %s", o.Trans, o.MinLv, grade)
	}
	return fmt.Sprintf("Lv%d以上 %s", o.MinLv, grade)
}

// bountyTitle 订单名：交宠写物种、讨伐写塔层阵容。
func (w *World) bountyTitle(o bountyOrder) string {
	if o.Kind == bountyKindFight {
		title, lv, eids := bountyFightLineup(o.Era)
		return fmt.Sprintf("%s(Lv%d×%d)", title, lv, len(eids))
	}
	return w.bountyPetName(o.Species)
}

// bountyRewardLine 三种奖励各多少。
func bountyRewardLine(o bountyOrder) string {
	return fmt.Sprintf("点券%d／精华%d／声望%d", o.Reward, o.Reward, o.Reward)
}

// ---------------- 悬赏官的窗口（2026-11-28：原版道具店样式，见《原版样式窗口做法》） ----------------
//
// 主表两行（今日、本周）：名称写这一单是什么（「今日讨伐：九大家族总教头」「本周交宠：洛克斯」），单位栏「奖励」、价钱栏奖励数目（讨伐打赢了还没领写「待领奖」）；
// 目标、要求、状态、奖励收进说明区。完成了的灰掉写「已完成」；交宠单身上没有合格的宠物灰掉写「条件不足」（说明区写要什么、出战 / 骑乘中的要先换下来）。
// 讨伐单点一下直接开战（不花东西，不用确认）；打赢了还没领的、交宠单点一下进领奖清单。
// 领奖清单（今日、本周各一张）三行：点券、精华、声望，选一行 →（交宠单要挑宠物时）「你的宠物」清单 → 确认窗写清交出什么、得到什么、无法撤回 → 领到。
// 奖励数额、交宠的评级与等级要求、讨伐的战斗都不变；领奖的计算仍是 planBountyClaim（预览与成交同一份）。

// bountyInfoLines 一段说明（每行 ≤ 52 个半角字，最多 4 行）。
func bountyInfoLines(lines ...string) string { return strings.Join(lines, "\n") }

// bountyMainRows 悬赏官主表的两行（第 1 行今日、第 2 行本周）。
func (w *World) bountyMainRows(p *entity) []psShopRow {
	day := w.now()
	rec := w.loadPetEco(p).Bty
	rows := make([]psShopRow, 0, 2)
	for _, weekly := range []bool{false, true} {
		o, cday := w.bountyClaimTarget(p, day, weekly)
		r := psShopRow{act: psActDeal, unitTxt: "奖励", priceTxt: psComma(o.Reward)}
		reward := fmt.Sprintf("奖励：点券 / 精华 / 声望 三选一，各 %s", psComma(o.Reward))
		var state string
		if o.Kind == bountyKindFight {
			title, lv, eids := bountyFightLineup(o.Era)
			r.name = fmt.Sprintf("%s讨伐：%s", o.label(), title)
			hard := "很难"
			if o.Weekly {
				hard = "比每日更难"
			}
			switch {
			case rec.done(weekly, cday):
				state = "已完成"
			case rec.won(weekly, cday):
				state = "已击败，待领奖"
				r.unitTxt = "待领奖"
			default:
				state = "可挑战（输了能再来，不扣东西）"
			}
			r.info = bountyInfoLines(fmt.Sprintf("目标：讨伐 %s（Lv%d，共 %d 只）", title, lv, len(eids)),
				fmt.Sprintf("要求：头目不逃跑、%s；练满并凑满 5 人", hard), "状态："+state, reward)
		} else {
			name := w.bountyPetName(o.Species)
			r.name = fmt.Sprintf("%s交宠：%s", o.label(), name)
			cands, busy := psSacrificeCands(p, func(pt *Pet) bool { return w.bountyPetOK(o, pt) })
			switch {
			case rec.done(weekly, cday):
				state = "已完成"
			case len(cands) > 0:
				state = fmt.Sprintf("可交（身上有 %d 只合格）", len(cands))
			case len(busy) > 0:
				state = "合格的宠物在出战 / 骑乘中，先换下来"
			default:
				state = "身上没有合格的宠物"
			}
			r.info = bountyInfoLines(fmt.Sprintf("目标：交出 1 只%s（1 级抓来练上去的）", name),
				"要求："+bountyPetNeed(o)+"（出战、骑乘中的不算）", "状态："+state, reward)
			if len(cands) == 0 && !rec.done(weekly, cday) {
				r.sealed, r.state = true, psStateCond
			}
		}
		if rec.done(weekly, cday) {
			r.sealed, r.state = true, "已完成"
		}
		rows = append(rows, r)
	}
	return rows
}

func (w *World) openBountyMain(p, n *entity) {
	w.psPlainSend(p, n, psSeqBountyMain, "悬赏官", "每日一单、每周一单，各完成一次。\n完成后领奖：点券 / 精华 / 声望 三选一。",
		w.bountyMainRows(p), nil)
}

// bountyClaimable 这一行现在有没有奖可领（还没完成，而且讨伐单已经击败）；交宠单只要没完成就可以去领（交什么宠物在领奖那一步查）。
func (w *World) bountyClaimable(p *entity, weekly bool) bool {
	o, cday := w.bountyClaimTarget(p, w.now(), weekly)
	rec := w.loadPetEco(p).Bty
	if rec.done(weekly, cday) {
		return false
	}
	return o.Kind != bountyKindFight || rec.won(weekly, cday)
}

// bountyRewardRows 领奖清单三行：点券、精华、声望（选一种）；单位栏写货币、价钱栏写数目，余额列在窗口右上角。
func (w *World) bountyRewardRows(p *entity, o bountyOrder) []psShopRow {
	d := w.loadPetEco(p)
	n := psComma(o.Reward)
	tail := "三选一，领了这一单就算完成。"
	if o.Kind == bountyKindPet {
		tail = "交出 1 只宠物；点一下先挑宠物，再确认。"
	}
	return []psShopRow{
		{name: "领取点券", act: psActDeal, unitTxt: "点券", priceTxt: n, info: bountyInfoLines(fmt.Sprintf("领 %s 点券", n), fmt.Sprintf("现有 %s 点券", psComma(w.getVouchers(p))), tail)},
		{name: "领取精华", act: psActDeal, unitTxt: "精华", priceTxt: n, info: bountyInfoLines(fmt.Sprintf("领 %s 宠物精华", n), fmt.Sprintf("现有 %s 精华", psComma(d.GeneEssence)), tail)},
		{name: "领取声望", act: psActDeal, unitTxt: "声望", priceTxt: n, info: bountyInfoLines(fmt.Sprintf("领 %s 声望", n), fmt.Sprintf("现有 %s 声望", psComma(p.char.Fame/100)), tail)},
	}
}

// openBountyReward 领奖清单；这一行已经没有奖可领（领完了、或领完往期的之后现在这一期还没打）就回主表。
func (w *World) openBountyReward(p, n *entity, weekly bool) {
	if !w.bountyClaimable(p, weekly) {
		w.openBountyMain(p, n)
		return
	}
	o, _ := w.bountyClaimTarget(p, w.now(), weekly)
	seq := psSeqBountyReward
	if weekly {
		seq = psSeqBountyRewardW
	}
	w.psPlainSend(p, n, seq, fmt.Sprintf("%s悬赏奖励", o.label()), o.kindName()+"："+w.bountyTitle(o)+"\n三选一；领了就算完成。", w.bountyRewardRows(p, o), nil)
}

// bountyTalk 点悬赏官。
func (w *World) bountyTalk(p, n *entity) { w.openBountyMain(p, n) }

// bountyMainClick 主表点了第 idx 行（1 今日、2 本周）。
func (w *World) bountyMainClick(p, n *entity, idx int) {
	if idx < 1 || idx > 2 {
		return
	}
	w.bountyPick(p, n, idx == 2)
}

// bountyRewardClick 领奖清单点了第 idx 行（1 点券、2 精华、3 声望）：先预览（交宠单挑宠物）、再确认才领。
func (w *World) bountyRewardClick(p *entity, weekly bool, idx int) {
	if idx < 1 || idx > 3 {
		return
	}
	w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, weekly, idx, picks) })
}

// bountyPick 在主表选了今日或本周：交宠单检查有没有合格的宠物再让他选奖励；讨伐单开战，或（打赢了还没领）直接选奖励。
// 没有合格的宠物（窗口上那一行本来就灰掉了，绕过窗口回传来的）照样告诉他原因。
func (w *World) bountyPick(p, n *entity, weekly bool) {
	day := w.now()
	o, cday := w.bountyClaimTarget(p, day, weekly)
	rec := w.loadPetEco(p).Bty
	if rec.done(weekly, cday) {
		w.sysMsg(p, fmt.Sprintf("【悬赏】%s的悬赏已经完成了。", o.label()), colorYellow)
		return
	}
	if o.Kind == bountyKindFight {
		if rec.won(weekly, cday) {
			w.openBountyReward(p, n, weekly)
			return
		}
		w.startBountyFight(p, n, weekly)
		return
	}
	cands, busy := psSacrificeCands(p, func(pt *Pet) bool { return w.bountyPetOK(o, pt) })
	if len(cands) == 0 {
		w.sysMsg(p, w.bountyMissingMsg(p, o, busy), colorRed)
		return
	}
	w.openBountyReward(p, n, weekly)
}

// bountyMissingMsg 没有可交的宠物时怎么说：只有出战、骑乘中的合格就提醒先换下来，否则写条件。
func (w *World) bountyMissingMsg(p *entity, o bountyOrder, busy []int) string {
	if len(busy) > 0 {
		names := make([]string, 0, len(busy))
		for _, b := range busy {
			names = append(names, fmt.Sprintf("#%d %s%s", b+1, psPetBrief(p.pets.Pets[b]), psPetTag(p, b)))
		}
		return fmt.Sprintf("【悬赏】合格的宠物正在出战 / 骑乘中（%s），出战宠和骑宠不能交出，请先换下来再来。", strings.Join(names, "、"))
	}
	return fmt.Sprintf("【悬赏】%s%s：需要随身带着 %s（1级抓来练上去的，1 级的宠物还没有评级；出战、骑乘、送信中、守护兽不算）。",
		o.label(), o.kindName(), w.bountyPetName(o.Species)+" "+bountyPetNeed(o))
}

// ---------------- 领奖：预览与成交 ----------------

// planBountyClaim 领奖这一笔：交宠单从符合的宠物里交 1 只（候选多于一只先挑），讨伐单要先打赢；
// reward 1 点券、2 精华、3 声望，数目都是 o.Reward。先预览再确认，按确定时重算一次。
func (w *World) planBountyClaim(p *entity, weekly bool, reward int, picks []int) psDealPlan {
	o, cday := w.bountyClaimTarget(p, w.now(), weekly)
	d := w.loadPetEco(p)
	if d.Bty.done(weekly, cday) {
		msg := fmt.Sprintf("【悬赏】%s的悬赏已经完成了。", o.label())
		return psDealPlan{Msg: msg, Fail: func() { w.sysMsg(p, msg, colorYellow) }}
	}
	if reward < 1 || reward > 3 {
		return psDealFail(w, p, "【悬赏】请选一种奖励。")
	}
	rewardName := [...]string{"", "点券", "精华", "声望"}[reward]
	deal := &psDeal{Key: "bounty", Title: fmt.Sprintf("【悬赏·%s%s】%s", o.label(), o.kindName(), w.bountyPetNameOrFight(o)),
		Ask: fmt.Sprintf("确定要领取 %s %s吗？", psComma(o.Reward), rewardName)}
	if o.Kind == bountyKindPet {
		deal.Ask = fmt.Sprintf("确定要交宠物、领 %s %s吗？", psComma(o.Reward), rewardName)
	}
	switch reward {
	case 1:
		deal.GetV = o.Reward
	case 2:
		deal.GetE = o.Reward
	case 3:
		deal.GetFame = o.Reward
	}
	deal.Notes = []string{"三选一：" + bountyRewardLine(o)}
	slot := -1
	switch o.Kind {
	case bountyKindFight:
		if !d.Bty.won(weekly, cday) {
			return psDealFail(w, p, "【悬赏】还没有击败悬赏头目，先去挑战吧。")
		}
	default:
		cands, busy := psSacrificeCands(p, func(pt *Pet) bool { return w.bountyPetOK(o, pt) })
		s, pick, fail := w.psChooseSacrifice(p, picks, 0, cands, busy, "选要交付的宠物", w.bountyMissingMsg(p, o, busy))
		if pick != nil { // 「你的宠物」清单里不合格的灰掉，说明区写要什么
			pick.Ok = func(pt *Pet) bool { return w.bountyPetOK(o, pt) }
			pick.Need = w.bountyPetName(o.Species) + " " + bountyPetNeed(o)
			pick.NeedGrade = true
		}
		if fail != nil || pick != nil {
			return psDealPlan{Pick: pick, Fail: fail}
		}
		slot = s
		deal.Pets = []int{slot}
	}
	var chosen *Pet
	if slot >= 0 {
		chosen = p.pets.Pets[slot]
	}
	deal.Exec = func() {
		d := w.loadPetEco(p)
		if d.Bty.done(weekly, cday) {
			w.sysMsg(p, "【悬赏】这一单已经完成了。", colorYellow)
			return
		}
		if o.Kind == bountyKindFight && !d.Bty.won(weekly, cday) {
			return
		}
		brief := ""
		if slot >= 0 {
			if p.pets.Pets[slot] != chosen || !w.bountyPetOK(o, chosen) {
				w.sysMsg(p, "【悬赏】宠物栏变了，请重新选择。", colorRed)
				return
			}
			pt, why := w.psTakePet(p, slot)
			if pt == nil {
				w.sysMsg(p, why, colorRed)
				return
			}
			brief = fmt.Sprintf("交付 %s(Lv%d·%s)！", pt.displayName(), pt.Level, w.petRateText(pt))
		}
		d.Bty.setDone(weekly, cday)
		got := w.bountyGrant(p, d, reward, o.Reward)
		w.psCommitEco(p, d)
		w.sysMsg(p, fmt.Sprintf("【悬赏完成】%s%s%s", o.label(), brief, got), colorYellow)
	}
	return psDealPlan{Deal: deal}
}

func (w *World) bountyPetNameOrFight(o bountyOrder) string {
	if o.Kind == bountyKindFight {
		title, lv, _ := bountyFightLineup(o.Era)
		return fmt.Sprintf("%s Lv%d", title, lv)
	}
	return w.bountyPetName(o.Species)
}

// bountyGrant 发奖励（reward 1 点券、2 精华、3 声望），回传写给玩家的一句话。精华改在 d 上（呼叫的人存），点券、声望立刻写。
func (w *World) bountyGrant(p *entity, d *psPetEcoData, reward, n int) string {
	switch reward {
	case 1:
		return fmt.Sprintf("获得 %d 点券（当前 %d 券）。", n, w.addVouchers(p, n))
	case 2:
		d.GeneEssence += n
		return fmt.Sprintf("获得 %d 宠物精华（当前 %d）。", n, d.GeneEssence)
	default:
		w.earnFame(p, n*100)
		return fmt.Sprintf("获得 %d 声望（当前 %d）。", n, p.char.Fame/100)
	}
}

// ---------------- 讨伐 ----------------

var bountyEscRe = regexp.MustCompile(`es:\d+`)

// bountyHardWord 窗口里一句话讲难度：每日是丙档，每周比丙更难。
func bountyHardWord(weekly bool) string {
	if weekly {
		return "比每日更难"
	}
	return "很难"
}

// bountyBuild 把一串敌人编号建成讨伐头目：等级 lv，数值照 k 放大，不套晋级战的封顶（试炼之塔、晋级战自己的建法不动）：
// 血 ×k、攻 ×(1+0.4(k-1))、防 ×(1+0.2(k-1))（最低 0.3 倍）；技能和行动方针保留原有的，魔法类技能照晋级战换成物理技能，
// 行动方针里的逃跑权重（es）一律改 0，头目不逃跑；不可捕捉。
func (w *World) bountyBuild(eids []int, lv int, k float64) (fs []*battle.Fighter) {
	mul := func(v int, m float64) int { return int(float64(v) * max(0.3, m)) }
	fallback := []int{40, 11, 51, 80, 150}
	for i, eid := range eids {
		en := w.game.Battle.Enemies[eid]
		if en == nil {
			continue
		}
		tmp := w.game.Battle.Temps[en.TempNo]
		if tmp == nil {
			continue
		}
		spec := battle.EnemySpec{Enemy: en, Temp: tmp, Level: lv, DropRate: w.Rules.DropRate}
		f := battle.NewEnemy(spec, battle.EnemySlot(i), w.game.Battle.Skills, w.rnd)
		if f.Seed != nil {
			f.Seed.Capture = false
		}
		f.MaxHP = mul(f.MaxHP, k)
		f.HP = f.MaxHP
		f.Atk = mul(f.Atk, 1+0.4*(k-1))
		f.Def = mul(f.Def, 1+0.2*(k-1))
		for j, sk := range f.Skills {
			if sk != nil && strings.Contains(sk.Func, "Magic") {
				f.Skills[j] = w.game.Battle.Skills[fallback[j%len(fallback)]]
			}
		}
		if bountyStdFill(f, w.game.Battle.Skills) {
			f.Tactics = bountyStdTactics // 标准满配的出招一律一样（资料里各只的攻击权重从 1 到 10 都有，不统一的话有的几乎只用技能、有的一半普攻）
		} else {
			f.Tactics = bountySkillTactics(bountyEscRe.ReplaceAllString(f.Tactics, "es:0"), f.Skills[:])
		}
		fs = append(fs, f)
	}
	return fs
}

// bountyStdSkills 是「标准技能满配」（用户 2026-11-30 定：没有官方特别技能的敌人，都按标准技能配满，例如背水之战 2、三段攻击、一击必杀）：
// 宠物技能店里谁都学得到的五个进攻技能，加上攻击、防御正好七栏。背水之战其之２、三段攻击、一击必杀、突击、破除防御。
var bountyStdSkills = []int{51, 11, 40, 30, 3}

// bountyHasSpecial 这只敌人有没有官方特别技能：攻击、防御、标准技能以外的任何一个（帖拉所伊朵的 T 技能、海贼王的魔障、艾迪希洛的疾速攻击……）。
func bountyHasSpecial(skills []*data.Skill) bool {
	for _, sk := range skills {
		if sk == nil || sk.Func == "PETSKILL_NormalAttack" || sk.Func == "PETSKILL_NormalGuard" || slices.Contains(bountyStdSkills, sk.ID) {
			continue
		}
		return true
	}
	return false
}

// bountyStdTactics 标准满配的敌人怎么出招：普攻 5、防御 1、五个标准技能各 2（十六回合里大约五回合普攻、一回合防御、十回合用技能），不逃跑。
const bountyStdTactics = "at:5;1;1|gu:1|es:0|wa:0;0;2;2;2;2;2;"

// bountyStdFill 没有官方特别技能的敌人：攻击、防御留着，后面五栏换成标准技能，回 true；有特别技能的照资料原样不动，回 false。
func bountyStdFill(f *battle.Fighter, skills map[int]*data.Skill) bool {
	if bountyHasSpecial(f.Skills[:]) {
		return false
	}
	var keep []*data.Skill // 攻击、防御
	for _, sk := range f.Skills {
		if sk != nil && (sk.Func == "PETSKILL_NormalAttack" || sk.Func == "PETSKILL_NormalGuard") {
			keep = append(keep, sk)
		}
	}
	for i := range f.Skills {
		f.Skills[i] = nil
	}
	n := copy(f.Skills[:], keep)
	for _, id := range bountyStdSkills {
		if n < len(f.Skills) && skills[id] != nil {
			f.Skills[n] = skills[id]
			n++
		}
	}
	return true
}

var bountyWaRe = regexp.MustCompile(`\|?wa:[^|]*`)

// bountySkillTactics：带着真技能（攻击、防御以外的）、行动方针里却一个技能权重都没给的敌人（资料里的野生版、宠物版都是这样，
// 只会普攻），给每个真技能权重 2（和资料里头目版常见的写法一样），让它真的会用；本来就写了权重的不动。
func bountySkillTactics(tactics string, skills []*data.Skill) string {
	var wa [7]int
	real := false
	for i, sk := range skills {
		if i < len(wa) && sk != nil && sk.Func != "PETSKILL_NormalAttack" && sk.Func != "PETSKILL_NormalGuard" {
			wa[i], real = 2, true
		}
	}
	if !real {
		return tactics
	}
	for _, part := range strings.Split(tactics, "|") {
		if k, v, ok := strings.Cut(part, ":"); ok && strings.TrimSpace(k) == "wa" {
			for _, n := range strings.Split(v, ";") {
				if x, _ := strconv.Atoi(strings.TrimSpace(n)); x != 0 {
					return tactics // 资料里已经写了技能权重
				}
			}
		}
	}
	base := strings.Trim(bountyWaRe.ReplaceAllString(tactics, ""), "|")
	if !strings.Contains(base, "at:") {
		base = strings.Trim("at:5;1;1|gu:1|es:0|"+base, "|")
	}
	parts := make([]string, len(wa))
	for i, n := range wa {
		parts[i] = strconv.Itoa(n)
	}
	return base + "|wa:" + strings.Join(parts, ";") + ";"
}

// bountyFightersK 讨伐头目：这个纪元的阵容（bountyFightLineup），等级与强度沿用旧阵容（bountyStrengthRef）——
// 新阵容先照同一个 k 建出来，再把整队的血、攻、防各自按比例对齐旧阵容的合计（各只之间的强弱比例保留）；敏捷不动。
// 阵容和旧的是同一批（只是换了站位）的纪元不用对齐。
func (w *World) bountyFightersK(era int, k float64) (title string, lv int, fs []*battle.Fighter) {
	title, lv, eids := bountyFightLineup(era)
	fs = w.bountyBuild(eids, lv, k)
	_, refEids := bountyStrengthRef(era)
	if sameIDs(eids, refEids) || len(fs) == 0 {
		return title, lv, fs
	}
	ref := w.bountyBuild(refEids, lv, k)
	if len(ref) == 0 {
		return title, lv, fs
	}
	sum := func(list []*battle.Fighter, get func(*battle.Fighter) int) (n int) {
		for _, f := range list {
			n += get(f)
		}
		return n
	}
	fit := func(get func(*battle.Fighter) int, set func(*battle.Fighter, int)) {
		have, want := sum(fs, get), sum(ref, get)
		if have <= 0 || want <= 0 {
			return
		}
		for _, f := range fs {
			set(f, max(1, int(math.Round(float64(get(f))*float64(want)/float64(have)))))
		}
	}
	fit(func(f *battle.Fighter) int { return f.MaxHP }, func(f *battle.Fighter, v int) { f.MaxHP, f.HP = v, v })
	fit(func(f *battle.Fighter) int { return f.Atk }, func(f *battle.Fighter, v int) { f.Atk = v })
	fit(func(f *battle.Fighter) int { return f.Def }, func(f *battle.Fighter, v int) { f.Def = v })
	return title, lv, fs
}

// sameIDs 两串编号是不是同一批（不看顺序）。
func sameIDs(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// bountyFighters 这个纪元每日 / 每周的讨伐头目（k 取自 bountyFightK）。
func (w *World) bountyFighters(era int, weekly bool) (title string, lv int, fs []*battle.Fighter) {
	return w.bountyFightersK(era, bountyKFor(era, weekly))
}

// startBountyFight 接受讨伐单直接开战：带现有队伍（含陪打队友）；打赢才算，打输不扣东西、可以再挑战。
func (w *World) startBountyFight(p, n *entity, weekly bool) {
	if p.fight != nil || p.watch != nil {
		w.sysMsg(p, "【悬赏】已在战斗中！", colorRed)
		return
	}
	if p.isFollower() {
		w.sysMsg(p, "【悬赏】请由队长发起讨伐。", colorRed)
		return
	}
	day := w.now()
	o := w.bountyOrder(p, day, weekly)
	title, lv, fs := w.bountyFighters(o.Era, weekly)
	if len(fs) == 0 {
		return
	}
	w.sysMsg(p, fmt.Sprintf("【悬赏】%s讨伐 %s 开战（Lv.%d，共 %d 只）！头目不逃跑、%s，建议练满并叫分身凑满 5 人。", o.label(), title, lv, len(fs), bountyHardWord(weekly)), colorYellow)
	w.startBattleWith(p, fs, nil, func(result string, members []*entity) {
		w.bountyFightEnd(p, weekly, day, title, result)
	})
}

// bountyFightEnd 讨伐战结束：赢了只记下「已击败」，输了、逃了什么也不扣，可以再挑战。
// 不在这里弹领奖窗（用户 2026-11-30 定）：服务端算完最后一回合就到这里，客户端那时还在播最后一回合的动画，
// 窗口会在怪还没倒下时弹出来。改成打完之后再找悬赏官对话、点那一行才选奖励（bountyPick 的「打赢了还没领」）。
func (w *World) bountyFightEnd(p *entity, weekly bool, day time.Time, title, result string) {
	label := "今日"
	if weekly {
		label = "本周"
	}
	if result != "win" {
		w.sysMsg(p, fmt.Sprintf("【悬赏】%s讨伐 %s 没能击败，可以随时再来挑战（不扣任何东西）。", label, title), colorRed)
		return
	}
	d := w.loadPetEco(p)
	if d.Bty.done(weekly, day) {
		return
	}
	d.Bty.setWon(weekly, day)
	w.savePetEco(p, d)
	w.sysMsg(p, fmt.Sprintf("【悬赏】%s讨伐 %s 成功！再找悬赏官对话领奖（点券、精华、声望三选一）。", label, title), colorYellow)
}

// ---------------- 公共频道喊话 ----------------

// bountyShoutText 给这位玩家的喊话：还没完成的那几单（今日、本周）；都完成了回空字串。
func (w *World) bountyShoutText(p *entity, day time.Time) string {
	rec := w.loadPetEco(p).Bty
	var parts []string
	for _, weekly := range []bool{false, true} {
		if rec.done(weekly, day) || rec.won(weekly, day) {
			continue
		}
		o := w.bountyOrder(p, day, weekly)
		if o.Kind == bountyKindFight {
			title, lv, _ := bountyFightLineup(o.Era)
			parts = append(parts, fmt.Sprintf("%s讨伐 %s Lv%d，奖%d", o.label(), title, lv, o.Reward))
		} else {
			parts = append(parts, fmt.Sprintf("%s交宠 %s %s，奖%d", o.label(), w.bountyPetName(o.Species), bountyPetNeed(o), o.Reward))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("【悬赏】%s。奖励点券／精华／声望三选一，到%s找悬赏官。", strings.Join(parts, "；"), bountyOfficerWhere)
}

// tickBountyShout 每 bountyShoutEvery 对每位在线真人（分身不算）喊一次；第一次呼叫只记时间、不喊（刚开服不立刻喊）。
func (w *World) tickBountyShout() {
	if !w.PrivateServer || w.game.Battle == nil {
		return
	}
	now := w.now()
	if w.bountyShoutAt.IsZero() {
		w.bountyShoutAt = now
		return
	}
	if now.Sub(w.bountyShoutAt) < bountyShoutEvery {
		return
	}
	w.bountyShoutAt = now
	w.bountyShoutAll(now)
}

// bountyShoutAll 现在就喊一轮（tickBountyShout 与测试用）。
func (w *World) bountyShoutAll(now time.Time) {
	for _, p := range w.players {
		if p.isClone || p.client == nil || p.kind != "player" {
			continue
		}
		if text := w.bountyShoutText(p, now); text != "" {
			p.client.Send(&proto.ChatMsg{Channel: "world", Text: text, Color: colorYellow})
		}
	}
}
