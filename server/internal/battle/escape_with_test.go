package battle

import (
	"math/rand/v2"
	"testing"
)

// 单机陪打分身：本体逃跑成功的那一下，分身与分身的宠物同时离场；之后的敌人不会再打它们，它们也不再出手。
func TestClonesEscapeWithLeader(t *testing.T) {
	b := New(rand.New(rand.NewPCG(3, 9)))
	b.PvP = true // 让逃跑一定成功（BATTLE_EscapeCheck：P_vs_P 必成功），专门测分身跟着离场
	leader := &Fighter{Slot: 0, Name: "本体", Level: 10, HP: 100, MaxHP: 100, Atk: 10, Def: 10, Quick: 500, Player: true, Weapon: -1}
	clone := &Fighter{Slot: 1, Name: "分身", Level: 10, HP: 100, MaxHP: 100, Atk: 10, Def: 10, Quick: 1, Player: true, Weapon: -1}
	clonePet := &Fighter{Slot: 6, Name: "分身的宠", Level: 10, HP: 100, MaxHP: 100, Atk: 10, Def: 10, Quick: 1, Pet: true, Loyalty: 100, Weapon: -1}
	enemy := &Fighter{Slot: 15, Name: "怪", Level: 10, HP: 100, MaxHP: 100, Atk: 30, Def: 10, Quick: 2, Weapon: -1}
	for _, f := range []*Fighter{leader, clone, clonePet, enemy} {
		b.Add(f)
	}
	b.EscapeWith = map[int][]int{0: {1}}
	ev := b.Resolve(map[int]Command{
		0:  {Kind: Escape},
		1:  {Kind: Attack, Target: 15},
		6:  {Kind: Attack, Target: 15},
		15: {Kind: Attack, Target: 1},
	})
	if !leader.Escaped || !clone.Escaped || !clonePet.Escaped {
		t.Fatalf("本体逃走后分身与分身的宠物都应离场：本体=%v 分身=%v 分身宠=%v", leader.Escaped, clone.Escaped, clonePet.Escaped)
	}
	sawCloneEscape := false
	for _, e := range ev {
		if e.Actor == 1 && e.Kind == Escape && e.OK {
			sawCloneEscape = true
		}
		if (e.Actor == 1 || e.Actor == 6) && e.Kind == Attack {
			t.Errorf("分身已经跟着逃了，不该再出手：%+v", e)
		}
		if e.Actor == 15 && e.Kind == Attack && (e.Target == 1 || e.Target == 6 || e.Target == 0) {
			t.Errorf("已离场的人不该再挨打：%+v", e)
		}
	}
	if !sawCloneEscape {
		t.Errorf("分身离场要有逃跑事件，客户端才会播它跑走")
	}
	if over, _ := b.Over(); !over {
		t.Errorf("我方全部离场，这场应该结束")
	}
}
