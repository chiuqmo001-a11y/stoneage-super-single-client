package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 用户 2026-11-27 决定的两个任务精简，用真实 NPC 数据对话验证（gamedata/npc/jaruga/event/hekisei01、hekisei03、20501ev1、20501ev2）。

// 碧青方案 A：15 楼女神艾妮基直接收深蓝色石头 2767 + 群青的水 2768，给水的戒指 2770、魅力 +1、事件 46 完成；
// 不用去水苍洞窟 8 楼找贤者合成碧青水晶 2769。身上有水苍之贝 2766 也不能挡住交付。
func TestHekiseiGoddessTakesStoneAndWater(t *testing.T) {
	w, db, _ := setup(t)
	goddess := findNPC(t, w, "ExChangeMan", "jaruga/event/hekisei01")
	sage := findNPC(t, w, "ExChangeMan", "jaruga/event/hekisei03")
	c, cl := besideNPC(t, w, db, "hekiA", goddess)
	id := int(c.ID)
	exChar(w, id, func(p *entity) {
		p.char.Level = 80
		p.setEventDone(4)
		p.setEventDone(39)
		p.setEventNow(46)
	})

	// 只有石头、没有水：女神只说明，不完成；说明里不再叫人去找贤者
	giveItem(w, id, 2767)
	win, _ := exTalk(w, cl, id, goddess)
	if win == nil || !strings.Contains(win.Text, "再来我会把详情说出来") {
		t.Fatalf("缺水时女神应只说明：%+v", win)
	}
	msgs := exFinish(w, cl, id, goddess, win)
	for _, m := range msgs {
		if nw, ok := m.(*proto.NpcWindow); ok && strings.Contains(nw.Text, "贤者") {
			t.Errorf("女神的说明不该再叫人去找贤者：%q", nw.Text)
		}
	}
	exChar(w, id, func(p *entity) {
		if p.eventDone(46) || !p.eventNow(46) {
			t.Fatal("缺水时不应完成事件 46")
		}
	})

	// 误找贤者：只说明去找女神，不收东西、不给水晶
	giveItem(w, id, 2768)
	w.Do(func() { w.placeOnFloor(w.players[id], sage.floor, sage.x+1, sage.y, 2) })
	cl.take()
	win, _ = exTalk(w, cl, id, sage)
	if win == nil || !strings.Contains(win.Text, "直接拿去交给她") {
		t.Fatalf("贤者应说明直接去找女神：%+v", win)
	}
	exFinish(w, cl, id, sage, win)
	if exCount(w, id, 2767) != 1 || exCount(w, id, 2768) != 1 || exCount(w, id, 2769) != 0 {
		t.Fatalf("贤者不该收走石头和水、也不该给水晶：石头 %d 水 %d 水晶 %d", exCount(w, id, 2767), exCount(w, id, 2768), exCount(w, id, 2769))
	}

	// 带着石头 + 水（再加一个水苍之贝）找女神：直接完成
	giveItem(w, id, 2766)
	w.Do(func() { w.placeOnFloor(w.players[id], goddess.floor, goddess.x+1, goddess.y, 2) })
	cl.take()
	var charm int
	exChar(w, id, func(p *entity) { charm = p.char.Charm })
	win, _ = exTalk(w, cl, id, goddess)
	if win == nil || !strings.Contains(win.Text, "可以接受水的加护的人物") {
		t.Fatalf("带齐石头和水应是女神的交付窗口：%+v", win)
	}
	exFinish(w, cl, id, goddess, win)
	if exCount(w, id, 2767) != 0 || exCount(w, id, 2768) != 0 || exCount(w, id, 2770) != 1 {
		t.Fatalf("应交出石头和水、拿到水的戒指：石头 %d 水 %d 戒指 %d", exCount(w, id, 2767), exCount(w, id, 2768), exCount(w, id, 2770))
	}
	if exCount(w, id, 2766) != 1 {
		t.Error("水苍之贝不该被收走（留着开箱子）")
	}
	exChar(w, id, func(p *entity) {
		if !p.eventDone(46) || p.eventNow(46) {
			t.Fatalf("事件 46 应完成：done=%v now=%v", p.eventDone(46), p.eventNow(46))
		}
		if p.char.Charm != min(100, charm+1) {
			t.Errorf("魅力应 +1：%d → %d", charm, p.char.Charm)
		}
	})
}

// 旧存档：已经在贤者那里合成过碧青水晶的，照样交给女神完成。
func TestHekiseiGoddessOldCrystal(t *testing.T) {
	w, db, _ := setup(t)
	goddess := findNPC(t, w, "ExChangeMan", "jaruga/event/hekisei01")
	c, cl := besideNPC(t, w, db, "hekiB", goddess)
	id := int(c.ID)
	exChar(w, id, func(p *entity) {
		p.char.Level = 80
		p.setEventDone(4)
		p.setEventDone(40)
		p.setEventNow(46)
	})
	giveItem(w, id, 2769)
	win, _ := exTalk(w, cl, id, goddess)
	if win == nil || !strings.Contains(win.Text, "可以接受水的加护的人物") {
		t.Fatalf("有碧青水晶应是女神的交付窗口：%+v", win)
	}
	exFinish(w, cl, id, goddess, win)
	if exCount(w, id, 2769) != 0 || exCount(w, id, 2770) != 1 {
		t.Fatalf("应交出水晶、拿到水的戒指：水晶 %d 戒指 %d", exCount(w, id, 2769), exCount(w, id, 2770))
	}
	exChar(w, id, func(p *entity) {
		if !p.eventDone(46) {
			t.Fatal("事件 46 应完成")
		}
	})
}

// 伐木方案 A：巴尔给依赖书 → 哈恩看了依赖书按“是”就直接给哈恩的斧头（收走依赖书、事件 19 完成，不给空壶）→ 巴尔收斧头完成事件 18。
func TestLoggingHahnDirectAxe(t *testing.T) {
	w, db, _ := setup(t)
	bal := findNPC(t, w, "ExChangeMan", "jaruga/event/20501ev3")
	hahn := findNPC(t, w, "ExChangeMan", "jaruga/event/20501ev1")
	kobalt := findNPC(t, w, "ExChangeMan", "jaruga/event/20501ev2")
	c, cl := besideNPC(t, w, db, "logA", bal)
	id := int(c.ID)
	exChar(w, id, func(p *entity) { p.char.Level = 30 })
	at := func(n *entity) {
		w.Do(func() { w.placeOnFloor(w.players[id], n.floor, n.x+1, n.y, 2) })
		cl.take()
	}

	// 1. 巴尔：委托 → 是 → 依赖书 2466、事件 18 进行中
	win, _ := exTalk(w, cl, id, bal)
	if win == nil {
		t.Fatal("巴尔应派任务")
	}
	exFinish(w, cl, id, bal, win)
	if exCount(w, id, 2466) != 1 {
		t.Fatal("巴尔应给斧头制作依赖书")
	}

	// 2. 误找科巴尔特：只说明直接去找哈恩，不给东西
	at(kobalt)
	win, _ = exTalk(w, cl, id, kobalt)
	if win == nil || !strings.Contains(win.Text, "直接去锻冶场找他") {
		t.Fatalf("科巴尔特应说明直接去找哈恩：%+v", win)
	}
	exFinish(w, cl, id, kobalt, win)
	if exCount(w, id, 2463) != 0 || exCount(w, id, 2464) != 0 {
		t.Fatal("科巴尔特不该给壶")
	}

	// 3. 哈恩：看了依赖书 → 是 → 直接拿到斧头
	at(hahn)
	win, _ = exTalk(w, cl, id, hahn)
	if win == nil || !strings.Contains(win.Text, "巴尔的委托书") {
		t.Fatalf("哈恩应认出委托书：%+v", win)
	}
	exFinish(w, cl, id, hahn, win)
	if exCount(w, id, 2465) != 1 || exCount(w, id, 2466) != 0 || exCount(w, id, 2463) != 0 {
		t.Fatalf("哈恩应收走依赖书、直接给斧头（不给空壶）：斧头 %d 依赖书 %d 空壶 %d", exCount(w, id, 2465), exCount(w, id, 2466), exCount(w, id, 2463))
	}
	exChar(w, id, func(p *entity) {
		if !p.eventDone(19) || p.eventNow(19) || !p.eventNow(18) {
			t.Fatalf("事件 19 应完成、18 仍进行中：19 done=%v now=%v，18 now=%v", p.eventDone(19), p.eventNow(19), p.eventNow(18))
		}
	})

	// 4. 巴尔：收斧头 → 推荐书 2467、折断的斧头 2484，事件 18 完成
	at(bal)
	win, _ = exTalk(w, cl, id, bal)
	if win == nil {
		t.Fatal("巴尔应收斧头")
	}
	exFinish(w, cl, id, bal, win)
	if exCount(w, id, 2465) != 0 || exCount(w, id, 2467) != 1 || exCount(w, id, 2484) != 1 {
		t.Fatalf("巴尔应收斧头、给推荐书和折断的斧头：斧头 %d 推荐书 %d 折断 %d", exCount(w, id, 2465), exCount(w, id, 2467), exCount(w, id, 2484))
	}
	exChar(w, id, func(p *entity) {
		if !p.eventDone(18) {
			t.Fatal("事件 18 应完成")
		}
	})
}

// 旧存档：已经在哈恩那里接过（事件 19 进行中）、身上有空壶或满壶的，带依赖书找哈恩照样换斧头，壶一起收回。
func TestLoggingHahnOldPot(t *testing.T) {
	for _, pot := range []int{2463, 2464} {
		w, db, _ := setup(t)
		hahn := findNPC(t, w, "ExChangeMan", "jaruga/event/20501ev1")
		c, cl := besideNPC(t, w, db, "logB", hahn)
		id := int(c.ID)
		exChar(w, id, func(p *entity) {
			p.char.Level = 30
			p.setEventNow(18)
			p.setEventNow(19)
		})
		giveItem(w, id, 2466)
		giveItem(w, id, pot)
		win, _ := exTalk(w, cl, id, hahn)
		if win == nil {
			t.Fatalf("壶 %d：哈恩应有交付窗口", pot)
		}
		exFinish(w, cl, id, hahn, win)
		if exCount(w, id, 2465) != 1 || exCount(w, id, 2466) != 0 || exCount(w, id, pot) != 0 {
			t.Fatalf("壶 %d：应拿到斧头、交出依赖书和壶：斧头 %d 依赖书 %d 壶 %d", pot, exCount(w, id, 2465), exCount(w, id, 2466), exCount(w, id, pot))
		}
		exChar(w, id, func(p *entity) {
			if !p.eventDone(19) || p.eventNow(19) {
				t.Fatalf("壶 %d：事件 19 应完成", pot)
			}
		})
	}
}
