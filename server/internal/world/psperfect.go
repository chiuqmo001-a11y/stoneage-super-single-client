package world

import (
	"context"
	"fmt"
	"strconv"
)

// psperfect.go：极品人卡（用户 2026-11-30 定）：中级点券商城卖，3000 点券，要人物 5 转 Lv140。
// 是一件背包道具（单机自加道具 29940），双击使用，先出确认窗；用了之后体腕耐敏全部归零，点数都变成潜能点，由玩家自己加。
//
// 极品人满点 = 625 = 178 + 417 + 30（设计红线「极品人定稿」；公式见 transStatus）：
//
//	178  每一转做完 8 个必做任务、最后一次（4 转变 5 转）140 级转生，5 转后的初始四项与转生送的点数
//	417  1 级练到 140 级（每级 3 点）
//	30   英雄的祝福（0 转到 5 转各 5 个）
//
// 给多少点（用户定）：这一转的英雄的祝福已经吃了就给 625，没吃给 620（留着那 5 点等他去吃）；吃了几个就多给几点。
// 「这一转吃了几个」没有单独的记录，照任务流程推：萨姆吉尔任务（事件 63）这一转做完了，才拿得到勾玉去换祝福（一块换一个，共 5 个）；
// 5 减去还在背包里的勾玉和还没吃的祝福，就是已经吃掉的。事件 63 没做完算 0 个。
//
// 用了之后另外记三件事：
//   - 英雄的祝福累计至少记到 25 + 这一转吃掉的个数（之后再吃的照常累计到 30）；
//   - 转生累计（CHAR_TRANSEQUATION）里前五转的任务项、等级项补到拿满（100、650），以后第 6 转照极品人算；
//   - 这个人物用过卡（ps_perfect:<角色>）：用过卡的人物在 5 转这一转点数到了 625 就不能再吃英雄的祝福（useItem2 挡住，道具不扣），
//     免得从别处拿回来的祝福把点数吃过满点。没用过卡的人物照旧。
const (
	perfectTotal    = 625
	perfectTrans    = 5
	perfectLevel    = 140
	perfectCost     = 3000
	perfectName     = "极品人卡"
	perfectItem     = 29940 // 单机自加道具号段（见 psshopitems.go）
	perfectBaseItem = 2753  // 外观借原版「猜谜专家的会员证」的图
	perfectUseFunc  = "ITEM_PSPerfect"
	perfectKVFmt    = "ps_perfect:%d" // 用过极品人卡的人物记 "1"
	samugiruEvent   = 63              // 萨姆吉尔任务做完（之后拿勾玉找小女孩换英雄的祝福）
	magatamaFirst   = 18538           // 萨姆吉尔的勾玉 18538..18542
	magatamaLast    = 18542
)

// registerPerfectItem 登记极品人卡的道具定义（照原版道具复制、改名改说明）。
func (w *World) registerPerfectItem() {
	if w.game == nil || w.game.Items == nil || w.game.Items[perfectItem] != nil {
		return
	}
	base := w.game.Items[perfectBaseItem]
	if base == nil {
		return
	}
	cp := *base
	cp.ID = perfectItem
	cp.Name, cp.SecretName = perfectName, perfectName
	cp.Memo = "人物 5 转 Lv140 才能用。体腕耐敏归零，点数补到极品人满点，自己重新加。不能卖店。"
	cp.UseFunc = perfectUseFunc // 只要不是空的，客户端就让它双击使用；实际处理在 ItemUse 一开头（tryUsePerfectCard）
	cp.Argument = ""
	cp.Target = 0
	cp.Field = 2 // 只在地图上用
	cp.MaxPile = 1
	cp.Cost = 0
	cp.VanishDrop, cp.DropAtLogout = false, false
	cp.CanPetMail = true // 能放寄放处
	cp.CanMergeFrom, cp.CanMergeTo = false, false
	cp.Ings = nil
	w.game.Items[perfectItem] = &cp
}

// perfectHave 人物现在的点数：体腕耐敏加还没分配的潜能点。
func perfectHave(p *entity) int {
	c := &p.char
	return c.Vital + c.Str + c.Tgh + c.Dex + c.Points
}

// perfectEaten 这一转已经吃掉几个英雄的祝福（0..5，推算办法见文件开头）。
func perfectEaten(p *entity) int {
	if !p.eventDone(samugiruEvent) {
		return 0
	}
	left := 0
	for _, it := range p.inv {
		if it != nil && (it.ID == blessingItem || it.ID >= magatamaFirst && it.ID <= magatamaLast) {
			left += it.count()
		}
	}
	return max(0, 5-left)
}

// perfectTarget 用卡之后的点数：这一转的祝福吃完了 625，一个没吃 620。
func perfectTarget(p *entity) int { return perfectTotal - 5 + perfectEaten(p) }

// perfectProblem 现在不能用极品人卡的原因（空 = 能用）。
func perfectProblem(p *entity) string {
	switch c := &p.char; {
	case c.Trans != perfectTrans || c.Level < perfectLevel:
		return fmt.Sprintf("要人物 %d 转 Lv%d，你现在 %d 转 Lv%d。", perfectTrans, perfectLevel, c.Trans, c.Level)
	case perfectHave(p) >= perfectTarget(p):
		return fmt.Sprintf("你已经有 %d 点，用了也不会多。", perfectHave(p))
	}
	return ""
}

// ---------------- 买（中级点券商城，先预览再确认） ----------------

// perfectRow 中级点券商城里极品人卡那一行：条件不到、点数已经够了都锁住（成交时 planBuyPerfect 仍会查）。
func (w *World) perfectRow(p *entity) psShopRow {
	r := psShopRow{name: perfectName, itemID: perfectItem, price: perfectCost, cur: "券", act: psActDeal}
	what := "用后体腕耐敏归零，自己重新加点。"
	if msg := perfectProblem(p); msg != "" {
		r.sealed = true
		r.info = psInfo(w.psVerLine(p, Era25), msg, what)
		return r
	}
	r.info = psInfo(w.psVerLine(p, Era25), what, fmt.Sprintf("你现在 %d 点，用后 %d 点。", perfectHave(p), perfectTarget(p)))
	return r
}

func (w *World) psBuyPerfect(p *entity) {
	w.psOffer(p, func([]int) psDealPlan { return w.planBuyPerfect(p) })
}

func (w *World) planBuyPerfect(p *entity) psDealPlan {
	if msg := perfectProblem(p); msg != "" {
		return psDealFail(w, p, "【"+perfectName+"】"+msg)
	}
	def := w.game.Items[perfectItem]
	if def == nil {
		return psDealFail(w, p, "该商品暂不可用。")
	}
	cost := psCost{Voucher: perfectCost, Items: 1}
	if msg := w.psPayProblem(p, cost, "购买【"+perfectName+"】"); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "perfectcard", Title: "【" + perfectName + "】", Ask: "确定要买吗？", Pay: cost,
		Get:   []string{perfectName + "×1（放进背包）"},
		Notes: []string{"双击使用：体腕耐敏归零，自己重新加点", fmt.Sprintf("你现在 %d 点，用后 %d 点", perfectHave(p), perfectTarget(p))},
		Exec: func() {
			if w.addItem(p.inv, w.newItem(def)) < 0 {
				w.sysMsg(p, "道具栏已满，请先留出 1 格空位！", colorRed)
				return
			}
			fee := w.psPay(p, cost)
			w.itemsChanged(p)
			w.sysMsg(p, fmt.Sprintf("买到【%s】（消耗 %d 券 + %d 石币，剩余 %d 点券）。双击使用。", perfectName, cost.Voucher, fee, w.getVouchers(p)), colorYellow)
		}}}
}

// ---------------- 用（背包里双击，先预览再确认） ----------------

// tryUsePerfectCard 双击极品人卡：条件不到、点数已经够了都不消耗并说明；否则出确认窗，确定后才生效。
func (w *World) tryUsePerfectCard(e *entity, slot int) bool {
	it := e.inv[slot]
	if it == nil || it.ID != perfectItem {
		return false
	}
	if !w.PrivateServer {
		w.sysMsg(e, "什麽也没有发生。", colorWhite)
		return true
	}
	e.psLastWin = nil // 从背包用的，不接在哪张 NPC 窗口后面（取消就直接关掉）
	w.psOffer(e, func([]int) psDealPlan { return w.planUsePerfect(e, slot) })
	return true
}

func (w *World) planUsePerfect(p *entity, slot int) psDealPlan {
	if it := p.inv[slot]; it == nil || it.ID != perfectItem {
		return psDealFail(w, p, "【"+perfectName+"】卡不在原来那一格了，请重新双击。")
	}
	if msg := perfectProblem(p); msg != "" {
		return psDealFail(w, p, "【"+perfectName+"】"+msg+"（卡没有用掉）")
	}
	c := &p.char
	eaten, target := perfectEaten(p), perfectTarget(p)
	note := "这一转的英雄的祝福还没吃，先给 620 点，吃完是 625 点"
	switch {
	case eaten >= 5:
		note = "这一转的英雄的祝福已经吃了，给满 625 点"
	case eaten > 0:
		note = fmt.Sprintf("这一转的英雄的祝福吃了 %d 个，剩下的吃完是 625 点", eaten)
	}
	return psDealPlan{Deal: &psDeal{Key: "perfectuse", Title: "【" + perfectName + "】", Ask: "确定要用吗？",
		Give:  []string{perfectName + "×1"},
		Get:   []string{fmt.Sprintf("体腕耐敏归零，潜能点变成 %d 点", target), "血、气回满"},
		Notes: []string{fmt.Sprintf("现在：体%d 腕%d 耐%d 敏%d，潜能点 %d，合计 %d", c.Vital, c.Str, c.Tgh, c.Dex, c.Points, perfectHave(p)), note},
		Exec: func() {
			w.useUp(p, slot)
			c.Vital, c.Str, c.Tgh, c.Dex = 0, 0, 0, 0
			c.Points = target
			tQuest := max((c.TransEq>>16)&0xFFFF, perfectTrans*transQuestFull)
			tLevel := max(c.TransEq&0xFFFF, perfectTrans*130)
			c.TransEq = tQuest<<16 + tLevel
			if bank := blessingCap - 5 + eaten; w.transBlessBanked(p) < bank {
				_ = w.db.PutKV(context.Background(), fmt.Sprintf(blessingKVFmt, c.ID), strconv.Itoa(bank))
			}
			_ = w.db.PutKV(context.Background(), fmt.Sprintf(perfectKVFmt, c.ID), "1")
			maxHP, maxMP := w.maxHPMP(p)
			c.HP, c.MP = maxHP, maxMP
			w.itemsChanged(p)
			w.sysMsg(p, fmt.Sprintf("【%s】体腕耐敏已归零，你有 %d 点潜能点，请自己加点。", perfectName, target), colorYellow)
		}}}
}

// blessingFull 用过极品人卡、还在 5 转这一转、点数已经到满点的人物：再吃英雄的祝福会超过极品人满点，useItem2 挡住不让吃。
// 第 6 转以后照旧能吃；没用过卡的人物不受影响。
func (w *World) blessingFull(p *entity) bool {
	if !w.PrivateServer || p.isClone || p.char.Trans != perfectTrans || perfectHave(p) < perfectTotal {
		return false
	}
	v, err := w.db.GetKV(context.Background(), fmt.Sprintf(perfectKVFmt, p.char.ID))
	return err == nil && v == "1"
}
