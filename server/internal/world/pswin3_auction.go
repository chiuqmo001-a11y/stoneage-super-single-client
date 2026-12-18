package world

import (
	"fmt"
	"strings"
)

// pswin3_auction.go：拍卖行的窗口（2026-11-28 用户定：窗口要改就全改，统一成原版道具店样式，见 impl_win1_1128.md《原版样式窗口做法》）。
//
// 左上角菜单的「拍卖」打开一张分页的清单（随身窗口，窗口编号 0）：宠物、装备、素材三类各从新的一页开始，页头写这一页是什么；
// 每行 名称｜货币单位｜价钱：宠物写「名字 Lv等级」（转生过的写「名字 2转Lv140」）、装备与素材写名字，价钱栏是这件货的标价（点券 / 精华 / 声望之一）；
// 卖家、评级、成长、四项成长、血攻防敏、四属性、道具说明与实际能力、库存、石币手续费都收进滑鼠停着时下面的说明区。
// 点一行 → 确认窗「确定要买「X」吗？是 / 否」写清花费、另收的石币手续费、合计、得到什么、无法撤回 → 成交；成交后清单重开，那件消失（成叠的少一件），回到刚才那一页。
// 货品池、数量、标价公式、手续费公式（auctionFee）、刷新、庄园折扣、一口价都没有动；成交仍是 planAuctionBuy（预览与成交同一份，按「是」时再算一次）。
// 价钱栏只写货品的标价，不把手续费排进去（窗口右上角列余额，点券、精华、声望、石币四种放不下；手续费写在说明区第一眼看得到的位置与确认窗里，钱不够会在确认前的说明窗里说清楚）。

// auctionSections 三类货各自一节；每节的行与发出去的快照（p.aucSnap）一一对应。
func (w *World) auctionSecs(p *entity) []psShopSec {
	disc := min(35, w.getManorBonuses(p).MarketDisc)
	secs := make([]psShopSec, 0, len(auctionTabs))
	for tab, name := range auctionTabs {
		lots := p.aucSnap[tab]
		rows := make([]psShopRow, 0, len(lots))
		for _, g := range lots {
			rows = append(rows, w.auctionRow(p, g, disc))
		}
		msg := "一口价；点一件，看清花费和手续费再确认。\n鼠标停在货品上看详情。"
		if disc > 0 {
			msg = fmt.Sprintf("一口价；点一件，看清花费和手续费再确认。\n声望价已含庄园折扣 %d%%。", disc)
		}
		secs = append(secs, psShopSec{title: "拍卖行：" + name, msg: msg, rows: rows,
			buy: func(w *World, p *entity, i int) { w.auctionBuy(p, tab, i) }})
	}
	return secs
}

// auctionCost 买这件货要付的东西（与 planAuctionBuy 同一份算法）：货品只收点券 / 精华 / 声望之一，另收石币手续费。
func (w *World) auctionCost(p *entity, g *auctionGoods) psCost {
	var cost psCost
	price := w.auctionPrice(p, g)
	switch g.Currency {
	case marketCurVoucher:
		cost.Voucher = price
	case marketCurEssence:
		cost.Essence = price
	default:
		cost.Fame = price
	}
	if g.Kind == "pet" {
		cost.Pets = 1
	} else {
		cost.Items = 1
	}
	cost.FeeGold = auctionFee(cost.Voucher, cost.Essence, cost.Fame)
	return cost
}

// auctionClip 说明区的文字：每段折成 ≤ 52 个半角字一行，合起来最多 max 行。
func auctionClip(max int, parts ...string) []string {
	var out []string
	for _, s := range parts {
		for _, ln := range strings.Split(s, "\n") {
			if strings.TrimSpace(ln) == "" {
				continue
			}
			out = append(out, psWrapBytes(ln, 52)...)
		}
	}
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// auctionRow 清单上的一行。
func (w *World) auctionRow(p *entity, g *auctionGoods, disc int) psShopRow {
	cost := w.auctionCost(p, g)
	feeLine := fmt.Sprintf("另收手续费：石币 %s", psComma(cost.FeeGold))
	if disc > 0 && g.Currency == marketCurFame {
		feeLine = fmt.Sprintf("含庄园折扣 %d%%；另收手续费：石币 %s", disc, psComma(cost.FeeGold))
	}
	r := psShopRow{act: psActDeal, pay: &cost, noFee: true}
	if g.Kind == "pet" {
		pt := g.PetSample
		lv := fmt.Sprintf("Lv%d", pt.Level)
		if pt.Trans > 0 {
			lv = fmt.Sprintf("%d转Lv%d", pt.Trans, pt.Level)
		}
		r.name = pt.Name + " " + lv
		pi := w.samplePetInfo(p, pt)
		at := append([]int(nil), pi.Attrs...)
		for len(at) < 4 {
			at = append(at, 0)
		}
		r.info = strings.Join(auctionClip(4,
			fmt.Sprintf("卖家：%s　成长率 %s　评级 %s", g.Seller, w.petRateText(pt), w.marketGradeShown(pt)),
			fmt.Sprintf("能力 血 %d 攻 %d 防 %d 敏 %d", pi.MaxHp, pi.Atk, pi.Def, pi.Agi),
			fmt.Sprintf("属性 地%d水%d火%d风%d　%s", at[0], at[1], at[2], at[3], feeLine)), "\n")
		return r
	}
	r.name = g.Name
	desc := []string{}
	if def := w.game.Items[g.ItemID]; def != nil {
		it := w.newItem(def)
		it.Refine = g.Refine
		inv := invItem(0, it, def)
		head := ""
		if inv.Level > 1 {
			head = fmt.Sprintf("Lv%d　", inv.Level)
		}
		if inv.Memo != "" || head != "" {
			desc = append(desc, head+strings.ReplaceAll(inv.Memo, "\n", " "))
		}
		if inv.Params != "" {
			desc = append(desc, "能力："+strings.ReplaceAll(inv.Params, "\n", " "))
		}
	}
	lines := auctionClip(2, desc...)
	parts := append([]string{fmt.Sprintf("卖家：%s　库存 %d 件，一次买 1 件", g.Seller, g.Stock)}, lines...)
	parts = append(parts, feeLine)
	r.info = strings.Join(auctionClip(4, parts...), "\n")
	return r
}

// auctionBuy 清单上第 tab 类的第 i 项（从 1 起）：照发出去的快照找到那件货，出确认窗。
func (w *World) auctionBuy(p *entity, tab, i int) {
	if tab < 0 || tab >= len(p.aucSnap) {
		return
	}
	lots := p.aucSnap[tab]
	if i < 1 || i > len(lots) {
		return
	}
	g := lots[i-1]
	w.psOffer(p, func([]int) psDealPlan { return w.planAuctionBuy(p, g) })
}

// sendAuction 送出（或刷新）拍卖行清单：宠物、装备、素材各一节。
func (w *World) sendAuction(p *entity) {
	era := w.getEra(p)
	total := 0
	for tab := range auctionTabs {
		p.aucSnap[tab] = w.auctionTabLots(era, tab)
		total += len(p.aucSnap[tab])
	}
	if total == 0 {
		w.psPlainSend(p, nil, psSeqAuction, "拍卖行（一口价）", "拍卖行的货都卖完了，过一会儿再来看看。", nil, nil)
		return
	}
	w.psPlainMulti(p, nil, psSeqAuction, "拍卖行（一口价）", w.auctionSecs(p))
}
