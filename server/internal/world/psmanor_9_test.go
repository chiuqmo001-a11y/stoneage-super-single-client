package world

import (
	"context"
	"fmt"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/proto"
)

// TestManorAll27TeamsValid 确保九大庄园 9×3=27 支 5v5 守军全部通过 Era40 校验、能成功构建实体，
// 且每座庄园的三轮在强度、人员名号、宠物配置上均明显递进区分（绝不三轮雷同）。
func TestManorAll27TeamsValid(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "m27", 50_000, 140)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		for manorID := 0; manorID < manorCount; manorID++ {
			var prevStrength float64
			var roundSigs [manorRoundsPerMatch]string
			for round := 0; round < manorRoundsPerMatch; round++ {
				tm := manorVsTeam(manorID, round, manorDefaultClan(manorID))
				if err := w.validateVsTeam(&tm); err != nil {
					t.Fatalf("庄园 %d(%s) 第 %d 场校验失败：%v", manorID, classicManors[manorID].Name, round+1, err)
				}
				if round > 0 && tm.Strength <= prevStrength {
					t.Fatalf("庄园 %d 第 %d 场强度 %.2f 应高于上一场 %.2f", manorID, round+1, tm.Strength, prevStrength)
				}
				prevStrength = tm.Strength
				foes, err := w.buildVsTeam(p, &tm)
				if err != nil {
					t.Fatalf("庄园 %d(%s) 第 %d 场构建失败：%v", manorID, classicManors[manorID].Name, round+1, err)
				}
				if len(foes) != vsMaxMembers {
					t.Fatalf("庄园 %d 第 %d 场应有 5 名守军，实际 %d", manorID, round+1, len(foes))
				}
				var sig string
				for _, m := range tm.Members {
					sig += fmt.Sprintf("%s:%d/%d/%d|", m.Name, m.Pet, m.Spare, m.Ride)
				}
				roundSigs[round] = sig
			}
			if roundSigs[0] == roundSigs[1] || roundSigs[1] == roundSigs[2] || roundSigs[0] == roundSigs[2] {
				t.Fatalf("庄园 %d(%s) 三轮阵容不应雷同：\nR0=%s\nR1=%s\nR2=%s", manorID, classicManors[manorID].Name, roundSigs[0], roundSigs[1], roundSigs[2])
			}
		}
	})
}

// TestManorLegacy4To9Migration 旧版 4 庄园存档（owned:[3,0,2,0]）读取时自动无损迁入新版 9 庄园结构。
func TestManorLegacy4To9Migration(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	w.now = func() time.Time { return now }
	c, _ := enterPlayer(t, w, db, "mig4to9", 10_000, 100)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		p.manorLoaded = false
		_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_manor:%d", p.char.ID), `{"owned":[3,0,2,0],"rep":120}`)
		st := w.loadManorState(p)
		if st.Version != manorStateVersion {
			t.Fatalf("迁移后 Version 应为 %d，实际 %d", manorStateVersion, st.Version)
		}
		if !st.Manors[0].Owned || st.Manors[1].Owned || !st.Manors[2].Owned || st.Manors[3].Owned {
			t.Fatalf("旧 4 庄园占领状态迁移不符：%+v", st.Manors[:4])
		}
		curWeek := manorWeekID(now)
		if st.Manors[0].SafeUntilWeek != curWeek+2 || st.Manors[2].SafeUntilWeek != curWeek+2 {
			t.Fatalf("迁移的已占庄园应获得初始保护期 %d：%+v", curWeek+2, st.Manors[:3])
		}
		for i := 0; i < manorCount; i++ {
			if !st.Manors[i].Owned && st.Manors[i].OwnerClan == "" {
				t.Fatalf("未占庄园 %d 应分配模拟敌对家族名", i)
			}
		}
	})
}

// TestManor9PerksAndGrandSlamDouble 校验九大庄园各自独一无二的光环、全占 9 座全翻倍、丢 1 座立刻失去翻倍以及 ManorTitleCap=15。
func TestManor9PerksAndGrandSlamDouble(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "perks9", 10_000, 100)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		setOwned := func(ids ...int) {
			var st psManorState
			st.Version = manorStateVersion
			for _, mid := range ids {
				st.Manors[mid].Owned = true
			}
			w.saveManorState(p, st)
		}

		// 单座逐一校验
		cases := []struct {
			id   int
			want manorBonuses
		}{
			{0, manorBonuses{AtkPct: 6}},
			{1, manorBonuses{MarketDisc: 10}},
			{2, manorBonuses{HPPct: 6}},
			{3, manorBonuses{ExpPct: 15}},
			{4, manorBonuses{DefPct: 6}},
			{5, manorBonuses{CapturePct: 10}},
			{6, manorBonuses{Crit: 5}},
			{7, manorBonuses{QuickPct: 6, Avoid: 4}},
			{8, manorBonuses{VoucherPct: 25}},
		}
		for _, tc := range cases {
			setOwned(tc.id)
			if got := w.getManorBonuses(p); got != tc.want {
				t.Fatalf("仅占庄园 %d 期望 %+v，实际 %+v", tc.id, tc.want, got)
			}
		}

		// 占 8 座不翻倍
		setOwned(0, 1, 2, 3, 4, 5, 6, 7)
		b8 := w.getManorBonuses(p)
		want8 := manorBonuses{AtkPct: 6, MarketDisc: 10, HPPct: 6, ExpPct: 15, DefPct: 6, CapturePct: 10, Crit: 5, QuickPct: 6, Avoid: 4}
		if b8 != want8 {
			t.Fatalf("占 8 座不应翻倍：期望 %+v，实际 %+v", want8, b8)
		}

		// 占满 9 座全部翻倍，且在 ManorTitleCap=15 下战斗光环完整生效
		setOwned(0, 1, 2, 3, 4, 5, 6, 7, 8)
		b9 := w.getManorBonuses(p)
		want9 := manorBonuses{AtkPct: 12, MarketDisc: 20, HPPct: 12, ExpPct: 30, DefPct: 12, CapturePct: 20, Crit: 10, QuickPct: 12, Avoid: 8, VoucherPct: 50}
		if b9 != want9 {
			t.Fatalf("占满 9 座应全翻倍：期望 %+v，实际 %+v", want9, b9)
		}
		tb := w.manorTitleBonus(p, b9)
		if tb.atk != 12 || tb.def != 12 || tb.quick != 12 || tb.hp != 12 || tb.crit != 10 || tb.avoid != 8 {
			t.Fatalf("ManorTitleCap=%d 下翻倍战斗光环应完整生效：%+v", ManorTitleCap, tb)
		}

		// 任意丢掉 1 座（如丢 0 号）立刻失去翻倍
		setOwned(1, 2, 3, 4, 5, 6, 7, 8)
		bDrop := w.getManorBonuses(p)
		if bDrop.AtkPct != 0 || bDrop.ExpPct != 15 || bDrop.VoucherPct != 25 || bDrop.MarketDisc != 10 {
			t.Fatalf("丢掉 1 座后应立刻取消翻倍与该座光环：%+v", bDrop)
		}
	})
}

// TestManorSymmetricWeekRulesAndCaps 校验对称自然周规则：
//   - 踢馆 3 场全胜 → 保护期至 W+2（W 与 W+1 不受战书，W+2 可受战书）；
//   - 踢馆第 1 次失败可原地重试，第 2 次失败锁定至 W+1 周一；
//   - 每周最多踢馆 3 座（续打同一座不重复扣名额）；
//   - 每周最多发 3 封防守战书（9 座全过保护期也至多 3 封）；
//   - 守馆 3 场全胜 → 同样获得至 W+2 的免战保护；
//   - 守馆第 2 次失败或未应战跨周 → 易主给挑战家族并锁定至 W+2；
//   - 离线跨多周绝对安全（不发战书、不丢城）。
func TestManorSymmetricWeekRulesAndCaps(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local) // 周一（基准周 W0）
	w.now = func() time.Time { return now }
	c, _ := enterPlayer(t, w, db, "weekrules", 50_000, 140)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		w0 := manorWeekID(now)

		// 1. 踢馆 0 号庄园：第 1 场赢 → 第 2 场输 1 次（剩余 1 次机会）→ 第 2 场重试赢 → 第 3 场赢 → 占领 + 保护至 w0+2
		st := w.syncManorWeek(p, false)
		st.AttacksWeek = w0
		st.Attacked[0] = true
		st.Manors[0].ProgKind, st.Manors[0].ProgWeek, st.Manors[0].ProgClan = "attack", w0, st.Manors[0].OwnerClan
		w.saveManorState(p, st)

		w.settleManorRound(p, 0, false, true, nil)  // 1/3 胜
		w.settleManorRound(p, 0, false, false, nil) // 2/3 首败（耗 1 机会）
		st = w.loadManorState(p)
		if st.Manors[0].ProgRound != 1 || st.Manors[0].ProgFails != 1 {
			t.Fatalf("应停在第 2 场且已耗 1 次机会：%+v", st.Manors[0])
		}
		ev := manorEvalStatus(st, 0, w0)
		if !ev.CanFight || ev.Round != 1 || ev.Fails != 1 || ev.CanDelegate {
			t.Fatalf("第 2 场应可亲自续战且禁止派族人代打：%+v", ev)
		}
		w.settleManorRound(p, 0, false, true, nil) // 2/3 重试胜
		w.settleManorRound(p, 0, false, true, nil) // 3/3 胜 → 占领！
		st = w.loadManorState(p)
		if !st.Manors[0].Owned || st.Manors[0].SafeUntilWeek != w0+2 {
			t.Fatalf("踢馆 3 胜应占领且保护至 w0+2(%d)：%+v", w0+2, st.Manors[0])
		}

		// 2. 踢馆 1 号庄园连续输 2 次 → 本周锁定至 w0+1
		st.Attacked[1] = true
		st.Manors[1].ProgKind, st.Manors[1].ProgWeek = "attack", w0
		w.saveManorState(p, st)
		w.settleManorRound(p, 1, false, false, nil)
		w.settleManorRound(p, 1, false, false, nil)
		st = w.loadManorState(p)
		if st.Manors[1].AttackLockUntilWeek != w0+1 || st.Manors[1].ProgKind != "" {
			t.Fatalf("踢馆 2 败应清进度并锁定至 w0+1(%d)：%+v", w0+1, st.Manors[1])
		}
		if ev1 := manorEvalStatus(st, 1, w0); ev1.CanFight || ev1.Mode != "locked_attack" {
			t.Fatalf("本周应禁止再踢 1 号庄园：%+v", ev1)
		}
		if ev1Next := manorEvalStatus(st, 1, w0+1); !ev1Next.CanFight {
			t.Fatalf("下周一 w0+1 应解锁 1 号庄园：%+v", ev1Next)
		}

		// 3. 每周踢馆上限 3 座：已踢 0、1，再标记踢 2 → 第 4 座（3 号）应被每周上限拦住，但 2 号自身续战允许
		st.Attacked[2] = true
		st.Manors[2].ProgKind, st.Manors[2].ProgWeek, st.Manors[2].ProgRound = "attack", w0, 1
		w.saveManorState(p, st)
		if ev2 := manorEvalStatus(st, 2, w0); !ev2.CanFight || ev2.Round != 1 {
			t.Fatalf("已开打的 2 号庄园续战第 2 场不受 3 座上限拦截：%+v", ev2)
		}
		if ev3 := manorEvalStatus(st, 3, w0); ev3.CanFight || ev3.Mode != "weekly_cap" {
			t.Fatalf("第 4 座庄园应触发本周 3 座踢馆上限：%+v", ev3)
		}

		// 4. 守馆规则：9 座全占且全部过保护期 → 跨入新周时每周最多随机 3 封战书
		for i := 0; i < manorCount; i++ {
			st.Manors[i] = psManorSlot{Owned: true, SafeUntilWeek: w0 + 1}
		}
		st.LastActiveWeek = w0
		st.LastTaxWeek = w0
		st.SiegesRolledWeek = w0
		w.saveManorState(p, st)

		// 跳到 w0+1 周一：9 座全过保护期，但只发 3 封战书
		now = now.AddDate(0, 0, 7)
		w1 := manorWeekID(now)
		st = w.syncManorWeek(p, false)
		sieges := st.activeSiegeIDs(w1)
		if len(sieges) != manorWeeklySiegeCap {
			t.Fatalf("9 座均过保护期时每周应正好发 %d 封战书，实际 %d 封", manorWeeklySiegeCap, len(sieges))
		}
		// 对第 1 封战书：守馆 3 场全胜 → 保住庄园且获保护至 w1+2
		defWinID := sieges[0]
		for r := 0; r < 3; r++ {
			w.settleManorRound(p, defWinID, true, true, nil)
		}
		st = w.loadManorState(p)
		if !st.Manors[defWinID].Owned || st.Manors[defWinID].SafeUntilWeek != w1+2 || st.Manors[defWinID].SiegeWeek != 0 {
			t.Fatalf("守馆全胜应保城并获保护至 w1+2(%d)：%+v", w1+2, st.Manors[defWinID])
		}
		// 对第 2 封战书：守馆 2 败 → 易主给挑战家族且对方保护至 w1+2
		defLoseID := sieges[1]
		attackerClan := st.Manors[defLoseID].SiegeClan
		w.settleManorRound(p, defLoseID, true, false, nil)
		w.settleManorRound(p, defLoseID, true, false, nil)
		st = w.loadManorState(p)
		if st.Manors[defLoseID].Owned || st.Manors[defLoseID].OwnerClan != attackerClan || st.Manors[defLoseID].SafeUntilWeek != w1+2 {
			t.Fatalf("守馆 2 败应易主给【%s】并保护至 w1+2(%d)：%+v", attackerClan, w1+2, st.Manors[defLoseID])
		}
		if evLost := manorEvalStatus(st, defLoseID, w1+1); evLost.CanFight || evLost.Mode != "locked_rival" {
			t.Fatalf("守馆丢城后下整周(w1+1)仍不可踢馆：%+v", evLost)
		}
		if evOpen := manorEvalStatus(st, defLoseID, w1+2); !evOpen.CanFight {
			t.Fatalf("守馆丢城后下下周一(w1+2)应解锁踢馆：%+v", evOpen)
		}
		// 对第 3 封战书：故意不应战，跨到 w1+1 周一自动易主且对手保护至 w1+2
		unansweredID := sieges[2]
		unansweredClan := st.Manors[unansweredID].SiegeClan
		now = now.AddDate(0, 0, 7)
		w2 := manorWeekID(now)
		st = w.syncManorWeek(p, false)
		if st.Manors[unansweredID].Owned || st.Manors[unansweredID].OwnerClan != unansweredClan || st.Manors[unansweredID].SafeUntilWeek != w1+2 {
			t.Fatalf("未应战跨周应易主给【%s】且保护至 %d：%+v", unansweredClan, w1+2, st.Manors[unansweredID])
		}

		// 5. 离线多周绝对安全：清掉当前活跃战书后离线 5 周，再上线一座庄园都不会无故丢失
		ownedBefore := 0
		for i := 0; i < manorCount; i++ {
			if st.Manors[i].Owned {
				st.Manors[i].SiegeWeek = 0
				st.Manors[i].SiegeClan = ""
				st.Manors[i].SafeUntilWeek = w2 // 已过保护期
				ownedBefore++
			}
		}
		w.saveManorState(p, st)
		now = now.AddDate(0, 0, 35) // 整整离线 5 周
		st = w.syncManorWeek(p, false)
		if st.ownedCount() != ownedBefore {
			t.Fatalf("离线 5 周绝不应无故丢城：离线前 %d 座，上线后 %d 座", ownedBefore, st.ownedCount())
		}
	})
}

// TestManorClanVanguardWatchAndFastForward 验证第 1 场先锋赛派 5 名最强模拟族人代打并观战：
//   - 无人数门槛（即使模拟族人不足 5 人也能补齐 5v5 开打）；
//   - 玩家进入观战态并收到 BattleStart{Watch: true}；
//   - 点击「离开观战」立刻退出观战画面并同步快进结算，准确推进第 2 场或扣 1 次机会；
//   - 观战中掉线（notify=false）算中止，不消耗机会。
func TestManorClanVanguardWatchAndFastForward(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "clanwatch", 50_000, 140)
	id := int(c.ID)

	// 1. 正常派族人代打 + 点击「离开观战」立刻快进结算
	var room *battleRoom
	w.Do(func() {
		p := w.players[id]
		// 故意只留 2 名模拟族人，验证无人数门槛
		w.saveClanState(p, simClanState{
			Members: []simClanMember{
				{ID: simClanIDBase + 1, Name: "测试先锋甲", Sprite: 100000, Level: 140, Role: cloneRoleDPS, PetID: 353, PetName: "机暴", PetLevel: 140},
				{ID: simClanIDBase + 2, Name: "测试奶妈乙", Sprite: 100005, Level: 140, Role: cloneRoleHealer, PetID: 1610, PetName: "白虎", PetLevel: 140},
			},
			NextSeq: 2,
		})
		cl.take()
		if !w.startManorClanWatchBattle(p, 0) {
			t.Fatal("派族人代打第 1 场先锋赛应成功开战")
		}
		if p.watch == nil || p.fight != nil {
			t.Fatalf("玩家应处于观战状态而非参战：watch=%v fight=%v", p.watch != nil, p.fight != nil)
		}
		room = p.watch
		if !room.clanWatch || !room.vsBoth || len(room.members) != 10 {
			t.Fatalf("观战房间应为 5v5 AI 对战：clanWatch=%v vsBoth=%v members=%d", room.clanWatch, room.vsBoth, len(room.members))
		}
	})
	sawWatchStart := false
	for _, msg := range cl.take() {
		if bs, ok := msg.(*proto.BattleStart); ok && bs.Watch && bs.MySlot == -1 {
			sawWatchStart = true
		}
	}
	if !sawWatchStart {
		t.Fatal("开战后应向玩家发送 BattleStart{Watch: true, MySlot: -1}")
	}

	// 模拟玩家点击「离开观战」：立即退出观战并快进结算
	w.BattleCommand(id, "leave", -1, -1)
	w.Do(func() {
		p := w.players[id]
		if p.watch != nil {
			t.Fatal("离开观战后 p.watch 应清空")
		}
		if !room.ended || len(room.members) != 0 {
			t.Fatalf("离开观战应同步快进结算并清场：ended=%v members=%d", room.ended, len(room.members))
		}
		st := w.loadManorState(p)
		slot := st.Manors[0]
		if slot.ProgRound != 1 && slot.ProgFails != 1 {
			t.Fatalf("快进结算后应准确推进至第 2 场(ProgRound=1)或扣 1 次机会(ProgFails=1)：%+v", slot)
		}
		if slot.ProgRound == 1 {
			ev := manorEvalStatus(st, 0, manorWeekID(w.now()))
			if ev.CanDelegate {
				t.Fatal("进入第 2 场后不应再允许派模拟族人代打")
			}
		}
	})

	// 2. 观战中断线（notify=false）应中止，不消耗机会
	w.Do(func() {
		p := w.players[id]
		if !w.startManorClanWatchBattle(p, 1) {
			t.Fatal("1 号庄园第 1 场先锋代打应成功开战")
		}
		r2 := p.watch
		w.stopWatch(p, false)
		if !r2.ended {
			t.Fatal("观战断线应立刻收掉观战房间")
		}
		st := w.loadManorState(p)
		if st.Manors[1].ProgRound != 0 || st.Manors[1].ProgFails != 0 {
			t.Fatalf("观战断线算中止，不应推进进度或消耗机会：%+v", st.Manors[1])
		}
	})
}

// TestManorSmanCourtyardEntryAndDoorConds 验证单机模式下：
//   - 各庄园内「踢馆登记人」(ManorSman, manorid 1..9) 直接接入九大庄园战前备战页，不再弹出“一个家族只能拥有一个庄园”；
//   - 占领多座庄园后，地图门卫条件 MANOR=n 与 FM=homeFloor 同时放行全部已占庄园。
func TestManorSmanCourtyardEntryAndDoorConds(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "manorsman9", 50_000, 140)
	id := int(c.ID)

	// 玩家已占 0 号庄园，再找 2 号庄园（玛丽娜丝，manorid:2）与 5 号（伊甸园，manorid:5）的踢馆登记人对话
	var sman2, sman5 *entity
	w.Do(func() {
		p := w.players[id]
		st := w.loadManorState(p)
		st.Manors[0].Owned = true
		st.Manors[8].Owned = true // 伊甸园（map manorid=5 → MANOR=4, home=5031）
		w.saveManorState(p, st)

		if !w.condCheck(p, "MANOR=0") || !w.condCheck(p, "MANOR=4") || w.condCheck(p, "MANOR=1") {
			t.Fatalf("MANOR 门卫条件应同时放行全部已占庄园(0与4)，拦住未占(1)")
		}
		if !w.condCheck(p, "FM=1041") || !w.condCheck(p, "FM=5031") || w.condCheck(p, "FM=2031") {
			t.Fatalf("FM 族长家门卫条件应同时放行 1041 与 5031，拦住 2031")
		}

		for _, fl := range w.floors {
			for _, o := range fl {
				if o.npc != nil && o.npc.Function == "ManorSman" {
					switch npcArgNum(o.npc.Arg, "manorid") {
					case 2:
						sman2 = o
					case 5:
						sman5 = o
					}
				}
			}
		}
		if sman2 == nil || sman5 == nil {
			t.Fatalf("地图上应找到 manorid:2 与 manorid:5 的踢馆登记人：sman2=%v sman5=%v", sman2 != nil, sman5 != nil)
		}
		// 站到玛丽娜丝庄园踢馆登记人面前对话：应直接弹出「玛丽娜丝庄园」备战页，而不是旧版“一个家族只能拥有一个庄园”
		w.placeOnFloor(p, sman2.floor, sman2.x+MOVE[sman2.dir][0], sman2.y+MOVE[sman2.dir][1], (sman2.dir+4)%8)
		cl.take()
		w.manorSmanTalk(p, sman2)
	})
	sw := lastShopOf(cl)
	if sw == nil || sw.Seq != psSeqManorPrep || sw.Title != "玛丽娜丝庄园" {
		t.Fatalf("与玛丽娜丝踢馆登记人对话应打开战前备战页：%+v", sw)
	}
	// 点击第 1 项「亲自出战」应直接开打 5v5
	w.NpcWindowReply(id, sman2.id, psSeqManorPrep, 0, "1|1")
	w.Do(func() {
		p := w.players[id]
		if p.fight == nil {
			t.Fatal("从庄园门口踢馆登记人点亲自出战应直接开战")
		}
		w.abandonBattle(p)
		// 站到伊甸园踢馆登记人面前对话：应打开「伊甸园庄园」备战页
		w.placeOnFloor(p, sman5.floor, sman5.x+MOVE[sman5.dir][0], sman5.y+MOVE[sman5.dir][1], (sman5.dir+4)%8)
		cl.take()
		w.manorSmanTalk(p, sman5)
	})
	sw5 := lastShopOf(cl)
	if sw5 == nil || sw5.Seq != psSeqManorPrep || sw5.Title != "伊甸园庄园" {
		t.Fatalf("与伊甸园踢馆登记人(manorid:5)对话应打开伊甸园庄园备战页：%+v", sw5)
	}
}

// TestOutsidePKAndWildDuelRowsAndStrength 验证非族战外部 PK（渔村医院 PK 竞技场 1v1/5v5 + 野外偶遇切磋）：
//   - 所有纪元与档位均通过 Era40 校验且强度按档位合理递增；
//   - 开战后敌方人物全部站在后排（10..14），战宠全部站在前排（15..19），绝不再前后排颠倒。
func TestOutsidePKAndWildDuelRowsAndStrength(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "pkrows", 50_000, 140)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)

		// 1. 校验全部纪元 × 流派 × 档位 × 1v1/5v5 的真人式 PK 队伍合法
		for _, era := range []int{Era25, Era30, Era40} {
			for _, arch := range []string{"cc", "dps", "healer", "bal"} {
				for _, is5v5 := range []bool{false, true} {
					for tier := 0; tier <= 2; tier++ {
						prof := &simPKProfile{ID: 1, Name: "测手", Sprite: 100000, Archetype: arch, Is5v5: is5v5, PowerTier: tier}
						tm := pkVsTeam(era, prof)
						if err := w.validateVsTeam(&tm); err != nil {
							t.Fatalf("pkVsTeam(era=%d, arch=%s, 5v5=%v, tier=%d) 校验失败：%v", era, arch, is5v5, tier, err)
						}
					}
				}
			}
			wt := wildDuelVsTeam(era, "野外侠客")
			if err := w.validateVsTeam(&wt); err != nil {
				t.Fatalf("wildDuelVsTeam(era=%d) 校验失败：%v", era, err)
			}
		}

		// 2. 实际发起 5v5 PK 切磋：验证敌方人物站在后排 10..14、战宠站在前排 15..19
		prof5 := &simPKProfile{ID: simPKIDBase + 77, Name: "五开测试王", Sprite: 100000, Archetype: "dps", Is5v5: true, PowerTier: 2}
		w.simPK.duelists[prof5.ID] = prof5
		npc5 := &entity{id: prof5.ID, kind: "npc", name: prof5.Name}
		w.psPKDuelistFight(p, npc5)
		if p.fight == nil || p.fight.room == nil {
			t.Fatal("5v5 PK 切磋应成功开战")
		}
		b := p.fight.b
		for slot := 10; slot <= 14; slot++ {
			f := b.F[slot]
			if f == nil || !f.Player {
				t.Fatalf("5v5 PK 敌方后排 slot %d 应站人物(Player=true)，实际 %+v", slot, f)
			}
		}
		for slot := 15; slot <= 19; slot++ {
			f := b.F[slot]
			if f == nil || !f.Pet {
				t.Fatalf("5v5 PK 敌方前排 slot %d 应站战宠(Pet=true)，实际 %+v", slot, f)
			}
		}
		w.abandonBattle(p)

		// 3. 实际发起野外偶遇 1v1 切磋：验证敌方人物站后排 10、战宠站前排 15
		wildNPC := &entity{id: simWildIDBase + 1, kind: "npc", name: "偶遇剑客", sprite: 100000}
		w.psWildReply(p, wildNPC, 0, "2")
		if p.fight == nil || p.fight.room == nil {
			t.Fatal("野外 1v1 切磋应成功开战")
		}
		bw := p.fight.b
		if bw.F[10] == nil || !bw.F[10].Player {
			t.Fatalf("野外 1v1 切磋敌方后排 slot 10 应站人物，实际 %+v", bw.F[10])
		}
		if bw.F[15] == nil || !bw.F[15].Pet {
			t.Fatalf("野外 1v1 切磋敌方前排 slot 15 应站战宠，实际 %+v", bw.F[15])
		}
		w.abandonBattle(p)
	})
}

// TestVsTeam1TransGradedPetsAnd40GearLegal 严格核验新版真人式对手（全部 9×3 庄园 + 2.5/3.0/4.0 PK + 野外切磋 + 家族代打）：
//   - 全部 9×3 庄园守军均为 5 转 140 人物（≤625 点）+ 1 转 140 战宠/备用宠/骑宠；
//   - 宠物成长严格落在服务器 petgrade 的 普通 / 上等 / 极品 对应分位内（绝不越级成超极品）；
//   - 全身装备均通过对应纪元合法性校验、绝不出现越级「合成斧头 20」(14277)、无同类型饰品冲突、精炼不超当前纪元上限、无非法词条；
//   - 进真实 battleRoom 后全员骑宠均真实上马（不会因体型冲突静默脱骑），且战宠与备用宠不重复、全员战斗面板健康。
func TestVsTeam1TransGradedPetsAnd40GearLegal(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "vs40legal", 50_000, 140)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		type auditCase struct {
			label    string
			era      int
			isManor  bool
			team     vsTeamDef
		}
		var cases []auditCase
		for manorID := 0; manorID < manorCount; manorID++ {
			for round := 0; round < manorRoundsPerMatch; round++ {
				cases = append(cases, auditCase{
					label:   fmt.Sprintf("庄园%d(%s)R%d", manorID, classicManors[manorID].ShortName, round+1),
					era:     Era40,
					isManor: true,
					team:    manorVsTeam(manorID, round, manorDefaultClan(manorID)),
				})
			}
		}
		for _, era := range []int{Era25, Era30, Era40} {
			for tier := 0; tier <= 2; tier++ {
				for _, is5v5 := range []bool{false, true} {
					for _, arch := range []string{"cc", "dps", "healer", "bal"} {
						prof := &simPKProfile{ID: 1, Name: "检", Archetype: arch, Is5v5: is5v5, PowerTier: tier}
						cases = append(cases, auditCase{
							label: fmt.Sprintf("PK[Era%d/T%d/5v5=%v/%s]", era, tier, is5v5, arch),
							era:   era,
							team:  pkVsTeam(era, prof),
						})
					}
				}
			}
			cases = append(cases, auditCase{
				label: fmt.Sprintf("Wild[Era%d]", era),
				era:   era,
				team:  wildDuelVsTeam(era, "野战对手"),
			})
		}
		for _, lv := range []int{80, 120, 140} {
			p.char.Level = lv
			ctm, _, _ := w.buildClanWatchTeam(p)
			cases = append(cases, auditCase{label: fmt.Sprintf("ClanWatch[Lv%d]", lv), era: Era40, team: ctm})
		}
		p.char.Level = 140

		for _, ac := range cases {
			tm := ac.team
			if err := w.validateVsTeam(&tm); err != nil {
				t.Fatalf("%s 校验失败：%v", ac.label, err)
			}
			if ac.isManor {
				if tm.PetTrans != 1 {
					t.Fatalf("%s 应为 1 转宠，实际 %d", ac.label, tm.PetTrans)
				}
				if tm.Strength > 1.0 {
					t.Fatalf("%s 点数系数 %.2f 不应超过 1.00(625点)", ac.label, tm.Strength)
				}
				for mi, m := range tm.Members {
					if m.Pet > 0 && m.Pet == m.Spare {
						t.Fatalf("%s 第 %d 人战宠与备用宠相同(%d)", ac.label, mi+1, m.Pet)
					}
					if m.Ride <= 0 {
						t.Fatalf("%s 第 %d 人未配骑宠(Ride=%d)", ac.label, mi+1, m.Ride)
					}
				}
			}
			foes, err := w.buildVsTeam(p, &tm)
			if err != nil {
				t.Fatalf("%s 构建失败：%v", ac.label, err)
			}
			bt := battle.New(w.rnd)
			room := &battleRoom{b: bt, vsTeam: true}
			for i, f := range foes {
				w.joinRoom(room, f, battle.SideOffset+i)
			}
			refCap := eraRefineCap(ac.era)
			for fi, f := range foes {
				if f.char.Trans != 5 || f.char.Level != 140 {
					t.Fatalf("%s 第 %d 人应为 5转140，实际 %d转%d级", ac.label, fi+1, f.char.Trans, f.char.Level)
				}
				if tot := f.char.Vital + f.char.Str + f.char.Tgh + f.char.Dex; tot > cloneMatePoints {
					t.Fatalf("%s 第 %d 人点数 %d 超过 625", ac.label, fi+1, tot)
				}
				if esum := f.char.Earth + f.char.Water + f.char.Fire + f.char.Wind; esum != 10 {
					t.Fatalf("%s 第 %d 人四属性和=%d != 10", ac.label, fi+1, esum)
				}
				for slot := 0; slot < 5; slot++ {
					it := f.inv[slot]
					if it == nil {
						continue
					}
					if it.ID == 14277 {
						t.Fatalf("%s 第 %d 人格位 %d 出现越级合成斧头20(14277)", ac.label, fi+1, slot)
					}
					if err := w.vsCheckGear(it.ID, slot); err != nil {
						t.Fatalf("%s 第 %d 人格位 %d 装备不合法：%v", ac.label, fi+1, slot, err)
					}
					if se := vsItemEra(it.ID); se > ac.era && !(ac.era == Era30 && se == Era40) {
						t.Fatalf("%s 第 %d 人格位 %d 道具 %d 纪元 %d 超过队伍纪元 %d", ac.label, fi+1, slot, it.ID, se, ac.era)
					}
					if it.Refine > refCap {
						t.Fatalf("%s 精炼 +%d 超过纪元 %d 上限 +%d", ac.label, it.Refine, ac.era, refCap)
					}
					if it.Affix != "" {
						t.Fatalf("%s 不应附带玩家拿不到的词条 %q", ac.label, it.Affix)
					}
				}
				if f.inv[3] != nil && f.inv[4] != nil {
					d1, d2 := w.game.Items[f.inv[3].ID], w.game.Items[f.inv[4].ID]
					if d1 != nil && d2 != nil && d1.Type == d2.Type {
						t.Fatalf("%s 第 %d 人两件饰品同类冲突：%s & %s", ac.label, fi+1, d1.Name, d2.Name)
					}
				}
				hf := bt.F[battle.SideOffset+fi]
				pf := bt.F[battle.SideOffset+5+fi]
				if hf == nil || pf == nil || hf.MaxHP <= 0 || pf.MaxHP <= 0 {
					t.Fatalf("%s 第 %d 人战斗实装异常(hf=%v pf=%v)", ac.label, fi+1, hf != nil, pf != nil)
				}
				if tm.Members[fi].Ride >= 0 && (hf.Ride == nil || hf.Ride.MaxHP <= 0) {
					t.Fatalf("%s 第 %d 人(%s) 骑宠未真实上马(Ride=%v)", ac.label, fi+1, f.name, hf.Ride)
				}
				for _, ps := range []int{0, 1, 3} {
					pt := f.pets.Pets[ps]
					if pt == nil {
						continue
					}
					if ac.isManor && (pt.Trans != 1 || pt.Level != 140) {
						t.Fatalf("%s 第 %d 人宠格 %d(%s) 应为 1转140，实际 %d转%d级", ac.label, fi+1, ps, pt.Name, pt.Trans, pt.Level)
					}
					lines := w.petLinesOf(pt.TempNo, pt.Trans)
					gotGrade := petGradeByRate(lines, petRateExpect(pt.Alloc, pt.Rank))
					if gotGrade >= gradeSuper {
						t.Fatalf("%s 第 %d 人宠 %s 不应滚出超极品", ac.label, fi+1, pt.Name)
					}
					if tm.PetGrade > vsGradeAny && gotGrade != tm.PetGrade+1 {
						t.Fatalf("%s 第 %d 人宠 %s 期望评级 %s，实测 %s", ac.label, fi+1, pt.Name, petGradeName(tm.PetGrade+1), petGradeName(gotGrade))
					}
				}
			}
		}
	})
}
