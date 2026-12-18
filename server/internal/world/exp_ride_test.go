package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 原版经验（shareExp: false，BATTLE_AddExpItem + BATTLE_GetExp）：
//   - 人物：自己打倒（含合击）的敌人按人物与敌人的等级差折算（KillExp）；
//   - 骑宠：人物骑着时打倒的敌人按骑宠等级折算，每只 × 0.6 取整；
//   - 出战宠物：宠物自己打倒的敌人按宠物等级折算；
//   - 三份都乘经验倍率与主人的智慧之果。
//
// 用户实测人 45.6 万、骑宠 13.68 万（正好 0.3 倍）：主人吃了 +100% 智慧之果，骑宠漏乘才变成 0.6 ÷ 2。
func TestBattleExpRideGetsWisdomFruit(t *testing.T) {
	w, db, g := setup(t)
	w.Rules.ExpRate, w.Rules.ShareExp = 20, false
	tiger := petByTemp(t, g, 193)
	c, cl := petOwner(t, w, db, "expRider", 126, 100)
	id := int(c.ID)
	rideSlot := givePet(t, w, id, tiger, 1)
	petSlot := givePet(t, w, id, tiger, 1)
	w.Do(func() { w.players[id].pets.Pets[rideSlot].VariableAI = 100 * 100 })
	w.PetRide(id, rideSlot)
	cl.take()

	var char, pet, ride int
	w.Do(func() {
		e := w.players[id]
		if e.pets.Ride != rideSlot {
			t.Fatalf("应骑上骑宠：ride=%d", e.pets.Ride)
		}
		e.pets.Pets[rideSlot].Level = 140
		e.pets.Pets[petSlot].Level = 120
		e.pets.Battle = petSlot
		e.addExp = addExp{power: 100, secs: 3600}
		en1 := enemyFighter(w, tiger, 130, battle.EnemySlot(0))
		en2 := enemyFighter(w, tiger, 130, battle.EnemySlot(1))
		w.startBattleWith(e, []*battle.Fighter{en1, en2}, nil, nil)
		ft := e.fight
		if ft == nil || ft.b.F[ft.slot].Ride == nil || ft.pet != petSlot {
			t.Fatalf("应骑着并带出战宠进战斗：%+v", ft)
		}
		// 敌人 1：人物骑着打倒；敌人 2：出战宠物打倒
		en1.Exp, en1.HP, en1.KilledBy, en1.KilledRide = 1000, 0, ft.slot, true
		en2.Exp, en2.HP, en2.KilledBy = 1000, 0, ft.slot+5
		ft.b.F[ft.slot+5].Level = 120
		char, pet, ride = w.battleExp(e, ft)
		w.abandonBattle(e)
	})
	// 人物 Lv126 打 Lv130：全额 1000 × 20 × 2 = 40000
	if char != 40000 {
		t.Errorf("人物经验应 40000，实际 %d", char)
	}
	// 出战宠 Lv120 打 Lv130：全额 1000 × 20 × 2 = 40000
	if pet != 40000 {
		t.Errorf("出战宠经验应 40000，实际 %d", pet)
	}
	// 骑宠 Lv140 比敌人高 10 级：1000 × (5+15−10)/15 = 666，× 0.6 = 399，× 20 = 7980，× 2 = 15960
	if ride != 15960 {
		t.Errorf("骑宠经验应 15960（含智慧之果），实际 %d", ride)
	}
}
