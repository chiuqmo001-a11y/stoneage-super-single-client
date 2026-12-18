package world

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// psvoucher.go：点券「压缩 10 倍」（2026-11-27 用户定）。
//   - 所有点券【来源】的数额除以 10（四舍五入；原本会给的至少给 1）；点券【价格】一律不动。
//   - 声望↔点券互换比跟着改（1000 声望 → 9 点券；10 点券 → 900 声望，10% 税不变）。
//   - 已有存档里的点券只折算一次（migrateVouchersX10，靠 KV 标记 ps_voucher_x10:<角色ID>）。
//   - addVouchers 同时是扣点券的入口，所以【不在 addVouchers 里统一除】：每个来源在自己的公式末端调 voucherScale。

const (
	// bornKitVouchers 新手礼包的点券（原 100）。
	bornKitVouchers = 10
	// wildDuelVoucher 野外切磋获胜的点券（原 25，25/10=2.5 四舍五入）。
	wildDuelVoucher = 3
)

// voucherScale 把「压缩前口径」的点券数 x 换成压缩后的实发数：除以 10、四舍五入；x>0 时至少 1（保底统一为 1）。
func voucherScale(x float64) int {
	if x <= 0 {
		return 0
	}
	return max(1, int(math.Round(x/10)))
}

// voucherCompress 把存档里已有的点券余额折算成压缩后的数额：四舍五入，原本大于 0 的至少留 1。
func voucherCompress(n int) int {
	if n <= 0 {
		return 0
	}
	return max(1, (n+5)/10)
}

// battleEggVouchers 战斗 1% 彩蛋的三档数额（机率 70% / 25% / 5% 不变）：1~10 / 11~40 / 41~100（原 1~100 / 101~400 / 401~1000）。
// roll 是 0..99 的档位骰，pick(n) 回传 0..n-1 的随机数。
func battleEggVouchers(roll int, pick func(n int) int) (vGain int, tier string) {
	switch {
	case roll < 70:
		return 1 + pick(10), "彩蛋点券"
	case roll < 95:
		return 11 + pick(30), "幸运大彩蛋"
	default:
		return 41 + pick(60), "★超级暴击彩蛋★"
	}
}

// manorBonusVouchers 庄园「点券 +N%」加成（卡鲁它尼亚庄园 +15%）：按比例四舍五入加上去，比例不变。
func manorBonusVouchers(vGain, pct int) int {
	if pct <= 0 {
		return vGain
	}
	return vGain + int(math.Round(float64(vGain)*float64(pct)/100))
}

// towerFirstClearVoucher 试炼塔首通的点券：原 max(15, 基数/4)，压缩后 round(基数/4/10)，至少 1。
func towerFirstClearVoucher(base int) int {
	return max(1, voucherScale(float64(base)/4))
}

// manorBattleVoucher 庄园战胜利（首次占领 / 再次踢馆 / 守关）的点券：原 max(10, RewardV×战意倍率/4)，
// 再次踢馆减半（原 max(5, …)；首次占领与守关满额）；压缩后统一除以 10、保底 1。
func manorBattleVoucher(rewardV int, mul float64, halved bool) int {
	x := float64(rewardV) * mul / 4
	if halved {
		x /= 2
	}
	return max(1, voucherScale(x))
}

// manorTaxVoucher 庄园税收分红的点券：原 max(5, ((tierSum×40+defBonus×12)×税率/100)/4)，四座全占 ×1.3；压缩后 ÷10、保底 1。
func manorTaxVoucher(tierSum, defBonus, taxMul int, allFour bool) int {
	x := float64((tierSum*40+defBonus*12)*taxMul/100) / 4
	if allFour {
		x *= 1.3
	}
	return max(1, voucherScale(x))
}

// pkWinVoucher 模拟 PK 切磋胜利一场的点券（每天前 5 胜才给）：原 max(5, (30+纪元×15+档×15)/5)，5v5 ×2；压缩后 ÷10、保底 1。
func pkWinVoucher(era, powerTier int, is5v5 bool) int {
	x := float64(30+era*15+powerTier*15) / 5
	if is5v5 {
		x *= 2
	}
	return max(1, voucherScale(x))
}

// migrateVouchersX10 老存档的点券折算一次（÷10）。放在 psOnLogin 里、发新手礼包之前。
//
// 只折算一次的保证：
//  1. KV 标记 ps_voucher_x10:<角色ID> = "1"；有标记直接返回（重复上线、服务器重启都不会再折算）。
//  2. 余额与标记用同一个 SQLite 事务提交（SaveProgressAndKV），要么都写上、要么都没写：
//     中途出错 / 崩溃，下次上线仍是「没标记 + 旧余额」，重新折算一次，不会少折也不会多折。
//  3. 新角色（还没领过新手礼包、也没有点券）只写标记不折算：礼包发的本来就是新数额。
//  4. 分身、非玩家不处理。
func (w *World) migrateVouchersX10(e *entity) {
	if !w.PrivateServer || e == nil || e.isClone || e.kind != "player" {
		return
	}
	ctx := context.Background()
	markKey := fmt.Sprintf("ps_voucher_x10:%d", e.char.ID)
	if v, err := w.db.GetKV(ctx, markKey); err != nil || strings.TrimSpace(v) == "1" {
		return // 有标记：已经折算过；读取出错：宁可不动，下次上线再试
	}
	cur := w.getVouchers(e)
	born, err := w.db.GetKV(ctx, fmt.Sprintf("ps_born_kit:%d", e.char.ID))
	if err != nil {
		return
	}
	if strings.TrimSpace(born) != "1" && cur == 0 {
		// 新角色：还没发礼包，没有点券可折算，只写标记
		_ = w.db.PutKV(ctx, markKey, "1")
		return
	}
	next := voucherCompress(cur)
	voucherKey := fmt.Sprintf("ps_voucher:%d", e.char.ID)
	if err := w.db.SaveProgressAndKV(ctx, e.char, map[string]string{
		voucherKey: strconv.Itoa(next),
		markKey:    "1",
	}); err != nil {
		w.log.Error("点券折算失败，下次上线再试", "char", e.char.ID, "err", err)
		return
	}
	e.vouchers = next
	e.vouchersLoaded = true
	if cur > 0 {
		w.sysMsg(e, fmt.Sprintf("【点券改版】点券的产出整体压缩 10 倍（商品价格不变）：你的点券已从 %d 折算为 %d。", cur, next), colorYellow)
	}
}
