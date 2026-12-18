package world

import (
	"testing"

	"sa/server/internal/data"
)

// 装备的附加数值（用户 2026-11-30 定：启用）：照原版 ITEM_equipEffect 把身上各件相加，
// 额外伤害、减伤合计限制在 −100..100；攻击顺序、命中、忽视防御不设限。

func TestItemExtraColumnsLoaded(t *testing.T) {
	w, _, _ := expPotWorld(t, "extracol", 50)
	// 温特之斧（20864）说明写「伤+170」，资料第 33 栏是 170
	if d := w.game.Items[20864]; d == nil || d.OtherDamage != 170 {
		t.Fatalf("温特之斧的额外伤害应读到 170：%+v", d)
	}
	n := map[string]int{}
	for _, d := range w.game.Items {
		if d.OtherDamage != 0 {
			n["额外伤害"]++
		}
		if d.OtherDefence != 0 {
			n["减伤"]++
		}
		if d.Sequence != 0 {
			n["攻击顺序"]++
		}
	}
	for _, k := range []string{"额外伤害", "减伤", "攻击顺序"} {
		if n[k] < 10 {
			t.Errorf("资料里带「%s」的装备太少，栏位可能读错了：%d 件", k, n[k])
		}
	}
	t.Logf("带附加数值的装备：%v", n)
}

func TestEquipExtraStats(t *testing.T) {
	w, id, _ := expPotWorld(t, "extrastat", 50)
	w.Do(func() {
		e := w.players[id]
		for i := range e.inv[:data.EquipSlots] {
			e.inv[i] = nil
		}
		if s := w.stats(e); s.OtherDmg != 0 || s.OtherDef != 0 || s.Sequence != 0 || s.HitRight != 0 || s.NeglectGuard != 0 {
			t.Fatalf("没装备时都应是 0：%+v", s)
		}
		axe := w.game.Items[20864]
		e.inv[data.SlotArm] = w.newItem(axe)
		if s := w.stats(e); s.OtherDmg != 100 {
			t.Errorf("温特之斧写 170，合计封顶 100：%d", s.OtherDmg)
		}
		// 找一件带减伤的防具、一双带攻击顺序的鞋
		var armour, shoes *data.ItemDef
		for _, d := range w.game.Items {
			if d.NeedProfession > 0 {
				continue
			}
			switch slot := data.EquipSlot(d.Type); {
			case d.OtherDefence > 0 && (slot == data.SlotBody || slot == data.SlotHead) && (armour == nil || d.ID < armour.ID):
				armour = d
			case d.Sequence > 0 && slot == data.SlotShoes && (shoes == nil || d.ID < shoes.ID):
				shoes = d
			}
		}
		if armour == nil || shoes == nil {
			t.Fatalf("资料里应有带减伤的防具和带攻击顺序的鞋：%v %v", armour, shoes)
		}
		e.inv[data.EquipSlot(armour.Type)] = w.newItem(armour)
		e.inv[data.SlotShoes] = w.newItem(shoes)
		s := w.stats(e)
		if s.OtherDef != min(100, armour.OtherDefence) || s.Sequence != shoes.Sequence {
			t.Errorf("防具「%s」减伤 %d、鞋「%s」攻击顺序 %d：得到 %d / %d", armour.Name, armour.OtherDefence, shoes.Name, shoes.Sequence, s.OtherDef, s.Sequence)
		}
		f := w.playerFighter(e, 0)
		if f.OtherDmg != s.OtherDmg || f.OtherDef != s.OtherDef || f.Sequence != s.Sequence || f.HitRight != s.HitRight || f.NeglectGuard != s.NeglectGuard {
			t.Errorf("战斗数值要带上装备的附加数值：%+v", f)
		}
	})
}
