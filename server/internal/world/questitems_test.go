package world

import (
	"fmt"
	"strings"
	"testing"
)

// 任务道具：NPC 要的、给的才算；道具店买得到的（肉、回复药）不算，ASSA 照样可以吃、丢。
func TestQuestItemFlag(t *testing.T) {
	_, _, g := setup(t)
	for id, want := range map[int]bool{
		2446:  true,  // 逃走呼拔拔的骨（塔姆塔姆要 10 根）
		2706:  true,  // 不死鸟的羽毛（深红洞窟）
		2414:  true,  // 不可思议的贝壳（弥生与日美子）
		1238:  false, // 大块肉：店里有卖
		1501:  false, // 耐久力回复药：店里有卖
		2569:  true,  // 曼模竿：仙人钓竿的材料
		2570:  false, // 特沙金竿：别种钓竿的材料，用户决定不算任务道具（会塞满背包）
		2571:  false, // 卡库尔竿：同上
		20201: true,  // 火山瑞德宝的肉：火神祭要交齐四种，不能被 ASSA 战后吃掉
		20202: true,  // 火山拉斯基的肉
		20203: true,  // 火山耶普鲁的肉
		20204: true,  // 火山贝洛波波的肉
		19285: false, // 一般的「瑞德宝的肉」照样不算
	} {
		if g.Items[id] == nil {
			t.Fatalf("道具 %d 不存在", id)
		}
		if got := isQuestItem(id); got != want {
			t.Errorf("道具 %d（%s）任务道具 = %v，应为 %v", id, g.Items[id].Name, got, want)
		}
		x := invItem(9, &Item{ID: id}, g.Items[id])
		if (x.Flags&itemFlagQuest != 0) != want {
			t.Errorf("道具 %d 的 flags = %d，任务道具位不对", id, x.Flags)
		}
	}
}

func TestQuestItemCount(t *testing.T) {
	_, _, g := setup(t)
	m := buildQuestItems(g)
	if len(m) < 100 || len(m) > 3000 {
		t.Errorf("任务道具 %d 种，数量不合理", len(m))
	}
	t.Logf("任务道具 %d 种（全部道具 %d 种）", len(m), len(g.Items))
}

// NPC_NowEventSetFlgCls 是切换：进行中的清掉，没设的设成进行中（四圣石小队长靠这个把 55/56/57 设成进行中）。
func TestToggleEventNow(t *testing.T) {
	p := &entity{}
	p.setEventNow(64)
	p.toggleEventNow(64)
	if p.eventNow(64) {
		t.Fatal("进行中的事件切换后应清掉")
	}
	p.toggleEventNow(55)
	if !p.eventNow(55) {
		t.Fatal("没设的事件切换后应变成进行中")
	}
}

// 用户 2026-11-26 决定：四圣石与伐木脱钩——米兰达收迪欧不要采伐许可证；曼模竿不用带杉的手环就会出现。
func TestSiShengShiNoLogging(t *testing.T) {
	_, _, g := setup(t)
	if grp := g.Battle.Groups[539]; grp == nil || grp.AppearItem != -1 {
		t.Errorf("曼模竿(group 539) 应该不用道具就出现：%+v", grp)
	}
	for _, id := range []int{540, 541} { // 特沙金竿、卡库尔竿照旧只给带杉的手环的人
		if grp := g.Battle.Groups[id]; grp == nil || grp.AppearItem != 2481 {
			t.Errorf("group %d 的出现道具应该还是 2481：%+v", id, grp)
		}
	}
	found := false
	for _, list := range g.NPCs {
		for _, n := range list {
			if strings.Contains(n.Arg, "DelPet:PET>0-719*1") {
				found = true
				if strings.Contains(n.Arg, "ITEM=2478") || strings.Contains(n.Arg, "ITEM!=2478") || strings.Contains(n.Arg, "DelItem:2478") {
					t.Errorf("四圣石的 NPC 不该再要采伐许可证(2478)：%s", n.Name)
				}
			}
		}
	}
	if !found {
		t.Error("找不到米兰达部队收迪欧的 NPC")
	}
}

func TestFourStonesAcceptsUntrainedPetsWithoutMaterials(t *testing.T) {
	w, db, g := setup(t)
	for _, tc := range []struct {
		pet, task int
		rewards   []int
	}{
		{720, 55, []int{18554, 18555, 18556}},
		{719, 56, []int{18557}},
		{721, 57, []int{18559}},
	} {
		t.Run(fmt.Sprint(tc.pet), func(t *testing.T) {
			npc := findNPC(t, w, "ExChangeMan", fmt.Sprintf("DelPet:PET>0-%d*1", tc.pet))
			for _, level := range []int{1, 12} {
				char, cl := besideNPC(t, w, db, fmt.Sprintf("stone%d_%d", tc.pet, level), npc)
				id := int(char.ID)
				exChar(w, id, func(p *entity) {
					p.setEventNow(64)
					p.setEventNow(tc.task)
				})
				slot := givePet(t, w, id, enemyOfTemp(t, g, tc.pet), level)
				if tc.pet == 720 && level == 12 {
					giveItem(w, id, 2474)
				}
				win, _ := exTalk(w, cl, id, npc)
				if win == nil || win.Buttons&BtnYes == 0 {
					t.Fatalf("%d 级任务宠应打开交付确认窗口：%+v", level, win)
				}
				exFinish(w, cl, id, npc, win)
				exChar(w, id, func(p *entity) {
					if !p.eventDone(tc.task) {
						t.Fatal("应完成交付事件")
					}
					if tc.pet == 720 && level == 12 && !w.hasItem(p, 2474) {
						t.Error("交鲁乌不应消耗背包已有的鉴定书")
					}
					for _, reward := range tc.rewards {
						if !w.hasItem(p, reward) {
							t.Errorf("缺少奖励 %d", reward)
						}
					}
					pet := p.pets.Pets[slot]
					if tc.pet == 721 {
						if pet == nil || pet.EnemyID != 333 {
							t.Errorf("应把任务加美换成小斯天多斯，实际为 %+v", pet)
						}
					} else if pet != nil {
						t.Error("任务宠应已交出")
					}
				})
			}
		})
	}
}
