package world

import (
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 装备的耐久：挨打时磨损防具（BATTLE_ItemCrush）；耐久显示百分比；耐久到 0 时消失；E啮齿术把装备咬到 70%。
func TestItemCrush(t *testing.T) {
	w, db, g := setup(t)
	c, cl := petOwner(t, w, db, "worn", 10, 60)
	id := int(c.ID)
	var helm *data.ItemDef
	for _, d := range g.Items {
		if data.EquipSlot(d.Type) == data.SlotHead && d.Durability > 0 && d.Level <= 1 && (helm == nil || d.ID < helm.ID) {
			helm = d
		}
	}
	if helm == nil {
		t.Skip("没有头盔")
	}
	var ft *fight
	w.Do(func() {
		e := w.players[id]
		e.inv[data.SlotHead] = w.newItem(helm)
		en := enemyFighter(w, petEnemy(t, g, 1), 1, battle.EnemySlot(0))
		w.startBattleWith(e, []*battle.Fighter{en}, nil, nil)
		ft = e.fight
		before := itemDur(helm, e.inv[data.SlotHead])
		w.battleCrush(e, ft, en, ft.b.F[ft.slot], 10)
		if got := itemDur(helm, e.inv[data.SlotHead]); got >= before || got < before-14 {
			t.Errorf("伤害 10 应磨掉 9..13：%d → %d", before, got)
		}
		if s := itemDamage(helm, e.inv[data.SlotHead]); !strings.HasSuffix(s, "%") {
			t.Errorf("耐久度应显示百分比：%s", s)
		}
		e.inv[data.SlotHead].Dur = helm.Durability // 满耐久时咬到 70%
		w.battleTooth(e, ft)
		if it := e.inv[data.SlotHead]; it.Crush != 1 || it.Dur != int(float64(helm.Durability)*0.7) {
			t.Errorf("啮齿术应咬到 70%%、受损：%+v", it)
		}
		w.setDur(e, ft, e.inv[:], data.SlotHead, helm, 0, false)
		if e.inv[data.SlotHead] != nil {
			t.Error("耐久到 0 应消失")
		}
	})
	if !strings.Contains(fmtMsgs(cl.take()), "因过度损坏而消失") {
		t.Error("应说因过度损坏而消失")
	}
}

// 单机版没有耐久（用户 2026-11-29 定）：打人、挨打、齿术都不动装备的耐久，再怎么打也不会消失；宠物身上的装备一样。
func TestPrivateServerNoDurability(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "nodur", 10, 60)
	id := int(c.ID)
	var helm, arm *data.ItemDef
	for _, d := range g.Items {
		if d.Durability <= 0 || d.Level > 1 {
			continue
		}
		if data.EquipSlot(d.Type) == data.SlotHead && (helm == nil || d.ID < helm.ID) {
			helm = d
		}
		if data.EquipSlot(d.Type) == data.SlotArm && (arm == nil || d.ID < arm.ID) {
			arm = d
		}
	}
	if helm == nil || arm == nil {
		t.Skip("没有头盔或武器")
	}
	w.Do(func() {
		e := w.players[id]
		e.inv[data.SlotHead], e.inv[data.SlotArm] = w.newItem(helm), w.newItem(arm)
		en := enemyFighter(w, petEnemy(t, g, 1), 1, battle.EnemySlot(0))
		w.startBattleWith(e, []*battle.Fighter{en}, nil, nil)
		ft := e.fight
		me := ft.b.F[ft.slot]
		h0, a0 := itemDur(helm, e.inv[data.SlotHead]), itemDur(arm, e.inv[data.SlotArm])
		for i := 0; i < 5000; i++ { // 原版规则下，这么多下高伤害足够把 20 万耐久的武器磨没
			w.battleCrush(e, ft, en, me, 10)   // 挨打
			w.battleCrush(e, ft, me, en, 9000) // 打人
		}
		w.battleTooth(e, ft)
		if e.inv[data.SlotHead] == nil || e.inv[data.SlotArm] == nil {
			t.Fatal("单机版装备不该磨没")
		}
		if h, a := itemDur(helm, e.inv[data.SlotHead]), itemDur(arm, e.inv[data.SlotArm]); h != h0 || a != a0 {
			t.Errorf("单机版耐久不该变：头盔 %d → %d，武器 %d → %d", h0, h, a0, a)
		}
		if e.inv[data.SlotHead].Crush != 0 || e.inv[data.SlotArm].Crush != 0 {
			t.Error("单机版不该有损坏等级")
		}
	})
	if txt := fmtMsgs(cl.take()); strings.Contains(txt, "损坏") || strings.Contains(txt, "受损") || strings.Contains(txt, "毁坏") {
		t.Errorf("单机版不该出现损坏的提示：%s", txt)
	}
}

// 旧存档里磨过的装备，单机版上线时补满：身上、背包、宠物身上、寄放处；没磨过的、没有耐久的不动。非单机版不补。
func TestPrivateServerRestoresWornItems(t *testing.T) {
	w, db, g := setup(t)
	c, _ := petOwner(t, w, db, "restore", 10, 60)
	id := int(c.ID)
	var arm *data.ItemDef
	for _, d := range g.Items {
		if d.Durability > 1000 && data.EquipSlot(d.Type) == data.SlotArm && d.Level <= 1 && (arm == nil || d.ID < arm.ID) {
			arm = d
		}
	}
	if arm == nil {
		t.Skip("没有武器")
	}
	w.Do(func() {
		e := w.players[id]
		worn := func() *Item { it := w.newItem(arm); it.Dur, it.Crush = arm.Durability/4, 3; return it }
		e.inv[data.SlotArm] = worn()
		e.inv[data.EquipSlots] = worn()
		fresh := w.newItem(arm)
		e.inv[data.EquipSlots+1] = fresh
		setPoolItems(w, e, []*Item{worn(), w.newItem(arm)})
		if n := w.psRestoreDur(e); n != 0 {
			t.Fatalf("非单机版不补：补了 %d 件", n)
		}
		w.PrivateServer = true
		setPoolItems(w, e, []*Item{worn(), w.newItem(arm)}) // 单机版的寄放是账号共用的那份
		if n := w.psRestoreDur(e); n != 3 {
			t.Fatalf("应补 3 件（身上 1、背包 1、寄放 1），实际 %d", n)
		}
		for _, it := range []*Item{e.inv[data.SlotArm], e.inv[data.EquipSlots], w.poolItems(e)[0]} {
			if it.Crush != 0 || itemDur(arm, it) != durStart(arm) {
				t.Errorf("磨过的应补满：%+v", it)
			}
		}
		if fresh.Dur != durStart(arm) || fresh.Crush != 0 {
			t.Errorf("没磨过的不该动：%+v", fresh)
		}
		if n := w.psRestoreDur(e); n != 0 {
			t.Errorf("补过一次之后再补应是 0 件，实际 %d", n)
		}
	})
}
