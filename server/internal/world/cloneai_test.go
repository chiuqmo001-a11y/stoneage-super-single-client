package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 陪打升级（cloneai.go）的单测：奶妈抬血线、补气、集火记忆与默认锁主将、双奶分工与配点、净化。

// aiBossSetup 建一个带 4 分身（输出、输出、奶妈、奶妈）的本体，身上装真．灵力铠（恩惠 Lv5，全体恢复）：
// boss 为 true 是头目战配置（preset boss）加 NPC 开的战斗，false 是刷怪配置加普通遇敌。
func aiBossSetup(t *testing.T, boss bool) (w *World, e *entity, room *battleRoom, enemies []*battle.Fighter) {
	t.Helper()
	return aiSetup(t, boss, boss)
}

// aiSetup：bossMode 是玩家选的配置（头目战配置 / 刷怪配置，本体的 cloneBossMode），npcFight 是这场战斗是不是 NPC 开的（battleRoom.npc）。
// 两者互相独立（用户 2026-12-01 定：看玩家选的预设，不看战斗是谁开的）。
func aiSetup(t *testing.T, bossMode, npcFight bool) (w *World, e *entity, room *battleRoom, enemies []*battle.Fighter) {
	t.Helper()
	boss := npcFight
	w, _, g := setup(t)
	id := mateHero(t, w, "aiboss", 100, 80, 0)
	if g.Items[1292] == nil {
		t.Skip("没有真．灵力铠")
	}
	equipMagicItem(w, id, g.Items[1292])
	ene := petEnemy(t, g, 1)
	var npc *entity
	if boss {
		npc = findNPC(t, w, "NPCEnemy", "event69_13.arg")
	}
	w.Do(func() {
		e = w.players[id]
		e.char.MP = 100
		w.cloneAdd(e, partyMax-1)
		e.cloneBossMode = bossMode
		w.cloneSetRole(e, "all", "dps")
		w.cloneSetRole(e, "3", "healer")
		w.cloneSetRole(e, "4", "healer")
		for i, slot := range []int{19, 17, 15} {
			f := enemyFighter(w, ene, 20+i*10, slot) // 19 号最弱，15 号等级最高
			f.Tactics, f.HP, f.MaxHP = "gu:1", 100000+i, 100000+i
			enemies = append(enemies, f)
		}
		w.startBattleWith(e, enemies, npc, func(string, []*entity) {}) // 有 onEnd 就不会偷袭
		room = e.fight.room
	})
	return
}

func aiClear(room *battleRoom) {
	for _, m := range room.members {
		if m.isClone {
			m.fight.cmd, m.fight.petCmd = nil, nil
		}
	}
}

// 奶妈抬血线：头目战里两个单位血 < 80%（都没到 65%）就放全体恢复；普通野战要到 55% 才放，75% 时照常去砍。
func TestCloneHealerThresholdBossVsField(t *testing.T) {
	for _, boss := range []bool{true, false} {
		w, e, room, _ := aiBossSetup(t, boss)
		w.Do(func() {
			// 第 2 回合起（第一回合慢奶会开场兜底），本方两个单位 75%
			room.turn = 1
			for _, slot := range []int{0, 1} {
				f := room.b.F[slot]
				f.HP = f.MaxHP * 75 / 100
			}
			aiClear(room)
			w.submitCloneCommands(room, 0)
			fast := e.party.slots[3]
			c := fast.fight.cmd
			if boss {
				if c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Recovery" || c.Target < 20 {
					t.Fatalf("头目战 2 个单位 75 成应放全体恢复：%+v", c)
				}
			} else if c == nil || c.Kind != battle.Attack {
				t.Fatalf("野战 75 成不到 55 成线，奶妈应照常攻击：%+v", c)
			}
			// 慢奶：更快的奶妈已放全体恩惠时，人人都在 45% 以上就不再重复放
			if boss {
				if c2 := e.party.slots[4].fight.cmd; c2 == nil || c2.Kind != battle.Attack {
					t.Fatalf("已有快奶放了全体恢复，慢奶（没人 < 45%%）应去合击：%+v", c2)
				}
			}
			w.abandonBattle(e)
		})
	}
}

// 双奶：头目战第一回合全队满血，慢奶（第 2 个奶妈）预先放全体恢复兜住精灵王的先手群法，快奶去合击；
// 已有快奶放了全体恢复时，有人 < 45% 慢奶才补。配点：第 1 个奶妈血敏、第 2 个血防。
func TestCloneTwoHealersOpenerAndStyles(t *testing.T) {
	w, e, room, _ := aiBossSetup(t, true)
	w.Do(func() {
		fast, slow := e.party.slots[3], e.party.slots[4]
		if room.turn != 0 {
			t.Fatalf("应是第一回合")
		}
		if c := fast.fight.cmd; c == nil || c.Kind != battle.Attack {
			t.Fatalf("第一回合全队满血：快奶应去合击：%+v", c)
		}
		if c := slow.fight.cmd; c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Recovery" || c.Target < 20 {
			t.Fatalf("第一回合慢奶应预先放全体恢复：%+v", c)
		}
		// 配点：快奶血敏（敏 > 防耐）、慢奶血防（耐比快奶高、敏比快奶低）
		if !(slow.char.Tgh > fast.char.Tgh && slow.char.Dex < fast.char.Dex) {
			t.Fatalf("慢奶应比快奶多耐、少敏：快 %d/%d/%d/%d 慢 %d/%d/%d/%d", fast.char.Vital, fast.char.Str, fast.char.Tgh, fast.char.Dex,
				slow.char.Vital, slow.char.Str, slow.char.Tgh, slow.char.Dex)
		}
		// 第 2 回合：本方 3 个单位 50%（没人 < 45%）：快奶放全体，慢奶不重复
		room.turn = 1
		for _, slot := range []int{0, 1, 2} {
			room.b.F[slot].HP = room.b.F[slot].MaxHP / 2
		}
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := fast.fight.cmd; c == nil || c.Kind != battle.Magic {
			t.Fatalf("快奶应放全体恢复：%+v", c)
		}
		if c := slow.fight.cmd; c == nil || c.Kind != battle.Attack {
			t.Fatalf("慢奶不重复放：%+v", c)
		}
		// 有人 < 45%：慢奶补上
		room.b.F[0].HP = room.b.F[0].MaxHP * 30 / 100
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := slow.fight.cmd; c == nil || c.Kind != battle.Magic {
			t.Fatalf("有人 < 45%% 慢奶应补：%+v", c)
		}
		w.abandonBattle(e)
	})
}

// 补气：奶妈气 < 35 时占一回合喝阿布的水效果的回气，头目战最多 5 次，每次扣本体 100 石币；石币不够不补；野战不补。
func TestCloneRefillMP(t *testing.T) {
	w, e, room, _ := aiBossSetup(t, true)
	w.Do(func() {
		slow := e.party.slots[4]
		room.turn = 1
		e.char.Gold = 1000
		for n := 1; n <= cloneRefillMax+1; n++ {
			room.b.F[slow.fight.slot].MP = 10
			aiClear(room)
			w.submitCloneCommands(room, 0)
			c := slow.fight.cmd
			if n <= cloneRefillMax {
				if c == nil || c.Kind != battle.UseItem || c.ItemArg != "气100" || e.char.Gold != 1000-100*n {
					t.Fatalf("第 %d 次应补气并扣 100 石币：%+v 石币 %d", n, c, e.char.Gold)
				}
			} else if c != nil && c.Kind == battle.UseItem {
				t.Fatalf("每场最多补 %d 次", cloneRefillMax)
			}
		}
		// 补气真的回了气
		room.mpRefillsTestReset()
		room.b.F[slow.fight.slot].MP = 10
		aiClear(room)
		w.submitCloneCommands(room, 0)
		slow.fight.cmd = &battle.Command{Kind: battle.UseItem, Target: slow.fight.slot, ItemFunc: "ITEM_useRecovery", ItemArg: "气100", ItemName: "阿布的水", ItemSlot: 9}
		w.resolveTurn(room)
		if mp := room.b.F[slow.fight.slot].MP; mp < 100 {
			t.Fatalf("喝完应回满气：%d", mp)
		}
		// 石币不够就不补
		room.mpRefillsTestReset()
		e.char.Gold = 50
		room.b.F[slow.fight.slot].MP = 10
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := slow.fight.cmd; c != nil && c.Kind == battle.UseItem {
			t.Fatalf("石币不够不该补气")
		}
		w.abandonBattle(e)
	})
	// 野战不补
	w2, e2, room2, _ := aiBossSetup(t, false)
	w2.Do(func() {
		e2.char.Gold = 1000
		room2.turn = 1
		room2.b.F[e2.party.slots[4].fight.slot].MP = 10
		aiClear(room2)
		w2.submitCloneCommands(room2, 0)
		if c := e2.party.slots[4].fight.cmd; c != nil && c.Kind == battle.UseItem {
			t.Fatalf("野战不补气")
		}
		w2.abandonBattle(e2)
	})
}

func (r *battleRoom) mpRefillsTestReset() { r.mpRefills = 0 }

// 集火记忆：主号这回合放精灵 / 吃药 / 防御时，输出分身继续打他上次攻击的目标；头目战开场没有记忆时锁等级最高的那只。
func TestCloneFocusMemoryAndBossLock(t *testing.T) {
	// 野战：默认前排从上到下第一个是 19；主号攻击 17 之后，下一回合（主号不攻击）还打 17
	w, e, room, _ := aiBossSetup(t, false)
	w.Do(func() {
		for _, m := range room.members {
			if m.isClone && m.cloneRole == cloneRoleDPS && m.fight.cmd.Target != 19 {
				t.Fatalf("野战没有记忆时输出分身打前排第一个 19：%+v", m.fight.cmd)
			}
		}
		w.syncCloneFocusTarget(room, e, battle.Command{Kind: battle.Attack, Target: 17})
		if room.lastFocus != 17 {
			t.Fatalf("应记下主号目标 17：%d", room.lastFocus)
		}
		aiClear(room)
		w.submitCloneCommands(room, 0) // 主号这回合没发攻击指令
		for _, m := range room.members {
			if m.isClone && m.cloneRole == cloneRoleDPS && (m.fight.cmd.Target != 17 || m.fight.petCmd.Target != 17) {
				t.Fatalf("主号不攻击时输出分身与宠物仍应打 17：%+v / %+v", m.fight.cmd, m.fight.petCmd)
			}
		}
		// 目标死了：回到默认
		room.b.F[17].HP = 0
		aiClear(room)
		w.submitCloneCommands(room, 0)
		for _, m := range room.members {
			if m.isClone && m.cloneRole == cloneRoleDPS && m.fight.cmd.Target != 19 {
				t.Fatalf("记忆的目标死了应回默认 19：%+v", m.fight.cmd)
			}
		}
		w.abandonBattle(e)
	})
	// 头目战开场：锁等级最高的 15（不是前排左上角 19）
	w2, e2, room2, _ := aiBossSetup(t, true)
	w2.Do(func() {
		for _, m := range room2.members {
			if m.isClone && m.cloneRole == cloneRoleDPS && m.fight.cmd.Target != 15 {
				t.Fatalf("头目战开场应锁等级最高的 15：%+v", m.fight.cmd)
			}
		}
		w2.abandonBattle(e2)
	})
}

// 净化：队友（主号优先）中了石化，奶妈用身上装备的净化精灵解；没中异常就不放。
func TestCloneCureStatus(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "aicure", 100, 80, 0)
	var cureDef = g.Items[8078] // 合成兜 10 [地]：净化精灵(石化)Lv1
	if cureDef == nil || cureDef.MagicID < 0 || g.Battle.Magics[cureDef.MagicID] == nil || g.Battle.Magics[cureDef.MagicID].Func != "MAGIC_StatusRecovery" {
		t.Skip("没有净化兜")
	}
	equipMagicItem(w, id, cureDef)
	ene := petEnemy(t, g, 1)
	w.Do(func() {
		e := w.players[id]
		e.char.MP = 100
		w.cloneAdd(e, partyMax-1)
		w.cloneSetRole(e, "all", "dps")
		w.cloneSetRole(e, "4", "healer")
		f := enemyFighter(w, ene, 20, 15)
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room := e.fight.room
		healer := e.party.slots[4]
		if c := healer.fight.cmd; c != nil && c.Kind == battle.Magic {
			t.Fatalf("没人中异常不该放净化：%+v", c)
		}
		room.b.F[0].SetStatus(battle.StStone, 3)
		aiClear(room)
		w.submitCloneCommands(room, 0)
		c := healer.fight.cmd
		if c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_StatusRecovery" || c.Target != 0 {
			t.Fatalf("主号中石化：奶妈应对主号放净化：%+v", c)
		}
		w.abandonBattle(e)
	})
}
