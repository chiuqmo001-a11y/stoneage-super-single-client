package world

import (
	"slices"
	"testing"

	"sa/server/internal/data"
)

// 「道具名 [件数]」的聊天参数拆法（/itemfetch 与 /eo stopitem 共用）。
func TestSplitNameCount(t *testing.T) {
	cases := []struct {
		in   []string
		name []string
		n    int
	}{
		{[]string{"地灵石"}, []string{"地灵石"}, 0},
		{[]string{"地灵石", "14"}, []string{"地灵石"}, 14},
		{[]string{"风的锁", "[风]"}, []string{"风的锁", "[风]"}, 0},
		{[]string{"风的锁", "[风]", "2"}, []string{"风的锁", "[风]"}, 2},
		{[]string{"地灵石", "0"}, []string{"地灵石", "0"}, 0}, // 0 不算件数
		{[]string{"14"}, []string{"14"}, 0},             // 只有一段时那一段是名字
		{nil, nil, 0},
	}
	for _, c := range cases {
		name, n := splitNameCount(c.in)
		if !slices.Equal(name, c.name) || n != c.n {
			t.Errorf("splitNameCount(%q) = %q, %d；应为 %q, %d", c.in, name, n, c.name, c.n)
		}
	}
}

// /eo stopitem 的道具名里有空格（「风的锁 [风]」）：聊天栏拆成几段，要接回来，数量照最后一段；比对不看空格。
func TestStayStopItemSpacedName(t *testing.T) {
	w, _, a, _, _, _, _ := groundPair(t)
	w.Do(func() {
		p := w.players[a]
		if !w.handleStayCmd(p, "/eo stopitem 风的锁 [风] 2") {
			t.Fatal("/eo stopitem 应当被当成指令")
		}
		if p.stayStopItem != "风的锁 [风]" || p.stayStopCount != 2 {
			t.Fatalf("没记对：%q %d", p.stayStopItem, p.stayStopCount)
		}
		p.stay = true
		free := []int{}
		for i := data.EquipSlots; i < data.ItemSlots && len(free) < 2; i++ {
			if p.inv[i] == nil {
				free = append(free, i)
			}
		}
		p.inv[free[0]] = &Item{ID: 13088, Name: "风的锁 [风]", Pile: 1}
		w.stayStopCheck(p)
		if !p.stay {
			t.Error("1 个不够 2 个，不该停")
		}
		p.inv[free[1]] = &Item{ID: 13088, Name: "风的锁[风]", Pile: 1}
		w.stayStopCheck(p)
		if p.stay || p.stayStopCount != 0 {
			t.Error("够 2 个应当停（名字里的空格不影响比对）")
		}
		// 只写名字不写件数 = 取消
		w.handleStayCmd(p, "/eo stopitem 地灵石 3")
		w.handleStayCmd(p, "/eo stopitem 地灵石")
		if p.stayStopItem != "" || p.stayStopCount != 0 {
			t.Errorf("没写件数应当取消：%q %d", p.stayStopItem, p.stayStopCount)
		}
	})
}

// 显示用转数照名字固定：FNV-1a 32 位，0~5 转（存成 1~6）。换实现不能让已经看惯的族人换颜色。
func TestDispTransOfStable(t *testing.T) {
	ref := func(name string) int {
		h := uint32(2166136261)
		for i := 0; i < len(name); i++ {
			h = (h ^ uint32(name[i])) * 16777619
		}
		return int(h%6) + 1
	}
	for _, name := range []string{"", "a", "阿斯蒂芬", "小石头", "Tarzan", "族人甲", "风之谷", "模拟族人 17"} {
		if got, want := dispTransOf(name), ref(name); got != want || got < 1 || got > 6 {
			t.Errorf("dispTransOf(%q) = %d；应为 %d", name, got, want)
		}
	}
}
