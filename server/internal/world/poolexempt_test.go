package world

import (
	"reflect"
	"strings"
	"testing"

	"sa/server/internal/data"
)

// 单机版（用户 2026-11-28）：所有道具都能存取。原版「登出消失、丢弃消失、不能宠物邮寄的不能寄放」只在非单机版保留。
// 只放开存取：道具资料里的旗标不动（能不能丢、能不能交易、使用效果都照旧）。

// poolOnceRefusedIDs 是原版放不进寄放处、用户点名或以前特别处理过的道具：
// 玛蕾菲雅的项链与灵石项链、遇敌石、英雄的祝福、四圣石与灵石、以及按名字找的任务奖励（萨姆吉尔的首饰、精灵王之弓……）。
func poolOnceRefusedIDs(g *data.Game) []int {
	ids := []int{19624, blessingItem, 18556, 18557, 18559, 19625, 19628, 21581}
	for id := 19629; id <= 19632; id++ {
		ids = append(ids, id)
	}
	for id := 19672; id <= 19687; id++ {
		ids = append(ids, id)
	}
	for _, e := range encounterOnlyItems {
		ids = append(ids, e.ID)
	}
	for _, def := range g.Items {
		for _, kw := range []string{"萨姆吉尔的首饰", "精灵王之弓", "勾玉"} {
			if strings.Contains(def.Name, kw) {
				ids = append(ids, def.ID)
			}
		}
	}
	var out []int
	seen := map[int]bool{}
	for _, id := range ids {
		if g.Items[id] != nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func TestPoolEveryItemInPrivateServer(t *testing.T) {
	w, _, g := setup(t)
	w.PrivateServer = true
	w.registerEncounterOnlyItems()
	once := 0
	for _, def := range g.Items {
		if !w.poolable(def) {
			t.Fatalf("单机版所有道具都应能寄放：%d（%s）不能", def.ID, def.Name)
		}
		if def.DropAtLogout || def.VanishDrop || !def.CanPetMail {
			once++
		}
	}
	if once == 0 {
		t.Fatal("资料里应有原版不能寄放的道具（否则这条测试没测到东西）")
	}
	if w.poolable(nil) {
		t.Error("nil 不能寄放")
	}
	// 资料里的旗标不该被改：用户点名的几样仍是「丢弃消失 / 不能宠物邮寄」
	for _, id := range []int{19624, blessingItem} {
		if def := g.Items[id]; !def.VanishDrop || def.CanPetMail {
			t.Errorf("道具 %d（%s）原本的旗标不该被改：VanishDrop=%v CanPetMail=%v", id, def.Name, def.VanishDrop, def.CanPetMail)
		}
	}
	// 不开单机：照原版
	w.PrivateServer = false
	for _, def := range g.Items {
		if want := !def.DropAtLogout && !def.VanishDrop && def.CanPetMail; w.poolable(def) != want {
			t.Fatalf("非单机版应照原版旗标：%d（%s）", def.ID, def.Name)
		}
	}
}

// 随身寄放（ESC）：原版放不进去的每一件都存得进去、取得出来，存取前后道具的各项状态一模一样（项链的随机加减值、堆叠数、改名）。
func TestPoolOnceRefusedItemsESCRoundTrip(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	w.registerEncounterOnlyItems()
	c, _ := petOwner(t, w, db, "pool_exempt", 30, 60)
	id := int(c.ID)
	ids := poolOnceRefusedIDs(g)
	if len(ids) < 30 {
		t.Fatalf("应找到至少 30 件原版不能寄放或用户点名的道具，实际 %d", len(ids))
	}
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 1_000_000
		for n, iid := range ids {
			it := &Item{ID: iid}
			if g.Items[iid].Name == "地灵项链" || g.Items[iid].Name == "火灵项链" {
				it.Mods[data.ModAtk], it.Mods[data.ModDef] = 2, -1 // 项链产生时随机的加减值
			}
			if n%5 == 0 {
				it.Name = "自己改的名字"
			}
			before := *it
			*p.inv = inventory{} // 一次只放一件，避免 15 格不够
			slot := w.addItem(p.inv, it)
			if slot < 0 {
				t.Fatalf("道具栏放不下 %d", iid)
			}
			if msg := w.psStoragePoolItem(p, slot); msg != "" {
				t.Errorf("道具 %d（%s）应存得进去：%s", iid, g.Items[iid].Name, msg)
				continue
			}
			if p.inv[slot] != nil || w.poolItemCount(p) != 1 {
				t.Errorf("道具 %d 存进去后背包应空、寄放栏应有 1 件", iid)
				continue
			}
			if msg := w.psStorageDrawItem(p, 0); msg != "" {
				t.Errorf("道具 %d 应取得出来：%s", iid, msg)
				continue
			}
			var got *Item
			for _, x := range p.inv {
				if x != nil {
					got = x
				}
			}
			if got == nil || !reflect.DeepEqual(*got, before) {
				t.Errorf("道具 %d 存取前后状态变了：%+v → %+v", iid, before, got)
			}
			if w.poolItemCount(p) != 0 {
				t.Errorf("道具 %d 取回后寄放栏应空", iid)
			}
		}
	})
}

// 原版寄放道具的店（npc_poolitemshop.c 那条路）在单机版也一样：原版不收的每一件都存得进、取得出。
func TestPoolOnceRefusedItemsShopRoundTrip(t *testing.T) {
	w, db, g := setup(t)
	n := findNPC(t, w, "PoolItemShop", "pis_1009_14_13")
	c, _ := besideNPC(t, w, db, "pool_exempt_shop", n)
	id := int(c.ID)
	w.PrivateServer = true
	w.registerEncounterOnlyItems()
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 1_000_000
		for _, iid := range poolOnceRefusedIDs(g) {
			*p.inv = inventory{}
			before := Item{ID: iid}
			slot := w.addItem(p.inv, &Item{ID: iid})
			if !w.poolItem(p, n, slot) {
				t.Errorf("寄放店应收 %d（%s）", iid, g.Items[iid].Name)
				continue
			}
			if !w.drawItem(p, 0) {
				t.Errorf("寄放店应能取回 %d", iid)
				continue
			}
			if p.inv[data.EquipSlots] == nil || !reflect.DeepEqual(*p.inv[data.EquipSlots], before) {
				t.Errorf("寄放店存取 %d 后状态变了", iid)
			}
		}
		// 不开单机：照原版，涛之圣石（任务道具原本）不收
		w.PrivateServer = false
		*p.inv = inventory{}
		slot := w.addItem(p.inv, &Item{ID: 18557})
		if w.poolItem(p, n, slot) {
			t.Error("非单机版涛之圣石不该能寄放")
		}
	})
}
