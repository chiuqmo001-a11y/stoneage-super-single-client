package world

import (
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 人物倒下的新规则（用户定，2026-11-30）：没组队就战败结束；组队的留在场上，宠物每回合自己随机行动。

// fallenSetup 开一场带宠物的战斗：enemyHP 是敌人的血，partySize > 0 时先建这么多分身；回传房间与本体。
func fallenSetup(t *testing.T, name string, enemyHP, partySize int) (*World, int, *fakeClient, *battleRoom) {
	t.Helper()
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, cl := petOwner(t, w, db, name, 30, 60)
	id := int(c.ID)
	slot := givePet(t, w, id, ene, 5)
	var room *battleRoom
	w.Do(func() {
		e := w.players[id]
		e.pets.Battle = slot
		if partySize > 0 {
			w.cloneAdd(e, partySize)
		}
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics, f.HP, f.MaxHP = "gu:1", enemyHP, enemyHP
		f.Atk, f.FixAtk = 0, 0
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room = e.fight.room
		if e.fight.pet != slot {
			t.Fatal("宠物应出战")
		}
	})
	cl.take()
	return w, id, cl, room
}

// 没组队：人物一倒下，这一回合演完战斗就按战败结束，宠物还站着也一样；不会再等玩家的任何指令。
func TestFallenNoPartyEndsAsLoss(t *testing.T) {
	w, id, cl, room := fallenSetup(t, "fallsolo", 1_000_000_000, 0)
	w.Do(func() {
		e := w.players[id]
		if len(room.members) != 1 {
			t.Fatalf("没组队应只有本人：%d", len(room.members))
		}
		e.fight.b.F[e.fight.slot].HP = 0 // 人物倒下，宠物还站着
		if !e.fight.b.F[e.fight.slot+5].Alive() {
			t.Fatal("宠物应还站着")
		}
		w.resolveTurn(room)
		if e.fight != nil || len(room.members) != 0 {
			t.Fatal("没组队人物倒下，这一回合演完战斗应战败结束")
		}
		if e.char.HP != 1 {
			t.Fatalf("战败的人物回到 HP 1：%d", e.char.HP)
		}
	})
	msgs := cl.take()
	if _, ok := find[*proto.BattleTurn](msgs); !ok {
		t.Fatal("这一回合还是要演完（先送 BattleTurn）")
	}
	end, ok := find[*proto.BattleEnd](msgs)
	if !ok || end.Result != "lose" {
		t.Fatalf("应以战败收场：%+v ok=%v", end, ok)
	}
}

// 没组队、人物是在回合里被打倒的：照常走完这一回合再战败，不会卡住也不会让宠物继续打。
func TestFallenNoPartyKilledInTurn(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, cl := petOwner(t, w, db, "fallkill", 30, 60)
	id := int(c.ID)
	slot := givePet(t, w, id, ene, 5)
	w.Do(func() {
		e := w.players[id]
		e.pets.Battle = slot
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics, f.HP, f.MaxHP = "at:1;2;1", 1_000_000_000, 1_000_000_000 // 只打人物
		f.Atk, f.FixAtk = 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		e.fight.b.F[e.fight.slot].HP = 1
	})
	cl.take()
	var end *proto.BattleEnd
	for turn := 0; turn < 40 && end == nil; turn++ {
		w.BattleCommand(id, "guard", -1, -1)
		w.BattlePetCommand(id, -1, -1)
		w.Do(func() {
			if e := w.players[id]; e != nil && e.fight != nil && e.fight.humanFallen() {
				t.Fatal("人物倒下后战斗不该继续（没组队）")
			}
		})
		if m, ok := find[*proto.BattleEnd](cl.take()); ok {
			end = m
		}
	}
	if end == nil || end.Result != "lose" {
		t.Fatalf("人物被打倒后应战败收场：%+v", end)
	}
}

// 组队（分身队）：人物倒下后留在场上，不再收到指令；宠物每回合自己行动；不用等任何指令战斗就能往下走。
func TestFallenPartyPetActsAlone(t *testing.T) {
	w, id, cl, room := fallenSetup(t, "fallparty", 1_000_000_000, 2)
	var petSlot int
	w.Do(func() {
		e := w.players[id]
		petSlot = e.fight.slot + 5
		if len(room.members) != 3 {
			t.Fatalf("本体 + 2 分身：%d", len(room.members))
		}
		e.fight.b.F[e.fight.slot].HP = 0 // 人物倒下，宠物与分身还站着
		w.resolveTurn(room)
		if e.fight == nil || len(room.members) != 3 {
			t.Fatal("组队时人物倒下后应留在战斗里")
		}
		if e.fight.petCmd == nil {
			t.Fatal("下一回合宠物的指令应已自己选好")
		}
	})
	cl.take()
	// 玩家的指令一律收不下（人物与宠物都不收）
	w.BattleCommand(id, "attack", battle.EnemySlot(0), -1)
	w.BattlePetCommand(id, 0, battle.EnemySlot(0))
	petActs := 0
	for i := 0; i < 12; i++ {
		w.Do(func() {
			e := w.players[id]
			if e.fight.cmd != nil {
				t.Fatal("倒下的人物不该有指令")
			}
			turn := room.turn
			w.tryResolve(room) // 不用玩家下任何指令就该结算
			if room.turn != turn+1 {
				t.Fatalf("不该再等玩家的指令：turn %d → %d", turn, room.turn)
			}
		})
		if bt, ok := find[*proto.BattleTurn](cl.take()); ok {
			for _, ev := range bt.Events {
				if ev.Actor == petSlot {
					petActs++
				}
			}
		}
	}
	if petActs == 0 {
		t.Fatal("宠物应每回合自己行动")
	}
	w.Do(func() {
		if w.players[id].fight == nil {
			t.Fatal("战斗应还在继续")
		}
	})
}

// 组队：队友打赢照常结算（人物倒下的人得不到经验，战斗按赢结束）。
func TestFallenPartyWin(t *testing.T) {
	w, id, cl, room := fallenSetup(t, "fallwin", 1_000_000_000, 2)
	w.Do(func() {
		e := w.players[id]
		e.fight.b.F[e.fight.slot].HP = 0
		w.resolveTurn(room)
		w.tryResolve(room)
		for _, f := range room.b.F[battle.SideOffset : battle.SideOffset+battle.SideOffset] {
			if f != nil && f.Alive() {
				f.HP = 1 // 敌人只剩一口气，队友一回合内收拾掉
			}
		}
	})
	cl.take()
	var end *proto.BattleEnd
	for i := 0; i < 20 && end == nil; i++ {
		w.Do(func() {
			if room.members != nil && len(room.members) > 0 {
				w.cloneAutoTurn(room)
			}
		})
		if m, ok := find[*proto.BattleEnd](cl.take()); ok {
			end = m
		}
	}
	if end == nil || end.Result != "win" {
		t.Fatalf("队友打赢应以胜利收场：%+v", end)
	}
	if end.Exp != 0 {
		t.Fatalf("倒下的人物拿不到经验：%d", end.Exp)
	}
	w.Do(func() {
		if w.players[id].fight != nil {
			t.Fatal("战斗应已结束")
		}
	})
}

// 组队：队友的人物也都倒下，这一方就全灭了，宠物还站着也算战败。
func TestFallenPartyLose(t *testing.T) {
	w, id, cl, room := fallenSetup(t, "falllose", 1_000_000_000, 2)
	w.Do(func() {
		e := w.players[id]
		e.fight.b.F[e.fight.slot].HP = 0
		w.resolveTurn(room)
		if e.fight == nil {
			t.Fatal("还有分身站着，战斗应继续")
		}
		for _, m := range room.members {
			if m.isClone {
				room.b.F[m.fight.slot].HP = 0 // 分身的人物也倒下（宠物还站着）
			}
		}
		w.tryResolve(room)
		if e.fight != nil || len(room.members) != 0 {
			t.Fatal("这一方人物全倒下，战斗应战败结束")
		}
	})
	end, ok := find[*proto.BattleEnd](cl.take())
	if !ok || end.Result != "lose" {
		t.Fatalf("应以战败收场：%+v ok=%v", end, ok)
	}
}

// 没倒下的人不受影响：人物站着时照常等他的指令与宠物的指令。
func TestAliveOwnerStillCommands(t *testing.T) {
	w, id, cl, room := fallenSetup(t, "fallalive", 1_000_000_000, 0)
	w.BattleCommand(id, "attack", battle.EnemySlot(0), -1)
	w.Do(func() {
		if room.turn != 0 {
			t.Fatal("宠物的指令还没到，不该结算")
		}
	})
	w.BattlePetCommand(id, 0, battle.EnemySlot(0))
	w.Do(func() {
		if room.turn != 1 {
			t.Fatal("人宠都下了指令就该结算")
		}
	})
	cl.take()
}

// 随机行动的挑法：技能只在能用的里面挑（不挑待机、按行列选目标的），目标合法、不打自己人。
func TestRandomPetCommandLegal(t *testing.T) {
	w, id, _, room := fallenSetup(t, "fallrand", 1_000_000_000, 2)
	w.Do(func() {
		e := w.players[id]
		b := room.b
		pf := b.F[e.fight.slot+5]
		mk := func(name string, field, target int) *data.Skill {
			return &data.Skill{Name: name, Func: "PETSKILL_X", Field: field, Target: target}
		}
		pf.Skills = [7]*data.Skill{
			mk("自己", 1, data.MagicTargetMyself), mk("无目标", 1, data.MagicTargetNone), mk("我方全体", 1, data.MagicTargetAllMySide),
			mk("对方全体", 1, data.MagicTargetAllOtherSide), mk("别人", 0, data.MagicTargetOther), mk("别人不含自己", 1, data.MagicTargetOtherWithoutMyself),
			mk("地图专用", 2, data.MagicTargetOther),
		}
		seen := map[string]bool{}
		for i := 0; i < 400; i++ {
			c := w.randomPetCommand(b, pf)
			if c.Kind != battle.Attack || c.Skill == nil {
				t.Fatalf("应挑出一个技能：%+v", c)
			}
			seen[c.Skill.Name] = true
			switch c.Skill.Target {
			case data.MagicTargetMyself, data.MagicTargetNone, data.MagicTargetAllMySide:
				if c.Target != pf.Slot {
					t.Fatalf("%s 的目标应是宠物自己：%d", c.Skill.Name, c.Target)
				}
			default:
				if c.Target < battle.SideOffset || !b.F[c.Target].Alive() {
					t.Fatalf("%s 的目标应是站着的敌人：%d", c.Skill.Name, c.Target)
				}
			}
		}
		if seen["地图专用"] {
			t.Fatal("地图专用的技能战斗里不能用")
		}
		if len(seen) != 6 {
			t.Fatalf("六个能用的技能都该被挑到过：%v", seen)
		}
		// 只剩待机与按行列选目标的技能（都不挑）、或根本没有技能：普通攻击；敌人都倒了就什么也不做
		pf.Skills = [7]*data.Skill{mk("整排", 1, data.MagicTargetOneRow), mk("全排", 1, data.MagicTargetAllRows),
			{Name: "待机", Func: "PETSKILL_None", Field: 1, Target: data.MagicTargetNone}}
		if c := w.randomPetCommand(b, pf); c.Kind != battle.Attack || c.Skill != nil || c.Target < battle.SideOffset {
			t.Fatalf("挑不出技能应普通攻击：%+v", c)
		}
		pf.Skills = [7]*data.Skill{}
		if c := w.randomPetCommand(b, pf); c.Kind != battle.Attack || c.Skill != nil || c.Target < battle.SideOffset {
			t.Fatalf("没技能应普通攻击：%+v", c)
		}
		b.F[battle.SideOffset].HP = 0
		if c := w.randomPetCommand(b, pf); c.Kind != battle.None {
			t.Fatalf("没有敌人应什么也不做：%+v", c)
		}
	})
}

// 敌我对称规则 1：任意一方所有人物倒下 / 被击飞后，即使宠物仍然活着，战斗也立即结束，不再多打一轮残留宠物。
func TestAllHumansDownEndsImmediatelyEvenWithPetsAlive(t *testing.T) {
	for _, foeDown := range []bool{true, false} {
		w, _, _ := setup(t)
		e, _ := vsHero(t, w, map[bool]string{true: "endfoe", false: "endour"}[foeDown])
		room, ended := vsBegin(t, w, e, 1, vsDefaultTeam(2, 0.5)) // 我方 2 人（本体+1分身）vs 敌方 2 人
		w.Do(func() {
			bulk(room, 0)
			bulk(room, 1)
			base := 0
			if foeDown {
				base = battle.SideOffset
			}
			// 第 1 名人物普通倒下，第 2 名人物被击飞（Flown），但双方宠物全部满血存活
			room.b.F[base].HP = 0
			room.b.F[base+1].HP = 0
			room.b.F[base+1].Flown = true
			if !room.b.F[base+5].Alive() || !room.b.F[base+6].Alive() {
				t.Fatal("该方宠物应仍存活")
			}
			if over, win := room.b.Over(); !over || (foeDown && win != 0) || (!foeDown && win != 1) {
				t.Fatalf("人物全灭后 Over 应立即判胜负（不需清宠）：foeDown=%v over=%v win=%d", foeDown, over, win)
			}
			w.resolveTurn(room)
			want := "lose"
			if foeDown {
				want = "win"
			}
			if ended.calls != 1 || ended.result != want || e.fight != nil {
				t.Fatalf("全灭人物后应立刻以 %s 结束（无多余打宠回合）：calls=%d res=%q fight=%v", want, ended.calls, ended.result, e.fight != nil)
			}
		})
	}
}

// 敌我对称规则 2：己方或敌方有队友存活、但某名角色倒下时，该角色存活的宠物进入不受控随机行动（不再受玩家或 AI 控制）。
func TestFallenOwnerPetUncontrolledBothSides(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "sympet")
	room, _ := vsBegin(t, w, e, 2, vsDefaultTeam(2, 0.6))
	w.Do(func() {
		// 让我方 1 号分身（slot 1）与敌方 1 号对手（slot 10）倒下，其余队友活着，两者宠物仍存活
		room.b.F[1].HP = 0
		room.b.F[10].HP = 0
		var mate, foe *entity
		for _, m := range room.members {
			if m.fight.slot == 1 {
				mate = m
			} else if m.fight.slot == 10 {
				foe = m
			}
		}
		if mate == nil || foe == nil {
			t.Fatal("应找到倒下的分身与对手")
		}
		// 清空 petCmd，跑 submitFallenPetCommands：敌我两方倒下主人的宠物都应立刻由系统随机填好
		mate.fight.petCmd = nil
		foe.fight.petCmd = nil
		w.submitFallenPetCommands(room)
		if mate.fight.petCmd == nil {
			t.Fatal("我方倒下分身的活宠应由 submitFallenPetCommands 随机自主行动")
		}
		if foe.fight.petCmd == nil {
			t.Fatal("敌方倒下队员的活宠也应由 submitFallenPetCommands 随机自主行动（敌我对称）")
		}
		// 并且本体倒下时 BattlePetCommand 仍被拒收
		room.b.F[0].HP = 0
		e.fight.petCmd = nil
	})
	w.BattlePetCommand(e.id, 0, battle.SideOffset)
	w.Do(func() {
		if e.fight.petCmd != nil {
			t.Fatal("本体倒下后宠物不受控制，不应接收玩家宠物指令")
		}
		w.abandonBattle(e)
	})
}
