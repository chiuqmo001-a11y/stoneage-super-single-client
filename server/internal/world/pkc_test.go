package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// pkc_test.go：2026-11-28 PK 场（2005）三位单机 NPC（PK 专用军需官、PK 竞技裁判与荣誉店、模拟 PK 玩家）：军需官是分页清单；裁判、荣誉店、榜、模拟玩家的测试见 pswin2_test.go。

func pkcFindNPC(w *World, fn string) *entity {
	var n *entity
	w.Do(func() {
		for _, o := range w.floors[psPKFloor] {
			if o.npc != nil && o.npc.Function == fn && (n == nil || o.id < n.id) {
				n = o
			}
		}
	})
	return n
}

// pkcSetup 开一个站在 NPC 面前的角色。
func pkcSetup(t *testing.T, name, fn string) (*World, int, *fakeClient, *entity) {
	t.Helper()
	w, id, cl := psHallSetup(t, name)
	n := pkcFindNPC(w, fn)
	if n == nil {
		t.Fatalf("PK 场里没有 %s", fn)
	}
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psPKFloor, n.x, n.y+1, 0)
		p.char.Level, p.char.Trans = 140, 5
		w.setEra(p, EraCleared)
		cl.take()
		w.psTalk(p, n)
	})
	return w, id, cl, n
}

func pkcWin(t *testing.T, w *World, id int) npcWindow {
	t.Helper()
	var win *npcWindow
	w.Do(func() {
		if p := w.players[id]; p != nil && p.window != nil {
			c := *p.window
			win = &c
		}
	})
	if win == nil {
		t.Fatal("应有窗口，实际没有")
	}
	return *win
}

func pkcReply(w *World, id int, button int, data string) {
	var npc, seq int
	w.Do(func() {
		if win := w.players[id].window; win != nil {
			npc, seq = win.npc, win.seq
		}
	})
	w.NpcWindowReply(id, npc, seq, button, data)
}

func pkcHasBtn(text string, code int, label string) bool {
	return strings.Contains("\n"+text, fmt.Sprintf("\nB|%d|%s", code, label))
}

// ---------------- PK 专用军需官 ----------------

func TestPKC_ShopTables(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl, npc := pkcSetup(t, "pkc_shop", "PSPKShop")
	var sw *proto.ShopWindow
	for _, m := range cl.take() {
		switch v := m.(type) {
		case *proto.ShopWindow:
			sw = v
		case *proto.NpcWindow:
			t.Errorf("PK 军需官进门不该再有分类那一层表格窗：%+v", v)
		}
	}
	total := 0
	for _, c := range psPKCatalog {
		total += len(c.Items)
	}
	if sw == nil || !sw.Plain || sw.Seq != psSeqPKMain || !sw.SellOnly || len(sw.Sections) != len(psPKCatalog) || len(sw.Items) != total {
		t.Fatalf("PK 军需官进门应是分页的原版道具店清单（8.0 通关：%d 类 %d 样，没有上一层所以是「离开」）：%+v", len(psPKCatalog), total, sw)
	}
	for i, sec := range sw.Sections {
		name, _, _ := psShopRowName(psPKCatalog[i].Title)
		if sec.Title != npc.name+"："+name || sec.Msg == "" || sec.Count != len(psPKCatalog[i].Items) {
			t.Errorf("第 %d 页的标题 / 说明行 / 项数不对：%+v", i+1, sec)
		}
	}
	for i, it := range sw.Items {
		if it.Image != 0 || it.Sealed || len(it.Costs) != 1 || it.Costs[0].Unit != "石币" {
			t.Fatalf("第 %d 行：只写石币价、不放图、8.0 通关都开放：%+v", i+1, it)
		}
	}
	c, it := psPKCatalog[0], psPKCatalog[0].Items[0]
	if sw.Items[0].Costs[0].Amount != it.Price || sw.Items[0].Name != psBareName(it.Label) {
		t.Fatalf("第 1 行应是「%s」%d 石币：%+v", psBareName(it.Label), it.Price, sw.Items[0])
	}
	var gold0, have0 int
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 1_000_000
		gold0, have0 = p.char.Gold, psInvCount(p, it.ItemID)
	})
	// 买 2 个：直接成交（个数窗与确认窗是客户端问完才回传的），扣 2 倍石币，重开清单
	w.NpcWindowReply(id, npc.id, sw.Seq, 0, "1|2")
	w.Do(func() {
		p := w.players[id]
		if p.char.Gold != gold0-2*it.Price || psInvCount(p, it.ItemID) != have0+2 {
			t.Fatalf("买 2 个应扣 %d 石币、得 2 件：石币 %d→%d，道具 %d→%d", 2*it.Price, gold0, p.char.Gold, have0, psInvCount(p, it.ItemID))
		}
	})
	if again := psLastShop(cl); again == nil || !again.Plain || again.Seq != psSeqPKMain || again.Purse[0].Amount != gold0-2*it.Price {
		t.Fatalf("成交后应重开清单、余额更新：%+v", again)
	}
	// 最后一类的最后一件（第二页）也买得到：序号换算对
	lastCat := psPKCatalog[len(psPKCatalog)-1]
	lastIt := lastCat.Items[len(lastCat.Items)-1]
	have1 := 0
	w.Do(func() { have1 = psInvCount(w.players[id], lastIt.ItemID) })
	w.NpcWindowReply(id, npc.id, sw.Seq, 0, fmt.Sprintf("%d|1", total))
	w.Do(func() {
		if psInvCount(w.players[id], lastIt.ItemID) != have1+1 {
			t.Fatalf("清单最后一项应是「%s」", lastIt.Label)
		}
	})
	_ = c
	// 「0」是离开：不开新窗
	cl.take()
	w.NpcWindowReply(id, npc.id, sw.Seq, 0, "0")
	if m := cl.take(); len(m) != 0 {
		t.Errorf("离开后不该再开窗口：%+v", m)
	}
}

func TestPKC_ShopEraLockAndPoor(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl, npc := pkcSetup(t, "pkc_shop2", "PSPKShop")
	cl.take()
	w.Do(func() { w.setEra(w.players[id], Era25); w.players[id].char.Gold = 10_000_000; w.psTalk(w.players[id], npc) })
	sw := psLastShop(cl)
	if sw == nil || !sw.Plain {
		t.Fatalf("2.5 时应开清单：%+v", sw)
	}
	// 3.0 以后的分类照样摆出来：灰掉、写「版本未到」、价钱照列；买不了、不扣钱
	at, locked := 0, 0
	for ci, c := range psPKCatalog {
		for i := range c.Items {
			it := sw.Items[at+i]
			want := c.MinEra > Era25
			if it.Sealed != want || (want && !psVerLocked(it)) || len(it.Costs) != 1 {
				t.Fatalf("第 %d 类第 %d 行锁住应为 %v 并写「版本未到」：%+v", ci+1, i+1, want, it)
			}
			if want {
				locked++
			}
		}
		at += len(c.Items)
	}
	if locked == 0 {
		t.Fatal("应有版本没到的类")
	}
	g0 := 0
	w.Do(func() { g0 = w.players[id].char.Gold })
	w.NpcWindowReply(id, npc.id, sw.Seq, 0, fmt.Sprintf("%d|1", len(sw.Items))) // 最后一类（6.0）
	w.Do(func() {
		if w.players[id].char.Gold != g0 {
			t.Fatal("版本没到的行点了不该扣钱")
		}
	})
	if msg := psChats(cl); !strings.Contains(msg, "解锁") {
		t.Errorf("版本没到应提示解锁条件：%q", msg)
	}
	// 钱不够：说明原因，不扣，重开清单
	w.Do(func() { w.players[id].char.Gold = 0; cl.take() })
	w.NpcWindowReply(id, npc.id, sw.Seq, 0, "1|1")
	var again *proto.ShopWindow
	var said strings.Builder
	for _, m := range cl.take() {
		switch v := m.(type) {
		case *proto.ShopWindow:
			again = v
		case *proto.ChatMsg:
			said.WriteString(v.Text)
		}
	}
	if !strings.Contains(said.String(), "石币不足") {
		t.Errorf("钱不够应提示：%q", said.String())
	}
	if again == nil || again.Seq != psSeqPKMain {
		t.Fatalf("钱不够应重开清单：%+v", again)
	}
}
