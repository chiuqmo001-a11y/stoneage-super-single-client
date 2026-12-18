package world

import (
	"testing"
)

// 四圣石（jobdaily 30）做完后，事件 66 / 67 / 68 的「进行中」旗标还留着。
//
// 这是原版资料本来的行为，不是 bug，不要「修」它（核实报告：reports/核实_服务端两项_2026-11-27.md 问题一）：
//   - 三位队长（poru/team01、02、03）接委托时 NPC_NowEventSetFlgCls 把 66 / 67 / 68 设成进行中；
//   - 三位小队长（poru/mary04、06、05）交任务的 ACCEPT 段是 EventNo:55 / 56 / 57，EndSetFlg:66 / 67 / 68，
//     只把 66 / 67 / 68 设成「已完成」，不碰它们的「进行中」；
//   - 之后没有任何一段（EndSetFlg 或 CleanFlg）清过 66–68 的进行中。
//
// 原版 jobdaily 第 30 条「四圣石任务 进行中」每一组条件都带 &ENDEV!=64，就是用来把它们藏起来的。
// 对任务日志、NPC 分支、传送、任务总览、转生都没有影响（转生时 transFlags 会清掉 0–255 号的已完成与进行中）。
// 选项 B / C / D（交 64 时顺手清、改资料、EndSetFlg 通用清进行中）都已评估后否决：改动面大、偏离原版。
// 这条测试把现状锁住：以后谁改了 exEndFlags 又让它变了，要先确认是不是故意的。
func TestFourStonesLeaveOriginalNowFlags(t *testing.T) {
	w, db, _ := setup(t)
	mary := exactNPC(t, w, "ExChangeMan", "poru/mary")
	titan := exactNPC(t, w, "ExChangeMan", "poru/titan")
	mary02 := exactNPC(t, w, "ExChangeMan", "poru/mary02")
	mary01 := exactNPC(t, w, "ExChangeMan", "poru/mary01")
	team := []*entity{
		exactNPC(t, w, "ExChangeMan", "poru/team01"),
		exactNPC(t, w, "ExChangeMan", "poru/team02"),
		exactNPC(t, w, "ExChangeMan", "poru/team03"),
	}
	sub := []*entity{ // 与 team 一一对应：66 / 67 / 68
		exactNPC(t, w, "ExChangeMan", "poru/mary04"),
		exactNPC(t, w, "ExChangeMan", "poru/mary06"),
		exactNPC(t, w, "ExChangeMan", "poru/mary05"),
	}

	c, cl := besideNPC(t, w, db, "fourst", mary)
	id := int(c.ID)
	exChar(w, id, func(e *entity) { e.char.Level = 100; e.setEventDone(63) })

	// 和 n 说话，一路按 是 / 下一页 / OK 到没有窗口为止
	drive := func(n *entity) {
		t.Helper()
		w.Do(func() { w.placeOnFloor(w.players[id], n.floor, n.x+1, n.y, 6) })
		cl.take()
		win, _ := exTalk(w, cl, id, n)
		for steps := 0; win != nil && steps < 20; steps++ {
			b := BtnOK
			switch {
			case win.Buttons&BtnYes != 0:
				b = BtnYes
			case win.Buttons&BtnNext != 0:
				b = BtnNext
			}
			win, _ = exReply(w, cl, id, n, win, b)
		}
	}

	drive(mary)   // 玛丽娜丝 REQUEST 64
	drive(titan)  // 泰坦 REQUEST 65
	drive(mary02) // 萨姆吉尔 第一次
	drive(mary02) // 第二次
	drive(titan)  // 泰坦 ACCEPT 65
	for i := range team {
		drive(team[i]) // 队长 REQUEST（设 66 / 67 / 68 进行中）
		drive(sub[i])  // 小队长 ACCEPT（EndSetFlg 把 66 / 67 / 68 设成已完成）
		drive(team[i]) // 队长 ACCEPT
	}
	giveItem(w, id, 18558)
	drive(mary01) // 交 64

	var done, now map[int]bool
	exChar(w, id, func(e *entity) {
		done, now = map[int]bool{}, map[int]bool{}
		for _, ev := range []int{55, 56, 57, 64, 65, 66, 67, 68} {
			done[ev], now[ev] = e.eventDone(ev), e.eventNow(ev)
		}
	})
	for _, ev := range []int{55, 56, 57, 64, 65, 66, 67, 68} {
		if !done[ev] {
			t.Errorf("事件 %d 应已完成", ev)
		}
	}
	// 原版行为：66 / 67 / 68 的「进行中」还在；55、56、57、64、65 只剩已完成
	for _, ev := range []int{66, 67, 68} {
		if !now[ev] {
			t.Errorf("事件 %d 的「进行中」应留着（原版行为，不是 bug，见本测试注释）", ev)
		}
	}
	for _, ev := range []int{55, 56, 57, 64, 65} {
		if now[ev] {
			t.Errorf("事件 %d 不该留着「进行中」", ev)
		}
	}

	// 任务日志：只有四圣石一条「已完成」，jobdaily 的 &ENDEV!=64 把 66–68 的进行中藏起来
	if s := questStates(w, id, 30); len(s) != 1 || s[0] != "已完成" {
		t.Errorf("任务日志的四圣石应只有一条「已完成」：%v", s)
	}
	for _, ev := range []int{66, 67, 68} {
		for _, st := range questStates(w, id, ev) {
			t.Errorf("任务日志不该出现编号 %d 的条目：%s", ev, st)
		}
	}

	// 任务总览：四圣石显示已做；可接委托里也不会再出现 64–68
	w.Do(func() {
		p := w.players[id]
		avail := w.availableQuests(p)
		for _, q := range w.questCatalog(p, w.questLog(p), avail) {
			if q.ID == 30 && q.State != "[已做]" {
				t.Errorf("任务总览的四圣石应是 [已做]：%+v", q)
			}
		}
		for _, q := range avail {
			if q.ID >= 64 && q.ID <= 68 {
				t.Errorf("可接委托不该再列出事件 %d：%+v", q.ID, q)
			}
		}
	})
}
