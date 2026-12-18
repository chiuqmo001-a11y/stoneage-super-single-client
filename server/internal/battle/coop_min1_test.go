package battle

import (
	"math/rand/v2"
	"testing"
)

// 合击每个参与者至少 1 点：出处 gmsv battle_event.c 的 BATTLE_Combo（4443 行起）——每个参与者各自调
// BATTLE_AttackSeq(…, BATTLE_COM_COMBO)（必中、会心照常判、伤害各算各的，没有合并攻击力、没有破防），
// 然后 `if( damage <= 0 ) damage = 1;`，最后全部加起来一次扣血。

func coopHits(ev []Event, target int) []Event {
	var out []Event
	for _, e := range ev {
		if e.Coop > 0 && e.Target == target && e.Kind == Attack {
			out = append(out, e)
		}
	}
	return out
}

// ① 20 级 5 人合击打 20 级普通怪：伤害在正常范围、不溢出。
func TestCoopLv20FiveAttackersNormalRange(t *testing.T) {
	for seed := uint64(1); seed <= 30; seed++ {
		b := New(rand.New(rand.NewPCG(seed, seed+11)))
		for i := 0; i < 5; i++ {
			b.Add(&Fighter{Slot: i, Name: "人", Level: 20, HP: 400, MaxHP: 400, Atk: 60 + i*3, Def: 30, Quick: 100 + i, Player: true, Weapon: -1})
		}
		b.Add(&Fighter{Slot: 10, Name: "怪", Level: 20, HP: 3000, MaxHP: 3000, Atk: 20, Def: 40, Quick: 5, Weapon: -1})
		cmds := map[int]Command{}
		for i := 0; i < 5; i++ {
			cmds[i] = Command{Kind: Attack, Target: 10}
		}
		ev := b.Resolve(cmds)
		hits := coopHits(ev, 10)
		if len(hits) != 5 {
			t.Fatalf("seed %d：5 人应合击出手 5 次，实际 %d", seed, len(hits))
		}
		total := 0
		for _, e := range hits {
			if e.Damage < 1 || e.Damage > 400 {
				t.Fatalf("seed %d：20 级合击单下伤害应在 1..400：%+v", seed, e)
			}
			total += e.Damage
		}
		for _, e := range ev { // 怪自己出手后被反击的伤害也算进去
			if e.Coop == 0 && e.Target == 10 {
				total += e.Damage
			}
		}
		if 3000-total != b.F[10].HP {
			t.Fatalf("seed %d：怪血量应等于 3000 减伤害合计 %d，实际 %d", seed, total, b.F[10].HP)
		}
	}
}

// ② 5 个攻 330~400 的 140 级合击打防 1227 的黑暗精灵王：照原版，非会心每人就是 1 点（保底），会心另加「守方防御 × 攻方等级 ÷ 守方等级 × 0.5」。
func TestCoopVsDarkKingMinOneAndCritBonus(t *testing.T) {
	atks := []int{330, 350, 370, 385, 400}
	ones, crits := 0, 0
	for seed := uint64(1); seed <= 40; seed++ {
		b := New(rand.New(rand.NewPCG(seed, seed*3+1)))
		for i := 0; i < 5; i++ {
			b.Add(&Fighter{Slot: i, Name: "人", Level: 140, HP: 1500, MaxHP: 1500, Atk: atks[i], Def: 100, Quick: 240 + i, Player: true, Weapon: -1})
		}
		king := &Fighter{Slot: 15, Name: "黑暗精灵王", Level: 120, HP: 7000, MaxHP: 7000, Atk: 1229, Def: 1227, Quick: 1000, Weapon: -1, Tactics: "gu:0"}
		b.Add(king)
		cmds := map[int]Command{}
		for i := 0; i < 5; i++ {
			cmds[i] = Command{Kind: Attack, Target: 15}
		}
		ev := b.Resolve(cmds)
		for _, e := range coopHits(ev, 15) {
			if e.Result == Dodge || e.Damage < 1 {
				t.Fatalf("合击必中且每人至少 1 点：%+v", e)
			}
			if e.Result == Critical {
				crits++
				// 会心 = 一般伤害（此处 0..1）+ 1227 × 140/120 × 0.5 ≈ 715
				if e.Damage < 700 || e.Damage > 730 {
					t.Fatalf("会心应约 715（防御 × 等级比 × 0.5）：%+v", e)
				}
			} else {
				ones++
				if e.Damage != 1 {
					t.Fatalf("攻 330~400 打防 1227：照原版非会心就是 1 点，实际 %+v", e)
				}
			}
		}
	}
	if ones == 0 || crits == 0 {
		t.Fatalf("40 场里应同时见到 1 点与会心：1 点 %d 次、会心 %d 次", ones, crits)
	}
}

// ③ 对防御中的目标合击照常走防御减伤（GuardAdjust），不破防；减到 0 的也至少 1 点。
func TestCoopVsGuardingTargetStillGuardedMinOne(t *testing.T) {
	guarded := 0
	for seed := uint64(1); seed <= 30; seed++ {
		b := New(rand.New(rand.NewPCG(seed, seed+5)))
		for i := 0; i < 3; i++ {
			b.Add(&Fighter{Slot: i, Name: "人", Level: 100, HP: 900, MaxHP: 900, Atk: 400, Def: 60, Quick: 300 + i, Player: true, Weapon: -1})
		}
		en := &Fighter{Slot: 10, Name: "怪", Level: 100, HP: 9000, MaxHP: 9000, Atk: 80, Def: 100, Quick: 50, Weapon: -1, Tactics: "gu:1"}
		b.Add(en)
		ev := b.Resolve(map[int]Command{0: {Kind: Attack, Target: 10}, 1: {Kind: Attack, Target: 10}, 2: {Kind: Attack, Target: 10}})
		for _, e := range coopHits(ev, 10) {
			if !e.Guarded {
				t.Fatalf("防御中的目标应照常被防御减伤：%+v", e)
			}
			if e.Damage < 1 {
				t.Fatalf("合击每人至少 1 点：%+v", e)
			}
			guarded++
		}
	}
	if guarded < 30 {
		t.Fatalf("应见到足够多的合击事件，实际 %d", guarded)
	}
}
