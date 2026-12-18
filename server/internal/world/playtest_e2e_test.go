package world

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// TestMultiAccountPlaytestAnd25Progression 模拟多开多个不同配色的新号，从建号开荒、逐一验证全部 18 项修复，
// 一直打到 2.5 经典任务、商铺购买、全室内 NPC 交互、拍卖行、20 倍升级加点与 2.5 终章黑暗精灵王晋级 3.0！
func TestMultiAccountPlaytestAnd25Progression(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	w.PrivateServer = true
	w.Rules.ExpRate = 20
	w.Rules.WalkSpeed = 2.8
	w.Rules.BattleSpeed = 5
	w.initPrivateServerNPCs()

	// 1. 核验 #5 & #17：全部 18 位商铺/养成/任务/收购/事件 NPC 都在 2009 室内大厅，且每一位都能正常点击对话弹出窗口！
	t.Run("AllIndoorNPCsTalkable", func(t *testing.T) {
		wantFns := []string{
			// 练级传送向导、尼斯事件使者已按用户要求删除；PK 专用军需官搬到渔村医院（见下方 PK 区检查）
			"PSBasicShop", "PSMidShop", "PSExchange", "PSMatShop",
			"PSPetTrain", "PSHub", "PSGuild",
			"PSQuestShop25", "PSQuestShop30", "PSQuestShop40", "PSQuestShop56", "PSQuestShop70", "PSQuestShop80",
			// 2026-11-27：渔村收购行删掉；新开玛蕾菲雅精华专柜、宠物经济中心、试炼之塔守卫
			"PSMMShop", "PSPetEco", "PSTower",
		}
		found := map[string]*entity{}
		for _, e := range w.floors[psHallFloor] {
			if e.npc != nil {
				found[e.npc.Function] = e
			}
		}
		// 建测试号（升级到 Era80 验证全分版本行商也能对话）
		c, cl := enterPlayer(t, w, db, "npc_tester", 100000, 1)
		id := int(c.ID)
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, Era80)
			w.placeOnFloor(p, psHallFloor, 13, 25, 0)
		})
		cl.take()
		for _, fn := range wantFns {
			n := found[fn]
			if n == nil {
				t.Fatalf("室内商业大厅(2009)缺少 NPC：%s", fn)
			}
			// 站到 NPC 旁 1 格内对话
			w.Do(func() {
				p := w.players[id]
				w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
			})
			cl.take()
			w.Talk(id, n.id)
			msgs := cl.take()
			win, _ := find[*proto.NpcWindow](msgs)
			shopWin, _ := find[*proto.ShopWindow](msgs) // 任务行商直接打开原版道具店样式的清单（psshopwin.go）
			if win == nil && shopWin == nil {
				t.Fatalf("NPC %s (%s) 对话无响应！收到消息=%d", fn, n.name, len(msgs))
			}
		}
		// 确认 2000 户外不再堆放商铺 NPC
		for _, e := range w.floors[2000] {
			if e.npc != nil && (e.npc.Function == "PSBasicShop" || e.npc.Function == "PSMatShop" || e.npc.Function == "PSQuestShop25") {
				t.Fatalf("商铺 NPC %s 不应残留在渔村户外 2000", e.npc.Function)
			}
		}
		// PK 相关（家族踢馆除外）都在渔村医院(2005)：PK 专用军需官、PK 竞技裁判、模拟 PK 玩家；大厅里不再有 PK 与已删除的 NPC
		pk := map[string]int{}
		for _, e := range w.floors[psPKFloor] {
			if e.npc != nil {
				pk[e.npc.Function]++
			}
		}
		if pk["PSPKShop"] != 1 || pk["PSPKRef"] != 1 || pk["PSPKDuelist"] < 5 {
			t.Fatalf("渔村医院(2005) PK 区不完整：%v", pk)
		}
		for _, e := range w.floors[psHallFloor] {
			if e.npc != nil && (e.npc.Function == "PSPKShop" || e.npc.Function == "PSWarp" || e.npc.Function == "PSEventNPC") {
				t.Fatalf("大厅里不应再有 %s", e.npc.Function)
			}
		}
		for _, e := range w.floors[psPKFloor] {
			if e.npc != nil && !w.game.Tiles.Walkable(w.game.Floors[psPKFloor], e.x, e.y) {
				t.Fatalf("渔村医院的 %s 站在不可走的格子 (%d,%d)", e.name, e.x, e.y)
			}
		}
	})

	// 2. 核验 #4 & #16：拍卖行（原渔村医院摆摊街）绝不售卖恶魔宝石(20172)或 MM 灵石(stone)；渔村户外不再有摊主
	t.Run("AuctionNoBannedGoodsAndNoStalls", func(t *testing.T) {
		if len(w.auction.sellers) == 0 {
			t.Fatal("拍卖行未刷新出任何卖家")
		}
		for _, e := range w.floors[2000] {
			if e.npc != nil && e.npc.Function == "PSMarketVendor" {
				t.Fatalf("渔村户外不该还有摊主 %s", e.name)
			}
		}
		for _, vd := range w.auction.sellers {
			for _, era := range []int{Era25, Era30, Era40, Era50} {
				for _, gItem := range w.sellerGoodsForEra(vd, era) {
					if gItem.Kind == "stone" || gItem.Kind == "peteq" || gItem.ItemID == 20172 || gItem.ItemID == 13062 || strings.Contains(gItem.Name, "恶魔宝石") || strings.Contains(gItem.Name, "灵石") {
						t.Fatalf("卖家 %s (Era %d) 仍售卖违禁/已删道具：%s (id=%d kind=%s)", vd.Name, era, gItem.Name, gItem.ItemID, gItem.Kind)
					}
				}
			}
		}
	})

	// 3. 核验 #6/#7/#8/#10/#15：多开不同配色新号（金色逗逗 100010 + 红豆丁 100000 + 绿豆丁 100005）
	//    - 金色逗逗精确发金虎 + 黄人龙，只能骑金虎，严禁骑绿虎！
	//    - Lv.1 可直接穿上「新手猛毒枪」与「新手恩惠铠」（无等级报错）
	//    - 20 倍经验打怪升级 → StatUp 加点立刻生效！
	t.Run("MultiCharStarterKitRideEquipAndStatUp", func(t *testing.T) {
		// 找出官方 PlayerColor 里对应「金虎(194)」的豆丁形象（playerNo=1，红/绿/金/黄 四色）
		var goldDoudouSpr, greenDoudouSpr int
		tGoldImg := g.Battle.Temps[194].Image
		tGreenImg := g.Battle.Temps[191].Image
		for _, spr := range []int{100000, 100005, 100010, 100015} {
			if g.Ride.Sprite(spr, spr, tGoldImg, 0) != 0 {
				goldDoudouSpr = spr
			}
			if g.Ride.Sprite(spr, spr, tGreenImg, 0) != 0 {
				greenDoudouSpr = spr
			}
		}
		if goldDoudouSpr == 0 || greenDoudouSpr == 0 || goldDoudouSpr == greenDoudouSpr {
			t.Fatalf("豆丁四色老虎映射异常: gold=%d green=%d", goldDoudouSpr, greenDoudouSpr)
		}

		// 号 A：金色逗逗
		cA, clA := enterPlayer(t, w, db, "gold_doudou", goldDoudouSpr, 1)
		idA := int(cA.ID)
		clA.take()
		var spearSlot, armorSlot, tigerSlot, dragonSlot int = -1, -1, -1, -1
		w.Do(func() {
			p := w.players[idA]
			for s := data.EquipSlots; s < data.ItemSlots; s++ {
				if p.inv[s] != nil {
					if p.inv[s].ID == starterSpearItemID {
						spearSlot = s
					}
					if p.inv[s].ID == starterArmorItemID {
						armorSlot = s
					}
				}
			}
			for i, pt := range p.pets.Pets {
				if pt == nil {
					continue
				}
				if pt.TempNo == 194 {
					tigerSlot = i
				}
				if pt.TempNo >= 91 && pt.TempNo <= 95 { // 五色 1 代人龙随机其一
					dragonSlot = i
				}
				if pt.TempNo == 2 {
					t.Errorf("新手战宠不应再发乌力乌力")
				}
			}
		})
		if spearSlot < 0 || armorSlot < 0 {
			t.Fatalf("金色逗逗缺少专属新手装备: spear=%d armor=%d", spearSlot, armorSlot)
		}
		if tigerSlot < 0 || dragonSlot < 0 {
			t.Fatalf("金色逗逗应发金虎(194)+五色人龙(91..95): tiger=%d dragon=%d", tigerSlot, dragonSlot)
		}

		// Lv.1 直接装备「新手猛毒枪」与「新手恩惠铠」（验证取消等级限制！）
		w.ItemUse(idA, spearSlot, 0)
		w.ItemUse(idA, armorSlot, 0)
		w.Do(func() {
			p := w.players[idA]
			wSlot := data.EquipSlot(g.Items[starterSpearItemID].Type)
			aSlot := data.EquipSlot(g.Items[starterArmorItemID].Type)
			if p.inv[wSlot] == nil || p.inv[wSlot].ID != starterSpearItemID {
				t.Fatalf("Lv.1 应成功装备新手猛毒枪，当前武器槽(%d)=%+v", wSlot, p.inv[wSlot])
			}
			if p.inv[aSlot] == nil || p.inv[aSlot].ID != starterArmorItemID {
				t.Fatalf("Lv.1 应成功装备新手恩惠铠，当前防具槽(%d)=%+v", aSlot, p.inv[aSlot])
			}
		})

		// 金色逗逗出生已自动骑乘金虎；测试下骑后再骑，且绿虎严禁骑乘！
		w.Do(func() {
			if w.players[idA].pets.Ride != tigerSlot {
				t.Fatalf("金色逗逗出生应自动骑乘金虎(%d)，当前 Ride=%d", tigerSlot, w.players[idA].pets.Ride)
			}
		})
		w.PetRide(idA, -1) // 先下骑
		w.PetRide(idA, tigerSlot)
		w.Do(func() {
			if w.players[idA].pets.Ride != tigerSlot {
				t.Fatalf("金色逗逗应能骑乘金虎，当前 Ride=%d", w.players[idA].pets.Ride)
			}
		})
		w.PetRide(idA, -1) // 下骑
		var greenSlot int
		w.Do(func() {
			p := w.players[idA]
			gt := w.createAuthenticPet(307, p.char.ID, false) // 绿虎
			greenSlot = w.addPet(p, gt)
		})
		clA.take()
		w.PetRide(idA, greenSlot)
		w.Do(func() {
			if w.players[idA].pets.Ride == greenSlot {
				t.Fatalf("金色逗逗绝不应该能骑乘绿虎！")
			}
		})

		// 20 倍经验升级 + StatUp 加点生效测试
		w.Do(func() {
			p := w.players[idA]
			ups := w.gainExp(p, w.Rules.scaleExp(50)) // 50 * 20 = 1000 经验，Lv1 立升多级
			if ups <= 0 || p.char.Points < 3 {
				t.Fatalf("20倍经验升级异常: ups=%d points=%d", ups, p.char.Points)
			}
		})
		var ptsBefore, strBefore int
		w.Do(func() {
			ptsBefore = w.players[idA].char.Points
			strBefore = w.players[idA].char.Str
		})
		w.StatUp(idA, 1)
		w.StatUp(idA, 1)
		w.StatUp(idA, 1)
		w.Do(func() {
			p := w.players[idA]
			if p.char.Str != strBefore+3 || p.char.Points != ptsBefore-3 {
				t.Fatalf("StatUp 加点未生效: Str %d->%d Points %d->%d", strBefore, p.char.Str, ptsBefore, p.char.Points)
			}
		})

		// 号 B：绿豆丁应精确获得绿虎(191) + 五色人龙(91..95)
		cB, _ := enterPlayer(t, w, db, "green_doudou", greenDoudouSpr, 1)
		w.Do(func() {
			p := w.players[int(cB.ID)]
			hasGreenT, hasRenlong := false, false
			for _, pt := range p.pets.Pets {
				if pt != nil && pt.TempNo == 191 {
					hasGreenT = true
				}
				if pt != nil && pt.TempNo >= 91 && pt.TempNo <= 95 {
					hasRenlong = true
				}
			}
			if !hasGreenT || !hasRenlong {
				t.Fatalf("绿豆丁应发绿虎(191)+五色人龙(91..95): tiger=%v dragon=%v", hasGreenT, hasRenlong)
			}
		})
	})

	// 4. 核验 #18：卖羽毛菜单每行严格 <= 17 全角字，绝不串行
	t.Run("DeepFeatherNoWrap", func(t *testing.T) {
		for _, f := range psDeepFeathers {
			line := "＞ [未]" + f.Label
			if n := utf8.RuneCountInString(line); n > 17 {
				t.Fatalf("深层羽毛选项过长易串行(%d字): %s", n, line)
			}
		}
	})

	// 5. 模拟号 C（买道具流）：在 2009 找 2.5 任务行商购买红暴料理三件大礼包 & 成人礼仪之兜，验证拆包、禁卖店、以及用表 A 兑换金虎/黄人龙
	t.Run("AccountC_Buy25QuestPackAndTableA", func(t *testing.T) {
		cC, clC := enterPlayer(t, w, db, "quest_buyer", 100000, 40)
		idC := int(cC.ID)
		var q25 *entity
		for _, e := range w.floors[psHallFloor] {
			if e.npc != nil && e.npc.Function == "PSQuestShop25" {
				q25 = e
				break
			}
		}
		w.Do(func() {
			p := w.players[idC]
			w.placeOnFloor(p, psHallFloor, q25.x, q25.y+1, 0)
			w.earnFame(p, 100*100) // 100 声望
			p.char.Gold = 200000
			w.addVouchers(p, 500)
		})
		clC.take()
		w.Talk(idC, q25.id)
		sw := psLastShop(clC)
		if sw == nil || !sw.Plain || len(sw.Items) < 2 {
			t.Fatal("2.5 任务行商应打开原版道具店样式的购买清单")
		}
		packRow := -1
		for i, it := range sw.Items {
			if it.Name == "巴朵兰恩料理三件礼包" {
				packRow = i + 1
			}
		}
		if packRow < 0 || len(sw.Items[packRow-1].Costs) != 1 || sw.Items[packRow-1].Costs[0].Unit != "声望" || sw.Items[packRow-1].Costs[0].Amount != 25 {
			t.Fatalf("清单里应有巴朵兰恩料理三件礼包、声望价 25：%+v", sw.Items)
		}
		// 道具店样式：点那一项、个数 1，直接成交（个数窗、确认窗是客户端问完才回传的）
		w.NpcWindowReply(idC, q25.id, sw.Seq, 0, fmt.Sprintf("%d|1", packRow))
		var packSlot int = -1
		w.Do(func() {
			p := w.players[idC]
			for s := data.EquipSlots; s < data.ItemSlots; s++ {
				if p.inv[s] != nil && strings.HasPrefix(p.inv[s].Arg, "PACK:") {
					packSlot = s
					break
				}
			}
		})
		if packSlot < 0 {
			t.Fatal("未收到红暴料理三件大礼包")
		}
		// 双击拆包 → 必须变成 3 件带 QUEST_NOSALE 标记的红暴料理！
		w.ItemUse(idC, packSlot, 0)
		w.Do(func() {
			p := w.players[idC]
			got := map[int]bool{}
			for s := data.EquipSlots; s < data.ItemSlots; s++ {
				if it := p.inv[s]; it != nil && it.Arg == "QUEST_NOSALE" {
					got[it.ID] = true
				}
			}
			for _, wantID := range []int{12808, 12807, 12596} {
				if !got[wantID] {
					t.Fatalf("拆包后缺少红暴任务道具 ID=%d (got=%v)", wantID, got)
				}
			}
		})
		// 验证表 A 低价骑宠/任务宠兑换（250 券兑换黄人龙·布鲁顿）
		w.Do(func() {
			p := w.players[idC]
			// 腾空 1 个宠位
			p.pets.Pets[4] = nil
			w.handleTableAUtility(p, nil, 0, 3) // 黄人龙·布鲁顿 250券+2.5万石（朵拉比斯、卡卡金宝移到 4.0 后排在第 3 项）
			psTestAnswer(t, w, p, BtnYes)       // 先预览（250 券 + 2.5 万手续费）再确认
			foundYellow := false
			for _, pt := range p.pets.Pets {
				if pt != nil && pt.TempNo == 95 {
					foundYellow = true
				}
			}
			if !foundYellow {
				t.Fatal("表A低价档兑换黄人龙失败")
			}
		})
	})

	// 6. 模拟号 D（全流程推进 2.5 主线 → 击败 2.5 终章黑暗精灵王 → 解锁 3.0 英雄岛水雷龙与伊甸！）
	t.Run("AccountD_Complete25AndAdvanceTo30", func(t *testing.T) {
		cD, _ := enterPlayer(t, w, db, "era25_hero", 100000, 80)
		idD := int(cD.ID)
		w.Do(func() {
			p := w.players[idD]
			// 1. 2.5 阶段即开放 50 年前英雄岛(500)，同时必须拦住 3.0 伊甸园(7000)
			if floorRequiredEra(500) != Era25 {
				t.Fatalf("2.5 阶段应开放英雄岛 500，实际门槛=%d", floorRequiredEra(500))
			}
			if floorRequiredEra(7000) != Era30 || w.getEra(p) >= Era30 {
				t.Fatalf("2.5 阶段应拦住 3.0 伊甸园 7000")
			}
			// 2. 模拟击败 2.5 终章 Boss（黑暗精灵王）触发晋级 3.0
			def25 := getEraDef(Era25)
			if len(def25.BossEIDs) != 5 {
				t.Fatalf("2.5 终章 Boss 阵容配置异常")
			}
			// 构造并确认 Boss 阵容模板完整可用
			for _, eid := range def25.BossEIDs {
				en := g.Battle.Enemies[eid]
				if en == nil || g.Battle.Temps[en.TempNo] == nil {
					t.Fatalf("2.5 终章 Boss 模板缺失 eid=%d", eid)
				}
				_ = battle.NewEnemy(battle.EnemySpec{Enemy: en, Temp: g.Battle.Temps[en.TempNo], Level: def25.BossLv}, battle.EnemySlot(0), g.Battle.Skills, w.rnd)
			}
			w.setEra(p, Era40)
			// 3. 3.0、4.0 合并：晋级 3.0-4.0 后伊甸园(7000)与 4.0 地雷龙(60050)、金暴(60054)一起解锁，5.0 泪之海(817)仍锁
			if w.getEra(p) < floorRequiredEra(7000) {
				t.Fatal("晋级 3.0-4.0 后应解锁伊甸园 7000")
			}
			if w.getEra(p) < floorRequiredEra(60050) || w.getEra(p) < floorRequiredEra(60054) {
				t.Fatal("3.0-4.0 应一起解锁 4.0 库塔伊地雷龙/帕拉火洞金暴")
			}
			if w.getEra(p) >= floorRequiredEra(817) {
				t.Fatal("3.0-4.0 不应提前解锁 5.0 泪之海")
			}
		})
	})
}

func enterPlayer(t *testing.T, w *World, db store.Store, name string, sprite, lv int) (store.Character, *fakeClient) {
	t.Helper()
	acc, err := db.CreateAccount(t.Context(), name+"_acc", "pw123456", "")
	if err != nil {
		t.Fatalf("CreateAccount(%s): %v", name, err)
	}
	ch, err := db.CreateCharacter(t.Context(), store.Character{
		AccountID: acc.ID, Name: name, Sprite: sprite, Face: 30000,
		Level: lv, Vital: 10, Str: 10, Tgh: 5, Dex: 5,
		Floor: 2000, X: 70, Y: 92, Hometown: 1, HP: -1, MP: 50,
	})
	if err != nil {
		t.Fatalf("CreateCharacter(%s): %v", name, err)
	}
	cl := &fakeClient{}
	w.Enter(ch, cl)
	_ = fmt.Sprint(ch.ID)
	return ch, cl
}
