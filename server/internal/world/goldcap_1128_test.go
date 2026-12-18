package world

import (
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 2026-11-28 用户决定：任务 NPC 给石币奖励时，石币放不下不再拒绝成交——任务照常完成，
// 石币加到上限为止、超出的部分作废，并提示一行。其他拒绝条件（背包满、缺物品……）照旧；卖店等非任务流程不变。

// goldCapJinfei 让一个 140 级、做完金飞前半段（事件 81，拿着 PC 团悔过书与飞龙研究报告）的角色站到布鲁斯（飞龙航空本部）旁边。
func goldCapJinfei(t *testing.T, name string, trans, gold int) (w *World, id int, cl *fakeClient, npc *entity) {
	t.Helper()
	w, db, g := setup(t)
	for _, it := range []int{19698, 19699, 20228} {
		if g.Items[it] == nil {
			t.Skipf("没有道具 %d", it)
		}
	}
	npc = findNPC(t, w, "ExChangeMan", "eden81_10")
	c, cl := besideNPC(t, w, db, name, npc)
	id = int(c.ID)
	exChar(w, id, func(e *entity) {
		e.char.Level, e.char.Trans, e.char.Gold = 140, trans, gold
		e.setEventDone(81)
	})
	giveItem(w, id, 19699)
	giveItem(w, id, 19698)
	cl.take()
	return
}

// goldCapRun 对 NPC 说话并一路按到结束，回传这一路上所有的讯息（MESSAGE 段在点选时就结算，ACCEPT 段在最后一页结算）。
func goldCapRun(w *World, cl *fakeClient, id int, npc *entity) (*proto.NpcWindow, []proto.Message) {
	win, msgs := exTalk(w, cl, id, npc)
	if win == nil {
		return nil, msgs
	}
	return win, append(msgs, exFinish(w, cl, id, npc, win)...)
}

func goldCapGold(w *World, id int) (n int) {
	exChar(w, id, func(e *entity) { n = e.char.Gold })
	return
}

// 金飞任务领 20 万的那一步：石币已满（0 转 100 万）——收走两样任务物品、给飞龙证物、石币不变、提示奖励作废。
func TestGoldCapFullQuestStillCompletes(t *testing.T) {
	w, id, cl, npc := goldCapJinfei(t, "gc_full", 0, 1_000_000)
	win, msgs := goldCapRun(w, cl, id, npc)
	if win == nil {
		t.Fatalf("应有窗口：%+v", msgs)
	}
	if strings.Contains(win.Text, "很多石币") {
		t.Fatalf("不该再因石币上限拒绝：%s", win.Text)
	}
	if g := goldCapGold(w, id); g != 1_000_000 {
		t.Fatalf("石币应停在上限 1000000：%d", g)
	}
	if exCount(w, id, 19699) != 0 || exCount(w, id, 19698) != 0 {
		t.Fatal("两样任务物品应被收走")
	}
	if exCount(w, id, 20228) != 1 {
		t.Fatal("其他奖励（20228）应照给")
	}
	if !chatHas(msgs, "已到上限") || !chatHas(msgs, "200000石币奖励作废") {
		t.Fatalf("应提示石币奖励作废：%v", mmChat(msgs))
	}
	if chatHas(msgs, "得到200000的stone") {
		t.Fatal("一分也没拿到时不该说得到石币")
	}
	// 再来一次：物品已交，不会再领
	if win, _ = exTalk(w, cl, id, npc); win != nil && strings.Contains(win.Text, "赏金") {
		t.Fatal("交过之后不应再给赏金")
	}
}

// 石币差一点满：加到上限为止，超出部分作废，提示拿到多少。
func TestGoldCapPartialCredit(t *testing.T) {
	w, id, cl, npc := goldCapJinfei(t, "gc_part", 0, 950_000)
	win, msgs := goldCapRun(w, cl, id, npc)
	if win == nil {
		t.Fatal("应有窗口")
	}
	if g := goldCapGold(w, id); g != 1_000_000 {
		t.Fatalf("应加到上限 1000000：%d", g)
	}
	if !chatHas(msgs, "得到50000的stone") || !chatHas(msgs, "只拿到50000石币，其余150000作废") {
		t.Fatalf("应提示拿到 5 万、15 万作废：%v", mmChat(msgs))
	}
	if exCount(w, id, 19699) != 0 || exCount(w, id, 20228) != 1 {
		t.Fatal("任务照常完成")
	}

	// 转生后上限更高（1 转 200 万）：同一步差 5 万满
	w, id, cl, npc = goldCapJinfei(t, "gc_part_t1", 1, 1_950_000)
	goldCapRun(w, cl, id, npc)
	if g := goldCapGold(w, id); g != 2_000_000 {
		t.Fatalf("1 转应加到 2000000：%d", g)
	}
}

// 刚好放得下（加完正好等于上限）：全额入账、没有提示（旧版会因 >= 把这一步也拒绝）。
func TestGoldCapExactFit(t *testing.T) {
	w, id, cl, npc := goldCapJinfei(t, "gc_exact", 0, 800_000)
	_, msgs := goldCapRun(w, cl, id, npc)
	if g := goldCapGold(w, id); g != 1_000_000 {
		t.Fatalf("应全额入账到 1000000：%d", g)
	}
	if chatHas(msgs, "上限") || !chatHas(msgs, "得到200000的stone") {
		t.Fatalf("刚好放得下不该有上限提示：%v", mmChat(msgs))
	}
}

// 够空间：行为与原来一样（全额、「得到N的stone」、无上限提示）。
func TestGoldCapRoomUnchanged(t *testing.T) {
	w, id, cl, npc := goldCapJinfei(t, "gc_room", 0, 100_000)
	_, msgs := goldCapRun(w, cl, id, npc)
	if g := goldCapGold(w, id); g != 300_000 {
		t.Fatalf("应 +20 万：%d", g)
	}
	if !chatHas(msgs, "得到200000的stone") || chatHas(msgs, "上限") || chatHas(msgs, "作废") {
		t.Fatalf("够空间不该有上限提示：%v", mmChat(msgs))
	}
	if exCount(w, id, 19699) != 0 || exCount(w, id, 20228) != 1 {
		t.Fatal("任务物品应收走、奖励应给")
	}
}

// 背包满等其他拒绝条件照旧：海贼王文狄（2 件道具 + 20 万石币），石币满且背包满——仍然因背包满拒绝，什么都不动。
func TestGoldCapOtherRefusalsStay(t *testing.T) {
	w, db, g := setup(t)
	if g.Items[1448] == nil || g.Items[20289] == nil {
		t.Skip("没有海贼王奖励道具")
	}
	npc := findNPC(t, w, "ExChangeMan", "hijna1-1")
	c, cl := besideNPC(t, w, db, "gc_bag", npc)
	id := int(c.ID)
	exChar(w, id, func(e *entity) {
		e.char.Level, e.char.Gold = 140, 1_000_000
		e.setEventDone(4)
		e.setEventDone(81)
		e.setEventNow(126)
	})
	fillBag(t, w, id)
	cl.take()
	win, msgs := goldCapRun(w, cl, id, npc)
	if win == nil {
		t.Fatal("应有窗口")
	}
	t.Logf("背包满的回应：%q %v", win.Text, mmChat(msgs))
	var done bool
	exChar(w, id, func(e *entity) { done = e.eventDone(126) })
	if done || exCount(w, id, 1448) != 0 || exCount(w, id, 20289) != 0 || goldCapGold(w, id) != 1_000_000 {
		t.Fatal("背包满应整段拒绝：旗标不记、道具不给")
	}

	// 清出空位：石币满照样完成（旗标 126 记下、两件道具给、石币不变、有提示）
	exChar(w, id, func(e *entity) {
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			e.inv[i] = nil
		}
	})
	cl.take()
	_, msgs = goldCapRun(w, cl, id, npc)
	exChar(w, id, func(e *entity) { done = e.eventDone(126) })
	if !done || exCount(w, id, 1448) != 1 || exCount(w, id, 20289) != 1 || goldCapGold(w, id) != 1_000_000 {
		t.Fatalf("有空位、石币满：应照常完成、石币不变（done=%v）", done)
	}
	if !chatHas(msgs, "200000石币奖励作废") {
		t.Fatalf("应提示奖励作废：%v", mmChat(msgs))
	}
}

// 一边付一边收（DelStone + GetStone）：先扣再看放不放得下，净额不吃亏。
func TestGoldCapPayThenGain(t *testing.T) {
	w, db, _ := setup(t)
	n := findNPC(t, w, "ExChangeMan", "eden81_10")
	c, _ := besideNPC(t, w, db, "gc_net", n)
	id := int(c.ID)
	var got, gold int
	exChar(w, id, func(e *entity) {
		e.char.Trans, e.char.Gold = 0, 1_000_000
		got = w.goldReward(e, 30_000, 20_000, true) // 付 2 万后空出 2 万位子 → 只能收 2 万
		gold = e.char.Gold
	})
	if got != 20_000 || gold != 1_020_000 { // 调用者之后还会扣 2 万 → 1,000,000
		t.Fatalf("先扣后收：got=%d gold=%d", got, gold)
	}
}

// 打工类 AddGold（runEventAction）也走同一条：满了不拒绝，超出作废并提示；够空间时不说话（与原来一样）。
func TestGoldCapEventActionAddGold(t *testing.T) {
	w, db, _ := setup(t)
	n := findNPC(t, w, "ExChangeMan", "eden81_10")
	c, cl := besideNPC(t, w, db, "gc_work", n)
	id := int(c.ID)
	var ok bool
	exChar(w, id, func(e *entity) {
		e.char.Gold = 999_000
		ok = w.runEventAction(e, "AddGold:5000")
	})
	msgs := cl.take()
	if !ok || goldCapGold(w, id) != 1_000_000 || !chatHas(msgs, "只拿到1000石币，其余4000作废") {
		t.Fatalf("AddGold 应加到上限并提示：ok=%v gold=%d %v", ok, goldCapGold(w, id), mmChat(msgs))
	}
	exChar(w, id, func(e *entity) {
		e.char.Gold = 0
		w.runEventAction(e, "AddGold:5000")
	})
	if msgs = cl.take(); goldCapGold(w, id) != 5000 || chatHas(msgs, "上限") || chatHas(msgs, "stone") {
		t.Fatalf("够空间应照旧（不说话）：%v", mmChat(msgs))
	}
}

// 非任务流程不变：卖东西给店，卖了会超过上限仍然失败、道具留着；有空间照常卖。
func TestGoldCapShopSellUnchanged(t *testing.T) {
	w, db, g := setup(t)
	var shop *entity
	var itemID int
	w.Do(func() {
		for _, es := range w.floors {
			for _, o := range es {
				if o.npc == nil || o.npc.Function != "ItemShop" || shop != nil {
					continue
				}
				for id, def := range g.Items {
					if p, ok := w.sellPrice(o.npc.Arg, def); ok && p > 0 && def.Type != 0 {
						shop, itemID = o, id
						break
					}
				}
			}
		}
	})
	if shop == nil {
		t.Skip("没有收东西的店")
	}
	c, cl := besideNPC(t, w, db, "gc_sell", shop)
	id := int(c.ID)
	giveItem(w, id, itemID)
	slot := -1
	exChar(w, id, func(e *entity) {
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if e.inv[i] != nil && e.inv[i].ID == itemID {
				slot = i
			}
		}
		e.char.Gold = 1_000_000
	})
	if slot < 0 {
		t.Skip("道具没进背包")
	}
	var sold bool
	exChar(w, id, func(e *entity) { sold = w.shopSell(e, shop, strconv.Itoa(slot)) })
	if sold || exCount(w, id, itemID) != 1 || goldCapGold(w, id) != 1_000_000 {
		t.Fatal("石币已满时卖店应照旧失败、道具留着")
	}
	exChar(w, id, func(e *entity) { e.char.Gold = 0; sold = w.shopSell(e, shop, strconv.Itoa(slot)) })
	cl.take()
	if !sold || exCount(w, id, itemID) != 0 || goldCapGold(w, id) <= 0 {
		t.Fatal("有空间时应照常卖")
	}
}
