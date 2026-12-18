package world

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// psTakePet：交出宠物统一挡骑乘中、送信中、家族守护兽；悬赏、回收、骑乘证、2D 觉醒都走它。
func TestPsTakePetRefusesRideAwayGuard(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "taker", 30, 60)
	id := int(c.ID)
	e := petEnemy(t, g, 1)
	w.Do(func() {
		p := w.players[id]
		for i := range p.pets.Pets { // 出生礼包的老虎、人龙先拿掉
			w.removePet(p, i)
		}
		p.pets.Ride = -1
	})
	for range 4 {
		givePet(t, w, id, e, 5)
	}
	w.Do(func() {
		p := w.players[id]
		p.pets.Ride = 0
		p.pets.Pets[1].Away = true
		p.pets.Pets[2].Guard = true
		p.pets.Battle = 3
		p.pets.Standby = 1 << 3
		for i, want := range []string{"骑乘", "送信", "守护兽"} {
			if pt, why := w.psTakePet(p, i); pt != nil || !strings.Contains(why, want) || p.pets.Pets[i] == nil {
				t.Errorf("第 %d 格（%s）不应交出：%v %q", i, want, pt, why)
			}
		}
		pt, why := w.psTakePet(p, 3)
		if pt == nil || why != "" || p.pets.Pets[3] != nil || p.pets.Battle != -1 || p.pets.Standby != 0 {
			t.Fatalf("一般宠物应交出并清掉出战、待命：%v %q battle=%d standby=%d", pt, why, p.pets.Battle, p.pets.Standby)
		}

		// 回收：送信中的宠不收
		p.pets.Pets[1].Level, p.pets.Pets[1].GetLevel = 130, 1
		w.handlePetEcoPick(p, 2) // 清单第 2 行 = 第 2 格（送信中）
		if p.pets.Pets[1] == nil {
			t.Fatal("送信中的宠物不应被回收")
		}
		// 骑乘证：家族守护兽不能交
		p.pets.Pets[2].TempNo, p.pets.Pets[2].Trans, p.pets.Pets[2].Level = 302, 1, 140
		p.menuPage = 0
		w.handleRideCertV2(p, nil, 0, 1) // 左迪洛斯证（模板 302）
		if p.pets.Pets[2] == nil || p.pets.Licence[0]&(1<<8) != 0 {
			t.Fatal("家族守护兽不应被交去换骑乘证")
		}
		p.pets.Pets[2].Guard = false
		w.handleRideCertV2(p, nil, 0, 1)
		if pv := psTestPreview(p); !strings.Contains(pv, "#3") || !strings.Contains(pv, "1转Lv140") {
			t.Fatalf("骑乘证预览应写明交出哪一只（第 3 格 1转Lv140）：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if p.pets.Pets[2] != nil || p.pets.Licence[0]&(1<<8) == 0 {
			t.Fatal("不是守护兽之后应能交出 1转140 换骑乘证")
		}
	})
}

// psPay：查券 → 查精华 → 查石币（自动加手续费）→ 查空位，够了才扣；宠物装备工坊补收手续费、列表顺序稳定。
func TestPsPayFeeAndPetEquipWorkshop(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "payer", 30, 60)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 100_000
		w.addVouchers(p, 300-w.getVouchers(p))
		d := w.loadPetEco(p)
		d.GeneEssence = 50
		w.savePetEco(p, d)

		// 精华不够：什么都不扣
		if w.psCheckPay(p, psCost{Voucher: 100, Essence: 60}, "测试") {
			t.Fatal("精华不够应拒绝")
		}
		// 石币不够付手续费：100 券 + 50 精 → 手续费 1 万 + 2.5 万
		p.char.Gold = 34_999
		if w.psCheckPay(p, psCost{Voucher: 100, Essence: 50}, "测试") {
			t.Fatal("石币不够付手续费应拒绝")
		}
		p.char.Gold = 100_000
		cost := psCost{Gold: 1000, Voucher: 100, Essence: 50}
		if !w.psCheckPay(p, cost, "测试") {
			t.Fatal("付得起应通过")
		}
		if fee := w.psPay(p, cost); fee != 35_000 {
			t.Fatalf("手续费应为 100×100 + 50×500 = 35000，实际 %d", fee)
		}
		if p.char.Gold != 100_000-1000-35_000 || w.getVouchers(p) != 200 || w.getEssence(p) != 0 || w.loadPetEco(p).GeneEssence != 0 {
			t.Fatalf("扣款不对：石 %d 券 %d 精 %d", p.char.Gold, w.getVouchers(p), w.getEssence(p))
		}

		// 宠物装备工坊：8.0 才开；列表两次一样（不随 map 顺序变）；补收 200 券的 2 万石币手续费
		list := w.collectPetEquips()
		if len(list) == 0 {
			t.Skip("资料里没有宠物装备")
		}
		for range 20 {
			again := w.collectPetEquips()
			if len(again) != len(list) {
				t.Fatal("宠物装备清单长度不稳定")
			}
			for i := range list {
				if again[i].ID != list[i].ID {
					t.Fatalf("宠物装备清单第 %d 项不稳定：%d / %d", i+1, list[i].ID, again[i].ID)
				}
			}
		}
		for _, d := range list {
			if petEquipScore(d) > 120 {
				t.Fatalf("宠物装备工坊不应列分数超过 120 的 %s", d.Name)
			}
		}
		w.setEra(p, Era80)
		p.char.Gold = 100_000
		v0 := w.getVouchers(p)
		w.handleHubPetEquip(p, 1)
		if pv := psTestPreview(p); !strings.Contains(pv, fmt.Sprintf("手续费：石币%d", psFeeGold(petEquipWorkshopCostV, 0))) {
			t.Fatalf("宠物装备工坊预览应单独写出手续费：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if w.getVouchers(p) != v0-petEquipWorkshopCostV || p.char.Gold != 100_000-psFeeGold(petEquipWorkshopCostV, 0) {
			t.Fatalf("宠物装备工坊应收 %d 券 + %d 石币手续费：券 %d→%d 石 %d", petEquipWorkshopCostV, psFeeGold(petEquipWorkshopCostV, 0), v0, w.getVouchers(p), p.char.Gold)
		}
	})
}

// 九大庄园周一固定税收：每座 200 点券 + 200 宠物精华（全占 9 座 1800/1800），不发石币、跨周一自动记账且同周幂等。
func TestManorVoucherCooldown(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local) // 周一
	w.now = func() time.Time { return now }
	c, _ := enterPlayer(t, w, db, "manortax", 10_000, 100)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		st := w.loadManorState(p)
		for i := 0; i < manorCount; i++ {
			st.Manors[i].Owned = true
			st.Manors[i].SafeUntilWeek = manorWeekID(now) + 10
		}
		st.LastActiveWeek = manorWeekID(now)
		st.LastTaxWeek = manorWeekID(now)
		w.saveManorState(p, st)

		// 同一周内重复同步不重复发税
		st = w.syncManorWeek(p, false)
		if st.PendingVouchers != 0 || st.PendingEssence != 0 {
			t.Fatalf("同一周内不应发税：%d / %d", st.PendingVouchers, st.PendingEssence)
		}

		// 跨到下周一 00:00：9 座庄园记账 1800 点券 + 1800 精华
		now = now.AddDate(0, 0, 7)
		st = w.syncManorWeek(p, false)
		if st.PendingVouchers != 1800 || st.PendingEssence != 1800 {
			t.Fatalf("全占 9 座周一应记账 1800 券 + 1800 精华，实际 %d / %d", st.PendingVouchers, st.PendingEssence)
		}
		g0, v0, e0 := p.char.Gold, w.getVouchers(p), w.loadPetEco(p).GeneEssence
		w.claimManorTax(p)
		if p.char.Gold != g0 || w.getVouchers(p)-v0 != 1800 || w.loadPetEco(p).GeneEssence-e0 != 1800 {
			t.Fatalf("领税应不发石币且准确加 1800 券 + 1800 精华：gold=%d->%d v=%d e=%d", g0, p.char.Gold, w.getVouchers(p)-v0, w.loadPetEco(p).GeneEssence-e0)
		}
	})
}

// /ps_auction refresh：每天前 3 次免费，之后每次收石币，钱不够就不刷。
func TestMarketRefreshDailyLimit(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "marketeer", 30, 60)
	id := int(c.ID)
	w.Do(func() { w.players[id].char.Gold = psMarketRefreshGold + 1000 })
	gold := func() int { v := 0; w.Do(func() { v = w.players[id].char.Gold }); return v }
	for i := 1; i <= psMarketFreeRefresh; i++ {
		w.Chat(id, "near", "/ps_auction refresh", 0, 0)
		if gold() != psMarketRefreshGold+1000 {
			t.Fatalf("第 %d 次应免费", i)
		}
	}
	cl.take()
	w.Chat(id, "near", "/ps_auction refresh", 0, 0)
	if gold() != 1000 {
		t.Fatalf("第 %d 次应收 %d 石币，剩 %d", psMarketFreeRefresh+1, psMarketRefreshGold, gold())
	}
	cl.take()
	w.Chat(id, "near", "/ps_auction refresh", 0, 0)
	refused := false
	for _, m := range cl.take() {
		if s := fmt.Sprintf("%v", m); strings.Contains(s, "石币不足") {
			refused = true
		}
		if s := fmt.Sprintf("%v", m); strings.Contains(s, "已换了一批货") {
			t.Fatal("石币不够不应刷新")
		}
	}
	if !refused || gold() != 1000 {
		t.Fatalf("石币不够应拒绝且不扣钱：%v %d", refused, gold())
	}
}

// 两个宠物仓库合成一个：旧档宠物寄放栏与随身宠仓（ps_peteco 的 box）都有宠，上线后全部在寄放栏里，一只不少、不复制；
// 原版宠物店与 ESC 随身寄放看到同一批，容量 60。
func TestPetWarehouseMergeMigration(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	acc, _ := db.CreateAccount(context.Background(), "oldsave", "pw", "")
	e := petEnemy(t, g, 1)
	mk := func(name string) *Pet {
		pt := petFromFighter(enemyFighter(w, e, 10, 15), 0)
		pt.Name = name
		return pt
	}
	bag := &petBag{Battle: -1, Ride: -1, Pool: []*Pet{mk("寄放甲"), mk("寄放乙")}}
	c, err := db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: "oldsave", Sprite: 100000, Level: 30,
		Floor: 1000, X: 47, Y: 82, Vital: 20, Str: 20, Tgh: 10, Dex: 10, Pets: bag.String()})
	if err != nil {
		t.Fatal(err)
	}
	c.Pets = bag.String()
	if err := db.SaveProgress(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	// 旧档：随身宠仓 3 只、寄售栏 1 只、牧场派遣 1 只（寄售、牧场 2026-11-27 删掉：上线时都原样回寄放栏，不发补偿）
	old := psPetEcoData{Box: []*Pet{mk("宠仓一"), mk("宠仓二"), mk("宠仓三")}, GeneEssence: 77,
		Ranch: []psRanchSlot{{Pet: mk("牧场旧档")}}, Consign: []psConsignEntry{{Pet: mk("寄售旧档")}}}
	raw, _ := json.Marshal(old)
	if err := db.PutKV(context.Background(), fmt.Sprintf("ps_peteco:%d", c.ID), string(raw)); err != nil {
		t.Fatal(err)
	}
	c, _ = db.GetCharacter(context.Background(), acc.ID, c.ID)

	want := []string{"寄放甲", "寄放乙", "宠仓一", "宠仓二", "宠仓三", "牧场旧档", "寄售旧档"}
	check := func(where string, pool []*Pet) {
		t.Helper()
		got := map[string]int{}
		for _, pt := range pool {
			got[pt.Name]++
		}
		if len(pool) != len(want) {
			t.Fatalf("%s：寄放栏应有 %d 只，实际 %d（%v）", where, len(want), len(pool), got)
		}
		for _, n := range want {
			if got[n] != 1 {
				t.Fatalf("%s：%s 应刚好 1 只，实际 %d（%v）", where, n, got[n], got)
			}
		}
	}

	cl := &fakeClient{}
	w.Enter(c, cl)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		check("上线后", w.poolPets(p))
		d := w.loadPetEco(p)
		if len(d.Box) != 0 || d.GeneEssence != 77 || w.getEssence(p) != 77 {
			t.Fatalf("旧宠仓应清空、精华保留：box=%d 精华=%d/%d", len(d.Box), d.GeneEssence, w.getEssence(p))
		}
		if len(d.Ranch) != 0 || len(d.Consign) != 0 {
			t.Fatalf("旧档的牧场、寄售 KV 应清掉：%+v %+v", d.Ranch, d.Consign)
		}
		if p.char.Gold != 0 && w.getVouchers(p) > 10 {
			t.Fatal("回寄放栏不发补偿")
		}
		if w.poolLimit(p) != psPetPoolMax {
			t.Fatalf("容量应照较大的 %d，实际 %d", psPetPoolMax, w.poolLimit(p))
		}
		// 两个入口看到同一批：ESC 随身寄放的入口与领回清单、原版宠物店的领回清单
		w.openPortableStorageMain(p)
		w.openStoragePetDraw(p)
	})
	msgs := cl.take()
	hubOK, drawOK := false, false
	for _, m := range msgs {
		s := fmt.Sprintf("%+v", m)
		if strings.Contains(s, fmt.Sprintf("pet|%d|%d|", len(want), psPetPoolMax)) {
			hubOK = true
		}
		if strings.Contains(s, "pspetdraw") && strings.Contains(s, "宠仓三") && strings.Contains(s, "寄放甲") {
			drawOK = true
		}
	}
	if !hubOK || !drawOK {
		t.Fatalf("ESC 随身寄放应看到合并后的 %d 只：hub=%v draw=%v", len(want), hubOK, drawOK)
	}
	w.Do(func() {
		_, text := w.drawPetList(w.players[id], 0)
		if !strings.Contains(text, "寄放甲") || !strings.Contains(text, "宠仓三") {
			t.Fatalf("原版宠物店的领回清单也应看到同一批：%q", text)
		}
	})

	// 存档：角色存档与 KV 是同一次写入，读回来也一只不少；重新登入不会再搬一次（不复制）
	saved, _ := db.GetCharacter(context.Background(), acc.ID, c.ID)
	check("存档", savedStash(t, db, acc.ID).Pets)
	if len(parsePets(saved.Pets).Pool) != 0 {
		t.Fatalf("角色存档里不该再有寄放的宠物（现在存在账号的寄放里）：%d", len(parsePets(saved.Pets).Pool))
	}
	w.Leave(id, cl)
	w.Do(func() {})
	saved, _ = db.GetCharacter(context.Background(), acc.ID, c.ID)
	cl2 := &fakeClient{}
	w.Enter(saved, cl2)
	w.Do(func() { check("重新登入", w.poolPets(w.players[id])) })
}

// 寄售、牧场删掉：宠物寄放栏已经满了，旧档寄售栏、牧场的宠物也照样放回（超过容量只是不能再寄放），一只不少、不复制。
func TestEcoRemovedPetsReturnWhenPoolFull(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "ecofull", 30, 60)
	id := int(c.ID)
	e := petEnemy(t, g, 1)
	w.Do(func() {
		p := w.players[id]
		for w.poolPetCount(p) < w.poolLimit(p) {
			addPoolPets(w, p, petFromFighter(enemyFighter(w, e, 10, 15), p.char.ID))
		}
		a, b := petFromFighter(enemyFighter(w, e, 10, 15), p.char.ID), petFromFighter(enemyFighter(w, e, 10, 15), p.char.ID)
		a.Name, b.Name = "牧场那只", "寄售那只"
		w.savePetEco(p, &psPetEcoData{Ranch: []psRanchSlot{{Pet: a}}, Consign: []psConsignEntry{{Pet: b}}})
		full := w.poolPetCount(p)
		w.psOnLogin(p)
		d := w.loadPetEco(p)
		if w.poolPetCount(p) != full+2 || w.poolPets(p)[full].Name != a.Name || w.poolPets(p)[full+1].Name != b.Name || len(d.Ranch)+len(d.Consign) != 0 {
			t.Fatalf("寄放栏满了也要放回、一只不少：pool %d→%d", full, w.poolPetCount(p))
		}
		w.psOnLogin(p) // 再登入一次不复制
		if w.poolPetCount(p) != full+2 {
			t.Fatalf("重复登入不该复制：%d", w.poolPetCount(p))
		}
	})
}

// 精炼 +4 起要花点券：选单把石币手续费照实写出来，实收 = 本价 + 手续费（红线 4），显示与实收一致；
// 2D 人龙觉醒的选单也写出 1000 券另收的 10 万石币手续费。
func TestRefineAndDragonMenusShowFee(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "refiner", 140, 60)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		npc := &entity{id: 990001}
		w.setEra(p, Era40)
		var def = w.game.Items[29901] // 新手猛毒枪
		if def == nil {
			t.Skip("资料里没有新手猛毒枪")
		}
		it := w.newItem(def)
		it.Refine = 3
		slot := -1
		for s := 0; s < data.EquipSlots; s++ {
			if p.inv[s] == nil {
				slot = s
				break
			}
		}
		p.inv[slot] = it
		cl.take()
		w.openRefinePicker(p, npc) // 「你的装备」清单：这一行写出下一次精炼的价钱（20000 石币、35 点券加手续费）
		var row string
		for _, m := range cl.take() {
			if sw, ok := m.(*proto.ShopWindow); ok && sw.Seq == psSeqRefinePick {
				for _, it := range sw.Items {
					if strings.Contains(it.Name, "新手猛毒枪 +3") {
						row = fmt.Sprintf("%+v", it.Costs) + it.Info
					}
				}
			}
		}
		fee := psFeeGold(35, 0)
		if !strings.Contains(row, "Amount:35") || !strings.Contains(row, "Amount:"+itoa(20_000+fee)) || !strings.Contains(row, psComma(fee)+" 石币手续费") || !strings.Contains(row, "成功率 80%") {
			t.Fatalf("+3→+4 的清单应写出 20000 石币、35 点券与 %d 石币手续费、成功率：%q", fee, row)
		}
		p.char.Gold = 100_000
		w.addVouchers(p, 100-w.getVouchers(p))
		w.handleRefinePick(p, npc, 1)
		if pv := psTestPreview(p); !strings.Contains(pv, "成功率80%") || !strings.Contains(pv, "费用不退") {
			t.Fatalf("精炼预览应写出成功率与失败不退费：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if p.char.Gold != 100_000-20_000-fee || w.getVouchers(p) != 65 {
			t.Fatalf("精炼 +4 应收 20000+%d 石、35 券：石 %d 券 %d", fee, p.char.Gold, w.getVouchers(p))
		}

		w.setEra(p, Era30)
		cl.take()
		p.menuPage = 0
		w.openTableAExchangeMain(p, npc) // 高级点券商城的「人龙觉醒」页：每行写出点券与石币手续费
		var dragon string
		for _, m := range cl.take() {
			if sw, ok := m.(*proto.ShopWindow); ok && sw.Seq == psSeqExMain {
				for _, it := range sw.Items {
					if strings.HasPrefix(it.Name, "2D") {
						dragon = fmt.Sprintf("%+v", it.Costs) + it.Info
						break
					}
				}
			}
		}
		if !strings.Contains(dragon, "Amount:1000") || !strings.Contains(dragon, "Amount:"+itoa(psFeeGold(tableA2DCostV, 0))) {
			t.Fatalf("2D 人龙觉醒一行应写出 1000 点券、手续费 %d：%q", psFeeGold(tableA2DCostV, 0), dragon)
		}
	})
}
