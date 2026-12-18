package world

import (
	"strings"
	"testing"
)

// 用户 2026-11-27 决定：萨姆吉尔首饰取消料理需求。水坝南方洞窟的少年萨姆吉尔（poru/samugiru）
// 照原版先收耐久力回复药(1501)、气力回复药(1512) 换第一、二块勾玉；第三~五块原本要烤猪排、味道爽口的肉汤、
// 威力上升蘑菇，现在不带任何料理、直接跟他说话就给。孙女照原版用五块勾玉换萨姆吉尔的首饰。
func TestSamugiruGemsWithoutFood(t *testing.T) {
	w, db, g := setup(t)
	var npc, girl *entity
	w.Do(func() {
		for _, es := range w.floors {
			for _, e := range es {
				if e.npc == nil || e.npc.Function != "ExChangeMan" {
					continue
				}
				args := strings.Join(e.npc.Args, "|")
				if strings.HasSuffix(args, "file:poru/samugiru") && e.floor == 5501 {
					npc = e
				}
				if strings.HasSuffix(args, "file:poru/girl") {
					girl = e
				}
			}
		}
	})
	if npc == nil || girl == nil {
		t.Skip("数据里没有水坝的萨姆吉尔或老爷爷的孙女")
	}
	const (
		potionHP, potionMP = 1501, 1512
		jewel, blessing    = 18537, 18543
	)
	gems := []int{18538, 18539, 18540, 18541, 18542}
	foods := []int{12667, 12507, 12849} // 烤猪排、味道爽口的肉汤、威力上升蘑菇
	for _, id := range append(append([]int{potionHP, potionMP, jewel, blessing}, gems...), foods...) {
		if g.Items[id] == nil {
			t.Fatalf("道具 %d 不存在", id)
		}
	}
	if strings.Contains(npc.npc.Arg, "DelItem:12") {
		t.Fatalf("萨姆吉尔不应再收料理：%s", npc.npc.Arg)
	}

	char, cl := besideNPC(t, w, db, "samugem", npc)
	id := int(char.ID)
	exChar(w, id, func(p *entity) { p.setEventNow(63) })

	// 没带回复药：原版条件保留，只说明要回复药，不给勾玉
	win, _ := exTalk(w, cl, id, npc)
	exFinish(w, cl, id, npc, win)
	if exCount(w, id, gems[0]) != 0 {
		t.Fatal("没带耐久力回复药不应拿到第一块勾玉")
	}

	trade := func(step int, give int) {
		t.Helper()
		if give > 0 {
			giveItem(w, id, give)
		}
		win, _ := exTalk(w, cl, id, npc)
		if win == nil || win.Buttons&BtnYes == 0 {
			t.Fatalf("第 %d 块勾玉应打开确认窗口：%+v", step+1, win)
		}
		if step >= 2 && (strings.Contains(win.Text, "可不可以给我") || strings.Contains(win.Text, "料理")) {
			t.Errorf("第 %d 块勾玉的对白不应再要东西：%q", step+1, win.Text)
		}
		exFinish(w, cl, id, npc, win)
		if exCount(w, id, gems[step]) != 1 {
			t.Fatalf("应拿到第 %d 块勾玉（%d）", step+1, gems[step])
		}
		if give > 0 && exCount(w, id, give) != 0 {
			t.Errorf("第 %d 块勾玉应收走回复药 %d", step+1, give)
		}
	}
	trade(0, potionHP)
	trade(1, potionMP)
	for step := 2; step < 5; step++ {
		trade(step, 0) // 身上没有任何料理
	}
	for _, f := range foods {
		if exCount(w, id, f) != 0 {
			t.Fatalf("测试角色不应带料理 %d", f)
		}
	}

	// 打完龙王（任务完成）后，孙女照原版收五块勾玉换萨姆吉尔的首饰和 5 个英雄的祝福
	exChar(w, id, func(p *entity) {
		setFlag(&p.char.NowEvents, 63, false)
		p.setEventDone(63)
		w.placeOnFloor(p, girl.floor, girl.x+1, girl.y, 2)
	})
	cl.take()
	win, _ = exTalk(w, cl, id, girl)
	if win == nil {
		t.Fatal("孙女应打开换首饰的窗口")
	}
	exFinish(w, cl, id, girl, win)
	if exCount(w, id, jewel) != 1 || exCount(w, id, blessing) != 5 {
		t.Fatalf("应换到萨姆吉尔的首饰和 5 个英雄的祝福：首饰 %d、祝福 %d", exCount(w, id, jewel), exCount(w, id, blessing))
	}
	for _, gm := range gems {
		if exCount(w, id, gm) != 0 {
			t.Errorf("勾玉 %d 应交给孙女", gm)
		}
	}
}
