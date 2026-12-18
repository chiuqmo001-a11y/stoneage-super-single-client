package world

import (
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 会看对手打法的守镜光与属性反转（vsbrain_react.go）的测试。

// vsSetAlt 把 me 普攻 focus 的「放弃的代价」（vsAltAttack）调到 want 上下：二分 focus 的防御。
func vsSetAlt(room *battleRoom, me, focus *battle.Fighter, want float64) {
	lo, hi := 0, 200000
	for i := 0; i < 40; i++ {
		mid := (lo + hi) / 2
		focus.Def, focus.FixDef = mid, mid
		if vsAltAttack(room.b, me, focus) > want {
			lo = mid
		} else {
			hi = mid
		}
	}
}

func TestVsObserveRecords(t *testing.T) {
	m := &vsMemory{}
	// 第一回合：10 号合击打 2 号两下（Coop 组 1）、11 号单发大招打 2 号、12 号连打 4 号三下（多段）、15 号用采光术打 3 号、同阵营互打不算
	m.observe([]battle.Event{
		{Actor: 10, Kind: battle.Attack, Target: 2, Result: battle.Normal, Damage: 300, Coop: 1},
		{Actor: 15, Kind: battle.Attack, Target: 2, Result: battle.Critical, Damage: 500, Coop: 1},
		{Actor: 11, Kind: battle.Attack, Target: 2, Result: battle.Normal, Damage: 1200, Skill: "一击必杀"},
		{Actor: 12, Kind: battle.Attack, Target: 4, Result: battle.Normal, Damage: 100, Skill: "三段攻击"},
		{Actor: 12, Kind: battle.Attack, Target: 4, Result: battle.Dodge, Skill: "三段攻击"},
		{Actor: 12, Kind: battle.Attack, Target: 4, Result: battle.Vanished, Skill: "三段攻击"},
		{Actor: 16, Kind: battle.Attack, Target: 3, Result: battle.Normal, Damage: 80, Skill: "采光术"},
		{Actor: 1, Kind: battle.Attack, Target: 2, Result: battle.Normal, Damage: 999},
	})
	r, turns := m.recent(2)
	if turns != 1 || r.hits != 3 || r.known != 3 || r.dmg != 2000 || r.maxDmg != 1200 || r.coop != 2 || r.multi != 0 {
		t.Errorf("2 号的受击汇总不对：%+v 回合 %d", r, turns)
	}
	r4, _ := m.recent(4)
	if r4.hits != 3 || r4.known != 1 || r4.dmg != 100 || r4.multi != 3 {
		t.Errorf("4 号被多段连打三下（一下闪、一下被守挡掉，伤害不知道）：%+v", r4)
	}
	if got := m.brokenBy(1); got != vsBreakAbsorb {
		t.Errorf("1 边用过采光术：%d", got)
	}
	if got := m.brokenBy(0); got != 0 {
		t.Errorf("0 边没用过打穿技能：%d", got)
	}
	// 第二回合：记忆合计最近两回合；第三回合：第一回合的被挤出去
	m.observe([]battle.Event{{Actor: 10, Kind: battle.Attack, Target: 2, Result: battle.Normal, Damage: 400, Skill: "穿透术"}})
	r, turns = m.recent(2)
	if turns != 2 || r.hits != 4 || r.dmg != 2400 {
		t.Errorf("两回合合计不对：%+v 回合 %d", r, turns)
	}
	if got := m.brokenBy(1); got != vsBreakAbsorb|vsBreakVanish {
		t.Errorf("最近两回合用过采光与穿透：%d", got)
	}
	m.observe(nil)
	r, _ = m.recent(2)
	if r.hits != 1 || r.dmg != 400 {
		t.Errorf("第三回合起第一回合的记录该被挤掉：%+v", r)
	}
	if got := m.brokenBy(1); got != vsBreakVanish {
		t.Errorf("采光术是两回合之前的事，不再算：%d", got)
	}
	// 打穿技能的名字要和数据里一致
	_, _, g := setup(t)
	for id, name := range map[int]string{609: "采光术", 610: "破镜重圆", 611: "穿透术"} {
		if g.Battle.Skills[id] == nil || g.Battle.Skills[id].Name != name {
			t.Errorf("技能 %d 的名字应是 %s：%+v", id, name, g.Battle.Skills[id])
		}
	}
}

func TestVsShieldGainSmart(t *testing.T) {
	// 少数几下大伤害（每下 800、每回合 1.5 下）与多人小伤害（每下 120、每回合 5 下）：同样的次数，挡掉的伤害差很多
	big, small := vsShieldGainSmart("无", 800, 1.5, false, 0), vsShieldGainSmart("无", 120, 5, false, 0)
	if big < 5*small {
		t.Errorf("大伤害的守该比小伤害的值钱得多：%.0f vs %.0f", big, small)
	}
	// 镜只管一下：被打得多也不会更值（封顶一次）；光和镜都比守的第一下值钱，守靠挡两下
	if a, b := vsShieldGainSmart("反", 500, 1, false, 0), vsShieldGainSmart("反", 500, 4, false, 0); b > a*1.001 {
		t.Errorf("镜只挡一下，被打多了也不更值：%.0f %.0f", a, b)
	}
	if vsShieldGainSmart("无", 500, 4, false, 0) <= vsShieldGainSmart("反", 500, 4, false, 0)*0.99 {
		t.Errorf("被连打时守（挡两下）该不比镜差")
	}
	// 对手用过专破这一种的技能：这一种打折，别的不受影响
	if got, base := vsShieldGainSmart("反", 500, 1.5, false, vsBreakReflect), vsShieldGainSmart("反", 500, 1.5, false, 0); got > base*0.31 {
		t.Errorf("对手用过破镜重圆：镜该打折：%.0f vs %.0f", got, base)
	}
	if got, base := vsShieldGainSmart("无", 500, 1.5, false, vsBreakReflect), vsShieldGainSmart("无", 500, 1.5, false, 0); got != base {
		t.Errorf("破镜重圆不影响守：%.0f vs %.0f", got, base)
	}
	if vsShieldGainSmart("无", 500, 1.5, false, vsBreakVanish) > vsShieldGainSmart("无", 500, 1.5, false, 0)*0.31 {
		t.Errorf("对手用过穿透术：守该打折")
	}
	if vsShieldGainSmart("吸", 500, 1.5, false, vsBreakAbsorb) > vsShieldGainSmart("吸", 500, 1.5, false, 0)*0.31 {
		t.Errorf("对手用过采光术：光该打折")
	}
	if vsShieldGainSmart("无", 500, 0, true, 0) != 0 {
		t.Errorf("没被打过就是 0")
	}
}

// 守镜光按对手的实际打法放：少数几下大伤害 → 放；多人小伤害 → 不放；对手专破这一种 → 不放这一种。
func TestVsShieldSmartReacts(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vssmart")
	w.Do(func() {
		tm := vsFullTeams()[3] // 1 号带守（1468）、2 号带镜（2520）、3 号带光（2519）
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		mem := room.memory()
		mem.newTurn(room.turn)
		room.turn = 3
		focus := vsAliveSlots(room, 1)[0]
		fo := room.b.F[focus]
		dps := foeAt(room, 1)
		healer := foeAt(room, 3)
		reset := func() {
			mem.shielded = map[int]bool{}
			mem.rec = [2][battle.Slots]vsHitRec{}
			mem.broke = [2][2]uint8{}
			mem.seen = 1
		}
		// 放弃一次普攻的代价调到 3000 上下：4 号（低敏医生）最近两下各 1300，守挡两下（再加救命）值得；被专破、打折到 0.3 就不值得
		for _, i := range []int{1, 3} {
			room.b.F[i].Atk, room.b.F[i].FixAtk = 30000, 30000
		}
		vsSetAlt(room, room.b.F[1], fo, 3000)
		reset()
		mem.rec[0][4] = vsHitRec{hits: 2, known: 2, dmg: 2600, maxDmg: 1300}
		c, ok := w.vsShieldSmart(room, dps, room.b.F[1], 0, focus)
		if !ok || c.Target != 4 || c.Magic.ID != 270 {
			t.Fatalf("大伤害打 4 号：1 号该给它上守：%+v %v", c, ok)
		}
		// 同样 6 下但每下只有 60（多人小伤害 / 多段碎片）：挡一次次数只挡 60，不值得
		reset()
		mem.rec[0][4] = vsHitRec{hits: 6, known: 6, dmg: 360, maxDmg: 90, coop: 6}
		if c, ok := w.vsShieldSmart(room, dps, room.b.F[1], 0, focus); ok {
			t.Errorf("多人小伤害：不该放：%+v", c)
		}
		// 对手最近用过穿透术：守被专破，不放守
		reset()
		mem.rec[0][4] = vsHitRec{hits: 2, known: 2, dmg: 2600, maxDmg: 1300}
		mem.broke[0][1] = vsBreakVanish
		if c, ok := w.vsShieldSmart(room, dps, room.b.F[1], 0, focus); ok {
			t.Errorf("对手用过穿透术：1 号的守不该放：%+v", c)
		}
		// 3 号带光：对手用过采光术就不放光；没用过就放
		reset()
		mem.rec[0][2] = vsHitRec{hits: 2, known: 2, dmg: 2600, maxDmg: 1300}
		fo.Def, fo.FixDef = 200000, 200000 // 放弃的普攻几乎不亏
		if c, ok := w.vsShieldSmart(room, healer, room.b.F[3], 0, focus); !ok || c.Magic.ID != 250 {
			t.Errorf("大伤害：3 号该上光：%+v %v", c, ok)
		}
		reset()
		mem.rec[0][2] = vsHitRec{hits: 2, known: 2, dmg: 2600, maxDmg: 1300}
		mem.broke[0][1] = vsBreakAbsorb
		fo.Def, fo.FixDef = 0, 0 // 放弃的普攻值钱了：被专破打了折的光不值得
		if c, ok := w.vsShieldSmart(room, healer, room.b.F[3], 0, focus); ok && c.Magic.ID == 250 {
			t.Errorf("对手用过采光术：不该上光：%+v", c)
		}
		// 目标身上已经有次数、没被打过：不放
		reset()
		room.b.F[4].Absorb = 1
		mem.rec[0][4] = vsHitRec{hits: 2, known: 2, dmg: 2600, maxDmg: 1300}
		if c, ok := w.vsShieldSmart(room, dps, room.b.F[1], 0, focus); ok && c.Target == 4 {
			t.Errorf("已有光：不重复：%+v", c)
		}
		room.b.F[4].Absorb = 0
		reset()
		if c, ok := w.vsShieldSmart(room, dps, room.b.F[1], 0, focus); ok {
			t.Errorf("没人挨过打、不是开场：不该放：%+v", c)
		}
	})
}

// 进攻方的反应：目标身上有光 / 镜 / 守，全队集火改打没有的人；都有才照旧。
func TestVsAttackerAvoidsShielded(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsavoid")
	w.Do(func() {
		tm := vsFullTeams()[1]
		for _, smart := range []bool{true, false} {
			b := vsBrainAll()
			b.Detour = smart
			room := vsBoth(t, w, host, withBrain(tm, b), withBrain(tm, vsBrain{}))
			enemies := vsAliveSlots(room, 1)
			bulk(room, 0)
			bulk(room, 1)
			clearAll(room)
			w.submitCloneCommands(room, 0)
			c0 := foeAt(room, 0).fight.cmd
			if c0 == nil || c0.Kind != battle.Attack {
				t.Fatalf("0 号该普攻：%+v", c0)
			}
			first := c0.Target
			room.b.F[first].Reflect = 1 // 集火目标身上有镜
			clearAll(room)
			w.submitCloneCommands(room, 0)
			c1 := foeAt(room, 0).fight.cmd
			if smart && (c1.Target == first || room.b.F[c1.Target].Reflect > 0) {
				t.Errorf("会反应的脑子：目标有镜该改打别人：%d → %d", first, c1.Target)
			}
			if !smart && c1.Target != first {
				t.Errorf("不会反应的脑子照旧打原目标：%d → %d", first, c1.Target)
			}
			// 对面每个人身上都有镜：照旧
			for _, s := range enemies {
				room.b.F[s].Reflect = 1
			}
			clearAll(room)
			w.submitCloneCommands(room, 0)
			if c := foeAt(room, 0).fight.cmd; c == nil || c.Kind != battle.Attack {
				t.Errorf("都有镜时照旧打：%+v", c)
			}
			vsEnd(w, room)
		}
	})
	// 纯函数
	b := battle.New(nil)
	for i, v := range []int{0, 1, 0, 2} { // 15 没有；16 有镜；17 没有；18 有守
		f := &battle.Fighter{Slot: 15 + i, HP: 100, MaxHP: 100, Player: true}
		switch i {
		case 1:
			f.Reflect = v
		case 3:
			f.Vanish = v
		}
		b.Add(f)
	}
	got := vsAvoidShielded(b, []int{15, 16, 17, 18})
	if len(got) != 3 || got[0] != 15 || got[1] != 17 || got[2] != 18 {
		t.Errorf("去掉有镜的 16，有守的 18 不躲：%v", got)
	}
}

// 宠物打分对光镜守的反应（进攻方）：镜 → 一击必杀单发会被全额弹回，改打没镜的人；光 → 避开；守 → 多段去耗。
func TestVsScoreAttackerReacts(t *testing.T) {
	mirror := vsTestUnit(15, vsFlatDmg(300))
	mirror.Reflect = 1
	plain := vsTestUnit(16, vsFlatDmg(300))
	plain.Dodge = 0.5 // 一击必杀对没镜的这个人打中率只有一半，但被弹回来更糟
	c := vsTestCtx(mirror, plain)
	c.Mates = 0
	got, tgt := vsBest(c, "一击必杀")
	if tgt == 15 {
		t.Errorf("目标有镜：一击必杀不该打它（%s → %d）", got, tgt)
	}
	for _, shield := range []string{"absorb"} {
		u := vsTestUnit(15, vsFlatDmg(300))
		u.Absorb = 1
		c := vsTestCtx(u, plain)
		c.Focus = 0
		c.Mates = 0
		if _, tg := vsBest(c, "一击必杀", "背水"); tg == 15 {
			t.Errorf("目标有光（%s）：大伤害会送过去回血，不该打它", shield)
		}
	}
	guard := vsTestUnit(15, vsFlatDmg(300))
	guard.Vanish = 2
	c = vsTestCtx(guard)
	c.Mates = 0
	if got, _ := vsBest(c, "一击必杀", "背水", "三段"); got != "三段" {
		t.Errorf("目标有守：该用多段去耗，选了 %s", got)
	}
}

// 属性反转：看最近两回合实际被打的人加权，门槛不再是 4 倍。
func TestVsReverseSmartWeights(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsrevsmart")
	w.Do(func() {
		tm := vsFullTeams()[0] // 0 号带彩虹（1269）
		room := vsBoth(t, w, host, tm, withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		m, me := foeAt(room, 0), room.b.F[0]
		focus := vsAliveSlots(room, 1)[0]
		mem := room.memory()
		mem.newTurn(room.turn)
		water, earth := [4]int{0, 100, 0, 0}, [4]int{100, 0, 0, 0}
		vsSetAttr(room, 0, water)
		vsSetAttr(room, 1, earth)
		for i := 0; i < 10; i++ { // 我方打得动（伤害不为 0），属性收益才看得出来
			if f := room.b.F[i]; f != nil {
				f.Atk, f.FixAtk = 6000, 6000
			}
		}
		// 加权：被打到的位置权重大
		mem.seen = 1
		mem.rec[0][12] = vsHitRec{hits: 3}
		if wt := w.vsWeights(room); wt(12) != 7 || wt(11) != 1 {
			t.Errorf("权重 1 + 2×下数：%v %v", wt(12), wt(11))
		}
		// 我方吃亏（水打地）：最近一直在打 12 号，翻 12 号对我方收益最大
		// 一直在打 12 号：翻 12 号的收益按实际打到的人加权后比一视同仁时大
		f12 := room.b.F[12]
		flip12 := func(x *battle.Fighter) bool { return x == f12 }
		plain := w.vsGain(room, 0, room.b.F[focus], vsWhatIf{flip: flip12}, vsWhatIf{})
		weighted := w.vsGain(room, 0, room.b.F[focus], vsWhatIf{flip: flip12, wt: w.vsWeights(room)}, vsWhatIf{wt: w.vsWeights(room)})
		if !(weighted > 0 && plain > 0) {
			t.Errorf("我方吃亏，翻 12 号该有收益：%.0f %.0f", plain, weighted)
		}
		c, ok := w.vsReverseWith(room, m, me, 0, focus, true)
		if !ok || c.Magic.Func != "MAGIC_AttReverse" || c.Target < battle.SideOffset || c.Target >= 2*battle.SideOffset {
			t.Errorf("我方吃亏：该翻对面一个人：%+v %v", c, ok)
		}
		// 我方占便宜（地打水）：不翻
		mem.flipped[0] = map[int]bool{}
		vsSetAttr(room, 0, earth)
		vsSetAttr(room, 1, water)
		if c, ok := w.vsReverseWith(room, m, me, 0, focus, true); ok {
			t.Errorf("占便宜：不该翻：%+v", c)
		}
	})
}

func TestVsStyleSkillAndValidation(t *testing.T) {
	_, _, g := setup(t)
	f := &battle.Fighter{Slot: 5, Pet: true}
	f.Skills[0], f.Skills[1], f.Skills[2], f.Skills[3], f.Skills[4] = g.Battle.Skills[1], g.Battle.Skills[40], g.Battle.Skills[51], g.Battle.Skills[11], g.Battle.Skills[541]
	if sk := vsStyleSkill(f, 1); sk == nil || sk.ID != 40 {
		t.Errorf("重击流：一击必杀优先：%+v", sk)
	}
	if sk := vsStyleSkill(f, 2); sk == nil || sk.ID != 541 {
		t.Errorf("多段流：狂暴优先：%+v", sk)
	}
	f.Slot = 6
	if sk := vsStyleSkill(f, 3); sk == nil {
		t.Errorf("混合流有技能")
	}
	f2 := &battle.Fighter{Slot: 5, Pet: true}
	f2.Skills[0] = g.Battle.Skills[1]
	if sk := vsStyleSkill(f2, 1); sk != nil {
		t.Errorf("没有对应技能就不用：%+v", sk)
	}
	// 打法脚本只有测试能设：正式校验拒绝
	w, _, _ := setup(t)
	vsHero(t, w, "vsstyleval")
	tm := vsDefaultTeam(1, 1.0)
	tm.Brain.Style = 1
	w.Do(func() {
		if err := w.validateVsTeam(&tm); err == nil {
			t.Errorf("Style 不该过正式校验")
		}
	})
	_ = data.Skill{}
}
