package world

import (
	"math"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// B1：buildVsTeam 生成 5 名未指定名字的对手时，5 人名字均从名字池抽出且互不重复，不再退化成「对手N」。
func TestVsTeamNamesUniqueNoFallback(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsnames")
	w.Do(func() {
		tm := vsDefaultTeam(5, 1.0)
		foes, err := w.buildVsTeam(host, &tm)
		if err != nil {
			t.Fatalf("buildVsTeam 失败：%v", err)
		}
		if len(foes) != 5 {
			t.Fatalf("应生成 5 名对手：%d", len(foes))
		}
		seen := map[string]bool{}
		for _, f := range foes {
			if strings.HasPrefix(f.name, "对手") {
				t.Errorf("成员退化成了兜底名字：%q", f.name)
			}
			if seen[f.name] {
				t.Errorf("对手名字重复：%q", f.name)
			}
			seen[f.name] = true
		}
	})
}

// B2：1 号边只有 1 名奶妈、且没开 brain.Guard 时，第 0 回合单奶妈的 MAGIC_MagicDef 应套向己方队长 10 号位，而不是 0 号位。
func TestVsSide1SingleHealerTurn0TargetsOwnLeader(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsside1heal")
	// 1 号边仅 1 个低敏医生（配 2519 光之精灵，MAGIC_MagicDef）+ 1 个攻人
	team := vsTeamDef{
		Name:     "单奶测试队",
		Strength: 1.0,
		Members: []vsMemberDef{
			{Role: cloneRoleDPS, Profile: "高敏攻击"},
			{Role: cloneRoleHealer, Profile: "低敏医生·光", Deco1: 2519},
		},
	}
	room, _ := vsBegin(t, w, e, 0, team)
	w.Do(func() {
		defer w.abandonBattle(e)
		// 对手 1 号边第 1 个成员在 11 号位（低敏医生·光）
		var healer *entity
		for _, m := range room.members {
			if m.vsFoe && m.cloneRole == cloneRoleHealer {
				healer = m
				break
			}
		}
		if healer == nil || healer.fight == nil || healer.fight.cmd == nil {
			t.Fatalf("未找到 1 号边奶妈或其指令：%v", healer)
		}
		c := healer.fight.cmd
		if c.Kind != battle.Magic || c.Magic == nil || c.Magic.Func != "MAGIC_MagicDef" {
			t.Fatalf("第 0 回合单奶妈应放 MAGIC_MagicDef，实测 %+v", c)
		}
		if c.Target != battle.SideOffset {
			t.Fatalf("1 号边单奶妈第 0 回合应套向己方队长 %d，实测 %d", battle.SideOffset, c.Target)
		}
	})
}

// B3a：PETSKILL_EarthRound 应把「攻%」乘在最终伤害上，而不是乘在 Atk 上。
func TestVsScoreEarthRoundUsesFinalDmgMultiplier(t *testing.T) {
	// 非线性伤害函数：模拟 Atk=350, Def=350（真实伤害 ~350 - 245 = 105）；置 Dodge=0/GuardP=0/大血量以精确隔离伤害项
	u := vsTestUnit(15, func(atkPct int) int {
		return max(1, 350*atkPct/100-245)
	})
	u.Dodge, u.GuardP = 0, 0
	u.HP, u.MaxHP = 1_000_000_000, 1_000_000_000
	c := vsTestCtx(u)
	c.Mates = 0
	c.HitP = 0 // 剥离躲避收益，只比 next 伤害项
	sc, _, ok := vsPetScore(vsSkills["地球一周"], c)
	if !ok {
		t.Fatal("地球一周应能打分")
	}
	// 正确：(0.9 * (dmg(100) * 1.9)) / 2 = 0.9 * (105 * 1.9) / 2 = 89.775
	// 错误旧版（攻%乘到Atk）：0.9 * dmg(190) / 2 = 0.9 * 420 / 2 = 189
	want := 0.9 * (float64(u.Dmg(100)) * 1.9) / 2
	if math.Abs(sc-want) > 1e-4 {
		t.Fatalf("地球一周打分应为 %.3f（最终伤害 ×1.9），实测 %.3f", want, sc)
	}
}

// B3b：PETSKILL_GuardBreak 与 GuardBreak2 遇到光 / 镜时必须扣反伤/吸收惩罚，不能再误以为必赚。
func TestVsScoreGuardBreakRespectsBarrier(t *testing.T) {
	gb2 := &data.Skill{ID: 543, Name: "破除防御２", Func: "PETSKILL_GuardBreak2"}
	for _, barrier := range []string{"reflect", "absorb"} {
		u := vsTestUnit(15, vsFlatDmg(200))
		u.GuardP = vsGuardGuess
		if barrier == "reflect" {
			u.Reflect = 1
		} else {
			u.Absorb = 1
		}
		c := vsTestCtx(u)
		c.Mates = 0
		c.Strip = 40
		sc1, _, ok1 := vsPetScore(vsSkills["破防"], c)
		sc2, _, ok2 := vsPetScore(gb2, c)
		if !ok1 || !ok2 {
			t.Fatalf("%s 下破防/破防2应参与打分：%v %v", barrier, ok1, ok2)
		}
		if sc1 >= 0 || sc2 >= 0 {
			t.Errorf("%s 下破防/破防2不应给正分（会被弹伤/被吸收）：gb=%.1f gb2=%.1f", barrier, sc1, sc2)
		}
	}
}

// B4a：battleTimeout 时场上有倒地 vsFoe，vsDissolveIfEmpty 传给 onEnd 的 members 不得包含 vsFoe。
func TestVsTimeoutExcludesVsFoeFromOnEnd(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vstimeoutfoe")
	room, ended := vsBegin(t, w, e, 0, vsDefaultTeam(2, 0.5))
	w.Do(func() {
		// 让一个对手倒下（cmd == nil），同时清掉本体的指令以触发超时
		foes := vsFoes(room)
		foes[0].fight.cmd = nil
		room.b.F[foes[0].fight.slot].HP = 0
		e.fight.cmd = nil
		w.battleTimeout(room)
		if ended.calls != 1 || ended.result != "abort" {
			t.Fatalf("应触发一次 abort：%d %q", ended.calls, ended.result)
		}
		for _, m := range ended.members {
			if m.vsFoe {
				t.Errorf("onEnd 的 members 混入了对手实体：%s", m.name)
			}
		}
	})
}

// B4b：resolveTurn 我方全员离场的同时有对手也被击飞时，onEnd 的 members 不得包含 vsFoe。
func TestVsResolveExitExcludesVsFoeFromOnEnd(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsresolvefoe")
	room, ended := vsBegin(t, w, e, 1, vsDefaultTeam(2, 0.5))
	w.Do(func() {
		// 主人被击飞、队友存活变宠物仍在场（不走 battle.Over），且对面也有人同时被击飞
		foes := vsFoes(room)
		room.b.F[foes[0].fight.slot].HP = 0
		room.b.F[foes[0].fight.slot].Flown = true
		room.b.F[0].HP = 0
		room.b.F[0].Flown = true
		for _, m := range mates(e) {
			room.b.F[m.fight.slot].Escaped = true
		}
		clearAll(room)
		for _, m := range room.members {
			m.fight.cmd = &battle.Command{Kind: battle.None}
			m.fight.petCmd = &battle.Command{Kind: battle.None}
		}
		w.resolveTurn(room)
		if ended.calls != 1 {
			t.Fatalf("应调一次 onEnd，实测 %d", ended.calls)
		}
		for _, m := range ended.members {
			if m.vsFoe {
				t.Errorf("onEnd 的 members 混入了飞走的对手实体：%s", m.name)
			}
		}
	})
}

// B5a：同回合双极光不互相抵消，且 vsMemory.field / flipped 严格分边隔离。
func TestVsAuroraNoDoubleFlipAndPerSideMemory(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsaurora2")
	w.Do(func() {
		water, earth := [4]int{0, 100, 0, 0}, [4]int{100, 0, 0, 0}
		// 碧水护卫队 4 号有极光(10343)、0 号有水之精灵(204)
		tm := vsFullTeams()[3]
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		vsSetAttr(room, 0, water)
		vsSetAttr(room, 1, earth)
		mem := room.memory()
		mem.newTurn(room.turn)

		focus0 := vsAliveSlots(room, 1)[0]
		focus1 := vsAliveSlots(room, 0)[0]

		// 0 边先用一次极光：应成功并记录到 flipped[0]；同边第二人再次极光同一边必须被跳过
		c1, ok1 := w.vsReverse(room, foeAt(room, 4), room.b.F[4], 0, focus0)
		if !ok1 || c1.Target < 20 {
			t.Fatalf("0 边第一发极光应成功：%+v %v", c1, ok1)
		}
		flippedSide := c1.Target - 20
		// 让另一边还没被翻的如果本来不划算，把两边改成水对火以便确认被翻的那一边跳过；更直接：把已翻那边的对位全标满也应不再选同一 Target
		c2, ok2 := w.vsReverse(room, foeAt(room, 4), room.b.F[4], 0, focus0)
		if ok2 && c2.Target == c1.Target {
			t.Errorf("同一边同回合不该连放两次极光（会互相抵消）：target=%d", c2.Target)
		}
		_ = flippedSide

		// 分边隔离：0 边放属性精灵与属性反转后，1 边独立评估不受 0 边内存记录阻挡
		el0, okEl0 := w.vsElement(room, foeAt(room, 0), room.b.F[0], 0, focus0)
		if !okEl0 || el0.Kind != battle.Magic {
			t.Fatalf("0 边应放属性精灵：%v", okEl0)
		}
		// 让 1 边全身水、0 边全火来测 1 边自己的 field[1] 和 flipped[1] 不被 mem.field[0] / mem.flipped[0] 挡住
		vsSetAttr(room, 1, water)
		vsSetAttr(room, 0, earth)
		if _, okEl1 := w.vsElement(room, foeAt(room, 10), room.b.F[10], 1, focus1); !okEl1 {
			t.Errorf("0 边用过属性精灵不应阻挡 1 边的 mem.field[1]")
		}
		if _, okRev1 := w.vsReverse(room, foeAt(room, 14), room.b.F[14], 1, focus1); !okRev1 {
			t.Errorf("0 边用过反转不应阻挡 1 边的 mem.flipped[1]")
		}
	})
}

// B5b：奶妈只有 100 血复活（不足倒地宠 35% 血线）时，vsDeadSpare 不应死等奶妈而应立即切出备用宠。
func TestVsDeadSpareBreaksReviveThresholdDeadlock(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsdeadlock")
	// 仅保留 高敏医生·守（饰品 2159 复活守护精灵只回 100 HP）与 1 名携带备用宠的攻人
	team := vsTeamDef{
		Name:     "守奶与备用宠",
		Strength: 1.0,
		Members: []vsMemberDef{
			{Role: cloneRoleDPS, Profile: "高敏攻击"},
			{Role: cloneRoleHealer, Profile: "高敏医生·守"},
		},
	}
	room, _ := vsBegin(t, w, e, 0, team)
	w.Do(func() {
		defer w.abandonBattle(e)
		var dps *entity
		for _, m := range room.members {
			if m.vsFoe && m.cloneRole == cloneRoleDPS {
				dps = m
				break
			}
		}
		if dps == nil || dps.fight == nil {
			t.Fatal("未找到攻人对手")
		}
		if len(dps.cloneMate.spares) < 2 {
			t.Fatalf("应带有备用宠：%v", dps.cloneMate.spares)
		}
		pf := room.b.F[dps.fight.slot+5]
		pf.HP = 0
		pf.MaxHP = 1500 // 35% = 525 > 高敏医生·守 2159 的 100 HP
		got := w.vsDeadSpare(room, dps, dps.fight, 1)
		if got < 0 {
			t.Fatalf("场上只有 100 血复活的守奶，达不到 525 线：vsDeadSpare 应立刻换出备用宠而不是返回 -1 死锁")
		}
	})
}
