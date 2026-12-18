package world

import (
	"fmt"
	"math"
)

// 拍卖行的定价（沿用原来渔村模拟摆摊的那一套）（2026-11-27 用户定：商品只用点券 / 精华 / 声望三者之一标价，另收石币手续费）。
//
// 所有价格公式集中在这一个档案里；货品生成（auction.go）只调用这里的函数。
//
// 货币对照（一件商品只用一种）：
//   - 点券：点券商城专卖的宠物（年兽、四圣兽、魔兽、表 A 的经典骑宠 / 暴龙机械系、2D 人龙）以及少数极稀有的素材；
//   - 精华：其余的宠物（野外抓得到的）；
//   - 声望：装备、合成素材、打怪才掉的稀有素材、料理。
//
// 守则：
//   - 拍卖行成交另收石币手续费（auctionFee，每笔至少 1 万）；
//   - 精华标价的宠物，价钱一定高于它「当场拿去精华回收所能换到的精华」的 marketRecycleMargin 倍（买进 → 立刻回收不能净赚）；
//   - 点券标价的宠物以商城原价为基准，只在品相打折（垃圾五折），最低也不低于原价的一半；
//   - 庄园折扣只用在声望标价的货品上（精华 / 点券的价格是「买进 → 回收」不赚的底线）。

// 货币代码（auctionGoods.Currency）与客户端价钱栏的单位字。
const (
	marketCurVoucher = "voucher"
	marketCurEssence = "essence"
	marketCurFame    = "fame"
)

// marketCurUnit 是价钱栏的单位（VendorEntry.Cur）。
func marketCurUnit(cur string) string {
	switch cur {
	case marketCurVoucher:
		return "券"
	case marketCurEssence:
		return "精华"
	}
	return "声望"
}

// 拍卖行成交的石币手续费（2026-11-27 用户：不以石币为交易货币，但手续费还要有，每笔不低于 1 万）。
// 手续费 = max(下限, 点券×100 + 精华×500 + 声望×300)，一次买多件按整笔合计算一次、整笔只有一个下限；
// 数目是折扣后实付的（庄园折扣只作用在声望标价上，所以手续费跟着实付声望算，和 psconfirm 里其他地方「按实付算手续费」一致）。
const (
	auctionFeeMin        = 10000 // 每笔最低手续费（石币）
	auctionFeePerVoucher = 100   // 点券 × 100（红线 4）
	auctionFeePerEssence = 500   // 精华 × 500（红线 4）
	auctionFeePerFame    = 300   // 声望 × 300
)

// auctionFee 算一笔拍卖行成交的石币手续费（vouchers、essence、fame 是整笔实付合计）。
func auctionFee(vouchers, essence, fame int) int {
	return max(auctionFeeMin, max(0, vouchers)*auctionFeePerVoucher+max(0, essence)*auctionFeePerEssence+max(0, fame)*auctionFeePerFame)
}

// 品相系数：点券专卖宠物（年兽 1500、四圣兽 3000……）与精华宠物的品相加减价。超极品与极品同价（原来的「极品档」= 极品或超极品）。
var (
	marketVoucherGradeMul = map[string]float64{"垃圾": 0.5, "次品": 0.7, "普通": 1.0, "上等": 1.3, "极品": 1.6, "超极品": 1.6}
	marketEssenceGradeMul = map[string]float64{"垃圾": 0.5, "次品": 0.7, "普通": 1.0, "上等": 1.3, "极品": 1.7, "超极品": 1.7}
)

// 精华宠物的基础价（精华）：按稀有度档（petRarityTier 的 T1 / T2 / T3）。
var marketEssenceBase = map[int]float64{1: 40, 2: 80, 3: 140}

// marketRecycleMargin 精华标价必须高过「买来立刻回收的精华」的倍数。
const marketRecycleMargin = 1.3

// marketStageMul 是等级与转生的加价：Lv1 为 1，Lv140 加 60%；一转之后再 ×1.8。
func marketStageMul(level, trans int) float64 {
	m := 1 + 0.6*float64(max(0, min(140, level)-1))/139
	if trans >= 1 {
		m *= 1.8
	}
	return m
}

// marketRound5 取整到 5 的倍数（至少 5）。
func marketRound5(v float64) int { return max(5, int(math.Round(v/5))*5) }

// marketVoucherPetPrice 点券专卖宠物的价钱 = 商城原价 × 品相系数 × 等级转生系数。
func marketVoucherPetPrice(baseV int, grade string, level, trans int) (int, string) {
	gm := marketVoucherGradeMul[grade]
	if gm == 0 {
		gm = 1
	}
	sm := marketStageMul(level, trans)
	price := max(1, int(math.Round(float64(baseV)*gm*sm)))
	return price, fmt.Sprintf("商城原价%d×品相%.1f(%s)×等级转生%.2f", baseV, gm, grade, sm)
}

// marketRecycleHyp 是这只宠物（假设已经 Lv130 以上、自己养上来的）拿去精华回收所能换的精华：
// 价钱下限拿它定，保证「买进 → 回收」不赚。
func (w *World) marketRecycleHyp(pt *Pet) int {
	cp := *pt
	cp.Level = max(cp.Level, 130)
	cp.GetLevel = 1
	ge, _, _ := w.calcPetRecycleEssence(&cp)
	return ge
}

// marketEssencePetPrice 精华宠物的价钱 = 稀有度基础价 × 品相系数 × 等级转生系数，且不低于回收所精华的 1.3 倍。
func (w *World) marketEssencePetPrice(pt *Pet, grade string) (int, string) {
	tier, _, _ := w.petRarityTier(pt.TempNo)
	base := marketEssenceBase[min(3, max(1, tier))]
	gm := marketEssenceGradeMul[grade]
	if gm == 0 {
		gm = 1
	}
	sm := marketStageMul(pt.Level, pt.Trans)
	price := marketRound5(base * gm * sm)
	f := fmt.Sprintf("T%d基础%.0f×品相%.1f(%s)×等级转生%.2f", tier, base, gm, grade, sm)
	if floor := int(math.Ceil(marketRecycleMargin * float64(w.marketRecycleHyp(pt)))); price < floor {
		price = (floor + 4) / 5 * 5
		f += fmt.Sprintf("，抬到回收下限(回收%d×%.1f)", w.marketRecycleHyp(pt), marketRecycleMargin)
	}
	return price, f
}

// 合成装备的声望基础价（按装备等级，从 2.5 的 Lv40 到 6.0 以后的 Lv85）。
var marketEquipFame = map[int]int{40: 12, 45: 15, 50: 20, 55: 25, 60: 30, 65: 40, 70: 50, 75: 62, 80: 75, 85: 90}

// marketEquipPrice 装备的声望价 = 等级基础价 ×（1 + 0.25 × 精炼等级）。
func marketEquipPrice(itemLevel, refine int) (int, string) {
	base := marketEquipFame[itemLevel]
	if base == 0 {
		base = max(8, itemLevel/2)
	}
	price := max(1, int(math.Round(float64(base)*(1+0.25*float64(refine)))))
	return price, fmt.Sprintf("装备Lv%d基础%d声望×(1+0.25×精炼+%d)", itemLevel, base, refine)
}

// 合成素材的声望价（按素材等级 = 成分里最高的那一项）。
var marketMatFame = map[int]int{8: 3, 9: 4, 10: 6, 11: 8, 12: 10, 13: 14, 14: 20, 15: 28}

func marketMatPrice(matLevel int) (int, string) {
	p := marketMatFame[matLevel]
	if p == 0 {
		p = max(3, matLevel*2-12)
	}
	return p, fmt.Sprintf("素材%d级对照表%d声望", matLevel, p)
}

// marketRarePrice 打怪才掉的稀有素材 / 料理：按道具本身的原价折算。素材原价 3 万以上的极稀有品用点券（约 cost/7000）。
func marketRarePrice(cost int, dish bool) (cur string, price int, formula string) {
	if dish {
		p := min(12, max(3, cost/1500))
		return marketCurFame, p, fmt.Sprintf("料理原价%d÷1500(3~12)声望", cost)
	}
	if cost >= 30000 {
		p := max(2, cost/7000)
		return marketCurVoucher, p, fmt.Sprintf("稀有素材原价%d÷7000点券", cost)
	}
	p := min(30, max(3, cost/2500))
	return marketCurFame, p, fmt.Sprintf("稀有素材原价%d÷2500(3~30)声望", cost)
}
