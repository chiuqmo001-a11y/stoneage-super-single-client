package world

import "testing"

// ASSA 道具栏的「不能丢」（itemFlagNoDrop）：任务道具里扣掉「丢了能自己再弄到」的（野外打得到、料理成品）。
// 天空的三连贝被 NPC（战士装备兑换）当交换材料，所以是任务道具（flags 64，自动清包跳过），但它是英雄岛后传加克拉的掉落，能丢。
func TestNoDropFlag(t *testing.T) {
	_, _, g := setup(t)
	for id, c := range map[int]struct{ quest, noDrop bool }{
		11869: {true, false},  // 天空的三连贝：野外加克拉掉落，被 NPC 当材料 → 任务道具但能丢
		11809: {true, false},  // 发红光的石：同一个兑换 NPC 的材料，野外掉落
		2752:  {true, false},  // 猜谜的参加票：野外掉落
		12644: {true, false},  // 水果三明治：料理成品，丢了再做
		2446:  {true, true},   // 逃走呼拔拔的骨：只在任务战斗里掉，丢了可能卡任务
		2775:  {true, true},   // 精灵王之弓：NPC 给的任务物
		20201: {true, true},   // 火山瑞德宝的肉：要带圣火火把才打得到，丢了不一定再打得到
		1238:  {false, false}, // 大块肉：店里有卖，不是任务道具
		1501:  {false, false}, // 耐久力回复药
		29923: {true, true},   // 经验之壶：一律不能丢
	} {
		if g.Items[id] == nil {
			t.Fatalf("道具 %d 不存在", id)
		}
		x := invItem(9, &Item{ID: id}, g.Items[id])
		if got := x.Flags&itemFlagQuest != 0; got != c.quest {
			t.Errorf("道具 %d（%s）任务标记 = %v，应为 %v", id, g.Items[id].Name, got, c.quest)
		}
		if got := x.Flags&itemFlagNoDrop != 0; got != c.noDrop {
			t.Errorf("道具 %d（%s）不能丢标记 = %v，应为 %v", id, g.Items[id].Name, got, c.noDrop)
		}
	}
}

// 「能再弄到」不能把真正的任务道具放进来：只能由 NPC 给的任务物仍然不能丢，数量对得上。
func TestNoDropCounts(t *testing.T) {
	_, _, g := setup(t)
	q := buildQuestItems(g)
	re := buildReobtainItems(g)
	can := 0
	for id := range q {
		if re[id] {
			can++
		}
	}
	if can < 50 || can > len(q)/2 {
		t.Errorf("任务道具 %d 种里变成能丢的 %d 种，数量不合理", len(q), can)
	}
	noDrop := 0
	for id := range q {
		if isNoDropItem(id) {
			noDrop++
		}
	}
	if noDrop < len(q)/2 {
		t.Errorf("不能丢的只剩 %d / %d 种", noDrop, len(q))
	}
	t.Logf("任务道具 %d 种：能丢 %d、不能丢 %d", len(q), can, noDrop)
}
