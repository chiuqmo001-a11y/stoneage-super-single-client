package world

import (
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

func squadMateCmd(w *World, e *entity, slot int) *battle.Command {
	for _, m := range mates(e) {
		if m.fight != nil && m.fight.slot == slot {
			return m.fight.cmd
		}
	}
	return nil
}

// A2 路径 1：voidItemClaims 作废队友道具指令时连带清空残留 petCmd，重新给该队友下人指令不会提前触发回合结算。
func TestSquadVoidItemClearsPetCmd(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	var def *data.ItemDef
	for _, d := range w.game.Items {
		if d != nil && d.Name == "阿布的水" && d.UseFunc == "ITEM_useRecovery" {
			def = d
			break
		}
	}
	if def == nil {
		t.Skip("没有阿布的水")
	}
	var itemSlot int
	w.Do(func() {
		it := w.newItem(def)
		it.Pile = 1
		itemSlot = w.addItem(e.inv, it)
		w.sendInventory(e)
	})
	// 队友 0 先选道具 + 选宠物技能；其余 3 个队友全下完
	sqCmd(w, e.id, slots[0], "item", slots[0], itemSlot)
	sqPet(w, e.id, slots[0], 0, 19)
	squadCommandAll(w, e, slots[1:], "guard", -1)
	// 本体抢走最后 1 件道具，触发 voidItemClaims
	w.BattleCommand(e.id, "item", 0, itemSlot)
	w.BattlePetCommand(e.id, -1, -1)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == slots[0] {
				if m.fight.cmd != nil || m.fight.petCmd != nil {
					t.Fatalf("voidItemClaims 应同时清掉 cmd 与 petCmd：cmd=%v petCmd=%v", m.fight.cmd, m.fight.petCmd)
				}
			}
		}
	})
	// 队友 0 重新只下人指令，不应立即结算（需等宠物指令）
	sqCmd(w, e.id, slots[0], "attack", 19, -1)
	if n := turnOf(w, room); n != 0 {
		t.Fatalf("队友 0 还没重下宠物指令，不该提前结算：%d", n)
	}
	sqPet(w, e.id, slots[0], -1, -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("补完宠物指令后应正常结算：%d", n)
	}
	w.Do(func() { w.abandonBattle(e) })
}

// A2 路径 2：同一回合把队友指令在 PetSwap 与 Attack 之间切换时，旧 petCmd 自动作废。
func TestSquadPetSwapReeditClearsStalePetCmd(t *testing.T) {
	w, e, _, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	s := slots[0]
	spare := -1
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s {
				for i, p := range m.pets.Pets {
					if p != nil && i != m.pets.Battle && i != m.pets.Ride && p.HP > 0 {
						spare = i
						break
					}
				}
			}
		}
	})
	if spare < 0 {
		t.Skip("队友没有备用宠")
	}
	// 先下 attack + 宠物技能，再改选 pet（换宠）→ 旧 petCmd 应被清掉
	sqCmd(w, e.id, s, "attack", 19, -1)
	sqPet(w, e.id, s, 0, 19)
	sqCmd(w, e.id, s, "pet", -1, spare)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s && m.fight.petCmd != nil {
				t.Fatalf("改选换宠时旧宠物指令应被清空：%v", m.fight.petCmd)
			}
		}
	})
	// 补上换宠配套的 None petCmd，再改回 attack → None petCmd 也应被清空，避免宠物发呆
	sqPet(w, e.id, s, -1, -1)
	sqCmd(w, e.id, s, "attack", 19, -1)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s && m.fight.petCmd != nil {
				t.Fatalf("从换宠改回攻击时旧的空宠物指令应被清空：%v", m.fight.petCmd)
			}
		}
		w.abandonBattle(e)
	})
}

// A3：战宠被打飞后，不允许通过 PetSwap 满血重招，且 sendBattleSquad 上报为 0 血。
func TestSquadFlownPetCannotResummon(t *testing.T) {
	w, e, _, cl := squadSetup(t, true)
	slots := squadSlots(w, e)
	s := slots[0]
	var flownSlot int
	w.Do(func() {
		var m *entity
		for _, x := range mates(e) {
			if x.fight.slot == s {
				m = x
				break
			}
		}
		flownSlot = m.fight.pet
		if flownSlot < 0 {
			t.Fatal("队友应有出战宠")
		}
		w.afterTurn(m, []battle.Event{{Target: m.fight.slot + 5, Guardian: -1, Fly: 1}})
		if !m.fight.petFlown[flownSlot] {
			t.Fatal("应记下该格位宠物本场被打飞")
		}
		c, ok := w.buildBattleCmd(m, e, "pet", -1, flownSlot, true)
		if !ok || c.Swap != nil {
			t.Fatalf("被打飞的宠物不能再换出：ok=%v swap=%v", ok, c.Swap)
		}
		cl.take()
		w.sendBattleSquad(e)
		sq, has := find[*proto.BattleSquad](cl.take())
		if !has {
			t.Fatal("应收到 BattleSquad")
		}
		gotHP := -1
		for _, u := range sq.Units {
			if u.Slot == s {
				for _, pt := range u.Pets {
					if pt.Slot == flownSlot {
						gotHP = pt.HP
					}
				}
			}
		}
		if gotHP != 0 {
			t.Fatalf("飞走宠上报给客户端的 HP 应为 0，实测 %d", gotHP)
		}
		w.abandonBattle(e)
	})
}

// A4：PvP 决斗双方均开手动带分身时，A 发出 autoRest=true 只代打 A 的分身，绝不动 B 的手动分身。
func TestSquadAutoRestOnlyFillsSenderInPvP(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	ida := mateHero(t, w, "pvpsqa", 100, 80, 0)
	idb := mateHero(t, w, "pvpsqb", 100, 80, 0)
	w.Do(func() {
		ea, eb := w.players[ida], w.players[idb]
		ea.pets.Battle, eb.pets.Battle = -1, -1
		w.cloneAdd(ea, 2)
		w.cloneAdd(eb, 2)
		w.setSquadManual(ea, true)
		w.setSquadManual(eb, true)
		eb.x, eb.y = ea.x+MOVE[ea.dir][0], ea.y+MOVE[ea.dir][1]
	})
	w.SetFlags(idb, fsParty|fsDuel)
	w.Duel(ida)
	w.Do(func() {
		ea := w.players[ida]
		if ea.fight == nil || !ea.fight.room.pvp {
			t.Fatal("应已进入决斗")
		}
	})
	w.BattleSquadMode(ida, true, true)
	w.Do(func() {
		ea, eb := w.players[ida], w.players[idb]
		room := ea.fight.room
		if room.turn != 0 {
			t.Fatalf("B 及其分身未下指令，不应结算：%d", room.turn)
		}
		for _, m := range mates(ea) {
			if m.fight.cmd == nil {
				t.Fatalf("A 的分身 %s 应已由 AI 填满指令", m.name)
			}
		}
		for _, m := range mates(eb) {
			if m.fight.cmd != nil || m.fight.petCmd != nil {
				t.Fatalf("B 的手动分身 %s 决不能被 A 的让路包代填", m.name)
			}
		}
		w.abandonBattle(ea)
	})
}

// A5：整叠一次耗光的道具（ITEM_useImprecate）同回合只能供 1 人使用。
func TestSquadConsumeAllItemSingleClaim(t *testing.T) {
	w, e, _, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	var def *data.ItemDef
	w.Do(func() {
		for _, d := range w.game.Items {
			if d != nil && d.UseFunc == "ITEM_useImprecate" && d.Field != 2 {
				def = d
				break
			}
		}
	})
	if def == nil {
		t.Skip("无 ITEM_useImprecate 道具")
	}
	var itemSlot int
	w.Do(func() {
		it := w.newItem(def)
		it.Pile = 3 // 叠 3 个，但一次用整叠
		itemSlot = w.addItem(e.inv, it)
		w.sendInventory(e)
	})
	sqCmd(w, e.id, slots[0], "item", 19, itemSlot)
	sqCmd(w, e.id, slots[1], "item", 19, itemSlot)
	w.Do(func() {
		if c := squadMateCmd(w, e, slots[0]); c == nil || c.Kind != battle.UseItem {
			t.Fatalf("1 号队友应能选整叠道具")
		}
		if c := squadMateCmd(w, e, slots[1]); c != nil {
			t.Fatalf("2 号队友再选整叠道具应被拒，实测：%v", c)
		}
	})
	// 本体选同一格：应把 1 号队友的占用作废
	w.BattleCommand(e.id, "item", 19, itemSlot)
	w.Do(func() {
		if c := squadMateCmd(w, e, slots[0]); c != nil {
			t.Fatalf("本体抢选整叠道具后，1 号队友占用应作废：%v", c)
		}
		w.abandonBattle(e)
	})
}

// A6：自动回合中切手动时，本回合锁存 turnManual=false（集火照走、拒收队友手控）；下一回合切回手动；w.db==nil 不 panic。
func TestSquadTurnManualLatchAndNilDBSafe(t *testing.T) {
	w, e, room, cl := squadSetup(t, false)
	slots := squadSlots(w, e)
	// 自动回合中途切手动
	w.BattleSquadMode(e.id, true, false)
	// 本回合发队友手控应被拒收
	sqCmd(w, e.id, slots[0], "guard", -1, -1)
	// 本体攻击 17：本回合仍应带动输出队友集火 17
	ownerCommands(w, e, "attack", 17)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("自动回合应已结算：%d", n)
	}
	msgs := cl.take()
	for _, s := range slots {
		if tg, ok := actedOn(msgs, s); !ok || len(tg) == 0 || tg[0] != 17 {
			t.Fatalf("自动回合中切手动后，本回合队友 %d 仍应集火本体的 17：%v %v", s, tg, ok)
		}
	}
	// 下一回合：turnManual 变为 true，队友等玩家指令；让路之后也不能再收 BattleSquadCmd
	w.Do(func() {
		if !e.fight.turnManual {
			t.Fatal("下一回合 turnManual 应为 true")
		}
	})
	w.BattleSquadMode(e.id, true, true)
	sqCmd(w, e.id, slots[0], "guard", -1, -1)
	w.Do(func() {
		if c := squadMateCmd(w, e, slots[0]); c == nil || c.Kind == battle.Guard {
			t.Fatalf("squadYield 后不应被迟到的手控包覆盖：%v", c)
		}
		// nil db 不 panic
		nilW := &World{PrivateServer: true}
		e.squadManualLoaded = false
		if nilW.squadManual(e) != e.squadManualOn {
			t.Fatal("w.db==nil 时 squadManual 应安全回退内存值")
		}
		nilW.setSquadManual(e, true)
		w.abandonBattle(e)
	})
}
