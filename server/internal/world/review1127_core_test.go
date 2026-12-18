package world

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 代码审查（2026-11-27）rv-core / rv-base 的修正。

// B1：本体倒下、只剩分身打一只打不死的敌人时，不能在一次处理里把整场跑完；改走计时器，到回合上限照战斗时限结束。
// （原本用抓宠定位「只剩 1 级宠就全员防御」造这个场面；抓宠定位 2026-11-27 取消，改成敌人血极多、分身照常输出。）
func TestCloneAutoTurnPacedAndCapped(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, cl := petOwner(t, w, db, "autoturn", 30, 60)
	id := int(c.ID)
	var room *battleRoom
	var clones []*entity
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 2)
		for _, m := range e.party.slots[1:] {
			if m != nil {
				clones = append(clones, m)
			}
		}
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics, f.HP, f.MaxHP = "gu:1", 1_000_000_000, 1_000_000_000
		f.Atk, f.FixAtk = 0, 0
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room = e.fight.room
		if len(room.members) != 3 {
			t.Fatalf("本体 + 2 分身应一起开战：%d", len(room.members))
		}
		e.fight.b.F[e.fight.slot].HP = 0 // 本体倒下（没带宠物）：之后只剩分身
		w.tryResolve(room)
	})
	w.Do(func() {
		if room.turn != 1 || len(room.members) != 3 {
			t.Fatalf("一次处理只该结算一回合：turn=%d 在场 %d", room.turn, len(room.members))
		}
		if room.timer == nil {
			t.Fatal("应改用计时器推进下一回合")
		}
	})
	// 计时器的间隔：照战速播完演出，至少 1.5 秒
	if d := cloneAutoTurnDelay(0, 500); d < 1500*time.Millisecond {
		t.Fatalf("自动推进间隔太短：%v", d)
	}
	if d := cloneAutoTurnDelay(2, 500); d != 2*time.Second {
		t.Fatalf("战速 5、2 个事件应等 2 秒：%v", d)
	}
	if d := cloneAutoTurnDelay(4, 100); d != 11*time.Second {
		t.Fatalf("原速 4 个事件应等 11 秒：%v", d)
	}
	// 模拟计时器一回合一回合触发：到上限就照战斗时限结束，本体与分身都离开战斗
	cl.take()
	w.Do(func() {
		e := w.players[id]
		for i := 0; i < cloneAutoTurnLimit+10 && len(room.members) > 0; i++ {
			w.cloneAutoTurn(room)
		}
		if len(room.members) != 0 || e.fight != nil {
			t.Fatalf("到回合上限应结束：在场 %d", len(room.members))
		}
		if room.autoTurns != cloneAutoTurnLimit+1 || room.turn != cloneAutoTurnLimit+1 {
			t.Fatalf("应在第 %d 回合后停下：autoTurns=%d turn=%d", cloneAutoTurnLimit, room.autoTurns, room.turn)
		}
		for _, m := range clones {
			if m.fight != nil {
				t.Fatal("分身应随本体一起离开战斗")
			}
		}
	})
	timeUp := false
	for _, m := range cl.take() {
		if s, ok := m.(*proto.ChatMsg); ok && strings.Contains(s.Text, "时间到") {
			timeUp = true
		}
	}
	if !timeUp {
		t.Fatal("到上限应提示「时间到，结束战斗。」")
	}
}

// B2：庄园踢馆 / 守馆中断线，模拟族人助战随本体退场，整场作废（不结算）。
func TestManorAlliesLeaveWithOwner(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, cl := petOwner(t, w, db, "manorquit", 30, 60)
	id := int(c.ID)
	ended := false
	var room *battleRoom
	var allies []*entity
	w.Do(func() {
		e := w.players[id]
		for i := 1; i <= 2; i++ {
			sm := simClanMember{ID: int64(i), Name: "族友", Level: 30, Role: cloneRoleDPS, Sprite: 100000, PetID: ene.ID, PetLevel: 10}
			allies = append(allies, w.buildClanAllyEntity(e, sm, i))
		}
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.HP, f.MaxHP = 100000, 100000
		w.startBattleWithAllies(e, allies, []*battle.Fighter{f}, nil, func(string, []*entity) { ended = true })
		room = e.fight.room
		if len(room.members) != 3 {
			t.Fatalf("本体 + 2 族人助战应一起开战：%d", len(room.members))
		}
	})
	w.Leave(id, cl)
	w.Do(func() {
		if len(room.members) != 0 {
			t.Fatalf("本体下线后族人助战也该退场：还剩 %d", len(room.members))
		}
		for _, a := range allies {
			if a.fight != nil {
				t.Fatal("族人助战应离开战斗")
			}
		}
	})
	if ended {
		t.Fatal("断线整场作废，不该结算")
	}
}

// sweepGround 只扫放过地上物的楼层，扫干净了就不再扫。
func TestSweepGroundOnlyGroundFloors(t *testing.T) {
	w, _, _ := setup(t)
	w.Do(func() {
		if len(w.groundFloors) != 0 {
			t.Fatalf("开机还没有地上物：%v", w.groundFloors)
		}
		o := w.putGround(1000, 47, 82, "gold", "5 Stone", goldSprite(5), &ground{gold: 5})
		if !w.groundFloors[1000] {
			t.Fatal("放了地上物的楼层要记下来")
		}
		w.sweepGround()
		if _, ok := w.floors[1000][o.id]; !ok || !w.groundFloors[1000] {
			t.Fatal("还没到时间不该扫掉")
		}
		start := w.now()
		w.now = func() time.Time { return start.Add(w.Rules.GroundGold + time.Second) }
		w.sweepGround() // 这次扫掉石币
		w.sweepGround() // 这层没有地上物了：拿出清单
		if _, ok := w.floors[1000][o.id]; ok || w.groundFloors[1000] {
			t.Fatalf("放太久的石币要消失、楼层要拿出清单：%v", w.groundFloors)
		}
	})
}

// /ps_bank 改走随身银行（psBankMove）：存的数额夹到身上有的、领的夹到身上带得下的。
func TestPsBankCmdUsesStorageBank(t *testing.T) {
	w, db, _ := setup(t)
	c, _ := petOwner(t, w, db, "bankcmd", 30, 60)
	w.Do(func() {
		e := w.players[int(c.ID)]
		e.char.Gold = 5000
		w.handleBankCmd(e, []string{"deposit", "100000"})
		if e.char.Gold != 0 || w.getBankGold(e) != 5000 {
			t.Fatalf("存款应夹到身上的 5000：身上 %d 银行 %d", e.char.Gold, w.getBankGold(e))
		}
		w.psBankSet(e, maxGold(e.char.Trans)+100)
		e.char.Gold = 0
		w.handleBankCmd(e, []string{"withdraw", "999999999"})
		if e.char.Gold != maxGold(e.char.Trans) || w.getBankGold(e) != 100 {
			t.Fatalf("领出应夹到身上的上限：身上 %d 银行 %d", e.char.Gold, w.getBankGold(e))
		}
	})
}

// rv-base B1：背包从 45 格改成 15 格后，旧存档多出来的道具先补进道具栏空格，放不下的移进寄放，不能静默丢掉。
func TestOldBagOverflowRescued(t *testing.T) {
	w, db, _ := setup(t)
	mk := func(id int) *Item { return &Item{ID: id, Pile: 1} }
	// 旧档：9 个装备位 + 45 格；道具栏第 2 格空着，后两页放了 20 件（中间夹一个空位）
	list := make([]*Item, data.EquipSlots+45)
	for i := data.EquipSlots; i < data.EquipSlots+15; i++ {
		list[i] = mk(1000 + i)
	}
	list[data.EquipSlots+1] = nil
	for i := 0; i < 21; i++ {
		if i != 5 {
			list[data.EquipSlots+15+i] = mk(2000 + i)
		}
	}
	raw, _ := json.Marshal(list)
	c := newChar(t, db, "oldbag", 1000, 47, 82)
	c.Items = string(raw)
	c.Pool = poolString([]*Item{mk(3000)})
	cl := &fakeClient{}
	w.Enter(c, cl)
	w.Do(func() {
		e := w.players[int(c.ID)]
		seen := map[int]bool{}
		for _, it := range e.inv[data.EquipSlots:] {
			if it == nil {
				t.Fatal("道具栏的空格应先补上")
			}
			seen[it.ID] = true
		}
		pool := w.poolItems(e)
		if len(pool) != 1+19 {
			t.Fatalf("放不下的 19 件应移进寄放（原有 1 件）：%d", len(pool))
		}
		for _, it := range pool {
			seen[it.ID] = true
		}
		for i := 0; i < 21; i++ {
			if i != 5 && !seen[2000+i] {
				t.Fatalf("道具 %d 不见了", 2000+i)
			}
		}
		if e.char.Items != e.inv.String() {
			t.Fatal("搬完要写回存档")
		}
	})
	moved := false
	for _, m := range cl.take() {
		if s, ok := m.(*proto.ChatMsg); ok && strings.Contains(s.Text, "移进寄放") {
			moved = true
		}
	}
	if !moved {
		t.Fatal("应提示玩家道具移进寄放")
	}
}
