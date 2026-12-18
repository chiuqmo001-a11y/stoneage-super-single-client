package world

import (
	"fmt"
	"strings"
	"time"
)

// pswin3_era.go：版本纪元导师名下的窗口（2026-11-28 用户定：窗口要改就全改，统一成原版道具店样式，见 impl_win1_1128.md《原版样式窗口做法》）。
//
//   导师主表（psSeqEraMain）三行：晋级（够格直接开战 / 条件达成直接晋级 / 条件不足灰掉写「条件不足」 / 通关后是「四圣兽专属骑乘」）、宠物融合、职业专精；
//     行的名称写项目，单位栏 / 价钱栏写奖励或费用，版本、条件、说明收进滑鼠停着时下面的说明区；纪元没到的行灰掉写「版本未到」。
//   宠物融合：点一下 →「你的宠物」清单挑客宠（出战宠是主宠；有融合蛋在培育时改进融合蛋清单）→ 确认窗（交出两只、花精华加石币手续费、得到融合蛋、无法撤回）。
//   融合蛋清单：四种营养剂（每次 5,000 石币，点一下直接喂）、孵化（先在确认窗看过花什么、得到什么）。
//   职业专精：三行，选一行直接换（免费、随时可改、不用确认），使用中的那行灰掉写「使用中」。
// 晋级条件没达到时以前会开一张「晋级条件」信息窗，现在那一行直接灰掉，条件写在说明区。

// eraHubRows 导师主表的三行（第 1 行晋级 / 骑乘、第 2 行宠物融合、第 3 行职业专精；序号与 eraHubClick 对得上）。
func (w *World) eraHubRows(p *entity) []psShopRow {
	era := w.getEra(p)
	def := getEraDef(era)
	var row1 psShopRow
	if era >= EraCleared {
		row1 = psShopRow{name: "四圣兽专属骑乘", act: psActEnter, unitTxt: "宠物", priceTxt: "1 只",
			info: "8.0 通关特典：青龙、白虎、朱雀、玄武四圣兽的骑乘证。\n交 1 只 1 转 Lv140 的本体换骑乘资格，不收钱。\n点一下进去挑。"}
	} else {
		nv := eraShortLabel(nextEra(era))
		rew := "+" + psComma(def.RewardV)
		switch {
		case def.GoalEv > 0 && w.eraGoalReady(p):
			row1 = psShopRow{name: "开启新纪元：" + getEraDef(nextEra(era)).Ver, act: psActDeal, unitTxt: "点券", priceTxt: rew,
				info: strings.Join([]string{"条件：完成「" + def.GoalName + "」", "现在：已完成，可以开启 " + nv, fmt.Sprintf("奖励：%s 点券；不花任何东西", psComma(def.RewardV))}, "\n")}
		case def.GoalEv > 0:
			row1 = psShopRow{name: "晋级：" + getEraDef(nextEra(era)).Ver, act: psActDeal, unitTxt: "点券", priceTxt: rew, sealed: true, state: psStateCond,
				info: strings.Join([]string{"要开启 " + nv + "，先完成「" + def.GoalName + "」", "现在：还没完成。完成后再来找我就能晋级", fmt.Sprintf("奖励：%s 点券", psComma(def.RewardV))}, "\n")}
		default:
			row1 = psShopRow{name: "晋级战：" + def.BossName, act: psActDeal, unitTxt: "点券", priceTxt: rew,
				info: strings.Join([]string{fmt.Sprintf("挑战 %s（Lv%d，共 %d 只）", def.BossName, def.BossLv, len(def.BossEIDs)),
					fmt.Sprintf("条件：人物 %d 转 %d 级以上；现在 %d 转 %d 级", def.NeedTrans, def.NeedLv, p.char.Trans, p.char.Level),
					fmt.Sprintf("赢了就晋级到 %s，奖励 %s 点券", nv, psComma(def.RewardV)), "建议用 ESC 的 5 人分身战术队迎战"}, "\n")}
			if p.char.Trans < def.NeedTrans || (p.char.Trans == def.NeedTrans && p.char.Level < def.NeedLv) {
				row1.sealed, row1.state = true, psStateCond
			}
		}
	}
	// 5.0 以后的项目纪元没到时照样列出，灰掉、写「版本未到」（用户 2026-11-28 定）
	fusion := psShopRow{name: "宠物融合", act: psActDeal, pay: &psCost{Essence: psFusionEssence},
		info: strings.Join([]string{"版本 5.0：出战宠当主宠，另挑一只客宠融合产蛋", "两只都消失；蛋喂营养剂才孵化。点一下先挑客宠", psFeeLine(0, psFusionEssence)}, "\n")}
	if egg := w.loadFusionEgg(p); egg.Active {
		fusion = psShopRow{name: "融合蛋培育中", act: psActEnter, unitTxt: "融合蛋", priceTxt: "培育中",
			info: fmt.Sprintf("你有一颗融合蛋（主宠 %s），已喂 %d/%d 次。\n点一下进去喂营养剂或孵化。", egg.MainName, egg.FeedCount, egg.FeedMax)}
	}
	if era < Era50 {
		fusion.sealed, fusion.state = true, psStateVer
		fusion.info += fmt.Sprintf("\n要推进到 %s 才能融合。", eraShortLabel(Era50))
	}
	job := psShopRow{name: "职业专精", act: psActEnter,
		info: strings.Join([]string{"版本 7.0。三选一：白狼勇士 / 追猎者 / 暗灵法师", "免费，随时可以改，属性立刻生效", "现在：" + jobSpecLabel(w.getJobSpec(p))}, "\n")}
	if era < Era70 {
		job.sealed, job.state = true, psStateVer
		job.info += fmt.Sprintf("\n要推进到 %s 才能选。", eraShortLabel(Era70))
	}
	return []psShopRow{row1, fusion, job}
}

// openEraHub 版本纪元导师（进门就是这张清单，只有「离开」）。
func (w *World) openEraHub(p, n *entity) {
	w.psPlainSend(p, n, psSeqEraMain, "版本纪元导师", eraShortLabel(w.getEra(p))+"\n晋级、宠物融合、职业专精。", w.eraHubRows(p), nil)
}

// eraHubClick 导师主表点了第 idx 行（锁住的行客户端点不了，服务端也不办；这里各函数仍会再查纪元）。
func (w *World) eraHubClick(p, n *entity, idx int) {
	switch idx {
	case 1:
		if w.getEra(p) >= EraCleared {
			w.openSacredFourRides(p, n)
		} else {
			w.startEraBossChallengeAt(p, n)
		}
	case 2:
		w.openEraFusion(p, n)
	case 3:
		if w.getEra(p) < Era70 {
			w.sysMsg(p, "【7.0 职业专精】尚未解锁！请先推进至 7.0《石头就业所》！", colorRed)
			return
		}
		w.openEraJob(p, n)
	}
}

// ---------------- 宠物融合 ----------------

// openEraFusion 点了「宠物融合」：有融合蛋在培育就进融合蛋清单；否则「你的宠物」清单挑客宠 → 确认窗。
func (w *World) openEraFusion(p, n *entity) {
	if w.getEra(p) < Era50 {
		w.sysMsg(p, "【5.0 宠物融合】尚未解锁！请先按版本顺序通关 3.0-4.0《伊甸·九大家族》，推进至 5.0《宠物进化史》后再来！", colorRed)
		return
	}
	if egg := w.loadFusionEgg(p); egg.Active {
		w.openFusionEggMenu(p, n, egg)
		return
	}
	w.psOffer(p, func(picks []int) psDealPlan { return w.planEraFusionPick(p, n, picks) })
}

// planEraFusionPick 融合：主宠 = 出战宠，客宠 = 宠物栏里非出战、非骑乘、没送信、不是守护兽的任一只（有好几只先挑，只有一只直接确认），
// 之后照 planEraFusion（花费、得到、两只都消失都在那里）。
func (w *World) planEraFusionPick(p, n *entity, picks []int) psDealPlan {
	if w.getEra(p) < Era50 {
		return psDealFail(w, p, "【5.0 宠物融合】需推进至 5.0《宠物进化史》解锁！")
	}
	if egg := w.loadFusionEgg(p); egg.Active {
		return psDealPlan{Fail: func() { w.openFusionEggMenu(p, n, egg) }}
	}
	bs := p.pets.Battle
	if bs < 0 || p.pets.Pets[bs] == nil {
		return psDealFail(w, p, "【5.0 宠物融合】请先将要作为【主宠】的宠物设为出战状态（原版 5.0 融合无等级限制）！")
	}
	mainPet := p.pets.Pets[bs]
	if ok, reason := isFusionEligibleParent(mainPet); !ok {
		return psDealFail(w, p, "【5.0 宠物融合】"+reason)
	}
	var cands []int
	for i, pt := range p.pets.Pets {
		if pt != nil && i != bs && i != p.pets.Ride && !pt.Away && !pt.Guard {
			cands = append(cands, i)
		}
	}
	if len(cands) == 0 {
		return psDealFail(w, p, "【5.0 宠物融合】宠物栏没有可作客宠的宠物（客宠需非出战、非骑乘）！")
	}
	s, pick, fail := w.psChooseSacrifice(p, picks, 0, cands, nil, "选要融合的客宠", "")
	if pick != nil {
		pick.Need = "非出战、非骑乘的宠物（主宠是出战的 " + mainPet.displayName() + "）"
	}
	if fail != nil || pick != nil {
		return psDealPlan{Pick: pick, Fail: fail}
	}
	return w.planEraFusion(p, n, bs, mainPet, s, p.pets.Pets[s])
}

// ---------------- 融合蛋 ----------------

const (
	fusionFeedCost     = 5000 // 每次喂营养剂的石币
	fusionFeedCooldown = 15   // 两次喂养之间隔几秒
)

var fusionStats = []struct{ name, tend string }{{"体力", "体"}, {"腕力", "攻"}, {"耐力", "防"}, {"敏捷", "敏"}}

// fusionEggRows 融合蛋清单：四种营养剂（第 1～4 行）、孵化（第 5 行）。
func (w *World) fusionEggRows(egg fusionEggState) []psShopRow {
	full := egg.FeedCount >= egg.FeedMax
	rows := make([]psShopRow, 0, 5)
	for i, st := range fusionStats {
		r := psShopRow{name: st.name + "营养剂", act: psActDeal, price: fusionFeedCost,
			info: strings.Join([]string{fmt.Sprintf("喂下后%s倾向 +1（已喂入 %d 次）", st.tend, egg.FeedBonus[i]), fmt.Sprintf("每次 %s 石币；喂满 %d 次才能孵化", psComma(fusionFeedCost), egg.FeedMax),
				fmt.Sprintf("每次喂养要隔 %d 秒", fusionFeedCooldown)}, "\n")}
		if full {
			r.sealed, r.state = true, "已喂满"
		}
		rows = append(rows, r)
	}
	ready := fmt.Sprintf("还要喂 %d 次", max(0, egg.FeedMax-egg.FeedCount))
	hatch := psShopRow{name: "孵化融合蛋", act: psActDeal,
		info: strings.Join([]string{egg.MainName + "：" + ready, "孵出 5.0 融合专属形态的宠物（要空 1 格宠物栏）", "免费"}, "\n")}
	if full {
		hatch.info = strings.Join([]string{egg.MainName + "：已成熟，可以孵化", "孵出 5.0 融合专属形态的宠物（要空 1 格宠物栏）", "免费"}, "\n")
	} else {
		hatch.sealed, hatch.state = true, "未成熟"
	}
	return append(rows, hatch)
}

// openFusionEggMenu 融合蛋清单（融合产蛋之后、或带着融合蛋来找导师时开）。
func (w *World) openFusionEggMenu(p, n *entity, egg fusionEggState) {
	w.psPlainSend(p, n, psSeqEraFusion2, "融合蛋："+egg.MainName, fmt.Sprintf("已喂 %d/%d 次，石币 %s。\n营养剂定向培养体、攻、防、敏。", egg.FeedCount, egg.FeedMax, psComma(p.char.Gold)),
		w.fusionEggRows(egg), nil)
}

// reopenFusionEgg 喂养、取消之后重开：蛋还在就是融合蛋清单，孵化之后回导师主表。
func (w *World) reopenFusionEgg(p, n *entity) {
	if egg := w.loadFusionEgg(p); egg.Active {
		w.openFusionEggMenu(p, n, egg)
		return
	}
	w.openEraHub(p, n)
}

// fusionEggClick 融合蛋清单点了第 idx 行：喂营养剂点一下直接成交（用户 2026-11-28：喂满要点十次，每次都确认太烦；
// 花多少、得到什么清单上已经写了），做不了的照旧出说明窗；孵化仍先出确认窗。
func (w *World) fusionEggClick(p, n *entity, idx int) {
	switch {
	case idx >= 1 && idx <= 4:
		plan := w.planFusionFeed(p, n, idx-1)
		if plan.Deal == nil {
			w.psOffer(p, func([]int) psDealPlan { return plan })
			return
		}
		plan.Deal.Exec()
		w.reopenFusionEgg(p, n)
	case idx == 5:
		w.psOffer(p, func([]int) psDealPlan { return w.planFusionHatch(p, n) })
	}
}

// planFusionFeed 喂一次营养剂：花 5,000 石币，某一项倾向 +1，喂满 10 次才能孵化。成交仍走 handleFusionEggAction（费用、存档、冷却都在那里再查一遍）。
func (w *World) planFusionFeed(p, n *entity, stat int) psDealPlan {
	egg := w.loadFusionEgg(p)
	if !egg.Active {
		return psDealFail(w, p, "【融合蛋】当前没有正在培育的融合蛋。")
	}
	if egg.FeedCount >= egg.FeedMax {
		return psDealFail(w, p, fmt.Sprintf("【融合蛋】已喂满 %d/%d 次，可直接点击「孵化融合蛋」！", egg.FeedCount, egg.FeedMax))
	}
	if egg.LastFeedUnix > 0 {
		if rem := int64(fusionFeedCooldown) - (time.Now().Unix() - egg.LastFeedUnix); rem > 0 {
			return psDealFail(w, p, fmt.Sprintf("【融合蛋】蛋宝宝正在吸收营养，请 %d 秒后再喂养！", rem))
		}
	}
	cost := psCost{Gold: fusionFeedCost}
	if msg := w.psPayProblem(p, cost, "喂养营养剂"); msg != "" {
		return psDealFail(w, p, msg)
	}
	st := fusionStats[stat]
	return psDealPlan{Deal: &psDeal{Key: "fusionfeed", Title: fmt.Sprintf("【融合蛋】喂%s营养剂", st.name), Ask: fmt.Sprintf("确定要喂「%s营养剂」吗？", st.name), Pay: cost,
		Get:   []string{fmt.Sprintf("%s倾向 +1（喂养 %d/%d → %d/%d 次）", st.tend, egg.FeedCount, egg.FeedMax, egg.FeedCount+1, egg.FeedMax)},
		Notes: []string{"喂满 10 次才能孵化"},
		Exec:  func() { w.handleFusionEggAction(p, n, stat+1) }}}
}

// planFusionHatch 孵化融合蛋：蛋成熟了才行，要空 1 格宠物栏；得到 5.0 融合专属形态的宠物（形态与成长随机）。
func (w *World) planFusionHatch(p, n *entity) psDealPlan {
	egg := w.loadFusionEgg(p)
	if !egg.Active {
		return psDealFail(w, p, "【融合蛋】当前没有正在培育的融合蛋。")
	}
	if egg.FeedCount < egg.FeedMax {
		return psDealFail(w, p, fmt.Sprintf("【融合蛋】尚未成熟（当前喂养 %d/%d 次），请继续喂养营养剂！", egg.FeedCount, egg.FeedMax))
	}
	if p.pets.freeCount() < 1 {
		return psDealFail(w, p, "【融合蛋】宠物栏已满，请先腾出 1 个空位再孵化！")
	}
	return psDealPlan{Deal: &psDeal{Key: "fusionhatch", Title: "【融合蛋】孵化", Ask: "确定要孵化融合蛋吗？", Pay: psCost{Pets: 1},
		Get:   []string{"5.0 融合专属形态的宠物 ×1（形态与成长随机）"},
		Notes: []string{fmt.Sprintf("%s 与 %s 融合出的蛋", egg.MainName, egg.SubName)},
		Exec:  func() { w.handleFusionEggAction(p, n, 5) }}}
}

// ---------------- 职业专精 ----------------

var eraJobs = []struct{ key, name, effect string }{
	{"wolf", "白狼勇士", "攻 +8%，会心 +5"},
	{"hunter", "追猎者", "敏 +8%，回避 +5"},
	{"mage", "暗灵法师", "血防 +8%，气 +50"},
}

// openEraJob 7.0 职业专精：三选一（免费、随时可改、不用确认），使用中的灰掉。
func (w *World) openEraJob(p, n *entity) {
	cur := w.getJobSpec(p)
	rows := make([]psShopRow, 0, len(eraJobs))
	for _, j := range eraJobs {
		r := psShopRow{name: j.name, act: psActDeal, info: strings.Join([]string{j.name + "：" + j.effect, "免费，随时可以改，属性立刻生效"}, "\n")}
		if cur == j.key {
			r.sealed, r.state = true, "使用中"
		}
		rows = append(rows, r)
	}
	w.psPlainSend(p, n, psSeqEraJob, "7.0 职业专精", "三选一，免费，随时可以改。\n选一个职业，属性立刻生效。", rows, nil)
}

// eraJobClick 职业清单点了第 idx 行。
func (w *World) eraJobClick(p, n *entity, idx int) {
	if idx < 1 || idx > len(eraJobs) {
		return
	}
	if w.getEra(p) < Era70 {
		w.sysMsg(p, "【7.0 职业专精】尚未解锁！请先推进至 7.0《石头就业所》！", colorRed)
		return
	}
	key := eraJobs[idx-1].key
	w.setJobSpec(p, key)
	w.sendStatus(p)
	w.saveProgress(p)
	w.sysMsg(p, fmt.Sprintf("【7.0 职业专精】已切换为【%s】，属性即刻生效！", jobSpecLabel(key)), colorYellow)
}
