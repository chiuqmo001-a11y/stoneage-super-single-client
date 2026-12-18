package world

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"sa/server/internal/data"
)

// C1a: 4.0 拍卖行稀有素材不得扫描饲养丛林（7025），避免 5.0+ 素材（如 21746 人鱼的皮）漏入 4.0。
func TestC1AuctionRareExcludesBreedingJungle(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	ids := w.marketRareIDs(Era40)
	if slices.Contains(ids, 21746) {
		t.Fatalf("Era40 marketRareIDs 不得包含饲养丛林 5.0 素材 21746（人鱼的皮）")
	}
	if len(ids) == 0 {
		t.Fatalf("Era40 marketRareIDs 不应为空")
	}
}

// C1b: 深层羽毛 DEEPWARP: 必须经过 eraBlocked，不能把玩家传进超出当前版本封顶（Era40）的 5.0+ 楼层，且被拦时不消耗羽毛。
func TestC1DeepWarpRespectsEraBlocked(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "cd_warp", 10000, 100)

	blockedFloor := -1
	for fl := range w.game.Floors {
		if eraBeyondCap(floorRequiredEra(fl)) {
			blockedFloor = fl
			break
		}
	}
	if blockedFloor < 0 {
		t.Fatalf("未找到高于 Era40 的楼层")
	}
	w.Do(func() {
		p := w.players[int(c.ID)]
		origFloor := p.floor
		slot := data.EquipSlots
		p.inv[slot] = &Item{
			ID:   2400,
			Name: "测试高版本羽毛",
			Arg:  "DEEPWARP:" + strconv.Itoa(blockedFloor) + ",10,10,高版本测试区",
		}
		if !w.tryUseCustomPackOrFeather(p, slot) {
			t.Fatalf("tryUseCustomPackOrFeather 应接管 DEEPWARP 道具")
		}
		if p.floor != origFloor {
			t.Fatalf("越界深层羽毛不应传送：期望留在 %d，实际 %d", origFloor, p.floor)
		}
		if p.inv[slot] == nil {
			t.Fatalf("被版本门禁拦截时不应消耗羽毛")
		}
	})
}

// C2a: 拍卖行成交必须先校验空位与 def 再扣款减库存；宠物样本 Lv1 必须深拷贝。
func TestC2AuctionBuyFullBagNoChargeAndDeepCopyLv1(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "cd_auc", 500_000, 140)

	w.Do(func() {
		p := w.players[int(c.ID)]
		w.setEra(p, Era40)
		p.char.Gold = 5_000_000
		p.char.Fame = 5000 * 100
		w.addVouchers(p, 50000)
		d := w.loadPetEco(p)
		d.GeneEssence = 50000
		w.savePetEco(p, d)

		// 1. 道具：生成确认单后填满背包再执行 Exec，不能扣钱也不能减库存
		lots := w.auctionTabLots(w.getEra(p), 1)
		if len(lots) == 0 {
			lots = w.auctionTabLots(w.getEra(p), 2)
		}
		if len(lots) == 0 {
			t.Fatalf("拍卖行无道具货品可测")
		}
		g := lots[0]
		g.Stock = 2
		plan := w.planAuctionBuy(p, g)
		if plan.Deal == nil || plan.Deal.Exec == nil {
			t.Fatalf("期望生成确认单，实际 %+v", plan)
		}
		fillerDef := w.game.Items[2400]
		if fillerDef == nil {
			for _, it := range w.game.Items {
				fillerDef = it
				break
			}
		}
		for s := data.EquipSlots; s < data.ItemSlots; s++ {
			if p.inv[s] == nil {
				p.inv[s] = w.newItem(fillerDef)
			}
		}
		goldBefore, vouchBefore, stockBefore := p.char.Gold, w.getVouchers(p), g.Stock
		plan.Deal.Exec()
		if p.char.Gold != goldBefore || w.getVouchers(p) != vouchBefore || g.Stock != stockBefore {
			t.Fatalf("满包成交失败时不应扣费或减库存：gold %d->%d, vouch %d->%d, stock %d->%d",
				goldBefore, p.char.Gold, vouchBefore, w.getVouchers(p), stockBefore, g.Stock)
		}

		// 2. 道具 def == nil：同样不扣费不减库存
		for s := data.EquipSlots; s < data.ItemSlots; s++ {
			p.inv[s] = nil
		}
		origID := g.ItemID
		g.ItemID = 999_999_999
		goldBefore, vouchBefore, stockBefore = p.char.Gold, w.getVouchers(p), g.Stock
		plan.Deal.Exec()
		g.ItemID = origID
		if p.char.Gold != goldBefore || w.getVouchers(p) != vouchBefore || g.Stock != stockBefore {
			t.Fatalf("异常 ItemID 时不应扣费或减库存")
		}

		// 3. 宠物购买：Lv1 必须深拷贝，改动买到宠物的 Lv1 不影响拍卖样本
		petLots := w.auctionTabLots(w.getEra(p), 0)
		if len(petLots) == 0 || petLots[0].PetSample == nil {
			t.Fatalf("拍卖行无宠物货品可测")
		}
		pg := petLots[0]
		pg.Stock = 2
		lv1 := [4]int{10, 20, 30, 40}
		pg.PetSample.Lv1 = &lv1
		pplan := w.planAuctionBuy(p, pg)
		if pplan.Deal == nil || pplan.Deal.Exec == nil {
			t.Fatalf("宠物确认单生成失败")
		}
		pplan.Deal.Exec()
		var bought *Pet
		for _, pt := range p.pets.Pets {
			if pt != nil {
				bought = pt
			}
		}
		if bought == nil || bought.Lv1 == nil {
			t.Fatalf("未收到购买的宠物或其 Lv1 为空")
		}
		if bought.Lv1 == pg.PetSample.Lv1 {
			t.Fatalf("PetSample.Lv1 未深拷贝，指针与样本相同")
		}
		bought.Lv1[0] = 999
		if pg.PetSample.Lv1[0] != 10 {
			t.Fatalf("修改买到宠物的 Lv1 污染了样本")
		}
	})
}

// C2b: 随身银行存取必须原子落盘（写库失败时内存石币与存款都不变；成功后双双落库）且家族银行操作不死锁。
func TestC2StorageBankAtomicRollbackAndFamLock(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "cd_bank", 50_000, 100)
	fstore := &failingKVStore{Store: db, fail: true}

	w.Do(func() {
		w.db = fstore
		p := w.players[int(c.ID)]
		p.char.Gold = 50_000

		// 写库失败：不得扣身上石币，也不得增加存款
		if _, ok := w.psBankMove(p, false, 10_000); ok {
			t.Fatalf("模拟 SaveProgressAndKV 失败时应拒绝入账")
		}
		if p.char.Gold != 50_000 || w.getBankGold(p) != 0 {
			t.Fatalf("写库失败后资产被污染：gold=%d bank=%d", p.char.Gold, w.getBankGold(p))
		}

		// 恢复写库：原子提交成功，DB 中角色石币与 KV 存款同时更新
		fstore.fail = false
		if _, ok := w.psBankMove(p, false, 10_000); !ok {
			t.Fatalf("正常存入应成功")
		}
		if p.char.Gold != 40_000 || w.getBankGold(p) != 10_000 {
			t.Fatalf("内存资产不符：gold=%d bank=%d", p.char.Gold, w.getBankGold(p))
		}
		saved, err := db.GetCharacter(context.Background(), p.char.AccountID, p.char.ID)
		if err != nil {
			t.Fatalf("GetCharacter 失败: %v", err)
		}
		if saved.Gold != 40_000 {
			t.Fatalf("角色表石币未随 KV 原子落盘：期望 40000，实际 %d", saved.Gold)
		}

		// 家族银行线安全检查：无家族时 psFamilyLine / psFamilyDonate 正常返回且不死锁
		if in, _, _ := w.psFamilyLine(p); in {
			t.Fatalf("未加入家族时 psFamilyLine 应为 false")
		}
		if _, ok := w.psFamilyDonate(p, 1000); ok {
			t.Fatalf("未加入家族时 psFamilyDonate 应拒绝")
		}
	})
}

// C3: 4.0 庄园与族人红线校验（8.0 宠装拦截、九大庄园 27 支 5v5 守军全通过 Era40 校验、无头目黑暴）。
func TestC3ManorFixes(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "cd_manor", 500_000, 140)

	w.Do(func() {
		p := w.players[int(c.ID)]
		w.setEra(p, Era40)
		p.char.Gold = 500_000

		// 1. 4.0 封顶下 grantBestPetEquip 绝不发放 8.0 宠物装备
		if got := w.grantBestPetEquip(p, 0); got != "" {
			t.Fatalf("Era40 下 grantBestPetEquip 不应发放宠物装备，实际给了 %q", got)
		}

		// 2. 九大庄园 9×3=27 支 5v5 守军全部通过 Era40 合法性校验，且不含头目黑暴 1404/1406/1407
		banned := map[int]bool{1404: true, 1406: true, 1407: true}
		for manorID := 0; manorID < manorCount; manorID++ {
			for round := 0; round < manorRoundsPerMatch; round++ {
				tm := manorVsTeam(manorID, round, manorDefaultClan(manorID))
				if err := w.validateVsTeam(&tm); err != nil {
					t.Fatalf("庄园 %d 第 %d 场守军未通过 validateVsTeam：%v", manorID, round+1, err)
				}
				for _, m := range tm.Members {
					if banned[m.Pet] || banned[m.Spare] || banned[m.Ride] {
						t.Fatalf("庄园 %d 第 %d 场含头目黑暴：%+v", manorID, round+1, m)
					}
				}
			}
		}

		// 3. Era40 模拟族人与 PK 池不含 PetFlag=0 的头目黑暴 1404/1406/1407
		for i := 0; i < 12; i++ {
			eid, name := simClanPetForEra(Era40, i)
			if banned[eid] {
				t.Fatalf("simClanPetForEra(Era40) 含头目黑暴 eid=%d (%s)", eid, name)
			}
		}
		for _, arch := range []string{"dps", "cc", "healer"} {
			_, eids := pkEraPool(Era40, arch)
			for _, eid := range eids {
				if banned[eid] {
					t.Fatalf("pkEraPool(Era40, %s) 含头目黑暴 eid=%d", arch, eid)
				}
			}
		}
	})
}
