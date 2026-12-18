package world

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 单机 NPC 的「买一件道具」清单（2026-11-28 用户定）：全部用原版道具店窗口（ShopWindow.Plain，psPlainShop / psPlainMulti）——
// 每行 名称｜货币单位｜价钱，滑鼠停着的那行下面出文字说明，不放图；任务行商、初级军需官、合成素材行商、PK 专用军需官、四阶任务神装都是这样。
// 有「分类」的（初级军需官、PK 军需官、任务神装）不再单独一层分类，用道具店自带的翻页把各类货分页列出，每页的标题与说明行写清楚这一页是什么（psShopSec）。
// 合成素材行商的分类太多（9 类、86 样），并成分页要翻十几页反而难找，保留一层分类清单，点进去是下一层清单。
// 2026-11-28 起所有单机 NPC 的窗口都是这种样式，原来的表格窗（pstable / psdeal）已整套删掉。伊甸游乐场银行（psItemShop）照原版做、有意保留。

type psShopRow struct {
	name   string
	itemID int // 用来取道具图与说明；礼包用第一件
	price  int // 石币价；cur 不是空的时候是那种货币的价
	fame   int // 声望价（显示值，0 表示不要声望）
	cur    string
	info   string
	sealed bool   // 灰掉不能买（版本没到、没去过的深层点……）
	hide   bool   // 整行不出现（版本超过封顶，eraBeyondCap）：不发给客户端、不占序号；回传时 psPlainShopReply 把窗口上的序号换回原清单的序号，购买函数照旧按原序号办事
	state  string // 名称后括号里的字（sealed 的原因：未到版本、没去过）；空 = 能买
	max    int    // 原版道具店样式：一次最多买几个（0 = 只受钱和背包限制；经验之壶这类一人一件的写 1）
	// 点券商城、声望互换、素材行商第一层这类「不是买一件道具」的行（2026-11-28 起也用原版道具店样式，见《原版样式窗口做法》）：
	act      string  // 点一下的做法：空 = 买道具（选个数、确认）；psActDeal = 一次一份的兑换（跳过个数窗，服务端 psOffer 接着出挑宠物 / 确认窗）；psActEnter = 进下一层清单
	unitTxt  string  // 货币单位栏的字（空 = 照费用算）：分类行写「石币」，要交宠物的写「宠物」
	priceTxt string  // 价钱栏的字（空 = 照费用算）：分类行写「25,000起」，要交宠物的写「1 只」
	blank    bool    // 单位栏与价钱栏都空着（「你的宠物」清单）
	pay      *psCost // 费用不是由 price / fame / cur 算的（帖伊诺斯：点券加精华）就直接给
	noFee    bool    // 点券不另收石币手续费（点券换声望）；拍卖行的行也用它：价钱栏只写货品的价（点券 / 精华 / 声望），手续费写进说明区与确认窗（窗口右上角放不下四种货币的余额）
	rep      int     // 庄园声望价（庄园科技升级）：价钱栏排在最前，余额里也列出庄园声望
	// 第二批（培育大师、回收所、PK 场、试炼塔、铁匠）加的选项
	honor int      // PK 荣誉价（荣誉店）：价钱栏写「荣誉 150」，余额栏列荣誉，不够时客户端先挡
	shows []string // 余额栏要多列的货币（这一行自己没有费用，但这张清单在谈这种货币，例如「你的宠物」清单写精华余额）
}

// 一行点下去的做法（psShopRow.act、ShopItem.act）
const (
	psActDeal  = "deal"  // 一次一份、要先确认的兑换：客户端点一下就回传「第几项|1」，不开个数窗与确认窗，确认由服务端发（psplainask.go）
	psActEnter = "enter" // 进下一层清单：客户端点一下就回传「第几项|1」，服务端开下一张清单
	psActView  = "view"  // 只看不办的行（排行榜、对手资料）：客户端点了没反应，滑鼠停着时下面照样写说明；服务端收到也不办
)

// 去掉选单标签里写在名字后面的价钱（"大片的肉(回90血) 200石" → "大片的肉(回90血)"），价钱改放在右边那栏
var psLabelPriceRe = regexp.MustCompile(`\s*[0-9][0-9.]*\s*(石币|石|券|积分|精|声望|万石|万)$`)

func psRowName(label string) string {
	return strings.TrimSpace(psLabelPriceRe.ReplaceAllString(strings.TrimSpace(label), ""))
}

// psItemShop 送一份原版道具店样式的购买清单。
func (w *World) psItemShop(p, n *entity, seq int, title, prompt string, rows []psShopRow) {
	m := &proto.ShopWindow{Seq: seq, Mode: "buy", Title: title, Main: prompt,
		What: "要买几个呢？", Realy: "确定要买吗？", Full: "道具栏已经满了，请先空出位置。", Level: "等级不够也要买吗？"}
	for _, r := range rows {
		it := proto.ShopItem{Name: r.name, Price: r.price, Info: r.info, Fame: -1, Cur: r.cur, Sealed: r.sealed}
		if def := w.game.Items[r.itemID]; def != nil {
			it.Image = def.Image
			if it.Info == "" {
				it.Info = def.Memo
			}
		}
		if r.fame > 0 {
			it.Fame = r.fame
		}
		m.Items = append(m.Items, it)
	}
	w.sendShop(p, n, m)
}

// psWallet 是买东西前后要比对的状态：石币、点券、声望、游乐场积分与背包里的东西。
func (w *World) psWallet(p *entity) string {
	var sb strings.Builder
	sb.WriteString(strconv.Itoa(p.char.Gold))
	sb.WriteByte('|')
	sb.WriteString(strconv.Itoa(w.getVouchers(p)))
	sb.WriteByte('|')
	sb.WriteString(strconv.Itoa(p.char.Fame))
	sb.WriteByte('|')
	sb.WriteString(strconv.Itoa(w.gamblePoints(p))) // 游乐场积分（casino.go，ShopItem.cur = "积分"）
	sb.WriteByte('|')
	sb.WriteString(p.inv.String())
	return sb.String()
}

// ---------------- 原版道具店样式的道具清单（24H 大厅与 PK 场的单机 NPC；2026-11-28 用户定：买一件道具的窗口都照原版道具店） ----------------
//
// 回传「第几项|个数」，成交仍照原来的购买函数一件一件买（各自的版本、空位、探索条件检查照旧，钱不够、背包满就停）。

// psShopSec 多页清单的一节（一页或几页）：这一节的标题、说明行、各行，以及买本节第 i 项（从 1 起）一件的购买函数。
// 分类并成分页的清单（初级军需官、PK 专用军需官、任务神装）按节摆；窗口上的项序号是各节连起来数的。
type psShopSec struct {
	title, msg string
	rows       []psShopRow
	buy        func(w *World, p *entity, i int)
}

type psShopTbl struct {
	buy    func(w *World, p *entity, idx int)       // 买第 idx 项（从 1 起）一件，原来的购买函数
	buyN   func(w *World, p, n *entity, idx int)    // 同 buy，但要用到 NPC（素材行商第一层点一类进下一层）；有它就不用 buy
	secs   func(w *World, p, n *entity) []psShopSec // 分页清单：有它就按各节的行数把「全清单第几项」换成「第几节的第几项」，不用 buy
	reopen func(w *World, p, n *entity)             // 成交后重开这张表
	back   func(w *World, p, n *entity)             // 「返回」；nil = 这张表是第一层，只有「离开」
}

// buyAt 买全清单第 idx 项（从 1 起）一件。
func (t psShopTbl) buyAt(w *World, p, n *entity, idx int) {
	if t.secs == nil {
		if t.buyN != nil {
			t.buyN(w, p, n, idx)
		} else {
			t.buy(w, p, idx)
		}
		return
	}
	if idx < 1 {
		return
	}
	for _, s := range t.secs(w, p, n) {
		if idx <= len(s.rows) {
			s.buy(w, p, idx)
			return
		}
		idx -= len(s.rows)
	}
}

var psShopTbls map[int]psShopTbl

func init() {
	psShopTbls = map[int]psShopTbl{
		psSeqMatPick:   {buy: func(w *World, p *entity, i int) { w.handleMatShopPick(p, i) }, reopen: func(w *World, p, n *entity) { w.openMatShopGroupShop(p, n, p.boxPage) }, back: func(w *World, p, n *entity) { w.openMatShopMain(p, n) }},
		psSeqQuestShop: {buy: func(w *World, p *entity, i int) { w.handleQuestShopReply(p, i) }, reopen: func(w *World, p, n *entity) { w.tryTalkQuestMerchant(p, n) }},
		// 分页清单：分类不再单独一层，各类货用道具店自带的翻页分页列出
		psSeqBasicMain: {secs: func(w *World, p, n *entity) []psShopSec { return w.basicShopSecs(p, n) }, reopen: func(w *World, p, n *entity) { w.openBasicMain(p, n) }},
		psSeqPKMain:    {secs: func(w *World, p, n *entity) []psShopSec { return w.pkShopSecs(p, n) }, reopen: func(w *World, p, n *entity) { w.openPKShopMain(p, n) }},
		// 点券商城（2026-11-28：不是买一件道具的也照原版道具店样式；所有行都是终点，按「分类并成分页」的做法列）
		psSeqMidMain: {secs: func(w *World, p, n *entity) []psShopSec { return w.midShopSecs(p, n) }, reopen: func(w *World, p, n *entity) { w.openMidMain(p, n) }},
		psSeqExMain:  {secs: func(w *World, p, n *entity) []psShopSec { return w.exShopSecs(p, n) }, reopen: func(w *World, p, n *entity) { w.openTableAExchangeMain(p, n) }},
		psSeqRideCertV2: {secs: func(w *World, p, n *entity) []psShopSec { return w.rideCertSecs(p, "骑乘资格") }, reopen: func(w *World, p, n *entity) { w.openRideCertV2Menu(p, n) },
			back: func(w *World, p, n *entity) {
				if n != nil {
					w.psTalk(p, n)
				}
			}},
		psSeqFameEx: {secs: func(w *World, p, n *entity) []psShopSec { return w.fameExSecs(p) }, reopen: func(w *World, p, n *entity) { w.openFameVoucherExchange(p, n) }},
		// 合成素材行商：第一层是分类（点一类进下一层清单；分类太多，并成分页要翻十几页）
		psSeqMatMain: {buyN: func(w *World, p, n *entity, i int) { w.handleMatShopMain(p, n, 0, i) }, reopen: func(w *World, p, n *entity) { w.openMatShopMain(p, n) }},
	}
}

// psPlainShops 用原版道具店样式（ShopWindow.Plain，psPlainShop）的清单：窗口编号 → 窗口说明栏的那一行字、哪些 NPC 用（nil = 用这个编号的都用）。
// 清单只有 名称、货币单位、价钱，滑鼠停着的那行下面显示说明，买的流程照原版（点一项 → 选个数 → 确定要买吗 → 回传「第几项|个数」）。
// 2026-11-28 铺开：七位任务行商（共用 9371）、合成素材行商的清单（9382）、以及分页清单（初级军需官 9200、PK 专用军需官 9383、任务神装 9385；说明行在各节里，这里留空）。
var psPlainShops = map[int]struct {
	msg  string
	only func(n *entity) bool
}{
	psSeqQuestShop: {"任务要用的道具，用声望换。", nil},
	psSeqMatPick:   {"每包 5 个，礼盒装。", nil},
	psSeqBasicMain: {"", nil},
	psSeqPKMain:    {"", nil},
	// 点券商城、声望互换、素材行商第一层（2026-11-28 起；说明行在各节里）
	psSeqMidMain:    {"", nil},
	psSeqExMain:     {"", nil},
	psSeqRideCertV2: {"", nil},
	psSeqFameEx:     {"", nil},
	psSeqMatMain:    {"", nil},
}

var psVerTagRe = regexp.MustCompile(`^\[([^\]]+)\]`)

// 清单行名字后面写死的价钱「(2.5万石)」与「 免费」：价钱已经在价钱栏，名字里不再重复
var psNamePriceRe = regexp.MustCompile(`\s*[（(][0-9.]+万?石[）)]$`)

// psPlainName 原版道具店样式一行的名字：照原版道具店，括号里的补充（「(1h)」「(吉鲁/支线)」）留在名字里，只去掉开头的版本标签和名字后面的价钱字样。
func psPlainName(label string) string {
	name := strings.TrimSpace(psVerTagRe.ReplaceAllString(label, ""))
	name = strings.TrimSuffix(name, " 免费")
	return strings.TrimSpace(psNamePriceRe.ReplaceAllString(name, ""))
}

// ---------------- 清单说明区的写法（2026-11-28 用户定：名称栏只写名字，详细放进说明区，说明区第一行统一是版本行） ----------------

// psEraName 版本行里写的版本短名：2.5 / 3.0-4.0 / 5.0 / 6.0 / 7.0 / 8.0 / 8.0 通关（就是「要推进到哪个纪元」的那个名字）。
func psEraName(era int) string {
	if era >= EraCleared {
		return "8.0 通关"
	}
	return eraVer(era)
}

// psVerLine 说明区第一行：「版本 X，已达到。」或「版本 X，未达到。」。minEra 是玩家要推进到的那个纪元。
func (w *World) psVerLine(p *entity, minEra int) string {
	if w.getEra(p) >= minEra {
		return fmt.Sprintf("版本 %s，已达到。", psEraName(minEra))
	}
	return fmt.Sprintf("版本 %s，未达到。", psEraName(minEra))
}

// psInfo 把说明区的各行接起来（空行不要）。
func psInfo(lines ...string) string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// psSquash 把连续空白（道具说明里用空格排版的）收成一个空格。
func psSquash(s string) string { return strings.Join(strings.Fields(s), " ") }

// psBareName 名称栏只写东西本身的名字：去掉开头的版本标签、后面的价钱字样与所有括号里的补充（补充放进说明区），
// 「智慧果×5礼包」写成「智慧果礼包」。
func psBareName(label string) string {
	n := psVerTagRe.ReplaceAllString(strings.TrimSpace(label), "")
	n = strings.TrimSuffix(strings.TrimSpace(n), " 免费")
	n = psParenRe.ReplaceAllString(psRowName(n), "")
	n = psParenRe.ReplaceAllString(n, "")
	n = strings.ReplaceAll(n, "×5礼包", "礼包")
	return strings.TrimSpace(n)
}

// psNoteOf 名称括号里的补充（没有就回空字串）。
func psNoteOf(label string) string {
	_, note := psSplitNote(psRowName(psVerTagRe.ReplaceAllString(strings.TrimSpace(label), "")))
	return note
}

// psItemNotes 道具资料里排不出来的特殊效果（伤害增减、抗性、灵力……）：原来写在名字括号里的缩写，展开成看得懂的话。
// 攻击、防御、敏捷、血量、连击与附带的精灵（名字与等级）从道具资料算（psItemData），不用在这里写。
var psItemNotes = map[int]string{
	// 合成首饰的抗性以道具资料的说明为准（用户 2026-11-28 定）。资料里带问号的是随机范围，写「约」。
	// 原来名字括号里写的有两处与资料对不上：11125 写「毒抗」（资料是毒、睡眠），18358 写「毒+混」（资料是毒、酒醉）；11129 写「睡抗」（资料是睡眠、石化）。
	11125: "毒、睡眠耐性 约 +30", 11129: "睡眠、石化耐性 约 +30", // B2
	18306: "毒、睡眠耐性 约 +60", 18307: "毒、石化耐性 约 +60", 18309: "毒、混乱耐性 约 +60", // B3
	1333: "毒、石化耐性 +85", 18356: "毒、睡眠耐性 约 +85", 18358: "毒、酒醉耐性 约 +85", // B4
	18548: "防异常状态；特定地点不遇敌",
	10331: "属性反转", 10343: "属性反转", // 极光乐器
	20272: "受到伤害 -80", 20275: "受到伤害 -40", 20281: "伤害 +80",
	2444:  "石化抗性 +15",
	19646: "带有地水火风灵力", 1292: "地水火风等全属性 +20",
	20184: "高魔法抗性",
	1942:  "伤害 +130", 1945: "受到伤害 -110", 1950: "受到伤害 -110", 1952: "伤害 +130", 1957: "伤害 +130", 1955: "受到伤害 -110",
}

// psModText 一项能力加减：+25、-15、+92～107（道具产生时在最小、最大之间随机）。
func psModText(m [2]int) string {
	if m[0] == m[1] {
		return fmt.Sprintf("%+d", m[0])
	}
	return fmt.Sprintf("%+d～%d", m[0], m[1])
}

var psLvRe = regexp.MustCompile(`\s*[Ll][Vv]\s*(\d+)`)

// psItemData 一件道具的「具体数据」，放在版本行下面：
//   - 装备：攻击、防御、敏捷、血量、连击从道具资料算，附带的精灵写名字与等级（资料里精灵名没有等级的，用装备名最后的数字，如「护身符3」），再接 psItemNotes 里的特殊效果；
//   - 其他道具（料理、素材……）：道具原说明，连续空格收成一个。
//
// 装备算不出任何数据、也没有补充时，同样用道具原说明。
func (w *World) psItemData(id int) []string {
	def := w.game.Items[id]
	if def == nil {
		return nil
	}
	memo := psSquash(def.Memo)
	if data.EquipSlot(def.Type) < 0 {
		return []string{memo}
	}
	var parts []string
	for _, f := range []struct {
		name string
		mod  int
	}{{"攻击", data.ModAtk}, {"防御", data.ModDef}, {"敏捷", data.ModQuick}, {"血量", data.ModHP}} {
		if m := def.Mods[f.mod]; m != [2]int{} {
			parts = append(parts, f.name+" "+psModText(m))
		}
	}
	if def.AttackMax > 1 {
		if def.AttackMin == def.AttackMax {
			parts = append(parts, fmt.Sprintf("连击 %d", def.AttackMax))
		} else {
			parts = append(parts, fmt.Sprintf("连击 %d～%d", def.AttackMin, def.AttackMax))
		}
	}
	var lines []string
	if len(parts) > 0 {
		lines = append(lines, strings.Join(parts, "　"))
	}
	if def.MagicID >= 0 && w.game.Battle != nil {
		if m := w.game.Battle.Magics[def.MagicID]; m != nil {
			name := psLvRe.ReplaceAllString(psSquash(m.Name), " Lv$1") // 「恩惠的精灵Lv4」「复活光精灵 Lv1」写法统一
			if !strings.Contains(name, "Lv") {
				if d := strings.TrimSpace(def.Name); d != "" && d[len(d)-1] >= '0' && d[len(d)-1] <= '9' {
					name += " Lv" + d[len(d)-1:]
				}
			}
			lines = append(lines, "精灵："+name)
		}
	}
	if note := psItemNotes[id]; note != "" {
		lines = append(lines, note)
	}
	if len(lines) == 0 {
		return []string{memo}
	}
	return lines
}

// psShopRowName 一行（一类）的名称拆成：名称、版本（开头的 [2.5]）、括号里的补充说明。
func psShopRowName(label string) (name, ver, note string) {
	name = label
	if m := psVerTagRe.FindStringSubmatch(name); m != nil {
		name, ver = strings.TrimSpace(strings.TrimPrefix(name, m[0])), m[1]
	}
	name, note = psSplitNote(name)
	return
}

// psShopTableSend 送一张道具清单（原版道具店样式；rows 记在窗口上）。名字沿用旧称，早先是表格窗。
func (w *World) psShopTableSend(p, n *entity, seq int, title, sub, note string, rows []psShopRow) {
	pc, ok := psPlainShops[seq]
	if !ok || (pc.only != nil && !pc.only(n)) {
		return // 没登记的编号不该走到这里（psplain_test 的遍历会认出来）
	}
	w.psPlainShop(p, n, seq, pc.msg, title, rows)
}

// psShopTableReply 道具清单的回传（原版道具店样式）：「第几项|个数」买、「0」返回。不是这种清单就回 false。
func (w *World) psShopTableReply(p, n *entity, seq, button int, raw string) bool {
	t, ok := psShopTbls[seq]
	if !ok {
		return false
	}
	if lw := p.psLastWin; lw != nil && lw.kind == "shop" && lw.seq == seq {
		w.psPlainShopReply(p, n, t, lw.shop, lw.shopOrig, raw)
		return true
	}
	return false
}

// psRowCost 这一行买一件要付的东西。
func psRowCost(r psShopRow) psCost {
	if r.pay != nil {
		return *r.pay
	}
	cost := psCost{Items: 1}
	switch {
	case r.fame > 0:
		cost.Fame = r.fame
		if r.cur == "" {
			cost.Gold = r.price // 声望加石币两样一起收（price 为 0 时就只收声望）
		}
	case r.cur == "券":
		cost.Voucher = r.price
	default:
		cost.Gold = r.price
	}
	return cost
}

// 货币单位的显示顺序：声望、点券、精华在前，石币放最后（一件东西收两种货币时，石币排在价钱栏的标准位置）
var psUnitOrder = []string{"荣誉", "声望", "点券", "精华", "石币"}

// psUnitRep 庄园声望（庄园科技升级的价钱，psShopRow.rep）：不是四种通用货币，排在所有货币之前。
const psUnitRep = "庄园声望"

// psCostListWith 同 psCostList；noFee = 这笔不另收石币手续费（点券换声望），石币只算本价。
func psCostListWith(c psCost, noFee bool) []proto.ShopCost {
	var out []proto.ShopCost
	if c.Fame > 0 {
		out = append(out, proto.ShopCost{Unit: "声望", Amount: c.Fame})
	}
	if c.Voucher > 0 {
		out = append(out, proto.ShopCost{Unit: "点券", Amount: c.Voucher})
	}
	if c.Essence > 0 {
		out = append(out, proto.ShopCost{Unit: "精华", Amount: c.Essence})
	}
	g := c.Gold
	if !noFee {
		g += c.Fee()
	}
	if g > 0 {
		out = append(out, proto.ShopCost{Unit: "石币", Amount: g})
	}
	return out
}

// psBalance 身上某种货币有多少（显示值）。
func (w *World) psBalance(p *entity, unit string) int {
	switch unit {
	case "声望":
		return p.char.Fame / 100
	case "点券":
		return w.getVouchers(p)
	case "精华":
		return w.getEssence(p)
	case "荣誉":
		return w.loadPKRecord(p).Honor
	case psUnitRep:
		return w.loadManorState(p).Rep
	}
	return p.char.Gold
}

// psPlainShop 送一张原版道具店样式的清单（ShopWindow.Plain）：每行 名称、货币单位、价钱，不放道具图；
// 滑鼠停在某行时下面显示说明，版本没到之类的锁住行灰掉并写原因；窗口上方列出这张清单会用到的货币余额。
// 成交仍照原来的购买函数一件一件买（psShopTbl.buy），所以扣什么、给什么与改之前完全一致。
func (w *World) psPlainShop(p, n *entity, seq int, msg, title string, rows []psShopRow) {
	w.psPlainSend(p, n, seq, title, msg, rows, nil)
}

// psPlainMulti 送一张分页的原版道具店清单：每一节（psShopSec）从新的一页开始，页上的标题与说明行是这一节的（ShopWindow.Sections）。
// 项序号是各节连起来数的（回传「第几项|个数」照这个序号，buyAt 再换回第几节的第几项）。
func (w *World) psPlainMulti(p, n *entity, seq int, title string, secs []psShopSec) {
	var rows []psShopRow
	var meta []proto.ShopSection
	for _, s := range secs {
		rows = append(rows, s.rows...)
		if n := psShownCount(s.rows); n > 0 { // 一节的行全都不出现，这一页也不出现
			meta = append(meta, proto.ShopSection{Title: s.title, Msg: s.msg, Count: n})
		}
	}
	msg := ""
	if len(meta) > 0 {
		msg = meta[0].Msg
	}
	w.psPlainSend(p, n, seq, title, msg, rows, meta)
}

func (w *World) psPlainSend(p, n *entity, seq int, title, msg string, rows []psShopRow, secs []proto.ShopSection) {
	m := &proto.ShopWindow{Seq: seq, Mode: "buy", Plain: true, Title: title, Main: msg, SellOnly: psShopTbls[seq].back == nil, Sections: secs,
		What: "要买几个呢？", Realy: "确定要买吗？", Full: "道具栏已经满了，请先空出位置。"}
	used := map[string]bool{}
	var orig []int
	for i, r := range rows {
		if r.hide {
			continue
		}
		orig = append(orig, i+1)
		info := r.info
		if def := w.game.Items[r.itemID]; def != nil && info == "" {
			info = strings.TrimSpace(def.Memo)
		}
		costs := psCostListWith(psRowCost(r), r.noFee)
		if r.honor > 0 {
			costs = append([]proto.ShopCost{{Unit: "荣誉", Amount: r.honor}}, costs...)
		}
		if r.rep > 0 {
			costs = append([]proto.ShopCost{{Unit: psUnitRep, Amount: r.rep}}, costs...)
		}
		for _, c := range costs {
			used[c.Unit] = true
		}
		for _, u := range r.shows {
			used[u] = true
		}
		if slices.Contains(psUnitOrder, r.unitTxt) { // 分类行的单位栏写着货币（素材行商第一层写「石币」），余额也要列
			used[r.unitTxt] = true
		}
		m.Items = append(m.Items, proto.ShopItem{Name: psPlainName(r.name), Info: info, Fame: -1, Sealed: r.sealed, State: r.state, Pile: r.max, Costs: costs,
			Act: r.act, UnitText: r.unitTxt, PriceText: r.priceTxt, NoPrice: r.blank})
	}
	for _, u := range append([]string{psUnitRep}, psUnitOrder...) {
		if used[u] {
			m.Purse = append(m.Purse, proto.ShopCost{Unit: u, Amount: w.psBalance(p, u)})
		}
	}
	w.sendShop(p, n, m)
	p.window.shop = rows
	if len(orig) != len(rows) {
		p.window.shopOrig = orig
	}
}

// psShownCount 这些行里会出现在窗口上的有几行（不含 hide）。
func psShownCount(rows []psShopRow) int {
	n := 0
	for _, r := range rows {
		if !r.hide {
			n++
		}
	}
	return n
}

// psPlainShopReply 原版道具店样式的回传：「第几项|个数」买；「0」是返回（没有上一层就只是关窗）。rows 是这张清单发出去时每一行的样子。
// 买道具：个数一件一件买，哪一件没买成（钱不够、背包满、版本没到……购买函数会说明原因）就停；买完重开这张清单。
// psActDeal / psActEnter 的行：只办一次（回传的个数不看）——兑换由 psOffer 接着出挑宠物 / 确认窗，进下一层由购买函数开下一张清单；
// 什么窗口都没出（只是聊天栏说了原因）就把这张清单重开，免得玩家面前空了。
func (w *World) psPlainShopReply(p, n *entity, t psShopTbl, rows []psShopRow, orig []int, raw string) {
	a, b, has := strings.Cut(raw, "|")
	if !has {
		if v, _ := strconv.Atoi(a); v == 0 && t.back != nil {
			t.back(w, p, n)
		}
		return
	}
	idx, _ := strconv.Atoi(a)
	count, _ := strconv.Atoi(b)
	count = max(1, min(20, count))
	if orig != nil { // 窗口上的序号换回原清单的序号（有 hide 的行没发出去）
		if idx < 1 || idx > len(orig) {
			return
		}
		idx = orig[idx-1]
	}
	if idx >= 1 && idx <= len(rows) && rows[idx-1].act != "" {
		if !rows[idx-1].sealed && rows[idx-1].act != psActView { // 锁住的行客户端点不了；绕过窗口回传来的也不办（购买函数自己也会查）；只看的行本来就不办
			t.buyAt(w, p, n, idx)
		}
		if p.window == nil && p.psPending == nil && p.fight == nil { // 开战了（试炼塔、PK 切磋、悬赏讨伐、庄园踢馆）就不要在战斗画面上重开清单
			t.reopen(w, p, n)
		}
		return
	}
	for range count {
		before := w.psWallet(p)
		t.buyAt(w, p, n, idx)
		if w.psWallet(p) == before {
			break
		}
	}
	t.reopen(w, p, n)
}
