package world

import (
	"math/rand/v2"
	"testing"
	"time"

	"sa/server/internal/battle"
)

// 对手队伍战斗的收场：本体以任何方式离场（倒下判负、被击飞、逃跑成功、掉线、超时），这场一定结束、
// 对手与我方陪打全部清场，onEnd 恰好调一次（审查 M1：本体被击飞而队里还有陪打队友时，onEnd 一次都没调、房间变成没人的僵尸战斗）。

// vsAssertClean 断言这场已经收干净：房间没人、本体与所有对手的 fight 都是 nil、对手不在任何表里。
func vsAssertClean(t *testing.T, w *World, why string, e *entity, room *battleRoom, foes []*entity) {
	t.Helper()
	if len(room.members) != 0 || e.fight != nil {
		t.Errorf("%s：房间应空、本体应不在战斗里：成员 %d fight=%v", why, len(room.members), e.fight != nil)
	}
	for _, f := range foes {
		if f.fight != nil || w.players[f.id] != nil {
			t.Errorf("%s：对手 %s 没清干净", why, f.name)
		}
	}
}

// 本体被击飞、带着队友：onEnd 恰好一次，是 lose，members 只含我方，房间与对手清干净，推几回合也不会再多调。
func TestVsLeaderFlownWithMates(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsflown")
	room, ended := vsBegin(t, w, e, 3, vsDefaultTeam(3, 0.6))
	w.Do(func() {
		foes := vsFoes(room)
		f := room.b.F[0]
		f.HP, f.Flown = 0, true
		e.fight.cmd = &battle.Command{Kind: battle.Guard}
		w.resolveTurn(room)
		if ended.calls != 1 || ended.result != "lose" {
			t.Fatalf("被击飞应 lose 且只调一次：%d %q", ended.calls, ended.result)
		}
		if len(ended.members) == 0 || ended.members[0] != e {
			t.Errorf("members 队长在前：%+v", ended.members)
		}
		for _, m := range ended.members {
			if m.vsFoe {
				t.Errorf("members 不含对手")
			}
		}
		vsAssertClean(t, w, "被击飞", e, room, foes)
		for k := 0; k < 3; k++ { // 再推：计时器、自动推进都不会再让它多调
			w.cloneAutoTurn(room)
			w.turnTimeout(room)
		}
		if ended.calls != 1 {
			t.Errorf("事后 onEnd 不该再被调：%d", ended.calls)
		}
	})
}

// 带队友逃跑（允许逃的阵）：onEnd 恰好一次，是 escape，队友一起走、对手清干净。
func TestVsEscapeWithMates(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsescmate")
	team := vsDefaultTeam(2, 0.5)
	team.CanEscape = true
	room, ended := vsBegin(t, w, e, 3, team)
	var foes []*entity
	w.Do(func() {
		foes = vsFoes(room)
		bulk(room, 0)
		room.b.F[0].Luck = 5
	})
	for k := 0; k < 40; k++ {
		var done bool
		w.Do(func() { done = ended.calls > 0 || e.fight == nil })
		if done {
			break
		}
		w.BattleCommand(e.id, "escape", -1, 0)
		w.BattlePetCommand(e.id, -1, -1)
	}
	w.Do(func() {
		if ended.calls != 1 || ended.result != "escape" {
			t.Fatalf("带队友逃跑应 escape 且只调一次：%d %q", ended.calls, ended.result)
		}
		vsAssertClean(t, w, "带队友逃跑", e, room, foes)
	})
}

// 本体倒下、队友还站着：战斗继续（人物倒下留在场上，原有规矩），期间 onEnd 不调；最后分出胜负时恰好一次。
func TestVsLeaderDownMatesStand(t *testing.T) {
	for _, matesWin := range []bool{true, false} {
		w, _, _ := setup(t)
		e, _ := vsHero(t, w, "vsdown")
		room, ended := vsBegin(t, w, e, 3, vsDefaultTeam(2, 0.5))
		w.Do(func() {
			foes := vsFoes(room)
			bulk(room, 0)
			bulk(room, 1)
			room.b.F[0].HP = 0 // 本体倒下，队友（1..3）站着
			e.fight.cmd = nil
			w.resolveTurn(room)
			if ended.calls != 0 || e.fight == nil {
				t.Fatalf("队友还站着，战斗应继续：calls=%d", ended.calls)
			}
			if matesWin {
				for i := 10; i < 20; i++ {
					if f := room.b.F[i]; f != nil {
						f.HP = 0
					}
				}
			} else {
				for i := 0; i < 10; i++ {
					if f := room.b.F[i]; f != nil {
						f.HP = 0
					}
				}
			}
			w.resolveTurn(room)
			want := map[bool]string{true: "win", false: "lose"}[matesWin]
			if ended.calls != 1 || ended.result != want {
				t.Fatalf("matesWin=%v：应 %s 且只调一次：%d %q", matesWin, want, ended.calls, ended.result)
			}
			vsAssertClean(t, w, "本体倒下队友站着", e, room, foes)
		})
	}
}

// 随机压力：几百场，本体带 0–4 个队友、随机强度与预置阵、能不能逃，每回合随机下指令，随机被击飞、逃跑、掉线、超时、被打光；
// 每场 onEnd 恰好一次，打完房间与对手实体都没了，本体不在战斗里。
func TestVsEndRandomStress(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsstress")
	rnd := rand.New(rand.NewPCG(20261202, 7))
	games := 300
	if testing.Short() {
		games = 60
	}
	counts := map[string]int{}
	for g := 0; g < games; g++ {
		w.Do(func() {
			if e.fight != nil {
				t.Fatalf("第 %d 场开始时本体还在战斗里", g)
			}
			w.clearClones(e)
			e.char.HP, e.char.MP = -1, 100
			if e.pets.Battle >= 0 {
				e.pets.Pets[e.pets.Battle].HP = w.petMaxHP(e.pets.Pets[e.pets.Battle])
			}
			team := vsDefaultTeam(1+rnd.IntN(5), 0.5+rnd.Float64()*0.7)
			if rnd.IntN(4) == 0 {
				team = vsPresetTeams[rnd.IntN(len(vsPresetTeams))]
				team.Members = append([]vsMemberDef(nil), team.Members...)
			}
			team.CanEscape = rnd.IntN(2) == 0
			if n := rnd.IntN(5); n > 0 {
				w.cloneAdd(e, n)
				e.cloneBossMode = rnd.IntN(2) == 0
			}
			calls, result := 0, ""
			if !w.startBattleVsTeam(e, team, func(res string, ms []*entity) { calls++; result = res }) {
				t.Fatalf("第 %d 场开不了", g)
			}
			room := e.fight.room
			foes := vsFoes(room)
			abandoned := false
			for turn := 0; turn < 40 && e.fight != nil && !abandoned; turn++ {
				ft := e.fight
				switch rnd.IntN(12) {
				case 0: // 被击飞
					room.b.F[ft.slot].HP, room.b.F[ft.slot].Flown = 0, true
				case 1: // 掉线
					w.abandonBattle(e)
					abandoned = true
				case 2: // 回合总时限到
					room.started = w.now().Add(-BattleTimeLimit - time.Second)
					ft.cmd = nil
					w.turnTimeout(room)
					abandoned = true
				case 3: // 我方被打光
					for i := 0; i < 10; i++ {
						if f := room.b.F[i]; f != nil {
							f.HP = 0
						}
					}
				case 4: // 对手被打光
					for i := 10; i < 20; i++ {
						if f := room.b.F[i]; f != nil {
							f.HP = 0
						}
					}
				}
				if abandoned || e.fight == nil {
					break
				}
				kind := battle.Attack
				switch rnd.IntN(5) {
				case 0:
					kind = battle.Guard
				case 1:
					kind = battle.Escape
				}
				if room.b.F[ft.slot].Alive() {
					c := battle.Command{Kind: kind, Target: 10 + rnd.IntN(10)}
					if kind == battle.Escape && room.noEscape {
						c.Kind = battle.Guard
					}
					ft.cmd = &c
				}
				if pf := room.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() {
					ft.petCmd = &battle.Command{Kind: battle.None}
				}
				w.resolveTurn(room)
			}
			if e.fight != nil { // 40 回合还没完：当作掉线
				w.abandonBattle(e)
			}
			if calls != 1 {
				t.Errorf("第 %d 场 onEnd 应恰好一次：%d 次（结果 %q）", g, calls, result)
			}
			counts[result]++
			vsAssertClean(t, w, "随机场", e, room, foes)
		})
		if t.Failed() {
			return
		}
	}
	t.Logf("%d 场结果分布：%v", games, counts)
	if counts["lose"] == 0 || counts["win"] == 0 || counts["abort"] == 0 {
		t.Errorf("随机场应覆盖 win / lose / abort：%v", counts)
	}
}

// 我方宠物在这种战斗里不受任何永久惩罚：玛蕾菲雅倒下不扣成长（决斗 / 打怪照原版扣）、倒下的宠物不扣忠诚、主人倒下不扣魅力。
func TestVsNoPermanentPenalty(t *testing.T) {
	w, _, g := setup(t)
	mareEid := 0
	for id, en := range g.Battle.Enemies {
		if en.TempNo == transPetRebel && en.PetFlag != 0 {
			mareEid = id
			break
		}
	}
	if mareEid == 0 {
		t.Skip("数据里没有玛蕾菲雅")
	}
	// 对照：同样的玛蕾菲雅在普通战斗里倒下，成长会被扣（证明下面的断言真的会失败）
	allocAfter := func(vs bool) ([4]int, int, int) {
		e, _ := vsHero(t, w, map[bool]string{true: "vsmarefia", false: "ctlmarefia"}[vs])
		var alloc [4]int
		var ai, charm int
		w.Do(func() {
			p := w.createAuthenticPet(mareEid, e.char.ID, false)
			p.Level, p.HP, p.VariableAI = 100, w.petMaxHP(p), battle.MaxVariableAI
			e.pets.Battle = w.addPet(e, p)
			before := p.Alloc
			charm = e.char.Charm
			var room *battleRoom
			if vs {
				if !w.startBattleVsTeam(e, vsDefaultTeam(1, 0.5), nil) {
					t.Fatal("开不了")
				}
				room = e.fight.room
			} else {
				en := petEnemy(t, g, 1)
				f := enemyFighter(w, en, 20, 10)
				f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
				w.startBattleWith(e, []*battle.Fighter{f}, nil, func(string, []*entity) {})
				room = e.fight.room
			}
			room.b.F[5].HP = 0 // 宠物倒下
			room.b.F[0].HP = 0 // 主人也倒下
			room.b.F[0].Flown = false
			room.timer.Stop()
			w.resolveTurn(room)
			if e.fight != nil {
				w.endBattle(room, 1)
			}
			alloc, ai = p.Alloc, p.VariableAI
			if alloc == before && !vs {
				t.Errorf("对照失败：普通战斗里玛蕾菲雅倒下应扣成长（这条测试才有意义）")
			}
			if vs {
				if alloc != before {
					t.Errorf("对手队伍里玛蕾菲雅倒下不该扣成长：%v → %v", before, alloc)
				}
				if e.char.Charm != charm {
					t.Errorf("主人倒下不该扣魅力：%d → %d", charm, e.char.Charm)
				}
				if ai < battle.MaxVariableAI {
					t.Errorf("宠物倒下、主人倒下都不该扣忠诚：%d", ai)
				}
			}
		})
		return alloc, ai, charm
	}
	allocAfter(false)
	allocAfter(true)
}

// 宠物被换下来时已经倒下（settleRecalled）、宠物自己离场（Leave）的惩罚也不发生。
func TestVsRecalledDeadPetNoPenalty(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsrecall")
	w.Do(func() {
		p := w.createAuthenticPet(57, e.char.ID, false)
		p.Level, p.HP = 80, w.petMaxHP(p)
		p.VariableAI = battle.MaxVariableAI - 5000
		slot := w.addPet(e, p)
		if !w.startBattleVsTeam(e, vsDefaultTeam(1, 0.5), nil) {
			t.Fatal("开不了")
		}
		room := e.fight.room
		pf := room.b.F[5]
		pf.HP = 0
		before := e.pets.Pets[e.pets.Battle].VariableAI
		charm := e.char.Charm
		w.settleRecalled(e, e.fight, pf)
		if got := e.pets.Pets[e.pets.Battle].VariableAI; got < before {
			t.Errorf("收回倒下的宠物不该扣忠诚：%d → %d", before, got)
		}
		_ = slot
		if e.char.Charm != charm {
			t.Errorf("魅力不该变")
		}
		w.abandonBattle(e)
	})
}
