package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 真的打：敌人只打宠物、一下就能把宠物打飞（Atk 极高），两种配置、NPC 与普通遇敌各跑几场——
// 宠物真的被战斗打飞后，分身的人物在下一个能行动的回合换宠（备用宠按 0 格、3 格的顺序、没出过场的），不 panic；
// 战后宠物栏照旧齐全满血。
func TestCloneSwapInRealBattle(t *testing.T) {
	swaps, flown := 0, 0
	for iter := 0; iter < 8; iter++ {
		bossMode := iter%2 == 0
		w, e, room, enemies := aiSetup(t, bossMode, iter%4 < 2)
		w.Do(func() {
			for _, f := range enemies {
				f.Tactics, f.Atk, f.FixAtk = "at:1;3;1", 30000, 30000 // 只打宠物
			}
			for turn := 0; turn < 10 && e.fight != nil; turn++ {
				aiClear(room)
				w.submitCloneCommands(room, 0)
				for _, m := range mates(e) {
					ft := m.fight
					if ft == nil {
						continue
					}
					pf := ft.b.F[ft.slot+5]
					me := ft.b.F[ft.slot]
					if pf != nil && pf.Flown && me.Alive() {
						flown++
						want := w.cloneSpareSlot(m, ft, ft.b)
						isSwap := ft.cmd != nil && ft.cmd.Kind == battle.PetSwap
						if m.cloneRole != cloneRoleHealer && isSwap != (want >= 0) {
							t.Fatalf("第 %d 回合 %s 的宠物被打飞：备用 %d，指令 %+v", turn, m.name, want, ft.cmd)
						}
						if isSwap {
							swaps++
							if ft.swapTo != want || ft.petUsed[want] {
								t.Fatalf("换宠的格位不对：swapTo=%d want=%d used=%v", ft.swapTo, want, ft.petUsed)
							}
						}
					}
				}
				e.fight.cmd = &battle.Command{Kind: battle.Guard, Target: -1}
				if pf := e.fight.b.F[e.fight.slot+5]; pf != nil && pf.Alive() {
					e.fight.petCmd = &battle.Command{Kind: battle.Guard, Target: -1}
				}
				w.resolveTurn(room)
			}
			if e.fight != nil {
				w.abandonBattle(e)
			}
			// 战斗结束（或放弃）后对齐一次：宠物栏齐全、满血
			w.alignCloneMates(e)
			for _, m := range mates(e) {
				for _, s := range []int{0, 3} {
					if p := m.pets.Pets[s]; p == nil || p.HP != w.petMaxHP(p) {
						t.Fatalf("战后 %s 的 %d 格宠物应在且满血：%+v", m.name, s, p)
					}
				}
				if m.pets.Battle != 0 {
					t.Fatalf("战后出战应回到 0 格：%d", m.pets.Battle)
				}
			}
		})
	}
	t.Logf("真战斗里宠物被打飞 %d 次，其中分身换宠 %d 次", flown, swaps)
	if flown == 0 {
		t.Fatal("没打飞过任何宠物，这个测试没测到东西")
	}
}
