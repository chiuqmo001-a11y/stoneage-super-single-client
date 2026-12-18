package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 单机版买卖与记录点：记录点不用交素材但要确认；拍卖行（左上角菜单）买了扣钱、库存减一。
func TestSavePointConfirmAndAuction(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.Rules.ExpRate = 20
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "stall_tester", 100000, 30)
	id := int(c.ID)

	// 1) 记录点：说话先问"是 / 否"，不收道具；按"否"不登记，按"是"登记
	var sp *entity
	w.Do(func() {
		for _, fl := range []int{2000, 1000, 3000, 4000} {
			for _, o := range w.floors[fl] {
				if o.npc != nil && o.npc.Function == "SavePoint" {
					if _, ok := savePointArg(o); ok && sp == nil {
						sp = o
					}
				}
			}
		}
		if sp == nil {
			return
		}
		p := w.players[id]
		p.char.Elder = -1
		w.placeOnFloor(p, sp.floor, sp.x, sp.y+1, 0)
		p.dir = 0 // 面向北边的 NPC
		for d := 0; d < 8; d++ {
			p.dir = d
			if inFront(p, sp, 2) {
				break
			}
		}
	})
	if sp == nil {
		t.Skip("数据里找不到记录点 NPC")
	}
	cl.take()
	w.Talk(id, sp.id)
	win, _ := find[*proto.NpcWindow](cl.take())
	if win == nil || win.Buttons != BtnYesNo || !strings.Contains(win.Text, "记录点") {
		t.Fatalf("记录点应先弹是/否确认：%+v", win)
	}
	wantID, _ := savePointArg(sp)
	w.NpcWindowReply(id, sp.id, win.Seq, BtnNo, "")
	w.Do(func() {
		if w.players[id].char.Elder == wantID {
			t.Errorf("按“否”不该登记记录点")
		}
	})
	w.Talk(id, sp.id)
	win, _ = find[*proto.NpcWindow](cl.take())
	w.NpcWindowReply(id, sp.id, win.Seq, BtnYes, "")
	w.Do(func() {
		if got := w.players[id].char.Elder; got != wantID {
			t.Errorf("按“是”应登记记录点 %d，实际 %d", wantID, got)
		}
	})

	// 2) 拍卖行：打开表格 → 选一件声望标价的道具按「确定」→ 扣钱、库存减一、道具入包
	var goods *auctionGoods
	var tab, row int
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		w.refreshAuction(10)
		for _, g := range w.auctionLots(Era25) {
			if g.Kind == "item" && g.Currency == marketCurFame && g.Stock > 0 {
				goods = g
				break
			}
		}
		if goods == nil {
			return
		}
		tab, row = aucTestRow(t, w, p, goods)
		p.char.Gold = 1_000_000
		p.char.Fame = 100_000 * 100
	})
	if goods == nil {
		t.Fatal("拍卖行里没有声望标价的道具")
	}
	cl.take()
	w.Chat(id, "near", "/ps_auction", 0, 0)
	sw, _ := find[*proto.ShopWindow](cl.take())
	if sw == nil || sw.Seq != psSeqAuction || !sw.Plain || len(sw.Sections) != 3 {
		t.Fatalf("/ps_auction 应打开拍卖行（原版道具店样式、宠物 / 装备 / 素材三节）：%+v", sw)
	}
	var price, stock, itemID int
	w.Do(func() { price, stock, itemID = w.auctionPrice(w.players[id], goods), goods.Stock, goods.ItemID })
	idx := row // 回传「全清单第几项|1」：前面几节的货先数过去
	for i := 0; i < tab; i++ {
		idx += sw.Sections[i].Count
	}
	w.NpcWindowReply(id, 0, psSeqAuction, 0, fmt.Sprintf("%d|1", idx))
	ask, _ := find[*proto.ShopWindow](cl.take())
	if ask == nil || ask.Mode != "ask" || !strings.HasPrefix(ask.Main, "确定要买「") {
		t.Fatalf("买拍卖行的货应先出确认窗：%+v", ask)
	}
	w.NpcWindowReply(id, 0, ask.Seq, 0, "1") // 确认窗按「是」，成交
	w.Do(func() {
		p := w.players[id]
		if p.char.Fame/100 != 100_000-price {
			t.Errorf("买完应扣 %d 声望，剩 %d", price, p.char.Fame/100)
		}
		has := false
		for _, it := range p.inv {
			if it != nil && it.ID == itemID {
				has = true
			}
		}
		if !has {
			t.Errorf("买到的道具 %d 没进背包", itemID)
		}
		if goods.Stock != stock-1 {
			t.Errorf("库存应从 %d 变成 %d，实际 %d", stock, stock-1, goods.Stock)
		}
	})
}

// 拍卖行卖的每一样道具都要在道具资料里找得到（不然清单会是空的或点了没反应）。
func TestAuctionItemsExist(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	done := make(chan struct{})
	w.Do(func() {
		defer close(done)
		w.refreshAuction(20)
		for _, vd := range w.auction.sellers {
			for era := Era25; era <= Era50; era++ {
				for _, g := range w.sellerGoodsForEra(vd, era) {
					if g.Kind == "item" && w.game.Items[g.ItemID] == nil {
						t.Errorf("%s 的拍卖货（%d 纪元）「%s」编号 %d 在道具资料里不存在", vd.Name, era, g.Name, g.ItemID)
					}
				}
			}
		}
	})
	<-done
}

// 初级军需官的智慧果礼包清单是原版道具店样式（样板）：「第几项|个数」一件一件买，钱不够就停、已买的照扣、不会多扣。
func TestPSItemShopWindowBuysCount(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "shopwin_tester", 100000, 30)
	id := int(c.ID)
	var shop *entity
	w.Do(func() {
		for _, o := range w.floors[psHallFloor] {
			if o.npc != nil && o.npc.Function == "PSBasicShop" {
				shop = o
			}
		}
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, shop.x, shop.y+1, 0)
		p.char.Fame = (100*2 + 50) * 100 // 只够买 2 包最便宜的智慧果礼包（1.5 倍 100 声望一包）
	})
	cl.take()
	w.Talk(id, shop.id)
	sw := psLastShop(cl)
	if sw == nil {
		t.Fatal("初级军需官没有回应")
	}
	// 初级军需官第 1 页是智慧果礼包（2026-11-27 改用声望买）；清单是原版道具店样式：回传「第几项|个数」
	if !sw.Plain || sw.Mode != "buy" || len(sw.Sections) == 0 || sw.Sections[0].Count != 4 || sw.Items[0].Image != 0 || len(sw.Purse) != 2 || sw.Purse[0].Unit != "声望" || sw.Purse[1].Unit != "石币" {
		t.Fatalf("初级军需官应是原版道具店样式的分页清单（第 1 页智慧果礼包 4 行、不放图、顶上列声望与石币余额）：%+v", sw)
	}
	for i, price := range []int{100, 200, 300, 500} {
		if c := sw.Items[i].Costs; len(c) != 1 || c[0].Unit != "声望" || c[0].Amount != price {
			t.Errorf("第 %d 行应只收 %d 声望：%+v", i+1, price, c)
		}
	}
	w.Do(func() { w.players[id].char.Fame = 99 * 100 }) // 声望不够最便宜的一包（100）：不成交
	w.NpcWindowReply(id, shop.id, sw.Seq, 0, "1|1")
	if msg := psChats(cl); !strings.Contains(msg, "声望不足") {
		t.Fatalf("声望不够应提示：%q", msg)
	}
	w.Do(func() {
		if f := w.players[id].char.Fame / 100; f != 99 {
			t.Errorf("买不起时不该扣声望：剩 %d", f)
		}
		w.players[id].char.Fame = 250 * 100
	})
	cl.take()
	w.NpcWindowReply(id, shop.id, sw.Seq, 0, "1|3") // 个数窗选了 3 个：只买得起 2 个，买到第 3 个停（钱不够），已买的照扣
	w.Do(func() {
		if f := w.players[id].char.Fame / 100; f != 50 {
			t.Errorf("买 2 包应剩 50 声望，实际 %d", f)
		}
		n := 0
		for _, it := range w.players[id].inv {
			if it != nil && strings.HasPrefix(it.Arg, "PACK:") {
				n++
			}
		}
		if n != 2 {
			t.Errorf("应拿到 2 个智慧果礼包，实际 %d：%v", n, w.players[id].inv)
		}
	})
	if again := psLastShop(cl); again == nil || !again.Plain || again.Seq != psSeqBasicMain || again.Purse[0].Amount != 50 {
		t.Errorf("买完应重送清单、余额更新：%+v", again)
	}
}
