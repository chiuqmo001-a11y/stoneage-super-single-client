package world

import (
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 陪打队友的三处改动（用户 2026-12-01 定）：
//  1. 头目战配置 / 刷怪配置看玩家选的预设（本体的 cloneBossMode），不看这场战斗是谁开的；
//  2. 头目战配置才是 5 转 140 级、整套档案装备；刷怪配置回到「等级、转数、总点数、装备跟本体走」，名字颜色随机；
//  3. 分身的出战宠被打飞后，人物下一个能行动的回合换上备用宠。

// cloneStatusLine 打一次 /clone info，取回聊天栏那行【分身配置】状态摘要（其他操作不再自动打这一行，2026-12-02）。
func cloneStatusLine(w *World, e *entity, cl *fakeClient) string {
	cl.take()
	w.handleCloneAndWarpCmd(e, "/clone info")
	return lastCloneStatus(cl)
}

// lastCloneStatus 取最近一条【分身配置】状态消息。
func lastCloneStatus(cl *fakeClient) string {
	out := ""
	for _, m := range cl.take() {
		if c, ok := m.(*proto.ChatMsg); ok && strings.HasPrefix(c.Text, "【分身配置】") {
			out = c.Text
		}
	}
	return out
}

// grindMateOK 检查 m 是刷怪配置的样子：等级、转数、总点数跟本体，装备抄本体，名字颜色是自己抽的那个，配点是定位风格（不套档案）。
func grindMateOK(t *testing.T, w *World, e, m *entity) {
	t.Helper()
	if m.char.Level != e.char.Level || m.level != e.char.Level || m.char.Trans != e.char.Trans {
		t.Fatalf("刷怪配置：等级、转数跟本体 Lv%d %d转：Lv%d %d转", e.char.Level, e.char.Trans, m.char.Level, m.char.Trans)
	}
	if heroTotal(m) != heroTotal(e) || m.char.Points != 0 {
		t.Fatalf("刷怪配置：总点数 = 本体四项加没分配的点 %d：%d", heroTotal(e), heroTotal(m))
	}
	for _, slot := range []int{data.SlotBody, data.SlotArm, data.SlotHead} {
		a, b := e.inv[slot], m.inv[slot]
		if (a == nil) != (b == nil) || a != nil && a.ID != b.ID {
			t.Fatalf("刷怪配置：装备抄本体（栏位 %d）：%+v / %+v", slot, a, b)
		}
	}
	if m.dispTrans != m.cloneMate.trans || m.info().Trans != m.cloneMate.trans-1 {
		t.Fatalf("刷怪配置：名字颜色用自己抽的转数 %d：dispTrans=%d info=%d", m.cloneMate.trans, m.dispTrans, m.info().Trans)
	}
	style := cloneStyleFor(m.cloneRole, m.cloneMate.trait)
	if m.cloneRole == cloneRoleHealer {
		style = cloneHealerStyleFor(e, m, m.cloneMate.trait)
	}
	want := cloneAllocate(heroTotal(e), style.w)
	if got := [4]int{m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex}; got != want {
		t.Fatalf("刷怪配置：配点用定位风格 %v：%v", want, got)
	}
}

// bossMateOK 检查 m 是头目战配置的样子：5 转 140 级 625 点、整套档案装备、名字颜色是 5 转。
func bossMateOK(t *testing.T, m *entity) {
	t.Helper()
	if m.char.Level != cloneMateLevel || m.level != cloneMateLevel || m.char.Trans != cloneMateTrans || heroTotal(m) != cloneMatePoints || m.char.Points != 0 {
		t.Fatalf("头目战配置：应是 %d 级 %d 转 %d 点：Lv%d %d转 %d点", cloneMateLevel, cloneMateTrans, cloneMatePoints, m.char.Level, m.char.Trans, heroTotal(m))
	}
	if b := m.inv[data.SlotBody]; b == nil || b.ID != cloneArmorItem {
		t.Fatalf("头目战配置：铠应是真．灵力铠：%+v", b)
	}
	if h := m.inv[data.SlotHead]; h == nil || h.ID != cloneHelmetItem {
		t.Fatalf("头目战配置：头盔应是统一的那顶：%+v", h)
	}
	if m.dispTrans != cloneMateTrans+1 || m.info().Trans != cloneMateTrans {
		t.Fatalf("头目战配置：名字颜色应是 5 转：dispTrans=%d info=%d", m.dispTrans, m.info().Trans)
	}
}

// 默认是刷怪配置；/clone preset boss 后现有分身马上变成 5 转 140 级 + 整套档案装备，/clone preset grind 再变回来；
// 状态消息写明现在是哪种配置；分身队解散（/clone clear、队长散队）复位成刷怪，新建的队伍从刷怪开始。
func TestCloneGrindDefaultAndPresetSwitch(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "presetsw", 40, 35, 38)
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		e.char.Trans = 2
		e.inv[data.SlotBody] = w.newItem(g.Items[29902]) // 本体穿新手滋润铠
		e.inv[data.SlotArm] = w.newItem(g.Items[5072])
		w.cloneAdd(e, partyMax-1)
		if e.cloneBossMode {
			t.Fatal("新建的分身队默认是刷怪配置")
		}
		if s := cloneStatusLine(w, e, cl); !strings.Contains(s, "配置=刷怪") {
			t.Fatalf("状态消息应写明刷怪配置：%q", s)
		}
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m)
		}

		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		if !e.cloneBossMode {
			t.Fatal("preset boss 应切到头目战配置")
		}
		if s := cloneStatusLine(w, e, cl); !strings.Contains(s, "配置=头目") {
			t.Fatalf("状态消息应写明头目战配置：%q", s)
		}
		for _, m := range mates(e) {
			bossMateOK(t, m)
		}
		if r := []string{mates(e)[0].cloneRole, mates(e)[1].cloneRole, mates(e)[2].cloneRole, mates(e)[3].cloneRole}; r[0] != cloneRoleDPS || r[2] != cloneRoleControl || r[3] != cloneRoleHealer {
			t.Fatalf("preset boss 的阵容：%v", r)
		}

		// 切回刷怪：等级、转数、总点数、装备、颜色都回到跟本体走
		w.handleCloneAndWarpCmd(e, "/clone preset grind")
		if e.cloneBossMode {
			t.Fatal("preset grind 应切回刷怪配置")
		}
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m)
		}
		// 本体升级后刷怪配置的分身跟着升（5 转 140 的档案规则不在这里）
		e.char.Level += 3
		w.alignCloneMates(e)
		for _, m := range mates(e) {
			if m.char.Level != 43 {
				t.Fatalf("刷怪配置跟本体升级：Lv%d", m.char.Level)
			}
		}

		// 照抄本人开着时两种配置都照旧照抄
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		for _, m := range mates(e) {
			mirrorSame(t, w, e, m)
		}
		w.handleCloneAndWarpCmd(e, "/clone preset grind")
		for _, m := range mates(e) {
			mirrorSame(t, w, e, m)
		}
		w.handleCloneAndWarpCmd(e, "/clone mirror off")

		// 解散：/clone clear 复位成刷怪；新建的队伍从刷怪开始
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.handleCloneAndWarpCmd(e, "/clone clear")
		if e.cloneBossMode {
			t.Fatal("/clone clear 后应复位成刷怪配置")
		}
		w.cloneAdd(e, 2)
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m)
		}
		// 队长散队（leaveParty）、最后一个分身走掉（队伍没了）也复位
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.leaveParty(e, false)
		if e.cloneBossMode {
			t.Fatal("队长散队后应复位成刷怪配置")
		}
		w.cloneAdd(e, 1)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.leaveParty(mates(e)[0], false)
		if e.party != nil || e.cloneBossMode {
			t.Fatalf("最后一个分身离队、队伍没了，应复位成刷怪配置：party=%v boss=%v", e.party != nil, e.cloneBossMode)
		}
	})
}

// 战斗中切预设：战斗里的分身不动，战后（或下一场开打前）才对齐。
func TestCloneProfileSwitchInBattle(t *testing.T) {
	w, e, _, _ := aiSetup(t, false, false)
	w.Do(func() {
		before := map[*entity]int{}
		for _, m := range mates(e) {
			before[m] = m.char.Level
		}
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		for _, m := range mates(e) {
			if m.char.Level != before[m] || m.fight == nil {
				t.Fatalf("战斗中的分身等这场打完再换：Lv%d", m.char.Level)
			}
		}
		w.abandonBattle(e)
		// 下一场开打前（joinRoom）对齐：不用手动 /clone sync
		ene := petEnemy(t, w.game, 1)
		f := enemyFighter(w, ene, 20, 15)
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, func(string, []*entity) {})
		for _, m := range mates(e) {
			bossMateOK(t, m)
			if fl := m.fight.b.F[m.fight.slot]; fl.Level != cloneMateLevel {
				t.Fatalf("战斗里应是 140 级：%d", fl.Level)
			}
		}
		w.abandonBattle(e)
	})
}

// 刷怪配置 + NPC 开的战斗：不补气、不扣石币；默认不锁主将（取前排第一个）；奶妈要有人 < 35% 才补，40% 不补。
func TestCloneGrindConfigNPCFight(t *testing.T) {
	w, e, room, _ := aiSetup(t, false, true) // 刷怪配置，NPC 开的战斗
	w.Do(func() {
		if room.npc == nil || e.cloneBossMode {
			t.Fatal("前提：NPC 开的战斗、刷怪配置")
		}
		fast, slow := e.party.slots[3], e.party.slots[4]
		for _, m := range room.members {
			if m.isClone && m.cloneRole == cloneRoleDPS && m.fight.cmd.Target != 19 {
				t.Fatalf("刷怪配置开场不锁主将（15），取前排第一个 19：%+v", m.fight.cmd)
			}
		}
		// 第一回合慢奶不预先放全体恢复（头目战配置才有）
		if c := slow.fight.cmd; c != nil && c.Kind == battle.Magic {
			t.Fatalf("刷怪配置第一回合慢奶不该开场兜底：%+v", c)
		}
		// 不补气、不扣石币
		room.turn = 1
		e.char.Gold = 1000
		for n := 0; n < cloneRefillMax+2; n++ {
			for _, m := range []*entity{fast, slow} {
				room.b.F[m.fight.slot].MP = 10
			}
			aiClear(room)
			w.submitCloneCommands(room, 0)
			for _, m := range []*entity{fast, slow} {
				if c := m.fight.cmd; c != nil && c.Kind == battle.UseItem {
					t.Fatalf("刷怪配置不补气：%+v", c)
				}
			}
		}
		if e.char.Gold != 1000 || room.mpRefills != 0 {
			t.Fatalf("刷怪配置不扣石币：石币 %d 补气 %d 次", e.char.Gold, room.mpRefills)
		}
		for _, m := range []*entity{fast, slow} {
			room.b.F[m.fight.slot].MP = 100
		}
		// 补血线 35%：两个单位 40%（头目战配置会放，55% 的老线也会放）不补，去合击
		for _, slot := range []int{0, 1} {
			room.b.F[slot].HP = room.b.F[slot].MaxHP * 40 / 100
		}
		aiClear(room)
		w.submitCloneCommands(room, 0)
		for _, m := range []*entity{fast, slow} {
			if c := m.fight.cmd; c == nil || c.Kind != battle.Attack {
				t.Fatalf("40%% 高于 35%% 线，奶妈不补：%+v", c)
			}
		}
		// 一个单位掉到 30%：补
		room.b.F[1].HP = room.b.F[1].MaxHP * 30 / 100
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := fast.fight.cmd; c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Recovery" {
			t.Fatalf("有人 30%% 低于 35%% 线，奶妈应补：%+v", c)
		}
		// 宠物也算：人满血、主号的宠物 30%
		room.b.F[1].HP = room.b.F[1].MaxHP
		room.b.F[0].HP = room.b.F[0].MaxHP
		room.b.F[5].HP = room.b.F[5].MaxHP * 30 / 100
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := fast.fight.cmd; c == nil || c.Kind != battle.Magic {
			t.Fatalf("宠物 30%% 也要补：%+v", c)
		}
		w.abandonBattle(e)
	})
}

// 头目战配置 + 普通遇敌（不是 NPC 开的）：照头目战打法——补气扣石币、锁主将、慢奶开场兜底；NPC 开不开不影响。
func TestCloneBossConfigIgnoresWhoStartedFight(t *testing.T) {
	w, e, room, _ := aiSetup(t, true, false) // 头目战配置，普通遇敌
	w.Do(func() {
		if room.npc != nil || !e.cloneBossMode {
			t.Fatal("前提：普通遇敌、头目战配置")
		}
		for _, m := range room.members {
			if m.isClone && m.cloneRole == cloneRoleDPS && m.fight.cmd.Target != 15 {
				t.Fatalf("头目战配置开场锁等级最高的 15：%+v", m.fight.cmd)
			}
		}
		slow := e.party.slots[4]
		if c := slow.fight.cmd; c == nil || c.Kind != battle.Magic || c.Target < 20 {
			t.Fatalf("头目战配置第一回合慢奶应预先放全体恢复：%+v", c)
		}
		room.turn = 1
		e.char.Gold = 1000
		room.b.F[slow.fight.slot].MP = 10
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := slow.fight.cmd; c == nil || c.Kind != battle.UseItem || e.char.Gold != 900 {
			t.Fatalf("头目战配置应补气扣 100 石币：%+v 石币 %d", c, e.char.Gold)
		}
		w.abandonBattle(e)
	})
}

// 骑宠的血也算：刷怪配置下人物满血、骑宠 < 35% 要补（对骑着的人放恢复，回复按缺的比例分给骑宠）；骑宠 40% 不补；骑宠落马（补不到了）不算。
func TestCloneGrindHealCountsRidePet(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "rideheal", 100, 80, 90)
	if g.Items[1292] == nil {
		t.Skip("没有真．灵力铠")
	}
	equipMagicItem(w, id, g.Items[1292])
	ene := petEnemy(t, g, 1)
	w.Do(func() {
		e := w.players[id]
		e.char.MP = 100
		w.cloneAdd(e, 1)
		w.cloneSetRole(e, "1", "healer")
		f := enemyFighter(w, ene, 20, 19)
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room := e.fight.room
		healer := e.party.slots[1]
		me := room.b.F[0]
		if me.Ride == nil || me.Ride.MaxHP <= 0 {
			t.Fatalf("前提：本体骑着宠物，战斗里有骑宠血条：%+v", me.Ride)
		}
		// 骑宠 40%：不补
		me.Ride.HP = me.Ride.MaxHP * 40 / 100
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := healer.fight.cmd; c == nil || c.Kind != battle.Attack {
			t.Fatalf("骑宠 40%% 不补：%+v", c)
		}
		// 骑宠 30%、人满血：补，且回复真的落到骑宠身上
		me.Ride.HP = me.Ride.MaxHP * 30 / 100
		before := me.Ride.HP
		aiClear(room)
		w.submitCloneCommands(room, 0)
		c := healer.fight.cmd
		if c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Recovery" {
			t.Fatalf("骑宠 30%% 应补：%+v", c)
		}
		e.fight.cmd = &battle.Command{Kind: battle.Guard, Target: -1}
		e.fight.petCmd = &battle.Command{Kind: battle.Guard, Target: -1}
		w.resolveTurn(room)
		if room.b.F[0].Ride.HP <= before {
			t.Fatalf("恢复精灵应回到骑宠身上：%d → %d", before, room.b.F[0].Ride.HP)
		}
		// 骑宠落马（HP 0、这场补不到了）：不算
		me = room.b.F[0]
		me.Ride.HP, me.Ride.Fell = 0, true
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := healer.fight.cmd; c == nil || c.Kind != battle.Attack {
			t.Fatalf("骑宠落马后不算：%+v", c)
		}
		w.abandonBattle(e)
	})
}

// ---------------- 被打飞后换备用宠 ----------------

// flyPet 模拟 m 的出战宠被打飞：战斗者 HP 归零、Flown，再走 afterTurn 里真正处理击飞事件的那一段（收回、Escaped）。
func flyPet(w *World, m *entity) {
	ft := m.fight
	pf := ft.b.F[ft.slot+5]
	pf.HP, pf.Flown = 0, true
	w.afterTurn(m, []battle.Event{{Kind: battle.Attack, Actor: 0, Target: ft.slot + 5, Guardian: -1, Fly: 2}})
}

// resolveQuiet 让全队都防御一回合并结算（敌人只会防御，不会打人）。
func resolveQuiet(w *World, room *battleRoom, e *entity, keepClone map[*entity]bool) {
	e.fight.cmd = &battle.Command{Kind: battle.Guard, Target: -1}
	if e.fight.petCmd == nil && e.fight.b.F[e.fight.slot+5].Alive() {
		e.fight.petCmd = &battle.Command{Kind: battle.Guard, Target: -1}
	}
	for _, m := range room.members {
		if m.isClone && !keepClone[m] {
			if m.fight.cmd == nil {
				m.fight.cmd = &battle.Command{Kind: battle.Guard, Target: -1}
			}
		}
	}
	w.resolveTurn(room)
}

func swapSetup(t *testing.T, bossMode bool) (w *World, e *entity, room *battleRoom) {
	t.Helper()
	w, e, room, _ = aiSetup(t, bossMode, false)
	return
}

// 出战宠被打飞：下一个能行动的回合换上备用宠（先 0 格自己的战宠、再 3 格备用宠；都没了就不换）；真的把回合跑起来，
// 事件里有收回（PetIn）和叫出（PetOut）；战后宠物栏是齐的、满血的，下一场开打前宠物都在。
func TestCloneSwapsFlownPet(t *testing.T) {
	for _, bossMode := range []bool{false, true} { // 两种配置都一样
		w, e, room := swapSetup(t, bossMode)
		w.Do(func() {
			m := e.party.slots[1] // 输出分身
			mt := m.cloneMate
			if mt.spare == nil || len(mt.spares) != 2 || mt.spares[0] != 0 || mt.spares[1] != 3 {
				t.Fatalf("前提：备用宠 3 格、可换的是 0 格和 3 格：%+v", mt.spares)
			}
			if m.pets.Battle != 0 || m.pets.Pets[0] == nil || m.pets.Pets[3] == nil {
				t.Fatalf("前提：0 格出战、3 格备用：battle=%d", m.pets.Battle)
			}
			if m.pets.Pets[3].Level != m.pets.Pets[0].Level || m.pets.Pets[3].HP <= 0 {
				t.Fatalf("备用宠等级应同出战宠、满血：%d / %d HP%d", m.pets.Pets[3].Level, m.pets.Pets[0].Level, m.pets.Pets[3].HP)
			}
			spareName := m.pets.Pets[3].displayName()
			ft := m.fight
			room.turn = 1

			// 第 1 次被打飞：0 格是开场出战的，换 3 格
			flyPet(w, m)
			if m.pets.Battle != -1 || !room.b.F[ft.slot+5].Escaped {
				t.Fatalf("被打飞后宠物收回：battle=%d", m.pets.Battle)
			}
			aiClear(room)
			w.submitCloneCommands(room, 0)
			c := m.fight.cmd
			if c == nil || c.Kind != battle.PetSwap || c.Swap == nil || ft.swapTo != 3 {
				t.Fatalf("宠物被打飞后下一回合应换上 3 格备用宠：%+v swapTo=%d", c, ft.swapTo)
			}
			if m.fight.petCmd != nil {
				t.Fatalf("飞走的宠物不再下指令：%+v", m.fight.petCmd)
			}
			resolveQuiet(w, room, e, map[*entity]bool{m: true})
			nf := room.b.F[ft.slot+5]
			if nf == nil || !nf.Alive() || nf.Name != spareName || ft.pet != 3 || m.pets.Battle != 3 || !ft.petUsed[3] {
				t.Fatalf("应换上备用宠 %q：%+v pet=%d battle=%d", spareName, nf, ft.pet, m.pets.Battle)
			}

			// 换上的宠物这回合不行动，下一回合正常出手；人物这回合不再换宠
			aiClear(room)
			w.submitCloneCommands(room, 0)
			if c := m.fight.cmd; c == nil || c.Kind == battle.PetSwap {
				t.Fatalf("宠物在场就不换：%+v", c)
			}
			if m.fight.petCmd == nil {
				t.Fatal("换上的备用宠下一回合应出手")
			}

			// 第 2 次被打飞：0 格出过场、3 格出过场 → 没有可换的
			flyPet(w, m)
			aiClear(room)
			w.submitCloneCommands(room, 0)
			if c := m.fight.cmd; c == nil || c.Kind == battle.PetSwap {
				t.Fatalf("备用宠也飞了：不再换：%+v", c)
			}
			if m.cloneMate.spares[0] != 0 || ft.petUsed[0] != true {
				t.Fatalf("0 格开场出过场：%v", ft.petUsed)
			}

			// 战后：宠物栏照旧是齐的、满血的（被打飞的宠物不会下一场就没了）
			w.endBattle(room, 1)
			if m.fight != nil {
				t.Fatal("战斗应已结束")
			}
			if m.pets.Battle != 0 || m.pets.Pets[0] == nil || m.pets.Pets[3] == nil {
				t.Fatalf("战后宠物栏应是齐的：battle=%d", m.pets.Battle)
			}
			for _, s := range []int{0, 3} {
				if p := m.pets.Pets[s]; p.HP != w.petMaxHP(p) {
					t.Fatalf("战后 %d 格宠物应满血：%d/%d", s, p.HP, w.petMaxHP(p))
				}
			}
			// 下一场开打前：分身的出战宠在场、满血
			ene := petEnemy(t, w.game, 1)
			f := enemyFighter(w, ene, 20, 19)
			f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
			w.startBattleWith(e, []*battle.Fighter{f}, nil, func(string, []*entity) {})
			for _, cl := range mates(e) {
				pf := cl.fight.b.F[cl.fight.slot+5]
				if pf == nil || !pf.Alive() || pf.HP != pf.MaxHP || cl.fight.pet != 0 || !cl.fight.petUsed[0] || cl.fight.petUsed[3] {
					t.Fatalf("下一场分身的宠物应在场满血：%+v", pf)
				}
			}
			w.abandonBattle(e)
		})
	}
}

// 出战的是 2 格指派宠：0 格自己的战宠也养到同等级放着当备用，先换 0 格、再换 3 格；备用宠的物种抽一次就固定，不每场重抽。
func TestCloneSwapAfterAssignedPet(t *testing.T) {
	w, e, room := swapSetup(t, false)
	w.Do(func() {
		w.abandonBattle(e)
		// 本体再带一只 20 级的宠物，指派给 1 号分身
		low := w.createAuthenticPet(55, e.char.ID, false)
		for low.Level < 20 {
			low.Level++
			w.petLevelUp(low)
		}
		low.HP = w.petMaxHP(low)
		slot := w.addPet(e, low)
		m := e.party.slots[1]
		w.cloneSetPet(e, "1", strconv.Itoa(slot))
		mt := m.cloneMate
		if m.pets.Battle != 2 || m.pets.Pets[2] == nil || m.pets.Pets[2].Level != 20 {
			t.Fatalf("前提：2 格指派宠出战 Lv20：battle=%d", m.pets.Battle)
		}
		p0, p3 := m.pets.Pets[0], m.pets.Pets[3]
		if p0 == nil || p3 == nil || p0.Level != 20 || p3.Level != 20 || p0.HP <= 0 || p3.HP <= 0 {
			t.Fatalf("指派宠出战时，0 格自己的战宠与 3 格备用宠都要养到同等级（Lv20）放着：%+v %+v", p0, p3)
		}
		spareTemp, spareEid := p3.TempNo, mt.spare.eid
		w.alignCloneMates(e)
		w.alignCloneMates(e)
		if mt.spare.eid != spareEid || m.pets.Pets[3].TempNo != spareTemp {
			t.Fatal("备用宠抽一次就固定，不每场重抽")
		}

		ene := petEnemy(t, w.game, 1)
		f := enemyFighter(w, ene, 20, 19)
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, func(string, []*entity) {})
		room = e.fight.room
		room.turn = 1
		ft := m.fight
		for _, want := range []int{0, 3} { // 按 0 格、3 格的顺序
			flyPet(w, m)
			aiClear(room)
			w.submitCloneCommands(room, 0)
			if c := m.fight.cmd; c == nil || c.Kind != battle.PetSwap || ft.swapTo != want {
				t.Fatalf("应换 %d 格：%+v swapTo=%d", want, c, ft.swapTo)
			}
			resolveQuiet(w, room, e, map[*entity]bool{m: true})
			if ft.pet != want {
				t.Fatalf("换上后出战格位应是 %d：%d", want, ft.pet)
			}
		}
		flyPet(w, m)
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := m.fight.cmd; c == nil || c.Kind == battle.PetSwap {
			t.Fatalf("都用过了不再换：%+v", c)
		}
		w.abandonBattle(e)
	})
}

// 奶妈：宠物倒下（没被打飞）照旧先复活，被打飞的复活不了、换宠；她自己的宠物被打飞时，先复活倒下的、抬血，没别的事才换。
func TestCloneHealerReviveBeforeSwap(t *testing.T) {
	w, e, room := swapSetup(t, true)
	w.Do(func() {
		fast := e.party.slots[3]
		fast.inv[data.SlotDeco1] = w.newItem(w.game.Items[2902]) // 复活精灵 Lv4（700）
		room.turn = 1
		flyPet(w, fast)    // 奶妈自己的宠物被打飞
		room.b.F[5].HP = 0 // 主号的宠物只是倒下（没被打飞）
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := fast.fight.cmd; c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Ressurect" || c.Target != 5 {
			t.Fatalf("能复活的先复活（主号的宠物）：%+v", c)
		}
		// 倒下的被飞走的宠物不再当成「能复活」的：位置 5 也被打飞了就不救，奶妈换宠
		room.b.F[5].Flown = true
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := fast.fight.cmd; c == nil || c.Kind != battle.PetSwap {
			t.Fatalf("没有能复活的了，奶妈应换宠：%+v", c)
		}
		w.abandonBattle(e)
	})
}

// 照抄本人的分身没有备用宠：宠物被打飞也不换。
func TestCloneMirrorDoesNotSwap(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "mirswap", 60, 50, 0)
	ene := petEnemy(t, g, 1)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 1)
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		m := mates(e)[0]
		if len(m.cloneMate.spares) != 0 || m.pets.Pets[3] != nil {
			t.Fatalf("照抄本人没有备用宠：%v", m.cloneMate.spares)
		}
		f := enemyFighter(w, ene, 20, 19)
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room := e.fight.room
		room.turn = 1
		flyPet(w, m)
		aiClear(room)
		w.submitCloneCommands(room, 0)
		if c := m.fight.cmd; c == nil || c.Kind == battle.PetSwap {
			t.Fatalf("照抄本人不换宠：%+v", c)
		}
		w.abandonBattle(e)
	})
}
