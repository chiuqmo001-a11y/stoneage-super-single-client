package world

import (
	"fmt"
	"strconv"
	"strings"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// psconfirm.go：单机自加 NPC「先看到花什么、得到什么，再确认」。
//
// 每个会消耗东西（宠物、点券、精华、声望、PK 荣誉、庄园声望、道具、较大额石币）的操作，处理函数不直接成交，
// 而是把「这一笔怎么算」写成一个 plan 函数交给 psOffer：
//   - plan 算出 psDeal（花什么、得什么、交出哪几只宠物、成交时要做的事 Exec），预览与成交都用它；
//   - 要交宠物而符合的有好几只：plan 回 Pick，先让玩家从候选里挑一只（出战、骑乘中的永远不在候选里）；
//   - 做不了（钱不够、条件不符）：plan 回 Fail，照原来的样子告诉玩家原因。
// 预览用原版 message 窗口（7×5 格，一页 8 行、每行 40 半角字，超过就分页），按「确定」时再算一次，
// 内容和看到的一样才成交；按「取消」回到刚才那一层选单（不再整个关掉）。
// 只查询、不消耗的操作，以及小额石币的日常操作（全宠忠诚、喂融合蛋、庄园封闭商店、/ps_auction 换货）不走这里，价钱写在选单那一行。
// ASSA 算档页的分解 / 放生（/petrecycle）照用户的决定不用确认，也不走这里。

const (
	psSeqConfirmDeal = 9399 // 预览确认窗
	psSeqDealPick    = 9398 // 挑祭品（要交哪一只宠物）
	psSeqPlainNote   = 9397 // 原版道具店样式窗口里「做不了」的说明窗（只有一个「是」，回清单），见 psplainask.go

	psDealPageLines = 8  // message 窗口一页最多 8 行（main.ts drawNpcWindow）
	psDealLineBytes = 40 // 每行最多 40 个半角字（客户端 splitBytes 40）
)

// psDeal 是一笔等确认的交易：预览文字由这些栏位组出来，成交照 Exec 做。
type psDeal struct {
	Key     string         // 操作代号（测试与回报用），例如 "ridecert"
	Title   string         // 第一行，例如「【骑乘证】左迪洛斯」
	Pets    []int          // 会交出 / 销毁 / 重置的宠物（身上宠物栏的格位）
	PetVerb string         // 那几只宠物会怎样：交出（预设）、回收、回炉、融合、卖出、上架
	Pay     psCost         // 要付的：石币本价、点券、精华、声望（手续费由 Fee 算，另列一行并计入合计）
	NoFee   bool           // 这笔不收石币手续费（例如点券换声望）
	Honor   int            // PK 荣誉
	Rep     int            // 庄园声望
	Give    []string       // 其他交出去的（装备、寄放栏的宠物……），每样一行
	Get     []string       // 得到什么（随机的写范围或机率），每样一行
	GetPets []psDealGetPet // 会得到的宠物（有图的，例如 MM 专柜）
	GetGold int            // 得到的石币 / 点券 / 精华 / 声望（显示值）：一并写进「得到」，测试拿来核对
	GetV    int
	GetE    int
	GetFame int
	Notes   []string // 其他说明
	Undo    string   // 能撤回时写怎么撤回；空字串 = 「此操作无法撤回」
	Exec    func()   // 成交
	// Ask：原版道具店样式窗口（点券商城等）的确认窗第一句，「确定要买「马年兽之蛋」吗？」；空 = 照标题组一句
	Ask string
	// AskLines：确认窗后面几句话由这里自己写（不走「花费、得到、此操作无法撤回」那一套）：不花东西的开战确认（PK 切磋、试炼塔）用；空 = 照常组
	AskLines []string
}

// psDealPlan 是一次计算的结果，三者恰有一个：Deal 可以预览；Pick 要先挑宠物；Fail 做不了（呼叫它告诉玩家原因）。
type psDealPlan struct {
	Deal *psDeal
	Pick *psPetPick
	Fail func()
	Msg  string // Fail 要对玩家说的话（原版道具店样式的窗口把它放进说明窗；psDealFail 都会写）。空 = 只有 Fail 自己说
}

// psPetPick 要玩家从候选宠物里挑一只（选单标题 ≤ 17 全角字）。
type psPetPick struct {
	Title string
	Slots []int
	// 以下两项只给原版道具店样式的「你的宠物」清单用：不合格的宠物灰掉，说明区写原因（没写就只写「不符合」）
	Ok   func(pt *Pet) bool // 这只宠物合不合要求（不管出战、骑乘）
	Need string             // 要什么样的宠物，「1 转 Lv140 的左迪洛斯」
	// NeedGrade 为真：这笔要看评级，1 级的宠物还没有评级，不符合时原因里多说一句
	NeedGrade bool
}

// psPendingDeal 是正在预览或挑宠物的那一笔：plan 每次都重新算（picks 是已经挑好的宠物格位）。
type psPendingDeal struct {
	npc   int
	back  *npcWindow // 按「取消 / 返回」回到的窗口（选那一项之前的窗口）
	plan  func(picks []int) psDealPlan
	picks []int
	cands []int   // 正在挑宠物时的候选格位
	deal  *psDeal // 最近一次算出的交易（测试用来核对扣的和预览的一样）
	text  string  // 预览全文：成交前再算一次，必须一字不差
	pages []string
	page  int
	// reopen：从清单进来的交易，取消 / 成交后把那张清单重开（刷新那一行）；nil = 成交后不另开窗口
	reopen func()
	// plain：从原版道具店样式的清单（kind "shop"）选进来的：挑宠物是「你的宠物」清单、确认是「确定要……吗？是 / 否」窗、做不了是说明窗，
	// 取消 / 返回 / 成交后都用 reopen 把那张清单重开（psplainask.go）
	plain   bool
	pickAll []int // 「你的宠物」清单每一行对应的宠物栏格位
}

// fee 是这笔要收的石币手续费。
func (d *psDeal) fee() int {
	if d.NoFee {
		return 0
	}
	return d.Pay.Fee()
}

func psDealFail(w *World, p *entity, msg string) psDealPlan {
	return psDealPlan{Msg: msg, Fail: func() { w.sysMsg(p, msg, colorRed) }}
}

// psOffer 开始一笔要确认的交易：plan 算出来是什么就送什么窗口（预览、挑宠物，或直接告诉玩家做不了）。
// 「取消」回到的那一层是这次回传之前的窗口（NpcWindowReply 记在 psLastWin）。
func (w *World) psOffer(p *entity, plan func(picks []int) psDealPlan) {
	pend := &psPendingDeal{plan: plan}
	if lw := p.psLastWin; lw != nil {
		c := *lw
		pend.back, pend.npc = &c, lw.npc
		// 原版道具店样式：刚回传的是那张清单、手上没有别的窗口（回传时已清掉）才走这套；psLastWin 是上一次回传留下的，现在手上还有别的窗口就是过期的
		if t, ok := psShopTbls[lw.seq]; ok && lw.kind == "shop" && t.reopen != nil && p.window == nil {
			pend.plain = true
			npc := lw.npc
			pend.reopen = func() {
				var n *entity
				if npc != 0 {
					if n = w.floors[p.floor][npc]; n == nil {
						return
					}
				}
				t.reopen(w, p, n)
			}
		}
	}
	w.psDealStep(p, pend)
}

// psDealStep 照现在挑好的宠物算一次 plan，送出对应的窗口。
func (w *World) psDealStep(p *entity, pend *psPendingDeal) {
	p.psLastFail = ""
	r := pend.plan(pend.picks)
	switch {
	case r.Fail != nil:
		if pend.plain {
			w.psPlainFail(p, pend, r)
			return
		}
		p.psPending = nil
		r.Fail()
	case r.Pick != nil:
		pend.cands, pend.deal = r.Pick.Slots, nil
		rows := make([]string, 0, len(r.Pick.Slots))
		for _, sl := range r.Pick.Slots {
			rows = append(rows, w.psPickRow(p, sl))
		}
		p.psPending = pend
		if pend.plain {
			w.psPlainPick(p, pend, r.Pick)
			return
		}
		w.psDealWin(p, pend.npc, "select", psSeqDealPick, BtnPrev|BtnCancel, psSelectMenu(r.Pick.Title, rows))
	case r.Deal != nil:
		pend.cands, pend.deal = nil, r.Deal
		pend.text = w.psDealText(p, r.Deal)
		pend.pages, pend.page = psDealPages(pend.text), 0
		p.psPending = pend
		if pend.plain {
			w.psPlainAsk(p, pend, r.Deal)
			return
		}
		w.psDealShowPage(p, pend)
	}
}

func (w *World) psDealWin(p *entity, npc int, kind string, seq, btns int, text string) {
	p.window = &npcWindow{npc: npc, seq: seq, kind: kind, buttons: btns, text: text}
	p.client.Send(&proto.NpcWindow{ID: npc, Kind: kind, Buttons: btns, Seq: seq, Text: text})
}

func (w *World) psDealShowPage(p *entity, pend *psPendingDeal) {
	btns := BtnNo
	if pend.page > 0 {
		btns |= BtnPrev
	}
	if pend.page+1 < len(pend.pages) {
		btns |= BtnNext
	} else {
		btns |= BtnYes
	}
	w.psDealWin(p, pend.npc, "message", psSeqConfirmDeal, btns, pend.pages[pend.page])
}

// psDealBack 取消：回到选那一项之前的窗口（没有就关掉）。
func (w *World) psDealBack(p *entity, pend *psPendingDeal) {
	p.psPending = nil
	if pend.plain { // 原版道具店样式：回到选那一项之前的清单（重新送一份，余额与锁住的行都是新的）
		if pend.reopen != nil {
			pend.reopen()
		}
		return
	}
	if b := pend.back; b != nil {
		c := *b
		p.window = &c
		p.client.Send(&proto.NpcWindow{ID: c.npc, Kind: c.kind, Buttons: c.buttons, Seq: c.seq, Text: c.text})
	}
}

// psDealReply 处理预览确认窗与挑宠物选单的回传（NpcWindowReply 先交给这里）。
func (w *World) psDealReply(p *entity, win *npcWindow, button int, raw string) {
	pend := p.psPending
	if pend == nil {
		return
	}
	if pend.npc != 0 { // 离开 NPC 太远就不算了（和其他 NPC 窗口一样：范围 + 4 格）
		n := w.floors[p.floor][pend.npc]
		if n == nil || n.npc == nil || max(abs(n.x-p.x), abs(n.y-p.y)) > 1+4 {
			p.psPending = nil
			return
		}
	}
	if win.kind == "shop" { // 原版道具店样式的挑宠物清单、确认窗、说明窗
		w.psPlainDealReply(p, win, pend, raw)
		return
	}
	if win.seq == psSeqDealPick {
		switch {
		case button&BtnCancel != 0:
			p.psPending = nil
		case button&BtnPrev != 0:
			w.psDealBack(p, pend)
		default:
			i := data.Atoi(raw)
			if i < 1 || i > len(pend.cands) {
				p.window = win // 点到空白：窗口留着
				return
			}
			pend.picks = append(append([]int(nil), pend.picks...), pend.cands[i-1])
			w.psDealStep(p, pend)
		}
		return
	}
	if button&^win.buttons != 0 {
		p.window = win
		return
	}
	switch {
	case button&BtnNext != 0:
		pend.page = min(len(pend.pages)-1, pend.page+1)
		w.psDealShowPage(p, pend)
	case button&BtnPrev != 0:
		pend.page = max(0, pend.page-1)
		w.psDealShowPage(p, pend)
	case button&BtnYes != 0:
		w.psDealConfirm(p, pend)
	default: // 取消
		w.psDealBack(p, pend)
	}
}

// psDealConfirm 按「确定」：再算一次 plan，内容和看到的一样才成交（文字预览、交易窗、原版道具店样式的确认窗共用）。
func (w *World) psDealConfirm(p *entity, pend *psPendingDeal) {
	p.psLastFail = ""
	r := pend.plan(pend.picks)
	switch {
	case r.Fail != nil:
		if pend.plain {
			w.psPlainFail(p, pend, r)
			return
		}
		p.psPending = nil
		r.Fail()
	case r.Deal == nil: // 宠物栏变了，要重新挑
		pend.picks = nil
		w.psDealStep(p, pend)
	case w.psDealText(p, r.Deal) != pend.text: // 和看到的不一样（中途宠物、钱变了）：给新的预览重新确认
		w.sysMsg(p, "内容有变动，请看清楚新的明细再确认。", colorRed)
		w.psDealStep(p, pend)
	default:
		p.psPending = nil
		r.Deal.Exec()
		if pend.reopen != nil && p.window == nil && p.fight == nil {
			pend.reopen()
		}
	}
}

// selectLine 取出选单第 idx 项（从 1 起）的文字：第一行是"前面几行不能选"，见客户端 drawNpcWindow。
func selectLine(text string, idx int) string {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || idx < 1 {
		return ""
	}
	start, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil {
		return ""
	}
	if i := start + idx; i >= 1 && i < len(lines) {
		return lines[i]
	}
	return ""
}

// ---------------- 预览文字 ----------------

// psPetBrief 是「左迪洛斯 1转Lv140」这样的宠物简述。
func psPetBrief(pt *Pet) string {
	if pt == nil {
		return "（空）"
	}
	if pt.Trans > 0 {
		return fmt.Sprintf("%s %d转Lv%d", pt.displayName(), pt.Trans, pt.Level)
	}
	return fmt.Sprintf("%s 0转Lv%d", pt.displayName(), pt.Level)
}

// psPetTag 宠物现在的状态（出战中 / 骑乘中），预览里提醒。
func psPetTag(p *entity, slot int) string {
	switch slot {
	case p.pets.Ride:
		return "(骑乘中)"
	case p.pets.Battle:
		return "(出战中)"
	}
	return ""
}

// psPickRow 挑宠物选单的一行：「＞ #3 左迪洛斯 1转Lv140(4.68)」，放不下就拿掉成长率；1 级没有成长率，不写。
func (w *World) psPickRow(p *entity, slot int) string {
	pt := p.pets.Pets[slot]
	if pt == nil {
		return fmt.Sprintf("＞ #%d （空）", slot+1)
	}
	if r, ok := w.petGrowthRate(pt); ok {
		return psFitLine(
			fmt.Sprintf("＞ #%d %s(%s)", slot+1, psPetBrief(pt), fmtRate(r)),
			fmt.Sprintf("＞ #%d %s", slot+1, psPetBrief(pt)),
		)
	}
	return fmt.Sprintf("＞ #%d %s", slot+1, psPetBrief(pt))
}

// psDealCur 一种货币与数目（预览的「花费」「得到」）。
type psDealCur struct {
	Name string
	N    int
}

// psDealPetView 交出的一只宠物在预览里的样子。
type psDealPetView struct {
	Slot, Sprite, Lv, Trans int
	Name, Tag, Verb         string
	Rate                    string // 成长率文字（1 级是「—」）
}

// psDealView 是一笔交易「看得到的部分」：文字预览（message 窗口）与原版道具店样式的确认窗（psplainask.go）都从这里组，内容一定一样。
type psDealView struct {
	Title   string
	Pets    []psDealPetView
	Give    []string
	Cost    []psDealCur // 不含手续费；石币本价也在这里
	Fee     int
	Total   string // 有手续费时的合计（「点券1500＋精华200＋石币250000」），没有手续费是空字串
	GetCur  []psDealCur
	GetPets []psDealGetPet
	Get     []string
	Notes   []string
	Undo    string
}

// psDealGetPet 会得到的一只宠物（还没生出来，只有图与名字），例如 MM 专柜。
type psDealGetPet struct {
	Sprite int
	Name   string
	Info   string
}

// psDealViewOf 照 psDeal 组出预览要显示的东西。
func (w *World) psDealViewOf(p *entity, d *psDeal) psDealView {
	v := psDealView{Title: d.Title, Give: d.Give, GetPets: d.GetPets, Get: d.Get, Notes: d.Notes, Undo: d.Undo, Fee: d.fee()}
	verb := d.PetVerb
	if verb == "" {
		verb = "交出"
	}
	for _, sl := range d.Pets {
		if sl < 0 || sl >= len(p.pets.Pets) || p.pets.Pets[sl] == nil {
			continue
		}
		pt := p.pets.Pets[sl]
		v.Pets = append(v.Pets, psDealPetView{Slot: sl, Sprite: pt.Sprite, Lv: pt.Level, Trans: pt.Trans, Name: pt.displayName(),
			Tag: psPetTag(p, sl), Verb: verb, Rate: w.petRateText(pt)})
	}
	add := func(list *[]psDealCur, name string, n int) {
		if n > 0 {
			*list = append(*list, psDealCur{name, n})
		}
	}
	add(&v.Cost, "点券", d.Pay.Voucher)
	add(&v.Cost, "精华", d.Pay.Essence)
	add(&v.Cost, "声望", d.Pay.Fame)
	add(&v.Cost, "PK荣誉", d.Honor)
	add(&v.Cost, "庄园声望", d.Rep)
	add(&v.Cost, "石币", d.Pay.Gold)
	if v.Fee > 0 {
		var total []string
		for _, c := range v.Cost {
			if c.Name != "石币" {
				total = append(total, fmt.Sprintf("%s%d", c.Name, c.N))
			}
		}
		total = append(total, fmt.Sprintf("石币%d", d.Pay.Gold+v.Fee))
		v.Total = strings.Join(total, "＋")
	}
	add(&v.GetCur, "点券", d.GetV)
	add(&v.GetCur, "精华", d.GetE)
	add(&v.GetCur, "声望", d.GetFame)
	add(&v.GetCur, "石币", d.GetGold)
	return v
}

// psDealLines 组出文字预览的每一行（还没按 40 字折行）。
func (w *World) psDealLines(p *entity, d *psDeal) []string {
	v := w.psDealViewOf(p, d)
	lines := []string{v.Title}
	for _, pv := range v.Pets {
		head := fmt.Sprintf("%s：#%d %s", pv.Verb, pv.Slot+1, psPetBrief(p.pets.Pets[pv.Slot]))
		if full := fmt.Sprintf("%s 成长率%s%s", head, pv.Rate, pv.Tag); gbkLen(full) <= psDealLineBytes {
			lines = append(lines, full)
		} else {
			lines = append(lines, head+pv.Tag)
		}
	}
	for _, g := range v.Give {
		lines = append(lines, "交出："+g)
	}
	cost := make([]string, 0, len(v.Cost))
	for _, c := range v.Cost {
		cost = append(cost, fmt.Sprintf("%s%d", c.Name, c.N))
	}
	switch {
	case len(cost) == 0 && v.Fee == 0:
		if len(v.Pets) == 0 && len(v.Give) == 0 {
			lines = append(lines, "花费：无")
		} // 只交宠物 / 道具：上面的「交出」就是全部
	case v.Fee == 0:
		lines = append(lines, "花费："+strings.Join(cost, "、"))
	default:
		// 有手续费：没有石币本价时「合计」已经把每一样都列出来，「花费」那行省掉（守 8 行一页）
		if d.Pay.Gold > 0 {
			lines = append(lines, "花费："+strings.Join(cost, "、"))
		}
		lines = append(lines, fmt.Sprintf("手续费：石币%d", v.Fee))
		lines = append(lines, "合计："+v.Total)
	}
	gain := make([]string, 0, len(v.GetCur))
	for _, c := range v.GetCur {
		gain = append(gain, fmt.Sprintf("%s%d", c.Name, c.N))
	}
	if len(gain) > 0 {
		lines = append(lines, "得到："+strings.Join(gain, "、"))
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
		lines = append(lines, "此操作无法撤回，确定吗？")
	} else {
		lines = append(lines, v.Undo+"，确定吗？")
	}
	return lines
}

// psDealText 是预览全文（折好行，行与行用换行隔开）。
func (w *World) psDealText(p *entity, d *psDeal) string {
	var out []string
	for _, l := range w.psDealLines(p, d) {
		out = append(out, psWrapBytes(l, psDealLineBytes)...)
	}
	return strings.Join(out, "\n")
}

// psWrapBytes 照客户端 splitBytes 的规则把一行折成每行不超过 max 个半角字（中文算 2）。
func psWrapBytes(s string, max int) []string {
	var out []string
	line, n := "", 0
	for _, r := range s {
		c := 1
		if r >= 0x80 {
			c = 2
		}
		if n+c > max {
			out = append(out, line)
			line, n = "", 0
		}
		line += string(r)
		n += c
	}
	return append(out, line)
}

// psDealPages 把折好的预览切成一页 8 行；超过一页时第一行（标题）每页都带，末页才有「确定」。
func psDealPages(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) <= psDealPageLines {
		return []string{text}
	}
	title, body := lines[0], lines[1:]
	per := psDealPageLines - 1
	var pages []string
	for i := 0; i < len(body); i += per {
		end := min(len(body), i+per)
		pages = append(pages, strings.Join(append([]string{title}, body[i:end]...), "\n"))
	}
	return pages
}

// ---------------- 挑祭品 ----------------

// psSacrificeCands 挑要交出的宠物：ok 判断符合条件的；回传能交的候选格位（不在出战、骑乘、送信中，也不是家族守护兽），
// busy 是符合条件但正在出战或骑乘的格位（用来告诉玩家「先换下来」）。exclude 是这笔交易已经挑走的格位。
func psSacrificeCands(p *entity, ok func(pt *Pet) bool, exclude ...int) (cands, busy []int) {
	for i, pt := range p.pets.Pets {
		if pt == nil || !ok(pt) {
			continue
		}
		skip := false
		for _, x := range exclude {
			if x == i {
				skip = true
			}
		}
		if skip {
			continue
		}
		if i == p.pets.Battle || i == p.pets.Ride {
			busy = append(busy, i)
			continue
		}
		if psPetGivable(p, i) {
			cands = append(cands, i)
		}
	}
	return
}

// psChooseSacrifice 定出第 k 只祭品：已经挑过（picks[k]）就核对它还在候选里；只有一只就用它；好几只就要玩家挑。
// 回传 (格位, 要挑的选单, 失败)，三者恰有一个有意义：格位 ≥ 0 / pick 非 nil / fail 非 nil。
func (w *World) psChooseSacrifice(p *entity, picks []int, k int, cands, busy []int, title, missing string) (int, *psPetPick, func()) {
	if k < len(picks) {
		for _, c := range cands {
			if c == picks[k] {
				return c, nil, nil
			}
		}
		return -1, nil, func() { w.sysMsg(p, "刚才挑的宠物状态变了，请重新选择。", colorRed) }
	}
	switch len(cands) {
	case 0:
		if len(busy) > 0 {
			names := make([]string, 0, len(busy))
			for _, b := range busy {
				names = append(names, fmt.Sprintf("#%d %s%s", b+1, psPetBrief(p.pets.Pets[b]), psPetTag(p, b)))
			}
			msg := fmt.Sprintf("要交的宠物正在出战 / 骑乘中（%s），出战宠和骑宠不能交出，请先换下来再来。", strings.Join(names, "、"))
			p.psLastFail = msg
			return -1, nil, func() { w.sysMsg(p, msg, colorRed) }
		}
		p.psLastFail = missing
		return -1, nil, func() { w.sysMsg(p, missing, colorRed) }
	case 1:
		return cands[0], nil, nil
	}
	return -1, &psPetPick{Title: title, Slots: cands}, nil
}
