package world

import (
	"strings"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 审查后补的手动指挥测试（2026-12-02）：各开战入口、决斗、让路幂等与节奏、争道具两个方向、队友换宠、回合号、单机限定、60 分钟。

// sqCmd / sqPet 替队友下指令，带上服务端现在的回合号（客户端的做法）。
func sqCmd(w *World, charID, slot int, kind string, target, item int) {
	w.BattleSquadCmd(charID, slot, squadNow(w, charID), kind, target, item)
}

func sqPet(w *World, charID, slot, skill, target int) {
	w.BattleSquadPetCmd(charID, slot, squadNow(w, charID), skill, target)
}

func squadNow(w *World, charID int) (n int) {
	w.Do(func() {
		if e := w.players[charID]; e != nil && e.fight != nil {
			n = e.fight.room.turn
		}
	})
	return
}

func msgText(cl *fakeClient) string { return fmtMsgs(cl.take()) }

// entrySetup 用不同的开战入口带 4 个陪打队友打一场：遇敌（没有 onEnd）、NPC / 头目 / 悬赏 / 塔（有 onEnd 和 npc）、庄园（startBattleWithAllies）。
func entrySetup(t *testing.T, manual bool, entry string) (w *World, e *entity, room *battleRoom, cl *fakeClient) {
	t.Helper()
	w, _, g := setup(t)
	w.PrivateServer = true
	id := mateHero(t, w, "squadentry", 100, 80, 0)
	ene := petEnemy(t, g, 1)
	w.Do(func() {
		e = w.players[id]
		cl = e.client.(*fakeClient)
		e.char.MP = 100
		e.pets.Battle = -1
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
		done := func(string, []*entity) {}
		switch entry {
		case "encounter":
			w.startBattleWith(e, enemies, nil, nil)
		case "event":
			w.startBattleWith(e, enemies, nil, done)
		case "allies":
			w.startBattleWithAllies(e, []*entity{}, enemies, nil, done)
		}
		room = e.fight.room
		cl.take()
	})
	return
}

// 每种开战入口：手动关着时流程和原来一样（队友 AI 填好，本体下完就结算）；手动开着时队友等玩家，让路后不会卡。
// 查过的入口：startBattle（遇敌、GM /encount）、startBattleWith（NPC 头目、悬赏讨伐、切磋场 / 模拟 PK、试炼塔 / 纪元试炼、野外切磋）、
// startBattleWithAllies（庄园踢馆 / 守馆）、startDuel（决斗，见下一条）；rescue.go 的求救加入只加本体、不带队友。
func TestSquadEveryBattleEntry(t *testing.T) {
	for _, entry := range []string{"encounter", "event", "allies"} {
		// 关着
		w, e, room, _ := entrySetup(t, false, entry)
		t0 := turnOf(w, room)
		ownerCommands(w, e, "guard", -1)
		if n := turnOf(w, room); n != t0+1 {
			t.Fatalf("%s 手动关着：下完本体就该结算：%d → %d", entry, t0, n)
		}
		w.Do(func() { w.abandonBattle(e) })
		// 开着
		w, e, room, _ = entrySetup(t, true, entry)
		t0 = turnOf(w, room)
		ownerCommands(w, e, "guard", -1)
		if n := turnOf(w, room); n != t0 {
			t.Fatalf("%s 手动开着：队友还没下，不该结算：%d → %d", entry, t0, n)
		}
		w.BattleSquadMode(e.id, false, true) // 客户端开着自动战斗：让路
		if n := turnOf(w, room); n != t0+1 {
			t.Fatalf("%s 手动开着、让路后不卡：%d → %d", entry, t0, n)
		}
		w.Do(func() { w.abandonBattle(e) })
	}
}

// 决斗：带着队友进 room.pvp 也一样。开战时送队友资料，手动关着队友照 AI，开着队友等玩家，让路 / 超时不卡。
func TestSquadDuel(t *testing.T) {
	for _, manual := range []bool{false, true} {
		w, db, _ := setup(t)
		w.PrivateServer = true
		ida := mateHero(t, w, "duela", 100, 80, 0)
		cb, clb := petOwner(t, w, db, "duelb", 10, 60)
		b := int(cb.ID)
		var ea *entity
		var cla *fakeClient
		w.Do(func() {
			ea = w.players[ida]
			cla = ea.client.(*fakeClient)
			ea.pets.Battle = -1
			w.cloneAdd(ea, partyMax-1)
			if manual {
				w.setSquadManual(ea, true)
			}
			eb := w.players[b]
			eb.x, eb.y = ea.x+MOVE[ea.dir][0], ea.y+MOVE[ea.dir][1]
			eb.pets.Battle = -1
		})
		w.SetFlags(b, fsParty|fsDuel)
		cla.take()
		clb.take()
		w.Duel(ida)
		var room *battleRoom
		w.Do(func() {
			if ea.fight == nil || !ea.fight.room.pvp {
				t.Fatalf("应开打决斗")
			}
			room = ea.fight.room
			f := room.b.F[battle.SideOffset] // 对手血厚一些，一队 AI 队友一回合打不倒，决斗才能继续到超时那一步
			f.HP, f.MaxHP = 10_000_000, 10_000_000
		})
		sq, got := find[*proto.BattleSquad](cla.take())
		if !got || sq.Manual != manual || len(sq.Units) != 4 {
			t.Fatalf("决斗开战应送队友资料（手动=%v）：%+v %v", manual, sq, got)
		}
		w.Do(func() {
			for _, m := range mates(ea) {
				if manual && m.fight.cmd != nil {
					t.Fatalf("决斗里手动队友不该被 AI 填指令")
				}
				if !manual && m.fight.cmd == nil {
					t.Fatalf("决斗里全自动队友开战就该有 AI 指令")
				}
			}
		})
		ownerCommands(w, ea, "guard", -1)
		w.BattleCommand(b, "guard", -1, -1)
		if manual {
			if n := turnOf(w, room); n != 0 {
				t.Fatalf("决斗手动：队友没下，不该结算：%d", n)
			}
			w.BattleSquadMode(ida, false, true) // 让路
		}
		if n := turnOf(w, room); n != 1 {
			t.Fatalf("决斗（手动=%v）应结算一回合：%d", manual, n)
		}
		var over bool
		w.Do(func() { over = len(room.members) == 0 })
		if over { // 九级的对手被一队 100 级的 AI 队友一回合打倒了：决斗结束，不卡就行
			continue
		}
		w.Do(func() {
			if manual { // 下一回合手动队友仍等玩家，到时间由 AI 补
				for _, m := range mates(ea) {
					if m.fight.cmd != nil {
						t.Fatalf("下一回合仍等玩家")
					}
				}
			}
		})
		ownerCommands(w, ea, "guard", -1)
		w.BattleCommand(b, "guard", -1, -1)
		if !manual {
			if n := turnOf(w, room); n != 2 { // 全自动：本体和对手下完就结算
				t.Fatalf("决斗全自动下完应结算：%d", n)
			}
			w.Do(func() { w.endBattle(room, 0) })
			continue
		}
		w.Do(func() { w.turnTimeout(room) })
		if n := turnOf(w, room); n != 2 {
			t.Fatalf("决斗到时间应由 AI 补队友并结算（手动=%v）：%d members=%d", manual, n, len(room.members))
		}
		w.Do(func() { w.endBattle(room, 0) })
	}
}

// 让路对「这一回合」幂等；本体倒下时让路不立刻结算，走原来的自动推进（计时器），一回合发几条也只做一次。
func TestSquadAutoRestIdempotentAndPaced(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	w.Do(func() {
		room.b.F[0].HP = 0
		w.submitCloneCommands(room, 0)
	})
	for i := 0; i < 3; i++ {
		w.BattleSquadMode(e.id, false, true)
	}
	w.Do(func() {
		if room.turn != 0 {
			t.Fatalf("本体倒下时让路不该立刻结算（要走自动推进的节奏）：%d", room.turn)
		}
		if !e.fight.squadYield {
			t.Fatalf("应记下这回合让路了")
		}
		if room.timer == nil {
			t.Fatalf("应排上自动推进的计时器")
		}
		for _, m := range mates(e) {
			if m.fight.cmd == nil {
				t.Fatalf("让路后队友该有 AI 指令")
			}
		}
		w.cloneAutoTurn(room) // 计时器到了
		if room.turn != 1 {
			t.Fatalf("自动推进一回合：%d", room.turn)
		}
		if e.fight.squadYield {
			t.Fatalf("结算后让路标记复位")
		}
		w.abandonBattle(e)
	})
	// 本体活着：同一回合多发几条让路，只结算一次
	w, e, room, _ = squadSetup(t, true)
	ownerCommands(w, e, "guard", -1)
	w.BattleSquadMode(e.id, false, true)
	w.BattleSquadMode(e.id, false, true)
	w.BattleSquadMode(e.id, false, true)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("多发让路只结算一回合：%d", n)
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 争最后一件道具：队友先占、本体后选 —— 本体优先，队友的指令作废、回到待选，说一句；
// 本体先选、队友后选 —— 队友被拒、说一句，原来的指令不动。两件时两人都能用。
func TestSquadItemContest(t *testing.T) {
	setup1 := func(pile int) (w *World, e *entity, room *battleRoom, cl *fakeClient, slot int, slots []int) {
		w, e, room, cl = squadSetup(t, true)
		var def *data.ItemDef
		for _, d := range w.game.Items {
			if d.Name == "阿布的水" && d.UseFunc == "ITEM_useRecovery" {
				def = d
			}
		}
		if def == nil {
			t.Skip("没有阿布的水")
		}
		w.Do(func() {
			it := w.newItem(def)
			it.Pile = pile
			slot = w.addItem(e.inv, it)
			w.sendInventory(e)
		})
		slots = squadSlots(w, e)
		cl.take()
		return
	}
	mateCmd := func(w *World, e *entity, s int) (c *battle.Command) {
		w.Do(func() {
			for _, m := range mates(e) {
				if m.fight.slot == s {
					c = m.fight.cmd
				}
			}
		})
		return
	}
	// 队友先、本体后
	w, e, room, cl, slot, slots := setup1(1)
	sqCmd(w, e.id, slots[0], "item", slots[0], slot)
	if c := mateCmd(w, e, slots[0]); c == nil || c.Kind != battle.UseItem {
		t.Fatalf("队友先占到最后一件")
	}
	w.BattleCommand(e.id, "item", 0, slot)
	if c := mateCmd(w, e, slots[0]); c != nil {
		t.Fatalf("本体选了同一件：队友的指令应作废回到待选：%+v", c)
	}
	if txt := msgText(cl); !strings.Contains(txt, "作废") {
		t.Fatalf("应有一句提示：%s", txt)
	}
	w.Do(func() {
		if c := e.fight.cmd; c == nil || c.Kind != battle.UseItem || c.ItemSlot != slot {
			t.Fatalf("本体的道具指令要保住：%+v", c)
		}
	})
	// 作废的队友重新下指令后才结算，道具只用掉一件
	sqPet(w, e.id, slots[0], -1, -1)
	sqCmd(w, e.id, slots[0], "guard", -1, -1)
	if n := turnOf(w, room); n != 0 {
		t.Fatalf("还有队友没下：%d", n)
	}
	squadCommandAll(w, e, slots[1:], "guard", -1)
	w.Do(func() { w.abandonBattle(e) })

	// 本体先、队友后
	w, e, room, cl, slot, slots = setup1(1)
	w.BattleCommand(e.id, "item", 0, slot)
	sqCmd(w, e.id, slots[0], "item", slots[0], slot)
	if c := mateCmd(w, e, slots[0]); c != nil {
		t.Fatalf("最后一件被本体选了，队友后选应被拒（指令不变）：%+v", c)
	}
	if txt := msgText(cl); !strings.Contains(txt, "已被别人选了") {
		t.Fatalf("被拒要有提示：%s", txt)
	}
	w.Do(func() { w.abandonBattle(e) })

	// 两件：都能用
	w, e, room, _, slot, slots = setup1(2)
	w.BattleCommand(e.id, "item", 0, slot)
	sqCmd(w, e.id, slots[0], "item", slots[0], slot)
	if c := mateCmd(w, e, slots[0]); c == nil || c.Kind != battle.UseItem {
		t.Fatalf("两件时队友也能用")
	}
	sqCmd(w, e.id, slots[1], "item", slots[1], slot)
	if c := mateCmd(w, e, slots[1]); c != nil {
		t.Fatalf("第三个人没有了：应被拒")
	}
	_ = room
	w.Do(func() { w.abandonBattle(e) })
}

// 队友换宠：叫出他自己宠物栏里指定的那一只。
func TestSquadMateSwapsPet(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	s := slots[0]
	var m *entity
	spare := -1
	w.Do(func() {
		for _, x := range mates(e) {
			if x.fight.slot == s {
				m = x
			}
		}
		for i, p := range m.pets.Pets {
			if p != nil && i != m.pets.Battle && i != m.pets.Ride && p.HP > 0 {
				spare = i
				break
			}
		}
	})
	if spare < 0 {
		t.Skip("队友没有备用宠")
	}
	ownerCommands(w, e, "guard", -1)
	sqCmd(w, e.id, s, "pet", -1, spare)
	sqPet(w, e.id, s, -1, -1)
	squadCommandAll(w, e, slots[1:], "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("应已结算：%d", n)
	}
	w.Do(func() {
		if m.pets.Battle != spare || m.fight.pet != spare {
			t.Fatalf("队友该换上第 %d 格的宠物：battle=%d pet=%d", spare, m.pets.Battle, m.fight.pet)
		}
		w.abandonBattle(e)
	})
}

// 指令带回合号：对不上的丢弃（上一回合晚到的不落进这一回合）。
func TestSquadTurnNumber(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	slots := squadSlots(w, e)
	w.BattleSquadCmd(e.id, slots[0], 7, "guard", -1, -1)
	w.BattleSquadPetCmd(e.id, slots[0], 7, -1, -1)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.cmd != nil || m.fight.petCmd != nil {
				t.Fatalf("回合号对不上该丢弃")
			}
		}
	})
	ownerCommands(w, e, "guard", -1)
	squadCommandAll(w, e, slots, "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("回合号对上的正常收：%d", n)
	}
	w.BattleSquadCmd(e.id, slots[0], 0, "guard", -1, -1) // 上一回合（0）晚到
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.cmd != nil {
				t.Fatalf("上一回合晚到的指令不该落进这一回合")
			}
		}
		w.abandonBattle(e)
	})
}

// 只在单机世界生效：不是单机（PrivateServer 关着）时开关恒为全自动、不读 KV、不收队友指令、不送队友资料。
func TestSquadOnlyInPrivateServer(t *testing.T) {
	w, e, room, cl := squadSetup(t, true)
	slots := squadSlots(w, e)
	w.Do(func() { w.PrivateServer = false })
	w.Do(func() {
		if w.squadManual(e) {
			t.Fatalf("非单机恒为全自动")
		}
		w.sendBattleSquad(e)
	})
	if _, ok := find[*proto.BattleSquad](cl.take()); ok {
		t.Fatalf("非单机不送队友资料")
	}
	sqCmd(w, e.id, slots[0], "guard", -1, -1)
	w.BattleSquadMode(e.id, true, false)
	w.Do(func() {
		for _, m := range mates(e) {
			if m.fight.slot == slots[0] && m.fight.cmd != nil {
				t.Fatalf("非单机不收队友指令")
			}
		}
		_ = room
		w.PrivateServer = true
		w.abandonBattle(e)
	})
}

// 战斗满 60 分钟：到时间先由 AI 补上没下指令的手动队友，再照原来的流程处理，不把他们当成没指令请出战斗。
func TestSquadTimeLimitFillsBeforeKick(t *testing.T) {
	w, e, room, _ := squadSetup(t, true)
	ownerCommands(w, e, "guard", -1)
	w.Do(func() {
		room.started = w.now().Add(-61 * time.Minute)
		w.turnTimeout(room)
		if room.turn != 1 {
			t.Fatalf("应结算：%d", room.turn)
		}
		if len(room.members) != 5 {
			t.Fatalf("手动队友不该被当成没指令踢出战斗：%d", len(room.members))
		}
		for _, m := range mates(e) {
			if m.fight == nil {
				t.Fatalf("队友 %s 被请出战斗了", m.name)
			}
		}
		w.abandonBattle(e)
	})
}
