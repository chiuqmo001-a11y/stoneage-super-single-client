package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// pshall_test.go：2026-11-27 24H 大厅重整（派工单 hall，A–H 各项）的断言。

// psHallSetup 开一个在大厅的角色（不富有：各项自己配）。
func psHallSetup(t *testing.T, name string) (*World, int, *fakeClient) {
	t.Helper()
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, name, 100000, 140)
	return w, int(c.ID), cl
}

// psWinText 送出的最后一个 NpcWindow 的文字。
func psLastNpcWin(cl *fakeClient) *proto.NpcWindow {
	var out *proto.NpcWindow
	for _, m := range cl.take() {
		if nw, ok := m.(*proto.NpcWindow); ok {
			out = nw
		}
	}
	return out
}

func psLastShop(cl *fakeClient) *proto.ShopWindow {
	var out *proto.ShopWindow
	for _, m := range cl.take() {
		if sw, ok := m.(*proto.ShopWindow); ok {
			out = sw
		}
	}
	return out
}

func psChats(cl *fakeClient) string {
	var sb strings.Builder
	for _, m := range cl.take() {
		if c, ok := m.(*proto.ChatMsg); ok {
			sb.WriteString(c.Text + "\n")
		}
	}
	return sb.String()
}

func psInvCount(p *entity, id int) int {
	n := 0
	for _, it := range p.inv {
		if it != nil && it.ID == id {
			n++
		}
	}
	return n
}

// ---------------- A. 初级军需官：声望智慧果四档、忠诚药；常规宠技与全宠恢复忠诚拿掉 ----------------

func TestHallA_FruitAndLoyalty(t *testing.T) {
	w, id, cl := psHallSetup(t, "hall_a")
	basic := psFindNPC(w, "PSBasicShop")
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, basic.x, basic.y+1, 0)
		cl.take()
		w.psTalk(p, basic)
	})
	sw := psLastShop(cl)
	if sw == nil || !sw.Plain || len(sw.Sections) != 6 || !strings.Contains(sw.Sections[0].Title, "智慧果") || !strings.Contains(sw.Sections[1].Title, "忠诚药") {
		t.Fatalf("初级军需官：智慧果（声望）、忠诚药各一页，不再有常规宠技：%+v", sw)
	}
	for _, sec := range sw.Sections {
		if strings.Contains(sec.Title, "宠技") {
			t.Fatalf("不再有常规宠技：%+v", sec)
		}
	}
	// 四档：1.5/2/3/5 倍，100/200/300/500 声望，每颗 1 小时
	want := []struct{ fame, power int }{{100, 50}, {200, 100}, {300, 200}, {500, 400}}
	if len(psFruitPacks) != len(want) {
		t.Fatalf("智慧果应只留四档：%+v", psFruitPacks)
	}
	for i, wnt := range want {
		of := psFruitPacks[i]
		def := w.game.Items[of.ItemID]
		if def == nil || of.Fame != wnt.fame || of.Count != 5 || argNum(def.Argument, "增", 0) != wnt.power || argNum(def.Argument, "分", 0) != 60 || def.UseFunc != "ITEM_Addexp" {
			t.Errorf("第 %d 档应是 %d 声望、5 个、增%d分60：%+v %+v", i+1, wnt.fame, wnt.power, of, def)
		}
	}
	if d := w.game.Items[psFruit3x1h]; d == nil || d.Argument != "增200分60" || strings.Contains(d.Name, "双倍") || strings.Contains(d.Name, "三倍智慧之果") {
		t.Fatalf("3 倍 1 小时智慧果要新登记（名字不能和原版双倍 / 三倍智慧之果混淆）：%+v", d)
	}
	if sw.Sections[0].Count != 4 || sw.Items[3].Costs[0].Amount != 500 || sw.Items[3].Costs[0].Unit != "声望" {
		t.Fatalf("智慧果页应是声望价四项：%+v", sw)
	}
	// 声望不够：提示、不扣
	w.Do(func() { w.players[id].char.Fame = 299 * 100 })
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, "3|1")
	if msg := psChats(cl); !strings.Contains(msg, "声望不足") {
		t.Fatalf("声望不够买 3 倍应提示：%q", msg)
	}
	// 买 3 倍一包、拆开、吃一颗：学习经验的能力 +200%、60 分钟
	w.Do(func() {
		p := w.players[id]
		p.char.Fame = 300 * 100
		w.handleFruitPackBuy(p, 3)
		if p.char.Fame != 0 {
			t.Fatalf("买 3 倍应扣 300 声望：剩 %d", p.char.Fame/100)
		}
		pack := -1
		for i, it := range p.inv {
			if it != nil && strings.HasPrefix(it.Arg, "PACK:") {
				pack = i
			}
		}
		if pack < 0 || !w.tryUseCustomPackOrFeather(p, pack) || psInvCount(p, psFruit3x1h) != 5 {
			t.Fatalf("礼包拆开应得 5 颗 3 倍智慧果：%v", p.inv)
		}
	})
	var slot int
	w.Do(func() {
		for i, it := range w.players[id].inv {
			if it != nil && it.ID == psFruit3x1h {
				slot = i
			}
		}
	})
	w.ItemUse(id, slot, 0)
	w.Do(func() {
		if a := w.players[id].addExp; a.power != 200 || a.secs != 3600 {
			t.Fatalf("吃 3 倍智慧果应是 +200%%、3600 秒：%+v", a)
		}
	})

	// 忠诚药：忠诚之心 50 声望（+50）、叛逆之心 10 声望（−20）
	if len(psLoyaltyOffers) != 2 || psLoyaltyOffers[0] != (psLoyaltyOffer{20176, 50}) || psLoyaltyOffers[1] != (psLoyaltyOffer{1625, 10}) {
		t.Fatalf("忠诚药清单不对：%+v", psLoyaltyOffers)
	}
	w.Do(func() {
		p := w.players[id]
		p.char.Fame = 60 * 100
		w.handleLoyaltyBuy(p, 1)
		w.handleLoyaltyBuy(p, 2)
		if p.char.Fame != 0 || psInvCount(p, 20176) != 1 || psInvCount(p, 1625) != 1 {
			t.Fatalf("各买一个应扣 60 声望：剩 %d", p.char.Fame/100)
		}
		pt := w.createAuthenticPet(54, p.char.ID, false)
		pt.Level = 100 // 等级高、忠诚低：看得到加减
		pt.VariableAI = 0
		p.pets.Pets[4] = pt
	})
	use := func(itemID int) (before, after int) {
		var bag int
		w.Do(func() {
			p := w.players[id]
			before = w.petLoyalty(p, p.pets.Pets[4])
			for i, it := range p.inv {
				if it != nil && it.ID == itemID {
					bag = i
				}
			}
		})
		w.ItemUse(id, bag, 5)
		w.Do(func() { p := w.players[id]; after = w.petLoyalty(p, p.pets.Pets[4]) })
		return
	}
	if b, a := use(20176); a-b < 44 || a-b > 56 {
		t.Fatalf("忠诚之心应让忠诚约 +50：%d → %d", b, a)
	}
	if b, a := use(1625); b-a < 17 || b-a > 23 {
		t.Fatalf("叛逆之心应让忠诚约 −20：%d → %d", b, a)
	}
	w.Do(func() {
		if p := w.players[id]; psInvCount(p, 20176)+psInvCount(p, 1625) != 0 {
			t.Fatal("忠诚药用完应消失")
		}
	})
}

// ---------------- B. 中级点券商城：不卖智慧果；骑乘证 17 种用正式名字；4.0 九大家族骑宠拿到证后真的骑得上 ----------------

func TestHallB_MidShopAndRideCerts(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "hall_b")
	mid := psFindNPC(w, "PSMidShop")
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, EraCleared) // 17 行全开放才有三页（5.0 以后的行在纪元没到时整行不出现，见 eraveil_test.go）
		w.placeOnFloor(p, psHallFloor, mid.x, mid.y+1, 0)
		cl.take()
		w.psTalk(p, mid)
	})
	// 中级点券商城是一张分页的道具店样式清单（神装 T1～T4、骑乘证、洗点各占几页），不再卖智慧果
	sw := psLastShop(cl)
	if sw == nil || !sw.Plain || sw.Seq != psSeqMidMain || strings.Contains(fmt.Sprintf("%+v", sw.Items), "智慧果") || len(sw.Sections) != len(psQuestEquipTiers)+3 {
		t.Fatalf("中级点券商城不再卖智慧果（剩神装、骑乘证、洗点、极品人卡四类）：%+v", sw)
	}
	// 骑乘证 17 行在中间那一节里，没有俗称，帖拉所伊朵要写人物五转
	ridesAt := secStart(sw, len(psQuestEquipTiers))
	if sw.Sections[len(psQuestEquipTiers)].Count != 17 {
		t.Fatalf("骑乘证应是 17 行：%+v", sw.Sections)
	}
	rideRows := sw.Items[ridesAt-1 : ridesAt-1+17]
	for _, nick := range []string{"机暴", "红暴", "蓝暴", "金暴", "蓝龙", "红蛙", "蓝人龙"} {
		if strings.Contains(fmt.Sprintf("%+v", rideRows), nick) {
			t.Errorf("骑乘证清单不该有俗称「%s」", nick)
		}
	}
	for _, it := range rideRows {
		if it.Act != psActDeal || it.UnitText != "宠物" || it.PriceText != "1 只" || len(it.Costs) != 0 {
			t.Errorf("骑乘证一行应是 名称｜宠物｜1 只、不收钱、点一下进确认：%+v", it)
		}
	}
	if it := rideRows[2]; it.Name != "帖拉所伊朵骑乘证" || !strings.Contains(it.Info, "人物要 5 转以上") {
		t.Errorf("帖拉所伊朵那一行要写人物五转的条件：%+v", it)
	}

	// 4.0 九大家族七种：交 1 转 Lv140 本体学证（出战中的不收），学会后两种人物形象都骑得上
	newOnes := map[string]bool{"玛恩摩洛斯": true, "朵拉比斯": true, "拉奇鲁哥": true, "扬奇洛斯": true, "卡达鲁卡斯": true, "卡卡金宝": true, "格尔格": true}
	for i, r := range psAllRideCertsV2 {
		if !newOnes[r.Name] {
			continue
		}
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, Era40)
			p.pets.Licence = [3]uint32{}
			tmp := w.game.Battle.Temps[r.ReqTempNo]
			if tmp == nil {
				t.Fatalf("%s 模板 %d 不存在", r.Name, r.ReqTempNo)
			}
			if p.char.Sprite = 100000; w.mountSprite(p, tmp.Image) != 0 {
				t.Fatalf("没证不该骑得上 %s", r.Name)
			}
			if info := w.rideInfo(p, &Pet{Sprite: tmp.Image, Level: 1, VariableAI: 10000}); !strings.Contains(info, "中级点券商城办骑乘证") {
				t.Errorf("没证时的提示要指向骑乘证：%s", info)
			}
			body := &Pet{Name: r.Name, TempNo: r.ReqTempNo, Trans: 1, Level: 140, Sprite: tmp.Image}
			p.pets.Pets = [PetSlots]*Pet{body, nil, nil, nil, nil}
			p.pets.Battle, p.pets.Ride = 0, -1
			w.handleRideCertV2(p, nil, 0, i+1)
			if p.psPending != nil || p.pets.Licence[0]&(1<<r.Bit) != 0 {
				t.Fatalf("出战中的 %s 不该被收走", r.Name)
			}
			p.pets.Battle = -1
			w.handleRideCertV2(p, nil, 0, i+1)
			pv := psTestPreview(p)
			if !strings.Contains(pv, r.Name) || strings.Contains(pv, "点券") && !strings.Contains(pv, "不收点券") {
				t.Fatalf("%s 骑乘证预览：%q", r.Name, pv)
			}
			psTestAnswer(t, w, p, BtnYes)
			if p.pets.Licence[0]&(1<<r.Bit) == 0 || p.pets.Pets[0] != nil {
				t.Fatalf("交了 1 转 140 %s 应学到位元 %d", r.Name, r.Bit)
			}
			for _, sp := range []int{100000, 100020, 100700} {
				p.char.Sprite = sp
				if w.mountSprite(p, tmp.Image) == 0 {
					t.Errorf("人物形象 %d 学了 %s 证应骑得上", sp, r.Name)
				}
			}
			p.char.Sprite = 100000
		})
	}
	// 高级点券商城卖的朵拉比斯、卡卡金宝（enemy 341 / 325）就是骑乘证要的模板
	for _, u := range tableAUtilityPets {
		if u.Name == "朵拉比斯" || u.Name == "卡卡金宝" {
			en := w.game.Battle.Enemies[u.EID]
			ok := false
			for _, r := range psAllRideCertsV2 {
				ok = ok || en != nil && r.ReqTempNo == en.TempNo
			}
			if !ok {
				t.Errorf("商城卖的 %s 要能走骑乘证", u.Name)
			}
		}
	}
}

// 所有单机 NPC 第一层选单、骑乘证、高级点券商城不出现宠物俗称；玛蕾菲雅不写 MM。
func TestHallB_NoNicknamesInMenus(t *testing.T) {
	w, id, cl := psHallSetup(t, "hall_b2")
	nicks := []string{"机暴", "红暴", "蓝暴", "金暴", "机豹", "MM", "蓝人龙", "红人龙", "绿人龙"}
	var texts []string
	npcs := map[string]*entity{}
	for _, d := range psHallNPCs() {
		npcs[d.fn] = psFindNPC(w, d.fn)
	}
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, EraCleared)
		for _, d := range psHallNPCs() {
			n := npcs[d.fn]
			w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
			cl.take()
			w.psTalk(p, n)
			if m := psLastNpcWin(cl); m != nil {
				texts = append(texts, m.Text)
			}
		}
		ex := npcs["PSExchange"]
		w.placeOnFloor(p, psHallFloor, ex.x, ex.y+1, 0)
		cl.take()
		w.openTableAExchangeMain(p, ex) // 高级点券商城：每一页的页头、每一行的名称与说明
		w.openRideCertV2Menu(p, ex)
		for _, m := range cl.take() {
			switch v := m.(type) {
			case *proto.NpcWindow:
				texts = append(texts, v.Text)
			case *proto.ShopWindow:
				texts = append(texts, fmt.Sprintf("%+v", v))
			}
		}
		for _, r := range psAllRideCertsV2 {
			texts = append(texts, r.Label)
		}
		for fl := 1; fl <= towerMaxFloor; fl++ {
			title, _, _, rw := towerStageInfo(fl)
			texts = append(texts, title, rw.petName)
		}
	})
	for _, tx := range texts {
		for _, nk := range nicks {
			if strings.Contains(tx, nk) {
				t.Errorf("选单文字还有俗称「%s」：%q", nk, tx)
			}
		}
	}
}

// ---------------- C. 高级点券商城：年兽 / 四圣兽 / 魔兽只卖蛋 ----------------

func TestHallC_PetEggs(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "hall_c")
	ex := psFindNPC(w, "PSExchange")
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, ex.x, ex.y+1, 0)
		w.addVouchers(p, 100000)
		p.char.Gold = 5_000_000
		p.pets.Pets = [PetSlots]*Pet{}
		p.pets.Battle, p.pets.Ride = -1, -1

		// 高级点券商城分页清单：年兽、四圣兽、魔兽原来直接挑一只的入口不在了，只卖蛋；魔兽之蛋 5.0 前照样列出、锁住（用户 2026-11-28 定）
		eggRow := func(name string) *proto.ShopItem {
			cl.take()
			w.openTableAExchangeMain(p, ex)
			sw := psLastShop(cl)
			if sw == nil || !sw.Plain || sw.Seq != psSeqExMain {
				t.Fatalf("高级点券商城应是原版道具店样式的清单：%+v", sw)
			}
			if strings.Contains(fmt.Sprintf("%+v", sw), "殿堂") {
				t.Fatal("不该再有「殿堂」")
			}
			for i := range sw.Items {
				if sw.Items[i].Name == name {
					return &sw.Items[i]
				}
			}
			return nil
		}
		for _, era := range []int{Era25, Era40} {
			w.setEra(p, era)
			if eggRow("四圣兽之蛋") == nil || eggRow("年兽之蛋") == nil && eggRow("马年兽之蛋") == nil {
				t.Fatalf("纪元 %d 的高级点券商城：四圣兽之蛋、年兽之蛋要列出", era)
			}
			if mg := eggRow("魔兽之蛋"); mg == nil || !psVerLocked(*mg) {
				t.Fatalf("纪元 %d 魔兽之蛋应列出并锁住（版本未到）：%+v", era, mg)
			}
		}
		w.setEra(p, Era50)
		if mg := eggRow("魔兽之蛋"); mg == nil || mg.Sealed {
			t.Fatalf("5.0 起高级点券商城要有能买的魔兽之蛋：%+v", mg)
		}

		// 四圣兽之蛋：版本 4.0；2.5 买不到、3.0–4.0 但没 5 转 140 买不到
		if psSacredEgg.MinEra != Era40 || psSacredEgg.ReqTrans != 5 || psSacredEgg.ReqLv != 140 || psSacredEgg.CostV != 3000 || len(psSacredEgg.Pets) != 4 {
			t.Fatalf("四圣兽之蛋规格不对：%+v", psSacredEgg)
		}
		for _, c := range []struct{ era, trans, lv int }{{Era25, 5, 140}, {Era40, 4, 140}, {Era40, 5, 139}} {
			w.setEra(p, c.era)
			p.char.Trans, p.char.Level = c.trans, c.lv
			if r := w.planBuyPetEgg(p, psSacredEgg); r.Deal != nil {
				t.Errorf("纪元 %d、%d 转 Lv%d 不该买得到四圣兽之蛋", c.era, c.trans, c.lv)
			}
		}
		w.setEra(p, Era40)
		p.char.Trans, p.char.Level = 5, 140
		r := w.planBuyPetEgg(p, psSacredEgg)
		if r.Deal == nil || r.Deal.Pay.Voucher != 3000 || r.Deal.fee() != psFeeGold(3000, 0) {
			t.Fatalf("3.0–4.0 + 5 转 140 应买得到四圣兽之蛋（价格同原来单只）：%+v", r)
		}
		v0, g0 := w.getVouchers(p), p.char.Gold
		r.Deal.Exec()
		if psInvCount(p, psSacredEgg.ItemID) != 1 || w.getVouchers(p) != v0-3000 || p.char.Gold != g0-psFeeGold(3000, 0) {
			t.Fatal("买蛋应扣 3000 券 + 手续费、蛋放进背包")
		}
		// 蛋不能卖店
		var bag int
		for i, it := range p.inv {
			if it != nil && it.ID == psSacredEgg.ItemID {
				bag = i
			}
		}
		if isPSPetEgg(p.inv[bag]) == false {
			t.Fatal("isPSPetEgg 应认得四圣兽之蛋")
		}
		shop := (*entity)(nil)
		for _, o := range w.floors[2000] {
			if o.npc != nil && o.npc.Function == "ItemShop" {
				shop = o
				break
			}
		}
		if shop != nil && w.shopSell(p, shop, fmt.Sprint(bag)) {
			t.Fatal("宠物蛋不能卖店")
		}
		// 宠物栏满：开不了、不消耗
		for i := range p.pets.Pets {
			p.pets.Pets[i] = w.createAuthenticPet(54, p.char.ID, false)
		}
	})
	var bag int
	w.Do(func() {
		for i, it := range w.players[id].inv {
			if it != nil && it.ID == psSacredEgg.ItemID {
				bag = i
			}
		}
		cl.take()
	})
	w.ItemUse(id, bag, 0)
	w.Do(func() {
		p := w.players[id]
		if psInvCount(p, psSacredEgg.ItemID) != 1 {
			t.Fatal("宠物栏满时蛋不该用掉")
		}
		if msg := psChats(cl); !strings.Contains(msg, "宠物栏满了") {
			t.Fatalf("宠物栏满要提示：%q", msg)
		}
		p.pets.Pets = [PetSlots]*Pet{}
	})

	// 打开：四只等机率、Lv1、照官方规则（成长落在原版 −2..+2 内）
	seen := map[string]int{}
	for range 200 {
		w.Do(func() {
			p := w.players[id]
			p.pets.Pets = [PetSlots]*Pet{}
			it := w.newItem(w.game.Items[psSacredEgg.ItemID])
			slot := w.addItem(p.inv, it)
			if !w.tryOpenPetEgg(p, slot) || psInvCount(p, psSacredEgg.ItemID) != 1 { // 原本那颗还在
				t.Fatal("开蛋应用掉这一颗")
			}
			pt := p.pets.Pets[0]
			if pt == nil || pt.Level != 1 {
				t.Fatalf("开出来应是 Lv1 宠物：%+v", pt)
			}
			tmp := w.game.Battle.Temps[pt.TempNo]
			for k := range 4 {
				if pt.Alloc[k] < tmp.Base[k]-2 || pt.Alloc[k] > tmp.Base[k]+2 {
					t.Fatalf("成长要在原版 −2..+2：%v vs %v", pt.Alloc, tmp.Base)
				}
			}
			seen[pt.Name]++
		})
	}
	if len(seen) != 4 {
		t.Fatalf("四圣兽之蛋 200 次应四只都开得出来：%v", seen)
	}
	for name, n := range seen {
		if n < 25 {
			t.Errorf("四只应等机率（200 次每只约 50）：%s 只有 %d", name, n)
		}
	}

	// 年兽之蛋：每种一颗，开出该年兽四色之一；纪元门槛照原来的
	for _, d := range psZodiacEggs {
		if d.CostV != 1500 || len(d.Pets) != 4 {
			t.Errorf("%s 应 1500 券、四色：%+v", d.Name, d)
		}
	}
	horse := map[string]bool{}
	for range 60 {
		w.Do(func() {
			p := w.players[id]
			p.pets.Pets = [PetSlots]*Pet{}
			slot := w.addItem(p.inv, w.newItem(w.game.Items[psZodiacEggs[0].ItemID]))
			w.tryOpenPetEgg(p, slot)
			horse[p.pets.Pets[0].Name] = true
		})
	}
	if len(horse) != 4 || !horse["葛雷基欧"] || !horse["葛雷马恩"] {
		t.Fatalf("马年兽之蛋应开出四色葛雷：%v", horse)
	}
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		if r := w.planBuyPetEgg(p, psZodiacEggs[1]); r.Deal != nil {
			t.Error("羊年兽之蛋 5.0 才买得到")
		}
		// 魔兽之蛋：5.0 只开得出 5.0 的两只
		w.setEra(p, Era50)
		got := map[string]bool{}
		for range 60 {
			p.pets.Pets = [PetSlots]*Pet{}
			slot := w.addItem(p.inv, w.newItem(w.game.Items[psMagicEgg.ItemID]))
			w.tryOpenPetEgg(p, slot)
			got[p.pets.Pets[0].Name] = true
		}
		if len(got) != 2 || !got["赫拉克勒斯"] || !got["翟贝里恩"] {
			t.Fatalf("5.0 的魔兽之蛋只开得出赫拉克勒斯、翟贝里恩：%v", got)
		}
		// 拿到别人给的魔兽之蛋但还没到 5.0：不消耗
		w.setEra(p, Era40)
		p.pets.Pets = [PetSlots]*Pet{}
		slot := w.addItem(p.inv, w.newItem(w.game.Items[psMagicEgg.ItemID]))
		w.tryOpenPetEgg(p, slot)
		if p.inv[slot] == nil || p.pets.Pets[0] != nil {
			t.Fatal("4.0 开不出魔兽之蛋，蛋要留着")
		}
	})
	// 红线：兑换限定宠永不可野外捕捉——改卖蛋没有动到禁捕表（petfight.go exchangeOnlyPetTemps）
	for _, d := range psAllPetEggs() {
		for _, pt := range d.Pets {
			en := w.game.Battle.Enemies[pt.EID]
			if en == nil {
				t.Fatalf("%s 的 %s（enemy %d）不存在", d.Name, pt.Name, pt.EID)
			}
			if !exchangeOnlyPetTemps[en.TempNo] && !isPurgedPrivatePetTemp(en.TempNo) {
				t.Logf("注意：%s 的 %s（模板 %d）不在兑换限定禁捕表里（原本就这样，这一单没改）", d.Name, pt.Name, en.TempNo)
			}
		}
	}
	for _, mp := range psMagicEgg.Pets { // 魔兽之蛋开得出的五只：禁止野外捕捉
		if en := w.game.Battle.Enemies[mp.EID]; en == nil || !exchangeOnlyPetTemps[en.TempNo] {
			t.Errorf("魔兽 %s（enemy %d）要在禁止野外捕捉名单里", mp.Name, mp.EID)
		}
	}
	for _, tn := range []int{777, 918, 933, 1140, 901, 902, 903, 904} { // 四圣兽、马年兽
		if !exchangeOnlyPetTemps[tn] {
			t.Errorf("四圣兽 / 年兽模板 %d 要维持禁止野外捕捉", tn)
		}
	}
}

// ---------------- D. 收购行删掉、铁匠 5.0 起才出现 ----------------

func TestHallD_BuyerGoneBlacksmithEra(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, _ := psHallSetup(t, "hall_d")
	w.Do(func() {
		p := w.players[id]
		var smith *entity
		for _, o := range w.floors[psHallFloor] {
			if o.npc == nil {
				continue
			}
			if o.npc.Function == "PSMarketBuyer" || o.name == "渔村收购行" {
				t.Fatal("渔村收购行应已删除")
			}
			if o.npc.Function == "PSBlacksmith" {
				smith = o
			}
		}
		if smith == nil {
			t.Fatal("精炼装备铁匠功能不删，NPC 还在（只是 5.0 前看不到）")
		}
		w.placeOnFloor(p, psHallFloor, smith.x, smith.y-1, 4)
		for _, era := range []int{Era25, Era40} {
			w.setEra(p, era)
			if !w.npcLockedFor(p, smith) || w.canSee(p, smith) {
				t.Errorf("纪元 %d 不该看得到铁匠", era)
			}
		}
		w.setEra(p, Era50)
		if w.npcLockedFor(p, smith) || !w.canSee(p, smith) {
			t.Error("5.0 起应看得到铁匠")
		}
	})
}

// ---------------- E. 培育大师只留两项；限定 T 技只对对的宠物有效；渔村宠物店学得到原来大全的全部技能 ----------------

func TestHallE_LimitedSkillsAndPetShop(t *testing.T) {
	w, id, _ := psHallSetup(t, "hall_e")
	// 限定 T 技对应表：每个模板都在资料里，而且名字属于说明写的那一系
	family := map[int][]string{
		41: {"帖拉所伊朵"}, 52: {"帖拉所伊朵"}, 152: {"帖拉所伊朵"},
		12: {"帖拉所伊朵"}, 13: {"帖拉所伊朵"}, 151: {"帖拉所伊朵"}, // 所有带 T 的技能只有帖拉所伊朵能学
		210: {"火鸡", "克克洛斯", "霍尔克", "奇宝", "格里兰", "摩里", "瑞里西尔", "吉比"}, 541: {"鲁比", "朵巴奈特"},
		503: {"卡恩格登", "卡恩米兹", "卡恩法尔", "卡恩修比"}, // 照官方：萨德、怀沃夫、巴肯不能学
	}
	for _, of := range psEssenceSpecialSkills {
		names, ok := family[of.SkillID]
		if !ok {
			t.Errorf("限定 T 技 %d 没有核对过对应的宠物", of.SkillID)
			continue
		}
		for _, tn := range of.AllowedTemps {
			tmp := w.game.Battle.Temps[tn]
			if tmp == nil || !slices.Contains(names, tmp.Name) {
				t.Errorf("限定 T 技 %s 的模板 %d（%v）不属于说明的那一系 %v", of.Label, tn, tmp, names)
			}
		}
	}
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p) // 出战宠是扬奇洛斯（人龙系）：所有 T 技都学不了
		pt := p.pets.Pets[0]
		if len(psTrainSkills(pt)) != 0 {
			t.Fatalf("扬奇洛斯一个 T 技都不该能学：%v", psTrainSkills(pt))
		}
		if r := w.planLearnSkill(p, pendingSkillLearn{PetSlot: 0, SkillID: 41, Cost: psCost{Essence: psSpecialSkillCost}, Label: "T一击必杀改"}, pt, 0, true); r.Deal != nil {
			t.Fatal("成交前要再核对物种")
		}
		// 帖拉所伊朵（模板 304）：6 个 T 技全部列出，其他宠物每一个都不行
		tera := w.createAuthenticPet(353, p.char.ID, false)
		if tera == nil || tera.TempNo != 304 {
			t.Fatalf("353 应是帖拉所伊朵：%+v", tera)
		}
		p.pets.Pets[0] = tera
		if got := psTrainSkills(tera); len(got) != 6 {
			t.Fatalf("帖拉所伊朵应能学 6 个 T 技：%v", got)
		}
		p.psTrainPet = 0
		w.openEssenceSkillTable(p, nil)
		win := p.window
		names := ""
		if win != nil {
			for _, r := range win.shop {
				names += "|" + r.name + "|"
			}
		}
		if win == nil || win.kind != "shop" || win.seq != psSeqEssenceSkill || !strings.Contains(names, "|T五段攻击|") || !strings.Contains(names, "|T不防守战法2|") ||
			!strings.Contains(names, "|T四段攻击|") || len(win.shop) != 1+6+len(psTrainCommonIDs) { // 第 1 行是回炉，其后 6 个限定技，再其后是普通技能
			t.Fatalf("培育大师第二层对帖拉所伊朵列出回炉加 6 个限定技、再加普通技能：%+v", win)
		}
		if of, ok := psEssenceSkillOffer(13); !ok || of.CostE != 50 || !slices.Equal(of.AllowedTemps, []int{304}) {
			t.Fatalf("T五段攻击应 50 精、只给 304：%+v", of)
		}
		for _, of := range psEssenceSpecialSkills { // 用户 2026-11-30 定：限定技一律 50 精华
			if of.CostE != 50 {
				t.Errorf("限定技 %s 应是 50 精华：%d", of.Label, of.CostE)
			}
		}
		for _, of := range psEssenceSpecialSkills {
			if of.SkillID == 12 || of.SkillID == 13 || of.SkillID == 41 || of.SkillID == 52 || of.SkillID == 151 || of.SkillID == 152 {
				if !slices.Equal(of.AllowedTemps, []int{304}) {
					t.Errorf("T 技 %s 只能给帖拉所伊朵（304）：%v", of.Label, of.AllowedTemps)
				}
			}
		}
		// 其余宠物（含原本能学 T四段 / T不防守战法2 的）一律不能学 T 技
		for _, tn := range []int{301, 302, 303, 812, 1282, 203, 91, 754, 55, 145, 146, 150, 984, 811, 810} { // 萨德、怀沃夫、巴肯、野外的朵巴奈特、塔斯夫都不能学
			if len(psTrainSkills(&Pet{TempNo: tn})) != 0 {
				t.Errorf("模板 %d 不该能学 T 技", tn)
			}
		}
		// 非 T 的限定技对象照旧
		for tn, sid := range map[int]int{977: 210, 291: 210, 809: 210, 965: 541, 979: 541, 957: 503, 960: 503} {
			if got := psTrainSkills(&Pet{TempNo: tn}); len(got) != 1 || got[0].SkillID != sid {
				t.Errorf("模板 %d 应只能学 %d：%v", tn, sid, got)
			}
		}
	})

	// 渔村宠物店（2003 饲育员）：原来常规宠技大全的 28 个技能全部学得到，补的照大全的价
	oldCatalog := map[int]int{1: 500, 2: 500, 3: 1500, 20: 2000, 10: 2000, 11: 5000, 30: 3000, 31: 6000, 40: 5000, 50: 2000, 51: 5000, 120: 6000, 150: 4000, 626: 3000,
		542: 4000, 543: 5000, 619: 5000, 620: 5000, 621: 5000, 506: 4000, 60: 2500, 61: 4000, 80: 2500, 90: 2500, 100: 2500, 110: 2500, 200: 1500, 201: 1000}
	var shop *entity
	w.Do(func() {
		for _, o := range w.floors[psPetShopFloor] {
			if o.npc != nil && o.npc.Function == "PetSkillShop" && o.npc.Name == psPetShopName {
				shop = o
			}
		}
	})
	if shop == nil {
		t.Fatal("找不到渔村宠物店的饲育员")
	}
	var list []petSkillShopEntry
	w.Do(func() { list = w.petSkillShopList(shop) })
	have := map[int]int{}
	for _, en := range list {
		have[en.skill.ID] = en.price
	}
	for sid := range oldCatalog {
		if _, ok := have[sid]; !ok {
			t.Errorf("渔村宠物店应学得到原来大全的技能 %d", sid)
		}
	}
	for _, ex := range psPetShopExtraSkills {
		if have[ex.SkillID] != oldCatalog[ex.SkillID] || ex.Price != oldCatalog[ex.SkillID] {
			t.Errorf("补进宠物店的技能 %d 价格应是大全原价 %d：%d", ex.SkillID, oldCatalog[ex.SkillID], have[ex.SkillID])
		}
	}
	if len(list) != 18+len(psPetShopExtraSkills) {
		t.Errorf("宠物店清单应是原版 18 个 + 补的 %d 个：%d", len(psPetShopExtraSkills), len(list))
	}
	// 实际学一个补上的（手下留情 626，3000 石）：照原版宠物店的流程
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psPetShopFloor, shop.x-1, shop.y, 2)
		p.char.Gold = 10000
		w.petSkillShopWindow(p, shop)
	})
	idx := slices.IndexFunc(list, func(e petSkillShopEntry) bool { return e.skill.ID == 626 })
	w.NpcWindowReply(id, shop.id, seqPetSkillShop, 0, fmt.Sprintf("%d|1|3|0", idx+1))
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[0].Skills[2] != 626 || p.char.Gold != 7000 {
			t.Fatalf("在宠物店学手下留情应换掉第 3 格、扣 3000 石：%v 石 %d", p.pets.Pets[0].Skills, p.char.Gold)
		}
	})
	// 不是单机：原版清单不变
	w.PrivateServer = false
	w.Do(func() {
		if n := len(w.petSkillShopList(shop)); n != 18 {
			t.Errorf("非单机的宠物店应维持原版 18 个：%d", n)
		}
	})
	w.PrivateServer = true
}

// ---------------- F. 试炼爬塔拆给「试炼之塔守卫」，导师选单不再有爬塔 ----------------

func TestHallF_TowerNPC(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "hall_f")
	hub, tower := psFindNPC(w, "PSHub"), psFindNPC(w, "PSTower")
	if tower == nil || tower.npc.Name != "试炼之塔守卫" {
		t.Fatalf("要有试炼之塔守卫：%+v", tower)
	}
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, hub.x, hub.y-1, 4)
		cl.take()
		w.psTalk(p, hub)
	})
	m := psLastShop(cl) // 2026-11-28：导师是原版道具店样式的清单
	if m == nil || len(m.Items) != 3 || m.Items[1].State != psStateVer || !m.Items[1].Sealed || m.Items[2].State != psStateVer || !m.Items[2].Sealed {
		t.Fatalf("版本纪元导师不再有爬塔；2.5 时融合、职业两行照样列出但锁住：%+v", m)
	}
	for _, it := range m.Items {
		if strings.Contains(it.Name+it.Info, "爬塔") || strings.Contains(it.Name+it.Info, "试炼") {
			t.Fatalf("版本纪元导师不再有爬塔：%+v", it)
		}
	}
	// 2.5 的晋级一行：精灵王任务没完成，灰掉写「条件不足」；说明区写条件
	if it := m.Items[0]; !it.Sealed || it.State != psStateCond || !strings.Contains(it.Info, "完成「") {
		t.Fatalf("2.5 晋级条件没达到：这一行灰掉写条件不足，说明区写要完成什么：%+v", it)
	}
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, tower.x, tower.y-1, 4)
		cl.take()
	})
	w.Talk(id, tower.id)
	tw := psLastShop(cl)
	if tw == nil || tw.Seq != psSeqHubTower || !tw.Plain || tw.Title != "试炼之塔" {
		t.Fatalf("试炼之塔守卫应开试炼塔清单：%+v", tw)
	}
	w.NpcWindowReply(id, tower.id, psSeqHubTower, 0, "3|1") // 看首通奖
	if msg := psChats(cl); !strings.Contains(msg, "首通大奖") {
		t.Fatalf("试炼塔选单要能用：%q", msg)
	}
}

// ---------------- G. 清单一律按版本从早到晚排 ----------------

func TestHallG_VersionOrder(t *testing.T) {
	grps := allMatGroups()
	for i := 1; i < len(grps); i++ {
		if grps[i].MinEra < grps[i-1].MinEra {
			t.Errorf("合成素材行商应按版本排：%s 在 %s 后面", grps[i].Title, grps[i-1].Title)
		}
	}
	if !strings.Contains(grps[2].Title, "[2.5]10级11系精灵") {
		t.Errorf("2.5 的精灵素材要排在 4.0 前面：%s", grps[2].Title)
	}
	for _, tier := range psQuestEquipTiers {
		for i := 1; i < len(tier.Items); i++ {
			if tier.Items[i].MinEra < tier.Items[i-1].MinEra {
				t.Errorf("四阶神装 %s 应按版本排：%s 在 %s 后面", tier.Title, tier.Items[i].Label, tier.Items[i-1].Label)
			}
		}
	}
	for i := 1; i < len(psDeepFeathers); i++ {
		if psDeepFeathers[i].MinEra < psDeepFeathers[i-1].MinEra {
			t.Errorf("深层羽毛应按版本排：%s", psDeepFeathers[i].Label)
		}
	}
	for i := 1; i < len(psPKCatalog); i++ {
		if psPKCatalog[i].MinEra < psPKCatalog[i-1].MinEra {
			t.Errorf("PK 军需官应按版本排：%s", psPKCatalog[i].Title)
		}
	}
	for i := 1; i < len(tableAUtilityPets); i++ {
		if tableAUtilityPets[i].MinEra < tableAUtilityPets[i-1].MinEra {
			t.Errorf("经典骑宠应按版本排：%s", tableAUtilityPets[i].Name)
		}
	}
	for i := 1; i < len(psZodiacEggs); i++ {
		if psZodiacEggs[i].MinEra < psZodiacEggs[i-1].MinEra {
			t.Errorf("年兽之蛋应按版本排：%s", psZodiacEggs[i].Name)
		}
	}
	for i := 1; i < len(psQuestMerchants); i++ {
		if psQuestMerchants[i].MinEra < psQuestMerchants[i-1].MinEra {
			t.Errorf("任务行商应按版本排：%s", psQuestMerchants[i].Name)
		}
	}
}

// ---------------- H. 大厅摆位：同类一排、间距均匀、面前能站、不挡门口与通道 ----------------

func TestHallH_Layout(t *testing.T) {
	w, _, g := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	f := g.Floors[psHallFloor]
	occupied := map[[2]int]string{}
	for _, o := range w.floors[psHallFloor] {
		if o.npc != nil {
			occupied[[2]int{o.x, o.y}] = o.name
		}
	}
	rows := map[int][]int{}
	for _, d := range psHallNPCs() {
		if !g.Tiles.Walkable(f, d.x, d.y) {
			t.Errorf("%s (%d,%d) 不在地板上", d.name, d.x, d.y)
		}
		fx, fy := d.x, d.y+1 // 面南：面前 y+1
		if d.dir == 0 {
			fy = d.y - 1 // 面北：面前 y-1
		}
		if !g.Tiles.Walkable(f, fx, fy) || occupied[[2]int{fx, fy}] != "" {
			t.Errorf("%s 面前 (%d,%d) 要能站", d.name, fx, fy)
		}
		rows[d.y] = append(rows[d.y], d.x)
	}
	for y, xs := range rows {
		slices.Sort(xs)
		for i := 1; i < len(xs); i++ {
			if xs[i]-xs[i-1] != 3 {
				t.Errorf("第 %d 排间距要均匀（3 格）：%v", y, xs)
			}
		}
	}
	// 同类一排
	rowOf := map[string]int{}
	for _, d := range psHallNPCs() {
		rowOf[d.fn] = d.y
	}
	same := [][]string{{"PSBasicShop", "PSMidShop", "PSExchange"}, {"PSPetTrain", "PSMMShop", "PSPetEco"}, {"PSHub", "PSTower", "PSGuild"}}
	for _, grp := range same {
		for _, fn := range grp[1:] {
			if rowOf[fn] != rowOf[grp[0]] {
				t.Errorf("%v 要站一排", grp)
			}
		}
	}
	// 门口 (10,25)(10,26) 与进门的走道 y=25..27 不放人
	for _, d := range psHallNPCs() {
		if d.y >= 25 && d.y <= 27 {
			t.Errorf("%s 挡在进门的走道上 (%d,%d)", d.name, d.x, d.y)
		}
	}
	// 任务行商维持南廊（脚本会找 1.82-2.0 任务行商 (12,33) 领贝壳）
	for _, qm := range psQuestMerchants {
		if qm.Y != 33 && qm.Y != 38 {
			t.Errorf("任务行商要维持南廊：%s (%d,%d)", qm.Name, qm.X, qm.Y)
		}
	}
	if qm := psQuestMerchants[0]; qm.X != 12 || qm.Y != 33 {
		t.Errorf("1.82-2.0 任务行商的位置不要动（领贝壳脚本写死 2009,12,35 再 talk）：%+v", qm)
	}
	// 每位都走得到：从门口 (11,25) 走到面前那一格
	_ = data.EquipSlots
	start := [2]int{11, 25}
	seen := map[[2]int]bool{start: true}
	q := [][2]int{start}
	for len(q) > 0 {
		c := q[0]
		q = q[1:]
		for _, dd := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := [2]int{c[0] + dd[0], c[1] + dd[1]}
			if seen[n] || !f.In(n[0], n[1]) || !g.Tiles.Walkable(f, n[0], n[1]) || occupied[n] != "" {
				continue
			}
			seen[n] = true
			q = append(q, n)
		}
	}
	for _, d := range psHallNPCs() {
		fy := d.y + 1
		if d.dir == 0 {
			fy = d.y - 1
		}
		if !seen[[2]int{d.x, fy}] {
			t.Errorf("从门口走不到 %s 面前", d.name)
		}
	}
	for _, qm := range psQuestMerchants {
		if !seen[[2]int{qm.X, qm.Y + 1}] && !seen[[2]int{qm.X, qm.Y - 1}] {
			t.Errorf("从门口走不到 %s", qm.Name)
		}
	}
}

// 精华回收所只做回收：没有精华商店、回炉、限定技、玛蕾菲雅的入口；培育大师与玛蕾菲雅专柜各管各的。
func TestHallPetNPCsDivision(t *testing.T) {
	w, id, cl := psHallSetup(t, "hall_div")
	eco, train, mm := psFindNPC(w, "PSPetEco"), psFindNPC(w, "PSPetTrain"), psFindNPC(w, "PSMMShop")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		for _, n := range []*entity{eco, train, mm} {
			w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
			cl.take()
			w.psTalk(p, n)
			win := psLastShop(cl)
			if win == nil || !win.Plain {
				t.Fatalf("%s 应开道具店样式的清单：%+v", n.name, win)
			}
			var sb strings.Builder // 窗口上看得到的全部文字（标题、说明行、每行名称与说明）
			sb.WriteString(win.Title + "\n" + win.Main)
			for _, it := range win.Items {
				sb.WriteString("\n" + it.Name + " " + it.Info)
			}
			text := sb.String()
			switch n.npc.Function {
			case "PSPetEco":
				if win.Seq != psSeqGeneExtract || strings.Contains(text, "商店") || strings.Contains(text, "回炉") || strings.Contains(text, "限定技") || strings.Contains(text, "玛蕾菲雅专柜") || !strings.Contains(text, "回收") {
					t.Errorf("精华回收所只做回收：%q", text)
				}
			case "PSPetTrain":
				if win.Seq != psSeqTrainMain || !strings.Contains(text, "回炉") || !strings.Contains(text, "限定技") || strings.Contains(text, "回收") {
					t.Errorf("培育大师只做回炉与限定技：%q", text)
				}
			case "PSMMShop":
				if !strings.Contains(text, "玛蕾菲雅") || strings.Contains(text, "回炉") || strings.Contains(text, "回收") {
					t.Errorf("玛蕾菲雅专柜只卖玛蕾菲雅：%q", text)
				}
			}
		}
	})
}
