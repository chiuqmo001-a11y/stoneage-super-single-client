package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 五色 2D 人龙觉醒（三只祭品）走原版道具店样式的整条流程：点一行 → 主祭「你的宠物」清单（出战的灰掉）→ 副祭清单（已选的主祭灰掉写「已选」）→
// 玛蕾菲雅只有一只自动用上 → 确认窗写三只交出的宠物、点券 1,000、手续费 100,000、合计、得到 → 「是」：扣的与清单写的一致。
func TestPointShop2DAwakenFlow(t *testing.T) {
	w, id, cl := psHallSetup(t, "pts_2d")
	ex := psFindNPC(w, "PSExchange")
	var rows []psShopRow
	var battlePet, subPet *Pet
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.placeOnFloor(p, psHallFloor, ex.x, ex.y+1, 0)
		dragon := func(trans int, alloc [4]int) *Pet {
			pt := w.createAuthenticPet(54, p.char.ID, false)
			pt.Alloc, pt.Trans = alloc, trans
			for pt.Level < 125 {
				pt.Level++
				w.petLevelUp(pt)
			}
			return pt
		}
		mm := &Pet{TempNo: transPetRebel, Name: "玛蕾菲雅", Level: 1, GetLevel: 1, Rank: 1, Alloc: [4]int{26, 26, 26, 26},
			Vital: 520, Str: 520, Tgh: 520, Dex: 520, Born: &[4]int{520, 520, 520, 520}}
		for mm.Level < 79 {
			w.petLevelUp(mm)
			mm.Level++
		}
		hi1, hi2, sub := dragon(1, [4]int{32, 44, 26, 22}), dragon(1, [4]int{32, 44, 26, 22}), dragon(0, [4]int{29, 39, 23, 19})
		battlePet, subPet = dragon(1, [4]int{32, 44, 26, 22}), sub
		p.pets.Pets = [PetSlots]*Pet{battlePet, hi1, hi2, sub, mm}
		p.pets.Battle = 0
		if w.petGrowthSum(hi1) < tableA2DMainGrow || w.petGrowthSum(sub) < tableA2DSubGrow || w.petGrowthSum(mm) < tableA2DMMGrow {
			t.Skipf("测试宠成长不够：%.2f %.2f %.2f", w.petGrowthSum(hi1), w.petGrowthSum(sub), w.petGrowthSum(mm))
		}
		w.petsChanged(p)
		cl.take()
		w.openTableAExchangeMain(p, ex)
		rows = p.window.shop
	})
	sw := lastShopOf(cl)
	at := secStart(sw, 4) // 人龙觉醒那一页的第一行：2D利则诺顿
	row := sw.Items[at-1]
	if row.Name != "2D利则诺顿" || len(row.Costs) != 2 || row.Costs[0] != (proto.ShopCost{Unit: "点券", Amount: tableA2DCostV}) || row.Costs[1] != (proto.ShopCost{Unit: "石币", Amount: psFeeGold(tableA2DCostV, 0)}) || rows[at-1].act != psActDeal {
		t.Fatalf("2D 觉醒一行应是 点券 1,000 + 石币 手续费：%+v", row)
	}
	var v0, g0 int
	w.Do(func() { v0, g0 = w.getVouchers(w.players[id]), w.players[id].char.Gold })
	w.NpcWindowReply(id, ex.id, sw.Seq, 0, fmt.Sprintf("%d|1", at))
	main := lastShopOf(cl)
	if main == nil || main.Seq != psSeqDealPick || len(main.Items) != 5 {
		t.Fatalf("主祭应出「你的宠物」清单（5 只都列出）：%+v", main)
	}
	if main.Items[0].State != "出战中" || !main.Items[0].Sealed || main.Items[1].Sealed || main.Items[2].Sealed {
		t.Errorf("出战的 #1 灰掉写「出战中」，#2 #3 能选：%+v", main.Items[:3])
	}
	w.NpcWindowReply(id, ex.id, main.Seq, 0, "3|1") // 主祭 #3
	sub := lastShopOf(cl)
	if sub == nil || sub.Seq != psSeqDealPick || !sub.Items[2].Sealed || sub.Items[2].State != "已选" || sub.Items[1].Sealed {
		t.Fatalf("副祭清单：已选的 #3 灰掉写「已选」，#2 能选：%+v", sub)
	}
	w.NpcWindowReply(id, ex.id, sub.Seq, 0, "2|1") // 副祭 #2
	ask := lastShopOf(cl)
	if ask == nil || ask.Mode != "ask" {
		t.Fatalf("三只祭品挑好应出确认窗：%+v", ask)
	}
	for _, want := range []string{"确定要觉醒「2D利则诺顿」吗？", "交出：#3", "交出：#2", "交出：#5", "花费：点券 1,000", "另收手续费：石币 100,000", "合计：点券 1,000 ＋ 石币 100,000", "得到：【2D利则诺顿】", "此操作无法撤回。"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("确认窗少了「%s」：\n%s", want, ask.Main)
		}
	}
	w.NpcWindowReply(id, ex.id, ask.Seq, 0, "1")
	w.Do(func() {
		p := w.players[id]
		if v0-w.getVouchers(p) != tableA2DCostV || g0-p.char.Gold != psFeeGold(tableA2DCostV, 0) {
			t.Errorf("清单写 1,000 点券 + 100,000 石币，实际扣 点券 %d 石币 %d", v0-w.getVouchers(p), g0-p.char.Gold)
		}
		n := 0
		for _, pt := range p.pets.Pets {
			if pt != nil {
				n++
			}
		}
		// 交出 #2 #3 #5 三只、新得到 2D 人龙放进第一个空格（#2）：出战的 #1 与没挑的 #4 原封不动
		if n != 3 || p.pets.Pets[0] != battlePet || p.pets.Pets[3] != subPet || p.pets.Pets[1] == nil || p.pets.Pets[1].Name != "2D利则诺顿" {
			t.Errorf("只交出挑的 #2 #3 与玛蕾菲雅 #5，出战的 #1 与没挑的 #4 留着，2D 利则诺顿进了空格：%v", p.pets.Pets)
		}
	})
}
