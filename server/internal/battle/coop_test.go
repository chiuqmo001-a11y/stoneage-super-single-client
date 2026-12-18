package battle

import (
	"math/rand/v2"
	"testing"

	"sa/server/internal/data"
)

func TestCoopAttackTriggersHitsButKeepsGuard(t *testing.T) {
	// 连续多轮同敏近战攻击同一个真的在防御的敌人：合击共享 Coop ID、必中，但不破防（原版：防御中的目标照常防御减伤）
	triggered := 0
	for seed := uint64(1); seed <= 20; seed++ {
		b := New(rand.New(rand.NewPCG(seed, seed+7)))
		p1 := &Fighter{Slot: 0, Name: "玩家1", Level: 50, HP: 500, MaxHP: 500, Atk: 120, Def: 60, Quick: 100, Player: true, Weapon: -1}
		p2 := &Fighter{Slot: 5, Name: "红人龙", Level: 50, HP: 500, MaxHP: 500, Atk: 140, Def: 60, Quick: 100, Pet: true, Loyalty: 100, Weapon: -1}
		// 行动方针只有防御：Resolve 开头重新选指令时，敌人这回合一定防御
		en := &Fighter{Slot: 10, Name: "石龟", Level: 50, HP: 2000, MaxHP: 2000, Atk: 80, Def: 80, Quick: 50, Weapon: -1, Tactics: "gu:1"}
		b.Add(p1)
		b.Add(p2)
		b.Add(en)

		ev := b.Resolve(map[int]Command{
			0: {Kind: Attack, Target: 10},
			5: {Kind: Attack, Target: 10},
		})
		if !en.guard {
			t.Fatal("敌人这回合应在防御")
		}
		var coopHits []Event
		for _, e := range ev {
			if e.Coop > 0 {
				coopHits = append(coopHits, e)
				if e.Result == Dodge {
					t.Fatalf("合击应必中，实际 result=%s", e.Result)
				}
				if !e.Guarded {
					t.Fatalf("合击不破防：打防御中的敌人应照常被防御，实际 %+v", e)
				}
			}
		}
		if len(coopHits) == 2 && coopHits[0].Coop == coopHits[1].Coop {
			triggered++
		}
	}
	if triggered < 15 {
		t.Fatalf("同敏双近战打同一目标应高概率触发合击，20次仅触发 %d 次", triggered)
	}
}

func TestCoopAttackNotTriggeredForRangedOrDifferentTargets(t *testing.T) {
	b := New(rand.New(rand.NewPCG(42, 99)))
	p1 := &Fighter{Slot: 0, Name: "弓手", Level: 50, HP: 500, MaxHP: 500, Atk: 120, Def: 60, Quick: 100, Player: true, Weapon: data.ItemBow}
	p2 := &Fighter{Slot: 5, Name: "绿虎", Level: 50, HP: 500, MaxHP: 500, Atk: 120, Def: 60, Quick: 100, Pet: true, Loyalty: 100, Weapon: -1}
	en := &Fighter{Slot: 10, Name: "乌力", Level: 50, HP: 2000, MaxHP: 2000, Atk: 50, Def: 50, Quick: 40, Weapon: -1}
	b.Add(p1)
	b.Add(p2)
	b.Add(en)

	ev := b.Resolve(map[int]Command{
		0: {Kind: Attack, Target: 10},
		5: {Kind: Attack, Target: 10},
	})
	for _, e := range ev {
		if e.Coop > 0 {
			t.Fatalf("远程武器弓箭不应参与近战合击，意外触发 coop=%d", e.Coop)
		}
	}
}

// 10 人合击（5 人 + 5 宠打同一个慢敌人）：10 个人全都要出手、共用同一个合击组号，
// 依敏捷由高到低排，而且打倒目标后 10 个人都记在 CoopKillers（各自拿完整经验）。
func TestCoopTenAttackersAllAct(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		b := New(rand.New(rand.NewPCG(seed, seed+3)))
		for i := 0; i < 5; i++ {
			b.Add(&Fighter{Slot: i, Name: "人", Level: 100, HP: 900, MaxHP: 900, Atk: 400, Def: 60, Quick: 300 + i*5, Player: true, Weapon: -1})
			b.Add(&Fighter{Slot: i + 5, Name: "宠", Level: 100, HP: 900, MaxHP: 900, Atk: 400, Def: 60, Quick: 280 + i*5, Pet: true, Loyalty: 100, Weapon: -1})
		}
		en := &Fighter{Slot: 10, Name: "怪", Level: 50, HP: 3000, MaxHP: 3000, Atk: 80, Def: 80, Quick: 50, Weapon: -1}
		b.Add(en)
		b.Add(&Fighter{Slot: 11, Name: "怪2", Level: 50, HP: 3000, MaxHP: 3000, Atk: 80, Def: 80, Quick: 50, Weapon: -1})
		cmds := map[int]Command{}
		for i := 0; i < 10; i++ {
			cmds[i] = Command{Kind: Attack, Target: 10}
		}
		ev := b.Resolve(cmds)
		seen := map[int]bool{}
		coop, first, last := 0, -1, -1
		for k, e := range ev {
			if e.Coop == 0 {
				continue
			}
			if coop == 0 {
				coop, first = e.Coop, k
			}
			if e.Coop != coop || e.Kind != Attack || e.Target != 10 || seen[e.Actor] {
				t.Fatalf("seed %d：合击事件不对 %+v", seed, e)
			}
			seen[e.Actor] = true
			last = k
		}
		if len(seen) != 10 || last-first != 9 {
			t.Fatalf("seed %d：10 人合击应 10 个人都出手且事件连续，实际 %d 人（事件 %d..%d）", seed, len(seen), first, last)
		}
		for s := 0; s < 10; s++ {
			if !en.KilledBySlot(s) {
				t.Fatalf("seed %d：站位 %d 参与合击打倒目标，应计入击杀：CoopKillers=%b", seed, s, en.CoopKillers)
			}
		}
	}
}
