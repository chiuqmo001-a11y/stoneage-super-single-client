package world

import (
	"testing"

	"sa/server/internal/data"
)

// 属性照官方算法（char.c CHAR_complianceParameter + item.c ITEM_equipEffect；用户 2026-11-30 定：恢复官方逻辑）。
func TestEquipAttrOfficial(t *testing.T) {
	cases := []struct {
		name      string
		base, acc [4]int
		want      [4]int
	}{
		{"没有装备属性：本身的照旧", [4]int{100, 0, 0, 0}, [4]int{}, [4]int{100, 0, 0, 0}},
		{"地 10 + 水戒指 10 + 火棍棒 20：地被扣 30，水、火被相克和互扣抵成 0", [4]int{100, 0, 0, 0}, [4]int{0, 10, 20, 0}, [4]int{70, 0, 0, 0}},
		{"地 10 + 地装备 20：最多 100", [4]int{100, 0, 0, 0}, [4]int{20, 0, 0, 0}, [4]int{100, 0, 0, 0}},
		{"地 5 水 5 + 水装备 20：水 +20，地 -20", [4]int{50, 50, 0, 0}, [4]int{0, 20, 0, 0}, [4]int{30, 70, 0, 0}},
		{"无属性 + 火装备 30：火 30", [4]int{}, [4]int{0, 0, 30, 0}, [4]int{0, 0, 30, 0}},
		{"地 10 + 火装备 30：相克的火先是 -100，加 30 还是负的，当 0；地被扣 30", [4]int{100, 0, 0, 0}, [4]int{0, 0, 30, 0}, [4]int{70, 0, 0, 0}},
	}
	for _, c := range cases {
		if got := equipAttr(c.base, c.acc); got != c.want {
			t.Errorf("%s：得到 %v，应为 %v", c.name, got, c.want)
		}
	}
}

// 会心照官方算法：只读武器栏那件的会心值（别的装备写的不算）；本游戏自己加的（词条等）留在 Critical。
func TestWeaponCritOfficial(t *testing.T) {
	w, id, _ := expPotWorld(t, "critoff", 50)
	w.Do(func() {
		e := w.players[id]
		var arm, other *data.ItemDef
		for _, d := range w.game.Items {
			if d.Mods[data.ModCritical][0] <= 0 || d.NeedProfession > 0 {
				continue
			}
			if data.EquipSlot(d.Type) == data.SlotArm {
				if arm == nil || d.ID < arm.ID {
					arm = d
				}
			} else if s := data.EquipSlot(d.Type); s >= 0 && s < data.EquipSlots {
				if other == nil || d.ID < other.ID {
					other = d
				}
			}
		}
		if arm == nil {
			t.Fatal("资料里找不到带会心值的武器")
		}
		for i := range e.inv[:data.EquipSlots] {
			e.inv[i] = nil
		}
		if s := w.stats(e); s.WeaponCrit != 0 || s.Critical != 0 {
			t.Fatalf("没装备：WeaponCrit %d Critical %d", s.WeaponCrit, s.Critical)
		}
		it := w.newItem(arm)
		e.inv[data.SlotArm] = it
		s := w.stats(e)
		if s.WeaponCrit != it.Mods[data.ModCritical] || s.WeaponCrit <= 0 || s.Critical != 0 {
			t.Errorf("武器「%s」会心 %d：WeaponCrit %d Critical %d", arm.Name, it.Mods[data.ModCritical], s.WeaponCrit, s.Critical)
		}
		if other != nil {
			e.inv[data.EquipSlot(other.Type)] = w.newItem(other)
			s2 := w.stats(e)
			if s2.WeaponCrit != s.WeaponCrit || s2.Critical != 0 {
				t.Errorf("别的装备「%s」写的会心不算：WeaponCrit %d → %d，Critical %d", other.Name, s.WeaponCrit, s2.WeaponCrit, s2.Critical)
			}
		}
		if f := w.playerFighter(e, 0); f.WeaponCrit != s.WeaponCrit {
			t.Errorf("战斗数值要带上武器会心：%d", f.WeaponCrit)
		}
	})
}

// 初级军需官卖抓宠棍棒（贝诺美斯Lv4棍棒）：单独一页一行，只收石币、照官方标价；买得到，钱不够买不到。
func TestCapStickShop(t *testing.T) {
	w, id, _ := expPotWorld(t, "capstick", 50)
	basic := psFindNPC(w, "PSBasicShop")
	w.Do(func() {
		e := w.players[id]
		def := w.game.Items[psCapStickItem]
		if def == nil || def.Name != "贝诺美斯Lv4棍棒" || def.MagicMP != 0 || def.MagicID != 133 {
			t.Fatalf("抓宠棍棒应是不耗气的猛毒 Lv4：%+v", def)
		}
		found := 0
		for _, sec := range w.basicShopSecs(e, basic) {
			for _, r := range sec.rows {
				if r.itemID != psCapStickItem {
					continue
				}
				found++
				if len(sec.rows) != 1 || r.price != def.Cost || r.fame != 0 || r.cur != "" || r.sealed {
					t.Errorf("抓宠棍棒应单独一页一行、只收石币 %d：%+v", def.Cost, r)
				}
			}
		}
		if found != 1 {
			t.Fatalf("初级军需官的清单里应有一行抓宠棍棒，找到 %d 行", found)
		}
		count := func() (n int) {
			for _, it := range e.inv {
				if it != nil && it.ID == psCapStickItem {
					n++
				}
			}
			return
		}
		e.char.Gold = def.Cost - 1
		w.handleCapStickBuy(e, 1)
		if count() != 0 || e.char.Gold != def.Cost-1 {
			t.Errorf("石币不够不该买到：%d 把，石币 %d", count(), e.char.Gold)
		}
		e.char.Gold = def.Cost + 5
		w.handleCapStickBuy(e, 1)
		if count() != 1 || e.char.Gold != 5 {
			t.Errorf("买一把：%d 把，石币剩 %d", count(), e.char.Gold)
		}
	})
}
