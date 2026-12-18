package world

import (
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 真．灵力铠的 EA/WA/FI/WI/QU:20：原版 _EQUIT_DEFMAGIC（gmsv item_event.c ITEM_MagicEquitWear）= 四属性魔法抗性 +20、魔法闪避 +20×0.9。
func TestEquipDefMagicFromArmor(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "defmagic", 100, 0, 0)
	equipMagicItem(w, id, g.Items[1292])
	w.Do(func() {
		s := w.stats(w.players[id])
		if s.ResEquip != [4]int{20, 20, 20, 20} || s.QuiMagic != 20 {
			t.Fatalf("真．灵力铠应给抗魔 +20×4、魔法闪避 +20：%v %d", s.ResEquip, s.QuiMagic)
		}
		f := w.playerFighter(w.players[id], 0)
		if f.ResEquip != s.ResEquip || f.QuiMagic != 20 {
			t.Fatalf("战斗里的人物应带上装备的魔法防御：%v %d", f.ResEquip, f.QuiMagic)
		}
	})
}

// 陪打一律 5 转 140 级 625 点，装备不抄本体：铠真．灵力铠、统一头盔，武器与饰品按档案；照抄本人时一模一样。
func TestCloneLoadoutAndFixedLevel(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "loadout", 40, 30, 0)
	w.Do(func() {
		e := w.players[id]
		e.inv[data.SlotBody] = w.newItem(g.Items[29902]) // 本体穿新手滋润铠
		w.cloneAdd(e, partyMax-1)
		e.cloneBossMode = true // 头目战配置才是 5 转 140 级、整套档案装备（刷怪配置的断言见 clonepreset_test.go）
		w.cloneSetRole(e, "1", "control")
		w.cloneSetRole(e, "2", "control")
		w.cloneSetRole(e, "3", "healer")
		w.cloneSetRole(e, "4", "healer")
		w.alignCloneMates(e)
		ms := mates(e)
		for _, m := range ms {
			if m.char.Level != 140 || m.char.Trans != 5 || heroTotal(m) != 625 {
				t.Fatalf("陪打应是 5 转 140 级 625 点：Lv%d %d转 %d点", m.char.Level, m.char.Trans, heroTotal(m))
			}
			if m.inv[data.SlotBody] == nil || m.inv[data.SlotBody].ID != 1292 || m.inv[data.SlotHead] == nil || m.inv[data.SlotHead].ID != cloneHelmetItem {
				t.Fatalf("铠应是真．灵力铠、头盔统一：%+v %+v", m.inv[data.SlotBody], m.inv[data.SlotHead])
			}
		}
		if a, b := ms[0].inv[data.SlotArm], ms[1].inv[data.SlotArm]; a == nil || b == nil || a.ID != 191 || b.ID != 165 {
			t.Fatalf("第 1 个控场（高敏·毒雾）武器 191、第 2 个（低敏·昏睡）武器 165：%+v %+v", a, b)
		}
		if a, b := ms[0], ms[1]; !(a.char.Dex > b.char.Dex) {
			t.Fatalf("高敏控场的敏应比低敏控场高：%d / %d", a.char.Dex, b.char.Dex)
		}
		// 两个医生铠都是真．灵力铠（全体恢复），另带的不同
		if ms[2].inv[data.SlotDeco1].ID == ms[3].inv[data.SlotDeco1].ID {
			t.Fatalf("高敏医生与低敏医生饰品应不同")
		}
		// 照抄本人：一模一样
		w.cloneSetMirror(e, []string{"on"})
		w.alignCloneMates(e)
		for _, m := range mates(e) {
			if m.char.Level != 40 || m.inv[data.SlotBody] == nil || m.inv[data.SlotBody].ID != 29902 {
				t.Fatalf("照抄本人时应和本体一模一样：Lv%d 铠 %+v", m.char.Level, m.inv[data.SlotBody])
			}
		}
	})
}

// 宠物倒下也有人管：医生的复活把宠物算进去（人优先，主号的宠物其次）；复活只回 100 的守 / 光精灵不去救宠物。
func TestCloneHealerRevivesFallenPet(t *testing.T) {
	w, e, room, _ := aiBossSetup(t, false)
	_, _, g := setup(t)
	_ = g
	w.Do(func() {
		fast := e.party.slots[3]
		fast.inv[data.SlotDeco1] = w.newItem(w.game.Items[2902]) // 复活精灵 Lv4（700）
		room.b.F[5].HP = 0                                       // 主号的宠物倒下
		room.b.F[7].HP = 0
		aiClear(room)
		w.submitCloneCommands(room, 0)
		c := fast.fight.cmd
		if c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Ressurect" || c.Target != 5 {
			t.Fatalf("应先复活主号的宠物（位置 5）：%+v", c)
		}
		// 有人倒下时人优先
		room.b.F[1].HP = 0
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := fast.fight.cmd; c == nil || c.Magic == nil || c.Target != 1 {
			t.Fatalf("人比宠物优先：%+v", c)
		}
		w.abandonBattle(e)
	})
}
