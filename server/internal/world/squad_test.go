package world

import (
	"context"
	"fmt"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 手动指挥陪打队友（squad.go，用户 2026-12-02 定）的单测。

// squadSetup 建一个带 4 个陪打队友（都是输出）的本体，身上装真．灵力铠（刷怪配置，队友抄本体的装备，所以也带着恩惠 Lv5），
// 对 3 只血很厚、只防御的敌人开打。manual 为真时开战前先把手动开关打开。
func squadSetup(t *testing.T, manual bool) (w *World, e *entity, room *battleRoom, cl *fakeClient) {
	t.Helper()
	w, _, g := setup(t)
	w.PrivateServer = true
	id := mateHero(t, w, "squadhero", 100, 80, 0)
	if g.Items[1292] == nil {
		t.Skip("没有真．灵力铠")
	}
	equipMagicItem(w, id, g.Items[1292])
	ene := petEnemy(t, g, 1)
	w.Do(func() {
		e = w.players[id]
		cl = e.client.(*fakeClient)
		e.char.MP = 100
		w.cloneAdd(e, partyMax-1)
		w.cloneSetRole(e, "all", "dps")
		if manual {
			w.setSquadManual(e, true)
		}
		var enemies []*battle.Fighter
		for _, slot := range []int{19, 17, 15} {
			f := enemyFighter(w, ene, 20, slot)
			f.Tactics, f.HP, f.MaxHP = "gu:1", 500000, 500000
			enemies = append(enemies, f)
		}
		w.startBattleWith(e, enemies, nil, func(string, []*entity) {}) // 有 onEnd 就不会偷袭
		room = e.fight.room
		cl.take()
	})
	return
}

// ownerCommands 替本体（和他的宠物）下指令，走原来的 BattleCommand / BattlePetCommand。
func ownerCommands(w *World, e *entity, kind string, target int) {
	id := e.id
	w.BattleCommand(id, kind, target, -1)
	if kind == "pet" {
		return
	}
	var hasPet bool
	w.Do(func() { hasPet = e.fight != nil && e.fight.pet >= 0 && e.fight.b.F[e.fight.slot+5].Alive() })
	if hasPet {
		w.BattlePetCommand(id, -1, -1)
	}
}

// squadSlots 是陪打队友的战斗位置。
func squadSlots(w *World, e *entity) (out []int) {
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight != nil {
				out = append(out, m.fight.slot)
			}
		}
	})
	return
}

// squadCommandAll 替这些队友（和他们的宠物）下指令：人物 kind / target，宠物什么也不做。
func squadCommandAll(w *World, e *entity, slots []int, kind string, target int) {
	for _, s := range slots {
		sqCmd(w, e.id, s, kind, target, -1)
		sqPet(w, e.id, s, -1, -1)
	}
}

func turnOf(w *World, room *battleRoom) (n int) {
	w.Do(func() { n = room.turn })
	return
}

// actedOn 是这批讯息里最近一个 BattleTurn 里，slot 这个位置的人发出的指令的目标们。
func actedOn(msgs []proto.Message, slot int) (targets []int, ok bool) {
	for _, m := range msgs {
		if bt, isT := m.(*proto.BattleTurn); isT {
			targets, ok = nil, false
			for _, ev := range bt.Events {
				if ev.Actor == slot && ev.Kind == string(battle.Attack) {
					targets, ok = append(targets, ev.Target), true
				}
			}
		}
	}
	return
}

// 手动：回合开始时 AI 不替队友和他们的宠物填指令，也不会偷跑结算；玩家替队友下的攻击，结算时打的就是那个目标。
func TestSquadManualNoAIFillAndTarget(t *testing.T) {
	w, e, room, cl := squadSetup(t, true)
	slots := squadSlots(w, e)
	if len(slots) != 4 {
		t.Fatalf("应有 4 个陪打队友：%v", slots)
	}
	w.Do(func() {
		if room.turn != 0 {
			t.Fatalf("还在第 0 回合等玩家：%d", room.turn)
		}
		for _, m := range mates(e) {
			if m.fight.cmd != nil || m.fight.petCmd != nil {
				t.Fatalf("手动时 AI 不该替 %s 填指令：cmd=%v pet=%v", m.name, m.fight.cmd, m.fight.petCmd)
			}
		}
	})
	ownerCommands(w, e, "attack", 19)
	for _, s := range slots[:3] {
		sqCmd(w, e.id, s, "attack", 17, -1)
		sqPet(w, e.id, s, -1, -1)
	}
	if n := turnOf(w, room); n != 0 {
		t.Fatalf("还有一个队友没下指令，不该结算：turn=%d", n)
	}
	// 改主意：已经下过的指令结算前还能改
	sqCmd(w, e.id, slots[0], "attack", 15, -1)
	// 最后一个队友：宠物有技能时用第一个能用的技能，指令里要带上它
	last := slots[3]
	sqCmd(w, e.id, last, "attack", 17, -1)
	w.Do(func() {
		var m *entity
		for _, x := range mates(e) {
			if x.fight.slot == last {
				m = x
			}
		}
		if c := m.fight.cmd; c == nil || c.Kind != battle.Attack || c.Target != 17 {
			t.Fatalf("最后一个队友的指令应是攻击 17：%+v", c)
		}
		if pf := m.fight.b.F[last+5]; m.fight.pet >= 0 && pf.Alive() {
			for i, s := range pf.Skills {
				if s != nil && (s.Field == 0 || s.Field == 1) {
					c := petCommandFor(pf, i, 17)
					if c.Skill != s || c.Target != 17 {
						t.Fatalf("宠物技能指令应带上第 %d 格的技能：%+v", i, c)
					}
					break
				}
			}
		}
	})
	sqPet(w, e.id, last, -1, -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("全部下完应结算：turn=%d", n)
	}
	msgs := cl.take()
	if tg, ok := actedOn(msgs, slots[0]); !ok || len(tg) == 0 || tg[0] != 15 {
		t.Fatalf("队友 %d 改选后应打 15：%v %v", slots[0], tg, ok)
	}
	for _, s := range []int{slots[1], slots[2], last} {
		if tg, ok := actedOn(msgs, s); !ok || tg[0] != 17 {
			t.Fatalf("队友 %d 应打 17：%v %v", s, tg, ok)
		}
	}
	// 下一回合仍然等玩家
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.cmd != nil {
				t.Fatalf("下一回合 AI 仍不该替 %s 填指令", m.name)
			}
		}
		w.abandonBattle(e)
	})
}

// 队友放精灵：气扣的是他自己的，本体的气不动；气不够的被当成什么也不做。
func TestSquadMagicSpendsMateMP(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	s := slots[0]
	var eq, mp int
	var tgt int
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot != s {
				continue
			}
			for i := 0; i < data.EquipSlots; i++ {
				mag, cost := w.equipMagic(m, i)
				if mag != nil && mag.Func == "MAGIC_Recovery" && mag.Field != 2 {
					eq, mp = i, cost
					tgt = 20
					if !magicTargetValid(mag, tgt) {
						tgt = 0
					}
				}
			}
		}
	})
	if mp == 0 {
		t.Skip("队友身上没有恢复精灵")
	}
	var mateMP, ownerMP int
	w.Do(func() { mateMP, ownerMP = room.b.F[s].MP, room.b.F[0].MP })
	ownerCommands(w, e, "guard", -1)
	sqCmd(w, e.id, s, "magic", tgt, eq)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s {
				if c := m.fight.cmd; c == nil || c.Kind != battle.Magic || c.MP != mp {
					t.Fatalf("队友应下一条精灵指令（气 %d）：%+v", mp, c)
				}
			}
		}
	})
	sqPet(w, e.id, s, -1, -1)
	squadCommandAll(w, e, slots[1:], "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("应已结算：%d", n)
	}
	w.Do(func() {
		if got := room.b.F[s].MP; got != mateMP-mp {
			t.Fatalf("队友的气应从 %d 扣 %d，实际 %d", mateMP, mp, got)
		}
		if got := room.b.F[0].MP; got != ownerMP {
			t.Fatalf("本体的气不该动：%d → %d", ownerMP, got)
		}
		w.abandonBattle(e)
	})
}

// 队友用道具：格位指本体道具栏，扣的是本体的那一件，目标合法性按队友的站位；两人选同一件最后一件，后选的被拒。
func TestSquadItemFromOwnerInventory(t *testing.T) {
	w, e, room, cl := squadSetup(t, true)
	g := w.game
	var def *data.ItemDef
	for _, d := range g.Items {
		if d.Name == "阿布的水" && d.UseFunc == "ITEM_useRecovery" {
			def = d
			break
		}
	}
	if def == nil {
		t.Skip("没有阿布的水")
	}
	slots := squadSlots(w, e)
	s := slots[0]
	var slot int
	w.Do(func() {
		it := w.newItem(def)
		it.Pile = 3
		slot = w.addItem(e.inv, it)
		w.sendInventory(e)
		room.b.F[s].MP = 10
		for _, m := range mates(e) {
			if m.inv[slot] != nil {
				t.Fatalf("队友自己的背包应是空的")
			}
		}
	})
	cl.take()
	ownerCommands(w, e, "guard", -1)
	sqCmd(w, e.id, s, "item", s, slot)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s {
				if c := m.fight.cmd; c == nil || c.Kind != battle.UseItem || c.ItemSlot != slot {
					t.Fatalf("队友应下一条道具指令：%+v", c)
				}
				if m.fight.itemFrom != e {
					t.Fatalf("道具应记在本体名下")
				}
			}
		}
	})
	sqPet(w, e.id, s, -1, -1)
	squadCommandAll(w, e, slots[1:], "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("应已结算：%d", n)
	}
	w.Do(func() {
		if it := e.inv[slot]; it == nil || it.count() != 2 {
			t.Fatalf("本体的道具应少一件（3 → 2）：%+v", it)
		}
		if room.b.F[s].MP <= 10 {
			t.Fatalf("队友该吃到了气：%d", room.b.F[s].MP)
		}
		for _, m := range mates(e) {
			if m.fight.itemFrom != nil {
				t.Fatalf("结算后道具来源应清掉")
			}
		}
	})
	if inv, ok := find[*proto.Inventory](cl.take()); !ok {
		t.Fatalf("本体该收到新的道具栏")
	} else {
		found := false
		for _, it := range inv.Items {
			found = found || it.Slot == slot && it.Pile == 2
		}
		if !found {
			t.Fatalf("新的道具栏里该剩 2 件：%+v", inv.Items)
		}
	}
	// 只剩一件时：本体先选，队友再选同一件被拒（不会一件用两次）
	w.Do(func() {
		e.inv[slot].Pile = 1
		w.sendInventory(e)
	})
	w.BattleCommand(e.id, "item", 0, slot)
	sqCmd(w, e.id, s, "item", s, slot)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s {
				if c := m.fight.cmd; c != nil {
					t.Fatalf("最后一件被本体选了，队友再选该被拒（指令不变，仍是待选）：%+v", c)
				}
			}
		}
		w.abandonBattle(e)
	})
}

// 手动的回合里切成自动：已经下好的保留，没下的立刻由 AI 补上并结算；下一回合 AI 仍替队友出招。
func TestSquadManualToAutoMidTurn(t *testing.T) {
	w, e, room, cl := squadSetup(t, true)
	slots := squadSlots(w, e)
	ownerCommands(w, e, "attack", 19)
	sqCmd(w, e.id, slots[0], "attack", 17, -1)
	sqPet(w, e.id, slots[0], -1, -1)
	if n := turnOf(w, room); n != 0 {
		t.Fatalf("没下完不该结算：%d", n)
	}
	w.BattleSquadMode(e.id, false, false)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("切成自动，没下的由 AI 补上并结算：turn=%d", n)
	}
	msgs := cl.take()
	if tg, ok := actedOn(msgs, slots[0]); !ok || tg[0] != 17 {
		t.Fatalf("已经下好的指令要保留（打 17）：%v %v", tg, ok)
	}
	for _, s := range slots[1:] {
		if _, ok := actedOn(msgs, s); !ok {
			t.Fatalf("队友 %d 应由 AI 出了招", s)
		}
	}
	w.Do(func() {
		if e.squadManualOn || w.squadManual(e) {
			t.Fatalf("开关应已改成自动")
		}
		for _, m := range mates(e) {
			if m.fight.cmd == nil {
				t.Fatalf("下一回合仍是自动，AI 应已替 %s 填好指令", m.name)
			}
		}
	})
	if v, _ := w.db.GetKV(context.Background(), fmt.Sprintf(squadKVFmt, e.char.ID)); v != "0" {
		t.Fatalf("KV 里该存着自动：%q", v)
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 自动时切成手动：这一回合不动（AI 已填的指令保留），下一回合起 AI 不再替队友出招。
func TestSquadAutoToManualNextTurn(t *testing.T) {
	w, e, room, _ := squadSetup(t, false)
	slots := squadSlots(w, e)
	var before []*battle.Command
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.cmd == nil {
				t.Fatalf("自动时 AI 应已替 %s 填好指令", m.name)
			}
			before = append(before, m.fight.cmd)
		}
	})
	w.BattleSquadMode(e.id, true, false)
	w.Do(func() {
		for i, m := range mates(e) {
			if m.fight.cmd != before[i] {
				t.Fatalf("切成手动，这一回合 AI 已填的指令要保留")
			}
		}
		if !w.squadManual(e) {
			t.Fatalf("开关应是手动")
		}
	})
	ownerCommands(w, e, "attack", 19)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("这一回合照 AI 的指令结算：turn=%d", n)
	}
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.cmd != nil || m.fight.petCmd != nil {
				t.Fatalf("下一回合起 AI 不再替 %s 出招", m.name)
			}
		}
	})
	ownerCommands(w, e, "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("队友还没下指令，不该结算：%d", n)
	}
	_ = slots
	w.Do(func() { w.abandonBattle(e) })
}

// 回合时间到了：没下指令的手动队友由 AI 补上再结算（不是无行动）；已经下好的保留；下一回合仍是手动。
func TestSquadTimeoutAIFillsManualMates(t *testing.T) {
	w, e, room, cl := squadSetup(t, true)
	slots := squadSlots(w, e)
	ownerCommands(w, e, "attack", 19)
	sqCmd(w, e.id, slots[0], "attack", 17, -1)
	sqPet(w, e.id, slots[0], -1, -1)
	w.Do(func() { w.turnTimeout(room) })
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("到时间应结算：%d", n)
	}
	msgs := cl.take()
	if tg, ok := actedOn(msgs, slots[0]); !ok || tg[0] != 17 {
		t.Fatalf("已下好的保留：%v %v", tg, ok)
	}
	for _, s := range slots[1:] {
		if _, ok := actedOn(msgs, s); !ok {
			t.Fatalf("到时间没下指令的队友 %d 应由 AI 出招", s)
		}
	}
	w.Do(func() {
		if !w.squadManual(e) {
			t.Fatalf("超时不改开关")
		}
		for _, m := range mates(e) {
			if m.fight.cmd != nil {
				t.Fatalf("下一回合仍等玩家")
			}
		}
		w.abandonBattle(e)
	})
}

// 本体倒下后仍能指挥手动的队友，下完才结算（不走「本体倒下后分身自动推进」）。
func TestSquadOwnerFallenStillCommands(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	w.Do(func() {
		room.b.F[0].HP = 0
		w.submitCloneCommands(room, 0)
		if room.turn != 0 {
			t.Fatalf("还在等队友的指令：%d", room.turn)
		}
		for _, m := range mates(e) {
			if m.fight.cmd != nil {
				t.Fatalf("本体倒下后手动队友仍等玩家：%s", m.name)
			}
		}
	})
	squadCommandAll(w, e, slots[:3], "guard", -1)
	if n := turnOf(w, room); n != 0 {
		t.Fatalf("还有一个队友没下，不该结算：%d", n)
	}
	squadCommandAll(w, e, slots[3:], "attack", 17)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("下完应结算：%d", n)
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 本体倒下、队友是自动的：照旧自动推进（用 armCloneAutoTurn 的计时器），不等任何人。
func TestSquadAutoOwnerFallenStillAutoTurns(t *testing.T) {
	w, e, room, _ := squadSetup(t, false)
	w.Do(func() {
		room.b.F[0].HP = 0
		for _, m := range mates(e) {
			m.fight.cmd, m.fight.petCmd = nil, nil
		}
		w.submitCloneCommands(room, 0)
		for _, m := range mates(e) {
			if m.fight.cmd == nil {
				t.Fatalf("自动队友应由 AI 填指令：%s", m.name)
			}
		}
		w.cloneAutoTurn(room)
		if room.turn != 1 {
			t.Fatalf("自动推进应结算：%d", room.turn)
		}
		w.abandonBattle(e)
	})
}

// 手动队友的人物倒下后没有指令选单：他的宠物由 AI 出招，不让回合卡住。
func TestSquadFallenMateKeepsTurnMoving(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	s := slots[0]
	w.Do(func() {
		room.b.F[s].HP = 0
		w.submitCloneCommands(room, 0)
		for _, m := range mates(e) {
			if m.fight.slot != s {
				continue
			}
			if m.fight.cmd != nil {
				t.Fatalf("倒下的人不下指令")
			}
			if m.fight.pet >= 0 && room.b.F[s+5].Alive() && m.fight.petCmd == nil {
				t.Fatalf("倒下队友的宠物应由 AI 出招")
			}
		}
	})
	// 倒下的队友不收玩家的指令
	sqCmd(w, e.id, s, "attack", 17, -1)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == s && m.fight.cmd != nil {
				t.Fatalf("倒下的队友不收指令")
			}
		}
	})
	ownerCommands(w, e, "guard", -1)
	squadCommandAll(w, e, slots[1:], "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("其余下完应结算：%d", n)
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 不是主人、开关关着、逃跑 / 捕获、位置不对：队友指令一律被拒。
func TestSquadCommandsRejected(t *testing.T) {
	// 开关关着（自动）
	w, e, room, _ := squadSetup(t, false)
	slots := squadSlots(w, e)
	var old *battle.Command
	w.Do(func() { old = mates(e)[0].fight.cmd })
	sqCmd(w, e.id, slots[0], "guard", -1, -1)
	w.Do(func() {
		if mates(e)[0].fight.cmd != old {
			t.Fatalf("开关关着时队友指令该被拒")
		}
		w.abandonBattle(e)
	})
	_ = room

	// 手动，但各种不合格的来源
	w, e, room, _ = squadSetup(t, true)
	slots = squadSlots(w, e)
	other := mateHero(t, w, "squadother", 50, 0, 0)
	sqCmd(w, other, slots[0], "guard", -1, -1) // 不是主人
	sqPet(w, other, slots[0], -1, -1)
	sqCmd(w, e.id, slots[0], "escape", -1, -1)  // 逃跑不给
	sqCmd(w, e.id, slots[0], "capture", 17, -1) // 捕获不给
	sqCmd(w, e.id, 0, "guard", -1, -1)          // 本体走 BattleCommand，不并进新消息
	sqCmd(w, e.id, 5, "guard", -1, -1)          // 宠物位置不是队友
	sqCmd(w, e.id, 12, "guard", -1, -1)         // 敌人
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.cmd != nil || m.fight.petCmd != nil {
				t.Fatalf("不合格的指令都该被拒：%s %+v", m.name, m.fight.cmd)
			}
		}
		if e.fight.cmd != nil {
			t.Fatalf("本体的指令不走新消息")
		}
		// 别的战斗里的队友不能指挥：另一个本体不在这场战斗里
		if oe := w.players[other]; oe.fight != nil {
			t.Fatalf("另一个角色不该在战斗里")
		}
		// 倒下的队友
		room.b.F[slots[1]].HP = 0
	})
	sqCmd(w, e.id, slots[1], "guard", -1, -1)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == slots[1] && m.fight.cmd != nil {
				t.Fatalf("倒下的队友不收指令")
			}
		}
		w.abandonBattle(e)
	})
}

// 开关按角色存 KV，重新登录（缓存清空）还在；没有记录的老档默认全自动。
func TestSquadSwitchPersists(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	id := mateHero(t, w, "squadkv", 100, 80, 0)
	w.Do(func() {
		e := w.players[id]
		if w.squadManual(e) {
			t.Fatalf("没有记录的老档默认全自动")
		}
		w.setSquadManual(e, true)
		e.squadManualLoaded, e.squadManualOn = false, false // 模拟重新登录：缓存清空
		if !w.squadManual(e) {
			t.Fatalf("重新登录后开关应还在")
		}
		w.setSquadManual(e, false)
		e.squadManualLoaded, e.squadManualOn = false, true
		if w.squadManual(e) {
			t.Fatalf("改回自动也要记住")
		}
	})
	// 另一个角色互不影响
	id2 := mateHero(t, w, "squadkv2", 100, 0, 0)
	w.Do(func() {
		w.setSquadManual(w.players[id], true)
		if w.squadManual(w.players[id2]) {
			t.Fatalf("开关按角色存")
		}
	})
}

// 自动让路：客户端开着自动战斗 / 快速战斗时发「本回合其余交给 AI」：队友由 AI 补上并结算，存着的开关不动、下回合仍等玩家。
func TestSquadAutoRestYieldsWithoutChangingSwitch(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	ownerCommands(w, e, "attack", 19)
	if n := turnOf(w, room); n != 0 {
		t.Fatalf("队友没下，不该结算：%d", n)
	}
	w.BattleSquadMode(e.id, false, true)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("让路后应由 AI 补上并结算：%d", n)
	}
	w.Do(func() {
		if !w.squadManual(e) {
			t.Fatalf("让路不改存着的开关")
		}
		for _, m := range mates(e) {
			if m.fight.cmd != nil {
				t.Fatalf("下回合仍等玩家（客户端会再让路）")
			}
		}
	})
	// 本体先让路、后下指令也一样结算
	w.BattleSquadMode(e.id, false, true)
	ownerCommands(w, e, "attack", 19)
	if n := turnOf(w, room); n != 2 {
		t.Fatalf("先让路后下指令也该结算：%d", n)
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 本体离开战斗：手动队友一起退场，不会卡住战斗。
func TestSquadOwnerLeavesNoStall(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	w.Do(func() {
		w.abandonBattle(e)
		if len(room.members) != 0 {
			t.Fatalf("本体离开后队友一起退场：%d", len(room.members))
		}
		for _, m := range mates(e) {
			if m.fight != nil {
				t.Fatalf("队友应已离开战斗")
			}
		}
	})
}

// 带着队友进战斗，本体收到队友资料（只有装备与宠物，没有背包），开关默认全自动；没带队友的战斗什么也不多送。
func TestSquadInfoSentToOwner(t *testing.T) {
	w, e, _, cl := squadSetup(t, false)
	w.Do(func() {
		w.sendBattleSquad(e)
	})
	sq, ok := find[*proto.BattleSquad](cl.take())
	if !ok {
		t.Fatalf("带着队友应收到 BattleSquad")
	}
	if sq.Manual || len(sq.Units) != 4 {
		t.Fatalf("默认自动、4 个队友：%+v", sq)
	}
	for _, u := range sq.Units {
		for _, it := range u.Items {
			if it.Slot >= data.EquipSlots {
				t.Fatalf("队友资料里不该有背包：%s %d", u.Name, it.Slot)
			}
		}
		if len(u.Pets) == 0 {
			t.Fatalf("队友的宠物应在资料里：%s", u.Name)
		}
	}
	w.Do(func() { w.abandonBattle(e) })

	// 没带队友
	w2, _, g := setup(t)
	w2.PrivateServer = true
	id := mateHero(t, w2, "squadsolo", 100, 80, 0)
	ene := petEnemy(t, g, 1)
	var cl2 *fakeClient
	w2.Do(func() {
		e2 := w2.players[id]
		cl2 = e2.client.(*fakeClient)
		f := enemyFighter(w2, ene, 5, 15)
		w2.startBattleWith(e2, []*battle.Fighter{f}, nil, func(string, []*entity) {})
		if _, ok := find[*proto.BattleSquad](cl2.take()); ok {
			t.Fatalf("没带队友不该送 BattleSquad")
		}
		w2.abandonBattle(e2)
	})
}
