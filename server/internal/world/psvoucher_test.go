package world

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/store"
)

// 点券压缩 10 倍（2026-11-27）：每个来源一条新数额断言 + 声望互换自洽 + 旧档只折算一次。

func TestVoucherScaleAndCompress(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want int
	}{{0, 0}, {-3, 0}, {0.4, 1}, {1.2, 1}, {4.9, 1}, {5, 1}, {14.9, 1}, {15, 2}, {25, 3}, {75, 8}, {1250, 125}} {
		if got := voucherScale(c.in); got != c.want {
			t.Errorf("voucherScale(%v)=%d，应为 %d", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want int }{{0, 0}, {-5, 0}, {1, 1}, {4, 1}, {5, 1}, {14, 1}, {15, 2}, {500, 50}, {3000, 300}, {3697, 370}} {
		if got := voucherCompress(c.in); got != c.want {
			t.Errorf("voucherCompress(%d)=%d，应为 %d", c.in, got, c.want)
		}
	}
}

func TestVoucherSourcesNewAmounts(t *testing.T) {
	// #1 新手礼包
	if bornKitVouchers != 10 {
		t.Errorf("新手礼包应 10 点券，得到 %d", bornKitVouchers)
	}
	// #2 战斗彩蛋：三档范围 1~10 / 11~40 / 41~100（机率 70/25/5 不变）
	lo := map[string][2]int{}
	for roll := 0; roll < 100; roll++ {
		for _, pick := range []func(n int) int{func(n int) int { return 0 }, func(n int) int { return n - 1 }} {
			v, tier := battleEggVouchers(roll, pick)
			r, ok := lo[tier]
			if !ok {
				r = [2]int{v, v}
			}
			r[0], r[1] = min(r[0], v), max(r[1], v)
			lo[tier] = r
		}
	}
	want := map[string][2]int{"彩蛋点券": {1, 10}, "幸运大彩蛋": {11, 40}, "★超级暴击彩蛋★": {41, 100}}
	for tier, r := range want {
		if lo[tier] != r {
			t.Errorf("彩蛋档「%s」范围 %v，应为 %v", tier, lo[tier], r)
		}
	}
	if len(lo) != 3 {
		t.Errorf("彩蛋应只有三档：%v", lo)
	}
	for roll, wantTier := range map[int]string{0: "彩蛋点券", 69: "彩蛋点券", 70: "幸运大彩蛋", 94: "幸运大彩蛋", 95: "★超级暴击彩蛋★", 99: "★超级暴击彩蛋★"} {
		if _, tier := battleEggVouchers(roll, func(int) int { return 0 }); tier != wantTier {
			t.Errorf("roll=%d 档位 %s，应为 %s（机率 70/25/5 不变）", roll, tier, wantTier)
		}
	}
	// 庄园 +15% 加成：比例不变（四舍五入）、不会把小额变 0
	for _, c := range []struct{ v, pct, want int }{{10, 15, 12}, {40, 15, 46}, {100, 15, 115}, {1, 15, 1}, {5, 15, 6}, {7, 0, 7}} {
		if got := manorBonusVouchers(c.v, c.pct); got != c.want {
			t.Errorf("manorBonusVouchers(%d,%d)=%d，应为 %d", c.v, c.pct, got, c.want)
		}
	}
	// #3 纪元晋级：每一档都 ÷10；#4 旧档补发 60
	wantEra := map[int]int{Era25: 100, Era40: 80, Era50: 100, Era60: 120, Era70: 160, Era80: 300}
	for era, v := range wantEra {
		if got := getEraDef(era).RewardV; got != v {
			t.Errorf("纪元 %d 晋级点券 %d，应为 %d", era, got, v)
		}
	}
	if eraMergedRewardV != 100 || eraLegacy30Topup != 60 {
		t.Errorf("合并晋级 %d / 旧档补发 %d，应为 100 / 60", eraMergedRewardV, eraLegacy30Topup)
	}
	// #5 里程碑
	wantMs := map[string]int{"lv30": 30, "pet80": 50, "team5": 60, "trans1": 100, "godpet": 150, "peak": 300}
	if len(psMilestones) != len(wantMs) {
		t.Fatalf("里程碑数量变了：%d", len(psMilestones))
	}
	for _, m := range psMilestones {
		if m.vouchers != wantMs[m.id] {
			t.Errorf("里程碑 %s 点券 %d，应为 %d", m.id, m.vouchers, wantMs[m.id])
		}
	}
	// #6 试炼塔首通：1~15 层仅每 5 层发 500/1000/1500 点券（不送石币），16~30 层仍走旧折算
	for fl, want := range map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 500, 6: 0, 10: 1000, 15: 1500} {
		_, _, _, rw := towerStageInfo(fl)
		if rw.vouchers != want {
			t.Errorf("试炼塔第 %d 层首通点券 %d，应为 %d", fl, rw.vouchers, want)
		}
	}
	for fl, v := range map[int]int{20: 30, 25: 50, 30: 125} {
		_, _, _, rw := towerStageInfo(fl)
		if got := towerFirstClearVoucher(rw.vouchers); got != v {
			t.Errorf("试炼塔第 %d 层首通点券 %d，应为 %d", fl, got, v)
		}
	}
	// #7 庄园首占 / 再次踢馆 / 守关（RewardV 来自阵容表，战意倍率 1.0~1.45）
	for _, c := range []struct {
		rv     int
		mul    float64
		halved bool
		want   int
	}{
		{120, 1.0, false, 3}, {260, 1.45, false, 9}, {650, 1.0, false, 16}, {2600, 1.45, false, 94},
		{120, 1.0, true, 2}, {260, 1.0, true, 3}, {2600, 1.0, true, 33},
		{1, 1.0, false, 1}, // 保底 1
	} {
		if got := manorBattleVoucher(c.rv, c.mul, c.halved); got != c.want {
			t.Errorf("庄园战(RewardV=%d×%.2f 减半=%v)点券 %d，应为 %d", c.rv, c.mul, c.halved, got, c.want)
		}
	}
	// #8 庄园税收分红
	for _, c := range []struct {
		tier, def, tax int
		four           bool
		want           int
	}{
		{1, 0, 85, false, 1}, {4, 0, 85, false, 3}, {4, 0, 85, true, 4}, {16, 20, 105, false, 23}, {16, 20, 105, true, 30},
	} {
		if got := manorTaxVoucher(c.tier, c.def, c.tax, c.four); got != c.want {
			t.Errorf("庄园税收(tier=%d def=%d tax=%d 四座=%v)点券 %d，应为 %d", c.tier, c.def, c.tax, c.four, got, c.want)
		}
	}
	// #9 模拟 PK（Era40=3 的 1v1：原 15/18/21；5v5 ×2）
	for _, c := range []struct {
		era, tier int
		five      bool
		want      int
	}{{Era40, 0, false, 2}, {Era40, 1, false, 2}, {Era40, 2, false, 2}, {Era40, 0, true, 3}, {Era40, 2, true, 4}, {Era25, 0, false, 1}, {Era80, 2, true, 7}} {
		if got := pkWinVoucher(c.era, c.tier, c.five); got != c.want {
			t.Errorf("PK 点券(era=%d tier=%d 5v5=%v)=%d，应为 %d", c.era, c.tier, c.five, got, c.want)
		}
	}
	// #10 野外切磋
	if wildDuelVoucher != 3 {
		t.Errorf("野外切磋应 3 点券（原 25 → 2.5 四舍五入），得到 %d", wildDuelVoucher)
	}
}

// #12 声望↔点券：两个方向的汇率一起改，往返只损失 10% 税。
func TestFameVoucherExchangeSelfConsistent(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "fameexch", 100000, 50)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		p.char.Fame = 20000 * 100
		v0 := w.getVouchers(p)
		// 互换现在要先预览再确认（psconfirm.go）；这里直接执行预览算出来的那一笔，确认流程另有测试
		exch := func(idx int) {
			plan := w.planFameVoucherExchange(p, idx)
			if plan.Deal == nil {
				t.Fatalf("第 %d 项没有产生交易", idx)
			}
			plan.Deal.Exec()
		}
		// 声望 → 点券
		exch(1)
		if got := w.getVouchers(p) - v0; got != 9 || p.char.Fame != 19000*100 {
			t.Fatalf("1000 声望应换 9 点券：点券 +%d 声望 %d", got, p.char.Fame/100)
		}
		exch(2)
		if got := w.getVouchers(p) - v0; got != 9+45 || p.char.Fame != 14000*100 {
			t.Fatalf("5000 声望应换 45 点券：点券 +%d 声望 %d", got, p.char.Fame/100)
		}
		// 点券 → 声望
		v1, f1 := w.getVouchers(p), p.char.Fame/100
		exch(3)
		if w.getVouchers(p) != v1-10 || p.char.Fame/100 != f1+900 {
			t.Fatalf("10 点券应换 900 声望：点券 %d→%d 声望 %d→%d", v1, w.getVouchers(p), f1, p.char.Fame/100)
		}
		v2, f2 := w.getVouchers(p), p.char.Fame/100
		exch(4)
		if w.getVouchers(p) != v2-50 || p.char.Fame/100 != f2+4500 {
			t.Fatalf("50 点券应换 4500 声望：点券 %d→%d 声望 %d→%d", v2, w.getVouchers(p), f2, p.char.Fame/100)
		}
		// 自洽：5000 声望 → 45 点券（9%/声望×… = 0.9×公允价 0.01 券/声望）；50 点券 → 4500 声望（0.9×公允价 100 声望/券）
		// 公允价互为倒数，往返损失正好是两次 10% 税（0.9×0.9），没有套利。
		if 45*100 != 5000*9/10 || 4500 != 50*100*9/10 {
			t.Fatal("汇率与公允价（100 声望 = 1 点券）+10% 税不自洽")
		}
	})
	txt := chatTexts(cl)
	if !strings.Contains(txt, "实得 +9 点券") || !strings.Contains(txt, "实得 +900 声望") {
		t.Fatalf("提示文字里的数字要对：%s", txt)
	}
}

// 新角色：新手礼包给 10 点，并直接写上折算标记（不折算）。
func TestNewCharacterStarterVouchers(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "newbie_v", 100000, 1)
	id := int(c.ID)
	w.Do(func() {
		if got := w.getVouchers(w.players[id]); got != 10 {
			t.Fatalf("新手礼包应给 10 点券，得到 %d", got)
		}
	})
	if v, _ := db.GetKV(t.Context(), fmt.Sprintf("ps_voucher_x10:%d", id)); v != "1" {
		t.Fatalf("新角色要直接写上折算标记，得到 %q", v)
	}
	if txt := chatTexts(cl); !strings.Contains(txt, "10点券") || strings.Contains(txt, "100点券") || strings.Contains(txt, "点券改版") {
		t.Fatalf("礼包提示应写 10点券、且不出现折算提示：%s", txt)
	}
	// 再上线：不折算、不再发礼包
	w.Leave(id, cl)
	ch2, _ := db.GetCharacter(t.Context(), c.AccountID, c.ID)
	w.Enter(ch2, &fakeClient{})
	w.Do(func() {
		if got := w.getVouchers(w.players[id]); got != 10 {
			t.Fatalf("新角色再上线仍应是 10，得到 %d", got)
		}
	})
}

// failingKVStore 让「余额+标记」的原子写失败，用来验证出错时不会折算一半。
type failingKVStore struct {
	store.Store
	fail bool
}

func (f *failingKVStore) SaveProgressAndKV(ctx context.Context, c store.Character, kvs map[string]string) error {
	if f.fail {
		return errors.New("模拟写库失败")
	}
	return f.Store.SaveProgressAndKV(ctx, c, kvs)
}

// 旧存档：点券 3697 → 370，只折算一次（重复上线、写库失败后重试、重启后上线都不会再折算）。
func TestLegacyVouchersCompressedOnce(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	ctx := t.Context()
	acc, err := db.CreateAccount(ctx, "legacyv_acc", "pw123456", "")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := db.CreateCharacter(ctx, store.Character{
		AccountID: acc.ID, Name: "legacyv", Sprite: 100000, Face: 30000,
		Level: 128, Vital: 10, Str: 10, Tgh: 5, Dex: 5,
		Floor: 2000, X: 70, Y: 92, Hometown: 1, HP: -1, MP: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := int(ch.ID)
	_ = db.PutKV(ctx, fmt.Sprintf("ps_voucher:%d", id), "3697")
	_ = db.PutKV(ctx, fmt.Sprintf("ps_born_kit:%d", id), "1") // 旧档：礼包早领过
	_ = db.PutKV(ctx, fmt.Sprintf("ps_era_open:%d", id), "1") // 这个测试只看点券折算：纪元补发（era.go migrateMergedEra）另有测试，这里标成已处理
	voucherKV := func() string { v, _ := db.GetKV(ctx, fmt.Sprintf("ps_voucher:%d", id)); return v }
	markKV := func() string { v, _ := db.GetKV(ctx, fmt.Sprintf("ps_voucher_x10:%d", id)); return v }

	// 第一次上线：写库失败 → 点券与标记都不变（不折算一半）
	ff := &failingKVStore{Store: db, fail: true}
	w.Do(func() { w.db = ff })
	cl0 := &fakeClient{}
	w.Enter(ch, cl0)
	w.Do(func() {
		if got := w.getVouchers(w.players[id]); got != 3697 {
			t.Fatalf("写库失败时内存里的点券也不能变：%d", got)
		}
	})
	if voucherKV() != "3697" || markKV() != "" {
		t.Fatalf("写库失败后 KV 应原样：券 %q 标记 %q", voucherKV(), markKV())
	}
	w.Leave(id, cl0)

	// 恢复后再上线：折成 370，写上标记，提示一次
	ff.fail = false
	cl1 := &fakeClient{}
	ch1, _ := db.GetCharacter(ctx, acc.ID, ch.ID)
	w.Enter(ch1, cl1)
	w.Do(func() {
		if got := w.getVouchers(w.players[id]); got != 370 {
			t.Fatalf("3697 应折成 370，得到 %d", got)
		}
	})
	if voucherKV() != "370" || markKV() != "1" {
		t.Fatalf("折算后 KV：券 %q 标记 %q", voucherKV(), markKV())
	}
	if txt := chatTexts(cl1); !strings.Contains(txt, "3697") || !strings.Contains(txt, "370") {
		t.Fatalf("上线要提示折算前后的数字：%s", txt)
	}
	w.Leave(id, cl1)

	// 重复上线 3 次：不再变
	for i := 0; i < 3; i++ {
		cl := &fakeClient{}
		chN, _ := db.GetCharacter(ctx, acc.ID, ch.ID)
		w.Enter(chN, cl)
		w.Do(func() {
			if got := w.getVouchers(w.players[id]); got != 370 {
				t.Fatalf("第 %d 次再上线点券应仍是 370，得到 %d", i+2, got)
			}
		})
		if strings.Contains(chatTexts(cl), "点券改版") {
			t.Fatal("再上线不该再提示折算")
		}
		w.Leave(id, cl)
	}

	// 「服务器重启」：新建一个 World 接同一个库，再上线仍是 370
	w2 := New(w.game, db, w.log, 2)
	w2.PrivateServer = true
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w2.Run(runCtx)
	chR, _ := db.GetCharacter(ctx, acc.ID, ch.ID)
	w2.Enter(chR, &fakeClient{})
	w2.Do(func() {
		if got := w2.getVouchers(w2.players[id]); got != 370 {
			t.Fatalf("重启后上线点券应仍是 370，得到 %d", got)
		}
	})

	// 原本大于 0 的至少留 1；0 保持 0
	for _, c := range []struct{ old, want string }{{"4", "1"}, {"0", "0"}} {
		a2, _ := db.CreateAccount(ctx, "lv_"+c.old, "pw123456", "")
		ch2, _ := db.CreateCharacter(ctx, store.Character{AccountID: a2.ID, Name: "lv" + c.old, Sprite: 100000, Face: 30000, Level: 20,
			Vital: 10, Str: 10, Tgh: 5, Dex: 5, Floor: 2000, X: 70, Y: 92, Hometown: 1, HP: -1, MP: 50})
		_ = db.PutKV(ctx, fmt.Sprintf("ps_voucher:%d", ch2.ID), c.old)
		_ = db.PutKV(ctx, fmt.Sprintf("ps_born_kit:%d", ch2.ID), "1")
		_ = db.PutKV(ctx, fmt.Sprintf("ps_era_open:%d", ch2.ID), "1") // 纪元补发另有测试
		w2.Enter(ch2, &fakeClient{})
		w2.Do(func() {
			if got := fmt.Sprint(w2.getVouchers(w2.players[int(ch2.ID)])); got != c.want {
				t.Fatalf("旧档 %s 点券应折成 %s，得到 %s", c.old, c.want, got)
			}
		})
	}
}

// 领一项里程碑：实发新数额，提示文字的数字也对。
func TestMilestoneClaimNewAmount(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "ms_v", 100000, 30)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		v0 := w.getVouchers(p)
		w.handleHubMilestone(p, 1) // lv30 初出茅庐
		if got := w.getVouchers(p) - v0; got != 30 {
			t.Fatalf("里程碑 lv30 应给 30 点券，得到 %d", got)
		}
	})
	if txt := chatTexts(cl); !strings.Contains(txt, "奖励：+30 点券") {
		t.Fatalf("里程碑提示应写 +30 点券：%s", txt)
	}
}
