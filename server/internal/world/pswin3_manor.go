package world

import (
	"fmt"
	"sort"
	"strings"
)

// pswin3_manor.go：家族庄园总管名下的原版道具店样式窗口（九大庄园重做版）。
//
//   总管主表（psSeqGuildMain）三行：庄园攻防与税收（x/9）、家族模拟成员战队（x/30）、经典单机生涯里程碑。
//   庄园总览（psSeqManorList）五行：尼斯四大庄园、伊甸五大庄园、本周防守战书、领取周一税收、庄园光环总览。
//   尼斯四座（psSeqManorNisi）/ 伊甸五座（psSeqManorEden）/ 防守战书（psSeqManorDefend）：点任意庄园进「战前备战页」。
//   战前备战（psSeqManorPrep）三行：亲自带队出战（第 X/3 场 5v5）、派 5 名最强族人代打并观战（限第 1 场）、查看守军情报。
//   家族模拟战队（psSeqClanRoster）与里程碑（psSeqHubMile）延续原版结构。

func manorInfo(lines ...string) string { return strings.Join(lines, "\n") }

// openGuildHub 家族庄园总管主表（第一层，只有「离开」）。
func (w *World) openGuildHub(p, n *entity) {
	era := w.getEra(p)
	st := w.syncManorWeek(p, false)
	manorN := st.ownedCount()
	clanN, _ := w.syncSimClanMembers(p, false)
	claimable := 0
	for _, m := range psMilestones {
		if !w.milestoneClaimed(p, m.id) && m.check(w, p) {
			claimable++
		}
	}
	rows := []psShopRow{
		{name: "庄园攻防与税收", act: psActEnter, unitTxt: "占领", priceTxt: fmt.Sprintf("%d/9", manorN),
			info: manorInfo("九大庄园 3 场 5v5 踢馆、守关与周一税收。", "全占 9 座时全部光环翻倍；点进去看详情。")},
		{name: "家族模拟成员战队", act: psActEnter, unitTxt: "族人", priceTxt: fmt.Sprintf("%d/%d", clanN, simClanMax),
			info: manorInfo("模拟族人名册、招新与练级。", "庄园第 1 场先锋赛可派 5 名族人代打观战。")},
		{name: "经典单机生涯里程碑", act: psActEnter, unitTxt: "可领", priceTxt: fmt.Sprintf("%d 项", claimable),
			info: manorInfo("达成里程碑可以领点券、神兽等奖励。", fmt.Sprintf("现在有 %d 项可以领。", claimable))},
	}
	w.psPlainSend(p, n, psSeqGuildMain, "家族庄园总管", getEraDef(era).Ver+"\n九大庄园、模拟族人、里程碑。", rows, nil)
}

func (w *World) guildHubClick(p, n *entity, idx int) {
	switch idx {
	case 1:
		w.openManorMenu(p, n)
	case 2:
		w.openClanRosterMenu(p, n)
	case 3:
		w.openHubMilestones(p, n)
	}
}

// ---------------- 九大庄园总览 ----------------

func (w *World) openManorMenu(p, n *entity) {
	st := w.syncManorWeek(p, false)
	curWeek := manorWeekID(w.now())
	owned := st.ownedCount()
	nisiOwned, edenOwned := 0, 0
	for i := 0; i < manorCount; i++ {
		if !st.Manors[i].Owned {
			continue
		}
		if i < manorNisiCount {
			nisiOwned++
		} else {
			edenOwned++
		}
	}
	sieges := st.activeSiegeIDs(curWeek)
	atkUsed := st.attacksUsed(curWeek)

	siegeUnit, siegePrice := "安宁", "0 封"
	siegeInfo := manorInfo("本周暂无敌对模拟家族来犯。", "已占庄园过保护期后，每周最多收到 3 封战书。")
	if len(sieges) > 0 {
		siegeUnit = "告急!"
		siegePrice = fmt.Sprintf("%d 封", len(sieges))
		siegeInfo = manorInfo(fmt.Sprintf("本周有 %d 座庄园收到敌对家族战书！", len(sieges)), "请于周日 24:00 前迎战，否则庄园易主。")
	}

	taxRow := psShopRow{name: "领取周一税收", act: psActDeal}
	if st.PendingVouchers > 0 || st.PendingEssence > 0 {
		taxRow.unitTxt = "待领"
		taxRow.priceTxt = fmt.Sprintf("+%d券", st.PendingVouchers)
		taxRow.info = manorInfo(
			fmt.Sprintf("待领周税：点券 +%d、宠物精华 +%d。", st.PendingVouchers, st.PendingEssence),
			"不设过期，一键全领（不花任何东西）。",
		)
	} else {
		taxRow.sealed, taxRow.state = true, "暂无"
		taxRow.unitTxt = "每周"
		taxRow.priceTxt = fmt.Sprintf("%d券", owned*manorWeeklyVouchers)
		taxRow.info = manorInfo(
			"每占 1 座庄园，周一 00:00 自动发 200 券 + 200 精华。",
			fmt.Sprintf("当前 %d/9 座，下周一预计发 %d 券 + %d 精华。", owned, owned*manorWeeklyVouchers, owned*manorWeeklyEssence),
		)
	}

	auraPrice := fmt.Sprintf("%d/9", owned)
	if owned == manorCount {
		auraPrice = "全×2"
	}
	rows := []psShopRow{
		{name: "尼斯四大庄园", act: psActEnter, unitTxt: "已占", priceTxt: fmt.Sprintf("%d/4", nisiOwned),
			info: manorInfo("萨姆吉尔、玛丽娜丝、加加、卡鲁它那。", "5转140+1转140宠三波 5v5，普通→上等→极品。")},
		{name: "伊甸五大庄园", act: psActEnter, unitTxt: "已占", priceTxt: fmt.Sprintf("%d/5", edenOwned),
			info: manorInfo("塔耳塔、尼克斯、弗烈顿、亚伊欧、伊甸园。", "高阶四属性与四圣兽阵，1转140宠普通→极品。")},
		{name: "本周防守战书", act: psActEnter, unitTxt: siegeUnit, priceTxt: siegePrice, info: siegeInfo},
		taxRow,
		{name: "庄园光环总览", act: psActDeal, unitTxt: "光环", priceTxt: auraPrice,
			info: manorInfo("在聊天栏列出九大庄园占领状况与全部光环。", "同时占满 9 座时所有专属光环翻倍！")},
	}
	head := fmt.Sprintf("已占 %d/9｜本周踢馆 %d/%d\n点分区挑庄园，每座 3 场 5v5。", owned, atkUsed, manorWeeklyAttackCap)
	w.psPlainSend(p, n, psSeqManorList, "九大庄园总览", head, rows, nil)
}

func (w *World) handleManorSelect(p, n *entity, idx int) {
	switch idx {
	case 1:
		w.openManorRegionMenu(p, n, false)
	case 2:
		w.openManorRegionMenu(p, n, true)
	case 3:
		w.openManorDefendList(p, n)
	case 4:
		w.claimManorTax(p)
	case 5:
		w.printManorAuraSummary(p)
	}
}

// ---------------- 尼斯四大 / 伊甸五大庄园列表 ----------------

func manorRowForSlot(st psManorState, m manorDef, curWeek int) psShopRow {
	ev := manorEvalStatus(st, m.ID, curWeek)
	row := psShopRow{name: m.Name, act: psActEnter}
	ownerLine := fmt.Sprintf("现庄主：【%s】", ev.RivalClan)
	if st.Manors[m.ID].Owned {
		ownerLine = "现庄主：我方家族（已占领）"
	}
	switch ev.Mode {
	case "defend":
		row.unitTxt = "告急!"
		row.priceTxt = fmt.Sprintf("%d/3场", ev.Round+1)
		ownerLine = fmt.Sprintf("来犯家族：【%s】（周日截止）", ev.RivalClan)
	case "owned_safe":
		row.unitTxt = "已占"
		row.priceTxt = "免战中"
	case "owned_idle":
		row.unitTxt = "已占"
		row.priceTxt = "安宁"
	case "attack":
		if ev.Round > 0 || ev.Fails > 0 {
			row.unitTxt = "续战"
			row.priceTxt = fmt.Sprintf("%d/3场", ev.Round+1)
		} else {
			row.unitTxt = "踢馆"
			row.priceTxt = fmt.Sprintf("%.2f起", m.Strengths[0])
		}
	case "locked_rival":
		row.unitTxt = "保护"
		row.priceTxt = "下下周"
	case "locked_attack":
		row.unitTxt = "冷却"
		row.priceTxt = "下周一"
	case "weekly_cap":
		row.unitTxt = "上限"
		row.priceTxt = "3/3满"
	}
	row.info = manorInfo(
		ownerLine,
		fmt.Sprintf("专属光环：%s（全 9 座：%s）", m.AuraDesc, m.DoubleDesc),
		fmt.Sprintf("流派：%s｜点进去备战或查看情报。", m.StyleName),
	)
	return row
}

func (w *World) openManorRegionMenu(p, n *entity, isEden bool) {
	st := w.syncManorWeek(p, false)
	curWeek := manorWeekID(w.now())
	start, end := 0, manorNisiCount
	seq := psSeqManorNisi
	title := "尼斯四大庄园"
	if isEden {
		start, end = manorNisiCount, manorCount
		seq = psSeqManorEden
		title = "伊甸五大庄园"
	}
	rows := make([]psShopRow, 0, end-start)
	owned := 0
	for i := start; i < end; i++ {
		if st.Manors[i].Owned {
			owned++
		}
		rows = append(rows, manorRowForSlot(st, classicManors[i], curWeek))
	}
	head := fmt.Sprintf("本区已占 %d/%d｜本周踢馆 %d/%d\n点一座庄园进入战前备战页。",
		owned, end-start, st.attacksUsed(curWeek), manorWeeklyAttackCap)
	w.psPlainSend(p, n, seq, title, head, rows, nil)
}

func (w *World) handleManorRegionSelect(p, n *entity, isEden bool, idx int) {
	start, end := 0, manorNisiCount
	backSeq := psSeqManorNisi
	if isEden {
		start, end = manorNisiCount, manorCount
		backSeq = psSeqManorEden
	}
	manorID := start + idx - 1
	if manorID < start || manorID >= end {
		return
	}
	w.openManorPrep(p, n, manorID, backSeq)
}

// ---------------- 本周防守战书 ----------------

func (w *World) openManorDefendList(p, n *entity) {
	st := w.syncManorWeek(p, false)
	curWeek := manorWeekID(w.now())
	sieges := st.activeSiegeIDs(curWeek)
	rows := make([]psShopRow, 0, max(1, len(sieges)))
	if len(sieges) == 0 {
		rows = append(rows, psShopRow{
			name: "本周暂无战书", act: psActDeal, sealed: true, state: "安宁", blank: true,
			info: manorInfo("本周没有敌对模拟家族向你发起挑战。", "已占庄园过保护期后，每周最多随机来 3 封战书。"),
		})
	} else {
		for _, id := range sieges {
			rows = append(rows, manorRowForSlot(st, classicManors[id], curWeek))
		}
	}
	head := fmt.Sprintf("本周告急 %d 封｜累计守胜 %d 场\n点告急庄园迎战，周日 24:00 截止。", len(sieges), st.DefenseWins)
	w.psPlainSend(p, n, psSeqManorDefend, "本周防守战书", head, rows, nil)
}

func (w *World) handleManorDefendSelect(p, n *entity, idx int) {
	st := w.syncManorWeek(p, false)
	curWeek := manorWeekID(w.now())
	sieges := st.activeSiegeIDs(curWeek)
	if idx < 1 || idx > len(sieges) {
		return
	}
	w.openManorPrep(p, n, sieges[idx-1], psSeqManorDefend)
}

// ---------------- 庄园战前备战页 ----------------

func (w *World) openManorPrep(p, n *entity, manorID, backSeq int) {
	if manorID < 0 || manorID >= manorCount {
		manorID = 0
	}
	if backSeq == 0 {
		if manorID < manorNisiCount {
			backSeq = psSeqManorNisi
		} else {
			backSeq = psSeqManorEden
		}
	}
	p.manorPrepID = manorID
	p.manorPrepBack = backSeq

	st := w.syncManorWeek(p, false)
	curWeek := manorWeekID(w.now())
	ev := manorEvalStatus(st, manorID, curWeek)
	m := classicManors[manorID]

	var head string
	if ev.CanFight {
		modeTxt := "踢馆"
		if ev.IsDefense {
			modeTxt = "守关"
		}
		head = fmt.Sprintf("%s第%d/3场｜机会 %d/2\n对手：%s",
			modeTxt, ev.Round+1, manorChancesPerMatch-ev.Fails, ev.RivalClan)
	} else if st.Manors[manorID].Owned {
		head = fmt.Sprintf("我方已占领｜%s\n光环：%s", m.StyleName, m.AuraDesc)
	} else {
		head = fmt.Sprintf("庄主：%s\n光环：%s", ev.RivalClan, m.AuraDesc)
	}

	fightRow := psShopRow{act: psActDeal}
	if ev.CanFight {
		fightRow.name = fmt.Sprintf("亲自出战·第%d场", ev.Round+1)
		fightRow.unitTxt = "5v5"
		fightRow.priceTxt = fmt.Sprintf("强%.2f", m.Strengths[ev.Round])
		fightRow.info = manorInfo(
			fmt.Sprintf("亲自带队出战第 %d/3 场（%s），3 场全胜即决出归属。", ev.Round+1, manorRoundNames[ev.Round]),
			fmt.Sprintf("本轮剩余机会 %d/2，场间可回城补状态与换配装。", manorChancesPerMatch-ev.Fails),
		)
	} else {
		fightRow.name = "当前不可开战"
		fightRow.sealed, fightRow.state, fightRow.blank = true, "锁定", true
		fightRow.info = manorInfo(ev.Reason, fmt.Sprintf("专属光环：%s（全 9 座：%s）", m.AuraDesc, m.DoubleDesc))
	}

	clanRow := psShopRow{name: "派5名族人代打观战", act: psActDeal}
	if ev.CanDelegate {
		clanRow.unitTxt = "先锋"
		clanRow.priceTxt = "观战"
		clanRow.info = manorInfo(
			"派 5 名最强模拟族人代打第 1 场 5v5，你实时观战。",
			"点右下角「离开观战」会立刻快进结算，绝不卡死。",
			"赢则直接进第 2 场并涨族人等级；输扣 1 次机会。",
		)
	} else {
		clanRow.sealed, clanRow.state, clanRow.blank = true, "限第1场", true
		clanRow.info = manorInfo(
			"仅第 1 场先锋赛可派模拟族人代打并观战。",
			"第 2、3 场需族长亲自挂帅出战；未开战状态不可用。",
		)
	}

	intelRow := psShopRow{
		name: "查看守军与光环情报", act: psActDeal, blank: true,
		info: manorInfo(
			fmt.Sprintf("流派：%s（强度 %.2f→%.2f→%.2f）", m.StyleName, m.Strengths[0], m.Strengths[1], m.Strengths[2]),
			fmt.Sprintf("光环：%s｜全 9 座：%s", m.AuraDesc, m.DoubleDesc),
		),
	}

	w.psPlainSend(p, n, psSeqManorPrep, m.Name, head, []psShopRow{fightRow, clanRow, intelRow}, nil)
}

func (w *World) handleManorPrepSelect(p, n *entity, idx int) {
	manorID := p.manorPrepID
	if manorID < 0 || manorID >= manorCount {
		manorID = 0
	}
	switch idx {
	case 1:
		w.startManorPersonalBattle(p, manorID)
	case 2:
		w.startManorClanWatchBattle(p, manorID)
	case 3:
		st := w.syncManorWeek(p, false)
		curWeek := manorWeekID(w.now())
		ev := manorEvalStatus(st, manorID, curWeek)
		m := classicManors[manorID]
		w.sysMsg(p, fmt.Sprintf("【%s情报】流派：%s｜阵容：%s｜3场强度：%.2f(先锋) → %.2f(精锐) → %.2f(王牌)｜单座光环：%s（全9座：%s）｜当前对手：%s",
			m.Name, m.StyleName, m.StyleBrief, m.Strengths[0], m.Strengths[1], m.Strengths[2], m.AuraDesc, m.DoubleDesc, ev.RivalClan), colorYellow)
	}
}

func (w *World) reopenManorPrep(p, n *entity) {
	w.openManorPrep(p, n, p.manorPrepID, p.manorPrepBack)
}

func (w *World) backFromManorPrep(p, n *entity) {
	switch p.manorPrepBack {
	case psSeqManorDefend:
		w.openManorDefendList(p, n)
	case psSeqManorEden:
		w.openManorRegionMenu(p, n, true)
	default:
		w.openManorRegionMenu(p, n, false)
	}
}

// ---------------- 家族模拟战队 ----------------

func (w *World) openClanRosterMenu(p, n *entity) {
	cnt, _ := w.syncSimClanMembers(p, false)
	st := w.loadClanState(p)
	list := append([]simClanMember(nil), st.Members...)
	sort.Slice(list, func(i, j int) bool { return list[i].Level > list[j].Level })
	rows := make([]psShopRow, 0, 6)
	for i, m := range list {
		if i >= 4 {
			break
		}
		rows = append(rows, psShopRow{name: m.Name, act: psActDeal, unitTxt: cloneRoleLabel(m.Role), priceTxt: fmt.Sprintf("Lv%d", m.Level),
			info: manorInfo(fmt.Sprintf("%s：Lv%d，定位 %s，主战宠 %s（Lv%d）", m.Name, m.Level, cloneRoleLabel(m.Role), m.PetName, m.PetLevel),
				fmt.Sprintf("个人声望 %d，先锋胜 %d 场", m.Fame/100, m.Wins), "庄园第 1 场先锋赛可派最强 5 人代打观战")})
	}
	rows = append(rows,
		psShopRow{name: "立即招新并同步族人练级", act: psActDeal, unitTxt: "招新", priceTxt: fmt.Sprintf("%d/%d 人", cnt, simClanMax),
			info: manorInfo("招新，并让全体族人同步练级。", "声望高、庄园多、版本高会吸引更多高手；免费。")},
		psShopRow{name: "打印完整家族成员名单", act: psActDeal, blank: true, info: manorInfo("在聊天栏列出全部模拟族人。")})
	w.psPlainSend(p, n, psSeqClanRoster, "家族模拟战队", fmt.Sprintf("%d/%d 人。先锋赛可派最强 5 人代打观战。\n点一位成员看详情，或招新、打印名单。", cnt, simClanMax), rows, nil)
}

// ---------------- 里程碑 ----------------

func (w *World) openHubMilestones(p, n *entity) {
	rows := make([]psShopRow, 0, len(psMilestones))
	for _, m := range psMilestones {
		name, cond := psSplitNote(m.label)
		extra := ""
		if m.petID > 0 {
			extra += " ＋ 终极神兽"
		}
		if m.giveEq {
			extra += " ＋ 宠物装备"
		}
		r := psShopRow{name: name, act: psActDeal, unitTxt: "点券", priceTxt: "+" + psComma(m.vouchers), hide: eraBeyondCap(milestoneMinEra(m.id)),
			info: manorInfo("条件："+cond, fmt.Sprintf("奖励：%s 点券%s", psComma(m.vouchers), extra), "领奖不花东西；每项只能领一次。")}
		switch {
		case w.milestoneClaimed(p, m.id):
			r.sealed, r.state = true, "已领取"
		case !m.check(w, p):
			r.sealed, r.state = true, psStateCond
		}
		rows = append(rows, r)
	}
	w.psPlainSend(p, n, psSeqHubMile, "经典单机生涯里程碑", "达成里程碑可以领点券、神兽等奖励。\n点一项领取（不花东西）。", rows, nil)
}
