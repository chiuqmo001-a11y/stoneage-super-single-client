package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 外挂状态卡的「经验 N 倍」、四档智慧果的名字、培育大师回炉改走选宠表格（2026-11-27 用户看过实拍截图后提的几处修改）。

func lastStatusSync(cl *fakeClient) *proto.StatusSync {
	var out *proto.StatusSync
	for _, m := range cl.take() {
		if s, ok := m.(*proto.StatusSync); ok {
			out = s
		}
	}
	return out
}

// 吃智慧果、效果结束时服务端立刻重送 StatusSync，EffExpX10 就是状态卡上的「经验 N 倍」：规则倍率 × 生效中的智慧果。
func TestStatusSyncExpMultiplier(t *testing.T) {
	w, id, cl := psHallSetup(t, "expmult")
	w.Do(func() { w.Rules.ExpRate = 20 })
	var s *proto.StatusSync
	w.Do(func() { cl.take(); w.sendOverviewSync(w.players[id]) })
	if s = lastStatusSync(cl); s == nil || s.ExpX10 != 200 || s.EffExpX10 != 200 {
		t.Fatalf("没吃果：规则 20 倍、当前也是 20 倍：%+v", s)
	}
	// 吃 2 倍智慧果（增100）：当前 40 倍
	var slot int
	w.Do(func() {
		p := w.players[id]
		def := w.game.Items[psFruit2x1h]
		if def == nil {
			t.Fatal("2 倍智慧果没登记")
		}
		slot = w.addItem(p.inv, w.newItem(def))
		cl.take()
	})
	w.ItemUse(id, slot, 0)
	if s = lastStatusSync(cl); s == nil || s.ExpX10 != 200 || s.EffExpX10 != 400 || s.FruitPct != 100 {
		t.Fatalf("吃了 2 倍果应立刻送 40 倍：%+v", s)
	}
	// 效果结束：回到 20 倍
	w.Do(func() {
		p := w.players[id]
		p.addExp.secs = 300
		cl.take()
		w.tickAddExp(p)
	})
	if s = lastStatusSync(cl); s == nil || s.EffExpX10 != 200 || s.FruitPct != 0 {
		t.Fatalf("效果结束应立刻送回 20 倍：%+v", s)
	}
}

// 四档智慧果都是另登记的自加道具，名字写清楚倍数与时长，不再叫「智慧之果1」（5 倍与 1.5 倍原来同名）。
func TestFruitNamesClear(t *testing.T) {
	w, _, _ := psHallSetup(t, "fruitname")
	want := []struct {
		name  string
		power int
	}{{"1.5倍智慧果(1小时)", 50}, {"2倍智慧果(1小时)", 100}, {"3倍智慧果(1小时)", 200}, {"5倍智慧果(1小时)", 400}}
	if len(psFruitPacks) != 4 {
		t.Fatalf("智慧果应是四档：%d", len(psFruitPacks))
	}
	seen := map[string]bool{}
	for i, wnt := range want {
		def := w.game.Items[psFruitPacks[i].ItemID]
		if def == nil || def.Name != wnt.name || def.SecretName != wnt.name || def.UseFunc != "ITEM_Addexp" ||
			argNum(def.Argument, "增", 0) != wnt.power || argNum(def.Argument, "分", 0) != 60 {
			t.Errorf("第 %d 档应是自加道具「%s」增%d分60：%+v", i+1, wnt.name, wnt.power, def)
			continue
		}
		if seen[def.Name] {
			t.Errorf("智慧果名字重复：%s", def.Name)
		}
		seen[def.Name] = true
		if psMenuWidth(psFruitPacks[i].Label) > 17 {
			t.Errorf("选单一行超过 17 全角字：%q", psFruitPacks[i].Label)
		}
		if orig := w.game.Items[psFruitDefs[i].Base]; orig == nil || orig.Name == def.Name {
			t.Errorf("要另登记、不是原版道具本身：%+v", orig)
		}
	}
}

// 宠物培育大师的回炉不限定出战宠：宠物栏里任何一只都能选（没有「返回」，是培育大师的第一层）。
func TestTrainMasterRerollAnyPet(t *testing.T) {
	w, id, cl := psHallSetup(t, "gtable")
	train := psFindNPC(w, "PSPetTrain")
	var plain *Pet
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.placeOnFloor(p, train.floor, train.x, train.y+1, 0)
		mk := func(eid, lv int) *Pet {
			pt := w.createAuthenticPet(eid, p.char.ID, false)
			for pt.Level < lv {
				pt.Level++
				w.petLevelUp(pt)
			}
			return pt
		}
		bat, ride := mk(55, 60), mk(351, 30)
		plain = mk(46, 40)
		p.pets.Pets = [PetSlots]*Pet{bat, ride, plain, nil, nil}
		p.pets.Battle, p.pets.Ride = 0, 1
		cl.take()
		w.psTalk(p, train)
	})
	tbl := psLastShop(cl)
	if tbl == nil || tbl.Plain != true || tbl.Seq != psSeqTrainMain || !tbl.SellOnly || len(tbl.Items) != 3 {
		t.Fatalf("培育大师应开「你的宠物」清单（3 只宠物、没有返回钮）：%+v", tbl)
	}
	// 选第 3 行（不是出战宠）→ 第二层点「回炉」→ 确认窗交出的是它
	w.NpcWindowReply(id, train.id, psSeqTrainMain, 0, "3|1")
	sub := psLastShop(cl)
	if sub == nil || sub.Seq != psSeqEssenceSkill || sub.Items[0].Name != "回炉" {
		t.Fatalf("点一只宠物应进它的第二层（回炉在第一行）：%+v", sub)
	}
	w.NpcWindowReply(id, train.id, psSeqEssenceSkill, 0, "1|1")
	deal := psLastShop(cl)
	if deal == nil || deal.Mode != "ask" || !strings.Contains(deal.Main, "回炉：#3") {
		t.Fatalf("回炉应交出选中的第 3 只（非出战宠）：%+v", deal)
	}
	w.NpcWindowReply(id, train.id, psSeqConfirmDeal, 0, "1")
	w.Do(func() {
		if plain.Level != 1 {
			t.Errorf("选中的非出战宠应已回炉：Lv%d", plain.Level)
		}
	})
}
