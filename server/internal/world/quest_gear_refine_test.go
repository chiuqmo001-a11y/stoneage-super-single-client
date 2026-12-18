package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 任务 NPC 奖励的装备按领奖时的转生次数带精炼（用户 2026-11-28 定）：
// 精炼等级 = min(转生次数, 5, 当前纪元精炼上限)；武器、防具、饰品生效，消耗品 / 宠物 / 任务道具不变；商店买的不带。

func qgWorld(t *testing.T) (*World, func(id, trans, era int)) {
	t.Helper()
	w, _, _ := setup(t)
	w.PrivateServer = true
	return w, func(id, trans, era int) {
		w.Do(func() {
			p := w.players[id]
			p.char.Trans = trans
			w.setEra(p, era)
		})
	}
}

func qgWant(trans, era int) int {
	return max(0, min(trans, 5, eraRefineCap(era)))
}

// 装备类别与精炼等级：武器（精灵王之弓）、防具（仪之兜）、饰品（风的锁）都带，消耗品（肉）、任务道具（仪之玉）不带。
func TestQuestGearRefineByTransAndEra(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, set := qgWorld(t)
	g := w.game
	db := w.db
	n := exactNPC(t, w, "ExChangeMan", "jaruga/event/event04_1")
	for _, id := range []int{2775, 2418, 2735, 2205, 2417} {
		if g.Items[id] == nil {
			t.Skipf("没有道具 %d", id)
		}
	}
	c, _ := besideNPC(t, w, db, "qgtable", n)
	pid := int(c.ID)
	cases := []struct{ era, trans int }{
		{Era40, 0}, {Era40, 1}, {Era40, 2}, {Era40, 3}, {Era40, 4}, {Era40, 5}, {Era40, 6},
		{Era25, 0}, {Era25, 1}, {Era25, 3}, {Era25, 4}, {Era25, 5}, {Era25, 6},
		{Era50, 5}, {Era50, 6},
	}
	for _, cs := range cases {
		set(pid, cs.trans, cs.era)
		want := qgWant(cs.trans, cs.era)
		w.Do(func() {
			p := w.players[pid]
			p.inv = &inventory{}
			ok, _ := w.exAddItems(p, "2775,2418,2735,2205*2,2417")
			if !ok {
				t.Fatalf("era=%d trans=%d：给道具失败", cs.era, cs.trans)
			}
			for _, id := range []int{2775, 2418, 2735} {
				it := p.inv[w.findItemSlot(p, id)]
				if it.Refine != want {
					t.Errorf("era=%d trans=%d：%s 应 +%d，实际 +%d", cs.era, cs.trans, g.Items[id].Name, want, it.Refine)
				}
			}
			for _, id := range []int{2205, 2417} {
				if it := p.inv[w.findItemSlot(p, id)]; it.Refine != 0 {
					t.Errorf("era=%d trans=%d：非装备 %s 不该带精炼：+%d", cs.era, cs.trans, g.Items[id].Name, it.Refine)
				}
			}
		})
	}
	// 预期的几个关键值写死，免得公式和测试一起错
	for _, k := range []struct{ era, trans, want int }{{Era40, 0, 0}, {Era40, 1, 1}, {Era40, 3, 3}, {Era40, 5, 5}, {Era40, 6, 5}, {Era25, 5, 3}, {Era25, 6, 3}} {
		if got := qgWant(k.trans, k.era); got != k.want {
			t.Errorf("era=%d trans=%d 期望 +%d，公式给出 +%d", k.era, k.trans, k.want, got)
		}
	}
}

// 非单机（PrivateServer 关）不加精炼。
func TestQuestGearRefineOffWithoutPrivateServer(t *testing.T) {
	w, set := qgWorld(t)
	w.PrivateServer = false
	n := exactNPC(t, w, "ExChangeMan", "jaruga/event/event04_1")
	if w.game.Items[2418] == nil {
		t.Skip("没有仪之兜")
	}
	c, _ := besideNPC(t, w, w.db, "qgoff", n)
	set(int(c.ID), 5, Era40)
	w.Do(func() {
		p := w.players[int(c.ID)]
		w.exAddItems(p, "2418")
		if it := p.inv[w.findItemSlot(p, 2418)]; it.Refine != 0 {
			t.Errorf("PrivateServer 关闭时不该带精炼：+%d", it.Refine)
		}
	})
}

// findItemSlot 回传第一个该编号的格位（包含装备位）。
func (w *World) findItemSlot(p *entity, id int) int {
	for i, it := range p.inv {
		if it != nil && it.ID == id {
			return i
		}
	}
	return 0
}

// 成人礼实走：3 转、3.0-4.0 纪元领仪之兜 → 道具栏名字「仪之兜+3」、提示带 +3、面板计入、存档读回仍在；0 转原样。
func TestQuestGearRefineAdultFlow(t *testing.T) {
	w, set := qgWorld(t)
	g := w.game
	judge := exactNPC(t, w, "ExChangeMan", "jaruga/event/event04_1")
	if g.Items[2417] == nil || g.Items[2418] == nil {
		t.Skip("没有仪之玉 / 仪之兜")
	}
	for _, trans := range []int{0, 3} {
		c, cl := besideNPC(t, w, w.db, "qgadult"+itoa(trans), judge)
		id := int(c.ID)
		set(id, trans, Era40)
		w.Do(func() { w.players[id].inv = &inventory{} }) // 单机新角色有新手礼包，先清空免得背包满
		for range 15 {
			giveItem(w, id, 2417)
		}
		win, _ := exTalk(w, cl, id, judge)
		if win == nil || win.Buttons&BtnYes == 0 {
			t.Fatalf("trans=%d：带着 15 颗玉应是 ACCEPT 的是/否窗口：%+v", trans, win)
		}
		msgs := exFinish(w, cl, id, judge, win)
		if exCount(w, id, 2418) != 1 {
			t.Fatalf("trans=%d：应拿到仪之兜", trans)
		}
		wantName := "仪之兜"
		if trans > 0 {
			wantName = "仪之兜+" + itoa(trans)
		}
		if txt := fmtMsgs(msgs); !strings.Contains(txt, "拿到"+wantName+"。") {
			t.Errorf("trans=%d：提示应是「拿到%s。」：%s", trans, wantName, txt)
		}
		// 道具栏送给客户端的名字
		var inv *proto.Inventory
		for _, m := range msgs {
			if v, ok := m.(*proto.Inventory); ok {
				inv = v
			}
		}
		if inv == nil {
			t.Fatalf("trans=%d：应送一次道具栏", trans)
		}
		found := false
		for _, it := range inv.Items {
			if it.ID == 2418 {
				found = true
				if it.Name != wantName {
					t.Errorf("trans=%d：道具栏名字应是 %s：%s", trans, wantName, it.Name)
				}
			}
		}
		if !found {
			t.Fatalf("trans=%d：道具栏里没有仪之兜", trans)
		}
		w.Do(func() {
			p := w.players[id]
			slot := w.findItemSlot(p, 2418)
			it := p.inv[slot]
			if it.Refine != trans {
				t.Fatalf("trans=%d：Refine 应是 %d：%d", trans, trans, it.Refine)
			}
			// 穿上看面板：与同一件 +0 比，防 +3N、血 +15N
			p.inv[slot] = nil
			p.inv[data.SlotHead] = it
			with := w.stats(p)
			it.Refine = 0
			base := w.stats(p)
			it.Refine = trans
			if with.Def-base.Def != 3*trans || with.MaxHP-base.MaxHP != 15*trans {
				t.Errorf("trans=%d：面板应多 防+%d 血+%d：防 %d→%d 血 %d→%d", trans, 3*trans, 15*trans, base.Def, with.Def, base.MaxHP, with.MaxHP)
			}
			// 存档读回
			p.char.Items = p.inv.String()
			back := parseInventory(p.char.Items)
			if back[data.SlotHead] == nil || back[data.SlotHead].Refine != trans {
				t.Errorf("trans=%d：存档读回后精炼应还在：%+v", trans, back[data.SlotHead])
			}
			p.inv = back
			if again := w.stats(p); again.Def != with.Def || again.MaxHP != with.MaxHP {
				t.Errorf("trans=%d：读回后面板应一致：%+v vs %+v", trans, again, with)
			}
		})
	}
}

// 随机给装备（GetRandItem）同样带精炼：抽中的武器 +5、抽中的消耗品不带；提示用带 +N 的名字。
func TestQuestGearRefineRandItem(t *testing.T) {
	w, set := qgWorld(t)
	g := w.game
	judge := exactNPC(t, w, "ExChangeMan", "jaruga/event/event04_1")
	for _, id := range []int{2688, 2689, 2690, 2205} {
		if g.Items[id] == nil {
			t.Skipf("没有道具 %d", id)
		}
	}
	c, cl := besideNPC(t, w, w.db, "qgrand", judge)
	id := int(c.ID)
	set(id, 5, Era40)
	sawEquip, sawMeat := false, false
	for i := 0; i < 60; i++ {
		w.Do(func() {
			p := w.players[id]
			p.inv = &inventory{}
			if !w.exRandItem(p, "2688,2689,2690,2205") {
				t.Fatal("随机给道具失败")
			}
			for _, it := range p.inv {
				if it == nil {
					continue
				}
				if data.EquipSlot(g.Items[it.ID].Type) >= 0 {
					sawEquip = true
					if it.Refine != 5 {
						t.Errorf("抽中的装备 %s 应 +5：+%d", g.Items[it.ID].Name, it.Refine)
					}
					if txt := fmtMsgs(cl.take()); !strings.Contains(txt, "收下了"+g.Items[it.ID].Name+"+5") {
						t.Errorf("提示应带 +5：%s", txt)
					}
				} else {
					sawMeat = true
					if it.Refine != 0 {
						t.Errorf("抽中的消耗品不该带精炼：+%d", it.Refine)
					}
					if txt := fmtMsgs(cl.take()); !strings.Contains(txt, "收下了"+g.Items[it.ID].Name) || strings.Contains(txt, "+") {
						t.Errorf("消耗品提示不该带 +N：%s", txt)
					}
				}
			}
		})
	}
	if !sawEquip || !sawMeat {
		t.Errorf("60 次里应抽到装备也抽到消耗品：%v %v", sawEquip, sawMeat)
	}
}

// 同一个任务里同时给装备、消耗品、随机装备、宠物：只有装备带精炼，消耗品个数、宠物照给。
func TestQuestGearRefineMixedReward(t *testing.T) {
	w, set := qgWorld(t)
	g := w.game
	judge := exactNPC(t, w, "ExChangeMan", "jaruga/event/event04_1")
	for _, id := range []int{2775, 2205, 2688, 2689} {
		if g.Items[id] == nil {
			t.Skipf("没有道具 %d", id)
		}
	}
	if g.Battle.Enemies[44] == nil {
		t.Skip("没有敌人 44")
	}
	c, cl := besideNPC(t, w, w.db, "qgmixed", judge)
	id := int(c.ID)
	set(id, 4, Era40)
	w.Do(func() {
		w.players[id].inv = &inventory{} // 清掉新手礼包
		w.players[id].pets.Pets = [5]*Pet{}
		cp := *judge.npc
		cp.Arg = "EventNo:900|TYPE:ACCEPT|EVENT:LV>0|AcceptMsg:给你。|ThanksMsg:收下吧。|GetItem:2775,2205*2|GetRandItem:2688,2689|GetPet:44|EndSetFlg:900|EventEnd"
		judge.npc = &cp
	})
	win, _ := exTalk(w, cl, id, judge)
	if win == nil {
		t.Fatal("应有交换窗口")
	}
	exFinish(w, cl, id, judge, win)
	w.Do(func() {
		p := w.players[id]
		weapons, meat := 0, 0
		for _, it := range p.inv {
			if it == nil {
				continue
			}
			switch it.ID {
			case 2775, 2688, 2689:
				weapons++
				if it.Refine != 4 {
					t.Errorf("武器 %s 应 +4：+%d", g.Items[it.ID].Name, it.Refine)
				}
			case 2205:
				meat += it.count()
				if it.Refine != 0 {
					t.Errorf("消耗品不带精炼：%+v", it)
				}
			}
		}
		if meat != 2 {
			t.Errorf("消耗品应给 2 个：%d", meat)
		}
		if weapons != 2 {
			t.Errorf("应拿到 2 件武器（弓 + 随机一件）：%d", weapons)
		}
		pets := 0
		for _, pt := range p.pets.Pets {
			if pt != nil {
				pets++
			}
		}
		if pets != 1 {
			t.Errorf("应拿到 1 只宠物：%d", pets)
		}
	})
}

// 商店买的装备不带精炼（即使是 5 转）。
func TestQuestGearRefineShopNotAffected(t *testing.T) {
	w, set := qgWorld(t)
	n := findNPC(t, w, "ItemShop", "ss_1001_17_13")
	c, cl := besideNPC(t, w, w.db, "qgshop", n)
	id := int(c.ID)
	set(id, 5, Era40)
	w.Do(func() { w.players[id].char.Gold = 100000 })
	w.Talk(id, n.id)
	menu, ok := find[*proto.ShopWindow](cl.take())
	if !ok {
		t.Fatal("应打开买卖选单")
	}
	w.NpcWindowReply(id, n.id, menu.Seq, 0, "1")
	buy, ok := find[*proto.ShopWindow](cl.take())
	if !ok || len(buy.Items) == 0 {
		t.Fatal("应打开买的清单")
	}
	w.NpcWindowReply(id, n.id, buy.Seq, 0, "1|1")
	cl.take()
	w.Do(func() {
		p := w.players[id]
		slot := w.findItemSlot(p, 0)
		it := p.inv[slot]
		if it == nil || it.ID != 0 {
			t.Fatal("应买到 0 号道具（小斧头）")
		}
		if data.EquipSlot(w.game.Items[0].Type) < 0 {
			t.Fatal("0 号道具应是武器")
		}
		if it.Refine != 0 {
			t.Errorf("商店买的武器不该带精炼：+%d", it.Refine)
		}
	})
}

// 带精炼的装备与不带精炼的同编号装备不叠（投掷类可堆叠，叠起来会丢精炼）。
func TestAddItemDoesNotStackAcrossRefine(t *testing.T) {
	w, _, g := setup(t)
	def := g.Items[2775]
	if def == nil {
		t.Skip("没有道具")
	}
	inv := &inventory{}
	a := w.newItem(def)
	b := w.newItem(def)
	b.Refine = 3
	w.addItem(inv, a)
	w.addItem(inv, b)
	n := 0
	for _, it := range inv {
		if it != nil {
			n++
		}
	}
	if n != 2 {
		t.Errorf("精炼不同的应分两格：%d", n)
	}
}

// 漆黑洞窟 16 层考古家换精灵王之弓（事件 53，ACCEPT 段没有 DelItem、也没写「没换过」的条件）：
// 同一转里反复对话不会再给第二把——exSelect 会跳过已经做完的 EventNo（53 在 EndSetFlg 里），四件信物也留在身上。
// 转生清掉 53 之后才又能换一把（每转一把，是设计）。
func TestSikkokuBowOncePerTranmigration(t *testing.T) {
	w, set := qgWorld(t)
	g := w.game
	for _, it := range []int{2775, 2701, 2707, 2735, 2770} {
		if g.Items[it] == nil {
			t.Skipf("没有道具 %d", it)
		}
	}
	n5 := exactNPC(t, w, "ExChangeMan", "add80/giiru/event/sikkoku05")
	c, cl := besideNPC(t, w, w.db, "qgbow", n5)
	id := int(c.ID)
	set(id, 3, Era40)
	for _, it := range []int{2701, 2707, 2735, 2770} {
		giveItem(w, id, it)
	}
	claim := func() {
		t.Helper()
		win, _ := exTalk(w, cl, id, n5)
		if win != nil {
			exFinish(w, cl, id, n5, win)
		}
	}
	claim()
	if exCount(w, id, 2775) != 1 {
		t.Fatalf("第一次应换到 1 把弓：%d", exCount(w, id, 2775))
	}
	w.Do(func() {
		p := w.players[id]
		if it := p.inv[w.findItemSlot(p, 2775)]; it.Refine != 3 {
			t.Errorf("3 转的弓应 +3：+%d", it.Refine)
		}
		if !p.eventDone(53) {
			t.Error("换弓后事件 53 应做完")
		}
	})
	for i := 0; i < 3; i++ {
		claim()
		if exCount(w, id, 2775) != 1 {
			t.Fatalf("同一转里第 %d 次再找考古家不该再给弓：%d", i+2, exCount(w, id, 2775))
		}
	}
	for _, it := range []int{2701, 2707, 2735, 2770} {
		if exCount(w, id, it) != 1 {
			t.Errorf("信物 %d 不该被收走：%d", it, exCount(w, id, it))
		}
	}
	// 转生清掉旗标 53（transFlags）后，下一转才能再换一把，带新一转的精炼
	set(id, 4, Era40)
	w.Do(func() { w.players[id].clearEvent(53) })
	claim()
	if exCount(w, id, 2775) != 2 {
		t.Fatalf("转生后应能再换第二把：%d", exCount(w, id, 2775))
	}
	w.Do(func() {
		p := w.players[id]
		refines := map[int]bool{}
		for _, it := range p.inv {
			if it != nil && it.ID == 2775 {
				refines[it.Refine] = true
			}
		}
		if !refines[3] || !refines[4] {
			t.Errorf("两把弓应分别是 +3（旧）与 +4（新）：%v", refines)
		}
	})
}

// 点开道具看到的「实际」数值要含精炼加成：仪之兜 +3 的防 = 原防 + 9、体（血）+45；饰品是 攻防敏 +3、血 +60；无精炼时不变。
func TestItemParamsIncludeRefine(t *testing.T) {
	w, _, g := setup(t)
	helm, amulet := g.Items[2418], g.Items[2427]
	if helm == nil || amulet == nil {
		t.Skip("没有仪之兜 / 老爷爷的护身符")
	}
	h := w.newItem(helm)
	base := itemParams(helm, h)
	h.Refine = 3
	if got, want := itemParams(helm, h), fmt.Sprintf("防%+d", h.Mods[data.ModDef]+9); !strings.Contains(got, want) || !strings.Contains(got, "体+45") {
		t.Errorf("仪之兜 +3 的实际数值应含 %s 与 体+45：%q（无精炼是 %q）", want, got, base)
	}
	a := w.newItem(amulet)
	if got := itemParams(amulet, a); strings.Contains(got, "攻") || strings.Contains(got, "体") {
		t.Errorf("无精炼的护身符不该有攻防敏体：%q", got)
	}
	a.Refine = 3
	if got := itemParams(amulet, a); !strings.Contains(got, "攻+3") || !strings.Contains(got, "防+3") || !strings.Contains(got, "敏+3") || !strings.Contains(got, "体+60") {
		t.Errorf("护身符 +3 应含 攻+3 防+3 敏+3 体+60：%q", got)
	}
}
