package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/proto"
)

// 钻石的原石（道具 20236）的两个来源（用户 2026-11-28 定）：
//   A. 漆黑洞窟 19、20 层（地图 32019 / 32020）的遇敌表里有队伍 1053（敌人 1942，掉落 20236），原版掉率不动；
//   B. 初级军需官每颗 200 声望加 100 万石币，晋级 3.0-4.0 纪元后才出现。

func TestDiamondOreEncounter(t *testing.T) {
	_, _, g := setup(t)
	for _, c := range []struct{ floor, weight int }{{32019, 10}, {32020, 5}} {
		found := false
		for _, a := range g.Battle.Areas {
			if a.Floor != c.floor {
				continue
			}
			for i, gid := range a.Groups {
				if gid == 1053 {
					found = true
					if a.GroupProbs[i] != c.weight {
						t.Errorf("地图 %d 队伍 1053 的权重应是 %d，实际 %d", c.floor, c.weight, a.GroupProbs[i])
					}
				}
			}
		}
		if !found {
			t.Errorf("地图 %d 的遇敌表里应有队伍 1053", c.floor)
		}
	}
	// 队伍 1053 只有一只敌人 1942（模板 967，Lv100），会掉钻石的原石
	grp := g.Battle.Groups[1053]
	if grp == nil || len(grp.Enemies) != 1 || grp.Enemies[0] != 1942 {
		t.Fatalf("队伍 1053 应只有敌人 1942：%+v", grp)
	}
	en := g.Battle.Enemies[1942]
	if en == nil || en.TempNo != 967 || en.LvMin != 100 || en.LvMax != 100 {
		t.Fatalf("敌人 1942 应是模板 967、Lv100：%+v", en)
	}
	drops := false
	for _, it := range en.Items {
		drops = drops || it == 20236
	}
	if !drops {
		t.Errorf("敌人 1942 应掉钻石的原石 20236：%v", en.Items)
	}
}

// 敌人 1942（模板 967）是兑换限定，抓不了：资料里它不可捕捉，canCapture 也不放行。
func TestDiamondOreEnemyNotCapturable(t *testing.T) {
	w, _, g := setup(t)
	en := g.Battle.Enemies[1942]
	if en == nil {
		t.Fatal("没有敌人 1942")
	}
	if en.PetFlag != 0 {
		t.Errorf("敌人 1942 的资料不该是可捕捉：PetFlag=%d", en.PetFlag)
	}
	f := enemyFighter(w, en, 100, battle.EnemySlot(0))
	if f.Seed != nil && f.Seed.Capture {
		t.Error("敌人 1942 的战斗单位不该带可捕捉标记（捕捉要 Seed.Capture）")
	}
}

// 初级军需官的钻石矿：4.0 以前那一页照样摆出来（灰掉写「版本未到」、买不了），之后每颗扣 200 声望加 100 万石币；一次只买一个；哪样不够都买不了。
func TestDiamondOreShop(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "diamond_shop")
	basic := psFindNPC(w, "PSBasicShop")
	def := w.game.Items[psDiamondOreItem]
	if def == nil {
		t.Fatal("没有道具 20236")
	}
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, basic.x, basic.y+1, 0)
		w.setEra(p, Era25)
		cl.take()
		w.psTalk(p, basic)
	})
	sw := psLastShop(cl)
	if sw == nil || !sw.Plain || len(sw.Sections) != 6 || sw.Sections[3].Count != 1 {
		t.Fatalf("初级军需官进门直接是分页的道具店清单，钻石矿是第 4 页一行：%+v", sw)
	}
	last := secStart(sw, 3) - 1 // 钻石矿在第 4 页（后面还有第 5 页经验之壶、第 6 页抓宠棍棒）
	if it := sw.Items[last]; !psVerLocked(it) || it.Name != def.Name || len(it.Costs) != 2 {
		t.Fatalf("2.5 时钻石的原石照样列出、灰掉写「版本未到」、价钱照列：%+v", it)
	}
	if sw.Items[0].Sealed {
		t.Errorf("前面几页不受影响：%+v", sw.Items[0])
	}
	// 2.5 硬要买（伪造回传）也不卖
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, fmt.Sprintf("%d|1", last+1))
	w.Do(func() {
		if psInvCount(w.players[id], psDiamondOreItem) != 0 {
			t.Fatal("2.5 时不该买得到")
		}
	})
	w.Do(func() { w.handleDiamondOreBuy(w.players[id], 1) })
	w.Do(func() {
		if psInvCount(w.players[id], psDiamondOreItem) != 0 {
			t.Fatal("2.5 时不该买得到")
		}
	})
	// 晋级 3.0-4.0：钻石矿那一行解锁
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		p.char.Fame = 1300 * 100
		p.char.Gold = 6000000
		cl.take()
		w.psTalk(p, basic)
	})
	sw = psLastShop(cl)
	// 钻石的原石清单是原版道具店样式：一行，名称、两种货币（200 声望 + 100 万石币），不放图，没有「买五个」
	last = secStart(sw, 3) - 1
	if sw == nil || !sw.Plain || sw.Seq != psSeqBasicMain || sw.Sections[3].Count != 1 || sw.Items[last].Sealed || sw.Items[last].Image != 0 || sw.Items[last].Name != def.Name ||
		len(sw.Items[last].Costs) != 2 || sw.Items[last].Costs[0] != (proto.ShopCost{Unit: "声望", Amount: 200}) || sw.Items[last].Costs[1] != (proto.ShopCost{Unit: "石币", Amount: 1000000}) ||
		len(sw.Purse) != 2 || sw.Purse[0].Unit != "声望" || sw.Purse[0].Amount != 1300 || sw.Purse[1].Unit != "石币" || sw.Purse[1].Amount != 6000000 {
		t.Fatalf("3.0-4.0 时钻石的原石应解锁，价钱写 200 声望 + 100 万石币，顶上列声望与石币余额：%+v", sw)
	}
	dia := fmt.Sprintf("%d|1", last+1)

	// 买 1 个：直接成交（个数窗与确认由客户端问完才回传），各扣对、拿到 1 个
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, dia)
	w.Do(func() {
		p := w.players[id]
		if p.char.Fame/100 != 1100 || p.char.Gold != 5000000 || psInvCount(p, psDiamondOreItem) != 1 {
			t.Fatalf("买 1 个应扣 200 声望与 100 万石币：声望 %d 石币 %d 个数 %d", p.char.Fame/100, p.char.Gold, psInvCount(p, psDiamondOreItem))
		}
	})
	sw = psLastShop(cl)
	if sw == nil || sw.Seq != psSeqBasicMain || sw.Purse[0].Amount != 1100 {
		t.Fatalf("买完应重开清单、余额更新：%+v", sw)
	}

	// 没有这一行（超出清单）：不成交，不扣
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, fmt.Sprintf("%d|1", len(sw.Items)+1))
	w.Do(func() {
		if p := w.players[id]; p.char.Fame/100 != 1100 || p.char.Gold != 5000000 || psInvCount(p, psDiamondOreItem) != 1 {
			t.Fatalf("不存在的行不该成交：声望 %d 石币 %d 个数 %d", p.char.Fame/100, p.char.Gold, psInvCount(p, psDiamondOreItem))
		}
	})
	w.Do(func() { w.openBasicMain(w.players[id], basic) }) // 回到清单继续
	sw = psLastShop(cl)

	// 石币不够（声望够）：不出预览、写差多少，不扣
	w.Do(func() { w.players[id].char.Fame, w.players[id].char.Gold = 500*100, 999000 })
	cl.take()
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, dia)
	msg := psChats(cl)
	if !strings.Contains(msg, "石币不足") || !strings.Contains(msg, "还差 1000") {
		t.Fatalf("石币不够应写差多少：%q", msg)
	}
	// 声望不够（石币够）
	w.Do(func() { w.players[id].char.Fame, w.players[id].char.Gold = 150*100, 2000000 })
	cl.take()
	w.NpcWindowReply(id, basic.id, sw.Seq, 0, dia)
	msg = psChats(cl)
	if !strings.Contains(msg, "声望不足") || !strings.Contains(msg, "还差 50") {
		t.Fatalf("声望不够应写差多少：%q", msg)
	}
	w.Do(func() {
		p := w.players[id]
		if p.char.Fame/100 != 150 || p.char.Gold != 2000000 || psInvCount(p, psDiamondOreItem) != 1 {
			t.Fatalf("买不成不该扣东西：声望 %d 石币 %d 个数 %d", p.char.Fame/100, p.char.Gold, psInvCount(p, psDiamondOreItem))
		}
	})
}
