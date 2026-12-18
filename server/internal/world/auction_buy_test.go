package world

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"sa/server/internal/proto"
)

// 拍卖行（auction.go）的成交、手续费、表格窗与渔村没有摊位的守门测试。货品生成、稀有度、标价在 auction_test.go。

// aucTestBuy 照真实流程买拍卖行某页签的第 row 行（从 1 起）：开清单（sendAuction，原版道具店样式、三节分页）→ 回传「全清单第几项|1」
// （NpcWindowReply 做的事：记下刚才的窗口、清窗口、交给 psWindowReply）。之后窗口是确认窗（Mode "ask"），用 aucTestAnswer 回答。
func aucTestBuy(w *World, p *entity, tab, row int) {
	w.sendAuction(p)
	lw := *p.window
	p.psLastWin = &lw
	p.window = nil
	idx := row
	for t := 0; t < tab; t++ {
		idx += len(p.aucSnap[t])
	}
	w.psWindowReply(p, nil, psSeqAuction, 0, fmt.Sprintf("%d|1", idx))
}

// aucTestAnswer 回答确认窗（NpcWindowReply 做的事：清窗口、交给 psDealReply）：yes 回「1」，否则回「0」。cl 是这个角色的假客户端，用来核对送出的是「确定要……吗？是 / 否」窗。
func aucTestAnswer(t *testing.T, w *World, p *entity, cl *fakeClient, yes bool) {
	t.Helper()
	var ask *proto.ShopWindow
	for _, m := range cl.take() {
		if s, ok := m.(*proto.ShopWindow); ok {
			ask = s
		}
	}
	if ask == nil || ask.Mode != "ask" || ask.Seq != psSeqConfirmDeal || p.window == nil || p.window.seq != psSeqConfirmDeal {
		t.Fatalf("应先出确认窗（确定要……吗？是 / 否），实际 %+v，窗口 %+v", ask, p.window)
	}
	if !strings.HasPrefix(ask.Main, "确定要") {
		t.Errorf("确认窗第一句要是「确定要……吗？」：%q", ask.Main)
	}
	win := p.window
	p.window = nil
	ans := "0"
	if yes {
		ans = "1"
	}
	w.psDealReply(p, win, 0, ans)
}

// aucTestRow 货品在页签里的行号（从 1 起）。
func aucTestRow(t *testing.T, w *World, p *entity, g *auctionGoods) (tab, row int) {
	t.Helper()
	tab = w.auctionTabOf(g)
	for i, x := range w.auctionTabLots(w.getEra(p), tab) {
		if x == g {
			return tab, i + 1
		}
	}
	t.Fatalf("清单里找不到 %s", g.Name)
	return 0, 0
}

func aucTestChat(cl *fakeClient) string {
	var msg string
	for _, m := range cl.take() {
		if sm, ok := m.(*proto.ChatMsg); ok {
			msg += sm.Text
		}
	}
	return msg
}

// 成交：预览确认窗 → 确定后扣对应货币（含石币手续费）、宠物到手、记录的得到时等级 = 成交时实际等级、库存减一；取消不扣；成交后该件从清单消失。
func TestAuctionBuyFlow(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "mktbuy", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		p.char.Gold = 5_000_000
		p.char.Fame = 5000 * 100
		w.addVouchers(p, 100000-w.getVouchers(p))
		d := w.loadPetEco(p)
		d.GeneEssence = 100000
		w.savePetEco(p, d)

		// 一个宠物卖家、一个装备卖家，直接取货
		petVD := &auctionSeller{ID: 1, Name: "测试宠物商", Specialty: "pet", PetKind: "grand", GoodsByEra: map[int][]auctionGoods{}}
		eqVD := &auctionSeller{ID: 2, Name: "测试装备商", Specialty: "equip", GoodsByEra: map[int][]auctionGoods{}}
		w.auction.sellers = []*auctionSeller{petVD, eqVD}
		w.auction.voucherVendorID = 0

		// 宠物：取消不扣
		goods := w.sellerGoodsForEra(petVD, Era40)
		if len(goods) == 0 {
			t.Fatal("宠物卖家没有货")
		}
		pg := &goods[0]
		tab, row := aucTestRow(t, w, p, pg)
		if tab != 0 {
			t.Fatalf("宠物应在第 0 个页签，实际 %d", tab)
		}
		before := psTakeSnap(w, p)
		aucTestBuy(w, p, tab, row)
		aucTestAnswer(t, w, p, cl, false) // 先出确认窗（确定要买「…」吗？），否 = 取消
		after := psTakeSnap(w, p)
		if lost := psLost(before, after); len(lost) > 0 || pg.Stock != 1 {
			t.Fatalf("取消不该扣东西：%v 库存 %d", lost, pg.Stock)
		}
		if p.window == nil || p.window.seq != psSeqAuction {
			t.Fatalf("取消应回到拍卖行表格，实际 %+v", p.window)
		}
		// 确定
		free := p.pets.free()
		petsBefore := p.pets.freeCount()
		aucTestBuy(w, p, tab, row)
		aucTestAnswer(t, w, p, cl, true)
		if p.pets.freeCount() != petsBefore-1 || p.pets.Pets[free] == nil {
			t.Fatalf("宠物没到手：空位 %d → %d", petsBefore, p.pets.freeCount())
		}
		got := p.pets.Pets[free]
		if got.GetLevel != got.Level || got.Owner != p.char.ID {
			t.Fatalf("买到的宠物得到时等级 %d 应等于等级 %d、主人应是自己", got.GetLevel, got.Level)
		}
		if pg.Stock != 0 {
			t.Fatalf("库存应减到 0，实际 %d", pg.Stock)
		}
		for _, x := range w.auctionTabLots(Era40, 0) {
			if x == pg {
				t.Fatal("成交后这只宠物应从清单消失")
			}
		}
		after2 := psTakeSnap(w, p)
		spent := before.e - after2.e
		if spent != pg.Price {
			t.Fatalf("精华应扣 %d，实际 %d", pg.Price, spent)
		}
		if fee := auctionFee(0, pg.Price, 0); before.gold-after2.gold != fee {
			t.Fatalf("石币应只扣手续费 %d，实际 %d → %d", fee, before.gold, after2.gold)
		}
		if p.window == nil || p.window.seq != psSeqAuction {
			t.Fatalf("成交后应回到拍卖行表格，实际 %+v", p.window)
		}

		// 装备：声望标价
		eg := w.sellerGoodsForEra(eqVD, Era40)
		if len(eg) == 0 {
			t.Fatal("装备卖家没有货")
		}
		tab, row = aucTestRow(t, w, p, &eg[0])
		if tab != 1 {
			t.Fatalf("装备应在第 1 个页签，实际 %d", tab)
		}
		b3 := psTakeSnap(w, p)
		aucTestBuy(w, p, tab, row)
		aucTestAnswer(t, w, p, cl, true)
		a3 := psTakeSnap(w, p)
		if b3.fame-a3.fame != eg[0].Price || a3.items[eg[0].ItemID] != b3.items[eg[0].ItemID]+1 {
			t.Fatalf("声望应扣 %d、道具应加一件：声望 %d→%d", eg[0].Price, b3.fame, a3.fame)
		}
		if fee := auctionFee(0, 0, eg[0].Price); b3.gold-a3.gold != fee {
			t.Fatalf("声望标价应只扣手续费 %d 石币，实际 %d → %d", fee, b3.gold, a3.gold)
		}
	})
}

// 拍卖行手续费：每笔另收石币手续费 = max(1 万, 点券×100 + 精华×500 + 声望×300)；预览与实扣一致；石币不够不能成交并写出差多少；点券不够写出需要与现有。
func TestAuctionFee(t *testing.T) {
	// 公式：三种货币各一例、下限
	for _, c := range []struct{ v, e, f, want int }{
		{500, 0, 0, 50000}, // 点券 500 × 100
		{0, 120, 0, 60000}, // 精华 120 × 500
		{0, 0, 200, 60000}, // 声望 200 × 300
		{50, 0, 0, 10000},  // 5000 < 1 万 → 下限
		{0, 10, 0, 10000},  // 5000 → 下限
		{0, 0, 20, 10000},  // 6000 → 下限
		{0, 0, 0, 10000},   // 空单也不低于下限
		{30, 10, 10, 11000},
		{40, 5, 5, 10000}, // 4000 + 2500 + 1500 = 8000 → 下限
	} {
		if got := auctionFee(c.v, c.e, c.f); got != c.want {
			t.Errorf("auctionFee(%d,%d,%d) = %d，应为 %d", c.v, c.e, c.f, got, c.want)
		}
	}
	if auctionFeeMin != 10000 || auctionFeePerVoucher != 100 || auctionFeePerEssence != 500 || auctionFeePerFame != 300 {
		t.Error("常数与用户定的不一致")
	}

	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "mktfee", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		w.addVouchers(p, 100000-w.getVouchers(p))
		d := w.loadPetEco(p)
		d.GeneEssence = 100000
		w.savePetEco(p, d)
		p.char.Fame = 5000 * 100
		vd := &auctionSeller{ID: 1, Name: "手续费卖家", GoodsByEra: map[int][]auctionGoods{}}
		w.auction.sellers = []*auctionSeller{vd}
		item := func(name string, id int, cur string, price int) auctionGoods {
			return auctionGoods{Kind: "item", Name: name, ItemID: id, Currency: cur, Price: price, Stock: 5, Seller: vd.Name}
		}
		// 取一个现成的道具编号当货品（价格自己设）
		var itemID int
		for k := range w.game.Items {
			if itemID == 0 || k < itemID {
				itemID = k
			}
		}
		goods := []auctionGoods{
			item("券货", itemID, marketCurVoucher, 300), // 3 万
			item("精货", itemID, marketCurEssence, 40),  // 2 万
			item("望货", itemID, marketCurFame, 30),     // 9000 → 下限
		}
		for era := Era25; era <= EraCleared; era++ {
			vd.GoodsByEra[era] = append([]auctionGoods(nil), goods...)
		}
		cur := w.sellerGoodsForEra(vd, Era40)
		tab := w.auctionTabOf(&cur[0])

		for _, cs := range []struct {
			name string
			idx  int
			fee  int
		}{{"点券", 0, 30000}, {"精华", 1, 20000}, {"声望", 2, 10000}} {
			p.char.Gold = 1_000_000
			plan := w.planAuctionBuy(p, &cur[cs.idx])
			if plan.Deal == nil {
				t.Fatalf("%s：应能出预览", cs.name)
			}
			if plan.Deal.fee() != cs.fee {
				t.Errorf("%s：预览手续费 %d，应为 %d", cs.name, plan.Deal.fee(), cs.fee)
			}
			// 预览文字：单独一行写手续费、石币合计含手续费
			txt := w.psDealText(p, plan.Deal)
			if !strings.Contains(txt, fmt.Sprintf("手续费：石币%d", cs.fee)) || !strings.Contains(txt, "合计：") || !strings.Contains(txt, fmt.Sprintf("石币%d", cs.fee)) {
				t.Errorf("%s：预览要有手续费一行并计入合计：%q", cs.name, txt)
			}
			// 实扣与预览一致
			b := psTakeSnap(w, p)
			aucTestBuy(w, p, tab, cs.idx+1)
			aucTestAnswer(t, w, p, cl, true)
			if a := psTakeSnap(w, p); b.gold-a.gold != cs.fee {
				t.Errorf("%s：实扣石币 %d，预览 %d", cs.name, b.gold-a.gold, cs.fee)
			}
		}
		// 石币不够：连下限 1 万都付不起，不能成交，提示差多少
		p.char.Gold = 9000
		b := psTakeSnap(w, p)
		plan := w.planAuctionBuy(p, &cur[2])
		if plan.Deal != nil || plan.Fail == nil {
			t.Fatal("石币不够应拒绝")
		}
		cl.take()
		plan.Fail()
		if msg := aucTestChat(cl); !strings.Contains(msg, "还差 1000") {
			t.Errorf("提示应写差多少（10000-9000=1000）：%q", msg)
		}
		if psTakeSnap(w, p).gold != b.gold {
			t.Error("被拒绝不该扣东西")
		}
		// 点券不够：写出需要多少、现在多少
		p.char.Gold = 1_000_000
		w.addVouchers(p, 100-w.getVouchers(p))
		plan = w.planAuctionBuy(p, &cur[0])
		if plan.Deal != nil || plan.Fail == nil {
			t.Fatal("点券不够应拒绝")
		}
		cl.take()
		plan.Fail()
		if msg := aucTestChat(cl); !strings.Contains(msg, "点券不足") || !strings.Contains(msg, "300") || !strings.Contains(msg, "当前 100") {
			t.Errorf("点券不够的提示应写需要与现有：%q", msg)
		}
	})
}

// 宠物栏满了不能买宠物，要提示留空位。
func TestAuctionSlotsFull(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "aucfull", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		p.char.Gold = 5_000_000
		w.addVouchers(p, 100000-w.getVouchers(p))
		d := w.loadPetEco(p)
		d.GeneEssence = 100000
		w.savePetEco(p, d)
		petVD := &auctionSeller{ID: 1, Name: "测试宠物商", Specialty: "pet", PetKind: "fresh", GoodsByEra: map[int][]auctionGoods{}}
		w.auction.sellers = []*auctionSeller{petVD}
		goods := w.sellerGoodsForEra(petVD, Era40)
		if len(goods) == 0 {
			t.Fatal("没有货")
		}
		for i := range p.pets.Pets {
			if p.pets.Pets[i] == nil {
				p.pets.Pets[i] = w.createAuthenticPet(54, p.char.ID, false)
			}
		}
		cl.take()
		plan := w.planAuctionBuy(p, &goods[0])
		if plan.Deal != nil || plan.Fail == nil {
			t.Fatal("宠物栏满了应拒绝")
		}
		plan.Fail()
		if msg := aucTestChat(cl); !strings.Contains(msg, "宠物栏已满") {
			t.Errorf("提示应说宠物栏满：%q", msg)
		}
	})
}

// 拍卖行表格：三个页签、宠物页签的栏位、卖家栏、选中一行有详情；战斗中不能开；刷新后旧货不能再买。
func TestAuctionWindow(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "aucwin", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		for i := 0; i < 20; i++ {
			w.refreshAuction(0)
			n := 0
			for tab := range auctionTabs {
				n += len(w.auctionTabLots(Era40, tab))
			}
			if n != len(w.auctionLots(Era40)) {
				t.Fatal("三个页签的货加起来应等于整张清单")
			}
		}
		// 全部卖家上架：宠物、装备都有货
		w.refreshAuction(len(auctionPersonas))
		cl.take()
		w.openAuction(p)
		sw := psLastShop(cl)
		if p.window == nil || p.window.seq != psSeqAuction || p.window.kind != "shop" || p.window.npc != 0 || sw == nil || !sw.Plain || sw.ID != 0 || !sw.SellOnly {
			t.Fatalf("应打开拍卖行（原版道具店样式、随身窗口、第一层只有「离开」），实际 %+v / %+v", p.window, sw)
		}
		// 宠物、装备、素材各从新的一页开始：页头标题写这一类，货都在
		wantSec := []string{"拍卖行：宠物", "拍卖行：装备", "拍卖行：素材"}
		got := 0
		for i, s := range sw.Sections {
			if s.Title != wantSec[i] || s.Msg == "" || s.Count != len(w.auctionTabLots(Era40, i)) {
				t.Errorf("第 %d 节应是 %q、货 %d 件：%+v", i, wantSec[i], len(w.auctionTabLots(Era40, i)), s)
			}
			got += s.Count
		}
		if len(sw.Sections) != 3 || got != len(sw.Items) || len(w.auctionTabLots(Era40, 0)) == 0 {
			t.Fatalf("三节：宠物、装备、素材：%+v", sw.Sections)
		}
		// 宠物行：名称写名字与等级，价钱栏只写标价；卖家、评级、成长、四项成长、能力、属性都在说明区；每行都点得动（act）
		for i := 0; i < sw.Sections[0].Count; i++ {
			it := sw.Items[i]
			if !strings.Contains(it.Name, " ") || !strings.Contains(it.Name, "Lv") || it.Act != psActDeal || len(it.Costs) != 1 || it.Image != 0 { // 转生过的写「名字 2转Lv140」
				t.Errorf("宠物第 %d 行：名称要写名字与等级、价钱栏一种货币、不放图：%+v", i+1, it)
			}
			for _, want := range []string{"卖家：", "评级", "成长率", "能力", "属性", "手续费"} {
				if !strings.Contains(it.Info, want) {
					t.Errorf("宠物第 %d 行说明区应有 %q：%q", i+1, want, it.Info)
				}
			}
			for _, bad := range []string{"四项成长", "预计"} { // 玩家看不到底层的成长属性与预计成长
				if strings.Contains(it.Info, bad) {
					t.Errorf("宠物第 %d 行说明区不该有 %q：%q", i+1, bad, it.Info)
				}
			}
		}
		// 装备、素材行：名称写名字，说明区写卖家、库存、手续费
		for i := sw.Sections[0].Count; i < len(sw.Items); i++ {
			it := sw.Items[i]
			if it.Name == "" || len(it.Costs) != 1 || !strings.Contains(it.Info, "卖家：") || !strings.Contains(it.Info, "库存") || !strings.Contains(it.Info, "手续费") {
				t.Errorf("第 %d 行（装备 / 素材）：%+v", i+1, it)
			}
		}
		// 说明区放得下：最多 4 行、每行 52 个半角字
		for i, it := range sw.Items {
			n := 0
			for _, para := range strings.Split(it.Info, "\n") {
				n += len(psWrapBytes(para, 52))
			}
			if n > 4 {
				t.Errorf("第 %d 行「%s」说明占 %d 行：%q", i+1, it.Name, n, it.Info)
			}
		}
		// 货的卖家都是原来摊主的名字
		names := map[string]bool{}
		for _, ps := range auctionPersonas {
			names[ps.name] = true
		}
		for _, g := range w.auctionLots(Era40) {
			if !names[g.Seller] {
				t.Errorf("货 %s 的卖家 %q 不在卖家名单里", g.Name, g.Seller)
			}
		}
		// 刷新后手上的旧货不能再买
		old := w.auctionTabLots(Era40, 0)[0]
		w.refreshAuction(0)
		if plan := w.planAuctionBuy(p, old); plan.Deal != nil {
			t.Error("刷新后旧货不该还能买")
		}
		// 战斗中不能开
		p.window = nil
		cl.take()
		p.fight = &fight{}
		w.openAuction(p)
		w.handleCloneAndWarpCmd(p, "/ps_auction")
		if p.window != nil {
			t.Error("战斗中不该打开拍卖行")
		}
		p.fight = nil
		w.handleCloneAndWarpCmd(p, "/ps_auction")
		if p.window == nil || p.window.seq != psSeqAuction {
			t.Error("/ps_auction 应打开拍卖行")
		}
	})
}

// 渔村（2000）户外不再有摊主：没有「PSMarketVendor」NPC、没有挂摊位招牌的实体；模拟玩家（模拟队伍）还在。
func TestVillageHasNoStalls(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "aucvillage", 100000, 140)
	id := int(c.ID)
	clock := time.Now()
	w.Do(func() {
		w.now = func() time.Time { return clock }
		p := w.players[id]
		w.setEra(p, EraCleared)
		w.refreshAuction(len(auctionPersonas)) // 刷到最满也不会冒出实体
		w.placeOnFloor(p, 2000, 70, 92, 0)
		simPartyRun(w, &clock, 200, nil)
		for id, e := range w.floors[2000] {
			if e.npc != nil && e.npc.Function == "PSMarketVendor" {
				t.Errorf("渔村户外不该还有摊主 NPC：%s(%d)", e.name, id)
			}
			if e.stall != nil {
				t.Errorf("渔村户外不该有挂着摊位的实体：%s(%d)", e.name, id)
			}
		}
		sims := 0
		for _, party := range w.simParties.parties {
			if simPartySpots[party.spot].floor == 2000 {
				sims += len(party.members)
			}
		}
		if sims == 0 {
			t.Error("渔村的模拟玩家不见了")
		}
	})
}
