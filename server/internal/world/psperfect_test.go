package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
)

// 极品人卡（psperfect.go）：中级点券商城，3000 点券，要人物 5 转 Lv140；是背包道具，双击使用，
// 用后体腕耐敏归零、潜能点变成 625（这一转的英雄的祝福吃了）或 620（没吃）。

// perfectSetup 一个照用户实际情况配的人物：5 转 Lv140，四项 589 点、潜能点 0，前五转任务项 60、等级项 650，
// 祝福只在以前吃过 5 个，这一转的萨姆吉尔任务还没做。
func perfectSetup(t *testing.T) (*World, int) {
	t.Helper()
	w, id := transSimChar(t, true)
	for range 5 {
		eatBlessing(t, w, id)
	}
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		c := &p.char
		c.Vital, c.Str, c.Tgh, c.Dex, c.Points = 127, 231, 14, 217, 0
		c.TransEq = 60<<16 + 650
	})
	return w, id
}

// perfectCardSlot 背包里极品人卡在哪一格（没有回 -1）。
func perfectCardSlot(p *entity) int {
	for s := data.EquipSlots; s < data.ItemSlots; s++ {
		if p.inv[s] != nil && p.inv[s].ID == perfectItem {
			return s
		}
	}
	return -1
}

func TestPerfectCardItemDef(t *testing.T) {
	w, _ := perfectSetup(t)
	def := w.game.Items[perfectItem]
	if def == nil || def.Name != perfectName || def.UseFunc == "" || def.MaxPile != 1 || def.Cost != 0 || !w.poolable(def) {
		t.Fatalf("极品人卡应登记成能双击使用、不叠放、能寄放的道具：%+v", def)
	}
}

func TestPerfectCardConditions(t *testing.T) {
	w, id := perfectSetup(t)
	w.Do(func() {
		p := w.players[id]
		for _, tc := range []struct {
			name      string
			trans, lv int
			pts       int
			ok        bool
			word      string
		}{
			{"4 转 140", 4, 140, 0, false, "要人物 5 转 Lv140，你现在 4 转 Lv140。"},
			{"5 转 139", 5, 139, 0, false, "要人物 5 转 Lv140，你现在 5 转 Lv139。"},
			{"6 转 140", 6, 140, 0, false, "要人物 5 转 Lv140，你现在 6 转 Lv140。"},
			{"5 转 140 已有 620 点", 5, 140, 31, false, "你已经有 620 点，用了也不会多。"},
			{"5 转 140 差 31 点", 5, 140, 0, true, "你现在 589 点，用后 620 点。"},
		} {
			p.char.Trans, p.char.Level, p.char.Points = tc.trans, tc.lv, tc.pts
			r := w.perfectRow(p)
			if r.sealed == tc.ok || !strings.Contains(r.info, tc.word) {
				t.Errorf("%s：锁住=%v，说明 %q，应含 %q", tc.name, r.sealed, r.info, tc.word)
			}
			if r.name != "极品人卡" || r.price != 3000 || r.cur != "券" {
				t.Errorf("%s：行应是极品人卡 3000 券：%+v", tc.name, r)
			}
			if bad := psInfoLineTooWide(r.info); bad != "" {
				t.Errorf("%s：说明区这一行太宽：%q", tc.name, bad)
			}
			if plan := w.planBuyPerfect(p); (plan.Fail == nil) != tc.ok {
				t.Errorf("%s：能不能买应为 %v", tc.name, tc.ok)
			}
		}
	})
}

// 这一转吃了几个祝福：萨姆吉尔任务没做完算 0；做完了，5 减去还在背包里的勾玉和没吃的祝福。
func TestPerfectCardEaten(t *testing.T) {
	w, id := perfectSetup(t)
	give := func(ids ...int) {
		for _, it := range ids {
			giveItem(w, id, it)
		}
	}
	check := func(name string, eaten int) {
		t.Helper()
		w.Do(func() {
			p := w.players[id]
			if got := perfectEaten(p); got != eaten || perfectTarget(p) != 620+eaten {
				t.Errorf("%s：应算吃了 %d 个、给 %d 点，得到 %d 个、%d 点", name, eaten, 620+eaten, got, perfectTarget(p))
			}
		})
	}
	give(blessingItem, blessingItem)
	check("任务没做完（手上有祝福也不算这一转的）", 0)
	w.Do(func() { w.players[id].setEventDone(samugiruEvent) })
	check("任务做完，还有 2 个祝福没吃", 3)
	give(magatamaFirst, magatamaLast)
	check("任务做完，2 个祝福没吃、2 块勾玉没换", 1)
	w.Do(func() {
		p := w.players[id]
		for s := data.EquipSlots; s < data.ItemSlots; s++ {
			p.inv[s] = nil
		}
	})
	check("任务做完，勾玉和祝福都不在了", 5)
}

// 买卡：扣 3000 点券和手续费，卡进背包，点数先不动；再双击用掉。
func TestPerfectCardBuyAndUse(t *testing.T) {
	w, id := perfectSetup(t)
	slot := -1
	w.Do(func() {
		p := w.players[id]
		v0, g0 := w.getVouchers(p), p.char.Gold
		w.psBuyPerfect(p)
		if pv := psTestPreview(p); !strings.Contains(pv, "极品人卡×1") {
			t.Fatalf("买的预览应写得到一张卡：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if got := v0 - w.getVouchers(p); got != 3000 {
			t.Fatalf("应扣 3000 点券，扣了 %d", got)
		}
		if got := g0 - p.char.Gold; got != psFeeGold(3000, 0) {
			t.Fatalf("石币手续费应为 %d，扣了 %d", psFeeGold(3000, 0), got)
		}
		if slot = perfectCardSlot(p); slot < 0 {
			t.Fatal("卡应进背包")
		}
		if perfectHave(p) != 589 || p.char.Vital != 127 {
			t.Fatal("买了还没用，点数不该动")
		}
	})
	// 双击：先出确认窗，不扣卡、不动点数
	w.ItemUse(id, slot, 0)
	w.Do(func() {
		p := w.players[id]
		pv := psTestPreview(p)
		if !strings.Contains(pv, "潜能点变成 620 点") || !strings.Contains(pv, "还没吃") {
			t.Fatalf("用的预览应写归零后 620 点、祝福还没吃：%q", pv)
		}
		if p.inv[slot] == nil || p.char.Vital != 127 {
			t.Fatal("预览不该扣卡、不该动点数")
		}
		psTestAnswer(t, w, p, BtnYes)
		c := &p.char
		if c.Vital != 0 || c.Str != 0 || c.Tgh != 0 || c.Dex != 0 || c.Points != 620 {
			t.Fatalf("用后体腕耐敏应归零、潜能点 620：%d %d %d %d，潜能点 %d", c.Vital, c.Str, c.Tgh, c.Dex, c.Points)
		}
		if p.inv[slot] != nil {
			t.Fatal("卡应用掉")
		}
		if q, l := (c.TransEq>>16)&0xFFFF, c.TransEq&0xFFFF; q != 100 || l != 650 {
			t.Fatalf("前五转的任务项、等级项应记成拿满 100 / 650：%d / %d", q, l)
		}
		if w.transBlessBanked(p) != 25 {
			t.Fatalf("这一转没吃：祝福累计应记到 25，得到 %d", w.transBlessBanked(p))
		}
		if hp, _ := w.maxHPMP(p); c.HP != hp {
			t.Fatalf("血应回满：%d / %d", c.HP, hp)
		}
		if plan := w.planBuyPerfect(p); plan.Fail == nil {
			t.Fatal("已经 620 点、这一转祝福没吃，不该还能再买")
		}
	})
	// 之后去吃这一转的 5 个祝福：照常加点、累计到 30，合计 625；第 6 个吃不下
	for range 5 {
		eatBlessing(t, w, id)
	}
	w.Do(func() {
		p := w.players[id]
		if perfectHave(p) != 625 || w.transBlessBanked(p) != 30 {
			t.Fatalf("吃完这一转的 5 个应是 625 点、累计 30：%d 点，累计 %d", perfectHave(p), w.transBlessBanked(p))
		}
	})
	giveItem(w, id, blessingItem)
	bs := -1
	w.Do(func() {
		p := w.players[id]
		for s := data.EquipSlots; s < data.ItemSlots; s++ {
			if p.inv[s] != nil && p.inv[s].ID == blessingItem {
				bs = s
			}
		}
	})
	w.ItemUse(id, bs, 0)
	w.Do(func() {
		p := w.players[id]
		if perfectHave(p) != 625 || p.inv[bs] == nil {
			t.Fatalf("用过卡、已经 625 点，这一转不该再吃得下祝福：合计 %d，道具还在=%v", perfectHave(p), p.inv[bs] != nil)
		}
		p.char.Trans = 6 // 第 6 转以后照旧能吃
	})
	w.ItemUse(id, bs, 0)
	w.Do(func() {
		if p := w.players[id]; perfectHave(p) != 626 {
			t.Fatalf("第 6 转以后照旧能吃祝福：合计 %d", perfectHave(p))
		}
	})
}

// 这一转的祝福已经吃了：给满 625。
func TestPerfectCardUseAfterBlessing(t *testing.T) {
	w, id := perfectSetup(t)
	giveItem(w, id, perfectItem)
	slot := -1
	w.Do(func() {
		p := w.players[id]
		p.setEventDone(samugiruEvent) // 任务做完、勾玉和祝福都不在背包里 = 已经吃了
		slot = perfectCardSlot(p)
	})
	w.ItemUse(id, slot, 0)
	w.Do(func() {
		p := w.players[id]
		if pv := psTestPreview(p); !strings.Contains(pv, "潜能点变成 625 点") || !strings.Contains(pv, "已经吃了") {
			t.Fatalf("预览应写 625 点、祝福已经吃了：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if p.char.Points != 625 || perfectHave(p) != 625 || w.transBlessBanked(p) != 30 {
			t.Fatalf("应给满 625、祝福累计 30：潜能点 %d，累计 %d", p.char.Points, w.transBlessBanked(p))
		}
	})
}

// 条件不到时双击：不出确认窗、卡不扣。取消也不扣。
func TestPerfectCardUseRefused(t *testing.T) {
	w, id := perfectSetup(t)
	giveItem(w, id, perfectItem)
	slot := -1
	w.Do(func() {
		p := w.players[id]
		slot = perfectCardSlot(p)
		p.char.Level = 139
	})
	w.ItemUse(id, slot, 0)
	w.Do(func() {
		p := w.players[id]
		if psTestPreview(p) != "" || p.inv[slot] == nil || p.char.Vital != 127 {
			t.Fatal("5 转 139 级不该用得了，卡不该扣")
		}
		p.char.Level = 140
	})
	w.ItemUse(id, slot, 0)
	w.Do(func() {
		p := w.players[id]
		psTestAnswer(t, w, p, BtnNo)
		if p.inv[slot] == nil || p.char.Vital != 127 || p.char.Points != 0 {
			t.Fatal("按取消不该扣卡、不该动点数")
		}
		if w.shopSell(p, nil, fmt.Sprintf("%d|1", slot)) || p.inv[slot] == nil {
			t.Fatal("极品人卡不该能卖店")
		}
	})
}

// 没用过卡的人物不受影响：祝福记满后照常加点（原来的规矩，TestBlessingBank 也守着）。
func TestPerfectCardLeavesOthersAlone(t *testing.T) {
	w, id := transSimChar(t, true)
	w.Do(func() {
		p := w.players[id]
		p.char.Trans, p.char.Points = 5, 700
		if w.blessingFull(p) {
			t.Fatal("没用过卡的人物不该被挡")
		}
	})
}
