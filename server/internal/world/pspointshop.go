package world

import (
	"fmt"
	"strings"
)

// pspointshop.go：点券商城（中级、高级）、声望↔点券、合成素材行商第一层的清单（2026-11-28 用户定：窗口要改就全改，统一成原版道具店样式）。
//
// 做法见 psshopwin.go / psplainask.go 开头：每行 名称｜货币单位｜价钱，名称栏只写东西本身的名字；
// 其余（版本、条件、数据……）收进滑鼠停着时下面的说明区，说明区第一行统一是版本行「版本 X，已达到。」/「版本 X，未达到。」（psVerLine）；
// 宠物行（点券商城的宠物、玛蕾菲雅专柜）说明区只有版本行，蛋再加「打开后随机：……」，觉醒、骑乘证再加要交什么宠物；
// 所有行都是终点的清单，分类并成分页（每一类从新的一页开始，页头写这一页是什么，psShopSec）；
// 点一行（psActDeal）→（要交宠物时）「你的宠物」清单 → 确认窗「确定要……吗？是 / 否」；锁住的行灰字，版本没到的原因就是版本行，其他原因（已拥有 / 条件不足）写在说明区第二行。
// 成交一律走原来的购买函数（handleRideCertV2、handleTableADinoMech、psBuyPetEgg……）与 psOffer 的 plan，价钱、手续费、条件一个没动。

// psStateVer 锁住行的原因（名称后括号里的字）。
const (
	psStateVer  = "版本未到"
	psStateCond = "条件不足"
)

// psFeeLine 说明区写手续费的一句。
func psFeeLine(vouchers, essence int) string {
	return fmt.Sprintf("另收 %s 石币手续费", psComma(psFeeGold(vouchers, essence)))
}

// tableAPetSec 高级点券商城里「直接换一只宠」的一节（经典骑宠 / 暴龙、机械、人龙、火鸡）。
func (w *World) tableAPetSec(p *entity, title, msg string, list []tableADirectPet, buy func(w *World, p *entity, i int)) psShopSec {
	rows := make([]psShopRow, 0, len(list))
	for _, it := range list {
		r := psShopRow{name: it.Name, price: it.CostV, cur: "券", act: psActDeal, info: w.psVerLine(p, it.MinEra)}
		r.sealed = w.getEra(p) < it.MinEra
		r.hide = eraBeyondCap(it.MinEra)
		rows = append(rows, r)
	}
	return psShopSec{title: title, msg: msg, rows: rows, buy: buy}
}

// psEggRow 高级点券商城里一颗蛋的一行：纪元没到、人物转数等级不够都锁住（成交时 planBuyPetEgg 仍会查）。
// 说明区：版本行；人物条件没到时第二行写原因；再是「打开后随机：甲、乙、丙」与人物条件（有的话）。
func (w *World) psEggRow(p *entity, d psPetEggDef) psShopRow {
	names := make([]string, 0, len(d.Pets))
	for _, pt := range d.Pets {
		names = append(names, pt.Name)
	}
	r := psShopRow{name: d.Name, price: d.CostV, cur: "券", act: psActDeal, hide: eraBeyondCap(d.MinEra)}
	lines := []string{w.psVerLine(p, d.MinEra)}
	cond := ""
	if d.ReqTrans > 0 {
		cond = fmt.Sprintf("要人物 %d 转 Lv%d 以上。", d.ReqTrans, d.ReqLv)
	}
	switch {
	case w.getEra(p) < d.MinEra:
		r.sealed = true
		lines = append(lines, "打开后随机："+strings.Join(names, "、"), cond)
	case d.ReqTrans > 0 && (p.char.Trans < d.ReqTrans || p.char.Level < d.ReqLv):
		r.sealed = true
		lines = append(lines, fmt.Sprintf("要人物 %d 转 Lv%d 以上，你现在 %d 转 Lv%d。", d.ReqTrans, d.ReqLv, p.char.Trans, p.char.Level), "打开后随机："+strings.Join(names, "、"))
	default:
		lines = append(lines, "打开后随机："+strings.Join(names, "、"), cond)
	}
	r.info = psInfo(lines...)
	return r
}

// exShopSecs 高级点券商城：按版本从早到晚、便宜到贵，每一类一页（年兽、四圣兽、魔兽只卖蛋）。
func (w *World) exShopSecs(p, n *entity) []psShopSec {
	pre := n.name + "："
	era := w.getEra(p)
	var secs []psShopSec
	secs = append(secs, w.tableAPetSec(p, pre+"经典骑宠 / 任务宠", "原版没有 1 级野抓的经典骑宠、任务宠。\n点券买，另收石币手续费。", tableAUtilityPets,
		func(w *World, p *entity, i int) { w.handleTableAUtility(p, nil, 0, i) }))
	secs = append(secs, w.tableAPetSec(p, pre+"暴龙、机械、人龙、火鸡", "暴龙、机械、人龙、火鸡系宠物。\n点券买，另收石币手续费。", tableADinoMech,
		func(w *World, p *entity, i int) { w.handleTableADinoMech(p, i) }))
	eggs := make([]psShopRow, 0, len(psZodiacEggs))
	for _, d := range psZodiacEggs {
		eggs = append(eggs, w.psEggRow(p, d))
	}
	secs = append(secs, psShopSec{title: pre + "年兽之蛋", msg: "年兽的蛋，每种一颗，打开后颜色随机。\n点券买，另收石币手续费。", rows: eggs,
		buy: func(w *World, p *entity, i int) { w.handleZodiacEggPick(p, i) }})
	sacredTitle := "四圣兽之蛋、魔兽之蛋"
	if eraBeyondCap(psMagicEgg.MinEra) { // 魔兽之蛋不出现，页头也不提
		sacredTitle = "四圣兽之蛋"
	}
	secs = append(secs, psShopSec{title: pre + sacredTitle, msg: "只卖蛋；打开后在蛋里的宠物中等机率随机。\n点券买，另收石币手续费。",
		rows: []psShopRow{w.psEggRow(p, psSacredEgg), w.psEggRow(p, psMagicEgg)},
		buy: func(w *World, p *entity, i int) {
			if i == 1 {
				w.psBuyPetEgg(p, psSacredEgg)
			} else {
				w.psBuyPetEgg(p, psMagicEgg)
			}
		}})
	// 人龙觉醒：五色 2D（3.0）与帖伊诺斯（7.0）；都要交宠物。说明区：版本行 + 要交什么宠物的条件
	awake := make([]psShopRow, 0, len(tableA2DRecipes)+1)
	for _, rc := range tableA2DRecipes {
		r := psShopRow{name: rc.Name, price: tableA2DCostV, cur: "券", act: psActDeal, sealed: era < Era30, hide: eraBeyondCap(Era30)}
		r.info = psInfo(w.psVerLine(p, Era30),
			fmt.Sprintf("交 2 只 Lv%d+ 的%s（主祭 %d 转、成长 %.2f+）", tableA2DDragonLv, rc.SrcName, tableA2DMainTrans, tableA2DMainGrow),
			fmt.Sprintf("副祭成长 %.2f+；再交 1 只 Lv%d 成长 %.2f+ 的玛蕾菲雅", tableA2DSubGrow, tableA2DMMLv, tableA2DMMGrow))
		awake = append(awake, r)
	}
	mech := psShopRow{name: "帖伊诺斯觉醒", act: psActDeal, pay: &psCost{Voucher: mechDragonCostV, Essence: mechDragonCostE}, sealed: era < Era70, hide: eraBeyondCap(Era70),
		info: psInfo(w.psVerLine(p, Era70), "交 1 只 1 转 Lv140 的五色 2D 人龙，觉醒成机械人龙")}
	awake = append(awake, mech)
	secs = append(secs, psShopSec{title: pre + "人龙觉醒", msg: "交出宠物觉醒；先挑要交的宠物，再确认。", rows: awake,
		buy: func(w *World, p *entity, i int) {
			if i <= len(tableA2DRecipes) {
				w.handleTableA2D(p, i)
			} else {
				w.psExchangeMechDragon(p)
			}
		}})
	return secs
}

// openTableAExchangeMain 高级点券商城（进门就是第一页）。
func (w *World) openTableAExchangeMain(p, n *entity) {
	w.psPlainMulti(p, n, psSeqExMain, n.name, w.exShopSecs(p, n))
}

// handleTableA2D 3.0 五色 2D 人龙觉醒：第 idx 种（从 1 起）。
func (w *World) handleTableA2D(p *entity, idx int) {
	if w.getEra(p) < Era30 {
		w.sysMsg(p, "【版本门禁】需推进至 3.0-4.0《伊甸·九大家族》方可开启二代人龙觉醒！", colorRed) // 3.0-4.0 在封顶以内，照旧提示
		return
	}
	if idx < 1 || idx > len(tableA2DRecipes) {
		return
	}
	w.psExchange2DDragonV2(p, tableA2DRecipes[idx-1])
}

// ---------------- 骑乘证 ----------------

// rideCertRows 骑乘证清单的各行：名称「左迪洛斯骑乘证」，单位「宠物」、价钱「1 只」（不收钱，要交 1 只 1 转 140 的本体）；已拥有、版本没到、人物转数不够都锁住。
func (w *World) rideCertRows(p *entity) []psShopRow {
	rows := make([]psShopRow, 0, len(psAllRideCertsV2))
	for _, r := range psAllRideCertsV2 {
		row := psShopRow{name: r.Name + "骑乘证", act: psActDeal, unitTxt: "宠物", priceTxt: "1 只", hide: eraBeyondCap(r.MinEra)}
		ver := w.psVerLine(p, r.MinEra)
		give := fmt.Sprintf("交 1 只 1 转 Lv140 的%s。", r.Name)
		cond := ""
		if r.ReqTrans > 0 {
			cond = fmt.Sprintf("人物要 %d 转以上。", r.ReqTrans)
		}
		switch {
		case p.pets.Licence[0]&(1<<r.Bit) != 0:
			row.sealed = true
			row.info = psInfo(ver, "你已经掌握这张骑乘证了。", give, cond)
		case w.getEra(p) < r.MinEra:
			row.sealed = true
			row.info = psInfo(ver, give, cond)
		case p.char.Trans < r.ReqTrans:
			row.sealed = true
			row.info = psInfo(ver, fmt.Sprintf("人物要 %d 转以上，你现在 %d 转。", r.ReqTrans, p.char.Trans), give)
		default:
			row.info = psInfo(ver, give, cond)
		}
		rows = append(rows, row)
	}
	return rows
}

// rideCertSecs 骑乘证这一节（pageTitle 是页头）。
func (w *World) rideCertSecs(p *entity, pageTitle string) []psShopSec {
	return []psShopSec{{title: pageTitle, msg: "交 1 只 1 转 140 的本体，换骑乘资格。\n不收钱。点一项，再挑宠物。",
		rows: w.rideCertRows(p), buy: func(w *World, p *entity, i int) { w.handleRideCertV2(p, nil, 0, i) }}}
}

// openRideCertV2Menu 骑乘资格清单（版本纪元导师「四圣兽骑乘」进来的；中级点券商城里同一份清单是它的一节）。
func (w *World) openRideCertV2Menu(p, n *entity) {
	w.psPlainMulti(p, n, psSeqRideCertV2, "骑乘资格", w.rideCertSecs(p, "骑乘资格"))
}

// ---------------- 中级点券商城 ----------------

// midShopSecs 中级点券商城：四阶任务神装（T1～T4 各一页）、全版本骑乘证、四维洗点重置、极品人卡（psperfect.go）。
func (w *World) midShopSecs(p, n *entity) []psShopSec {
	secs := w.questEquipSecs(p, n)
	secs = append(secs, w.rideCertSecs(p, n.name+"：全版本骑乘证")...)
	secs = append(secs, psShopSec{title: n.name + "：四维洗点重置", msg: "体腕耐敏归零，返还潜能点。\n点券买，另收石币手续费。",
		rows: []psShopRow{{name: "四维洗点重置", price: 100, cur: "券", act: psActDeal,
			info: psInfo(w.psVerLine(p, Era25), "体腕耐敏归零，返还全部潜能点，血、气回满。")}},
		buy: func(w *World, p *entity, i int) { w.psResetCharStats(p) }})
	secs = append(secs, psShopSec{title: n.name + "：" + perfectName, msg: "要人物 5 转 Lv140。买到背包里，双击使用。\n点券买，另收石币手续费。",
		rows: []psShopRow{w.perfectRow(p)},
		buy:  func(w *World, p *entity, i int) { w.psBuyPerfect(p) }})
	return secs
}

// openMidMain 中级点券商城（进门就是第一页）。
func (w *World) openMidMain(p, n *entity) {
	w.psPlainMulti(p, n, psSeqMidMain, n.name, w.midShopSecs(p, n))
}

// ---------------- 声望↔点券 ----------------

// fameExSecs 声望↔点券：声望换点券、点券换声望各一页，每页两行；都扣 10% 的税。
func (w *World) fameExSecs(p *entity) []psShopSec {
	return []psShopSec{
		{title: "声望↔点券：声望换点券", msg: "扣 10% 的税；不收石币手续费。", rows: []psShopRow{
			{name: "换 9 点券", fame: 1000, act: psActDeal, info: psInfo(w.psVerLine(p, Era25), "1,000 声望换 9 点券，扣 10% 的税。")},
			{name: "换 45 点券", fame: 5000, act: psActDeal, info: psInfo(w.psVerLine(p, Era25), "5,000 声望换 45 点券，扣 10% 的税。")},
		}, buy: func(w *World, p *entity, i int) { w.handleFameVoucherExchange(p, i) }},
		{title: "声望↔点券：点券换声望", msg: "扣 10% 的税；不收石币手续费。", rows: []psShopRow{
			{name: "换 900 声望", price: 10, cur: "券", noFee: true, act: psActDeal, info: psInfo(w.psVerLine(p, Era25), "10 点券换 900 声望，扣 10% 的税。")},
			{name: "换 4,500 声望", price: 50, cur: "券", noFee: true, act: psActDeal, info: psInfo(w.psVerLine(p, Era25), "50 点券换 4,500 声望，扣 10% 的税。")},
		}, buy: func(w *World, p *entity, i int) { w.handleFameVoucherExchange(p, i+2) }},
	}
}

// openFameVoucherExchange 声望↔点券（n 为 nil 是 ESC 随身的窗口）。
func (w *World) openFameVoucherExchange(p, n *entity) {
	w.psPlainMulti(p, n, psSeqFameEx, "声望↔点券", w.fameExSecs(p))
}

// ---------------- 合成素材行商第一层 ----------------

// matShopMainRows 合成素材行商第一层：一行一个分组，名称 = 分组名，单位「石币」、价钱 = 一包最低价（「25,000起」，都一样就只写数目），点进去是那一组的清单。
func (w *World) matShopMainRows(p *entity) []psShopRow {
	grps := allMatGroups()
	rows := make([]psShopRow, 0, len(grps))
	for _, g := range grps {
		lo, hi := 1<<30, 0
		for _, it := range g.Items {
			lo, hi = min(lo, it.Price*5), max(hi, it.Price*5)
		}
		name, _, _ := psShopRowName(g.Title)
		price := psComma(lo)
		if lo != hi {
			price += "起"
		}
		r := psShopRow{name: name, act: psActEnter, unitTxt: "石币", priceTxt: price, sealed: w.getEra(p) < g.MinEra, hide: eraBeyondCap(g.MinEra),
			info: psInfo(w.psVerLine(p, g.MinEra), fmt.Sprintf("共 %d 种，每包 5 个。", len(g.Items)))}
		rows = append(rows, r)
	}
	return rows
}
