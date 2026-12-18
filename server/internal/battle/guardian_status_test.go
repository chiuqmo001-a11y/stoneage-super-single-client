package battle

import (
	"testing"

	"sa/server/internal/data"
)

// guardedBattle：我方宠物 5 号位出手，敌方 tgt 被 grd 守护（忠犬）。
func guardedBattle(seed uint64) (*Battle, *Fighter, *Fighter, *Fighter) {
	tgt, grd := bigFoe(EnemySlot(5)), bigFoe(EnemySlot(0))
	b, pt := skillBattle(seed, tgt, grd)
	b.guardian = map[int]int{tgt.Slot: grd.Slot}
	return b, pt, tgt, grd
}

// 憾甲一击：被守护时晕眩挂在实际挨打的守护者身上，原目标没挨打就不晕。
func TestRegretDizzyOnGuardian(t *testing.T) {
	for seed := uint64(1); seed < 20; seed++ {
		b, pt, tgt, grd := guardedBattle(seed)
		var ev []Event
		b.regret(pt, Command{Kind: Attack, Target: tgt.Slot, Skill: &data.Skill{Name: "憾甲一击", Option: "命%101"}},
			attackOpts{noDodge: true}, &ev)
		if len(ev) == 0 || ev[0].Guardian != grd.Slot || ev[0].Damage <= 0 {
			t.Fatalf("应由守护者挡下并受伤：%+v", ev)
		}
		if tgt.dizzy != 0 {
			t.Fatalf("seed %d：没挨打的原目标不该晕眩", seed)
		}
		if grd.dizzy != 2 {
			t.Fatalf("seed %d：挨打的守护者应晕眩：%d", seed, grd.dizzy)
		}
	}
}

// 群蜂乱舞 / 肆无忌蛋：附加状态挂在实际挨打的守护者身上。
func TestBattleModelStatusOnGuardian(t *testing.T) {
	hit := 0
	for seed := uint64(1); seed < 40; seed++ {
		b, pt, tgt, grd := guardedBattle(seed)
		var ev []Event
		b.battleModel(pt, Command{Kind: Attack, Target: tgt.Slot, Skill: &data.Skill{Name: "群蜂乱舞", Option: "0|1|眠|3|100|0"}},
			attackOpts{noDodge: true}, &ev)
		if len(ev) == 0 || ev[0].Target != tgt.Slot || ev[0].Guardian != grd.Slot {
			t.Fatalf("应打原目标、由守护者挡下：%+v", ev)
		}
		if tgt.status[StSleep] > 0 {
			t.Fatalf("seed %d：没挨打的原目标不该被附加状态", seed)
		}
		if grd.status[StSleep] > 0 {
			hit++
			if ev[0].Status != grd.Status() {
				t.Fatalf("事件的状态应是挨打者的：%+v", ev[0])
			}
		}
	}
	if hit == 0 {
		t.Fatal("守护者应有机会被附加状态")
	}
}
