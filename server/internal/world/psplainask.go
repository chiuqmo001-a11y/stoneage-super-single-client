package world

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// psplainask.go：原版道具店样式窗口里「要先确认」的那一段（2026-11-28 用户定：窗口要改就全改）。
//
// 点券商城、声望↔点券这类不是买一件道具的兑换，清单照样是原版道具店窗口（psshopwin.go），点一行（psActDeal）后：
//   - 要交宠物而符合的有好几只：同样式的一张「你的宠物」清单（psPlainPick）——名称栏写宠物名与等级，说明区写转生、成长、评级，
//     不合格的灰掉、名称后括号写原因、说明区写完整原因；点不动。
//   - 确认：沿用原版「确定要……吗？是 / 否」的窗（psPlainAsk，ShopWindow.Mode = "ask"），文字写清楚交出什么、花什么、另收多少手续费、得到什么、能不能撤回。
//     这一笔的计算仍是 psOffer 的 plan（psconfirm.go）：预览与成交同一份、按「是」时再算一次、内容变了给新的确认。
//   - 做不了（钱不够、条件不符）：说明窗（psPlainNote，Mode = "note"，只有「是」），按了回清单。
//
// 取消、返回、成交之后都把那张清单重开（psPendingDeal.reopen）。窗口编号沿用 psSeqDealPick / psSeqConfirmDeal / psSeqPlainNote，
// 回传：挑宠物「第几行|1」或「0」（返回）；确认「1」是、「0」否；说明窗「0」。

const psAskLineBytes = 48 // 确认窗每行最多 48 个半角字（客户端 shop.ts 的 askLines 也是 48）

// psAskHead 确认窗第一句。
func psAskHead(d *psDeal) string {
	if d.Ask != "" {
		return d.Ask
	}
	t := strings.TrimSpace(d.Title)
	if i := strings.Index(t, "】"); strings.HasPrefix(t, "【") && i > 0 {
		t = strings.TrimSpace(t[i+len("】"):])
	}
	return fmt.Sprintf("确定要办「%s」吗？", t)
}

// psAskCur 「点券 1,500」。
func psAskCur(c psDealCur) string { return fmt.Sprintf("%s %s", c.Name, psComma(c.N)) }

// psAskLines 确认窗的文字（一行一栏，还没折行）：第一句「确定要……吗？」，交出、花费、手续费、合计、得到、说明、能不能撤回。
// 内容都来自 psDealViewOf（和文字预览同一份），所以和成交时扣的、给的一定一样。
func (w *World) psAskLines(p *entity, d *psDeal) []string {
	if d.AskLines != nil {
		return append([]string{psAskHead(d)}, d.AskLines...)
	}
	v := w.psDealViewOf(p, d)
	lines := []string{psAskHead(d)}
	for _, pv := range v.Pets {
		l := fmt.Sprintf("%s：#%d %s", pv.Verb, pv.Slot+1, psPetBrief(p.pets.Pets[pv.Slot]))
		lines = append(lines, fmt.Sprintf("%s　成长率 %s%s", l, pv.Rate, pv.Tag))
	}
	for _, g := range v.Give {
		lines = append(lines, "交出："+g)
	}
	cost := make([]string, 0, len(v.Cost))
	var total []string
	for _, c := range v.Cost {
		cost = append(cost, psAskCur(c))
		if c.Name != "石币" {
			total = append(total, psAskCur(c))
		}
	}
	switch {
	case v.Fee > 0:
		if len(cost) > 0 {
			lines = append(lines, "花费："+strings.Join(cost, " ＋ "))
		}
		lines = append(lines, fmt.Sprintf("另收手续费：石币 %s", psComma(v.Fee)))
		total = append(total, fmt.Sprintf("石币 %s", psComma(d.Pay.Gold+v.Fee)))
		lines = append(lines, "合计："+strings.Join(total, " ＋ "))
	case len(cost) > 0:
		lines = append(lines, "花费："+strings.Join(cost, " ＋ "))
	case len(v.Pets) == 0 && len(v.Give) == 0:
		lines = append(lines, "花费：无")
	}
	gain := make([]string, 0, len(v.GetCur))
	for _, c := range v.GetCur {
		gain = append(gain, psAskCur(c))
	}
	if len(gain) > 0 {
		lines = append(lines, "得到："+strings.Join(gain, " ＋ "))
	}
	for _, gp := range v.GetPets {
		lines = append(lines, fmt.Sprintf("得到：【%s】×1", gp.Name))
		if gp.Info != "" {
			lines = append(lines, gp.Info)
		}
	}
	for _, g := range v.Get {
		lines = append(lines, "得到："+g)
	}
	lines = append(lines, v.Notes...)
	if v.Undo == "" {
		lines = append(lines, "此操作无法撤回。")
	} else {
		lines = append(lines, "可以撤回："+v.Undo+"。")
	}
	return lines
}

// psAskText 确认窗全文（折好行，行与行用换行隔开）。
func (w *World) psAskText(p *entity, d *psDeal) string {
	var out []string
	for _, l := range w.psAskLines(p, d) {
		out = append(out, psWrapBytes(l, psAskLineBytes)...)
	}
	return strings.Join(out, "\n")
}

// psPlainNPC 这一笔所在的 NPC 实体（随身窗口没有 NPC：nil）；找不到（NPC 不在这层了）回 false。
func (w *World) psPlainNPC(p *entity, pend *psPendingDeal) (*entity, bool) {
	if pend.npc == 0 {
		return nil, true
	}
	n := w.floors[p.floor][pend.npc]
	return n, n != nil
}

// psPlainAsk 送确认窗（「确定要……吗？是 / 否」）。
func (w *World) psPlainAsk(p *entity, pend *psPendingDeal, d *psDeal) {
	n, ok := w.psPlainNPC(p, pend)
	if !ok {
		p.psPending = nil
		return
	}
	w.sendShop(p, n, &proto.ShopWindow{Seq: psSeqConfirmDeal, Mode: "ask", Main: w.psAskText(p, d)})
	p.window.buttons = BtnYes | BtnNo
}

// psPlainNote 送说明窗（只有「是」）。
func (w *World) psPlainNote(p *entity, pend *psPendingDeal, msg string) {
	n, ok := w.psPlainNPC(p, pend)
	if !ok {
		p.psPending = nil
		return
	}
	p.psPending = pend
	w.sendShop(p, n, &proto.ShopWindow{Seq: psSeqPlainNote, Mode: "note", Main: msg})
	p.window.buttons = BtnYes
}

// psPlainFail 这一笔做不了：有话可说就开说明窗，按「是」回清单；只有 Fail 自己会说（聊天栏）的，说完直接把清单重开。
func (w *World) psPlainFail(p *entity, pend *psPendingDeal, r psDealPlan) {
	if msg := cmp.Or(r.Msg, p.psLastFail); msg != "" {
		w.psPlainNote(p, pend, msg)
		return
	}
	p.psPending = nil
	r.Fail()
	if p.window == nil && pend.reopen != nil {
		pend.reopen()
	}
}

// psPetPickReason 「你的宠物」清单里这只宠物不能选的原因：state 是名称后括号里的两三个字，why 是说明区的完整原因；能选回两个空串。
func (w *World) psPetPickReason(p *entity, pend *psPendingDeal, pk *psPetPick, slot int, pt *Pet) (state, why string) {
	if slices.Contains(pk.Slots, slot) {
		return "", ""
	}
	if slices.Contains(pend.picks, slot) {
		return "已选", "这只已经选作这笔交易的另一只祭品了。"
	}
	if pk.Ok != nil && !pk.Ok(pt) {
		why := "不符合要求，要 " + pk.Need + "。"
		if pk.NeedGrade && pt.Level < 2 {
			why += "1 级的宠物还没有评级，升到 2 级才有。"
		}
		return "不符合", why
	}
	switch {
	case slot == p.pets.Battle:
		return "出战中", "出战中的宠物不能交出，请先换下来。"
	case slot == p.pets.Ride:
		return "骑乘中", "骑乘中的宠物不能交出，请先下骑。"
	}
	if r := psPetRefuse(p, slot); r != "" {
		st := "不能交"
		switch {
		case pt.Away:
			st = "送信中"
		case pt.Guard:
			st = "守护兽"
		}
		return st, r
	}
	if pk.Need != "" {
		return "不符合", "不符合要求，要 " + pk.Need + "。"
	}
	return "不符合", "这只宠物不符合这笔交易的要求。"
}

// psPlainPick 送「你的宠物」清单：宠物栏里每一只都列出，合格的可点，不合格的灰掉写原因；点一只回传「第几行|1」，「返回」回传「0」。
func (w *World) psPlainPick(p *entity, pend *psPendingDeal, pk *psPetPick) {
	n, ok := w.psPlainNPC(p, pend)
	if !ok {
		p.psPending = nil
		return
	}
	pend.pickAll = pend.pickAll[:0]
	var rows []psShopRow
	m := &proto.ShopWindow{Seq: psSeqDealPick, Mode: "buy", Plain: true, Title: "你的宠物", Main: pk.Title + "。点一只宠物，再确认。"}
	for slot, pt := range p.pets.Pets {
		if pt == nil {
			continue
		}
		state, why := w.psPetPickReason(p, pend, pk, slot, pt)
		info := fmt.Sprintf("第 %d 格　%d 转　Lv%d\n成长率 %s　评级 %s", slot+1, pt.Trans, pt.Level, w.petRateText(pt), w.petGradeText(pt))
		if why != "" {
			info += "\n" + why
		} else if tag := psPetTag(p, slot); tag != "" {
			info += "\n" + strings.Trim(tag, "()")
		}
		m.Items = append(m.Items, proto.ShopItem{Name: fmt.Sprintf("#%d %s Lv%d", slot+1, pt.displayName(), pt.Level), Info: info, Fame: -1,
			Sealed: why != "", State: state, Act: psActDeal, NoPrice: true})
		pend.pickAll = append(pend.pickAll, slot)
		rows = append(rows, psShopRow{name: pt.displayName(), act: psActDeal, sealed: why != "", state: state})
	}
	w.sendShop(p, n, m)
	p.window.shop = rows
}

// psPlainDealReply 原版道具店样式的挑宠物清单、确认窗、说明窗的回传。
func (w *World) psPlainDealReply(p *entity, win *npcWindow, pend *psPendingDeal, raw string) {
	switch win.seq {
	case psSeqDealPick:
		a, _, _ := strings.Cut(raw, "|")
		i := data.Atoi(a)
		if i == 0 { // 返回
			w.psDealBack(p, pend)
			return
		}
		if i < 1 || i > len(pend.pickAll) || !slices.Contains(pend.cands, pend.pickAll[i-1]) {
			p.window = win // 不合格的行点不动：窗口留着
			return
		}
		pend.picks = append(append([]int(nil), pend.picks...), pend.pickAll[i-1])
		w.psDealStep(p, pend)
	case psSeqConfirmDeal:
		if strings.TrimSpace(raw) == "1" {
			w.psDealConfirm(p, pend)
			return
		}
		w.psDealBack(p, pend)
	default: // 说明窗：回清单
		w.psDealBack(p, pend)
	}
}
