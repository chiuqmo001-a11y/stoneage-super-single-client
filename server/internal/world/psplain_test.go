package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// psplain_test.go：2026-11-28 买一件道具的窗口都改回原版道具店窗口（ShopWindow.Plain）：任务行商、初级军需官（分页）、合成素材行商、PK 专用军需官（分页）、任务神装（分页）。
// 清单每行只有名称、货币单位、价钱（不放图）；买的流程回传「第几项|个数」；成交结果与改之前的表格窗一致；不是单纯买道具的窗口仍是表格窗。

// secStart 分页清单里第 sec 节（从 0 起）第一项的「全清单序号」（从 1 起）：回传「第几项|个数」用。
func secStart(sw *proto.ShopWindow, sec int) int {
	n := 1
	for i := 0; i < sec; i++ {
		n += sw.Sections[i].Count
	}
	return n
}

func plainOpen(t *testing.T, w *World, id int, cl *fakeClient, fn string, era int) (*entity, *proto.ShopWindow) {
	t.Helper()
	n := psFindNPC(w, fn)
	if n == nil {
		t.Fatalf("没有 NPC %s", fn)
	}
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, era)
		w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
		cl.take()
		w.psTalk(p, n)
	})
	return n, psLastShop(cl)
}

// 3.0 任务行商：原版道具店样式，三行都只收声望，不放图；一次买几个照个数扣；钱不够就停；只有它一位用，其他六位任务行商仍是表格窗。
func TestPlainShopQuestMerchant30(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "plain_q30")
	n, sw := plainOpen(t, w, id, cl, "PSQuestShop30", Era40)
	if sw == nil || !sw.Plain || sw.Mode != "buy" || sw.Seq != psSeqQuestShop || !sw.SellOnly || len(sw.Items) != 3 {
		t.Fatalf("3.0 任务行商应开原版道具店样式的清单（三行、没有上一层所以是「离开」）：%+v", sw)
	}
	for i, want := range []struct {
		name string
		fame int
	}{{"圣兽之鳞", 5}, {"伊甸托运行李三件礼包", 20}, {"打工少年的推荐函", 10}} {
		it := sw.Items[i]
		if it.Name != want.name || it.Image != 0 || it.Sealed || it.Info == "" || len(it.Costs) != 1 || it.Costs[0] != (proto.ShopCost{Unit: "声望", Amount: want.fame}) {
			t.Errorf("第 %d 行应是「%s」只收 %d 声望、不放图、有说明：%+v", i+1, want.name, want.fame, it)
		}
	}
	if len(sw.Purse) != 1 || sw.Purse[0].Unit != "声望" {
		t.Errorf("顶上只列声望余额：%+v", sw.Purse)
	}

	// 买 3 封推荐函（10 声望一封）：扣 30、拿 3 封，重开清单、余额更新
	w.Do(func() { w.players[id].char.Fame = 100 * 100 })
	cl.take()
	w.NpcWindowReply(id, n.id, sw.Seq, 0, "3|3")
	w.Do(func() {
		p := w.players[id]
		if f := p.char.Fame / 100; f != 70 || psInvCount(p, 19696) != 3 {
			t.Errorf("买 3 封应扣 30 声望、拿到 3 封：声望 %d 个数 %d", f, psInvCount(p, 19696))
		}
	})
	if again := psLastShop(cl); again == nil || !again.Plain || again.Purse[0].Amount != 70 {
		t.Errorf("买完应重开清单、余额更新：%+v", again)
	}

	// 声望只够 2 封却选了 3 封：买到钱不够就停，已买的照扣，不多扣
	w.Do(func() { w.players[id].char.Fame = 25 * 100 })
	cl.take()
	w.NpcWindowReply(id, n.id, sw.Seq, 0, "3|3")
	if msg := psChats(cl); !strings.Contains(msg, "声望不足") {
		t.Errorf("买到第 3 封时声望不够应提示：%q", msg)
	}
	w.Do(func() {
		p := w.players[id]
		if f := p.char.Fame / 100; f != 5 || psInvCount(p, 19696) != 5 {
			t.Errorf("25 声望买 2 封后剩 5：声望 %d 个数 %d", f, psInvCount(p, 19696))
		}
	})

	// 不存在的行、乱写的回传：不成交也不崩
	for _, bad := range []string{"9|1", "0|1", "x|y", "2|-3"} {
		w.NpcWindowReply(id, n.id, sw.Seq, 0, bad)
	}
	w.Do(func() {
		if f := w.players[id].char.Fame / 100; f != 5 {
			t.Errorf("乱写的回传不该扣声望：剩 %d", f)
		}
	})
	// 「0」是离开（没有上一层）：不开新窗
	cl.take()
	w.NpcWindowReply(id, n.id, sw.Seq, 0, "0")
	if sw2 := psLastShop(cl); sw2 != nil {
		t.Errorf("离开后不该再开窗口：%+v", sw2)
	}

	// 七位任务行商全是原版道具店样式：只收声望、不放图、没有上一层所以是「离开」
	for _, m := range psQuestMerchants {
		o := psFindNPC(w, m.FnName)
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, Era80)
			w.placeOnFloor(p, psHallFloor, o.x, o.y+1, 0)
			cl.take()
			w.psTalk(p, o)
		})
		var win *proto.NpcWindow
		var shop *proto.ShopWindow
		for _, msg := range cl.take() {
			switch v := msg.(type) {
			case *proto.NpcWindow:
				win = v
			case *proto.ShopWindow:
				shop = v
			}
		}
		if win != nil || shop == nil || !shop.Plain || shop.Seq != psSeqQuestShop || !shop.SellOnly || len(shop.Items) != len(m.Offers)+len(psQuestPets[m.FnName]) {
			t.Errorf("%s 应是原版道具店样式（%d 行道具 + %d 行宠物）：shop=%+v win=%+v", m.FnName, len(m.Offers), len(psQuestPets[m.FnName]), shop, win)
			continue
		}
		for i, it := range shop.Items {
			if it.Image != 0 || it.Info == "" || len(it.Costs) > 1 || (len(it.Costs) == 1 && it.Costs[0] != (proto.ShopCost{Unit: "声望", Amount: m.Offers[i].CostFame})) {
				t.Errorf("%s 第 %d 行：不放图、有说明、只收 %d 声望：%+v", m.FnName, i+1, m.Offers[i].CostFame, it)
			}
		}
	}
}

// 初级军需官：进门直接是分页的道具店清单（智慧果礼包、忠诚药、深层羽毛、钻石矿、经验之壶各一页，不再有分类那一层）；深层羽毛的锁住行写原因；钻石矿两种货币。
func TestPlainShopBasicLists(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "plain_basic")
	basic := psFindNPC(w, "PSBasicShop")
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		p.char.Fame, p.char.Gold = 1000*100, 3_000_000
		w.placeOnFloor(p, psHallFloor, basic.x, basic.y+1, 0)
		cl.take()
		w.psTalk(p, basic)
	})
	var sw *proto.ShopWindow
	for _, m := range cl.take() {
		switch v := m.(type) {
		case *proto.ShopWindow:
			sw = v
		case *proto.NpcWindow:
			t.Errorf("不该再开分类那一层表格窗：%+v", v)
		}
	}
	if sw == nil || !sw.Plain || sw.Seq != psSeqBasicMain || !sw.SellOnly || len(sw.Sections) != 6 || len(sw.Items) != 4+2+len(psDeepFeathers)+1+1+1 {
		t.Fatalf("初级军需官进门应直接是分页的道具店清单（没有上一层所以是「离开」）：%+v", sw)
	}
	wantTitle := []string{"智慧果礼包", "忠诚药", "精选深层羽毛", "钻石矿", "经验之壶", "抓宠棍棒"}
	wantCnt := []int{4, 2, len(psDeepFeathers), 1, 1, 1}
	for i, sec := range sw.Sections {
		if sec.Title != basic.name+"："+wantTitle[i] || sec.Count != wantCnt[i] || sec.Msg == "" {
			t.Errorf("第 %d 页：标题「%s：%s」、%d 项、有说明行：%+v", i+1, basic.name, wantTitle[i], wantCnt[i], sec)
		}
	}
	// 忠诚药在第二页：两行，都只收声望
	if it := sw.Items[secStart(sw, 1)-1]; len(sw.Items) < 6 || it.Costs[0] != (proto.ShopCost{Unit: "声望", Amount: 50}) {
		t.Fatalf("忠诚药第一行：%+v", it)
	}
	// 买 1 个叛逆之心（忠诚药页第 2 行）：10 声望
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, fmt.Sprintf("%d|1", secStart(sw, 1)+1))
	w.Do(func() {
		p := w.players[id]
		if f := p.char.Fame / 100; f != 990 || psInvCount(p, 1625) != 1 {
			t.Errorf("叛逆之心 10 声望：声望 %d 个数 %d", f, psInvCount(p, 1625))
		}
	})
	sw = psLastShop(cl)
	if sw == nil || sw.Seq != psSeqBasicMain || sw.Purse[0].Amount != 990 {
		t.Fatalf("买完应重开同一张清单、余额更新：%+v", sw)
	}
	// 「0」是离开（没有上一层）：不开新窗
	cl.take()
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, "0")
	if again := psLastShop(cl); again != nil {
		t.Errorf("离开后不该再开窗口：%+v", again)
	}
	w.Do(func() { cl.take(); w.psTalk(w.players[id], basic) })
	sw = psLastShop(cl)

	// 深层羽毛（第三页）：石币价；没去过的灰掉写「没去过」、版本没到的写「版本未到」，价钱照常列出；点灰行不扣钱
	f0 := secStart(sw, 2)
	states := map[string]int{}
	for i := 0; i < len(psDeepFeathers); i++ {
		it := sw.Items[f0-1+i]
		if !it.Sealed || len(it.Costs) != 1 || it.Costs[0].Unit != "石币" || it.Costs[0].Amount != psDeepFeathers[i].Price {
			t.Errorf("没去过任何一层时，第 %d 行应灰掉写原因、石币价照列：%+v", i+1, it)
		}
		switch {
		case psVerLocked(it):
			states["版本未到"]++
		case strings.Contains(it.Info, "要先亲自走到那一层一次"), strings.Contains(it.Info, "要先自己打赢 20 楼的帖拉所伊朵一次"):
			states["没去过"]++
		}
	}
	if states["没去过"] == 0 || states["版本未到"] == 0 {
		t.Errorf("应有「没去过」也有「版本未到」两种锁：%v", states)
	}
	g0 := int64(0)
	w.Do(func() { g0 = int64(w.players[id].char.Gold) })
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, fmt.Sprintf("%d|1", f0))
	w.Do(func() {
		if int64(w.players[id].char.Gold) != g0 {
			t.Errorf("锁住的行点了不该扣钱")
		}
	})
	if sw = psLastShop(cl); sw == nil || sw.Seq != psSeqBasicMain {
		t.Errorf("买不成应重开清单：%+v", sw)
	}
	// 到过漆黑精灵王殿（32021）之后那一行解锁，买 2 根：扣 100 万石币。只到过 18 层、20 层头目那一张（32020）不算
	w.Do(func() {
		p := w.players[id]
		w.recordVisitedFloor(p, 32018)
		w.recordVisitedFloor(p, 32020)
		if deepFeatherVisited(p, psDeepFeathers[0], w.loadVisitedFloors(p)) {
			t.Errorf("只到过 18 层、20 层头目那张图，不该算去过精灵王殿")
		}
		p.char.Gold = max(p.char.Gold, 1_200_000)
		g0 = int64(p.char.Gold)
		w.recordVisitedFloor(p, sikkokuKingFloor)
		cl.take()
		w.psTalk(p, basic)
	})
	sw = psLastShop(cl)
	if it := sw.Items[f0-1]; it.Sealed {
		t.Fatalf("去过 32021 后第 1 行应解锁：%+v", it)
	}
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, fmt.Sprintf("%d|2", f0))
	w.Do(func() {
		if g := w.players[id].char.Gold; g != int(g0)-1_000_000 {
			t.Errorf("买 2 根漆黑 20F 羽毛应扣 100 万石币：%d → %d", g0, g)
		}
	})
	if sw = psLastShop(cl); sw == nil || sw.Purse[len(sw.Purse)-1].Unit != "石币" || sw.Purse[len(sw.Purse)-1].Amount != int(g0)-1_000_000 {
		t.Errorf("买完余额应更新：%+v", sw)
	}

	// 钻石矿（第四页）：两种货币
	d0 := secStart(sw, 3)
	if it := sw.Items[d0-1]; len(it.Costs) != 2 || it.Costs[1] != (proto.ShopCost{Unit: "石币", Amount: 1_000_000}) {
		t.Fatalf("钻石矿清单：%+v", it)
	}
	// 经验之壶（第五页）：只收 100 声望、不收石币，个数窗最多 1
	e0 := secStart(sw, 4)
	if it := sw.Items[e0-1]; it.Name != expPotName || len(it.Costs) != 1 || it.Costs[0] != (proto.ShopCost{Unit: "声望", Amount: 100}) || it.Pile != 1 {
		t.Fatalf("经验之壶清单：%+v", it)
	}
}

// 一行最多买几个（经验之壶一人一件）与点券、精华标价的费用拆法（石币手续费另列）。
func TestPlainShopRowMaxAndCostList(t *testing.T) {
	w, id, cl := psHallSetup(t, "plain_max")
	n := psFindNPC(w, "PSBasicShop")
	w.Do(func() {
		p := w.players[id]
		cl.take()
		w.psPlainShop(p, n, psSeqQuestShop, "说明", "测试", []psShopRow{
			{name: "[2.5]经验之壶(满级后存经验)", itemID: expPotItemID, fame: 100, max: 1},
			{name: "免费的东西", itemID: 2414},
			{name: "点券货", price: 300, cur: "券"},
		})
	})
	sw := psLastShop(cl)
	if sw == nil || len(sw.Items) != 3 {
		t.Fatalf("清单：%+v", sw)
	}
	if sw.Items[0].Name != "经验之壶(满级后存经验)" || sw.Items[0].Pile != 1 {
		t.Errorf("版本标签去掉、括号留着，一人一件的行最多买 1 个：%+v", sw.Items[0])
	}
	if len(sw.Items[1].Costs) != 0 {
		t.Errorf("免费的行没有费用：%+v", sw.Items[1].Costs)
	}
	// 点券 300：另收石币手续费（点券 × 100 = 3 万）
	if c := sw.Items[2].Costs; len(c) != 2 || c[0] != (proto.ShopCost{Unit: "点券", Amount: 300}) || c[1] != (proto.ShopCost{Unit: "石币", Amount: 30000}) {
		t.Errorf("点券标价的行应另列石币手续费：%+v", c)
	}
	units := []string{}
	for _, c := range sw.Purse {
		units = append(units, c.Unit)
	}
	if strings.Join(units, ",") != "声望,点券,石币" {
		t.Errorf("顶上的余额按 声望、点券、精华、石币 的顺序，只列用到的：%v", units)
	}
}

// 中级点券商城：进门就是分页的道具店清单——任务神装 T1～T4（各一页，价钱写点券加石币手续费）、全版本骑乘证、四维洗点重置；
// 纪元没到的神装灰掉写「版本未到」；买神装的序号换算要对；这一层没有上一层，只有「离开」。
func TestPlainShopMidShopPages(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "plain_qeq")
	mid := psFindNPC(w, "PSMidShop")
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		w.addVouchers(p, 5000-w.getVouchers(p))
		p.char.Gold = 1_000_000
		w.placeOnFloor(p, psHallFloor, mid.x, mid.y+1, 0)
		cl.take()
		w.psTalk(p, mid)
	})
	sw := psLastShop(cl)
	total := 0
	for _, tr := range psQuestEquipTiers {
		total += len(tr.Items)
	}
	nt := len(psQuestEquipTiers)
	if sw == nil || !sw.Plain || sw.Seq != psSeqMidMain || !sw.SellOnly || len(sw.Sections) != nt+3 || len(sw.Items) != total+len(psAllRideCertsV2)+2 {
		t.Fatalf("中级点券商城应是分页清单（神装 %d 页 + 骑乘证 + 洗点 + 极品人卡，第一层所以是「离开」）：%+v", nt, sw)
	}
	if len(sw.Purse) != 2 || sw.Purse[0].Unit != "点券" || sw.Purse[1].Unit != "石币" {
		t.Errorf("顶上列点券与石币余额：%+v", sw.Purse)
	}
	// T1 第一件：50 点券 + 5,000 石币手续费；2.5 的件不锁
	if c := sw.Items[0].Costs; len(c) != 2 || c[0] != (proto.ShopCost{Unit: "点券", Amount: 50}) || c[1] != (proto.ShopCost{Unit: "石币", Amount: 5000}) || sw.Items[0].Sealed || sw.Items[0].Act != "" {
		t.Errorf("T1 第一件应是 50 点券加 5,000 石币手续费、买道具的流程：%+v", sw.Items[0])
	}
	// 各页标题：神装写梯队名，后两页是骑乘证与洗点
	for i := 0; i < nt; i++ {
		tname, _, _ := strings.Cut(psQuestEquipTiers[i].Title, " (")
		if sec := sw.Sections[i]; sec.Title != mid.name+"："+tname || sec.Count != len(psQuestEquipTiers[i].Items) || sec.Msg == "" {
			t.Errorf("第 %d 节：%+v", i+1, sec)
		}
	}
	if sw.Sections[nt].Title != mid.name+"：全版本骑乘证" || sw.Sections[nt].Count != len(psAllRideCertsV2) || sw.Sections[nt+1].Title != mid.name+"：四维洗点重置" || sw.Sections[nt+1].Count != 1 {
		t.Errorf("后两节应是骑乘证与洗点：%+v", sw.Sections[nt:])
	}
	if it := sw.Items[len(sw.Items)-2]; it.Name != "四维洗点重置" || it.Act != psActDeal || len(it.Costs) != 2 || it.Costs[0] != (proto.ShopCost{Unit: "点券", Amount: 100}) || it.Costs[1] != (proto.ShopCost{Unit: "石币", Amount: 10000}) {
		t.Errorf("洗点一行应是 100 点券 + 10,000 石币手续费、点一下进确认：%+v", it)
	}
	// 最后一节是极品人卡：3000 点券 + 300,000 石币手续费；这个测试角色不是 5 转 Lv140，锁住并写明条件
	if sec := sw.Sections[nt+2]; sec.Title != mid.name+"："+perfectName || sec.Count != 1 {
		t.Errorf("最后一节应是极品人卡：%+v", sec)
	}
	if it := sw.Items[len(sw.Items)-1]; it.Name != perfectName || it.Act != psActDeal || len(it.Costs) != 2 || it.Costs[0] != (proto.ShopCost{Unit: "点券", Amount: 3000}) || it.Costs[1] != (proto.ShopCost{Unit: "石币", Amount: 300000}) || !it.Sealed || !strings.Contains(it.Info, "要人物 5 转 Lv140") {
		t.Errorf("极品人卡一行应是 3000 点券 + 300,000 石币手续费，条件不到时锁住：%+v", it)
	}
	// 3.0 以后的件在 2.5 时锁住写「版本未到」，点了不扣
	at := 0
	for _, tr := range psQuestEquipTiers {
		for i, it := range tr.Items {
			want := Era25 < it.MinEra
			if got := sw.Items[at+i]; got.Sealed != want || (want && !psVerLocked(got)) {
				t.Errorf("「%s」锁住应为 %v：%+v", it.Label, want, got)
			}
		}
		at += len(tr.Items)
	}
	v0 := 0
	w.Do(func() { v0 = w.getVouchers(w.players[id]) })
	w.NpcWindowReply(id, mid.id, sw.Seq, 0, fmt.Sprintf("%d|1", total)) // 最后一件神装（7.0）
	w.Do(func() {
		if w.getVouchers(w.players[id]) != v0 {
			t.Error("版本没到的件点了不该扣点券")
		}
	})
	// 买 T3 第 1 件（2.5，500 点券 + 50,000 石币）：序号换算要对（T1 4 件 + T2 8 件 = 12，T3 第 1 件是第 13 项）
	g0 := 0
	w.Do(func() { g0 = w.players[id].char.Gold })
	cl.take()
	w.NpcWindowReply(id, mid.id, sw.Seq, 0, fmt.Sprintf("%d|1", secStart(sw, 2)))
	w.Do(func() {
		p := w.players[id]
		it := psQuestEquipTiers[2].Items[0]
		if psInvCount(p, it.ItemID) != 1 || v0-w.getVouchers(p) != 500 || g0-p.char.Gold != 50000 {
			t.Errorf("买 T3 第 1 件「%s」应扣 500 点券与 50,000 石币：点券 %d→%d 石币 %d→%d 拿到 %d", it.Label, v0, w.getVouchers(p), g0, p.char.Gold, psInvCount(p, it.ItemID))
		}
	})
	// 「0」：第一层没有上一层，只是关窗，不另开窗口
	cl.take()
	w.NpcWindowReply(id, mid.id, sw.Seq, 0, "0")
	if back := psLastShop(cl); back != nil && back.Seq != sw.Seq {
		t.Errorf("「0」不该开别的窗口：%+v", back)
	}
}

// 合成素材行商：第一层是 9 类的分类清单（原版道具店样式，一行一类：名称、「石币」、一包的最低价；分类太多，并成分页要翻十几页反而难找），
// 点一类（act = enter）直接进那一类的清单（一包 5 个，礼盒装），「0」回分类清单。
func TestPlainShopMatShopCategoryLayer(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "plain_mat")
	mat := psFindNPC(w, "PSMatShop")
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		p.char.Gold = 1_000_000
		w.placeOnFloor(p, psHallFloor, mat.x, mat.y+1, 0)
		cl.take()
		w.psTalk(p, mat)
	})
	main := psLastShop(cl)
	grps := allMatGroups()
	if main == nil || !main.Plain || main.Seq != psSeqMatMain || !main.SellOnly || len(main.Items) != len(grps) {
		t.Fatalf("素材行商第一层应是 %d 类的分类清单：%+v", len(grps), main)
	}
	if len(main.Purse) != 1 || main.Purse[0] != (proto.ShopCost{Unit: "石币", Amount: 1_000_000}) {
		t.Errorf("顶上列石币余额：%+v", main.Purse)
	}
	for i, it := range main.Items {
		lo, hi := 1<<30, 0
		for _, m := range grps[i].Items {
			lo, hi = min(lo, m.Price*5), max(hi, m.Price*5)
		}
		wantP := psComma(lo)
		if lo != hi {
			wantP += "起"
		}
		if it.Act != psActEnter || it.UnitText != "石币" || it.PriceText != wantP || len(it.Costs) != 0 || strings.Contains(it.Name, "[") {
			t.Errorf("第 %d 类应是 名称｜石币｜%s、点一下进下一层：%+v", i+1, wantP, it)
		}
		if want := Era40 < grps[i].MinEra; it.Sealed != want || (want && !psVerLocked(it)) {
			t.Errorf("第 %d 类锁住应为 %v：%+v", i+1, want, it)
		}
	}
	// 「[2.5]10级经典物理素材」那一类（脚本买千年花包要进的那类）
	gi := -1
	for i, g := range grps {
		if strings.Contains(g.Title, "10级经典物理素材") {
			gi = i
		}
	}
	w.NpcWindowReply(id, mat.id, main.Seq, 0, fmt.Sprintf("%d|1", gi+1))
	sw := psLastShop(cl)
	if sw == nil || !sw.Plain || sw.Seq != psSeqMatPick || sw.SellOnly || len(sw.Items) != len(grps[gi].Items) || len(sw.Sections) != 0 {
		t.Fatalf("点一类应直接进那一类的清单（有上一层所以是「返回」）：%+v", sw)
	}
	flower := -1
	for i, it := range sw.Items {
		if strings.HasPrefix(it.Name, "千年花×5包") {
			flower = i + 1
			if strings.Contains(it.Name, "万石") || len(it.Costs) != 1 || it.Costs[0] != (proto.ShopCost{Unit: "石币", Amount: 50000}) {
				t.Errorf("千年花包只写名字、价钱放在价钱栏：5 万石币：%+v", it)
			}
		}
	}
	if flower < 0 {
		t.Fatal("清单里没有千年花×5包")
	}
	w.NpcWindowReply(id, mat.id, sw.Seq, 0, fmt.Sprintf("%d|1", flower))
	w.Do(func() {
		p := w.players[id]
		n := 0
		for _, it := range p.inv {
			if it != nil && strings.HasPrefix(it.Arg, "PACK:") {
				n++
			}
		}
		if p.char.Gold != 950_000 || n != 1 {
			t.Errorf("买千年花包应扣 5 万石币、拿到 1 个礼包：石币 %d 礼包 %d", p.char.Gold, n)
		}
	})
	cl.take()
	w.NpcWindowReply(id, mat.id, sw.Seq, 0, "0")
	if back := psLastShop(cl); back == nil || back.Seq != psSeqMatMain || len(back.Items) != len(grps) {
		t.Errorf("「0」应回分类清单：%+v", back)
	}
	// 绕过窗口回传锁住的分类（5.0 以后的分组在 3.0–4.0 时锁着）：不进下一层
	locked := -1
	for i, g := range grps {
		if g.MinEra > Era40 {
			locked = i
			break
		}
	}
	if locked < 0 {
		t.Fatal("要有一个 3.0–4.0 时锁住的分组")
	}
	cl.take()
	w.NpcWindowReply(id, mat.id, main.Seq, 0, fmt.Sprintf("%d|1", locked+1))
	if got := psLastShop(cl); got == nil || got.Seq != psSeqMatMain {
		t.Errorf("锁住的分类点了不该进下一层：%+v", got)
	}
}

// 每张清单每一行：买一件扣的钱（声望、点券、石币含手续费）与清单上写的价钱一致，并且真的拿到东西。
// 清单价钱来自 psRowCost，和改成道具店样式之前表格窗里的标价是同一份（改前改后逐行对照过：229 行完全相同）；这里再核对「写的」与「扣的」一致。
func TestPlainShopsChargeWhatTheyShow(t *testing.T) {
	w, id, cl := psHallSetup(t, "plain_charge")
	type shop struct {
		name  string
		fn    string
		floor int
		open  func(p, n *entity)
	}
	shops := []shop{}
	for _, m := range psQuestMerchants {
		shops = append(shops, shop{"任务行商 " + m.Name, m.FnName, psHallFloor, func(p, n *entity) { w.psTalk(p, n) }})
	}
	shops = append(shops,
		shop{"初级军需官", "PSBasicShop", psHallFloor, func(p, n *entity) { w.psTalk(p, n) }},
		shop{"PK 专用军需官", "PSPKShop", psPKFloor, func(p, n *entity) { w.psTalk(p, n) }},
		shop{"中级点券商城（任务神装）", "PSMidShop", psHallFloor, func(p, n *entity) { w.openMidMain(p, n) }},
	)
	for gi := range allMatGroups() {
		shops = append(shops, shop{fmt.Sprintf("素材行商第 %d 类", gi+1), "PSMatShop", psHallFloor, func(p, n *entity) { w.openMatShopGroupShop(p, n, gi) }})
	}
	rows := 0
	for _, sp := range shops {
		var n *entity
		w.Do(func() {
			for _, o := range w.floors[sp.floor] {
				if o.npc != nil && o.npc.Function == sp.fn && (n == nil || o.id < n.id) {
					n = o
				}
			}
		})
		if n == nil {
			t.Fatalf("没有 NPC %s", sp.fn)
		}
		w.Do(func() {
			p := w.players[id]
			psRichSetup(t, w, p)
			*p.inv = inventory{}
			for _, f := range psDeepFeathers { // 深层羽毛要去过才卖
				w.recordVisitedFloor(p, f.Floor)
			}
			w.placeOnFloor(p, sp.floor, n.x, n.y+1, 0)
			cl.take()
			sp.open(p, n)
		})
		sw := psLastShop(cl)
		if sw == nil || !sw.Plain || len(sw.Items) == 0 {
			t.Fatalf("%s 应开道具店样式的清单：%+v", sp.name, sw)
		}
		for i, it := range sw.Items {
			if it.Sealed {
				t.Errorf("%s 第 %d 行「%s」8.0 通关不该锁住：%+v", sp.name, i+1, it.Name, it)
				continue
			}
			if it.Act != "" { // 兑换（骑乘证、洗点）要交宠物或先确认，由 pspointshop_test.go 逐行核对
				continue
			}
			petRow := false // 任务行商末尾的宠物行（questpet_test.go 另有细查）：领到的是一只宠物，不是道具
			for _, list := range psQuestPets {
				for _, pt := range list {
					petRow = petRow || pt.Name == it.Name && len(it.Costs) == 0
				}
			}
			var g0, f0, v0, pets0 int
			countPets := func(p *entity) (n int) {
				for _, pt := range p.pets.Pets {
					if pt != nil {
						n++
					}
				}
				return
			}
			w.Do(func() {
				p := w.players[id]
				if petRow {
					for k := range p.pets.Pets {
						p.pets.Pets[k] = nil
					}
					p.pets.Ride, p.pets.Battle = -1, -1
				}
				pets0 = countPets(p)
				*p.inv = inventory{}
				p.char.Gold, p.char.Fame = 5_000_000, 100_000*100
				w.addVouchers(p, 100_000-w.getVouchers(p))
				g0, f0, v0 = p.char.Gold, p.char.Fame/100, w.getVouchers(p)
			})
			cl.take()
			w.NpcWindowReply(id, n.id, sw.Seq, 0, fmt.Sprintf("%d|1", i+1))
			w.Do(func() {
				p := w.players[id]
				var wantG, wantF, wantV int
				for _, c := range it.Costs {
					switch c.Unit {
					case "石币":
						wantG = c.Amount
					case "声望":
						wantF = c.Amount
					case "点券":
						wantV = c.Amount
					default:
						t.Errorf("%s 第 %d 行出现意外的货币 %s", sp.name, i+1, c.Unit)
					}
				}
				if g0-p.char.Gold != wantG || f0-p.char.Fame/100 != wantF || v0-w.getVouchers(p) != wantV {
					t.Errorf("%s 第 %d 行「%s」清单写 石币%d 声望%d 点券%d，实际扣 石币%d 声望%d 点券%d", sp.name, i+1, it.Name, wantG, wantF, wantV, g0-p.char.Gold, f0-p.char.Fame/100, v0-w.getVouchers(p))
				}
				got := 0
				for _, x := range p.inv {
					if x != nil {
						got++
					}
				}
				if petRow {
					if got != 0 || countPets(p) != pets0+1 {
						t.Errorf("%s 第 %d 行「%s」应领到 1 只宠物、不给道具：道具 %d 格，宠物 %d → %d", sp.name, i+1, it.Name, got, pets0, countPets(p))
					}
				} else if got != 1 {
					t.Errorf("%s 第 %d 行「%s」买 1 件应拿到 1 格东西，实际 %d 格", sp.name, i+1, it.Name, got)
				}
			})
			rows++
			cl.take()
		}
	}
	t.Logf("共核对 %d 行（%d 张清单）", rows, len(shops))
	if rows < 200 {
		t.Errorf("核对的行数太少：%d", rows)
	}
}

// psVerLocked 这一行因为版本没到而锁住：灰掉、说明区第一行是「版本 X，未达到。」
func psVerLocked(it proto.ShopItem) bool {
	first, _, _ := strings.Cut(it.Info, "\n")
	return it.Sealed && strings.HasPrefix(first, "版本 ") && strings.HasSuffix(first, "，未达到。")
}
