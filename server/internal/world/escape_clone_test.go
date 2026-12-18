package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 用户定（2026-11-26）：分身队（本体 + 分身）遇敌逃跑成功 → 自动解散分身队、收回分身；
// 击飞那条（本体被击飞时分身队保留）不变，见 TestFlownKeepsCloneParty。
func TestEscapeDisbandsCloneParty(t *testing.T) {
	w, db, g := setup(t)
	ene := petEnemy(t, g, 1)
	c, cl := petOwner(t, w, db, "escclone", 30, 60)
	id := int(c.ID)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 2)
		if !w.onlyClonesInParty(e) {
			t.Fatal("应建好分身队")
		}
		var clones []*entity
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
		e.fight.b.F[e.fight.slot].Escaped = true // 本体逃跑成功
		w.resolveTurn(e.fight.room)
		if e.fight != nil {
			t.Fatal("本体逃跑后应离开战斗")
		}
		if e.party != nil {
			t.Fatal("分身队逃跑后应自动解散")
		}
		for _, m := range clones {
			if m.fight != nil || m.party != nil {
				t.Fatalf("分身应离开战斗并被收回：fight=%v party=%v", m.fight != nil, m.party != nil)
			}
			if _, ok := w.floors[m.floor][m.id]; ok {
				t.Fatal("被收回的分身不该还留在地图上")
			}
		}
	})
	cl.take()
}
