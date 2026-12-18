package world

import (
	"fmt"
	"slices"
	"strings"
)

// pswin2_pk.go：PK 场的窗口（PK 竞技裁判、PK 荣誉店、模拟全服 PK 榜、模拟 PK 玩家）与试炼之塔守卫
// （2026-11-28 用户定：窗口要改就全改，统一成原版道具店样式，第二批；做法见 psshopwin.go / psplainask.go 开头）。
//   PK 竞技裁判  五行（免费的动作、两个进下一层、传送），点一下就办；
//   PK 荣誉店    名称｜荣誉｜价钱（称号三个、宠蛋一个），点一项 → 确认窗；荣誉不够客户端先挡；
//   模拟全服 PK 榜  只看不办（psActView）：名称写名次与名字，单位 DP、价钱写积分，说明区写最高连胜；
//   模拟 PK 玩家  发起切磋（点一下 → 确认窗 → 开战）、对手与主力宠两行只看；
//   试炼之塔守卫  挑战 / 重刷（点一下 → 确认窗 → 开战）、查看首通奖。
// 价钱、规则、奖励一个没动：成交与开战仍是原来的函数（planPKHonor、psPKDuelistFight、startTowerFloor）。

func init() {
	if psShopTbls == nil {
		panic("pswin2 的登记要排在 psshopwin.go 的 init 之后（文件名要排在它后面）")
	}
	psShopTbls[psSeqPKRef] = psShopTbl{
		buyN: func(w *World, p, n *entity, i int) { w.handlePKRefPick(p, n, i) },
		reopen: func(w *World, p, n *entity) {
			if n != nil && n.floor != p.floor { // 点了「回渔村广场」：人已经不在 PK 场了
				return
			}
			w.psPKRefTalk(p, n)
		},
	}
	psShopTbls[psSeqPKHonor] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handlePKHonorReply(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openPKHonorShop(p, n) },
		back:   func(w *World, p, n *entity) { w.psPKRefTalk(p, n) },
	}
	psShopTbls[psSeqPKRank] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) {},
		reopen: func(w *World, p, n *entity) { w.showSimulatedPKRank(p, n) },
		back:   func(w *World, p, n *entity) { w.psPKRefTalk(p, n) },
	}
	psShopTbls[psSeqPKChallenge] = psShopTbl{
		buyN: func(w *World, p, n *entity, i int) {
			if i == 1 {
				w.psPKDuelistStart(p, n)
			}
		},
		reopen: func(w *World, p, n *entity) { w.psPKDuelistTalk(p, n) },
	}
	psShopTbls[psSeqWildTalk] = psShopTbl{ // 练级点偶遇的模拟玩家（psevents.go）：友好寒暄、1v1 切磋热身
		buyN: func(w *World, p, n *entity, i int) {
			switch i {
			case 1:
				w.psWildReply(p, n, 0, "1")
			case 2:
				w.psOffer(p, func([]int) psDealPlan { return w.planWildDuel(p, n) })
			}
		},
		reopen: func(w *World, p, n *entity) { w.psWildTalk(p, n) },
	}
	psShopTbls[psSeqHubTower] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleHubTower(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openHubTower(p, n) },
	}
}

// ---------------- PK 竞技裁判 ----------------

// 裁判清单各行的序号
const (
	pkRefRowRefresh = 1
	pkRefRowHeal    = 2
	pkRefRowHonor   = 3
	pkRefRowRank    = 4
	pkRefRowHome    = 5
)

func (w *World) psPKRefTalk(p, n *entity) {
	rec := w.loadPKRecord(p)
	minHonor := psPKEggHonor
	for _, t := range pkHonorTitles {
		minHonor = min(minHonor, t.CostDP)
	}
	rows := []psShopRow{
		{name: "换一批模拟对手", act: psActDeal, info: fmt.Sprintf("场上现有 %d 人，重新入场 5～20 人\n重新刷新一批模拟 PK 玩家，免费。", len(w.simPK.entities))},
		{name: "免费恢复", act: psActDeal, info: "为你、全部宠物与分身队伍完全恢复血气，免费。"},
		{name: "PK荣誉店", act: psActEnter, unitTxt: "荣誉", priceTxt: psComma(minHonor) + "起",
			info: fmt.Sprintf("荣誉 %s\n用 PK 荣誉兑换永久称号与 PK 专属宠蛋\n兑换前会先让你确认", psComma(rec.Honor))},
		{name: "模拟全服PK榜", act: psActEnter, blank: true, info: fmt.Sprintf("%d 胜 %d 负　连胜 %d\n看模拟全服 PK 榜的前五名与你的名次", rec.Wins, rec.Losses, rec.Streak)},
		{name: "回渔村广场", act: psActDeal, info: "离开 PK 场，传送回玛丽娜丝渔村广场，免费。"},
	}
	w.psPlainSend(p, n, psSeqPKRef, "PK竞技裁判", getEraDef(w.getEra(p)).Ver+" 版：选一项，点一下就办。\n", rows, nil)
}

// handlePKRefPick 裁判清单的回传：idx 是清单第几行。
func (w *World) handlePKRefPick(p, n *entity, idx int) {
	switch idx {
	case pkRefRowRefresh:
		cnt := w.refreshSimPKArena(0)
		w.sysMsg(p, fmt.Sprintf("【PK竞技场】已重新入场 %d 名全新流派模拟玩家（范围 5~20 人），点击任意玩家即可切磋！", cnt), colorYellow)
	case pkRefRowHeal:
		w.fullHealPartyWithClones(p)
		w.sysMsg(p, "【PK裁判】已为你、全宠与分身队伍完全恢复状态！", colorYellow)
	case pkRefRowHonor:
		w.openPKHonorShop(p, n)
	case pkRefRowRank:
		w.showSimulatedPKRank(p, n)
	case pkRefRowHome:
		w.placeOnFloor(p, 2000, 62, 58, 0)
		w.sysMsg(p, "已返回玛丽娜丝渔村广场。", colorYellow)
	}
}

// ---------------- PK 荣誉店 ----------------

// openPKHonorShop PK 荣誉店（PK 竞技裁判里进来）：名称｜荣誉｜价钱，称号三个、宠蛋一个；选一项先出确认窗。
// 买过的称号灰字写「已拥有」；荣誉不够时客户端先挡（说明窗），服务端 planPKHonor 成交时仍再查。
func (w *World) openPKHonorShop(p, n *entity) {
	owned := w.loadPKTitles(p)
	rows := make([]psShopRow, 0, len(pkHonorTitles)+1)
	for _, t := range pkHonorTitles {
		r := psShopRow{name: "称号：" + t.Name, honor: t.CostDP, act: psActDeal,
			info: psInfo(w.psVerLine(p, Era25), fmt.Sprintf("永久称号：%s。", t.Desc))}
		if owned[t.ID] {
			r.sealed = true
			r.info = psInfo(w.psVerLine(p, Era25), "你已经有这个称号了。", fmt.Sprintf("永久称号：%s。", t.Desc))
		}
		rows = append(rows, r)
	}
	rows = append(rows, psShopRow{name: "PK专属宠蛋", honor: psPKEggHonor, act: psActDeal,
		info: psInfo(w.psVerLine(p, Era25), "当前版本的 PK 战宠，随机孵出一只。", "要空一格宠物栏。")})
	w.psPlainSend(p, n, psSeqPKHonor, "PK荣誉店", "用 PK 荣誉兑换永久称号与宠蛋。\n点一项，再确认。", rows, nil)
}

func (w *World) handlePKHonorReply(p, n *entity, idx int) {
	if idx >= 1 && idx <= len(pkHonorTitles)+1 {
		w.psOffer(p, func([]int) psDealPlan { return w.planPKHonor(p, n, idx) })
	}
}

// ---------------- 模拟全服 PK 榜（只看） ----------------

// showSimulatedPKRank 模拟全服 PK 榜：前五名，你不在前五就在最后加一行你自己的名次。名称「第 1 名　PK连胜王」、单位 DP、价钱写积分，说明区写最高连胜。
func (w *World) showSimulatedPKRank(p, n *entity) {
	type row struct {
		name   string
		dp     int
		streak int
		isMe   bool
	}
	rec := w.loadPKRecord(p)
	rows := []row{
		{"PK连胜王", 1850, 18, false},
		{"五开家族长", 1420, 14, false},
		{"萨村第一敏", 1080, 11, false},
		{"合击教父", 760, 9, false},
		{"大斧狂人", 490, 6, false},
		{"敏人小雪", 260, 4, false},
		{"渔村霸王", 110, 2, false},
		{p.name, p.char.DP, rec.Best, true},
	}
	slices.SortFunc(rows, func(a, b row) int {
		if a.dp != b.dp {
			return b.dp - a.dp
		}
		return b.streak - a.streak
	})
	var trs []psShopRow
	myRank := 1
	for i, r := range rows {
		if r.isMe {
			myRank = i + 1
		}
		if i < 5 || r.isMe {
			name := fmt.Sprintf("第 %d 名　%s", i+1, r.name)
			info := fmt.Sprintf("%d DP　最高 %d 连胜", r.dp, r.streak)
			if r.isMe {
				name += "（你）"
				info = fmt.Sprintf("你：%d DP　最高 %d 连胜\n%d 胜 %d 负　目前 %d 连胜", r.dp, r.streak, rec.Wins, rec.Losses, rec.Streak)
			}
			trs = append(trs, psShopRow{name: name, act: psActView, unitTxt: "DP", priceTxt: psComma(r.dp), info: info})
		}
	}
	w.psPlainSend(p, n, psSeqPKRank, "模拟全服PK榜", fmt.Sprintf("%d 胜 %d 负　目前 %d 连胜\n你现在排第 %d 名。", rec.Wins, rec.Losses, rec.Streak, myRank), trs, nil)
}

// ---------------- 模拟 PK 玩家 ----------------

// pkDuelistView 这位模拟玩家的对阵资料：切磋形式、流派水平与强度、主力宠。
func (w *World) pkDuelistView(p *entity, prof *simPKProfile) (mode, foe, pet string) {
	era := w.getEra(p)
	team := pkVsTeam(era, prof)
	mode = "1v1 单挑（人＋宠）"
	if prof.Is5v5 {
		mode = "5v5 家族团战（5人＋5宠）"
	}
	petName := "战宠"
	if len(team.Members) > 0 {
		if en := w.game.Battle.Enemies[team.Members[0].Pet]; en != nil {
			if tmp := w.game.Battle.Temps[en.TempNo]; tmp != nil {
				petName = tmp.Name
			}
		}
	}
	tierStr := []string{"普通", "高手", "传奇"}[prof.PowerTier]
	return mode, fmt.Sprintf("%s・%s　强度 %.2f", pkArchetypeLabel(prof.Archetype), tierStr, team.Strength), fmt.Sprintf("%s（%s版）", petName, getEraDef(era).Ver)
}

// psPKDuelistTalk 模拟 PK 玩家的窗口：发起切磋一行（点一下 → 确认窗 → 开战，不扣东西），对手、主力宠两行只看。
func (w *World) psPKDuelistTalk(p, n *entity) {
	prof := w.simPK.duelists[n.id]
	if prof == nil {
		return
	}
	mode, foe, pet := w.pkDuelistView(p, prof)
	rows := []psShopRow{
		{name: "发起切磋　" + mode, act: psActDeal, info: fmt.Sprintf("与 %s 友谊切磋：不扣东西，输了不扣经验，打完全队自动恢复。", prof.Name)},
		{name: "对手：" + foe, act: psActView, blank: true, info: "对手的流派、水平与等级。"},
		{name: "主力宠：" + pet, act: psActView, blank: true, info: "对手的主力战宠，按当前版本配置。"},
	}
	w.psPlainSend(p, n, psSeqPKChallenge, "挑战 "+prof.Name, "模拟 PK 玩家：友谊切磋，不扣东西。\n点「发起切磋」，再确认。", rows, nil)
}

// planPKDuelist 发起切磋的确认：不花东西，只写清楚对手、形式与规则。
func (w *World) planPKDuelist(p, n *entity) psDealPlan {
	prof := w.simPK.duelists[n.id]
	if prof == nil {
		return psDealPlan{Fail: func() {}}
	}
	if p.fight != nil || p.watch != nil {
		return psDealFail(w, p, "已在战斗中！")
	}
	if p.isFollower() {
		return psDealFail(w, p, "请由队长发起 PK 切磋。")
	}
	mode, foe, pet := w.pkDuelistView(p, prof)
	return psDealPlan{Deal: &psDeal{Key: "pkduel", Title: "【PK切磋】" + prof.Name, Ask: fmt.Sprintf("确定要向「%s」发起切磋吗？", prof.Name),
		AskLines: []string{"形式：" + mode, "对手：" + foe, "主力宠：" + pet, "不扣东西，输了不扣经验，打完全队自动恢复。"},
		Exec:     func() { w.psPKDuelistFight(p, n) }}}
}

func (w *World) psPKDuelistStart(p, n *entity) {
	w.psOffer(p, func([]int) psDealPlan { return w.planPKDuelist(p, n) })
}

// ---------------- 试炼之塔守卫 ----------------

// 试炼塔清单各行的序号
const (
	towerRowNext   = 1
	towerRowRedo   = 2
	towerRowReward = 3
)

// towerRewardFloorsText 查看首通奖那一行的说明：列到开放的最高一档（5 / 10 / 15 层……）。
func towerRewardFloorsText(capFl int) string {
	var fl []string
	for _, f := range []int{5, 10, 15, 20, 25, 30} {
		if f <= capFl {
			fl = append(fl, fmt.Sprint(f))
		}
	}
	return strings.Join(fl, " / ") + " 层"
}

func (w *World) openHubTower(p, n *entity) {
	best := w.getTowerBest(p)
	capFl := eraTowerCap(w.getEra(p))
	next := min(capFl, best+1)
	nextName, nextLv, _, _ := towerStageInfo(next)
	refl := max(1, min(best, capFl))
	reName, reLv, _, _ := towerStageInfo(refl)
	r1 := psShopRow{name: "挑战" + nextName, act: psActDeal, info: fmt.Sprintf("第 %d 层（Lv%d），每 5 层首通发宠物+点券大奖\n五人试炼：建议叫分身凑满 5 人再挑战。", next, nextLv)}
	if best >= capFl && capFl < towerMaxFloor {
		r1.sealed, r1.state = true, "已达上限"
		r1.info = fmt.Sprintf("试炼之塔目前开放到第 %d 层，你已经全部通过。", capFl)
	}
	rows := []psShopRow{
		r1,
		{name: fmt.Sprintf("重刷第%d层", refl), act: psActDeal, info: fmt.Sprintf("%s（Lv%d）\n打过的层可以重刷练手（不重复给奖，不送石币）。", reName, reLv)},
		{name: "查看首通奖", act: psActDeal, info: "在聊天栏列出每 5 层首通奖励：\n" + towerRewardFloorsText(capFl) + "（点券+宠物池，不送石币）。"},
	}
	w.psPlainSend(p, n, psSeqHubTower, "试炼之塔", fmt.Sprintf("已通 %d 层　开放到第 %d 层\n每 5 层首通送宠物+点券，不送石币。", best, capFl), rows, nil)
}

func (w *World) handleHubTower(p, n *entity, idx int) {
	best := w.getTowerBest(p)
	capFl := eraTowerCap(w.getEra(p))
	switch idx {
	case towerRowNext:
		if best >= capFl && capFl < towerMaxFloor {
			w.sysMsg(p, fmt.Sprintf("【试炼之塔】目前开放到第 %d 层，你已经全部通过。", capFl), colorRed)
			return
		}
		fl := min(capFl, best+1)
		w.psOffer(p, func([]int) psDealPlan { return w.planTowerFloor(p, fl) })
	case towerRowRedo:
		fl := max(1, min(best, capFl))
		w.psOffer(p, func([]int) psDealPlan { return w.planTowerFloor(p, fl) })
	case towerRowReward:
		var parts []string // 只列开放到的层（超过封顶的层不提）
		for _, r := range []struct {
			fl  int
			ver string
		}{
			{5, "2.5"}, {10, "4.0"}, {15, "4.0"}, {20, "5.0"}, {25, "7.0"}, {30, "8.0"},
		} {
			if r.fl > capFl {
				continue
			}
			_, _, _, rw := towerStageInfo(r.fl)
			if pool := w.towerRewardPoolFor(p, r.fl); len(pool) > 0 {
				parts = append(parts, fmt.Sprintf("%d层(%s): %d点券 + 上等~超极品宠(%s)", r.fl, r.ver, rw.vouchers, towerPoolNames(pool)))
			} else if rw.petName != "" {
				parts = append(parts, fmt.Sprintf("%d层(%s): %s", r.fl, r.ver, rw.petName))
			}
		}
		w.sysMsg(p, "【试炼塔首通大奖（不送石币·宠均上等起）】"+strings.Join(parts, " ｜ "), colorYellow)
	}
}

// planTowerFloor 挑战 / 重刷第 fl 层的确认：不花东西，写清楚这一层的守卫、等级与奖励；按「是」才开战（startTowerFloor 开战前仍会再查）。
func (w *World) planTowerFloor(p *entity, fl int) psDealPlan {
	if msg := w.towerStartError(p, fl); msg != "" {
		return psDealFail(w, p, msg)
	}
	title, lv, eids, rw := towerStageInfo(fl)
	first := fl > w.getTowerBest(p)
	lines := []string{fmt.Sprintf("%s　守卫 %d 只，Lv%d", title, len(eids), lv)}
	if first {
		if fl >= 1 && fl <= len(towerFloors15) {
			if rw.vouchers > 0 || len(rw.petPool) > 0 {
				lines = append(lines, fmt.Sprintf("首通大奖：%d 点券 ＋ 宠物池随机 1 只（上等～超极品，不送石币）", rw.vouchers))
			} else {
				lines = append(lines, "本层为推进层（无奖励；每 5 层首通发宠物+点券大奖）")
			}
		} else {
			reward := fmt.Sprintf("首通奖励：%d 点券", towerFirstClearVoucher(rw.vouchers))
			if rw.petID > 0 {
				reward += fmt.Sprintf("、宠物【%s】", rw.petName)
			}
			lines = append(lines, reward)
		}
	} else {
		lines = append(lines, "重刷无奖励（不送石币），仅作练手与测阵。")
	}
	lines = append(lines, "不扣东西；建议叫分身凑满 5 人再挑战。")
	return psDealPlan{Deal: &psDeal{Key: "tower", Title: fmt.Sprintf("【试炼塔】第%d层", fl), Ask: fmt.Sprintf("确定要挑战第 %d 层吗？", fl), AskLines: lines,
		Exec: func() { w.startTowerFloor(p, fl) }}}
}
