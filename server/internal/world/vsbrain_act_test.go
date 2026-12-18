package world

import (
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 对手脑子落地部分的测试：主动换宠、辅助精灵（守镜光、属性精灵、属性反转）、纯普攻对照、记忆、脑子只属于对手这一边。

// vsBoth 开一场两边都是电脑队伍的战斗（a 在 0 边、b 在 1 边），回传房间；调用方在 w.Do 里用，用完 vsEnd 清场。
func vsBoth(t *testing.T, w *World, host *entity, a, b vsTeamDef) *battleRoom {
	t.Helper()
	room, err := w.vsBothStart(host, a, b)
	if err != nil {
		t.Fatal(err)
	}
	return room
}

func vsEnd(w *World, room *battleRoom) {
	if room.timer != nil {
		room.timer.Stop()
	}
	if !room.ended {
		w.vsFinish(room, "abort", nil)
	}
}

// vsSetAttr 把 side 一边所有战斗者的属性改成 attr（人物与宠物；只改这场战斗里的 Fighter）。
func vsSetAttr(room *battleRoom, side int, attr [4]int) {
	for i := side * battle.SideOffset; i < (side+1)*battle.SideOffset; i++ {
		if f := room.b.F[i]; f != nil {
			f.Attr = attr
		}
	}
}

func vsAliveSlots(room *battleRoom, side int) []int {
	var out []int
	for i := side * battle.SideOffset; i < (side+1)*battle.SideOffset; i++ {
		if f := room.b.F[i]; f != nil && f.Alive() {
			out = append(out, i)
		}
	}
	return out
}

func TestVsBrainOnlyOnFoeSide(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsiso")
	team := vsDefaultTeam(5, 1.0)
	team.Brain = vsBrainAll()
	room, _ := vsBegin(t, w, e, 4, team)
	w.Do(func() {
		defer w.abandonBattle(e)
		if room.vsBrain[0] != (vsBrain{}) || room.vsBrain[1] != vsBrainAll() {
			t.Errorf("脑子只属于对手这一边：%+v", room.vsBrain)
		}
		for _, m := range room.members {
			got := room.brainOf(m)
			if m.vsFoe && got != vsBrainAll() {
				t.Errorf("对手 %s 该有脑子：%+v", m.name, got)
			}
			if !m.vsFoe && got != (vsBrain{}) {
				t.Errorf("我方 %s 不该有脑子：%+v", m.name, got)
			}
		}
	})
	// 默认阵 / 预置阵不填脑子：房间两边都是零值
	e2, _ := vsHero(t, w, "vsiso2")
	room2, _ := vsBegin(t, w, e2, 0, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		defer w.abandonBattle(e2)
		if room2.vsBrain != [2]vsBrain{} {
			t.Errorf("默认阵的脑子应是全关：%+v", room2.vsBrain)
		}
	})
}

func TestVsMemoryObserve(t *testing.T) {
	m := &vsMemory{}
	m.observe([]battle.Event{
		{Actor: 10, Kind: battle.Attack, Target: 2},
		{Actor: 15, Kind: battle.Attack, Target: 2},
		{Actor: 11, Kind: battle.Attack, Target: 4},
		{Actor: 3, Kind: battle.Attack, Target: 2},    // 自己人（同一边）不算
		{Actor: 2, Kind: battle.Counter, Target: 10},  // 反击不算
		{Actor: 3, Kind: battle.Guard, Target: -1},    // 防御
		{Actor: 12, Kind: battle.NoGuard, Target: -1}, // 不防守不算防御
	})
	if m.hits[2] != 2 || m.hits[4] != 1 || m.hits[10] != 0 {
		t.Errorf("挨打次数不对：%v", m.hits)
	}
	if !m.guarded[3] || m.guarded[12] {
		t.Errorf("防御记录不对：%v", m.guarded)
	}
	m.observe(nil)
	if m.hits[2] != 0 || m.guarded[3] {
		t.Errorf("上回合的记录应在下一回合清掉")
	}
}

func TestVsPlainBrain(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsplain")
	w.Do(func() {
		teams := vsFullTeams()
		room := vsBoth(t, w, host, withBrain(teams[3], vsBrain{Plain: true}), withBrain(teams[4], vsBrainAll()))
		defer vsEnd(w, room)
		// 0 边是纯普攻：全部只普攻（含奶妈），宠物也不带技能；就算出战宠被打飞也不换
		for _, m := range room.members {
			if m.fight.slot >= battle.SideOffset {
				continue
			}
			c := m.fight.cmd
			if c == nil || c.Kind != battle.Attack || c.Skill != nil || c.Magic != nil {
				t.Errorf("纯普攻：%s 应只普攻：%+v", m.name, c)
			}
			if pc := m.fight.petCmd; pc == nil || pc.Kind != battle.Attack || pc.Skill != nil {
				t.Errorf("纯普攻：%s 的宠物应只普攻：%+v", m.name, pc)
			}
		}
		pf := room.b.F[2+5]
		pf.HP, pf.Flown = 0, true
		clearAll(room)
		w.submitCloneCommands(room, 0)
		if c := foeAt(room, 2).fight.cmd; c == nil || c.Kind != battle.Attack {
			t.Errorf("纯普攻：宠物被打飞也不换：%+v", c)
		}
	})
}

// 所有指令都指向合法的对象：攻击打对面、异常精灵放对面、守镜光 / 属性精灵 / 换宠对自己人；整场打下来一条都不能错。
func TestVsBrainCommandsLegal(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vslegal")
	w.Do(func() {
		for ti, tm := range vsFullTeams() {
			for n := 0; n < 4; n++ {
				a, b := tm, withBrain(tm, vsBrain{})
				if n%2 == 1 {
					a, b = b, a
				}
				room := vsBoth(t, w, host, a, b)
				for turn := 0; turn < 25 && len(room.members) > 0 && !room.ended; turn++ {
					for _, m := range room.members {
						ft := m.fight
						if ft == nil {
							continue
						}
						side := ft.slot / battle.SideOffset
						for _, c := range []*battle.Command{ft.cmd, ft.petCmd} {
							if c == nil {
								continue
							}
							switch c.Kind {
							case battle.Attack:
								if c.Skill != nil && (c.Skill.Target == data.MagicTargetMyself || c.Skill.Target == data.MagicTargetNone || c.Skill.Target == data.MagicTargetAllMySide) {
									if c.Target < 0 || c.Target >= battle.Slots || (c.Target/battle.SideOffset == side && c.Target != ft.slot+5) {
										t.Fatalf("队 %d 回合 %d：%s 的自用宠技指向异常：%+v 技能 %v", ti+1, turn, m.name, c, c.Skill)
									}
								} else if c.Target < 0 || c.Target >= battle.Slots || c.Target/battle.SideOffset == side {
									t.Fatalf("队 %d 回合 %d：%s 的攻击指向了自己人 / 无效位置：%+v 技能 %v", ti+1, turn, m.name, c, c.Skill)
								}
							case battle.Magic:
								tgt := c.Target
								switch {
								case cloneHostileMagic(c.Magic):
									if tgt < 20 && tgt/battle.SideOffset == side || tgt == 20+side {
										t.Fatalf("队 %d 回合 %d：%s 的异常精灵放在了自己人身上：%+v", ti+1, turn, m.name, c)
									}
								case c.Magic.Func == "MAGIC_MagicDef" || c.Magic.Func == "MAGIC_Recovery" || c.Magic.Func == "MAGIC_OtherRecovery" || c.Magic.Func == "MAGIC_Ressurect" || c.Magic.Func == "MAGIC_ResAndDef" || c.Magic.Func == "MAGIC_StatusRecovery":
									if tgt < 20 && tgt/battle.SideOffset != side || tgt == 21-side {
										t.Fatalf("队 %d 回合 %d：%s 的辅助精灵 %s 放在了对面：%+v", ti+1, turn, m.name, c.Magic.Name, c)
									}
								}
							case battle.PetSwap:
								if c.Swap == nil || c.Swap.Slot != ft.slot+5 {
									t.Fatalf("队 %d 回合 %d：换宠指令不对：%+v", ti+1, turn, c)
								}
							}
						}
					}
					w.resolveTurn(room)
				}
				vsEnd(w, room)
			}
		}
	})
}

func TestVsActiveSwap(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsswap")
	w.Do(func() {
		tm := vsFullTeams()[0]
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		enemies := vsAliveSlots(room, 1)
		focus := enemies[0]
		water, fire, earth := [4]int{0, 100, 0, 0}, [4]int{0, 0, 100, 0}, [4]int{100, 0, 0, 0}
		vsSetAttr(room, 1, water)
		slot := 2 // 高敏攻击：战宠 1581，备用宠 1599（宠物栏 3 格）
		m := foeAt(room, slot)
		ft := m.fight
		spare := m.pets.Pets[3]
		if spare == nil || ft.petUsed[3] {
			t.Fatalf("没有备用宠：%+v", spare)
		}
		room.b.F[slot+5].Attr = fire // 火打水吃亏、水打火占便宜
		spare.Attr = earth           // 地打水占便宜、水打地吃亏
		mem := room.memory()
		mem.newTurn(room.turn)
		mem.swapped = map[int]bool{} // 清掉 vsBothStart 开战时可能已经做过的主动换宠记录
		mem.swapN = [2]int{}
		ft.swapTo = -1
		c, ok := w.vsActiveSwap(room, m, ft, 0, focus, enemies)
		if !ok || c.Kind != battle.PetSwap || ft.swapTo != 3 || c.Swap == nil || c.Swap.Slot != slot+5 {
			t.Fatalf("宠物克不过对面、备用宠克得过：该换：%+v %v swapTo=%d", c, ok, ft.swapTo)
		}
		// 每人最多一次
		if _, ok := w.vsActiveSwap(room, m, ft, 0, focus, enemies); ok {
			t.Errorf("每人主动换宠最多一次")
		}
		// 备用宠和现在这只一样吃亏：不换
		mem.swapped = map[int]bool{}
		mem.swapN = [2]int{}
		spare.Attr = fire
		if _, ok := w.vsActiveSwap(room, m, ft, 0, focus, enemies); ok {
			t.Errorf("备用宠也不占便宜：不该换")
		}
		spare.Attr = earth
		// 现在这只不吃亏：不换
		room.b.F[slot+5].Attr = earth
		if _, ok := w.vsActiveSwap(room, m, ft, 0, focus, enemies); ok {
			t.Errorf("现在这只占便宜：不该换")
		}
		room.b.F[slot+5].Attr = fire
		// 备用宠上过场 / 倒下：不换
		ft.petUsed[3] = true
		if _, ok := w.vsActiveSwap(room, m, ft, 0, focus, enemies); ok {
			t.Errorf("备用宠已经上过场：不该换")
		}
		ft.petUsed[3] = false
		spare.HP = 0
		if _, ok := w.vsActiveSwap(room, m, ft, 0, focus, enemies); ok {
			t.Errorf("备用宠倒下：不该换")
		}
		spare.HP = 100
		// 同一回合全队最多两人换：三个人都该换，第三个不换
		mem.swapped = map[int]bool{}
		mem.swapN = [2]int{}
		n := 0
		for _, s := range []int{0, 1, 2} {
			mm := foeAt(room, s)
			mm.pets.Pets[3].Attr = earth
			room.b.F[s+5].Attr = fire
			if _, ok := w.vsActiveSwap(room, mm, mm.fight, 0, focus, enemies); ok {
				n++
			}
		}
		if n != vsSwapPerTurn {
			t.Errorf("同一回合全队最多 %d 人换：%d", vsSwapPerTurn, n)
		}
	})
	// 纯函数：吃亏明显且备用宠明显更合适才换
	if !vsSwapWorth(vsMatch{Off: 50, Def: 200}, vsMatch{Off: 200, Def: 100}) {
		t.Errorf("0.25 → 2：该换")
	}
	if vsSwapWorth(vsMatch{Off: 90, Def: 100}, vsMatch{Off: 300, Def: 100}) {
		t.Errorf("现在这只只是略吃亏（0.9）：不换")
	}
	if vsSwapWorth(vsMatch{Off: 50, Def: 200}, vsMatch{Off: 60, Def: 200}) {
		t.Errorf("备用宠没有明显更好：不换")
	}
}

// 要救人、补血、解控的人不换宠：奶妈这回合有人要救（复活 / 抬血）就去救，不去换宠；没事做时才换。
func TestVsSwapYieldsToHealing(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsswapheal")
	w.Do(func() {
		tm := vsFullTeams()[0]
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		vsSetAttr(room, 1, [4]int{0, 100, 0, 0})
		for s := 0; s < 5; s++ { // 我方所有宠物都吃亏、备用宠都占便宜
			room.b.F[s+5].Attr = [4]int{0, 0, 100, 0}
			if m := foeAt(room, s); m != nil {
				m.pets.Pets[3].Attr = [4]int{100, 0, 0, 0}
			}
		}
		healer := foeAt(room, 4)
		// 有人血很低：奶妈去补血 / 复活，不换宠
		room.b.F[1].HP = room.b.F[1].MaxHP / 10
		room.memory().swapped = map[int]bool{}
		room.memory().swapN = [2]int{}
		clearAll(room)
		w.submitCloneCommands(room, 0)
		if c := healer.fight.cmd; c == nil || c.Kind != battle.Magic {
			t.Errorf("有人血很低：奶妈该放精灵，不换宠：%+v", c)
		}
		// 倒下一个人：复活
		room.b.F[1].HP = room.b.F[1].MaxHP
		room.b.F[3].HP = 0
		room.memory().swapped = map[int]bool{}
		room.memory().swapN = [2]int{}
		clearAll(room)
		w.submitCloneCommands(room, 0)
		if c := healer.fight.cmd; c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Ressurect" && c.Magic.Func != "MAGIC_ResAndDef" {
			t.Errorf("队友倒下：奶妈该复活，不换宠：%+v", c)
		}
		// 都没事：输出的人去换宠（宠物吃亏、备用宠占便宜）
		room.b.F[3].HP = room.b.F[3].MaxHP
		room.memory().swapped = map[int]bool{}
		room.memory().swapN = [2]int{}
		clearAll(room)
		w.submitCloneCommands(room, 0)
		swapped := 0
		for s := 0; s < 5; s++ {
			if c := foeAt(room, s).fight.cmd; c != nil && c.Kind == battle.PetSwap {
				swapped++
			}
		}
		if swapped == 0 || swapped > vsSwapPerTurn {
			t.Errorf("没事做的人该换宠（最多 %d 个）：换了 %d 个", vsSwapPerTurn, swapped)
		}
	})
}

// 宠物倒下（不是被打飞）又没有奶妈能复活：脑子开了换宠就换备用宠；有奶妈在就让她救；没开换宠不换。
func TestVsSwapDeadPetNoReviver(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsswapdead")
	w.Do(func() {
		tm := vsFullTeams()[1]
		for _, withSwap := range []bool{true, false} {
			b := vsBrainAll()
			b.Swap = withSwap
			room := vsBoth(t, w, host, withBrain(tm, b), withBrain(tm, vsBrain{}))
			room.b.F[0+5].HP = 0 // 0 号输出的出战宠倒下（没被打飞）
			clearAll(room)
			w.submitCloneCommands(room, 0)
			c := foeAt(room, 0).fight.cmd
			if c == nil || c.Kind == battle.PetSwap {
				t.Errorf("有奶妈站着：宠物倒下让她复活，输出的人不换（withSwap=%v）：%+v", withSwap, c)
			}
			// 奶妈都倒了：开了换宠的人换备用宠
			room.b.F[3].HP, room.b.F[4].HP = 0, 0
			clearAll(room)
			w.submitCloneCommands(room, 0)
			c = foeAt(room, 0).fight.cmd
			if withSwap && (c == nil || c.Kind != battle.PetSwap) {
				t.Errorf("宠物倒下又没奶妈：该换备用宠：%+v", c)
			}
			if !withSwap && c != nil && c.Kind == battle.PetSwap {
				t.Errorf("没开换宠：宠物倒下也不换（照旧只有被打飞才换）：%+v", c)
			}
			vsEnd(w, room)
		}
	})
}

func TestVsShieldGuard(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsshield")
	w.Do(func() {
		tm := vsFullTeams()[3] // 碧水护卫队：1 号高敏攻击带守（1468）、2 号低敏攻击带镜（2520）、3 号高敏医生带光（2519）、4 号低敏医生带极光
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		mem := room.memory()
		mem.newTurn(room.turn)
		focus := vsAliveSlots(room, 1)[0]
		room.b.F[focus].Def, room.b.F[focus].FixDef = 100000, 100000 // 集火目标防御很高：放弃一次普攻几乎不亏，只看上守镜光值不值
		healer := foeAt(room, 3)
		// 开场没有挨打记忆：奶妈按「很可能被集火」估计，给我方奶妈上光（3 号带光）
		c, ok := w.vsShield(room, healer, room.b.F[3], 0, focus)
		if !ok || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_MagicDef" || (c.Target != 3 && c.Target != 4) {
			t.Fatalf("开场：该给我方奶妈上守镜光：%+v %v", c, ok)
		}
		// 输出人物开场几乎不上（别的人没有挨打记忆，值不过放弃的一次攻击）
		dps := foeAt(room, 1)
		mem.shielded = map[int]bool{}
		if c, ok := w.vsShield(room, dps, room.b.F[1], 0, focus); ok && c.Target != 3 && c.Target != 4 {
			t.Errorf("开场不是奶妈的人不该被上：%+v", c)
		}
		// 上回合 2 号挨了三下：1 号（带守，无效 2 次）给它上
		mem.shielded = map[int]bool{}
		mem.hits[2] = 3
		c, ok = w.vsShield(room, dps, room.b.F[1], 0, focus)
		if !ok || c.Target != 2 || c.Magic.ID != 270 {
			t.Fatalf("2 号被连打：1 号该给它上守（270）：%+v %v", c, ok)
		}
		// 这回合已经有人给 2 号上了：别的人不重复
		if c, ok := w.vsShield(room, foeAt(room, 2), room.b.F[2], 0, focus); ok && c.Target == 2 {
			t.Errorf("同一回合不该重复给 2 号上：%+v", c)
		}
		// 目标身上已经有次数：不重复（三者互斥覆盖，后放的顶掉前一个）
		mem.shielded = map[int]bool{}
		room.b.F[2].Absorb = 1
		if c, ok := w.vsShield(room, dps, room.b.F[1], 0, focus); ok && c.Target == 2 {
			t.Errorf("2 号身上已经有光：不该重复上：%+v", c)
		}
		room.b.F[2].Absorb = 0
		// 没装备的人不放
		mem.shielded = map[int]bool{}
		if c, ok := w.vsShield(room, foeAt(room, 0), room.b.F[0], 0, focus); ok {
			t.Errorf("0 号身上没有守镜光：不该放：%+v", c)
		}
		// 没人挨过打、也不是开场：谁也不上
		mem.hits = [battle.Slots]int{}
		room.turn = 3
		if c, ok := w.vsShield(room, healer, room.b.F[3], 0, focus); ok {
			t.Errorf("没人被打：不该上：%+v", c)
		}
		room.turn = 0
		// 脑子里没开守镜光：整个流程不走（vsAct 不调）
		room2 := vsBoth(t, w, host, withBrain(tm, vsDropFlag(2)), withBrain(tm, vsBrain{}))
		defer vsEnd(w, room2)
		for _, m := range room2.members {
			if m.fight.slot >= battle.SideOffset {
				continue
			}
			if c := m.fight.cmd; c != nil && c.Kind == battle.Magic && c.Magic.Func == "MAGIC_MagicDef" {
				t.Errorf("没开守镜光：不该放：%s %+v", m.name, c)
			}
		}
	})
	// 价值：守挡 2 下（被打两下以上才值）、光和镜只管 1 下但各多出一份（吸成血 / 弹回去）；奶妈加成；没被打过就是 0
	if g, s, m := vsShieldGain("无", 100, 3, false), vsShieldGain("无", 100, 0.3, false), vsShieldGain("吸", 100, 3, false); g <= m*0.9 || s >= g {
		t.Errorf("守在被连打时值钱、没被打时不值钱：守 %v、轻 %v、光 %v", g, s, m)
	}
	if vsShieldGain("吸", 100, 1, false) <= vsShieldGain("无", 100, 0.5, false) {
		t.Errorf("只被打一下时光比守值钱（守的第二次没用上）")
	}
	if vsShieldGain("反", 100, 1, true) <= vsShieldGain("反", 100, 1, false) {
		t.Errorf("奶妈要加成")
	}
	if vsShieldGain("无", 100, 0, true) != 0 {
		t.Errorf("没被打过就是 0")
	}
}

func TestVsElementSpirit(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vselem")
	w.Do(func() {
		tm := vsFullTeams()[3] // 0 号控场带水的精灵 Lv4（1272）
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		m := foeAt(room, 0)
		me := room.b.F[0]
		focus := vsAliveSlots(room, 1)[0]
		mem := room.memory()
		mem.newTurn(room.turn)
		water, fire := [4]int{0, 100, 0, 0}, [4]int{0, 0, 100, 0}
		// 我方全是水、对面全是火：水的战场属性让我方占便宜（水 100 对 0）
		vsSetAttr(room, 0, water)
		vsSetAttr(room, 1, fire)
		c, ok := w.vsElement(room, m, me, 0, focus)
		if !ok || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_FieldAttChange" || c.Target != 22 {
			t.Fatalf("我方全水、对面全火：该放水的精灵：%+v %v", c, ok)
		}
		// 两边属性一模一样（镜像）：战场属性两边同样得益，不放
		mem.field[0] = false
		vsSetAttr(room, 0, [4]int{25, 25, 25, 25})
		vsSetAttr(room, 1, [4]int{25, 25, 25, 25})
		if c, ok := w.vsElement(room, m, me, 0, focus); ok {
			t.Errorf("两边一样：不该放：%+v", c)
		}
		// 我方属性不统一（四个人各占一个属性）、对面也一样：不放
		mem.field[0] = false
		for i := 0; i < 5; i++ {
			a := [4]int{}
			a[i%4] = 100
			room.b.F[i].Attr, room.b.F[i+5].Attr = a, a
			room.b.F[10+i].Attr, room.b.F[15+i].Attr = a, a
		}
		if c, ok := w.vsElement(room, m, me, 0, focus); ok {
			t.Errorf("属性不统一、对面也一样：不该放：%+v", c)
		}
		// 战场已经是水：不再放水
		vsSetAttr(room, 0, water)
		vsSetAttr(room, 1, fire)
		mem.field[0] = false
		for _, f := range room.b.F {
			if f != nil {
				f.Quick = 0 // 谁先动无所谓，只看战场属性
			}
		}
		clearAll(room)
		for _, mm := range room.members {
			mm.fight.cmd = &battle.Command{Kind: battle.None}
			mm.fight.petCmd = &battle.Command{Kind: battle.None}
		}
		if c, ok := w.vsElement(room, m, me, 0, focus); ok {
			m.fight.cmd = &c // 真放一次：战场属性变成水
			w.resolveTurn(room)
		}
		if a, _, _ := room.b.FieldAttr(); a != 2 {
			t.Fatalf("放完战场属性该是水（2）：%d", a)
		}
		mem.newTurn(room.turn + 100)
		if c, ok := w.vsElement(room, m, me, 0, focus); ok {
			t.Errorf("战场已经是水：不该再放：%+v", c)
		}
		// 脑子里没开属性精灵：vsAct 不走
		if c, ok := w.vsAct(room, m, m.fight, 0, cloneRoleControl, vsDropFlag(3), focus, vsAliveSlots(room, 1)); ok && c.Magic != nil && c.Magic.Func == "MAGIC_FieldAttChange" {
			t.Errorf("没开属性精灵：不该放")
		}
	})
	// 精灵参数
	w.Do(func() {
		for id, want := range map[int][2]int{204: {2, 100}, 214: {3, 100}, 190: {1, 60}, 230: {0, 0}} {
			if a, p := vsElemOf(w.game.Battle.Magics[id]); a != want[0] || p != want[1] {
				t.Errorf("精灵 %d 的战场属性 / 强度：(%d, %d)，期望 %v", id, a, p, want)
			}
		}
	})
}

func TestVsReverseSpirit(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsrev")
	w.Do(func() {
		tm := vsFullTeams()[0] // 0 号控场带彩虹（1269）
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		m := foeAt(room, 0)
		me := room.b.F[0]
		focus := vsAliveSlots(room, 1)[0]
		mem := room.memory()
		mem.newTurn(room.turn)
		water, earth := [4]int{0, 100, 0, 0}, [4]int{100, 0, 0, 0}
		// 我方水、对面地：水打地吃亏、地打水占便宜。翻转对面一个人（地 → 火）：水打火占便宜、火打水吃亏
		vsSetAttr(room, 0, water)
		vsSetAttr(room, 1, earth)
		c, ok := w.vsReverse(room, m, me, 0, focus)
		if !ok || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_AttReverse" || c.Target < battle.SideOffset || c.Target >= 2*battle.SideOffset {
			t.Fatalf("我方吃亏：该翻转对面一个人：%+v %v", c, ok)
		}
		// 这回合已经翻过这个人：不重复
		mem.flipped[0][c.Target] = true
		if c2, ok := w.vsReverse(room, m, me, 0, focus); ok && c2.Target == c.Target {
			t.Errorf("同一回合不该重复翻同一个人：%+v", c2)
		}
		// 我方占便宜（地打水）：翻谁都不会更好，不放
		mem.flipped[0] = map[int]bool{}
		vsSetAttr(room, 0, earth)
		vsSetAttr(room, 1, water)
		if c, ok := w.vsReverse(room, m, me, 0, focus); ok {
			t.Errorf("我方占便宜：不该翻转：%+v", c)
		}
		vsSetAttr(room, 0, water)
		vsSetAttr(room, 1, earth)
		mem.flipped[0] = map[int]bool{}
		// 极光：碧水护卫队 4 号低敏医生带极光（10343），一整边翻转：我方全水、对面全地时翻一边
		room3 := vsBoth(t, w, host, vsFullTeams()[3], withBrain(vsFullTeams()[3], vsBrain{}))
		defer vsEnd(w, room3)
		vsSetAttr(room3, 0, water)
		vsSetAttr(room3, 1, earth)
		room3.memory().newTurn(room3.turn)
		c, ok = w.vsReverse(room3, foeAt(room3, 4), room3.b.F[4], 0, vsAliveSlots(room3, 1)[0])
		// 水 → 地吃亏；翻哪一边都行（翻我方：水变风，风克地；翻对面：地变火，水克火），两边收益一样
		if !ok || c.Magic.Func != "MAGIC_AttReverse" || c.Target != 20 && c.Target != 21 {
			t.Fatalf("极光该放（翻一整边，20 / 21）：%+v %v", c, ok)
		}
		// 脑子里没开属性反转：vsAct 不走
		mem.flipped[0] = map[int]bool{}
		if c, ok := w.vsAct(room, m, m.fight, 0, cloneRoleControl, vsDropFlag(4), focus, vsAliveSlots(room, 1)); ok && c.Magic != nil && c.Magic.Func == "MAGIC_AttReverse" {
			t.Errorf("没开属性反转：不该放")
		}
	})
}

// 对手控场这回合先手控住的目标：宠物的一击必杀按「控住的机率」算（vsControlPlan 的输入）。
func TestVsControlPlanLink(t *testing.T) {
	w, _, g := setup(t)
	host, _ := vsHero(t, w, "vsctl")
	w.Do(func() {
		tm := vsFullTeams()[0]
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		sleep := g.Battle.Magics[183] // 睡眠的精灵 Lv4
		ctl := foeAt(room, 1)         // 低敏控场
		clearAll(room)
		ctl.fight.cmd = &battle.Command{Kind: battle.Magic, Target: 15, Magic: sleep, MP: 0}
		plan := w.vsControlPlan(room, 0)
		if p := plan[15]; p <= 0 || p > 0.7 {
			t.Errorf("控场对 15 号放睡眠：机率该在 (0, 0.7]：%v", p)
		}
		if _, ok := plan[16]; ok {
			t.Errorf("没被控的人不该在计划里：%v", plan)
		}
		// 带进宠物的局面里
		pf := room.b.F[2+5]
		m := foeAt(room, 2)
		c := w.vsPetCtxFor(room, m, pf, 0, vsAliveSlots(room, 1), 15, 1, false, plan)
		found := false
		for _, u := range c.Enemies {
			if u.Slot == 15 {
				found = true
				if u.Ctl != plan[15] {
					t.Errorf("局面里 15 号的控住机率应是 %v：%v", plan[15], u.Ctl)
				}
			}
		}
		if !found {
			t.Errorf("局面里没有 15 号")
		}
		// 药 / 异常以外的咒术不算控住
		ctl.fight.cmd = &battle.Command{Kind: battle.Magic, Target: 15, Magic: g.Battle.Magics[139], MP: 0} // 毒雾
		if plan := w.vsControlPlan(room, 0); len(plan) != 0 {
			t.Errorf("毒雾不会让人动不了：%v", plan)
		}
	})
}

// 主人（真人）倒下的宠物自己随机行动，常常挑到防御：对手的破除防御分数里要算进去。
func TestVsGuardPOfFallenOwnerPet(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsfallen")
	team := vsDefaultTeam(5, 1.0)
	team.Brain = vsBrainAll()
	room, _ := vsBegin(t, w, e, 0, team)
	w.Do(func() {
		defer w.abandonBattle(e)
		pf := room.b.F[15+1-1+0]
		_ = pf
		m := foeAt(room, 11)
		my := room.b.F[11+5]
		enemies := vsAliveSlots(room, 0)
		c := w.vsPetCtxFor(room, m, my, 1, enemies, 0, 0, false, nil)
		var base float64
		for _, u := range c.Enemies {
			if u.Slot == 5 {
				base = u.GuardP
			}
		}
		room.b.F[0].HP = 0 // 本体（真人）倒下：他的宠物（5 号）自己随机行动
		c = w.vsPetCtxFor(room, m, my, 1, enemies, 0, 0, false, nil)
		for _, u := range c.Enemies {
			if u.Slot == 5 && u.GuardP < vsRandomGuard {
				t.Errorf("真人倒下的宠物常常挑到防御：GuardP %v → %v，应至少 %v", base, u.GuardP, vsRandomGuard)
			}
		}
	})
}
