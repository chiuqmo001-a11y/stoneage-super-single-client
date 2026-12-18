package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 「队伍对队伍、两边都由电脑出招」的模拟入口（只在测试 / 模拟代码里，没有任何玩家入口）。
// 两边各吃一份 vsTeamDef（各自的脑子也在里面），都是 vsFoe 实体：站 0 边与 1 边，没有真人；host 只借来当站位与名字（不进战斗）。
// 战斗房间开 vsBoth：集火、收尾等照「1 边是对手」的规矩办（fight.go battleRoom.vsBoth）。

// vsBothStart 开一场两边都是电脑队伍的战斗（必须在世界协程里调用）。0 边是 a，1 边是 b。
func (w *World) vsBothStart(host *entity, a, b vsTeamDef) (*battleRoom, error) {
	for _, tm := range []vsTeamDef{a, b} { // 纯普攻对照脑子正式校验不放行，这里只校验别的部分
		tm.Brain.Plain, tm.Brain.Style = false, 0
		if err := w.validateVsTeam(&tm); err != nil {
			return nil, err
		}
	}
	fa, err := w.buildVsTeam(host, &a)
	if err != nil {
		return nil, err
	}
	fb, err := w.buildVsTeam(host, &b)
	if err != nil {
		return nil, err
	}
	bt := battle.New(w.rnd)
	w.battleSeq++
	room := &battleRoom{b: bt, started: w.now(), no: w.battleSeq, vsTeam: true, vsBoth: true, noEscape: true}
	room.vsBrain = [2]vsBrain{a.Brain, b.Brain}
	for i, f := range fa {
		w.joinRoom(room, f, i)
	}
	for i, f := range fb {
		w.joinRoom(room, f, battle.SideOffset+i)
	}
	bt.CanCapture = func(a, d *battle.Fighter) bool { return false }
	bt.NoAbduct = true
	bt.GoldFull = func(*battle.Fighter) bool { return true }
	bt.AttMagics, bt.Magics = w.game.Battle.AttMagics, w.game.Battle.Magics
	room.field = w.battleField(host)
	w.submitCloneCommands(room, 0)
	return room, nil
}

// vsBothRun 一回合一回合打到分出胜负或到 limit 回合，回传（赢的一边 0 / 1，-1 = 到回合上限没分出来；回合数）。打完把还在场上的实体清干净。
func (w *World) vsBothRun(room *battleRoom, limit int) (winner, turns int) {
	winner = -1
	for turns < limit && len(room.members) > 0 && !room.ended {
		w.resolveTurn(room)
		turns++
	}
	b := room.b
	var humans [2]int
	for i := 0; i < battle.Slots; i++ {
		if f := b.F[i]; f != nil && f.Player && f.Alive() {
			humans[i/battle.SideOffset]++
		}
	}
	if over, win := b.Over(); over {
		winner = win
	} else if humans[0] == 0 {
		winner = 1
	} else if humans[1] == 0 {
		winner = 0
	}
	if room.timer != nil {
		room.timer.Stop()
	}
	if !room.ended {
		w.vsFinish(room, "abort", nil) // 到回合上限：两边的实体一起退场
	}
	return
}

// 烟雾测试：两边都是电脑队伍的战斗能跑完、不卡、不 panic，输出只有胜负；脑子全开 / 纯普攻 / 默认都打得通。
func TestVsBothSmoke(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsboth")
	brains := []vsBrain{{}, {Plain: true}, vsBrainAll()}
	w.Do(func() {
		for i, ba := range brains {
			for j, bb := range brains {
				a, b := vsDefaultTeam(5, 0.8), vsDefaultTeam(5, 0.8)
				a.Brain, b.Brain = ba, bb
				room, err := w.vsBothStart(host, a, b)
				if err != nil {
					t.Fatalf("%d vs %d：%v", i, j, err)
				}
				winner, turns := w.vsBothRun(room, 60)
				if turns == 0 {
					t.Errorf("%d vs %d：一回合都没打", i, j)
				}
				t.Logf("脑子 %d vs %d：赢的一边 %d，%d 回合", i, j, winner, turns)
				for _, m := range append([]*entity(nil), room.members...) {
					t.Errorf("%d vs %d：打完还有成员留在房间里：%s", i, j, m.name)
				}
			}
		}
	})
}

// simResetParty 把本体与他的分身队（人物、宠物、骑宠）里「跨场累加」的状态还原成刚造出来的样子：魔法熟练度与抗魔经验
// （人物 entity.magic、宠物 Pet.Mag；战斗里每挨一下咒术就长，不还原的话同一支队伍连着打胜率会一路爬升，2026-12-02 审查实测）。
// 血、气、异常、忠诚、换过的宠不在这里：每场开战前 fullHealPartyWithClones、cloneAlign 与战斗本身已经重置。
func (w *World) simResetParty(e *entity) {
	reset := func(m *entity) {
		m.magic = &battle.MagicSkill{}
		if m.pets != nil {
			for _, p := range m.pets.Pets {
				if p != nil {
					p.Mag = nil
				}
			}
		}
	}
	reset(e)
	if e.party != nil {
		for _, m := range e.party.slots {
			if m != nil && m != e {
				reset(m)
			}
		}
	}
}
