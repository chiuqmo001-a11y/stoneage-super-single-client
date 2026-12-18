package world

import (
	"strings"
	"testing"

	"sa/server/internal/battle"
)

// 2026-11-26 用户拍板的战斗与宠物修正（优化报告 A4/A5/A7/A13/B10/C16）。

// A4：本体被击飞、队里只有自己的分身 → 队伍保留，分身跟着回记录点；分身被击飞 → 只离开这场战斗，留在队里、回满。
func TestFlownKeepsCloneParty(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, cl := petOwner(t, w, db, "flyclone", 30, 60)
	id := int(c.ID)
	var clones []*entity
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 2)
		if !w.onlyClonesInParty(e) {
			t.Fatal("应建好分身队")
		}
		for _, m := range e.party.slots[1:] {
			if m != nil {
				clones = append(clones, m)
			}
		}
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		if len(e.fight.room.members) != 3 {
			t.Fatalf("本体 + 2 分身应一起开战：%d", len(e.fight.room.members))
		}
		// 分身 1 被击飞：离开战斗，但还在队里、战后回满
		cf := e.fight.b.F[clones[0].fight.slot]
		cf.HP, cf.Flown = 0, true
		w.resolveTurn(e.fight.room)
		cm := clones[0]
		if cm.fight != nil || cm.party != e.party || e.fight == nil {
			t.Fatalf("分身被击飞应离开战斗但留队：fight=%v party=%v 本体 fight=%v", cm.fight != nil, cm.party == e.party, e.fight != nil)
		}
		if maxHP, _ := w.maxHPMP(cm); cm.char.HP != maxHP {
			t.Fatalf("被击飞的分身应回满：%d/%d", cm.char.HP, maxHP)
		}
		if _, ok := w.floors[cm.floor][cm.id]; !ok {
			t.Fatal("被击飞的分身不该从地图上删掉")
		}
		// 本体被击飞：分身一起退场，队伍保留，全队回记录点
		pf := e.fight.b.F[e.fight.slot]
		pf.HP, pf.Flown = 0, true
		w.resolveTurn(e.fight.room)
		h := w.elderPos(e)
		if e.fight != nil || e.floor != h.Floor || e.x != h.X || e.y != h.Y {
			t.Fatalf("本体应回记录点 %+v：fight=%v %d (%d,%d)", h, e.fight != nil, e.floor, e.x, e.y)
		}
		if !w.onlyClonesInParty(e) {
			t.Fatal("本体被击飞后分身队应保留")
		}
		for _, m := range clones {
			if m.fight != nil || m.party != e.party || m.floor != e.floor || m.x != e.x || m.y != e.y {
				t.Fatalf("分身应跟着本体回记录点：fight=%v %d (%d,%d)", m.fight != nil, m.floor, m.x, m.y)
			}
		}
	})
	cl.take()
}

// A5（2026-11-30 改）：主人倒下后不再收任何指令——新规则的测试在 fallenpet_test.go。

// A7：庄园 + PK 称号合计每项最多 +15%（九大庄园大满贯翻倍可达 +12%）；不到 15 的照加。
func TestManorTitleCap(t *testing.T) {
	w, db, _ := setup(t)
	c, _ := petOwner(t, w, db, "capper", 30, 60)
	w.Do(func() {
		e := w.players[int(c.ID)]
		got := w.manorTitleBonus(e, manorBonuses{AtkPct: 25, DefPct: 4, QuickPct: 12, HPPct: 30, Crit: 18, Avoid: 8})
		want := manorTitle{atk: 15, def: 4, quick: 12, hp: 15, crit: 15, avoid: 8}
		if got != want {
			t.Fatalf("庄园 + 称号应每项封顶 15：%+v", got)
		}
	})
}

// B10：宠物升级的饲育声望只加一次（petGainExp 里加过，战后结算不再加）。
func TestPetFeedFameOnce(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, _ := petOwner(t, w, db, "feeder", 80, 60)
	id := int(c.ID)
	slot := givePet(t, w, id, ene, 100)
	w.Do(func() {
		e := w.players[id]
		p := e.pets.Pets[slot]
		want := levelUpFame(p.Level + 1) // 升到 101 级：共用表里的量
		if want <= 0 {
			t.Fatalf("这一级应有饲育声望：%d", want)
		}
		e.pets.Battle = slot
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		before := e.char.Fame
		res := w.petResult(e, e.fight, w.game.Battle.NextLevelExp(p.Level))
		if len(res) != 1 || res[0].LevelUp != 1 {
			t.Fatalf("应升 1 级：%+v", res)
		}
		if got := e.char.Fame - before; got != want {
			t.Fatalf("饲育声望应只加一次 %d，实际 %d", want, got)
		}
		w.abandonBattle(e)
	})
}

// A13-③：骑宠最多比人高 10 级（原版 RIDELEVEL=10）。
func TestRideLevelGap(t *testing.T) {
	if RideLevel != 10 {
		t.Fatalf("骑宠等级差应为 10：%d", RideLevel)
	}
	w, db, g := setup(t)
	var ene = petEnemy(t, g, 1)
	for _, x := range g.Battle.Enemies {
		if tp := g.Battle.Temps[x.TempNo]; x.PetFlag != 0 && tp != nil && g.Ride.Rideable(tp.Image) {
			ene = x
			break
		}
	}
	c, _ := petOwner(t, w, db, "rider", 30, 100)
	id := int(c.ID)
	slot := givePet(t, w, id, ene, 41)
	w.Do(func() {
		e := w.players[id]
		p := e.pets.Pets[slot]
		if !w.game.Ride.Rideable(p.Sprite) {
			t.Skip("找不到可骑的宠物")
		}
		if info := w.rideInfo(e, p); !strings.Contains(info, "宠物最多比你高 10 级") {
			t.Fatalf("比人高 11 级应不能骑：%s", info)
		}
		p.Level = 40
		if info := w.rideInfo(e, p); strings.Contains(info, "宠物最多比你高") {
			t.Fatalf("比人高 10 级应可以：%s", info)
		}
	})
}

// A13-⑤：刚抓到的宠物忠诚度：普通角色 60，转生角色 90（17173「关于转生」约 90 / 59）。
func TestCaptureLoyaltyTrans(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	for i, tc := range []struct{ level, trans, want int }{
		{30, 0, 60}, {140, 0, 60}, {1, 1, 90}, {80, 1, 90}, {140, 1, 90},
	} {
		c, _ := petOwner(t, w, db, "loyal"+string(rune('a'+i)), tc.level, 60)
		w.Do(func() {
			e := w.players[int(c.ID)]
			e.char.Trans = tc.trans
			p := petFromFighter(enemyFighter(w, ene, 1, 15), e.char.ID)
			w.captureLoyalty(e, p)
			if got := w.petLoyalty(e, p); got != tc.want {
				t.Fatalf("Lv%d %d 转抓 Lv1 宠忠诚应 %d：%d", tc.level, tc.trans, tc.want, got)
			}
		})
	}
}

// C16：捐献得手时石币当场进主人口袋（满了为止），宠物回到主人身边待命。
func TestStealMoneyWorld(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, _ := petOwner(t, w, db, "donor", 30, 100)
	id := int(c.ID)
	slot := givePet(t, w, id, ene, 5)
	w.Do(func() {
		e := w.players[id]
		e.pets.Battle = slot
		e.char.Gold = 100
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		b := e.fight.b
		pf := b.F[e.fight.slot+5]
		if b.GoldFull(pf) {
			t.Fatal("石币没满")
		}
		if got := b.OnStealMoney(pf, f, 50, 0); got != 50 || e.char.Gold != 150 {
			t.Fatalf("应当场加 50 石币：got=%d gold=%d", got, e.char.Gold)
		}
		e.char.Gold = maxGold(e.char.Trans) - 7
		if got := b.OnStealMoney(pf, f, 50, 0); got != 7 || e.char.Gold != maxGold(e.char.Trans) {
			t.Fatalf("加到上限为止：got=%d", got)
		}
		if !b.GoldFull(pf) {
			t.Fatal("石币满了应不能捐献")
		}
		// 得手事件：宠物回到主人身边待命
		w.afterTurn(e, []battle.Event{{Actor: pf.Slot, Kind: battle.Steal, OK: true, Result: battle.StealMoneyResult, Target: f.Slot, Damage: 7, Guardian: -1}})
		if e.pets.Battle != -1 {
			t.Fatalf("捐献得手后宠物应退回待命：battle=%d", e.pets.Battle)
		}
		if e.pets.Pets[slot] == nil {
			t.Fatal("宠物不该不见")
		}
		w.abandonBattle(e)
	})
}
