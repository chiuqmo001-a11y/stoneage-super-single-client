package world

import (
	"testing"

	"sa/server/internal/proto"
)

// exactNPC 找参数档正好是 argFile 的 NPC（findNPC 是子串比对，event04_1 会对上 event04_10 之类）。
func exactNPC(t *testing.T, w *World, fn, argFile string) *entity {
	t.Helper()
	var found *entity
	w.Do(func() {
		for _, es := range w.floors {
			for _, e := range es {
				if e.npc == nil || e.npc.Function != fn {
					continue
				}
				for _, a := range e.npc.Args {
					if a == "file:"+argFile {
						found = e
						return
					}
				}
			}
		}
	})
	if found == nil {
		t.Skipf("数据里没有 %s（%s）", fn, argFile)
	}
	return found
}

func questStates(w *World, id, qid int) (states []string) {
	w.Do(func() {
		for _, q := range w.questLog(w.players[id]) {
			if q.ID == qid {
				states = append(states, q.State)
			}
		}
	})
	return
}

// 没先接成人礼（审判官 REQUEST）就直接带 15 颗仪之玉交给审判官（ACCEPT 段 EVENT:ITEM=2417*15，EndSetFlg:4）：
// 原版 NPC_NowEventSetFlgCls 是切换（XOR），没接过的会被设成"进行中"，留下"已完成 + 进行中"两条日志。
// EndSetFlg 含自己的编号时一律清掉，只剩已完成。
func TestExEndFlagsAcceptWithoutRequest(t *testing.T) {
	w, db, g := setup(t)
	judge := exactNPC(t, w, "ExChangeMan", "jaruga/event/event04_1")
	if g.Items[2417] == nil || g.Items[2418] == nil {
		t.Skip("没有仪之玉 / 仪之兜")
	}
	c, cl := besideNPC(t, w, db, "adult", judge)
	id := int(c.ID)
	for range 15 {
		giveItem(w, id, 2417)
	}
	if n := exCount(w, id, 2417); n != 15 {
		t.Fatalf("应有 15 颗仪之玉：%d", n)
	}
	win, msgs := exTalk(w, cl, id, judge)
	if win == nil || win.Buttons&BtnYes == 0 {
		t.Fatalf("带着 15 颗玉应是 ACCEPT 的是/否窗口：%+v / %s", win, fmtMsgs(msgs))
	}
	win, _ = exReply(w, cl, id, judge, win, BtnYes)
	for win != nil && win.Buttons&BtnOK != 0 {
		win, _ = exReply(w, cl, id, judge, win, BtnOK)
	}
	if exCount(w, id, 2417) != 0 || exCount(w, id, 2418) != 1 {
		t.Fatalf("应交出 15 颗玉、拿到仪之兜：%d / %d", exCount(w, id, 2417), exCount(w, id, 2418))
	}
	var done, now bool
	exChar(w, id, func(e *entity) { done, now = e.eventDone(4), e.eventNow(4) })
	if !done || now {
		t.Fatalf("事件 4 应只有做完：做完=%v 进行中=%v", done, now)
	}
	if s := questStates(w, id, 4); len(s) != 1 || s[0] != "已完成" {
		t.Fatalf("任务日志的成人礼应只有一条「已完成」：%v", s)
	}
}

// EndSetFlg 不含自己的段照原版切换：四圣石小队长（EventNo 55、EndSetFlg 66）交换时 55 还没设，切换后变成进行中，
// 泰坦队长才接得下去（原版靠这个设进行中）。先接再交的一般路径（进行中 → 清掉）两种写法结果一样。
func TestExEndFlagsToggleWhenOtherEvent(t *testing.T) {
	w, _, _ := setup(t)
	p := &entity{}
	w.exEndFlags(p, "EndSetFlg:66", 55)
	if !p.eventDone(66) || !p.eventNow(55) {
		t.Fatalf("EndSetFlg 不含自己时应切换：66 做完=%v 55 进行中=%v", p.eventDone(66), p.eventNow(55))
	}
	q := &entity{}
	q.setEventNow(4)
	w.exEndFlags(q, "EndSetFlg:4", 4)
	if !q.eventDone(4) || q.eventNow(4) {
		t.Fatalf("先接再交：4 应做完、不再进行中：%v / %v", q.eventDone(4), q.eventNow(4))
	}
	r := &entity{}
	w.exEndFlags(r, "EndSetFlg:45,4", 4)
	if !r.eventDone(4) || r.eventNow(4) || !r.eventDone(45) {
		t.Fatalf("EndSetFlg 列表里含自己（不在第一个）也应清掉：%v / %v", r.eventDone(4), r.eventNow(4))
	}
}

// 指引会提到位置的 NPC（里拉拉）换位置：别的玩家马上收到新的任务日志；对话中的玩家只记 questDirty，由对话结尾一起送一次。
// 其他 NPC 换位置不重算任务日志。
func TestExMoveNpcRefreshOnlyGuideNpc(t *testing.T) {
	w, db, _ := setup(t)
	var lala, other *entity
	w.Do(func() {
		for _, fl := range g30LalaFloors {
			for _, o := range w.floors[fl] {
				if o.npc != nil && o.name == "里拉拉" && lala == nil {
					lala = o
				}
			}
		}
		for _, es := range w.floors {
			for _, o := range es {
				if o.npc != nil && o.npc.Function == "ExChangeMan" && o.name != "" && !guideNpcNames[o.name] && other == nil {
					other = o
				}
			}
		}
	})
	if lala == nil || other == nil {
		t.Skip("数据里没有里拉拉")
	}
	c, cl := besideNPC(t, w, db, "zoo82", lala)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		p.char.Level = 100
		p.setEventDone(81)
		p.setEventNow(82)
		w.sendQuests(p)
	})
	cl.take()
	quests := func() (n int) {
		for _, m := range cl.take() {
			if _, ok := m.(*proto.QuestLog); ok {
				n++
			}
		}
		return
	}
	w.Do(func() { w.exMoveNpc(nil, other, other.floor, other.x, other.y) })
	if n := quests(); n != 0 {
		t.Fatalf("别的 NPC 换位置不该送任务日志：%d", n)
	}
	w.Do(func() { w.exMoveNpc(nil, lala, 7000, 134, 90) })
	if n := quests(); n != 1 {
		t.Fatalf("里拉拉换位置，指引变了应送 1 次任务日志：%d", n)
	}
	var dirty bool
	w.Do(func() {
		p := w.players[id]
		w.exMoveNpc(p, lala, 7000, 184, 107)
		dirty = p.questDirty
	})
	if n := quests(); n != 0 || !dirty {
		t.Fatalf("对话中的玩家不该马上送（等对话结尾一起送）：送了 %d 次、dirty=%v", n, dirty)
	}
}
