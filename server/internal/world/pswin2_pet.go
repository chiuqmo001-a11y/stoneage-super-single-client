package world

import (
	"fmt"
	"slices"
	"strings"

	"sa/server/internal/proto"
)

// pswin2_pet.go：宠物培育大师、精华回收所、玛蕾菲雅精华专柜（2026-11-28 用户定：窗口要改就全改，统一成原版道具店样式，第二批）。
//
// 做法见 psshopwin.go / psplainask.go / pspointshop.go 开头的《原版样式窗口做法》：
//   宠物培育大师  第一层「你的宠物」清单（名称 = 宠物名与等级，说明区写转生、成长、评级、回炉价、可学的限定技数）→ 点一只进第二层
//                 （这只宠物能做的事：回炉一行、每个可学的限定技各一行，带精华价；锁住的行灰字加原因；再翻一页是普通技能 31 个，收石币、
//                 任何宠物都能学，2026-11-30 用户定）→ 确认窗「确定要……吗？是 / 否」→ 成交。
//                 技能栏满了学限定技，多一层「选要换掉哪一格」（同样式），再确认。
//   精华回收所    一行一只宠物（单位「精华」、价钱写能换多少），点一只 → 确认窗；出战、骑乘中、没满 Lv120 等灰字加原因。
//   玛蕾菲雅精华专柜  一行一种（精华价，另收石币手续费），点一种 → 确认窗。
// 价钱、手续费、条件、成交结果一个没动：成交仍是 planRerollPetAt / planLearnSkill / planRecycle / planEssenceMM 这些 plan（psOffer）。

func init() {
	if psShopTbls == nil {
		panic("pswin2 的登记要排在 psshopwin.go 的 init 之后（文件名要排在它后面）")
	}
	psShopTbls[psSeqTrainMain] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handlePetTrainMain(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openPetTrainMain(p, n) },
	}
	psShopTbls[psSeqEssenceSkill] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleEssenceSkillLearn(p, n, 0, i) },
		reopen: func(w *World, p, n *entity) { w.openEssenceSkillTable(p, n) },
		back:   func(w *World, p, n *entity) { w.openPetTrainMain(p, n) },
	}
	psShopTbls[psSeqSkillSlot] = psShopTbl{
		buy: func(w *World, p *entity, i int) { w.handleSkillOverwritePick(p, i) },
		reopen: func(w *World, p, n *entity) {
			if pend := p.pendingSk; pend != nil && pend.PetSlot >= 0 && pend.PetSlot < len(p.pets.Pets) && p.pets.Pets[pend.PetSlot] != nil {
				w.openSkillSlotList(p, n, p.pets.Pets[pend.PetSlot], *pend) // 「否」或做不了：回到这份格位清单
				return
			}
			w.openEssenceSkillTable(p, n)
		},
		back: func(w *World, p, n *entity) {
			p.pendingSk = nil
			w.openEssenceSkillTable(p, n)
		},
	}
	psShopTbls[psSeqEssenceMM] = psShopTbl{
		buy:    func(w *World, p *entity, i int) { w.handleEssenceMMShop(p, i) },
		reopen: func(w *World, p, n *entity) { w.openEssenceMMList(p, n) },
	}
	psShopTbls[psSeqGeneExtract] = psShopTbl{
		buy:    func(w *World, p *entity, i int) { w.handlePetEcoPick(p, i) },
		reopen: func(w *World, p, n *entity) { w.openPetEcoHub(p) },
	}
}

// psTrainSkills 这只宠物能学的限定 T 技（学不了的不列）。
func psTrainSkills(pt *Pet) []essenceSkillOffer {
	var out []essenceSkillOffer
	if pt == nil {
		return out
	}
	for _, of := range psEssenceSpecialSkills {
		if slices.Contains(of.AllowedTemps, pt.TempNo) {
			out = append(out, of)
		}
	}
	return out
}

// psTrainSlots 培育大师第一层的宠物栏：有宠物的格位（行的顺序）。
func psTrainSlots(p *entity) []int {
	var out []int
	for i, pt := range p.pets.Pets {
		if pt != nil {
			out = append(out, i)
		}
	}
	return out
}

// psSkillLearned 宠物学过这个技能没。
func psSkillLearned(pt *Pet, sid int) bool {
	if pt == nil {
		return false
	}
	limit := max(1, min(len(pt.Skills), pt.Slot))
	for _, s := range pt.Skills[:limit] {
		if s == sid {
			return true
		}
	}
	return false
}

func (w *World) battlePet(p *entity) *Pet {
	if bs := p.pets.Battle; bs >= 0 && bs < len(p.pets.Pets) {
		return p.pets.Pets[bs]
	}
	return nil
}

func (w *World) skillName(sid int, fallback string) string {
	if def := w.game.Battle.Skills[sid]; def != nil {
		return def.Name
	}
	return fallback
}

// psTrainPetSlot 第二层是谁的：第一层里选中的那只。
func (w *World) psTrainPetSlot(p, n *entity) int {
	return p.psTrainPet
}

// psTrainCanReroll 这只宠物能不能回炉（玛蕾菲雅不能；没有模板的也不能）。
func (w *World) psTrainCanReroll(pt *Pet) bool {
	return !isMarefia(pt) && w.game.Battle.Temps[pt.TempNo] != nil
}

// ---------------- 宠物培育大师 ----------------

// trainPetRow 第一层的一行：一只宠物。名称「#3 左迪洛斯 Lv140」，说明区写转生、成长、评级、回炉价、可学的限定技数；什么都做不了的灰掉。
func (w *World) trainPetRow(p *entity, sl int, pt *Pet) psShopRow {
	canReroll, skills := w.psTrainCanReroll(pt), len(psTrainSkills(pt))
	var lines []string
	head := fmt.Sprintf("第 %d 格　%d 转　Lv%d", sl+1, pt.Trans, pt.Level)
	if isMarefia(pt) {
		head += "　（玛蕾菲雅）"
	} else {
		head += fmt.Sprintf("　成长率 %s　评级 %s", w.petRateText(pt), w.petGradeText(pt))
	}
	if tag := strings.Trim(psPetTag(p, sl), "()"); tag != "" {
		head += "　" + tag
	}
	lines = append(lines, head)
	if canReroll {
		_, _, costE := w.petRarityTier(pt.TempNo)
		lines = append(lines, fmt.Sprintf("回炉：%d 精华（%s）", costE, psFeeLine(0, costE)))
	} else {
		lines = append(lines, "回炉：玛蕾菲雅不能回炉")
	}
	if skills > 0 {
		lines = append(lines, fmt.Sprintf("限定技：可学 %d 种", skills))
	} else {
		lines = append(lines, "限定技：没有可学的")
	}
	lines = append(lines, fmt.Sprintf("普通技能：%d 种，收石币", len(w.psTrainCommonSkills())))
	r := psShopRow{name: fmt.Sprintf("#%d %s Lv%d", sl+1, pt.displayName(), pt.Level), act: psActEnter, blank: true, shows: []string{"精华", "石币"}}
	r.info = strings.Join(lines, "\n")
	return r
}

// openPetTrainMain 宠物培育大师第一层：「你的宠物」清单（回炉、限定技都不再限定出战宠：宠物栏里任何一只都能选，出战、骑乘中的也可以，状态不变）。
// 普通技能任何宠物都能学（玛蕾菲雅也行），所以没有哪一只是「不能培育」的了。
func (w *World) openPetTrainMain(p, n *entity) {
	var rows []psShopRow
	for _, sl := range psTrainSlots(p) {
		rows = append(rows, w.trainPetRow(p, sl, p.pets.Pets[sl]))
	}
	msg := "回炉、限定技、普通技能：先选一只宠物。\n普通技能只收石币。"
	if len(rows) == 0 {
		msg = "宠物栏是空的：带着要培育的宠物再来。"
	}
	w.psPlainSend(p, n, psSeqTrainMain, "宠物培育大师", msg, rows, nil)
}

// handlePetTrainMain 第一层的回传：idx 是清单第几行（从 1 起），进这只宠物的第二层。
func (w *World) handlePetTrainMain(p, n *entity, idx int) {
	slots := psTrainSlots(p)
	if len(slots) == 0 {
		w.sysMsg(p, "【宠物培育大师】宠物栏是空的：带着要培育的宠物再来。", colorYellow)
		return
	}
	if idx < 1 || idx > len(slots) {
		w.sysMsg(p, "【宠物培育大师】请先选一只宠物。", colorYellow)
		return
	}
	sl := slots[idx-1]
	p.psTrainPet = sl
	w.openEssenceSkillTable(p, n)
}

// openEssenceSkillTable 第二层：这只宠物能做的事——第一页回炉一行、每个可学的限定技各一行（精华价，另收石币手续费）；
// 下一页起是普通技能（石币价，任何宠物都能学）。已学会的、玛蕾菲雅的回炉灰字加原因。名字沿用旧称（早先是限定技那张表格）。
func (w *World) openEssenceSkillTable(p, n *entity) {
	sl := w.psTrainPetSlot(p, n)
	var pt *Pet
	if sl >= 0 && sl < len(p.pets.Pets) {
		pt = p.pets.Pets[sl]
	}
	if pt == nil {
		w.sysMsg(p, "【宠物培育大师】那只宠物不在宠物栏了，请重新选择。", colorRed)
		w.openPetTrainMain(p, n)
		return
	}
	var rows []psShopRow
	// 第 1 行：回炉
	rr := psShopRow{name: "回炉", act: psActDeal}
	if w.psTrainCanReroll(pt) {
		tier, _, costE := w.petRarityTier(pt.TempNo)
		rr.pay = &psCost{Essence: costE}
		rr.info = strings.Join([]string{
			fmt.Sprintf("T%d 稀缺：变回 0 转 Lv1，成长重新随机", tier),
			"资质照模板 ±2 随机，不保底，可能变差",
			psFeeLine(0, costE) + "；宠物状态不变",
		}, "\n")
	} else {
		rr.sealed, rr.state, rr.blank = true, "不能回炉", true
		rr.info = "玛蕾菲雅不可回炉重塑。"
	}
	rows = append(rows, rr)
	// 其后：这只宠物能学的限定技
	for _, of := range psTrainSkills(pt) {
		desc := ""
		if def := w.game.Battle.Skills[of.SkillID]; def != nil {
			desc = strings.TrimSpace(def.Comment)
		}
		nm := w.skillName(of.SkillID, of.Label)
		r := psShopRow{name: nm, act: psActDeal, pay: &psCost{Essence: of.CostE}}
		lines := []string{}
		if desc != "" {
			lines = append(lines, desc)
		}
		lines = append(lines, of.SpeciesDesc, psFeeLine(0, of.CostE))
		if psSkillLearned(pt, of.SkillID) {
			r.sealed, r.state, r.blank, r.pay = true, "已学会", true, nil
			lines = append(lines, "这只宠物已经学会了。")
		}
		r.info = strings.Join(lines, "\n")
		rows = append(rows, r)
	}
	nTop := len(rows)
	// 下一页起：普通技能（石币）
	for _, of := range w.psTrainCommonSkills() {
		r := psShopRow{name: of.Label, act: psActDeal, pay: &psCost{Gold: of.Price}}
		if of.Price == 0 { // 原版表价就是 0（修复）：价钱栏照样写出来
			r.pay, r.unitTxt, r.priceTxt = nil, "石币", "0"
		}
		lines := []string{}
		if def := w.game.Battle.Skills[of.SkillID]; def != nil && strings.TrimSpace(def.Comment) != "" {
			// 技能说明里数字、百分号多的行按字节折会写出框：自己先折成每行 44 个半角字
			lines = append(lines, psWrapBytes(strings.TrimSpace(def.Comment), 44)...)
		}
		if psSkillLearned(pt, of.SkillID) {
			r.sealed, r.state, r.blank, r.pay, r.unitTxt, r.priceTxt = true, "已学会", true, nil, "", ""
			lines = append(lines, "这只宠物已经学会了。")
		}
		r.info = strings.Join(lines, "\n")
		rows = append(rows, r)
	}
	title := fmt.Sprintf("培育：#%d %s %d转Lv%d", sl+1, pt.displayName(), pt.Trans, pt.Level)
	msgTop := "回炉或学限定技，都收精华。\n另收石币手续费，点一项。"
	secs := []proto.ShopSection{
		{Title: title, Msg: msgTop, Count: nTop},
		{Title: title, Msg: "普通技能：收石币，任何宠物都能学。\n点一项。", Count: len(rows) - nTop},
	}
	w.psPlainSend(p, n, psSeqEssenceSkill, title, msgTop, rows, secs)
}

// handleEssenceSkillLearn 第二层的回传：idx 是清单第几行（第 1 行是回炉，其后是这只宠物能学的限定技，再其后是普通技能）。
func (w *World) handleEssenceSkillLearn(p, n *entity, button, idx int) {
	if button == BtnPrev {
		w.openPetTrainMain(p, n) // 回第一层
		return
	}
	sl := w.psTrainPetSlot(p, n)
	if sl < 0 || sl >= len(p.pets.Pets) || p.pets.Pets[sl] == nil {
		w.sysMsg(p, "【宠物培育大师】那只宠物不在宠物栏了，请重新选择。", colorRed)
		return
	}
	pt := p.pets.Pets[sl]
	if idx == 1 { // 回炉
		w.psOffer(p, func([]int) psDealPlan { return w.planRerollPetAt(p, sl, pt) })
		return
	}
	list := psTrainSkills(pt)
	if idx < 2 {
		return
	}
	var pend pendingSkillLearn
	if idx-2 < len(list) { // 限定技：精华
		sk := list[idx-2]
		pend = pendingSkillLearn{PetSlot: sl, SkillID: sk.SkillID, Cost: psCost{Essence: sk.CostE}, Label: w.skillName(sk.SkillID, sk.Label)}
	} else { // 其后是普通技能：石币
		common := w.psTrainCommonSkills()
		k := idx - 2 - len(list)
		if k >= len(common) {
			return
		}
		pend = pendingSkillLearn{PetSlot: sl, SkillID: common[k].SkillID, Cost: psCost{Gold: common[k].Price}, Label: common[k].Label}
	}
	sk, skName, cost := pend, pend.Label, pend.Cost
	if psSkillLearned(pt, sk.SkillID) { // 灰字点不动；绕过窗口来的也挡（说明窗）
		w.psOffer(p, func([]int) psDealPlan {
			return psDealFail(w, p, fmt.Sprintf("「%s」已经学会此技能了！", pt.displayName()))
		})
		return
	}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("学习【%s】", skName)); msg != "" {
		w.psOffer(p, func([]int) psDealPlan { return psDealFail(w, p, msg) })
		return
	}
	w.psLearnOrPickSlot(p, n, pt, pend)
}

// openSkillSlotList 技能栏满了：选要换掉哪一格（同样式的清单；每一行的价钱就是这次学技能要付的：限定技是精华与手续费，普通技能是石币）。
func (w *World) openSkillSlotList(p, n *entity, pt *Pet, pend pendingSkillLearn) {
	limit := max(1, min(len(pt.Skills), pt.Slot))
	rows := make([]psShopRow, 0, limit)
	for i := 0; i < limit; i++ {
		nm := "（空）"
		if sid := pt.Skills[i]; sid >= 0 {
			nm = w.skillName(sid, fmt.Sprintf("技能#%d", sid))
		}
		cost := pend.Cost
		info := fmt.Sprintf("第 %d 格「%s」换成【%s】\n被换掉的技能要再学得再花钱", i+1, nm, pend.Label)
		if pend.Cost.Essence > 0 { // 收精华的才另收石币手续费；普通技能只收石币
			info += "\n" + psFeeLine(0, pend.Cost.Essence)
		}
		r := psShopRow{name: fmt.Sprintf("第 %d 格　%s", i+1, nm), act: psActDeal, pay: &cost, info: info}
		if cost == (psCost{}) { // 不收钱的技能（修复）：价钱栏照样写出来
			r.pay, r.unitTxt, r.priceTxt = nil, "石币", "0"
		}
		rows = append(rows, r)
	}
	p.pendingSk = &pend
	w.psPlainSend(p, n, psSeqSkillSlot, fmt.Sprintf("技能栏已满（%d格）：%s", limit, pt.displayName()), fmt.Sprintf("学【%s】：选要换掉的那一格，\n再确认。", pend.Label), rows, nil)
}

// ---------------- 玛蕾菲雅精华专柜 ----------------

// openEssenceMMList 玛蕾菲雅精华专柜：一行一种（精华价，另收石币手续费）。它就是「玛蕾菲雅精华专柜」NPC 的第一层（只有「离开」）。
func (w *World) openEssenceMMList(p, n *entity) {
	rows := make([]psShopRow, 0, len(psEssenceMMOffers))
	for _, of := range psEssenceMMOffers {
		rows = append(rows, psShopRow{name: of.Name, act: psActDeal, pay: &psCost{Essence: of.CostE},
			info: w.psVerLine(p, Era25)})
	}
	w.psPlainSend(p, n, psSeqEssenceMM, "玛蕾菲雅精华专柜", "精华换玛蕾菲雅，另收石币手续费。\n点一种，再确认。", rows, nil)
}

// ---------------- 精华回收所（随身窗口，只做回收：把宠物换成精华。回炉、限定技在宠物培育大师，玛蕾菲雅在玛蕾菲雅精华专柜） ----------------

// recycleRowState 回收所清单里这只宠物不能回收的原因：state 是名称后括号里的几个字，why 是说明区的完整原因；能回收回两个空串。
// 和 planRecycle 的检查同一批条件（成交时 planRecycle 仍会再查）。
func (w *World) recycleRowState(p *entity, sl int, pt *Pet) (state, why string, ge, tier int, grade string) {
	switch {
	case sl == p.pets.Battle:
		return "出战中", "出战中的宠物不能回收，请先把它换下来。", 0, 0, ""
	case sl == p.pets.Ride:
		return "骑乘中", "骑乘中的宠物不能回收，请先下骑。", 0, 0, ""
	}
	if r := psPetRefuse(p, sl); r != "" {
		st := "不能回收"
		switch {
		case pt.Away:
			st = "送信中"
		case pt.Guard:
			st = "守护兽"
		}
		return st, r, 0, 0, ""
	}
	switch ge, tier, grade := w.calcPetRecycleEssence(pt); {
	case pt.Level < 120:
		return "未满Lv120", fmt.Sprintf("宠物要 Lv120 以上才收（现在 Lv%d）。", pt.Level), 0, 0, ""
	case petRecycleWildCaught(pt):
		return "抓来就高级", fmt.Sprintf("只收自己养上来的宠物：抓到时已经 Lv%d。", pt.GetLevel), 0, 0, ""
	case ge <= 0:
		return "不可回收", "这只宠物不可回收成精华。", 0, 0, ""
	default:
		return "", "", ge, tier, grade
	}
}

// openGeneExtractList 精华回收所（NPC 与 /ps_petbox 的第一层）：宠物栏里每只宠物一行，名称「#3 左迪洛斯 Lv140」、单位「精华」、价钱写能换多少（「+142」）；
// 不能收的灰字加原因（出战中、骑乘中、未满 Lv120、抓来就高级……）。点一只 → 确认窗。
func (w *World) openGeneExtractList(p *entity, d *psPetEcoData) {
	var rows []psShopRow
	for _, sl := range psTrainSlots(p) {
		pt := p.pets.Pets[sl]
		state, why, ge, tier, grade := w.recycleRowState(p, sl, pt)
		head := fmt.Sprintf("第 %d 格　%d 转　Lv%d　成长率 %s", sl+1, pt.Trans, pt.Level, w.petRateText(pt))
		r := psShopRow{name: fmt.Sprintf("#%d %s Lv%d", sl+1, pt.displayName(), pt.Level), act: psActDeal, unitTxt: "精华", shows: []string{"精华"}}
		if state != "" {
			r.sealed, r.state, r.blank, r.unitTxt = true, state, true, ""
			r.info = head + "\n" + why
		} else {
			r.priceTxt = "+" + psComma(ge)
			r.info = strings.Join([]string{head, fmt.Sprintf("回收后宠物消失，换成 %s 精华", psComma(ge)),
				fmt.Sprintf("T%d 稀缺，同转评级「%s」；不收点券、石币", tier, grade)}, "\n")
		}
		rows = append(rows, r)
	}
	msg := "Lv120 以上、自己养上来的宠物才收。\n点一只，确认后换成精华。"
	if len(rows) == 0 {
		msg = "宠物栏是空的。"
	}
	w.psPlainSend(p, nil, psSeqGeneExtract, "精华回收所", msg, rows, nil)
}

// handlePetEcoPick 回收所清单的回传：idx 是清单第几行（宠物栏里第几只宠物，从 1 起）。
func (w *World) handlePetEcoPick(p *entity, idx int) {
	slots := psTrainSlots(p)
	if idx < 1 || idx > len(slots) {
		w.openPetEcoHub(p)
		return
	}
	slot := slots[idx-1]
	pt := p.pets.Pets[slot]
	w.psOffer(p, func([]int) psDealPlan { return w.planRecycle(p, slot, pt) })
}
